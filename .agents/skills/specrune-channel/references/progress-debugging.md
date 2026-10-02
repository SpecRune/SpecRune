# Progress and Debugging

## Pretty output truncates

`channel messages` renders an operator dashboard. Long values are collapsed,
`progress` detail is summarized, and text is cut to fit a column. Never debug
from it.

```bash
specrune channel messages review --raw
```

`--raw` prints one compact JSON object per line — exactly the bytes in
`events.jsonl`.

## Filter instead of reading everything

```bash
specrune channel messages review --kind done --raw
specrune channel messages review --kind turn_finished --raw
specrune channel messages review --kind supervisor_warning --raw
specrune channel messages review --since 42 --raw
specrune channel messages review --last 20
```

`progress`, `waiting`, `awake`, `undeliverable`, `turn_started`,
`turn_finished`, `interrupted` and `supervisor_warning` are **not** in the
default meaningful set, so a plain `wait` will not wake on them. Pass
`--kind <k>` explicitly, or `wait --include-progress`.

## "The worker produced nothing"

Check in this order:

1. Did it spawn at all?
   ```bash
   specrune channel messages review --kind spawned --raw
   ```
   No `spawned` event means the provider binary was missing or the process
   died before the event landed. Read `<channel>/<worker>.log`.
2. Is it still alive?
   ```bash
   specrune channel list          # WORKERS column shows alive/total
   ```
3. Did the message actually reach it?
   ```bash
   specrune channel messages review --kind message --raw
   specrune channel messages review --kind turn_started --raw
   ```
   A `message` with no following `turn_started` means the worker never became
   ready (for codex: `thread/start` never returned a thread id).
4. Read the supervisor log: `<channel>/<worker>.log`.

## "The wait timed out"

`wait` exits **124** on timeout. That is the designed signal, not a crash.

- Waiting on the wrong event: use `--kind done`, not a user tag.
- Waiting on the wrong sender: `--from <worker>`; remember `wait` defaults
  `to` to your own `--as`, so broadcasts are visible but messages addressed to
  someone else are not.
- The worker is still mid-turn: look at
  `--kind turn_started` vs `--kind turn_finished`.

## "Progress was truncated"

Pretty output truncates by design; long tool input summaries are cut at 120
chars and codex commentary at 4000. Use `--raw` to see the whole payload. The
event log itself is never truncated — only the rendering is.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | runtime error, message on stderr |
| 2 | usage error (missing flag, unknown subcommand) |
| 124 | `channel wait` timed out |

## The store on disk

```
$TRELLIS_CHANNEL_ROOT/<project>/<channel>/events.jsonl   # truth
$TRELLIS_CHANNEL_ROOT/<project>/<channel>/.seq           # cache only
$TRELLIS_CHANNEL_ROOT/<project>/<channel>/<name>.lock    # advisory lock
$TRELLIS_CHANNEL_ROOT/<project>/<channel>/<worker>.*     # pid / log / config / cursor
```

- `events.jsonl` is append-only and is the truth. The `.seq` sidecar is a pure
  cache: if it is missing, corrupt, or behind, it is repaired from the log; if
  it is **ahead**, it is rewound to the real tail. A gap is never left.
- A torn tail (last line without a newline) is truncated before the next
  append.
- Concurrency is serialized by an `O_EXCL` file lock on the filesystem, so
  several processes can append safely. Kill a process mid-append and the lock
  is stolen after the staleness window.

## Bulk cleanup

```bash
specrune channel prune --ephemeral                 # dry run
specrune channel prune --ephemeral --yes
specrune channel prune --empty --older-than 7d --yes
specrune channel prune --all --keep keep-me --yes
```

Prune never removes a channel with a live worker.
