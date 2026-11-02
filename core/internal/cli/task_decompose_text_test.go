package cli

import (
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// errTextOf 跑一遍命令，返回 stderr 文本与退出码。
//
// 这里能直接读 `app.Stderr`，是因为本文件的夹具都出自 `newInitApp`：
// 它的 Stderr 从一开始就是 `*strings.Builder`，`uiErr()` 惰性构建时缓存的
// 就是这个 writer（cli.go:49）。反过来，`newGapTestApp` 的 Stderr 是
// `io.Discard`——在那类 app 上事后再换 writer 也读不到拒绝文案，那些文案
// 断言只能放在本文件里（task_decompose_test.go 对应位置都有指针注释）。
func errTextOf(t *testing.T, app *App, args ...string) (string, int) {
	t.Helper()
	code := app.Run(args)
	return app.Stderr.(*strings.Builder).String(), code
}

// TestDecompositionGateRefusalText 钉住两条拒绝文案的关键措辞。
//
// 为什么单独钉文案：上表四个用例里，只有「超阈值拒」「未超阈值无理由拒」
// 走拒绝路径，而它们此前因为 `io.Discard` 读不到 stderr——文案错了也全绿。
// 闸门的价值一半在退出码，一半在「agent 拿到这句能直接动手」
// （req:cli-contract#cli-discovery-contract）。
func TestDecompositionGateRefusalText(t *testing.T) {
	t.Run("超阈值列出信号与两条路径", func(t *testing.T) {
		app, root, ref := newDecomposeTask(t, "gatetext")
		writePRDFor(t, root, ref, overThresholdPRD())

		msg, code := errTextOf(t, app, "task", "start", ref, "--context-key", "ws-t", "--allow-empty-context")
		if code != 1 {
			t.Fatalf("超阈值应退出码 1，实际 %d\n%s", code, msg)
		}
		for _, want := range []string{
			"未通过拆分判定",
			"验收标准 6 条（阈值 5）",
			"交付物 4 个（阈值 3）",
			"拆分:",
			"不拆:",
			"task set-decompose " + ref,
			"--parent " + ref,
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("拒绝文案缺 %q:\n%s", want, msg)
			}
		}
	})

	t.Run("未超阈值只说差一句理由", func(t *testing.T) {
		app, root, ref := newDecomposeTask(t, "gatetextclean")
		writePRDFor(t, root, ref, "# 任务\n\n## 验收标准\n\n- [ ] 只有一条\n")

		msg, code := errTextOf(t, app, "task", "start", ref, "--context-key", "ws-tc", "--allow-empty-context")
		if code != 1 {
			t.Fatalf("未超阈值但无理由应拒绝，退出码 %d\n%s", code, msg)
		}
		for _, want := range []string{"还没做过拆分判定", "specrune task set-decompose " + ref} {
			if !strings.Contains(msg, want) {
				t.Errorf("拒绝文案缺 %q:\n%s", want, msg)
			}
		}
	})
}

// TestSetDecomposeReasonEchoedByShow 钉住「理由写进去了、也读得回来」。
func TestSetDecomposeReasonEchoedByShow(t *testing.T) {
	app, _, ref := newDecomposeTask(t, "setecho")
	const reason = "单文件改动，三条验收都在同一个 CLI 分支内"
	if err := app.cmdTask([]string{"set-decompose", ref, reason}); err != nil {
		t.Fatalf("set-decompose: %v", err)
	}
	// 必须走 app.Run 而不是 app.cmdTask：`ui()` 同样把首个 Stdout 缓存在
	// uiOut 里（cli.go:42），直接调 cmdTask 后换 Stdout 读到的是空串。
	var sb strings.Builder
	app.Stdout = &sb
	app.uiOut = nil
	if code := app.Run([]string{"task", "show", ref}); code != 0 {
		t.Fatalf("show 退出码 %d\n%s", code, sb.String())
	}
	if !strings.Contains(sb.String(), reason) {
		t.Errorf("task show 应回声不拆理由:\n%s", sb.String())
	}
}

// TestFinishParentGateRefusalText 钉住父任务 finish 闸门的拒绝文案。
func TestFinishParentGateRefusalText(t *testing.T) {
	app, root, parent := newDecomposeTask(t, "finparent")
	child := createChildFor(t, app, parent, "finchild")
	if child == "" {
		t.Fatal("子任务未建出来")
	}
	if code := app.Run([]string{"task", "start", parent, "--context-key", "ws-fp", "--allow-empty-context"}); code != 0 {
		t.Fatalf("父任务应能开始，退出码 %d\n%s", code, app.Stderr)
	}

	msg, code := errTextOf(t, app, "task", "finish", "--context-key", "ws-fp")
	if code == 0 {
		t.Fatalf("子任务未完成时父任务 finish 应拒绝\n%s", msg)
	}
	if !strings.Contains(msg, "--force") {
		t.Errorf("拒绝文案应给出 --force 路径:\n%s", msg)
	}
	if !strings.Contains(msg, child) {
		t.Errorf("拒绝文案应列出未完成的子任务 %s:\n%s", child, msg)
	}
	_ = root
	_ = specrune.StatusPlanning
}

// TestFinishParentForceIsVisible 钉住 --force 越过时**文本路径**也留痕。
func TestFinishParentForceIsVisible(t *testing.T) {
	app, _, parent := newDecomposeTask(t, "finforce")
	if child := createChildFor(t, app, parent, "finforcechild"); child == "" {
		t.Fatal("子任务未建出来")
	}
	if code := app.Run([]string{"task", "start", parent, "--context-key", "ws-ff", "--allow-empty-context"}); code != 0 {
		t.Fatalf("父任务应能开始，退出码 %d\n%s", code, app.Stderr)
	}

	// 同 TestSetDecomposeReasonEchoedByShow：ui() 缓存首个 Stdout，换 writer 同时清 uiOut。
	var sb strings.Builder
	app.Stdout = &sb
	app.uiOut = nil
	if code := app.Run([]string{"task", "finish", "--force", "--context-key", "ws-ff"}); code != 0 {
		t.Fatalf("--force 应放行，退出码 %d\n%s", code, app.Stderr)
	}
	if !strings.Contains(sb.String(), "越过") {
		t.Errorf("文本路径必须说明越过了什么:\n%s", sb.String())
	}
}
