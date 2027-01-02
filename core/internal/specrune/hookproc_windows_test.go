//go:build windows

package specrune

import (
	"os"
	"os/exec"
	"syscall"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// detachHookProcess 的两个标志各管一件事：CREATE_NEW_PROCESS_GROUP 防
// Ctrl-C 穿透，CREATE_NO_WINDOW 防无控制台宿主派生钩子时闪黑框。漏掉
// 任何一个的表现都只在特定宿主形态下出现，纯靠人工观察守不住，在这里
// 结构性锁死。
func TestDetachHookProcessCreationFlags(t *testing.T) {
	cmd := &exec.Cmd{}
	disk.DetachHookProcess(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("应设置 SysProcAttr")
	}
	got := cmd.SysProcAttr.CreationFlags
	if got&syscall.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("CreationFlags 应含 CREATE_NEW_PROCESS_GROUP, got 0x%08x", got)
	}
	if got&disk.CreateNoWindow == 0 {
		t.Fatalf("CreationFlags 应含 CREATE_NO_WINDOW(0x08000000), got 0x%08x", got)
	}
}

// TestPrepareHookCmdSetsCreationFlagsBeforeStart 钉住「Start 前隔离已就位」。
//
// 与 TestDetachHookProcessCreationFlags 同一判据，但走 runHookCommand 真正
// 使用的 helper：隔离若从 helper 里漏掉（或又被挪回 Start 之后），这里红。
func TestPrepareHookCmdSetsCreationFlagsBeforeStart(t *testing.T) {
	cmd := config.PrepareHookCmd("exit 0", t.TempDir(), os.Environ())
	if cmd.Process != nil {
		t.Fatal("prepareHookCmd 不得在 Start 前持有进程句柄")
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("应设置 SysProcAttr")
	}
	got := cmd.SysProcAttr.CreationFlags
	if got&syscall.CREATE_NEW_PROCESS_GROUP == 0 || got&disk.CreateNoWindow == 0 {
		t.Fatalf("CreationFlags 应同时含两个标志, got 0x%08x", got)
	}
}
