package cli

// 本文件锁 D1/D2/D4/D5 四条 CLI 输入面的边界（任务 10-11-fix-cli-surface）。
//
// 放在一个文件而不是各归各家，是因为四条是**同一类**回归：都是「用户以为
// 给了 A，实际得到 B」——旗标被吞、帮助触发执行、EOF 被当成同意、缺值静默
// 回退。单测逐条钉住输入 → 输出的映射，避免下次重构把它们改回去而无人察觉。

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/specrune"
)

// =============================================================================
// D1：取值回退的止步条件（req:backend/cli-command-surface#parse-args）
// =============================================================================

// TestParseArgsValueFallbackStopsAtFlagLikeToken：取值回退只对「像旗标的
// token」止步，`-x` 与 `--x` 都算，**纯数字不算**。
func TestParseArgsValueFallbackStopsAtFlagLikeToken(t *testing.T) {
	// 头号症状：`-f` 吞掉 `-y`，于是 `-y` 从未生效。
	flags := parseArgs([]string{"-f", "-y"}, "json")
	if !flags.boolFlag("y") {
		t.Error("-y 被 -f 吞成值了：boolFlag(y) 应为真")
	}
	if v := flags.flag("f"); v != "" {
		t.Errorf("-f 不该拿到取值，实际拿到 %q", v)
	}
	// 兜底：吞掉之后 flags 里就不该有这个键（flag() 返 "" 也可能来自
	// 「显式空值」，那条另由 raw() 区分）。
	if _, ok := flags.raw("f"); ok {
		t.Error("-f 不该进 flags")
	}

	// 长选项同一形态。
	long := parseArgs([]string{"--force", "--json"}, "json")
	if !long.boolFlag("json") {
		t.Error("--force 吞掉了 --json")
	}

	// 负数值必须仍能取到值：--offset -5。少这条判定就是用一个回归换另一个。
	neg := parseArgs([]string{"--offset", "-5"}, "json")
	if got := neg.flag("offset"); got != "-5" {
		t.Errorf("--offset 取值 = %q, want \"-5\"（负数值必须仍能取到）", got)
	}
	if neg.boolFlag("5") {
		t.Error("-5 不该被当成旗标记为布尔真")
	}

	// 一位负数同理（`--turns -1`）。
	one := parseArgs([]string{"--turns", "-1"}, "json")
	if got := one.flag("turns"); got != "-1" {
		t.Errorf("--turns 取值 = %q, want \"-1\"", got)
	}

	// 正常值不受影响。
	ok := parseArgs([]string{"--platform", "claude"}, "json")
	if got := ok.flag("platform"); got != "claude" {
		t.Errorf("--platform 取值 = %q, want claude", got)
	}

	// 裸 `-` 不是旗标：与 :328 把它当位置参数（留给 stdin 之类）一致，
	// 因此作为取值仍可被吃掉。
	dash := parseArgs([]string{"--cwd", "-"}, "json")
	if got := dash.flag("cwd"); got != "-" {
		t.Errorf("--cwd 取值 = %q, want \"-\"（裸横线不判为旗标）", got)
	}
	if got := parseArgs([]string{"-"}, "json").arg(0); got != "-" {
		t.Errorf("裸 - 仍是位置参数，实际 %q", got)
	}

	// `--` 是终止符（判定顺序表规则 1），不能被取值回退吞掉：`--repo -- -x`
	// 里 `-x` 必须留在位置参数，而不是让 repo 拿到 "--"、`-x` 被当选项。
	term := parseArgs([]string{"--repo", "--", "-x"}, "json")
	if _, ok := term.raw("repo"); ok {
		t.Errorf("--repo 吞掉了 `--` 终止符，取值 %q", term.flag("repo"))
	}
	if got := term.arg(0); got != "-x" {
		t.Errorf("`--` 之后的 `-x` 应留在位置参数，实际 arg(0)=%q", got)
	}

	// 末尾裸选项落 bools（供 D5 的「没给值」判定用）。
	tail := parseArgs([]string{"--dir"}, "json")
	if !tail.bools["dir"] {
		t.Error("末尾的裸 --dir 应记进 bools")
	}
	if _, present := tail.raw("dir"); present {
		t.Error("末尾的裸 --dir 不该进 flags")
	}
}

// =============================================================================
// D2：写操作子命令的 help 短路（req:cli-contract#cli-self-discovery-contract）
// =============================================================================

// TestTaskFinishHelpLeavesTaskStatusUntouched：本文件里判别力最强的一条。
//
// 只断言退出码是没用的——`task finish --help` 在短路失效时**也是**退出码 0、
// 也打印「已标记完成」式的成功输出，状态却被改了。所以断言点是 task.json。
func TestTaskFinishHelpLeavesTaskStatusUntouched(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, _ := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "帮助短路", "--slug", "helpcut", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	jsonDecompose(t, app, "helpcut") // 拆分闸门与本用例无关
	if err := app.cmdTask([]string{"start", "helpcut", "--context-key", "k1", "--allow-empty-context"}); err != nil {
		t.Fatalf("start: %v", err)
	}
	dir := filepath.Join(specrune.TasksDir(root), time.Now().Format("01-02")+"-helpcut")
	before := readTaskJSON(t, dir)

	// 只测选项位的 `-h`/`--help`：裸 `help` 在 parseArgs 里是位置参数而非旗标，
	// 属子命令位的形态，不由本短路负责（见 TestTaskWriteSubcommandsShortCircuitHelp）。
	//
	// **必须带 `--context-key k1`**：不带时 finish 找不到活跃任务（start 绑的是
	// k1），即便短路失效也不改状态——断言会恒真，测不出「help 触发执行」这个
	// bug。带上 k1 后短路若被删就会真把任务标记完成，这条断言才有判别力。
	for _, token := range []string{"-h", "--help"} {
		t.Run(token, func(t *testing.T) {
			if code := app.Run([]string{"task", "finish", token, "--repo", root, "--context-key", "k1"}); code != 0 {
				t.Fatalf("task finish %s 应退出码 0，实际 %d", token, code)
			}
			after := readTaskJSON(t, dir)
			if after["status"] != before["status"] {
				t.Fatalf("task finish %s 改了任务状态: %v -> %v（help 必须先于一切副作用）",
					token, before["status"], after["status"])
			}
		})
	}

	// 反证：短路没有把「标记完成」顺手做掉——真跑一次 finish 状态必须前进。
	if err := app.cmdTask([]string{"finish", "--repo", root, "--context-key", "k1"}); err != nil {
		t.Fatalf("真跑 finish: %v", err)
	}
	if got := readTaskJSON(t, dir)["status"]; got == before["status"] {
		t.Fatalf("真跑一次 finish 仍未改变 status（仍是 %v）：夹具没造出可观测差异", got)
	}
}

// TestTaskWriteSubcommandsShortCircuitHelp：task 组的**写操作**子命令在
// **选项位**认帮助令牌，打组帮助、退出码 0。
//
// 断言「输出含 specrune task」而非逐子命令文案：组级帮助已覆盖全部子命令，
// 逐子命令帮助是 req:cli-contract#cli-discovery-non-goals 的非目标。
//
// 刻意不含**裸** `help`：它在 parseArgs 里是位置参数而非旗标，而组内多处
// arg(0) 就是任务引用（`task archive help` 该归档名为 help 的任务）。
// 裸 help 的正确位置是子命令位，那里由 cmdTask 的 switch 兑现，
// help_test.go 的 TestGroupHelpCoversSubcommandList 已守着。
func TestTaskWriteSubcommandsShortCircuitHelp(t *testing.T) {
	for _, sub := range []string{
		"create", "start", "finish", "archive", "rename", "add-context",
		"add-subtask", "remove-subtask", "set-branch", "set-base-branch",
		"set-scope", "set-meta", "set-status",
	} {
		t.Run(sub, func(t *testing.T) {
			for _, token := range []string{"-h", "--help"} {
				app := newHelpApp(t)
				if code := app.Run([]string{"task", sub, token}); code != 0 {
					t.Errorf("specrune task %s %s 应退出码 0，实际 %d", sub, token, code)
				}
				out := stripANSI(app.Stdout.(*bytes.Buffer).String())
				if !strings.Contains(out, "specrune task") {
					t.Errorf("specrune task %s %s 未打组帮助:\n%s", sub, token, out)
				}
			}
		})
	}
}

// =============================================================================
// D4：confirmPrompt 的 EOF 语义
// =============================================================================

// TestConfirmAnswerEOFIsNoButEnterIsYes：EOF 与回车必须分开判。
//
// 只写「回车按是」这一条的话，EOF 改成「否」不会有任何用例变红——
// 而那正是本次要改的行为。这里两条都写死。
func TestConfirmAnswerEOFIsNoButEnterIsYes(t *testing.T) {
	cases := []struct {
		name string
		line string
		err  error
		want bool
	}{
		{"EOF 且无内容按否", "", errors.New("EOF"), false},
		{"EOF 但有内容仍按内容判", "y", errors.New("EOF"), true},
		{"EOF 且显式 n 按否", "n", errors.New("EOF"), false},
		{"回车按是", "\n", nil, true},
		{"显式 y", "y\n", nil, true},
		{"显式 Y", "Y\n", nil, true},
		{"显式 yes", "yes\n", nil, true},
		{"显式 n", "n\n", nil, false},
		{"显式 no", "no\n", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := confirmAnswer(c.line, c.err); got != c.want {
				t.Errorf("confirmAnswer(%q, %v) = %v, want %v", c.line, c.err, got, c.want)
			}
		})
	}
}

// =============================================================================
// D5：--dir 缺值显式报错
// =============================================================================

// TestInitDirWithoutValueIsUsageError：`--dir` 没给值必须报用法错（退出码 2），
// 而不是静默把脚手架写进 cwd。
func TestInitDirWithoutValueIsUsageError(t *testing.T) {
	cases := map[string][]string{
		"裸 --dir":   {"--dir", "--platform", "none"},
		"末尾的 --dir": {"--dir"},
		"--dir= 空值": {"--dir="},
		"--dir 空串":  {"--dir", ""},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			// app.Cwd 就是「用户以为在操作、实际会被回退到」的那一处：
			// 静默回退正是要在这里写出脚手架，所以它是本用例的反证点。
			app, cwd := newInitApp(t)
			full := append([]string{"--platform", "none"}, args...)
			err := app.cmdInit(full)
			if _, ok := errors.AsType[*UsageError](err); !ok {
				t.Fatalf("应返回 UsageError，实际: %v", err)
			}
			if code := app.Run(append([]string{"init"}, full...)); code != 2 {
				t.Errorf("退出码 = %d, want 2", code)
			}
			if _, serr := os.Stat(filepath.Join(cwd, ".specrune")); serr == nil {
				t.Error("缺值的 --dir 不该静默回退到 cwd 并写出 .specrune/")
			}
		})
	}
}

// TestTaskFinishRejectsForeignTaskRef：finish 只作用于当前绑定任务，位置参数
// 历来被静默忽略——finish <别的任务> 实际完成的是当前任务，曾把刚立项的任务
// 误标完成。现在参数与当前绑定不符必须报错且不改任何状态。
func TestTaskFinishRejectsForeignTaskRef(t *testing.T) {
	t.Setenv(specrune.EnvContextID, "")
	app, root, _ := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "当前任务", "--slug", "cur", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create cur: %v", err)
	}
	if err := app.cmdTask([]string{"create", "别的任务", "--slug", "other", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create other: %v", err)
	}
	// 拆分闸门：start 前必须做过拆分判定。本测试只测 finish 的参数校验，
	// 先写「不拆的理由」解开闸门。
	if err := app.cmdTask([]string{"set-decompose", "cur", "单测夹具，无需拆分"}); err != nil {
		t.Fatalf("set-decompose cur: %v", err)
	}
	if err := app.cmdTask([]string{"start", "cur", "--context-key", "k1", "--allow-empty-context"}); err != nil {
		t.Fatalf("start cur: %v", err)
	}
	curDir := filepath.Join(specrune.TasksDir(root), time.Now().Format("01-02")+"-cur")
	otherDir := filepath.Join(specrune.TasksDir(root), time.Now().Format("01-02")+"-other")
	before := readTaskJSON(t, curDir)

	err := app.cmdTask([]string{"finish", "other", "--repo", root, "--context-key", "k1"})
	if err == nil {
		t.Fatal("finish <非当前任务> 必须报错，实际成功")
	}
	if !strings.Contains(err.Error(), "other") {
		t.Fatalf("报错应点名被拒的任务，实际: %v", err)
	}
	after := readTaskJSON(t, curDir)
	if after["status"] != before["status"] {
		t.Fatalf("被拒的 finish 不许改当前任务状态: %v -> %v", before["status"], after["status"])
	}
	if st := readTaskJSON(t, otherDir)["status"]; st == "completed" {
		t.Fatal("被拒的 finish 不许把别的任务标完成")
	}
	// 正例：finish 当前任务（带与绑定一致的名字）照常工作。
	if err := app.cmdTask([]string{"finish", "cur", "--repo", root, "--context-key", "k1"}); err != nil {
		t.Fatalf("finish 当前任务（名字匹配）应成功: %v", err)
	}
}
