package install

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/install/assets"
	"specrune/internal/workflow"
)

// AllManagedDirs 返回本工具会往里写文件的顶层目录。
//
// 平台安装层已迁到 `plugins/`，CLI 只剩两份核心资产：`.specrune/` 与
// `.agents/skills`。顺序有意义：`.specrune` 在首位，因为 uninstall 的目录
// 清理按这个顺序做，而 `.specrune` 必须最后整体删除（它是唯一一个「整体删」
// 而不是「清空的子目录也删」的目录）。
//
// `.agents` 是共享技能根：它可能早于本工具就存在（用户自己的技能），
// 所以它只作为「受管根、不可删」登记，删的永远是清单里记过的具体文件。
func AllManagedDirs() []string {
	return []string{disk.DirWorkflow, agentsSharedDir}
}

// agentsSharedDir 是共享技能的根目录。
//
// 单独声明根（`.agents`，受管但不可由 CleanupEmptyDirs 删除）与下面的落盘点
// （`SharedSkillDir`），是因为二者在两个判断里角色不同：受管路径判断看根，
// 模板与清单认的是具体文件。
const agentsSharedDir = ".agents"

// SharedSkillDir 是跨平台共享技能的落盘目录（仓库内 POSIX 相对路径）。
//
// 技能正文平台无关，只落这一份：各宿主按自己的发现路径读它（Pi / OpenCode
// 读 `.agents/skills`，Codex 的插件包自带副本）。
const SharedSkillDir = agentsSharedDir + "/skills"

// UpdateTemplateSet 组装 `specrune update` 本次应当落盘的完整模板集合。
//
// 放在 install 包而不是 cli 包，是因为它同时也是**差集检测的基准**：清单里
// 「有、而它没有」的键就是孤儿。守护测试要拿真实的清单跟真实的模板集合比，
// 若测试自己重拼一份模板集合，两处迟早漂移——而漂移的后果恰好是本缺陷本身
// （清单与模板覆盖面不一致）。共用这一个函数，守卫才守得住被守卫的代码。
func UpdateTemplateSet(cwd string) map[string]string {
	out := map[string]string{}

	// config.yaml 走「模板 + 用户段落」：整份覆盖会丢掉 monorepo 包声明。
	out[disk.DirWorkflow+"/"+disk.FileConfig] =
		PreserveExistingConfigSections(cwd, config.DefaultConfigYAML())
	out[disk.DirWorkflow+"/.gitignore"] = config.DefaultGitignore()
	// workflow.md 由运行时解析（其中的 [workflow-state:*] 块被上下文编译读取），
	// 所以只能整份更新：按标签块做局部合并会留下一个路由标记与正文不配套的
	// 半新半旧文件，而那种文件解析出来的结果是错的。
	out[disk.DirWorkflow+"/"+disk.FileWorkflowMD] = workflow.DefaultWorkflowMD()

	// 核心共享资产：技能只在项目 scope 的清单存在时才纳入 update。
	//
	// 新安装模型里技能由 `specrune skills install` 管理，init 不再落技能；
	// 没有项目清单就说明这个项目没选择 project scope（可能用 global，或
	// 仍是旧版 init 的遗留副本）。这时 update 不更新技能，也不凭空创建它们。
	// scope=global 的技能由 skills install / 插件升级更新，update 永远不碰。
	if manifest, exists, err := LoadSkillsManifest(ProjectSkillsManifestPath(cwd)); err == nil &&
		exists && manifest.Scope == SkillsScopeProject {
		for _, s := range assets.Skills() {
			out[SharedSkillDir+"/"+s.Name+"/"+s.Rel] = s.Content
		}
	}
	return out
}

// IsManagedPath 判断一个 POSIX 相对路径是否落在受管目录里。
func IsManagedPath(posixPath string) bool {
	normalized := toPosixPath(posixPath)
	for _, dir := range AllManagedDirs() {
		if normalized == dir || strings.HasPrefix(normalized, dir+"/") {
			return true
		}
	}
	return false
}

// IsManagedRootDir 判断一个目录名是否是受管根目录（不可删除）。
func IsManagedRootDir(dirName string) bool {
	normalized := toPosixPath(dirName)
	return slices.Contains(AllManagedDirs(), normalized)
}

// CleanupEmptyDirs 自下而上删除变空的受管父目录。
//
// 三条闸门都不能省：
//   - 路径里出现 `.` / `..` / 绝对路径 → 直接返回。目录清理在删除流程的最
//     末端运行，输入来自「刚删掉的文件的父目录」，而那份路径是从清单里读的——
//     清单是数据，不是可信输入。
//   - 不在受管目录里 → 返回。删掉用户的空目录虽然不丢数据，但会让用户在
//     `git status` 里看到无法解释的变更。
//   - 是受管根目录 → 返回。`.agents/` 空了也不删：它可能早于本工具存在，
//     用户自己的技能也住在那儿；「配置为空」与「没有配置目录」对它来说是两件事。
func CleanupEmptyDirs(cwd, dirPath string) {
	dirPosix := toPosixPath(dirPath)
	segments := strings.Split(dirPosix, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return
		}
	}
	if posixIsAbs(dirPosix) || !IsManagedPath(dirPosix) || IsManagedRootDir(dirPosix) {
		return
	}

	canonicalCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		canonicalCwd = cwd
	}
	fullPath := filepath.Join(append([]string{canonicalCwd}, segments...)...)
	relative, rerr := filepath.Rel(canonicalCwd, fullPath)
	if rerr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return
	}
	if _, err := os.Lstat(fullPath); err != nil {
		return
	}

	canonicalFull, err := filepath.EvalSymlinks(fullPath)
	if err != nil {
		return
	}
	canonicalRel, cerr := filepath.Rel(canonicalCwd, canonicalFull)
	if cerr != nil || canonicalRel == ".." ||
		strings.HasPrefix(canonicalRel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(canonicalRel) {
		return
	}

	info, err := os.Lstat(fullPath)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return
	}
	entries, err := os.ReadDir(fullPath)
	if err != nil || len(entries) != 0 {
		return
	}
	// 清理是 best-effort：权限不足或并发竞争时留着目录，比让整条 uninstall
	// 因为一个空目录失败要好。
	if err := os.Remove(fullPath); err != nil {
		return
	}
	parent := path.Dir(dirPosix)
	if parent != "." && parent != dirPosix && !IsManagedRootDir(parent) {
		CleanupEmptyDirs(cwd, parent)
	}
}

// SortManagedDirsByDepth 按路径深度倒序排受管目录。
//
// 目录删除必须从深到浅：先删 `.agents/skills/x/`，`.agents/skills/` 才可能
// 变空、才能被删掉。正序排会留下一条由空目录组成的尾巴。
func SortManagedDirsByDepth(dirs []string) []string {
	out := append([]string(nil), dirs...)
	sort.SliceStable(out, func(i, j int) bool {
		return strings.Count(out[i], "/") > strings.Count(out[j], "/")
	})
	return out
}

// posixIsAbs 判断一个 POSIX 风格路径是否绝对。
//
// 用 `path` 包会踩坑：它按宿主机规则判定，Windows 上 `C:\x` 也算绝对，而清单
// 键是 POSIX 契约，那里 `\` 根本不该出现。
func posixIsAbs(p string) bool { return strings.HasPrefix(p, "/") }

// IsWindows 报告当前是否是 Windows。
//
// 权限位在 Windows 上没有 POSIX 语义，ablation 的 mode 记录与恢复必须跳过它
// ——照抄 Unix 的 mode 会写出一个在非 Windows 上权限错乱、在 Windows 上被忽略
// 的值，两边都不对。
func IsWindows() bool { return runtime.GOOS == "windows" }
