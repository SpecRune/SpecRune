package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"specrune/internal/tracker"
)

// fakeCredExec 伪造外部命令：按命令名返回输出或错误，并记录调用顺序与 stdin。
type credCall struct {
	cmd   string
	stdin string
}

func fakeCredExec(t *testing.T, outs map[string]string, fails map[string]error) (credExec, *[]credCall) {
	t.Helper()
	var calls []credCall
	run := func(_ context.Context, stdin, name string, args ...string) (string, error) {
		calls = append(calls, credCall{cmd: name + " " + strings.Join(args, " "), stdin: stdin})
		if err := fails[name]; err != nil {
			return "", err
		}
		return outs[name], nil
	}
	return run, &calls
}

func callNames(calls []credCall) []string {
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.cmd)
	}
	return out
}

func githubCfg() *tracker.Config {
	return &tracker.Config{Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r", TokenEnv: "TRACKER_TEST_TOKEN"}
}

func TestResolveTrackerCredentialPrefersGh(t *testing.T) {
	run, calls := fakeCredExec(t, map[string]string{"gh": "gho_fromclitoken\n", "git": "password=fromgit\n"}, nil)
	cred, err := resolveTrackerCredential(t.TempDir(), githubCfg(), "", run)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Source != "gh:github.com" || cred.Token != "gho_fromclitoken" || cred.Scheme != tracker.SchemePAT {
		t.Errorf("unexpected credential: %+v", cred)
	}
	for _, c := range callNames(*calls) {
		if strings.HasPrefix(c, "git ") {
			t.Errorf("gh 命中后不该继续跑 git: %v", callNames(*calls))
		}
	}
}

// git credential fill 的请求必须落在正确的 host 上：写错一个换行就会静默拿到别的站点凭据。
func TestResolveTrackerCredentialGitRequestCarriesHost(t *testing.T) {
	run, calls := fakeCredExec(t,
		map[string]string{"git": "protocol=https\nhost=github.com\npassword=fromgit\n"},
		map[string]error{"gh": errors.New("gh: no token")})
	if _, err := resolveTrackerCredential(t.TempDir(), githubCfg(), "", run); err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	for _, c := range *calls {
		if strings.HasPrefix(c.cmd, "git credential fill") {
			if !strings.Contains(c.stdin, "host=github.com") || !strings.HasSuffix(c.stdin, "\n\n") {
				t.Errorf("git credential fill 的请求体不对: %q", c.stdin)
			}
			return
		}
	}
	t.Fatalf("没有调用 git credential fill: %v", callNames(*calls))
}

func TestResolveTrackerCredentialFallsBackToGit(t *testing.T) {
	run, _ := fakeCredExec(t,
		map[string]string{"git": "protocol=https\nhost=github.com\nusername=me\npassword=fromgit\n"},
		map[string]error{"gh": errors.New("gh: not found")})
	cred, err := resolveTrackerCredential(t.TempDir(), githubCfg(), "", run)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Token != "fromgit" || cred.Source != "git-credential:github.com" {
		t.Errorf("unexpected credential: %+v", cred)
	}
}

func TestResolveTrackerCredentialFallsBackToAzForAzure(t *testing.T) {
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "o", Project: "p", TokenEnv: "TRACKER_TEST_TOKEN"}
	run, _ := fakeCredExec(t,
		map[string]string{"az": "entra-token\n"},
		map[string]error{"git": errors.New("no password")})
	cred, err := resolveTrackerCredential(t.TempDir(), cfg, "", run)
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if cred.Token != "entra-token" || cred.Scheme != tracker.SchemeAAD || cred.Source != "az:dev.azure.com" {
		t.Errorf("unexpected credential: %+v", cred)
	}
}

// 兜底链全落空时，报错要逐条列出尝试过什么，并给出下一步；令牌值绝不进报错。
func TestResolveTrackerCredentialReportsEveryAttempt(t *testing.T) {
	run, _ := fakeCredExec(t, map[string]string{"git": "protocol=https\nhost=github.com\n"},
		map[string]error{"gh": errors.New("gh: not installed")})
	_, err := resolveTrackerCredential(t.TempDir(), githubCfg(), "", run)
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	for _, want := range []string{"TRACKER_TEST_TOKEN", "gh auth token", "git credential fill"} {
		if !strings.Contains(msg, want) {
			t.Errorf("报错缺少 %q: %s", want, msg)
		}
	}
}

// base_url 一旦偏离 git remote 的 host，自动兜底必须拒绝——这是防外发的闸门。
func TestReuseAllowed(t *testing.T) {
	cases := []struct {
		name       string
		baseURL    string
		remoteHost string
		want       bool
	}{
		{"默认 base_url 不受限", "", "anything.example", true},
		{"base_url 与 remote 同 host", "https://github.com", "github.com", true},
		{"自托管 base_url 与 remote 同 host", "https://ghe.example.com/api/v3", "ghe.example.com", true},
		{"base_url 与 remote 不同 host", "https://git.evil.example", "github.com", false},
		{"没有 remote 无法验证", "https://ghe.example.com/api/v3", "", false},
	}
	for _, c := range cases {
		cfg := githubCfg()
		cfg.BaseURL = c.baseURL
		got, reason := reuseAllowed(cfg, c.remoteHost)
		if got != c.want {
			t.Errorf("%s: reuseAllowed = %v, want %v（%s）", c.name, got, c.want, reason)
		}
		if !got && reason == "" {
			t.Errorf("%s: 拒绝时必须给出原因", c.name)
		}
	}
}

func TestResolveTrackerCredentialExplicitSourceSkipsGate(t *testing.T) {
	cfg := githubCfg()
	cfg.BaseURL = "https://ghe.example.com/api/v3"
	run, _ := fakeCredExec(t, map[string]string{"gh": "ghe_token\n"}, nil)
	cred, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceGh, run)
	if err != nil {
		t.Fatalf("显式来源应跳过 host 闸: %v", err)
	}
	// API base 带 /api/v3 时，向 gh 要令牌的 host 要去掉 api. 前缀后的站点 host。
	if cred.Source != "gh:ghe.example.com" {
		t.Errorf("unexpected source: %s", cred.Source)
	}
}

func TestResolveTrackerCredentialGateBlocksAutoOnForeignBaseURL(t *testing.T) {
	cfg := githubCfg()
	cfg.BaseURL = "https://ghe.example.com/api/v3"
	run, _ := fakeCredExec(t, map[string]string{"gh": "ghe_token\n"}, nil)
	_, err := resolveTrackerCredential(t.TempDir(), cfg, "", run)
	if err == nil {
		t.Fatal("base_url 与 remote 不一致时自动兜底应被拒绝")
	}
	if !strings.Contains(err.Error(), "--token-source") || !strings.Contains(err.Error(), "TRACKER_TEST_TOKEN") {
		t.Errorf("拒绝信息应给出两条出路: %v", err)
	}
}

func TestResolveTrackerCredentialRejectsSourceForWrongPlatform(t *testing.T) {
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "gitlab", Owner: "g", Project: "p", TokenEnv: "TRACKER_TEST_TOKEN"}
	run, _ := fakeCredExec(t, nil, nil)
	_, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceGh, run)
	if err == nil || !strings.Contains(err.Error(), "只覆盖 GitHub") {
		t.Errorf("gh 对 GitLab 应提前拒绝: %v", err)
	}
	cfg.Type = "github"
	if _, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceAz, run); err == nil {
		t.Error("az 对 GitHub 应提前拒绝")
	}
}

func TestNormalizeTokenSource(t *testing.T) {
	if got, err := normalizeTokenSource("  GH "); err != nil || got != tokenSourceGh {
		t.Errorf("normalize gh: %q %v", got, err)
	}
	if got, err := normalizeTokenSource(""); err != nil || got != tokenSourceAuto {
		t.Errorf("empty should be auto: %q %v", got, err)
	}
	if _, err := normalizeTokenSource("keychain"); err == nil {
		t.Error("unknown source accepted")
	}
}

// 子进程 stderr 可能回显请求内容，含 password/token 的行必须丢掉。
func TestCredentialStderrSummaryRedactsSecrets(t *testing.T) {
	raw := "fatal: could not read Password for 'https://x': terminal prompts disabled\nprotocol=https\npassword=s3cret\n"
	got := credentialStderrSummary(raw)
	if strings.Contains(got, "s3cret") {
		t.Errorf("stderr 摘要泄露了密码: %s", got)
	}
	if !strings.Contains(got, "terminal prompts disabled") {
		t.Errorf("摘要丢了有效诊断: %s", got)
	}
}

// 凭据助手常把整条 URL 回显在诊断句里，形如 `://user:pass@host`；只兜行首前缀抓不全。
func TestCredentialStderrSummaryRedactsInlineURL(t *testing.T) {
	raw := "fatal: Authentication failed for 'https://me:secret@github.com/o/r.git/'\n"
	got := credentialStderrSummary(raw)
	if strings.Contains(got, "Hunter2Embedded") {
		t.Errorf("URL 内嵌密码泄露: %s", got)
	}
	if !strings.Contains(got, "github.com/o/r.git") {
		t.Errorf("抹掉用户信息时不应破坏主机路径: %s", got)
	}
}

// credentialHost 决定向哪个 host 要凭据：默认值、自托管、api. 前缀三条分支。
func TestCredentialHost(t *testing.T) {
	cases := []struct {
		name    string
		typ     string
		baseURL string
		want    string
		wantErr bool
	}{
		{name: "github 默认", typ: "github", want: "github.com"},
		{name: "gitlab 默认", typ: "gitlab", want: "gitlab.com"},
		{name: "azure 默认", typ: "azure-devops", want: "dev.azure.com"},
		{name: "GHE 的 api host 剥前缀", typ: "github", baseURL: "https://api.github.com", want: "github.com"},
		{name: "GHE 自托管", typ: "github", baseURL: "https://ghe.example.com/api/v3", want: "ghe.example.com"},
		{name: "gitlab 的 api. 前缀不剥", typ: "gitlab", baseURL: "https://api.gitlab.corp", want: "api.gitlab.corp"},
		{name: "缺 scheme 的 base_url", typ: "github", baseURL: "ghe.example.com/api/v3", wantErr: true},
	}
	for _, c := range cases {
		cfg := &tracker.Config{Type: c.typ, BaseURL: c.baseURL}
		got, err := credentialHost(cfg)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: 期望报错，得到 %q", c.name, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: credentialHost = %q, want %q", c.name, got, c.want)
		}
	}
}

// 自托管 Azure DevOps Server 只认 PAT：auto 不该白跑一趟 az，错误里要说明为何跳过。
func TestResolveTrackerCredentialSkipsAzOnSelfHostedAzure(t *testing.T) {
	root := t.TempDir()
	addGitRemote(t, root, "https://ado.corp/tfs/DefaultCollection")
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "o", Project: "p",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: "https://ado.corp/tfs/DefaultCollection"}
	run, calls := fakeCredExec(t, nil, map[string]error{"git": errors.New("no password")})
	_, err := resolveTrackerCredential(root, cfg, "", run)
	if err == nil {
		t.Fatal("全部落空时应报错")
	}
	if !strings.Contains(err.Error(), "跳过") {
		t.Errorf("报错应说明 az 被跳过: %v", err)
	}
	for _, c := range callNames(*calls) {
		if strings.HasPrefix(c, "az ") {
			t.Errorf("自托管 Server 不该跑 az: %v", callNames(*calls))
		}
	}
}

func TestResolveTrackerCredentialRejectsExplicitAzOnSelfHosted(t *testing.T) {
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "o", Project: "p",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: "https://ado.corp/tfs/DefaultCollection"}
	run, calls := fakeCredExec(t, map[string]string{"az": "entra\n"}, nil)
	_, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceAz, run)
	if err == nil || !strings.Contains(err.Error(), "只认 PAT") {
		t.Errorf("显式 az + 自托管应直接拒绝: %v", err)
	}
	if len(*calls) != 0 {
		t.Errorf("拒绝时不该跑任何命令: %v", callNames(*calls))
	}
}

// 外层 ctx 被取消时子进程调用要立刻放弃，而不是把 5s 跑满。
func TestExecCredentialCommandHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := execCredentialCommand(ctx, "", "git", "credential", "fill"); err == nil {
		t.Fatal("已取消的 ctx 应报错")
	}
}

// 出路提示只列当前平台真能用的来源：不该给 GitLab 用户推荐 gh，
// 也不该给自托管 Azure 推荐 az。
func TestUsableTokenSources(t *testing.T) {
	cases := []struct {
		name    string
		typ     string
		baseURL string
		want    []string
	}{
		{"github", "github", "", []string{"env", "gh", "git-credential"}},
		{"gitlab", "gitlab", "", []string{"env", "git-credential"}},
		{"azure-cloud", "azure-devops", "", []string{"env", "git-credential", "az"}},
		{"azure-legacy-type", "azure", "", []string{"env", "git-credential", "az"}},
		{"azure-on-prem", "azure-devops", "https://azure.example.com/tfs", []string{"env", "git-credential"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := usableTokenSources(tracker.Config{Type: tc.typ, BaseURL: tc.baseURL})
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("usableTokenSources(%s, %s) = %v，想要 %v", tc.typ, tc.baseURL, got, tc.want)
			}
		})
	}
}

// 单次超时是**每条命令**自己的 deadline：一条挂住的助手不能占满整条链。
// 用测试二进制自己当子进程（os.Args[0] + -test.run），跨平台且不依赖 shell。
func TestCredentialCommandKillsHungCommand(t *testing.T) {
	old := credentialCommandTimeout
	credentialCommandTimeout = 200 * time.Millisecond
	t.Cleanup(func() { credentialCommandTimeout = old })

	_, err := execCredentialCommand(context.Background(), "", os.Args[0], "-test.run=TestCredentialHelperProcess", "--", "sleep")
	if err == nil || !strings.Contains(err.Error(), "未返回") {
		t.Fatalf("挂住的命令应按单次超时报错，实际: %v", err)
	}
}

// TestCredentialHelperProcess 不是用例本体：它只在本包被当作子进程调用时干活。
func TestCredentialHelperProcess(t *testing.T) {
	for i, a := range os.Args {
		if a == "--" && i+1 < len(os.Args) && os.Args[i+1] == "sleep" {
			time.Sleep(5 * time.Second)
			os.Exit(0)
		}
	}
}

// 链预算耗尽时，后面没跑成的来源要记「未执行」而不是记自己的失败：
// attempts 是排障入口，错记会把用户带去修一个没出问题的来源。
func TestResolveTrackerCredentialChainBudgetExhausted(t *testing.T) {
	old := credentialChainBudget
	credentialChainBudget = 50 * time.Millisecond
	t.Cleanup(func() { credentialChainBudget = old })

	run := func(ctx context.Context, _ string, _ string, _ ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	_, err := resolveTrackerCredential(t.TempDir(), githubCfg(), "", run)
	if err == nil {
		t.Fatal("所有来源都超时时应报错")
	}
	if !strings.Contains(err.Error(), "链预算耗尽，未执行") {
		t.Fatalf("第二个来源应记链预算耗尽，实际: %v", err)
	}
}

// env 分支是显式语义：env 落空时报「未设置」，绝不退化到本机凭据；
// 有值时原值直发（凭证文件常带换行，修剪会改掉旧行为）。
func TestTrackerPlatformExplicitEnvSource(t *testing.T) {
	root, app := initProject(t)
	writeTrackerConfig(t, root, "")
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r", TokenEnv: "TRACKER_CRED_ENV_TEST"}

	t.Setenv("TRACKER_CRED_ENV_TEST", "")
	if _, err := app.trackerPlatform(root, cfg, tokenSourceEnv); err == nil || !strings.Contains(err.Error(), "未设置") {
		t.Fatalf("env 落空应报未设置，实际: %v", err)
	}

	t.Setenv("TRACKER_CRED_ENV_TEST", " tok-with-newline\n")
	conn, err := app.trackerPlatform(root, cfg, tokenSourceEnv)
	if err != nil {
		t.Fatalf("env 有值时应直接可用: %v", err)
	}
	if conn.Source != "env:TRACKER_CRED_ENV_TEST" {
		t.Errorf("来源 = %q，想要 env:TRACKER_CRED_ENV_TEST", conn.Source)
	}
}

// warnCredentialHostMismatch 的三条分支：无 remote 也警告、异 host 警告原因、
// 同 host 静默。警告走明文 stderr——--json 的出口不允许混进 ANSI。
func TestWarnCredentialHostMismatch(t *testing.T) {
	cfg := func(baseURL string) *tracker.Config {
		return &tracker.Config{Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r", TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: baseURL}
	}
	newApp := func() (*App, *strings.Builder) {
		var stderr strings.Builder
		return &App{Version: "test", Stdout: &strings.Builder{}, Stderr: &stderr, Stdin: strings.NewReader(""), Cwd: t.TempDir()}, &stderr
	}

	t.Run("no-remote", func(t *testing.T) {
		root := t.TempDir()
		app, stderr := newApp()
		app.warnCredentialHostMismatch(root, cfg("https://ghe.example.com/api/v3"))
		msg := stderr.String()
		if !strings.Contains(msg, "没有可用的 git remote") || !strings.Contains(msg, "ghe.example.com") {
			t.Fatalf("无 remote 应警告指向，实际: %q", msg)
		}
		if strings.Contains(msg, "\x1b[") {
			t.Fatalf("警告不能带 ANSI: %q", msg)
		}
	})

	t.Run("foreign-host", func(t *testing.T) {
		root := gitRemoteFixture(t, "git@github.com:cli/cli.git")
		app, stderr := newApp()
		app.warnCredentialHostMismatch(root, cfg("https://ghe.example.com/api/v3"))
		msg := stderr.String()
		if !strings.Contains(msg, "ghe.example.com") || !strings.Contains(msg, "github.com") {
			t.Fatalf("异 host 应同时报两边，实际: %q", msg)
		}
		if strings.Contains(msg, "\x1b[") {
			t.Fatalf("警告不能带 ANSI: %q", msg)
		}
	})

	t.Run("same-host-silent", func(t *testing.T) {
		root := gitRemoteFixture(t, "git@github.com:cli/cli.git")
		app, stderr := newApp()
		app.warnCredentialHostMismatch(root, cfg("https://api.github.com"))
		if stderr.String() != "" {
			t.Fatalf("同 host 不该刷屏，实际: %q", stderr.String())
		}
	})

	t.Run("no-base-url-silent", func(t *testing.T) {
		root := gitRemoteFixture(t, "git@github.com:cli/cli.git")
		app, stderr := newApp()
		app.warnCredentialHostMismatch(root, cfg(""))
		if stderr.String() != "" {
			t.Fatalf("没有 base_url 时无需警告，实际: %q", stderr.String())
		}
	})
}

func gitRemoteFixture(t *testing.T, remote string) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", remote}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	return dir
}

// 显式来源在 CLI 层要真的被消费：裸旗标与非法取值都在入口报用法错，
// 不能悄悄落回 auto（那正是这个旗标要消灭的「静默换来源」）。
func TestTokenSourceFlagRejectsBareAndUnknown(t *testing.T) {
	_, app := initProject(t)
	if err := app.cmdTask([]string{"tracker", "init", "--no-probe", "--token-source"}); err == nil || !strings.Contains(err.Error(), "需要一个取值") {
		t.Fatalf("裸 --token-source 应报用法错，实际: %v", err)
	}
	if err := app.cmdTask([]string{"tracker", "init", "--no-probe", "--token-source", "bogus"}); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Fatalf("未知来源应报用法错，实际: %v", err)
	}
}

// 读路径不联网：给了 --token-source 必须报错指路，而不是当没看见。
func TestTaskDocReadPathRejectsTokenSource(t *testing.T) {
	_, app := initProject(t)
	if err := app.cmdTask([]string{"create", "标题", "--slug", "tsflag", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	ref := time.Now().Format("01-02") + "-tsflag"
	if err := app.cmdTask([]string{"doc", ref, "--token-source", "gh"}); err == nil || !strings.Contains(err.Error(), "只对 --refresh / --set 生效") {
		t.Fatalf("读路径应报用法错，实际: %v", err)
	}
	if err := app.cmdTask([]string{"doc", ref, "--token-source"}); err == nil || !strings.Contains(err.Error(), "需要一个取值") {
		t.Fatalf("裸旗标在读路径也应先报用法错，实际: %v", err)
	}
}
