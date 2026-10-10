package trellis

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"specrune/internal/trellis/ccplatform"
)

// import 备份/恢复（10-02-trellis）：接管前全量快照与文件级回拷。
//
// 与 update 的备份（updater.go CreateBackup）是两套语义：update 只改
// 平台文件，BackupExcludePatterns 排除 /tasks/ /workspace/ /spec/ 用户
// 领地天经地义；import 是「接管前完整留档」，任务/journal/规范正是用户
// 要保住的核心资产，恢复语义（回到导入前状态）也只有全量快照才成立。

// FullBackupExcludePatterns 是 import 全量备份的排除清单。
//
// 仍然排除的六项各有明确理由：
//   - .backup- 防递归备份（同 update）。
//   - /node_modules /worktrees/ /worktree/ /agent-traces/ 体积巨大且
//     可再生（依赖缓存/整份工作树拷贝/平台轨迹）。
//   - /.state 是 SpecRune 自写运行时数据（操作日志/快照），storage
//     契约「整目录可删自动重建」；且 import 日志建在备份**之前**
//     （newImportLog 先于 CreateFullBackup），不排除会让备份携带
//     .state/、恢复 undo 段「备份里有→不删」判据失灵——恢复后
//     detect 无法把项目识别回可导入（10-03 实测反馈）。
var FullBackupExcludePatterns = []string{
	".backup-",
	"/node_modules",
	"/worktrees/",
	"/worktree/",
	"/agent-traces/",
	"/.state",
}

// KnownUnmanagedPlatformDirs 是上游生态已知平台目录（SpecRune 不装配
// 不管理）。import 的检测报告与全量备份共用此名单——单一权威源：
// 备份面必须含它们（「回到导入前」的恢复语义），报告面如实列出。
var KnownUnmanagedPlatformDirs = []string{
	".cursor", ".codex", ".gemini", ".copilot", ".kiro", ".qoder",
	".codebuddy", ".trae", ".zcode", ".factory", ".grok", ".kimi-code",
}

// shouldExcludeFromFullBackup 判断路径是否不进 import 全量备份。
// 与 ShouldExcludeFromBackup 同法：`\` → `/` 归一，Windows 反斜杠
// 相对路径才能命中模式。
func shouldExcludeFromFullBackup(relativePath string) bool {
	normalized := strings.ReplaceAll(relativePath, "\\", "/")
	for _, pattern := range FullBackupExcludePatterns {
		if strings.Contains(normalized, pattern) {
			return true
		}
	}
	return false
}

// CreateFullBackup 为 import 建立接管前全量快照（含用户领地与上游
// 平台装配），返回备份目录（无内容时返回空串）。
func CreateFullBackup(cwd string) (string, error) {
	dirs := append([]string{}, AllManagedDirs()...)
	dirs = append(dirs, KnownUnmanagedPlatformDirs...)
	return createFullBackup(cwd, DirWorkflow, dirs, []string{".gitattributes"})
}

// CreateLegacyFullBackup 为旧根（`.trellis`）项目建立接管前全量快照。
//
// 与 CreateFullBackup 的差别有二，都由「随后要把 `.trellis` 整体搬到
// `.specrune`」决定：
//   - 备份目录落在**旧根内部**（`.trellis/.backup-import-<ts>`），随目录
//     搬迁一起成为 `.specrune/.backup-import-<ts>`，从而与 ListBackups /
//     RestoreBackup 的落点约定（`.specrune/` 下）自然对齐；
//   - 采集旧根整树，另加既有 `.specrune`（合并场景）与根 `.gitattributes`
//     / `.gitignore`（随迁改写过的规则文件需能回滚）。
func CreateLegacyFullBackup(cwd string) (string, error) {
	dirs := append([]string{LegacyDirWorkflow}, AllManagedDirs()...)
	dirs = append(dirs, KnownUnmanagedPlatformDirs...)
	return createFullBackup(cwd, LegacyDirWorkflow, dirs, []string{".gitattributes", ".gitignore"})
}

// createFullBackup 是两套全量备份的参数化内核：备份目录落在 parentDir
// 下，采集 dirs 与 rootFiles。
func createFullBackup(cwd, parentDir string, dirs, rootFiles []string) (string, error) {
	timestamp := time.Now().UTC().Format(backupTimestampLayout)
	// 目录名带 import- 段：与 updater 的 CreateBackup 共用同一套
	// backupTimestampLayout，若同秒先后运行，裸 .backup-<ts> 会被
	// 「目录已存在即复用」合并成一份——而 update 的快照排除
	// /tasks/ /workspace/ /spec/，「全量快照」悄悄窄化，restore 回不来
	// 用户数据。名字分家后永不互撞；ListBackups / --restore 对两种
	// 前缀都认。
	backupDir := filepath.Join(cwd, parentDir, ".backup-import-"+timestamp)
	// 同秒重复调用（连跑两次 import）复用首次目录且不再写：合并快照
	// 会混入前次补缺产物（如 .gitattributes），恢复 undo 的「备份里
	// 有→不删」判据随即失灵；保持快照 = 首次时刻。
	if _, err := os.Stat(backupDir); err == nil {
		return backupDir, nil
	}

	var collected []string
	for _, dir := range dirs {
		abs := filepath.Join(cwd, filepath.FromSlash(dir))
		collected = append(collected, collectFilesWith(abs, cwd, shouldExcludeFromFullBackup)...)
	}
	for _, rel := range rootFiles {
		abs := filepath.Join(cwd, filepath.FromSlash(rel))
		if info, err := os.Stat(abs); err == nil && info.Mode().IsRegular() {
			collected = append(collected, abs)
		}
	}

	written := 0
	var failed []string
	for _, abs := range collected {
		rel, err := filepath.Rel(cwd, abs)
		if err != nil || shouldExcludeFromFullBackup(rel) {
			continue
		}
		if err := copyFileToBackup(abs, filepath.Join(backupDir, rel)); err != nil {
			// 备份是清理删除的安全前提：复制失败意味着 --restore 时
			// 这一份缺件；吞掉它会让 LegacyTrellisCleanup 照常删掉
			// 现场原件——不可恢复的数据丢失。收集起来整体报错，
			// 调用方（cmdImport）据此停在这里，清理不会执行。
			failed = append(failed, rel+": "+err.Error())
			continue
		}
		written++
	}
	if len(failed) > 0 {
		return "", fmt.Errorf("复制失败 %d 项（已中止，清理未执行）:\n  %s",
			len(failed), strings.Join(failed, "\n  "))
	}
	if written == 0 {
		return "", nil
	}
	return backupDir, nil
}

// BackupEntry 描述一个已存在的 .backup-* 目录。
type BackupEntry struct {
	// Name 目录名（.backup-<时间戳>）。
	Name string
	// Path 绝对路径。
	Path string
	// When 解析出的时间戳；解析失败为零值，排在有效条目之后。
	When time.Time
	// Files 备份内文件数（顶层 stat，不重扫内容树）。
	Files int
}

// backupTimestampLayout 与 CreateBackup/CreateFullBackup 的时间戳格式一致。
const backupTimestampLayout = "2006-01-02T15-04-05"

// ListBackups 列出 .specrune/ 下的 .backup-* 备份目录，新→旧排序；
// 时间戳解析失败的排在最后（组内目录名字典序，保证稳定）。
func ListBackups(root string) []BackupEntry {
	entries, err := os.ReadDir(filepath.Join(root, DirWorkflow))
	if err != nil {
		return nil
	}
	var out []BackupEntry
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), ".backup-") {
			continue
		}
		entry := BackupEntry{Name: e.Name(), Path: filepath.Join(root, DirWorkflow, e.Name())}
		// 时间戳剥离要兼容两种目录名：import 的 .backup-import-<ts> 与
		// updater 的 .backup-<ts>（历史上 import 也用过后者的形态）。
		ts := strings.TrimPrefix(strings.TrimPrefix(e.Name(), ".backup-"), "import-")
		if when, perr := time.Parse(backupTimestampLayout, ts); perr == nil {
			entry.When = when
		}
		if files, ferr := os.ReadDir(entry.Path); ferr == nil {
			entry.Files = len(files)
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].When.Equal(out[j].When) {
			return out[i].Name > out[j].Name
		}
		return out[i].When.After(out[j].When)
	})
	return out
}

// RestoreResult 是恢复执行的产物：成功回拷的相对路径与失败清单。
type RestoreResult struct {
	// Restored 回拷成功的相对路径（相对项目根，POSIX 斜杠口径）。
	Restored []string
	// Failed 失败项，格式「相对路径: 原因」——单文件失败不中断
	//（Windows 上被占用文件的 sharing violation 是恢复时编辑器还
	// 开着的常态，对齐 CreateBackup 的 continue 容错语义）。
	Failed []string
	// Removed 随恢复移除的 import 补缺产物（备份里不存在的脚手架：
	// .state/、缺失时新建的 .developer/.gitattributes）——「恢复 =
	// 回到导入前」要求 undo 这些新增，否则向导 detect 判据残留、
	// 项目不再被识别为可导入。用户后续新增的文件（任务/规范等）
	// 仍然不动：删除面封闭在脚手架清单内。
	Removed []string
}

// restoreScaffoldUndo 是恢复时按「备份里没有 → 现场 → 移除」处理的
// import 补缺产物清单（相对项目根）。.state/ 是 SpecRune 自写命名
// 空间（storage 契约：整目录可删并自动重建），删它安全且必要——它
// 是 detect 判「已是自家项目」的依据。
var restoreScaffoldUndo = []string{
	DirWorkflow + "/" + DirState,
	DirWorkflow + "/" + FileDeveloper,
	".gitattributes",
}

// RestoreBackup 把备份目录内容按相对路径回拷到 root，并移除备份里
// 不存在的 import 补缺产物（restoreScaffoldUndo 清单）。用户在备份
// 之后新增的文件（清单外）不删——「把备份里的文件放回去 + 撤销本
// 工具建的东西」的语义，CLI 文案须明示边界。backupName 必须是
// .backup-* 目录名，防路径穿越。
func RestoreBackup(root, backupName string, dryRun bool) (*RestoreResult, error) {
	if backupName != filepath.Base(backupName) || !strings.HasPrefix(backupName, ".backup-") {
		return nil, errors.New("非法备份目录名: " + backupName)
	}
	backupDir := filepath.Join(root, DirWorkflow, backupName)
	if info, err := os.Stat(backupDir); err != nil || !info.IsDir() {
		return nil, errors.New("备份目录不存在: " + backupName)
	}

	res := &RestoreResult{}
	// 遍历备份树收集文件，相对路径以备份目录为根；不剪枝（备份里
	// 的内容都是当初有意留下的）。~/ 前缀是家目录文件的约定路径
	//（LegacyTrellisCleanup 的 ~/AGENTS.md），展开到真实家目录回拷。
	files := collectFilesWith(backupDir, backupDir, func(string) bool { return false })
	sort.Strings(files)
	for _, abs := range files {
		rel, err := filepath.Rel(backupDir, abs)
		if err != nil {
			continue
		}
		posixRel := filepath.ToSlash(rel)
		if dryRun {
			res.Restored = append(res.Restored, posixRel)
			continue
		}
		var dst string
		if strings.HasPrefix(posixRel, BackupHomePrefix) {
			home, herr := os.UserHomeDir()
			if herr != nil {
				res.Failed = append(res.Failed, posixRel+": 取不到家目录: "+herr.Error())
				continue
			}
			dst = filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(posixRel, BackupHomePrefix)))
		} else {
			dst = filepath.Join(root, filepath.FromSlash(rel))
		}
		if err := copyFileToBackup(abs, dst); err != nil {
			res.Failed = append(res.Failed, posixRel+": "+err.Error())
			continue
		}
		res.Restored = append(res.Restored, posixRel)
	}
	// 移除面 = 脚手架清单 + import 装配产物清单（AssembledManifestUndo
	// 做路径闸门与受管面前缀校验）。读取在前——.state/ 本身就在下面
	// 的移除清单里，先读后删顺序不能反。
	undo := restoreScaffoldUndo
	if manifest := AssembledManifestUndo(root); len(manifest) > 0 {
		undo = append(append([]string{}, restoreScaffoldUndo...), manifest...)
	}
	// 旧根迁移备份：整棵 .specrune 都是搬迁产物（除 .backup-* 外），恢复时
	// 应回到「旧根 + 备份目录」形态。逐顶层条目加入移除面；下面循环里
	// 「备份里有 → 不删」的判据会把合并场景下本来就存在的条目保住。
	if isLegacyBackup(backupDir) {
		undo = append(undo, legacyMigratedUndo(root)...)
	}
	for _, rel := range undo {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(filepath.Join(backupDir, filepath.FromSlash(rel))); err == nil {
			continue // 备份里有 → 已被回拷覆盖，不删
		}
		if _, err := os.Lstat(abs); err != nil {
			continue // 现场也没有（从未补缺/已移除）
		}
		// settings.json 是混合所有权：装配清单只记「我们动过它」，整删会
		// 把用户导入后自己加的键一并带走。改走条目级擦除——只剥本工具
		// 写的 hook 条目与 env，剥到全空才删文件。
		if rel == ccplatform.SettingsPath {
			if dryRun {
				res.Removed = append(res.Removed, rel+"（条目擦除，其余键保留）")
				continue
			}
			scrubbed, serr := scrubClaudeSettingsFile(abs)
			if serr != nil {
				res.Failed = append(res.Failed, filepath.ToSlash(rel)+": "+serr.Error())
				continue
			}
			if scrubbed {
				res.Removed = append(res.Removed, filepath.ToSlash(rel))
			}
			continue
		}
		if dryRun {
			res.Removed = append(res.Removed, filepath.ToSlash(rel))
			continue
		}
		if err := os.RemoveAll(abs); err != nil {
			res.Failed = append(res.Failed, filepath.ToSlash(rel)+": 移除失败: "+err.Error())
			continue
		}
		res.Removed = append(res.Removed, filepath.ToSlash(rel))
	}
	return res, nil
}

// isLegacyBackup 判断备份是否来自旧根（`.trellis`）结构化搬迁：备份里含
// `.trellis/` 目录树。旧根的备份会随搬迁落到 `.specrune/.backup-import-<ts>`，
// 但内容路径仍是 `.trellis/...`。
func isLegacyBackup(backupDir string) bool {
	info, err := os.Stat(filepath.Join(backupDir, LegacyDirWorkflow))
	return err == nil && info.IsDir()
}

// legacyMigratedUndo 返回旧根搬迁备份恢复时的移除面：`.specrune/` 下全部
// 顶层条目（除 `.backup-*`）。调用方循环里「备份里有 → 不删」的判据会把
// 迁移前就存在、已被回拷的条目保住。
func legacyMigratedUndo(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, DirWorkflow))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".backup-") {
			continue // 备份目录本体：恢复的锚点，绝不删
		}
		out = append(out, DirWorkflow+"/"+name)
	}
	return out
}

// 擦除：只剥本工具写的 hook 条目与 env（ScrubClaudeSettings），剥到全空
// 才删文件；没有本工具痕迹时一字不动。返回「文件是否被改动/删除」。
func scrubClaudeSettingsFile(abs string) (bool, error) {
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false, err
	}
	res := ScrubClaudeSettings(string(raw))
	if res.FullyEmpty {
		return true, os.Remove(abs)
	}
	if res.Content == string(raw) {
		return false, nil
	}
	if err := WriteFileAtomic(abs, []byte(res.Content), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
