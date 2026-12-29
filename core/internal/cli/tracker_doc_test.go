package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/tracker"
)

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

// TestInitTrackerPlatformFlagsImplyOnline：只给平台字段（不给 --tracker）
// 也是 online 意图。菜单已放行，若这里再静默忽略，用户拿着退出码 0 却什么都没配。
func TestInitTrackerPlatformFlagsImplyOnline(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker-type", "github", "--tracker-owner", "o",
		"--tracker-project", "r", "--tracker-token-env", "TRACKER_TEST_TOKEN",
		"--tracker-base-url", "http://127.0.0.1:1"}); code != 0 {
		t.Fatalf("退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	ext, ok := cfg.ExternalTracker()
	if !ok {
		t.Fatal("只给平台字段应该写 external_tracker 段")
	}
	if !ext.IsOnline() {
		t.Errorf("mode 应为 online，实际 %+v", ext)
	}
}

// TestInitTrackerPlatformFlagsDoNotRewriteExistingMode：段已存在时
// 平台字段只做一致性校验，不得触发 mode 推断（否则 `init --tracker-owner o`
// 会把已切到 local 的仓库默默改回 online）。
func TestInitTrackerPlatformFlagsDoNotRewriteExistingMode(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r",
		"--tracker-token-env", "TRACKER_TEST_TOKEN", "--tracker-base-url", "http://127.0.0.1:1"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	if code := app.Run([]string{"init", "--tracker", "local"}); code != 0 {
		t.Fatalf("切 local 退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	app.uiOut = nil
	app.uiErrEnv = nil
	if code := app.Run([]string{"init", "--tracker-owner", "o"}); code != 0 {
		t.Fatalf("重跑退出码 = %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if got := specrune.TrackerMode(root); got != tracker.ModeLocal {
		t.Errorf("平台字段不该改 mode，实际 %q", got)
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
	// 重绑输出流：ui/uiErr 惰性缓存了首次构建的 Env（绑定旧 writer），
	// 不清缓存的话断言会读到上一轮的缓冲区。
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	app.uiOut = nil
	app.uiErrEnv = nil
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "gitlab"}); code != 2 {
		t.Fatalf("平台不一致应退出 2，实际 %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "gitlab") {
		t.Errorf("报错应点明冲突值，stderr = %q", app.Stderr.(*strings.Builder).String())
	}
}

// TestInitTrackerPlatformFlagMismatchWithoutTrackerFlag：没给 `--tracker`
// 时的一致性校验也不能漏。之前只看 mode 为空就早退，`init --tracker-owner WRONG`
// 退出码 0、段里什么都没变——正是静默忽略。
func TestInitTrackerPlatformFlagMismatchWithoutTrackerFlag(t *testing.T) {
	app, _ := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	app.uiOut = nil
	app.uiErrEnv = nil
	if code := app.Run([]string{"init", "--tracker-owner", "WRONG"}); code != 2 {
		t.Fatalf("平台不一致应退出 2，实际 %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "WRONG") {
		t.Errorf("报错应点明冲突值，stderr = %q", app.Stderr.(*strings.Builder).String())
	}
}

// TestInitTrackerRejectsEmptyPlatformFlagValue：平台字段写成空值也是用法错。
// 取值比较会把空值当「没给」跳过，不拦就是退出 0、段里什么都没变。
func TestInitTrackerRejectsEmptyPlatformFlagValue(t *testing.T) {
	for _, flag := range []string{"--tracker-owner=", "--tracker-type=", "--tracker-base-url="} {
		app, root := newInitApp(t)
		if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
			"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
			t.Fatalf("首次 init 退出码 = %d", code)
		}
		app.Stdout = &strings.Builder{}
		app.Stderr = &strings.Builder{}
		app.uiOut = nil
		app.uiErrEnv = nil
		if code := app.Run([]string{"init", flag}); code != 2 {
			t.Fatalf("%s 应退出 2，实际 %d：%s", flag, code, app.Stderr.(*strings.Builder).String())
		}
		cfg, err := specrune.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		if ext, ok := cfg.ExternalTracker(); !ok || ext.Owner != "o" {
			t.Errorf("%s 不该改动段: %+v", flag, ext)
		}
	}
}

// TestInitTrackerRejectsBarePlatformFlag：平台字段裸用（末尾没取值，被当成布尔）
// 也是用法错——空值校验只看 raw() 字符串形态时看不到 bool 形态，退出 0 且段不变。
func TestInitTrackerRejectsBarePlatformFlag(t *testing.T) {
	app, _ := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "online", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	app.Stdout = &strings.Builder{}
	app.Stderr = &strings.Builder{}
	app.uiOut = nil
	app.uiErrEnv = nil
	if code := app.Run([]string{"init", "--tracker-owner"}); code != 2 {
		t.Fatalf("裸 --tracker-owner 应退出 2，实隖 %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
}

// TestInitTrackerLocalWithPlatformFlagsIsUsageError：`--tracker local` 配上平台
// 字段自相矛盾（本地模式不写段），静默丢弃等于拿着退出码 0 骗调用方。
func TestInitTrackerLocalWithPlatformFlagsIsUsageError(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init", "--tracker", "local", "--tracker-type", "github",
		"--tracker-owner", "o", "--tracker-project", "r"}); code != 2 {
		t.Fatalf("矛盾组合应退出 2，实际 %d：%s", code, app.Stderr.(*strings.Builder).String())
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.ExternalTracker(); ok {
		t.Error("矛盾组合不该写 external_tracker 段")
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

// TestInitTrackerRejectsEmptyModeValue：`--tracker=` 写了但没值，是用法错，
// 不能被当成「只给平台字段」推断成 online 吞掉。
func TestInitTrackerRejectsEmptyModeValue(t *testing.T) {
	for _, args := range [][]string{
		{"init", "--tracker=", "--tracker-type", "github", "--tracker-owner", "o", "--tracker-project", "r"},
		{"init", "--tracker"},
	} {
		app, root := newInitApp(t)
		if code := app.Run(args); code != 2 {
			t.Fatalf("%v 应退出 2，实际 %d：%s", args, code, app.Stderr.(*strings.Builder).String())
		}
		cfg, err := specrune.LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := cfg.ExternalTracker(); ok {
			t.Errorf("%v 不该写 external_tracker 段", args)
		}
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
		// GitLab 与 Azure 的词表：不覆盖的话这两个平台永远不会提醒。
		{"opened", "opened"},
		{"New", "New"},
		{"Doing", "Doing"},
		// 已收尾与未知空值都不提醒（含大小写与空格）。
		{"closed", ""},
		{" Closed ", ""},
		{"Resolved", ""},
		{"Removed", ""},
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
		hint := specrune.RemoteStateHint(task)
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

func TestRemoteStateHintSilentWhenPRLinked(t *testing.T) {
	root := t.TempDir()
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	res, err := specrune.CreateTask(root, specrune.CreateParams{Title: "任务", Description: "描述", Slug: "hint-pr"})
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"tracker_remote_state": "open",
		"pr_ref":               "github:o/r#12",
	} {
		if err := specrune.SetTaskMeta(res.TaskDir, k, v); err != nil {
			t.Fatal(err)
		}
	}
	task, err := specrune.LoadTask(res.TaskDir)
	if err != nil {
		t.Fatal(err)
	}
	// 有 PR 就靠 PR body 的 Closes 关 issue；收尾又发生在合并之前，此时远端必然还开着。
	if hint := specrune.RemoteStateHint(task); hint != "" {
		t.Errorf("有 pr_ref 时不该提醒 tracker push，得到 %q", hint)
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

// TestTrackerPushOnlineKeepsIssueBody：在线模式的正文权威在 issue 上，push 只能推
// 标题与状态。若 push 把 body 也发出去，一次收尾推送就会把 prd/design/implement
// 三节换成「描述 + — via SpecRune」——正文没了，而归档提醒恰好把这命令当收尾动作。
func TestTrackerPushOnlineKeepsIssueBody(t *testing.T) {
	body := specrune.DocSectionMarker(specrune.DocPRD) + "\n需求正文\n" +
		specrune.DocSectionMarker(specrune.DocDesign) + "\n设计正文\n" +
		specrune.DocSectionMarker(specrune.DocImplement) + "\n执行计划\n"
	fx := newBodyFixture(t, body)
	root, app, ref, taskDir := onlineProject(t, fx)

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("push 失败: %v\nstderr=%s", err, app.Stderr.(*strings.Builder).String())
	}
	if got := fx.current(); got != body {
		t.Errorf("在线模式 push 不得改正文:\n期望 %q\n得到 %q", body, got)
	}
	if len(fx.got) != 0 {
		t.Errorf("在线模式 push 不该发 body（收到 %d 次）", len(fx.got))
	}
	// 状态照旧同步（这是 push 的本职）。
	if got := fx.stateOf(); got != "open" {
		t.Errorf("planning 任务推到远端的状态 = %q，应为 open", got)
	}
	// 响应里的正文顺手落缓存：否则 push 完 `task show` 立刻报缓存缺失。
	cached, ok := specrune.ReadCachedBody(root, filepath.Base(taskDir))
	if !ok {
		t.Fatal("push 后应有正文缓存")
	}
	if cached.Hash != specrune.BodyHash(body) {
		t.Errorf("push 后缓存应与远端同指纹: %q", cached.Body)
	}
}

// TestTrackerPushOnlineCreatesIssueWithPRDSection：在线任务没有号码时 push 负责建号，
// 建号形态必须和 `task create` 一致（prd 分节 + 需求骨架），否则补建出来的 issue
// 在注入与拆分闸门里是「空需求」。
func TestTrackerPushOnlineCreatesIssueWithPRDSection(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fx := newTrackerFixture(t)
	writeTrackerConfig(t, root, fx.server.URL)
	if err := specrune.SetTrackerMode(root, tracker.ModeOnline); err != nil {
		t.Fatal(err)
	}
	_, ref := writeTaskJSON(t, root, "online-push-create", "planning")

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("push 失败: %v\nstderr=%s", err, app.Stderr.(*strings.Builder).String())
	}
	body, _ := (*fx.created)["body"].(string)
	if !strings.Contains(body, specrune.DocSectionMarker(specrune.DocPRD)) {
		t.Errorf("建号 body 缺 prd 分节:\n%s", body)
	}
	if !strings.Contains(body, "## Goal") {
		t.Errorf("建号 body 应是需求骨架:\n%s", body)
	}
	if _, ok := specrune.ReadCachedBody(root, ref); !ok {
		t.Error("建号后应写正文缓存")
	}
}

// TestTrackerPushLocalModeMirrorsMarkdown：本地模式的 issue 是 md 的镜像，body 必须
// 跟着 md 走——否则把在线模式的例外写成通用行为，本地模式就再也镜像不了了。
func TestTrackerPushLocalModeMirrorsMarkdown(t *testing.T) {
	root, app := initTrackerTestProject(t)
	fx := newTrackerFixture(t)
	writeTrackerConfig(t, root, fx.server.URL)
	taskDir, ref := writeTaskJSON(t, root, "local-push-mirror", "planning")
	// 先关联已存在的 issue #5，让 push 走更新路径（无号码时走建号，body 不同）。
	if err := specrune.SetTaskMeta(taskDir, "tracker", "github:o/r#5"); err != nil {
		t.Fatal(err)
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdTask([]string{"tracker", "push", ref}); err != nil {
		t.Fatalf("push 失败: %v\nstderr=%s", err, app.Stderr.(*strings.Builder).String())
	}
	body, _ := (*fx.updated)["body"].(string)
	if !strings.Contains(body, "PRD: `") {
		t.Errorf("本地模式应把 PRD 相对路径写进 body:\n%s", body)
	}
	if _, ok := specrune.ReadCachedBody(root, filepath.Base(taskDir)); ok {
		t.Error("本地模式不该写正文缓存")
	}
}
