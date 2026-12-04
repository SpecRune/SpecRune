package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
	"specrune/internal/tracker"
	"specrune/internal/ui"
)

// taskDocHelp 是 `task doc` 与 `task tracker adopt` 的帮助。
//
// 为什么写在本文件而不是 task.go 的组级帮助里：help_flags_test.go 按**文件**
// 对账旗标——同一文件里的 `parseArgs` 旗标必须在同文件的帮助文本里出现，
// 否则报「静默生效」。组级帮助只列命令形态，细节留在这里。
func (a *App) taskDocHelp() {
	fmt.Fprint(a.Stdout, `specrune task doc — 读写任务正文（prd / design / implement）

用法:
  specrune task doc <任务>                    显示正文存放位置与状态
  specrune task doc <任务> <prd|design|implement>          读正文
  specrune task doc <任务> <prd|design|implement> --set --stdin
                          用标准输入写正文
  specrune task doc <任务> --refresh
                          在线模式：从远端刷新本地缓存并报告漂移

选项:
  --show                  读正文（默认行为，显式写出也可）
  --set                   写正文；必须配 --stdin
  --stdin                 从标准输入读正文（空输入拒绝）
  --refresh               只用于在线模式；本地模式报错
  --json                  结果以 JSON 输出
  --token-source <来源>   只对 --refresh / --set 生效（读路径不联网）：auto（缺省）| env |
                          gh | git-credential | az（缺省 auto：env → 本机已登录凭据；
                          显式值跳过 host 闸）
  -h, --help              显示本帮助

本地模式读写任务目录下的 md 文件；在线模式读写 issue body 的分节，
本地缓存落在 .specrune/.runtime/tasks/<任务>/body.md（gitignored）。

关联命令:
  specrune task tracker adopt <任务> [--remove] [--token-source <来源>]
                          在线模式：把本地 prd/design/implement 迁进 issue body
                          分节后删除本地文件；--remove 只删本地不写远端
`)
}

// taskDoc 实现 `specrune task doc`：在线模式下读写 issue body 的正文分节。
//
// 为什么不是「直接编辑远端」：注入与闸门每轮都要读正文，必须有一个本地
// 快照（.specrune/.runtime/tasks/<任务>/body.md）。写回远端走显式 --set /
// --refresh，绝不在注入路径上联网。
func (a *App) taskDoc(args []string) error {
	flags := parseArgs(args, "show", "set", "stdin", "refresh", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	name := strings.ToLower(strings.TrimSpace(flags.arg(1)))
	if ref == "" {
		return usagef("用法: specrune task doc <任务> [prd|design|implement] [--show|--set --stdin|--refresh]")
	}
	if name != "" && !specrune.ValidDocName(name) {
		return usagef("未知正文文档 %q（可选：%s）", name, strings.Join(specrune.DocNames, " / "))
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("找不到任务 %s", ref)
	}
	online, modeErr := specrune.TrackerModeChecked(root)
	if modeErr != nil {
		return modeErr
	}
	isOnline := online == tracker.ModeOnline
	jsonOut := flags.boolFlag("json")

	// 冲突旗标直接报用法错：静默让某个胜出会让人以为另一个生效了（--refresh 配
	// 文档名时会吞掉 doc 名、--show 配 --set 时 show 被忽略）。
	switch {
	case flags.boolFlag("refresh") && name != "":
		return usagef("--refresh 刷新整份正文缓存，不接受文档名（要刷新后再读：task doc <任务> <文档>）")
	case flags.boolFlag("refresh") && (flags.boolFlag("set") || flags.boolFlag("show")):
		return usagef("--refresh 与 --show/--set 互斥")
	case flags.boolFlag("show") && flags.boolFlag("set"):
		return usagef("--show 与 --set 互斥（默认就是读正文）")
	}

	// --token-source 只对联网写回的两条路径有意义；默认读路径不联网，
	// 静默忽略会让人以为它生效了。
	source, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	if source != "" && !flags.boolFlag("refresh") && !flags.boolFlag("set") {
		return usagef("--token-source 只对 --refresh / --set 生效（读路径只读本地缓存与 md，不联网）")
	}

	switch {
	case flags.boolFlag("refresh"):
		if !isOnline {
			return fmt.Errorf("本地模式的正文就是任务目录下的 md 文件，无需刷新（--refresh 只用于在线模式）")
		}
		return a.taskDocRefresh(root, task, jsonOut, source)

	case flags.boolFlag("set"):
		if name == "" {
			return usagef("--set 需要指明文档：specrune task doc <任务> <prd|design|implement> --set --stdin")
		}
		if !flags.boolFlag("stdin") {
			return usagef("--set 需要 --stdin（从标准输入读正文；不提供 --file 以免路径歧义）")
		}
		content, err := io.ReadAll(a.Stdin)
		if err != nil {
			return fmt.Errorf("读取标准输入失败: %w", err)
		}
		return a.taskDocSet(root, task, name, string(content), isOnline, jsonOut, source)
	}

	// 默认（含 --show）：读正文。在线模式读缓存，本地模式读 md 文件。
	if name == "" {
		return a.taskDocStatus(root, task, isOnline, jsonOut)
	}
	body, err := a.taskDocContent(root, task, name, isOnline)
	if err != nil {
		return err
	}
	if jsonOut {
		return a.printJSON(map[string]any{"ok": true, "task": task.DirName, "doc": name, "body": body})
	}
	fmt.Fprint(a.Stdout, body)
	if !strings.HasSuffix(body, "\n") {
		fmt.Fprintln(a.Stdout)
	}
	return nil
}

// taskDocContent 读一份正文：在线模式来自缓存分节，本地模式来自同名 md。
func (a *App) taskDocContent(root string, task *specrune.TaskInfo, name string, online bool) (string, error) {
	if !online {
		data, err := readTextFile(specrune.TaskDocLocalPath(root, task.DirName, name))
		if err != nil {
			return "", fmt.Errorf("任务 %s 没有 %s.md（本地模式正文在任务目录）: %w", task.DirName, name, err)
		}
		return data, nil
	}
	cached, ok := a.cachedBodyForTask(root, task)
	if !ok {
		return "", fmt.Errorf("没有 %s 的正文缓存——先运行 specrune task doc %s --refresh", task.DirName, task.DirName)
	}
	section, ok := specrune.DocSection(cached.Body, name)
	if !ok {
		return "", fmt.Errorf("issue body 里没有 %s 分节（可用分节：%s）——用 --set 写入",
			name, strings.Join(docSectionNames(cached.Body), " / "))
	}
	return section, nil
}

// taskDocStatus 打印三份正文的存在情况（在线模式还给出缓存时间与远端引用）。
func (a *App) taskDocStatus(root string, task *specrune.TaskInfo, online bool, jsonOut bool) error {
	out := map[string]any{"ok": true, "task": task.DirName, "mode": "local"}
	if online {
		out["mode"] = "online"
	}
	docs := map[string]any{}
	if online {
		cached, ok := a.cachedBodyForTask(root, task)
		if ok {
			out["cache"] = specrune.TaskDocCacheRel(root, task.DirName)
			out["fetched"] = cached.Fetched
			out["source"] = cached.Source
			for _, n := range specrune.DocNames {
				_, has := specrune.DocSection(cached.Body, n)
				docs[n] = has
			}
		} else {
			for _, n := range specrune.DocNames {
				docs[n] = false
			}
		}
	} else {
		for _, n := range specrune.DocNames {
			docs[n] = fileExists(specrune.TaskDocLocalPath(root, task.DirName, n))
		}
	}
	out["docs"] = docs
	if jsonOut {
		return a.printJSON(out)
	}
	u := a.ui()
	u.Println(u.Bold("正文: " + out["mode"].(string) + " 模式"))
	if online {
		if cache, ok := out["cache"].(string); ok {
			u.Printf("%s%s（抓取于 %s）\n", u.Muted("  缓存:     "), cache, out["fetched"])
		} else {
			u.Println(u.Muted("  缓存:     ") + "缺失——运行 task doc --refresh")
		}
	}
	for _, n := range specrune.DocNames {
		has, _ := docs[n].(bool)
		label := n + ".md"
		if online {
			label = n + " 分节"
		}
		u.Printf("%s%s\n", u.Muted("  "+label+"  "), presence(u, has))
	}
	return nil
}

// taskDocRefresh 从远端抓 body 写缓存，并报告缓存与远端的漂移。
func (a *App) taskDocRefresh(root string, task *specrune.TaskInfo, jsonOut bool, source string) error {
	cfg, rel, p, err := a.taskTrackerPlatform(root, task, source)
	if err != nil {
		return err
	}
	remote, err := p.Platform.Get(context.Background(), rel.Number)
	if err != nil {
		return fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, err)
	}
	drift := ""
	if cached, ok := a.cachedBodyForTask(root, task); ok && cached.Hash != specrune.BodyHash(remote.Body) {
		drift = "缓存与远端不一致（" + strings.Join(driftSections(cached.Body, remote.Body), " / ") + " 分节已变），已按远端更新"
	}
	if err := specrune.WriteCachedBody(root, task.DirName, remote.Body, rel.String()); err != nil {
		return err
	}
	_ = specrune.SetTaskMeta(task.Directory, "tracker_remote_state", remote.State)
	if jsonOut {
		return a.printJSON(map[string]any{
			"ok": true, "task": task.DirName, "tracker": rel.String(),
			"remote_state": remote.State, "drift": drift, "cache": specrune.TaskDocCacheRel(root, task.DirName),
			"token_source": p.Source,
		})
	}
	a.ui().OKf("%s %s #%d → %s%s", a.ui().OkMark(), cfg.Type, rel.Number, specrune.TaskDocCacheRel(root, task.DirName), p.sourceSuffix())
	if drift != "" {
		a.uiErr().Warn("! %s", drift)
	}
	return nil
}

// taskDocSet 写入一份正文：在线模式改远端 body 并更新缓存，本地模式改 md。
func (a *App) taskDocSet(root string, task *specrune.TaskInfo, name, content string, online bool, jsonOut bool, source string) error {
	if strings.TrimSpace(content) == "" {
		return usagef("正文为空（从 stdin 读到 0 字节）——拒绝把正文清空；确实要清空请直接编辑远端")
	}
	if !online {
		path := specrune.TaskDocLocalPath(root, task.DirName, name)
		if err := specrune.WriteTextHostNewline(path, content, 0o644); err != nil {
			return err
		}
		if jsonOut {
			return a.printJSON(map[string]any{"ok": true, "task": task.DirName, "doc": name, "path": path})
		}
		a.ui().OKf("%s %s.md 已写入", a.ui().OkMark(), name)
		return nil
	}

	cfg, rel, p, err := a.taskTrackerPlatform(root, task, source)
	if err != nil {
		return err
	}
	// 基底用远端当前 body，不用缓存：远端可能已经被别人改过，拿缓存当基底
	// 会把那些改动整份覆盖掉——那正是本任务要消除的双写漏洞。
	remote, err := p.Platform.Get(context.Background(), rel.Number)
	if err != nil {
		return fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, err)
	}
	newBody, err := specrune.UpsertDocSection(remote.Body, name, content)
	if err != nil {
		return err
	}
	updated, err := p.Platform.Update(context.Background(), rel.Number, tracker.UpdateInput{Body: newBody})
	if err != nil {
		return fmt.Errorf("更新 issue #%d 失败: %w", rel.Number, err)
	}
	if err := specrune.WriteCachedBody(root, task.DirName, cacheBody(newBody, updated.Body), rel.String()); err != nil {
		return err
	}
	_ = specrune.SetTaskMeta(task.Directory, "tracker_remote_state", updated.State)
	if jsonOut {
		return a.printJSON(map[string]any{"ok": true, "task": task.DirName, "doc": name, "tracker": rel.String(), "remote_state": updated.State, "token_source": p.Source})
	}
	a.ui().OKf("%s %s 已写入 %s #%d（%s）%s", a.ui().OkMark(), name, cfg.Type, rel.Number, updated.URL, p.sourceSuffix())
	return nil
}

// currentIssueBody 返回远端当前 body（总是联网）。
func (a *App) currentIssueBody(rel *tracker.Reference, p tracker.Platform) (string, error) {
	remote, err := p.Get(context.Background(), rel.Number)
	if err != nil {
		return "", fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, err)
	}
	return remote.Body, nil
}

// cachedBodyForTask 返回属于当前关联 issue 的缓存（判定在 specrune.TaskCachedBody，
// 注入路径与 `task show` 用的是同一份规则）。
func (a *App) cachedBodyForTask(root string, task *specrune.TaskInfo) (*specrune.CachedBody, bool) {
	return specrune.TaskCachedBody(root, task)
}

// cacheBody 选写进缓存的 body：优先用远端回来的那份。平台可能对 body 做规范化
// （补尾换行、合并空行），拿本地拼出来的那份当缓存，指纹就会与远端永久不等，
// 每次 task show 都报漂移。远端回空时才回退本地拼的。
func cacheBody(local, remote string) string {
	if strings.TrimSpace(remote) != "" {
		return remote
	}
	return local
}

// driftSections 返回内容变了的正文分节。
//
// 只可能返回 prd / design / implement：SplitDocSections 的键集就是这三者
// （未知 marker 的文本归入前一分节，不单独成节）。
func driftSections(before, after string) []string {
	oldSections, newSections := specrune.SplitDocSections(before), specrune.SplitDocSections(after)
	var out []string
	for _, n := range specrune.DocNames {
		if oldSections[n] != newSections[n] {
			out = append(out, n)
		}
	}
	return out
}

// taskTrackerPlatform 校验在线模式前置条件并装配平台客户端。
func (a *App) taskTrackerPlatform(root string, task *specrune.TaskInfo, source string) (*tracker.Config, *tracker.Reference, trackerConn, error) {
	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return nil, nil, trackerConn{}, err
	}
	if !cfg.IsOnline() {
		return nil, nil, trackerConn{}, fmt.Errorf("任务 %s 处于本地模式（external_tracker.mode 缺省为 local）——正文就是任务目录下的 md 文件", task.DirName)
	}
	trackerStr, _ := task.Meta()["tracker"].(string)
	if !strings.Contains(trackerStr, "#") {
		return nil, nil, trackerConn{}, fmt.Errorf("任务没有关联具体 issue（meta.tracker = %q）——先运行 specrune task tracker push %s", trackerStr, task.DirName)
	}
	rel, err := tracker.ParseReference(trackerStr)
	if err != nil {
		return nil, nil, trackerConn{}, fmt.Errorf("meta.tracker 格式错误: %w", err)
	}
	p, err := a.trackerPlatform(root, cfg, source)
	if err != nil {
		return nil, nil, trackerConn{}, err
	}
	return cfg, rel, p, nil
}

// trackerAdopt 实现 `specrune task tracker adopt`：把本地三份 md 迁进远端 body 分节，
// 然后删除本地文件（在线模式唯一的双写窗口）。
func (a *App) trackerAdopt(args []string) error {
	flags := parseArgs(args, "remove", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	ref := strings.TrimSpace(flags.arg(0))
	if ref == "" {
		return usagef("用法: specrune task tracker adopt <任务> [--remove]")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(ref, root)
	if err != nil {
		return err
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("找不到任务 %s", ref)
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}
	if !cfg.IsOnline() {
		return fmt.Errorf("adopt 只用于在线模式：先在 config.yaml 的 external_tracker 段写 mode: online")
	}
	tokenSource, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}

	local := map[string]string{}
	for _, n := range specrune.DocNames {
		if p := specrune.TaskDocLocalPath(root, task.DirName, n); fileExists(p) {
			data, rerr := readTextFile(p)
			if rerr != nil {
				return rerr
			}
			local[n] = data
		}
	}

	_, rel, p, err := a.taskTrackerPlatform(root, task, tokenSource)
	if err != nil {
		return err
	}
	body := ""
	remoteState := ""
	if len(local) > 0 && !flags.boolFlag("remove") {
		body, err = a.currentIssueBody(rel, p.Platform)
		if err != nil {
			return err
		}
		for _, n := range specrune.DocNames {
			if content, ok := local[n]; ok {
				body, err = specrune.UpsertDocSection(body, n, content)
				if err != nil {
					return err
				}
			}
		}
		updated, uerr := p.Platform.Update(context.Background(), rel.Number, tracker.UpdateInput{Body: body})
		if uerr != nil {
			return fmt.Errorf("更新 issue #%d 失败: %w", rel.Number, uerr)
		}
		body, remoteState = updated.Body, updated.State
	}
	if body == "" {
		remote, gerr := p.Platform.Get(context.Background(), rel.Number)
		if gerr != nil {
			return fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, gerr)
		}
		body, remoteState = remote.Body, remote.State
	}
	if err := specrune.WriteCachedBody(root, task.DirName, body, rel.String()); err != nil {
		return err
	}
	_ = specrune.SetTaskMeta(task.Directory, "tracker_remote_state", remoteState)

	// 删除本地是「迁移完成」的宣告：只删远端确实拿到内容的分节。--remove 没有
	// 写远端，所以必须逐节确认——否则远端没东西、本地也删了，正文就真没了。
	remoteSections := specrune.SplitDocSections(body)
	removed := []string{}
	kept := []string{}
	for _, n := range specrune.DocNames {
		if _, ok := local[n]; !ok {
			continue
		}
		if flags.boolFlag("remove") {
			if strings.TrimSpace(remoteSections[n]) == "" {
				kept = append(kept, n+".md")
				continue
			}
		}
		if err := removeFile(specrune.TaskDocLocalPath(root, task.DirName, n)); err != nil {
			return err
		}
		removed = append(removed, n+".md")
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "task": task.DirName, "tracker": rel.String(), "migrated": removed, "kept": kept, "cache": specrune.TaskDocCacheRel(root, task.DirName), "token_source": p.Source})
	}
	if len(kept) > 0 {
		a.uiErr().Warn("! 远端没有对应分节，本地保留: %s（用 task tracker adopt 不带 --remove 迁入）", strings.Join(kept, ", "))
	}
	if len(removed) == 0 {
		a.ui().OKf("%s 没有本地 md 需要删除（正文已在 %s #%d）%s", a.ui().OkMark(), cfg.Type, rel.Number, p.sourceSuffix())
		return nil
	}
	a.ui().OKf("%s 已确认 %s #%d 后删除本地: %s%s", a.ui().OkMark(), cfg.Type, rel.Number, strings.Join(removed, ", "), p.sourceSuffix())
	return nil
}

// docSectionNames 返回 body 里实际存在的分节名（报错用）。
func docSectionNames(body string) []string {
	var out []string
	for _, n := range specrune.DocNames {
		if _, ok := specrune.DocSection(body, n); ok {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []string{"（无）"}
	}
	return out
}

// readTextFile 读文本文件并归一换行（Windows 检出也要得到同一份正文）。
func readTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// removeFile 删除文件；不存在不算错。
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// showOnlineTaskBody 在 `task show` 里打印正文快照与远端状态，并在能联网时报告漂移。
//
// 离线不是错误：`task show` 是读命令，抓不到远端就打缓存 + 一句说明，退出码仍是 0
// （req:external-tracker#tracker-modes 的 fail-open 纪律）。缓存与远端不一致只报、
// 不改写缓存——改缓存是 `task doc --refresh` 的职责，读命令不该有副作用。
func (a *App) showOnlineTaskBody(root string, task *specrune.TaskInfo, res ipc.TaskSummary, u *ui.Env) {
	if task == nil {
		return
	}
	state := res.TrackerRemoteState
	cached, hasCache := a.cachedBodyForTask(root, task)
	drift, note := "", ""
	if _, rel, p, err := a.taskTrackerPlatform(root, task, ""); err == nil {
		remote, gerr := p.Platform.Get(context.Background(), rel.Number)
		if gerr != nil {
			note = "抓不到远端（" + gerr.Error() + "），以下为缓存"
		} else {
			state = remote.State
			if hasCache && cached.Hash != specrune.BodyHash(remote.Body) {
				drift = strings.Join(driftSections(cached.Body, remote.Body), " / ")
			}
			if !hasCache {
				cached, hasCache = &specrune.CachedBody{Body: remote.Body}, true
				note = "正文缓存缺失，以下为远端正文（运行 task doc " + task.DirName + " --refresh 建缓存）"
			}
		}
	} else {
		note = "未关联具体 issue 或缺少 token，以下为缓存"
	}
	if state != "" {
		u.Printf("%s%s\n", u.Muted("  远端状态: "), state)
	}
	if hasCache {
		u.Printf("%s%s\n", u.Muted("  正文缓存: "), specrune.TaskDocCacheRel(root, task.DirName))
	} else {
		u.Printf("%s%s\n", u.Muted("  正文缓存: "), u.Muted("缺失——运行 specrune task doc "+task.DirName+" --refresh"))
	}
	if note != "" {
		u.Println(u.Muted("  " + note))
	}
	if drift != "" {
		u.Printf("%s%s\n", u.Muted("  漂移:     "), "远端 "+drift+" 分节已变（缓存未更新，运行 task doc "+task.DirName+" --refresh）")
	}
	// 在线任务残留的 md 不得静默胜出：写出来，让人知道权威在远端。
	var residue []string
	for _, n := range specrune.DocNames {
		if fileExists(specrune.TaskDocLocalPath(root, task.DirName, n)) {
			residue = append(residue, n+".md")
		}
	}
	if len(residue) > 0 {
		u.Printf("%s%s\n", u.Muted("  本地残留: "), strings.Join(residue, ", ")+"（在线模式以缓存为准，用 task tracker adopt 迁走）")
	}
	if !hasCache {
		return
	}
	u.Println(u.Bold("  正文:"))
	for _, n := range specrune.DocNames {
		section, ok := specrune.DocSection(cached.Body, n)
		if !ok || strings.TrimSpace(section) == "" {
			continue
		}
		u.Println(u.Muted("    ── " + n + " ──"))
		for line := range strings.SplitSeq(strings.TrimRight(section, "\n"), "\n") {
			fmt.Fprintln(a.Stdout, "    "+line)
		}
	}
}
