package config

import (
	"os"
	"path/filepath"

	"specrune/internal/disk"
)

// ProjectDisabled 判定仓库根是否处于「自动激活禁用」状态。
//
// 统一判据：!isDir(root/.specrune) || exists(root/.specrune-disabled)。
// 没有 `.specrune/` 视为非 SpecRune 项目；标记文件是项目级显式开关。
// 两者都只关闭自动注入与宿主插件——显式 CLI 命令（task / context / session）
// 由用户主动调用，不受影响。
func ProjectDisabled(root string) bool {
	info, err := os.Stat(filepath.Join(root, disk.DirWorkflow))
	if err != nil || !info.IsDir() {
		return true
	}
	_, err = os.Lstat(filepath.Join(root, disk.FileProjectDisabled))
	return err == nil
}

// ProjectDisabledReason 返回项目被禁用的原因；未禁用时返回空串。
//
// 与 ProjectDisabled 同源，只用于 doctor 这类需要人读原因的低频路径。
func ProjectDisabledReason(root string) string {
	if info, err := os.Stat(filepath.Join(root, disk.DirWorkflow)); err != nil || !info.IsDir() {
		return "缺少 " + disk.DirWorkflow + "/ 目录（项目未初始化）"
	}
	if _, err := os.Lstat(filepath.Join(root, disk.FileProjectDisabled)); err == nil {
		return "存在 " + disk.FileProjectDisabled + " 标记文件"
	}
	return ""
}
