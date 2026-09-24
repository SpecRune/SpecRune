# Forum Channels

A forum channel holds many threads. Each thread is one item — an issue, a
change note, a question — addressed by a stable `thread` key.

```bash
specrune channel create issues --type forum --scope global
```

`--type` accepts `chat` (default) and `forum`. Only a forum channel accepts
`post` / `forum` / `thread`; using them on a chat channel is an error, not a
silent no-op.

## Post actions

| action | Meaning |
|---|---|
| `opened` | create a thread |
| `updated` | append to a thread |
| `labeled` | replace the thread's labels |
| `assigned` | replace the thread's assignees |
| `summarized` | set the thread summary |
| `closed` | mark resolved |
| `reopened` | reopen a closed thread |

```bash
specrune channel post issues opened --as me --title "登录偶发 500" \
  --text "复现：连续点两次登录" --labels bug,auth
specrune channel post issues labeled --as me --thread <key> --labels bug,auth,p1
specrune channel post issues closed --as me --thread <key> --summary "已在 #42 修掉"
```

`--thread` is required for every action except `opened`, which allocates a key
(`thread-<base36>`) and prints it.

## Reading

```bash
specrune channel forum issues --scope global          # board
specrune channel thread issues <key> --scope global   # one timeline
specrune channel forum issues --status open --raw     # raw projected JSON
```

`channel messages <board>` on a forum channel shows the thread board by
default plus a hint on how to drill down. Add `--thread <key>` for one
timeline, or `--raw` for the raw event log.

When you need the raw events instead of a projection:

```bash
specrune channel messages issues --thread <key> --raw
specrune channel messages issues --action opened --raw
```

## Context on a thread

```bash
specrune channel context add issues --as me --thread <key> --file /abs/path/to/file
specrune channel context add issues --as me --thread <key> --raw "约定：错误一律返回 ProblemDetail"
specrune channel context list issues --thread <key>
specrune channel context delete issues --as me --thread <key> --raw "约定：..."
```

- Entries are projected: adding the same entry twice does not duplicate it.
- Omit `--thread` to mutate the channel-level context instead.
- `--file` takes an absolute path, jailed to the caller's cwd (or a trusted
  root).

## Title

```bash
specrune channel title set issues --as me --title "对外 issue 看板"
specrune channel title clear issues --as me
```

The title is a projected field, not an event you read back: a `channel` event
with `title: null` clears it, and a `channel` event with **no** `title` field
leaves whatever is there alone.

## Renaming a thread

```bash
specrune channel thread rename issues <old-key> <new-key> --as me
```

Renaming is recorded as an event and the alias is flattened on read, so old
references keep resolving. Two things are rejected: renaming a thread onto
itself, and renaming onto a key that already exists (that would merge two
timelines).

## Changelog boards

A changelog is the same shape: one forum channel, one thread per release,
`closed` when shipped, and `--labels` for the kind of change.

```bash
specrune channel post changelog opened --as me --title "0.4.0" --labels release
specrune channel post changelog updated --as me --thread <key> --text "channel 子系统落地"
specrune channel post changelog closed --as me --thread <key>
```
