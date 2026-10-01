package trellis

import (
	"os"
	"path/filepath"
	"strings"
)

// 本文件实现清单自愈。
//
// 为什么需要它：早期的 init 用盲扫目录的方式算清单，于是把用户自己的运行时
// 数据（平台会话记录、聊天历史）也收了进去。那些清单已经写进了别人的仓库，
// 而 uninstall 对清单里的每一条都做 unlink——一份被污染的清单就是一颗定时
// 炸弹，而且它在被 uninstall 触发之前毫无症状。
//
// 修法不是「警告用户」，而是让它在下一次常规命令（update / uninstall）里
// 自动收敛：任何当前平台模板表不认领的条目，一律剪掉。

// PruneResult 是一次自愈的结果。
type PruneResult struct {
	// Pruned 是被剪掉的清单键（POSIX）。
	Pruned []string
	// Hashes 是剪完之后的清单。
	Hashes TemplateHashes
}

// PruneOptions 是自愈选项。
type PruneOptions struct {
	// Persist 为真时把结果写回磁盘。默认 true；dry-run 流程传 false。
	Persist *bool
}

// PruneOrphanManifestKeys 剪掉无人认领的清单条目。
//
// 保留规则，每一条都对应一类误删：
//
//  1. `.trellis/` 下的条目**恒保留**。uninstall 对整个 `.trellis/` 做整体
//     删除，清单准不准不影响数据丢失；而 update 要靠这些条目识别用户改过的
//     workflow.md / config.yaml。剪掉它们会让三向合并退化成「永远覆盖」。
//
//  2. 迁移清单里 from / to 出现过的路径保留。剪掉它们会让还没执行的重命名
//     迁移找不到源或目标，于是那次迁移永远卡在半途。
//
//  3. 其余路径：不在「当前已配置平台的模板并集」里就剪掉。
func PruneOrphanManifestKeys(cwd string, hashes TemplateHashes, options PruneOptions) (PruneResult, error) {
	persist := true
	if options.Persist != nil {
		persist = *options.Persist
	}

	// 已配置平台的模板并集。按 PlatformOfTemplate 归属过滤，而不是硬编码
	// 平台名：新平台（opencode）接入时如果漏改这里，它的清单条目会在
	// uninstall 的清单自愈阶段被当孤立数据剪掉——文件永远删不掉，且只在
	// 真正卸载时才暴露症状。
	known := map[string]bool{}
	migrationRoots := []string{}
	configured := ConfiguredPlatforms(cwd)
	for p := range PlatformTemplates() {
		if configured[PlatformOfTemplate(p)] {
			known[p] = true
		}
	}
	for _, item := range AllMigrations() {
		// 迁移路径按前缀保留，不只精确匹配：rename-dir 的源是目录，清单里
		// 记的是它下面的具体文件（`.pi/skills/specrune-meta/SKILL.md`）。
		// 只认 `.pi/skills` 这个键本身，会把整目录的清单键当孤儿剪光——
		// 而 dirHasManifestEntries 一旦查不到旧路径，这条迁移就永远被 Skip，
		// 文件留在旧位置成为永久孤儿。
		if item.From != "" {
			migrationRoots = append(migrationRoots, toPosixPath(item.From))
		}
		if item.To != "" {
			migrationRoots = append(migrationRoots, toPosixPath(item.To))
		}
	}

	result := PruneResult{Hashes: TemplateHashes{}}
	keys := make([]string, 0, len(hashes))
	for k := range hashes {
		keys = append(keys, k)
	}
	sortPosixPaths(keys)

	for _, rawKey := range keys {
		key := toPosixPath(rawKey)
		value := hashes[rawKey]

		if key == DirWorkflow || strings.HasPrefix(key, DirWorkflow+"/") {
			result.Hashes[key] = value
			continue
		}
		if known[key] {
			result.Hashes[key] = value
			continue
		}
		underMigration := false
		for _, root := range migrationRoots {
			if key == root || strings.HasPrefix(key, root+"/") {
				underMigration = true
				break
			}
		}
		if underMigration {
			result.Hashes[key] = value
			continue
		}
		result.Pruned = append(result.Pruned, key)
	}

	if persist && len(result.Pruned) > 0 {
		if err := SaveHashes(cwd, result.Hashes); err != nil {
			return result, err
		}
	}
	return result, nil
}

// =============================================================================
// 迁移清单
// =============================================================================

// MigrationKind 是迁移类型。
type MigrationKind string

const (
	// MigrationRename 重命名单个文件。
	MigrationRename MigrationKind = "rename"
	// MigrationRenameDir 重命名整个目录。
	MigrationRenameDir MigrationKind = "rename-dir"
	// MigrationDelete 删除一个文件。
	MigrationDelete MigrationKind = "delete"
	// MigrationSafeFileDelete 按哈希白名单删除一个已废弃文件。
	//
	// 与 delete 的区别：delete 只在 `--migrate` 下执行，而 safe-file-delete
	// 不需要该开关——它的安全性由「内容哈希必须命中白名单」保证，而不是由
	// 「用户记得加一个命令行开关」保证。
	MigrationSafeFileDelete MigrationKind = "safe-file-delete"
)

// MigrationItem 是一条迁移。
type MigrationItem struct {
	Type MigrationKind
	// From 是源路径（POSIX）。
	From string
	// To 是目标路径（POSIX），仅 rename / rename-dir 有。
	To string
	// Version 是引入这条迁移的版本。
	Version string
	// Description 是给人看的说明。
	Description string
	// Reason 解释为什么它会被单独提示（通常是「文件被改过」）。
	Reason string
	// AllowedHashes 是 safe-file-delete 的哈希白名单。为空表示永不自动删。
	AllowedHashes []string
}

// AllMigrations 返回全部历史迁移。
//
// 第一条：技能从 `.pi/skills` 搬到共享根 `.agents/skills`（正文改为两平台
// 同源后，Pi 侧落位随之迁移）。Version 用 0.1.1 而**不** bump
// ScaffoldVersion——后者抬高会让新 init 的项目版本高于二进制，触发「安装
// 版本高于工具」的降级闸门。当前版本窗口算不到这条迁移，它靠
// CollectOrphanedMigrations（源在、目标不在）生效。
//
// 想新增迁移就往这里加；破坏性变更才需要同步提升 ScaffoldVersion。
func AllMigrations() []MigrationItem {
	return []MigrationItem{
		{
			Type:        MigrationRenameDir,
			From:        ".pi/skills",
			To:          ".agents/skills",
			Version:     "0.1.1",
			Description: "Pi 技能目录迁移到共享根 .agents/skills",
		},
		// 子代理更名 trellis-* → specrune-*（去上游品牌残留）：文件名即代理
		// 名，旧文件不迁走会让 pi / opencode 同时加载两套角色定义。
		{
			Type:        MigrationRename,
			From:        ".pi/agents/trellis-implement.md",
			To:          ".pi/agents/specrune-implement.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-implement 更名为 specrune-implement",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/agents/trellis-check.md",
			To:          ".pi/agents/specrune-check.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-check 更名为 specrune-check",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/agents/trellis-research.md",
			To:          ".pi/agents/specrune-research.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-research 更名为 specrune-research",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/trellis-implement.md",
			To:          ".opencode/agents/specrune-implement.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-implement 更名为 specrune-implement",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/trellis-check.md",
			To:          ".opencode/agents/specrune-check.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-check 更名为 specrune-check",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/trellis-research.md",
			To:          ".opencode/agents/specrune-research.md",
			Version:     "0.1.1",
			Description: "子代理 trellis-research 更名为 specrune-research",
		},
	}
}

// ProtectedPaths 是任何迁移与模板更新都不得触碰的用户数据路径。
//
// `update` 把这里列出来不是为了「友好」，而是因为这几处是产品存在的理由：
// 规范、任务 PRD、journal。它们被模板覆盖等于用户的工作被覆盖。
var ProtectedPaths = []string{
	DirWorkflow + "/" + DirWorkspace,
	DirWorkflow + "/" + DirTasks,
	DirWorkflow + "/" + DirSpec,
	DirWorkflow + "/" + FileDeveloper,
	DirWorkflow + "/" + FileCurrentTask,
}

// IsProtectedPath 判断一个 POSIX 相对路径是否属于用户数据。
func IsProtectedPath(posixPath string) bool {
	for _, pp := range ProtectedPaths {
		if posixPath == pp || strings.HasPrefix(posixPath, pp+"/") {
			return true
		}
	}
	return false
}

// ReadInstalledVersion 读取 `.trellis/.version`。
//
// 读不到返回 "unknown" 而不是报错：版本号缺失时 update 走「跳过常规迁移、
// 仍应用模板更新」的路径，这是有意为之——一个不知道自己版本的旧项目，最需要
// 的恰恰是把模板更新到当前。
func ReadInstalledVersion(cwd string) string {
	raw, err := os.ReadFile(filepath.Join(cwd, DirWorkflow, FileVersion))
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(raw))
}

// WriteInstalledVersion 写入版本戳。
//
// 与 init 一致：**不带结尾换行**。上游写的是裸字符串；多一个字节不改变语义，
// 但会让两个实现交替写入时每次都产生一字节 diff。
func WriteInstalledVersion(cwd, version string) error {
	return WriteFileAtomic(filepath.Join(cwd, DirWorkflow, FileVersion), []byte(version), 0o644)
}

// IsPlaceholderVersion 判断版本串是否为构建占位符而非真实发布版本。
//
// 占位符有两个来源：cmd/specrune/main.go 的无 ldflags 兜底（0.1.0-dev）、
// Taskfile 在拿不到 git tag 时的兜底（0.0.0-dev）。它们表达的是「构建时
// 不知道版本」，不属于任何一次发布。历史上占位符经 update 落进
// `.trellis/.version` 并被反复提交（0.1.0-dev 与 0.0.0-dev 来回横跳），
// 而版本号的唯一来源是 git tag——所以版本戳与降级判定都必须绕开占位符：
// 它既证明不了「比项目新」，也证明不了「更旧」。git describe 在两个 tag
// 之间的输出（如 v0.3.0-2-g4d09c2d）不是占位符，可信。
func IsPlaceholderVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || v == "unknown" {
		return true
	}
	return strings.HasSuffix(v, "-dev")
}
