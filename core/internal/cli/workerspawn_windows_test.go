//go:build windows

package cli

import (
	"os/exec"
	"syscall"
	"testing"
)

// supervisor 与 worker 都可能从无控制台的宿主链（daemon）派生，缺
// CREATE_NO_WINDOW 就会出可见黑框（supervisor 常驻、worker 常驻）。结构性
// 锁死两个入口的标志，纯靠人工观察守不住。
func TestWorkerAndSupervisorSpawnAttrs(t *testing.T) {
	cmd := &exec.Cmd{}
	applyWorkerSpawnAttrs(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("applyWorkerSpawnAttrs 应设置 SysProcAttr")
	}
	if got := cmd.SysProcAttr.CreationFlags; got&createNoWindow == 0 {
		t.Fatalf("worker CreationFlags 应含 CREATE_NO_WINDOW(0x08000000), got 0x%08x", got)
	}

	attr := supervisorProcAttr()
	if attr.CreationFlags&syscall.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("supervisor CreationFlags 应含 CREATE_NEW_PROCESS_GROUP, got 0x%08x", attr.CreationFlags)
	}
	if attr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("supervisor CreationFlags 应含 CREATE_NO_WINDOW(0x08000000), got 0x%08x", attr.CreationFlags)
	}
}
