# Collaboration Workflows

Six patterns cover almost everything. Pick the one matching the job; do not
improvise a seventh when one of these fits.

## A. Peer brainstorm (two humans/agents, one channel)

```bash
specrune channel create brainstorm --task "API 形状" --scope global
specrune channel send brainstorm --as me "我们有两个选择，你怎么看"
specrune channel wait brainstorm --as me --from peer --timeout 5m
specrune channel messages brainstorm
```

- Both sides use a stable `--as` handle. Reusing one handle from two processes
  makes the log unreadable.
- Brainstorm means several rounds. After the first answer, push back once, then
  again on the part that still does not hold. One answer plus one confirmation
  is review, not brainstorm.

## B. Spawned review (dispatch, then wait)

```bash
specrune channel create review --task "T: 修 flaky 测试"
specrune channel spawn review --agent check --as checker
specrune channel send review --as main --to checker "Active task: .trellis/tasks/09-24-fix-flaky"
specrune channel wait review --as main --from checker --kind done --timeout 15m
specrune channel messages review
```

- Send the task path as the first message. The check / implement agent cards
  look for an `Active task: <path>` line to locate artifacts.
- Wait on `--kind done`, never on a user-defined tag.

## C. Dispatch and wait for several workers

```bash
specrune channel spawn review --agent implement --as impl
specrune channel spawn review --agent check --as checker
specrune channel send review --as main --to impl "先实现"
specrune channel wait review --as main --from impl,checker --all --kind done --timeout 30m
```

- `--all` requires `--from` listing every handle you are waiting on.
- Timeout exits with code 124. That is the signal to inspect, not to retry
  blindly.

## D. Forum issue capture

```bash
specrune channel create issues --type forum --scope global --description "长期 issue 看板"
specrune channel post issues opened --as me --title "登录偶发 500" \
  --text "复现：连续点两次登录" --labels bug,auth
specrune channel forum issues --scope global
```

- `--scope global` makes the board visible from every project. It stays
  invisible in per-project listings unless you pass `--scope global` again.
- Replying goes through `post <board> updated --thread <key>`.

## E. Interrupt and redirect

```bash
specrune channel interrupt review --as main --to checker --text-file redirect.md
```

- The durable `interrupt_requested` event is written immediately. The running
  supervisor picks it up through its inbox watcher and stops the current turn.
- If the worker is already terminal, the interrupt is recorded but not
  delivered. Check `channel messages review --raw` before assuming it landed.

## F. One-shot run

```bash
specrune channel run --agent implement --message "修掉这个 flaky 测试"
```

- Creates an ephemeral channel, spawns one worker, sends the prompt, waits for
  `done`, prints the final answer, and removes the channel.
- On failure the channel is **kept** and its path is printed — that is
  deliberate, so you can read `events.jsonl` and the worker log. Clean it up
  later with `channel prune --ephemeral`.
- Single worker only. For several workers use pattern C.

## Choosing a scope

| Situation | Scope |
|---|---|
| Tied to one repository, short-lived | `project` (default) |
| A board several projects share (issues, changelog) | `global` |

The two buckets are separate namespaces. A channel created in one is not
visible from the other.
