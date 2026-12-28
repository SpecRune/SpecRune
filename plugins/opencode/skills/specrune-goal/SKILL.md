---
name: specrune-goal
description: Guides the user through starting, checking, resuming or cancelling a guarded SpecRune Goal for a bound OpenCode task. Use for requests like 无人值守推进当前任务 or run this task to archive.
---

# SpecRune Goal for OpenCode

The local foreground driver is controlled by the user. A skill invocation, a prompt, a previous receipt or a plugin event cannot approve a run. Never launch the driver, supply approval, call the guard, change permissions or start a background loop yourself.

Read the project workflow and check `specrune task current --json` in the intended main session. For a new run require the user's approved, active leaf task, matching worktree, full task reference and exact OpenCode context key. Never create, switch or rebind a task to clear a check.

Show the user how to run `specrune-opencode-goal --help` and `preview` from a trusted project root in their terminal. Use the actual `--context-key` and `--task` values. Review each selected file, model access, verification command, and separate permissions for local commit, finish and archive. The user chooses whether to run and confirms in their terminal.

Explain that each proposal and independent review uses a fresh OpenCode session with tools disabled. The foreground driver applies only the approved steps. Do not run the ordinary workflow concurrently. Use `status` with the original identity to look up the run. Use the original `--run` for `cancel` and explicit `--task` recovery. Uncertain operations require checking the existing result. Never replay them or remove guard state. If unavailable, keep the normal manual workflow.

## Minimize handoffs

Give the user one copyable command using the verified key, approved relative files and a trusted project verification command. Use `--current --context-key KEY` to resolve the bound task. Check parent dependencies with `specrune task next --json` when relevant. For TDD include the allowed `--test-file` and expected `--assertion`. Show the default review endpoint and include only the requested extra permissions. Neither `preview` nor `status` reserves the worktree.

Use `specrune-opencode-goal status --current --context-key KEY` for progress. After archive use the original explicit task and key. Explain the last completed step, review verdict and any pending operation. An invalid unapplied proposal can be resumed after user confirmation. Increase `--rounds` only when the user extends a reached limit. A missing result needs inspection. Keep existing native automation in control when it is already working on this task.

- Read each acceptance item and its continuation lines. Prepare a short list of required files by AC number. Keep optional files separate. Compare it with the preview's `deliverables` and require a real citation for each required file. Simple tasks need no extra configuration.
- When a requirement names several outputs or the preview misses one, offer to draft a `deliverables` entry such as `{"AC1":["result.txt","guide.md"]}` for the user's trusted `--verify @verify.json` profile. Keep the approved `command`, optional `assertion` and exact standard output `checks`. Never add a write permission, drop a required path or silently change a profile. Clarify conflicting requirements before starting.
- If preview or status reports a `compatibilityIssue` or a missing CLI capability, explain which capability is needed. Suggest a matching CLI or the manual workflow. Never remove a file or relax the checks to get past the warning.
- With the original binding, use `resume --current` and the verified key. Supply the missing inputs from `requiredFlags` or reuse the full original parameters. After archive clears the binding, use `resume --task REF --context-key KEY --run ID` with the original values and required inputs to confirm the existing result.
- For `add-assertion`, identify a real failure line before suggesting a marker. For `retry-checks`, check missing lines and environmental changes. Two consecutive successful checks are required before review.
- Resuming a new closing step requires confirmation and fresh verification. For `recheck`, investigate the failure first. For `inspect`, preserve the worktree and check the evidence manually. Silent failures cannot supply a marker. Missing evidence from an older review blocks new closing actions. Never extend the original permissions or repeat an uncertain write.
- An older checkpoint without a file list may show `inspect` even for a text-only checklist. Check the original scope and review first. If the evidence is sufficient, use the full original arguments and run ID to resume.
