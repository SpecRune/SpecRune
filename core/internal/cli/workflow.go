package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/specrune"
	"specrune/internal/ui"
	"specrune/internal/workflow"
)

// 必须恒为 POSIX 相对路径，且与 InitProject 写清单时用的一致——否则 switch 后
// update 会把用户选定的变体静默覆盖回 native。
const workflowHashKey = disk.DirWorkflow + "/" + disk.FileWorkflowMD

// 哈希边界契约（与上游一致）：
//   - 写入 native 内容后，刷新哈希条目（它就是范本，update 应当保持它）；
//   - 写入非 native 内容后，移除哈希条目（否则 update 会把它覆盖回 native）。
//
// marketplace 模板源有意不做（req:scope#explicitly-not-in-scope / req:scope#what-is-in-scope「不在范围内」），故本命令
// 无 --marketplace / -m flag：误用会被 stdlib flag 当未定义 flag 拒绝（退出码 1）。
func (a *App) cmdWorkflow(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "describe":
			return a.cmdWorkflowDescribe(args[1:])
		case "sync":
			return a.cmdWorkflowSync(args[1:])
		}
	}

	fs := flag.NewFlagSet("workflow", flag.ContinueOnError)
	listFlag := fs.Bool("list", false, "列出可用模板并退出")
	template := fs.String("template", "", "要切换到的模板 id（native / tdd）")
	templateShort := fs.String("t", "", "同 --template")
	force := fs.Bool("force", false, "覆盖被改动过的 workflow.md 而不询问")
	createNew := fs.Bool("create-new", false, "写入 workflow.md.new 而非替换当前 workflow")
	repo := fs.String("repo", "", "指定仓库根（默认从当前目录向上寻找）")

	if err := a.parseFlagSet(fs, args); err != nil {
		if se, ok := errors.AsType[*silentExit](err); ok && se.code == 0 {
			fmt.Fprintf(a.Stdout, `
子命令:
  %s
      只读输出项目工作流定义
  specrune workflow sync [--check] [--dry-run] [--repo <路径>]
      将缺失的状态块追加到 workflow.md
`, workflowDescribeHelp())
		}
		return err
	}

	// 仓库根统一走 repoRootFrom（--repo → SPECRUNE_REPO → 向上寻找），不再写死
	// a.Cwd：从子目录运行或传 --repo 时旧写法会写到错误的位置。
	root := a.repoRootFrom(*repo)

	tmplID := *template
	if tmplID == "" {
		tmplID = *templateShort
	}

	if *listFlag {
		a.printWorkflowListing()
		return nil
	}

	if tmplID == "" && !*createNew {
		if a.stdinInteractive() {
			tmplID = a.chooseWorkflowTemplate()
		}
		if tmplID == "" {
			a.printWorkflowListing()
			fmt.Fprintln(a.Stdout, "\n交互终端下会弹出选择列表；脚本请用 --template <id> 指定。")
			return nil
		}
	}

	if tmplID == "" {
		return fmt.Errorf("需要 --template <id>（或 --list 查看可用模板）")
	}

	tmpl, ok := workflow.ResolveWorkflowTemplate(tmplID)
	if !ok {
		fmt.Fprintln(a.Stderr, "未知的 workflow 模板："+tmplID)
		a.printWorkflowListing()
		return fmt.Errorf("未知模板: %s", tmplID)
	}

	path := filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD)

	if *createNew {
		newPath := path + ".new"
		if err := disk.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(a.Stdout, "已写入 %s（未替换当前 workflow.md，哈希清单未改动）。\n", newPath)
		return nil
	}

	// 被改动保护：哈希不匹配且内容不等于目标模板时需要 --force 或交互确认，避免
	// 覆盖用户的手写改动。
	if !*force {
		if changed, reason := workflowModified(root, path, tmpl.Content); changed {
			if !ui.IsTerminal(a.Stdin) {
				return fmt.Errorf("%s 已被改动（%s）。覆盖请加 --force 或改用 --create-new。", path, reason)
			}
			switch a.chooseOption(fmt.Sprintf("%s 已被改动（%s）：", path, reason), workflowConflictOptions(), 0) {
			case "skip":
				fmt.Fprintln(a.Stdout, "已取消。当前 workflow.md 未改动。")
				return nil
			case "create-new":
				newPath := path + ".new"
				if err := disk.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
					return err
				}
				fmt.Fprintf(a.Stdout, "已写入 %s（未替换当前 workflow.md，哈希清单未改动）。\n", newPath)
				return nil
			case "overwrite":
				// 落到下方正常写入。
			default:
				// EOF / Ctrl+D：拿不到选择按取消处理，不猜。
				fmt.Fprintln(a.Stdout, "已取消。当前 workflow.md 未改动。")
				return nil
			}
		}
	}

	if err := disk.WriteFileAtomic(path, []byte(tmpl.Content), 0o644); err != nil {
		return err
	}

	if tmpl.ID == workflow.NativeWorkflowID {
		if err := specrune.UpdateHashFromFile(root, workflowHashKey); err != nil {
			return err
		}
	} else {
		if err := specrune.RemoveHash(root, workflowHashKey); err != nil {
			return err
		}
	}

	fmt.Fprintf(a.Stdout, "已切换到 workflow 模板 '%s'（%s）。\n", tmpl.ID, tmpl.DisplayName)
	return nil
}

func workflowDescribeHelp() string {
	return "specrune workflow describe --json [--repo <路径>]"
}

func (a *App) cmdWorkflowDescribe(args []string) error {
	flags := parseArgs(args, "json", "help", "h")
	if flags.boolFlag("help", "h") || (!flags.sawDashDash && len(flags.positional) == 1 && flags.arg(0) == "help") {
		return a.cmdWorkflow([]string{"--help"})
	}
	for name := range flags.bools {
		if name != "json" {
			return usagef("用法: %s", workflowDescribeHelp())
		}
	}
	for name, value := range flags.flags {
		if name != "json" && (name != "repo" || strings.TrimSpace(value) == "") {
			return usagef("用法: %s", workflowDescribeHelp())
		}
	}
	if !flags.boolFlag("json") || len(flags.positional) != 0 {
		return usagef("用法: %s", workflowDescribeHelp())
	}
	w, err := workflow.LoadWorkflow(a.repoRoot(flags))
	if err != nil {
		return fmt.Errorf("无法读取项目工作流，请检查 workflow.md: %w", err)
	}
	definition, err := w.Definition()
	if err != nil {
		return err
	}
	return a.printJSON(definition)
}

// cmdWorkflowSync 实现 `specrune workflow sync`：把项目 workflow.md 所属内置
// 模板里缺失的 `[workflow-state:*]` 块追加到现有文件。
func (a *App) cmdWorkflowSync(args []string) error {
	fs := flag.NewFlagSet("workflow sync", flag.ContinueOnError)
	check := fs.Bool("check", false, "只报告缺失的状态块，不写文件")
	dryRun := fs.Bool("dry-run", false, "打印将要追加的内容，不写文件")
	repo := fs.String("repo", "", "指定仓库根（默认从当前目录向上寻找）")

	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}
	root := a.repoRootFrom(*repo)

	plan, err := workflow.PlanWorkflowSync(root)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s 不存在。先运行 specrune init 或 specrune workflow --template native。",
				filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD))
		}
		return err
	}
	if !plan.HasMissing() {
		fmt.Fprintln(a.Stdout, "workflow.md 已包含全部内置状态块。")
		return nil
	}
	if *check {
		fmt.Fprintf(a.Stdout, "workflow.md 缺少 %d 个状态块：%s\n",
			len(plan.Missing), strings.Join(plan.Missing, ", "))
		// 缺块是闸门失败：与 specs --check 同口径，脚本可直接据此拦截。
		return &silentExit{code: 1}
	}
	if *dryRun {
		fmt.Fprint(a.Stdout, plan.Append)
		return nil
	}

	applied, err := applyWorkflowSync(root)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "已向 workflow.md 追加 %d 个状态块：%s\n",
		len(applied.Missing), strings.Join(applied.Missing, ", "))
	return nil
}

// 只在「原本未改动」时刷新：用户改过的 workflow.md 必须继续留在冲突队列，
// 把它登记成模板内容会让下一次 update 静默覆盖用户正文。
func applyWorkflowSync(root string) (*workflow.WorkflowSyncPlan, error) {
	clean := workflowHashClean(root)
	applied, err := workflow.ApplyWorkflowSync(root)
	if err != nil {
		return nil, err
	}
	if applied.HasMissing() && clean {
		if err := specrune.UpdateHashFromFile(root, workflowHashKey); err != nil {
			return nil, err
		}
	}
	return applied, nil
}

// 哈希缺失不算 clean：非 native 变体会刻意移除哈希，重建条目会把用户选定的
// 变体重新标记成 native 模板。
func workflowHashClean(root string) bool {
	path := filepath.Join(root, disk.DirWorkflow, disk.FileWorkflowMD)
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	stored := specrune.LoadHashes(root)[workflowHashKey]
	return stored != "" && specrune.ComputeHash(string(raw)) == stored
}

// 判据与上游一致：哈希缺失一律视为「不是本工具装的」，不拦截；哈希存在但不匹配、
// 且内容也不等于目标模板，才算改动。
func workflowModified(cwd, path, targetContent string) (bool, string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, ""
	}
	content := string(raw)
	hashes := specrune.LoadHashes(cwd)
	stored := hashes[workflowHashKey]
	if stored == "" {
		return false, ""
	}
	if specrune.ComputeHash(content) == stored {
		return false, ""
	}
	if content == targetContent {
		return false, ""
	}
	return true, "哈希不匹配且内容与目标模板不同"
}

func (a *App) printWorkflowListing() {
	templates := workflow.ListWorkflowTemplates()
	fmt.Fprintln(a.Stdout, "可用 workflow 模板：")
	for _, t := range templates {
		fmt.Fprintf(a.Stdout, "  %-38s %s\n", t.ID, t.DisplayName)
		fmt.Fprintf(a.Stdout, "       %s\n", t.Description)
	}
	fmt.Fprintln(a.Stdout, "\n用法：")
	fmt.Fprintln(a.Stdout, "  specrune workflow --list                      列出模板")
	fmt.Fprintln(a.Stdout, "  specrune workflow --template tdd             切换到 tdd")
	fmt.Fprintln(a.Stdout, "  specrune workflow --template tdd --force     覆盖被改动的文件")
	fmt.Fprintln(a.Stdout, "  specrune workflow --template tdd --create-new 写入 workflow.md.new")
	fmt.Fprintln(a.Stdout, "  specrune workflow sync                      补齐缺失的状态块")
	fmt.Fprintln(a.Stdout, "  specrune workflow sync --check              只报告缺失块")
	fmt.Fprintln(a.Stdout, "  specrune workflow sync --dry-run            打印将追加的内容")
}

// native 永远在首位，也是默认项。
func (a *App) chooseWorkflowTemplate() string {
	templates := workflow.WorkflowTemplates()
	items := make([]ui.Option, 0, len(templates))
	for _, t := range templates {
		items = append(items, ui.Option{
			Label: fmt.Sprintf("%s — %s：%s", t.ID, t.DisplayName, t.Description),
			Value: t.ID,
		})
	}
	return a.chooseOption("选择 workflow 模板：", items, 0)
}

// 默认项是覆盖（与上游 inquirer 首项默认一致）：用户已显式选定模板，
// 覆盖是主意图；想保守可手动选 .new 或跳过。
func workflowConflictOptions() []ui.Option {
	return []ui.Option{
		{Label: "覆盖（替换本地改动，可先 --create-new 留副本）", Value: "overwrite"},
		{Label: "写入 workflow.md.new，保留当前文件", Value: "create-new"},
		{Label: "跳过（不做任何改动）", Value: "skip"},
	}
}
