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
// 修法不是「警告用户」，而是让它在下一次常规命令（update / uninstall / ablate）里
// 自动收敛：追不到本工具写入来源的条目，一律剪掉并逐条报给用户。判据见本文件下半
// 部分的「归属判据」——它曾经是「当前平台模板表不认领」，那个口径说不清 `.specrune/`
// 侧（那里的条目大多只来自盲扫），于是被归属判据取代。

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

// migrationApplied 判断一条迁移是否已经应用完毕。
//
// 判据是「源还在不在」，与 CollectOrphanedMigrations 一致（源在 = 这次搬家
// 还没发生）。它刻意**不看目标**：源不在就是搬完了，无论目标当时在不在。
//
// 为什么必须可复用而不是在调用点内联：这个判断有两个消费者——剪枝保留规则 2
// 与差集报告的排除项——而任一侧判错的后果是对同一个键给出相反结论。
func migrationApplied(cwd string, item MigrationItem) bool {
	if item.From == "" {
		return true
	}
	info, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.From)))
	if err != nil {
		// 读不到源（权限等真错误）时按「已应用」处理，即不豁免：宁可多报一条，
		// 也不在一个自己都读不清的路径上开永久盲区。
		return true
	}
	return info == nil
}

// pendingMigrationManifestRoots 返回**尚未应用**的迁移的源路径（POSIX）。
//
// 「清单键是否落在某条还没搬完的家之下」有两个消费者——剪枝保留规则 2 与
// 差集报告的排除项——所以它们必须读同一份来源。各自遍历一遍 AllMigrations()
// 看着无害，但任一侧漏掉 safe-file-delete 的 From（例如），差集报告就会把
// 「等着被迁移搬走的文件」说成「不再被分发」，而剪枝又在同一时刻保留它。
// 一个机制两处各写一遍，症状是自相矛盾的报告。
//
// 只收 `From`，绝不收 `To`。`To` 是迁移**完成后**受管文件的当前落位，它理应
// 在模板集合里；不在，就说明它确实已经停分发——而那正是本机制要报的东西。
// 把 `To` 也豁免掉会造成一个永久盲区：`.agents/skills` 是 v0.1.1 rename-dir 的
// `To`，于是每一个 skill 路径都被永久豁免，而那恰恰是孤儿第一次发作
// （specrune-channel）的目录。排除项本意是保护「待执行的源」，把已完成迁移的
// 目标也一起豁免，等于在出事的路径上留了一个永远看不见的地方。
func pendingMigrationManifestRoots(cwd string) []string {
	var roots []string
	for _, item := range AllMigrations() {
		if item.From == "" || migrationApplied(cwd, item) {
			continue
		}
		roots = append(roots, toPosixPath(item.From))
	}
	return roots
}

// pathUnderAnyRoot 判断路径是否落在某个根之下（含相等）。
//
// 按前缀而非精确匹配：rename-dir 的源是目录，清单里记的是它下面的具体文件
// （`.pi/skills/specrune-meta/SKILL.md`）。只认 `.pi/skills` 这个键本身，会把
// 整目录的清单键当孤儿剪光——而 dirHasManifestEntries 一旦查不到旧路径，那条
// 迁移就永远被 Skip，文件留在旧位置成为永久孤儿。
func pathUnderAnyRoot(posixPath string, roots []string) bool {
	for _, root := range roots {
		if posixPath == root || strings.HasPrefix(posixPath, strings.TrimSuffix(root, "/")+"/") {
			return true
		}
	}
	return false
}

// =============================================================================
// 归属判据：一条清单键是谁写出来的
// =============================================================================

// manifestWriteSources 是「这条清单键能不能追溯到本工具的写入来源」的唯一判据。
//
// 来源只有一处：**分发资产登记表** `UpdateTemplateSet(cwd)`，外加尚未执行的
// 迁移的源路径。剪枝保留、删除计划的口径、守护测试三方都读它——一个机制两处
// 各写一遍的症状就是同一个键在三处得到三种结论（`pendingMigrationManifestRoots`
// 的同一条纪律，换个消费者而已）。
//
// 为什么不用 `WriteRecorder.TrackedPaths`：它是**进程内**的写入记录，init 一返回
// 就不存在了，而清单是跨进程、跨版本的数据文件。拿一个活不过一次调用的来源去
// 判定一份长期记录的归属，判据会在最需要它的那一时刻是空的。
//
// 为什么登记表取 `UpdateTemplateSet` 而不是 `PlatformTemplates`：前者多两项
// `.specrune/` 资产（`config.yaml` / `workflow.md`），而那恰好是 `.specrune/` 下
// 唯一需要保留清单条目的两处（见 PruneOrphanManifestKeys 保留规则 1）。
type manifestWriteSources struct {
	// assets 是当前版本分发的资产（POSIX 相对路径集合）。
	assets map[string]bool
	// migrationRoots 是尚未执行的迁移的源，按**前缀**匹配而非集合成员。
	migrationRoots []string
}

// newManifestWriteSources 采集判据。
//
// `UpdateTemplateSet` 会读盘（config.yaml 的用户段落要合并、已配置平台要看清单），
// 所以它只能在一次判定里调一次，而不是每条清单键调一次。
func newManifestWriteSources(cwd string) manifestWriteSources {
	assets := map[string]bool{}
	for p := range UpdateTemplateSet(cwd) {
		assets[p] = true
	}
	return manifestWriteSources{
		assets:         assets,
		migrationRoots: pendingMigrationManifestRoots(cwd),
	}
}

// traces 报告这条清单键能否追溯到本工具的写入来源。
func (s manifestWriteSources) traces(posixPath string) bool {
	key := toPosixPath(posixPath)
	if s.assets[key] {
		return true
	}
	// 待执行迁移的源必须按前缀匹配：rename-dir 的源是目录，清单里记的是它下面
	// 的具体文件（理由见 pathUnderAnyRoot）。
	return pathUnderAnyRoot(key, s.migrationRoots)
}

// UntracedManifestKeys 返回清单里追不到本工具写入来源的键（POSIX，已排序）。
//
// 「追不到」= 既不在当前版本分发的资产登记表里，也不在任何尚未执行的迁移的源
// 之下，也就是**本工具没有任何一次运行写过它**。
//
// 这个缺口是真实存在的：`InitializeHashes` 对 `.specrune/` 走无差别递归扫描
// （`templatehash.go` 的 `collectHashableFiles`），从 `.specrune/` 往上问的
// 「谁写的」从来没有被问过，所以用户自己丢进 `.specrune/` 的文件也会被登记成
// 受管条目。本函数是那份缺失答案的显式形态，守护测试读它。
//
// 递归扫描**故意保留**，但保住它的理由要说准：workflow.md / config.yaml 的清单
// 条目只可能来自这次扫描——`InitializeHashes` 的 TrackedPaths 分支显式跳过
// `.specrune/`——而这两条是 update 三向合并的基线。保住的是**这两个条目的来源**，
// 不是「盲扫整体是合并基线」：`AnalyzeChanges` 的分类循环只遍历 templates 的 key，
// `.specrune/` 下不在模板集合里的键对三向合并一个值都求不出来。
//
// 所以本函数判出的键由 `PruneOrphanManifestKeys` 剪掉，并由用户可见的逐条报告
// 告知，而不是「留着不动」。
func UntracedManifestKeys(cwd string, hashes TemplateHashes) []string {
	sources := newManifestWriteSources(cwd)

	keys := make([]string, 0, len(hashes))
	for k := range hashes {
		keys = append(keys, k)
	}
	sortPosixPaths(keys)

	var out []string
	for _, k := range keys {
		if !sources.traces(k) {
			out = append(out, toPosixPath(k))
		}
	}
	return out
}

// =============================================================================
// 清单自愈
// =============================================================================

// PruneOrphanManifestKeys 剪掉追不到本工具写入来源的清单条目。
//
// 判据不是「看起来像不像孤儿」，而是**归属**：一条条目只有能追溯到一次真实的
// 写入才配留在清单里。清单不是缓存——它是 uninstall 的逐条 unlink 授权，而用户
// 没法从清单本身分辨一条授权到底该不该生效（本工具写的？还是它只是碰巧躺在
// 受管目录里被扫进去的？）。留着后者等于留着一份我们自己都不认的授权。
//
// 保留规则：
//
//  1. **能追溯到写入来源的键**保留，`.specrune/` 侧具体就是 `config.yaml` 与
//     `workflow.md`。update 的三向合并对**模板集合的 key** 求值
//     （`AnalyzeChanges` 的分类循环遍历 templates），所以剪掉这两条会让用户改过
//     的 workflow.md / config.yaml 识别不出来，退化成「永远覆盖」。
//     反过来说：不在模板集合里的 `.specrune/` 键（用户的笔记、自己放的脚本、
//     本工具早已不写的历史文件）对三向合并一个值都求不出来，剪掉它们不损失
//     任何合并精度——这正是规则 1 能从「`.specrune/` 恒保留」收窄的依据。
//
//  2. **尚未执行**的迁移，其源路径下的条目保留。剪掉它们会让还没执行的重命名
//     迁移找不到源（rename-dir 的 dirHasManifestEntries 因此查不到），于是那次
//     迁移永远卡在 Skip，文件留在旧位置成为永久孤儿。
//     只认「未执行的源」，不认 `To`：迁移完成后 `To` 就是受管文件的当前落位，
//     不在模板并集里说明它确实已停分发，该被剪掉并被报出来。见
//     pendingMigrationManifestRoots。
//
//  3. 其余键剪掉，包含 `.specrune/` 下本工具从没生成过的文件。剪掉不改变任何
//     删除结果——`.specrune/` 无论如何会被整树删掉；剪掉的只是那句「这是本工具
//     生成的」声明，以及 `.specrune/` 之外那些键附带的 unlink 授权。
func PruneOrphanManifestKeys(cwd string, hashes TemplateHashes, options PruneOptions) (PruneResult, error) {
	persist := true
	if options.Persist != nil {
		persist = *options.Persist
	}

	sources := newManifestWriteSources(cwd)

	result := PruneResult{Hashes: TemplateHashes{}}
	keys := make([]string, 0, len(hashes))
	for k := range hashes {
		keys = append(keys, k)
	}
	sortPosixPaths(keys)

	for _, rawKey := range keys {
		key := toPosixPath(rawKey)
		if sources.traces(key) {
			result.Hashes[key] = hashes[rawKey]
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
	base := []MigrationItem{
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
	// 废弃资产的清理条目单列在后面：它们是本机制**首次投入使用**（req:cli-commands#safe-file-delete），
	// 与上面那批「搬家」迁移不是一回事，混在一起会让两种语义互相掩盖。
	return append(base, channelSkillDeletes()...)
}

// channelSkillFiles 列出 v0.1.2 随整个 channel 特性一并删除的
// specrune-channel skill 的 6 个文件，以及它们各自的内容哈希。
//
// 哈希**必须**是 ComputeHash 的产物。手工用 sha256sum / PowerShell 复算会因
// 换行与 BOM 处理差异得到不同值，而失配的后果是文件永远不被清理——
// 静默失效、不报错，下一次 update 也照样「成功」（req:cli-commands#delete-contract）。
var channelSkillFiles = []struct {
	rel  string
	hash string
}{
	{"SKILL.md", "8cc907716da3984b27024f466923d44f2937f59e4eb778832c0e50bd65ed5db1"},
	{"references/command-reference.md", "6b4b58360f805e303bb7cf6b8d82b3de42de0e735a82c0c63a3a251773b0d7e0"},
	{"references/forum.md", "7ad9fd42d4106cb5e709ad913d8383e3b9fe1ac03c8816fe1d977c039034522b"},
	{"references/progress-debugging.md", "cb10cb642fb3f0b0c89b1aecf5642b3e1ce832ca89198694d8447d118261c51e"},
	{"references/workers.md", "060ccbedf620a32cfa30aa9cbc520b3a73e7ef03188903fcc690adc4cde21c1c"},
	{"references/workflows.md", "42a37ff220fdec6ae88b7d238fe4f8324c0d787e7ec4e8eb06866b853753b59b"},
}

// channelSkillRoots 是该 skill 可能落位过的两个根。停得更早的用户（0.1.1 之前、
// 从未跑过 rename-dir 迁移——那需要 --migrate）文件仍在 .pi/skills 下，
// 只覆盖 .agents 会漏掉他们（req:cli-commands#delete-decision-record 判据 2）。
var channelSkillRoots = []string{".agents/skills", ".pi/skills"}

// channelSkillDeletes 生成 specrune-channel 的 12 条 safe-file-delete 条目。
//
// 为什么逐文件列而不是给一条目录级条目：本机制只认单个文件（From 指向文件），
// 不递归目录。逐文件列还带来一个好处——删完最后一个文件时 CleanupEmptyDirs
// 会把空目录一并收掉，不需要额外处理目录残留。
func channelSkillDeletes() []MigrationItem {
	var out []MigrationItem
	for _, root := range channelSkillRoots {
		for _, f := range channelSkillFiles {
			out = append(out, MigrationItem{
				Type:        MigrationSafeFileDelete,
				From:        root + "/specrune-channel/" + f.rel,
				Version:     "0.1.2",
				Description: "移除 v0.1.2 已删除的 specrune-channel skill：" + f.rel,
				Reason: "`specrune channel` 命令组已整体删除，残留 skill 会教模型运行不存在的命令；" +
					"而它的 description 精准命中「派 agent」「跨 agent 评审」这类高频意图",
				AllowedHashes: []string{f.hash},
			})
		}
	}
	return out
}

// ProtectedPaths 是任何迁移与模板更新都不得触碰的用户数据路径。
//
// `update` 把这里列出来不是为了「友好」，而是因为这几处是产品存在的理由：
// 规范、任务 PRD、journal、逐会话记录。它们被模板覆盖等于用户的工作被覆盖。
var ProtectedPaths = []string{
	DirWorkflow + "/" + DirWorkspace,
	DirWorkflow + "/" + DirTasks,
	DirWorkflow + "/" + DirSpec,
	DirWorkflow + "/" + DirSessions,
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

// ReadInstalledVersion 读取 `.specrune/.version`。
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
// `.specrune/.version` 并被反复提交（0.1.0-dev 与 0.0.0-dev 来回横跳），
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
