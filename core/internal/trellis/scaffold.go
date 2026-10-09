package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ScaffoldVersion 是本实现写入 `.trellis/.version` 的版本号。
//
// 它与上游的版本号语义相同（「这份 `.trellis/` 是按哪个版本生成的」），
// 但取值独立：把本实现的版本号伪装成某个上游版本会让后续的迁移判断
// 建立在一条假信息上。
const ScaffoldVersion = "0.1.0"

// DefaultConfigYAML 返回 `.trellis/config.yaml` 的初始内容。
//
// 注释文案是自撰的（clean-room），但**键名与生效值必须与上游逐条一致**：
// 这个文件是跨工具共享的，第三方读取器（上游的 Python 脚本、别人写的 IDE
// 插件）只认键名和值，注释写了什么它们不在乎。所以这里的约束是
// 「解析出的键值集合相同」，而不是「文件看起来像」。
//
// 上游模板里 `session_commit_message` 和 `max_journal_lines` 是**未注释的**
// （其余是注释掉的示例）。这一区别
// 有实际后果：把它们注释掉，本工具靠内置默认值行为相同，但上游读取器
// 会看到「用户没配置」而走它自己的默认——两边默认值一旦漂移就是静默的行为差。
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

# Commit message used when auto-committing journal / index changes.
session_commit_message: "chore: record journal"

# Maximum lines per journal file before rotating to a new one.
max_journal_lines: 2000

#-------------------------------------------------------------------------------
# Session Auto-Commit
#-------------------------------------------------------------------------------

# Whether scripts auto-stage and auto-commit journal / task-archive changes.
#   true  (default): stage + commit after a journal write or a task archive.
#   false:           write files to disk only; you review and commit yourself.
# Set to false if .trellis/ is intentionally gitignored in your project.
# session_auto_commit: true

#-------------------------------------------------------------------------------
# Monorepo Packages
#-------------------------------------------------------------------------------

# Declare packages to scope spec injection per package. Omit entirely for a
# single-repo project — spec files then live directly under .trellis/spec/.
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
# context_injection:
#   max_file_bytes: 32768       # per jsonl-referenced file
#   max_artifact_bytes: 65536   # per task artifact (prd / design / implement)
#   max_total_bytes: 131072     # whole block

#-------------------------------------------------------------------------------
# Per-Turn Breadcrumb
#-------------------------------------------------------------------------------

# A prompt containing this keyword skips the per-turn workflow-state
# breadcrumb injection. Set to "" to disable the escape hatch.
# prompt_injection:
#   skip_keyword: no-trellis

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
# Codex
#-------------------------------------------------------------------------------

# How Codex consumes spec context.
#   auto   (default): dispatch a sub-agent that reads the jsonl manifests
#   inline:           load specs through skills in the main session
# codex:
#   dispatch_mode: auto
`
}

// DefaultWorkflowMD 返回 `.trellis/workflow.md` 的初始内容。
//
// 结构必须与上游一致，因为解析器靠这些标记工作：
//
//	## Phase Index                          阶段索引段
//	### Phase N: <Name>                     索引内的阶段分组
//	[workflow-state:STATUS] ... [/STATUS]   逐轮面包屑的唯一真值来源
//	#### N.M <Title>                        可单独加载的步骤
//	[Platform, ...] ... [/...]              平台限定块
//
// 正文文案是本实现自撰的：格式要兼容，措辞不必。逐字复制上游文案会把
// 本实现变成上游的镜像，而镜像无法独立演进。
func DefaultWorkflowMD() string {
	return `# Development Workflow

This document defines how a development session runs in this repository. It is
read by the AI at session start and parsed by tooling for the per-turn state
breadcrumb. Change it deliberately — the blocks below are load-bearing.

## Core Principles

1. **Specs before code.** Spec files under ` + "`.trellis/spec/`" + ` describe how this project
   does things. Read the relevant ones before writing code that touches them.
2. **One active task at a time.** Work is scoped to a task. The per-turn
   breadcrumb reports which one, and its state decides what happens next.
3. **Artifacts are the handoff.** Requirements, design and plan live in the task
   directory as markdown. They are the contract between planning and execution.
4. **Context is curated, not dumped.** Sub-agents receive exactly the spec and
   research files listed in their jsonl manifest. Adding a file to a manifest is
   a deliberate act.

## SpecRune System

### Developer Identity

` + "`.trellis/.developer`" + ` holds your name and is gitignored — identity is per person,
not per project. In a linked git worktree the file is read from the main
checkout, so ` + "`git worktree add`" + ` does not lose it.

Override with the ` + "`TRELLIS_DEVELOPER`" + ` environment variable. Tasks record both a
` + "`creator`" + ` and an ` + "`assignee`" + `; assignee defaults to you.

### Spec System

` + "```" + `
.trellis/spec/<package>/<layer>/index.md    spec entry point for one layer
.trellis/spec/guides/index.md               cross-cutting thinking guides
` + "```" + `

Spec files are plain markdown with no frontmatter. A file named ` + "`index.md`" + ` is an
entry point and may carry a ` + "`## Guidelines Index`" + ` table linking to sibling files;
those links are followed when the index is injected.

Package is omitted in a single-repo project. Declare ` + "`packages:`" + ` in
` + "`config.yaml`" + ` to scope specs per package in a monorepo.

### Task System

` + "```" + `
.trellis/tasks/<MM-DD-slug>/
  task.json          metadata (status, assignee, parent/children, branch)
  prd.md             requirements and acceptance criteria
  design.md          technical design          (complex tasks)
  implement.md       execution plan            (complex tasks)
  implement.jsonl    context manifest for the implement sub-agent
  check.jsonl        context manifest for the check sub-agent
  research/          research output
.trellis/tasks/archive/<YYYY-MM>/...            archived tasks
` + "```" + `

` + "`implement.jsonl`" + ` and ` + "`check.jsonl`" + ` are seeded empty on sub-agent-capable
platforms and curated during planning: one JSON object per line,
` + "`{\"file\": \"<path>\", \"reason\": \"<why>\"}`" + `. Spec and research documents only —
never code paths.

### Workspace System

` + "```" + `
.trellis/workspace/<developer>/index.md     your task index
.trellis/workspace/<developer>/journal-N.md session journal (rotates)
` + "```" + `

The journal is an append-only record of what happened, written at the end of a
session. It is not a changelog of code — that is what git history is for.

### Active Task

The active task is a **session-scoped pointer**, stored at
` + "`.trellis/.runtime/sessions/<context-key>.json`" + `. The context key is derived from the
platform and that session's own id.

There is no fallback and no guessing. If a session has no identity, it has no
active task, and every command says so plainly. Inferring "the active task"
from how many session files happen to exist is how a session ends up writing to
another session's task.

## Phase Index

The three phases below are the whole workflow. Each has a step list; steps
marked ` + "`[required]`" + ` are gates, the rest are tool calls you reach for when the
task needs them.

### Request Triage

Not every request is a task. Fix a typo, answer a question, adjust a comment —
just do it. Create a task when the work has requirements worth writing down and
an outcome someone can accept or reject.

### Planning Artifacts

A lightweight task can stay PRD-only. Add ` + "`design.md`" + ` when there is a real
technical decision to make, and ` + "`implement.md`" + ` when execution needs an ordered
plan. Adding an artifact you will not use is worse than not adding it.

### Parent / Child Task Trees

A task that is too large to finish in one session becomes a parent with child
tasks. Children are full tasks: they get their own directory, their own
artifacts, their own manifest. The parent tracks progress and nothing else.

<!-- Per-turn breadcrumb: no active task (before Phase 1) -->
` + "```" + `
[workflow-state:no_task]
No active task. Unclear scope or a new feature: load the specrune-brainstorm
skill first — a task needs a real slug and description, so do not create one from
a guess. Otherwise, if this request is task-shaped, start Phase 1:
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Simple questions, typo fixes, one-off edits: just do them.
Do not invent a task to look busy.
[/workflow-state:no_task]
` + "```" + `

<!-- Per-turn breadcrumb: subagent session without its own task pointer -->
` + "```" + `
[workflow-state:delegated]
You are a subagent session: your task context arrives in the curated prompt,
not via a session pointer. Do not create, start, finish, or set the status of
tasks - that belongs to the main session. If reality contradicts this block,
report the mismatch to the main session and continue your assigned work. Do
not invent a task to fix it.
[/workflow-state:delegated]
` + "```" + `

### Phase 1: Plan

Understand the request, write it down, gather the context the executor will
need, then activate the task.

<!-- Per-turn breadcrumb: Phase 1 (status='planning') -->
` + "```" + `
[workflow-state:planning]
Phase 1 — Plan. Active task: {task}
Step 1.1 requirement exploration — load the specrune-brainstorm skill. Write prd.md
with checkable acceptance criteria; add design.md for real technical decisions.
Step 1.3 curate implement.jsonl / check.jsonl (specrune task add-context), or the
sub-agents run with no spec context at all. Step 1.4 activates with specrune task start.
Full text of any step: specrune context --mode phase --step N.N
Do not write implementation code in this phase.
[/workflow-state:planning]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 1 with codex.dispatch_mode=inline -->
` + "```" + `
[workflow-state:planning-inline]
Phase 1 — Plan (inline mode). Active task: {task}
Step 1.1 — load the specrune-brainstorm skill; fill prd.md, add design.md when needed.
Inline mode reads spec files directly instead of via jsonl manifests, but still
curate the manifests at step 1.3. Step 1.4 activates with specrune task start.
Full text of any step: specrune context --mode phase --step N.N
Do not write implementation code in this phase.
[/workflow-state:planning-inline]
` + "```" + `

### Phase 2: Execute

Implement against the specs and the plan, then check the result against both.

<!-- Per-turn breadcrumb: Phase 2/3 (status='in_progress') -->
` + "```" + `
[workflow-state:in_progress]
Phase 2 — Execute. Active task: {task}
Step 2.1 — load the specrune-before-dev skill, then dispatch the specrune-implement
agent. If its context lacks something, add it to implement.jsonl and re-dispatch;
never paste spec into the prompt by hand, the next dispatch will not have it.
Step 2.2 dispatch the specrune-check agent and fix what it finds.
When the check passes, run specrune task finish to enter Phase 3.
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:in_progress]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 2/3 with codex.dispatch_mode=inline -->
` + "```" + `
[workflow-state:in_progress-inline]
Phase 2 — Execute (inline mode). Active task: {task}
Load the specrune-before-dev skill, then do steps 2.1 and 2.2 yourself in this
session — no sub-agents. Inline mode reads spec files directly rather than from
implement.jsonl / check.jsonl; run the project's lint and tests as the check pass.
When it passes, run specrune task finish to enter Phase 3.
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-inline]
` + "```" + `

### Phase 3: Finish

Verify, update the specs that the change made stale, commit, and archive.

<!-- Per-turn breadcrumb: Phase 3 (status='completed') -->
` + "```" + `
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.2 spec update — load the specrune-update-spec skill. Read the target spec
file before editing it (a duplicate section is worse than a missing one), and skip
typo-level changes: that noise buries the real updates.
Step 3.3 commit code and spec updates together.
Step 3.4 verify every acceptance criterion in prd.md, then: specrune task archive <task>
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished. There is no wrap-up to do, and
it must not be flipped back to completed: that would erase the record of why.
To look at it: specrune task show <task>. To close the record: specrune task archive <task>.
To pick it up again: specrune task start <task> — it flips the status back to in_progress
and records the pickup in notes, nothing to undo by hand. It does not know how far you
got, so say so: specrune task set-status <task> in_progress --note "进度到哪一步"
[/workflow-state:canceled]
` + "```" + `

### Rules

- One active task per session. Switching tasks is ` + "`task start`" + `, not a second pointer.
- Archive before starting something unrelated. A task tree full of finished work
  is a task tree nobody reads.
- Never archive with an empty title or description — archive refuses it, and it
  refuses it late.

### Active Task Routing

Commands take a task by name, by relative path, or by full path:

` + "```" + `
specrune task start my-task                        # suffix match, must be unique
specrune task start .trellis/tasks/01-31-my-task   # exact
specrune task start /abs/path/.trellis/tasks/...   # absolute
` + "```" + `

A bare name that matches more than one task is a failure, not a coin flip.
Pass the full directory name.

### Guardrails

- Task references are confined to ` + "`.trellis/tasks/`" + `. A reference that resolves
  outside it is rejected — including one already written into a session file by
  an older tool version.
- Session pointers are never inferred. No identity means no active task.
- Writes are atomic (temp file + rename). A crash mid-write leaves the previous
  content intact rather than a truncated file.

### Loading Step Detail

This file carries the index and the phase summaries. The full body of a single
step is loaded on demand:

` + "```bash" + `
specrune context --mode phase --step 1.1
` + "```" + `

## Phase 1: Plan

#### 1.0 Create task ` + "`[required · once]`" + `

` + "```bash" + `
specrune task create "<title>" --slug <ascii-slug> --description "<what this task delivers>"
` + "```" + `

A task is a commit point: once it exists, the rest of this phase has somewhere
to write its conclusions.

Binding it to this session is best-effort, not part of this step. When a session
identity is available, creating a task also points the breadcrumb at
` + "`[workflow-state:planning]`" + `; run from a bare shell (no session identity) or with
` + "`--no-start`" + ` and nothing is bound — the task is still created, and step 1.4 binds
it. Do not check for a bound task to find out whether you are in Phase 1.

#### 1.1 Requirement exploration ` + "`[required · repeatable]`" + `

Read the request against the codebase before writing requirements. The goal is
to find the parts of the request that are underspecified — those are where the
implementation will guess, and guesses are where rework comes from.

Write findings into ` + "`prd.md`" + `:

- **Goal** — one paragraph, what changes for the user.
- **Requirements** — what must be true when this is done.
- **Acceptance Criteria** — how someone else verifies it. Checkable boxes, not
  adjectives.

#### 1.2 Research ` + "`[optional · repeatable]`" + `

Dispatch a research sub-agent when any of these trigger lines is met:

- The investigation is expected to span five or more files, or needs to
  reconstruct the shape of a large subsystem or historical module.
- The answer lives outside this repository (dependency behavior, external APIs,
  protocol docs) and the conclusion affects the requirements.
- The reading itself would crowd out the main session's context — the kind of
  reading whose details are no longer needed once the conclusions are written
  down.

Research output goes to ` + "`research/*.md`" + ` and is cited from a manifest. Research
describes what exists; it does not recommend changes. Every report opens with
an evidence card — status (VERIFIED / INCONCLUSIVE / NOT_FOUND), the sources
it rests on, and the git revision it was written against.

A question too large for one pass — many files, many hops between them — is
split into smaller questions with one research agent each; they may run in
parallel. Three deep passes over the parts beat one shallow pass over the
whole.

Before each dispatch, record what the sub-agent is handed:
` + "`specrune dispatch <slug>`" + ` writes a dispatch slip
(` + "`.dispatch/<slug>.json`" + `) listing the compiled inputs and the git
revision — the ledger the report's evidence card answers to.

#### 1.3 Configure context ` + "`[required · once]`" + `

Curate ` + "`implement.jsonl`" + ` and ` + "`check.jsonl`" + ` — one JSON object per line:

` + "```json" + `
{"file": ".trellis/spec/<pkg>/<layer>/index.md", "reason": "conventions for the code being changed"}
` + "```" + `

Spec and research documents only. A manifest with no real entries means every
sub-agent runs with zero spec context, and ` + "`task start`" + ` refuses to activate such a
task unless you pass ` + "`--allow-empty-context`" + `.

List what is available:

` + "```bash" + `
specrune packages
specrune specs
` + "```" + `

#### 1.4 Activate task ` + "`[required · once]`" + `

` + "```bash" + `
specrune task start <task>
` + "```" + `

Ask the user before running this. Activation is where the plan stops being a draft:
` + "`task start`" + ` flips the status and binds the pointer, so anything the user wanted
changed in ` + "`prd.md`" + ` has to be settled first. Show the slug, the goal and the
acceptance criteria, wait for a yes, then run it.

This binds the task to this session, flips ` + "`planning`" + ` → ` + "`in_progress`" + `, and records
the checked-out branch. The breadcrumb moves to ` + "`[workflow-state:in_progress]`" + `.

#### 1.5 Completion criteria

Phase 1 is done when ` + "`prd.md`" + ` has checkable acceptance criteria, ` + "`design.md`" + ` exists
if there was a real design decision, both manifests have real entries, and the
task is activated. Anything short of that means Phase 2 starts by guessing.

## Phase 2: Execute

#### 2.1 Implement ` + "`[required · repeatable]`" + `

Dispatch the implement sub-agent with the task's prompt. It receives the curated
manifests plus ` + "`prd.md`" + `, ` + "`design.md`" + ` and ` + "`implement.md`" + `.

The implement agent modifies code and does not commit. If the injected context is
missing something it needs, add it to ` + "`implement.jsonl`" + ` and re-dispatch — do not
paste the spec into the prompt by hand, because the next dispatch will not have
it.

#### 2.2 Quality check ` + "`[required · repeatable]`" + `

Dispatch the check sub-agent. It compares the working tree against the specs and
fixes what it finds rather than only reporting it.

The check pass reads ` + "`check.jsonl`" + `, which is a different list from
` + "`implement.jsonl`" + ` on purpose: implementation needs conventions, verification needs
the contracts those conventions are supposed to satisfy.

#### 2.3 Rollback ` + "`[on demand]`" + `

If an approach turns out to be wrong, discard the changes and re-plan. Do not
layer a correction on top of a wrong shape — the result reads as intentional.

## Phase 3: Finish

#### 3.1 Debug retrospective ` + "`[on demand]`" + `

If this task cost more than it should have, write down why while it is still
fresh. A retrospective that names a specific cause ("the spec said X but the code
did Y") is worth keeping; one that says "more testing needed" is not.

#### 3.2 Spec update ` + "`[required · once]`" + `

If this change introduced a pattern, contract or convention that the specs do not
describe, update them now. Read the target spec file before editing it — a
duplicate section is worse than a missing one.

Skip this for changes that introduce nothing new. Updating specs for a typo fix
is noise that makes the real spec changes harder to find.

#### 3.3 Commit changes ` + "`[required · once]`" + `

Commit the code and the spec updates together. A spec change without the code it
describes cannot be reviewed.

#### 3.4 Wrap-up reminder

Verify every acceptance criterion in ` + "`prd.md`" + ` before archiving. Then:

` + "```bash" + `
specrune task archive <task>
` + "```" + `

Archive flips the status to ` + "`completed`" + `, unlinks children, clears the session
pointers aimed at it, moves the directory to ` + "`.trellis/tasks/archive/<YYYY-MM>/`" + `,
and commits. Two details are deliberate: a ` + "`canceled`" + ` task keeps its status and
its empty completion date (archiving it as finished would erase the record of
why), and an already-set ` + "`completedAt`" + ` is never overwritten — that date is the
day the work finished, not the day it was filed away.

It also writes a decision record into ` + "`.trellis/spec/<layer>/decisions/`" + `, extracted
from the task's ` + "`design.md`" + ` — keeping the "why" is automatic, not something you
write by hand. A ` + "`design.md`" + ` without an alternatives section yields no record and
a warning; the archive itself still succeeds.

## Customizing the Workflow

This file is yours. The parser depends on the structure described at the top of
this document — the ` + "`## Phase Index`" + ` heading, the ` + "`[workflow-state:*]`" + ` blocks, and
` + "`#### N.M`" + ` step headings. Everything else is prose you can rewrite to match how your
team actually works.
`
}

// DefaultWorkspaceRootIndex 返回 `.trellis/workspace/index.md`（工作区总索引）。
//
// 它不被任何脚本解析，纯粹是给人看的：`workspace/` 下面是按开发者命名的子目录，
// 没有这个文件的话，新同事打开目录只能看到几个名字，看不出这是什么、该怎么用。
func DefaultWorkspaceRootIndex() string {
	return `# Workspace Index

> Records of all AI Agent work records across all developers

---

## Overview

This directory tracks records for all developers working with AI Agents on this project.

### File Structure

` + "```" + `
workspace/
|-- index.md              # This file - main index
+-- {developer}/          # Per-developer directory
    |-- index.md          # Personal index with session history
    +-- journal-N.md      # Journal files (sequential: 1, 2, 3...)
` + "```" + `

---

## Active Developers

| Developer | Last Active | Sessions | Active File |
|-----------|-------------|----------|-------------|
| (none yet) | - | - | - |

---

## Journal File Rules

- One journal file per developer, rotated by line count (` + "`max_journal_lines`" + ` in config.yaml).
- When the active file passes the limit, the next one is created as ` + "`journal-{N+1}.md`" + `.
- Update the personal ` + "`index.md`" + ` whenever the active journal rotates.

---

## Session Record Format

Journal entries are heading-addressed: each session starts with a
` + "`## Session {N}: {Title}`" + ` line, followed by the date, task, summary,
commits, and status. Tooling derives the next session number from those
headings, so the heading shape is a contract, not a style choice.
`
}

// DefaultWorkspaceIndex 返回 `.trellis/workspace/<dev>/index.md` 的初始内容。
//
// 三个 `<!-- @@@auto:... -->` 区块不是装饰：上游 `add_session.py` 靠它们定位
// 要重写的区域，找不到 `@@@auto:current-status` 时**直接报错退出**
// ("Markers not found in index.md")，整个「记录一次会话」的动作失败。所以
// 标记的拼写与配对是硬契约，和文档里的人话文案是两回事——前者不能省，
// 后者可以自撰。
//
// `Total Sessions` 那行同样被解析：`_max_session_in_index` 用 `:\s*(\d+)`
// 从含该字样的行里取数，据此推导下一个会话编号。
//
// maxJournalLines 只用于 Notes 里的提示。上游那份写死 2000，配置改了就
// 是错的；这里跟生效值走。
func DefaultWorkspaceIndex(developer string, maxJournalLines int) string {
	if maxJournalLines <= 0 {
		maxJournalLines = DefaultMaxJournalLines
	}
	return fmt.Sprintf(`# Workspace Index - %s

> Journal tracking for AI development sessions.

---

## Current Status

<!-- @@@auto:current-status -->
- **Active File**: `+"`journal-1.md`"+`
- **Total Sessions**: 0
- **Last Active**: -
<!-- @@@/auto:current-status -->

---

## Active Documents

<!-- @@@auto:active-documents -->
| File | Lines | Status |
|------|-------|--------|
| `+"`journal-1.md`"+` | ~0 | Active |
<!-- @@@/auto:active-documents -->

---

## Session History

<!-- @@@auto:session-history -->
| # | Date | Title | Commits | Branch |
|---|------|-------|---------|--------|
<!-- @@@/auto:session-history -->

---

## Notes

- Sessions are appended to journal files.
- A new journal file is started once the active one exceeds %d lines.
- Record a session with `+"`specrune session record`"+`.
`, developer, maxJournalLines)
}

// DefaultJournalHeader 返回新 journal 文件的头部（第 1 部分）。
//
// 标题行 `# Journal - <name> (Part N)` 与 `> Started:` 行不参与解析，但保持
// 与上游同构是有意义的：两种工具写出的文件会落在同一个目录里，读起来应当
// 是一回事，而不是两种方言。
func DefaultJournalHeader(developer string) string {
	return fmt.Sprintf(`# Journal - %s (Part 1)

> AI development session journal
> Started: %s

---

`, developer, Today())
}

// journalHeaderForPartAt 是轮转头部的唯一渲染点，日期由调用方给定。
//
// 把日期参数化而不是在里面读时钟：会话记录会在开始时取一次「今天」，并
// 用它渲染条目里的 `**Date**:`。如果头部再去读第二次时钟，一条恰好跨过
// 午夜的命令就会写出「条目标着昨天、轮转头标着今天」的文件，而那种偏差
// 只会在半夜出现，几乎不可能被复现。
func journalHeaderForPartAt(developer string, num int, prevBase string, maxLines int, today string) string {
	if maxLines <= 0 {
		maxLines = DefaultMaxJournalLines
	}
	return fmt.Sprintf("# Journal - %s (Part %d)\n\n"+
		"> Continuation from `%s` (archived at ~%d lines)\n"+
		"> Started: %s\n\n---\n\n",
		developer, num, prevBase, maxLines, today)
}

// TrellisGitignore 返回 `.trellis/.gitignore` 的内容。
//
// 放在 `.trellis/` 内部而不是改写仓库根的 `.gitignore`：后者是用户的文件，
// 每一次工具写入都可能与用户自己的编辑冲突，而一个被工具反复改写的
// `.gitignore` 是没人敢再手动编辑的文件。
// TrellisGitignore 返回 `.trellis/.gitignore` 的内容。
//
// 覆盖范围按「这棵树里会出现哪些未跟踪产物」逐条列，而不是只列 SpecRune
// 自己会用到的几个。清单与历史版本保持逐条对齐：这些条目描述的是路径约定，
// 不是实现细节——同一个仓库被不同 Trellis 版本或不同工具读写时，少写一条，
// 用户就会在 `git status` 里看到本不该出现的垃圾，而且是在切换工具之后才
// 出现，那种问题很难归因。多写一条的代价只是忽略了一个永远不会出现的路径。
//
// 末尾多一条 `.specrune/`：那是本工具自有的观察数据（注入快照）。它与上游
// 无关，删掉只丢历史、不丢状态，所以永久忽略。
func TrellisGitignore() string {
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
.specrune/
`
}

// TrellisGitattributes 返回要合并进**项目根** `.gitattributes` 的规则。
//
// 归并策略必须是 `merge=union`，这不是格式偏好而是功能必需：journal 是
// 追加写的，并行会话/worktree 各自在文件尾追加自己的块，逐行 union 合并
// 正好等价于「都追加」，git 的默认三方合并却会在这里报冲突。
//
// 路径前缀是 `.trellis/`，所以这份内容只能落在项目根，不能落在
// `.trellis/.gitattributes`——后者会把规则解释成 `.trellis/.trellis/...`，
// 静默失效。
func TrellisGitattributes() string {
	return `# Trellis: append-only developer journals should merge cleanly across
# parallel sessions and worktrees — each session only appends a new block,
# so there is nothing to actually conflict on.
#
# No rule for workspace/*/index.md on purpose: it is fully regenerated every
# session, so a genuine conflict there is expected and safe to resolve by
# picking either side (task state lives in task.json, not index.md).
.trellis/workspace/*/journal-*.md merge=union
`
}

// EnsureGitattributes 让项目根的 `.gitattributes` 带上 journal 的
// `merge=union` 规则，且**永不整体覆盖**用户的文件。
//
// 三种情形，与上游 `ensureGitattributes` 一致：
//
//  1. 文件不存在 → 直接写入模板。
//  2. 已存在且已含 `journal-*.md merge=union`（用户自己写的，或上一次 init
//     留下的）→ 什么都不做。没有这一步，重复 init 会把同一条规则叠很多遍。
//  3. 已存在但没有该规则 → 追加模板内容。
//
// 刻意不走「文件已存在就跳过」的常规通道：这个文件是纯增量的，把它当成
// 「需要用户确认才能覆盖」的对象，只会让规则永远装不上。
func EnsureGitattributes(repoRoot string) (string, error) {
	target := filepath.Join(repoRoot, ".gitattributes")
	existing, err := os.ReadFile(target)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("读取 .gitattributes 失败: %w", err)
		}
		if werr := WriteFileAtomic(target, []byte(TrellisGitattributes()), 0o644); werr != nil {
			return "", werr
		}
		return ".gitattributes", nil
	}

	if journalMergeUnionRe.Match(existing) {
		return "", nil
	}

	sep := "\n"
	if !strings.HasSuffix(string(existing), "\n") {
		sep = "\n\n"
	}
	merged := string(existing) + sep + TrellisGitattributes()
	if werr := WriteFileAtomic(target, []byte(merged), 0o644); werr != nil {
		return "", werr
	}
	return ".gitattributes", nil
}

// journalMergeUnionRe 匹配任意空白变体的 journal 归并规则，用于去重。
var journalMergeUnionRe = regexp.MustCompile(`journal-\*\.md\s+merge=union`)

// FileTasksKeep 是 `.trellis/tasks/.gitkeep`。
//
// 存在的意义是让空目录进入 git：任务目录本身必须被跟踪，否则一次
// `git clone` 之后 `tasks/` 不存在，后续写入要依赖「顺手 MkdirAll」的
// 调用点全都正确——而那是靠不住的。
const FileTasksKeep = ".gitkeep"

// InitParams 是初始化输入。
type InitParams struct {
	Developer string
	// Packages 声明 monorepo 包；为空表示单仓库。值是包目录（相对仓库根）。
	Packages map[string]string
	// ProjectType 决定规范目录里落哪套模板。空值表示按磁盘线索探测；
	// 探测不出结果时按 fullstack 处理。
	ProjectType SpecProjectType
	// Platform 指定要落盘的宿主平台适配。空值等同 "pi"（本项目的主平台）；
	// "none" 表示只建 `.trellis/`，不碰宿主的配置目录。
	//
	// 多选走 Platforms，本字段只服务单选（CLI 的 --platform 与存量调用）。
	Platform string
	// Platforms 是多选入口：CLI 的 --pi/--opencode/--claude/--codex 或交互勾选的产物，
	// 元素取值 pi / opencode / claude / codex / none（none 只允许单独出现）。
	// nil 表示未使用多选、沿用 Platform 的单选语义；非 nil 时 Platform 被忽略。
	// 空切片是调用方的编程错误，报错而不是静默变成「什么都不装」。
	Platforms []string
	Force     bool
	// OverwriteDeveloper 只豁免 `.developer` 一个文件的「已存在即跳过」：
	// 服务 init 重初始化菜单的「重设本机开发者身份」动作（上游
	// init_developer.py 的语义）。其余文件不受影响；默认 false 维持幂等。
	OverwriteDeveloper bool
	// Recorder 收集本次真正写出的路径，供 `.template-hashes.json` 使用。
	// 调用方可传入自己的记录器（init 与 update 共用一条写入通道时有用）；
	// 为空时 InitProject 自建一份，并通过 InitResult 回传。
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
	// InitTask 是本次创建的引导/加入任务目录名（未创建时为空）。
	InitTask string
	// Notes 是需要用户看一眼但不构成失败的提示。
	Notes []string
	// Recorder 是本次写出的路径集合。调用方应当用它调用 InitializeHashes
	// 落盘 `.template-hashes.json`——清单是 uninstall / update 的所有权边界，
	// init 之后不落清单，后面两个命令就都无从判断哪些文件归本工具管。
	Recorder *WriteRecorder
	// HashedFiles 是本次实际写入 `.template-hashes.json` 的条目数。
	HashedFiles int
}

// InitProject 建立 `.trellis/` 目录结构。
//
// 默认**不覆盖**已有文件：`init` 在已有项目上被重复运行是常态
// （新同事克隆后、脚本里顺手调一次），而「重跑一次 init 就把用户的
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
		dev = Developer(repoRoot)
	}
	if dev == "" {
		return nil, fmt.Errorf("缺少开发者身份。\n  传 --developer <名字>，或设置环境变量 " + EnvDeveloper + "。")
	}

	// 这两个判断必须取 init **开始前** 的磁盘状态。
	//
	// 本次 init 自己会写出 `.trellis/` 与 `.developer`，等写完再判断就永远
	// 得到「已经初始化过」——那会把首次初始化错判成同一个人重复 init，于是
	// 一个引导任务都不会创建，而使用者永远不知道规范还是空的。
	workflowRoot := filepath.Join(repoRoot, DirWorkflow)
	_, statErr := os.Stat(workflowRoot)
	isFirstInit := os.IsNotExist(statErr)
	hadDeveloperFile := fileExists(filepath.Join(workflowRoot, FileDeveloper))

	// spec 目录的判据同样取 init **开始前** 的磁盘状态：spec 的铺设动作
	// 发生在本次 init 内部，写完再判就永远是「已存在」。已存在即整块跳过
	// （spec 是用户领地），不存在才照常铺设。用 IsDir 排除同名普通文件的
	// 意外占位——那种坏状态沿用旧路径让 mkdir 报错，比静默跳过更早暴露。
	specInfo, specStatErr := os.Stat(filepath.Join(workflowRoot, DirSpec))
	specDirExisted := specStatErr == nil && specInfo.IsDir()

	// 闸门：拒绝把脚手架铺进文件系统根。
	//
	// 这条路径曾经真实发生过——仓库根解析在找不到 `.trellis/` 时退到了 `C:\`，
	// 于是 init 在盘根创建 `.trellis/` 与 `.pi/`，退出码还是 0。解析逻辑已修，
	// 但写入本身不可逆，所以这里再挡一次：宁可报错，也不要再造一次。
	if IsFilesystemRoot(repoRoot) {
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
	// write 是 TS 侧语义：按字面写字节，行终止符恒为 LF。凡上游由
	// `fs.writeFileSync` 产出的文件（workflow.md / config.yaml / .gitignore /
	// .gitattributes / spec / 平台目录 / .version）都走它。
	write := func(rel string, content string, perm os.FileMode) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if fileExists(abs) && !p.Force {
			// 跳过的也要认领：那份文件是我们上一次写出去的模板，所有权
			// 仍然归本工具。不认领就会在下一次 update 里被当成用户自建文件。
			recorder.Record(rel)
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := WriteFileAtomic(abs, []byte(content), perm); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
		recorder.Record(rel)
		res.Created = append(res.Created, rel)
		return nil
	}
	// writeHostNLForce 是带单文件豁免的版本：force=true 时即使文件已存在也
	// 覆写（记入 Updated 而不是 Skipped）。目前只有 `.developer` 用得上
	// （OverwriteDeveloper），不做成全局写模式。
	writeHostNLForce := func(rel string, content string, perm os.FileMode, force bool) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		existed := fileExists(abs)
		if existed && !force && !p.Force {
			recorder.Record(rel)
			res.Skipped = append(res.Skipped, rel)
			return nil
		}
		if err := WriteTextHostNewline(abs, content, perm); err != nil {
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
	// writeHostNL 是宿主换行语义：Windows 上把换行翻成 CRLF。属于
	// 「宿主换行」那一组的文件（workspace 下的 index.md 与 journal）走它，
	// 理由见 io.go 顶部的双写入器说明。`.developer` 走带豁免的
	// writeHostNLForce（OverwriteDeveloper）。
	writeHostNL := func(rel string, content string, perm os.FileMode) error {
		return writeHostNLForce(rel, content, perm, false)
	}
	mkdir := func(rel string) error {
		abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", rel, err)
		}
		res.Created = append(res.Created, rel+"/")
		return nil
	}

	// 这里每一项都必须是**仓库内相对路径**：下方的 mkdir 会把它们与
	// repoRoot 拼起来。早先这一行写的是 SpecruneDir(repoRoot)，那是个
	// 绝对路径，拼完变成 `<root>\<root>\...`，在 Windows 上手到一个
	// 中间带冒号的路径直接失败。
	// 注意 spec 目录不在这一批里：它的创建与铺设是同一件事，由下方
	// writeGuidesDocs / writeSpecDocs 内部的 mkdir（MkdirAll 隐式建父目录）
	// 完成且受 specDirExisted 闸门控制。无条件 MkdirAll 会让重复 init 往
	// Created 里混入 spec 噪音，也与「已存在即零操作」的判据相抵。
	for _, d := range []string{
		DirWorkflow,
		DirWorkflow + "/" + DirTasks,
		DirWorkflow + "/" + DirTasks + "/" + DirArchive,
		DirWorkflow + "/" + DirWorkspace,
		DirWorkflow + "/" + DirSpecrune + "/" + DirSnapshots,
	} {
		if err := mkdir(d); err != nil {
			return nil, err
		}
	}

	if err := write(DirWorkflow+"/"+FileConfig, DefaultConfigYAML(), 0o644); err != nil {
		return nil, err
	}
	// tasks/.gitkeep：空目录进不了 git，缺了它一次 clone 之后 tasks/ 就没了。
	if err := write(DirWorkflow+"/"+DirTasks+"/"+FileTasksKeep, "", 0o644); err != nil {
		return nil, err
	}
	if err := write(DirWorkflow+"/"+FileWorkflowMD, DefaultWorkflowMD(), 0o644); err != nil {
		return nil, err
	}
	// .version 与上游同样**不带结尾换行**：上游是
	// `fs.writeFileSync(versionPath, VERSION)`，写的是裸字符串。
	// 多一个换行不改变语义，但会让两边交替写入时每次都产生一个字节的 diff。
	if err := write(DirWorkflow+"/"+FileVersion, ScaffoldVersion, 0o644); err != nil {
		return nil, err
	}
	// .developer 归宿主换行那一组：内容是 `name=` 与 `initialized_at=` 两行。第二行只有展示价值，但它是文件格式的
	// 一部分——少写它，别人对着这个文件就看不出身份是什么时候建立的。
	// OverwriteDeveloper 豁免跳过：重设身份的语义就是覆写。
	devContent := fmt.Sprintf("name=%s\ninitialized_at=%s\n", dev, time.Now().Format("2006-01-02T15:04:05.000000"))
	if err := writeHostNLForce(DirWorkflow+"/"+FileDeveloper, devContent, 0o644, p.OverwriteDeveloper); err != nil {
		return nil, err
	}
	if err := write(DirWorkflow+"/.gitignore", TrellisGitignore(), 0o644); err != nil {
		return nil, err
	}
	// 规范目录。
	//
	// guides 与项目类型无关，先落它且只落一次：`spec/guides/` 讲的是「动手之前
	// 该问自己什么」，这个问题前端后端都有，而且它不会被任何一套类型模板覆盖。
	//
	// 之后按类型落具体规范。单仓库直接落 `spec/<layer>/`，monorepo 落
	// `spec/<pkg>/<layer>/`——每个包的类型是从该包目录自己探测出来的，不用仓库
	// 根的类型：一个 monorepo 里同时有前端包和后端包是常态，用根的类型给所有包
	// 铺同一套文件，等于给一半的包铺错。
	projectType := resolveSpecProjectType(repoRoot, p.ProjectType)
	res.ProjectType = string(projectType)

	// spec 目录是用户领地：init 开始前它已存在，说明用户已在其中沉淀过规范，
	// 本次对它零操作——不补铺缺文件、不覆盖、不认领清单条目。Force 的语义是
	// 「覆写本工具的脚手架」，不延伸到用户亲手维护的规范；补平台/重设身份这些
	// 重初始化动作同样不例外。monorepo 的 spec/<pkg>/ 也被这个顶层判据覆盖。
	if specDirExisted {
		res.Notes = append(res.Notes,
			"已跳过 spec/ 铺设：`.trellis/spec/` 已存在，视为用户领地，"+
				"本次未改动其中任何文件（--force 也不例外）。"+
				"如需重新铺设，删除该目录后重跑 init。")
	} else if err := writeGuidesDocs(write, mkdir); err != nil {
		return nil, err
	}
	packages := p.Packages
	packagesFromConfig := false
	if len(packages) == 0 {
		// config.yaml 已声明包时以声明为准：monorepo 项目裸跑重 init（含重
		// 初始化菜单的三个动作）不能往仓库根铺一套单仓规范目录，那会把
		// 「幂等」打破。config 来源不回写 EnsureMonorepoConfig——写回同样的
		// 数据只会产生无谓的格式抖动。
		if cfg, cfgErr := LoadConfig(repoRoot); cfgErr == nil && cfg != nil {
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
			if err := writeSpecDocs(projectType, "", write, mkdir); err != nil {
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
			dir := SanitizePkgName(name)
			if dir == "" {
				return nil, fmt.Errorf("包名 %q 去掉 scope 后为空，无法作为目录名", name)
			}
			pkgType := resolvePkgSpecProjectType(repoRoot, packages[name])
			// 包名校验照跑：空名在任何路径下都该报错。只有铺设本身受
			// specDirExisted 控制，与单仓分支同一判据。
			if !specDirExisted {
				if err := writeSpecDocs(pkgType, dir, write, mkdir); err != nil {
					return nil, err
				}
			}
		}
	}

	// workspace 下的文件全部归宿主换行那一组：Windows 上是 CRLF，
	// 与历史版本写出的同名文件保持逐字节一致。
	wsRel := DirWorkflow + "/" + DirWorkspace + "/" + dev
	if err := mkdir(wsRel); err != nil {
		return nil, err
	}
	initCfg, _ := LoadConfig(repoRoot)
	maxJournalLines := DefaultMaxJournalLines
	if initCfg != nil {
		maxJournalLines = initCfg.MaxJournalLines()
	}
	if err := writeHostNL(wsRel+"/"+FileRepoIndex, DefaultWorkspaceIndex(dev, maxJournalLines), 0o644); err != nil {
		return nil, err
	}
	if err := writeHostNL(wsRel+"/"+FileJournal+"1.md", DefaultJournalHeader(dev), 0o644); err != nil {
		return nil, err
	}
	// `.trellis/workspace/index.md` 是工作区总索引（TS 侧，LF）。它不被
	// 脚本解析，用处是让 `workspace/` 目录本身有个说明——上游 init 会写它，
	// 少了它目录里只剩几个以开发者命名的子目录，新同事看不出这是什么。
	if err := write(DirWorkflow+"/"+DirWorkspace+"/"+FileRepoIndex, DefaultWorkspaceRootIndex(), 0o644); err != nil {
		return nil, err
	}

	// 平台适配。
	//
	// 这一步决定了 `.trellis/` 里的东西是被真正使用的，还是只是一堆
	// 没人读的文件。缺了它，用户在编辑器里打开项目后什么都不会发生：
	// 没有会话上下文、没有逐轮状态、也没有可派发的子代理。
	platforms := p.Platforms
	if platforms == nil {
		one := strings.TrimSpace(p.Platform)
		if one == "" {
			one = "pi"
		}
		platforms = []string{one}
	}
	if len(platforms) == 0 {
		return nil, fmt.Errorf("平台列表为空：至少选一个平台，或用 none 显式跳过")
	}
	sharedNeeded := false
	for _, platform := range platforms {
		if platform == "none" && len(platforms) > 1 {
			return nil, fmt.Errorf("none 只能单独出现（收到了 %v）", platforms)
		}
		switch platform {
		case "none":
			res.Notes = append(res.Notes,
				"已跳过平台适配。`.trellis/` 不会被宿主自动加载，"+
					"需要时重跑 `specrune init` 补上。")
		case "pi":
			sharedNeeded = true
			piRes, perr := InstallPiPlatform(repoRoot, p.Force, recorder)
			if perr != nil {
				return nil, perr
			}
			res.Created = append(res.Created, piRes.Created...)
			res.Updated = append(res.Updated, piRes.Updated...)
			res.Skipped = append(res.Skipped, piRes.Skipped...)
			res.Notes = append(res.Notes, piRes.Notes...)
		case "opencode":
			sharedNeeded = true
			ocRes, oerr := InstallOpencodePlatform(repoRoot, p.Force, recorder)
			if oerr != nil {
				return nil, oerr
			}
			res.Created = append(res.Created, ocRes.Created...)
			res.Updated = append(res.Updated, ocRes.Updated...)
			res.Skipped = append(res.Skipped, ocRes.Skipped...)
			res.Notes = append(res.Notes, ocRes.Notes...)
		case "claude":
			sharedNeeded = true
			ccRes, cerr := InstallClaudePlatform(repoRoot, p.Force, recorder)
			if cerr != nil {
				return nil, cerr
			}
			res.Created = append(res.Created, ccRes.Created...)
			res.Updated = append(res.Updated, ccRes.Updated...)
			res.Skipped = append(res.Skipped, ccRes.Skipped...)
			res.Notes = append(res.Notes, ccRes.Notes...)
		case "codex":
			sharedNeeded = true
			codexRes, cerr := InstallCodexPlatform(repoRoot, p.Force, recorder)
			if cerr != nil {
				return nil, cerr
			}
			res.Created = append(res.Created, codexRes.Created...)
			res.Updated = append(res.Updated, codexRes.Updated...)
			res.Skipped = append(res.Skipped, codexRes.Skipped...)
			res.Notes = append(res.Notes, codexRes.Notes...)
			res.Notes = append(res.Notes, "Codex 项目 hooks 首次运行需在 Codex 的 /hooks 中审阅并信任；命令 specrune 需在 PATH 中。")
		default:
			return nil, fmt.Errorf("未知平台 %q（当前支持 pi / opencode / claude / codex / none）", platform)
		}
	}

	// 共享技能只落一份 `.agents/skills/`：正文平台无关，各平台读的是同一份，
	// 按平台各拷一份副本只会随时间漂移。选了任一真实平台就装；`none` 是显式
	// 跳过平台适配，没有宿主会加载它们。
	if sharedNeeded {
		sharedRes, serr := InstallSharedSkills(repoRoot, p.Force, recorder)
		if serr != nil {
			return nil, serr
		}
		res.Created = append(res.Created, sharedRes.Created...)
		res.Updated = append(res.Updated, sharedRes.Updated...)
		res.Skipped = append(res.Skipped, sharedRes.Skipped...)
		res.Notes = append(res.Notes, sharedRes.Notes...)
	}

	// 项目根的 `.gitattributes`：journal 用 merge=union 归并。
	//
	// 放在最后一步，且不走 `write` 那条「存在就跳过」的通道——它是纯增量
	// 合并，不是脚手架文件。重复 init 不会叠出重复规则（内部按
	// `journal-*.md merge=union` 去重）。
	if rel, gerr := EnsureGitattributes(repoRoot); gerr != nil {
		return nil, gerr
	} else if rel != "" {
		res.Created = append(res.Created, rel)
	} else {
		res.Notes = append(res.Notes, "`.gitattributes` 已含 journal 归并规则，未改动。")
	}

	// 所有权清单。
	//
	// 放在所有写入之后：清单记的是「本次写完之后磁盘上的样子」，早一步落盘
	// 就会漏掉后面的文件。重复 init（补装平台）用 merge，避免只记录新平台的
	// 写入时把其它平台的历史条目抹掉。
	hashed, herr := InitializeHashes(repoRoot, InitializeHashesOptions{
		TrackedPaths: recorder.Tracked(),
		Merge:        !isFirstInit,
	})
	if herr != nil {
		return nil, fmt.Errorf("写入 %s 失败: %w", DirWorkflow+"/"+FileHashes, herr)
	}
	res.HashedFiles = hashed

	// 引导任务放在最后：它是唯一一件「铺完空骨架之后还需要人做点什么」的
	// 提示。前面的步骤失败时不该留下一个指向半成品目录的任务。
	//
	// 包的类型在这里重新探测一次，而不是复用上面的循环——那个循环只在
	// monorepo 分支里跑，而这里两条分支都要用。
	initPkgs := make([]InitPackage, 0, len(packages))
	if len(packages) > 0 {
		names := make([]string, 0, len(packages))
		for name := range packages {
			names = append(names, name)
		}
		sortStrings(names)
		for _, name := range names {
			initPkgs = append(initPkgs, InitPackage{
				Name: name,
				Path: packages[name],
				Type: resolvePkgSpecProjectType(repoRoot, packages[name]),
			})
		}
	}
	taskName, terr := EnsureInitTasks(repoRoot, dev, projectType, initPkgs, isFirstInit, hadDeveloperFile)
	if terr != nil {
		// 引导/加入任务创建失败不该让整个 init 失败：`.trellis/` 已经完整落盘。
		// 但此时 isFirstInit / hadDeveloperFile 的磁盘状态已被本次 init 改写，
		// 重跑 init 不会再走进任何建任务分支——提示手动创建或删掉重来。
		res.Notes = append(res.Notes, "引导任务创建失败（可手动 task create，或删除 .trellis 后重新 init）: "+terr.Error())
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
