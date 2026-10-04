package trellis

import "testing"

// 本文件锁 §35 的状态语义分层。三条断言守护的是**两个谓词的区别**：
// canceled 既不是「完成」也不是「在手工作」，把它错并进 IsTerminalStatus
// 会让父任务的进度数字失真，错漏出 IsUnboundStatus 会让会话继续往一个
// 已放弃的任务注入上下文。两边都不报错，只能靠断言钉住。
//
// 顺带钉住 ChildrenProgress 对「不在活跃状态表里」的既有约定（归档把目录
// 移走 → 按已完成计）。canceled 任务归档后会走到这条分支，因此
// 「canceled 不计入进度」只对**仍在活跃树**的取消任务成立——这是已知的
// 边界，写在 §35 里，这里让它可见而不是靠人记得。

func TestIsTerminalStatusExcludesCanceled(t *testing.T) {
	// 完成的只有两个值。canceled 加进来会让 [n/m done] 把放弃的子任务算完成。
	for _, s := range []string{StatusCompleted, StatusDone} {
		if !IsTerminalStatus(s) {
			t.Errorf("%q 应算完成", s)
		}
	}
	for _, s := range []string{StatusCanceled, StatusPlanning, StatusInProgress, ""} {
		if IsTerminalStatus(s) {
			t.Errorf("%q 不应算完成（§35）", s)
		}
	}
}

func TestIsUnboundStatusCoversCanceled(t *testing.T) {
	// 解绑面比完成面宽：取消的任务不再是在手工作，但不等于做完。
	for _, s := range []string{StatusCompleted, StatusDone, StatusCanceled} {
		if !IsUnboundStatus(s) {
			t.Errorf("%q 应解除会话绑定", s)
		}
	}
	for _, s := range []string{StatusPlanning, StatusInProgress, ""} {
		if IsUnboundStatus(s) {
			t.Errorf("%q 是在手工作，不应解绑", s)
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

// TestValidTaskStatusAcceptsCanceled：写入口白名单必须放行 canceled，
// 否则 CLI 会把它转成 UsageError——那样这个状态就只是磁盘上的字符串。
func TestValidTaskStatusAcceptsCanceled(t *testing.T) {
	if !ValidTaskStatus(StatusCanceled) {
		t.Error("canceled 必须在写入口白名单内")
	}
	// 词表写死，不复用生产清单：要守护的正是词表本身。
	for _, s := range []string{"planning", "in_progress", "completed", "done", "canceled"} {
		if !ValidTaskStatus(s) {
			t.Errorf("可用状态 %q 被拒", s)
		}
	}
	for _, s := range []string{"", "cancel", "cancelled", "CANCELED", "donee"} {
		if ValidTaskStatus(s) {
			t.Errorf("非法状态 %q 被放行", s)
		}
	}
}
