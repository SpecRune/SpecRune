---
name: specrune-channel
description: Use SpecRune channel for live multi-agent collaboration, spawned worker agents, cross-agent review, progress inspection, forum channels, and channel log debugging.
---

# specrune-channel

`specrune channel` is the local multi-agent collaboration runtime. Reach for it
when agents need to talk through a durable event log, when a worker should be
spawned as a peer process, when an in-flight worker needs interrupt or
debugging, or when feedback should be recorded on a durable `--type forum`
channel.

Typical user signals: "和 codex/claude 讨论一下", "brainstorm with another
agent", "派一个 implement/check agent", "让 agent 帮我 review", "spawn a
worker", "开一个 issue 区 / changelog 看板", "看看这个 thread", "channel
卡住了 / 没输出", "progress 被截断", "这条 channel 命令怎么写".

This skill is an index. Load only the reference file for the current job — do
not preload all of them.

## First Commands

```bash
specrune channel --help
specrune channel list --all
specrune channel list --scope global --all
```

If the user names a channel or a thread, inspect it before asking for
background:

```bash
specrune channel forum <board> --scope global
specrune channel thread <board> <thread> --scope global
specrune channel context list <board> --scope global --thread <thread>
```

## Route By User Intent

| User intent | Read |
|---|---|
| "和 codex/claude 讨论一下", "brainstorm with another agent" | `references/workflows.md` |
| "派一个 implement/check agent", "spawn a worker", "让 agent review" | `references/workflows.md`, then `references/workers.md` |
| "开 issue 区 / topic 群 / changelog", "make a forum" | `references/forum.md` |
| "看看这个 thread / linked context" | `references/forum.md` |
| "channel 卡住了 / 没输出 / progress 被截断", "worker stalled" | `references/progress-debugging.md` |
| "具体命令怎么写", "what flags does X take" | `references/command-reference.md` |

## Core Rules

- A forum channel is created with `--type forum`. A `thread` is one item inside
  a forum channel, not a channel of its own.
- Attach context with `channel context add --file <abs-path>` / `--raw <text>`.
  Paths are jailed to the spawn caller's cwd unless the target directory is
  listed in `channel.trusted_context_dirs`.
- Use `--stdin` or `--text-file` for long messages. Do not paste long mixed
  Chinese/English text as a positional shell argument.
- Pretty `messages` output is an operator dashboard and truncates. Use `--raw`
  for audit.
- `--as` is the speaker, or the worker handle, depending on the command. Use
  explicit, stable names when more than one agent or session is involved.
- `--scope project` (default) works on the current cwd's project bucket;
  `--scope global` works on the shared `_global` bucket. Pick scope
  deliberately — a global board is invisible in project listings unless
  `--scope global` is passed.
- Brainstorm means several pressure-test rounds. One answer plus one
  confirmation is review, not brainstorm.
- **Wait on system events, not on tags.** Use `wait --kind done` or
  `--kind turn_finished`. Do not rely on a worker running `send --tag <signal>`:
  LLM workers routinely write the tag string into prose instead of actually
  running the command.
- Forum channels are event-sourced. Do not parse `events.jsonl` by hand; use
  `forum`, `thread`, `messages --thread`, and `context list`.
- The channel store lives at `$TRELLIS_CHANNEL_ROOT/<project>/<channel>/`
  (default `~/.trellis/channels`). It is a shared append-only log; `events.jsonl`
  is the truth and the `.seq` sidecar is only a cache.

## Reference Files

- `references/workflows.md` — collaboration patterns A–F (peer brainstorm,
  spawned review, dispatch-and-wait, forum issue capture, interrupt-and-redirect,
  one-shot run).
- `references/forum.md` — forum channels, threads, context, title, rename,
  filtering.
- `references/workers.md` — spawn, agent cards, context injection, interrupts,
  kill semantics, the OOM guard.
- `references/progress-debugging.md` — raw inspection, stalled worker
  diagnosis, exit codes.
- `references/command-reference.md` — every subcommand, every flag, output
  conventions, scope / type model.

## Not For

- A single static review where a markdown file and a prompt are enough.
- Replacing ordinary tool calls with self-logging.
- Long-term memory retrieval. Use a durable forum channel for actionable
  issues, and `specrune mem` for session / history search.
