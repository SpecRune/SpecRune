package specrune

import "os"

// 任务/会话/workflow 迁出后，剩余 specrune 文件仍自用的通用小助手。
// 通用字符串助手（firstNonEmpty 等）已下沉 internal/disk；各包自持 10 行级小助手，
// 不建共享 testutil/helper 包。

// pathExists 报告 p 是否存在（文件或目录皆可）。
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
