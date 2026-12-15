package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// 令牌来源。空值等价 auto：先 env（旧行为），再兜底本机已登录的凭据。
const (
	tokenSourceAuto = "auto"
	tokenSourceEnv  = "env"
	tokenSourceGh   = "gh"
	tokenSourceGlab = "glab"
	tokenSourceGit  = "git-credential"
	tokenSourceAz   = "az"
)

// glabOAuthGrace 与 glab 自己的 tokenGracePeriod 对齐：距过期不足这个窗口就当已过期。
const glabOAuthGrace = 5 * time.Minute

// azureDevOpsResource 是 Azure DevOps 的 Entra ID 资源 ID 固定值。
const azureDevOpsResource = "499b84ac-1321-427f-aa17-267ca6975798"

// credentialCommandTimeout 是**单次**外部命令的上限；credentialChainBudget 是整条
// 兜底链的总预算。两者分开：一条命令卡住不该白吃掉后面来源的机会，但三条全卡
// 时 task 命令也不能挂在那里等。声明为变量只为了让测试能把超时缩到毫秒级。
var (
	credentialCommandTimeout = 5 * time.Second
	credentialChainBudget    = 3 * credentialCommandTimeout
)

// tokenSourceChoices 是 --token-source 除 auto 外的合法取值，也是 auto 的兜底顺序
// （env 之外的先后）。报错文案、帮助、测试都读它，别让几处清单漂移。
var tokenSourceChoices = []string{tokenSourceEnv, tokenSourceGh, tokenSourceGlab, tokenSourceGit, tokenSourceAz}

func tokenSourceList() string {
	return strings.Join(append([]string{tokenSourceAuto}, tokenSourceChoices...), " | ")
}

// credExec 执行一条外部命令并返回 stdout。测试注入替身，生产走 execCredentialCommand。
type credExec func(ctx context.Context, stdin, name string, args ...string) (string, error)

func execCredentialCommand(ctx context.Context, stdin, name string, args ...string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, credentialCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(callCtx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	// 交互提示必须关在子进程里：git 缺凭据时直接读 /dev/tty（重定向 stdin 拦不住），
	// GCM 还会弹 GUI。在 agent / CI 里那等于永久挂起，而挂起的人看起来像
	// 「命令在思考」。关掉之后助手会立刻失败并回落到下一个来源。
	cmd.Env = append(os.Environ(), credentialEnv()...)
	// 预算只杀直接子进程是不够的：助手孙进程握着继承来的管道时，Run 会一直挂在
	// 读管道上，5 秒预算形同虚设（用 `!sleep 30` 复现过，1 秒预算挂了 120 秒）。
	// 两道闸：进程树收尾 + WaitDelay 到点后由 stdlib 关管道。
	cmd.WaitDelay = credentialWaitDelay
	prepareCredentialCommand(cmd)
	cmd.Cancel = func() error { return killCredentialTree(cmd) }
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("%s 超过 %s 未返回（%s）", name, credentialCommandTimeout, credentialStderrSummary(stderr.String()))
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			return "", fmt.Errorf("%s 退出了，但助手子进程还握着输出管道（%s 后强制关闭；%s）",
				name, credentialWaitDelay, credentialStderrSummary(stderr.String()))
		}
		return "", fmt.Errorf("%s: %w（%s）", name, err, credentialStderrSummary(stderr.String()))
	}
	return stdout.String(), nil
}

// credentialWaitDelay 是 ctx 到期后等待 I/O 关闭的上限。
//
// 与 specrune.gitWaitDelay 同一个道理：超时只杀直接子进程，孙进程握着管道时
// Wait 不会返回。WaitDelay 到期后 stdlib 强制关管道，把「挂死」变成「有界失败」。
const credentialWaitDelay = 2 * time.Second

// credentialEnv 是凭据子进程强制带上的环境：一律不许交互。
//
// 变量名按各家助手的实际读法取：git 自己看 GIT_TERMINAL_PROMPT，Git Credential
// Manager 看 GCM_INTERACTIVE / GCM_GUI_PROMPT，glab 看 GLAB_NO_PROMPT。全设上，
// 任何一个助手都闭嘴。
func credentialEnv() []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GCM_GUI_PROMPT=false",
		"GLAB_NO_PROMPT=1",
	}
}

// isSecretAssignment 判 `key=...` 形式的凭据回显（key 大小写无关）。
// authorization / x-access-token 这类别名一并当密钥：CI 生成的 URL 常用它们。
func isSecretAssignment(lower string) bool {
	key, _, ok := strings.Cut(lower, "=")
	if !ok {
		return false
	}
	switch strings.TrimSpace(key) {
	case "password", "username", "token", "access_token", "refresh_token",
		"x-access-token", "authorization":
		return true
	}
	return false
}

// redactURLUserinfo 把 URL 里的用户信息抹成 `***@`。
// 凭据助手报错时常用这形态回显整条 URL，按行首前缀抓不全；令牌当用户名
// （`https://<token>@host`）没有冒号，但同样是密钥，一并抹。
func redactURLUserinfo(line string) string {
	scheme := strings.Index(line, "://")
	if scheme < 0 {
		return line
	}
	rest := line[scheme+3:]
	end := strings.IndexAny(rest, "@/ \"'")
	if end < 0 || rest[end] != '@' {
		return line
	}
	return line[:scheme+3] + "***@" + rest[end+1:]
}

// credentialStderrSummary 把子进程 stderr 收成一行给人看的诊断。
// 凭据助手在出错时可能回显 stdin 的请求内容，形如 `password=...` 的行一律丢弃；
// 「could not read Password for ...」这类诊断句要留着——它正是排错线索。
func credentialStderrSummary(raw string) string {
	var kept []string
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "authorization:") || isSecretAssignment(lower) {
			continue
		}
		kept = append(kept, redactURLUserinfo(line))
	}
	out := strings.Join(kept, "; ")
	if r := []rune(out); len(r) > 300 {
		out = string(r[:300]) + "…"
	}
	if out == "" {
		return "无可用输出"
	}
	return out
}

// tokenSourceFlag 读 --token-source 并拒绝裸旗标。parseArgs 对「未知旗标后面紧跟旗标
// 或没有取值」会落成布尔 true，不拦就静默落到 auto——恰好是这个旗标要消灭的
// 「悄悄换来源」。同属取值旗标的 --pr 已经用同样方式拦过。
func tokenSourceFlag(flags *argSet) (string, error) {
	if flags.boolFlag("token-source") {
		return "", usagef("--token-source 需要一个取值（%s）", tokenSourceList())
	}
	return flags.flag("token-source"), nil
}

func normalizeTokenSource(raw string) (string, error) {
	source := strings.ToLower(strings.TrimSpace(raw))
	switch source {
	case "":
		return tokenSourceAuto, nil
	case tokenSourceAuto, tokenSourceEnv, tokenSourceGh, tokenSourceGlab, tokenSourceGit, tokenSourceAz:
		return source, nil
	}
	return "", fmt.Errorf("--token-source 不支持 %q（可选：%s）", raw, tokenSourceList())
}

// credentialHost 返回本机凭据该向哪个 host 取令牌。
// gh 与 git credential 认的是站点 host（github.com），不是 API host
// （api.github.com），所以自托管的 base_url 要剥掉 api. 前缀。
func credentialHost(cfg *tracker.Config) (string, error) {
	typ := cfg.Normalize().Type
	if strings.TrimSpace(cfg.BaseURL) == "" {
		switch typ {
		case "github":
			return "github.com", nil
		case "gitlab":
			return "gitlab.com", nil
		case "azure-devops":
			return "dev.azure.com", nil
		}
		return "", fmt.Errorf("未知平台类型: %s", typ)
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("external_tracker.base_url 不是合法 URL: %q", cfg.BaseURL)
	}
	host := strings.ToLower(u.Hostname())
	// GitHub 的 API host 是 api.<站点 host>，gh 与 git credential 认的是站点；
	// GitLab 的 API 与站点同 host，剥了反而会把 `api.gitlab.corp` 认错。
	if typ == "github" {
		host = strings.TrimPrefix(host, "api.")
	}
	return host, nil
}

func remoteCredentialHost(root string) string {
	name, err := specrune.DefaultRemoteName(root)
	if err != nil {
		return ""
	}
	// 原始 URL：`git remote get-url` 会把公司镜像的 insteadOf 改写带进来，
	// 拿改写后的 host 比会把「同源」判成「外发」。
	raw, err := specrune.GitRemoteURL(root, name)
	if err != nil {
		return ""
	}
	host, _, ok := splitRemoteURL(raw)
	if !ok {
		return ""
	}
	return host
}

// withRemoteRewriteNote 在「host 闸拒绝」这类主机名看不懂的错误后面补一句
// 「那主机名是 git 改写出来的」，否则用户会去查一个并不存在的配置项。
func withRemoteRewriteNote(root, reason string) string {
	note := trackerRemoteRewriteNote(root)
	if note == "" {
		return reason
	}
	return reason + "\n  " + note
}

// reuseAllowed 是防外发的闸门：base_url 一旦显式指向别处，本机已登录的凭据
// 就只能在「那个 host 与本仓库 git remote 一致」时复用。否则一条入库的
// config.yaml 就能让已 export 的令牌发往任意主机。
func reuseAllowed(cfg *tracker.Config, remoteHost string) (bool, string) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return true, ""
	}
	host, err := credentialHost(cfg)
	if err != nil {
		return false, err.Error()
	}
	if remoteHost != "" && strings.EqualFold(host, remoteHost) {
		return true, ""
	}
	shown := remoteHost
	if shown == "" {
		shown = "未知（没有可用的 git remote）"
	}
	return false, fmt.Sprintf("external_tracker.base_url 指向 %s，但本仓库 git remote 的 host 是 %s；本机凭据不会发给未验证的主机", host, shown)
}

// usableTokenSources 列出该平台可显式指定的来源，用于「不许自动兜底」时的出路提示：
// 给 GitLab 用户推 gh 只会多一次无效尝试。
func usableTokenSources(cfg tracker.Config) []string {
	platform := cfg.Normalize().Type
	var out []string
	for _, source := range tokenSourceChoices {
		if tokenSourceSupported(source, platform) == nil {
			out = append(out, source)
		}
	}
	return out
}

// tokenSourceSupported 提前把「来源不覆盖该平台」判掉，避免等用户看到
// 「gh 未安装」才发现 gh 根本不管 GitLab。
func tokenSourceSupported(source, platform string) error {
	switch source {
	case tokenSourceAuto, tokenSourceEnv, tokenSourceGit:
		return nil
	case tokenSourceGh:
		if platform != "github" {
			return fmt.Errorf("--token-source gh 只覆盖 GitHub（当前平台 %s）", platform)
		}
	case tokenSourceGlab:
		if platform != "gitlab" {
			return fmt.Errorf("--token-source glab 只覆盖 GitLab（当前平台 %s）", platform)
		}
	case tokenSourceAz:
		if platform != "azure-devops" {
			return fmt.Errorf("--token-source az 只覆盖 Azure DevOps（当前平台 %s）", platform)
		}
	}
	return nil
}

// glabToken 读取 glab 持久化的令牌。输出就是令牌本身，失败时绝不把它拼进错误。
func glabToken(ctx context.Context, run credExec, host string, record func(string, error)) (string, bool) {
	label := "glab config get token --host " + host
	out, err := run(ctx, "", "glab", "config", "get", "token", "--host", host)
	if err != nil {
		record(label, err)
		return "", false
	}
	token := strings.TrimSpace(out)
	if token == "" {
		record(label, errors.New("没有输出令牌"))
		return "", false
	}
	return token, true
}

// glabOAuthFresh 确保 OAuth 访问令牌未过期：距过期不足宽限期或无法读到过期
// 时间时，跑一条最小的 glab API 命令触发它自己的刷新与持久化。
func glabOAuthFresh(ctx context.Context, run credExec, host string, record func(string, error)) bool {
	if out, err := run(ctx, "", "glab", "config", "get", "oauth2_expiry_date", "--host", host); err == nil {
		if exp, perr := parseGlabExpiry(strings.TrimSpace(out)); perr == nil && time.Until(exp) > glabOAuthGrace {
			return true
		}
	}
	if _, err := run(ctx, "", "glab", "api", "--hostname", host, "user"); err != nil {
		record("glab api --hostname "+host+" user", err)
		return false
	}
	return true
}

func parseGlabExpiry(raw string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, time.RFC822, time.RFC822Z} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析 glab oauth2_expiry_date: %q", raw)
}

type credLink struct {
	name string
	try  func() (tracker.Credential, bool)
}

// resolveTrackerCredential 在 env 落空后依次尝试本机凭据。
// 返回的 Credential 由调用方交给 tracker.New；这里不决定鉴权头怎么写。
func resolveTrackerCredential(root string, cfg *tracker.Config, explicit string, run credExec) (tracker.Credential, error) {
	source, err := normalizeTokenSource(explicit)
	if err != nil {
		return tracker.Credential{}, err
	}
	if source == tokenSourceEnv {
		return tracker.Credential{}, fmt.Errorf("env 变量 %s 未设置（external_tracker.token_env 指向它）。请在环境里 export %s=<token> 后再试", cfg.TokenEnv, cfg.TokenEnv)
	}
	typ := cfg.Normalize().Type
	if err := tokenSourceSupported(source, typ); err != nil {
		return tracker.Credential{}, err
	}
	// az 拿的是 Entra 令牌，历史上只在云端点可用。但「云不云」由 base_url 的 host
	// 后缀推定，而云 ADO 走公司网关、内网 Server 只认 PAT，都不是 host 能裁定的：
	// 显式 --token-source az = 用户要求试一次，不拦（真裁定交给端点）；auto 链仍
	// 不白跑一趟，但跳过理由要写清是推断，并给出强制尝试的入口。
	azUsable := tracker.IsAzureCloudBaseURL(cfg.BaseURL)
	if source == tokenSourceAz && !azUsable {
		// 显式 opt-in 就放行：真裁定交给端点（401/403 带回来）。
		azUsable = true
	}
	host, err := credentialHost(cfg)
	if err != nil {
		return tracker.Credential{}, err
	}
	if source == tokenSourceAuto {
		if ok, reason := reuseAllowed(cfg, remoteCredentialHost(root)); !ok {
			return tracker.Credential{}, fmt.Errorf("%s\n  两条出路：export %s=<令牌>（env 始终直接发往 base_url），或用 --token-source %s 显式指定来源",
				withRemoteRewriteNote(root, reason), cfg.TokenEnv, strings.Join(usableTokenSources(*cfg), "|"))
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), credentialChainBudget)
	defer cancel()

	var attempts []string
	record := func(what string, err error) { attempts = append(attempts, fmt.Sprintf("%s: %v", what, err)) }

	tryGh := func() (tracker.Credential, bool) {
		out, err := run(ctx, "", "gh", "auth", "token", "--hostname", host)
		out = strings.TrimSpace(out)
		if err != nil {
			record("gh auth token --hostname "+host, err)
			return tracker.Credential{}, false
		}
		if out == "" {
			record("gh auth token --hostname "+host, errors.New("没有输出令牌"))
			return tracker.Credential{}, false
		}
		return tracker.Credential{Token: out, Scheme: tracker.SchemePAT, Source: "gh:" + host}, true
	}
	tryGlab := func() (tracker.Credential, bool) {
		token, ok := glabToken(ctx, run, host, record)
		if !ok {
			return tracker.Credential{}, false
		}
		oauthOut, oauthErr := run(ctx, "", "glab", "config", "get", "is_oauth2", "--host", host)
		if oauthErr != nil || strings.TrimSpace(oauthOut) != "true" {
			return tracker.Credential{Token: token, Scheme: tracker.SchemePAT, Source: "glab:" + host}, true
		}
		if !glabOAuthFresh(ctx, run, host, record) {
			return tracker.Credential{}, false
		}
		token, ok = glabToken(ctx, run, host, record)
		if !ok {
			return tracker.Credential{}, false
		}
		return tracker.Credential{Token: token, Scheme: tracker.SchemeOAuth, Source: "glab:" + host}, true
	}
	tryGit := func() (tracker.Credential, bool) {
		// git credential fill 从 stdin 读请求、往 stdout 写 username/password。
		out, err := run(ctx, "protocol=https\nhost="+host+"\n\n", "git", "credential", "fill")
		if err != nil {
			record("git credential fill (host="+host+")", err)
			return tracker.Credential{}, false
		}
		var token, username string
		for line := range strings.SplitSeq(out, "\n") {
			line = strings.TrimRight(line, "\r")
			if v, ok := strings.CutPrefix(line, "password="); ok {
				token = v
			}
			if v, ok := strings.CutPrefix(line, "username="); ok {
				username = v
			}
		}
		if token != "" {
			scheme := tracker.SchemePAT
			// glab 作为 git credential helper 时把 OAuth 令牌记为 username=oauth2；
			// GitLab 的 OAuth 令牌不认 PRIVATE-TOKEN，只能走 Bearer。
			if typ == "gitlab" && username == "oauth2" {
				scheme = tracker.SchemeOAuth
			}
			return tracker.Credential{Token: token, Scheme: scheme, Source: "git-credential:" + host}, true
		}
		record("git credential fill (host="+host+")", errors.New("没有 password= 字段（https 凭据未缓存）"))
		return tracker.Credential{}, false
	}
	tryAz := func() (tracker.Credential, bool) {
		out, err := run(ctx, "", "az", "account", "get-access-token", "--resource", azureDevOpsResource, "--query", "accessToken", "--output", "tsv")
		out = strings.TrimSpace(out)
		if err != nil {
			record("az account get-access-token", err)
			return tracker.Credential{}, false
		}
		if out == "" {
			record("az account get-access-token", errors.New("没有输出令牌"))
			return tracker.Credential{}, false
		}
		return tracker.Credential{Token: out, Scheme: tracker.SchemeAAD, Source: "az:" + host}, true
	}

	var chain []credLink
	azSkipped := ""
	switch typ {
	case "github":
		chain = []credLink{{tokenSourceGh, tryGh}, {tokenSourceGit, tryGit}}
	case "gitlab":
		chain = []credLink{{tokenSourceGlab, tryGlab}, {tokenSourceGit, tryGit}}
	case "azure-devops":
		// Azure 云支持 Entra 令牌，所以 git credential 之后还能兜到 az。
		chain = []credLink{{tokenSourceGit, tryGit}}
		if azUsable {
			chain = append(chain, credLink{tokenSourceAz, tryAz})
		} else {
			azSkipped = "az: 跳过（base_url 不是云域，按 host 判据推断可能只认 PAT；要强制尝试请加 --token-source az）"
		}
	}

	for _, link := range chain {
		if source != tokenSourceAuto && source != link.name {
			continue
		}
		// 链预算耗尽时如实记一笔：不然后续来源会被记成「自己失败」，
		// 用户按 attempts 排障会被带偏。
		if ctx.Err() != nil {
			record(link.name, errors.New("链预算耗尽，未执行"))
			continue
		}
		if cred, ok := link.try(); ok {
			return cred, nil
		}
	}
	if azSkipped != "" {
		attempts = append(attempts, azSkipped)
	}
	if len(attempts) == 0 {
		attempts = append(attempts, "没有可用的来源")
	}

	next := fmt.Sprintf("export %s=<token>", cfg.TokenEnv)
	switch typ {
	case "github":
		next += "，或先 gh auth login"
	case "gitlab":
		next += "，或先 glab auth login，或让 git 记住 https://" + host + " 的用户名+令牌"
	case "azure-devops":
		next += "，或 az login（Azure DevOps 云），或让 git 记住 https://" + host + " 的用户名+令牌"
	}
	return tracker.Credential{}, fmt.Errorf("无法获取 %s 的追踪令牌（--token-source %s，host=%s）：\n  - %s\n下一步：%s",
		cfg.Type, source, host, strings.Join(attempts, "\n  - "), next)
}
