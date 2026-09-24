package platform

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

// osDescription 返回可读的系统描述，用于错误提示。
func osDescription() string {
	switch runtime.GOOS {
	case "windows":
		if v := windowsBuild(); v != "" {
			return fmt.Sprintf("Windows (build %s)", v)
		}
		return "Windows"
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}

// windowsBuild 从环境变量里推断构建号。
//
// 不调用 Win32 API：探测只在启动路径上跑一次，而调用 API 需要额外依赖。
// Windows 会设置 OS 环境变量（形如 `Windows_NT`），构建号则可以从
// `ver` 命令拿到；这里只在能被廉价解析时返回。
func windowsBuild() string {
	// Go 的 runtime 不暴露构建号，syscall 里也没有稳定接口。
	// 留空即可——错误提示里带上系统族已经足够定位问题。
	return ""
}

// ParseMajorMinorVersion 解析 "10.0.19041" 这类版本串，取主次版本。
func ParseMajorMinorVersion(v string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}
