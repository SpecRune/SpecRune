# Task Board (Console & Task List)

How to view task state: the read-only web console (kanban) and the
`specrune task list` CLI view. Everything here is read-only — mutations
always go through `specrune task ...` commands.

## Console (web kanban)

```bash
specrune console          # print the URL
specrune console --open   # print and open in the default browser
```

- Fixed address `http://127.0.0.1:7717` — it is meant to be bookmarked.
- Read-only by design. It renders task cards (status, priority, assignee,
  subtask progress), session identity, and snapshots.
- The board reads `.trellis/` directly and refreshes on a 5 s SSE tick —
  there is no resident process to push instant change events, so updates
  appear within one tick of a change on disk.
- `--addr <host:port>` binds the console to a different address.

When the user asks "what's the current state of all tasks", prefer pointing
them at the console — parent/subtask progress (e.g. "parent 3/5 done") is
visible at a glance there, while CLI output is flat text.

## Task list (CLI)

```bash
specrune task list                 # all tasks in this repo
specrune task list --mine          # assigned to the local developer only
specrune task list --status planning
specrune task list --all --json    # machine-readable
specrune task list-archive         # archived tasks under tasks/archive/
specrune task show <task>          # one task's metadata + artifacts
specrune task current              # this session's active-task binding
```

Notes:

- `--mine` compares against the developer identity in `.trellis/.developer`
  (overridable via `TRELLIS_DEVELOPER`).
- `list` includes tasks in every non-archived state; archived ones only show
  up in `list-archive`.
- The session-start injection and the per-turn breadcrumb already surface the
  active task and "my tasks" — don't re-derive them by reading `task.json`
  files by hand.

## Where the board data comes from

The console and `task list` both read task metadata from
`.trellis/tasks/<task>/task.json` (status, priority, assignee, branch) plus
directory state. There is no separate board database: if a task folder
exists, it is on the board; once archived it moves under `tasks/archive/`.
