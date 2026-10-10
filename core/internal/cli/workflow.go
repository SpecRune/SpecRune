package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"specrune/internal/trellis"
	"specrune/internal/ui"
)

// workflowHashKey 是 workflow.md 在 .template-hashes.json 里的清单键。
//
// 必须恒为 POSIX 相对路径，且与 InitProject 写清单时用的一致——否则 switch 后
// update 会把用户选定的变体静默覆盖回 native。
const workflowHashKey = trellis.DirWorkflow + "/" + trellis.FileWorkflowMD

// cmdWorkflow 实现 `specrune workflow`：列出或切换当前项目的
// `.specrune/workflow.md` 模板。
//
// 哈希边界契约（与上游一致）：
//   - 写入 native 内容后，刷新哈希条目（它就是我们的范本，update 应当保持它）；
//   - 写入非 native 内容后，移除哈希条目（否则 update 会把它覆盖回 native）。
//
// marketplace 模板源有意不做（req:scope#explicitly-not-in-scope / req:scope#what-is-in-scope「不在范围内」），故本命令
// 无 --marketplace / -m flag：误用会被 stdlib flag 当未定义 flag 拒绝（退出码 1），
// 不要把它当遗漏补回——补回的前提是先推翻不做的决策。
func (a *App) cmdWorkflow(args []string) error {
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

	// 无 --template：交互终端弹模板选择列表（上游同语义）；非交互维持
	// 清单展示退出——脚本本来就不该裸调这条命令，报错反而是惊吓。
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

	tmpl, ok := trellis.ResolveWorkflowTemplate(tmplID)
	if !ok {
		fmt.Fprintln(a.Stderr, "未知的 workflow 模板："+tmplID)
		a.printWorkflowListing()
		return fmt.Errorf("未知模板: %s", tmplID)
	}

	path := filepath.Join(root, trellis.DirWorkflow, trellis.FileWorkflowMD)

	// --create-new：写一份 .new，不动哈希，也不碰当前文件。
	if *createNew {
		newPath := path + ".new"
		if err := trellis.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(a.Stdout, "已写入 %s（未替换当前 workflow.md，哈希清单未改动）。\n", newPath)
		return nil
	}

	// 被改动保护：文件在磁盘上、哈希不匹配、且内容并不等于目标模板时，
	// 需要 --force 或交互确认，避免覆盖用户的手写改动。交互是三选一
	// （覆盖 / 写 .new / 跳过），非交互要求显式旗标。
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
				if err := trellis.WriteFileAtomic(newPath, []byte(tmpl.Content), 0o644); err != nil {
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

	if err := trellis.WriteFileAtomic(path, []byte(tmpl.Content), 0o644); err != nil {
		return err
	}

	// 哈希边界契约。
	if tmpl.ID == trellis.NativeWorkflowID {
		if err := trellis.UpdateHashFromFile(root, workflowHashKey); err != nil {
			return err
		}
	} else {
		if err := trellis.RemoveHash(root, workflowHashKey); err != nil {
			return err
		}
	}

	fmt.Fprintf(a.Stdout, "已切换到 workflow 模板 '%s'（%s）。\n", tmpl.ID, tmpl.DisplayName)
	return nil
}

// workflowModified 判断磁盘上的 workflow.md 是否被用户改动过。
//
// 判据与上游一致：哈希缺失（清单里没有这条）一律视为「不是本工具装的」，
// 不拦截；哈希存在但不匹配、且内容也不等于目标模板，才算改动。
func workflowModified(cwd, path, targetContent string) (bool, string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, ""
	}
	content := string(raw)
	hashes := trellis.LoadHashes(cwd)
	stored := hashes[workflowHashKey]
	if stored == "" {
		return false, ""
	}
	if trellis.ComputeHash(content) == stored {
		return false, ""
	}
	if content == targetContent {
		return false, ""
	}
	return true, "哈希不匹配且内容与目标模板不同"
}

func (a *App) printWorkflowListing() {
	templates := trellis.ListWorkflowTemplates()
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
}

// chooseWorkflowTemplate 交互式选择 workflow 模板。native 永远在首位，
// 也是默认项——它是 init 的默认内容，回车即回到默认。
func (a *App) chooseWorkflowTemplate() string {
	templates := trellis.WorkflowTemplates()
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

// isTerminalWriter 是 isTerminal 的 Writer 版本：输出被重定向到文件时，
// 交互界面的 ANSI 重绘会变成一堆转义垃圾落进文件——那种场景同样算非交互。
func isTerminalWriter(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
