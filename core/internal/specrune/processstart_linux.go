//go:build linux

package specrune

import (
	"os"
	"strconv"
	"strings"
)

// processStartToken 返回进程启动时刻指纹（/proc/<pid>/stat 的 starttime 字段）。
//
// 用途：消融锁记录持锁进程的启动指纹，避免 pid 被系统回收给无关进程后，
// 锁被永久判成「在用」（见 ablationstore.go 的 holderAlive）。
//
// 解析从**最后一个 ')'** 之后开始：comm 字段允许包含空格与括号（进程名
// 可以被改成任何东西），按第一个 ')' 切分会把字段数算错。
// 拿不到（进程已退、权限不足、procfs 不可用）返回 ""，调用方按「不确定」处理。
func processStartToken(pid int) string {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	text := string(raw)
	idx := strings.LastIndex(text, ")")
	if idx < 0 {
		return ""
	}
	fields := strings.Fields(text[idx+1:])
	// fields[0] 是第 3 字段（state），starttime 是第 22 字段。
	const starttimeIndex = 22 - 3
	if len(fields) <= starttimeIndex {
		return ""
	}
	return fields[starttimeIndex]
}
