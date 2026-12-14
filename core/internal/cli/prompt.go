package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/ui"
)

// 单选列表交互
//
// 渲染与输入实现在 internal/ui（req:cli-contract#cli-style-contract 交互组件统一）；
// 这里只剩 cli 的语义：chooseOption 在非交互 stdin 上返回空串，由调用方决定回退。
//
// 纯逻辑（ParseChoice / applyConflictChoice / applyMigrationChoice）与
// 终端读入分离：终端读入沿用本仓库惯例不进单测（交互路径需要真终端，见
// init_test.go 顶部注释）。

// stdinInteractive 是全部交互入口共用的判定：只看 stdin，终端与否只有
// ui.IsTerminal 一份实现——非 *os.File（管道、测试注入）与空设备都不是终端。
func (a *App) stdinInteractive() bool {
	return a.Stdin != nil && ui.IsTerminal(a.Stdin)
}

// prompt 把本 App 的 stdin 收成 ui.Prompt：句柄用来判可交互，行读取器用来读行。
//
// 两者必须同源：行读取器是进程内唯一一份（lineReader），另开一个 bufio.Reader
// 会与它抢同一批缓冲字节，粘贴多行时后开的那个永远等不到数据。
// stdin 不是 *os.File（管道、测试注入）时返回零值，ui.Select 据此直接返回 -1。
func (a *App) prompt() ui.Prompt {
	f, ok := a.Stdin.(*os.File)
	if !ok {
		return ui.Prompt{}
	}
	return ui.Prompt{File: f, Lines: a.lineReader()}
}

// lineReader 返回本 App 唯一的逐行读取器（惰性创建）。
func (a *App) lineReader() *bufio.Reader {
	if a.inputReader == nil {
		if a.Stdin == nil {
			a.Stdin = strings.NewReader("")
		}
		a.inputReader = bufio.NewReader(a.Stdin)
	}
	return a.inputReader
}

// 编号逐行问答：回车 = 默认项；序号 1..n 或选项值直输皆可；非法输入重新提示；
// EOF / Ctrl+D / 非交互 stdin 返回 ""（拿不到有效选择，交由调用方兜底）。
func (a *App) chooseOption(message string, items []ui.Option, defaultIdx int) string {
	idx := a.ui().Select(a.prompt(), message, items, defaultIdx)
	if idx < 0 {
		return ""
	}
	return items[idx].Value
}

// conflictOptions 是 update 冲突文件的选项表，形状与上游一致：三个单文件
// 动作 + 三个「对本批剩余冲突全部生效」。
//
// 编号由 ui.Select 统一打（`[1]`..`[6]`），Label 里不得再手写序号——
// 否则输出变成 `[1] [1] 覆盖 …`。
func conflictOptions() []ui.Option {
	return []ui.Option{
		{Label: "覆盖 —— 用新版本替换", Value: "overwrite"},
		{Label: "跳过 —— 保留你的版本", Value: "skip"},
		{Label: "生成副本 —— 新版本存为 .new", Value: "create-new"},
		{Label: "本批冲突全部覆盖", Value: "overwrite-all"},
		{Label: "本批冲突全部跳过", Value: "skip-all"},
		{Label: "本批冲突全部生成 .new", Value: "create-new-all"},
	}
}

// applyConflictChoice 把六选一的选择翻译成单文件动作；4/5/6（「全部」档）
// 同时记入 applyAll，本批后续冲突不再重复询问。choice 为 ""（非交互）
// 时返回 ""。纯函数，单测锚点。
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
		{Label: "跳过（保留旧路径，下次 update 再处理）", Value: "skip"},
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
