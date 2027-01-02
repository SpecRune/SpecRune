---
name: specrune-goal
description: Runs a confirmed SpecRune task in DSH using the native goal driver. Starts in the same human turn as `task start` after the user's yes, or when the user requests an unattended run of an active task (leaving, going to sleep, 无人值守/离开/先睡). Requires a goal-capable host.
---
# Unattended Runs

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

DSH schedules rounds in the same conversation with the selected model. Keep
both. SpecRune owns the task and its workflow. A goal grants no extra permission.
Respect the user's latest limits, including local-only work or no unattended run.

## When to use

1. Call `get_goal` first. For status alone, just report. If the user declines
   a new goal, do not create one. If none is unfinished, honor that choice
   in the normal workflow.

   If the user withdraws unattended permission or asks to pause, stop task
   work. Require a direct top-level human turn and verify the same `active`
   goal, task binding and scope. Only then call `update_goal` with action
   `pause`, `goal_id` from the current `id` and its `revision`. Recheck
   `get_goal` for the same ID, returned revision, `paused` and `disarmed`
   before reporting success. Leave other goals and states untouched.
   Report the observed state and return. On failure or uncertain
   authority, identity or outcome, stop, explain why and warn that automatic
   rounds may continue.

   **Before any `task start`**, stop on lookup failure or a different or
   uncertain unfinished goal. Preserve the binding. For a matching unfinished
   goal follow the table below instead of restarting.
2. **Create the goal in the same direct human turn as activation.** The user's
   confirmation of the task and acceptance criteria authorizes `specrune task start`
   and the goal together unless they say otherwise. Check the intended worktree
   and task identity before start and confirm the binding afterwards. A request
   to run unattended later also requires a confirmed, bound `in_progress` task.
   Never create a goal during `planning` or infer activation from a hint.
3. If start fails, resolve the actual planning gate (a genuine reason in
   `task set-decompose`, missing manifest entries via `task add-context`, or a
   missing alternatives section in `design.md`). Never invent a reason, bypass
   a gate or create a goal on a failed or unbound start.
4. Recheck the binding and goal after activation. If the table permits
   creation, use `create_goal` with the filled objective below. Keep the host
   budget (`max_goal_rounds`) unless the user specifies one. Show the objective
   to the user. No separate confirmation or slash command is needed.
5. **Only if `create_goal` is refused** for lack of a direct top-level human
   turn, show the verified objective for the user to paste after `/goal `.
   A skill invocation or relay cannot supply human authority. Never send it
   yourself or create a replacement goal on a continuation.

## Check the binding

At entry, every round, on resume and immediately before each delivery action,
recheck `get_goal` and run `specrune task current --json` in the original project.

- Compare the real worktree root and its directory ID, branch, `contextKey`,
  full `taskRef` when bound and physical task directory under `.specrune/tasks/` against
  the confirmed task. Use stable directory IDs, for example the device, inode
  and birth time from Node `fs.statSync(path, { bigint: true })`. Never use the
  inode of `task.json` itself. Normal saves replace that file.
- Read `status` and the optional top-level `instance_id` together from
  `task.json`. When bound, compare status with the live query. Record an
  absent instance ID explicitly. A new, missing or changed instance ID relative
  to the saved value means a different task, even in the same directory
  after `task create --force`. A changed task directory ID breaks the match
  even with identical contents, except for a verified cross-device archive below.
- **First activation only.** If the user explicitly confirmed this plan in a
  direct human turn and there is no unfinished goal, require this session's
  valid `contextKey` and either a binding to the same `planning` task or
  `source: none` (exit 1, no `taskRef`). In both cases use the confirmed full
  task path to verify `planning` in `task.json` and the worktree and directory
  identities above. Only then run `specrune task start <full-ref>`.
  Repeat `specrune task current --json` and verify the same session is bound
  to that exact task instance with `in_progress` before `create_goal`.
  This exception never applies on continuation or resume.
- Otherwise stop task writes on a missing, `stale`, switched or uncertain binding,
  changed identity, conflicting scope, unrecognized status, `planning` after
  activation or `canceled` task. Report the mismatch. Never fix it by creating, starting
  or reopening a task. Allow only the approved handoffs and verified archives
  described below.
  `completed` (legacy `done`) permits only outstanding authorized wrap-up.

## Existing goal

| `get_goal` returns | Do |
|---|---|
| No goal or a completed goal | Create only for a fresh authorized request on a verified `in_progress` task. Otherwise stop. |
| Same task and scope, `active`, `armed` | Reuse it. |
| Same task, `active`, `disarmed` | Only on a direct human request to continue, recheck the binding and use `update_goal` action `resume`. |
| `paused` | Stop. Only the user can run `/goal resume`. The model cannot resume it even on a human turn. |
| `blocked` | Report the blocker and wait for user-controlled recovery. |
| Different or uncertain unfinished goal | Leave it untouched. Report the mismatch. The user can change an unfinished objective with `/goal edit <objective>`. Editing does not resume a paused goal. |

Creation, editing, pause and resume require a direct human turn on the top-level
agent. For `update_goal`, use the current `id` and `revision` from `get_goal`.
A goal round may report only its matching goal, revision and round. After a
successful `complete` or `blocked`, call no more tools. Report from existing
evidence. For a nonterminal change, verify the resulting state.

## Stopping, once the goal exists

Follow the host's configured threshold. At the default, `blocked` is
**Refused before goal round 3** with
`blocked requires at least 3 consecutive goal rounds; current round is N`.
Check `roundsStarted` with `get_goal`. Below 3 the answer unlocks nothing
under this default. Never probe the threshold or spend rounds just to reach it.

A red review, spec promotion or routine finish step calls for progress. A hard
deadlock means contradictory criteria or a missing permission or credential.
Record evidence in `review.md` and the session record where authorized. If
identity is uncertain, leave both tasks untouched and report in the conversation.

1. **`update_goal` `blocked`** requires a concrete `blocked_reason`. On an
   automatic round the same obstacle must prevent all useful work for the
   configured number of consecutive goal rounds. At the default this rules
   out the first two goal rounds.
2. **`ask_user_question`** works from goal round 1. Reserve it for a hard
   deadlock or a user-owned decision that truly blocks. The answer returns
   as the tool result. The round stays a goal round, and an answer does not advance `roundsStarted`.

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
3. **Ending the turn** leaves scheduling to DSH. An active, armed goal can
   continue on idle until `maxGoalRounds` (256 by default). An exhausted
   budget blocks continuation. Report it and leave any increase to the user.

A session resume or fork, `max-tokens`, an agent error or an aborted turn
without a claimed goal round can disarm the goal. Disposal also disarms it.
An abort during a claimed round normally pauses the goal. Check `/goal` or
`get_goal` instead of inferring activation from `phase: active`.

## Objective template

Fill the placeholders at creation. Keep it short. DSH sends this objective
on every continuation even if earlier skill text has left the context.

```
Drive <confirmed outcome> in this DSH conversation with the selected model.
Original worktree <real root, directory ID, branch>, contextKey <key>.
Scope <full taskRef, directory ID, task.json instance_id or absent for each
approved task, permitted parent/child handoffs>. User delivery limits <actions
allowed and excluded>. Finish at <authorized endpoint, normally archive>.

Every round, on resume and before delivery, recheck `get_goal` and
`specrune task current --json` in that worktree. Compare the binding, status,
physical directories and instance IDs with the above. Reload `specrune-goal`
for withdrawal or pause requests and before archiving or verifying a move.
Stop and report any mismatch, uncertainty, cancellation or lost authority.
Never rebind to fix it.
For an approved tree, verify each handoff, including a child archive clearing
the pointer. Use `specrune task next <parent> --json` for candidates only.
Bind only an approved ready child or returning parent with `specrune task start`
and recheck identity. Otherwise a cleared pointer requires proof of archive.
Respect user pauses. Continue only the matching active, armed goal.
While bound, run `specrune task validate <taskRef>` with the verified full reference.

Read the project's `specrune workflow describe --json` guides in order or
`.specrune/workflow.md` on older CLIs. A breadcrumb may be absent or stale.
Read the task's PRD, plan and review.md. Follow the actual dispatch or inline
rules. End the round after dispatch, never `sleep` to poll. Verify each criterion
with evidence. Never edit prd.md's acceptance criteria or defer one to pass.
Use fresh review and fixes until green. Never reject or defer a blocker/major.
Three red review rounds mean change approach and continue.

Check Git history, session records, archive and authorized remote results.
Skip completed actions. A completed task permits only remaining wrap-up.
Respect local-only limits. Never merge or push to base. When authorized, run
`specrune task finish` and `specrune session record` before
`specrune task archive <taskRef> --json`.
Mark the goal complete only after verifying full delivery. On a hard deadlock,
report the concrete reason under DSH's blocking rules. After complete or blocked,
stop calling tools.
```

### Approved task trees

A parent tracks its children. Include the identities of the parent and each
approved child in the original objective. A goal round cannot edit it.
A single-child request confers no authority over siblings or the parent.

Use `specrune task next <parent> --json` to find ready children. It neither
binds them nor grants permission. Verify the parent, relationship, dependencies
and destination identity. Only for an explicitly approved transition, bind
the ready child with `specrune task start <full-ref>` and verify the resulting
binding before acting. After its verified archive, continue to the next approved
child or return to the parent with the same checks. Finish the parent only
after its children are done. Stop on unknown children or an unexpected switch.

## Every round

1. Recheck the project gate and binding. A workflow breadcrumb can be current, missing or
   stale. It can describe **the repository the session started in**. Changing
   `working_directory` moves the tools but does not move the injection.
   Treat hints as context only, including when they name a different task.
2. Read the actual project's `.specrune/workflow.md` for routing and
   `specrune workflow describe --json` for the ordered `steps` and each
   `id`, `title` and `guide`. These describe the workflow, not progress.
   On an older CLI read the project file directly. `specrune context --mode phase`
   strips state blocks and may list no steps. Use `specrune context --mode phase --step <id>`
   only with an actual project step ID. Never assume default numbering.
3. Reconcile the PRD, plans, `review.md`, pending dispatches, `git status`,
   recent commits and delivery results. For online tasks use
   `specrune task doc <task> <prd|design|implement>` within the user's limits.
   Do only the next unfinished, authorized work. Follow the project's dispatch
   mode for each role, including inline and TDD steps. For research requiring
   a dispatch slip, run `specrune dispatch <slug>` first. Use this round's
   verified full `taskRef` from the binding in `specrune task validate <taskRef>`
   and supply any missing manifest entries.
4. **Never `sleep` to wait for a sub-agent.** After dispatching
   `specrune_implement` or `specrune_check`, end the round. Verify its result
   on continuation before advancing or dispatching again.

### Review rounds: five hard constraints

1. **Fresh every round.** Follow `specrune-review`. Dispatch a fresh
   `specrune_check` for each review or perform an independent pass from the
   ledger when configured inline. Put the round number in the dispatch prompt.
2. **Three red review rounds is a strategy checkpoint, not a handoff.** Still red
   in review round 3 → never hand the ledger to the user and do not open another
   round with the same approach: re-read prd.md, the specs and the ledger, load
   `specrune-retro`, change the approach (rollback a wrong shape of your
   own, add missing context to the manifests), record the checkpoint in the
   ledger, then continue with fresh rounds. Review rounds and goal rounds are
   separate counters; read `roundsStarted` from `get_goal` before blocking.
3. **A round that changed anything is not green.** Fixed code, specs, task
   artifacts or templates → this round's verdict stays red and the next fresh
   round verifies the fix. Writing `review.md` is the only permitted write.
4. **Candidate and Verdict are separate.** A single checker records
   `Candidate: green|red`. In fan-out, read-only reviewers return their
   `LensCandidate` and the main session records the combined candidate.
   Only the main session records the final `Verdict: green|red`.
5. **Green requires no new blocker/major and all findings closed.** A
   blocker/major requires a fix and fresh verification, including `Proof:`
   for behavior changes. Only minor/nit may be deferred with a reason.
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

## Delivery limits

Follow the project's actual finish steps within the approved scope. Verify
authorization separately for commits, session recording, archive, push, PR
and release. User restrictions take precedence. For local-only work, skip all
remote actions. With no remote or PR flow, skip push and PR. If commits are
forbidden, avoid commands that would auto-commit as well. Never merge or push
to base. If a newly imposed limit prevents reaching the original objective,
report what remains instead of declaring success or widening scope.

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

## Before archiving

Check prior results first, especially after an interruption. Inspect the task
branch, changes and commits, session record, archive and, only if authorized,
remote branch and PR state. For each action verify its effect on this task.
Skip completed actions. If a result is uncertain, verify it before any retry.
A partial result, such as a written record with a pending commit, needs only
the missing work. Apply the following checks within the approved endpoint.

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
2. Verify every criterion with evidence and the final `Verdict: green` in
   `review.md`. A `Candidate:` alone is insufficient. Run `specrune specs --check`
   after spec updates and before committing.
3. `specrune task finish` once when due under the project workflow. Completion
   retains the binding. Confirm the work commit on the task branch before
   recording. Leave unrelated changes untouched.
4. `specrune session record` while still bound. Check this session's existing
   record first. Repeating the command can overwrite it.
5. `specrune task archive <taskRef> --json` only for the verified bound task.
   Record before archiving, never the reverse. Note the source device and
   task contents before the move.
6. **Did this session run the authorized archive command and receive its
   successful JSON result?** If not, stop writes and report. Never accept
   an external archive or use a matching directory in place of that result.

   A cleared binding is then expected. `specrune task current --json` must
   exit 1 with the same `contextKey`, `source: none` and no `taskRef`.
   Verify the source is gone and the returned `archivedRef` resolves to
   `.specrune/tasks/archive/<YYYY-MM>/<original-name>` matching `month` and `dirName`.

   Before deciding, show both device IDs, inodes and birth times side by
   side. Compare the device IDs first to choose the rule below.

   On every device, derive the expected `task.json` in memory from the
   pre-archive snapshot. Never edit the original or archived files.

   - `status` must change from `done` to `completed` or stay `completed`.
   - For both states, if `completedAt` was missing, `null` or blank,
     require the local date when the archive command ran (`YYYY-MM-DD`).
     Otherwise require its original value.

   Deep-compare the parsed `task.json` with the expected values, ignoring
   only JSON formatting and key order. Show expected vs actual `completedAt`
   and list every differing field path, including nested fields. Require
   an empty diff. All other fields (including `instance_id` or its absence),
   all other files and history must match exactly.

   - **Same device.** Require the original directory ID. Stop if the inode
     or birth time changed, even with identical contents.
   - **Device IDs differ.** Accept the copy's new task directory ID only if
     all other checks pass, including the expected contents and history.

   Stop writes and report unexpected unbinding, mismatches or missing
   evidence. Never replay archive or record, or start another
   task outside an approved handoff. Confirm outstanding authorized branch
   delivery, including wrap-up commits.
7. Mark the goal complete only after verifying the full objective, including
   archive when in scope. Recheck `get_goal` before `update_goal`. Stop
   calling tools on success.

## Never call

These change the installation, the plan, or the task's identity rather than the
work, and unattended nobody would notice the damage:

`init`, `update`, `upgrade`, `uninstall`, `ablate`, `restore`, `doctor`,
`import`, `platforms`, `inject`, `hook-serve`, `skills install`,
`skills remove`, `skills migrate`, `workflow --template`, `workflow sync`,
`context compile`, `task create`, `task add-subtask`, `task remove-subtask`, `task rename`,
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
