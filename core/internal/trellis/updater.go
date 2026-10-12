package trellis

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

// 本文件实现 `specrune update` 的引擎。
//
// 核心是**三向合并**：对每一个模板文件，手上有三份内容——
//
//	base  = 清单里记的哈希（上次我们写出时的样子）
//	ours  = 磁盘上的当前内容
//	theirs= 当前版本的模板内容
//
// 于是四种情形能被区分开，而这四种区分正是 update 存在的全部理由：
//
//	ours == theirs            → 没变，跳过
//	base == ours != theirs    → 模板升级了、用户没动过 → 自动更新
//	base != ours              → 用户改过 → 需要询问（或 --force / --skip-all / --create-new）
//	磁盘上没有了但清单里有    → 用户删了 → 尊重删除，不重建
//
// 没有 base（也就是没有清单）时，一切都退化成「用户改过」——这是故意的保守：
// 不知道原始内容就不该覆盖。

// =============================================================================
// 变更分析
// =============================================================================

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
	// 注意这个状态**只陈述清单事实**，不替清单断言所有权：清单里的一条可能
	// 是本工具写过、后来停分发的文件，也可能是 InitializeHashes 对 `.specrune/`
	// 无差别递归扫描扫进去的、工具从没写过的文件（templatehash.go:282）。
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
	// NoLongerDistributed 是「清单有、模板集没有」的差集：本工具曾经写过
	// 这些文件，但当前版本不再分发它们。
	//
	// 这是唯一一个**不来自模板集合**的桶——其余五个桶的每个元素都由本次
	// 模板集的一个 key 产生。差集方向一旦不报，这些路径对 update 就彻底
	// 隐形（既不会被分类、也不会被清理、更不会被提及），见 CollectUndistributed。
	NoLongerDistributed []FileChange
	// Protected 是被明确保护、永不被覆盖的用户数据路径。
	Protected []string
}

// AnalyzeChanges 对比磁盘与模板，产出分类。
//
// skipPaths 是 `update.skip` 列表，调用方已经用它过滤过 templates。差集报告
// 需要它来区分「被 skip 排除」与「不再分发」——两者在 templates 里长得一模一样。
// 显式传进来而不是在这里重读 config.yaml：读一次、且依赖关系写在签名上。
func AnalyzeChanges(cwd string, hashes TemplateHashes, templates map[string]string, skipPaths []string) (*ChangeAnalysis, error) {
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
				if hashes[relativePath] != "" {
					// 我们装过、用户删了。重建它等于把用户明确表达过的意图
					// 再抹掉一次——这类「helpful」行为最容易让人不再信任工具。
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
			// 清单里的哈希对得上 → 磁盘内容就是我们上次写出去的那份 →
			// 差异只可能来自模板升级。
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
// 为什么这个方向必须单独算，而不是靠循环顺带产出：AnalyzeChanges 的分类循环
// 遍历的是 templates 的 key，而一个被删掉的模板文件**不在** templates 里。
// 于是它的清单条目既走不到 user-deleted 分支（那条分支要求路径先在 templates
// 里），也不会被任何一桶收下——它对 update 完全隐形。没有写入方、没有读取方、
// 没有报告，只有 uninstall 将来按清单逐条 unlink 时才会碰到。
// 这个缺陷在本仓库已发作两次（specrune-channel 孤儿、`.specrune/agents` 死条目），
// 两次都是人工清理；机制不修，第三次还会来，且症状相同。
//
// 排除三类**不是孤儿**的差集条目，每一类都会让报告变成噪声：
//
//  1. update.skip 覆盖的路径。调用方已把 skip 应用到 templates 上了，所以
//     「被 skip」和「不再分发」在这里长得一模一样。不排除的话，用户每加一条
//     skip 就会凭空多出一批「不再分发」的误报。
//  2. **尚未执行**的迁移，其源路径覆盖的键（与剪枝保留规则 2 读同一份来源）。
//     一条还没执行的迁移，其源路径本来就不在当前模板集里——报它是孤儿等于叫
//     用户去删掉一次 --migrate 马上要搬走的文件。
//     反过来，迁移的 `To` 绝不排除：搬完之后 `To` 就是受管文件的当前落位，
//     它不在模板集里就说明确实已停分发，必须被报出来。把 `To` 也豁免会在
//     `.agents/skills`（v0.1.1 rename-dir 的目标）整棵树上留永久盲区，而那
//     正是孤儿第一次发作的目录。
//  3. 受保护路径与刻意不进清单的路径。它们按定义不是「本工具分发的资产」，
//     报告出来只会把用户数据搅进这份清单差集。
//
// 只报告，不自动清理。这是刻意的：清单是**所有权记录**，删一条等于宣称
// 「这个文件我们不再负责」，而 orphan 文件可能仍在磁盘上、且可能已被用户改过。
// 自动删条目会让 uninstall 漏删它；自动删文件则可能删掉用户的东西。
// 两者都不可逆，所以留给人判断——报告本身就是处置的第一步。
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
// 这条修复路径不能省，而且只有这里能修：AnalyzeChanges 把这类文件分进
// unchanged，而写回清单只从 new / auto-update / 被覆盖的 conflict 里取条目。
// 于是一个错条目（或缺失条目）旁边的正确文件，会被**每一次** update 跳过——
// 无论跑多少次都修不好。上游把这个坑写进了注释：内容跨版本不变正是它卡住的
// 原因，因为文件永远不会离开 unchanged 桶。
//
// 这里不可能误伤用户的改动：能进 unchanged 意味着磁盘内容逐字节等于模板，
// 写进去的值就是一份正确清单本来就该有的值。真正被改过的文件落到 conflict，
// 永远不会被这个函数看到。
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

// =============================================================================
// update.skip
// =============================================================================

// configLineIter 逐行遍历 YAML 正文，产出原始行与去掉行尾空白的行。
//
// 三处 config.yaml 扫描器各写了一遍「按 \n 切 + 去行尾空白」，于是同一条
// 缩进与注释规则被抄了三份。收敛到此处。
//
// **刻意不在这里跳过空行**：`ExtractUserConfigBlocks` 把段落内的空行当内容
// 保留（跳掉会改变用户段落落盘后的形态），而空行对另两处只是无事发生。
// 过滤与否是各扫描器自己的语义判断，不是机械预处理。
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
// 为什么是行扫描而不是 `ParseYAMLSubset`——以下都是**实测**结论
// （2026-10-06 复核 `DefaultConfigYAML()` 与六种边界形态，逐条跑过）：
//
//  1. 旧注释写的「通用解析器会把注释块里的示例读进来」**不成立**。本仓的
//     `ParseYAMLSubset` 经 `scanYAMLLines` / `stripYAMLComment` 已正确丢弃
//     注释行：`packages` / `default_package` / `spec_scope` /
//     `context_injection` / `prompt_injection` 这些注释示例实测全部不出现，
//     注释掉的 `update: skip:` 段也不会产生 `update` 键。
//  2. 真正的理由是**容错**，且两种坏法都实测过：
//     - **报错**（把整份配置判为不可解析）：多行标量 `a: |` / `a: >`、
//     制表符缩进、锚点挂在映射上（`a: &x` 后跟缩进块）、merge key `<<: *x`
//     ——实测均返回 error。
//     - **静默读错**（更糟的一种）：标量锚点别名 `a: &x 1` / `b: *x`
//     **不报错**，而是把 `&x 1` 与 `*x` 当成字面量塞进结果里。
//  3. 本函数只做正则行匹配，对上述形态照常工作。它**没有错误返回**，
//     所以「解析失败」在这里不是一次报错，而是**列表变空**——update 随后
//     会去覆盖用户明确声明过不动的路径。把一次读失败换成一次越权覆盖，
//     正是 R2 要求保住这条语义的原因。
//
// 分工：`ParseYAMLSubset` 负责**取值**（`LoadConfig` 读标量配置，遇到不认识的
// 形态就该报错）；行扫描器负责**定位与搬运**——`update.skip` 只要列表项，
// `ExtractUserConfigBlocks` 更要保留用户原文（缩进与注释），解析成
// `map[string]any` 之后两者都拿不回来。
//
// 两条语义都要保住：注释掉的示例不算启用配置
// （`TestLoadUpdateSkipPathsIgnoresCommentedSection` 锁定），
// 以及本函数**没有错误返回**（读不到就返回 nil，绝不让 update 越权覆盖）。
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

// =============================================================================
// 备份
// =============================================================================

// BackupExcludePatterns 是备份时不收的路径片段。
//
// 每一条都对应一类「体积巨大或属于用户」的内容：
//   - `.backup-` 上一次的备份（递归备份备份是经典事故）。
//   - `/workspace/` `/tasks/` `/spec/` 用户数据，本来就不该由 update 改动。
//   - `/worktrees/` `/worktree/` 平台为并行会话建的子仓库——它们是整份工作树
//     的拷贝，每次 update 都备份一遍会让备份目录比项目还大。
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
// 先做 `\` → `/` 归一：Windows 上 filepath.Rel 返回的是反斜杠路径，而这里的
// 模式都以 `/` 开头。少了归一化，Windows 上一个都不会命中，于是扫描会 descend
// 进平台 worktree（整份嵌套仓库），备份体积直接爆掉。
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

// collectFilesWith 是备份文件扫描的参数化内核：excluded 决定目录剪枝
// 谓词——update 与 import 全量备份两套排除清单（updater.go /
// importbackup.go）共用同一扫描器。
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

// =============================================================================
// 迁移
// =============================================================================

// ClassifiedMigrations 是迁移分类。
type ClassifiedMigrations struct {
	// Auto 可以安全自动执行。
	Auto []MigrationItem
	// Confirm 需要用户确认（文件被改过）。
	Confirm []MigrationItem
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
		if info, err := lstatIfPresent(oldAbs); err != nil || info == nil {
			result.Skip = append(result.Skip, item)
			continue
		}

		switch item.Type {
		case MigrationRename:
			newInfo, _ := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
			if newInfo != nil {
				if fileSafeToReplace(cwd, item.To, templates) {
					result.Auto = append(result.Auto, item)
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
				if dirSafeToReplace(cwd, item.To, hashes, templates) {
					result.Auto = append(result.Auto, item)
				} else {
					result.Conflict = append(result.Conflict, item)
				}
				continue
			}
			// 目标不存在时，只有「清单里记过这个目录下的文件」才说明目录是
			// 我们建的。否则它很可能是用户自己的目录，只是恰好和某个已废弃的
			// 平台目录同名——把它搬走等于从用户的编辑器底下抽走配置。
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
func dirSafeToReplace(cwd, dirRelativePath string, hashes TemplateHashes, templates map[string]string) bool {
	abs := filepath.Join(cwd, filepath.FromSlash(dirRelativePath))
	if info, err := lstatIfPresent(abs); err != nil || info == nil {
		return true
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
		if hashes[posix] != "" && !IsTemplateModified(cwd, posix, hashes) {
			continue
		}
		return false
	}
	return true
}

// SortMigrationsForExecution 排执行顺序：rename-dir 深的先，且整体先于文件级。
//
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
// 删除。用户改过的文件哈希必然不同，于是自动留下。这也是它不需要 `--migrate`
// 开关的原因——靠「记得加开关」来保证安全，等于没有保证。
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

// ExecuteMigrations 执行已分类的迁移。
//
// confirm 项的处理方式由 force / skipAll 决定；两者都没给时交给调用方用
// PromptMigrationAction 逐个问（引擎本身不做交互）。
func ExecuteMigrations(classified *ClassifiedMigrations, cwd string, templates map[string]string,
	resolve func(MigrationItem) MigrationAction) (MigrationResult, error) {

	result := MigrationResult{Conflicts: len(classified.Conflict)}

	for _, item := range SortMigrationsForExecution(classified.Auto) {
		switch item.Type {
		case MigrationRename:
			if err := applyRename(cwd, item, MigrationActionProceed); err != nil {
				return result, err
			}
			result.Renamed++
		case MigrationRenameDir:
			if err := applyRenameDir(cwd, item, templates); err != nil {
				return result, err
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
		// 就地留一份 .backup：用户想把自己改过的地方和新的模板对照时，
		// 从 `.specrune/.backup-*/` 里翻要容易放弃得多。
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

func applyRenameDir(cwd string, item MigrationItem, templates map[string]string) error {
	oldPath := filepath.Join(cwd, filepath.FromSlash(item.From))
	newPath := filepath.Join(cwd, filepath.FromSlash(item.To))
	oldPrefix := strings.TrimSuffix(item.From, "/") + "/"
	newPrefix := strings.TrimSuffix(item.To, "/") + "/"

	if info, _ := lstatIfPresent(newPath); info != nil {
		// 目标已经持有当前版本的规范内容时，把源搬进去是**覆盖好内容**：
		// 源可能是某个旧版本按平台特有的方式渲染出来的副本。判定必须用真实
		// 模板集（ExecuteMigrations 透传）；模板集不可用时 dirMatchesCurrentTemplates
		// 判 false，走保守路径。
		//
		// 删源还要再加一道闸：只有源**可安全丢弃**时才删。判据分两段：
		//   - 清单里一条源条目都没有（判据缺失，如清单丢失/极旧安装）→ 无从判断，
		//     沿用本分支的原语义（源是旧渲染副本，目标已是当前版本 → 删源）；
		//   - 清单里有源条目 → 要求目录里每个文件都记过且未被改动才删。源里
		//     若有用户改动或用户新增的文件，删掉就是丢用户内容——退回保守路径
		//     （把源搬过去，用户改动随之保留；目标是模板内容，属可重建物）。
		// 分类阶段只检查目标是否安全（dirSafeToReplace(To)），看不见源，
		// 这道闸补的正是那一侧。
		hashes := LoadHashes(cwd)
		sourceJudged := dirHasManifestEntries(item.From, hashes)
		if dirMatchesCurrentTemplates(cwd, item.To, templates) &&
			(!sourceJudged || dirSafeToReplace(cwd, item.From, hashes, templates)) {
			if err := os.RemoveAll(oldPath); err != nil {
				return err
			}
			for k := range hashes {
				if strings.HasPrefix(k, oldPrefix) {
					delete(hashes, k)
				}
			}
			return SaveHashes(cwd, hashes)
		}
		if err := os.RemoveAll(newPath); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return err
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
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
	return SaveHashes(cwd, updated)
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

// =============================================================================
// 版本
// =============================================================================

// CompareVersions 比较两个点分版本号。
//
// 返回 -1 / 0 / 1。比较规则与上游一致：逐段数值比较，段数不等时缺位按 0，
// 非数字段按字面比较。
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

// =============================================================================
// config.yaml 的用户段落
// =============================================================================

// PreserveExistingConfigSections 把用户在 `.specrune/config.yaml` 里新增的顶层
// 段落追加到模板内容上。
//
// 为什么必须做：init 会往 config.yaml 里追加 monorepo 的包声明
// （EnsureMonorepoConfig），用户也可能手写 `update.skip`。如果 update 直接用
// 模板整份覆盖，这些段落就消失了——而它们消失的症状很隐蔽：包声明没了之后
// `task create --package api` 会说这个包不存在，用户只会以为自己记错了包名。
//
// 判据是「顶层键在模板里没出现过」。模板里大量键是被注释掉的示例
// （`# packages:`），注释形态不算出现过，因此用户真正启用的那一版会被保留。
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

// =============================================================================
// 迁移清单查询
// =============================================================================

// MigrationGuide 是一份「本次升级需要人工处理」的说明。
type MigrationGuide struct {
	Version        string
	Guide          string
	AIInstructions string
}

// MigrationMetadata 描述两个版本之间的迁移性质。
type MigrationMetadata struct {
	// Breaking 表示这次升级含破坏性变更。
	Breaking bool
	// RecommendMigrate 表示建议（或要求）使用 --migrate。
	RecommendMigrate bool
	// Changelog 是要展示给用户的变更说明。
	Changelog []string
	// MigrationGuides 是需要落到任务里的人工处理指南。
	MigrationGuides []MigrationGuide
}

// MigrationsForVersion 取出「从 from 升到 to」之间引入的迁移。
//
// 判据是迁移自身的 Version 落在 (from, to] 区间内。用区间而不是「全部历史迁移」
// 是因为一条已经执行过的迁移再次执行会失败（源已经不在了），而失败会中断整条
// update。
func MigrationsForVersion(from, to string) []MigrationItem {
	if from == "unknown" {
		return nil
	}
	var out []MigrationItem
	for _, item := range AllMigrations() {
		// safe-file-delete 刻意排除在版本区间之外（req:cli-commands#delete-contract）。它由
		// ClassifySafeFileDeletes 直接读 AllMigrations() **全量**判定——
		// 幂等、哈希受控、不需要 --migrate，因此「升到哪个版本才生效」
		// 对它没有意义。ClassifyMigrations 也显式跳过它。
		//
		// 混进这里只会带来两个副作用，两个都是这次加条目时暴露出来的：
		// ① 版本区间内有它就会命中 `len(pending) > 0`，让一次空升级
		//    打印「分析迁移…／没有需要应用的迁移。」的噪声；
		// ② MigrationMetadataFor 靠 MigrationsForVersion 非空就判
		//    Breaking，于是普通升级被误标成破坏性升级——直接违反 req:cli-commands#delete-decision-record
		//    判据 3「不属破坏性变更」。今天不炸只是因为硬闸门恰好还要求
		//    pendingCount > 0，而 safe-file-delete 不进那四个桶：
		//    **安全性来自偶然耦合，不是来自设计。**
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

// CollectOrphanedMigrations 找出「源还在、目标不在」的历史迁移。
//
// 这是为「版本号被更新了、但迁移没跑完」准备的：那时按版本号算已经不需要这条
// 迁移，可磁盘上还留着旧路径。漏掉它，项目会永远处于新旧路径并存的状态。
func CollectOrphanedMigrations(cwd string, pending []MigrationItem) []MigrationItem {
	var out []MigrationItem
	for _, item := range AllMigrations() {
		if item.Type != MigrationRename && item.Type != MigrationRenameDir {
			continue
		}
		if item.From == "" || item.To == "" {
			continue
		}
		oldInfo, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.From)))
		if err != nil || oldInfo == nil {
			continue
		}
		newInfo, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.To)))
		if err != nil || newInfo != nil {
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

// MigrationMetadataFor 返回两个版本之间的迁移性质。
//
// 当前版本区间内没有任何迁移时返回零值。这里刻意不编造 changelog：一份假的
// 「破坏性变更」警告会让用户对真正的警告脱敏。
func MigrationMetadataFor(from, to string) MigrationMetadata {
	if from == "unknown" || CompareVersions(to, from) <= 0 {
		return MigrationMetadata{}
	}
	if len(MigrationsForVersion(from, to)) == 0 {
		return MigrationMetadata{}
	}
	return MigrationMetadata{Breaking: true, RecommendMigrate: true}
}
