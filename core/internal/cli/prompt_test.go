package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWrite(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 本文件覆盖交互命令面的纯逻辑：apply-to-all 状态机
// （applyConflictChoice）、迁移三选一映射（applyMigrationChoice）、
// 以及 init 助手的非交互行为。
// 真实终端读入不在这里测；
// chooseOption 在非交互 stdin 上的空返回是
// 「安全兜底」契约的一部分，单独锁定。

func TestApplyConflictChoice(t *testing.T) {
	var applyAll string

	if got := applyConflictChoice("overwrite", &applyAll); got != "overwrite" || applyAll != "" {
		t.Errorf("overwrite: got %q applyAll=%q", got, applyAll)
	}
	if got := applyConflictChoice("skip-all", &applyAll); got != "skip" || applyAll != "skip" {
		t.Errorf("skip-all: got %q applyAll=%q", got, applyAll)
	}
	if got := applyConflictChoice("create-new-all", &applyAll); got != "create-new" || applyAll != "create-new" {
		t.Errorf("create-new-all: got %q applyAll=%q", got, applyAll)
	}
	if got := applyConflictChoice("", &applyAll); got != "" {
		t.Errorf("空选择应返回空串，得到 %q", got)
	}
}

func TestApplyMigrationChoice(t *testing.T) {
	cases := map[string]string{
		"backup-rename": "backup-rename",
		"proceed":       "proceed",
		"skip":          "skip",
		"":              "",
		"bogus":         "",
	}
	for in, want := range cases {
		if got := string(applyMigrationChoice(in)); got != want {
			t.Errorf("applyMigrationChoice(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestChooseOptionNonInteractiveReturnsEmpty(t *testing.T) {
	// 管道/测试注入的 stdin 不是终端：安全兜底契约——返回空串，由调用方
	// 走各自的非交互分支，绝不挂住等输入。
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("1\n")}
	if got := app.chooseOption("选一个：", conflictOptions(), 1); got != "" {
		t.Errorf("非交互 chooseOption = %q, 期望空串", got)
	}
}

// 空设备也不是终端：跟随链 spawn `update --yes` 时不设 cmd.Stdin，子进程拿到的
// 正是 os.DevNull。按字符设备位它会被判成终端，交互入口因此被误开。
func TestStdinInteractiveRejectsNullDevice(t *testing.T) {
	devnull, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devnull.Close() })

	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: devnull}
	if app.stdinInteractive() {
		t.Fatalf("os.DevNull（%s）不是终端", os.DevNull)
	}
	if got := app.chooseOption("选一个：", conflictOptions(), 1); got != "" {
		t.Errorf("空设备 stdin 上 chooseOption = %q, 期望空串", got)
	}
}

func TestAskDeveloperNameReadsUntilNonEmpty(t *testing.T) {
	// 空行不认（必答），第二行才是名字。
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("\nbob\n")}
	name, err := app.askDeveloperNameSuggested("")
	if err != nil {
		t.Fatal(err)
	}
	if name != "bob" {
		t.Errorf("name = %q, 期望 bob", name)
	}

	// 回车采纳建议名（git user.name 只作回车默认，不静默采用）。
	app = &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("\n")}
	if name, err = app.askDeveloperNameSuggested("git-name"); err != nil || name != "git-name" {
		t.Errorf("name = %q err = %v, 期望 git-name", name, err)
	}

	// 只有空行且无建议 → EOF → 明确报错而不是编一个名字。
	app = &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader("\n")}
	if _, err := app.askDeveloperNameSuggested(""); err == nil {
		t.Fatal("空输入 EOF 应报错")
	}
}

func TestInitializedWithTasks(t *testing.T) {
	root := t.TempDir()
	app := &App{Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Cwd: root}

	if app.initializedWithTasks(root) {
		t.Fatal("未初始化的目录不该判定为已初始化")
	}

	// 有 workflow.md 但任务目录空（.gitkeep / archive 不算任务）→ 不弹菜单，
	// 走完整流程。
	mustWrite(t, root, ".specrune/workflow.md", "x")
	mustWrite(t, root, ".specrune/tasks/.gitkeep", "")
	if app.initializedWithTasks(root) {
		t.Fatal("任务目录为空不该判定为已初始化（中断恢复走完整流程）")
	}

	mustWrite(t, root, ".specrune/tasks/01-01-foo/task.json", "{}")
	if !app.initializedWithTasks(root) {
		t.Fatal("有任务目录应判定为已初始化")
	}
}

// TestInitPreviewGate：一屏预览只在「交互终端 + 没表达任何具体意图」时出现。
// 逐成员枚举——每一个显式旗标都必须能跳过屏，漏一个就是「给了旗标却先弹一屏」：
// 屏跑在 resolveTrackerInit 之前，放行错一处，追踪旗标就落到屏后。
func TestInitPreviewGate(t *testing.T) {
	boolFlags := []string{"force", "json", "verbose", "help", "h"}
	cases := []struct {
		name        string
		args        []string
		initialized bool
		interactive bool
		developer   string
		typeFlag    string
		packages    map[string]string
		want        bool
	}{
		{name: "交互 + 无旗标 → 进屏", initialized: true, interactive: true, want: true},
		{name: "未初始化也进屏", interactive: true, want: true},
		{name: "非交互 → 不进屏", initialized: true},
		{name: "--tracker local 跳过", args: []string{"--tracker", "local"}, initialized: true, interactive: true},
		{name: "--tracker online 跳过", args: []string{"--tracker", "online", "--tracker-type", "github"}, initialized: true, interactive: true},
		{name: "--tracker-type 单独也跳过", args: []string{"--tracker-type", "github"}, initialized: true, interactive: true},
		{name: "--tracker-owner 跳过", args: []string{"--tracker-owner", "o"}, initialized: true, interactive: true},
		{name: "--tracker-project 跳过", args: []string{"--tracker-project", "r"}, initialized: true, interactive: true},
		{name: "--tracker-token-env 跳过", args: []string{"--tracker-token-env", "TOK"}, initialized: true, interactive: true},
		{name: "--tracker-base-url 跳过", args: []string{"--tracker-base-url", "http://x"}, initialized: true, interactive: true},
		{name: "下划线别名同样跳过", args: []string{"--tracker_owner", "o"}, initialized: true, interactive: true},
		{name: "--tracker= 空值也算意图", args: []string{"--tracker="}, initialized: true, interactive: true},
		{name: "--developer 跳过", developer: "ada", initialized: true, interactive: true},
		{name: "--json 跳过", args: []string{"--json"}, initialized: true, interactive: true},
		{name: "--force 跳过", args: []string{"--force"}, initialized: true, interactive: true},
		{name: "--package 跳过", packages: map[string]string{"api": "svc/api"}, initialized: true, interactive: true},
		{name: "--type 跳过", typeFlag: "backend", initialized: true, interactive: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags := parseArgs(tc.args, boolFlags...)
			// 已初始化与否不进判据：它只让屏上多一行「将重初始化」。
			_ = tc.initialized
			got := initPreviewGate(tc.interactive, flags.boolFlag("json"), flags.boolFlag("force"),
				flags, tc.developer, tc.typeFlag, tc.packages)
			if got != tc.want {
				t.Errorf("进屏 = %v，期望 %v（args=%v）", got, tc.want, tc.args)
			}
		})
	}
}

func TestSortedDetectedPackages(t *testing.T) {
	got := sortedDetectedPackages(map[string]string{"b": "zeta", "a": "alpha"})
	if len(got) != 2 || got[0].path != "alpha" || got[1].path != "zeta" {
		t.Errorf("排序结果异常: %v", got)
	}
}
