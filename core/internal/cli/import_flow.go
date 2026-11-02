package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/specrune"
)

// import：把存量上游项目接管进 SpecRune（req:engineering#import-unified-migration）。
//
// 语义 = 接管前全量备份 → 幂等补缺 → 报告；--restore 从 .backup-* 文件级回拷。
// 不做任何规范化：title 补齐 / workflow 刷新 / scripts 删除都归 specrune update。
// 补缺面：五个脚手架目录、.gitignore 行级合并、.gitattributes 归并规则、缺失的 .developer。

// importKnownPlatforms 是检测报告的平台目录名单（相对项目根）。
//
// 前四项是 SpecRune 装配面（pi/opencode/claude-code + .agents 共享根）；其余来自
// specrune.KnownUnmanagedPlatformDirs（与全量备份共用名单）——import 对非受管平台
// 零触碰。名单是展示口径不是能力声明：探测面（platform.go DetectPlatform）与此处
// 独立演化。
var importKnownPlatforms = func() []struct{ dir, note string } {
	list := []struct{ dir, note string }{
		{".pi", "SpecRune 装配面"},
		{".opencode", "SpecRune 装配面"},
		{".claude", "SpecRune 装配面"},
		{".agents", "共享技能根（SpecRune 装配面）"},
	}
	for _, d := range specrune.KnownUnmanagedPlatformDirs {
		list = append(list, struct{ dir, note string }{d, "上游装配，保留未动"})
	}
	return list
}()

// importLog 把操作流水 tee 到 stdout 与 .specrune/.state/ 下的日志文件（同源同内容
// ——「可复制排查」的单一权威源；.state/ 在 gitignore 内，删掉只丢历史不丢状态）。
//
// pending 只在「文件尚未就绪」时非 nil：旧根迁移要先把旧根搬成 `.specrune`
// 才能建日志，之前的流水先缓存在内存，attach 时一次性落盘。
type importLog struct {
	out     io.Writer
	file    *os.File
	pending []string
}

func (l *importLog) log(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	fmt.Fprintln(l.out, s)
	if l.file != nil {
		fmt.Fprintln(l.file, s)
	} else if l.pending != nil {
		l.pending = append(l.pending, s)
	}
}

// attach 绑定日志文件并把之前缓存的流水补写进去。
func (l *importLog) attach(f *os.File) {
	l.file = f
	for _, s := range l.pending {
		fmt.Fprintln(f, s)
	}
	l.pending = nil
}

// openImportLogFile 在 `.specrune/.state/` 下创建操作日志文件
// （import-<ts>.log / restore-<ts>.log，ts 与备份目录同格式，便于排序互查）。
func openImportLogFile(root, prefix string) (*os.File, error) {
	ts := time.Now().UTC().Format("2006-01-02T15-04-05")
	dir := filepath.Join(root, specrune.DirWorkflow, specrune.DirState)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.Create(filepath.Join(dir, prefix+"-"+ts+".log"))
}

// newImportLog 落地一个操作日志文件并立即绑定。
func newImportLog(a *App, root, prefix string) (*importLog, error) {
	f, err := openImportLogFile(root, prefix)
	if err != nil {
		return nil, err
	}
	return &importLog{out: a.Stdout, file: f}, nil
}

// resolveImportRoot 解析 import 目标根：positional 路径优先（自然的
// `specrune import <path>` 用法），其次沿用 repoRoot 的 --repo/env/
// 向上找链。不做事后校验——「不是上游项目」的诊断由调用方给出。
func (a *App) resolveImportRoot(flags *argSet) string {
	if len(flags.positional) > 0 && strings.TrimSpace(flags.positional[0]) != "" {
		if abs, err := filepath.Abs(flags.positional[0]); err == nil {
			return abs
		}
		return flags.positional[0]
	}
	return a.repoRoot(flags)
}

// cmdImport 是统一迁移入口的分发器（req:engineering#import-unified-migration）：旧根
// 走结构化搬迁，已是 `.specrune` 的走幂等补缺，两者皆无则拒绝。
func (a *App) cmdImport(args []string) error {
	flags := parseArgs(args, "restore", "dry-run", "yes", "y", "help", "h")
	if flags.boolFlag("help", "h") || flags.arg(0) == "help" {
		a.importHelp()
		return nil
	}
	if flags.boolFlag("restore") {
		return a.cmdImportRestore(flags)
	}
	yes := flags.boolFlag("yes", "y")
	dryRun := flags.boolFlag("dry-run")

	root := a.resolveImportRoot(flags)
	if specrune.HasLegacyWorkflow(root) {
		return a.cmdImportLegacy(root, flags, yes, dryRun)
	}
	if !specrune.HasWorkflow(root) {
		return fmt.Errorf("未发现 %s 或 %s：%.80s 不是上游项目。\n  新项目请用 specrune init 初始化。",
			specrune.LegacyDirWorkflow+"/"+specrune.FileWorkflowMD, specrune.DirWorkflow+"/"+specrune.FileWorkflowMD, root)
	}
	return a.cmdImportCurrent(root, flags, yes, dryRun)
}

// cmdImportCurrent 是「已是 .specrune」的幂等补缺路径（既有行为不变）。
func (a *App) cmdImportCurrent(root string, flags *argSet, yes, dryRun bool) error {
	lg, lerr := newImportLog(a, root, "import")
	if lerr != nil {
		return fmt.Errorf("建操作日志失败: %w", lerr)
	}
	// import 路径不删 .state/，defer 到尾关闭是安全的；但若将来
	// 在此路径上删除该目录，必须像 restore 一样先 releaseRestoreLog
	// （Windows 不允许删除打开中的文件，见 cmdImportRestore）。
	defer func() { _ = lg.file.Close() }()

	// 上游 origination 必须在改写之前取：改写后磁盘上已读不到上游值。
	version := importDiskVersion(root)
	if version == "" {
		version = "未知（缺失 .version）"
	}
	tasksDir := filepath.Join(root, specrune.DirWorkflow, specrune.DirTasks)
	active, aerr := specrune.IterActiveTasks(tasksDir)
	archived, rerr := specrune.IterArchivedTasks(root)
	if aerr != nil || rerr != nil {
		lg.log("⚠ 任务读取不完整（active: %v / archive: %v）——继续导入。", aerr, rerr)
	}
	noTitle := 0
	for _, list := range [][]*specrune.TaskInfo{active, archived} {
		for _, t := range list {
			if s, ok := t.Raw["title"].(string); !ok || strings.TrimSpace(s) == "" {
				noTitle++
			}
		}
	}

	fmt.Fprintln(a.Stdout, "\nSpecRune 导入")
	lg.log("项目根：%s", root)
	lg.log("上游版本：%s", version)
	lg.log("任务：活跃 %d + 归档 %d", len(active), len(archived))
	if noTitle > 0 {
		lg.log("老任务 %d 个无 title 键——读取回退 name，无需处理。", noTitle)
	}
	for _, p := range importKnownPlatforms {
		if info, err := os.Stat(filepath.Join(root, p.dir)); err == nil && info.IsDir() {
			lg.log("平台装配：%s（%s）", p.dir, p.note)
		}
	}

	// journal → 记录转换预览：与正式路径共用同一份枚举，dry-run 报数。
	convCount, convBad := specrune.CountLegacyJournals(root,
		filepath.Join(root, specrune.DirWorkflow, specrune.DirWorkspace))
	if convCount > 0 || len(convBad) > 0 {
		fmt.Fprintf(a.Stdout, "\n将转换 %d 条遗留 journal 记录；将跳过 %d 个坏块。\n", convCount, len(convBad))
		if len(convBad) > 0 {
			fmt.Fprintln(a.Stdout, "含坏块的源文件将保留未删除（坏块清单见转换报告），.specrune/workspace/ 随之整树保留。")
		}
	}
	importPreviewLegacyRootDirs(a, root, "")
	importPreviewVersion(a, root, version)

	fmt.Fprintln(a.Stdout, "\n计划：全量备份 → 遗留 journal→记录转换（若有）→ 清理上游遗留的 .specrune/scripts/ 与 .specrune/workspace/（含坏块时保留 workspace）→ 幂等补缺（目录/gitignore/.developer 缺失项）+ 撤除已废弃的 journal 归并规则。")
	fmt.Fprintln(a.Stdout, "除遗留 journal 外既有文件不动；非受管平台目录零触碰。")

	// --dry-run 只看计划：检测与计划已打印完，到此停住不落任何文件。
	if dryRun {
		fmt.Fprintln(a.Stdout, "\n已按 --dry-run 停止：未备份、未补缺、未清理（仅留操作日志）。")
		return nil
	}
	if !yes {
		// 两态分开：非交互 shell 拿不到答案，给统一指引；交互下答 n 是用户明确
		// 拒绝，如实说「已取消」——不能把拒绝指责成「非交互 shell」。
		if !a.stdinInteractive() {
			return a.requireInteractive("import")
		}
		if !a.confirmPrompt("执行导入？") {
			fmt.Fprintln(a.Stdout, "已取消。")
			return nil
		}
	}

	lg.log("—— 备份 ——")
	backupDir, berr := specrune.CreateFullBackup(root)
	if berr != nil {
		return fmt.Errorf("备份失败: %w", berr)
	}
	if backupDir == "" {
		lg.log("无可备份内容（备份目录未建立）。")
	} else {
		rel, _ := filepath.Rel(root, backupDir)
		lg.log("备份 → %s", rel)
	}

	// journal → 记录：已存在的条目跳过、源 journal 移除。原件在上一步的全量备份里。
	// 无遗留 journal 时整段静默（`ConvertLegacyJournals` 对空 workspace 是 no-op），
	// 重复 import 因此不产生噪声。
	rep, cerr := specrune.ConvertLegacyJournals(root)
	if cerr != nil {
		return fmt.Errorf("journal 转换失败（备份在 %s，可用 specrune import --restore 回滚）: %w", backupDir, cerr)
	}
	if rep.Converted > 0 || rep.Existing > 0 || len(rep.BadBlocks) > 0 || len(rep.Removed) > 0 || len(rep.Retained) > 0 {
		lg.log("—— journal → 记录转换 ——")
		lg.log("转换 %d 条记录（已存在跳过 %d）", rep.Converted, rep.Existing)
		for _, b := range rep.BadBlocks {
			if b.Seq > 0 {
				lg.log("跳过坏块 → %s 第 %d 块: %s", b.Source, b.Seq, b.Reason)
			} else {
				lg.log("跳过坏块 → %s: %s", b.Source, b.Reason)
			}
		}
		if len(rep.Retained) > 0 {
			lg.log("因存在坏块，%d 个源文件已保留未删除", len(rep.Retained))
			for _, r := range rep.Retained {
				lg.log("保留源 journal → %s", r)
			}
		}
		for _, r := range rep.Removed {
			lg.log("移除源 journal → %s", r)
		}
	}

	a.importFill(lg, root, flags)

	a.importCleanupAssemble(lg, root, backupDir, rep.Retained)

	verr := importWriteVersion(a, lg, root, version, "")

	fmt.Fprintln(a.Stdout, "\n导入完成。")
	if verr != nil {
		fmt.Fprintf(a.Stdout, "⚠ 版本戳未改写：%v（.version 仍是 %s）\n", verr, importDisplayVersion(importDiskVersion(root)))
	}
	if backupDir != "" {
		fmt.Fprintf(a.Stdout, "备份：%s\n", backupDir)
		fmt.Fprintln(a.Stdout, "恢复：specrune import --restore")
	}
	if logRel, err := filepath.Rel(root, lg.file.Name()); err == nil {
		fmt.Fprintf(a.Stdout, "操作日志：%s\n", logRel)
	}
	return nil
}

// importFill 是「幂等补缺」段（目录 / .gitignore / .developer）+ 撤除已废弃的
// journal 归并规则。新根补缺与旧根搬迁后的补缺共用。
func (a *App) importFill(lg *importLog, root string, flags *argSet) {
	lg.log("—— 补缺 ——")
	importEnsureDirs(lg, root)
	importMergeGitignore(lg, root)
	if rel, err := specrune.RemoveJournalMergeRule(root); err != nil {
		lg.log("失败/锁定 → .gitattributes: %v", err)
	} else if rel != "" {
		lg.log("移除 → %s（已废弃的 journal 归并规则）", rel)
	} else {
		lg.log("跳过 → .gitattributes（无已废弃规则）")
	}
	if dev := specrune.ReadDeveloperFile(filepath.Join(root, specrune.DirWorkflow, specrune.FileDeveloper)); dev != "" {
		if argDev := flags.flag("developer", "dev"); argDev != "" && argDev != dev {
			// 显式改名 → 覆盖（10-03 用户裁决 A：壳向导预填既有名、可改，
			// 改了才传）。.developer 是工具写的身份配置非用户内容，覆盖
			// 无损；同名单传视为沿用，不重写。
			if importWriteDeveloper(lg, root, argDev) {
				lg.log("覆盖 → .developer（%s → %s）", dev, argDev)
			}
		} else {
			lg.log("跳过（已有）→ .developer（%s）", dev)
		}
	} else if dev := flags.flag("developer", "dev"); dev != "" {
		if importWriteDeveloper(lg, root, dev) {
			lg.log("补缺 → .developer（%s）", dev)
		}
	} else if dev, err := a.askDeveloperName(); err == nil && strings.TrimSpace(dev) != "" {
		if importWriteDeveloper(lg, root, strings.TrimSpace(dev)) {
			lg.log("补缺 → .developer（%s）", strings.TrimSpace(dev))
		}
	} else {
		lg.log("跳过 → .developer（未提供 --developer 且无法交互询问；后续可跑 specrune init 补）")
	}
}

// importCleanupAssemble 是「老上游装配清理 + 装配 SpecRune 指令面」段。
// （10-04-import-assemble-legacy-cleanup：转换 = 数据接管 + 指令面接管。
// 备份已含受管面原件，清理即删；装配幂等重跑安全。）
//
// retained 来自本次 journal 转换的 LegacyJournalReport.Retained：非空时 workspace
// 得整树保留（坏块原文只在那里），其余清理照常。
func (a *App) importCleanupAssemble(lg *importLog, root, backupDir string, retained []string) {
	lg.log("—— 老上游装配清理 ——")
	clean := specrune.LegacyCleanup(root, backupDir)
	for _, r := range clean.Removed {
		lg.log("清理 → %s", r)
	}
	if clean.SettingsPruned {
		lg.log("摘除 → .claude/settings.json 老 hook 条目（含被引用脚本）")
	}
	if clean.HomeAgentsPruned {
		lg.log("清理 → ~/AGENTS.md 上游全局块（原文件已入备份）")
	}

	// 上游遗留的 .specrune/scripts 与 .specrune/workspace（10-26）：前者无迁移
	// 语义整树删，后者在 journal→记录转换完成后整树删。必须在装配之前——先清
	// 现场再装，与上面同序。
	rootClean := specrune.LegacyRootCleanup(root, retained)
	for _, r := range rootClean.Removed {
		lg.log("清理 → %s", r)
	}
	for _, f := range rootClean.Failed {
		lg.log("失败/锁定 → %s", f)
	}
	if rootClean.WorkspaceRetained {
		lg.log("因存在坏块，%s/ 已保留未删除（内容见上方「保留源 journal」）", specrune.DirWorkflow+"/"+specrune.DirWorkspace)
	}

	lg.log("—— 装配 SpecRune 指令面 ——")
	a.importAssemble(lg, root)
	if cmds := specrune.ReadAssembledManifest(root); len(cmds) == 0 {
		lg.log("跳过 → 无新增装配产物")
	} else {
		lg.log("装配清单 → %s（%d 项，恢复时随之移除）", specrune.AssembledManifestRel, len(cmds))
	}
}

// cmdImportLegacy 是旧根结构化搬迁路径（req:engineering#import-unified-migration）。
//
// 与补缺路径的差别是「先备份、再整目录搬迁」：日志文件必须在搬迁完成、
// `.specrune` 就位之后才能落盘（搬迁前建 `.specrune` 会把整目录重命名变成
// 合并），因此搬迁前的流水先缓存在内存（importLog.pending），attach 时补写。
func (a *App) cmdImportLegacy(root string, flags *argSet, yes, dryRun bool) error {
	lg := &importLog{out: a.Stdout, pending: []string{}}
	legacyRoot := filepath.Join(root, specrune.LegacyDirWorkflow)
	// 旧根版本必须此刻取：迁移会搬走/丢弃旧根 `.version`，收尾再读就只剩
	// 既有的 `.specrune/.version`（合并场景）或空值。
	legacyVer := importLegacyVersionBefore(root)

	tasksDir := filepath.Join(legacyRoot, specrune.DirTasks)
	active, aerr := specrune.IterActiveTasks(tasksDir)
	archived, rerr := specrune.IterArchivedTasksAt(filepath.Join(tasksDir, specrune.DirArchive))
	if aerr != nil || rerr != nil {
		lg.log("⚠ 任务读取不完整（active: %v / archive: %v）——继续迁移。", aerr, rerr)
	}
	noTitle := 0
	for _, list := range [][]*specrune.TaskInfo{active, archived} {
		for _, t := range list {
			if s, ok := t.Raw["title"].(string); !ok || strings.TrimSpace(s) == "" {
				noTitle++
			}
		}
	}

	fmt.Fprintf(a.Stdout, "\nSpecRune 迁移（%s → %s）\n", specrune.LegacyDirWorkflow, specrune.DirWorkflow)
	lg.log("项目根：%s", root)
	lg.log("旧版本：%s", importLegacyVersionBefore(root))
	if v := importDiskVersion(root); v != "" {
		lg.log("既有 .specrune 版本：%s", v)
	}
	lg.log("任务：活跃 %d + 归档 %d", len(active), len(archived))
	if noTitle > 0 {
		lg.log("老任务 %d 个无 title 键——读取回退 name，无需处理。", noTitle)
	}
	for _, p := range importKnownPlatforms {
		if info, err := os.Stat(filepath.Join(root, p.dir)); err == nil && info.IsDir() {
			lg.log("平台装配：%s（%s）", p.dir, p.note)
		}
	}

	// 将搬迁的树 / 将改写的条目：dry-run 与正式路径共用同一份枚举。
	fmt.Fprintln(a.Stdout, "\n将搬迁的树：")
	if entries, err := os.ReadDir(legacyRoot); err == nil {
		for _, e := range entries {
			fmt.Fprintf(a.Stdout, "  %s/%s\n", specrune.LegacyDirWorkflow, e.Name())
		}
	}
	fmt.Fprintf(a.Stdout, "  内部状态子目录 %s/%s → %s/%s\n",
		specrune.LegacyDirWorkflow, specrune.LegacyDirInternal, specrune.DirWorkflow, specrune.DirState)
	fmt.Fprintln(a.Stdout, "将随迁改写：.gitignore/.gitattributes 规则、平台装配写死路径、运行时状态指针。")
	// journal → 记录转换预览（Phase 3）：dry-run 与正式路径共用同一份枚举。
	convCount, convBad := specrune.CountLegacyJournals(root, filepath.Join(legacyRoot, specrune.DirWorkspace))
	fmt.Fprintf(a.Stdout, "将转换 %d 条 journal 记录；将跳过 %d 个坏块。\n", convCount, len(convBad))
	if len(convBad) > 0 {
		fmt.Fprintln(a.Stdout, "含坏块的源文件将保留未删除（坏块清单见转换报告），.specrune/workspace/ 随之整树保留。")
	}
	// 清理由迁移后的 .specrune 根扫描：这两处随旧根整树搬过来。
	importPreviewLegacyRootDirs(a, root, specrune.LegacyDirWorkflow)
	importPreviewVersion(a, root, importLegacyVersionBefore(root))

	fmt.Fprintln(a.Stdout, "\n计划：全量备份 → 结构化搬迁 → 随迁改写 → journal→记录转换 → 清理上游遗留的 .specrune/scripts/ 与 .specrune/workspace/（含坏块时保留 workspace）→ 幂等补缺 → 装配 → 报告。")

	if dryRun {
		fmt.Fprintln(a.Stdout, "\n已按 --dry-run 停止：未备份、未搬迁、未改写。")
		return nil
	}
	if !yes {
		if !a.stdinInteractive() {
			return a.requireInteractive("import")
		}
		if !a.confirmPrompt("执行迁移（" + specrune.LegacyDirWorkflow + " → " + specrune.DirWorkflow + "）？") {
			fmt.Fprintln(a.Stdout, "已取消。")
			return nil
		}
	}

	lg.log("—— 备份 ——")
	backupDir, berr := specrune.CreateLegacyFullBackup(root)
	if berr != nil {
		return fmt.Errorf("备份失败: %w", berr)
	}

	lg.log("—— 结构化搬迁 ——")
	mig, merr := specrune.MigrateLegacyWorkflow(root)
	if merr != nil {
		return fmt.Errorf("搬迁失败（备份在 %s，可用 specrune import --restore 回滚）: %w", backupDir, merr)
	}
	if mig.Mode == "merge" {
		lg.log("合并既有 .specrune：搬入 %d 项，保留既有 %d 项（备份内可见原件）。", len(mig.Moved), len(mig.Conflicts))
		// 逐条报告冲突：目标优先、来源被丢弃，用户须能定位哪些原件只存于备份
		// （req:engineering#import-existing-merge「记为冲突并报告」）。
		for _, c := range mig.Conflicts {
			lg.log("冲突（保留既有 .specrune 版本，来源原件见备份）→ %s", c)
		}
	} else {
		lg.log("整目录搬迁 → %s/", specrune.DirWorkflow)
	}
	if mig.InternalDir != "" {
		lg.log("内部状态 → %s（%s/%s → %s）", mig.InternalDir, specrune.LegacyDirWorkflow, specrune.LegacyDirInternal, specrune.DirState)
	}
	// 备份目录随搬迁进入新根；重算其位置供后续清理与报告使用。
	if backupDir != "" {
		backupDir = filepath.Join(root, specrune.DirWorkflow, filepath.Base(backupDir))
		rel, _ := filepath.Rel(root, backupDir)
		lg.log("备份 → %s", filepath.ToSlash(rel))
	} else {
		lg.log("无可备份内容（备份目录未建立）。")
	}

	// 搬迁后 .specrune 才就位，此时才能建操作日志；把之前缓存的流水补写进去。
	f, lerr := openImportLogFile(root, "import")
	if lerr != nil {
		return fmt.Errorf("建操作日志失败: %w", lerr)
	}
	lg.attach(f)
	defer func() { _ = lg.file.Close() }()

	// ---------------------------------------------------------- 随迁改写
	lg.log("—— 随迁改写 ——")
	if rels, err := specrune.RewriteLegacyRules(root); err != nil {
		lg.log("失败 → 规则文件改写: %v", err)
	} else {
		for _, rel := range rels {
			lg.log("改写 → %s", rel)
		}
	}
	if rels, err := specrune.RewriteLegacyPlatformFiles(root); err != nil {
		lg.log("失败 → 平台装配改写: %v", err)
	} else {
		for _, rel := range rels {
			lg.log("改写 → %s", rel)
		}
	}
	if rels, err := specrune.RewriteLegacyRuntimeRefs(root); err != nil {
		lg.log("失败 → 运行时指针改写: %v", err)
	} else {
		for _, rel := range rels {
			lg.log("改写 → %s", rel)
		}
	}
	if rels, err := specrune.RewriteLegacyTaskManifests(root); err != nil {
		lg.log("失败 → 任务清单改写: %v", err)
	} else {
		for _, rel := range rels {
			lg.log("改写 → %s", rel)
		}
	}

	// journal → 记录：旧 journal 逐块转成逐会话记录，源 journal 转换后移除（原件已
	// 在全量备份里）。
	lg.log("—— journal → 记录转换 ——")
	rep, cerr := specrune.ConvertLegacyJournals(root)
	if cerr != nil {
		return fmt.Errorf("journal 转换失败（备份在 %s，可用 specrune import --restore 回滚）: %w", backupDir, cerr)
	}
	lg.log("转换 %d 条记录（已存在跳过 %d）", rep.Converted, rep.Existing)
	for _, b := range rep.BadBlocks {
		if b.Seq > 0 {
			lg.log("跳过坏块 → %s 第 %d 块: %s", b.Source, b.Seq, b.Reason)
		} else {
			lg.log("跳过坏块 → %s: %s", b.Source, b.Reason)
		}
	}
	if len(rep.Retained) > 0 {
		lg.log("因存在坏块，%d 个源文件已保留未删除", len(rep.Retained))
		for _, r := range rep.Retained {
			lg.log("保留源 journal → %s", r)
		}
	}
	for _, r := range rep.Removed {
		lg.log("移除源 journal → %s", r)
	}

	// ---------------------------------------------------------- 补缺 + 装配
	a.importFill(lg, root, flags)
	a.importCleanupAssemble(lg, root, backupDir, rep.Retained)

	// 合并场景的旧根值已随旧根消失，用迁移前的快照；磁盘值此刻才是改写起点。
	diskVer := importDiskVersion(root)
	if verr := importWriteVersion(a, lg, root, diskVer, legacyVer); verr != nil {
		// 写失败只记流水、不中断 import；但完成面必须明说，否则「迁移完成」会
		// 掩盖版本戳还停在上游、下次 update 重做迁移的后果。
		fmt.Fprintf(a.Stdout, "\n⚠ 版本戳未改写：%v（.version 仍是 %s）\n", verr, importDisplayVersion(importDiskVersion(root)))
	}

	// ---------------------------------------------------------- 尾报告
	fmt.Fprintln(a.Stdout, "\n迁移完成。")
	if backupDir != "" {
		fmt.Fprintf(a.Stdout, "备份：%s\n", backupDir)
		fmt.Fprintln(a.Stdout, "恢复：specrune import --restore")
	}
	if logRel, err := filepath.Rel(root, lg.file.Name()); err == nil {
		fmt.Fprintf(a.Stdout, "操作日志：%s\n", filepath.ToSlash(logRel))
	}
	return nil
}

// importAssemble 装配 SpecRune 指令面：一律存在才装——import 是接管既有装配而非
// 平台分发渠道，不给没用过的项目引入新平台目录（req:engineering#import-assemble-presence-gated；
// 判定时点在老上游装配清理之后，清理不删平台目录本身）。共享技能根只随
// pi/opencode 装：其消费方只有这两个平台，claude 的技能副本在 .claude/skills/
// 不读共享根（Claude Code 不扫 .agents/skills/，与 ccplatform/embed.go 同一事实）。
// force=false——既存 specrune 文件跳过认领，用户手改不被覆盖。写入清单累积
// 进 import-assembled，restore 据此撤净。
func (a *App) importAssemble(lg *importLog, root string) {
	recorder := specrune.NewWriteRecorder()
	var installed []string
	run := func(name string, fn func() (*specrune.PlatformInstallResult, error)) {
		res, err := fn()
		if err != nil {
			lg.log("失败/锁定 → %s 装配: %v", name, err)
			return
		}
		installed = append(installed, res.Created...)
		installed = append(installed, res.Updated...)
		for _, c := range append(res.Created, res.Updated...) {
			lg.log("装配 → %s", c)
		}
	}
	isDir := func(d string) bool {
		info, err := os.Stat(filepath.Join(root, d))
		return err == nil && info.IsDir()
	}
	if isDir(".claude") {
		run("claude", func() (*specrune.PlatformInstallResult, error) {
			return specrune.InstallClaudePlatform(root, false, recorder)
		})
	}
	if isDir(".pi") {
		run("pi", func() (*specrune.PlatformInstallResult, error) {
			return specrune.InstallPiPlatform(root, false, recorder)
		})
	}
	if isDir(".opencode") {
		run("opencode", func() (*specrune.PlatformInstallResult, error) {
			return specrune.InstallOpencodePlatform(root, false, recorder)
		})
	}
	if isDir(".pi") || isDir(".opencode") {
		run("shared-skills", func() (*specrune.PlatformInstallResult, error) {
			return specrune.InstallSharedSkills(root, false, recorder)
		})
	}
	specrune.AppendAssembledManifest(root, installed)
}

// importPreviewLegacyRootDirs 打印 `.specrune/scripts` 与 `.specrune/workspace`
// 是否存在、将如何处置（10-26：两者 import 后都不再需要）。
//
// 传 fromDir 时按迁移**之后**的落点扫描——旧根整树随后会搬到 `.specrune`，
// 只看现状会漏报「将被搬过来再清掉」的目录。只读，不落盘。
func importPreviewLegacyRootDirs(a *App, root, fromDir string) {
	var lines []string
	for _, rel := range specrune.LegacyRootDirs {
		probe := rel
		if fromDir != "" {
			probe = fromDir + strings.TrimPrefix(rel, specrune.DirWorkflow)
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(probe)))
		if err != nil || !info.IsDir() {
			continue
		}
		if rel == specrune.DirWorkflow+"/"+specrune.DirWorkspace {
			lines = append(lines, rel+"/（journal 转换后删除；含坏块时整树保留）")
		} else {
			lines = append(lines, rel+"/（直接删除）")
		}
	}
	if len(lines) == 0 {
		fmt.Fprintln(a.Stdout, "无上游遗留的 .specrune/scripts/ 与 .specrune/workspace/。")
		return
	}
	fmt.Fprintln(a.Stdout, "将清理的上游遗留目录（迁移后落点）：")
	for _, l := range lines {
		fmt.Fprintln(a.Stdout, "  "+l)
	}
}

// importWriteVersion 在 import 收尾把 `.specrune/.version` 改写成 CLI 构建版本，
// 让版本戳只表达「本工具写到了哪一代」（与 update 的写入口径一致）。
//
// 刻意不做降级闸门：上游与本工具的版本号不在同一坐标系，按大小比较
// 会拒绝接管版本号更大的上游项目。开发构建不写——`-dev` 写进版本戳会污染版本
// 坐标，update 自己也拒绝在开发构建下推进版本戳（IsPlaceholderVersion）。
//
// before 必须是**改写前**从磁盘读到的值（新根读 `.specrune`，旧根读旧根
// `.version`——见 importLegacyVersionBefore）：改写后磁盘上已无从再看，这条日志
// 是上游 origination 的唯一留存。legacyRootVersion 是旧根值；与磁盘值不一致
// （合并场景：既有 `.specrune/.version` 保住了自己，旧根值只在备份里）时两者都
// 要留在日志里。
func importWriteVersion(a *App, lg *importLog, root, diskBefore, legacyRootVersion string) error {
	ver := a.Version
	if specrune.IsPlaceholderVersion(ver) {
		lg.log("跳过 → .version（工具版本是开发构建 %s，保留上游 %s）", ver, importDisplayVersion(diskBefore))
		return nil
	}
	if diskBefore == ver {
		// 幂等重跑：写同样内容无副作用，但「版本 → X → X」会被读成一次改写。
		lg.log("保持 → .version（已是 SpecRune 版本 %s，无需改写）", ver)
		return nil
	}
	// 合并场景：目标 `.specrune/.version` 原样保住既有值（merge 保留目标），旧根
	// 值随来源文件被丢弃、只在备份里。改写起点必须是磁盘值，否则「X → Y」在磁盘
	// 上找不到 X；旧根值另开一行保留上游 origination。
	if legacyRootVersion != "" {
		lg.log("合并既有 .specrune 的 .version：既有 %s（旧根 %s 见备份）",
			importDisplayVersion(diskBefore), importDisplayVersion(legacyRootVersion))
	}
	if err := specrune.WriteInstalledVersion(root, ver); err != nil {
		lg.log("失败/锁定 → .version: %v（版本戳仍为 %s）", err, importDisplayVersion(diskBefore))
		return err
	}
	lg.log("版本 → %s → %s（SpecRune）", importDisplayVersion(diskBefore), ver)
	return nil
}

// importDisplayVersion 把「读不到」的空值统一成日志措辞（同一写法也出现在
// 开头「上游版本 / 旧版本」行）。
func importDisplayVersion(v string) string {
	if v == "" {
		return "未知（缺失 .version）"
	}
	return v
}

// importPreviewVersion 是 importWriteVersion 的 --dry-run 对应物：同样给出
// 将写入 / 将跳过的判定，但不落盘。合并场景（legacy 旧根已有 `.specrune/.version`）
// 的磁盘值预览时读不到，改写后的日志由 importWriteVersion 补全。
func importPreviewVersion(a *App, root, before string) {
	before = importDisplayVersion(before)
	ver := a.Version
	if specrune.IsPlaceholderVersion(ver) {
		fmt.Fprintf(a.Stdout, "将跳过 .version（工具版本是开发构建 %s，保留上游 %s）。\n", ver, before)
		return
	}
	if before == ver {
		fmt.Fprintf(a.Stdout, "将保持 .version（已是 SpecRune 版本 %s，无需改写）。\n", ver)
		return
	}
	fmt.Fprintf(a.Stdout, "将改写 .version：%s → %s（SpecRune）。\n", before, ver)
}

// importLegacyVersionBefore 取得旧根路径「改写前的 .version 值」：先读
// 旧根 `.version`（上游真值），再看目标 `.specrune/.version`。
//
// 已有 `.specrune` 的合并场景里，同一路径 `.specrune/.version` 可能有三个不同的
// 值：旧根值（随迁/冲突丢弃，见备份）、既有值（merge 保留目标，磁盘实际值）、
// CLI 版本。日志要分别说清，不能把它们混成一句「旧版本：X」。
// 迁移前读不到新根值，迁移后由 importDiskVersion 补。
func importLegacyVersionBefore(root string) string {
	if v := importLegacyDiskVersion(root); v != "" {
		return v
	}
	return importDiskVersion(root)
}

// importLegacyDiskVersion 读旧根 `.version`（不是 `.specrune`）。
func importLegacyDiskVersion(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, specrune.LegacyDirWorkflow, specrune.FileVersion))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// importDiskVersion 读 `<base>/.specrune/.version`，读不到返回空串（调用方
// 负责换成日志措辞）。
func importDiskVersion(base string) string {
	raw, err := os.ReadFile(filepath.Join(base, specrune.DirWorkflow, specrune.FileVersion))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// importEnsureDirs 幂等补建脚手架目录（清单与 init 的无条件 MkdirAll 段一致，
// 已存在不记录）。
//
// 不建 `.specrune/workspace/`：逐会话记录取代了共享 journal/index，import 随后
// 还会把它当上游遗留整树清掉——补建等于每次 import 都复活一个刚删掉的目录
// （与 scaffold.go 同口径，req:sessions-memory#journal-to-session-conversion）。
func importEnsureDirs(lg *importLog, root string) {
	for _, rel := range []string{
		specrune.DirWorkflow,
		specrune.DirWorkflow + "/" + specrune.DirTasks,
		specrune.DirWorkflow + "/" + specrune.DirTasks + "/" + specrune.DirArchive,
		specrune.DirWorkflow + "/" + specrune.DirState + "/" + specrune.DirSnapshots,
	} {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(abs); err == nil {
			continue
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			lg.log("失败/锁定 → %s: %v", rel, err)
			continue
		}
		lg.log("补缺 → %s/", rel)
	}
}

// importMergeGitignore 行级合并模板条目：只比对非注释行（trim 后相等视为已有），
// 缺失行追加到文件尾并带来源注释头。注释行不比对——同义注释的重复无害。
func importMergeGitignore(lg *importLog, root string) {
	path := filepath.Join(root, specrune.DirWorkflow, ".gitignore")
	raw, _ := os.ReadFile(path)
	have := map[string]bool{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			have[t] = true
		}
	}
	var missing []string
	for line := range strings.SplitSeq(specrune.DefaultGitignore(), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") && !have[t] {
			missing = append(missing, line)
		}
	}
	if len(missing) == 0 {
		lg.log("跳过（已有）→ .specrune/.gitignore 条目")
		return
	}
	out := string(raw)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += "\n# SpecRune import 补充（缺失条目）:\n" + strings.Join(missing, "\n") + "\n"
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		lg.log("失败/锁定 → .specrune/.gitignore: %v", err)
		return
	}
	lg.log("补缺 → .specrune/.gitignore（%d 条）", len(missing))
}

// importWriteDeveloper 写 .developer（新建/覆盖共用，内容格式对齐
// scaffold：name= + initialized_at= 两行；换行用 \n——上游同样由工具
// 写，LF 在 Windows 编辑器兼容良好，不为这一处引宿主换行通道）。
// 成功与否由返回值给出——补缺/覆盖的日志语义由调用方区分。
func importWriteDeveloper(lg *importLog, root, dev string) bool {
	content := fmt.Sprintf("name=%s\ninitialized_at=%s\n", dev, time.Now().Format("2006-01-02T15:04:05.000000"))
	path := filepath.Join(root, specrune.DirWorkflow, specrune.FileDeveloper)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		lg.log("失败/锁定 → .developer: %v", err)
		return false
	}
	return true
}

// importHelp 打印 import 的完整用法（req:cli-contract#cli-self-discovery-contract：帮助路径不得触发执行——
// --help 落进确认框或 import help 被当成路径，都是死胡同）。
func (a *App) importHelp() {
	fmt.Fprintf(a.Stdout, `specrune import — 把存量上游项目迁移进 SpecRune

用法:
  specrune import [<路径>] [--developer N]
  specrune import --restore [--backup <名>] [--dry-run] [--yes]

选项:
  --developer <姓名>       补缺 .developer 时的开发者身份（--dev 同）
  --restore                从 .specrune/.backup-* 回拷（撤销迁移改动）
  --backup <名>            指定备份目录（多个备份时须显式指定）
  --dry-run                只看计划不落盘（列出将搬迁的树 / 将改写的条目）
  --yes / -y               跳过确认
  -h, --help               显示本帮助

语义 = 识别旧根（%s）或新根（%s）后分流：
  - 旧根：备份后结构化搬迁——%s 整树搬到 %s（内部 %s
    子目录改名 .state），随迁改写 .gitignore/.gitattributes 规则、平台装配
    写死路径与运行时状态指针；目标 .specrune 已存在时逐条合并、不覆盖。
    搬迁后执行 journal→记录转换。
  - 新根：备份后（a）若有遗留 .specrune/workspace/*/journal-*.md，幂等转换为
    .specrune/sessions/<id>.md 并移除源 journal（原件在备份中）；（b）幂等补缺
    （目录/gitignore/.developer 缺失项）。不搬迁，除遗留 journal 外既有文件不动。
两条路径都会在 journal 转换之后清理上游遗留的两个目录（原件都在备份里）：
  .specrune/scripts/    上游遗留的 Python 运行时，SpecRune 已实现其语义，整树删除
  .specrune/workspace/  转换完成后整树删除（含 index.md）；若存在坏块导致源
                        journal 被保留，则整个 workspace 保留不删并如实报告
两者不在时零动作；不再补建 .specrune/workspace/。
收尾把 .specrune/.version 改写成本次构建的 SpecRune 版本（上游版本只留在日志里；
不做版本高低比较，接管更高版本号的上游项目照样改写）。工具是开发构建
（版本以 -dev 结尾）时保留上游版本不动。
非受管平台目录零触碰。恢复回拷备份（含旧根整树）、移除 .specrune 补缺与
搬迁产物。
`, specrune.LegacyDirWorkflow, specrune.DirWorkflow, specrune.LegacyDirWorkflow,
		specrune.DirWorkflow, specrune.LegacyDirInternal)
}

// cmdImportRestore 从 .specrune/.backup-* 恢复。文件级回拷：把备份里的
// 文件放回原位，不删除备份之后新增的文件——确认文案必须明示该边界。
func (a *App) cmdImportRestore(flags *argSet) error {
	dryRun := flags.boolFlag("dry-run")
	yes := flags.boolFlag("yes", "y")

	root := a.resolveImportRoot(flags)
	list := specrune.ListBackups(root)
	if len(list) == 0 {
		return fmt.Errorf("%s 下没有 .backup-* 备份目录。", specrune.DirWorkflow)
	}

	pick := 0
	if name := flags.flag("backup"); name != "" {
		if name == "latest" {
			// 显式语义「取最新」：非交互调用方不必先查询备份名。
			// ListBackups 已新→旧排序，pick 0 即最新。
			name = list[0].Name
		}
		found := -1
		for i, b := range list {
			if b.Name == name {
				found = i
				break
			}
		}
		if found < 0 {
			return fmt.Errorf("备份不存在：%s（可用：%s）", name, importBackupNames(list))
		}
		pick = found
	} else if len(list) > 1 {
		if !a.stdinInteractive() {
			return fmt.Errorf("非交互环境下有多个备份，须 --backup 显式指定（可用：%s）", importBackupNames(list))
		}
		fmt.Fprintf(a.Stdout, "\n可用备份（新 → 旧）：\n")
		for i, b := range list {
			when := "时间戳不可解析"
			if !b.When.IsZero() {
				when = b.When.Local().Format("2006-01-02 15:04:05")
			}
			fmt.Fprintf(a.Stdout, "  %d. %s（%s，%d 项）\n", i+1, b.Name, when, b.Files)
		}
		idx, err := a.pickBackupIndex(len(list))
		if err != nil {
			return err
		}
		pick = idx
	}
	chosen := list[pick]

	lg, lerr := newImportLog(a, root, "restore")
	if lerr != nil {
		return fmt.Errorf("建操作日志失败: %w", lerr)
	}
	// 日志相对路径提前取：fd 马上要释放，file 置 nil 后 Name() 会 panic。
	logRel, logRelOK := "", false
	if r, err := filepath.Rel(root, lg.file.Name()); err == nil {
		logRel, logRelOK = r, true
	}
	// fd 必须在 RestoreBackup 之前释放：Windows 对打开中的文件做 RemoveAll 直接
	// 失败，.state/ 删不掉则恢复语义破产。置 nil 后 tee 的文件半边自动停写、
	// stdout 回显照旧。
	releaseRestoreLog(lg)

	fmt.Fprintln(a.Stdout, "\nSpecRune 恢复")
	lg.log("项目根：%s", root)
	lg.log("备份：%s", chosen.Name)

	if !dryRun && !yes {
		if !a.confirmPrompt("恢复会把备份里的文件放回原位（覆盖同名文件）；备份之后新增的文件不会被删除，但 SpecRune 迁移/补缺产物（.specrune 下搬迁内容与 .state/、缺失时新建的 .developer/.gitattributes）会被移除，.claude/settings.json 里本工具写的 hook 条目会被条目级擦除（其余键保留）。继续？") {
			return a.requireInteractive("import --restore")
		}
	}

	res, err := specrune.RestoreBackup(root, chosen.Name, dryRun)
	if err != nil {
		return err
	}
	for _, rel := range res.Restored {
		lg.log("%s → %s", chosen.Name, rel)
	}
	for _, rm := range res.Removed {
		lg.log("移除（备份中不存在，import 补缺产物）→ %s", rm)
	}
	for _, fail := range res.Failed {
		lg.log("失败/锁定 → %s", fail)
	}

	if dryRun {
		fmt.Fprintf(a.Stdout, "\n[dry-run] 将回拷 %d 个文件、移除 %d 个补缺产物，未改动任何文件。\n", len(res.Restored), len(res.Removed))
	} else {
		fmt.Fprintf(a.Stdout, "\n恢复完成：回拷 %d 个文件", len(res.Restored))
		if len(res.Removed) > 0 {
			fmt.Fprintf(a.Stdout, "，移除 %d 个补缺产物", len(res.Removed))
		}
		if len(res.Failed) > 0 {
			fmt.Fprintf(a.Stdout, "，%d 个失败（见上方失败/锁定清单）", len(res.Failed))
		}
		fmt.Fprintln(a.Stdout)
	}
	if logRelOK {
		if !dryRun && len(res.Removed) > 0 {
			// fd 已在 RestoreBackup 前释放，.state/ 随恢复移除在 Windows 上也真实成立。
			fmt.Fprintf(a.Stdout, "操作日志：已随恢复移除（完整输出见上方回显）\n")
		} else {
			fmt.Fprintf(a.Stdout, "操作日志：%s\n", logRel)
		}
	}
	return nil
}

func importBackupNames(list []specrune.BackupEntry) string {
	names := make([]string, len(list))
	for i, b := range list {
		names[i] = b.Name
	}
	return strings.Join(names, ", ")
}

// releaseRestoreLog 关闭并停用 restore 日志的盘上半边（stdout 回显不受影响）。
// RestoreBackup 会移除 .specrune/.state/，Windows 不允许删除打开中的文件——
// fd 必须在此之前释放。
func releaseRestoreLog(lg *importLog) {
	_ = lg.file.Close()
	lg.file = nil
}

// pickBackupIndex 交互读一个 1..n 的序号（空输入取 1=最新，非法重问）。
func (a *App) pickBackupIndex(n int) (int, error) {
	reader := bufio.NewReader(a.Stdin)
	for {
		fmt.Fprintf(a.Stdout, "选择备份 [1-%d]（回车=最新）: ", n)
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return 0, fmt.Errorf("无法读取选择（非交互环境请用 --backup）")
		}
		line = strings.TrimSpace(line)
		if line == "" {
			return 0, nil
		}
		var idx int
		if _, err := fmt.Sscanf(line, "%d", &idx); err == nil && idx >= 1 && idx <= n {
			return idx - 1, nil
		}
		fmt.Fprintf(a.Stdout, "无效序号：%s\n", line)
	}
}
