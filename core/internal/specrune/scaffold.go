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

// DefaultWorkflowMD 返回 `.specrune/workflow.md` 的初始内容。
//
// 结构必须与上游一致，因为解析器靠这些标记工作：
//
//	## Phase Index                          阶段索引段
//	### Phase N: <Name>                     索引内的阶段分组
//	[workflow-state:STATUS] ... [/STATUS]   逐轮面包屑的唯一真值来源
//	#### N.M <Title>                        可单独加载的步骤
//	[Platform, ...] ... [/...]              平台限定块
//
// 正文措辞可以自撰，格式不能变。
func DefaultWorkflowMD() string {
	return `# Development Workflow

This document defines how a development session runs in this repository. It is
read by the AI at session start and parsed by tooling for the per-turn state
breadcrumb. Change it deliberately — the blocks below are load-bearing.

## Core Principles

1. **Specs before code.** Spec files under ` + "`.specrune/spec/`" + ` describe how this project
   does things. Read the relevant ones before writing code that touches them.
2. **One active task at a time.** Work is scoped to a task. The per-turn
   breadcrumb reports which one, and its state decides what happens next.
3. **Artifacts are the handoff.** Requirements, design and plan live in the task
   directory as markdown. They are the contract between planning and execution.
4. **Context is curated, not dumped.** Sub-agents receive exactly the spec and
   research files listed in their jsonl manifest. Adding a file to a manifest is
   a deliberate act.
5. **User instructions win; conflicts get surfaced.** An explicit user
   instruction outranks a task's acceptance criteria, which outrank project
   conventions. When an instruction conflicts with a spec, say so and update the
   spec — never violate one silently.
6. **Destructive actions are confirmed.** Deleting or bulk-renaming files,
   overwriting work you did not create, rewriting git history, force-pushing, or
   changing production configuration: state the impact and get the user's
   agreement first. Automatic commits the workflow itself requires are exempt.
7. **After activation, run to archive.** ` + "`task start`" + ` is the last user
   confirmation. Once a task is ` + "`in_progress`" + `, run Phase 2 and Phase 3 without
   stopping to ask; the user watches and can interrupt at any time.

## SpecRune System

### Developer Identity

` + "`.specrune/.developer`" + ` holds your name and is gitignored — identity is per person,
not per project. In a linked git worktree the file is read from the main
checkout, so ` + "`git worktree add`" + ` does not lose it.

Override with the ` + "`" + disk.EnvDeveloper + "`" + ` environment variable. Tasks record both a
` + "`creator`" + ` and an ` + "`assignee`" + `; assignee defaults to you.

### Spec System

` + "```" + `
.specrune/spec/<package>/<layer>/index.md    spec entry point for one layer
` + "```" + `

Spec files are plain markdown with no frontmatter. A file named ` + "`index.md`" + ` is an
entry point and may carry a ` + "`## Guidelines Index`" + ` table linking to sibling files;
those links are followed when the index is injected.

Package is omitted in a single-repo project. Declare ` + "`packages:`" + ` in
` + "`config.yaml`" + ` to scope specs per package in a monorepo.

### Task System

` + "```" + `
.specrune/tasks/<MM-DD-slug>/
  task.json          metadata (status, assignee, parent/children, branch)
  prd.md             requirements and acceptance criteria
  design.md          technical design          (complex tasks)
  implement.md       execution plan            (complex tasks)
  implement.jsonl    context manifest for the implement sub-agent
  check.jsonl        context manifest for the check sub-agent
  research/          research output
.specrune/tasks/archive/<YYYY-MM>/...            archived tasks
` + "```" + `

` + "`implement.jsonl`" + ` and ` + "`check.jsonl`" + ` are seeded empty on sub-agent-capable
platforms and curated during planning: one JSON object per line,
` + "`{\"file\": \"<path>\", \"reason\": \"<why>\"}`" + `. Spec and research documents only —
never code paths.

### Session Records

` + "```" + `
.specrune/sessions/<id>.md     one authoritative record per session
` + "```" + `

Each finished session writes its own file. The record is the authoritative
memory of what happened, written at the end of a session. It is not a changelog
of code — that is what git history is for. Read it back with
` + "`specrune session log`" + `. Legacy ` + "`workspace/<developer>/`" + ` journals and indexes
are migrated into these records by ` + "`specrune import`" + `; the runtime reads
records only, and no index file is generated.

### Active Task

The active task is a **session-scoped pointer**, stored at
` + "`.specrune/.runtime/sessions/<context-key>.json`" + `. The context key is derived from the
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
No active task. New or unclear scope: specrune-brainstorm decides whether a task is needed.
Task-shaped: specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Over 5 acceptance criteria or 3 deliverables: split into children, or record why with specrune task set-decompose <task>.
Simple questions/typos: just do them.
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
Steps 1.1-1.4: specrune-brainstorm writes prd.md (design.md for real decisions), curates implement.jsonl / check.jsonl, then specrune task start activates.
No implementation code. Step text: specrune context --mode phase --step N.N
[/workflow-state:planning]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 1 with dispatch.mode=inline -->
` + "```" + `
[workflow-state:planning-inline]
Phase 1 — Plan (inline mode). Active task: {task}
Steps 1.1-1.4: specrune-brainstorm fills prd.md (design.md when needed) and curates manifests; specrune task start activates. Inline reads spec files directly; no implementation code.
Step text: specrune context --mode phase --step N.N
[/workflow-state:planning-inline]
` + "```" + `

### Phase 2: Execute

Implement against the specs and the plan, then check the result against both.

<!-- Per-turn breadcrumb: Phase 2/3 (status='in_progress') -->
` + "```" + `
[workflow-state:in_progress]
Phase 2 — Execute. Active task: {task}
Steps 2.1-2.3: specrune-before-dev; dispatch specrune-implement; fresh specrune-check writes review.md; fix and repeat.
Autonomous: never ask the user; loop until green (no new blocker/major, closed), then specrune task finish (Phase 3).
Round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 2/3 with dispatch.mode=inline -->
` + "```" + `
[workflow-state:in_progress-inline]
Phase 2 — Execute (inline mode). Active task: {task}
Steps 2.1-2.3 in this session, no sub-agents: specrune-before-dev; implement, fresh review against check.jsonl writes review.md; fix, repeat.
Autonomous: never ask the user; loop until green (no new blocker/major, closed), then specrune task finish. Round 3 red: change approach, no handoff.
Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-inline]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 2/3 with dispatch.implement=inline -->
` + "```" + `
[workflow-state:in_progress-implement-inline]
Phase 2 — Execute (implement inline). Active task: {task}
Step 2.1: specrune-before-dev; implement in this session; keep implement.jsonl curated.
Step 2.2: dispatch a fresh specrune-check; review.md. Step 2.3 fix open findings yourself; repeat until green (no new blocker/major, closed), then specrune task finish.
Autonomous: never ask the user; round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-implement-inline]
` + "```" + `

<!-- Per-turn breadcrumb: Phase 2/3 with dispatch.check=inline -->
` + "```" + `
[workflow-state:in_progress-check-inline]
Phase 2 — Execute (check inline). Active task: {task}
Step 2.1: specrune-before-dev; dispatch specrune-implement; keep implement.jsonl curated.
Step 2.2: run a fresh check against check.jsonl; write review.md. Step 2.3 fix and repeat; green = no new blocker/major, closed; then specrune task finish.
Autonomous: never ask the user; round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-check-inline]
` + "```" + `

### Phase 3: Finish

Verify, update the specs the change made stale, commit, open the PR, then record and
archive — all on the task branch, before it merges, without further confirmation.
Merging is the human's call.

<!-- Per-turn breadcrumb: Phase 3 (status='completed') -->
` + "```" + `
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.2 Spec update: specrune-update-spec; Read the target spec before editing; skip typo-level changes; promote only cross-task, long-lived, verifiable rules, else keep in the session record.
Steps 3.3-3.4: commit code+specs, push branch, open PR; verify acceptance criteria; specrune task finish; specrune session record; specrune task archive <task>; push.
Never merge or push base. No questions: run straight through. Step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished; it must not be flipped back to completed. No wrap-up.
Look: specrune task show <task>. Close: specrune task archive <task>.
Resume: specrune task start <task> (reopens, records pickup); progress: specrune task set-status <task> in_progress --note "where you stopped".
[/workflow-state:canceled]
` + "```" + `

### Rules

- One active task per session. Switching tasks is ` + "`task start`" + `, not a second pointer.
- Archive before starting something unrelated. A task tree full of finished work
  is a task tree nobody reads.
- Keep each task's title and description filled in — create refuses blanks, and
  task validate flags an empty record.

### Active Task Routing

Commands take a task by name, by relative path, or by full path:

` + "```" + `
specrune task start my-task                        # suffix match, must be unique
specrune task start .specrune/tasks/01-31-my-task   # exact
specrune task start /abs/path/.specrune/tasks/...   # absolute
` + "```" + `

A bare name that matches more than one task is a failure, not a coin flip.
Pass the full directory name.

### Guardrails

- Task references are confined to ` + "`.specrune/tasks/`" + `. A reference that resolves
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

Write findings into ` + "`prd.md`" + `, using the six sections the
` + "`specrune-brainstorm`" + ` skill defines:

- **Goal** — one paragraph, what changes for the user.
- **Confirmed Facts** — what you verified against the codebase, with file:line
  anchors; drop facts that do not bear on the change.
- **Requirements** — what must be true when this is done.
- **Acceptance Criteria** — how someone else verifies it. Checkable boxes, not
  adjectives.
- **Out of Scope** — what this change deliberately leaves out.
- **Open Questions** — decisions still owed by the user; empty before
  ` + "`task start`" + `.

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
{"file": ".specrune/spec/<pkg>/<layer>/index.md", "reason": "conventions for the code being changed"}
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
acceptance criteria, wait for a yes, then run it. This is the last confirmation:
once activated, Phases 2-3 run to archive without asking; the user can
interrupt at any time.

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

#### 2.2 Review — fresh check ` + "`[required · repeatable]`" + `

Dispatch a **fresh** check sub-agent for every round. Each round reads the task
artifacts, ` + "`check.jsonl`" + `, and ` + "`review.md`" + ` when it exists — never rely on the
previous round's memory.

Findings go to ` + "`review.md`" + ` in the task directory: the check agent creates it, or
returns the ledger content when its role cannot write. Record each finding with
an id, severity (` + "`blocker`" + ` / ` + "`major`" + ` / ` + "`minor`" + ` / ` + "`nit`" + `), ` + "`file:line`" + `,
evidence and status (` + "`open`" + ` / ` + "`fixed`" + ` / ` + "`verified`" + ` / ` + "`rejected`" + ` / ` + "`deferred`" + `).
The ledger is append-only; a finding's current status is its last event.

Each round verifies every open or fixed finding from earlier rounds before it
looks for new ones. A finding must trace to an acceptance criterion, a spec in
` + "`check.jsonl`" + `, or the review checklist; otherwise it is at most a nit. Do not
invent new standards between rounds.

A round that edited code, specs, task artifacts, or templates cannot be green:
if it fixed a mechanical or local issue, its verdict stays red and the next
fresh round verifies the fix. Writing ` + "`review.md`" + ` is the only permitted
write and does not make the round red. A blocker/major fix that changes runtime
behavior is ` + "`verified`" + ` only when its ` + "`Proof:`" + ` line is there (see the
` + "`specrune-review`" + ` skill). Green requires **no new blocker/major**
and every finding terminal (` + "`verified`" + ` / ` + "`rejected`" + ` / ` + "`deferred`" + `); ` + "`open`" + ` and
` + "`fixed`" + ` are still unfinished. Minor/nit may be deferred with a reason;
a blocker/major is never rejected or deferred — it stays open until fixed and
verified.

The check agent records ` + "`Candidate: green|red`" + ` for the round; the main session
confirms it and records the final ` + "`Verdict: green|red`" + ` in ` + "`review.md`" + `.

Fan-out read-only check: when the change is large, spans requirements/specs and
engineering quality, the host can truly start two sub-agents concurrently, and
dispatch is not inline, in the same round dispatch two fresh specrune-check
sub-agents against one frozen diff and round: one lens requirements, one lens
engineering. Before dispatch, assign every existing open/fixed finding to
exactly one lead lens. Give both the task path, round, diff baseline, lens and
read-only instruction. Both lenses are strictly read-only, return only their lens report
and LensCandidate: green|red, and never write review.md, edit files, or write
final Candidate/Verdict. The main session waits for both, checks coverage and
that the diff did not change, then is the sole writer of review.md: it merges
duplicates, records Mode: fan-out (requirements, engineering) with two lens
candidates, and only then records Candidate and Verdict. A missing, failed,
timed-out or partial lens makes the round ineligible for green: retry the
missing lens or fall back to one full single check for that round, or record
red and rerun. An edited file or changed diff invalidates the round: record
red, discard the results, and start a new fresh round once the worktree is
stable; never rescue it with a same-round single check. Small or single-dimension changes,
inline checks, and hosts that cannot start the two sub-agents concurrently keep
the single-check path above; never run two lenses sequentially and call it
parallel.

Never ask the user: after activation the loop runs to green. Three red rounds
are a **strategy checkpoint**, not a handoff — if round 3 is still red, stop
repeating the same approach: re-read ` + "`prd.md`" + `, the specs and the ledger, load
` + "`specrune-retro`" + `, change the approach (rollback a wrong shape, add missing
context to the manifests), then continue with fresh rounds. Only a hard deadlock —
contradictory acceptance criteria or a missing credential/permission — ends the
run: record the evidence in ` + "`review.md`" + ` and the session record and report it;
never edit the acceptance criteria to force green.

#### 2.3 Fix findings and re-review ` + "`[required · repeatable]`" + `

Dispatch the implement sub-agent to fix the open findings; when
` + "`dispatch.implement`" + ` is ` + "`inline`" + `, fix them in this session instead. The fixer
reads ` + "`review.md`" + `, fixes each open finding, and appends a fix record under it;
for a blocker/major fix that changes runtime behavior it also records the
` + "`Proof:`" + ` line — the test went red before the fix, or a mutation it ran went red on
an assertion. It does not close findings — only the next fresh check can mark
them ` + "`verified`" + `.

Then return to 2.2 with a new check dispatch. At the strategy checkpoint (3 red
rounds) change the approach and keep going — never hand the ledger to the user.
A blocker/major is fixed, not deferred or rejected; minor/nit may be deferred
with a reason.

#### 2.4 Rollback ` + "`[on demand]`" + `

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

The trigger is decidable: if a spec sentence that exists today would be wrong
after this change (command/flag/output contract, field format or boundary,
error semantics, injection/install behavior), or the change revealed or
introduced naming drift (one concept under two names, one word naming two
entities across a boundary), you owe the update — a term block is written as
soon as the drift surfaces, not deferred to the user. For an internal refactor,
test fix or wording change, skip it and record "no spec sentence goes stale" in
the session record. Updating specs for a typo fix is noise that makes the real
spec changes harder to find.

For structured decision summaries and ` + "`Promote:`" + ` candidates, promote only a
cross-task, long-lived, verifiable, currently valid rule with a clear target,
conflict result and supersedes relation; otherwise keep it in the task record
and record it in the session record — do not prompt or block archive.

#### 3.3 Commit and open the PR ` + "`[required · once]`" + `

Commit the code and the spec updates together. A spec change without the code it
describes cannot be reviewed.

Then push the task branch and open the PR (body: "Closes #<issue>" when the task
is tracked online). Run straight through without asking. Stop there:
**merging is the user's action.** Do not run gh pr merge, do not merge into the
base branch yourself, and never push to base.

No remote or no PR flow (local single-author repo)? Skip the push/PR half and keep
the commit on the task branch.

#### 3.4 Record and archive on the branch

Verify every acceptance criterion in ` + "`prd.md`" + ` before archiving, then run the
finish chain without asking. On the task branch and **before the PR merges**:

` + "```bash" + `
specrune task finish
specrune session record --title "…" --commit "<work commits>" …
specrune task archive <task>
git push
` + "```" + `

The record and the archive commits belong to this PR — they are not two extra
patches after it. Archiving on the base branch after a merge bypasses review, so
the tool refuses it (and ` + "`session record`" + ` skips its auto-commit in the same
situation).

Archive flips the status to ` + "`completed`" + `, unlinks children, clears the session
pointers aimed at it, moves the directory to ` + "`.specrune/tasks/archive/<YYYY-MM>/`" + `,
and commits. Two details are deliberate: a ` + "`canceled`" + ` task keeps its status and
its empty completion date (archiving it as finished would erase the record of
why), and an already-set ` + "`completedAt`" + ` is never overwritten — that date is the
day the work finished, not the day it was filed away.

## Customizing the Workflow

This file is yours. The parser depends on the structure described at the top of
this document — the ` + "`## Phase Index`" + ` heading, the ` + "`[workflow-state:*]`" + ` blocks, and
` + "`#### N.M`" + ` step headings. Everything else is prose you can rewrite to match how your
team actually works.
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
	if err := write(disk.DirWorkflow+"/"+disk.FileWorkflowMD, DefaultWorkflowMD(), 0o644); err != nil {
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
