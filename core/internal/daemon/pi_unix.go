//go:build !windows

package daemon

import "os/exec"

// hideSubagentWindow 非 Windows 没有控制台窗口的概念，无需处理。
//
// 与 Windows 版保持同一签名，调用方不感知平台差异。
func hideSubagentWindow(*exec.Cmd) {}
