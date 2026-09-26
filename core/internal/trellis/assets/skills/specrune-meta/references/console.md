# Task Board (Console & Task List)

How to view task state: the read-only web console (kanban) and the
`specrune task list` CLI view. Everything here is read-only — mutations
always go through `specrune task ...` / `specrune subagent ...` commands.

## Console (web kanban)

```bash
specrune console          # print the URL
specrune console --open   # print and open in the default browser
```

- Fixed address `http://127.0.0.1:7717` — it is meant to be bookmarked;
  the port does not change between daemon restarts.
- Read-only by design. It renders task cards (status, priority, assignee,
  subtask progress), session identity, snapshots, and the sub-agent event
  stream.
- Real-time updates come from daemon event broadcasts, with a 5 s fallback
  tick. If the daemon is not running, `specrune console` still serves the
  board by reading `.trellis/` directly — but you must refresh manually and
  nothing updates live.
- `--addr <host:port>` starts a standalone console instance bound to that
  address instead of reusing the daemon's; `--no-daemon` skips the daemon
  autostart attempt entirely.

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
