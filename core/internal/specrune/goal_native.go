//go:build darwin || linux

package specrune

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

// LockNativeGoalSessions 与任务写入者共用会话锁。独立守卫没有恢复其他
// 操作的授权，也不能在无法取得内核锁时降级为无锁发布。
func LockNativeGoalSessions(root string) (func(), error) {
	dir := SessionsDir(root)
	name := dir + ".lock"
	lock, err := acquireRuntimeLockWithFlags(name, time.Now().Add(3*time.Second), syscall.O_NOFOLLOW|syscall.O_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("session lock unavailable: %w", err)
	}
	held, err := lock.file.Stat()
	actual, statErr := os.Lstat(name)
	if err != nil || statErr != nil || !held.Mode().IsRegular() || !os.SameFile(held, actual) {
		lock.release()
		return nil, fmt.Errorf("session lock replaced")
	}
	if _, err := os.Lstat(dir + pendingSuffix); !os.IsNotExist(err) {
		lock.release()
		return nil, fmt.Errorf("pending session changes require inspection")
	}
	return lock.release, nil
}

// NativeGoalBinding 复用完成任务时读取的绑定代次。归属不明时连活跃
// 任务也不返回，避免没有代次的 v1 回执误认其他会话的指针。
func NativeGoalBinding(root, key string) (ActiveTask, string) {
	active, id := resolveActiveBinding(root, ResolveOptions{ContextKeyOverride: key})
	if validTaskReference(active.TaskRef) {
		task, ok := goalBinding(root, key, active.TaskRef)
		if !ok || id != "" && id != task.binding {
			return ActiveTask{}, ""
		}
		return active, task.binding
	}

	// Unicode 任务不进观察窗口，仍须从同一份已核实归属的指针读出
	// 原引用和显式代次。无代次的旧指针只可供旧回执核查。
	pointer, err := readWorkflowPointer(SessionPath(root, key), key)
	if err != nil || stringValue(pointer[keyCurrentTask]) != active.TaskRef {
		return ActiveTask{}, ""
	}
	generation, stamped := pointer[keyWorkflowBinding]
	if stamped && (generation != id || !receiptID.MatchString(id)) || !stamped && id != "" {
		return ActiveTask{}, ""
	}
	return active, id
}

// ValidGoalBindingID 归档后已无会话指针，仍须检查回执中的绑定号格式。
func ValidGoalBindingID(id string) bool { return receiptID.MatchString(id) }
