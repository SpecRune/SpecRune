package cli

import (
	"fmt"

	"specrune/internal/specrune"
	"specrune/internal/ui"
)

// =============================================================================
// 单选列表交互
// =============================================================================
//
// 与 pickPlatforms（raw 模式勾选框）分工：多选用勾选框，单选走逐行读。
// 两者的渲染与输入实现在 internal/ui（req:cli-contract#cli-style-contract 交互组件统一）；这里只剩 cli
// 的语义：chooseOption 在非交互 stdin 上返回空串，由调用方决定回退。
//
// 纯逻辑（ParseChoice / applyConflictChoice / applyMigrationChoice）与
// 终端读入分离：终端读入沿用本仓库惯例不进单测（交互路径需要真终端，见
// init_test.go 顶部注释）。

// stdinInteractive 判断 stdin 是否来自终端。
func (a *App) stdinInteractive() bool {
	return a.Stdin != nil && isTerminal(a.Stdin)
}

// chooseOption 弹一个单选列表，返回选中项的 value。
//
// 回车 = 默认项；序号 1..n 或选项值直输皆可；非法输入重新提示；
// EOF / Ctrl+D / 非交互 stdin 返回 ""（拿不到有效选择，交由调用方兜底）。
func (a *App) chooseOption(message string, items []ui.Option, defaultIdx int) string {
	idx := a.ui().Select(a.Stdin, message, items, defaultIdx)
	if idx < 0 {
		return ""
	}
	return items[idx].Value
}

// =============================================================================
// update 冲突文件：六选一 + apply-to-all
// =============================================================================

// conflictOptions 是 update 冲突文件的选项表，形状与上游一致：三个单文件
// 动作 + 三个「对本批剩余冲突全部生效」。
func conflictOptions() []ui.Option {
	return []ui.Option{
		{Label: "[1] 覆盖 —— 用新版本替换", Value: "overwrite"},
		{Label: "[2] 跳过 —— 保留你的版本", Value: "skip"},
		{Label: "[3] 生成副本 —— 新版本存为 .new", Value: "create-new"},
		{Label: "[a] 本批冲突全部覆盖", Value: "overwrite-all"},
		{Label: "[s] 本批冲突全部跳过", Value: "skip-all"},
		{Label: "[n] 本批冲突全部生成 .new", Value: "create-new-all"},
	}
}

// applyConflictChoice 把六选一的选择翻译成单文件动作；a/s/n 同时记入
// applyAll，本批后续冲突不再重复询问。choice 为 ""（非交互）时返回 ""。
// 纯函数，单测锚点。
func applyConflictChoice(choice string, applyAll *string) string {
	switch choice {
	case "overwrite-all":
		*applyAll = "overwrite"
		return "overwrite"
	case "skip-all":
		*applyAll = "skip"
		return "skip"
	case "create-new-all":
		*applyAll = "create-new"
		return "create-new"
	case "overwrite", "skip", "create-new":
		return choice
	}
	return ""
}

// =============================================================================
// update --migrate：逐条三选一
// =============================================================================

// migrationOptions 是单条迁移项的选项表，与上游一致：备份执行是默认——
// 它在任何磁盘状态下都不丢内容。
func migrationOptions(item specrune.MigrationItem) []ui.Option {
	label := item.From
	if item.To != "" {
		label = fmt.Sprintf("%s → %s", item.From, item.To)
	}
	return []ui.Option{
		{Label: fmt.Sprintf("先备份再执行（%s，原内容留 .backup）", label), Value: "backup-rename"},
		{Label: "直接执行（不留备份）", Value: "proceed"},
		{Label: "跳过（保留旧路径，稍后可重跑 --migrate）", Value: "skip"},
	}
}

// applyMigrationChoice 把三选一翻译成迁移动作；choice 为 "" 时返回 ""，
// 由调用方落回默认兜底。纯函数，单测锚点。
func applyMigrationChoice(choice string) specrune.MigrationAction {
	switch choice {
	case "backup-rename":
		return specrune.MigrationActionBackupRename
	case "proceed":
		return specrune.MigrationActionProceed
	case "skip":
		return specrune.MigrationActionSkip
	}
	return ""
}
