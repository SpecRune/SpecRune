# Workers

A worker is an external coding agent (`claude` or `codex`) owned by a detached
supervisor process. The supervisor bridges worker stdout / stdin to the channel
event log.

```bash
specrune channel spawn review --agent check --as checker
```

`spawn` prints `{"pid":…,"log":…,"worker":…}`. The worker stays idle after
spawn — the first thing it sees is the first `send --to <worker>`.

## Agent cards

`--agent <name>` loads `.trellis/agents/<name>.md`:

| frontmatter key | Effect |
|---|---|
| `provider` | default `--provider` |
| `model` | default `--model` |
| `labels` | metadata recorded on the `spawned` event |
| body | becomes the worker's system prompt |

Shipped cards: `architect`, `check`, `implement`, `plan`, `research`.

```bash
specrune channel spawn review --agent implement --as impl
specrune channel spawn review --provider codex --as w1        # no card
specrune channel spawn review --agent check --as c --model o3  # override
```

## Context injection

```bash
specrune channel spawn review --agent check --as checker \
  --file "src/**/*.ts" \
  --jsonl .trellis/tasks/09-24-x/check.jsonl
```

- `--file` accepts globs (`*`, `?`, `**`). Repeatable.
- `--jsonl` reads a manifest of `{"file":…,"reason":…}` per line.
- Paths are jailed to the caller's cwd. Anything outside is skipped with a
  stderr warning; add the real directory to `channel.trusted_context_dirs` in
  `.trellis/config.yaml` to allow it.
- Per-file cap 1 MB; total above 500 KB warns.

Large system prompts are written to `<worker>.system-prompt.md` and handed to
the provider as a file path, because Windows caps a command line at 32,767
characters.

## Lifetime

| Flag | Effect |
|---|---|
| `--timeout 30m` | kill the worker after this long |
| `--warn-before 5m` | emit `supervisor_warning` before the timeout; `0ms` disables |
| `--idle-timeout 5m` | self-terminate when idle this long; `0` disables |
| `--max-live-workers 6` | refuse to spawn when the bucket is full |

Defaults come from, in order: the flag, `TRELLIS_CHANNEL_WORKER_IDLE_TIMEOUT` /
`TRELLIS_CHANNEL_MAX_LIVE_WORKERS`, `.trellis/config.yaml`
`channel.worker_guard.*`, then the built-ins (5 min idle, 6 workers).

The idle timer pauses mid-turn and resets when a turn finishes, so a worker is
never killed in the middle of answering.

## Interrupt

```bash
specrune channel interrupt review --as main --to checker --text-file redirect.md
```

Writes a durable `interrupt_requested` event. The supervisor's inbox watcher
sees it, aborts the current turn, and writes `interrupted` plus
`turn_finished{outcome:"aborted"}`. If the worker is unknown or already
terminal, only the request event is written.

## Kill

```bash
specrune channel kill review --as checker          # SIGTERM, graceful
specrune channel kill review --as checker --force  # SIGKILL
```

- Graceful: supervisor closes worker stdin, waits 3 s, SIGTERM, 3 s, SIGKILL,
  then writes `killed`.
- `--force` skips the ladder and writes `killed` from the CLI side, because a
  SIGKILL'd supervisor never runs its own shutdown handler.
- On Windows there are no POSIX signals, so a graceful kill still terminates
  the process without running its shutdown path; the CLI writes the `killed`
  event itself in that case.

## Inspecting

```bash
specrune channel messages review --raw      # full event log
cat <channel>/<worker>.log                  # supervisor log
```

The worker log is kept after a kill on purpose — it is the only record of what
the provider actually printed.

## Budget exhaustion

`Live worker budget exhausted for project '<key>'` means the bucket is full and
no idle worker was old enough to clean. Either `channel kill` one, or raise
`--max-live-workers`, or set `channel.worker_guard.max_live_workers` in
`.trellis/config.yaml`.
