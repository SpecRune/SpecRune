package cli

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"specrune/internal/disk"
	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// trackerPRHelp 打印评论子命令的用法（`link-pr` 的用法行在 trackerHelp 的清单里）。
//
// 拆成单独一份而不是塞回 trackerHelp：flag 帮助完整性测试按文件切对账域
// （文件即命令族边界），PR/评论的旗标必须在自己的域里出现。
func (a *App) trackerPRHelp() {
	fmt.Fprint(a.Stdout, `  comment <任务> [<文件>] [--pr <号码>|--issue] [--stdin] [--list] [--token-source <来源>] [--json]

comment 把一段文本追加到任务关联的 PR（默认，有 PR 时）或 issue 上：正文来自
文件或 --stdin，空正文拒绝；--list 列出已有评论。只留言，不提交 review 状态。
--token-source 取值 auto（缺省）/ env / gh / glab / git-credential / az。
`)
}

func (a *App) trackerLink(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	taskRef := flags.arg(0)
	rawURL := flags.arg(1)
	if taskRef == "" || rawURL == "" {
		return usagef("用法: specrune task tracker link <任务> <issue URL>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}

	// Azure 的 work item URL 需要 config 才能解：哪一段是 collection 由 base_url/owner 裁定
	// （URL 本身分不出 `/tfs/{project}` 与 `/{collection}/{project}`）。其余平台照旧只按 URL 解。
	var platform, owner, project string
	var number int
	if strings.Contains(rawURL, "/_workitems/edit/") {
		platform = "azure-devops"
		owner, project, number, err = parseADOWorkItemURL(rawURL, cfg)
		if err != nil {
			return err
		}
	} else {
		platform, owner, project, number, err = parseIssueURL(rawURL)
		if err != nil {
			return err
		}
	}
	if cfg.Type != platform {
		return fmt.Errorf("URL 指向 %s 的 issue，但 config 配置的是 %s——请检查 external_tracker.type 或 URL", platform, cfg.Type)
	}

	taskDir, err := specrune.ResolveTaskDir(taskRef, root)
	if err != nil {
		return err
	}

	// URL 与 config 的 owner/project 必须一致：meta.tracker 记录的是
	// 关联关系，API 调用走 config——错位会让 push/pull 去更新错仓库的 issue。
	if cfg.Owner != owner || cfg.Project != project {
		return fmt.Errorf("URL 指向的仓库（%s/%s）与 config 的 external_tracker（%s/%s）不一致——请检查 URL、或先按 URL 修正 external_tracker 段",
			owner, project, cfg.Owner, cfg.Project)
	}

	rel := tracker.Reference{Platform: platform, Owner: owner, Project: project, Number: number}
	if err := specrune.SetTaskMeta(taskDir, "tracker", rel.String()); err != nil {
		return err
	}
	if err := specrune.SetTaskField(taskDir, "pr_url", rawURL); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "tracker": rel.String(), "pr_url": rawURL})
	}
	a.ui().OKf("%s meta.tracker = %s", a.ui().OkMark(), rel.String())
	a.ui().OKf("%s pr_url = %s", a.ui().OkMark(), rawURL)
	return nil
}

func stateMappingFor(status string) (state, reason string) {
	switch status {
	case "completed":
		return "closed", "completed"
	case "canceled":
		return "closed", "not_planned"
	default:
		return "open", ""
	}
}

func (a *App) trackerPush(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	taskRef := flags.arg(0)
	if taskRef == "" {
		return usagef("用法: specrune task tracker push <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	taskDir, err := specrune.ResolveTaskDir(taskRef, root)
	if err != nil {
		return err
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("找不到任务 %s", taskRef)
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}
	source, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	p, err := a.trackerPlatform(root, cfg, source)
	if err != nil {
		return err
	}

	meta := task.Meta()
	trackerStr, _ := meta["tracker"].(string)
	online := cfg.IsOnline()

	ctx := context.Background()
	var remote *tracker.RemoteIssue
	var rel *tracker.Reference
	// sentBody 只在在线模式新建 issue 时用到：远端没把 body 回写时用它填缓存。
	sentBody := ""
	created := false

	if trackerStr == "" || !strings.Contains(trackerStr, "#") {
		// 无具体 issue（空引用或只有仓级引用）→ 创建新 issue
		body := taskBody(task, root)
		if online {
			body = remoteIssueBody(task.Title, task.Description())
		}
		remote, err = p.Platform.Create(ctx, tracker.CreateInput{Title: task.Title, Body: body})
		if err != nil {
			return fmt.Errorf("创建 issue 失败: %w", err)
		}
		sentBody, created = body, true
		rel = &tracker.Reference{Platform: cfg.Type, Owner: cfg.Owner, Project: cfg.Project, Number: remote.Number}
		if err := specrune.SetTaskMeta(taskDir, "tracker", rel.String()); err != nil {
			return err
		}
	} else {
		rel, err = tracker.ParseReference(trackerStr)
		if err != nil {
			return fmt.Errorf("meta.tracker 格式错误: %w", err)
		}
		state, reason := stateMappingFor(task.Status)
		in := tracker.UpdateInput{Title: task.Title, State: state, StateReason: reason}
		// 在线模式不传 body：issue body 就是正文权威（prd/design/implement 三节都在
		// 里面），push 把 body 换成「描述 + — via SpecRune」那一份，等于一次收尾
		// 推送就把三节正文整份抹掉。本地模式反过来——issue 是 md 的镜像，body
		// 跟着 md 走（req:external-tracker#tracker-command-surface）。
		if !online {
			in.Body = taskBody(task, root)
		}
		if cfg.Type == "azure-devops" {
			// 第一版不做状态同步（System.State 依赖 process）
			in.State = ""
			in.StateReason = ""
		}
		remote, err = p.Platform.Update(ctx, rel.Number, in)
		if err != nil {
			return fmt.Errorf("更新 issue #%d 失败: %w", rel.Number, err)
		}
	}

	if remote.URL != "" {
		if err := specrune.SetTaskField(taskDir, "pr_url", remote.URL); err != nil {
			return err
		}
	}
	// 写远端状态（只读元数据，不改本地 status）
	if remote.State != "" {
		if err := specrune.SetTaskMeta(taskDir, "tracker_remote_state", remote.State); err != nil {
			return err
		}
	}
	// 在线模式：push 的响应里就是远端当前正文，顺手写进缓存（缺失也一并补上）。
	// 不写的话，push 完 `task show`、注入、拆分闸门立刻报「缓存缺失」或假漂移。
	if online {
		cachedBody := remote.Body
		if strings.TrimSpace(cachedBody) == "" && created {
			cachedBody = sentBody
		}
		if strings.TrimSpace(cachedBody) != "" {
			if err := specrune.WriteCachedBody(root, task.DirName, cachedBody, rel.String()); err != nil {
				return fmt.Errorf("issue #%d 已同步，但写正文缓存失败: %w", remote.Number, err)
			}
		}
	}
	if flags.boolFlag("json") {
		out := map[string]any{"ok": true, "platform": cfg.Type, "number": remote.Number, "remote_state": remote.State, "tracker": rel.String(), "token_source": p.Source}
		if remote.URL != "" {
			out["pr_url"] = remote.URL
		}
		return a.printJSON(out)
	}
	if remote.URL != "" {
		a.ui().OKf("%s %s #%d（远端 %s）→ %s%s", a.ui().OkMark(), cfg.Type, remote.Number, remote.State, remote.URL, p.sourceSuffix())
	} else {
		a.ui().OKf("%s %s #%d（远端 %s）%s", a.ui().OkMark(), cfg.Type, remote.Number, remote.State, p.sourceSuffix())
	}
	return nil
}

// remoteIssueBody 是新建 issue 时的在线正文形态：prd 分节 + 需求骨架。
//
// 在线模式的正文权威在 issue 上，新号必须自带 prd 分节，否则补建出来的 issue 在
// 注入与拆分闸门里都是「空需求」（与 `task create` 建号同一形态）。
func remoteIssueBody(title, description string) string {
	return specrune.DocSectionMarker(specrune.DocPRD) + "\n" + disk.DefaultPRDContent(title, description)
}

// taskBody 生成本地模式镜像用的 issue body（任务描述 + PRD 仓库相对路径）。
// 本机绝对路径绝不写进远端 issue。
func taskBody(task *specrune.TaskInfo, root string) string {
	var b strings.Builder
	if d := task.Description(); d != "" {
		b.WriteString(d)
		b.WriteString("\n\n")
	}
	if p := task.PRDPath(); p != "" && fileExists(p) {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			rel = p
		}
		b.WriteString("PRD: `" + filepath.ToSlash(rel) + "`\n")
	}
	b.WriteString("\n— via SpecRune")
	return b.String()
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (a *App) trackerPull(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	taskRef := flags.arg(0)
	if taskRef == "" {
		return usagef("用法: specrune task tracker pull <任务>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	taskDir, err := specrune.ResolveTaskDir(taskRef, root)
	if err != nil {
		return err
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("找不到任务 %s", taskRef)
	}

	meta := task.Meta()
	trackerStr, _ := meta["tracker"].(string)
	if trackerStr == "" {
		return fmt.Errorf("任务没有关联外部 issue（meta.tracker 为空）——先运行 specrune task tracker link")
	}
	if !strings.Contains(trackerStr, "#") {
		return fmt.Errorf("任务只有仓级引用（%s），还没有具体 issue——先运行 specrune task tracker push 创建，或用 link 关联", trackerStr)
	}
	rel, err := tracker.ParseReference(trackerStr)
	if err != nil {
		return fmt.Errorf("meta.tracker 格式错误: %w", err)
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}
	source, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	p, err := a.trackerPlatform(root, cfg, source)
	if err != nil {
		return err
	}

	remote, err := p.Platform.Get(context.Background(), rel.Number)
	if err != nil {
		return fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, err)
	}
	if err := specrune.SetTaskMeta(taskDir, "tracker_remote_state", remote.State); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "platform": cfg.Type, "number": rel.Number, "remote_state": remote.State, "token_source": p.Source})
	}
	a.ui().OKf("%s %s #%d（远端 %s）%s", a.ui().OkMark(), cfg.Type, rel.Number, remote.State, p.sourceSuffix())
	return nil
}

// parsePullURL 从 PR/MR URL 解析 (platform, owner, project, number)。
//
// GitHub: https://github.com/{owner}/{repo}/pull/{number}
// GitLab: https://gitlab.com/{group}/{project}/-/merge_requests/{number}
//
// Azure DevOps 没有可用的 PR 评论端点，因此直接拒绝——报错比默默发到
// work item 上更好排查。
func parsePullURL(rawURL string) (platform, owner, project string, number int, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("URL 解析失败: %w", err)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")

	if strings.Contains(u.Path, "/-/merge_requests/") {
		head, tail, _ := strings.Cut(u.Path, "/-/merge_requests/")
		n, err := strconv.Atoi(strings.Trim(strings.TrimRight(tail, "/"), "/"))
		if err != nil {
			return "", "", "", 0, fmt.Errorf("URL 末尾不是 MR 编号: %s", rawURL)
		}
		groupPath := strings.Trim(head, "/")
		i := strings.LastIndex(groupPath, "/")
		if i < 0 {
			return "", "", "", 0, fmt.Errorf("URL 格式应为 gitlab.com/group/project/-/merge_requests/number: %s", rawURL)
		}
		return "gitlab", groupPath[:i], groupPath[i+1:], n, nil
	}

	for i, s := range segs {
		if s != "pull" || i < 2 || i+1 >= len(segs) {
			continue
		}
		// PR 路径固定在 owner/repo/pull/N：/pull/N 后面不允许还有尾巴
		// （/files 连不上是因为 N 后面挂了东西，不能当三段式认）。
		n, err := strconv.Atoi(segs[i+1])
		if err == nil && i+2 == len(segs) {
			return "github", segs[i-2], segs[i-1], n, nil
		}
	}

	if strings.Contains(u.Path, "_apis/git") || strings.Contains(strings.ToLower(u.Path), "pullrequest") {
		return "", "", "", 0, fmt.Errorf("azure devops 没有 PR 评论端点——PR 评论只能在 GitHub / GitLab 上留")
	}
	return "", "", "", 0, fmt.Errorf("无法识别的 PR/MR URL（GitHub / GitLab）: %s", rawURL)
}

// trackerLinkPR 实现 `specrune task tracker link-pr`：记下任务的 PR/MR 身份。
//
// `meta.pr_ref` 的唯一消费者是 `comment` 的落点选择（有没有 PR 可发）；
// 看板与注入都不读它。
func (a *App) trackerLinkPR(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	taskRef, rawURL := flags.arg(0), flags.arg(1)
	if taskRef == "" || rawURL == "" {
		return usagef("用法: specrune task tracker link-pr <任务> <PR URL>")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	platform, owner, project, number, err := parsePullURL(rawURL)
	if err != nil {
		return err
	}
	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}
	if cfg.Type != platform {
		return fmt.Errorf("URL 指向 %s 的 PR，但 config 配置的是 %s——请检查 external_tracker.type 或 URL", platform, cfg.Type)
	}
	if cfg.Owner != owner || cfg.Project != project {
		return fmt.Errorf("URL 指向的仓库（%s/%s）与 config 的 external_tracker（%s/%s）不一致——请检查 URL、或先按 URL 修正 external_tracker 段",
			owner, project, cfg.Owner, cfg.Project)
	}
	taskDir, err := specrune.ResolveTaskDir(taskRef, root)
	if err != nil {
		return err
	}
	rel := tracker.Reference{Platform: platform, Owner: owner, Project: project, Number: number}
	if err := specrune.SetTaskMeta(taskDir, metaPRRef, rel.String()); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "pr_ref": rel.String(), "pr_url": rawURL})
	}
	a.ui().OKf("%s meta.%s = %s", a.ui().OkMark(), metaPRRef, rel.String())
	return nil
}

// metaPRRef 是任务关联的 PR/MR 身份（与 meta.tracker 同形，但指向 PR）。
const metaPRRef = "pr_ref"

// trackerComment 实现 `specrune task tracker comment`。
//
// 落点：指定 --pr 时发 PR，指定 --issue 时发 issue，都没给时有 pr_ref 就发 PR、
// 否则发 issue。只留言，不提交 review 状态（REQUEST_CHANGES / APPROVE）——
// 用用户 token 冒充批准会把「agent 评审」记成「用户批准」。
func (a *App) trackerComment(args []string) error {
	// "pr" 是取值旗标，不能登记进 boolSet（那样 parseArgs 会跳过它的值，
	// `--pr 12` 的 12 掉进位置参数被当成文件读）。
	flags := parseArgs(args, "issue", "stdin", "list", "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	taskRef := flags.arg(0)
	if taskRef == "" {
		return usagef("用法: specrune task tracker comment <任务> [<文件>] [--pr <号码>|--issue] [--stdin] [--list] [--json]")
	}
	prNum, prSet, err := commentPRNumber(flags)
	if err != nil {
		return err
	}
	if prSet && flags.boolFlag("issue") {
		return usagef("--pr 与 --issue 互斥")
	}
	// 列评论与发评论是两条互斥路径：文件参数在这里没有意义，静默忽略会让
	// 用户以为发出去了一条。
	if flags.boolFlag("list") && flags.arg(1) != "" {
		return usagef("--list 不接受正文文件（列评论与发评论互斥）")
	}
	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	taskDir, err := specrune.ResolveTaskDir(taskRef, root)
	if err != nil {
		return err
	}
	task, err := specrune.LoadTask(taskDir)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("找不到任务 %s", taskRef)
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
	}
	ref, err := a.commentTarget(task, cfg, prNum, prSet, flags.boolFlag("issue"))
	if err != nil {
		return err
	}
	source, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	p, err := a.trackerPlatform(root, cfg, source)
	if err != nil {
		return err
	}
	ctx := context.Background()

	if flags.boolFlag("list") {
		comments, err := p.Platform.ListComments(ctx, ref)
		if err != nil {
			return fmt.Errorf("列出评论失败: %w", err)
		}
		return a.printComments(ref, comments, flags.boolFlag("json"))
	}

	body, err := a.commentBody(flags)
	if err != nil {
		return err
	}
	posted, err := p.Platform.AddComment(ctx, tracker.CommentInput{CommentRef: ref, Body: body})
	if err != nil {
		return fmt.Errorf("追加评论失败: %w", err)
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{
			"ok": true, "number": ref.Number, "pr": ref.PR, "id": posted.ID, "created_at": posted.CreatedAt.Format(time.RFC3339), "token_source": p.Source,
		})
	}
	where := "issue"
	if ref.PR {
		where = "PR"
	}
	a.ui().OKf("%s 已在 %s #%d 追加评论（id %s）%s", a.ui().OkMark(), where, ref.Number, posted.ID, p.sourceSuffix())
	return nil
}

// commentPRNumber 解析 --pr 的号码，并区分「没写」与「写了但取不到正整数」。
//
// 不能直接用 flag("pr")：它把「没写」与「写成空」折叠成 ""，于是 `--pr` 裸出现
// （漏号码）会静默退回 issue 落点——评论发到了错的位置，比报错更难发现。
// 裸出现的 `--pr` 由 parseArgs 末尾记进 bools，`flags.raw` 里没有这条。
func commentPRNumber(flags *argSet) (num int, set bool, err error) {
	raw, ok := flags.raw("pr")
	if !ok {
		if flags.boolFlag("pr") {
			return 0, true, usagef("--pr 需要正整数（--pr 后缺号码）")
		}
		return 0, false, nil
	}
	n, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil || n <= 0 {
		return 0, true, usagef("--pr 需要正整数（收到 %q）", raw)
	}
	return n, true, nil
}

// commentTarget 决定这次评论发到哪里。
//
// 优先级：显式 --pr > 显式 --issue > meta.pr_ref > meta.tracker。
// 什么都不缺就是缺关联——报错让你先 link/link-pr/push，而不是默默建个野 issue。
func (a *App) commentTarget(task *specrune.TaskInfo, cfg *tracker.Config, prNum int, prSet, issueOnly bool) (tracker.CommentRef, error) {
	if prSet {
		return tracker.CommentRef{Number: prNum, PR: true}, nil
	}
	meta := task.Meta()
	if !issueOnly {
		if prRef, _ := meta[metaPRRef].(string); prRef != "" {
			rel, err := tracker.ParseReference(prRef)
			if err != nil {
				return tracker.CommentRef{}, fmt.Errorf("meta.%s 格式错误: %w", metaPRRef, err)
			}
			// 与 link-pr 同一纪律：请求走 config 的平台与仓库，meta 里记的是哪个
			// 平台/仓库就必须一致，否则这个号码会把评论发到别处一个无关的 PR 上。
			if cfg.Type != rel.Platform || cfg.Owner != rel.Owner || cfg.Project != rel.Project {
				return tracker.CommentRef{}, fmt.Errorf("meta.%s = %s 与 config 的 external_tracker（%s:%s/%s）不一致——请重新运行 specrune task tracker link-pr <任务> <PR URL> 在正确仓库上登记",
					metaPRRef, rel.String(), cfg.Type, cfg.Owner, cfg.Project)
			}
			return tracker.CommentRef{Number: rel.Number, PR: true}, nil
		}
	}
	trackerStr, _ := meta["tracker"].(string)
	if !strings.Contains(trackerStr, "#") {
		return tracker.CommentRef{}, fmt.Errorf("任务没有关联 PR 或 issue（meta.%s / meta.tracker 都缺号码）——先运行 specrune task tracker link-pr <任务> <PR URL> 或 link/push", metaPRRef)
	}
	rel, err := tracker.ParseReference(trackerStr)
	if err != nil {
		return tracker.CommentRef{}, fmt.Errorf("meta.tracker 格式错误: %w", err)
	}
	return tracker.CommentRef{Number: rel.Number}, nil
}

// commentBody 读取评论正文：文件参数优先，其次 --stdin。空正文是用法错——
// 一次空白评论在 issue 里无法撤回，不如不发。
func (a *App) commentBody(flags *argSet) (string, error) {
	var raw []byte
	var err error
	switch {
	case flags.arg(1) != "":
		raw, err = os.ReadFile(flags.arg(1))
		if err != nil {
			return "", fmt.Errorf("读取 %s 失败: %w", flags.arg(1), err)
		}
	case flags.boolFlag("stdin"):
		if a.Stdin == nil {
			return "", usagef("--stdin 需要标准输入")
		}
		raw, err = io.ReadAll(a.Stdin)
		if err != nil {
			return "", fmt.Errorf("读取标准输入失败: %w", err)
		}
	default:
		return "", usagef("缺少评论正文：给一个文件路径或 --stdin")
	}
	body := strings.TrimSpace(string(raw))
	if body == "" {
		return "", usagef("评论正文为空——拒绝发一条空评论；确实要发请先在文件里写内容")
	}
	return body, nil
}

// commentListLimit 是 --list 默认打印的条数：评审台账一轮一条，20 条足够看全
// 当前任务的轨迹；超限时保留最新 20 条，并在开头报出被省略的较早条数（与 task list
// 的预算同形：正文只留窗口内的，省略多少明写）。
const commentListLimit = 20

func (a *App) printComments(ref tracker.CommentRef, comments []tracker.Comment, jsonMode bool) error {
	if jsonMode {
		items := make([]map[string]any, 0, len(comments))
		for _, c := range comments {
			items = append(items, map[string]any{
				"id": c.ID, "author": c.Author, "body": c.Body, "created_at": commentTimestamp(c.CreatedAt, time.RFC3339),
			})
		}
		return a.printJSON(map[string]any{"ok": true, "number": ref.Number, "pr": ref.PR, "comments": items})
	}
	where := "issue"
	if ref.PR {
		where = "PR"
	}
	if len(comments) == 0 {
		a.ui().Println(fmt.Sprintf("%s #%d 还没有评论", where, ref.Number))
		return nil
	}
	shown := comments
	omitted := 0
	if len(shown) > commentListLimit {
		omitted = len(shown) - commentListLimit
		shown = shown[omitted:]
	}
	if omitted > 0 {
		a.ui().Println(fmt.Sprintf("… 已省略更早的 %d 条（--json 拿全量）", omitted))
	}
	for _, c := range shown {
		a.ui().Println(fmt.Sprintf("#%s %s %s %s", c.ID, c.Author, commentTimestamp(c.CreatedAt, "2006-01-02 15:04"), firstLine(c.Body)))
	}
	return nil
}

// commentTimestamp 打印评论时间；零值（平台没给 created_at 或解析失败）打 `-`，
// 而不是 0001-01-01 那种看起来像真实时间的假值。文本与 --json 共用同一判据。
func commentTimestamp(t time.Time, layout string) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format(layout)
}

// firstLine 取正文首行。CRLF 与裸 \r 都算行尾——review.md 在 Windows 上常是\r\n，
// 只切 \n 会把 \r 留在行尾带进输出。
func firstLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}
	return s
}
