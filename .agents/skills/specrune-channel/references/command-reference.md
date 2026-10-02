# Command Reference

Every flag listed here is accepted by `specrune channel`. Run
`specrune channel help` for the same list in Chinese.

## Scope and type model

| Concept | Values | Default |
|---|---|---|
| `--scope` | `project`, `global` | `project` (create); otherwise resolved |
| `--type` | `chat`, `forum` | `chat` |

Project key is derived from the cwd. `--cwd <path>` resolves the bucket from
another directory. `TRELLIS_CHANNEL_ROOT` overrides the store location
(default `~/.trellis/channels`).

Buckets are separate namespaces. A channel created in one is invisible from the
other unless you pass the matching `--scope`.

## create

```
create <name> [--type chat|forum] [--task T] [--project P] [--description D]
       [--labels a,b] [--context-file P] [--context-raw T] [--ephemeral] [--force]
       [--scope S] [--by A] [--cwd P]
```

`--force` deletes an existing channel with the same name first. Default scope
is `project` — a create must land somewhere, and the project bucket is the
least surprising.

## send

```
send <name> [text] --as <agent> [--to a,b,...] [--stdin] [--text-file P]
     [--message T] [--delivery-mode M] [--idempotency-key K] [--scope S] [--cwd P]
```

Prints the appended event as JSON. Required: `--as`. Delivery modes:
`appendOnly`, `requireKnownWorker`, `requireRunningWorker`.

Text resolution order: positional → `--text` / `--message` → `--text-file` /
`--message-file` → `--stdin`. An empty value falls through to the next source.

## wait

```
wait <name> --as <agent> [--from a,b] [--all] [--kind K] [--to A]
     [--thread K] [--action A] [--timeout 30s] [--include-progress] [--scope S]
```

- Default `to` is your own `--as`: broadcasts are visible, messages addressed
  to others are not.
- `--all` requires `--from`.
- Starts from the current end of the log by default.
- Exit code **124** on timeout.

## messages

```
messages <name> [--from a,b] [--to A] [--kind K] [--since N] [--last N]
         [--thread K] [--action A] [--raw] [--follow] [--no-progress] [--scope S]
```

On a forum channel with no filters, prints the thread board.

## list

```
list [--all] [--all-projects] [--scope S] [--project P] [--json]
```

Ephemeral channels are hidden unless `--all`.

## rm / prune

```
rm <name> [--force] [--scope S]
prune [--all|--empty|--ephemeral] [--keep a,b] [--older-than 7d] [--yes] [--dry-run]
```

`rm` refuses when a live worker is attached unless `--force`. `prune` is a dry
run unless `--yes`.

## spawn

```
spawn <name> [--agent A] [--provider claude|codex] [--as W] [--model M]
      [--resume ID] [--sandbox M] [--cwd P] [--file P] [--jsonl P]
      [--by A] [--inbox-policy P] [--timeout D] [--warn-before D]
      [--idle-timeout D] [--max-live-workers N] [--scope S]
```

Prints `{"pid":…,"log":…,"worker":…}`. `--sandbox` is codex-only
(`read-only` / `workspace-write` / `danger-full-access`).

## kill / interrupt

```
kill <name> --as <worker> [--force] [--scope S]
interrupt <name> [text] --as <agent> --to <worker> [--stdin] [--text-file P]
```

## run

```
run [name] [--agent A] [--provider P] [--as W] [--model M] [--cwd P]
    [--file P] [--jsonl P] [--message T] [--stdin] [--message-file P] [--timeout D]
```

Name defaults to `run-<hex8>`.

## forum / thread

```
forum <name> [--status S] [--raw] [--scope S]
thread <name> <thread> [--raw] [--scope S]
thread rename <name> <old> <new> --as <agent> [--scope S]
```

## post

```
post <name> <action> --as <agent> [--thread K] [--title T] [--text T]
     [--stdin] [--text-file P] [--description D] [--status S]
     [--labels csv] [--assignees csv] [--summary T]
     [--context-file P] [--context-raw T] [--scope S]
```

`action`: `opened`, `updated`, `labeled`, `assigned`, `summarized`, `closed`,
`reopened`.

## context / title

```
context list <name> [--thread K] [--raw] [--scope S]
context add|delete <name> --as <agent> [--thread K]
        [--file <abs-path>] [--raw <text>] [--scope S]
title set <name> --title <text> --as <agent> [--scope S]
title clear <name> --as <agent> [--scope S]
```

## Output conventions

- Mutation commands print the appended event as compact JSON, one line.
- `--json` switches human tables to JSON where the subcommand supports it.
- Errors go to stderr; the process exits 1 (runtime) or 2 (usage).
- `wait` timeout is 124.

## tag vs kind

`--tag` is a free-form user label with no reserved behavior. `--kind` selects
a real event kind emitted by the runtime. Never wait on a tag: an LLM worker
will often write the tag string into prose instead of running the command.
Wait on `done`, `turn_finished`, `error`, or `killed`.
