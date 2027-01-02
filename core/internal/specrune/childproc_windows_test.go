//go:build windows

package specrune

import (
	"os/exec"
	"testing"

	"specrune/internal/disk"
)

// RunGitFull 是所有 git 调用的单点：守护进程（无控制台）派生 git.exe 时，
// 不加 CREATE_NO_WINDOW 就会每次分配可见控制台——注入时「若干黑框瞬间
// 消失」的直接来源。在这里结构性锁死，纯靠人工观察守不住。
func TestHideChildWindowCreationFlags(t *testing.T) {
	cmd := &exec.Cmd{}
	disk.HideChildWindow(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("应设置 SysProcAttr")
	}
	if got := cmd.SysProcAttr.CreationFlags; got&disk.CreateNoWindow == 0 {
		t.Fatalf("CreationFlags 应含 CREATE_NO_WINDOW(0x08000000), got 0x%08x", got)
	}
}
