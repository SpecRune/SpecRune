package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"specrune/internal/tracker"
)

type credCall struct {
	cmd   string
	stdin string
}

// fakeCredExec 伪造外部命令：按命令名返回输出或错误，并记录调用顺序与 stdin。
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

// 显式要 az 时不再拿 host 后缀拒人：云 ADO 走公司网关时那个判据就是错的。
// 用户的显式指定优先，裁定交给端点（401/403 带回来）。
func TestResolveTrackerCredentialAllowsExplicitAzOnSelfHosted(t *testing.T) {
	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "o", Project: "p",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: "https://ado.corp/tfs/DefaultCollection"}
	run, calls := fakeCredExec(t, map[string]string{"az": "entra\n"}, nil)
	cred, err := resolveTrackerCredential(t.TempDir(), cfg, tokenSourceAz, run)
	if err != nil {
		t.Fatalf("显式 az 应真的去取令牌，实际: %v", err)
	}
	if cred.Scheme != tracker.SchemeAAD || !strings.HasPrefix(cred.Source, "az:") {
		t.Errorf("应拿到 AAD 令牌，实际: %+v", cred)
	}
	if len(*calls) != 1 || !strings.HasPrefix(callNames(*calls)[0], "az ") {
		t.Errorf("应只跑一条 az 命令，实际: %v", callNames(*calls))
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

// 出路提示只列当前平台真能用的来源：不该给 GitLab 用户推荐 gh。
// az 对 Azure 总是可显式指定的（host 后缀不裁定能不能用）。
func TestUsableTokenSources(t *testing.T) {
	cases := []struct {
		name    string
		typ     string
		baseURL string
		want    []string
	}{
		{"github", "github", "", []string{"env", "gh", "git-credential"}},
		{"gitlab", "gitlab", "", []string{"env", "glab", "git-credential"}},
		{"azure-cloud", "azure-devops", "", []string{"env", "git-credential", "az"}},
		{"azure-legacy-type", "azure", "", []string{"env", "git-credential", "az"}},
		{"azure-on-prem", "azure-devops", "https://azure.example.com/tfs", []string{"env", "git-credential", "az"}},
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
//
//   - sleep：挂住，验预算到期
//   - orphan：拉起一个握着 stdout 的孙进程后立刻退出，验 WaitDelay
//   - env：把凭据子进程的环境变量打一行，验交互提示被关掉
func TestCredentialHelperProcess(t *testing.T) {
	mode := ""
	for i, a := range os.Args {
		if a == "--" && i+1 < len(os.Args) {
			mode = os.Args[i+1]
			break
		}
	}
	switch mode {
	case "sleep":
		time.Sleep(5 * time.Second)
		os.Exit(0)
	case "orphan":
		// 孙进程继承环境与 stdout：父进程退出后它仍握着管道。
		child := exec.Command(os.Args[0], "-test.run=TestCredentialHelperProcess", "--", "sleep")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			t.Fatalf("spawn grandchild: %v", err)
		}
		os.Exit(0)
	case "env":
		// 不用 os.Getenv：环境变量读取要在 cli-contract#env-contract-table 登记，
		// 这里只是把子进程实际拿到的环境打出来（本表只登记 CLI 真正消费的变量）。
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "GIT_TERMINAL_PROMPT=") || strings.HasPrefix(kv, "GCM_INTERACTIVE=") || strings.HasPrefix(kv, "GLAB_NO_PROMPT=") {
				fmt.Println(kv)
			}
		}
		os.Exit(0)
	}
}

// 孙进程握着 stdout 时，Run 不能无限挂在读管道上：1s 预算下必须有界返回。
func TestExecCredentialCommandBoundsOrphanedPipe(t *testing.T) {
	oldTimeout := credentialCommandTimeout
	credentialCommandTimeout = 1 * time.Second
	t.Cleanup(func() { credentialCommandTimeout = oldTimeout })

	start := time.Now()
	_, err := execCredentialCommand(context.Background(), "", os.Args[0], "-test.run=TestCredentialHelperProcess", "--", "orphan")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("孤儿管道应报错，而不是当成正常输出")
	}
	if limit := credentialCommandTimeout + credentialWaitDelay + 5*time.Second; elapsed > limit {
		t.Fatalf("应在 %s 内返回，实际 %s——超时挂在孤儿管道上", limit, elapsed)
	}
}

// 凭据子进程一律不许交互：git 会直接读 /dev/tty，重定向 stdin 拦不住；
// GCM 则会弹 GUI。子进程环境里这三个变量必须显式关掉。
func TestExecCredentialCommandDisablesPrompts(t *testing.T) {
	out, err := execCredentialCommand(context.Background(), "", os.Args[0], "-test.run=TestCredentialHelperProcess", "--", "env")
	if err != nil {
		t.Fatalf("env 子进程应成功: %v", err)
	}
	if !strings.Contains(out, "GIT_TERMINAL_PROMPT=0") || !strings.Contains(out, "GCM_INTERACTIVE=never") || !strings.Contains(out, "GLAB_NO_PROMPT=1") {
		t.Fatalf("凭据子进程必须关掉交互提示，实际环境: %q", out)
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

// 宿主闸要比对的是仓库真在哪个平台，而不是 git 用来连的地址。
//
// 公司环境用 `url.<base>.insteadOf` 把 dev.azure.com 指到本机镜像时，`git remote
// get-url` 给出 127.0.0.1：拿它比会把「同源」判成「外发」，把已经登录的凭据拦在
// 外面（用户看到的是一句莫名其妙的话）。
func TestResolveTrackerCredentialGateUsesCanonicalHost(t *testing.T) {
	root := t.TempDir()
	addGitRemote(t, root, "https://dev.azure.com/org/proj/_git/repo")
	setGitConfig(t, root, "url.http://127.0.0.1:8081/.insteadOf", "https://dev.azure.com/")

	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "org", Project: "proj",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: "https://dev.azure.com"}
	run, calls := fakeCredExec(t, map[string]string{"git": "username=x\npassword=tok\n"}, nil)
	cred, err := resolveTrackerCredential(root, cfg, "", run)
	if err != nil {
		t.Fatalf("同源仓库不该被宿主闸拦下: %v", err)
	}
	if cred.Token != "tok" {
		t.Errorf("令牌 = %q", cred.Token)
	}
	// 向谁要凭据也必须是原 host：问 127.0.0.1 要 dev.azure.com 的密码本就没意义。
	if len(*calls) != 1 || !strings.Contains((*calls)[0].stdin, "host=dev.azure.com") {
		t.Fatalf("git credential 应针对 dev.azure.com，实际: %+v", *calls)
	}
}

// 闸拒绝时把「这个主机名是 insteadOf 改出来的」一起说清楚：
// 否则用户会去 .git/config 里找一个并不存在的 remote 配置。
func TestReuseGateErrorExplainsInsteadOfRewrite(t *testing.T) {
	root := t.TempDir()
	addGitRemote(t, root, "https://dev.azure.com/org/proj/_git/repo")
	setGitConfig(t, root, "url.http://127.0.0.1:8081/.insteadOf", "https://dev.azure.com/")

	cfg := &tracker.Config{Mode: tracker.ModeOnline, Type: "azure-devops", Owner: "org", Project: "proj",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: "https://contoso.visualstudio.com"}
	run, _ := fakeCredExec(t, nil, nil)
	_, err := resolveTrackerCredential(root, cfg, "", run)
	if err == nil {
		t.Fatal("异源 base_url 应被宿主闸拦下")
	}
	if !strings.Contains(err.Error(), "insteadOf") {
		t.Fatalf("错误应点明 remote 被 insteadOf 改写，实际: %v", err)
	}
}

// 显式 az + 非云 base_url：不拦，但要在 stderr 说清失败时的回包形态
// （否则用户会以为又踩了一次「静默跳过」）；云域与其它平台不刷屏。
// 警告走明文 stderr：--json 出口连 ANSI 都不允许有。
func TestWarnAADOffCloud(t *testing.T) {
	cfg := func(typ, baseURL string) *tracker.Config {
		return &tracker.Config{Mode: tracker.ModeOnline, Type: typ, Owner: "o", Project: "p", TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: baseURL}
	}
	cases := []struct {
		name    string
		typ     string
		baseURL string
		want    bool
	}{
		{"自托管 azure", "azure-devops", "https://ado.corp/tfs/DefaultCollection", true},
		{"云 azure（空 base_url）", "azure-devops", "", false},
		{"旧域域名", "azure-devops", "https://org.visualstudio.com", false},
		{"自托管 github 不关 AAD 的事", "github", "https://ghe.corp/api/v3", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr strings.Builder
			app := &App{Stdout: &strings.Builder{}, Stderr: &stderr, Cwd: t.TempDir()}
			app.warnAADOffCloud(cfg(tc.typ, tc.baseURL))
			msg := stderr.String()
			if tc.want {
				if !strings.Contains(msg, "401") || !strings.Contains(msg, "PAT") {
					t.Fatalf("非云 azure 应提醒端点结论与出路，实际: %q", msg)
				}
			} else if msg != "" {
				t.Fatalf("不该提醒，实际: %q", msg)
			}
			if strings.Contains(msg, "\x1b[") {
				t.Fatalf("警告不能带 ANSI: %q", msg)
			}
		})
	}
}
