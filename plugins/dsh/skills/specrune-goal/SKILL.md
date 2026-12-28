---
name: specrune-goal
description: Hand the bound SpecRune task to the host's goal driver so it runs unattended until the task is archived. Create the goal in the same human turn as `task start` after the user's yes, or whenever the user says they are leaving, going to sleep, or wants an unattended run (无人值守/离开/先睡). Requires a goal-capable host (DSH).
---
# Unattended Runs

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

This hands the bound task to the host's goal driver: one objective survives
across rounds, the host starts a new round whenever the agent goes idle, and each
round reads its own state and then does the workflow step that applies. **A goal
round is not re-assembled**: the system prompt stays as it was, so the round
carries no workflow breadcrumb — read it yourself (see *Every round*).

**The task is the source of truth; the goal is only the driver.** A goal never
changes the task status, never substitutes for `task finish`, and never redefines
what "done" means.

## Separate terminal mode

When the user chooses the shared foreground controller, explain `specrune-dsh-goal --help` and stop here. The user operates it in a trusted worktree on macOS or Linux. Never invoke it or confirm its prompts on the user's behalf. It uses independent headless sessions and its own cancellation and recovery. Do not create or continue a native goal for that worktree in parallel. If a shared run is unresolved, have the user check its status before continuing. The remaining instructions apply to DSH native goals only.

Keep an existing matching native goal in its original session. For the separate terminal mode, the user can inspect the scope with `preview` and find a lost run ID with `specrune-dsh-goal status --current --context-key KEY`. Neither takes a reservation. Use the exact original `--run` for `cancel` or explicit `--task` recovery. A pending action needs evidence before any further work.

- Read each acceptance item and its continuation lines. Prepare a short list of required files by AC number. Keep optional files separate. Compare it with the preview's `deliverables` and require a real citation for each required file. Simple tasks need no extra configuration.
- When a requirement names several outputs or the preview misses one, offer to draft a `deliverables` entry such as `{"AC1":["result.txt","guide.md"]}` for the user's trusted `--verify @verify.json` profile. Keep the approved `command`, optional `assertion` and exact standard output `checks`. Never add a write permission, drop a required path or silently change a profile. Clarify conflicting requirements before starting.
- If preview or status reports a `compatibilityIssue` or a missing CLI capability, explain which capability is needed. Suggest a matching CLI or the manual workflow. Never remove a file or relax the checks to get past the warning.
- With the original binding, use `resume --current` and the verified key. Supply the missing inputs from `requiredFlags` or reuse the full original parameters. After archive clears the binding, use `resume --task REF --context-key KEY --run ID` with the original values and required inputs to confirm the existing result.
- For `add-assertion`, identify a real failure line before suggesting a marker. For `retry-checks`, check missing lines and environmental changes. Two consecutive successful checks are required before review.
- Resuming a new closing step requires confirmation and fresh verification. For `recheck`, investigate the failure first. For `inspect`, preserve the worktree and check the evidence manually. Silent failures cannot supply a marker. Missing evidence from an older review blocks new closing actions. Never extend the original permissions or repeat an uncertain write.
- An older checkpoint without a file list may show `inspect` even for a text-only checklist. Check the original scope and review first. If the evidence is sufficient, use the full original arguments and run ID to resume.

## When to use

- The user confirmed `specrune task start` (the last human confirmation; Phases 2-3
  then run to archive without asking), or said they are leaving, going to sleep,
  or asked for an unattended run (无人值守 / 离开 / 先睡). There is deliberately
  **no slash command**: a command injects its body as `skill-invocation`, and
  goal creation requires a direct human message, so `create_goal` would be
  refused in that same turn. The user's yes carries the authorization.
- **Create the goal as part of the activation turn.** Running `specrune task start`
  after the user's yes is the authorization: in that same direct-human turn,
  create the goal for the bound task so the host keeps starting rounds until
  archive. Never create one during planning or when the bound task is not
  `in_progress`. If a goal already exists (for example the host's own guidance
  created one), reuse it — `get_goal`, then the table below — never create a second.
- The bound task must be `in_progress`:
  - no task bound → ask for `specrune task create` / `task start`; stop;
  - `planning` → ask for `specrune task start`; planning is not finished; stop;
  - `completed` → archive it (`specrune task archive <task>`); it is past the
    finish gate already. Then stop.
- **`task start` can refuse**, and the status will still read `planning` afterwards.
  Three gates, in this order: no `decompose_reason` (required even under the
  threshold), an empty implement/check manifest, and a `design.md` without a
  `## 备选方案` / `## Alternatives considered` section. Each is fixable in one
  step: `task set-decompose <task> "<why>"` for the first — write the real reason,
  not a phrase that clears the gate — `task add-context` for the second, and
  writing that section for the third, not editing a flag. Read the refusal, fix
  it, then retry; telling the user to "run task start again" without that just
  loops.

## What to do

1. `specrune task current --json` — the plain form prints only the path; the
   status comes from `--json` (or from the injected session context). Read the
   bound task, its slug and its status. The task path is
   `.specrune/tasks/<slug>/`.
2. Parent task? Run `specrune task next <task>`. It lists the actionable
   children of a parent; when it answers "既不是父任务也没有父任务" the task is a
   leaf. **A parent has no executable steps** — its progress is the children's
   count — so target the first actionable child instead of the parent.
3. `get_goal` — read any existing goal, then take the branch in the table below.
   Never create a second goal next to a live one. **`specrune task create` rebinds
   the session** to the new task, so never create one mid-run: it would leave the
   objective pointing at a task you are no longer bound to.
4. `create_goal` with the objective below. Bind a leaf, but name the parent: the
   objective is the one thing a round cannot edit, so for a task tree it has to
   describe the whole sweep, not just the child you are standing on. Leave
   `max_goal_rounds` alone: a cap below 3 makes `blocked` permanently
   unreachable, and once the budget is spent only a human can raise it. The
   user's confirmation *is* the authorization: DSH requires a direct human turn
   for goal creation, and `task start` happens in one. Show the objective in
   your reply so they can see what you committed to.
5. **Only if `create_goal` is refused** with `this goal operation requires a
   direct human turn on a top-level agent` — the run was started by something
   that is not a human message — print the objective and tell them to paste it
   after `/goal `. That command creates and arms the goal through the command
   path, which has no human-turn check, so it succeeds where the tool does not.
   Their line is the last chance to correct the task path. Never work around the
   refusal by re-sending the text yourself.
6. From then on, every round starts with the state commands in *Every round*. No
   breadcrumb names the step for you.

## Stopping, once the goal exists

**In goal round 1 or 2, `update_goal` `blocked` is always refused.**
**Refused before goal round 3** — the host answers
`blocked requires at least 3 consecutive goal rounds; current round is N`. Do
not try it as a probe — measure the move by `roundsStarted` from `get_goal`, not
by what the situation seems to deserve. Below 3 the answer unlocks nothing:
`blocked` is still refused after it and ending the round only queues another.

**Routine workflow stops are not stops.** After activation the run goes to
archive without asking: a red review round, a blocker/major, spec promotion or
finishing are decided by the workflow, never by a question. Only a **hard
deadlock** ends the run — contradictory acceptance criteria, or a missing
credential/permission. Report it with evidence in `review.md` and the session
record, then use one of these three:

1. **`update_goal` `blocked`** — the durable stop, from goal round 3 onward.
   Before that it is unavailable for a problem found in the first two goal rounds.
2. **`ask_user_question`** — it blocks the tool call, and the answer comes back as
   that call's result. The round stays a goal round, so nothing is revoked; but
   nothing is granted either. The answer does not advance `roundsStarted`, so in
   goal round 1 or 2 `blocked` is still refused after it — the same threshold
   this list opened with. What the answer buys you is a decision, not a stop
   action. It works from goal round 1, which is exactly why it is the only move
   available in the first two. Reserve it for a hard deadlock or a user-owned
   decision that truly blocks; a question about something you could verify
   yourself burns their night, and routine workflow stops never justify it.

   **Record the answer in the task artifacts** — in `review.md` or a dedicated
   decision section, write what you asked, what the user chose, and why. The
   audit chain needs it: a check once flagged "the user picked X" that lived only
   in a code comment, unverifiable at the artifact layer.

   **Before asking, check whether this run already asked the same question** —
   scan the session or the ledger. If the last answer came back empty (timeout,
   never delivered), say so when you re-ask: "no reply received last time" goes
   in the question text you show the user. Measured: the first
   `ask_user_question`'s tool/result was empty, so the same question went out
   twice.

   A turn opened by a sub-agent relay (`agent-message`, `subagent-settled`) is
   the case that refuses: it is neither a direct human turn nor a goal round, so
   the tools that change the goal are refused in it. `get_goal` still reads,
   because it does no authority check. A relay message landing inside an
   already-open goal round does not displace it — that round keeps its authority.
3. **Ending the turn** — **not a stop.** The driver queues the next goal round
   the moment the agent goes idle, with no backoff, until `maxGoalRounds` (256 by
   default). A round that ends with "nothing to do" buys another round that also
   does nothing.

Never end a round idle: make progress, block, or ask only on a hard deadlock.
"Ask the user" anywhere below means option 2 — except before `create_goal`, where
the human is still on the line and a plain reply reaches them.

The run can also stop **without saying so**: `activation` flips to `disarmed` on
a session resume or fork, on a turn that ends `max-tokens`, on an aborted turn
(always when the session was disposed; otherwise when no goal round was already
claimed), and on any agent error. An abort that interrupts a claimed goal round
pauses the goal instead. The goal then reads `phase: active` with no round
coming. `/goal` shows the activation, and a disarmed goal needs the user to
`/goal resume`.

## Objective template

Fill it once, at creation. It is the only thing that survives the round boundary,
so it has to carry the whole bar:

```
Drive SpecRune task <slug> (path: .specrune/tasks/<slug>/) until it is archived.

Every round, before anything else: run `specrune task current --json` and
`specrune context --mode phase`. No breadcrumb is injected into a goal round, and
the phase index drops the `[workflow-state:*]` bodies (only the label comments
remain), so once you are in Phase 2 read each step body with
`specrune context --mode phase --step <id>` and verify the step title.
In native, review at 2.2 and fix at 2.3. In TDD, prove the expected failure
first, implement to pass, then review at 2.4 and fix at 2.5. Follow the
project's actual workflow and dispatch mode. Dispatch specrune_implement /
specrune_check when required. Never invent a step.
Keep the original worktree, approved scope and any local-only limit.
Report the active step and the evidence at each review or change of phase.
Verify each named deliverable against its own evidence. After a pause,
reconcile attempted writes first. Before a new finish, commit or archive,
repeat approved checks that are safe to run again. Stop on failure or
uncertainty.

After dispatching a sub-agent, end the round. Do not `sleep` and poll for it: the
next goal round is already queued, and it starts by reading review.md and
`git status`.

Done only when all three hold:
1. every acceptance criterion in prd.md is satisfied and has citable evidence;
2. `specrune task finish` succeeds;
3. the task directory is archived under .specrune/tasks/archive/<YYYY-MM>/.

Push or open a PR only when authorized and required by this project.
Leave merging to the user.
Never run `specrune task finish` while review.md still lists a non-terminal
blocker or major finding.
Never edit prd.md's acceptance criteria, and never defer one of them, to make
review.md green.
Never reject or defer a blocker/major: fix it.
Three red review rounds means change the approach and continue — never hand the
ledger to the user.
Mark the goal complete only after step 3 — completion ends the run, so a goal
marked complete over an unarchived task never comes back.
```

**The objective cannot be rewritten from inside a round.** `update_goal` `edit`
needs a direct human turn, and a goal round is not one, so anything the run must
do later has to be in the objective now. "Retarget when this child is done" is
not a plan — that call will be refused. For a task tree, write the whole sweep:

```
Drive SpecRune task <parent> (path: .specrune/tasks/<parent>/) until it is
archived: bind each actionable child with `specrune task start`, archive it, then
return to the parent and finish it. If the tree turns out to have a shape this
objective does not cover, stop and ask instead of inventing children.
```

Changing the objective mid-run stays a human action: `/goal edit <objective>`.

## Existing goal

| `get_goal` returns | Do |
|---|---|
| nothing | `create_goal` |
| same task, `phase: active`, `activation: armed` | reuse it; do not create another |
| same task, `activation: disarmed` (after a resume/fork, an aborted or `max-tokens` turn, or an agent error) | ask the user to rearm (`update_goal` action `resume`); rearming is the user's call |
| `phase: paused` | ask the user: resume or clear |
| `phase: blocked` | report the blocker; resuming is the user's call |
| `phase: complete` for this task | `create_goal` for the next task — only reachable on a human turn, since no rounds follow a complete goal |
| a different task | **stop.** `update_goal` `edit` is refused in a round; ask the user to `/goal edit <objective>` |
| child archived, parent still open | covered by the objective? `specrune task start` the next child and keep going. Not covered? the run ends here — ask |

`update_goal` needs the `id` and `revision` from `get_goal`; re-read the goal
after every successful update.

Blocked and paused are **goal states only**: the task stays `in_progress` and
its files stay untouched. `pause` needs a direct human turn too, so it is the
user's move (`/goal pause`), never something a round does to itself.

## Every round

1. `specrune task current --json` first. If the bound task's path differs from
   the objective, stop: a round cannot rewrite the objective. Report the mismatch
   and ask. Never keep working on a stale objective.
2. **No breadcrumb arrives.** The host does not re-assemble the system prompt for
   a goal round; the injected message carries only `<goal_round>`. So assume
   nothing is in context and read the state yourself, in this order:
   `specrune task current --json` (bound task and status) and
   `specrune context --mode phase` (which phase you are in).
3. **The phase index does not carry the step instructions.** `--mode phase`
   removes the *body* of each `[workflow-state:*]` block (only the
   `<!-- Per-turn breadcrumb: ... -->` labels survive as empty placeholders), so
   `Step 2.1 dispatch specrune-implement` / `Step 2.2 dispatch a fresh
   specrune-check` are *absent* from it. In Phase 2 fetch each body explicitly:
   `specrune context --mode phase --step 2.1` and each applicable step. Check
   the step title against the task worktree's workflow. In native, use
   `--step 2.2` for review and `--step 2.3` for fixes. In TDD, those steps
   implement and optionally refactor. Use `--step 2.4` for review and
   `--step 2.5` for fixes. Follow custom steps by their own titles and IDs.
4. A `<workflow-state>` block that *does* show up is reference only: it describes
   **the repository the session started in**, not necessarily the one holding the
   task, and `working_directory` moves the tools; it does not move
   the injection. When it disagrees with
   `task current`, the task status wins — run the commands in step 2 from the
   task's own repository and say in your reply that the injected context points
   elsewhere.
5. **Never `sleep` to wait for a sub-agent.** After dispatching `specrune_implement`
   or `specrune_check`, end the round; the next goal round is already queued and
   its step 2 reads `review.md` and `git status` to see the result. Polling costs
   the whole wait in tokens and buys nothing — one measured run spent 101 `sleep`
   calls, about 7.5 hours of the machine idling, almost all of it waiting for
   sub-agents that had already finished.

### Review rounds: five hard constraints

1. **Fresh every round.** Dispatch a new `specrune_check` for each review round.
   Never reuse the previous round's conclusion, and never "remember" that it was
   just checked. Put the round number in the dispatch prompt — the check agent
   cannot know it, and will number the ledger from its own count of goal rounds
   instead, leaving two competing numbering schemes in one file.
2. **Three red review rounds is a strategy checkpoint, not a handoff.** Still red
   in review round 3 → never hand the ledger to the user and do not open another
   round with the same approach: re-read prd.md, the specs and the ledger, load
   `specrune-break-loop`, change the approach (rollback a wrong shape of your
   own, add missing context to the manifests), record the checkpoint in the
   ledger, then continue with fresh rounds. Review rounds and goal rounds are
   separate counters; read `roundsStarted` from `get_goal` before blocking.
3. **A round that changed anything is not green.** Fixed code, specs, task
   artifacts or templates → this round's verdict stays red and the next fresh
   round verifies the fix. Writing `review.md` is the only permitted write.
4. **Candidate and Verdict are separate.** The check agent records
   `Candidate: green|red`; only the main session records the final
   `Verdict: green|red`.
5. **Never dispose of a blocker or major yourself.** Deferring or rejecting one
   is not yours to do, and there is no one to ask: it stays open until fixed and
   verified by the next fresh round. Only minor/nit may be deferred with a reason.
   Never defer an acceptance criterion to reach green.

#### When two criteria contradict

Two acceptance criteria that demand opposite results from the same input cannot
both hold, and no amount of fixing changes that: each "fix" just moves the red
from one criterion to the other, and the round count burns while the code returns
to where it started. Recognise it as a spec defect, not an implementation one.

Stop at the first red round that names it, record which two criteria collide and
why as the hard deadlock in the ledger, and report/block it — the user owns the
criteria. Do not ping-pong the implementation between them, do not defer one criterion
to reach green, and do not rewrite either one — even when deleting a
single line would turn the whole board green. That last move is the tempting one,
and it is exactly what the ledger exists to catch.

## Phase coverage

A goal can be created at any point. What each phase means — the phase index tells
you which one you are in, and the step bodies (`--step N.N`) state the exact
action, so this section only says what the goal does with it:

- **Plan — not taken over.** A goal is only meaningful once the task is
  `in_progress`. If the user leaves during planning, say so and ask for
  `specrune task start`. A goal that already covers a planning task (created with
  `/goal`, or by following the host's own `create_goal` guidance) is driven too:
  follow the workflow's research rule and record the dispatch slip with
  `specrune dispatch <slug>`.
- **Execute — driven.** Use the selected template and dispatch mode above.
  For every fresh check, compare the diff against the approved PRD, record
  evidence for each criterion and reverify all earlier findings. Repeat after fixes.
  At a strategy checkpoint, roll back only your own wrong shape (never work you
  did not write); otherwise fix forward. Missing context in a dispatch →
  `specrune task add-context` and re-dispatch; `specrune task validate` is a
  cheap pre-dispatch check.
  Before changing a style or a function, read the existing implementation first
  and confirm what you are adding is not already there — a measured run added a
  block that duplicated the base CSS verbatim, with a comment justifying a
  difference that did not exist.
- **Finish — still required.** A debug retrospective only when the task cost
  more than expected and it names a specific cause, never "needs more tests"
  (load `specrune-break-loop`); then the spec update question below; then commit
  code and spec together, then record and archive within the user's permissions.

**The spec update has a decidable trigger** (load `specrune-update-spec`) — when
in doubt, ask whether a spec sentence that exists today would be **wrong** after
this change:

- **must update**: a CLI command, flag or output contract; a field format or
  boundary behaviour a spec already describes; error semantics; the
  injection/install chain's behaviour.
- **may skip**: an internal refactor, a test fix, comment and wording changes, an
  implementation adjustment that changes no contract.
- **the test**: name the sentence. If you can point at one that the change makes
  false, you owe the update. If you cannot, say so in the session record — "no
  spec sentence goes stale" is a finding, "I did not get to it" is not.

The bar is "archived", and every finish-phase step sits before archiving. Walk
through them explicitly instead of jumping to the archive command — if the index
alone does not say which one is outstanding, read the step bodies.

## Before archiving

In order — archive is last, and nothing after it can be undone:

1. **Complex task → all four artifacts present and non-empty.** A task is
   complex if **any** of these holds — decide from `prd.md`, not from a file
   that may be missing:
   - `prd.md` shows a real technical decision: a choice between alternatives, a
     selection, a trade-off (look for `备选方案` / `方案 A/B` / `选 X 因为` /
     `alternatives` / `trade-off` / a design question in Open Questions);
   - `prd.md` has more than 5 acceptance criteria;
   - `design.md` already exists.

   Do **not** use "`design.md` exists" as the only signal: a task with a real
   design decision but no `design.md` yet is exactly what this check must catch
   — treating its absence as "not complex" lets the missing file exempt itself.
   A complex task needs `prd.md`, `design.md`, `implement.md` and `review.md`
   all present with real content; `design.md` needs a `## 备选方案` (or
   `## Alternatives considered`) section, and `implement.md` needs at least one
   checkbox. **A missing file is not fixed by `touch`ing an empty one** — go
   back to the phase that owns it and write the substance, then come back.
   Shipping with only `prd.md` is the real failure this checklist exists to
   catch.
2. `specrune specs --check` — the spec-reference gate, run after the spec update
   and before the commit.
3. `review.md` carries a final `Verdict:` line for the last round. A round that
   ends with only `Candidate:` has not been adjudicated; record the verdict
   before archiving.
4. `specrune session record` — once per session. A second call in the same
   session overwrites the same file; do not repeat it every round.
5. `specrune task finish`, then `specrune task archive <task>`.
6. `update_goal` `complete` last. The host answers it with an instruction to stop
   calling tools, so completing before the archive leaves a finished goal over an
   unarchived task — and nothing later reopens it.

**Steps 4 and 5 have a fixed order: `session record` before `task archive`,
never the reverse.** Archiving clears the session pointer to the task, so a record
run afterwards writes an entry with an empty `task:` field and still exits 0 —
the loss is silent. Measured across the archive history: 5 archives had their
record after the fact, and 25 more had none nearby.

## Never call

These change the installation, the plan, or the task's identity rather than the
work, and unattended nobody would notice the damage:

`init`, `update`, `upgrade`, `uninstall`, `ablate`, `restore`, `doctor`,
`import`, `platforms`, `inject`, `hook-serve`, `skills install`,
`skills remove`, `skills migrate`, `workflow --template`, `workflow sync`,
`context compile`, `task add-subtask`, `task remove-subtask`, `task rename`,
`task set-status`, `task set-meta`, `task set-branch`, `task set-base-branch`,
`task set-scope`, `task finish --force`.

`context compile` already happens inside the dispatch tools; calling it yourself
bypasses the dispatch contract. Status, metadata and scope are user decisions.
`task rename` is worse than it looks here: the objective pins the task's path,
and a rename leaves it pointing at nothing.
`task finish --force` is the bypass the CLI itself suggests when a parent still
has unfinished children — it finishes the parent over them. Unattended that is
exactly the wrong call: the children are the evidence that the parent is done.
`snapshot list` / `snapshot show` are diagnostics, not part of the flow.

`task set-decompose` is **not** on this list: it is how the first `task start`
gate is cleared. Write the reason the task actually has, not a sentence shaped
to pass — an invented reason is a planning decision made without the user.

## mem boundary

`specrune mem search "<keywords>"` (brief mode, the default) is allowed — to
answer "how did we solve this last time" about the blocker in front of you.
Forbidden: `--full`, `mem context <id>`, `mem extract`. They flood the context
and have nothing to do with the task. **Search mem to unblock, not to learn.**
If it does not unblock, stop — see *Stopping*.

## Todos are not acceptance criteria

`todo_write` is a session-scoped list: cleared at turn boundaries, freely
editable, shown in the UI. The `- [ ]` items in `prd.md` are task-scoped
evidence: they travel with the task and disappear only when it is archived.
There is no data link between the two, and the goal prompt never mentions todos.

**Do not write one in a goal round.** The projection is cleared on every
`turn/start`, there is no tool to read it back — only `todo_write`, which
replaces the whole list — and the person who would look at the card is asleep.
Re-writing it each round costs a call and drifts from reality the moment you
skip an item. What survives a round boundary is `prd.md`'s checkboxes,
`review.md`'s ledger; those are what the next round and the user actually read.

The card also lies when a round ends badly. A round that stops on a question or
a block leaves its last `in_progress` item frozen — nothing clears it until some
later `turn/start`, and `/goal clear` is a command that runs outside a turn, so
even clearing the goal leaves it spinning over work that stopped hours ago. The
UI has no "aborted" state to put it in.

**Completion is judged only by `prd.md`'s acceptance criteria and the
`review.md` ledger. A todo card is not evidence of anything** — it exists so the
user can see progress. In the composer the Todo and Goal cards are two siblings
reading two separate projections; both appearing at once means the round called
`todo_write`, not that the goal drives todos.

## Checkbox discipline

`task finish` does not read the checkboxes in `prd.md`. Unattended, that is the
easiest thing to fake:

1. One criterion ↔ one citable piece of evidence: a test name, a command
   output, a file and line. No evidence, no tick.
2. No batch ticking at the end. Each tick needs its own verification action.
3. Before `task finish`, read every criterion once. An unticked item is either
   finished with evidence now, or named as the reason you stop — in the blocked
   reason, or in the question when the host will not take a block yet.
4. **Never edit the `## Acceptance Criteria` items to make the list green.**
   Narrowing the bar is a planning change: never do it — record the deadlock and
   stop instead.

## Hosts without a goal tool

This skill needs `create_goal` / `get_goal` / `update_goal` (DSH ships them;
`/goal` is the manual equivalent). Without them the skill is unavailable: say so
and keep working the normal workflow. Do **not** emulate a goal with `todo_write`,
a reminder/schedule, or a plan document — none of them starts a new round, so the
run would silently stop after one turn while looking like it was handed off.
