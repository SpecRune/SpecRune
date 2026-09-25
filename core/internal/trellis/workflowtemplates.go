package trellis

// 本文件提供可切换的 workflow.md 模板，对应上游 `trellis workflow` 命令的
// 模板清单。上游有 native / tdd / channel-driven-subagent-dispatch 三种，
// 外加从注册表网络拉取的 marketplace 模板；后者依赖网络且在离线构建里没有
// 意义，本实现只内置前三种。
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
		{
			ID:          "channel-driven-subagent-dispatch",
			DisplayName: "Channel-driven Subagent Dispatch",
			Description: "Phase 2 的每个步骤经 channel 子系统派发给独立 worker，主会话只编排。",
			Content:     channelDispatchWorkflowMD(),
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

1. Specs before code. Spec files under .trellis/spec/ describe how this
   project does things. Read the relevant ones before changing code.
2. One active task at a time. The per-turn breadcrumb reports which task and
   its state.
3. A test is the first artifact of a requirement. If you cannot write a test
   that fails for the right reason, you do not yet understand the requirement.
4. Green is the gate. Nothing is "done" until the relevant test passes and
   stays passing.

## SpecRune System

### Developer Identity

.trellis/.developer holds your name and is gitignored. Override with the
TRELLIS_DEVELOPER environment variable. Tasks record a creator and an
assignee; assignee defaults to you.

### Spec System

Specs under .trellis/spec/ are the contract between planning and execution.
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
No active task. If this request is task-shaped, start by creating one:
  specrune task create "<title>" --description "<what it delivers>"
Otherwise just answer it.
[/workflow-state:no_task]
~~~

### Phase 1: Plan

Understand the request, write it down, gather context, then activate the task.

~~~ Per-turn breadcrumb: Phase 1 (status='planning')
[workflow-state:planning]
Phase 1 — Plan. Active task: {task}
Fill prd.md with requirements and acceptance criteria. For each acceptance
criterion that is testable, note the test you will write first in Phase 2.
Do not write implementation code in this phase.
[/workflow-state:planning]
~~~

### Phase 2: Execute (TDD loop)

Write the test that expresses the requirement, watch it fail, then implement.

~~~ Per-turn breadcrumb: Phase 2 (status='in_progress')
[workflow-state:in_progress]
Phase 2 — Execute (TDD). Active task: {task}
For each requirement: write a failing test (red), implement to pass (green),
refactor within the green. Do not declare the task done while a test is red.
[/workflow-state:in_progress]
~~~

### Phase 3: Finish

Verify every acceptance criterion, update stale specs, commit, archive.

~~~ Per-turn breadcrumb: Phase 3 (status='completed')
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Confirm every acceptance criterion in prd.md is backed by a passing test.
Update any spec this change made stale, then commit and archive:
  specrune task archive <task>
[/workflow-state:completed]
~~~

### Rules

- One active task per session. Switching tasks is task start, not a second
  pointer.
- A red test is not a failure of the task; it is the starting line of the work.

### Loading Step Detail

    specrune context --mode phase --step 1.1

## Phase 1: Plan

#### 1.0 Create task [required · once]

    specrune task create "<title>" --description "<what this task delivers>"

Creating a task activates it, moving the breadcrumb to [workflow-state:planning].

#### 1.1 Requirement exploration [required · repeatable]

Read the request against the codebase. For each acceptance criterion, decide the
test that will prove it. Write the failing test's name and intent into prd.md.

#### 1.2 Configure context [required · once]

Curate implement.jsonl and check.jsonl. check.jsonl matters most here — it
is what turns "looks done" into "verified".

#### 1.3 Activate task [required · once]

    specrune task start <task>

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

#### 2.4 Quality check [required · repeatable]

Run the full check pass against check.jsonl. Red means the requirement is still
unmet; fix the cause, not the test.

## Phase 3: Finish

#### 3.1 Spec update [required · once]

If the change introduced a contract the specs do not describe, update them now.

#### 3.2 Commit changes [required · once]

Commit code and spec updates together.

#### 3.3 Wrap-up

Verify every acceptance criterion in prd.md is backed by a passing test, then:

    specrune task archive <task>

## Customizing the Workflow

This file is yours. The parser depends on ## Phase Index, the
[workflow-state:*] blocks, and #### N.M step headings. Everything else is prose
you can rewrite.
`
}

// channelDispatchWorkflowMD 是「经 channel 子系统派发」变体。
//
// Phase 2 不再由主会话直接改代码，而是把每个步骤作为一个 worker 经
// specrune channel 派发，主会话只负责编排与汇总。这正好对接我们已实现
// 的 channel 子系统（见 internal/channel）。
func channelDispatchWorkflowMD() string {
	return `# Development Workflow — Channel-driven Subagent Dispatch

This variant runs Phase 2 through the channel subsystem. The main session does
not edit code directly; it spawns workers, one per step, and aggregates their
results. Read this document at session start.

## Core Principles

1. The channel is the work queue. Each step is a worker spawned via
   specrune channel; the worker's events are the audit trail.
2. One active task at a time. The per-turn breadcrumb reports which task.
3. Workers are isolated. A worker that crashes does not corrupt the main
   session's context. Ablate the channel to remove every worker artifact at once.
4. Aggregate, don't interleave. Wait for each worker to finish before
   starting the next dependent step.

## SpecRune System

### Developer Identity

.trellis/.developer holds your name and is gitignored. Tasks record a
creator and an assignee.

### Channel Subsystem

specrune channel create <name> makes a channel directory under .trellis/.
Each worker writes events.jsonl there; specrune channel messages is the read side.
specrune channel rm removes a channel's runtime entirely.

## Phase Index

### Request Triage

Create a task when the work has requirements worth writing down.

~~~ Per-turn breadcrumb: no active task
[workflow-state:no_task]
No active task. Create one if this request is task-shaped:
  specrune task create "<title>" --description "<what it delivers>"
[/workflow-state:no_task]
~~~

### Phase 1: Plan

Understand the request, write artifacts, then activate the task.

~~~ Per-turn breadcrumb: Phase 1 (status='planning')
[workflow-state:planning]
Phase 1 — Plan. Active task: {task}
Fill prd.md. Decide which Phase 2 steps become channel workers. Activate the
task only after both manifests have real entries.
[/workflow-state:planning]
~~~

### Phase 2: Execute (channel dispatch)

Each step is a worker. The main session orchestrates.

~~~ Per-turn breadcrumb: Phase 2 (status='in_progress')
[workflow-state:in_progress]
Phase 2 — Execute via channel. Active task: {task}
For each step: specrune channel spawn <worker> with the step prompt. Wait for
done before the next dependent step. Aggregate results into the task artifacts.
[/workflow-state:in_progress]
~~~

### Phase 3: Finish

Verify, update specs, commit, archive.

~~~ Per-turn breadcrumb: Phase 3 (status='completed')
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Verify every acceptance criterion. Then archive the task and prune ephemeral
channels:
  specrune task archive <task>
  specrune channel prune --ephemeral --yes
[/workflow-state:completed]
~~~

### Rules

- A worker is a unit of work, not a thread. Spawn, await done, then proceed.
- Ephemeral channels are cleaned by prune --ephemeral; persistent channels stay.

### Loading Step Detail

    specrune context --mode phase --step 1.1

## Phase 1: Plan

#### 1.0 Create task [required · once]

    specrune task create "<title>" --description "<what this task delivers>"

#### 1.1 Requirement exploration [required · repeatable]

Write acceptance criteria into prd.md. Mark which steps will run as workers.

#### 1.2 Configure context [required · once]

Curate implement.jsonl and check.jsonl so workers receive the right spec.

#### 1.3 Activate task [required · once]

    specrune task start <task>

## Phase 2: Execute (channel)

#### 2.1 Create channel [required · once]

    specrune channel create <channel>

A channel groups the workers for this task. Ephemeral flag removes it on run.

#### 2.2 Spawn implement worker [required · repeatable]

    specrune channel spawn <channel> implement --message "$(cat prd.md)"

Wait for done before spawning dependent workers.

#### 2.3 Spawn check worker [required · repeatable]

    specrune channel spawn <channel> check --message "verify against check.jsonl"

Red result means the requirement is unmet; re-plan, do not patch blindly.

#### 2.4 Read & aggregate [required · repeatable]

    specrune channel messages <channel> --last 50

Pull worker output into the task artifacts.

## Phase 3: Finish

#### 3.1 Spec update [required · once]

Update specs if the change introduced a new contract.

#### 3.2 Commit changes [required · once]

Commit code and spec updates together.

#### 3.3 Wrap-up

    specrune task archive <task>
    specrune channel prune --ephemeral --yes

## Customizing the Workflow

This file is yours. The parser depends on ## Phase Index, the
[workflow-state:*] blocks, and #### N.M step headings.
`
}
