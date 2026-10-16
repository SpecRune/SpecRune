package cli

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/trellis"
)

// 本文件是项目生命周期的四个命令：update / uninstall / ablate / restore。
//
// 它们的共同点是**都在动用户已经拥有的文件**，因此共享三条纪律：
//
//  1. 交互式确认。任何会写盘的路径都必须先拿到明确同意；拿不到（非交互 shell）
//     就失败退出，而不是「默认继续」。一次静默的 update 覆盖掉用户改过的
//     workflow.md，是不可逆的。
//  2. 先备份再写。备份目录是 `.specrune/.backup-<时间戳>/`。
//  3. `--dry-run` 必须真的什么都不写，包括不写状态文件。

// =============================================================================
// 交互
// =============================================================================

// confirmPrompt 向用户要一次「是/否」，默认「是」。
//
// 非交互时返回 false 并给出可执行的指引，而不是默认同意。上游把这条写进了
// 注释：脚本里 `trellis update --force` 是明确同意，而 `trellis update` 在
// CI 里静默覆盖文件是事故。
//
// EOF 也按「否」，理由同上且更硬：8 个调用点里 7 个是破坏性的（覆盖文件、
// 删目录、搬移任务、逐项点名删除），拿不到答案时默认同意的失败方向最贵。
// 这与既有的非交互 requireInteractive 同属一类——「拿不到答案」就该
// fail-visible，而不是朝相反方向猜。与 inquirer 的 default: true 一致的那条
// 传统只保留在**真的答了**的位置：直接回车（空行）仍按「是」。
func (a *App) confirmPrompt(message string) bool {
	if !a.stdinInteractive() {
		return false
	}
	fmt.Fprintf(a.Stdout, "%s [Y/n] ", message)
	reader := bufio.NewReader(a.Stdin)
	line, err := reader.ReadString('\n')
	// 判定一律走 confirmAnswer：把「是/否」的解释留在纯函数里，生产路径
	// 与单测走同一份实现——两处各写一遍的话，改动真实行为的那份可以完全不红。
	agree := confirmAnswer(line, err)
	if err != nil && strings.TrimSpace(line) == "" {
		// 拿不到答案时说一句，别让用户对着「什么都没发生」发呆。
		fmt.Fprintln(a.Stdout)
		fmt.Fprintln(a.Stdout, "（未读到输入，按「否」处理）")
	}
	return agree
}

// confirmAnswer 从一行回答里取「是否同意」。
//
// 纯逻辑，与终端读入分离（照本包既有分工：读 TTY 的部分不进单测，见
// prompt.go 顶部注释）。**EOF 与回车必须分开判**：
//
//   - 回车（`"\n"`、err == nil）→ 是。`[Y/n]` 的默认语义，用户答了。
//   - EOF 且无内容 → 否。没答上来，与非交互同属「拿不到答案」。
//
// 两条合成一条会让 EOF 改动被「反正回车也是是」掩盖——所以单测也分开。
func confirmAnswer(line string, err error) bool {
	if err != nil && strings.TrimSpace(line) == "" {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "" || answer == "y" || answer == "yes"
}

// requireInteractive 在拿不到确认时输出统一指引并返回错误。
func (a *App) requireInteractive(command string) error {
	return fmt.Errorf("拒绝在非交互 shell 里为 %s 请求确认。\n"+
		"  加 --yes/-y 明确同意，或加 --dry-run 只看计划。", command)
}

// =============================================================================
// 帮助
// =============================================================================

// lifecycleHelp 打印四条生命周期命令的用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
//
// 四条命令各自的选项段分开写、只有 `--repo` 与帮助令牌这段是真的共享——
// 把四条合成一段会让每条命令的选项和自己的行为对不上号，而帮助文本一旦
// 与实现分叉就没人再核。命令名认不出来时退回根帮助：打印根帮助好过
// 静默零输出（那正是本任务要消灭的形态）。
func (a *App) lifecycleHelp(command string) {
	switch command {
	case "update":
		fmt.Fprint(a.Stdout, `specrune update — 把模板更新到当前版本（三向合并）

用法:
  specrune update [--dry-run] [-f|--force] [-s|--skip-all] [-n|--create-new]
                  [--allow-downgrade] [--migrate] [-y|--yes]

选项:
  --dry-run              只列出将要发生的改动，不写任何盘（备份与版本戳也不写）
  -f, --force            全部覆盖，包括被你改过的文件
  -s, --skip-all         全部跳过
  -n, --create-new       全部另存为 <原名>.new
  --allow-downgrade      允许降级（工具版本低于项目版本时默认拒绝）
  --migrate              应用待处理的路径迁移；破坏性升级里必须显式给
  -y, --yes              明确同意，跳过「继续？」确认（非交互 shell 里必给）

所有写盘路径都遵守「先备份再写」：备份落在 .specrune/.backup-<时间戳>/。
`)
	case "uninstall":
		fmt.Fprint(a.Stdout, `specrune uninstall — 移除本工具写入的全部文件与 .specrune/

用法:
  specrune uninstall [-y|--yes] [--dry-run]

选项:
  --dry-run              只打印删除计划，不删任何东西
  -y, --yes              明确同意，跳过确认

.specrune/ 里没有备份的用户数据（规范、任务 PRD、journal）会被整棵树删掉，
所以计划里会单列「用户数据（保留）」与未提交文件清单。想留就先提交或 stash。
`)
	case "ablate":
		fmt.Fprint(a.Stdout, `specrune ablate — 临时抹掉全部痕迹（可精确还原，用于对照实验）

用法:
  specrune ablate [-y|--yes] [--dry-run]

选项:
  --dry-run              只打印消融计划，不建立恢复状态
  -y, --yes              明确同意，跳过确认

消融不是删：受管文件被搬进事务目录而不是 unlink，所以 specrune restore 能把
它们精确搬回去。事务目录必须落在项目之外（SPECRUNE_ABLATION_STATE_ROOT）。
项目已处于消融状态时本命令拒绝执行——先跑 specrune restore。
`)
	case "restore":
		fmt.Fprint(a.Stdout, `specrune restore — 从 ablate 事务精确还原

用法:
  specrune restore [-y|--yes] [--dry-run]

选项:
  --dry-run              只报告有无冲突，不改动任何文件
  -y, --yes              明确同意，跳过确认

还原成功后事务目录被清掉；项目里没有消融事务时本命令是 no-op。
`)
	default:
		a.printHelp()
		return
	}
	fmt.Fprint(a.Stdout, `  --repo <路径>            指定仓库根（默认从当前目录向上寻找）
  help, -h, --help         显示本帮助
`)
}

// =============================================================================
// homedir 闸门
// =============================================================================

// isCwdHomedir 判断当前目录是否恰好是家目录。
//
// 只挡「恰好相等」，不挡子目录：家目录下的项目目录是正常使用方式。
func isCwdHomedir(cwd string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	homeCanonical, err := filepath.EvalSymlinks(home)
	if err == nil {
		home = homeCanonical
	}
	cwdCanonical, err := filepath.EvalSymlinks(cwd)
	if err == nil {
		cwd = cwdCanonical
	}
	return samePath(cwd, home)
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	// Windows：盘符大小写不敏感。
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func homedirBypassEnabled() bool {
	return strings.TrimSpace(os.Getenv("TRELLIS_ALLOW_HOMEDIR")) == "1"
}

func homedirGuardMessage(command string) string {
	return fmt.Sprintf("拒绝在家目录里执行 `specrune %s`。\n\n"+
		"本工具管理 .pi/ 这类平台配置目录，而它们在你的家目录里同时存放着\n"+
		"那个平台自己的运行时数据（聊天记录、会话 JSONL、缓存）。在这里执行\n"+
		"可能删掉那些数据。\n\n"+
		"请在项目目录里运行。确实要在 $HOME 下运行请设置 TRELLIS_ALLOW_HOMEDIR=1。",
		command)
}

// =============================================================================
// update
// =============================================================================

func (a *App) cmdUpdate(args []string) error {
	flags := parseArgs(args, "dry-run", "force", "skip-all", "create-new", "allow-downgrade", "migrate", "yes", "help", "h")
	// req:cli-contract#cli-self-discovery-contract「帮助路径不得触发执行」：短路必须落在**任何**副作用之前。update 会
	// 剪写清单、建备份、改模板、写版本戳与 .gitattributes——「敲了 --help 却把
	// 项目改了」是这里最坏的一种失控，所以位置紧跟 parseArgs，在 repoRoot、
	// stat 与一切写盘之前；help 的用户要的是用法，不是「当前目录不是一个
	// SpecRune 项目」。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.lifecycleHelp("update")
		return nil
	}
	dryRun := flags.boolFlag("dry-run")
	force := flags.boolFlag("force", "f")
	skipAll := flags.boolFlag("skip-all", "s")
	createNew := flags.boolFlag("create-new", "n")
	allowDowngrade := flags.boolFlag("allow-downgrade")
	migrate := flags.boolFlag("migrate")

	root := a.repoRoot(flags)
	workflowDir := trellis.WorkflowDir(root)
	if info, err := os.Stat(workflowDir); err != nil || !info.IsDir() {
		return fmt.Errorf("当前目录不是一个 SpecRune 项目：%s 不存在。\n  先运行 specrune init。", workflowDir)
	}

	projectVersion := trellis.ReadInstalledVersion(root)
	cliVersion := a.Version
	// 占位符版本（无 ldflags 的 go build、无 tag 环境的 task build）不可信：
	// 不能参与降级判定，也不能写进版本戳，见 IsPlaceholderVersion。
	devBuild := trellis.IsPlaceholderVersion(cliVersion)
	cmp := trellis.CompareVersions(cliVersion, projectVersion)

	fmt.Fprintln(a.Stdout, "\nSpecRune Update")
	fmt.Fprintln(a.Stdout, "════════════════")
	fmt.Fprintf(a.Stdout, "项目版本: %s\n", projectVersion)
	fmt.Fprintf(a.Stdout, "工具版本: %s\n\n", cliVersion)

	if devBuild {
		fmt.Fprintf(a.Stdout, "工具版本是开发构建（未注入 git tag 版本），跳过降级判定；版本戳保持 %s 不变。\n\n", projectVersion)
	} else if cmp < 0 {
		fmt.Fprintf(a.Stdout, "无法更新：工具版本（%s）低于项目版本（%s），这会降级你的项目。\n\n", cliVersion, projectVersion)
		if !allowDowngrade {
			return fmt.Errorf("  解决方式：升级本工具，或加 --allow-downgrade 明确降级。")
		}
		fmt.Fprintln(a.Stdout, "已设置 --allow-downgrade，继续降级。")
	}

	hashes := trellis.LoadHashes(root)
	isFirstHashTracking := len(hashes) == 0

	// 清单自愈：剪掉当前平台模板表不认领的条目。
	prune, perr := trellis.PruneOrphanManifestKeys(root, hashes, trellis.PruneOptions{Persist: new(!dryRun)})
	if perr != nil {
		return perr
	}
	if len(prune.Pruned) > 0 {
		hashes = prune.Hashes
		// dry-run 下剪枝只在内存里发生（Persist=false），所以措辞必须区分
		// 「已写盘」与「将要写盘」——说成「已剪掉」会让用户以为 dry-run 改了清单。
		header := fmt.Sprintf("  已从 .template-hashes.json 剪掉 %d 条不可追溯条目：", len(prune.Pruned))
		if dryRun {
			header = fmt.Sprintf("  将从 .template-hashes.json 剪掉 %d 条不可追溯条目（dry-run 不写盘）：", len(prune.Pruned))
		}
		// update 侧刻意不调 pruneNotes：本次更新既不写出也不删除这些路径，所以
		// 「不写出、不删除」对 `.specrune/` 侧与外侧都成立，没有例外要限定。update
		// 压根不碰整个 `.specrune/`，凭空加那句只会吓人。
		//
		// 「不可追溯」的定义必须与判据同口径。判据只认「不在当前分发的资产表里、
		// 也不在任何尚未执行的迁移的源之下」，所以这里也**不能**说「追不到本工具
		// 任何一次写入」——更早版本写过、后来停分发的文件同样落进这个差集（已停
		// 分发的 `specrune-channel` 那批就是）。拿判据答不了的事实当结论，正是 R2
		// 要消灭的那类措辞。
		a.printPrunedManifestKeys(prune.Pruned, header,
			"（清单不再认领这些路径，本次更新不写出、不删除它们。",
			"  「不可追溯」= 不在当前版本分发的资产表里，也不在任何尚未执行的迁移的源之下，",
			"  即本工具现在不认领它们——可能是你自己的文件，也可能是本工具早已停分发的东西。）")
	}

	templates := trellis.UpdateTemplateSet(root)
	skipPaths := trellis.LoadUpdateSkipPaths(root)
	templates = trellis.ApplyUpdateSkip(templates, skipPaths)

	// safe-file-delete 不需要 --migrate：它的安全性由哈希白名单保证。
	currentPaths := map[string]bool{}
	for p := range templates {
		currentPaths[p] = true
	}
	safeDeletes := trellis.ClassifySafeFileDeletes(trellis.AllMigrations(), root, skipPaths, currentPaths, false)
	hasSafeDeletes := false
	for _, c := range safeDeletes {
		if c.Action == "delete" {
			hasSafeDeletes = true
		}
	}
	a.printSafeFileDeleteSummary(safeDeletes)

	// 迁移：只在 --migrate 下执行，但**分类与展示**总是做。
	//
	// 分类要总是做，是因为「有未执行的迁移」本身就是用户该知道的信息；执行
	// 要 --migrate，是因为重命名/删除是不可逆的，而一次意外的半迁移会让项目
	// 同时存在新旧两套路径。
	var classified *trellis.ClassifiedMigrations
	pending := trellis.MigrationsForVersion(projectVersion, cliVersion)
	if projectVersion != "unknown" {
		pending = append(pending, trellis.CollectOrphanedMigrations(root, pending)...)
	}
	if len(pending) > 0 {
		fmt.Fprintln(a.Stdout, "\n分析迁移...")
		classified = trellis.ClassifyMigrations(pending, root, hashes, templates)
		a.printMigrationSummary(classified)

		pendingCount := len(classified.Auto) + len(classified.Confirm) + len(classified.Conflict)
		metadata := trellis.MigrationMetadataFor(projectVersion, cliVersion)
		// 硬闸门：破坏性升级里还有未执行的重命名/删除，就必须明确 --migrate。
		// 否则这些条目会被跳过，而后面的版本戳照常推进——旧路径就这么和新
		// 模板永远并存在项目里。
		if pendingCount > 0 && !migrate && !dryRun && cmp > 0 &&
			projectVersion != "unknown" && metadata.Breaking && metadata.RecommendMigrate {
			return fmt.Errorf("✖ 需要迁移：%s → %s 含破坏性变更，必须加 --migrate。\n\n"+
				"  运行：specrune update --migrate\n\n"+
				"  不加 --migrate 时，破坏性版本里的重命名/搬迁不会执行，项目会同时\n"+
				"  留下旧路径和新模板。用 --dry-run 可以先看 --migrate 会做什么。",
				projectVersion, cliVersion)
		}
		if !migrate && (len(classified.Auto) > 0 || len(classified.Confirm) > 0) {
			fmt.Fprintln(a.Stdout, "提示：加 --migrate 可应用迁移（被改动的文件会逐个询问）。")
			if len(classified.Confirm) > 0 {
				fmt.Fprintln(a.Stdout, "     加 --migrate -f 全部执行，--migrate -s 全部跳过。")
			}
			fmt.Fprintln(a.Stdout)
		}
	}

	changes, cerr := trellis.AnalyzeChanges(root, hashes, templates, skipPaths)
	if cerr != nil {
		return cerr
	}
	repairs := trellis.CollectUnchangedFileHashRepairs(changes, hashes)
	a.printChangeSummary(changes, root)

	if isFirstHashTracking && len(changes.Conflict) > 0 {
		fmt.Fprintln(a.Stdout, "首次启用哈希追踪。上面列出的改动未必都是用户改动；本次之后追踪才会准确。")
	}

	// 撤除已废弃的 journal 归并规则，必须在「无事可做」的提前返回之前跑，
	// 否则老仓库不会在 update 时清掉那条指向已消失文件的规则。
	if !dryRun {
		if _, gerr := trellis.RemoveJournalMergeRule(root); gerr != nil {
			return gerr
		}
	}

	// 与上游一致：只有「确实有可执行的迁移项」时，--migrate 才算有事可做。
	// 否则一个空的 --migrate 也会走到「确认继续」并建一份备份，而用户什么
	// 都没得到。
	hasPendingMigrations := migrate && classified != nil &&
		(len(classified.Auto) > 0 || len(classified.Confirm) > 0)

	if len(changes.New) == 0 && len(changes.AutoUpdate) == 0 && len(changes.Conflict) == 0 && !hasPendingMigrations && !hasSafeDeletes {
		// 「已经最新」的出口也要修清单：这正是所有文件都在 unchanged 桶里的
		// 那次运行，也就是唯一会让一个错条目再次被跳过的运行。
		if !dryRun && len(repairs) > 0 {
			if err := trellis.UpdateHashes(root, repairs); err != nil {
				return err
			}
		}
		if cmp == 0 {
			fmt.Fprintln(a.Stdout, "已经是最新的。")
			return nil
		}
		if !dryRun && !devBuild {
			if err := trellis.WriteInstalledVersion(root, cliVersion); err != nil {
				return err
			}
		}
		fmt.Fprintf(a.Stdout, "%s → %s 无需改动任何文件。\n", projectVersion, cliVersion)
		return nil
	}

	if cmp > 0 {
		fmt.Fprintf(a.Stdout, "这将升级：%s → %s\n\n", projectVersion, cliVersion)
	} else if cmp < 0 && !devBuild {
		a.ui().Warn("⚠ 这将降级：%s → %s", projectVersion, cliVersion)
		fmt.Fprintln(a.Stdout)
	}

	if dryRun {
		fmt.Fprintln(a.Stdout, "[dry-run] 未做任何改动。")
		return nil
	}

	// 批处理开关本身就是明确同意，此时不再追问——否则 CI 里
	// `specrune update --force` 会挂在一个没人回答的提示上。
	if !force && !skipAll && !createNew && !flags.boolFlag("yes", "y") {
		if !a.confirmPrompt("继续？") {
			return a.requireInteractive("update")
		}
	}

	backupDir, berr := trellis.CreateBackup(root)
	if berr != nil {
		return berr
	}
	if backupDir != "" {
		rel, _ := filepath.Rel(root, backupDir)
		fmt.Fprintln(a.Stdout)
		a.ui().OK(filepath.ToSlash(rel)+"/", "备份已建立")
	}

	if migrate && classified != nil {
		// 迁移放在备份之后、模板写入之前：模板写入会把新路径建出来，
		// 那时重命名迁移的「目标已存在」分支就会误判成冲突。
		result, merr := trellis.ExecuteMigrations(classified, root, templates, func(item trellis.MigrationItem) trellis.MigrationAction {
			if force {
				return trellis.MigrationActionProceed
			}
			if skipAll {
				return trellis.MigrationActionSkip
			}
			// 交互环境逐条三选一（备份执行 / 直接执行 / 跳过），与上游一致；
			// 拿不到交互（管道 / CI）落回最安全的「先备份再执行」——它在
			// 任何磁盘状态下都不会丢内容。
			if a.stdinInteractive() {
				choice := a.chooseOption(fmt.Sprintf("迁移项 %s：", item.From), migrationOptions(item), 0)
				if act := applyMigrationChoice(choice); act != "" {
					return act
				}
			}
			return trellis.MigrationActionBackupRename
		})
		if merr != nil {
			return merr
		}
		a.printMigrationResult(result)
	}

	safeDeleted := 0
	if hasSafeDeletes {
		safeDeleted = trellis.ExecuteSafeFileDeletes(safeDeletes, root)
		if safeDeleted > 0 {
			fmt.Fprintf(a.Stdout, "\n清理了 %d 个已废弃文件。\n", safeDeleted)
		}
	}

	added, autoUpdated, updated, skipped, createdNew := 0, 0, 0, 0, 0
	filesToHash := map[string]string{}
	maps.Copy(filesToHash, repairs)

	if len(changes.New) > 0 {
		fmt.Fprintln(a.Stdout, "\n新增文件...")
		for _, file := range changes.New {
			if err := writeTemplateFile(file); err != nil {
				return err
			}
			fmt.Fprintf(a.Stdout, "  + %s\n", file.RelativePath)
			filesToHash[file.RelativePath] = file.NewContent
			added++
		}
	}

	if len(changes.AutoUpdate) > 0 {
		fmt.Fprintln(a.Stdout, "\n自动更新模板文件...")
		for _, file := range changes.AutoUpdate {
			if err := writeTemplateFile(file); err != nil {
				return err
			}
			fmt.Fprintf(a.Stdout, "  ↑ %s\n", file.RelativePath)
			filesToHash[file.RelativePath] = file.NewContent
			autoUpdated++
		}
	}

	if len(changes.Conflict) > 0 {
		fmt.Fprintln(a.Stdout, "\n--- 处理冲突 ---")
		// applyAll 记住 a/s/n 的「对本批生效」选择，后续冲突不再重复问。
		applyAll := ""
		nonInteractiveSkipped := false
		for _, file := range changes.Conflict {
			action := resolveConflictAction(force, skipAll, createNew)
			if action == "" {
				action = applyAll
			}
			if action == "" {
				choice := a.chooseOption(fmt.Sprintf("%s 有改动：", file.RelativePath), conflictOptions(), 1)
				action = applyConflictChoice(choice, &applyAll)
				if action == "" {
					nonInteractiveSkipped = true
				}
			}
			if action == "" || action == "skip" {
				fmt.Fprintf(a.Stdout, "  ○ 跳过: %s\n", file.RelativePath)
				skipped++
				continue
			}
			if action == "create-new" {
				if err := trellis.WriteFileAtomic(file.AbsPath+".new", []byte(file.NewContent), 0o644); err != nil {
					return err
				}
				// 列表行保持两空格缩进（与上下行的 ○ 跳过同级）；
				// OKf 自由形态，实体不在行尾。
				a.ui().OKf("  %s 已生成: %s", a.ui().OkMark(), a.ui().Bold(file.RelativePath+".new"))
				createdNew++
				continue
			}
			if err := writeTemplateFile(file); err != nil {
				return err
			}
			a.ui().OKf("  %s 已覆盖: %s", a.ui().OkMark(), a.ui().Bold(file.RelativePath))
			filesToHash[file.RelativePath] = file.NewContent
			updated++
		}
		// action=="" 只出现在非交互环境（chooseOption 拿不到输入）：按最
		// 安全的跳过处理了，但得让用户知道有东西没动，以及怎么显式处理。
		if nonInteractiveSkipped {
			a.uiErr().Warn("! 有冲突文件被跳过（非交互环境拿不到选择）。" +
				"用 --force / --skip-all / --create-new 显式处理，或在交互终端重跑。")
		}
	}
	// 版本戳只能记录真实发布版本（唯一来源是 git tag）。开发构建同步完
	// 模板后保留原戳，等真正的发布版跑 update 时再推进。
	if !devBuild {
		if err := trellis.WriteInstalledVersion(root, cliVersion); err != nil {
			return err
		}
	}
	if len(filesToHash) > 0 {
		if err := trellis.UpdateHashes(root, filesToHash); err != nil {
			return err
		}
	}

	fmt.Fprintln(a.Stdout, "\n--- 汇总 ---")
	summarize := func(label string, n int) {
		if n > 0 {
			fmt.Fprintf(a.Stdout, "  %s: %d 个文件\n", label, n)
		}
	}
	summarize("新增", added)
	summarize("自动更新", autoUpdated)
	summarize("覆盖", updated)
	summarize("跳过", skipped)
	summarize("生成 .new 副本", createdNew)
	summarize("清理废弃文件", safeDeleted)
	if backupDir != "" {
		rel, _ := filepath.Rel(root, backupDir)
		fmt.Fprintf(a.Stdout, "  备份: %s/\n", filepath.ToSlash(rel))
	}

	actionWord := "更新"
	if cmp < 0 && !devBuild {
		actionWord = "降级"
	}
	fmt.Fprintf(a.Stdout, "\n%s完成。（%s → %s）\n", actionWord, projectVersion, cliVersion)
	if createdNew > 0 {
		fmt.Fprintln(a.Stdout, "\n提示：检查 .new 文件，必要时手工合并。")
	}
	return nil
}

// resolveConflictAction 把批处理开关翻译成动作；返回 "" 表示需要交互。
func resolveConflictAction(force, skipAll, createNew bool) string {
	switch {
	case force:
		return "overwrite"
	case skipAll:
		return "skip"
	case createNew:
		return "create-new"
	}
	return ""
}

// writeTemplateFile 写出一份模板文件。
func writeTemplateFile(file trellis.FileChange) error {
	perm := os.FileMode(0o644)
	if strings.HasSuffix(file.RelativePath, ".sh") || strings.HasSuffix(file.RelativePath, ".py") {
		perm = 0o755
	}
	return trellis.WriteFileAtomic(file.AbsPath, []byte(file.NewContent), perm)
}

func (a *App) printSafeFileDeleteSummary(classified []trellis.SafeFileDelete) {
	var toDelete, modified, updateSkip []trellis.SafeFileDelete
	for _, c := range classified {
		switch c.Action {
		case "delete":
			toDelete = append(toDelete, c)
		case "skip-modified":
			modified = append(modified, c)
		case "skip-update-skip":
			updateSkip = append(updateSkip, c)
		}
	}
	if len(toDelete) == 0 && len(modified) == 0 && len(updateSkip) == 0 {
		return
	}
	fmt.Fprintln(a.Stdout, "  废弃文件清理：")
	for _, c := range toDelete {
		fmt.Fprintf(a.Stdout, "    × %s\n", c.Item.From)
	}
	for _, c := range modified {
		fmt.Fprintf(a.Stdout, "    ? %s（已改动，跳过）\n", c.Item.From)
	}
	for _, c := range updateSkip {
		fmt.Fprintf(a.Stdout, "    ○ %s（update.skip，跳过）\n", c.Item.From)
	}
	fmt.Fprintln(a.Stdout)
}

// printPrunedManifestKeys 逐条列出被清单自愈剪掉的键。
//
// 为什么必须逐条、不能只报计数：「剪掉 1 条」与「什么也没说」对用户的价值一样
// ——他既没法判断本工具是不是误认了所有权，也没法自己处置。剪枝是**写盘**动作
// （撤销 uninstall 对这些路径的 unlink 授权），一个不可见的写盘动作比不写更糟，
// 所以剪掉的每一条都必须出现在输出里。计数只是折叠后的同一条事实，两者不冲突。
//
// 标记 `·` 与差集块刻意一致：两个来源在用户眼里都是「清单认领过、而本工具现在
// 不认领」，用两种符号只会让人怀疑那是不是两种不同的故障，进而去查一个并不存在
// 的问题。两个来源**不重叠**——update 侧先剪枝，差集拿到的是剪完的清单，所以同
// 一条路径只会被报一次（详见 printChangeSummary 的注释）。
//
// 三个调用点（update / uninstall / ablate）必须都走这里：剪枝在三处都会发生，
// 只在一处逐条报告，等于让同一个隐形在另外两处复活。
func (a *App) printPrunedManifestKeys(pruned []string, header string, notes ...string) {
	fmt.Fprintf(a.Stdout, "%s\n", header)
	for _, p := range pruned {
		fmt.Fprintf(a.Stdout, "    · %s\n", p)
	}
	for _, n := range notes {
		fmt.Fprintf(a.Stdout, "    %s\n", n)
	}
}

// pruneNotes 组出剪枝的注记：把「`.specrune/` 之内」与「之外」两组条目各自的
// 后果分开说，且每组只在非空时出现。
//
// 为什么必须分开说：剪掉一条 `.specrune/` 下的键，撤掉的只是「这是本工具生成的」
// 这句声明——**文件照样会走**（uninstall 整树删除、ablate 搬进恢复事务）；而
// `.specrune/` 之外那几条的磁盘副本确实原地保留。两句话方向完全相反，混成一句
// 通用文案必然对其中一组是**假的**。用户读 dry-run 正是为了判断「哪些东西我得
// 先抢救」，一句假话足以让他错过唯一一次警告。
//
// 为什么每组都要按需出现：只无条件地说「磁盘上的副本原地保留」，一次只剪掉
// `.specrune/` 侧条目的剪枝会让人在那半句上停住，而它对这一批一个都不适用。
//
// workflowConsequence 是本次命令对整个 `.specrune/` 的处置措辞，由调用点给：三个
// 命令的处置根本不同（update 压根不碰、uninstall 删、ablate 搬），写成一句通用
// 文案必然对其中一个是假的。update 侧的注记本来就对两组都成立（它既不写出也不
// 删除任何一侧），所以它不调本函数。
//
// 措辞的硬约束：**只说「当前版本不再认领」，不说「本工具从没生成过」**。判据答不了
// 后者——它只知道「不在当前分发的资产表里，也不在待执行迁移的源之下」，而一个更早
// 版本写过、后来停分发的文件同样落进这个差集（`specrune-channel` 那批就是）。
// 说「从没生成过」是在拿判据证明不了的事实当结论，那正是 R2 要消灭的那类措辞。
// 真正被证明的只有一件事：这些路径本工具**现在**不写入、不生成。
func pruneNotes(pruned []string, workflowConsequence string) []string {
	underWorkflow, outside := 0, 0
	for _, p := range pruned {
		if isTrellisPath(p) {
			underWorkflow++
		} else {
			outside++
		}
	}

	notes := []string{"（清单不再认领这些路径——本工具现在不写入，也不生成它们。"}
	if outside > 0 {
		notes = append(notes, fmt.Sprintf("  %s/ 之外的 %d 条：磁盘上的副本原地保留，剪掉的只是清单里那条删除授权。",
			trellis.DirWorkflow, outside))
	}
	if underWorkflow > 0 {
		notes = append(notes,
			fmt.Sprintf("  ⚠ %s/ 里的 %d 条不是本工具当前分发的资产（可能是你自己的文件，", trellis.DirWorkflow, underWorkflow),
			"    也可能是本工具早已停分发的东西），剪掉的只是「这是本工具生成的」这句声明。"+workflowConsequence)
	}
	// 右括号挂在最后一句上：注记按行打印，uninstall / ablate 拿到的是本函数的返回值，
	// 没人替它补上结尾——留一个悬空的全角括号在用户面前。
	notes[len(notes)-1] += "）"
	return notes
}

func (a *App) printChangeSummary(changes *trellis.ChangeAnalysis, root string) {
	fmt.Fprintln(a.Stdout, "\n扫描改动...")

	if len(changes.New) > 0 {
		fmt.Fprintln(a.Stdout, "  新文件（将新增）：")
		for _, f := range changes.New {
			fmt.Fprintf(a.Stdout, "    + %s\n", f.RelativePath)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(changes.AutoUpdate) > 0 {
		fmt.Fprintln(a.Stdout, "  模板已升级（将自动更新）：")
		for _, f := range changes.AutoUpdate {
			fmt.Fprintf(a.Stdout, "    ↑ %s\n", f.RelativePath)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(changes.Unchanged) > 0 {
		fmt.Fprintln(a.Stdout, "  未变化（将跳过）：")
		shown := changes.Unchanged
		if len(shown) > 8 {
			shown = shown[:8]
		}
		for _, f := range shown {
			fmt.Fprintf(a.Stdout, "    ○ %s\n", f.RelativePath)
		}
		if len(changes.Unchanged) > 8 {
			fmt.Fprintf(a.Stdout, "    ... 以及另外 %d 个\n", len(changes.Unchanged)-8)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(changes.Conflict) > 0 {
		fmt.Fprintln(a.Stdout, "  被你改过（需要决定）：")
		for _, f := range changes.Conflict {
			fmt.Fprintf(a.Stdout, "    ? %s\n", f.RelativePath)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(changes.UserDeleted) > 0 {
		fmt.Fprintln(a.Stdout, "  被你删除（保留删除）：")
		for _, f := range changes.UserDeleted {
			fmt.Fprintf(a.Stdout, "    ✕ %s\n", f.RelativePath)
		}
		fmt.Fprintln(a.Stdout)
	}
	// 差集报告的措辞只能陈述清单事实，不能替清单断言所有权。
	//
	// 「清单里有一条」≠「本工具写过它」：`InitializeHashes` 对 `.specrune/` 是
	// 无差别递归扫描，从不进 hashExcludePatterns 的文件——哪怕本工具从没写过
	// ——也会被登记成「受管」。所以「本工具曾写入 / 曾分发」对这类条目是**假的**。
	// 「被你删除」同样错：用户会去找一个自己没做过的操作。
	//
	// `·` 与剪枝逐条列表（printPrunedManifestKeys）同标记，两个来源不重叠：
	// `cmdUpdate` 先剪枝、并把剪完的清单交给 `AnalyzeChanges`，所以进到这里的键
	// 只可能是剪枝**判为可追溯**的那批（在资产表里，或在待执行迁移的源之下）。
	// 而这两类都已被 `collectUndistributed` 各自的排除项挡掉（前者仍在 templates
	// 里，或被 update.skip 命中；后者命中 pathUnderAnyRoot）。
	//
	// 也就是说这个块在 update 链路上**恒为空**（实测：`.specrune/` 与平台侧各一条
	// 不可追溯条目跑一轮 update --dry-run，块出现 0 次，两条各被报 1 次）。
	// 留着它不是为了「还能报点什么」，而是当**两个判据漂移的告警器**：一旦它
	// 非空，就说明剪枝与差集对同一个键给出了矛盾结论——那正是本文件开头引用的
	// 「一个机制两处各写一遍」纪律要防的故障。`TestRepoManifestHasNoUndistributed-
	// Entries` 直接拿真实清单 × `collectUndistributed` 守住这个函数本身。
	if len(changes.NoLongerDistributed) > 0 {
		fmt.Fprintln(a.Stdout, "  清单登记为受管、当前版本不再分发：")
		for _, f := range changes.NoLongerDistributed {
			fmt.Fprintf(a.Stdout, "    · %s\n", f.RelativePath)
		}
		fmt.Fprintln(a.Stdout, "    （这些路径在清单里被记为受管，但当前版本的模板集合里没有它们。")
		fmt.Fprintln(a.Stdout, "      本次更新不写出、不删除，磁盘上的副本与清单条目都不受影响。）")
		fmt.Fprintln(a.Stdout)
	}

	var existing []string
	for _, p := range changes.Protected {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil && info.IsDir() {
			existing = append(existing, p)
		}
	}
	if len(existing) > 0 {
		fmt.Fprintln(a.Stdout, "  用户数据（保留）：")
		for _, p := range existing {
			fmt.Fprintf(a.Stdout, "    ○ %s/\n", p)
		}
		fmt.Fprintln(a.Stdout)
	}
}

// =============================================================================
// uninstall
// =============================================================================

func (a *App) cmdUninstall(args []string) error {
	flags := parseArgs(args, "yes", "dry-run", "help", "h")
	// 短路必须在剪清单（PruneOrphanManifestKeys 的 Persist 分支会写盘）与
	// 删除计划之前——见 cmdUpdate 的同一条说明。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.lifecycleHelp("uninstall")
		return nil
	}
	yes := flags.boolFlag("yes", "y")
	dryRun := flags.boolFlag("dry-run")

	root := a.repoRoot(flags)
	if isCwdHomedir(root) && !homedirBypassEnabled() {
		return fmt.Errorf("%s", homedirGuardMessage("uninstall"))
	}

	workflowDir := trellis.WorkflowDir(root)
	if info, err := os.Stat(workflowDir); err != nil || !info.IsDir() {
		fmt.Fprintln(a.Stdout, "本项目没有安装 SpecRune（未找到 .specrune/ 目录）。")
		return nil
	}

	hashes := trellis.LoadHashes(root)
	if len(hashes) == 0 {
		return fmt.Errorf("找到了 .specrune/ 但没有清单文件，无法判断哪些平台文件是本工具写入的。\n" +
			"  若确认不再需要，可手工删除 .specrune/。")
	}

	// 清单自愈必须在建计划之前跑：被污染的条目一旦进了删除列表，
	// 用户的平台运行时数据就会被 unlink。
	prune, perr := trellis.PruneOrphanManifestKeys(root, hashes, trellis.PruneOptions{Persist: new(!dryRun)})
	if perr != nil {
		return perr
	}
	if len(prune.Pruned) > 0 {
		// 注记里「原地保留」只对 `.specrune/` 之外那几条成立，`.specrune/` 里那几条
		// 照样会被整树删掉——pruneNotes 按两组分开说。措辞刻意是「本工具不写入，
		// 也不生成它们」而不是「本工具从没写过」：已停分发的平台模板
		// （`specrune-channel` 那批）本工具确实写过，只是不再认领。
		header := fmt.Sprintf("  已剪掉 %d 条不可追溯清单条目：", len(prune.Pruned))
		if dryRun {
			header = fmt.Sprintf("  将剪掉 %d 条不可追溯清单条目（dry-run 不写盘）：", len(prune.Pruned))
		}
		a.printPrunedManifestKeys(prune.Pruned, header,
			pruneNotes(prune.Pruned,
				"但它们仍会随整个 "+trellis.DirWorkflow+"/ 被整树删除——想保留请先移走。")...)
	}
	hashes = prune.Hashes

	plan, berr := trellis.BuildManagedRemovalPlan(root, hashes, trellis.BuildManagedRemovalPlanOptions{})
	if berr != nil {
		return berr
	}
	a.printUninstallPlan(root, plan)

	// 家目录受管文件（能力接口申报，当前仅 DSH profile）：仓库清理之外
	// 的另一半卸载面。dry-run 只列不做。
	for _, f := range trellis.HomeManagedFiles() {
		fmt.Fprintf(a.Stdout, "  将擦除家目录受管文件（若存在）：%s（%s）\n", f.Path, f.Reason)
	}

	// `.specrune/` 里存着没有备份的用户数据（规范、任务 PRD、会话记录）。
	// uninstall 整棵树删掉且不备份，所以先列出来。
	uncommitted := collectUncommittedTrellisData(root)
	if len(uncommitted) > 0 {
		a.ui().Warn("\n⚠ .specrune/ 下有 %d 个未提交文件（spec/tasks/workspace/sessions）将被永久删除且无备份：", len(uncommitted))
		shown := uncommitted
		if len(shown) > 20 {
			shown = shown[:20]
		}
		for _, p := range shown {
			fmt.Fprintf(a.Stdout, "    %s\n", p)
		}
		if len(uncommitted) > 20 {
			fmt.Fprintf(a.Stdout, "    … 以及另外 %d 个\n", len(uncommitted)-20)
		}
		fmt.Fprintln(a.Stdout, "  想保留就先提交或 stash。")
	}

	if dryRun {
		fmt.Fprintln(a.Stdout, "[dry-run] 未做任何改动。")
		return nil
	}

	// 脚本化的 --yes 运行时没人会读到上面的警告，所以在脏数据上失败关闭。
	if len(uncommitted) > 0 && yes && strings.TrimSpace(os.Getenv("TRELLIS_ALLOW_DIRTY_UNINSTALL")) != "1" {
		return fmt.Errorf("拒绝在 .specrune/ 存在未提交用户数据时用 --yes 卸载"+
			"（spec/tasks/workspace/sessions 下共 %d 个文件）。\n"+
			"  先提交或 stash；或去掉 --yes 以交互式确认；或设置 TRELLIS_ALLOW_DIRTY_UNINSTALL=1 覆盖。", len(uncommitted))
	}

	if !yes {
		if !a.confirmPrompt("继续？") {
			return a.requireInteractive("uninstall")
		}
	}

	summary := trellis.ExecuteManagedRemovalPlan(root, plan)
	fmt.Fprintf(a.Stdout, "\n已卸载：删除 %d 个文件，修改 %d 个文件，移除 %d 个目录。\n",
		summary.DeletedFiles, summary.ModifiedFiles, summary.DeletedDirs)

	// 家目录受管块在仓库清理**之后**擦除：仓库是主 uninstall 面，家目录是
	// 宿主挂载面——主面失败时（上面的闸门/错误路径）不该动用户的
	// cordis.patch.yml。best-effort，失败不回滚仓库删除。
	done, failed := trellis.ScrubHomeManagedFiles()
	for _, mod := range done {
		fmt.Fprintf(a.Stdout, "已擦除家目录受管块：%s（%s）\n", mod.PosixPath, mod.Reason)
	}
	// dry-run 承诺过「将擦除」的条目执行时无声跳过 = 假成功（guides
	// failure-mode §4c）——失败必须点名，让用户知道宿主可能还挂着插件。
	for _, f := range failed {
		fmt.Fprintf(a.Stderr, "警告：家目录受管块擦除失败——%s（宿主可能仍挂载 SpecRune 插件，请手查）\n", f)
	}
	return nil
}

// collectUncommittedTrellisData 列出 `.specrune/` 用户数据子目录下未提交的文件。
//
// 非 git 仓库或 git 不可用时返回空——那时我们无从判断，宁可少警告一次，
// 也不要给出一个看起来权威的空列表。
func collectUncommittedTrellisData(root string) []string {
	if !trellis.IsGitWorktree(root) {
		return nil
	}
	targets := []string{
		trellis.DirWorkflow + "/" + trellis.DirSpec,
		trellis.DirWorkflow + "/" + trellis.DirTasks,
		trellis.DirWorkflow + "/" + trellis.DirWorkspace,
		// 会话记录（req:sessions-memory#session-record-authoritative）是用户数据，
		// 与 spec/tasks/workspace 同等——漏掉它等于给「有未提交记忆」的仓库
		// 开了后门：uninstall 会无备份地删掉它。
		trellis.DirWorkflow + "/" + trellis.DirSessions,
	}
	// status 可能很慢（大仓库 / 网络文件系统），所以要放宽超时而不是沿用 2 秒。
	code, out, _, _ := trellis.RunGitFull(append([]string{"status", "--porcelain", "--"}, targets...), root, trellis.ProbeTimeout)
	if code != 0 {
		return nil
	}
	var files []string
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// 去掉两字符状态位；重命名取「→」之后的那一段。
		if idx := strings.Index(line, " -> "); idx >= 0 {
			line = strings.TrimSpace(line[idx+4:])
		} else if fields := strings.Fields(line); len(fields) > 1 {
			line = strings.Join(fields[1:], " ")
		}
		files = append(files, strings.Trim(line, `"`))
	}
	return files
}

func (a *App) printUninstallPlan(root string, plan *trellis.ManagedRemovalPlan) {
	fmt.Fprintln(a.Stdout, "\nSpecRune 卸载计划")

	var present []trellis.PlannedDeletion
	for _, d := range plan.Deletions {
		if !d.Missing {
			present = append(present, d)
		}
	}
	// 「受管条目」这个措辞是审过的：建计划之前清单先过了剪枝自愈，所以能留到
	// 这里的每一条都追溯得到本工具某一次真实的写入（当前版本分发的资产，或某条
	// 尚未执行的迁移的源）。`.specrune/` 下碰巧躺在那儿、本工具从没生成过的文件
	// **不会**被列成「将删除的受管条目」——它们已在剪枝那一步被逐条报出。
	fmt.Fprintf(a.Stdout, "将删除（%d 项受管条目）：\n", len(present)+1)
	for _, d := range present {
		fmt.Fprintf(a.Stdout, "  - %s\n", d.PosixPath)
	}
	// 整目录那一行必须把「不是本工具生成的也在内」写出来。用户读 dry-run 正是为了
	// 判断风险，而只说「含你的规范、任务 PRD、journal 与记忆」会让人以为除那几类
	// 之外的就都是本工具的——于是自己丢进去的笔记被删掉时毫无预警。
	fmt.Fprintf(a.Stdout, "  - %s/  （整个目录：本工具生成的受管文件在上面逐条列出，\n", trellis.DirWorkflow)
	fmt.Fprintf(a.Stdout, "       但目录里任何文件都会被删——包括你的规范、任务 PRD、journal、记忆，\n")
	fmt.Fprintf(a.Stdout, "       以及任何你自己放进去、本工具从没生成过的东西。）\n")

	if len(plan.Modifications) > 0 {
		fmt.Fprintf(a.Stdout, "\n将修改（%d 个文件）：\n", len(plan.Modifications))
		for _, m := range plan.Modifications {
			fmt.Fprintf(a.Stdout, "  ~ %s  （%s）\n", m.PosixPath, m.Reason)
		}
	}
	missing := 0
	for _, d := range plan.Deletions {
		if d.Missing {
			missing++
		}
	}
	if missing > 0 {
		fmt.Fprintf(a.Stdout, "\n（%d 条清单条目在磁盘上已不存在——跳过。）\n", missing)
	}
	fmt.Fprintln(a.Stdout)
}

// =============================================================================
// ablate
// =============================================================================

func (a *App) cmdAblate(args []string) error {
	flags := parseArgs(args, "yes", "dry-run", "help", "h")
	// 短路在建立消融事务（StageAblationTransaction 会搬走整个 .specrune）之前。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.lifecycleHelp("ablate")
		return nil
	}
	yes := flags.boolFlag("yes", "y")
	dryRun := flags.boolFlag("dry-run")

	root := a.repoRoot(flags)
	if isCwdHomedir(root) && !homedirBypassEnabled() {
		return fmt.Errorf("%s", homedirGuardMessage("ablate"))
	}

	projectRoot := trellis.CanonicalProjectRoot(root)
	stateRoot := trellis.GetAblationStateRoot()
	if err := trellis.AssertExternalStateRoot(projectRoot, stateRoot); err != nil {
		return err
	}
	paths, perr := trellis.GetTransactionPaths(projectRoot, stateRoot)
	if perr != nil {
		return perr
	}
	if info, err := trellis.LstatIfPresent(paths.TransactionDir); err != nil {
		return err
	} else if info != nil {
		return fmt.Errorf("该项目已经处于消融状态，或上一次消融被中断。先运行 `specrune restore`。")
	}

	workflowDir := filepath.Join(projectRoot, trellis.DirWorkflow)
	if info, err := trellis.LstatIfPresent(workflowDir); err != nil {
		return err
	} else if info == nil {
		fmt.Fprintln(a.Stdout, "本项目没有安装 SpecRune。")
		return nil
	}

	hashes := trellis.LoadHashes(projectRoot)
	if len(hashes) == 0 {
		return fmt.Errorf("清单缺失或不是 v2 schema。消融前请先运行当前的 `specrune update`。")
	}

	var configured []string
	for p := range trellis.ConfiguredPlatforms(projectRoot) {
		configured = append(configured, p)
	}
	prune, prerr := trellis.PruneOrphanManifestKeys(projectRoot, hashes, trellis.PruneOptions{Persist: new(false)})
	if prerr != nil {
		return prerr
	}
	if len(prune.Pruned) > 0 {
		// ablate 的剪枝恒为 Persist=false，所以「在内存里」这句限定必须留着：
		// 它是用户判断「清单有没有被改」的唯一依据。
		// 与 uninstall 侧同一处诚实性要求：剪掉的 `.specrune/` 条目照样会随整棵
		// 目录被搬进恢复事务，所以「原地保留」那句必须被例外限定。差别在于
		// ablate 是**搬**不是删——用户读这份计划是为了知道 restore 能不能把
		// 东西拿回来，说成「被删除」会让一份可逆的操作看起来不可逆。
		// 「清单文件本身也不改」是 ablate 独有的事实（剪枝恒为 Persist=false），
		// 所以放在调用点而不是 pruneNotes 里。
		notes := append(
			pruneNotes(prune.Pruned,
				"但它们仍会随整棵 "+trellis.DirWorkflow+"/ 被搬进恢复事务，restore 能搬回来。"),
			"  清单文件本身也不改——剪枝只在内存里发生。")
		a.printPrunedManifestKeys(prune.Pruned,
			fmt.Sprintf("  已在内存里剪掉 %d 条不可追溯清单条目：", len(prune.Pruned)), notes...)
	}
	hashes = prune.Hashes

	plan, berr := trellis.BuildManagedRemovalPlan(projectRoot, hashes, trellis.BuildManagedRemovalPlanOptions{StrictPaths: true})
	if berr != nil {
		return fmt.Errorf("%v\n  把受管文件恢复成本工具生成的样子，或删掉它那条过期清单条目，然后重试。", berr)
	}

	prunable := collectPrunableDirectories(projectRoot, plan)
	a.printAblatePlan(plan, prunable, paths.TransactionDir)

	if dryRun {
		fmt.Fprintln(a.Stdout, "[dry-run] 未改动任何文件，也未建立恢复状态。")
		return nil
	}
	if !yes {
		if !a.confirmPrompt("临时移除本项目的全部 SpecRune 痕迹？") {
			return a.requireInteractive("ablate")
		}
	}

	entries, eerr := buildAblationEntries(projectRoot, plan, prunable)
	if eerr != nil {
		return eerr
	}

	tx, serr := trellis.StageAblationTransaction(trellis.StageAblationInput{
		ProjectRoot:         projectRoot,
		ConfiguredPlatforms: configured,
		Manifest:            hashes,
		Entries:             entries,
	}, trellis.StageAblationOptions{Version: a.Version})
	if serr != nil {
		return serr
	}

	failed := func(err error) error {
		// 自动回滚：一次失败的消融如果不回滚，用户得到的就是一个半删除的
		// 项目，而不是「什么都没发生」。
		if rerr := trellis.RollbackAblationTransaction(tx, false); rerr != nil {
			if tx.State.Status != trellis.AblationPreparing && tx.State.Status != trellis.AblationRestoring {
				_ = trellis.TransitionAblationState(tx, trellis.AblationStatusConflict)
			}
			return fmt.Errorf("消融失败且自动回滚未完成，恢复状态仍留在 %s。\n  原始错误：%v\n  回滚错误：%v",
				tx.Paths.TransactionDir, err, rerr)
		}
		return err
	}

	if err := applyAblationPlan(projectRoot, plan, prunable, tx); err != nil {
		return failed(err)
	}
	if err := trellis.VerifyAblatedState(tx); err != nil {
		return failed(err)
	}
	if err := trellis.TransitionAblationState(tx, trellis.AblationApplied); err != nil {
		return failed(err)
	}

	fmt.Fprintln(a.Stdout, "本项目已完整消融。")
	fmt.Fprintln(a.Stdout, "开始对照前请先新开一个 agent 会话。")
	fmt.Fprintln(a.Stdout, "git 里可能显示受管文件被删除；全局 CLI 与宿主会话记录未被移除。")
	return nil
}

func (a *App) printAblatePlan(plan *trellis.ManagedRemovalPlan, prunable []string, transactionDir string) {
	var deletions []trellis.PlannedDeletion
	for _, d := range plan.Deletions {
		if !d.Missing && !isTrellisPath(d.PosixPath) {
			deletions = append(deletions, d)
		}
	}
	fmt.Fprintln(a.Stdout, "\nSpecRune 全量消融计划")
	fmt.Fprintf(a.Stdout, "将移除（%d 项受管条目）：\n", len(deletions)+1)
	for _, d := range deletions {
		fmt.Fprintf(a.Stdout, "  - %s\n", d.PosixPath)
	}
	// 与 uninstall 侧同一处诚实性要求，但措辞必须区分**搬**与**删**：ablate 的
	// 整棵 .specrune/ 进恢复事务、restore 能搬回来，所以把「不是本工具生成的也在
	// 内」说清楚之后还要告诉用户它们是可恢复的——否则一个可逆的操作会被读成不可逆。
	fmt.Fprintf(a.Stdout, "  - %s/\n", trellis.DirWorkflow)
	fmt.Fprintf(a.Stdout, "       （整棵目录都被搬进恢复事务：本工具生成的受管文件在上面逐条列出，\n")
	fmt.Fprintf(a.Stdout, "         但目录里任何文件都会一起走——包括你的规范、任务 PRD、journal、记忆，\n")
	fmt.Fprintf(a.Stdout, "         以及任何你自己放进去、本工具从没生成过的东西。它们会被搬走而不是删掉。）\n")
	if len(plan.Modifications) > 0 {
		fmt.Fprintf(a.Stdout, "\n将被擦除（%d 个混合所有权文件）：\n", len(plan.Modifications))
		for _, m := range plan.Modifications {
			fmt.Fprintf(a.Stdout, "  ~ %s\n", m.PosixPath)
		}
	}
	if len(prunable) > 0 {
		fmt.Fprintf(a.Stdout, "\n将清理 %d 个变空的受管目录。\n", len(prunable))
	}
	fmt.Fprintf(a.Stdout, "\n恢复事务：%s\n", transactionDir)
	fmt.Fprintln(a.Stdout, "恢复副本包含 .specrune 里任务/规范/工作区的精确字节，可能含你写的敏感文本。该事务保留到还原校验通过为止。")
}

func isTrellisPath(relativePath string) bool {
	return relativePath == trellis.DirWorkflow || strings.HasPrefix(relativePath, trellis.DirWorkflow+"/")
}

// collectPrunableDirectories 预测哪些受管目录在删除之后会变空。
func collectPrunableDirectories(projectRoot string, plan *trellis.ManagedRemovalPlan) []string {
	deleted := map[string]bool{}
	for _, d := range plan.Deletions {
		if d.Missing || isTrellisPath(d.PosixPath) {
			continue
		}
		abs, err := filepath.Abs(d.AbsPath)
		if err == nil {
			deleted[abs] = true
		}
	}

	candidates := map[string]bool{}
	for abs := range deleted {
		current := filepath.Dir(abs)
		for current != projectRoot && strings.HasPrefix(current, projectRoot+string(filepath.Separator)) {
			rel, err := filepath.Rel(projectRoot, current)
			if err != nil {
				break
			}
			posix := filepath.ToSlash(rel)
			if !isManagedDirTerritory(posix) {
				break
			}
			candidates[current] = true
			current = filepath.Dir(current)
		}
	}

	memo := map[string]bool{}
	var willBeEmpty func(dir string) bool
	willBeEmpty = func(dir string) bool {
		if cached, ok := memo[dir]; ok {
			return cached
		}
		info, err := trellis.LstatIfPresent(dir)
		if err != nil || info == nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			memo[dir] = false
			return false
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			memo[dir] = false
			return false
		}
		empty := true
		for _, e := range entries {
			child := filepath.Join(dir, e.Name())
			absChild, aerr := filepath.Abs(child)
			if aerr == nil && deleted[absChild] {
				continue
			}
			childInfo, lerr := trellis.LstatIfPresent(child)
			if lerr != nil || childInfo == nil {
				empty = false
				break
			}
			if !childInfo.IsDir() || childInfo.Mode()&os.ModeSymlink != 0 || !candidates[child] || !willBeEmpty(child) {
				empty = false
				break
			}
		}
		memo[dir] = empty
		return empty
	}

	var out []string
	for dir := range candidates {
		if !willBeEmpty(dir) {
			continue
		}
		rel, err := filepath.Rel(projectRoot, dir)
		if err != nil {
			continue
		}
		out = append(out, filepath.ToSlash(rel))
	}
	sortByDepthDesc(out)
	return out
}

// isManagedDirTerritory 判断一个目录是否属于「受管目录的领地」。
//
// 排除 `.specrune` 自身：它是整体删除的目标，不是要清理的空目录候选。
func isManagedDirTerritory(relativeDir string) bool {
	for _, managed := range trellis.AllManagedDirs() {
		if managed == trellis.DirWorkflow {
			continue
		}
		if relativeDir == managed ||
			strings.HasPrefix(relativeDir, managed+"/") ||
			strings.HasPrefix(managed, relativeDir+"/") {
			return true
		}
	}
	return false
}

func sortByDepthDesc(paths []string) {
	for i := 1; i < len(paths); i++ {
		for j := i; j > 0 && strings.Count(paths[j], "/") > strings.Count(paths[j-1], "/"); j-- {
			paths[j], paths[j-1] = paths[j-1], paths[j]
		}
	}
}

// buildAblationEntries 为每条计划项建立「前 / 期望后」指纹对。
func buildAblationEntries(projectRoot string, plan *trellis.ManagedRemovalPlan, prunable []string) ([]trellis.AblationEntry, error) {
	var entries []trellis.AblationEntry
	seen := map[string]bool{}
	add := func(relativePath string, pre, expected trellis.PathFingerprint) {
		if seen[relativePath] {
			return
		}
		seen[relativePath] = true
		entry := trellis.AblationEntry{RelativePath: relativePath, Pre: pre, ExpectedAblated: expected}
		if pre.Kind != trellis.PathAbsent {
			entry.BackupPath = "backup/" + relativePath
		}
		entries = append(entries, entry)
	}

	for _, d := range plan.Deletions {
		if isTrellisPath(d.PosixPath) {
			continue
		}
		pre, err := trellis.FingerprintPath(d.AbsPath)
		if err != nil {
			return nil, err
		}
		if pre.Kind == trellis.PathDirectory {
			return nil, fmt.Errorf("清单条目是目录而不是受管叶子文件: %s", d.PosixPath)
		}
		add(d.PosixPath, pre, trellis.PathFingerprint{Kind: trellis.PathAbsent})
	}

	for _, m := range plan.Modifications {
		pre, err := trellis.FingerprintPath(m.AbsPath)
		if err != nil {
			return nil, err
		}
		if pre.Kind != trellis.PathFile {
			return nil, fmt.Errorf("混合所有权路径不是普通文件: %s", m.PosixPath)
		}
		add(m.PosixPath, pre, trellis.ExpectedFileFingerprint(m.Result.Content, pre.Mode))
	}

	for _, dir := range prunable {
		abs := filepath.Join(projectRoot, filepath.FromSlash(dir))
		pre, err := trellis.FingerprintPath(abs)
		if err != nil {
			return nil, err
		}
		add(dir, pre, trellis.PathFingerprint{Kind: trellis.PathAbsent})
	}

	trellisAbs := filepath.Join(projectRoot, trellis.DirWorkflow)
	pre, err := trellis.FingerprintPath(trellisAbs)
	if err != nil {
		return nil, err
	}
	add(trellis.DirWorkflow, pre, trellis.PathFingerprint{Kind: trellis.PathAbsent})
	return entries, nil
}

// applyAblationPlan 执行消融：先擦除混合文件，再删叶子，最后整体删 `.specrune/`。
func applyAblationPlan(projectRoot string, plan *trellis.ManagedRemovalPlan, prunable []string, tx *trellis.LoadedAblationTransaction) error {
	preByPath := map[string]trellis.PathFingerprint{}
	for _, e := range tx.State.Entries {
		preByPath[e.RelativePath] = e.Pre
	}

	for _, m := range plan.Modifications {
		if err := trellis.WriteFileAtomic(m.AbsPath, []byte(m.Result.Content), 0o644); err != nil {
			return err
		}
		if pre := preByPath[m.PosixPath]; !trellis.IsWindows() && pre.Kind == trellis.PathFile {
			_ = os.Chmod(m.AbsPath, os.FileMode(pre.Mode))
		}
	}

	for _, d := range plan.Deletions {
		if d.Missing || isTrellisPath(d.PosixPath) {
			continue
		}
		info, err := os.Lstat(d.AbsPath)
		if err != nil {
			return err
		}
		if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("拒绝 unlink 受管目录: %s", d.PosixPath)
		}
		if err := os.Remove(d.AbsPath); err != nil {
			return err
		}
	}

	trellisAbs := filepath.Join(projectRoot, trellis.DirWorkflow)
	info, err := trellis.LstatIfPresent(trellisAbs)
	if err != nil {
		return err
	}
	if info != nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(trellisAbs); err != nil {
				return err
			}
		} else if err := os.RemoveAll(trellisAbs); err != nil {
			return err
		}
	}

	// 从深到浅删：子目录先空，父目录才可能空。
	for _, dir := range prunable {
		abs := filepath.Join(projectRoot, filepath.FromSlash(dir))
		entries, rerr := os.ReadDir(abs)
		if rerr != nil {
			continue
		}
		if len(entries) == 0 {
			_ = os.Remove(abs)
		}
	}
	return nil
}

// =============================================================================
// restore
// =============================================================================

func (a *App) cmdRestore(args []string) error {
	flags := parseArgs(args, "yes", "dry-run", "help", "h")
	// 短路在读事务并把它搬回去（RestoreAblationTransaction）之前。
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.lifecycleHelp("restore")
		return nil
	}
	yes := flags.boolFlag("yes", "y")
	dryRun := flags.boolFlag("dry-run")

	root := a.repoRoot(flags)
	if isCwdHomedir(root) && !homedirBypassEnabled() {
		return fmt.Errorf("%s", homedirGuardMessage("restore"))
	}

	tx, lerr := trellis.LoadAblationTransaction(root)
	if lerr != nil {
		return lerr
	}
	if tx == nil {
		fmt.Fprintln(a.Stdout, "本项目没有消融事务。")
		return nil
	}

	fmt.Fprintln(a.Stdout, "\nSpecRune 还原计划")
	fmt.Fprintf(a.Stdout, "将从 %s 还原 %d 个受管路径。\n", tx.Paths.TransactionDir, len(tx.State.Entries))
	fmt.Fprintf(a.Stdout, "事务建立于 %s，工具版本 %s。\n\n", tx.State.CreatedAt, tx.State.TrellisVersion)

	if !dryRun && !yes {
		if !a.confirmPrompt("还原到消融前的精确状态？") {
			return a.requireInteractive("restore")
		}
	}

	if err := trellis.RestoreAblationTransaction(tx, trellis.RestoreAblationOptions{
		DryRun:             dryRun,
		DeleteAfterRestore: !dryRun,
	}); err != nil {
		return err
	}

	if dryRun {
		fmt.Fprintln(a.Stdout, "[dry-run] 还原无冲突，未改动任何文件。")
		return nil
	}
	fmt.Fprintln(a.Stdout, "项目状态已精确还原。")
	fmt.Fprintln(a.Stdout, "请新开一个 agent 会话继续使用。")
	return nil
}

func (a *App) printMigrationSummary(c *trellis.ClassifiedMigrations) {
	total := len(c.Auto) + len(c.Confirm) + len(c.Conflict) + len(c.Skip)
	if total == 0 {
		fmt.Fprintln(a.Stdout, "  没有需要应用的迁移。")
		return
	}
	if len(c.Auto) > 0 {
		a.ui().OKf("  %s 将自动迁移（未被改动）：", a.ui().OkMark())
		for _, item := range c.Auto {
			a.printMigrationItem("    ", item)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(c.Confirm) > 0 {
		a.ui().Warn("  ⚠ 需要确认（被你改动过）：")
		for _, item := range c.Confirm {
			a.printMigrationItem("    ", item)
		}
		fmt.Fprintln(a.Stdout)
	}
	if len(c.Conflict) > 0 {
		fmt.Fprintln(a.Stdout, "  ⊘ 冲突（新旧都在）：")
		for _, item := range c.Conflict {
			a.printMigrationItem("    ", item)
		}
		fmt.Fprintln(a.Stdout, "    → 请手工处理：合并或删掉其中一个，然后重跑 update")
		fmt.Fprintln(a.Stdout)
	}
	if len(c.Skip) > 0 {
		fmt.Fprintf(a.Stdout, "  ○ 跳过（不存在、受保护、或不是本工具创建的）：%d 条\n\n", len(c.Skip))
	}
}

func (a *App) printMigrationItem(indent string, item trellis.MigrationItem) {
	switch item.Type {
	case trellis.MigrationRename:
		fmt.Fprintf(a.Stdout, "%s%s → %s\n", indent, item.From, item.To)
	case trellis.MigrationRenameDir:
		fmt.Fprintf(a.Stdout, "%s[目录] %s/ → %s/\n", indent, item.From, item.To)
	default:
		fmt.Fprintf(a.Stdout, "%s✕ %s\n", indent, item.From)
	}
}

func (a *App) printMigrationResult(r trellis.MigrationResult) {
	var parts []string
	if r.Renamed > 0 {
		parts = append(parts, fmt.Sprintf("重命名 %d", r.Renamed))
	}
	if r.Deleted > 0 {
		parts = append(parts, fmt.Sprintf("删除 %d", r.Deleted))
	}
	if r.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("跳过 %d", r.Skipped))
	}
	if r.Conflicts > 0 {
		parts = append(parts, fmt.Sprintf("冲突 %d", r.Conflicts))
	}
	if len(parts) > 0 {
		fmt.Fprintf(a.Stdout, "迁移完成：%s\n", strings.Join(parts, "，"))
	}
}
