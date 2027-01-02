package project

import (
	"os"
	"path/filepath"

	"specrune/internal/disk"
	"specrune/internal/install"
)

// import 后 .specrune 根下两处上游遗留目录的清理
// （10-26-import-drop-legacy-scripts-workspace）。
//
// 来源：上游旧根下的 scripts/（Python 运行时，本 CLI 已全量实现其语义）与
// workspace/（journal/index 工作区），随新旧根改名落到 `.specrune/`
// 下。二者在 SpecRune 之后都不再需要：
//   - scripts 无迁移语义，整树删；
//   - workspace 的 journal 由 ConvertLegacyJournals 转成逐会话记录、index 是
//     journal 的派生投影，转换完成后整树删。
//
// 备份前提与 LegacyCleanup 相同：CreateFullBackup / CreateLegacyFullBackup
// 的排除面（FullBackupExcludePatterns）不含这两处，restore 天然回拷。

// LegacyRootDirs 是 `.specrune` 根下待清理的上游遗留目录（仓库相对 POSIX）。
var LegacyRootDirs = []string{
	disk.DirWorkflow + "/" + disk.DirScripts,
	disk.DirWorkflow + "/" + disk.DirWorkspace,
}

// LegacyRootCleanupResult 是一次根目录清理的产物。
type LegacyRootCleanupResult struct {
	// Removed 实际删除的目录（仓库相对 POSIX）。
	Removed []string
	// Failed 删除失败的条目「路径: 原因」——如实报告，不中断后续项。
	Failed []string
	// WorkspaceRetained 为真表示因存在坏块而保留 workspace 未删。
	WorkspaceRetained bool
}

// LegacyRootCleanup 删除 `.specrune/scripts` 与 `.specrune/workspace` 整树。
//
// retained 是本次 journal 转换因坏块而保留的源文件清单（LegacyJournalReport.Retained）；
// 非空时**整个 workspace 不删**：坏块原文只在这份源文件里，删掉就是静默丢内容——
// 备份虽有无但从没告诉用户它才是唯一副本。scripts 与 workspace 互不牵连，照常清理。
// 判据只看报告，不看磁盘状态：源文件事后被谁挪走、workspace 看起来空不空，都不影响。
//
// removeAll 是删除动作（生产用 os.RemoveAll 的包内包装）；测试用它模拟「删到一半失败」。
//
// 删除前先确认真实路径仍在 root 内：仓库里的 `.specrune/` 或 `.specrune/workspace`
// 若是符号链接，RemoveAll 会顺着它删到仓库外面去。只允许删指向 root 内部的链接/目录。
//
// 幂等：目录不存在时既不出现在 Removed 也不出现在 Failed，没有噪声。
func LegacyRootCleanup(root string, retained []string) *LegacyRootCleanupResult {
	return legacyRootCleanupWith(root, retained, os.RemoveAll)
}

func legacyRootCleanupWith(root string, retained []string, removeAll func(string) error) *LegacyRootCleanupResult {
	res := &LegacyRootCleanupResult{}
	workspaceRel := disk.DirWorkflow + "/" + disk.DirWorkspace
	rootAbs, aerr := filepath.Abs(root)
	if aerr != nil {
		return res
	}
	// macOS 的 /var、/tmp 是符号链接：Abs 保留 /var/... 而 EvalSymlinks 解析出
	// /private/var/...，同一目录两副面孔会让 WithinPath 误判「仓库外」而拒绝
	// 删除。基准同样解析一遍，两边同口径再比。
	if real, err := filepath.EvalSymlinks(rootAbs); err == nil {
		rootAbs = real
	}
	for _, rel := range LegacyRootDirs {
		abs := filepath.Join(rootAbs, filepath.FromSlash(rel))
		if _, err := os.Lstat(abs); err != nil {
			continue
		}
		if rel == workspaceRel && len(retained) > 0 {
			res.WorkspaceRetained = true
			continue
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil || !install.WithinPath(real, rootAbs) {
			res.Failed = append(res.Failed, rel+": 解析到仓库外的符号链接，拒绝删除")
			continue
		}
		if err := removeAll(real); err != nil {
			res.Failed = append(res.Failed, rel+": "+err.Error())
			continue
		}
		// RemoveAll 对空目录可能返回 nil 而目录仍在：不以 nil 为准。
		if _, err := os.Lstat(real); err == nil {
			res.Failed = append(res.Failed, rel+": 删除后目录仍在")
			continue
		}
		res.Removed = append(res.Removed, rel)
	}
	return res
}
