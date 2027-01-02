package specrune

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
			Content:     tddWorkflowMD(),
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

// tddWorkflowMD 是测试驱动变体。
//
// 结构锚点（## Phase Index / [workflow-state:*] / #### N.M）与 native 一致，
// 仅 Phase 2 的执行顺序不同：先落测试、再落实现、以测试通过作为「实现完成」的
// 判据。文案自撰，不复制上游。
func tddWorkflowMD() string {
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
