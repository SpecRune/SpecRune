package specrune

import (
	"os"
	"strings"
)

// 任务核心迁入 internal/task 后，剩余 specrune 文件仍自用的通用小助手。
// 与 task 包内同名助手各自持有（10 行级），不建共享 testutil/helper 包。

func str(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// pathExists 报告 p 是否存在（文件或目录皆可）。
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
