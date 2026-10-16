package trellis

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// 本文件是 uninstall / ablate 共用的「所有权感知删除规划器」。
//
// 清单（`.template-hashes.json`）是唯一的删除依据：清单外的文件一律不碰。
//
// 清单内的文件分两类：
//
//	A. 不透明内容文件（.md / .ts / .py …）→ 直接 unlink。
//	B. 结构化配置文件（`.pi/settings.json`、`.claude/settings.json`、`.codex/hooks.json`）→ 交给擦除器，只剥掉
//	   本工具写进去的那些字段，用户自己加的邻居字段留着。擦完之后如果整个
//	   对象空了，才降级成删除。
//
// 用户**是否改过**不影响删除决定（上游 PRD 明确要求「全删」），因为 `.specrune/`
// 整体会被移除，留下一堆半删除的平台文件只会让项目处于一种既装了又没装的
// 中间态。

// =============================================================================
// 路径闸门
// =============================================================================

// ValidateManagedRelativePath 校验一个清单键。
//
// 清单键比普通相对路径严格得多：空、含 NUL、含反斜杠、绝对路径、以及任何
// `.` / `..` / 空段都直接拒绝。
//
// 严格不是洁癖。清单里的键会被直接拼进删除路径，而清单是一份**数据文件**——
// 它可以来自别人的仓库、可以来自一个被改坏的旧版本。把 `../../` 当成删除
// 目标，一次 uninstall 就能删到仓库外面去。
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
// 「父级不能是符号链接，叶子可以是」这个不对称是有意的：
//   - 父级是符号链接 → 整条路径可能被指向仓库外，必须拒绝（否则删除会落到
//     别处）。
//   - 叶子是符号链接 → 它自己就是一个不透明的受管条目（上游允许受管文件是
//     一个 link），只要不跟随它去解引用，删它只删这个 link 本身。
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

// withinPath 判定 candidate 是否位于 root 之内，**不解析符号链接**。
//
// 与 `within`（`paths.go`）**不是同一条规则，不要合并**：
// 这里用 `Rel` 判定，rel 以 `..` 开头即算越界，于是 `/repo/..foo` 被判**越界**，
// 而 `within` 的纯前缀判定认为它在 `/repo` 之内。
//
// 这个差别对删除授权是实的，不是写法洁癖：`ValidateManagedRelativePath`
// 只拒绝 `.` 与 `..` 两个段名，`..foo` 这类**合法通过校验**；若把闸门换成
// `within` 的语义，一条外来清单里的 `.specrune/..foo` 就会获得删除授权。
// 锁住这条语义的是 `TestWithinAndWithinPathDifferOnDotDotPrefixedSegment`
// 与 `TestAssertSafeManagedPathRejectsDotDotPrefixedSegment`。
func withinPath(candidate, root string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	candAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, candAbs)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// =============================================================================
// 擦除器
// =============================================================================

// ScrubResult 是一次擦除的结果。
type ScrubResult struct {
	// Content 是应当写回的正文。
	Content string
	// FullyEmpty 为真表示剥掉本工具的内容后什么都不剩，调用方应删掉文件。
	FullyEmpty bool
}

// 本工具写进 `.pi/settings.json` 的值。
//
// 与 piplatform.ExtensionMount / SettingsJSON 保持一致；这里重复声明而不是
// 引用，是因为擦除器必须认的是**历史上可能写出去过的**字面量——上游常量改了
// 之后，老项目里那条旧值仍然要能被擦掉。
const (
	piTrellisExtension = "./extensions/specrune/index.ts"
	piTrellisSkills    = "./skills"
	piTrellisPrompts   = "./prompts"
	piSubagentsPackage = "npm:pi-subagents"
)

// ScrubPiSettings 擦除 `.pi/settings.json`。
//
// 剥掉：enableSkillCommands（本工具加的开关）、extensions / skills / prompts
// 三个数组里属于我们的那一条、以及 packages 里 `npm:pi-subagents` 的隔离覆盖。
// 数组空了就整个键删掉；对象空了返回 FullyEmpty。
//
// 用户的其它键一律保留——这个文件是用户配置的家，我们只是往里加了一条。
func ScrubPiSettings(content string) ScrubResult {
	var root map[string]any
	if json.Unmarshal([]byte(content), &root) != nil || root == nil {
		// 解析不了就原样返回、不标空。此时我们不知道里面有什么，写任何东西
		// 都可能丢配置。
		return ScrubResult{Content: content, FullyEmpty: false}
	}

	delete(root, "enableSkillCommands")

	for key, target := range map[string]string{
		"extensions": piTrellisExtension,
		"skills":     piTrellisSkills,
		"prompts":    piTrellisPrompts,
	} {
		arr, ok := root[key].([]any)
		if !ok {
			continue
		}
		filtered := make([]any, 0, len(arr))
		for _, v := range arr {
			if s, isStr := v.(string); isStr && s == target {
				continue
			}
			filtered = append(filtered, v)
		}
		if len(filtered) == 0 {
			delete(root, key)
		} else {
			root[key] = filtered
		}
	}

	if arr, ok := root["packages"].([]any); ok {
		filtered := make([]any, 0, len(arr))
		for _, entry := range arr {
			if obj, isObj := entry.(map[string]any); isObj {
				if src, _ := obj["source"].(string); src == piSubagentsPackage {
					continue
				}
			} else if s, isStr := entry.(string); isStr && s == piSubagentsPackage {
				continue
			}
			filtered = append(filtered, entry)
		}
		if len(filtered) == 0 {
			delete(root, "packages")
		} else {
			root["packages"] = filtered
		}
	}

	return finishScrub(root)
}

// ScrubCodexHooks removes only SpecRune commands from a shared hooks file.
func ScrubCodexHooks(content string) ScrubResult {
	var root map[string]any
	if json.Unmarshal([]byte(content), &root) != nil || root == nil {
		return ScrubResult{Content: content}
	}
	if hooks, ok := root["hooks"].(map[string]any); ok {
		for event, value := range hooks {
			groups, ok := value.([]any)
			if !ok {
				continue
			}
			kept := make([]any, 0, len(groups))
			for _, group := range groups {
				if remaining := withoutSpecRuneCodexCommands(group); remaining != nil || !isSpecRuneCodexHook(group) {
					kept = append(kept, remaining)
				}
			}
			if len(kept) == 0 {
				delete(hooks, event)
			} else {
				hooks[event] = kept
			}
		}
		if len(hooks) == 0 {
			delete(root, "hooks")
		}
	}
	if root["description"] == "SpecRune session context and task workflow for Codex" {
		delete(root, "description")
	}
	return finishScrub(root)
}

// finishScrub 序列化并判断对象是否已空。
func finishScrub(root map[string]any) ScrubResult {
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return ScrubResult{Content: "", FullyEmpty: false}
	}
	out := string(data) + "\n"
	return ScrubResult{Content: out, FullyEmpty: len(root) == 0}
}

// =============================================================================
// 规划
// =============================================================================

// StructuredFileSpec 描述一个混合所有权的结构化文件。
type StructuredFileSpec struct {
	// PosixPath 是清单路径。
	PosixPath string
	// Reason 是给人看的改动理由。
	Reason string
	// Scrub 是纯擦除函数。
	Scrub func(content string) ScrubResult
}

// BuildStructuredFileSpecs 建立结构化文件注册表。
//
// 条目由各平台在 registry 里申报（platform_registry.go 的 StructuredFileSpec）；
// 没有混合所有权文件的平台申报 nil（如 OpenCode：纯自有文件整删即可）。
func BuildStructuredFileSpecs() map[string]StructuredFileSpec {
	out := map[string]StructuredFileSpec{}
	for _, p := range platformRegistry {
		if spec := p.StructuredFileSpec(); spec != nil {
			out[spec.PosixPath] = *spec
		}
	}
	return out
}

// PlannedDeletion 是一项待删除。
type PlannedDeletion struct {
	PosixPath string
	AbsPath   string
	// Missing 为真表示清单里有、磁盘上已经没了。
	Missing bool
}

// PlannedModification 是一项待擦除。
type PlannedModification struct {
	PosixPath string
	AbsPath   string
	Reason    string
	Result    ScrubResult
}

// ManagedRemovalPlan 是一份完整的删除/擦除计划。
type ManagedRemovalPlan struct {
	Deletions      []PlannedDeletion
	Modifications  []PlannedModification
	RemoveWorkflow bool
	AllPosixPaths  []string
}

// BuildManagedRemovalPlanOptions 是规划选项。
type BuildManagedRemovalPlanOptions struct {
	// StrictPaths 为 ablate 所需：严格校验路径与符号链接，并且要求结构化文件
	// 擦除之后**必须**确实发生了变化（证明我们写的东西被移除了）。
	StrictPaths bool
}

// BuildManagedRemovalPlan 从清单构造删除计划。
func BuildManagedRemovalPlan(cwd string, hashes TemplateHashes, options BuildManagedRemovalPlanOptions) (*ManagedRemovalPlan, error) {
	specs := BuildStructuredFileSpecs()

	// 顺序稳定：清单是 map，直接遍历会让每次渲染的计划顺序不同，而用户要拿
	// 两份 `--dry-run` 输出做 diff。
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
		absPath := ""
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
		spec, isStructured := specs[posixPath]

		if !isStructured {
			plan.Deletions = append(plan.Deletions, PlannedDeletion{
				PosixPath: posixPath,
				AbsPath:   absPath,
				Missing:   info == nil,
			})
			continue
		}

		if options.StrictPaths {
			// 叶子符号链接是不透明的：不去解引用它，直接当普通条目删除。
			if info == nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
				plan.Deletions = append(plan.Deletions, PlannedDeletion{
					PosixPath: posixPath,
					AbsPath:   absPath,
					Missing:   info == nil,
				})
				continue
			}
		} else if info == nil {
			plan.Deletions = append(plan.Deletions, PlannedDeletion{
				PosixPath: posixPath, AbsPath: absPath, Missing: true,
			})
			continue
		}

		raw, err := os.ReadFile(absPath)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", posixPath, err)
		}
		result := spec.Scrub(string(raw))

		// ablate 必须能证明「我们的内容确实被移除了」。擦完之后一字不变意味着
		// 这个文件里根本没有我们的痕迹（或者是被改成了认不出的形态），此时
		// 继续走删除会把用户的文件删掉——直接失败更安全。
		if options.StrictPaths && !result.FullyEmpty && result.Content == string(raw) {
			return nil, fmt.Errorf("无法证明已从结构化文件中移除本工具的内容: %s", posixPath)
		}

		if result.FullyEmpty {
			plan.Deletions = append(plan.Deletions, PlannedDeletion{
				PosixPath: posixPath, AbsPath: absPath, Missing: false,
			})
			continue
		}
		plan.Modifications = append(plan.Modifications, PlannedModification{
			PosixPath: posixPath,
			AbsPath:   absPath,
			Reason:    spec.Reason,
			Result:    result,
		})
	}

	return plan, nil
}

// RemovalSummary 是一次执行的计数。
type RemovalSummary struct {
	DeletedFiles  int
	ModifiedFiles int
	DeletedDirs   int
}

// ExecuteManagedRemovalPlan 执行删除计划。
//
// 单条 unlink 失败不中断整条流程（best-effort）：文件可能已经被别的东西删了，
// 或者被编辑器占用。让一个删不掉的文件拦住整个 uninstall，用户得到的就是
// 「卸载失败但已经删了一半」——比留着几个文件糟糕得多。
func ExecuteManagedRemovalPlan(cwd string, plan *ManagedRemovalPlan) RemovalSummary {
	var summary RemovalSummary

	for _, mod := range plan.Modifications {
		if err := WriteFileAtomic(mod.AbsPath, []byte(mod.Result.Content), 0o644); err != nil {
			continue
		}
		summary.ModifiedFiles++
	}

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
		if managedDir == DirWorkflow {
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

// ScrubHomeManagedFiles 擦除全部平台申报的家目录受管文件（仓库清理后调用），
// 返回实际落盘/删除的条目供 uninstall 汇报，以及读/写/删失败（含原因）的
// 条目供降级告警。
//
// best-effort，与仓库内删除同一纪律（ExecuteManagedRemovalPlan 的注释）：
// 单个文件读不了/写不了跳过不中断——家目录文件拦住整个 uninstall，用户
// 得到的就是「仓库已删一半而宿主还挂着插件」。没有完整受管块（Scrub
// 原样返回）时无事可做，也不算失败。但**跳过必须可观测**：dry-run 承诺了
// 「将擦除」而执行无声跳过，用户无从发现宿主还挂着插件——失败条目与
// 「文件不存在」（os.IsNotExist，无事可做）区分开，只有前者进 failed。
func ScrubHomeManagedFiles() (done []PlannedModification, failed []string) {
	for _, f := range HomeManagedFiles() {
		// 整目录条目：本工具自己的领地，卸载即整目录清场（WholeDir 文档
		// 语义）。不存在→无事可做；删除失败→点名进 failed，与文件条目
		// 同一条可观测纪律。
		if f.WholeDir {
			info, serr := os.Stat(f.AbsPath)
			if serr != nil {
				if !os.IsNotExist(serr) {
					failed = append(failed, fmt.Sprintf("%s：探测失败：%v", f.Path, serr))
				}
				continue
			}
			if !info.IsDir() {
				failed = append(failed, fmt.Sprintf("%s：不是目录，跳过整目录删除", f.Path))
				continue
			}
			if rerr := os.RemoveAll(f.AbsPath); rerr != nil {
				failed = append(failed, fmt.Sprintf("%s：删除失败：%v", f.Path, rerr))
				continue
			}
			done = append(done, PlannedModification{
				PosixPath: f.Path, AbsPath: f.AbsPath, Reason: f.Reason,
				Result: ScrubResult{FullyEmpty: true},
			})
			continue
		}
		raw, err := os.ReadFile(f.AbsPath)
		if err != nil {
			if !os.IsNotExist(err) {
				failed = append(failed, fmt.Sprintf("%s：读取失败：%v", f.Path, err))
			}
			continue
		}
		res := f.Scrub(string(raw))
		if !res.FullyEmpty && res.Content == string(raw) {
			continue
		}
		if res.FullyEmpty {
			// 剩下的全是注释与空行：等价于空配置，整个删掉不丢用户数据
			//（ScrubResult.FullyEmpty 的文档语义）。
			if err := os.Remove(f.AbsPath); err != nil {
				failed = append(failed, fmt.Sprintf("%s：删除失败：%v", f.Path, err))
				continue
			}
		} else if err := WriteFileAtomic(f.AbsPath, []byte(res.Content), 0o644); err != nil {
			failed = append(failed, fmt.Sprintf("%s：写入失败：%v", f.Path, err))
			continue
		}
		done = append(done, PlannedModification{
			PosixPath: f.Path, AbsPath: f.AbsPath, Reason: f.Reason, Result: res,
		})
	}
	return done, failed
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
