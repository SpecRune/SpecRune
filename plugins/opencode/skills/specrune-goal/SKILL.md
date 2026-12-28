---
name: specrune-goal
description: Guides the user through starting, checking, resuming or cancelling a guarded SpecRune Goal for a bound OpenCode task. Use for requests like 无人值守推进当前任务 or run this task to archive.
---

# SpecRune Goal for OpenCode

The local foreground driver is controlled by the user. A skill invocation, a prompt, a previous receipt or a plugin event cannot approve a run. Never launch the driver, supply approval, call the guard, change permissions or start a background loop yourself.

Read the project workflow and check `specrune task current --json` in the intended main session. For a new run require the user's approved, active leaf task, matching worktree, full task reference and exact OpenCode context key. Never create, switch or rebind a task to clear a check.

Show the user how to run `specrune-opencode-goal --help` and `preview` from a trusted project root in their terminal. Use the actual `--context-key` and `--task` values. Review each selected file, model access, verification command, and separate permissions for local commit, finish and archive. The user chooses whether to run and confirms in their terminal.

Explain that each proposal and independent review uses a fresh OpenCode session with tools disabled. The foreground driver applies only the approved steps. Do not run the ordinary workflow concurrently. For status, cancellation or explicit resume, refer the user to `status`, `cancel` or `resume` with the original identity and `--run`. Uncertain operations require checking the existing result. Never replay them or remove guard state. If unavailable, keep the normal manual workflow.
