package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

func TestDetectTrackerFromRemote(t *testing.T) {
	cases := []struct {
		name                 string
		url                  string
		ok                   bool
		typ, owner, proj, bu string
	}{
		{name: "github scp", url: "git@github.com:o/r.git", ok: true,
			typ: "github", owner: "o", proj: "r"},
		{name: "github https", url: "https://github.com/o/r", ok: true,
			typ: "github", owner: "o", proj: "r"},
		{name: "github https 带 userinfo 与末尾斜杠", url: "https://u:p@github.com/o/r.git/", ok: true,
			typ: "github", owner: "o", proj: "r"},
		{name: "ssh URL 形态带端口", url: "ssh://git@gitlab.com:2222/g/sub/p.git", ok: true,
			typ: "gitlab", owner: "g/sub", proj: "p"},
		{name: "gitlab https 多级 group", url: "https://gitlab.com/g/sub/p.git", ok: true,
			typ: "gitlab", owner: "g/sub", proj: "p"},
		{name: "azure dev.azure.com", url: "https://dev.azure.com/org/proj/_git/repo", ok: true,
			typ: "azure-devops", owner: "org", proj: "proj"},
		{name: "azure SSH v3", url: "git@ssh.dev.azure.com:v3/org/proj/repo", ok: true,
			typ: "azure-devops", owner: "org", proj: "proj"},
		{name: "azure visualstudio.com", url: "https://o.visualstudio.com/p/_git/r", ok: true,
			typ: "azure-devops", owner: "o", proj: "p", bu: "https://o.visualstudio.com"},
		{name: "azure visualstudio.com DefaultCollection", url: "https://o.visualstudio.com/DefaultCollection/p/_git/r", ok: true,
			typ: "azure-devops", owner: "o", proj: "p", bu: "https://o.visualstudio.com"},
		{name: "azure 旧 SSH 域名", url: "git@vs-ssh.visualstudio.com:v3/org/proj/repo", ok: true,
			typ: "azure-devops", owner: "org", proj: "proj"},
		{name: "www.github.com 不算自托管", url: "https://www.github.com/o/r.git", ok: true,
			typ: "github", owner: "o", proj: "r"},
		{name: "双品牌名不猜", url: "git@github-gitlab.corp.example:o/r.git", ok: false},
		{name: "自托管 github → api/v3", url: "git@github.corp.example:team/repo.git", ok: true,
			typ: "github", owner: "team", proj: "repo", bu: "https://github.corp.example/api/v3"},
		{name: "自托管 gitlab → host 根", url: "https://gitlab.corp.example/g/p.git", ok: true,
			typ: "gitlab", owner: "g", proj: "p", bu: "https://gitlab.corp.example"},

		{name: "认不出的 host", url: "git@example.com:a/b.git", ok: false},
		{name: "本地路径", url: "file:///c:/repos/x/.git", ok: false},
		{name: "路径缺 project", url: "git@github.com:o.git", ok: false},
		{name: "azure 缺 _git 段", url: "https://dev.azure.com/org/proj/repo", ok: false},
		{name: "空串", url: "", ok: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, ok := DetectTrackerFromRemote(c.url)
			if ok != c.ok {
				t.Fatalf("ok = %v，应为 %v（cfg=%+v）", ok, c.ok, cfg)
			}
			if !ok {
				return
			}
			if cfg.Type != c.typ || cfg.Owner != c.owner || cfg.Project != c.proj || cfg.BaseURL != c.bu {
				t.Fatalf("解析结果 = %+v，应为 type=%s owner=%s project=%s base_url=%s",
					cfg, c.typ, c.owner, c.proj, c.bu)
			}
			if cfg.TokenEnv == "" || !cfg.IsOnline() {
				t.Errorf("探测结果应带 TokenEnv 且为 online：%+v", cfg)
			}
			if err := cfg.Validate(); err != nil {
				t.Errorf("探测结果过不了 Validate: %v（%+v）", err, cfg)
			}
		})
	}
}

// TestDetectTrackerFromRemoteSelfHostedGitlab：host 名含 gitlab 即自托管 GitLab，
// base_url 取 host 根（GitLab 的 API 路径自带 /api/v4，由客户端追加）。
func TestDetectTrackerFromRemoteSelfHostedGitlab(t *testing.T) {
	cfg, ok := DetectTrackerFromRemote("ssh://git@gitlab.internal:2222/g/p.git")
	if !ok {
		t.Fatal("自托管 gitlab 应能探测")
	}
	if cfg.BaseURL != "https://gitlab.internal" || cfg.Type != "gitlab" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

// TestInitTrackerDetectsRemoteWithoutAsk：仓库里有 origin 时，平台/owner/project
// 不再问——探测值直接落进 config.yaml，并且来源行要打出来。
func TestInitTrackerDetectsRemoteWithoutAsk(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")
	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("应写入 external_tracker 段")
	}
	if ext.Type != "github" || ext.Owner != "o" || ext.Project != "r" || ext.TokenEnv != "GITHUB_TOKEN" {
		t.Fatalf("段内容 = %+v", ext)
	}
	if !strings.Contains(app.out(), "追踪配置来自 git remote origin") {
		t.Errorf("缺少来源提示：stdout=%s", app.out())
	}
	if strings.Contains(app.out(), "用哪个平台？") {
		t.Error("探测成功时不该弹平台菜单")
	}
}

// TestInitTrackerFlagsBeatRemote：显式旗标优先，探测只补空位。
func TestInitTrackerFlagsBeatRemote(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")
	if code := app.Run([]string{"init", "--tracker", "online",
		"--tracker-owner", "MINE", "--tracker-token-env", "TRACKER_TEST_TOKEN"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("应写入 external_tracker 段")
	}
	if ext.Owner != "MINE" {
		t.Errorf("owner = %q，旗标应优先", ext.Owner)
	}
	if ext.Type != "github" || ext.Project != "r" {
		t.Errorf("空位应由探测补齐，实际 %+v", ext)
	}
}

// TestInitTrackerNonInteractiveDetectsFromRemote：非交互（--json）也能用探测值
// 凑齐字段——仓库里写着坐标就不该逼脚本再传一遍旗标。
func TestInitTrackerNonInteractiveDetectsFromRemote(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")
	if code := app.Run([]string{"init", "--json", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("--json 下的探测值也应落盘")
	}
	if ext.Owner != "o" || ext.Project != "r" || ext.Type != "github" {
		t.Fatalf("段内容 = %+v", ext)
	}
}

// TestInitTrackerWithoutRemoteFallsBackToUsageError：没有 remote 时退化到现状——
// 非交互仍是「缺字段」用法错，不写半截配置。
func TestInitTrackerWithoutRemoteFallsBackToUsageError(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--json", "--tracker", "online"}); code != 2 {
		t.Fatalf("没有 remote 且非交互应退出 2，实际 %d", code)
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.ExternalTracker(); ok {
		t.Fatal("用法错时不该写 external_tracker 段")
	}
}

// TestInitTrackerJSONReportsTrackerSource：--json 的输出里必须能看见坐标来源，
// 否则脚本只知道「配好了」却不知道坐标哪儿来的。
func TestInitTrackerJSONReportsTrackerSource(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")
	if code := app.Run([]string{"init", "--json", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	var doc struct {
		Tracker *struct {
			Source, Type, Owner, Project string
		} `json:"tracker"`
	}
	if err := json.Unmarshal([]byte(app.out()), &doc); err != nil {
		t.Fatalf("--json 输出不是单个 JSON 文档: %v\n%s", err, app.out())
	}
	if doc.Tracker == nil {
		t.Fatalf("缺少 tracker 对象：%s", app.out())
	}
	if doc.Tracker.Source != "git-remote:origin" {
		t.Errorf("source = %q，应为 git-remote:origin", doc.Tracker.Source)
	}
	if doc.Tracker.Type != "github" || doc.Tracker.Owner != "o" || doc.Tracker.Project != "r" {
		t.Errorf("tracker = %+v", *doc.Tracker)
	}
}

// TestInitTrackerSwitchToOnlineFillsGaps：段已存在且 mode: local、字段有空位时，
// 切 online 要能拿到一条过得了 Validate 的配置（否则 online 直接不可用）。
func TestInitTrackerSwitchToOnlineFillsGaps(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")
	if err := specrune.SetExternalTracker(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP_ME",
	}); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段不该消失")
	}
	if !ext.IsOnline() {
		t.Errorf("mode = %q，应为 online", ext.Mode)
	}
	if ext.TokenEnv != "KEEP_ME" {
		t.Errorf("token_env = %q，已有值不该被改写", ext.TokenEnv)
	}
}

// TestInitTrackerSwitchToOnlineFillsFromRemote：段里只写了 mode（手写/迁移来的
// 半成品）时，切 online 靠探测补齐——否则用户得自己去查 remote 再填五遍。
func TestInitTrackerSwitchToOnlineFillsFromRemote(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "https://gitlab.com/g/sub/p.git")
	path := filepath.Join(root, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external_tracker:\n  mode: local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段不该消失")
	}
	if err := ext.Validate(); err != nil {
		t.Fatalf("切 online 后仍过不了 Validate: %v（%+v）", err, *ext)
	}
	if ext.Owner != "g/sub" || ext.Project != "p" || ext.Type != "gitlab" {
		t.Errorf("字段未按探测补齐：%+v", *ext)
	}
}

// TestInitTrackerProbeFillsBaseURLForSelfHosted：自托管实例的 base_url 必须由
// 探测给出——漏填它会拿起 SaaS 的 API 地址，报错信息与真实原因无关。
func TestInitTrackerProbeFillsBaseURLForSelfHosted(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.corp.example:team/repo.git")
	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("应写入 external_tracker 段")
	}
	if ext.BaseURL != "https://github.corp.example/api/v3" {
		t.Errorf("base_url = %q", ext.BaseURL)
	}
}

// TestInitTrackerSkipsGitWhenFlagsComplete：三个平台字段全由旗标给出时连 git 都不跑——
// 探测是便利，不该给 init 引入新的执行依赖（用假 git 记录任何 `git remote` 调用）。
func TestInitTrackerSkipsGitWhenFlagsComplete(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "git@github.com:o/r.git")

	fakeBin := t.TempDir()
	marker := filepath.Join(fakeBin, "git-called")
	script := "@echo off\r\nif \"%1\"==\"remote\" ( > \"" + marker + "\" echo called )\r\nexit /b 1\r\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "git.bat"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin)

	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r", "--tracker-token-env", "T", "--json"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("旗标齐全时不该调 git remote")
	}
	// 旗标齐全时探测块整体被跳过，来源仍必须是 flags：空来源会让 --json 输出一个
	// 半截 tracker 对象，也让非 --json 连来源行都不打。
	if !strings.Contains(app.out(), `"source": "flags"`) {
		t.Errorf("--json 应报 source=flags：%s", app.out())
	}
}

// TestInitTrackerNoopWhenNothingToFill：段内字段齐全、目录又不是 git 仓库、也没给
// 任何追踪旗标时，init 不该报「补了空位」——退出码 0、零字节变化却被报成改动，
// 比什么都不说更贵。
func TestInitTrackerNoopWhenNothingToFill(t *testing.T) {
	app, root := newInitApp(t)
	if err := specrune.SetExternalTracker(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP",
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".specrune", "config.yaml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("没有可补的字段时不该改 config.yaml：\n%s", after)
	}
}

// TestInitTrackerFillsBaseURLFromFlag：段内四项齐全但 base_url 空着时，
// `--tracker-base-url` 必须能写进去——自托管实例漏了 base_url 会拿 SaaS 的 API 地址，
// 报错信息与真实原因无关。
func TestInitTrackerFillsBaseURLFromFlag(t *testing.T) {
	app, root := newInitApp(t)
	if err := specrune.SetExternalTracker(root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP",
	}); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--tracker-base-url", "https://ghe.corp/api/v3"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段丢了")
	}
	if ext.BaseURL != "https://ghe.corp/api/v3" {
		t.Errorf("base_url = %q，旗标给的值应落盘", ext.BaseURL)
	}
}

// TestInitTrackerFillsTokenEnvFromFlag：段内 token_env 空着时 `--tracker-token-env`
// 必须能落盘。否则填进去的永远是平台缺省名，用户明确指定的变量名被静默丢弃——
// 而 CI 里配的就是那个自定义名字。
func TestInitTrackerFillsTokenEnvFromFlag(t *testing.T) {
	app, root := newInitApp(t)
	path := filepath.Join(root, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// 手写段：SetExternalTracker 会先 Validate，而 token_env 空着就是不过拦截的状态。
	if err := os.WriteFile(path, []byte("external_tracker:\n  mode: local\n  type: github\n  owner: o\n  project: r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--tracker-token-env", "GHE_TOKEN"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段丢了")
	}
	if ext.TokenEnv != "GHE_TOKEN" {
		t.Errorf("token_env = %q，旗标给的值应落盘", ext.TokenEnv)
	}
}

// TestInitTrackerJSONSourceDefault：只把 token_env 按平台缺省名补齐时，来源是
// `default` 而不是空串——`"source": ""` 回答不了「这行凭什么长这样」。
func TestInitTrackerJSONSourceDefault(t *testing.T) {
	app, root := newInitApp(t)
	path := filepath.Join(root, ".specrune", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external_tracker:\n  mode: local\n  type: github\n  owner: o\n  project: r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init", "--json"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	var doc struct {
		Tracker *struct {
			Source, Type, Owner, Project string
		} `json:"tracker"`
	}
	if err := json.Unmarshal([]byte(app.out()), &doc); err != nil {
		t.Fatalf("--json 输出不是单个 JSON 文档: %v\n%s", err, app.out())
	}
	if doc.Tracker == nil {
		t.Fatalf("缺少 tracker 对象：%s", app.out())
	}
	if doc.Tracker.Source != "default" {
		t.Errorf("source = %q，应为 default", doc.Tracker.Source)
	}
}

func addGitRemote(t *testing.T, root, url string) {
	t.Helper()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("remote", "add", "origin", url)
}

// setGitConfig 往仓库本地配置里写一条（键值两参数）。
func setGitConfig(t *testing.T, root, key, value string) {
	t.Helper()
	cmd := exec.Command("git", "config", key, value)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git config %s: %v\n%s", key, err, out)
	}
}

// TestInitTrackerIgnoresInsteadOfRewrite：公司在 .git/config 里把 dev.azure.com
// 重写到本机镜像时，`init --tracker online` 仍要能自动填出 azure-devops 坐标；
// 读改写后的地址只会得到一个认不出的 127.0.0.1。
func TestInitTrackerIgnoresInsteadOfRewrite(t *testing.T) {
	app, root := newInitApp(t)
	addGitRemote(t, root, "https://dev.azure.com/org/proj/_git/repo")
	setGitConfig(t, root, "url.http://127.0.0.1:8081/.insteadOf", "https://dev.azure.com/")

	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("应写入 external_tracker 段")
	}
	if ext.Type != "azure-devops" || ext.Owner != "org" || ext.Project != "proj" {
		t.Fatalf("坐标应来自原始 URL，实际: %+v", *ext)
	}
	if ext.BaseURL != "" {
		t.Errorf("云形态的 base_url 应留空，实际 %q", ext.BaseURL)
	}
	// 改写是配置事实，得在输出里说一声；静默会把下一句 host 报错变成谜语。
	if !strings.Contains(app.out(), "insteadOf") {
		t.Errorf("输出应点明 insteadOf 改写：%s", app.out())
	}
}

// TestProbeTrackerRemoteUsesCanonicalURL：探测与提示共用同一条读法。
func TestProbeTrackerRemoteUsesCanonicalURL(t *testing.T) {
	root := t.TempDir()
	addGitRemote(t, root, "https://dev.azure.com/org/proj/_git/repo")
	setGitConfig(t, root, "url.http://127.0.0.1:8081/.insteadOf", "https://dev.azure.com/")

	cfg, source, ok := probeTrackerRemote(root)
	if !ok {
		t.Fatal("带 insteadOf 改写的仓库仍应探测出平台")
	}
	if cfg.Owner != "org" || cfg.Project != "proj" || cfg.Type != "azure-devops" {
		t.Errorf("探测结果 = %+v", cfg)
	}
	if source != "git-remote:origin" {
		t.Errorf("来源 = %q", source)
	}
	if note := trackerRemoteRewriteNote(root); !strings.Contains(note, "insteadOf") {
		t.Errorf("改写提示 = %q", note)
	}
}

// TestTrackerRemoteRewriteNoteSilentWithoutRewrite：没改写就不该刷屏。
func TestTrackerRemoteRewriteNoteSilentWithoutRewrite(t *testing.T) {
	root := t.TempDir()
	addGitRemote(t, root, "git@github.com:o/r.git")
	if note := trackerRemoteRewriteNote(root); note != "" {
		t.Errorf("无改写时的提示 = %q，应为空", note)
	}
}
