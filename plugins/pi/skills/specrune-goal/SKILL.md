---
name: specrune-goal
description: Explains how a user can preview, start, inspect, cancel, or resume a guarded SpecRune task from a terminal with Pi. Use for unattended work, 自动续轮, and interrupted runs.
---

# SpecRune Goal for Pi

Explain the requested operation. Invoking this skill, a project instruction, an old receipt, or a model message never grants permission. **Never run the controller, grant permissions, or approve a proposal yourself.** Only the user operates the local terminal entry point. Ordinary Pi chat and replayed events do not schedule more turns.

For a new run, read the project workflow and use `specrune task current --json` in the trusted main Pi session to identify its exact `pi_` context key, full task reference and active leaf. If disabled, unbound, stale, ambiguous, or unsupported, explain the missing prerequisite. Never start or rebind a task to bypass a check.

Direct the user to `specrune-pi-goal --help` in the same worktree. For a package unpacked locally, the equivalent entry is `node /path/to/package/bin/specrune-pi-goal.mjs`.

- Use `preview` with the exact `--context-key`, `--task`, permitted `--file` paths and trusted `--verify` command. The user must review which files and task data go to Pi's configured model, what verification runs, and which actions are authorized before using `run`. Local commits, completion and archive are separate choices. Never promise a push or deployment.
- The foreground controller invokes a fresh Pi session for each proposal or review. Keep the terminal process running. Do not run a second controller or edit the task in parallel.
- For interruptions, use `status` with the original identity. The `--run` ID is optional for lookup. A pending operation may already have taken effect. Do not repeat it, erase state or substitute another task. Use `resume` only after checking the saved run and evidence. Use `cancel` to revoke that run. Cancellation does not undo completed work.

If the runner, Pi, model, or guard capability is unavailable, report the limitation and keep the manual workflow available. Do not simulate continuation with a timer or background shell.

## Minimize handoffs

Give the user one copyable command using the verified key, approved relative files and a trusted project verification command. Use `--current --context-key KEY` to resolve the bound task. Check parent dependencies with `specrune task next --json` when relevant. For TDD include the allowed `--test-file` and expected `--assertion`. Show the default review endpoint and include only the requested extra permissions. Neither `preview` nor `status` reserves the worktree.

Use `specrune-pi-goal status --current --context-key KEY` for progress. After archive use the original explicit task and key. Explain the last completed step, review verdict and any pending operation. An invalid unapplied proposal can be resumed after user confirmation. Increase `--rounds` only when the user extends a reached limit. A missing result needs inspection. Keep existing native automation in control when it is already working on this task.

- Read each acceptance item and its continuation lines. Prepare a short list of required files by AC number. Keep optional files separate. Compare it with the preview's `deliverables` and require a real citation for each required file. Simple tasks need no extra configuration.
- When a requirement names several outputs or the preview misses one, offer to draft a `deliverables` entry such as `{"AC1":["result.txt","guide.md"]}` for the user's trusted `--verify @verify.json` profile. Keep the approved `command`, optional `assertion` and exact standard output `checks`. Never add a write permission, drop a required path or silently change a profile. Clarify conflicting requirements before starting.
- If preview or status reports a `compatibilityIssue` or a missing CLI capability, explain which capability is needed. Suggest a matching CLI or the manual workflow. Never remove a file or relax the checks to get past the warning.
- With the original binding, use `resume --current` and the verified key. Supply the missing inputs from `requiredFlags` or reuse the full original parameters. After archive clears the binding, use `resume --task REF --context-key KEY --run ID` with the original values and required inputs to confirm the existing result.
- For `add-assertion`, identify a real failure line before suggesting a marker. For `retry-checks`, check missing lines and environmental changes. Two consecutive successful checks are required before review.
- Resuming a new closing step requires confirmation and fresh verification. For `recheck`, investigate the failure first. For `inspect`, preserve the worktree and check the evidence manually. Silent failures cannot supply a marker. Missing evidence from an older review blocks new closing actions. Never extend the original permissions or repeat an uncertain write.
- An older checkpoint without a file list may show `inspect` even for a text-only checklist. Check the original scope and review first. If the evidence is sufficient, use the full original arguments and run ID to resume.
