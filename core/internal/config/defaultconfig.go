package config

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
