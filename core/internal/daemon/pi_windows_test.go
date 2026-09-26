//go:build windows

package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/ipc"
)

// assertHidden 断言 SysProcAttr 带窗口隐藏标志。
//
// 这是本包对「子代理派发不闪黑框」的结构性锁死：daemon 以 DETACHED_PROCESS
// 运行、没有控制台可继承，漏掉 CREATE_NO_WINDOW 时每个子代理都会新开一个
// 挂全程的黑框——纯属性断言无法捕获「守护进程场景下才会暴露」的回归，
// 所以在构造层钉死。
func assertHidden(t *testing.T, creationFlags uint32, hideWindow bool) {
	t.Helper()
	if !hideWindow {
		t.Fatal("SysProcAttr.HideWindow 应为 true")
	}
	if creationFlags&createNoWindow == 0 {
		t.Fatalf("CreationFlags 应含 CREATE_NO_WINDOW(0x08000000), got 0x%08x", creationFlags)
	}
}

// 伪造一套能让 ResolvePiCommand 成功的最小 shim 环境：
// findPiShim 认 SPECRUNE_PI_BIN，findNode 只对 shimDir/node.exe 做 os.Stat、
// 入口脚本同理——都不执行，空文件即可。这样内置 Pi 路径的测试不依赖本机
// 是否真装了 Pi。
func fakePiShim(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	shim := filepath.Join(dir, "pi.cmd")
	files := map[string]string{
		shim: "@ECHO off\r\nnode \"%~dp0\\cli.js\" %*\r\n",
		// findNode 命中的本地 node.exe 与解析出的入口脚本，均只需存在。
		filepath.Join(dir, "node.exe"): "",
		filepath.Join(dir, "cli.js"):   "",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SPECRUNE_PI_BIN", shim)
}

func TestBuildSubagentCommandHidesWindowCustomCommand(t *testing.T) {
	cmd, err := buildSubagentCommand(context.Background(),
		ipc.SubagentSpawnParams{Command: "cmd", Args: []string{"/c", "echo", "hi"}}, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("--command 路径应设置 SysProcAttr")
	}
	assertHidden(t, cmd.SysProcAttr.CreationFlags, cmd.SysProcAttr.HideWindow)
}

func TestBuildSubagentCommandHidesWindowBuiltinPi(t *testing.T) {
	fakePiShim(t)
	cmd, err := buildSubagentCommand(context.Background(),
		ipc.SubagentSpawnParams{}, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("内置 Pi 路径应设置 SysProcAttr")
	}
	assertHidden(t, cmd.SysProcAttr.CreationFlags, cmd.SysProcAttr.HideWindow)
}

// 两条路径都必须在已有属性上叠加而不是整体替换——将来若有人在这里引入
// CREATE_NEW_PROCESS_GROUP 之类的标志，隐藏标志不能把它冲掉。
func TestHideSubagentWindowPreservesExistingFlags(t *testing.T) {
	cmd, err := buildSubagentCommand(context.Background(),
		ipc.SubagentSpawnParams{Command: "cmd"}, "prompt")
	if err != nil {
		t.Fatal(err)
	}
	cmd.SysProcAttr.CreationFlags |= 0x00000200 // CREATE_NEW_PROCESS_GROUP
	hideSubagentWindow(cmd)
	assertHidden(t, cmd.SysProcAttr.CreationFlags, cmd.SysProcAttr.HideWindow)
	if cmd.SysProcAttr.CreationFlags&0x00000200 == 0 {
		t.Fatalf("已有标志应被保留, got 0x%08x", cmd.SysProcAttr.CreationFlags)
	}
}
