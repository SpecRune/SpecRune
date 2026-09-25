package cli

import (
	"bufio"
	"fmt"
	"strings"

	"specrune/internal/trellis"
)

// =============================================================================
// 单选列表交互
// =============================================================================
//
// 与 pickPlatforms（raw 模式勾选框）分工：多选用勾选框，单选走逐行读。
// 逐行读不需要 raw 模式，管道/重定向下天然失效——chooseOption 在非交互
// stdin 上直接返回空串，由调用方决定回退（安全兜底或显式报错）。
//
// 选择逻辑拆成纯函数（parseChoice / applyConflictChoice /
// applyMigrationChoice）：终端读入沿用本仓库惯例不进单测（交互路径需要真
// 终端，见 init_test.go 顶部注释），解析与状态机可以脱离终端验证。

// stdinInteractive 判断 stdin 是否来自终端。
func (a *App) stdinInteractive() bool {
	return a.Stdin != nil && isTerminal(a.Stdin)
}

// optionItem 是一个单选项：label 给人看，value 是返回标识。
type optionItem struct {
	label string
	value string
}

// chooseOption 弹一个单选列表，返回选中项的 value。
//
// 回车 = 默认项；序号 1..n 或选项值直输皆可；非法输入重新提示；
// EOF / Ctrl+D 返回 ""（拿不到有效选择，交由调用方兜底）。
func (a *App) chooseOption(message string, items []optionItem, defaultIdx int) string {
	if !a.stdinInteractive() || len(items) == 0 {
		return ""
	}
	fmt.Fprintf(a.Stdout, "%s\n", message)
	for i, it := range items {
		marker := " "
		if i == defaultIdx {
			marker = "*"
		}
		fmt.Fprintf(a.Stdout, "  %s %d) %s\n", marker, i+1, it.label)
	}
	reader := bufio.NewReader(a.Stdin)
	for {
		fmt.Fprint(a.Stdout, "> ")
		line, err := reader.ReadString('\n')
		if idx := parseChoice(line, items, defaultIdx); idx >= 0 {
			return items[idx].value
		}
		if err != nil {
			fmt.Fprintln(a.Stdout)
			return ""
		}
		fmt.Fprintf(a.Stdout, "  无效输入：输入 1-%d、选项名，或回车取默认。\n", len(items))
	}
}

// parseChoice 把一行输入翻译成选项下标：回车取默认、序号 1..n、选项值
// 全匹配（大小写不敏感）。解析不了返回 -1。纯函数，单测锚点。
func parseChoice(line string, items []optionItem, defaultIdx int) int {
	answer := strings.TrimSpace(line)
	if answer == "" {
		if defaultIdx >= 0 && defaultIdx < len(items) {
			return defaultIdx
		}
		return -1
	}
	for i, it := range items {
		if strings.EqualFold(answer, it.value) {
			return i
		}
	}
	var num int
	if _, err := fmt.Sscanf(answer, "%d", &num); err == nil && num >= 1 && num <= len(items) {
		return num - 1
	}
	return -1
}

// =============================================================================
// update 冲突文件：六选一 + apply-to-all
// =============================================================================

// conflictOptions 是 update 冲突文件的选项表，形状与上游一致：三个单文件
// 动作 + 三个「对本批剩余冲突全部生效」。
func conflictOptions() []optionItem {
	return []optionItem{
		{label: "[1] 覆盖 —— 用新版本替换", value: "overwrite"},
		{label: "[2] 跳过 —— 保留你的版本", value: "skip"},
		{label: "[3] 生成副本 —— 新版本存为 .new", value: "create-new"},
		{label: "[a] 本批冲突全部覆盖", value: "overwrite-all"},
		{label: "[s] 本批冲突全部跳过", value: "skip-all"},
		{label: "[n] 本批冲突全部生成 .new", value: "create-new-all"},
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
func migrationOptions(item trellis.MigrationItem) []optionItem {
	label := item.From
	if item.To != "" {
		label = fmt.Sprintf("%s → %s", item.From, item.To)
	}
	return []optionItem{
		{label: fmt.Sprintf("先备份再执行（%s，原内容留 .backup）", label), value: "backup-rename"},
		{label: "直接执行（不留备份）", value: "proceed"},
		{label: "跳过（保留旧路径，稍后可重跑 --migrate）", value: "skip"},
	}
}

// applyMigrationChoice 把三选一翻译成迁移动作；choice 为 "" 时返回 ""，
// 由调用方落回默认兜底。纯函数，单测锚点。
func applyMigrationChoice(choice string) trellis.MigrationAction {
	switch choice {
	case "backup-rename":
		return trellis.MigrationActionBackupRename
	case "proceed":
		return trellis.MigrationActionProceed
	case "skip":
		return trellis.MigrationActionSkip
	}
	return ""
}
