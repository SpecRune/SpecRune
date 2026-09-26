package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mustWrite 建目录 + 落文件，路径相对 root（本文件专用的写入辅助）。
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

// 本文件覆盖交互命令面的纯逻辑：选项解析（parseChoice）、apply-to-all
// 状态机（applyConflictChoice）、迁移三选一映射（applyMigrationChoice）、
// 以及 init 助手的非交互行为。真实终端读入不在这里测（需要真 TTY，见
// init_test.go 顶部注释）；chooseOption 在非交互 stdin 上的空返回是
// 「安全兜底」契约的一部分，单独锁定。

func TestParseChoice(t *testing.T) {
	items := []optionItem{
		{label: "覆盖", value: "overwrite"},
		{label: "跳过", value: "skip"},
		{label: "生成副本", value: "create-new"},
	}
	cases := []struct {
		line       string
		defaultIdx int
		want       int
	}{
		{line: "", defaultIdx: 1, want: 1},            // 回车 = 默认
		{line: "\n", defaultIdx: 0, want: 0},          // 换行也算回车
		{line: "  \n", defaultIdx: 2, want: 2},        // 空白 = 回车
		{line: "1", defaultIdx: 1, want: 0},           // 序号从 1 起
		{line: "3\n", defaultIdx: 0, want: 2},         // 序号带换行
		{line: "skip", defaultIdx: 0, want: 1},        // 选项值直输
		{line: "OVERWRITE\n", defaultIdx: 0, want: 0}, // 值匹配大小写不敏感
		{line: "0", defaultIdx: 0, want: -1},          // 序号越界（下）
		{line: "4", defaultIdx: 0, want: -1},          // 序号越界（上）
		{line: "abc", defaultIdx: 0, want: -1},        // 无匹配
	}
	for _, tc := range cases {
		if got := parseChoice(tc.line, items, tc.defaultIdx); got != tc.want {
			t.Errorf("parseChoice(%q, default=%d) = %d, 期望 %d", tc.line, tc.defaultIdx, got, tc.want)
		}
	}
}

func TestApplyConflictChoice(t *testing.T) {
	var applyAll string

	// 单文件动作原样通过，不触碰 applyAll。
	if got := applyConflictChoice("overwrite", &applyAll); got != "overwrite" || applyAll != "" {
		t.Errorf("overwrite: got %q applyAll=%q", got, applyAll)
	}
	// apply-to-all：返回对应单文件动作，并记入 applyAll。
	if got := applyConflictChoice("skip-all", &applyAll); got != "skip" || applyAll != "skip" {
		t.Errorf("skip-all: got %q applyAll=%q", got, applyAll)
	}
	if got := applyConflictChoice("create-new-all", &applyAll); got != "create-new" || applyAll != "create-new" {
		t.Errorf("create-new-all: got %q applyAll=%q", got, applyAll)
	}
	// 空选择（非交互）返回空串，交由调用方兜底。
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
	mustWrite(t, root, ".trellis/workflow.md", "x")
	mustWrite(t, root, ".trellis/tasks/.gitkeep", "")
	if app.initializedWithTasks(root) {
		t.Fatal("任务目录为空不该判定为已初始化（中断恢复走完整流程）")
	}

	// 出现真实任务目录 → 已初始化。
	mustWrite(t, root, ".trellis/tasks/01-01-foo/task.json", "{}")
	if !app.initializedWithTasks(root) {
		t.Fatal("有任务目录应判定为已初始化")
	}
}

func TestSortedDetectedPackages(t *testing.T) {
	got := sortedDetectedPackages(map[string]string{"b": "zeta", "a": "alpha"})
	if len(got) != 2 || got[0].path != "alpha" || got[1].path != "zeta" {
		t.Errorf("排序结果异常: %v", got)
	}
}
