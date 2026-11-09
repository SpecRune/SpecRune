package specrune

import (
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/specrune/assets"
)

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

// migrationApplied 判断一条迁移是否已经应用完毕。判据是源路径已不存在，刻意不看目标。
func migrationApplied(cwd string, item MigrationItem) bool {
	if item.From == "" {
		return true
	}
	info, err := lstatIfPresent(filepath.Join(cwd, filepath.FromSlash(item.From)))
	if err != nil {
		return true
	}
	return info == nil
}

// pendingMigrationManifestRoots 返回尚未应用的迁移源路径（POSIX）。只收 From，不收 To：
// 收 To 会让已完成迁移的目标（如 .agents/skills）下的孤儿永远豁免。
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

func pathUnderAnyRoot(posixPath string, roots []string) bool {
	for _, root := range roots {
		if posixPath == root || strings.HasPrefix(posixPath, strings.TrimSuffix(root, "/")+"/") {
			return true
		}
	}
	return false
}

// manifestWriteSources 是「这条清单键能否追溯到本工具写入来源」的唯一判据：当前分发
// 资产登记表加上尚未执行的迁移源。不用进程内的 WriteRecorder，因为它活不过一次调用。
type manifestWriteSources struct {
	assets         map[string]bool
	migrationRoots []string
}

// newManifestWriteSources 采集判据。UpdateTemplateSet 会读盘，所以一次判定只调一次。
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

func (s manifestWriteSources) traces(posixPath string) bool {
	key := toPosixPath(posixPath)
	if s.assets[key] {
		return true
	}
	return pathUnderAnyRoot(key, s.migrationRoots)
}

// UntracedManifestKeys 返回清单里追不到本工具写入来源的键（POSIX，已排序）。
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

// PruneOrphanManifestKeys 剪掉追不到本工具写入来源的清单条目。
//
// 清单是 uninstall 的逐条 unlink 授权，只有能追溯到一次真实写入的条目才配留下。
// 未执行的迁移源保留（见 pendingMigrationManifestRoots），其余一律剪掉。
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
	MigrationRename         MigrationKind = "rename"
	MigrationRenameDir      MigrationKind = "rename-dir"
	MigrationDelete         MigrationKind = "delete"
	MigrationSafeFileDelete MigrationKind = "safe-file-delete"
)

// MigrationItem 是一条迁移。
type MigrationItem struct {
	Type        MigrationKind
	From        string // 源路径（POSIX）
	To          string // 目标路径（POSIX），仅 rename / rename-dir 有
	Version     string // 引入这条迁移的版本
	Description string // 给人看的说明
	Reason      string // 为什么它会被单独提示（通常是「文件被改过」）
	// AllowedHashes 是 safe-file-delete 的哈希白名单。为空表示永不自动删。
	AllowedHashes []string
}

// AllMigrations 返回全部历史迁移。
//
// Version 用 0.1.1 而不 bump ScaffoldVersion：后者抬高会让新 init 的项目版本高于
// 二进制，触发「安装版本高于工具」的降级闸门。
func AllMigrations() []MigrationItem {
	base := []MigrationItem{
		{
			Type:        MigrationRenameDir,
			From:        ".pi/skills",
			To:          ".agents/skills",
			Version:     "0.1.1",
			Description: "Pi 技能目录迁移到共享根 .agents/skills",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/agents/" + legacyAgentFileName("implement"),
			To:          ".pi/agents/specrune-implement.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-implement 更名为 specrune-implement",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/agents/" + legacyAgentFileName("check"),
			To:          ".pi/agents/specrune-check.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-check 更名为 specrune-check",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/agents/" + legacyAgentFileName("research"),
			To:          ".pi/agents/specrune-research.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-research 更名为 specrune-research",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/" + legacyAgentFileName("implement"),
			To:          ".opencode/agents/specrune-implement.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-implement 更名为 specrune-implement",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/" + legacyAgentFileName("check"),
			To:          ".opencode/agents/specrune-check.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-check 更名为 specrune-check",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/agents/" + legacyAgentFileName("research"),
			To:          ".opencode/agents/specrune-research.md",
			Version:     "0.1.1",
			Description: "子代理 " + LegacyUpstreamPrefix + "-research 更名为 specrune-research",
		},
		// 0.6.7：check 技能让名给同名子代理（技能与代理同名，宿主按名解析无法消歧）。
		// 技能目录改名统一走 rename-dir，且覆盖三个安装落位：共享根 .agents/skills、
		// Claude Code 的 .claude/skills，以及 0.1.1 之前的历史根 .pi/skills。
		{
			Type:        MigrationRenameDir,
			From:        ".agents/skills/specrune-check",
			To:          ".agents/skills/specrune-review",
			Version:     "0.6.7",
			Description: "check 技能更名 specrune-review（让名给同名子代理）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".pi/skills/specrune-check",
			To:          ".pi/skills/specrune-review",
			Version:     "0.6.7",
			Description: "check 技能更名 specrune-review（历史 .pi/skills 根）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".claude/skills/specrune-check",
			To:          ".claude/skills/specrune-review",
			Version:     "0.6.7",
			Description: "check 技能更名 specrune-review（Claude Code 技能根）",
		},
		// 0.7.5：continue 与 OpenCode 内置 /continue（/sessions 的别名）共享词根，
		// TUI 补全里并排出现容易误选；技能与命令一起改名 specrune-next，旧名不留别名。
		// 技能落三个根：共享 .agents/skills、Claude Code 的 .claude/skills
		// （ccplatform.SkillsDir），以及 0.1.1 之前的历史根 .pi/skills（与 channelSkillRoots
		// 同一覆盖判据）。命令同样按平台各一份：OpenCode、Pi prompt、Claude。
		{
			Type:        MigrationRenameDir,
			From:        ".agents/skills/specrune-continue",
			To:          ".agents/skills/specrune-next",
			Version:     "0.7.5",
			Description: "continue 技能更名 specrune-next（避让 OpenCode 内置 /continue）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".pi/skills/specrune-continue",
			To:          ".pi/skills/specrune-next",
			Version:     "0.7.5",
			Description: "continue 技能更名 specrune-next（历史 .pi/skills 根）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".claude/skills/specrune-continue",
			To:          ".claude/skills/specrune-next",
			Version:     "0.7.5",
			Description: "continue 技能更名 specrune-next（Claude Code 技能根）",
		},
		{
			Type:        MigrationRename,
			From:        ".opencode/commands/specrune/continue.md",
			To:          ".opencode/commands/specrune/next.md",
			Version:     "0.7.5",
			Description: "continue 命令更名 next（OpenCode）",
		},
		{
			Type:        MigrationRename,
			From:        ".pi/prompts/specrune-continue.md",
			To:          ".pi/prompts/specrune-next.md",
			Version:     "0.7.5",
			Description: "continue 命令更名 next（Pi prompt）",
		},
		{
			Type:        MigrationRename,
			From:        ".claude/commands/specrune-continue.md",
			To:          ".claude/commands/specrune-next.md",
			Version:     "0.7.5",
			Description: "continue 命令更名 next（Claude Code 命令）",
		},
		// 0.8.4：spec-bootstrap 扩展为 setup（项目初始化 + 规范 bootstrap/refresh）。
		// 旧名在三个安装落位都可能留有副本：共享根、Claude Code 技能根与 0.1.1 之前的
		// 历史根 .pi/skills。统一登记 rename-dir：目标已存在时由 DropSource 清源，
		// 目标不存在时搬过去，不保留别名。
		{
			Type:        MigrationRenameDir,
			From:        ".agents/skills/specrune-spec-bootstrap",
			To:          ".agents/skills/specrune-setup",
			Version:     "0.8.4",
			Description: "spec-bootstrap 技能更名 specrune-setup（扩展为项目初始化 + 规范 bootstrap）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".pi/skills/specrune-spec-bootstrap",
			To:          ".pi/skills/specrune-setup",
			Version:     "0.8.4",
			Description: "spec-bootstrap 技能更名 specrune-setup（历史 .pi/skills 根）",
		},
		{
			Type:        MigrationRenameDir,
			From:        ".claude/skills/specrune-spec-bootstrap",
			To:          ".claude/skills/specrune-setup",
			Version:     "0.8.4",
			Description: "spec-bootstrap 技能更名 specrune-setup（Claude Code 技能根）",
		},
	}
	sweeps := retiredSkillSweeps(retiredSkills, liveSkillNames())
	base = dropRenamesOfRetiredSkills(base, sweeps)

	// 废弃资产的清理条目单列在后面：它们是本机制**首次投入使用**（req:cli-commands#safe-file-delete），
	// 与上面那批「搬家」迁移不是一回事，混在一起会让两种语义互相掩盖。
	return append(base, append(channelSkillDeletes(), retiredSkillDeletes(sweeps)...)...)
}

// liveSkillNames 返回当前嵌入资产里分发的技能名集合。
//
// 判「某技能是否退役」只认这一处事实：盘上的同名目录是工具留下的残留还是用户
// 自己写的，内容上区分不了，而「当前版本不再分发它」是确定的。
func liveSkillNames() map[string]bool {
	live := map[string]bool{}
	for _, f := range assets.Skills() {
		live[f.Name] = true
	}
	return live
}

// retiredSkillSweeps 挑出登记簿里当前已不再分发的技能。
//
// 判定读资产而不读登记簿的某个开关：撤回一个技能只需把目录加回 assets/skills/，
// 删除条目自动失效，不需要额外的回滚动作。
func retiredSkillSweeps(registry []retiredSkillSource, live map[string]bool) []retiredSkillSource {
	var out []retiredSkillSource
	for _, s := range registry {
		if !live[s.Skill] {
			out = append(out, s)
		}
	}
	return out
}

// dropRenamesOfRetiredSkills 剔除与退役技能源路径重合的更名条目。
//
// 更名把旧路径搬到新名，删除要求旧名与新名都不存在：同一技能既更名又退役时，
// 改名会先搬走目录，删除条目只认新名，用户手改过而被整体保留的旧目录就永远
// 漏删。判据必须是精确相等——更名条目也指向 `.pi/agents/…` 这类相邻路径，
// 前缀匹配会误伤。
func dropRenamesOfRetiredSkills(items []MigrationItem, sweeps []retiredSkillSource) []MigrationItem {
	retiredFrom := map[string]bool{}
	for _, root := range channelSkillRoots {
		for _, s := range sweeps {
			retiredFrom[root+"/"+s.Skill] = true
		}
	}
	out := make([]MigrationItem, 0, len(items))
	for _, item := range items {
		if (item.Type == MigrationRename || item.Type == MigrationRenameDir) && retiredFrom[item.From] {
			continue
		}
		out = append(out, item)
	}
	return out
}

// retiredSkillDeletes 把退役技能展开成 safe-file-delete 条目。
//
// 哈希取登记簿里的退役正文现算（ComputeHash 产物，CRLF 已归一）——白名单只放行
// 「从未被用户改过」的副本；被改过的留着并在 update 时提示。
func retiredSkillDeletes(sweeps []retiredSkillSource) []MigrationItem {
	var out []MigrationItem
	for _, s := range sweeps {
		rels := make([]string, 0, len(s.Files))
		for rel := range s.Files {
			rels = append(rels, rel)
		}
		sortPosixPaths(rels)
		for _, root := range channelSkillRoots {
			for _, rel := range rels {
				out = append(out, MigrationItem{
					Type:          MigrationSafeFileDelete,
					From:          root + "/" + s.Skill + "/" + rel,
					Version:       s.Version,
					Description:   "移除 v" + s.Version + " 已合并的 " + s.Skill + " 技能：" + rel,
					Reason:        s.Reason,
					AllowedHashes: []string{ComputeHash(s.Files[rel])},
				})
			}
		}
	}
	return out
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

// channelSkillRoots 是该 skill 可能落位过的三个根。停得更早的用户（0.1.1 之前、
// 从未跑过 rename-dir 迁移）文件仍在 .pi/skills 下，只覆盖 .agents 会漏掉他们
// （req:cli-commands#delete-decision-record 判据 2）；旧版 Claude 安装层又实际
// 写过 .claude/skills/<name>/…，漏掉它同样的清理会静默失效。
var channelSkillRoots = []string{".agents/skills", ".claude/skills", ".pi/skills"}

// channelSkillDeletes 生成 specrune-channel 的 18 条 safe-file-delete 条目。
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
// 规范、任务 PRD、逐会话记录。它们被模板覆盖等于用户的工作被覆盖。
//
// 刻意**不**含 `workspace/`：import 在 journal 转换完成后整树删除它
// （10-26，req:sessions-memory#journal-to-session-conversion），把它留在这里
// 会让「不再需要」与「永不删」直接打架。因此它既不是 update 的保护区，也不再
// 拦得住删除类迁移；import 的保护面独立在 specrune.LegacyRootCleanup 里
// （坏块时保留整树）。
var ProtectedPaths = []string{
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
