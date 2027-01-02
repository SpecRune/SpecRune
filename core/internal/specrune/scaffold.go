package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/spec"
	"specrune/internal/workflow"
)

// ScaffoldVersion 是本实现写入 `.specrune/.version` 的版本号。
//
// 取值独立于上游：把本实现的版本号伪装成某个上游版本会让后续的迁移判断建立在一条
// 假信息上。
const ScaffoldVersion = "0.1.0"

// DefaultConfigYAML 返回 `.specrune/config.yaml` 的初始内容。
//
// 键名与生效值必须与上游逐条一致：这个文件是跨工具共享的，第三方读取器只认键名和值，
// 注释写了什么它们不在乎。约束是「解析出的键值集合相同」，而不是「文件看起来像」。
//
// 上游模板里 session_commit_message 与 max_journal_lines 是未注释的（其余是注释掉的
// 示例）。这一区别有实际后果：注释掉它们本工具行为相同，但上游读取器会看到「用户没
// 配置」而走它自己的默认——两边默认值一旦漂移就是静默的行为差。
func DefaultConfigYAML() string {
	return `# SpecRune Configuration
# Project-level settings for the SpecRune workflow system.
#
# Every value below has a working default. Only uncomment what you need to
# change — leaving a value commented keeps it tracking the tool's default,
# which is what you want on upgrades.

#-------------------------------------------------------------------------------
# Session Recording
#-------------------------------------------------------------------------------

# Commit message used when auto-committing session record / task-archive changes.
session_commit_message: "chore: record session"

# Legacy (upstream reader compat): max lines per journal file before rotating.
# SpecRune no longer appends or rotates journal files; kept so upstream readers
# see the same key set.
max_journal_lines: 2000

#-------------------------------------------------------------------------------
# Session Auto-Commit
#-------------------------------------------------------------------------------

# Whether scripts auto-stage and auto-commit session record / task-archive changes.
#   true  (default): stage + commit after a session record write or a task archive.
#   false:           write files to disk only; you review and commit yourself.
# Set to false if .specrune/ is intentionally gitignored in your project.
# session_auto_commit: true

#-------------------------------------------------------------------------------
# Monorepo Packages
#-------------------------------------------------------------------------------

# Declare packages to scope spec injection per package. Omit entirely for a
# single-repo project — spec files then live directly under .specrune/spec/.
#
# packages:
#   api:
#     path: services/api
#     type: local
#   web:
#     path: apps/web
#     type: local
#     git: true          # separate git repo (multi-repo layout)
#
# Which package new tasks belong to by default.
# default_package: api

# Which packages' specs get injected into sub-agents.
#   active_task  - follow the active task's package (default)
#   [api, web]   - an explicit list
# spec_scope: active_task

#-------------------------------------------------------------------------------
# Context Injection Budgets (bytes)
#-------------------------------------------------------------------------------
#
# Sub-agent context is assembled from the curated jsonl manifests plus the
# task's prd.md / design.md / implement.md. These caps bound how much of it
# reaches the model. A single oversized spec file can otherwise consume the
# entire context and push out everything else — silently, from the model's
# point of view.
#
# max_total_bytes is the whole block: when entries run out of room, the rest
# still appear as index lines (or as dropped-with-reason in the snapshot), so
# audit tooling can explain what was left out. Raise it when a task genuinely
# needs more; lower it only to bound cost for a narrow task. A single dispatch
# can override it without touching this file: context compile --budget N.
#
# context_injection:
#   max_file_bytes: 24576       # per jsonl-referenced file
#   max_artifact_bytes: 65536   # per task artifact (prd / design / implement)
#   max_total_bytes: 131072     # whole block; --budget N overrides per call

#-------------------------------------------------------------------------------
# Spec Check
#-------------------------------------------------------------------------------
#
# The specs --check gate scans .specrune/spec/**. Auto-fix (specs --fix)
# repairs mechanically-detectable reference rot (index-ref / path-ref /
# index-orphan) and commits on its own.
#
# spec_check:
#   auto_commit: true        # false: fix files but never commit (CI: report only)
#   strict: false            # true: specs --verify missing links return exit 1

#-------------------------------------------------------------------------------
# Per-Turn Breadcrumb
#-------------------------------------------------------------------------------

# A prompt containing this keyword skips the per-turn workflow-state
# breadcrumb injection. Set to "" to disable the escape hatch.
# prompt_injection:
#   skip_keyword: no-specrune

#-------------------------------------------------------------------------------
# Lifecycle Hooks
#-------------------------------------------------------------------------------
#
# Commands run from the repo root on task lifecycle events. Hooks are
# fail-open: a failing hook warns and the lifecycle command continues.
# Each hook gets TASK_JSON_PATH in its environment.
#
# hooks:
#   after_create:  ["echo created $TASK_JSON_PATH"]
#   after_start:   []
#   after_finish:  []
#   after_archive: []

#-------------------------------------------------------------------------------
# Dispatch
#-------------------------------------------------------------------------------
#
# How each workflow phase runs. dispatch.mode is the global default:
#   auto   (default): dispatch a sub-agent that reads the jsonl manifests
#   inline:           run the phase in the main session, reading specs directly
#
# Per-phase keys override the global mode with inline or subagent. Omit them,
# or set auto, to follow dispatch.mode.
#
# Phase 3 (finish / commit / archive) has no dispatch behavior: there is no
# sub-agent to hand it to, so no finish key exists. Unknown keys here are
# ignored and reported by specrune doctor as warnings.
#
# dispatch:
#   mode: auto          # auto | inline
#   research: auto      # auto | inline | subagent
#   implement: auto
#   check: auto
`
}

// DefaultGitignore 返回 `.specrune/.gitignore` 的内容。
//
// 放在 `.specrune/` 内部而不是改写仓库根的 `.gitignore`：后者是用户的文件，工具反复
// 改写它会与用户的编辑冲突，也再没人敢手动编辑。
//
// 覆盖范围按「这棵树里会出现哪些未跟踪产物」逐条列，并与历史版本保持逐条对齐：这些
// 条目描述的是路径约定，同一个仓库被不同版本或不同工具读写时少写一条，用户就会在
// git status 里看到本不该出现的垃圾。多写一条的代价只是忽略了一个永远不会出现的路径。
//
// 末尾的 `.state/` 是本工具自有的观察数据（注入快照），删掉只丢历史、不丢状态。
func DefaultGitignore() string {
	return `# Machine-local and personal state. Not for sharing.

# Per-developer identity — read from the main checkout in linked worktrees.
.developer

# Current-task pointer (each developer works on a different task).
.current-task

# Session-/window-scoped runtime state.
.runtime/

# Loop state file.
.ralph-state.json

# Agent runtime files.
.agents/
.agent-log
.session-id

# Task directory runtime files.
.plan-log

# Atomic-write temp files.
*.tmp

# Update backup directories.
.backup-*

# Conflict-resolution temp files.
*.new

# SpecRune observation data (injection snapshots). Discardable:
# deleting this directory loses history, never state.
.state/

# Legacy workspace indexes (per-developer and the workspace overview). No longer
# generated (逐会话记录取代了它们，见 req:sessions-memory#record-no-index-file)；gitignore 不会解除已跟踪
# 文件的跟踪，旧仓库由 migrateLegacyWorkspaceIndex 做一次 git rm --cached。
workspace/index.md
workspace/*/index.md
`
}

// legacyWorkspaceIndexRules 是迁移要补进 `.specrune/.gitignore` 的规则，覆盖工作区总索引与
// 按开发者索引——两者都已停止生成（req:sessions-memory#record-no-index-file）。
var legacyWorkspaceIndexRules = []string{"workspace/index.md", "workspace/*/index.md"}

// migrateLegacyWorkspaceIndex 执行旧 index 的一次性解除跟踪（req:sessions-memory#record-no-index-file）。
//
// 两步：把规则补进 `.specrune/.gitignore`（gitignore 本身不解除已跟踪文件的跟踪），再对
// `git ls-files` 里仍在跟踪的旧 index 逐个 `git rm --cached`（本地文件与历史保留）。
// 非 git 仓库或 git 不可用时安静跳过——这是迁移，不是记录写入的前置。
func migrateLegacyWorkspaceIndex(repoRoot string) (string, error) {
	changedGitignore := ensureDefaultGitignoreRules(repoRoot, legacyWorkspaceIndexRules)

	// 先 `git ls-files` 判在跟踪中，避免对未跟踪路径报错。
	code, out, _, err := disk.RunGitFull(
		[]string{"ls-files", "--", disk.DirWorkflow + "/" + disk.DirWorkspace},
		repoRoot, disk.ProbeTimeout)
	if err != nil || code != 0 {
		if changedGitignore {
			return "已把旧 index 规则补进 `.specrune/.gitignore`（未检测到 git，跳过解除跟踪）。", nil
		}
		return "", nil
	}

	var tracked []string
	for _, line := range disk.NonEmptyLines(out) {
		rel := strings.TrimSpace(line)
		if strings.HasSuffix(rel, "/"+disk.FileRepoIndex) || rel == disk.DirWorkflow+"/"+disk.DirWorkspace+"/"+disk.FileRepoIndex {
			tracked = append(tracked, rel)
		}
	}
	if len(tracked) == 0 {
		if changedGitignore {
			return "已把旧 index 规则补进 `.specrune/.gitignore`（没有在跟踪中的旧 index）。", nil
		}
		return "", nil
	}

	args := append([]string{"rm", "--cached", "--"}, tracked...)
	if rcode, _, rmErr, rerr := disk.RunGitFull(args, repoRoot, disk.ProbeTimeout); rerr != nil || rcode != 0 {
		msg := strings.TrimSpace(rmErr)
		if msg == "" {
			msg = "未知错误"
		}
		return "", fmt.Errorf("git rm --cached 失败: %s", msg)
	}
	return fmt.Sprintf("已解除 %d 个旧 index 的跟踪: %s", len(tracked), strings.Join(tracked, ", ")), nil
}

// ensureDefaultGitignoreRules 确保 `.specrune/.gitignore` 含全部规则行。
//
// 与 write 的「存在即跳过」不同：这是纯增量合并，已有文件也要补规则——旧仓库的
// .gitignore 是上一版工具写的。返回是否改动。
func ensureDefaultGitignoreRules(repoRoot string, rules []string) bool {
	target := filepath.Join(disk.WorkflowDir(repoRoot), ".gitignore")
	existing, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		return false
	}
	lines := strings.Split(string(existing), "\n")
	present := map[string]bool{}
	for _, line := range lines {
		present[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, rule := range rules {
		if !present[rule] {
			missing = append(missing, rule)
		}
	}
	if len(missing) == 0 {
		return false
	}
	content := string(existing)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += strings.Join(missing, "\n") + "\n"
	if werr := disk.WriteFileAtomic(target, []byte(content), 0o644); werr != nil {
		return false
	}
	return true
}

// RemoveJournalMergeRule 撤除项目根 `.gitattributes` 里已废弃的 journal `merge=union` 规则
// （连同本工具曾整块追加的注释），幂等。
//
// journal 已由 `specrune import` 一次性迁移为逐会话记录、不再追加写入
// （req:sessions-memory#journal-to-session-conversion/req:sessions-memory#read-side-single-generation），该规则指向的文件不再产生，故整条撤除；
// 本工具不再向 `.gitattributes` 分发任何规则。文件被清空到只剩空白时删除之。
//
// 返回被改动的文件（仓库相对 POSIX 路径）；无文件、无规则时返回空串。
func RemoveJournalMergeRule(repoRoot string) (string, error) {
	target := filepath.Join(repoRoot, ".gitattributes")
	raw, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("读取 .gitattributes 失败: %w", err)
	}
	cleaned := stripJournalMergeRule(string(raw))
	if cleaned == string(raw) {
		return "", nil
	}
	if strings.TrimSpace(cleaned) == "" {
		if rerr := os.Remove(target); rerr != nil {
			return "", rerr
		}
		return ".gitattributes", nil
	}
	if werr := disk.WriteFileAtomic(target, []byte(cleaned), 0o644); werr != nil {
		return "", werr
	}
	return ".gitattributes", nil
}

// stripJournalMergeRule 删掉 journal `merge=union` 规则行，并连同紧邻其上的注释块一起
// 移除——那条规则过去由本工具按「注释若干行 + 规则行」整块追加，只删规则行会留下无主的注释。
func stripJournalMergeRule(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if journalMergeUnionRe.MatchString(line) {
			for len(out) > 0 && strings.HasPrefix(strings.TrimSpace(out[len(out)-1]), "#") {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

var journalMergeUnionRe = regexp.MustCompile(`journal-\*\.md\s+merge=union`)

// FileTasksKeep 是 `.specrune/tasks/.gitkeep`。它让空目录进入 git：任务目录本身必须被跟踪，
// 否则一次 clone 之后 tasks/ 不存在。
const FileTasksKeep = ".gitkeep"

// InitParams 是初始化输入。
type InitParams struct {
	Developer string
	// Packages 声明 monorepo 包；为空表示单仓库。值是包目录（相对仓库根）。
	Packages map[string]string
	// ProjectType 决定规范目录里落哪套模板。空值表示按磁盘线索探测；探测不出结果时按
	// fullstack 处理。
	ProjectType spec.SpecProjectType
	Force       bool
	// OverwriteDeveloper 只豁免 `.developer` 一个文件的「已存在即跳过」，服务「重设本机
	// 开发者身份」。其余文件不受影响；默认 false 维持幂等。
	OverwriteDeveloper bool
	// Recorder 收集本次真正写出的路径，供 `.template-hashes.json` 使用。为空时 InitProject
	// 自建一份，并通过 InitResult 回传。
	Recorder *WriteRecorder
}

// InitResult 是初始化结果。
type InitResult struct {
	RepoRoot  string
	Developer string
	// ProjectType 是本次实际使用的规范类型（已归一，不会是 unknown）。
	ProjectType string
	Created     []string
	Skipped     []string
	// Updated 是本次被覆写的文件（只有 Force 才会出现）。
	Updated []string
	// InitTask 是本次创建的加入任务目录名（未创建时为空）。
	InitTask string
	// Notes 是需要用户看一眼但不构成失败的提示。
	Notes []string
	// Recorder 是本次写出的路径集合。调用方应当用它调用 InitializeHashes 落盘
	// `.template-hashes.json`——清单是 uninstall / update 的所有权边界。
	Recorder *WriteRecorder
	// HashedFiles 是本次实际写入 `.template-hashes.json` 的条目数。
	HashedFiles int
}

// mergeConfigWrite 写 `.specrune/config.yaml`：唯一一个既不覆盖也不忽略模板缺键的入口。
//
// 四条分支对应四种现实：文件不存在（按模板建）、没给 --force（与通用 write 同语义：
// 内容等于模板才认领）、--force 但模板键已齐（不重写，只认领并留一条 Note）、
// --force 且缺键（把缺的键追加进用户文件，记入 Updated）。
//
// 不放进 InitProject 的闭包里：闭包无法单独测试，而这里的分支判断（尤其「无变化"]
// 也要认领哈希基线）是整条合并链路上最容易写错的一环。
func mergeConfigWrite(repoRoot, rel, template string, perm os.FileMode, force bool,
	recorder *WriteRecorder, res *InitResult) error {
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	if !disk.FileExists(abs) {
		if err := disk.WriteFileAtomic(abs, []byte(template), perm); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		res.Created = append(res.Created, rel)
		return nil
	}
	if !force {
		// 不解析、不报错：用户没让我们动这个文件，一份不合法但用户在编辑中的
		// config.yaml 不应拦下 `init`。
		if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(template) {
			recorder.Record(rel)
		}
		res.Skipped = append(res.Skipped, rel)
		return nil
	}
	current, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", rel, err)
	}
	merged, err := MergeConfigForForce(repoRoot, template)
	if err != nil {
		return err
	}
	if merged == string(current) {
		// 无变化：不重写（不碰 mtime、不制造无谓 diff），但必须认领——否则清单
		// 保留旧哈希，后续 update 会把用户改过的 config.yaml 判成「模板升级」覆盖。
		//
		// 不进 Skipped：那个列表的尾注是「要覆盖请显式传 --force」，而这里本来
		// 就是 --force，列进去等于让人对着自己刚传的旗标发呆。
		recorder.Record(rel)
		res.Notes = append(res.Notes,
			rel+"：模板键已齐，--force 未改动它（config.yaml 只补缺键，不覆盖用户内容）。")
		return nil
	}
	if err := disk.WriteFileAtomic(abs, []byte(merged), perm); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", rel, err)
	}
	recorder.Record(rel)
	res.Updated = append(res.Updated, rel)
	return nil
}

// InitProject 建立 `.specrune/` 目录结构。
//
// 默认不覆盖已有文件：init 在已有项目上被重复运行是常态，「重跑一次 init 就把用户的
// workflow.md 换回模板」是最容易让人失去信任的行为。要覆盖请显式传 Force。
func InitProject(repoRoot string, p InitParams) (*InitResult, error) {
	if repoRoot == "" {
		abs, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		repoRoot = abs
	}
	dev := strings.TrimSpace(p.Developer)
	if dev == "" {
		dev = disk.Developer(repoRoot)
	}
	if dev == "" {
		return nil, fmt.Errorf("缺少开发者身份。\n  传 --developer <名字>，或设置环境变量 " + disk.EnvDeveloper + "。")
	}

	// 这两个判断必须取 init 开始前的磁盘状态：本次 init 会自己写出 `.specrune/` 与
	// `.developer`，等写完再判就永远是「已经初始化过」，新同事的加入任务会被漏掉。
	workflowRoot := filepath.Join(repoRoot, disk.DirWorkflow)
	_, statErr := os.Stat(workflowRoot)
	isFirstInit := os.IsNotExist(statErr)
	hadDeveloperFile := disk.FileExists(filepath.Join(workflowRoot, disk.FileDeveloper))

	// spec 目录的判据同样取 init 开始前的磁盘状态：铺设发生在本次 init 内部，写完再判就
	// 永远是「已存在」。用 IsDir 排除同名普通文件的意外占位——那种坏状态让 mkdir 报错，
	// 比静默跳过更早暴露。
	specInfo, specStatErr := os.Stat(filepath.Join(workflowRoot, disk.DirSpec))
	specDirExisted := specStatErr == nil && specInfo.IsDir()

	// 闸门：拒绝把脚手架铺进文件系统根。写入不可逆（会在盘根创建 `.specrune/`），宁可报错。
	if disk.IsFilesystemRoot(repoRoot) {
		return nil, fmt.Errorf(
			"拒绝在文件系统根 %s 上初始化。\n"+
				"  请在具体的项目目录下执行，或用 --dir <项目路径> 指定。",
			repoRoot)
	}

	recorder := p.Recorder
	if recorder == nil {
		recorder = NewWriteRecorder()
	}

	res := &InitResult{RepoRoot: repoRoot, Developer: dev, Recorder: recorder}
	// write 按字面写字节，行终止符恒为 LF（对齐 TS 侧 fs.writeFileSync 的产出）。
	write := func(rel string, content string, perm os.FileMode) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if disk.FileExists(abs) && !p.Force {
			// 内容与本次模板逐字节一致时才认领：内容不同说明用户改过它，认领会把改动刷成
			// 哈希基线，后续 update 判成「模板升级」静默覆盖。历史条目由 InitializeHashes
			// 的 Merge 保留，不因不认领而丢失；用户自建文件也不该被认领。
			if raw, rerr := os.ReadFile(abs); rerr == nil && ComputeHash(string(raw)) == ComputeHash(content) {
				recorder.Record(rel)
			}
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := disk.WriteFileAtomic(abs, []byte(content), perm); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		res.Created = append(res.Created, rel)
		return nil
	}
	// writeConfig 是 config.yaml 的专用写入口：它不走「模板覆盖」语义。config.yaml 是用户
	// 数据，`--force` 对它做合并（补齐模板缺键），而不是整份覆写成模板。
	writeConfig := func(rel string, template string, perm os.FileMode) error {
		return mergeConfigWrite(repoRoot, rel, template, perm, p.Force, recorder, res)
	}
	writeHostNLForce := func(rel string, content string, perm os.FileMode, force bool) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := disk.FileExists(abs)
		if existed && !force && !p.Force {
			recorder.Record(rel)
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := disk.WriteTextHostNewline(abs, content, perm); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		if existed {
			res.Updated = append(res.Updated, rel)
		} else {
			res.Created = append(res.Created, rel)
		}
		return nil
	}
	mkdir := func(rel string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", rel, err)
		}
		res.Created = append(res.Created, rel+"/")
		return nil
	}

	// 这里每一项都必须是仓库内相对路径：下方的 mkdir 会把它们与 repoRoot 拼起来。
	// spec 目录不在这一批里：它的创建与铺设是同一件事，由 writeSpecDocs 内部的 mkdir
	// 完成且受 specDirExisted 闸门控制。
	// 不建 `.specrune/workspace/`（逐会话记录取代了共享 journal/index，旧仓库由 import 一次性
	// 迁移，req:sessions-memory#journal-to-session-conversion），也不预建 `.specrune/sessions/`
	// ——首次写入时 MkdirAll（req:sessions-memory#record-init-migration）。
	for _, d := range []string{
		disk.DirWorkflow,
		disk.DirWorkflow + "/" + disk.DirTasks,
		disk.DirWorkflow + "/" + disk.DirTasks + "/" + disk.DirArchive,
		disk.DirWorkflow + "/" + disk.DirState + "/" + disk.DirSnapshots,
	} {
		if err := mkdir(d); err != nil {
			return nil, err
		}
	}

	if err := writeConfig(disk.DirWorkflow+"/"+disk.FileConfig, DefaultConfigYAML(), 0o644); err != nil {
		return nil, err
	}
	// tasks/.gitkeep：空目录进不了 git，缺了它一次 clone 之后 tasks/ 就没了。
	if err := write(disk.DirWorkflow+"/"+disk.DirTasks+"/"+FileTasksKeep, "", 0o644); err != nil {
		return nil, err
	}
	if err := write(disk.DirWorkflow+"/"+disk.FileWorkflowMD, workflow.DefaultWorkflowMD(), 0o644); err != nil {
		return nil, err
	}
	// .version 与上游同样不带结尾换行（上游写的是裸字符串）：多一个换行不改变语义，但会让
	// 两边交替写入时每次都产生一个字节的 diff。
	if err := write(disk.DirWorkflow+"/"+disk.FileVersion, ScaffoldVersion, 0o644); err != nil {
		return nil, err
	}
	// .developer 走宿主换行那一组，内容是 name= 与 initialized_at= 两行。第二行是文件格式的
	// 一部分——少写它就看不出身份是什么时候建立的。
	devContent := fmt.Sprintf("name=%s\ninitialized_at=%s\n", dev, time.Now().Format("2006-01-02T15:04:05.000000"))
	if err := writeHostNLForce(disk.DirWorkflow+"/"+disk.FileDeveloper, devContent, 0o644, p.OverwriteDeveloper); err != nil {
		return nil, err
	}
	if err := write(disk.DirWorkflow+"/.gitignore", DefaultGitignore(), 0o644); err != nil {
		return nil, err
	}
	// 层文档按包自己的类型落——单仓库落 `spec/<layer>/`，monorepo 落
	// `spec/<pkg>/<layer>/`。包的类型必须从该包目录自身探测：monorepo 里前端包与
	// 后端包并存是常态，用根的类型会给一半的包铺错。
	projectType := spec.ResolveSpecProjectType(repoRoot, p.ProjectType)
	res.ProjectType = string(projectType)

	// spec 目录是用户领地：init 开始前它已存在就在本次零操作——不补铺缺文件、不覆盖、不认领
	// 清单条目。Force 的语义是「覆写本工具的脚手架」，不延伸到用户亲手维护的规范。
	if specDirExisted {
		res.Notes = append(res.Notes,
			"已跳过 spec/ 铺设：`.specrune/spec/` 已存在，视为用户领地，"+
				"本次未改动其中任何文件（--force 也不例外）。"+
				"如需重新铺设，删除该目录后重跑 init。")
	}
	packages := p.Packages
	packagesFromConfig := false
	if len(packages) == 0 {
		// config.yaml 已声明包时以声明为准：monorepo 项目裸跑重 init 不能往仓库根铺一套单仓
		// 规范目录，那会打破幂等。config 来源不回写 EnsureMonorepoConfig——写回同样的数据只会
		// 产生格式抖动。
		if cfg, cfgErr := config.LoadConfig(repoRoot); cfgErr == nil && cfg != nil {
			if declared := cfg.Packages(); declared != nil {
				packages = make(map[string]string, len(declared))
				for name, pc := range declared {
					packages[name] = pc.Path
				}
				packagesFromConfig = true
			}
		}
	}

	if len(packages) == 0 {
		if !specDirExisted {
			if err := spec.WriteSpecDocs(projectType, "", write, mkdir); err != nil {
				return nil, err
			}
		}
	} else {
		// 包声明必须落进 config.yaml，否则「init 铺出了 api/ 规范目录」与
		// 「task create --package api 说这个包不存在」会同时成立。
		if !packagesFromConfig {
			if err := EnsureMonorepoConfig(repoRoot, packages); err != nil {
				return nil, err
			}
		}
		names := make([]string, 0, len(packages))
		for name := range packages {
			names = append(names, name)
		}
		sortStrings(names)
		for _, name := range names {
			dir := spec.SanitizePkgName(name)
			if dir == "" {
				return nil, fmt.Errorf("包名 %q 去掉 scope 后为空，无法作为目录名", name)
			}
			pkgType := spec.ResolvePkgSpecProjectType(repoRoot, packages[name])
			// 包名校验照跑：空名在任何路径下都该报错。只有铺设本身受
			// specDirExisted 控制，与单仓分支同一判据。
			if !specDirExisted {
				if err := spec.WriteSpecDocs(pkgType, dir, write, mkdir); err != nil {
					return nil, err
				}
			}
		}
	}

	// 技能安装已从 init 移出：安装模式只有一个决策点（`skills --scope`），
	// init 只建平台无关的核心 `.specrune/`。旧项目里已有的项目级
	// `.agents/skills` 继续有效，但要切换全局需要显式迁移。
	projectSkills, hasProjectSkills, skillsManifestErr := LoadSkillsManifest(ProjectSkillsManifestPath(repoRoot))
	projectManaged, globalManaged := ManagedSkillsScopes(repoRoot)
	if skillsManifestErr != nil {
		// 清单存在但读不懂时不能当「没有清单」处理：所有权未知，提示用户先修。
		res.Notes = append(res.Notes,
			"项目技能清单无法读取，未确认技能所有权："+skillsManifestErr.Error()+
				"；先运行 `specrune doctor` 检查，再决定是否迁移。")
	} else if hasProjectSkills && projectSkills.Scope == SkillsScopeProject {
		if globalManaged {
			res.Notes = append(res.Notes,
				"检测到项目与全局两处都有受管技能；init 不会自动搬移。"+
					"用 `specrune skills migrate --scope global` 切到全局，或 `--scope project` 收拢到当前项目。")
		} else {
			res.Notes = append(res.Notes,
				"检测到项目级受管技能（.agents/skills）：项目级安装仍有效。"+
					"要切换到全局，运行 `specrune skills migrate --scope global`。")
		}
	} else if hasLegacyProjectSkills(repoRoot) {
		note := "检测到旧版 init 安装的项目共享技能 .agents/skills：项目级安装仍有效。" +
			"把它们纳入受管清单请运行 `specrune skills install --adapter <adapter> --scope project`；" +
			"纳入后再用 `specrune skills migrate --scope global` 切换到全局。"
		if globalManaged {
			note = "检测到项目旧版共享技能与全局受管技能并存；init 不会自动搬移。" +
				"先运行 `specrune skills install --adapter <adapter> --scope project` 纳入项目清单，" +
				"再用 `specrune skills migrate --scope global` 或 `--scope project` 统一切换。"
		}
		res.Notes = append(res.Notes, note)
	} else if globalManaged && !projectManaged {
		res.Notes = append(res.Notes,
			"当前使用 global 技能模式：技能在各宿主原生 global 技能目录，项目里只有 .specrune/。"+
				"要改为项目级，运行 `specrune skills migrate --scope project`。")
	}

	// 一次性迁移（req:sessions-memory#record-no-index-file）：旧 `workspace/<dev>/index.md` 解除跟踪。
	// 失败不阻塞 init——记录写入不依赖它。
	if note, merr := migrateLegacyWorkspaceIndex(repoRoot); merr != nil {
		res.Notes = append(res.Notes, "旧 index 解除跟踪失败（不阻塞初始化）: "+merr.Error())
	} else if note != "" {
		res.Notes = append(res.Notes, note)
	}

	// 所有权清单放在所有写入之后：清单记的是「本次写完之后磁盘上的样子」，早一步落盘就会
	// 漏掉后面的文件。重复 init（补装平台）用 merge，避免把其它平台的历史条目抹掉。
	hashed, herr := InitializeHashes(repoRoot, InitializeHashesOptions{
		TrackedPaths: recorder.Tracked(),
		Merge:        !isFirstInit,
	})
	if herr != nil {
		return nil, fmt.Errorf("写入 %s 失败: %w", disk.DirWorkflow+"/"+FileHashes, herr)
	}
	res.HashedFiles = hashed

	// 加入任务放在最后：前面的步骤失败时不该留下一个指向半成品目录的任务。
	taskName, terr := EnsureInitTasks(repoRoot, dev, isFirstInit, hadDeveloperFile)
	if terr != nil {
		// 加入任务创建失败不该让整个 init 失败：`.specrune/` 已经完整落盘。但此时
		// isFirstInit / hadDeveloperFile 的磁盘状态已被本次 init 改写，重跑 init 不会再走进
		// 任何建任务分支——提示手动创建或删掉重来。
		res.Notes = append(res.Notes, "加入任务创建失败（可手动 task create，或删除 .specrune 后重新 init）: "+terr.Error())
	} else if taskName != "" {
		res.InitTask = taskName
	}

	return res, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
