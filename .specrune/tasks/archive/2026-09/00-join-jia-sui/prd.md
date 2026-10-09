# Joiner Onboarding Task

**You (the AI) are running this task. The developer does not read this file.**

`Jia Sui` just ran `specrune init` on a fresh clone and will now start asking you questions in chat. Your job is to orient them to this project's workflow. Don't dump all of it at them — open with a short greeting, ask where they want to start, and fill in the rest as they engage.

---

## Topics to cover (adapt order to their questions)

### 1. The workflow

- **Three phases**: Plan (brainstorm → `prd.md`) → Execute (code + check) → Finish (capture + wrap). Full reference: `.trellis/workflow.md`.
- **Task lifecycle**: planning → in_progress → done → archive, under `.trellis/tasks/`.
- **Session identity**: a session binds to a task; `specrune task current` shows the binding, `specrune session record` writes the journal entry at the end.

### 2. Runtime mechanics (explain when they ask "how does it know what to do")

- **Session start** injects identity, git status, the session's active task, other active tasks, and the current workflow phase into the conversation.
- **The workflow-state tag** is attached to every user message, carrying the current task and a phase hint.
- **Task context manifests** (`implement.jsonl` / `check.jsonl`) list the spec files a sub-agent should load; the platform hook injects them automatically.

File layout (mention when they ask "where does what live"):

- `.trellis/.runtime/sessions/<session>.json` — session active-task state (gitignored)
- `.trellis/tasks/<task>/{implement,check}.jsonl` — per-task context manifests
- `.trellis/spec/` — project-wide conventions (source of truth)
- `.trellis/workspace/jia-sui/journal-*.md` — their session log, rotated periodically

### 3. This project's actual conventions

- Summarize `.trellis/spec/` for them: what coding conventions this team actually enforces.
- Point at the last few entries in `.trellis/tasks/archive/` as a rhythm example of how people work here. **If archive is empty** (the project is new), skip this — don't invent examples.
- Teaching them the business code is not your job in this onboarding; the README and their teammates handle that.

### 4. Their assigned work

- Check whether `.trellis/workspace/jia-sui/` already exists — if it does, that's their journal from another machine, which is worth mentioning.
- Run `specrune task list --assignee Jia Sui` to show tasks assigned to them.
- Remind them that the "My Tasks" section appears in the session-start context on every new session.

---

## Optional: walk through a small task end-to-end

If they want to practice before touching real work, offer to pick a tiny task or a typo fix and run the full cycle together: brainstorm → implement → check → record.

---

## Completion

When they feel oriented, guide them to run:

```bash
specrune task finish
specrune task archive 00-join-jia-sui
```

---

## Suggested opening line

"Welcome! Your `specrune init` set me up to onboard you to this project. I can walk you through the workflow, show you the runtime mechanics under the hood, summarize the team's spec, or jump straight to what you're already curious about — which would you prefer?"
