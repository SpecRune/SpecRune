package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// 一屏预览的纯逻辑测试：deriveInitFacts（推导）与 renderInitFacts（渲染）都是
// 纯函数，逐项断言。终端读入（resolveInitFacts）需要真 TTY，按本仓库惯例不进
// 单测（见 init_test.go 顶部注释）。

func previewFlags(t *testing.T, args ...string) *argSet {
	t.Helper()
	return parseArgs(args, "force", "json", "verbose", "help", "h")
}

// isolateGit 抹掉全局 / 系统 git 配置，让推导只取决于测试自己写的仓库。
func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	empty := filepath.Join(t.TempDir(), "empty.gitconfig")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatalf("写空 gitconfig 失败: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
}

func runGitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
}

func newPreviewApp(t *testing.T) *App {
	t.Helper()
	return &App{
		Version: "test",
		Stdout:  &strings.Builder{},
		Stderr:  &strings.Builder{},
		Stdin:   strings.NewReader(""),
		Cwd:     t.TempDir(),
	}
}

func TestDeriveInitFactsFromGitHubRemote(t *testing.T) {
	isolateGit(t)
	t.Setenv(specrune.EnvDeveloper, "")
	root := t.TempDir()
	runGitIn(t, root, "init", "-q")
	runGitIn(t, root, "config", "user.name", "Tester")
	runGitIn(t, root, "remote", "add", "origin", "git@github.com:o/r.git")

	facts := deriveInitFacts(root, previewFlags(t))

	if facts.Developer != "Tester" || facts.DeveloperSrc != "git config user.name" {
		t.Errorf("开发者 = %q（来源 %q），应为 Tester / git config user.name",
			facts.Developer, facts.DeveloperSrc)
	}
	want := tracker.Config{
		Mode: tracker.ModeOnline, Type: "github",
		Owner: "o", Project: "r", TokenEnv: "GITHUB_TOKEN",
	}
	if facts.Tracker != want {
		t.Errorf("追踪 = %+v，应为 %+v", facts.Tracker, want)
	}
	if facts.TrackerSrc != "git-remote:origin" {
		t.Errorf("追踪来源 = %q，应为 git-remote:origin", facts.TrackerSrc)
	}
	if facts.ProjectType != string(specrune.SpecTypeFullstack) || facts.TypeSource != "缺省" {
		t.Errorf("规范类型 = %q（来源 %q），应为 fullstack / 缺省",
			facts.ProjectType, facts.TypeSource)
	}
}

func TestDeriveInitFactsWithoutRemote(t *testing.T) {
	isolateGit(t)
	t.Setenv(specrune.EnvDeveloper, "")
	root := t.TempDir()
	runGitIn(t, root, "init", "-q")
	runGitIn(t, root, "config", "user.name", "Tester")

	facts := deriveInitFacts(root, previewFlags(t))

	if facts.Tracker.Mode != tracker.ModeLocal || facts.Tracker.IsOnline() {
		t.Errorf("无 remote 时应推导为 local，得到 %+v", facts.Tracker)
	}
	if facts.Tracker.Type != "" || facts.Tracker.Owner != "" || facts.Tracker.Project != "" {
		t.Errorf("无 remote 时不应编出坐标，得到 %+v", facts.Tracker)
	}
	if facts.TrackerSrc != "未识别 git remote" {
		t.Errorf("追踪来源 = %q，应为「未识别 git remote」", facts.TrackerSrc)
	}
}

func TestDeriveInitFactsOutsideGit(t *testing.T) {
	isolateGit(t)
	t.Setenv(specrune.EnvDeveloper, "")
	root := t.TempDir() // 不是 git 仓库，也没有 .developer

	facts := deriveInitFacts(root, previewFlags(t))

	if facts.Developer != "" || facts.DeveloperSrc != "" {
		t.Errorf("无 git 身份、无环境变量、无 .developer 时应为空，得到 %q（来源 %q）",
			facts.Developer, facts.DeveloperSrc)
	}
	if facts.Tracker.Mode != tracker.ModeLocal || facts.TrackerSrc != "未识别 git remote" {
		t.Errorf("非 git 目录应推导为 local / 未识别 git remote，得到 %+v / %q",
			facts.Tracker, facts.TrackerSrc)
	}
	lines := renderInitFacts(facts)
	if lines[0].Value != "需填写" {
		t.Errorf("开发者行 = %q，应为「需填写」", lines[0].Value)
	}
}

func TestDeriveInitFactsHonorsFlags(t *testing.T) {
	isolateGit(t)
	t.Setenv(specrune.EnvDeveloper, "alice")
	root := t.TempDir()

	flags := previewFlags(t, "--developer=bob", "--type=backend")
	facts := deriveInitFacts(root, flags)

	if facts.Developer != "bob" || facts.DeveloperSrc != "旗标" {
		t.Errorf("开发者 = %q（来源 %q），应为 bob / 旗标", facts.Developer, facts.DeveloperSrc)
	}
	if facts.ProjectType != string(specrune.SpecTypeBackend) || facts.TypeSource != "旗标" {
		t.Errorf("规范类型 = %q（来源 %q），应为 backend / 旗标",
			facts.ProjectType, facts.TypeSource)
	}
}

func TestRenderInitFactsHostStates(t *testing.T) {
	base := initFacts{
		Developer:    "Tester",
		DeveloperSrc: "git config user.name",
		ProjectType:  "fullstack",
		TypeSource:   "缺省",
		Tracker:      tracker.Config{Mode: tracker.ModeLocal},
		TrackerSrc:   "未识别 git remote",
	}

	cases := []struct {
		name  string
		host  string
		ready bool
		want  previewLine
	}{
		{
			name: "未识别宿主",
			want: previewLine{
				Label:  "宿主 / 技能",
				Value:  "未识别宿主，技能可稍后单独安装",
				Source: "specrune skills install --adapter <宿主> / npx specrune-<host> install",
			},
		},
		{
			name: "宿主已装技能",
			host: "pi", ready: true,
			want: previewLine{Label: "宿主 / 技能", Value: "pi —— 技能已安装"},
		},
		{
			name: "宿主未装技能",
			host: "pi",
			want: previewLine{
				Label:  "宿主 / 技能",
				Value:  "pi —— 技能未安装",
				Source: "specrune skills install --adapter pi",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := base
			facts.Host, facts.SkillsReady = tc.host, tc.ready
			lines := renderInitFacts(facts)
			got := lines[len(lines)-1]
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("宿主行 = %+v，应为 %+v", got, tc.want)
			}
		})
	}
}

func TestRenderInitFactsOnlineCoordinates(t *testing.T) {
	facts := initFacts{
		Developer: "Tester", DeveloperSrc: "git config user.name",
		ProjectType: "fullstack", TypeSource: "缺省",
		Tracker: tracker.Config{
			Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r",
		},
		TrackerSrc: "git-remote:origin",
	}

	lines := renderInitFacts(facts)
	var got []previewLine
	for _, ln := range lines {
		if strings.HasPrefix(ln.Key, "tracker-") {
			got = append(got, ln)
		}
	}
	want := []previewLine{
		{Key: "tracker-mode", Label: "任务追踪", Value: "online —— github:o/r", Source: "git-remote:origin", Editable: true},
		{Key: "tracker-platform", Label: "追踪平台", Value: "github", Source: "git-remote:origin", Editable: true},
		{Key: "tracker-owner", Label: "owner", Value: "o", Source: "git-remote:origin", Editable: true},
		{Key: "tracker-project", Label: "project", Value: "r", Source: "git-remote:origin", Editable: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("追踪行 = %+v\n应为 %+v", got, want)
	}

	if lines[len(lines)-1].Label != "宿主 / 技能" {
		t.Errorf("宿主行应是最后一行，实际 = %q", lines[len(lines)-1].Label)
	}
}

// 段里已有的坐标不进屏上序号：init 不改已有值，做成可编辑只会让用户改完看着变了、
// 回车后 config.yaml 一个字没动（旧行为实测如此）。
func TestRenderInitFactsFreezesExistingTrackerFields(t *testing.T) {
	facts := initFacts{
		Developer: "Tester", ProjectType: "fullstack",
		Tracker:       tracker.Config{Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r"},
		TrackerSrc:    "config.yaml",
		TrackerFrozen: map[string]bool{"type": true, "owner": true},
	}
	byKey := map[string]previewLine{}
	for _, ln := range renderInitFacts(facts) {
		if ln.Key != "" {
			byKey[ln.Key] = ln
		}
	}

	if got := byKey["tracker-owner"]; got.Editable {
		t.Errorf("段内已有的 owner 不该可编辑：%+v", got)
	}
	if !strings.Contains(byKey["tracker-owner"].Source, "init 不改已有值") {
		t.Errorf("冻结字段应注明为何不可改：%q", byKey["tracker-owner"].Source)
	}
	// 空位仍可补：没被冻结的 project 保持可编辑。
	if got := byKey["tracker-project"]; !got.Editable {
		t.Errorf("未被冻结的 project 应可编辑：%+v", got)
	}
	if strings.Contains(byKey["tracker-project"].Source, "init 不改已有值") {
		t.Errorf("未冻结字段不该带冻结说明：%q", byKey["tracker-project"].Source)
	}
}

// frozenTrackerFields 只冻非空值：空位是可以补的（Fill 路径）。
func TestFrozenTrackerFields(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	if got := frozenTrackerFields(root); len(got) != 0 {
		t.Fatalf("没有段却报冻结字段：%v", got)
	}

	dir := specrune.WorkflowDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "external_tracker:\n  mode: online\n  type: github\n  owner: ''\n  project: r\n"
	if err := os.WriteFile(filepath.Join(dir, specrune.FileConfig), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	got := frozenTrackerFields(root)
	if !got["type"] || !got["project"] {
		t.Errorf("非空值应被冻结：%v", got)
	}
	if got["owner"] {
		t.Errorf("空位不该被冻结（要靠 Fill 补）：%v", got)
	}
}

// 坐标缺项时「任务追踪」行不能拼成 `github:/`：同一屏里两处说法必须一致。
func TestRenderInitFactsIncompleteCoordsSayFillIn(t *testing.T) {
	facts := initFacts{
		Developer: "Tester", ProjectType: "fullstack",
		Tracker:    tracker.Config{Mode: tracker.ModeOnline, Type: "github", Project: "r"},
		TrackerSrc: "config.yaml",
	}
	for _, ln := range renderInitFacts(facts) {
		if ln.Key != "tracker-mode" {
			continue
		}
		if strings.Contains(ln.Value, ":/") {
			t.Fatalf("空 owner 被拼进了坐标：%q", ln.Value)
		}
		if !strings.Contains(ln.Value, "需填写") {
			t.Errorf("坐标缺项应提示需填写：%q", ln.Value)
		}
		return
	}
	t.Fatal("没有 tracker-mode 行")
}

// 屏还没落盘时读不到输入 == 取消：子提示里的 Ctrl-D / 断流不能被报成错误。
func TestAskValueNoInputIsSentinel(t *testing.T) {
	app := newPreviewApp(t)
	app.Stdin = strings.NewReader("")

	if _, err := app.askValue("owner", "", false); !errors.Is(err, errNoInput) {
		t.Fatalf("空输入应返回 errNoInput，实际 = %v", err)
	}
}

func TestRenderInitFactsReinitLine(t *testing.T) {
	facts := initFacts{Developer: "Tester", ProjectType: "fullstack", Reinit: true}
	lines := renderInitFacts(facts)
	last := lines[len(lines)-1]
	if last.Label != "模式" || last.Editable {
		t.Fatalf("重初始化行 = %+v，应为只读的「模式」行", last)
	}
	if !strings.Contains(last.Value, "将重初始化") {
		t.Errorf("重初始化行 = %q，应含「将重初始化」", last.Value)
	}
	if !strings.Contains(last.Value, "已有内容不动") {
		t.Errorf("没有改写项时应说「已有内容不动」：%q", last.Value)
	}

	// 有改写项时得点名，否则用户看到「已有内容不动」却眼睠睠看着身份被改。
	facts.Rewrites = []string{"`.developer` 的身份（改为 Bob）", "`.specrune/config.yaml` 的 external_tracker（owner）"}
	tail := renderInitFacts(facts)
	got := tail[len(tail)-1].Value
	for _, want := range []string{"将重初始化", "改写", "`.developer`", "external_tracker（owner）"} {
		if !strings.Contains(got, want) {
			t.Errorf("改写行缺少 %q：%q", want, got)
		}
	}
}

// 改写清单只列真会发生的事：身份相同、追踪段齐备时不能吓人说会改文件。
func TestDeriveInitRewrites(t *testing.T) {
	isolateGit(t)
	app := newPreviewApp(t)
	root := app.Cwd

	facts := initFacts{Developer: "Ada", Tracker: tracker.Config{Mode: tracker.ModeLocal}}
	if got := deriveInitRewrites(root, facts); len(got) != 0 {
		t.Fatalf("什么都没改却报了改写项：%v", got)
	}

	dir := specrune.WorkflowDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, specrune.FileDeveloper), []byte("name=Ada\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := deriveInitRewrites(root, facts); len(got) != 0 {
		t.Fatalf("身份相同也算改写了：%v", got)
	}

	facts.Developer = "Bob"
	got := deriveInitRewrites(root, facts)
	if len(got) != 1 || !strings.Contains(got[0], ".developer") {
		t.Fatalf("换了身份却没报改写：%v", got)
	}

	facts.Developer = "Ada"
	facts.Tracker = tracker.Config{Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r"}
	got = deriveInitRewrites(root, facts)
	if len(got) != 1 || !strings.Contains(got[0], "新增 external_tracker") {
		t.Fatalf("新段没报出来：%v", got)
	}
}

// online → local 也是一次真改写（SetTrackerMode 会改 mode 行），屏上不能还写「不动」。
func TestDeriveInitRewritesOnlineToLocal(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	dir := specrune.WorkflowDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "external_tracker:\n  mode: online\n  type: github\n  owner: o\n  project: r\n"
	if err := os.WriteFile(filepath.Join(dir, specrune.FileConfig), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	got := deriveInitRewrites(root, initFacts{Developer: "Ada", Tracker: tracker.Config{Mode: tracker.ModeLocal}})
	if len(got) != 1 || !strings.Contains(got[0], "mode 改 local") {
		t.Fatalf("online→local 没报改写：%v", got)
	}

	// 段本来就是 local：再选 local 不是改写。
	if err := os.WriteFile(filepath.Join(dir, specrune.FileConfig),
		[]byte("external_tracker:\n  mode: local\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := deriveInitRewrites(root, initFacts{Developer: "Ada", Tracker: tracker.Config{Mode: tracker.ModeLocal}}); len(got) != 0 {
		t.Fatalf("local→local 被报成改写了：%v", got)
	}
}

// TestPrintInitFactsExact 逐字比对一屏的输出（剥掉 ANSI 后），把行形状钉死：
// 可编辑行带「%2d) 」序号，只读行缩进三格，来源括在 Muted 里。
func TestPrintInitFactsExact(t *testing.T) {
	app := newPreviewApp(t)
	facts := initFacts{
		Developer: "Tester", DeveloperSrc: "git config user.name",
		ProjectType: "fullstack", TypeSource: "缺省",
		Tracker:    tracker.Config{Mode: tracker.ModeLocal},
		TrackerSrc: "未识别 git remote",
		Host:       "pi",
	}
	app.printInitFacts(renderInitFacts(facts))

	want := "\n将按以下推导值初始化\n" +
		" 1) 开发者: Tester （git config user.name）\n" +
		" 2) 规范类型: fullstack （缺省）\n" +
		" 3) 任务追踪: 本地文件（local）—— md 是正文权威 （未识别 git remote）\n" +
		"   宿主 / 技能: pi —— 技能未安装 （specrune skills install --adapter pi）\n"
	if got := stripANSI(app.Stdout.(*strings.Builder).String()); got != want {
		t.Fatalf("一屏输出不符\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func sampleInitResult() *specrune.InitResult {
	return &specrune.InitResult{
		RepoRoot:    "/tmp/repo",
		Developer:   "Tester",
		ProjectType: "fullstack",
		Created:     []string{".specrune/workflow.md"},
		Updated:     []string{".specrune/config.yaml"},
		Skipped:     []string{".specrune/spec/core/index.md"},
		Notes:       []string{"legacy project skills 清单保留"},
	}
}

// TestPrintInitResultDefaultOneLine 默认只给一行结果加至多一条下一步：清单是
// 「可以查」的信息，脚本要读走 --verbose。
func TestPrintInitResultDefaultOneLine(t *testing.T) {
	app := newPreviewApp(t)
	app.printInitResult(sampleInitResult(), initOutputOptions{
		Host: "pi", NextHint: "specrune skills install --adapter pi",
	})

	got := stripANSI(app.Stdout.(*strings.Builder).String())
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("默认输出应为两行（结果 + 下一步），得到 %d 行:\n%s", len(lines), got)
	}
	if !strings.Contains(lines[0], "已初始化") || !strings.Contains(lines[0], "/tmp/repo") {
		t.Errorf("首行 = %q，应为一行结果", lines[0])
	}
	if !strings.Contains(lines[1], "specrune skills install --adapter pi") {
		t.Errorf("次行 = %q，应给出唯一一条下一步", lines[1])
	}
	for _, forbidden := range []string{"开发者:", "规范类型:", "  + ", "  ~ ", "  = "} {
		if strings.Contains(got, forbidden) {
			t.Errorf("默认输出不应含 %q:\n%s", forbidden, got)
		}
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "legacy project skills 清单保留") {
		t.Error("Notes 应作为提示走 stderr")
	}
}

// TestPrintInitResultVerboseKeepsEverything --verbose 退回今日的四段形状。
func TestPrintInitResultVerboseKeepsEverything(t *testing.T) {
	app := newPreviewApp(t)
	app.printInitResult(sampleInitResult(), initOutputOptions{Verbose: true})

	got := stripANSI(app.Stdout.(*strings.Builder).String())
	for _, want := range []string{
		"已初始化",
		"开发者: Tester",
		"规范类型: fullstack",
		"新建 1 项:",
		"  + .specrune/workflow.md",
		"覆写 1 项:",
		"  ~ .specrune/config.yaml",
		"保留 1 项已有内容（未覆盖）:",
		"  = .specrune/spec/core/index.md",
		"下一步:",
		"- 编辑 .specrune/workflow.md",
		`specrune task create "<标题>"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("--verbose 输出缺少 %q:\n%s", want, got)
		}
	}
}

// 一屏确认过的追踪值不能走高「追加新段」那条路——段已存在时它会以「拒绝覆盖」
// 报错，于是「回车接受」在任何已配 online 的项目上都是必败的重初始化。
func seedTrackerSection(t *testing.T, root string, cfg tracker.Config) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := specrune.SetExternalTracker(root, cfg); err != nil {
		t.Fatalf("造夹具失败: %v", err)
	}
}

func TestResolveTrackerInitFromExistingSectionIsNoop(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	isolateGit(t)
	seedTrackerSection(t, root, tracker.Config{
		Mode: "online", Type: "github", Owner: "o", Project: "r", TokenEnv: "GITHUB_TOKEN",
	})

	accepted, src := deriveInitTracker(root)
	plan, err := app.resolveTrackerInitFrom(root, previewFlags(t), &accepted, src)
	if err != nil {
		t.Fatalf("回车接受时不该报错: %v", err)
	}
	if plan != nil {
		t.Fatalf("字段齐全的段不该被重写，plan = %+v", plan)
	}
}

func TestResolveTrackerInitFromFillsGapIntoExistingSection(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	isolateGit(t)
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".specrune", "config.yaml")
	body := "external_tracker:\n  mode: online\n  type: github\n  project: r\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	accepted, src := deriveInitTracker(root)
	if accepted.Owner != "" {
		t.Fatalf("夹具前提：owner 空着，实际 %q", accepted.Owner)
	}
	accepted.Owner = "o"
	plan, err := app.resolveTrackerInitFrom(root, previewFlags(t), &accepted, src)
	if err != nil {
		t.Fatalf("补空位失败: %v", err)
	}
	if plan == nil || plan.Config == nil || !plan.Fill {
		t.Fatalf("应走补空位路径，实际 %+v", plan)
	}
	if plan.Config.Owner != "o" {
		t.Errorf("owner = %q，应为 o", plan.Config.Owner)
	}
	if plan.Switch != "" {
		t.Errorf("mode 未变却给了 Switch = %q", plan.Switch)
	}
}

func TestResolveTrackerInitFromSwitchesExistingLocalSection(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	isolateGit(t)
	seedTrackerSection(t, root, tracker.Config{
		Mode: "local", Type: "github", Owner: "o", Project: "r", TokenEnv: "KEEP_ME",
	})

	accepted, src := deriveInitTracker(root)
	if accepted.IsOnline() {
		t.Fatalf("夹具前提：段里是 local")
	}
	accepted.Mode = tracker.ModeOnline
	plan, err := app.resolveTrackerInitFrom(root, previewFlags(t), &accepted, src)
	if err != nil {
		t.Fatalf("切 online 失败: %v", err)
	}
	if plan == nil || plan.Switch != tracker.ModeOnline {
		t.Fatalf("应给出 Switch=online，实际 %+v", plan)
	}
	if plan.Config != nil && plan.Config.TokenEnv != "KEEP_ME" {
		t.Errorf("token_env = %q，已有值不该被改写", plan.Config.TokenEnv)
	}
}

func TestResolveTrackerInitFromFreshDirAppendsSection(t *testing.T) {
	app := newPreviewApp(t)
	root := app.Cwd
	isolateGit(t)
	runGitIn(t, root, "init", "-q")
	runGitIn(t, root, "remote", "add", "origin", "git@github.com:o/r.git")

	accepted, src := deriveInitTracker(root)
	if !accepted.IsOnline() {
		t.Fatalf("夹具前提：应从 remote 推出 online，实际 %+v", accepted)
	}
	plan, err := app.resolveTrackerInitFrom(root, previewFlags(t), &accepted, src)
	if err != nil {
		t.Fatalf("新建段失败: %v", err)
	}
	if plan == nil || plan.Config == nil || plan.Fill {
		t.Fatalf("新段应走追加路径（Fill=false），实际 %+v", plan)
	}
	if plan.Config.Owner != "o" || plan.Config.Project != "r" {
		t.Errorf("坐标 = %+v", *plan.Config)
	}
}

// 屏上写谁就得落谁：`.developer` 里的老名字不能被「已存在即跳过」静默保住。
func TestDeveloperNeedsOverwrite(t *testing.T) {
	isolateGit(t)
	root := t.TempDir()
	if developerNeedsOverwrite(root, "Ada") {
		t.Error("没有 .developer 时不该要求覆写")
	}
	dir := specrune.WorkflowDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, specrune.FileDeveloper)
	if err := os.WriteFile(path, []byte("name=Ada\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if developerNeedsOverwrite(root, "Ada") {
		t.Error("同值不该覆写（会白白刷新 initialized_at）")
	}
	if !developerNeedsOverwrite(root, "Bob") {
		t.Error("换了名字却没要求覆写，屏上的值与盘上的值会对不上")
	}
}

// 下一步只有一条，所以取向要逐种情形钉住。
func TestInitNextHint(t *testing.T) {
	cases := []struct {
		name    string
		host    string
		skills  bool
		task    string
		want    string
		wantsIt bool
	}{
		{name: "缺技能", host: "pi", skills: false, task: "12-04-x", want: "specrune skills install --adapter pi"},
		{name: "技能就绪指向引导任务", host: "pi", skills: true, task: "12-04-x", want: "specrune task start 12-04-x"},
		{name: "技能就绪无引导任务", host: "pi", skills: true, want: "specrune workflow --list"},
		{name: "认不出宿主不提技能", want: `specrune task create "<标题>"`},
		{name: "认不出宿主且有引导任务", task: "12-04-x", want: "specrune task start 12-04-x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := initNextHint(c.host, c.skills, c.task)
			if got != c.want {
				t.Errorf("initNextHint(%q, %v, %q) = %q，应为 %q", c.host, c.skills, c.task, got, c.want)
			}
			if c.host == "" && strings.Contains(got, "skills install") {
				t.Errorf("认不出宿主时不该推荐技能安装: %q", got)
			}
		})
	}
}
