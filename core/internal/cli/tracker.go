package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// trackerSubcommands 是 `specrune task tracker` 的子命令清单（usage 与一致性测试共用）。
var trackerSubcommands = []string{"init", "link", "push", "pull", "adopt"}

// cmdTracker 分发 `specrune task tracker` 子命令族。
func (a *App) cmdTracker(args []string) error {
	// 帮助令牌短路：与其它 task 子命令同形——组帮助 + 退出码 0。
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	if len(args) == 0 {
		a.trackerHelp()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "init":
		return a.trackerInit(rest)
	case "link":
		return a.trackerLink(rest)
	case "push":
		return a.trackerPush(rest)
	case "pull":
		return a.trackerPull(rest)
	case "adopt":
		return a.trackerAdopt(rest)
	}
	return usagef("未知的 tracker 子命令: %s（可用：%s）", sub, strings.Join(trackerSubcommands, " / "))
}

// trackerHelp 打印 tracker 族用法（req:cli-contract#cli-self-discovery-contract）。
// --type/--owner/--project/--token-env/--base-url 仅 init 消费；token 只从 env 读。
func (a *App) trackerHelp() {
	fmt.Fprint(a.Stdout, `tracker — 外部任务追踪平台集成
用法: specrune task tracker <子命令> [参数]

  init [任务] [--type T --owner O --project P] [--token-env VAR] [--base-url URL] [--json]
  link <任务> <issue URL> [--json]
  push <任务> [--json]
  pull <任务> [--json]
  adopt <任务> [--remove] [--json]

flag:
  --type <类型>       github / gitlab / azure-devops（首次配置必填）
  --owner <owner>     GitHub: owner；GitLab: group 路径；Azure: org
  --project <project> GitHub: repo；GitLab: project；Azure: project
  --token-env <VAR>   env 变量名（默认 GITHUB_TOKEN / GITLAB_TOKEN / AZURE_DEVOPS_TOKEN）
  --base-url <URL>    API base URL（默认 api.github.com / gitlab.com / dev.azure.com）
  --json              机器可读输出

token 只从 env 读（config 不落 token）；状态映射：completed→closed(completed)、canceled→closed(not_planned)、其余→open`)
}

// trackerLoadConfig 读取并校验 external_tracker 配置段。
func (a *App) trackerLoadConfig(root string) (*tracker.Config, error) {
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		return nil, err
	}
	t, ok := cfg.ExternalTracker()
	if !ok {
		return nil, fmt.Errorf("config.yaml 缺少 external_tracker 段——先运行 specrune task tracker init --type <type> --owner <owner> --project <project>")
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return t, nil
}

// trackerPlatform 装配 Platform。token 只从 env 读。
func (a *App) trackerPlatform(cfg *tracker.Config) (tracker.Platform, error) {
	token := os.Getenv(cfg.TokenEnv)
	if token == "" {
		return nil, fmt.Errorf("env 变量 %s 未设置（external_tracker.token_env 指向它）。请在环境里 export %s=<token> 后再试", cfg.TokenEnv, cfg.TokenEnv)
	}
	return tracker.New(*cfg, token, &http.Client{Timeout: 60 * time.Second})
}

func (a *App) trackerInit(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	jsonMode := flags.boolFlag("json")

	// 有配置旗标 → 写 external_tracker 段（首次配置）；无旗标 → 只读+探测。
	typeFlag := flags.flag("type")
	ownerFlag := flags.flag("owner")
	projectFlag := flags.flag("project")
	tokenEnvFlag := flags.flag("token-env", "token_env")
	baseURLFlag := flags.flag("base-url", "base_url")
	settingConfig := typeFlag != "" || ownerFlag != "" || projectFlag != ""
	// 用法校验在 requireRepo 之前：非仓库目录 + 缺旗标应拿到退出码 2
	// （spec/core/error-handling.md 顺序契约）。
	if settingConfig && (typeFlag == "" || ownerFlag == "" || projectFlag == "") {
		return usagef("首次配置需要 --type / --owner / --project（都要填）")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}

	var cfg *tracker.Config
	if settingConfig {
		tokenEnv := tokenEnvFlag
		if tokenEnv == "" {
			tokenEnv = tracker.DefaultTokenEnv(typeFlag)
		}
		normalized := (&tracker.Config{Type: typeFlag, Owner: ownerFlag, Project: projectFlag, TokenEnv: tokenEnv, BaseURL: baseURLFlag}).Normalize()
		cfg = &normalized
		if err := cfg.Validate(); err != nil {
			return err
		}
		if err := specrune.SetExternalTracker(root, *cfg); err != nil {
			return err
		}
		if !jsonMode {
			a.ui().OKf("%s external_tracker 已写入 %s", a.ui().OkMark(), filepath.Join(".specrune", "config.yaml"))
		}
	} else {
		cfg, err = a.trackerLoadConfig(root)
		if err != nil {
			return err
		}
	}

	// 探测。
	p, err := a.trackerPlatform(cfg)
	if err != nil {
		return err
	}
	ctx := context.Background()
	if err := p.Probe(ctx); err != nil {
		return fmt.Errorf("探测 %s 失败: %w", cfg.Type, err)
	}
	if !jsonMode {
		a.ui().OKf("%s 探测 %s:%s/%s 成功", a.ui().OkMark(), cfg.Type, cfg.Owner, cfg.Project)
	}

	// 有任务引用 → 写 meta.tracker（仓级引用）。
	taskRef := flags.arg(0)
	if taskRef != "" {
		taskDir, err := specrune.ResolveTaskDir(taskRef, root)
		if err != nil {
			return err
		}
		repoRef := tracker.RepoReference(cfg.Type, cfg.Owner, cfg.Project)
		if err := specrune.SetTaskMeta(taskDir, "tracker", repoRef.String()); err != nil {
			return err
		}
		if !jsonMode {
			a.ui().OKf("%s meta.tracker = %s", a.ui().OkMark(), repoRef.String())
		}
	}
	if flags.boolFlag("json") {
		out := map[string]any{
			"ok": true, "platform": cfg.Type, "owner": cfg.Owner, "project": cfg.Project, "probed": true,
		}
		if taskRef != "" {
			out["tracker"] = tracker.RepoReference(cfg.Type, cfg.Owner, cfg.Project).String()
		}
		return a.printJSON(out)
	}
	return nil
}

// createRemoteIssue 在线模式下建任务时立刻建 issue，写回 meta.tracker 与正文缓存。
//
// issue body 的 prd 分节直接放本地模式会写的同一份 DefaultPRDContent：两份形态
// 逐字同源，adopt 迁移前后正文不漂。
func (a *App) createRemoteIssue(root, taskDir, title, description string) (string, error) {
	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return "", err
	}
	if !cfg.IsOnline() {
		return "", fmt.Errorf("external_tracker.mode 不是 online")
	}
	p, err := a.trackerPlatform(cfg)
	if err != nil {
		return "", err
	}
	body := specrune.DocSectionMarker(specrune.DocPRD) + "\n" + specrune.DefaultPRDContent(title, description)
	remote, err := p.Create(context.Background(), tracker.CreateInput{Title: title, Body: body})
	if err != nil {
		return "", err
	}
	rel := &tracker.Reference{Platform: cfg.Type, Owner: cfg.Owner, Project: cfg.Project, Number: remote.Number}

	task, _ := specrune.LoadTask(taskDir)
	slug := filepath.Base(taskDir)
	if task != nil {
		slug = task.DirName
	}
	if err := specrune.SetTaskMeta(taskDir, "tracker", rel.String()); err != nil {
		return rel.String(), fmt.Errorf("issue #%d 已创建（%s），但写回 meta.tracker 失败: %w", remote.Number, rel.String(), err)
	}
	if remote.URL != "" {
		// 在线模式下 pr_url 就是 issue URL：看板用它做可点链接，meta.tracker 是结构化
		// 身份（平台/owner/project/号码）。两者同源，见 req:external-tracker#tracker-command-surface。
		_ = specrune.SetTaskField(taskDir, "pr_url", remote.URL)
	}
	// 远端状态也落一份：不写的话，新建的在线任务在 `task show` 里永远没有远端状态。
	_ = specrune.SetTaskMeta(taskDir, "tracker_remote_state", remote.State)
	// 缓存用远端回来的 body：平台可能改写正文（换行、模板），缓存必须与远端一致，
	// 否则第一次 --refresh 就报一份假漂移。远端没回 body 时才用我们发出去的那份。
	cachedBody := remote.Body
	if strings.TrimSpace(cachedBody) == "" {
		cachedBody = body
	}
	if err := specrune.WriteCachedBody(root, slug, cachedBody, rel.String()); err != nil {
		return rel.String(), fmt.Errorf("issue #%d 已创建，但写正文缓存失败: %w", remote.Number, err)
	}
	return rel.String(), nil
}

// parseIssueURL 从 URL 解析 (platform, owner, project, number)。
//
// GitHub: https://github.com/{owner}/{repo}/issues/{number}
// GitLab: https://gitlab.com/{group}/{project}/-/issues/{number}
// Azure:  https://dev.azure.com/{org}/{project}/_workitems/edit/{id}
func parseIssueURL(rawURL string) (platform, owner, project string, number int, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("URL 解析失败: %w", err)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	host := strings.ToLower(u.Hostname())

	// Azure DevOps
	if strings.Contains(u.Path, "/_workitems/edit/") {
		head, tail, ok := strings.Cut(u.Path, "/_workitems/edit/")
		if !ok {
			return "", "", "", 0, fmt.Errorf("URL 缺少 _workitems/edit/: %s", rawURL)
		}
		tail = strings.Trim(tail, "/")
		id, err := strconv.Atoi(tail)
		if err != nil {
			return "", "", "", 0, fmt.Errorf("URL 末尾不是 work item id: %s", rawURL)
		}
		headSegs := strings.Split(strings.Trim(head, "/"), "/")
		if len(headSegs) < 2 {
			return "", "", "", 0, fmt.Errorf("URL 格式应为 /org/project/_workitems/edit/id: %s", rawURL)
		}
		// 从尾部两段取 org/project：head 可能是 "org/project" 或更深（自托管多级路径）
		org, proj := headSegs[len(headSegs)-2], headSegs[len(headSegs)-1]
		return "azure-devops", org, proj, id, nil
	}

	// GitHub
	if strings.Contains(host, "github.com") || strings.Contains(host, "github.dev") {
		// /owner/repo/issues/number
		if len(segs) >= 4 && segs[len(segs)-2] == "issues" {
			n, err := strconv.Atoi(segs[len(segs)-1])
			if err != nil {
				return "", "", "", 0, fmt.Errorf("URL 末尾不是 issue 编号: %s", rawURL)
			}
			return "github", segs[len(segs)-4], segs[len(segs)-3], n, nil
		}
		return "", "", "", 0, fmt.Errorf("URL 格式应为 github.com/owner/repo/issues/number: %s", rawURL)
	}

	// GitLab
	if strings.Contains(u.Path, "/-/issues/") {
		head, tail, ok := strings.Cut(u.Path, "/-/issues/")
		if !ok {
			return "", "", "", 0, fmt.Errorf("URL 缺少 /-/issues/: %s", rawURL)
		}
		n, err := strconv.Atoi(strings.Trim(strings.TrimRight(tail, "/"), "/"))
		if err != nil {
			return "", "", "", 0, fmt.Errorf("URL 末尾不是 issue 编号: %s", rawURL)
		}
		head = strings.Trim(head, "/")
		if head == "" {
			return "", "", "", 0, fmt.Errorf("URL 缺少 group/project: %s", rawURL)
		}
		// head = group/subgroup/project —— owner 是 group 路径，project 是单段
		// （与 config 的 owner=group / project=单段 对齐；API 端拼回 full path）。
		i := strings.LastIndex(head, "/")
		if i < 0 {
			return "", "", "", 0, fmt.Errorf("URL 格式应为 gitlab.com/group/project/-/issues/number: %s", rawURL)
		}
		owner, project = head[:i], head[i+1:]
		return "gitlab", owner, project, n, nil
	}

	return "", "", "", 0, fmt.Errorf("无法识别的 issue URL（GitHub / GitLab / Azure DevOps）: %s", rawURL)
}

// trackerLink 实现 `specrune task tracker link`。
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

	platform, owner, project, number, err := parseIssueURL(rawURL)
	if err != nil {
		return err
	}

	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return err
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

// stateMappingFor 按本地状态返回 (state, stateReason)。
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

// trackerPush 实现 `specrune task tracker push`。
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
	p, err := a.trackerPlatform(cfg)
	if err != nil {
		return err
	}

	meta := task.Meta()
	trackerStr, _ := meta["tracker"].(string)

	// body = 任务描述 + PRD 仓库相对路径
	body := taskBody(task, root)

	ctx := context.Background()
	var remote *tracker.RemoteIssue
	var rel *tracker.Reference

	if trackerStr == "" || !strings.Contains(trackerStr, "#") {
		// 无具体 issue（空引用或只有仓级引用）→ 创建新 issue
		remote, err = p.Create(ctx, tracker.CreateInput{Title: task.Title, Body: body})
		if err != nil {
			return fmt.Errorf("创建 issue 失败: %w", err)
		}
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
		in := tracker.UpdateInput{Title: task.Title, Body: body, State: state, StateReason: reason}
		if cfg.Type == "azure-devops" {
			// 第一版不做状态同步（System.State 依赖 process）
			in.State = ""
			in.StateReason = ""
		}
		remote, err = p.Update(ctx, rel.Number, in)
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
	if flags.boolFlag("json") {
		out := map[string]any{"ok": true, "platform": cfg.Type, "number": remote.Number, "remote_state": remote.State, "tracker": rel.String()}
		if remote.URL != "" {
			out["pr_url"] = remote.URL
		}
		return a.printJSON(out)
	}
	if remote.URL != "" {
		a.ui().OKf("%s %s #%d（远端 %s）→ %s", a.ui().OkMark(), cfg.Type, remote.Number, remote.State, remote.URL)
	} else {
		a.ui().OKf("%s %s #%d（远端 %s）", a.ui().OkMark(), cfg.Type, remote.Number, remote.State)
	}
	return nil
}

// taskBody 生成 issue body（任务描述 + PRD 仓库相对路径）。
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

// trackerPull 实现 `specrune task tracker pull`。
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
	p, err := a.trackerPlatform(cfg)
	if err != nil {
		return err
	}

	remote, err := p.Get(context.Background(), rel.Number)
	if err != nil {
		return fmt.Errorf("读取 issue #%d 失败: %w", rel.Number, err)
	}
	if err := specrune.SetTaskMeta(taskDir, "tracker_remote_state", remote.State); err != nil {
		return err
	}
	if flags.boolFlag("json") {
		return a.printJSON(map[string]any{"ok": true, "platform": cfg.Type, "number": rel.Number, "remote_state": remote.State})
	}
	a.ui().OKf("%s %s #%d（远端 %s）", a.ui().OkMark(), cfg.Type, rel.Number, remote.State)
	return nil
}
