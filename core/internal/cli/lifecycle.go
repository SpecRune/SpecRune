package cli

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune"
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

// confirmPrompt 向用户要一次「是/否」，默认「是」。
//
// 非交互与 EOF 都按「否」：拿不到答案时默认同意的失败方向最贵（8 个调用点里 7 个
// 是破坏性的）。直接回车（空行）仍按「是」。
func (a *App) confirmPrompt(message string) bool {
	if !a.stdinInteractive() {
		return false
	}
	fmt.Fprintf(a.Stdout, "%s [Y/n] ", message)
	// 用进程内唯一那只行读取器：另开一只 bufio.Reader 会与它抢同一批缓冲字节，
	// 粘贴多行时后读的那一侧永远等不到数据（req:core/ui-guidelines#single-reader）。
	line, err := a.lineReader().ReadString('\n')
	// 把「是/否」的解释留在纯函数里，生产路径
	// 与单测走同一份实现——两处各写一遍的话，改动真实行为的那份可以完全不红。
	agree := confirmAnswer(line, err)
	if err != nil && strings.TrimSpace(line) == "" {
		// 拿不到答案时说一句，别让用户对着「什么都没发生」发呆。
		fmt.Fprintln(a.Stdout)
		fmt.Fprintln(a.Stdout, "（未读到输入，按「否」处理）")
	}
	return agree
}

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

func (a *App) requireInteractive(command string) error {
	return fmt.Errorf("拒绝在非交互 shell 里为 %s 请求确认。\n"+
		"  加 --yes/-y 明确同意，或加 --dry-run 只看计划。", command)
}

// lifecycleHelp 打印四条生命周期命令的用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行）。
//
// 四条命令各自的选项段分开写、只有 `--repo` 与帮助令牌这段是真的共享——
// 把四条合成一段会让每条命令的选项和自己的行为对不上号，而帮助文本一旦
// 与实现分叉就没人再核。命令名认不出来时退回根帮助：打印根帮助好过
// 静默零输出。
func (a *App) lifecycleHelp(command string) {
	switch command {
	case "update":
		fmt.Fprint(a.Stdout, `specrune update — 把模板更新到当前版本（三向合并）

用法:
  specrune update [--dry-run] [-f|--force] [-s|--skip-all] [-n|--create-new]
                  [--allow-downgrade] [-y|--yes]

选项:
  --dry-run              只列出将要发生的改动，不写任何盘（备份与版本戳也不写）
  -f, --force            全部覆盖，包括被你改过的文件
  -s, --skip-all         全部跳过
  -n, --create-new       全部另存为 <原名>.new
  --allow-downgrade      允许降级（工具版本低于项目版本时默认拒绝）
  -y, --yes              明确同意，跳过「继续？」确认（非交互 shell 里必给）

所有写盘路径都遵守「先备份再写」：备份落在 .specrune/.backup-<时间戳>/。
待处理的路径迁移会一并纳入计划并执行；被改动过的迁移项逐个询问。
`)
	case "uninstall":
		fmt.Fprint(a.Stdout, `specrune uninstall — 移除本工具写入的全部文件与 .specrune/

用法:
  specrune uninstall [-y|--yes] [--dry-run]

选项:
  --dry-run              只打印删除计划，不删任何东西
  -y, --yes              明确同意，跳过确认

整个 .specrune/ 都会删除，包括规范、任务 PRD、会话记录及自行放入的文件，不自动备份。
--dry-run 会列出删除计划及未提交文件；需要保留的数据请先移出，或提交/stash 后按需恢复。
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

const (
	envAllowHomedir        = "SPECRUNE_ALLOW_HOMEDIR"
	envAllowDirtyUninstall = "SPECRUNE_ALLOW_DIRTY_UNINSTALL"
)

func homedirBypassEnabled() bool {
	return strings.TrimSpace(os.Getenv(envAllowHomedir)) == "1"
}

func dirtyUninstallBypassEnabled() bool {
	return strings.TrimSpace(os.Getenv(envAllowDirtyUninstall)) == "1"
}

func homedirGuardMessage(command string) string {
	return fmt.Sprintf("拒绝在家目录里执行 `specrune %s`。\n\n"+
		"本工具管理 .pi/ 这类平台配置目录，而它们在你的家目录里同时存放着\n"+
		"那个平台自己的运行时数据（聊天记录、会话 JSONL、缓存）。在这里执行\n"+
		"可能删掉那些数据。\n\n"+
		"请在项目目录里运行。确实要在 $HOME 下运行请设置 SPECRUNE_ALLOW_HOMEDIR=1。",
		command)
}

func (a *App) cmdUpdate(args []string) error {
	flags := parseArgs(args, "dry-run", "force", "skip-all", "create-new", "allow-downgrade", "yes", "help", "h")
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

	root := a.repoRoot(flags)
	workflowDir := specrune.WorkflowDir(root)
	if info, err := os.Stat(workflowDir); err != nil || !info.IsDir() {
		return fmt.Errorf("当前目录不是一个 SpecRune 项目：%s 不存在。\n  先运行 specrune init。", workflowDir)
	}
	// 两处同时受管是重复注入的风险，但搬哪一边是用户的选择；update 只提示。
	if projectManaged, globalManaged := specrune.ManagedSkillsScopes(root); projectManaged && globalManaged {
		a.uiErr().Warn("! 检测到项目与全局两处都有受管技能；update 不会自动搬移。" +
			"用 `specrune skills migrate --scope global` 或 `--scope project` 统一切换。")
	}

	projectVersion := specrune.ReadInstalledVersion(root)
	cliVersion := a.Version
	// 占位符版本（无 ldflags 的 go build、无 tag 环境的 task build）不可信：
	// 不能参与降级判定，也不能写进版本戳，见 IsPlaceholderVersion。
	devBuild := specrune.IsPlaceholderVersion(cliVersion)
	cmp := specrune.CompareVersions(cliVersion, projectVersion)

	fmt.Fprintln(a.Stdout, "\nSpecRune Update")
	fmt.Fprintln(a.Stdout, "════════════════")
	fmt.Fprintf(a.Stdout, "项目版本: %s\n", projectVersion)
	fmt.Fprintf(a.Stdout, "工具版本: %s\n\n", cliVersion)

	if projectVersion == "unknown" {
		a.ui().Warn("! 项目版本未知（缺少 .specrune/.version）：跳过版本区间迁移，但仍检查历史迁移源。")
		fmt.Fprintln(a.Stdout)
	}

	if devBuild {
		fmt.Fprintf(a.Stdout, "工具版本是开发构建（未注入 git tag 版本），跳过降级判定；版本戳保持 %s 不变。\n\n", projectVersion)
	} else if cmp < 0 {
		fmt.Fprintf(a.Stdout, "无法更新：工具版本（%s）低于项目版本（%s），这会降级你的项目。\n\n", cliVersion, projectVersion)
		if !allowDowngrade {
			return fmt.Errorf("  解决方式：升级本工具，或加 --allow-downgrade 明确降级。")
		}
		fmt.Fprintln(a.Stdout, "已设置 --allow-downgrade，继续降级。")
	}

	// 三态读清单：损坏必须与「空」分开（req:core/storage-guidelines#manifest-read-states）。
	// 损坏时既不产生「被你删除」，也不剪枝——剪枝要按模板表认领，而模板表本身
	// 就依赖清单判定装配状态，拿一份读不懂的清单当地基只会把错误放大。
	hashes, manifestState := specrune.LoadManifest(root)
	// 技能清单是三向合并基线与删除授权的一部分；存在但读不懂时不能降级成
	// 「没有技能」——那会让下面的剪枝把技能条目当孤儿写掉。与 .template-hashes
	// 的 Corrupt 处理不同，这里没有安全的降级路径，直接失败并给出修复入口。
	if _, _, skErr := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(root)); skErr != nil {
		return fmt.Errorf("项目技能清单损坏，无法判断技能所有权：%v\n  修复或删除 %s 后重试；可先运行 `specrune doctor` 查看详情。",
			skErr, specrune.ProjectSkillsManifestPath(root))
	}
	hashes = specrune.MergeProjectSkillHashes(root, hashes)
	manifestTrusted := manifestState == specrune.ManifestOK
	isFirstHashTracking := len(hashes) == 0
	if !manifestTrusted && manifestState == specrune.ManifestCorrupt {
		fmt.Fprintln(a.Stdout, "清单不可用：.specrune/.template-hashes.json 存在但已损坏（非法 JSON 或非 v2 schema）。")
		fmt.Fprintln(a.Stdout, "  本次按「没有基线」处理：缺失的受管文件会被补齐，内容对不上的会进冲突队列，")
		fmt.Fprintln(a.Stdout, "  但不会有任何文件被判成「被你删除」。清单将在本次更新后按磁盘实际内容重建。")
		fmt.Fprintln(a.Stdout)
	}

	prune := specrune.PruneResult{Hashes: hashes}
	if manifestTrusted {
		var perr error
		prune, perr = specrune.PruneOrphanManifestKeys(root, hashes, specrune.PruneOptions{Persist: new(!dryRun)})
		if perr != nil {
			return perr
		}
	}
	if len(prune.Pruned) > 0 {
		hashes = prune.Hashes
		// dry-run 下剪枝只在内存里发生（Persist=false），措辞须区分「已写盘」与
		// 「将要写盘」——说成「已剪掉」会让用户以为 dry-run 改了清单。
		header := fmt.Sprintf("  已从 .template-hashes.json 剪掉 %d 条不可追溯条目：", len(prune.Pruned))
		if dryRun {
			header = fmt.Sprintf("  将从 .template-hashes.json 剪掉 %d 条不可追溯条目（dry-run 不写盘）：", len(prune.Pruned))
		}
		// update 侧不调 pruneNotes：本次更新既不写出也不删除这些路径，所以
		// 「不写出、不删除」两侧都成立。措辞只能说「当前版本不再认领」，不能说
		// 「本工具从没写过」——判据答不了后者。
		a.printPrunedManifestKeys(prune.Pruned, header,
			"（清单不再认领这些路径，本次更新不写出、不删除它们。",
			"  「不可追溯」= 不在当前版本分发的资产表里，也不在任何尚未执行的迁移的源之下，",
			"  即本工具现在不认领它们——可能是你自己的文件，也可能是本工具早已停分发的东西。）")
	}

	// 复制形态技能副本的刷新证据（req:skills-commands#skills-command-contract）：
	// 旧共享根内容只在此刻、写模板之前读得到。拍不到不阻断 update——退化成
	// 「没有基线就保留并提示 skills install --force」。
	skillSnapshot, snapErr := specrune.SnapshotProjectSkillExtras(root)
	if snapErr != nil {
		a.uiErr().Warn("! 读取技能共享根快照失败，本次无法引导没有基线的技能副本：%v", snapErr)
	}
	templates := specrune.UpdateTemplateSet(root)
	skipPaths := specrune.LoadUpdateSkipPaths(root)
	templates = specrune.ApplyUpdateSkip(templates, skipPaths)

	// safe-file-delete 与下面的路径迁移分开分类：它的安全性由哈希白名单保证。
	currentPaths := map[string]bool{}
	for p := range templates {
		currentPaths[p] = true
	}
	safeDeletes := specrune.ClassifySafeFileDeletes(specrune.AllMigrations(), root, skipPaths, currentPaths, false)
	hasSafeDeletes := false
	for _, c := range safeDeletes {
		if c.Action == "delete" {
			hasSafeDeletes = true
		}
	}
	a.printSafeFileDeleteSummary(safeDeletes)

	// 迁移：分类与展示总是做，并默认纳入本次更新——「有未执行的迁移」
	// 本身是用户该知道的信息；重命名/删除不可逆，执行仍走总确认与逐项选择。
	// 历史迁移源检查不依赖版本区间：unknown 版本拿不到区间，但磁盘上的旧路径
	// 仍然可见，必须继续清理或报告（req:prd R7）。
	var classified *specrune.ClassifiedMigrations
	pending := specrune.MigrationsForVersion(projectVersion, cliVersion)
	pending = append(pending, specrune.CollectOrphanedMigrations(root, pending)...)
	if len(pending) > 0 {
		fmt.Fprintln(a.Stdout, "\n分析迁移...")
		classified = specrune.ClassifyMigrations(pending, root, hashes, templates)
		a.printMigrationSummary(classified)
	}

	changes, cerr := specrune.AnalyzeChanges(root, hashes, templates, skipPaths)
	if !manifestTrusted {
		changes, cerr = specrune.AnalyzeChangesUnverified(root, hashes, templates, skipPaths)
	}
	if cerr != nil {
		return cerr
	}
	repairs := specrune.CollectUnchangedFileHashRepairs(changes, hashes)
	a.printChangeSummary(changes, root)

	// workflow.md 可能整页由用户改动过（冲突时会被跳过），模板升级之外还欠一笔
	// 纯追加的块迁移。先只读规划，把缺失块计入「本次有事可做」；确认与备份之后
	// 才真正写盘。
	syncPlan, syncErr := specrune.PlanWorkflowSync(root)
	if syncErr != nil && !os.IsNotExist(syncErr) {
		return syncErr
	}
	syncWanted := syncErr == nil && syncPlan.HasMissing()
	// 追加块虽然只做加法，但它改的正是用户改过的 workflow.md，不能绕过
	// 「不改动现有文件」的开关：--skip-all / --create-new 与 update.skip 同义。
	// --force 或模板自动更新会用完整模板整份覆盖 workflow.md，块已经齐了。
	syncBlockedBy := ""
	_, workflowManaged := templates[workflowHashKey]
	switch {
	case !workflowManaged:
		syncBlockedBy = "update.skip"
	case workflowFileWillBeOverwritten(changes.AutoUpdate):
		syncWanted = false
	case force:
		syncWanted = false
	case skipAll:
		syncBlockedBy = "--skip-all"
	case createNew:
		syncBlockedBy = "--create-new"
	}
	if syncWanted {
		if syncBlockedBy != "" {
			fmt.Fprintf(a.Stdout, "\nworkflow.md 缺少 %d 个状态块；%s 不改动现有文件，本次不追加（需要时单独运行 specrune workflow sync）：%s\n",
				len(syncPlan.Missing), syncBlockedBy, strings.Join(syncPlan.Missing, ", "))
		} else {
			fmt.Fprintf(a.Stdout, "\nworkflow.md 缺少 %d 个状态块（将追加）：%s\n",
				len(syncPlan.Missing), strings.Join(syncPlan.Missing, ", "))
		}
	}
	hasWorkflowSync := syncWanted && syncBlockedBy == ""

	if isFirstHashTracking && len(changes.Conflict) > 0 {
		fmt.Fprintln(a.Stdout, "首次启用哈希追踪。上面列出的改动未必都是用户改动；本次之后追踪才会准确。")
	}

	// 撤除已废弃的 journal 归并规则，必须在「无事可做」的提前返回之前跑，
	// 否则老仓库不会在 update 时清掉那条指向已消失文件的规则。
	if !dryRun {
		if _, gerr := specrune.RemoveJournalMergeRule(root); gerr != nil {
			return gerr
		}
	}

	// 只有「确实有可执行的迁移项」时，本次更新才算有事可做——否则一个空的
	// 分类也会走到确认并建一份备份，而用户什么也没得到。DropSource 也是可执行
	// 内容：目标已存在时清理旧副本是本次更新真实要做的动作。
	hasPendingMigrations := classified != nil &&
		(len(classified.Auto) > 0 || len(classified.Confirm) > 0 || len(classified.DropSource) > 0)

	if len(changes.New) == 0 && len(changes.AutoUpdate) == 0 && len(changes.Conflict) == 0 && !hasPendingMigrations && !hasSafeDeletes && !hasWorkflowSync {
		// 冲突迁移不计入 hasPendingMigrations（没有可执行内容），但它也不是「没事」：
		// 新旧路径都在，update 不会替用户决定，必须在这里明确说一句，否则出口文案
		// 会被读成「全部处理完毕」。
		if classified != nil && len(classified.Conflict) > 0 {
			fmt.Fprintln(a.Stdout, "仍有迁移冲突需手工处理：新旧路径都在，请手工合并或删掉其中一个，然后重跑 update。")
		}
		// 「已经最新」的出口也要修清单：所有文件都落在 unchanged 桶里的那次运行，
		// 正是唯一会让错条目再次被跳过的运行。
		if !dryRun {
			if len(repairs) > 0 {
				if err := specrune.UpdateHashes(root, repairs); err != nil {
					return err
				}
			}
			// 技能清单与 .template-hashes.json 必须同步刷新，否则下一轮会把
			// 刚写出的技能内容误判成用户改动（见 SyncProjectSkillManifestHashes）。
			if err := specrune.SyncProjectSkillManifestHashes(root, repairs); err != nil {
				return err
			}
		}
		// 「已经最新」也要对齐副本：上一轮在共享根写完之后中断的刷新靠这里续跑。
		if _, err := a.refreshSkillCopies(root, skillSnapshot, nil, addedSkillNames(changes), dryRun); err != nil {
			return err
		}
		if cmp == 0 {
			fmt.Fprintln(a.Stdout, "已经是最新的。")
			return nil
		}
		if !dryRun && !devBuild {
			if err := specrune.WriteInstalledVersion(root, cliVersion); err != nil {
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
		// dry-run 不写共享根，副本刷新的计划得按「写出后的共享根」判定：
		// 否则共享根和副本一起落后时会被读成无事可做。
		if _, err := a.refreshSkillCopies(root, skillSnapshot, pendingSkillWrites(changes, force), addedSkillNames(changes), true); err != nil {
			return err
		}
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

	backupDir, berr := specrune.CreateBackup(root)
	if berr != nil {
		return berr
	}
	if backupDir != "" {
		rel, _ := filepath.Rel(root, backupDir)
		fmt.Fprintln(a.Stdout)
		a.ui().OK(filepath.ToSlash(rel)+"/", "备份已建立")
	}

	// 旧清单没有逐文件基线，「副本没被改过」的证据只在共享根被覆盖之前读得到
	// （skillSnapshot）。先把它固化进清单：刷新写到一半中断，重跑才拿得到证据。
	// 固化不了只告警，退回本次进程里的一次性证据
	// （req:skills-commands#skills-copy-refresh）。
	if bootWarns, berr := specrune.BootstrapProjectSkillExtraBaselines(root, skillSnapshot); berr != nil {
		a.uiErr().Warn("! 技能副本基线没有固化，没有基线的副本本次只能凭覆盖前的共享根内容刷新: %v", berr)
	} else {
		for _, w := range bootWarns {
			a.uiErr().Warn("! %s", w)
		}
	}

	if classified != nil {
		// 迁移放在备份之后、模板写入之前：模板写入会把新路径建出来，
		// 那时重命名迁移的「目标已存在」分支就会误判成冲突。
		result, merr := specrune.ExecuteMigrations(classified, root, templates, func(item specrune.MigrationItem) specrune.MigrationAction {
			if force {
				return specrune.MigrationActionProceed
			}
			if skipAll {
				return specrune.MigrationActionSkip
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
			return specrune.MigrationActionBackupRename
		})
		if merr != nil {
			return merr
		}
		a.printMigrationResult(result)
	}

	safeDeleted := 0
	if hasSafeDeletes {
		safeDeleted = specrune.ExecuteSafeFileDeletes(safeDeletes, root)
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

	workflowSyncSuppressed := false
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
				// 显式跳过才抑制 sync；action=="" 是非交互拿不到选择，
				// 不能因此把「只做加法」的补块也一起停掉。
				if action == "skip" && file.RelativePath == workflowHashKey {
					workflowSyncSuppressed = true
				}
				fmt.Fprintf(a.Stdout, "  ○ 跳过: %s\n", file.RelativePath)
				skipped++
				continue
			}
			if action == "create-new" {
				if file.RelativePath == workflowHashKey {
					workflowSyncSuppressed = true
				}
				if err := specrune.WriteFileAtomic(file.AbsPath+".new", []byte(file.NewContent), 0o644); err != nil {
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
		// action=="" 只出现在非交互环境（chooseOption 拿不到输入）：按最安全的跳过
		// 处理，但得让用户知道有东西没动。
		if nonInteractiveSkipped {
			a.uiErr().Warn("! 有冲突文件被跳过（非交互环境拿不到选择）。" +
				"用 --force / --skip-all / --create-new 显式处理，或在交互终端重跑。")
		}
	}
	if hasWorkflowSync && !workflowSyncSuppressed {
		applied, err := applyWorkflowSync(root)
		if err != nil {
			return err
		}
		if applied.HasMissing() {
			fmt.Fprintf(a.Stdout, "\n已向 .specrune/workflow.md 追加 %d 个状态块：%s\n",
				len(applied.Missing), strings.Join(applied.Missing, ", "))
		}
	}
	// 版本戳只能记录真实发布版本（唯一来源是 git tag）。开发构建同步完模板后
	// 保留原戳，等真正的发布版跑 update 时再推进。
	if !devBuild {
		if err := specrune.WriteInstalledVersion(root, cliVersion); err != nil {
			return err
		}
	}
	if len(filesToHash) > 0 {
		if err := specrune.UpdateHashes(root, filesToHash); err != nil {
			return err
		}
	}
	// 技能由独立清单管理；update 写出技能文件后必须同步刷新它的哈希。
	if err := specrune.SyncProjectSkillManifestHashes(root, filesToHash); err != nil {
		return err
	}
	skillRefresh, err := a.refreshSkillCopies(root, skillSnapshot, nil, addedSkillNames(changes), false)
	if err != nil {
		return err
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
	if skillRefresh != nil {
		summarize("刷新副本文件", len(skillRefresh.Refreshed))
	}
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

// refreshSkillCopies 在 update 写完共享根之后，把项目 scope 复制形态的额外
// 落点逐文件对齐到共享根（req:skills-commands#skills-copy-refresh）。snapshot 是
// 写共享根之前取到的旧内容，只给没有逐文件基线的旧清单当一次性证据；pending
// 只在 dry-run 下传入——那是本次还将写出的共享根内容，计划按它判定；added 是
// 本次在共享根新建的技能名，额外落点里只有它们才新建目录。没有项目技能清单时
// 返回 nil。
func (a *App) refreshSkillCopies(root string, snapshot, pending specrune.SkillSharedSnapshot, added map[string]bool, dryRun bool) (*specrune.SkillsResult, error) {
	res, err := specrune.RefreshProjectSkillExtras(root, snapshot, pending, added, dryRun)
	if err != nil || res == nil || (len(res.Created) == 0 && len(res.Refreshed) == 0 && len(res.Kept) == 0 && len(res.Warnings) == 0) {
		return res, err
	}
	if len(res.Created) > 0 {
		// 形态此时未必可知（dry-run 下还没建），不说「复制形态」。
		verb := "已新建技能目录"
		if dryRun {
			verb = "将新建技能目录"
		}
		fmt.Fprintf(a.Stdout, "\n%s %d 个：\n", verb, len(res.Created))
		for _, abs := range res.Created {
			fmt.Fprintf(a.Stdout, "  + %s\n", pathRelativeTo(root, abs))
		}
	}
	if len(res.Refreshed) > 0 {
		verb := "已刷新复制形态的技能副本"
		if dryRun {
			verb = "将刷新复制形态的技能副本"
		}
		fmt.Fprintf(a.Stdout, "\n%s %d 个文件：\n", verb, len(res.Refreshed))
		for _, abs := range res.Refreshed {
			fmt.Fprintf(a.Stdout, "  ↑ %s\n", pathRelativeTo(root, abs))
		}
	}
	for _, w := range res.Warnings {
		a.uiErr().Warn("! %s", w)
	}
	return res, nil
}

// pendingSkillWrites 收集本次 update 将写出的共享根技能文件（键相对共享根）。
// 冲突文件只有 --force 才会被覆盖，其余开关下不动共享根。
func pendingSkillWrites(changes *specrune.ChangeAnalysis, force bool) specrune.SkillSharedSnapshot {
	prefix := specrune.SharedSkillDir + "/"
	var out specrune.SkillSharedSnapshot
	add := func(files []specrune.FileChange) {
		for _, f := range files {
			if rel, ok := strings.CutPrefix(f.RelativePath, prefix); ok {
				if out == nil {
					out = specrune.SkillSharedSnapshot{}
				}
				out[rel] = f.NewContent
			}
		}
	}
	add(changes.New)
	add(changes.AutoUpdate)
	if force {
		add(changes.Conflict)
	}
	return out
}

// addedSkillNames 返回本次在共享根新建 SKILL.md 的技能名：额外落点里缺失的技能
// 目录只有属于这里才新建，其余按用户删除处理。
func addedSkillNames(changes *specrune.ChangeAnalysis) map[string]bool {
	marker := specrune.SharedSkillDir + "/"
	var out map[string]bool
	for _, f := range changes.New {
		rel, ok := strings.CutPrefix(f.RelativePath, marker)
		if !ok {
			continue
		}
		if name, rest, ok := strings.Cut(rel, "/"); ok && rest == "SKILL.md" {
			if out == nil {
				out = map[string]bool{}
			}
			out[name] = true
		}
	}
	return out
}

// pathRelativeTo 能相对 root 就相对显示，否则原样返回。
func pathRelativeTo(root, abs string) string {
	if rel, err := filepath.Rel(root, abs); err == nil {
		return filepath.ToSlash(rel)
	}
	return abs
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

func writeTemplateFile(file specrune.FileChange) error {
	perm := os.FileMode(0o644)
	if strings.HasSuffix(file.RelativePath, ".sh") || strings.HasSuffix(file.RelativePath, ".py") {
		perm = 0o755
	}
	return specrune.WriteFileAtomic(file.AbsPath, []byte(file.NewContent), perm)
}

func workflowFileWillBeOverwritten(files []specrune.FileChange) bool {
	for _, file := range files {
		if file.RelativePath == workflowHashKey {
			return true
		}
	}
	return false
}

func (a *App) printSafeFileDeleteSummary(classified []specrune.SafeFileDelete) {
	var toDelete, modified, updateSkip []specrune.SafeFileDelete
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

// 必须逐条而非只报计数：剪枝是**写盘**动作（撤销 uninstall 对这些路径的 unlink
// 授权），不可见的写盘动作比不写更糟。标记 `·` 与差集块一致——两个来源在用户
// 眼里都是「清单认领过、而本工具现在不认领」，两种符号只会让人以为那是两种故障。
//
// 三个调用点（update / uninstall / ablate）必须都走这里：只在一处逐条报告，等于
// 让同一个隐形在另外两处复活。
func (a *App) printPrunedManifestKeys(pruned []string, header string, notes ...string) {
	fmt.Fprintf(a.Stdout, "%s\n", header)
	for _, p := range pruned {
		fmt.Fprintf(a.Stdout, "    · %s\n", p)
	}
	for _, n := range notes {
		fmt.Fprintf(a.Stdout, "    %s\n", n)
	}
}

// pruneNotes 组出剪枝的注记：把「`.specrune/` 之内」与「之外」两组各自的后果
// 分开说，且每组只在非空时出现。
//
// 必须分开说：剪掉 `.specrune/` 下的键撤掉的只是「这是本工具生成的」这句声明——
// 文件照样会走（uninstall 整树删除、ablate 搬进恢复事务）；而 `.specrune/` 之外那
// 几条的磁盘副本确实原地保留。两句话方向相反，混成一句必然对其中一组是假的。
//
// workflowConsequence 是本次命令对整个 `.specrune/` 的处置措辞：update 不碰、
// uninstall 删、ablate 搬，三个命令的处置不同。update 侧的注记对两组都成立，
// 所以它不调本函数。
//
// 措辞硬约束：**只说「当前版本不再认领」，不说「本工具从没生成过」**——判据答不了
// 后者（更早版本写过、后来停分发的文件同样落进这个差集）。
func pruneNotes(pruned []string, workflowConsequence string) []string {
	underWorkflow, outside := 0, 0
	for _, p := range pruned {
		if isWorkflowPath(p) {
			underWorkflow++
		} else {
			outside++
		}
	}

	notes := []string{"（清单不再认领这些路径——本工具现在不写入，也不生成它们。"}
	if outside > 0 {
		notes = append(notes, fmt.Sprintf("  %s/ 之外的 %d 条：磁盘上的副本原地保留，剪掉的只是清单里那条删除授权。",
			specrune.DirWorkflow, outside))
	}
	if underWorkflow > 0 {
		notes = append(notes,
			fmt.Sprintf("  ⚠ %s/ 里的 %d 条不是本工具当前分发的资产（可能是你自己的文件，", specrune.DirWorkflow, underWorkflow),
			"    也可能是本工具早已停分发的东西），剪掉的只是「这是本工具生成的」这句声明。"+workflowConsequence)
	}
	// 右括号挂在最后一句上：注记按行打印，uninstall / ablate 拿到的是本函数的返回值，
	// 没人替它补上结尾——留一个悬空的全角括号在用户面前。
	notes[len(notes)-1] += "）"
	return notes
}

func (a *App) printChangeSummary(changes *specrune.ChangeAnalysis, root string) {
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
	// 「清单里有一条」≠「本工具写过它」：`InitializeHashes` 对 `.specrune/` 是无差别
	// 递归扫描，被登记成「受管」不等于本工具写过。所以「本工具曾写入 / 曾分发」对
	// 这类条目是假的；「被你删除」同样错，用户会去找一个自己没做过的操作。
	//
	// `·` 与 printPrunedManifestKeys 同标记。两个来源不重叠：`cmdUpdate` 先剪枝再把
	// 剪完的清单交给 `AnalyzeChanges`，所以这个块在 update 链路上**恒为空**。留着它
	// 是当**两个判据漂移的告警器**——一旦非空，就说明剪枝与差集对同一个键给出了矛盾
	// 结论。`TestRepoManifestHasNoUndistributedEntries` 拿真实清单守住这个函数本身。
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

	workflowDir := specrune.WorkflowDir(root)
	if info, err := os.Stat(workflowDir); err != nil || !info.IsDir() {
		fmt.Fprintln(a.Stdout, "本项目没有安装 SpecRune（未找到 .specrune/ 目录）。")
		return nil
	}

	hashes := specrune.LoadHashes(root)
	if len(hashes) == 0 {
		return fmt.Errorf("找到了 .specrune/ 但没有清单文件，无法判断哪些平台文件是本工具写入的。\n" +
			"  若确认不再需要，可手工删除 .specrune/。")
	}

	// 项目技能由独立清单管理（`.specrune/.state/skills.json`）。先读它再剪枝：
	// 清单损坏时必须在任何写盘（剪枝的 Persist）之前失败，否则技能条目会先被
	// 当成孤儿剪掉，用户失去后续 --force 清理的授权。
	skillRemoval, serr := specrune.BuildProjectSkillsRemoval(root)
	if serr != nil {
		return serr
	}

	// 清单自愈必须在建计划之前跑：被污染的条目一旦进了删除列表，
	// 用户的平台运行时数据就会被 unlink。
	prune, perr := specrune.PruneOrphanManifestKeys(root, hashes, specrune.PruneOptions{Persist: new(!dryRun)})
	if perr != nil {
		return perr
	}
	if len(prune.Pruned) > 0 {
		// 注记里「原地保留」只对 `.specrune/` 之外那几条成立，里面那几条照样会被整树
		// 删掉——pruneNotes 按两组分开说，这里的处置句只补 uninstall 那一半。
		header := fmt.Sprintf("  已剪掉 %d 条不可追溯清单条目：", len(prune.Pruned))
		if dryRun {
			header = fmt.Sprintf("  将剪掉 %d 条不可追溯清单条目（dry-run 不写盘）：", len(prune.Pruned))
		}
		a.printPrunedManifestKeys(prune.Pruned, header,
			pruneNotes(prune.Pruned,
				"但它们仍会随整个 "+specrune.DirWorkflow+"/ 被整树删除——想保留请先移走。")...)
	}
	hashes = prune.Hashes

	// 只收项目内、清单内且哈希匹配的路径；全局清单与本函数无关。
	for _, w := range skillRemoval.Warnings {
		a.uiErr().Warn("! %s", w)
	}
	maps.Copy(hashes, skillRemoval.Files)

	plan, berr := specrune.BuildManagedRemovalPlan(root, hashes, specrune.BuildManagedRemovalPlanOptions{})
	if berr != nil {
		return berr
	}
	a.printUninstallPlan(root, plan)

	// `.specrune/` 里存着没有备份的用户数据（规范、任务 PRD、会话记录）。
	// uninstall 整棵树删掉且不备份，所以先列出来。
	uncommitted := collectUncommittedData(root)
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
	if len(uncommitted) > 0 && yes && !dirtyUninstallBypassEnabled() {
		return fmt.Errorf("拒绝在 .specrune/ 存在未提交用户数据时用 --yes 卸载"+
			"（spec/tasks/workspace/sessions 下共 %d 个文件）。\n"+
			"  先提交或 stash；或去掉 --yes 以交互式确认；或设置 SPECRUNE_ALLOW_DIRTY_UNINSTALL=1 覆盖。", len(uncommitted))
	}

	if !yes {
		if !a.confirmPrompt("继续？") {
			return a.requireInteractive("uninstall")
		}
	}

	summary := specrune.ExecuteManagedRemovalPlan(root, plan)
	specrune.CleanupEmptyProjectDirs(root, skillRemoval.Dirs)
	fmt.Fprintf(a.Stdout, "\n已卸载：删除 %d 个文件，移除 %d 个目录。\n",
		summary.DeletedFiles, summary.DeletedDirs)
	fmt.Fprintln(a.Stdout, "宿主插件（全局安装）不在 CLI 的卸载范围；需要时运行对应插件的 `uninstall`。")
	return nil
}

// 非 git 仓库或 git 不可用时返回空——那时我们无从判断，宁可少警告一次，
// 也不要给出一个看起来权威的空列表。
func collectUncommittedData(root string) []string {
	if !specrune.IsGitWorktree(root) {
		return nil
	}
	targets := []string{
		specrune.DirWorkflow + "/" + specrune.DirSpec,
		specrune.DirWorkflow + "/" + specrune.DirTasks,
		specrune.DirWorkflow + "/" + specrune.DirWorkspace,
		// 会话记录（req:sessions-memory#session-record-authoritative）是用户数据，
		// 与 spec/tasks/workspace 同等——漏掉它等于给「有未提交记忆」的仓库
		// 开了后门：uninstall 会无备份地删掉它。
		specrune.DirWorkflow + "/" + specrune.DirSessions,
	}
	// status 可能很慢（大仓库 / 网络文件系统），所以要放宽超时而不是沿用 2 秒。
	code, out, _, _ := specrune.RunGitFull(append([]string{"status", "--porcelain", "--"}, targets...), root, specrune.ProbeTimeout)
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

func (a *App) printUninstallPlan(root string, plan *specrune.ManagedRemovalPlan) {
	fmt.Fprintln(a.Stdout, "\nSpecRune 卸载计划")

	var present []specrune.PlannedDeletion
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
	fmt.Fprintf(a.Stdout, "  - %s/  （整个目录：本工具生成的受管文件在上面逐条列出，\n", specrune.DirWorkflow)
	fmt.Fprintf(a.Stdout, "       但目录里任何文件都会被删——包括你的规范、任务 PRD、journal、记忆，\n")
	fmt.Fprintf(a.Stdout, "       以及任何你自己放进去、本工具从没生成过的东西。）\n")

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

	projectRoot := specrune.CanonicalProjectRoot(root)
	stateRoot := specrune.GetAblationStateRoot()
	if err := specrune.AssertExternalStateRoot(projectRoot, stateRoot); err != nil {
		return err
	}
	paths, perr := specrune.GetTransactionPaths(projectRoot, stateRoot)
	if perr != nil {
		return perr
	}
	if info, err := specrune.LstatIfPresent(paths.TransactionDir); err != nil {
		return err
	} else if info != nil {
		return fmt.Errorf("该项目已经处于消融状态，或上一次消融被中断。先运行 `specrune restore`。")
	}

	workflowDir := filepath.Join(projectRoot, specrune.DirWorkflow)
	if info, err := specrune.LstatIfPresent(workflowDir); err != nil {
		return err
	} else if info == nil {
		fmt.Fprintln(a.Stdout, "本项目没有安装 SpecRune。")
		return nil
	}

	hashes := specrune.LoadHashes(projectRoot)
	if len(hashes) == 0 {
		return fmt.Errorf("清单缺失或不是 v2 schema。消融前请先运行当前的 `specrune update`。")
	}

	// 与 uninstall 同源：先读项目技能清单，损坏时在剪枝（即使只在内存里）之前失败。
	skillRemoval, serr := specrune.BuildProjectSkillsRemoval(projectRoot)
	if serr != nil {
		return serr
	}

	prune, prerr := specrune.PruneOrphanManifestKeys(projectRoot, hashes, specrune.PruneOptions{Persist: new(false)})
	if prerr != nil {
		return prerr
	}
	if len(prune.Pruned) > 0 {
		// ablate 的剪枝恒为 Persist=false，「在内存里」这句限定是用户判断「清单有没有
		// 被改」的唯一依据。处置句必须说「搬」而不是「删」——用户读这份计划是为了
		// 知道 restore 能不能把东西拿回来。「清单文件本身也不改」是 ablate 独有的事实，
		// 所以放在调用点而不是 pruneNotes 里。
		notes := append(
			pruneNotes(prune.Pruned,
				"但它们仍会随整棵 "+specrune.DirWorkflow+"/ 被搬进恢复事务，restore 能搬回来。"),
			"  清单文件本身也不改——剪枝只在内存里发生。")
		a.printPrunedManifestKeys(prune.Pruned,
			fmt.Sprintf("  已在内存里剪掉 %d 条不可追溯清单条目：", len(prune.Pruned)), notes...)
	}
	hashes = prune.Hashes

	// 项目技能清单里的路径并入消融计划，全局不参与。
	for _, w := range skillRemoval.Warnings {
		a.uiErr().Warn("! %s", w)
	}
	maps.Copy(hashes, skillRemoval.Files)

	plan, berr := specrune.BuildManagedRemovalPlan(projectRoot, hashes, specrune.BuildManagedRemovalPlanOptions{StrictPaths: true})
	if berr != nil {
		return fmt.Errorf("%v\n  把受管文件恢复成本工具生成的样子，或删掉它那条过期清单条目，然后重试。", berr)
	}

	prunable := collectPrunableDirectories(projectRoot, plan)
	prunable = append(prunable, collectPrunableSkillDirs(projectRoot, plan, skillRemoval.Dirs)...)
	prunable = uniqueSortedDepthDesc(prunable)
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

	tx, serr := specrune.StageAblationTransaction(specrune.StageAblationInput{
		ProjectRoot: projectRoot,
		Manifest:    hashes,
		Entries:     entries,
	}, specrune.StageAblationOptions{Version: a.Version})
	if serr != nil {
		return serr
	}

	failed := func(err error) error {
		// 自动回滚：一次失败的消融如果不回滚，用户得到的就是一个半删除的
		// 项目，而不是「什么都没发生」。
		if rerr := specrune.RollbackAblationTransaction(tx, false); rerr != nil {
			if tx.State.Status != specrune.AblationPreparing && tx.State.Status != specrune.AblationRestoring {
				_ = specrune.TransitionAblationState(tx, specrune.AblationStatusConflict)
			}
			return fmt.Errorf("消融失败且自动回滚未完成，恢复状态仍留在 %s。\n  原始错误：%v\n  回滚错误：%v",
				tx.Paths.TransactionDir, err, rerr)
		}
		return err
	}

	if err := applyAblationPlan(projectRoot, plan, prunable, tx); err != nil {
		return failed(err)
	}
	if err := specrune.VerifyAblatedState(tx); err != nil {
		return failed(err)
	}
	if err := specrune.TransitionAblationState(tx, specrune.AblationApplied); err != nil {
		return failed(err)
	}

	fmt.Fprintln(a.Stdout, "本项目已完整消融。")
	fmt.Fprintln(a.Stdout, "开始对照前请先新开一个 agent 会话。")
	fmt.Fprintln(a.Stdout, "git 里可能显示受管文件被删除；全局 CLI 与宿主会话记录未被移除。")
	return nil
}

func (a *App) printAblatePlan(plan *specrune.ManagedRemovalPlan, prunable []string, transactionDir string) {
	var deletions []specrune.PlannedDeletion
	for _, d := range plan.Deletions {
		if !d.Missing && !isWorkflowPath(d.PosixPath) {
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
	fmt.Fprintf(a.Stdout, "  - %s/\n", specrune.DirWorkflow)
	fmt.Fprintf(a.Stdout, "       （整棵目录都被搬进恢复事务：本工具生成的受管文件在上面逐条列出，\n")
	fmt.Fprintf(a.Stdout, "         但目录里任何文件都会一起走——包括你的规范、任务 PRD、journal、记忆，\n")
	fmt.Fprintf(a.Stdout, "         以及任何你自己放进去、本工具从没生成过的东西。它们会被搬走而不是删掉。）\n")
	if len(prunable) > 0 {
		fmt.Fprintf(a.Stdout, "\n将清理 %d 个变空的受管目录。\n", len(prunable))
	}
	fmt.Fprintf(a.Stdout, "\n恢复事务：%s\n", transactionDir)
	fmt.Fprintln(a.Stdout, "恢复副本包含 .specrune 里任务/规范/工作区的精确字节，可能含你写的敏感文本。该事务保留到还原校验通过为止。")
}

func isWorkflowPath(relativePath string) bool {
	return relativePath == specrune.DirWorkflow || strings.HasPrefix(relativePath, specrune.DirWorkflow+"/")
}

func collectPrunableDirectories(projectRoot string, plan *specrune.ManagedRemovalPlan) []string {
	deleted := map[string]bool{}
	for _, d := range plan.Deletions {
		if d.Missing || isWorkflowPath(d.PosixPath) {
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
		info, err := specrune.LstatIfPresent(dir)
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
			childInfo, lerr := specrune.LstatIfPresent(child)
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

// 排除 `.specrune` 自身：它是整体删除的目标，不是要清理的空目录候选。
func isManagedDirTerritory(relativeDir string) bool {
	for _, managed := range specrune.AllManagedDirs() {
		if managed == specrune.DirWorkflow {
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

// `.claude/skills` 这类目录不在受管目录领地里，collectPrunableDirectories 的
// 领地判断会直接跳过它们；这里只按「删除计划是否覆盖其全部子项」判断，绝不
// 越过项目根。
func collectPrunableSkillDirs(projectRoot string, plan *specrune.ManagedRemovalPlan, dirs []string) []string {
	deleted := map[string]bool{}
	for _, d := range plan.Deletions {
		if d.Missing {
			continue
		}
		abs, err := filepath.Abs(d.AbsPath)
		if err == nil {
			deleted[abs] = true
		}
	}

	sorted := append([]string(nil), dirs...)
	sortByDepthDesc(sorted)
	willEmpty := map[string]bool{}
	var out []string
	for _, rel := range sorted {
		rel = filepath.ToSlash(strings.TrimSpace(rel))
		if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
			continue
		}
		abs, err := filepath.Abs(filepath.Join(projectRoot, filepath.FromSlash(rel)))
		if err != nil || !strings.HasPrefix(abs, projectRoot+string(filepath.Separator)) {
			continue
		}
		entries, rerr := os.ReadDir(abs)
		if rerr != nil {
			continue
		}
		empty := true
		for _, e := range entries {
			child, cerr := filepath.Abs(filepath.Join(abs, e.Name()))
			if cerr != nil {
				empty = false
				break
			}
			if deleted[child] || willEmpty[child] {
				continue
			}
			empty = false
			break
		}
		if empty {
			willEmpty[abs] = true
			out = append(out, rel)
		}
	}
	sortByDepthDesc(out)
	return out
}

func uniqueSortedDepthDesc(paths []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = filepath.ToSlash(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sortByDepthDesc(out)
	return out
}

// buildAblationEntries 为每条计划项建立「前 / 期望后」指纹对。
func buildAblationEntries(projectRoot string, plan *specrune.ManagedRemovalPlan, prunable []string) ([]specrune.AblationEntry, error) {
	var entries []specrune.AblationEntry
	seen := map[string]bool{}
	add := func(relativePath string, pre, expected specrune.PathFingerprint) {
		if seen[relativePath] {
			return
		}
		seen[relativePath] = true
		entry := specrune.AblationEntry{RelativePath: relativePath, Pre: pre, ExpectedAblated: expected}
		if pre.Kind != specrune.PathAbsent {
			entry.BackupPath = "backup/" + relativePath
		}
		entries = append(entries, entry)
	}

	for _, d := range plan.Deletions {
		if isWorkflowPath(d.PosixPath) {
			continue
		}
		pre, err := specrune.FingerprintPath(d.AbsPath)
		if err != nil {
			return nil, err
		}
		if pre.Kind == specrune.PathDirectory {
			return nil, fmt.Errorf("清单条目是目录而不是受管叶子文件: %s", d.PosixPath)
		}
		add(d.PosixPath, pre, specrune.PathFingerprint{Kind: specrune.PathAbsent})
	}

	for _, dir := range prunable {
		abs := filepath.Join(projectRoot, filepath.FromSlash(dir))
		pre, err := specrune.FingerprintPath(abs)
		if err != nil {
			return nil, err
		}
		add(dir, pre, specrune.PathFingerprint{Kind: specrune.PathAbsent})
	}

	workflowAbs := filepath.Join(projectRoot, specrune.DirWorkflow)
	pre, err := specrune.FingerprintPath(workflowAbs)
	if err != nil {
		return nil, err
	}
	add(specrune.DirWorkflow, pre, specrune.PathFingerprint{Kind: specrune.PathAbsent})
	return entries, nil
}

func applyAblationPlan(projectRoot string, plan *specrune.ManagedRemovalPlan, prunable []string, tx *specrune.LoadedAblationTransaction) error {
	for _, d := range plan.Deletions {
		if d.Missing || isWorkflowPath(d.PosixPath) {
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

	workflowAbs := filepath.Join(projectRoot, specrune.DirWorkflow)
	info, err := specrune.LstatIfPresent(workflowAbs)
	if err != nil {
		return err
	}
	if info != nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(workflowAbs); err != nil {
				return err
			}
		} else if err := os.RemoveAll(workflowAbs); err != nil {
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

	tx, lerr := specrune.LoadAblationTransaction(root)
	if lerr != nil {
		return lerr
	}
	if tx == nil {
		fmt.Fprintln(a.Stdout, "本项目没有消融事务。")
		return nil
	}

	fmt.Fprintln(a.Stdout, "\nSpecRune 还原计划")
	fmt.Fprintf(a.Stdout, "将从 %s 还原 %d 个受管路径。\n", tx.Paths.TransactionDir, len(tx.State.Entries))
	fmt.Fprintf(a.Stdout, "事务建立于 %s，工具版本 %s。\n\n", tx.State.CreatedAt, tx.State.SpecruneVersion)

	if !dryRun && !yes {
		if !a.confirmPrompt("还原到消融前的精确状态？") {
			return a.requireInteractive("restore")
		}
	}

	if err := specrune.RestoreAblationTransaction(tx, specrune.RestoreAblationOptions{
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

func (a *App) printMigrationSummary(c *specrune.ClassifiedMigrations) {
	total := len(c.Auto) + len(c.Confirm) + len(c.DropSource) + len(c.Conflict) + len(c.Skip)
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
	if len(c.DropSource) > 0 {
		a.ui().OKf("  %s 将清理旧副本（目标已存在）：", a.ui().OkMark())
		for _, item := range c.DropSource {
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

func (a *App) printMigrationItem(indent string, item specrune.MigrationItem) {
	switch item.Type {
	case specrune.MigrationRename:
		fmt.Fprintf(a.Stdout, "%s%s → %s\n", indent, item.From, item.To)
	case specrune.MigrationRenameDir:
		fmt.Fprintf(a.Stdout, "%s[目录] %s/ → %s/\n", indent, item.From, item.To)
	default:
		fmt.Fprintf(a.Stdout, "%s✕ %s\n", indent, item.From)
	}
}

func (a *App) printMigrationResult(r specrune.MigrationResult) {
	var parts []string
	if r.Renamed > 0 {
		parts = append(parts, fmt.Sprintf("重命名 %d", r.Renamed))
	}
	if r.Deleted > 0 {
		parts = append(parts, fmt.Sprintf("删除 %d", r.Deleted))
	}
	if r.Dropped > 0 {
		parts = append(parts, fmt.Sprintf("清理旧副本 %d", r.Dropped))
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
