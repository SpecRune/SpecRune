package specrune

import "testing"

// 本文件锁 req:task-lifecycle#task-cancel-and-setmeta + req:task-lifecycle#terminal-state-done-merge 的状态语义分层。断言守护的是**三个谓词的区别**：
// canceled 既不是「完成」也不是「在手工作」，completed 则是「完成」但**不是**
// 「须清指针」——把它错并进 IsUnboundStatus 会让 completed 面包屑永远渲染不出来
// （这正是 req:task-lifecycle#terminal-state-done-merge 修的那个缺陷），错漏出 IsTerminalStatus 会让进度数字失真。
// 三边都不报错，只能靠断言钉住。
//
// 顺带钉住 ChildrenProgress 对「不在活跃状态表里」的既有约定（归档把目录
// 移走 → 按已完成计）。canceled 任务归档后会走到这条分支，因此
// 「canceled 不计入进度」只对**仍在活跃树**的取消任务成立——这是已知的
// 边界，写在 req:task-lifecycle#task-cancel-and-setmeta 里，这里让它可见而不是靠人记得。

func TestIsTerminalStatusExcludesCanceled(t *testing.T) {
	// 完成的只有两个值。canceled 加进来会让 [n/m done] 把放弃的子任务算完成。
	// `done` 仍在：req:task-lifecycle#terminal-state-done-merge 把它从**写入口**删了，但读侧必须继续认，否则老仓库的
	// [n/m done] 会倒退。
	for _, s := range []string{StatusCompleted, StatusDone} {
		if !IsTerminalStatus(s) {
			t.Errorf("%q 应算完成", s)
		}
	}
	for _, s := range []string{StatusCanceled, StatusPlanning, StatusInProgress, ""} {
		if IsTerminalStatus(s) {
			t.Errorf("%q 不应算完成（req:task-lifecycle#task-cancel-and-setmeta）", s)
		}
	}
}

func TestIsUnboundStatusOnlyCanceled(t *testing.T) {
	// req:task-lifecycle#terminal-state-done-merge：解绑的触发条件是「不会再需要上下文」= 取消，不是「做完了」。
	// 完成之后恰恰还需要——completed 面包屑靠指针存活才渲染得出。
	if !IsUnboundStatus(StatusCanceled) {
		t.Error("canceled 必须解除会话绑定")
	}
	// 这三条是本次修复的核心：它们曾经为真，于是 completed 块从未出现过。
	for _, s := range []string{StatusCompleted, StatusDone} {
		if IsUnboundStatus(s) {
			t.Errorf("%q 不应解绑（req:task-lifecycle#terminal-state-done-merge）：解绑后 [workflow-state:completed] 永远渲染不出来", s)
		}
	}
	for _, s := range []string{StatusPlanning, StatusInProgress, ""} {
		if IsUnboundStatus(s) {
			t.Errorf("%q 是在手工作，不应解绑", s)
		}
	}
}

func TestIsActiveTaskExcludesFinishedAndCanceled(t *testing.T) {
	// MY TASKS 注入给 agent 的「在手工作」清单。req:task-lifecycle#terminal-state-done-merge 收窄 IsUnboundStatus 之后，
	// 它只剩 canceled——用 !IsUnboundStatus 表达会让 completed 混回来，
	// 那是 req:task-lifecycle#task-cancel-and-setmeta 修过的既有不一致，不能原样装回去。
	for _, s := range []string{StatusPlanning, StatusInProgress} {
		if !IsActiveTask(s) {
			t.Errorf("%q 应算在手工作", s)
		}
	}
	for _, s := range []string{StatusCompleted, StatusDone, StatusCanceled} {
		if IsActiveTask(s) {
			t.Errorf("%q 不应算在手工作（都在等归档）", s)
		}
	}
}

func TestChildrenProgressSkipsCanceledChild(t *testing.T) {
	statuses := map[string]string{"kid-a": StatusCompleted, "kid-b": StatusCanceled}

	// 取消的子任务不算完成：1/2 而不是 2/2。
	if got, want := ChildrenProgress([]string{"kid-a", "kid-b"}, statuses), " [1/2 done]"; got != want {
		t.Errorf("含 canceled 子任务时进度 = %q, want %q", got, want)
	}

	// 既有行为不变：完成 + 缺失（已归档）都按完成计。
	if got, want := ChildrenProgress([]string{"kid-a", "kid-gone"}, statuses), " [2/2 done]"; got != want {
		t.Errorf("子任务归档后进度 = %q, want %q", got, want)
	}
}

// TestChildrenProgressUnchangedByRevivingCanceled：req:task-workflow#task-start-revives-canceled 的 F7。
//
// 捡回把 canceled 翻成 in_progress，而 IsTerminalStatus 只认 completed ∨ done，
// 所以两个状态都不计入 done——进度数字不该动。若它动了，父任务的 `[n/m done]`
// 会因为一次「重新开工」而失真。
func TestChildrenProgressUnchangedByRevivingCanceled(t *testing.T) {
	children := []string{"kid-a"}
	before := ChildrenProgress(children, map[string]string{"kid-a": StatusCanceled})
	after := ChildrenProgress(children, map[string]string{"kid-a": StatusInProgress})

	if before != after {
		t.Errorf("捡回 canceled 子任务后进度从 %q 变成 %q（应无变化）", before, after)
	}
	if want := " [0/1 done]"; after != want {
		t.Errorf("捡回后进度 = %q, want %q", after, want)
	}
}

// TestValidTaskStatusAcceptsCanceled：写入口白名单必须放行 canceled，
// 否则 CLI 会把它转成 UsageError——那样这个状态就只是磁盘上的字符串。
func TestValidTaskStatusAcceptsCanceled(t *testing.T) {
	if !ValidTaskStatus(StatusCanceled) {
		t.Error("canceled 必须在写入口白名单内")
	}
	// 词表写死，不复用生产清单：要守护的正是词表本身。req:task-lifecycle#terminal-state-done-merge 起是**四值**。
	for _, s := range []string{"planning", "in_progress", "completed", "canceled"} {
		if !ValidTaskStatus(s) {
			t.Errorf("可用状态 %q 被拒", s)
		}
	}
	// `done` 是本次要删的那一项。它与 completed 无行为差异，留着等于词表永不收敛。
	// 读侧仍认（IsTerminalStatus 覆盖了它），所以老仓库不受影响。
	if ValidTaskStatus(StatusDone) {
		t.Error("done 必须从写入口白名单移除（req:task-lifecycle#terminal-state-done-merge）")
	}
	for _, s := range []string{"", "cancel", "cancelled", "CANCELED", "donee", "Done"} {
		if ValidTaskStatus(s) {
			t.Errorf("非法状态 %q 被放行", s)
		}
	}
}
