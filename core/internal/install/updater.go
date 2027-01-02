package install

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"specrune/internal/disk"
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
	raw, err := os.ReadFile(filepath.Join(cwd, disk.DirWorkflow, disk.FileConfig))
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
	backupDir := filepath.Join(cwd, disk.DirWorkflow, ".backup-"+timestamp)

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
		if err := CopyFileToBackup(abs, filepath.Join(backupDir, rel)); err != nil {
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
	return CollectFilesWith(root, cwd, ShouldExcludeFromBackup)
}

// CollectFilesWith 是备份扫描的公共内核；excluded 决定目录剪枝，update 与 import 两套
// 排除清单共用同一扫描器。
func CollectFilesWith(root, cwd string, excluded func(string) bool) []string {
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

func CopyFileToBackup(src, dst string) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0o644)
}
