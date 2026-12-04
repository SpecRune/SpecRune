package specrune

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// updater.go 实现 `specrune update` 的三向合并：清单哈希是 base、磁盘是 ours、模板是
// theirs，据此区分「没变 / 模板升级 / 用户改过 / 用户删除」四种情形。没有 base 时一律
// 按「用户改过」处理——不知道原始内容就不该覆盖。

// ChangeStatus 是一个文件在本次 update 中的分类。
type ChangeStatus string

const (
	// ChangeNew 表示磁盘上没有、清单里也没有——新文件。
	ChangeNew ChangeStatus = "new"
	// ChangeUnchanged 表示磁盘内容与模板逐字节相同。
	ChangeUnchanged ChangeStatus = "unchanged"
	// ChangeAutoUpdate 表示模板升级了、用户没改过。
	ChangeAutoUpdate ChangeStatus = "auto-update"
	// ChangeConflict 表示用户改过，需要决策。
	ChangeConflict ChangeStatus = "conflict"
	// ChangeUserDeleted 表示清单里有、磁盘上没了。
	ChangeUserDeleted ChangeStatus = "user-deleted"
	// ChangeNoLongerDistributed 表示清单里有、但本次模板集合里没有。
	//
	// 这个状态只陈述清单事实：清单里的一条可能是本工具写过、后来停分发的文件，也可能是
	// InitializeHashes 对 `.specrune/` 无差别递归扫描扫进去的、工具从没写过的文件。
	// 两种来源的对外文案都不能说「本工具曾分发过」。
	ChangeNoLongerDistributed ChangeStatus = "no-longer-distributed"
)

// FileChange 是一个文件的变更描述。
type FileChange struct {
	// RelativePath 是仓库内 POSIX 相对路径。
	RelativePath string
	// AbsPath 是绝对路径。
	AbsPath string
	// NewContent 是模板内容。
	NewContent string
	Status     ChangeStatus
}

// ChangeAnalysis 是一次完整分析的分类结果。
type ChangeAnalysis struct {
	New         []FileChange
	Unchanged   []FileChange
	AutoUpdate  []FileChange
	Conflict    []FileChange
	UserDeleted []FileChange
	// NoLongerDistributed 是「清单有、模板集没有」的差集：本工具写过的文件，当前版本
	// 不再分发。它是唯一一个不来自模板集合的桶；不报的话这些路径对 update 彻底隐形。
	NoLongerDistributed []FileChange
	// Protected 是被明确保护、永不被覆盖的用户数据路径。
	Protected []string
}

// AnalyzeChanges 对比磁盘与模板，产出分类。
//
// skipPaths 是 `update.skip` 列表：调用方已用它过滤过 templates，而差集报告需要它来区分
// 「被 skip 排除」与「不再分发」——两者在 templates 里长得一模一样。
func AnalyzeChanges(cwd string, hashes TemplateHashes, templates map[string]string, skipPaths []string) (*ChangeAnalysis, error) {
	return analyzeChanges(cwd, hashes, true, templates, skipPaths)
}

// AnalyzeChangesUnverified 是「清单不可信」形态的分析。
//
// 与 AnalyzeChanges 的唯一区别：磁盘上缺失的路径一律判 New（补齐），不产生
// ChangeUserDeleted。理由见 req:core/storage-guidelines#manifest-read-states：
// 「清单登记过、磁盘没了」这个结论需要清单作证据，清单不可用时没有证据，把缺失
// 读成用户删除就是本缺陷反向的另一半。
func AnalyzeChangesUnverified(cwd string, hashes TemplateHashes, templates map[string]string, skipPaths []string) (*ChangeAnalysis, error) {
	return analyzeChanges(cwd, hashes, false, templates, skipPaths)
}

func analyzeChanges(cwd string, hashes TemplateHashes, trustManifest bool, templates map[string]string, skipPaths []string) (*ChangeAnalysis, error) {
	result := &ChangeAnalysis{Protected: append([]string(nil), ProtectedPaths...)}

	paths := make([]string, 0, len(templates))
	for p := range templates {
		paths = append(paths, p)
	}
	sortPosixPaths(paths)

	for _, relativePath := range paths {
		newContent := templates[relativePath]
		absPath := filepath.Join(cwd, filepath.FromSlash(relativePath))
		change := FileChange{
			RelativePath: relativePath,
			AbsPath:      absPath,
			NewContent:   newContent,
			Status:       ChangeNew,
		}

		raw, err := os.ReadFile(absPath)
		if err != nil {
			if os.IsNotExist(err) {
				if trustManifest && hashes[relativePath] != "" {
					// 我们装过、用户删了。重建等于把用户明确表达过的意图再抹掉一次。
					change.Status = ChangeUserDeleted
					result.UserDeleted = append(result.UserDeleted, change)
				} else {
					result.New = append(result.New, change)
				}
				continue
			}
			return nil, fmt.Errorf("读取 %s 失败: %w", relativePath, err)
		}

		existing := string(raw)
		if existing == newContent {
			change.Status = ChangeUnchanged
			result.Unchanged = append(result.Unchanged, change)
			continue
		}

		stored := hashes[relativePath]
		current := ComputeHash(existing)
		if stored != "" && stored == current {
			// 清单哈希对得上 → 磁盘就是我们上次写出的内容 → 差异只可能来自模板升级。
			change.Status = ChangeAutoUpdate
			result.AutoUpdate = append(result.AutoUpdate, change)
			continue
		}
		change.Status = ChangeConflict
		result.Conflict = append(result.Conflict, change)
	}

	result.NoLongerDistributed = collectUndistributed(cwd, hashes, templates, skipPaths)

	return result, nil
}

// collectUndistributed 找出「清单有、模板集没有」的差集并报告。
//
// 这个方向必须单独算：AnalyzeChanges 的分类循环遍历 templates 的 key，而被删掉的模板
// 文件不在 templates 里，于是它的清单条目既走不到 user-deleted 分支，也不会被任何一桶
// 收下——它对 update 完全隐形。
//
// 排除三类不是孤儿的差集条目，否则报告会变成噪声：
//
//  1. update.skip 覆盖的路径：「被 skip」与「不再分发」在此长得一模一样。
//  2. 尚未执行的迁移的源路径（与剪枝保留规则读同一份来源）：源本来就不在当前模板集里，
//     报它等于叫用户删除一次 update 马上要搬走的文件。迁移的 `To` 绝不排除——搬完之后
//     它就是受管文件的当前落位，不在模板集里就说明确实已停分发，必须报出来。
//  3. 受保护路径与刻意不进清单的路径：它们按定义不是本工具分发的资产。
//
// 只报告，不自动清理：清单是所有权记录，删一条等于宣称「这个文件我们不再负责」，而
// orphan 文件可能仍在磁盘上、且可能已被用户改过。自动删条目会让 uninstall 漏删它，自动
// 删文件则可能删掉用户的东西，两者都不可逆。
func collectUndistributed(cwd string, hashes TemplateHashes, templates map[string]string, skipPaths []string) []FileChange {
	migrationRoots := pendingMigrationManifestRoots(cwd)

	keys := make([]string, 0, len(hashes))
	for k := range hashes {
		keys = append(keys, k)
	}
	sortPosixPaths(keys)

	var out []FileChange
	for _, key := range keys {
		if _, stillDistributed := templates[key]; stillDistributed {
			continue
		}
		if pathSkipped(key, skipPaths) {
			continue
		}
		if pathUnderAnyRoot(key, migrationRoots) {
			continue
		}
		if IsProtectedPath(key) || ShouldExcludeFromHash(key) {
			continue
		}
		out = append(out, FileChange{
			RelativePath: key,
			AbsPath:      filepath.Join(cwd, filepath.FromSlash(key)),
			// NewContent 刻意留空：这个路径没有当前版本的内容可写。留空让
			// 「拿不到内容」在类型上就是显式的，调用方无法误把它当模板写出去。
			Status: ChangeNoLongerDistributed,
		})
	}
	return out
}

// CollectUnchangedFileHashRepairs 找出「文件已经是模板、但清单条目错或缺失」的路径。
//
// 只有这里能修：这类文件落在 unchanged，而写回清单只从 new / auto-update / 被覆盖的
// conflict 里取条目，于是错条目旁边的正确文件会被每一次 update 跳过。
//
// 不可能误伤用户改动：进 unchanged 意味着磁盘内容逐字节等于模板，写进去的值就是正确
// 清单该有的值；真正被改过的文件落到 conflict，不会被这个函数看到。
func CollectUnchangedFileHashRepairs(changes *ChangeAnalysis, hashes TemplateHashes) map[string]string {
	files := map[string]string{}
	for _, file := range changes.Unchanged {
		key := toPosixPath(file.RelativePath)
		recorded, ok := hashes[key]
		if !ok {
			// 缺失条目只在「清单本该记录这个路径」时才算遗漏。
			// ShouldExcludeFromHash 里的路径是刻意不记的，把它们补进来会让
			// 这份清单和 initializeHashes 对「到底记什么」产生分歧。
			if !ShouldExcludeFromHash(key) {
				files[key] = file.NewContent
			}
			continue
		}
		// 已经存在但值不对的条目一律修复，无论路径：一个错值比缺失更糟——
		// 它会被读成「用户改过这个文件」。
		if recorded != ComputeHash(file.NewContent) {
			files[key] = file.NewContent
		}
	}
	return files
}

// configLineIter 逐行遍历 YAML 正文，产出原始行与去掉行尾空白的行。
//
// 刻意不在这里跳过空行：ExtractUserConfigBlocks 把段落内的空行当内容保留（跳掉会改变
// 用户段落落盘后的形态），过滤与否是各扫描器自己的语义判断。
//
// 回调返回 false 即提前结束。
func configLineIter(content string, fn func(line, trimmed string) bool) {
	for line := range strings.SplitSeq(content, "\n") {
		if !fn(line, strings.TrimRight(line, " \t\r")) {
			return
		}
	}
}

// LoadUpdateSkipPaths 从 `.specrune/config.yaml` 读出 update.skip 列表。
//
// 用正则行扫描而不是 ParseYAMLSubset，理由是容错：通用解析器对多行标量、制表符缩进、
// 映射锚点、merge key 会整份报错，对标量锚点别名 `a: &x 1` / `b: *x` 更糟——不报错，
// 而是把 `&x 1` 与 `*x` 当字面量读进结果。
//
// 本函数没有错误返回：读失败就是列表变空，而 update 随后会去覆盖用户明确声明过不动的
// 路径。把一次读失败换成一次越权覆盖是不可接受的，所以这里不能改成会失败的解析器。
//
// 分工：ParseYAMLSubset 负责取值；行扫描器负责定位与搬运——update.skip 只要列表项，
// ExtractUserConfigBlocks 更要保留用户原文（缩进与注释），解析成 map[string]any 之后
// 两者都拿不回来。
func LoadUpdateSkipPaths(cwd string) []string {
	raw, err := os.ReadFile(filepath.Join(cwd, DirWorkflow, FileConfig))
	if err != nil {
		return nil
	}
	var out []string
	inUpdate, inSkip := false, false
	configLineIter(string(raw), func(_, trimmed string) bool {
		switch {
		case updateSectionRe.MatchString(trimmed):
			inUpdate, inSkip = true, false
			return true
		case inUpdate && skipKeyRe.MatchString(trimmed):
			inSkip = true
			return true
		}

		if inSkip {
			if m := skipItemRe.FindStringSubmatch(trimmed); m != nil {
				out = append(out, strings.Trim(strings.Trim(m[1], " \t"), "'\""))
				return true
			}
			// 非空、非注释、也不是列表项 → 已经离开 skip 段。
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				inSkip, inUpdate = false, false
			}
		}
		if inUpdate && trimmed != "" && !strings.HasPrefix(trimmed, " ") && !strings.HasPrefix(trimmed, "#") {
			inUpdate, inSkip = false, false
		}
		return true
	})
	return out
}

var (
	updateSectionRe = regexp.MustCompile(`^update:\s*$`)
	skipKeyRe       = regexp.MustCompile(`^\s+skip:\s*$`)
	skipItemRe      = regexp.MustCompile(`^\s+-\s+(.+)$`)
)

// pathSkipped 判断一个路径是否被 skip 列表覆盖（列表项可以是目录前缀）。
func pathSkipped(posixPath string, skipPaths []string) bool {
	for _, skip := range skipPaths {
		if posixPath == skip || strings.HasPrefix(posixPath, strings.TrimSuffix(skip, "/")+"/") {
			return true
		}
	}
	return false
}

// ApplyUpdateSkip 从模板集合里剔除 update.skip 覆盖的路径。
func ApplyUpdateSkip(templates map[string]string, skipPaths []string) map[string]string {
	if len(skipPaths) == 0 {
		return templates
	}
	out := map[string]string{}
	for p, c := range templates {
		if pathSkipped(p, skipPaths) {
			continue
		}
		out[p] = c
	}
	return out
}

// BackupExcludePatterns 是备份时不收的路径片段：上一次的备份（`.backup-`）、用户数据
// （workspace / tasks / spec）、以及平台为并行会话建的整份工作树拷贝（worktrees）。
var BackupExcludePatterns = []string{
	".backup-",
	"/node_modules",
	"/workspace/",
	"/tasks/",
	"/spec/",
	"/backlog/",
	"/agent-traces/",
	"/worktrees/",
	"/worktree/",
}

// ShouldExcludeFromBackup 判断路径是否不进备份。
//
// 先把 `\` 归一成 `/`：Windows 上 filepath.Rel 返回反斜杠路径，而这里的模式都以 `/`
// 开头，少了归一化就一个都不会命中，扫描会 descend 进平台 worktree（整份嵌套仓库）。
func ShouldExcludeFromBackup(relativePath string) bool {
	normalized := strings.ReplaceAll(relativePath, "\\", "/")
	for _, pattern := range BackupExcludePatterns {
		if strings.Contains(normalized, pattern) {
			return true
		}
	}
	return false
}

// CreateBackup 建立一次全量快照备份，返回备份目录（无内容时返回空串）。
func CreateBackup(cwd string) (string, error) {
	timestamp := time.Now().UTC().Format("2006-01-02T15-04-05")
	backupDir := filepath.Join(cwd, DirWorkflow, ".backup-"+timestamp)

	var collected []string
	for _, dir := range AllManagedDirs() {
		abs := filepath.Join(cwd, filepath.FromSlash(dir))
		collected = append(collected, collectBackupFiles(abs, cwd)...)
	}
	for _, rel := range []string{".gitattributes"} {
		abs := filepath.Join(cwd, filepath.FromSlash(rel))
		if info, err := os.Stat(abs); err == nil && info.Mode().IsRegular() {
			collected = append(collected, abs)
		}
	}

	written := 0
	for _, abs := range collected {
		rel, err := filepath.Rel(cwd, abs)
		if err != nil || ShouldExcludeFromBackup(rel) {
			continue
		}
		if err := copyFileToBackup(abs, filepath.Join(backupDir, rel)); err != nil {
			continue
		}
		written++
	}
	if written == 0 {
		return "", nil
	}
	return backupDir, nil
}

func collectBackupFiles(root, cwd string) []string {
	return collectFilesWith(root, cwd, ShouldExcludeFromBackup)
}

// collectFilesWith 是备份扫描的公共内核；excluded 决定目录剪枝，update 与 import 两套
// 排除清单共用同一扫描器。
func collectFilesWith(root, cwd string, excluded func(string) bool) []string {
	info, err := os.Stat(root)
	if err != nil {
		return nil
	}
	if info.Mode().IsRegular() {
		return []string{root}
	}
	if !info.IsDir() {
		return nil
	}
	var out []string
	stack := []string{root}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(current)
		if err != nil {
			continue
		}
		for _, e := range entries {
			full := filepath.Join(current, e.Name())
			rel, rerr := filepath.Rel(cwd, full)
			// 绝不跟随符号链接 / Windows 目录联接：一个指向祖先的联接会让
			// 这个扫描永远循环下去。
			if e.Type()&os.ModeSymlink != 0 {
				continue
			}
			if e.IsDir() {
				if rerr == nil && !excluded(rel) {
					stack = append(stack, full)
				}
				continue
			}
			if e.Type().IsRegular() {
				out = append(out, full)
			}
		}
	}
	return out
}

func copyFileToBackup(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0o644)
}

// ClassifiedMigrations 是迁移分类。
type ClassifiedMigrations struct {
	// Auto 可以安全自动执行。
	Auto []MigrationItem
	// Confirm 需要用户确认（文件被改过）。
	Confirm []MigrationItem
	// DropSource 目标已存在且源是可安全丢弃的旧副本：只删源，不碰目标。
	DropSource []MigrationItem
	// Conflict 源与目标都存在且目标含用户内容。
	Conflict []MigrationItem
	// Skip 找不到、受保护、或不是本工具创建的。
	Skip []MigrationItem
}

// MigrationAction 是用户对单条确认迁移的选择。
type MigrationAction string

const (
	// MigrationActionBackupRename 先留一份 .backup 再执行（默认、最安全）。
	MigrationActionBackupRename MigrationAction = "backup-rename"
	// MigrationActionProceed 直接执行。
	MigrationActionProceed MigrationAction = "proceed"
	// MigrationActionSkip 跳过。
	MigrationActionSkip MigrationAction = "skip"
)

// MigrationResult 是迁移执行计数。
type MigrationResult struct {
	Renamed   int
	Deleted   int
	Dropped   int
	Skipped   int
	Conflicts int
}

// ClassifyMigrations 按磁盘状态给迁移分类。
func ClassifyMigrations(migrations []MigrationItem, cwd string, hashes TemplateHashes, templates map[string]string) *ClassifiedMigrations {
	result := &ClassifiedMigrations{}
	for _, item := range migrations {
		if item.Type == MigrationSafeFileDelete {
			continue // 单独处理
		}
		// 永不从受保护路径迁出——那是用户数据。
		if IsProtectedPath(item.From) {
			result.Skip = append(result.Skip, item)
			continue
		}
		// rename / rename-dir 允许迁入受保护路径（历史上确有重命名到
		// workspace 的迁移），其它类型不允许。
		if item.To != "" && IsProtectedPath(item.To) &&
			item.Type != MigrationRename && item.Type != MigrationRenameDir {
			result.Skip = append(result.Skip, item)
			continue
		}

		oldAbs := filepath.Join(cwd, filepath.FromSlash(item.From))
		oldInfo, err := lstatIfPresent(oldAbs)
		if err != nil || oldInfo == nil {
			result.Skip = append(result.Skip, item)
			continue
		}

		switch item.Type {
		case MigrationRename:
			newInfo, _ := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
			if newInfo != nil {
				// 文件级迁移的源必须是普通文件。目录会让 IsTemplateModified 的
				// ReadFile 失败并被当成「未改动」，随后 DropSource 的 RemoveAll
				// 会连目录里的用户内容一起删掉。特殊文件同样没有可验证的内容。
				if !oldInfo.Mode().IsRegular() {
					result.Conflict = append(result.Conflict, item)
					continue
				}
				// 目标存在时不再搬源覆盖目标：源是未改动的旧副本就只清掉源。
				// 受管目标（.agents / .specrune）要求内容等于当前模板，防止把
				// 用户改过的目标当成模板升级；历史宿主根（.opencode / .pi /
				// .claude）的命令与 agent 文件已不由 CLI 分发，模板集合里没有
				// 它们，无法判定「改没改」——DropSource 本来就不碰目标，按外部
				// 文件保留即可。
				targetSafe := !IsManagedPath(item.To) || fileSafeToReplace(cwd, item.To, templates)
				if targetSafe && fileSourceSafeToDrop(cwd, item.From, hashes) {
					result.DropSource = append(result.DropSource, item)
				} else {
					result.Conflict = append(result.Conflict, item)
				}
				continue
			}
			if IsTemplateModified(cwd, item.From, hashes) {
				result.Confirm = append(result.Confirm, item)
			} else {
				result.Auto = append(result.Auto, item)
			}

		case MigrationRenameDir:
			newInfo, _ := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
			if newInfo != nil {
				// DropSource 只删源、不碰目标，所以源必须证明可安全丢弃；目标侧
				// 只要不是受管路径（.pi / .claude 等历史宿主根），本工具本就无权
				// 判定其内容，保留即可。受管目标（.agents/skills）要求内容等于
				// 当前模板或清单记过且未改动，否则留给用户合并。
				targetSafe := !IsManagedPath(item.To) ||
					dirMatchesCurrentTemplates(cwd, item.To, templates) ||
					dirSafeToReplace(cwd, item.To, hashes, templates)
				if targetSafe && dirSafeToReplace(cwd, item.From, hashes, templates) {
					result.DropSource = append(result.DropSource, item)
				} else {
					result.Conflict = append(result.Conflict, item)
				}
				continue
			}
			// 目标不存在时，只有清单里记过这个目录下的文件，才说明目录是我们建的；
			// 否则它可能是用户自己的同名目录，搬走等于从编辑器底下抽走配置。
			if dirHasManifestEntries(item.From, hashes) {
				result.Auto = append(result.Auto, item)
			} else {
				result.Skip = append(result.Skip, item)
			}

		case MigrationDelete:
			if IsTemplateModified(cwd, item.From, hashes) {
				result.Confirm = append(result.Confirm, item)
			} else {
				result.Auto = append(result.Auto, item)
			}
		}
	}
	return result
}

// dirHasManifestEntries 判断清单是否记录过某目录下的文件。
func dirHasManifestEntries(dirRelativePath string, hashes TemplateHashes) bool {
	prefix := strings.TrimSuffix(dirRelativePath, "/") + "/"
	for key := range hashes {
		if key == dirRelativePath || strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// fileSourceSafeToDrop 判断文件级迁移的源是否可安全丢弃：内容必须读得到，且清单
// 记过同一份内容。不能直接用 IsTemplateModified：它在 ReadFile 失败时返回 false
// （不是「已改动」），而这里的结论会被 os.RemoveAll 消费——一个读不到内容的
// 用户文件（权限、占用）会被当成未改动的旧副本删掉。
func fileSourceSafeToDrop(cwd, relativePath string, hashes TemplateHashes) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(relativePath))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	posixKey := toPosixPath(relativePath)
	stored := hashes[posixKey]
	if stored == "" {
		stored = hashes[relativePath]
	}
	return stored != "" && ComputeHash(string(raw)) == stored
}

func fileSafeToReplace(cwd, relativePath string, templates map[string]string) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(relativePath))
	if info, err := lstatIfPresent(abs); err != nil || info == nil {
		return true
	}
	template, ok := templates[relativePath]
	if !ok {
		return false
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	return string(raw) == template
}

// dirSafeToReplace 判断一个目录里是否只有未改动的模板文件。
//
// 这个结论会被 os.RemoveAll 直接消费，所以判据不能套用备份排除清单：备份可以跳过
// `.backup-` / node_modules 这类目录与符号链接，删除不会——跳过审计的条目同样会被
// 一并删掉。有这类条目时一律按「不安全」处理。
func dirSafeToReplace(cwd, dirRelativePath string, hashes TemplateHashes, templates map[string]string) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(dirRelativePath))
	info, err := lstatIfPresent(abs)
	if err != nil || info == nil {
		return true
	}
	if info.IsDir() && dirHasUnscannedEntries(abs, cwd) {
		return false
	}
	for _, full := range collectBackupFiles(abs, cwd) {
		rel, err := filepath.Rel(cwd, full)
		if err != nil {
			return false
		}
		posix := toPosixPath(rel)
		if template, ok := templates[posix]; ok {
			raw, err := os.ReadFile(full)
			if err == nil && string(raw) == template {
				continue
			}
		}
		if fileSourceSafeToDrop(cwd, posix, hashes) {
			continue
		}
		return false
	}
	return true
}

// dirHasUnscannedEntries 报告目录里是否存在备份扫描会静默跳过、而 RemoveAll 会一并
// 带走的条目：符号链接 / 特殊文件，以及命中 BackupExcludePatterns 的子目录。
func dirHasUnscannedEntries(root, cwd string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return true
	}
	for _, e := range entries {
		full := filepath.Join(root, e.Name())
		if e.IsDir() {
			rel, rerr := filepath.Rel(cwd, full)
			if rerr != nil || ShouldExcludeFromBackup(rel) {
				return true
			}
			if dirHasUnscannedEntries(full, cwd) {
				return true
			}
			continue
		}
		if !e.Type().IsRegular() {
			return true
		}
	}
	return false
}

// SortMigrationsForExecution 排执行顺序：rename-dir 深的先，且整体先于文件级。
// 顺序错了会静默丢东西：先做文件级 rename 再搬目录，那个文件已经不在源目录里了。
func SortMigrationsForExecution(migrations []MigrationItem) []MigrationItem {
	out := append([]MigrationItem(nil), migrations...)
	depth := func(m MigrationItem) int { return strings.Count(m.From, "/") }
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		aDir := a.Type == MigrationRenameDir
		bDir := b.Type == MigrationRenameDir
		switch {
		case aDir && bDir:
			// 深的先：先搬子目录，父目录才可能变空、才能被搬。
			return depth(a) > depth(b)
		case aDir:
			// 目录级先于文件级。
			return true
		default:
			return false
		}
	})
	return out
}

// SafeFileDelete 是一项 safe-file-delete 的分类结果。
type SafeFileDelete struct {
	Item   MigrationItem
	Action string // delete | skip-missing | skip-modified | skip-protected | skip-update-skip
}

// ClassifySafeFileDeletes 给 safe-file-delete 分类。
//
// 安全性完全由哈希白名单保证：内容必须逐字节命中某个已知的历史模板值，才允许
// 删除。用户改过的文件哈希必然不同，于是自动留下。它的安全也因此不依赖任何
// 开关——靠「记得加开关」来保证安全，等于没有保证。
func ClassifySafeFileDeletes(migrations []MigrationItem, cwd string, skipPaths []string, currentTemplatePaths map[string]bool, bypassUpdateSkip bool) []SafeFileDelete {
	var out []SafeFileDelete
	for _, item := range migrations {
		if item.Type != MigrationSafeFileDelete {
			continue
		}
		// 当前模板仍然拥有这个路径时不删：历史迁移是永久加载的，而某个后续
		// 版本可能有意恢复了这条路径。
		if currentTemplatePaths[item.From] {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(item.From))

		info, err := lstatIfPresent(abs)
		if err != nil || info == nil {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-missing"})
			continue
		}
		if IsProtectedPath(item.From) {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-protected"})
			continue
		}
		if !bypassUpdateSkip && pathSkipped(item.From, skipPaths) {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-update-skip"})
			continue
		}
		if len(item.AllowedHashes) == 0 {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-modified"})
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-missing"})
			continue
		}
		hash := ComputeHash(string(raw))
		matched := slices.Contains(item.AllowedHashes, hash)
		if matched {
			out = append(out, SafeFileDelete{Item: item, Action: "delete"})
		} else {
			out = append(out, SafeFileDelete{Item: item, Action: "skip-modified"})
		}
	}
	return out
}

// ExecuteSafeFileDeletes 执行安全删除，返回删除数量。
func ExecuteSafeFileDeletes(classified []SafeFileDelete, cwd string) int {
	deleted := 0
	for _, c := range classified {
		if c.Action != "delete" {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(c.Item.From))
		if err := os.Remove(abs); err != nil {
			// 分类与执行之间文件可能已经被删掉；不因此中断整条 update。
			continue
		}
		_ = RemoveHash(cwd, c.Item.From)
		CleanupEmptyDirs(cwd, path.Dir(c.Item.From))
		deleted++
	}
	return deleted
}

// renameDirRewrite 记录一次已执行的 rename-dir 搬迁，供后续迁移项重写路径。
// from / to 都是带结尾 `/` 的目录前缀。
type renameDirRewrite struct {
	from string
	to   string
}

// dirPrefix 把目录路径规整成带结尾 `/` 的前缀。
func dirPrefix(relativeDir string) string {
	return strings.TrimSuffix(relativeDir, "/") + "/"
}

// rewriteMigrationPath 按已执行的 rename-dir 依次重写路径前缀。
//
// 必须**依次**应用而不是取第一条命中：A→B→C 的链式搬迁里，原本位于 A 下的项先被
// 改写成 B/...，再被改写成 C/...；只应用一条会把它指向一个已经被搬走的中间路径。
func rewriteMigrationPath(p string, rewrites []renameDirRewrite) string {
	for _, rw := range rewrites {
		if after, ok := strings.CutPrefix(p, rw.from); ok {
			p = rw.to + after
		}
	}
	return p
}

// remapMigrationItem 对迁移项的 From / To 应用已执行的 rename-dir 前缀重写。
// 重写只对后续项生效，已执行项保持原样。
func remapMigrationItem(item MigrationItem, rewrites []renameDirRewrite) MigrationItem {
	if len(rewrites) == 0 {
		return item
	}
	item.From = rewriteMigrationPath(item.From, rewrites)
	if item.To != "" {
		item.To = rewriteMigrationPath(item.To, rewrites)
	}
	return item
}

// migrationSourceExists 判断迁移项的源是否还在。
//
// 执行前的存在性检查不是可有可无的防御：同一批里祖先 rename-dir 先把源目录搬走，
// 后代项再按旧路径执行就会 ENOENT 并中断整条 update；「删源保目标」分支也会让
// 后代项失效。两种情况都必须按跳过处理。
func migrationSourceExists(cwd, relativePath string) (bool, error) {
	info, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(relativePath)))
	if err != nil {
		return false, err
	}
	return info != nil, nil
}

// ExecuteMigrations 执行已分类的迁移。confirm 项由 resolve 决定；resolve 为 nil 时一律
// 跳过（引擎本身不做交互）。
//
// rename-dir 成功后把「旧前缀 → 新前缀」记进重写列表：同一批里祖先目录先搬走，
// 后代项仍按旧路径执行会 ENOENT 中断 update，按执行顺序重写后指向新根。
func ExecuteMigrations(classified *ClassifiedMigrations, cwd string, templates map[string]string,
	resolve func(MigrationItem) MigrationAction) (MigrationResult, error) {

	result := MigrationResult{Conflicts: len(classified.Conflict)}

	var rewrites []renameDirRewrite

	// DropSource 先处理：只删源（文件或目录）与源前缀下的清单键，目标内容一个字不动。
	// 放在 rename-dir 之前，源仍在原路径上，不需要参与后续的前缀重写。
	for _, item := range classified.DropSource {
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		if err := dropMigrationSource(cwd, item); err != nil {
			return result, err
		}
		result.Dropped++
	}

	for _, item := range SortMigrationsForExecution(classified.Auto) {
		item = remapMigrationItem(item, rewrites)
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		switch item.Type {
		case MigrationRename:
			if err := applyRename(cwd, item, MigrationActionProceed); err != nil {
				return result, err
			}
			result.Renamed++
		case MigrationRenameDir:
			moved, err := applyRenameDir(cwd, item, templates)
			if err != nil {
				return result, err
			}
			if moved {
				rewrites = append(rewrites, renameDirRewrite{
					from: dirPrefix(item.From),
					to:   dirPrefix(item.To),
				})
			}
			result.Renamed++
		case MigrationDelete:
			if err := applyDelete(cwd, item, MigrationActionProceed); err != nil {
				return result, err
			}
			result.Deleted++
		}
	}

	for _, item := range classified.Confirm {
		item = remapMigrationItem(item, rewrites)
		exists, err := migrationSourceExists(cwd, item.From)
		if err != nil {
			return result, err
		}
		if !exists {
			result.Skipped++
			continue
		}
		action := MigrationActionSkip
		if resolve != nil {
			action = resolve(item)
		}
		if action == MigrationActionSkip {
			result.Skipped++
			continue
		}
		switch item.Type {
		case MigrationRename:
			if err := applyRename(cwd, item, action); err != nil {
				return result, err
			}
			result.Renamed++
		case MigrationDelete:
			if err := applyDelete(cwd, item, action); err != nil {
				return result, err
			}
			result.Deleted++
		}
	}

	result.Skipped += len(classified.Skip)
	return result, nil
}

func applyRename(cwd string, item MigrationItem, action MigrationAction) error {
	oldPath := filepath.Join(cwd, filepath.FromSlash(item.From))
	newPath := filepath.Join(cwd, filepath.FromSlash(item.To))
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return err
	}
	if action == MigrationActionBackupRename {
		raw, err := os.ReadFile(oldPath)
		if err != nil {
			return err
		}
		// 就地留一份 .backup：用户要拿自己改过的地方和模板对照时，比翻 .specrune/.backup-*/ 方便。
		if err := os.WriteFile(newPath+".backup", raw, 0o644); err != nil {
			return err
		}
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	if err := RenameHash(cwd, item.From, item.To); err != nil {
		return err
	}
	if strings.HasSuffix(item.To, ".sh") || strings.HasSuffix(item.To, ".py") {
		_ = os.Chmod(newPath, 0o755)
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// applyRenameDir 搬整个目录，返回 moved 表示源是否真的被搬到了目标。
//
// 「目标已持有当前模板 → 删源保目标」分支返回 false：源已删除，没有新的根可供
// 后续项重映射；走搬目录分支返回 true，调用方据此追加前缀重写。
func applyRenameDir(cwd string, item MigrationItem, templates map[string]string) (bool, error) {
	oldPath := filepath.Join(cwd, filepath.FromSlash(item.From))
	newPath := filepath.Join(cwd, filepath.FromSlash(item.To))
	oldPrefix := dirPrefix(item.From)
	newPrefix := dirPrefix(item.To)

	if info, _ := lstatIfPresent(newPath); info != nil {
		// 目标已持有当前版本的规范内容时，把源搬进去是覆盖好内容。删源必须再加一道闸：
		// 只有源可安全丢弃（每个文件逐字节等于模板、或在清单里记过且未被改动）时才删。
		// 分类阶段只检查了目标（dirSafeToReplace(To)），够不着源这一侧。
		//
		// 清单里一条源条目都没有时（清单丢失、极旧安装）不删：无从证明源是未改动的旧
		// 渲染副本，静默删除可能丢用户内容。退回保守路径把源搬进目标，后续 update 会以
		// Conflict 显式提示。目标已存在时分类不要求源有清单条目，该分支可达。
		hashes := LoadHashes(cwd)
		if dirMatchesCurrentTemplates(cwd, item.To, templates) &&
			dirSafeToReplace(cwd, item.From, hashes, templates) {
			if err := os.RemoveAll(oldPath); err != nil {
				return false, err
			}
			for k := range hashes {
				if strings.HasPrefix(k, oldPrefix) {
					delete(hashes, k)
				}
			}
			return false, SaveHashes(cwd, hashes)
		}
		if err := os.RemoveAll(newPath); err != nil {
			return false, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return false, err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return false, err
	}

	hashes := LoadHashes(cwd)
	updated := TemplateHashes{}
	for k, v := range hashes {
		switch {
		case strings.HasPrefix(k, oldPrefix):
			updated[newPrefix+strings.TrimPrefix(k, oldPrefix)] = v
		case strings.HasPrefix(k, newPrefix):
			// 被覆盖掉的目标的旧条目不要留，它会被源的重命名条目取代。
			continue
		default:
			updated[k] = v
		}
	}
	return true, SaveHashes(cwd, updated)
}

// dirMatchesCurrentTemplates 判断目录下每个文件是否逐字节等于当前模板。
//
// templates 为 nil 时表示「没有可用模板集」，返回 false 走保守路径（搬目录）。
func dirMatchesCurrentTemplates(cwd, dirRelativePath string, templates map[string]string) bool {
	if templates == nil {
		return false
	}
	abs := filepath.Join(cwd, filepath.FromSlash(dirRelativePath))
	if info, err := lstatIfPresent(abs); err != nil || info == nil {
		return false
	}
	files := collectBackupFiles(abs, cwd)
	if len(files) == 0 {
		return false
	}
	for _, full := range files {
		rel, err := filepath.Rel(cwd, full)
		if err != nil {
			return false
		}
		posix := toPosixPath(rel)
		template, ok := templates[posix]
		if !ok {
			return false
		}
		raw, err := os.ReadFile(full)
		if err != nil || string(raw) != template {
			return false
		}
	}
	return true
}

func applyDelete(cwd string, item MigrationItem, action MigrationAction) error {
	target := filepath.Join(cwd, filepath.FromSlash(item.From))
	if action == MigrationActionBackupRename {
		raw, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target+".backup", raw, 0o644); err != nil {
			return err
		}
	}
	if err := os.Remove(target); err != nil {
		return err
	}
	if err := RemoveHash(cwd, item.From); err != nil {
		return err
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// dropMigrationSource 清理「目标已存在」时留下的旧副本：源文件或目录连同清单里
// 源前缀下的键一起移除，目标内容不碰。安全前提已由分类阶段证明——只有源未改动
// 才会进入 DropSource。
func dropMigrationSource(cwd string, item MigrationItem) error {
	abs := filepath.Join(cwd, filepath.FromSlash(item.From))
	if err := os.RemoveAll(abs); err != nil {
		return err
	}
	if err := removeManifestKeysUnder(cwd, item.From); err != nil {
		return err
	}
	CleanupEmptyDirs(cwd, path.Dir(item.From))
	return nil
}

// removeManifestKeysUnder 删除清单里与某个文件/目录源对应的键。
// 目录按前缀匹配（与 pendingMigrationManifestRoots 同一放宽尺度），文件走精确匹配。
func removeManifestKeysUnder(cwd, relativePath string) error {
	hashes := LoadHashes(cwd)
	prefix := dirPrefix(relativePath)
	changed := false
	for key := range hashes {
		if key == relativePath || strings.HasPrefix(key, prefix) {
			delete(hashes, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return SaveHashes(cwd, hashes)
}

// CompareVersions 比较两个点分版本号，返回 -1 / 0 / 1。比较规则与上游一致：逐段数值比较，
// 段数不等时缺位按 0，非数字段按字面比较。
func CompareVersions(left, right string) int {
	l := versionSegments(left)
	r := versionSegments(right)
	n := max(len(r), len(l))
	for i := range n {
		lv, rv := 0, 0
		if i < len(l) {
			lv = l[i]
		}
		if i < len(r) {
			rv = r[i]
		}
		if lv != rv {
			if lv < rv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionSegments 把版本串拆成「尽量数值化」的段。
func versionSegments(v string) []int {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" || trimmed == "unknown" {
		return nil
	}
	trimmed = strings.TrimPrefix(trimmed, "v")
	if i := strings.Index(trimmed, "-"); i >= 0 {
		trimmed = trimmed[:i]
	}
	parts := strings.Split(trimmed, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				n = 0
				break
			}
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}

// PreserveExistingConfigSections 把用户在 `.specrune/config.yaml` 里新增的顶层段落追加到
// 模板内容上。
//
// 必须做：init 会往 config.yaml 追加 monorepo 包声明，用户也可能手写 update.skip；整份
// 覆盖会让这些段落消失，而症状很隐蔽（包声明没了，`task create --package api` 只是说包
// 不存在）。
//
// 判据是「顶层键在模板里没出现过」：模板里被注释掉的示例（`# packages:`）不算出现过，
// 因此用户真正启用的那一版会被保留。
func PreserveExistingConfigSections(cwd, template string) string {
	raw, err := os.ReadFile(filepath.Join(cwd, DirWorkflow, FileConfig))
	if err != nil {
		return template
	}
	blocks := ExtractUserConfigBlocks(string(raw), template)
	if strings.TrimSpace(blocks) == "" {
		return template
	}
	separator := "\n"
	if strings.HasSuffix(template, "\n") {
		separator = "\n"
	}
	return strings.TrimRight(template, " \t\r\n") + separator + blocks
}

// MergeConfigForForce 在 `init --force` 时把用户的 `.specrune/config.yaml` 与出厂模板合并。
//
// 方向与 update 的 PreserveExistingConfigSections 相反：config.yaml 是用户数据，磁盘内容
// 逐字保留，只把模板里未注释的顶层键中磁盘缺的那些，连同模板中紧贴其上的连续注释行
// （遇空行停）追加到末尾。注释掉的模板示例是「用户可选启用」，不算模板键。
//
// 文件不存在时返回模板；磁盘内容无法解析时报错且不改动原文件——校验器与 LoadConfig
// 同一套，能通过这里的文件必然能被 LoadConfig 读出来。没有缺键时返回磁盘原字节。
func MergeConfigForForce(cwd, template string) (string, error) {
	path := filepath.Join(cwd, DirWorkflow, FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return template, nil
		}
		return "", fmt.Errorf("读取 %s 失败: %w", path, err)
	}
	existing := string(raw)
	if _, err := ParseYAMLSubset(existing); err != nil {
		return "", fmt.Errorf("解析 %s 失败: %w", path, err)
	}

	present := topLevelKeys(existing)
	var blocks []string
	templateLines := strings.Split(template, "\n")
	for i, line := range templateLines {
		trimmed := strings.TrimRight(line, " \t\r")
		// 只认顶格、未注释的键：缩进的子键不是顶层键，注释掉的示例不算模板键。
		if trimmed == "" || strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, " ") || strings.HasPrefix(trimmed, "\t") ||
			!topLevelKeyRe.MatchString(trimmed) {
			continue
		}
		key := trimmed[:strings.Index(trimmed, ":")]
		if present[key] {
			continue
		}
		// 同一次合并里重复出现的键只搬一次：模板若有重复定义，第二次不再追加。
		present[key] = true
		// 注释回溯：只认紧贴在上方、且上一行是列为模板里未被搬走的键/注释的连续 "#" ——
		// 实用上就用「遇空行或非注释行停」。只可能把注释搬走一次，因为被搬走的键
		// 下次已在 present 里，不会再触发回溯。
		start := i
		for start > 0 {
			prev := strings.TrimRight(templateLines[start-1], " \t\r")
			if prev == "" || !strings.HasPrefix(prev, "#") {
				break
			}
			start--
		}
		block := make([]string, 0, i-start+1)
		for _, l := range templateLines[start : i+1] {
			block = append(block, strings.TrimRight(l, " \t\r"))
		}
		blocks = append(blocks, strings.Join(block, "\n"))
	}
	if len(blocks) == 0 {
		// 缺键一个也没有：返回磁盘原字节（不 TrimRight、不改行尾），
		// 让调用方的 `merged == 磁盘` 判定准确反映「无事可做」。
		return existing, nil
	}

	eol := fileEOL(existing)
	var b strings.Builder
	if prefix := strings.TrimRight(existing, " \t\r\n"); prefix != "" {
		b.WriteString(prefix)
		b.WriteString(eol)
		b.WriteString(eol)
	}
	b.WriteString(strings.Join(blocks, eol+eol))
	b.WriteString(eol)
	return b.String(), nil
}

// topLevelKeyRe 匹配 YAML 顶层键（顶格、以字母或下划线开头）。
var topLevelKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*:`)

// ExtractUserConfigBlocks 抽出磁盘内容里那些模板没有的顶层段落。
func ExtractUserConfigBlocks(diskContent, templateContent string) string {
	templateKeys := topLevelKeys(templateContent)

	var captured []string
	var pending []string // 紧邻的注释行先攒着，只有后面的键确实要保留才一起收
	keepCurrent := false
	flush := func() {
		if keepCurrent {
			captured = append(captured, pending...)
		}
		pending = nil
		keepCurrent = false
	}

	configLineIter(diskContent, func(line, trimmed string) bool {
		if topLevelKeyRe.MatchString(trimmed) {
			flush()
			key := trimmed[:strings.Index(trimmed, ":")]
			keepCurrent = !templateKeys[key]
			pending = []string{}
			if keepCurrent {
				pending = append(pending, trimmed)
			}
			return true
		}
		if trimmed == "" {
			// 空行：段落内的空行保留，段落之间的空行随 flush 一起处理。
			if keepCurrent {
				pending = append(pending, "")
			}
			return true
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if keepCurrent {
				pending = append(pending, trimmed)
			}
			return true
		}
		// 顶格注释：可能是下一个键的说明，攒起来。
		if strings.HasPrefix(trimmed, "#") {
			pending = append(pending, trimmed)
			return true
		}
		return true
	})
	flush()

	return strings.TrimRight(strings.Join(captured, "\n"), "\n") + "\n"
}

func topLevelKeys(content string) map[string]bool {
	out := map[string]bool{}
	configLineIter(content, func(_, trimmed string) bool {
		if topLevelKeyRe.MatchString(trimmed) {
			out[trimmed[:strings.Index(trimmed, ":")]] = true
		}
		return true
	})
	return out
}

// MigrationsForVersion 取出「从 from 升到 to」之间引入的迁移。
//
// 判据是迁移自身的 Version 落在 (from, to] 区间内：一条已执行过的迁移再次执行会失败
// （源已经不在了），而失败会中断整条 update。
func MigrationsForVersion(from, to string) []MigrationItem {
	if from == "unknown" {
		return nil
	}
	var out []MigrationItem
	for _, item := range AllMigrations() {
		// safe-file-delete 刻意排除在版本区间之外（req:cli-commands#delete-contract）：它由
		// ClassifySafeFileDeletes 直接读 AllMigrations() 全量判定——幂等、哈希受控、不参与
		// 版本区间迁移，「升到哪个版本才生效」对它没有意义，ClassifyMigrations 也不处理它。
		//
		// 混进来会让空升级打印「分析迁移」的噪声，也会让「这个区间有没有迁移」的判断
		// 把纯清理升级误读成需要迁移的升级。
		if item.Type == MigrationSafeFileDelete {
			continue
		}
		if CompareVersions(item.Version, from) <= 0 {
			continue
		}
		if CompareVersions(item.Version, to) > 0 {
			continue
		}
		out = append(out, item)
	}
	return out
}

// CollectOrphanedMigrations 找出「源还在」的历史迁移：版本号已更新（或版本未知）而迁移
// 没跑完的项目，按版本算已不需要这条迁移，可磁盘上还留着旧路径。漏掉它项目会永远新旧
// 路径并存。
//
// 刻意不再要求「目标不存在」：目标可能已被模板或插件写出，源却仍是上一轮被跳过/冲突留下
// 的副本。分类阶段会把它判成 DropSource（源可安全丢弃）或 Conflict（用户改过），而不是
// 永久跳过。
func CollectOrphanedMigrations(cwd string, pending []MigrationItem) []MigrationItem {
	var out []MigrationItem
	for _, item := range AllMigrations() {
		switch item.Type {
		case MigrationRename, MigrationRenameDir:
			if item.From == "" || item.To == "" {
				continue
			}
		case MigrationDelete:
			if item.From == "" {
				continue
			}
		default:
			// safe-file-delete 由 ClassifySafeFileDeletes 每次全量判定，不进版本区间。
			continue
		}
		oldInfo, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.From)))
		if err != nil || oldInfo == nil {
			continue
		}
		already := false
		for _, p := range pending {
			if p.From == item.From && p.To == item.To {
				already = true
				break
			}
		}
		if already {
			continue
		}
		out = append(out, item)
	}
	return out
}
