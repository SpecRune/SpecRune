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
var trackerSubcommands = []string{"init", "link", "link-pr", "push", "pull", "adopt", "comment"}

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
	case "link-pr":
		return a.trackerLinkPR(rest)
	case "comment":
		return a.trackerComment(rest)
	}
	return usagef("未知的 tracker 子命令: %s（可用：%s）", sub, strings.Join(trackerSubcommands, " / "))
}

// trackerHelp 打印 tracker 族用法（req:cli-contract#cli-self-discovery-contract）。
// --type/--owner/--project/--token-env/--base-url 仅 init 消费；token 只从 env 读。
func (a *App) trackerHelp() {
	fmt.Fprint(a.Stdout, `tracker — 外部任务追踪平台集成
用法: specrune task tracker <子命令> [参数]

  init [任务] [--type T --owner O --project P] [--token-env VAR] [--base-url URL] [--no-probe] [--json]
  link <任务> <issue URL> [--json]
  link-pr <任务> <PR URL> [--json]
  push <任务> [--json]
  pull <任务> [--json]
  adopt <任务> [--remove] [--json]
`)
	a.trackerPRHelp()

	fmt.Fprint(a.Stdout, `
flag:
  --type <类型>       github / gitlab / azure-devops（首次配置必填）
  --owner <owner>     GitHub: owner；GitLab: group 路径；Azure: org
  --project <project> GitHub: repo；GitLab: project；Azure: project
  --token-env <VAR>   env 变量名（默认 GITHUB_TOKEN / GITLAB_TOKEN / AZURE_DEVOPS_TOKEN）
  --base-url <URL>    API base URL（默认 api.github.com / gitlab.com / dev.azure.com）
  --no-probe          写完配置段就停，不联网探测（token 缺失时也落盘；首次使用再验）
  --json              机器可读输出

token 只从 env 读（config 不落 token）；状态映射：completed→closed(completed)、canceled→closed(not_planned)、其余→open
`)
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
	flags := parseArgs(args, "json", "no-probe", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	jsonMode := flags.boolFlag("json")
	noProbe := flags.boolFlag("no-probe")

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
		// Mode 显式写 online：段里只有平台字段而没写 mode 时，TrackerMode 一律按 local 读
		// （老仓库的既有约定）。首次配置的段不写 mode，用户选了在线平台却拿到本地语义，
		// 落盘等于零效果。
		normalized := (&tracker.Config{Mode: tracker.ModeOnline, Type: typeFlag, Owner: ownerFlag, Project: projectFlag, TokenEnv: tokenEnv, BaseURL: baseURLFlag}).Normalize()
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

	// 探测。--no-probe 跳过它：setup 阶段只落「选哪种追踪」这个项目级决定，
	// token 是机器级凭证，缺它不该堵住配置写入；首次真联网时同一句话会暴露问题。
	if !noProbe {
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
	} else if !jsonMode {
		a.ui().OKf("%s 未探测连通性（--no-probe）：首次 push / pull 时会联网校验", a.ui().OkMark())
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
			"ok": true, "platform": cfg.Type, "owner": cfg.Owner, "project": cfg.Project, "probed": !noProbe,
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
	body := remoteIssueBody(title, description)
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
	// 平台没回 state 时不要写空字符串——那会让 tracker_remote_state 看起来「记过了」。
	if remote.State != "" {
		_ = specrune.SetTaskMeta(taskDir, "tracker_remote_state", remote.State)
	}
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
