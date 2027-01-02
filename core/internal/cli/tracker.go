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

	"specrune/internal/config"
	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// trackerSubcommands 是 `specrune task tracker` 的子命令清单（usage 与一致性测试共用）。
var trackerSubcommands = []string{"init", "link", "link-pr", "push", "pull", "adopt", "comment"}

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

  init [任务] [--type T --owner O --project P] [--token-env VAR] [--base-url URL] [--work-item-type T] [--no-probe] [--token-source S] [--json]
  link <任务> <issue URL> [--json]
  link-pr <任务> <PR URL> [--json]
  push <任务> [--token-source S] [--json]
  pull <任务> [--token-source S] [--json]
  adopt <任务> [--remove] [--token-source S] [--json]
`)
	a.trackerPRHelp()

	fmt.Fprint(a.Stdout, `
flag:
  --type <类型>       github / gitlab / azure-devops（首次配置必填）
  --owner <owner>     GitHub: owner；GitLab: group 路径；Azure: org
  --project <project> GitHub: repo；GitLab: project；Azure: project
  --token-env <VAR>   env 变量名（默认 GITHUB_TOKEN / GITLAB_TOKEN / AZURE_DEVOPS_TOKEN）
  --base-url <URL>    API base URL（默认 api.github.com / gitlab.com / dev.azure.com）
                      自托管 Azure DevOps 写到 collection 之前（如 https://tfs.corp/tfs）
  --work-item-type <T> Azure DevOps 建单工单类型（缺省 Task，如 'User Story'）
  --no-probe          写完配置段就停，不联网探测（token 缺失时也落盘；首次使用再验）
  --token-source <S>  令牌来源：auto（默认）/ env / gh / glab / git-credential / az
                      缺省先读 env，落空后兜底本机已登录凭据；显式指定会跳过 host 闸
                      az 对非云 base_url（公司网关 / 内网 Server）只在显式指定时真的尝试
  --json              机器可读输出

token 从 env 或本机已登录的凭据（gh / glab / git credential / az）来，config 只存变量名、不落 token；
base_url 一旦偏离默认，自动兜底的凭据只在它与 git remote 同 host 时复用，避免令牌外发。
状态映射：completed→closed(completed)、canceled→closed(not_planned)、其余→open
`)
}

func (a *App) trackerLoadConfig(root string) (*tracker.Config, error) {
	cfg, err := config.LoadConfig(root)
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

// trackerConn 是一次命令里的平台连接：客户端 + 令牌来源（仅供展示，不含令牌值）。
type trackerConn struct {
	Platform tracker.Platform
	Source   string
}

// sourceSuffix 只在来源不是 env 时补一句：env 是历史默认路径，不值得每次刷屏。
func (c trackerConn) sourceSuffix() string {
	if c.Source == "" || strings.HasPrefix(c.Source, "env:") {
		return ""
	}
	return "（令牌来源: " + c.Source + "）"
}

// trackerPlatform 装配 Platform。env 是唯一的历史入口，且优先级不变；
// env 落空时按 --token-source 兜底本机已登录的凭据（gh / glab / git credential / az）。
// 令牌永远不读 config.yaml。
func (a *App) trackerPlatform(root string, cfg *tracker.Config, explicitSource string) (trackerConn, error) {
	source, err := normalizeTokenSource(explicitSource)
	if err != nil {
		return trackerConn{}, err
	}
	// 显式要 az 但 base_url 不是云域：host 后缀只是「是不是云」的推断，云 ADO
	// 走公司网关、内网实例只能走 PAT，都不是 host 能裁定的。不拦，但得说清楚
	// 失败时回来的是什么（端点 401/403），否则用户会以为又踩了一次「静默跳过」。
	if source == tokenSourceAz {
		a.warnAADOffCloud(cfg)
	}
	if source == tokenSourceAuto || source == tokenSourceEnv {
		// 旧行为：env 原值直发（凭证文件带换行是常见的）；修剪只用来判空。
		rawToken := os.Getenv(cfg.TokenEnv)
		if strings.TrimSpace(rawToken) != "" {
			a.warnCredentialHostMismatch(root, cfg)
			conn, err := newTrackerConn(cfg, tracker.Credential{Token: rawToken, Scheme: tracker.SchemePAT, Source: "env:" + cfg.TokenEnv})
			if err == nil {
				return conn, nil
			}
			if source == tokenSourceEnv {
				return trackerConn{}, err
			}
		}
		if source == tokenSourceEnv {
			return trackerConn{}, fmt.Errorf("env 变量 %s 未设置（external_tracker.token_env 指向它）。请在环境里 export %s=<token> 后再试", cfg.TokenEnv, cfg.TokenEnv)
		}
	}
	cred, err := resolveTrackerCredential(root, cfg, source, execCredentialCommand)
	if err != nil {
		return trackerConn{}, err
	}
	return newTrackerConn(cfg, cred)
}

func newTrackerConn(cfg *tracker.Config, cred tracker.Credential) (trackerConn, error) {
	p, err := tracker.New(*cfg, cred, &http.Client{Timeout: 60 * time.Second})
	if err != nil {
		return trackerConn{}, err
	}
	return trackerConn{Platform: p, Source: cred.Source}, nil
}

// warnCredentialHostMismatch 在 env 令牌会发往 base_url 指定的主机时提醒一句。
// env 路径保持「用户显式导出即信任」，不做拦截；自动兜底才有硬闸。
// 提醒走明文 stderr（不经样式层）：--json 的机器可读出口不允许混入 ANSI。
func (a *App) warnCredentialHostMismatch(root string, cfg *tracker.Config) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return
	}
	host, err := credentialHost(cfg)
	if err != nil {
		return
	}
	remote := remoteCredentialHost(root)
	var msg string
	switch {
	case remote == "":
		msg = fmt.Sprintf("external_tracker.base_url 指向 %s，但本仓库没有可用的 git remote，无法确认它与仓库同源；%s 中的令牌会发往 base_url 指定的主机",
			host, cfg.TokenEnv)
	case !strings.EqualFold(host, remote):
		msg = fmt.Sprintf("external_tracker.base_url 指向 %s，本仓库 git remote 是 %s；%s 中的令牌会发往 base_url 指定的主机",
			host, remote, cfg.TokenEnv)
	default:
		return
	}
	if note := trackerRemoteRewriteNote(root); note != "" {
		msg += "（" + note + "）"
	}
	fmt.Fprintf(a.Stderr, "! %s\n", msg) //nolint:errcheck // CLI 打印失败无补救动作
}

// warnAADOffCloud 在「显式用 az 但 base_url 不是云域」时提醒一句。
//
// 不拦：host 后缀是推断不是事实（云 ADO 也可以走公司网关），说明白了把裁定
// 交给端点；提醒走明文 stderr，--json 载荷不被污染。
func (a *App) warnAADOffCloud(cfg *tracker.Config) {
	if cfg.Normalize().Type != "azure-devops" || tracker.IsAzureCloudBaseURL(cfg.BaseURL) {
		return
	}
	fmt.Fprintf(a.Stderr, "! base_url %q 不是 Azure DevOps 云域：Entra（az）令牌只在云端点被接受，被拒绝时会以 401/403 回报；内网 Server 请用 PAT（export %s=<PAT>）\n",
		cfg.BaseURL, cfg.TokenEnv) //nolint:errcheck // CLI 打印失败无补救动作
}

func (a *App) trackerInit(args []string) error {
	flags := parseArgs(args, "json", "no-probe", "help", "h")
	if a.taskHelpShortCircuit(flags) {
		return nil
	}
	jsonMode := flags.boolFlag("json")
	noProbe := flags.boolFlag("no-probe")
	// 取值先校验：--no-probe 不调 trackerPlatform，非法来源不该静默通过。
	tokenSource, err := tokenSourceFlag(flags)
	if err != nil {
		return err
	}
	if _, err := normalizeTokenSource(tokenSource); err != nil {
		return err
	}

	// 有配置旗标 → 写 external_tracker 段（首次配置）；无旗标 → 只读+探测。
	typeFlag := flags.flag("type")
	ownerFlag := flags.flag("owner")
	projectFlag := flags.flag("project")
	tokenEnvFlag := flags.flag("token-env", "token_env")
	baseURLFlag := flags.flag("base-url", "base_url")
	workItemTypeFlag := strings.TrimSpace(flags.flag("work-item-type", "work_item_type"))
	settingConfig := typeFlag != "" || ownerFlag != "" || projectFlag != "" || workItemTypeFlag != ""
	// 用法校验在 requireRepo 之前：非仓库目录 + 缺旗标应拿到退出码 2
	// （spec/core/error-handling.md 顺序契约）。
	if settingConfig && (typeFlag == "" || ownerFlag == "" || projectFlag == "") {
		return usagef("首次配置需要 --type / --owner / --project（都要填）")
	}

	root, err := a.requireRepo(flags)
	if err != nil {
		return err
	}
	// 改写规则是配置里的事实，不是错误：一句话说清楚，否则后面的 host 报错
	// （或不再报错）看起来都莫名其妙。
	if !jsonMode {
		if note := trackerRemoteRewriteNote(root); note != "" {
			a.ui().Println(a.ui().Muted("注意: " + note))
		}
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
		normalized := (&tracker.Config{Mode: tracker.ModeOnline, Type: typeFlag, Owner: ownerFlag, Project: projectFlag, TokenEnv: tokenEnv, BaseURL: baseURLFlag, WorkItemType: workItemTypeFlag}).Normalize()
		cfg = &normalized
		if err := cfg.Validate(); err != nil {
			return err
		}
		if err := config.SetExternalTracker(root, *cfg); err != nil {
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
	var conn trackerConn
	if !noProbe {
		conn, err = a.trackerPlatform(root, cfg, tokenSource)
		if err != nil {
			return err
		}
		ctx := context.Background()
		if err := conn.Platform.Probe(ctx); err != nil {
			return fmt.Errorf("探测 %s 失败: %w", cfg.Type, err)
		}
		if !jsonMode {
			a.ui().OKf("%s 探测 %s:%s/%s 成功%s", a.ui().OkMark(), cfg.Type, cfg.Owner, cfg.Project, conn.sourceSuffix())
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
		if !noProbe {
			out["token_source"] = conn.Source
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
func (a *App) createRemoteIssue(root, taskDir, title, description, source string) (string, string, error) {
	cfg, err := a.trackerLoadConfig(root)
	if err != nil {
		return "", "", err
	}
	if !cfg.IsOnline() {
		return "", "", fmt.Errorf("external_tracker.mode 不是 online")
	}
	p, err := a.trackerPlatform(root, cfg, source)
	if err != nil {
		return "", "", err
	}
	body := remoteIssueBody(title, description)
	remote, err := p.Platform.Create(context.Background(), tracker.CreateInput{Title: title, Body: body})
	if err != nil {
		return "", "", err
	}
	rel := &tracker.Reference{Platform: cfg.Type, Owner: cfg.Owner, Project: cfg.Project, Number: remote.Number}

	task, _ := specrune.LoadTask(taskDir)
	slug := filepath.Base(taskDir)
	if task != nil {
		slug = task.DirName
	}
	if err := specrune.SetTaskMeta(taskDir, "tracker", rel.String()); err != nil {
		return rel.String(), p.Source, fmt.Errorf("issue #%d 已创建（%s），但写回 meta.tracker 失败: %w", remote.Number, rel.String(), err)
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
		return rel.String(), p.Source, fmt.Errorf("issue #%d 已创建，但写正文缓存失败: %w", remote.Number, err)
	}
	return rel.String(), p.Source, nil
}

// azureSite 是 config 对应的站点三件套：scheme、host、base_url 里的路径前缀。
// 空 base_url 就是 SaaS 云（`dev.azure.com`）。
func azureSite(cfg *tracker.Config) (scheme, host, basePath string) {
	raw := strings.TrimSpace(cfg.BaseURL)
	if raw == "" {
		return "https", "dev.azure.com", ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", "", ""
	}
	scheme = strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	return scheme, strings.ToLower(u.Hostname()), strings.Trim(u.Path, "/")
}

// splitPathSegments 把路径拆成非空段（首尾斜杠与重复斜杠都吃掉）。
func splitPathSegments(p string) []string {
	var out []string
	for seg := range strings.SplitSeq(p, "/") {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

// parseADOWorkItemURL 把 Azure DevOps 的 work item URL 解成 (owner, project, number)。
//
// 判据来自 config，不是 URL：`/tfs/{project}/…` 与 `/{collection}/{project}/…` 同形，
// 哪一段是 collection 只有 base_url/owner 知道（把 `tfs` 当 org 会拼出一条打到别处的
// 路径）。先核 host 同源，再剥掉 base_url 的路径前缀，剩下的段必须正好是
// `[{owner}/]{project}`——旧域名的 owner 在主机名里，路径里只有 project。
func parseADOWorkItemURL(rawURL string, cfg *tracker.Config) (owner, project string, number int, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", 0, fmt.Errorf("URL 解析失败: %w", err)
	}
	scheme, host, basePath := azureSite(cfg)
	if host == "" {
		return "", "", 0, fmt.Errorf("external_tracker.base_url %q 不是合法 URL", cfg.BaseURL)
	}
	if got := strings.ToLower(u.Hostname()); got != host {
		return "", "", 0, fmt.Errorf("URL 的主机 %s 与 external_tracker 的 %s 不一致——请检查 URL、或按 URL 修正 external_tracker 段", got, host)
	}
	head, tail, ok := strings.Cut(u.Path, "/_workitems/edit/")
	if !ok {
		return "", "", 0, fmt.Errorf("URL 缺少 _workitems/edit/: %s", rawURL)
	}
	id, convErr := strconv.Atoi(strings.Trim(tail, "/"))
	if convErr != nil {
		return "", "", 0, fmt.Errorf("URL 末尾不是 work item id: %s", rawURL)
	}

	segs := splitPathSegments(head)
	prefix := splitPathSegments(basePath)
	if len(prefix) > 0 {
		if len(segs) < len(prefix) || !strings.EqualFold(strings.Join(segs[:len(prefix)], "/"), strings.Join(prefix, "/")) {
			return "", "", 0, fmt.Errorf("URL 路径 %s 不以 external_tracker.base_url 的路径 /%s 开头——请检查两者", head, strings.Join(prefix, "/"))
		}
		segs = segs[len(prefix):]
	}

	want := []string{cfg.Owner, cfg.Project}
	if tracker.AzureOrgInHost(cfg.BaseURL) {
		want = []string{cfg.Project}
	}
	matched := len(segs) == len(want)
	for i := 0; matched && i < len(want); i++ {
		matched = strings.EqualFold(segs[i], want[i])
	}
	if !matched {
		return "", "", 0, fmt.Errorf("URL 与 external_tracker 不一致：按当前配置期望 %s（收到 %s）",
			expectedADOWorkItemURL(scheme, host, basePath, cfg), rawURL)
	}
	return cfg.Owner, cfg.Project, id, nil
}

// expectedADOWorkItemURL 拼一条「按当前 config 长什么样」的示例，让报错能直接对照。
func expectedADOWorkItemURL(scheme, host, basePath string, cfg *tracker.Config) string {
	parts := []string{scheme + "://" + host}
	if basePath != "" {
		parts = append(parts, basePath)
	}
	if !tracker.AzureOrgInHost(cfg.BaseURL) {
		parts = append(parts, cfg.Owner)
	}
	parts = append(parts, cfg.Project, "_workitems", "edit", "{id}")
	return strings.Join(parts, "/")
}

// parseIssueURL 从 URL 解析 (platform, owner, project, number)。
//
// GitHub: https://github.com/{owner}/{repo}/issues/{number}
// GitLab: https://gitlab.com/{group}/{project}/-/issues/{number}
//
// Azure DevOps 不在这里：`/tfs/{project}/…` 与 `/{collection}/{project}/…` 同形，
// 哪段是 collection 只能由 config 裁定，见 parseADOWorkItemURL。
func parseIssueURL(rawURL string) (platform, owner, project string, number int, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("URL 解析失败: %w", err)
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	host := strings.ToLower(u.Hostname())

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
