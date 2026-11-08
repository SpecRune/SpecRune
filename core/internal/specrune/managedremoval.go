package specrune

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// managedremoval.go 是 uninstall / ablate 共用的「所有权感知删除规划器」。
//
// 平台安装层已迁到 `plugins/`，CLI 只剩核心资产：清单（`.template-hashes.json`）
// 里的每一条都是一个纯自有文件（`.specrune/` 脚手架或 `.agents/skills`
// 技能），删除即 unlink。清单外的文件一律不碰。
//
// 用户是否改过不影响删除决定：`.specrune/` 整体会被移除，留下半删除的受管
// 文件只会让项目处于一种既装了又没装的中间态。

// ValidateManagedRelativePath 校验一个清单键。
//
// 清单键比普通相对路径严格得多：空、含 NUL、含反斜杠、绝对路径、以及任何 `.` / `..` / 空段
// 都直接拒绝。清单是一份可以来自别人仓库、也可以来自被改坏的旧版本的数据文件，而它的键会
// 被直接拼进删除路径——把 `../../` 当成删除目标，一次 uninstall 就能删到仓库外面去。
func ValidateManagedRelativePath(posixPath string) error {
	if posixPath == "" ||
		strings.Contains(posixPath, "\x00") ||
		strings.Contains(posixPath, "\\") ||
		strings.HasPrefix(posixPath, "/") ||
		driveLetterRe.MatchString(posixPath) {
		return fmt.Errorf("非法的受管清单路径: %q", posixPath)
	}
	for seg := range strings.SplitSeq(posixPath, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("非法的受管清单路径: %q", posixPath)
		}
	}
	return nil
}

var driveLetterRe = regexp.MustCompile(`^[A-Za-z]:`)

// AssertSafeManagedPath 解析清单键为绝对路径，途中拒绝跳出仓库根目录的符号链接。
//
// 「父级不能是符号链接，叶子可以是」这个不对称是有意的：父级是符号链接时整条路径可能被指向
// 仓库外，必须拒绝；叶子是符号链接时它自己就是一个不透明的受管条目，只要不跟随它解引用，
// 删它只删这个 link 本身。
func AssertSafeManagedPath(projectRoot, posixPath string) (string, error) {
	if err := ValidateManagedRelativePath(posixPath); err != nil {
		return "", err
	}
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", err
	}
	segments := strings.Split(posixPath, "/")
	current := root
	for i, seg := range segments {
		current = filepath.Join(current, seg)
		if !withinPath(current, root) {
			return "", fmt.Errorf("受管路径逃出了仓库根: %s", posixPath)
		}
		info, err := lstatIfPresent(current)
		if err != nil {
			return "", err
		}
		if info == nil || i == len(segments)-1 {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			real, rerr := filepath.EvalSymlinks(current)
			if rerr != nil {
				return "", fmt.Errorf("无法解析符号链接 %s: %w", current, rerr)
			}
			if !withinPath(real, root) {
				return "", fmt.Errorf("受管路径逃出了仓库根: %s", posixPath)
			}
		}
		if !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return "", fmt.Errorf("受管路径的父级不是目录: %s", posixPath)
		}
	}
	return current, nil
}

// withinPath 判定 candidate 是否位于 root 之内，不解析符号链接。
//
// 与 within（paths.go）不是同一条规则，不要合并：这里用 Rel 判定，rel 以 `..` 开头即算越界，
// 于是 `/repo/..foo` 被判越界，而 within 的纯前缀判定认为它在 `/repo` 之内。
//
// 这个差别对删除授权是实的：ValidateManagedRelativePath 只拒绝 `.` 与 `..` 两个段名，
// `..foo` 这类合法通过校验；若把闸门换成 within 的语义，一条外来清单里的
// `.specrune/..foo` 就会获得删除授权。锁住这条语义的是
// TestWithinAndWithinPathDifferOnDotDotPrefixedSegment 与
// TestAssertSafeManagedPathRejectsDotDotPrefixedSegment。
func withinPath(candidate, root string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	candAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	// 两侧都解析符号链接再比。macOS 的 /var 是指向 /private/var 的链接，
	// 调用方常常一侧来自 os.TempDir（未解析）、一侧来自已解析的真实路径，
	// 不解析就会把「在根下面」误判成越界，删除面整片变空。
	rootAbs = resolveExistingPrefix(rootAbs)
	candAbs = resolveExistingPrefix(candAbs)
	rel, err := filepath.Rel(rootAbs, candAbs)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// resolveExistingPrefix 解析路径里**存在的那一段**的符号链接，保留尚不存在的尾段。
//
// 与 EvalSymlinks 的区别：后者遇到不存在的尾段直接报错，而删除面里「已不存在」
// 恰恰是常态（Missing 条目）。这里从最长的存在前缀开始解析，再把尾段接回去。
// 解析失败时原样返回——证明不了就退回未解析的路径，比误判越界安全。
func resolveExistingPrefix(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	rest := []string{}
	for cur := p; ; {
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
		cur = parent
	}
}

// =============================================================================
// 规划
// =============================================================================

// PlannedDeletion 是一项待删除。
type PlannedDeletion struct {
	PosixPath string
	AbsPath   string
	// Missing 为真表示清单里有、磁盘上已经没了。
	Missing bool
}

// ManagedRemovalPlan 是一份完整的删除计划。
type ManagedRemovalPlan struct {
	Deletions      []PlannedDeletion
	RemoveWorkflow bool
	AllPosixPaths  []string
}

// BuildManagedRemovalPlanOptions 是规划选项。
type BuildManagedRemovalPlanOptions struct {
	// StrictPaths 为 ablate 所需：严格校验路径与符号链接。
	StrictPaths bool
}

// BuildManagedRemovalPlan 从清单构造删除计划。
func BuildManagedRemovalPlan(cwd string, hashes TemplateHashes, options BuildManagedRemovalPlanOptions) (*ManagedRemovalPlan, error) {
	// 顺序稳定：清单是 map，直接遍历会让每次渲染的计划顺序不同，而用户要拿两份 --dry-run
	// 输出做 diff。
	allPaths := make([]string, 0, len(hashes))
	for p := range hashes {
		allPaths = append(allPaths, p)
	}
	sortPosixPaths(allPaths)

	plan := &ManagedRemovalPlan{
		RemoveWorkflow: true,
		AllPosixPaths:  allPaths,
	}

	for _, posixPath := range allPaths {
		var absPath string
		if options.StrictPaths {
			resolved, err := AssertSafeManagedPath(cwd, posixPath)
			if err != nil {
				return nil, err
			}
			absPath = resolved
		} else {
			absPath = filepath.Join(cwd, filepath.FromSlash(posixPath))
		}

		info, err := lstatIfPresent(absPath)
		if err != nil {
			return nil, err
		}
		plan.Deletions = append(plan.Deletions, PlannedDeletion{
			PosixPath: posixPath,
			AbsPath:   absPath,
			Missing:   info == nil,
		})
	}

	return plan, nil
}

// RemovalSummary 是一次执行的计数。
type RemovalSummary struct {
	DeletedFiles int
	DeletedDirs  int
}

// ExecuteManagedRemovalPlan 执行删除计划。
//
// 单条 unlink 失败不中断整条流程（best-effort）：文件可能已经被别的东西删了，或者被编辑器
// 占用。让一个删不掉的文件拦住整个 uninstall，用户得到的就是「卸载失败但已经删了一半」。
func ExecuteManagedRemovalPlan(cwd string, plan *ManagedRemovalPlan) RemovalSummary {
	var summary RemovalSummary

	dirCandidates := map[string]bool{}
	for _, del := range plan.Deletions {
		if del.Missing {
			continue
		}
		if err := os.Remove(del.AbsPath); err != nil {
			continue
		}
		summary.DeletedFiles++
		dirCandidates[path.Dir(del.PosixPath)] = true
	}

	for dirPosix := range dirCandidates {
		if dirPosix == "." || dirPosix == "" {
			continue
		}
		CleanupEmptyDirs(cwd, dirPosix)
	}

	if plan.RemoveWorkflow {
		workflowDir := filepath.Join(cwd, DirWorkflow)
		if info, err := lstatIfPresent(workflowDir); err == nil && info != nil {
			if err := os.RemoveAll(workflowDir); err == nil {
				summary.DeletedDirs++
			}
		}
	}

	for _, managedDir := range SortManagedDirsByDepth(AllManagedDirs()) {
		// `.specrune` 整树删除单独处理；`.agents` 是受管根，清了也不能删
		//（它可能早于本工具存在，用户自己的技能也住在那儿）。
		if managedDir == DirWorkflow || managedDir == agentsSharedDir {
			continue
		}
		abs := filepath.Join(cwd, filepath.FromSlash(managedDir))
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(abs)
		if err != nil || len(entries) != 0 {
			continue
		}
		if err := os.Remove(abs); err != nil {
			continue
		}
		summary.DeletedDirs++

		parentPosix := path.Dir(managedDir)
		for parentPosix != "." && parentPosix != "" {
			parentAbs := filepath.Join(cwd, filepath.FromSlash(parentPosix))
			pInfo, perr := os.Stat(parentAbs)
			if perr != nil || !pInfo.IsDir() {
				break
			}
			pEntries, perr := os.ReadDir(parentAbs)
			if perr != nil || len(pEntries) != 0 {
				break
			}
			if err := os.Remove(parentAbs); err != nil {
				break
			}
			summary.DeletedDirs++
			parentPosix = path.Dir(parentPosix)
		}
	}

	return summary
}

func sortPosixPaths(paths []string) {
	for i := 1; i < len(paths); i++ {
		for j := i; j > 0 && paths[j] < paths[j-1]; j-- {
			paths[j], paths[j-1] = paths[j-1], paths[j]
		}
	}
}

// modeBits 取 POSIX 权限位。
//
// Windows 上返回 0：那里的权限位没有 POSIX 语义，记下来再写回去只会把文件
// 权限搞成一个在两边都不对的值。
func modeBits(info fs.FileInfo) int {
	if IsWindows() {
		return 0
	}
	return int(info.Mode().Perm())
}
