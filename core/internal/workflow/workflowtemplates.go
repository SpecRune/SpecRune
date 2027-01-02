package workflow

import (
	"specrune/internal/disk"
)

// 本文件提供可切换的 workflow.md 模板，对应上游 workflow 命令的
// 模板清单。上游有三种内置模板，外加从注册表网络拉取的 marketplace 模板；
// 后者依赖网络且在离线构建里没有意义，本实现只内置 native / tdd 两种——
// 上游第三种（经专用运行时派发子代理的变体）随该运行时在 v0.1.2 移除，
// 见 req:scope#what-is-in-scope 墓碑。
//
// 关键契约（与上游一致）：
//   - 模板内容只是「应当长什么样」的范本，写入磁盘后由 .template-hashes.json
//     决定 update 是否要还原它；
//   - native 模板写入后必须刷新哈希（它是我们自己的范本），非 native 模板写入后
//     必须**移除**哈希条目——否则 update 会静默地把用户选定的变体覆盖回 native。
//
// 注意：全文件不使用反引号字符，所有代码围栏一律用 ~~~（Markdown 同样支持），
// 这样模板内容就是一段干净的 Go 原始字符串，不会踩到反引号转义。

const NativeWorkflowID = "native"

// WorkflowTemplate 是 workflow.md 的一个可切换模板。
type WorkflowTemplate struct {
	// ID 是 --template 接受的标识符（native / tdd / ...）。
	ID string
	// DisplayName 是给用户看的名字。
	DisplayName string
	// Description 是一句话说明这个模板适合什么场景。
	Description string
	// Content 是文件完整内容。
	Content string
}

// WorkflowTemplates 返回全部内置模板。
//
// 顺序即展示顺序：native 永远在第一位，因为它是 init 的默认选择，用户
// `workflow --list` 时最先看到的就是当前生效的那份。
func WorkflowTemplates() []WorkflowTemplate {
	return []WorkflowTemplate{
		{
			ID:          NativeWorkflowID,
			DisplayName: "Native",
			Description: "SpecRune 默认工作流：PRD → 设计 → 实现 → 验收 → 归档。",
			Content:     DefaultWorkflowMD(),
		},
		{
			ID:          "tdd",
			DisplayName: "Test-Driven Development",
			Description: "先在 Phase 2 写失败测试，再让实现通过；验收以测试为准。",
			Content:     TDDWorkflowMD(),
		},
	}
}

// ListWorkflowTemplates 是 WorkflowTemplates 的别名，供 CLI 调用。
func ListWorkflowTemplates() []WorkflowTemplate { return WorkflowTemplates() }

// ResolveWorkflowTemplate 按 id 取单个模板。
func ResolveWorkflowTemplate(id string) (WorkflowTemplate, bool) {
	for _, t := range WorkflowTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return WorkflowTemplate{}, false
}

// TDDWorkflowMD 是测试驱动变体。
//
// 结构锚点（## Phase Index / [workflow-state:*] / #### N.M）与 native 一致，
// 仅 Phase 2 的执行顺序不同：先落测试、再落实现、以测试通过作为「实现完成」的
// 判据。文案自撰，不复制上游。
func TDDWorkflowMD() string {
	return `# Development Workflow — Test-Driven

This variant leads Phase 2 with a failing test, then drives the implementation
until it passes. Read this document at session start; the per-turn breadcrumb
parses the [workflow-state:*] blocks below.

## Core Principles

1. Specs before code. Spec files under .specrune/spec/ describe how this
   project does things. Read the relevant ones before changing code.
2. One active task at a time. The per-turn breadcrumb reports which task and
   its state.
3. A test is the first artifact of a requirement. If you cannot write a test
   that fails for the right reason, you do not yet understand the requirement.
4. Green is the gate. Nothing is "done" until the relevant test passes and
   stays passing.
5. User instructions win; conflicts get surfaced. An explicit user instruction
   outranks a task's acceptance criteria, which outrank project conventions.
   When an instruction conflicts with a spec, say so and update the spec - never
   violate one silently.
6. Destructive actions are confirmed. Deleting or bulk-renaming files,
   overwriting work you did not create, rewriting git history, force-pushing, or
   changing production configuration: state the impact and get the user's
   agreement first. Automatic commits the workflow itself requires are exempt.
7. After activation, run to archive. task start is the last user
   confirmation. Once a task is in_progress, run Phase 2 and Phase 3 without
   stopping to ask; the user watches and can interrupt at any time.

## SpecRune System

### Developer Identity

.specrune/.developer holds your name and is gitignored. Override with the
` + disk.EnvDeveloper + ` environment variable. Tasks record a creator and an
assignee; assignee defaults to you.

### Spec System

Specs under .specrune/spec/ are the contract between planning and execution.
Curate implement.jsonl / check.jsonl so every sub-agent has the conventions
and contracts it needs.

## Phase Index

Three phases. Each step marked [required] is a gate.

### Request Triage

Not every request is a task. Fix a typo, answer a question — just do it. Create a
task when the work has requirements worth writing down.

### Red / Green / Refactor

This variant compresses Phase 2 into the TDD loop: write a failing test (red),
make it pass (green), then clean up (refactor). The loop repeats per requirement,
not per task.

~~~ Per-turn breadcrumb: no active task
[workflow-state:no_task]
No active task. New or unclear scope: specrune-brainstorm decides whether a task is needed.
Task-shaped: specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Over 5 acceptance criteria or 3 deliverables: split into children, or record why with specrune task set-decompose <task>.
Simple questions/typos: just do them.
[/workflow-state:no_task]
~~~

~~~ Per-turn breadcrumb: subagent session without its own task pointer
[workflow-state:delegated]
You are a subagent session: your task context arrives in the curated prompt,
not via a session pointer. Do not create, start, finish, or set the status of
tasks - that belongs to the main session. If reality contradicts this block,
report the mismatch to the main session and continue your assigned work. Do
not invent a task to fix it.
[/workflow-state:delegated]
~~~

### Phase 1: Plan

Understand the request, write it down, gather context, then activate the task.

~~~ Per-turn breadcrumb: Phase 1 (status='planning')
[workflow-state:planning]
Phase 1 — Plan. Active task: {task}
Steps 1.1-1.3: specrune-brainstorm writes prd.md with a proving test (Phase 2 is test-first), curates implement.jsonl / check.jsonl, specrune task start.
No implementation code. Step text: specrune context --mode phase --step N.N
[/workflow-state:planning]
~~~

### Phase 2: Execute (TDD loop)

Write the test that expresses the requirement, watch it fail, then implement.

~~~ Per-turn breadcrumb: Phase 2 (status='in_progress')
[workflow-state:in_progress]
Phase 2 — Execute (TDD). Active task: {task}
Steps 2.1-2.3: specrune-before-dev; red, green, refactor.
Step 2.4 dispatch specrune-check — fresh; findings go to review.md. Step 2.5 fix open findings, then repeat 2.4-2.5.
Autonomous: never ask the user; green = no new blocker/major, closed; then specrune task finish. Round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress]
~~~

~~~ Per-turn breadcrumb: Phase 2 (status='in_progress', dispatch.mode=inline)
[workflow-state:in_progress-inline]
Phase 2 — Execute (TDD, inline mode). Active task: {task}
Steps 2.1-2.3 in this session: specrune-before-dev; red, green, refactor.
Step 2.4 own fresh check against check.jsonl writes review.md; no specrune-check sub-agent. Step 2.5 fix open findings; repeat 2.4-2.5.
Autonomous: never ask the user; green = no new blocker/major, closed; then specrune task finish. Round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-inline]
~~~

~~~ Per-turn breadcrumb: Phase 2 (status='in_progress', dispatch.check=inline)
[workflow-state:in_progress-check-inline]
Phase 2 — Execute (TDD, check inline). Active task: {task}
Steps 2.1-2.3 in this session: specrune-before-dev; red, green, refactor.
Step 2.4 own fresh check against check.jsonl writes review.md; no specrune-check sub-agent. Step 2.5 dispatch specrune-implement to fix; repeat 2.4-2.5.
Autonomous: never ask the user; green = no new blocker/major, closed; then specrune task finish. Round 3 red: change approach, no handoff. Step: specrune context --mode phase --step N.N
[/workflow-state:in_progress-check-inline]
~~~

### Phase 3: Finish

Verify every acceptance criterion, update stale specs, commit, open the PR, then
record and archive — all on the task branch, before it merges, without further
confirmation. Merging is the human's call.

~~~ Per-turn breadcrumb: Phase 3 (status='completed')
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.1 Spec update: specrune-update-spec; Read the target spec before editing, skip typo-level changes; promote only cross-task, long-lived, verifiable rules, else keep in the session record.
Steps 3.2-3.3: commit code+specs, push branch, open PR; every criterion backed by a passing test; specrune task finish; specrune session record; specrune task archive <task>; push. Never merge or push base.
No questions: run straight through. Step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished; it must not be flipped back to completed. No wrap-up.
Look: specrune task show <task>. Close: specrune task archive <task>.
Resume: specrune task start <task> (reopens, records pickup); progress: specrune task set-status <task> in_progress --note "where you stopped".
[/workflow-state:canceled]
~~~

### Rules

- One active task per session. Switching tasks is task start, not a second
  pointer.
- A red test is not a failure of the task; it is the starting line of the work.

### Loading Step Detail

    specrune context --mode phase --step 1.1

## Phase 1: Plan

#### 1.0 Create task [required · once]

    specrune task create "<title>" --slug <ascii-slug> --description "<what this task delivers>"

Creating a task also points the breadcrumb at [workflow-state:planning] when a
session identity is available; run from a bare shell (no session identity) or with
--no-start and nothing is bound. Step 1.3 binds it.

#### 1.1 Requirement exploration [required · repeatable]

Before writing requirements, answer the decomposition question: does this finish
in one task? Over 5 checkboxes under "## 验收标准" or over 3 items under
"## 交付物" means split it. Related slices become children of a parent
(--parent, plus --depends-on for the ordering); unrelated slices become separate
tasks with no link. Either way specrune task start demands the answer: children
on the task, or one specrune task set-decompose <task> "<why one task finishes
this>". Then fill prd.md with the six sections the specrune-brainstorm skill
defines — Goal, Confirmed Facts, Requirements, Acceptance Criteria, Out of Scope,
Open Questions — and for each acceptance criterion decide the test that will prove
it: write the failing test's name and intent beside that criterion.

#### 1.2 Configure context [required · once]

Curate implement.jsonl and check.jsonl. check.jsonl matters most here — it
is what turns "looks done" into "verified".

#### 1.3 Activate task [required · once]

    specrune task start <task>

Ask the user before running it. Activation is where the plan stops being a
draft: show the slug, the goal and the acceptance criteria, wait for a yes. This
is the last confirmation: after activation, Phases 2-3 run to archive without
asking; the user can interrupt at any time.

## Phase 2: Execute (TDD)

#### 2.1 Red — write the failing test [required · repeatable]

Write the test that expresses the next requirement. It must fail for the reason
you expect, not because of a typo. A test that passes immediately proves nothing.

#### 2.2 Green — implement to pass [required · repeatable]

Write the minimal implementation that turns the test green. Resist the urge to
generalize beyond what the tests require; refactor in the next step.

#### 2.3 Refactor within green [on demand]

Clean up the implementation while the test stays green. If the refactor breaks
the test, the refactor is wrong — revert, do not paper over it.

#### 2.4 Review — fresh check [required · repeatable]

Dispatch a fresh check sub-agent for each round. It reads the task artifacts,
check.jsonl and review.md in the task directory, verifies every open or fixed
finding from earlier rounds first, then looks for new ones. Findings record id,
severity (blocker / major / minor / nit), file:line, evidence and status (open /
fixed / verified / rejected / deferred) in an append-only ledger.

A finding must trace to an acceptance criterion, a spec in check.jsonl or the
review checklist; otherwise it is at most a nit. Do not invent new standards
between rounds. A round that edited code, specs, task artifacts, or templates
cannot be green: if it fixed a mechanical or local issue, its verdict stays red
and the next fresh round verifies it. Writing review.md is the only permitted
write and does not make the round red. A blocker/major fix that changes runtime
behavior is verified only when its Proof: line is there (see the specrune-review
skill). Green requires no new blocker/major and every finding terminal
(verified / rejected / deferred); open and fixed are
still unfinished. Minor/nit may be deferred with a reason; a blocker/major is
never rejected or deferred — it stays open until fixed and verified. The check
agent records Candidate: green|red for the round; the main session confirms it
and records the final Verdict: green|red.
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
Never ask the user: after activation the loop runs to green. Three red rounds are a strategy checkpoint, not a
handoff: re-read prd.md, the specs and the ledger, load specrune-retro,
change the approach, then continue with fresh rounds. Only a hard deadlock —
contradictory acceptance criteria or a missing credential/permission — ends the
run: record the evidence in review.md and the session record and report it;
never edit the acceptance criteria to force green.

#### 2.5 Fix findings and re-review [required · repeatable]

Dispatch the implement sub-agent to read review.md, fix each open finding and
append a fix record under it — for a blocker/major fix that changes runtime
behavior, with a Proof: line (the test went red before the fix, or a mutation
went red on an assertion); when dispatch.implement is inline, fix them in
this session instead. It does not close findings; only the next fresh check can
mark them verified. Then return to 2.4 with a new check dispatch. At the strategy checkpoint (3 red
rounds) change the approach and keep going — never hand the ledger to the user.
A blocker/major is fixed, not deferred or rejected; minor/nit may be deferred
with a reason.

## Phase 3: Finish

#### 3.1 Spec update [required · once]

If the change introduced a contract the specs do not describe, update them now.
The trigger is decidable: if a spec sentence that exists today would be wrong
after this change (command/flag/output contract, field format or boundary,
error semantics, injection/install behavior), or the change revealed or
introduced naming drift (one concept under two names, one word naming two
entities across a boundary), you owe the update — a term block is written as
soon as the drift surfaces, not deferred to the user. Otherwise
skip it and record "no spec sentence goes stale" in the session record. For
structured decision summaries and Promote: candidates, promote only a
cross-task, long-lived, verifiable, currently valid rule with a clear target,
conflict result and supersedes relation; otherwise keep it in the task record
and record it in the session record — do not prompt or block archive.

#### 3.2 Commit and open the PR [required · once]

Commit code and spec updates together. Then push the task branch and open the
PR (body: "Closes #<issue>" when the task is tracked online). Run straight
through without asking. Stop there: merging is the user's action — do not run
gh pr merge, do not merge into the base branch yourself, and never push to
base. No remote or no PR flow? Skip the push/PR half and keep the commit on the
task branch.

#### 3.3 Record and archive on the branch

Verify every acceptance criterion in prd.md is backed by a passing test, then on
the task branch and **before the PR merges**:

    specrune task finish
    specrune session record --title "…" --commit "<work commits>" …
    specrune task archive <task>
    git push

The record and the archive commits belong to this PR, not two patches after
it. Archiving on the base branch after a merge bypasses review, so the tool
refuses it, and session record skips its auto-commit in the same situation.

Archive flips the status to completed and moves the directory to
.specrune/tasks/archive/<YYYY-MM>/. A canceled task keeps its status and its
empty completion date, and an already-set completedAt is never overwritten —
that date is the day the work finished, not the day it was filed away.

## Customizing the Workflow

This file is yours. The parser depends on ## Phase Index, the
[workflow-state:*] blocks, and #### N.M step headings. Everything else is prose
you can rewrite.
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
