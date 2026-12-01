package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

// bodyFixture 是一个可变的 GitHub 桩：GET 返回当前 body，PATCH 直接改它，
// 用来观察 `task doc --set` / `--refresh` / `tracker adopt` 究竟写了什么。
type bodyFixture struct {
	t     *testing.T
	srv   *httptest.Server
	mu    sync.Mutex
	body  string
	state string
	got   []string // 每次 PATCH 收到的 body
}

func newBodyFixture(t *testing.T, body string) *bodyFixture {
	t.Helper()
	fx := &bodyFixture{t: t, body: body, state: "open"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/o/r", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"r"}`)
	})
	mux.HandleFunc("GET /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		fx.mu.Lock()
		defer fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 5, "title": "t", "body": fx.body, "state": fx.state,
			"html_url": "https://github.com/o/r/issues/5",
		})
	})
	mux.HandleFunc("PATCH /repos/o/r/issues/5", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		fx.mu.Lock()
		if b, ok := in["body"].(string); ok {
			fx.body = b
			fx.got = append(fx.got, b)
		}
		current := fx.body
		fx.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 5, "title": "t", "body": current, "state": "open",
			"html_url": "https://github.com/o/r/issues/5",
		})
	})
	fx.srv = httptest.NewServer(mux)
	t.Cleanup(fx.srv.Close)
	return fx
}

func (fx *bodyFixture) current() string {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	return fx.body
}

func (fx *bodyFixture) setBody(body string) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.body = body
}

// onlineProject 初始化一个在线模式的项目，并建一个已关联 issue #5 的任务。
func onlineProject(t *testing.T, fx *bodyFixture) (root string, app *App, ref string, taskDir string) {
	t.Helper()
	t.Setenv("TRACKER_TEST_TOKEN", "s3cr3t-value-xyz")
	root = t.TempDir()
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	cfg := tracker.Config{
		Mode: tracker.ModeOnline, Type: "github", Owner: "o", Project: "r",
		TokenEnv: "TRACKER_TEST_TOKEN", BaseURL: fx.srv.URL,
	}
	if err := specrune.SetExternalTracker(root, cfg); err != nil {
		t.Fatal(err)
	}
	res, err := specrune.CreateTask(root, specrune.CreateParams{Title: "在线任务", Description: "描述", Slug: "online-task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := specrune.SetTaskMeta(res.TaskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}
	app = &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{},
		Stdin: strings.NewReader(""), Cwd: root}
	return root, app, time.Now().Format("01-02") + "-online-task", res.TaskDir
}

func (a *App) out() string { return a.Stdout.(*strings.Builder).String() }

func TestInitTrackerOnlineFlagsWriteMode(t *testing.T) {
	app, root := newInitApp(t)
	code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r",
		"--tracker-token-env", "TRACKER_TEST_TOKEN", "--tracker-base-url", "http://127.0.0.1:1"})
	if code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code, app.out(), app.Stderr.(*strings.Builder).String())
	}
	if got := specrune.TrackerMode(root); got != tracker.ModeOnline {
		t.Fatalf("TrackerMode = %q，应为 online", got)
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("external_tracker 段没写进 config.yaml")
	}
	if ext.Type != "github" || ext.Owner != "o" || ext.Project != "r" {
		t.Errorf("段内容 = %+v", ext)
	}
	if strings.Contains(app.out(), "TRACKER_TEST_TOKEN 值") {
		t.Error("token 值不该出现在输出里")
	}
}

func TestInitTrackerLocalWritesNoSection(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "local"}); code != 0 {
		t.Fatalf("退出码 = %d", code)
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.ExternalTracker(); ok {
		t.Error("选本地时不该写 external_tracker 段")
	}
}

func TestInitTrackerRerunKeepsExistingSection(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("重跑 init 退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("段丢了")
	}
	if ext.Type != "github" || ext.Owner != "o" || !ext.IsOnline() {
		t.Errorf("重跑动了已有内容: %+v", ext)
	}
}

// TestInitTrackerSwitchModeRewritesOnlyModeLine：段已存在时 `init --tracker local`
// 是回滚入口——只改 mode 行，平台字段与注释逐字保留（R1-01）。
func TestInitTrackerSwitchModeRewritesOnlyModeLine(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	cfgPath := filepath.Join(root, ".specrune", "config.yaml")
	before, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	app.Stdout = &strings.Builder{}
	if code := app.Run([]string{"init", "--tracker", "local"}); code != 0 {
		t.Fatalf("切 local 退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if got := specrune.TrackerMode(root); got != tracker.ModeLocal {
		t.Fatalf("切换后 TrackerMode = %q，应为 local", got)
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("切 local 把段删了（应只改 mode 行）")
	}
	if ext.Type != "github" || ext.Owner != "o" || ext.Project != "r" {
		t.Errorf("切 mode 动了平台字段: %+v", ext)
	}
	after, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) >= len(before) {
		t.Errorf("mode 行应被改写而不是新增（before %d B, after %d B）", len(before), len(after))
	}

	// 再切回 online 同样只改一行。
	app.Stdout = &strings.Builder{}
	if code := app.Run([]string{"init", "--tracker", "online"}); code != 0 {
		t.Fatalf("切回 online 退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if got := specrune.TrackerMode(root); got != tracker.ModeOnline {
		t.Errorf("切回 online 后 TrackerMode = %q", got)
	}
}

// TestInitTrackerPlatformFlagMismatch：段已存在时给不一致的平台旗标必须报错，
// 静默忽略会让人以为平台换了（init 不覆盖已有段）。
func TestInitTrackerPlatformFlagMismatch(t *testing.T) {
	app, _ := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	app.Stderr = &strings.Builder{}
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "gitlab"}); code != 2 {
		t.Fatalf("平台不一致应退出 2，实际 %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "gitlab") {
		t.Errorf("报错应点明冲突值，stderr = %q", app.Stderr.(*strings.Builder).String())
	}
}

// TestInitTrackerJSONNeverPrompts：--json 视为非交互，缺字段就报用法错，
// 不能弹问把脚本的 stdin 吞掉（R1-05）。
func TestInitTrackerJSONNeverPrompts(t *testing.T) {
	app, _ := newInitApp(t)
	app.Stdin = strings.NewReader("someone\nrepo\n")
	if code := app.Run([]string{"init", "--json", "--tracker", "online", "--tracker-type", "github"}); code != 2 {
		t.Fatalf("--json 缺字段应退出 2，实际 %d", code)
	}
}

// TestAskValueKeepsPipedLines：同一进程连问两次时，第二次不能拿到 EOF
// （每次新建 bufio.Reader 会吞掉预读的下一行，R1-05）。
func TestAskValueKeepsPipedLines(t *testing.T) {
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("alice\nwidget\n")}
	first, err := app.askValue("名字", "", true)
	if err != nil || first != "alice" {
		t.Fatalf("第一问 = (%q, %v)", first, err)
	}
	second, err := app.askValue("仓库", "", true)
	if err != nil || second != "widget" {
		t.Fatalf("第二问 = (%q, %v)，管道里的第二行被吞了", second, err)
	}
}

func TestInitTrackerRejectsBadMode(t *testing.T) {
	app, _ := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "cloud"}); code != 2 {
		t.Fatalf("非法 --tracker 取值应退出 2，实际 %d", code)
	}
}

func TestTaskDocLocalModeWritesMarkdown(t *testing.T) {
	root, app := initProject(t)
	_, ref := writeTaskJSON(t, root, "local-doc", "planning")

	app.Stdin = strings.NewReader("# 设计\n\n正文\n")
	if err := app.cmdTask([]string{"doc", ref, "design", "--set", "--stdin"}); err != nil {
		t.Fatalf("task doc --set 失败: %v", err)
	}
	path := filepath.Join(root, ".specrune", "tasks", ref, "design.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("本地模式应写 md 文件: %v", err)
	}
	if !strings.Contains(string(raw), "# 设计") {
		t.Errorf("md 内容 = %q", string(raw))
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"doc", ref, "design"}); err != nil {
		t.Fatalf("task doc 读失败: %v", err)
	}
	if !strings.Contains(app.out(), "# 设计") {
		t.Errorf("读到的正文 = %q", app.out())
	}
}

func TestTaskDocRejectsEmptyStdin(t *testing.T) {
	root, app := initProject(t)
	_, ref := writeTaskJSON(t, root, "empty-doc", "planning")
	app.Stdin = strings.NewReader("")
	err := app.cmdTask([]string{"doc", ref, "design", "--set", "--stdin"})
	if _, ok := errors.AsType[*UsageError](err); !ok {
		t.Fatalf("空正文应是 UsageError（退出码 2），实际 %T: %v", err, err)
	}
}

// TestTaskDocRejectsConflictingFlags：互斥旗标报用法错，不静默取一个（R1-20）。
func TestTaskDocRejectsConflictingFlags(t *testing.T) {
	root, app := initProject(t)
	_, ref := writeTaskJSON(t, root, "conflict-doc", "planning")
	cases := [][]string{
		{"doc", ref, "prd", "--refresh"},
		{"doc", ref, "--refresh", "--show"},
		{"doc", ref, "prd", "--show", "--set"},
	}
	for _, args := range cases {
		err := app.cmdTask(args)
		if _, ok := errors.AsType[*UsageError](err); !ok {
			t.Errorf("%v 应报用法错，实际 %v", args, err)
		}
	}
}

func TestTaskDocOnlineSetWritesSectionAndCache(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)

	app.Stdin = strings.NewReader("需求正文\n")
	if err := app.cmdTask([]string{"doc", ref, "prd", "--set", "--stdin"}); err != nil {
		t.Fatalf("在线 --set 失败: %v", err)
	}
	body := fx.current()
	if !strings.Contains(body, specrune.DocSectionMarker(specrune.DocPRD)) {
		t.Errorf("远端 body 缺 prd 标记:\n%s", body)
	}
	if !strings.Contains(body, "需求正文") || !strings.Contains(body, "初始描述") {
		t.Errorf("远端 body 丢了内容:\n%s", body)
	}

	slug := filepath.Base(taskDir)
	cached, ok := specrune.ReadCachedBody(root, slug)
	if !ok {
		t.Fatal("写回后应留下正文缓存")
	}
	if cached.Source != "github:o/r#5" {
		t.Errorf("缓存 source = %q", cached.Source)
	}
	if cached.Hash != specrune.BodyHash(body) {
		t.Errorf("缓存指纹与远端不一致")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(specrune.TaskDocCacheRel(root, slug)))); err != nil {
		t.Errorf("缓存文件不存在: %v", err)
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"doc", ref, "prd"}); err != nil {
		t.Fatalf("读分节失败: %v", err)
	}
	if !strings.Contains(app.out(), "需求正文") {
		t.Errorf("读到的 prd 分节 = %q", app.out())
	}
}

func TestTaskDocRefreshReportsDrift(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)
	slug := filepath.Base(taskDir)

	if err := specrune.WriteCachedBody(root, slug, "初始描述\n", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}
	// 远端被人手工改过。
	fx.setBody("人工改过的正文\n")

	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	if err := app.cmdTask([]string{"doc", ref, "--refresh"}); err != nil {
		t.Fatalf("--refresh 失败: %v", err)
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "不一致") {
		t.Errorf("应报出漂移，stderr = %q", app.Stderr.(*strings.Builder).String())
	}
	cached, ok := specrune.ReadCachedBody(root, slug)
	if !ok || !strings.Contains(cached.Body, "人工改过的正文") {
		t.Errorf("刷新后缓存没跟上远端: %+v", cached)
	}
}

func TestTaskDocRefreshRejectsLocalMode(t *testing.T) {
	root, app := initProject(t)
	_, ref := writeTaskJSON(t, root, "local-refresh", "planning")
	err := app.cmdTask([]string{"doc", ref, "--refresh"})
	if err == nil || !strings.Contains(err.Error(), "本地模式") {
		t.Fatalf("本地模式 --refresh 应报错并说明原因，实际 %v", err)
	}
}

func TestTaskDocOnlineWithoutCacheSaysHowToFix(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	_, app, ref, _ := onlineProject(t, fx)
	err := app.cmdTask([]string{"doc", ref, "prd"})
	if err == nil || !strings.Contains(err.Error(), "--refresh") {
		t.Fatalf("缺缓存时应指路 --refresh，实际 %v", err)
	}
}

func TestTrackerAdoptMigratesLocalMarkdown(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)
	slug := filepath.Base(taskDir)

	for name, content := range map[string]string{
		"prd.md":       "# 需求\n",
		"design.md":    "# 设计\n",
		"implement.md": "# 计划\n",
	} {
		if err := os.WriteFile(filepath.Join(taskDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := app.cmdTask([]string{"tracker", "adopt", ref}); err != nil {
		t.Fatalf("adopt 失败: %v", err)
	}
	body := fx.current()
	for _, want := range []string{specrune.DocSectionMarker("prd"), specrune.DocSectionMarker("design"),
		specrune.DocSectionMarker("implement"), "# 需求", "# 设计", "# 计划"} {
		if !strings.Contains(body, want) {
			t.Errorf("远端 body 缺 %q:\n%s", want, body)
		}
	}
	for _, name := range []string{"prd.md", "design.md", "implement.md"} {
		if fileExists(filepath.Join(taskDir, name)) {
			t.Errorf("%s 应已删除（避免双写）", name)
		}
	}
	cached, ok := specrune.ReadCachedBody(root, slug)
	if !ok || !strings.Contains(cached.Body, "# 设计") {
		t.Errorf("adopt 后缓存没写入: %+v", cached)
	}
}

func TestTrackerAdoptRemoveOnlyDeletesLocal(t *testing.T) {
	fx := newBodyFixture(t, specrune.DocSectionMarker(specrune.DocPRD)+"\n# 需求\n")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := os.WriteFile(filepath.Join(taskDir, "prd.md"), []byte("# 需求\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.cmdTask([]string{"tracker", "adopt", ref, "--remove"}); err != nil {
		t.Fatalf("adopt --remove 失败: %v", err)
	}
	if fileExists(filepath.Join(taskDir, "prd.md")) {
		t.Error("远端已有 prd 分节时，prd.md 应已删除")
	}
	if got := fx.current(); !strings.Contains(got, "# 需求") {
		t.Errorf("--remove 不该写远端，远端变成 %q", got)
	}
}

// TestTrackerAdoptRemoveKeepsLocalWhenRemoteEmpty：--remove 不写远端，所以远端没有
// 该分节时必须保留本地文件——否则正文两边都没了（R1-15）。
func TestTrackerAdoptRemoveKeepsLocalWhenRemoteEmpty(t *testing.T) {
	fx := newBodyFixture(t, "只有描述\n")
	_, app, ref, taskDir := onlineProject(t, fx)
	if err := os.WriteFile(filepath.Join(taskDir, "design.md"), []byte("# 设计\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	if err := app.cmdTask([]string{"tracker", "adopt", ref, "--remove"}); err != nil {
		t.Fatalf("adopt --remove 失败: %v", err)
	}
	if !fileExists(filepath.Join(taskDir, "design.md")) {
		t.Error("远端没有 design 分节时应保留本地 design.md")
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "design.md") {
		t.Errorf("保留本地时应有告警，stderr = %q", app.Stderr.(*strings.Builder).String())
	}
}

// TestRemoteStateHintOnlyForOpenRemote：归档提醒只看本地记的远端状态，
// closed 不提醒、没记也不提醒（R1-13）。
func TestRemoteStateHintOnlyForOpenRemote(t *testing.T) {
	cases := []struct{ state, want string }{
		{"open", "open"},
		{"active", "active"},
		{"closed", ""},
		{"", ""},
	}
	for _, c := range cases {
		root := t.TempDir()
		if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
			t.Fatal(err)
		}
		res, err := specrune.CreateTask(root, specrune.CreateParams{Title: "任务", Description: "描述", Slug: "hint"})
		if err != nil {
			t.Fatal(err)
		}
		if c.state != "" {
			if err := specrune.SetTaskMeta(res.TaskDir, "tracker_remote_state", c.state); err != nil {
				t.Fatal(err)
			}
		}
		task, err := specrune.LoadTask(res.TaskDir)
		if err != nil {
			t.Fatal(err)
		}
		hint := remoteStateHint(task)
		if c.want == "" {
			if hint != "" {
				t.Errorf("state=%q 不该提醒，得到 %q", c.state, hint)
			}
			continue
		}
		if !strings.Contains(hint, c.want) || !strings.Contains(hint, "task tracker push") {
			t.Errorf("state=%q 的提醒 = %q", c.state, hint)
		}
	}
}

func TestCacheBodyPrefersRemote(t *testing.T) {
	if got := cacheBody("本地拼的", "远端回来的\n"); got != "远端回来的\n" {
		t.Errorf("有远端正文时应用远端，得到 %q", got)
	}
	if got := cacheBody("本地拼的", ""); got != "本地拼的" {
		t.Errorf("远端回空时应用本地，得到 %q", got)
	}
}

func TestDriftSectionsReportsOnlyChangedDocs(t *testing.T) {
	before := "<!-- specrune:prd -->\n需求\n<!-- specrune:design -->\n设计\n"
	after := "<!-- specrune:prd -->\n需求\n<!-- specrune:design -->\n设计改了\n"
	got := driftSections(before, after)
	if len(got) != 1 || got[0] != "design" {
		t.Errorf("漂移分节 = %v，应为 [design]", got)
	}
	if got := driftSections(before, before); len(got) != 0 {
		t.Errorf("未变化时不该报漂移，得到 %v", got)
	}
}

func TestTaskShowOnlineShowsCacheAndTracker(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)
	slug := filepath.Base(taskDir)
	body := specrune.DocSectionMarker(specrune.DocPRD) + "\n需求正文\n"
	if err := specrune.WriteCachedBody(root, slug, body, "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"show", ref}); err != nil {
		t.Fatalf("task show 失败: %v", err)
	}
	out := app.out()
	if !strings.Contains(out, "github:o/r#5") {
		t.Errorf("task show 没显示追踪引用:\n%s", out)
	}
	if !strings.Contains(out, "正文缓存") {
		t.Errorf("task show 没显示缓存:\n%s", out)
	}
	// 在线模式的正文必须能直接读到（否则「task show」看不出需求是什么），
	// 且标签是分节而不是不存在的 md 文件（R1-03/R1-21）。
	if !strings.Contains(out, "需求正文") {
		t.Errorf("task show 没打印正文分节:\n%s", out)
	}
	if !strings.Contains(out, "prd 分节") || strings.Contains(out, "prd.md") {
		t.Errorf("在线模式的产物标签应是分节:\n%s", out)
	}
	if !strings.Contains(out, "远端状态: open") {
		t.Errorf("task show 没显示远端状态:\n%s", out)
	}
}

// TestTaskShowOnlineReportsDriftWithoutRewriting：能联网时 task show 判定漂移、
// 报出哪几节变了，但读命令不写缓存（R1-04/R1-12）。
func TestTaskShowOnlineReportsDriftWithoutRewriting(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)
	slug := filepath.Base(taskDir)
	cachedBody := specrune.DocSectionMarker(specrune.DocPRD) + "\n旧需求\n"
	if err := specrune.WriteCachedBody(root, slug, cachedBody, "github:o/r#5"); err != nil {
		t.Fatal(err)
	}
	fx.setBody(specrune.DocSectionMarker(specrune.DocPRD) + "\n新需求\n")
	before, ok := specrune.ReadCachedBody(root, slug)
	if !ok {
		t.Fatal("缓存应存在")
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"show", ref}); err != nil {
		t.Fatalf("task show 失败: %v", err)
	}
	out := app.out()
	if !strings.Contains(out, "漂移") || !strings.Contains(out, "prd") {
		t.Errorf("应报出 prd 分节漂移:\n%s", out)
	}
	cached, ok := specrune.ReadCachedBody(root, slug)
	if !ok || cached.Body != before.Body {
		t.Errorf("task show 不该改写缓存，现在是 %q", cached.Body)
	}
}

// TestTaskShowOnlineSurvivesOffline：抓不到远端时打缓存并说明，退出码仍是 0
// （注入与读命令都 fail-open）。
func TestTaskShowOnlineSurvivesOffline(t *testing.T) {
	fx := newBodyFixture(t, "初始描述\n")
	root, app, ref, taskDir := onlineProject(t, fx)
	slug := filepath.Base(taskDir)
	body := specrune.DocSectionMarker(specrune.DocPRD) + "\n需求正文\n"
	if err := specrune.WriteCachedBody(root, slug, body, "github:o/r#5"); err != nil {
		t.Fatal(err)
	}
	fx.srv.Close()

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"show", ref}); err != nil {
		t.Fatalf("离线时 task show 不该失败: %v", err)
	}
	out := app.out()
	if !strings.Contains(out, "抓不到远端") {
		t.Errorf("离线应说明为什么没有远端状态:\n%s", out)
	}
	if !strings.Contains(out, "需求正文") {
		t.Errorf("离线仍应打印缓存正文:\n%s", out)
	}
}
