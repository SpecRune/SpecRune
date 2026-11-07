package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune"
	"specrune/internal/ui"
)

// workflowHashKey 是 workflow.md 在 .template-hashes.json 里的清单键。
//
// 必须恒为 POSIX 相对路径，且与 InitProject 写清单时用的一致——否则 switch 后
// update 会把用户选定的变体静默覆盖回 native。
const workflowHashKey = specrune.DirWorkflow + "/" + specrune.FileWorkflowMD

// cmdWorkflow 实现 `specrune workflow`：列出或切换当前项目的 `.specrune/workflow.md` 模板。
//
// 哈希边界契约（与上游一致）：
//   - 写入 native 内容后，刷新哈希条目（它就是范本，update 应当保持它）；
//   - 写入非 native 内容后，移除哈希条目（否则 update 会把它覆盖回 native）。
//
// marketplace 模板源有意不做（req:scope#explicitly-not-in-scope / req:scope#what-is-in-scope「不在范围内」），故本命令
// 无 --marketplace / -m flag：误用会被 stdlib flag 当未定义 flag 拒绝（退出码 1）。
func (a *App) cmdWorkflow(args []string) error {
	if len(args) > 0 && args[0] == "sync" {
		return a.cmdWorkflowSync(args[1:])
	}

	fs := flag.NewFlagSet("workflow", flag.ContinueOnError)
	listFlag := fs.Bool("list", false, "列出可用模板并退出")
	template := fs.String("template", "", "要切换到的模板 id（native / tdd）")
	templateShort := fs.String("t", "", "同 --template")
	force := fs.Bool("force", false, "覆盖被改动过的 workflow.md 而不询问")
	createNew := fs.Bool("create-new", false, "写入 workflow.md.new 而非替换当前 workflow")
	repo := fs.String("repo", "", "指定仓库根（默认从当前目录向上寻找）")

	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}

	// 仓库根统一走 repoRootFrom（--repo → SPECRUNE_REPO → 向上寻找），不再写死
	// a.Cwd：从子目录运行或传 --repo 时旧写法会写到错误的位置。
	root := a.repoRootFrom(*repo)

	tmplID := *template
	if tmplID == "" {
		tmplID = *templateShort
	}

	// --list 只列出来源。
	if *listFlag {
		a.printWorkflowListing()
		return nil
	}

	// 无 --template：交互终端弹模板选择列表；非交互维持清单展示退出。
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

	tmpl, ok := specrune.ResolveWorkflowTemplate(tmplID)
	if !ok {
		fmt.Fprintln(a.Stderr, "未知的 workflow 模板："+tmplID)
		a.printWorkflowListing()
		return fmt.Errorf("未知模板: %s", tmplID)
	}

	path := filepath.Join(root, specrune.DirWorkflow, specrune.FileWorkflowMD)

	// --create-new：写一份 .new，不动哈希，也不碰当前文件。
	if *createNew {
		newPath := path + ".new"
		if err := specrune.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(a.Stdout, "已写入 %s（未替换当前 workflow.md，哈希清单未改动）。\n", newPath)
		return nil
	}

	// 被改动保护：哈希不匹配且内容不等于目标模板时需要 --force 或交互确认，避免
	// 覆盖用户的手写改动。交互是三选一（覆盖 / 写 .new / 跳过），非交互要求显式旗标。
	if !*force {
		if changed, reason := workflowModified(root, path, tmpl.Content); changed {
			if !isTerminal(a.Stdin) {
				return fmt.Errorf("%s 已被改动（%s）。覆盖请加 --force 或改用 --create-new。", path, reason)
			}
			switch a.chooseOption(fmt.Sprintf("%s 已被改动（%s）：", path, reason), workflowConflictOptions(), 0) {
			case "skip":
				fmt.Fprintln(a.Stdout, "已取消。当前 workflow.md 未改动。")
				return nil
			case "create-new":
				newPath := path + ".new"
				if err := specrune.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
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

	if err := specrune.WriteFileAtomic(path, []byte(tmpl.Content), 0o644); err != nil {
		return err
	}

	// 哈希边界契约。
	if tmpl.ID == specrune.NativeWorkflowID {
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

// cmdWorkflowSync 实现 `specrune workflow sync`：把项目 workflow.md 所属内置
// 模板里缺失的 `[workflow-state:*]` 块追加到现有文件。
//
// --check 只报告缺失块，--dry-run 打印将追加的内容；两者都不写盘。
func (a *App) cmdWorkflowSync(args []string) error {
	fs := flag.NewFlagSet("workflow sync", flag.ContinueOnError)
	check := fs.Bool("check", false, "只报告缺失的状态块，不写文件")
	dryRun := fs.Bool("dry-run", false, "打印将要追加的内容，不写文件")
	repo := fs.String("repo", "", "指定仓库根（默认从当前目录向上寻找）")

	if err := a.parseFlagSet(fs, args); err != nil {
		return err
	}
	root := a.repoRootFrom(*repo)

	plan, err := specrune.PlanWorkflowSync(root)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s 不存在。先运行 specrune init 或 specrune workflow --template native。",
				filepath.Join(root, specrune.DirWorkflow, specrune.FileWorkflowMD))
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

// applyWorkflowSync 追加缺失块，并在文件原本与清单哈希一致时刷新该哈希。
//
// 只在「原本未改动」时刷新：用户改过的 workflow.md 必须继续留在冲突队列，
// 把它登记成模板内容会让下一次 update 静默覆盖用户正文。
func applyWorkflowSync(root string) (*specrune.WorkflowSyncPlan, error) {
	clean := workflowHashClean(root)
	applied, err := specrune.ApplyWorkflowSync(root)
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

// workflowHashClean 判断 workflow.md 当前内容是否与清单登记一致。
//
// 哈希缺失不算 clean：非 native 变体会刻意移除哈希，重建条目会把用户选定的
// 变体重新标记成 native 模板。
func workflowHashClean(root string) bool {
	path := filepath.Join(root, specrune.DirWorkflow, specrune.FileWorkflowMD)
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	stored := specrune.LoadHashes(root)[workflowHashKey]
	return stored != "" && specrune.ComputeHash(string(raw)) == stored
}

// workflowModified 判断磁盘上的 workflow.md 是否被用户改动过。
//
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
	templates := specrune.ListWorkflowTemplates()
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

// chooseWorkflowTemplate 交互式选择 workflow 模板。native 永远在首位，也是默认项。
func (a *App) chooseWorkflowTemplate() string {
	templates := specrune.WorkflowTemplates()
	items := make([]ui.Option, 0, len(templates))
	for _, t := range templates {
		items = append(items, ui.Option{
			Label: fmt.Sprintf("%s — %s：%s", t.ID, t.DisplayName, t.Description),
			Value: t.ID,
		})
	}
	return a.chooseOption("选择 workflow 模板：", items, 0)
}

// workflowConflictOptions 是被改动的 workflow.md 的三选一。
// 默认项是覆盖（与上游 inquirer 首项默认一致）：用户已显式选定模板，
// 覆盖是主意图；想保守可手动选 .new 或跳过。
func workflowConflictOptions() []ui.Option {
	return []ui.Option{
		{Label: "覆盖（替换本地改动，可先 --create-new 留副本）", Value: "overwrite"},
		{Label: "写入 workflow.md.new，保留当前文件", Value: "create-new"},
		{Label: "跳过（不做任何改动）", Value: "skip"},
	}
}

// isTerminal 判断一个 Reader 是否来自终端。
//
// 仅对 *os.File 做判断：测试与管道里注入的 Stdin 是 bytes.Reader 之类，
// 类型断言失败即视为非终端，于是命令走「报错退出」分支而不是卡在等待输入。
func isTerminal(r interface{ Read([]byte) (int, error) }) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
