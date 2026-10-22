package trellis

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"specrune/internal/trellis/assets"
	"specrune/internal/trellis/ccplatform"
	"specrune/internal/trellis/codexplatform"
	"specrune/internal/trellis/piplatform"
)

// AllManagedDirs 返回本工具会往里写文件的顶层目录。
//
// 顺序有意义：`.specrune` 在首位，因为 uninstall 的目录清理按这个顺序做，
// 而 `.specrune` 必须最后整体删除（它是唯一一个「整体删」而不是「清空的
// 子目录也删」的目录）。中段是各平台配置目录（registry 注册序），
// `.agents` 收尾。
//
// `.agents` 是共享技能根：它可能早于本工具就存在（用户自己的技能），
// 所以它只作为「受管根、不可删」登记，删的永远是清单里记过的具体文件。
func AllManagedDirs() []string {
	dirs := append([]string{DirWorkflow}, platformConfigDirs()...)
	return append(dirs, agentsSharedDir)
}

// platformConfigDirs 返回各平台的配置目录（registry 注册序）。
func platformConfigDirs() []string {
	dirs := make([]string, 0, len(platformRegistry))
	for _, p := range platformRegistry {
		dirs = append(dirs, p.ConfigDir())
	}
	return dirs
}

// PiConfigDir 是 Pi 平台的配置目录。
const PiConfigDir = ".pi"

// agentsSharedDir 是跨平台共享技能的根目录。
//
// 单独声明根（`.agents`，受管但不可由 CleanupEmptyDirs 删除）与下面的落盘点
// （`SharedSkillDir`），是因为二者在两个判断里角色不同：受管路径判断看根，
// 模板与清单认的是具体文件。
const agentsSharedDir = ".agents"

// SharedSkillDir 是跨平台共享技能的落盘目录（仓库内 POSIX 相对路径）。
//
// 技能正文平台无关，只落这一份：Pi 直接读共享根；OpenCode v2 的发现路径也
// 包含 `.agents/skills`（Project compatibility），只是优先级低于
// `.opencode/skills`——所以那边不能再留我们写的旧副本，否则旧内容会一直压过
// 共享根里的新内容。
const SharedSkillDir = agentsSharedDir + "/skills"

// PlatformShared 是共享模板的归属 id（非真实平台）。
//
// 共享技能随「任一平台已装配」纳入 update / 保留在清单里；把它归给 pi 或
// opencode 任一边都会让只有另一边的项目误判：要么 OpenCode-only 项目被当成
// 装了 Pi，要么 update 不再更新共享技能。
const PlatformShared = "shared"

// PlatformTemplate 是平台模板注册表里的一条。
type PlatformTemplate struct {
	// RelativePath 是仓库内 POSIX 相对路径。
	RelativePath string
	// Content 是模板内容。
	Content string
}

// PlatformTemplates 返回全部平台的模板集合。
//
// 这张表是 `specrune update` 的「应当是什么」与清单里「曾经写过什么」之间的
// 桥梁，也是 uninstall 判断「这个路径归不归我们」的依据。它必须与
// InstallPiPlatform / InstallOpencodePlatform / InstallSharedSkills 实际写出
// 的文件逐项一致——两边一旦漂移，uninstall 就会漏删（模板里有、清单里
// 没有）或误删（清单里有、模板里没有且无人认领）。
func PlatformTemplates() map[string]string {
	out := map[string]string{}
	// 共享技能正文只有一份，落位也只有一处（见 SharedSkillDir），所以这里不
	// 按平台各登记一条：落位同源，模板表天然去重；归属靠 PlatformOfTemplate
	// 单独判成 PlatformShared。
	for _, s := range assets.Skills() {
		out[SharedSkillDir+"/"+s.Name+"/"+s.Rel] = s.Content
	}
	// 各平台的落位由平台自己登记（platform_registry.go 的 Templates）。
	// 命令模板一源两落位（Pi 在 `.pi/prompts/specrune-*.md`、OpenCode 在
	// `.opencode/commands/specrune/*.md`）也由各平台登记各自的落位。
	for _, p := range platformRegistry {
		maps.Copy(out, p.Templates())
	}
	return out
}

// UpdateTemplateSet 组装 `specrune update` 本次应当落盘的完整模板集合。
//
// 放在 trellis 包而不是 cli 包，是因为它同时也是**差集检测的基准**：清单里
// 「有、而它没有」的键就是孤儿。守护测试要拿真实的清单跟真实的模板集合比，
// 若测试自己重拼一份模板集合，两处迟早漂移——而漂移的后果恰好是本缺陷本身
// （清单与模板覆盖面不一致）。共用这一个函数，守卫才守得住被守卫的代码。
func UpdateTemplateSet(cwd string) map[string]string {
	out := map[string]string{}

	// config.yaml 走「模板 + 用户段落」：整份覆盖会丢掉 monorepo 包声明。
	out[DirWorkflow+"/"+FileConfig] =
		PreserveExistingConfigSections(cwd, DefaultConfigYAML())
	out[DirWorkflow+"/.gitignore"] = TrellisGitignore()
	// workflow.md 由运行时解析（其中的 [workflow-state:*] 块被上下文编译读取），
	// 所以只能整份更新：按标签块做局部合并会留下一个路由标记与正文不配套的
	// 半新半旧文件，而那种文件解析出来的结果是错的。
	out[DirWorkflow+"/"+FileWorkflowMD] = DefaultWorkflowMD()

	// 平台模板只在「清单里已经有该平台的条目」时才纳入——目录存在不等于我们
	// 装的（用户可能比本工具更早就在用 Pi 或 OpenCode）。
	configured := ConfiguredPlatforms(cwd)
	for p, content := range PlatformTemplates() {
		if !configured[PlatformOfTemplate(p)] {
			continue
		}
		// 混合所有权文件（各平台 settings.json / codex hooks）的目标内容必须从
		// **当前磁盘内容**出发做键级合并：出厂模板会把用户键冲掉，而 update
		// 一旦把差异判成「模板升级」就静默覆盖——这是本函数此前最贵的一条
		// 数据丢失路径。合并函数与 init 写盘共用同一内核，两处不会漂移。
		if merge := mixedOwnershipMerge(p); merge != nil {
			raw, rerr := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(p)))
			if rerr == nil {
				var mergeable bool
				content, mergeable = merge(string(raw))
				if !mergeable {
					// 合并不了（非法 JSON / 结构不可控）→ 该路径不进模板集：
					// 本次 update 不写不删它，磁盘原样保留。
					continue
				}
			}
			// 读不到（文件不存在）→ 保持出厂模板：update 侧按 New 处理，
			// 等价 init 的 created。
		}
		out[p] = content
	}
	return out
}

// mixedOwnershipMerge 返回一个混合所有权文件的「目标 = merge(当前磁盘)」函数。
//
// 纯自有文件（整文件都是我们的）返回 nil——它们的目标就是出厂模板本身。
// 三个混合所有权文件都必须走合并：用户往 settings.json / hooks.json 里放的键
// 不能因为一次 update 就被模板覆盖。
func mixedOwnershipMerge(posixPath string) func(string) (string, bool) {
	switch posixPath {
	case codexplatform.HooksPath:
		return CodexHooksUpdateTemplate
	case ccplatform.SettingsPath:
		return ClaudeSettingsUpdateTemplate
	case piplatform.SettingsPath:
		return PiSettingsUpdateTemplate
	}
	return nil
}

// PlatformOfTemplate 返回一条受管模板路径所属的平台 id。
//
// update 靠它决定「这个模板要不要纳入本次更新」：只有清单里已有对应平台
// 条目的项目才认领该模板。返回空串表示不属于任何平台（不该发生，模板表
// 里目前只有四个平台的路径与共享技能；空串在调用方按「跳过」处理）。
func PlatformOfTemplate(posixPath string) string {
	normalized := toPosixPath(posixPath)
	// 共享技能根不属于单一平台：归 pi 会让 OpenCode-only 项目误报装了
	// Pi，归空串会让 update 不再更新技能、prune 把清单键当孤儿剪掉。
	if strings.HasPrefix(normalized, agentsSharedDir+"/") {
		return PlatformShared
	}
	for _, p := range platformRegistry {
		if strings.HasPrefix(normalized, p.ConfigDir()+"/") {
			return p.ID()
		}
	}
	return ""
}

// ConfiguredPlatforms 探测当前项目认领了哪些平台。
//
// 判据是**析取**（req:backend/storage-guidelines#platform-detection）：
//
//   - 清单里有该平台的模板条目——最精确，说明本工具确实写过它；
//   - 或磁盘上存在该平台的 ConfigDir——本工具 init 时必然创建的目录。
//
// 只看清单曾是唯一判据，于是清单缺一条就等于「平台没装」，而 UpdateTemplateSet
// 会因此把该平台的模板（含共享技能）整批排除，缺失文件永远补不回来；清单整份
// 损坏时更是全平台失配，update 退化成只认领 config.yaml / workflow.md。
//
// 加磁盘依据不会放宽删除面：BuildManagedRemovalPlan 仍只删清单里登记过的路径，
// 多认领只影响「update 会纳管哪些模板」。
//
// 返回的 map 里额外带一个 PlatformShared：共享技能不属于任何单一平台，只要
// 项目装过任一平台就随它一起纳入。
func ConfiguredPlatforms(cwd string) map[string]bool {
	out := map[string]bool{}
	hashes := LoadHashes(cwd)
	for tmpl := range PlatformTemplates() {
		if hashes[tmpl] == "" {
			continue
		}
		if owner := PlatformOfTemplate(tmpl); owner != "" {
			out[owner] = true
		}
	}
	for _, p := range platformRegistry {
		if !configDirImpliesInstalled(p) {
			continue
		}
		if isDir(filepath.Join(cwd, filepath.FromSlash(p.ConfigDir()))) {
			out[p.ID()] = true
		}
	}
	// 任一平台已装配，共享技能就随它一起纳入。
	platformConfigured := false
	for _, p := range platformRegistry {
		if out[p.ID()] {
			platformConfigured = true
			break
		}
	}
	if platformConfigured {
		out[PlatformShared] = true
	}
	return out
}

// isDir 报告路径是否是已存在的目录。
func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// PlatformInfo 是 `platforms` 命令展示的一条平台信息。
type PlatformInfo struct {
	// ID 是内部平台标识（清单与受管路径里用的那个）。
	// json tag 与上游 `trellis platforms --json` 的输出字段一致，切平台时脚本不用改。
	ID string `json:"id"`
	// DisplayName 是给用户看的名字。
	DisplayName string `json:"displayName"`
	// ConfigDir 是仓库内的配置目录（POSIX 相对路径，带尾斜杠）。
	ConfigDir string `json:"configDir"`
}

// ConfiguredPlatformInfos 返回当前项目已装配平台的展示信息。
//
// 与 ConfiguredPlatforms 的区别只在于带上名字和配置目录——`platforms`
// 命令要给人看，光给内部 id 没用。展示面（名字、目录）从平台 registry
// 派生（platform_registry.go），平台自身是唯一权威。
func ConfiguredPlatformInfos(cwd string) []PlatformInfo {
	configured := ConfiguredPlatforms(cwd)
	var out []PlatformInfo
	for _, p := range platformRegistry {
		if configured[p.ID()] {
			out = append(out, PlatformInfo{
				ID:          p.ID(),
				DisplayName: p.DisplayName(),
				ConfigDir:   p.ConfigDir() + "/",
			})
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
//   - 是受管根目录 → 返回。`.pi/` 空了也不删：删掉它之后 Pi 会认为这个项目
//     没有配置，而「配置为空」与「没有配置目录」对它来说是两件事。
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
// 目录删除必须从深到浅：先删 `.pi/skills/x/`，`.pi/skills/` 才可能变空、才
// 能被删掉。正序排会留下一条由空目录组成的尾巴。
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
