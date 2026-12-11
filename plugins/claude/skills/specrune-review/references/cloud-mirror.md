# Cloud mirror of the review ledger

> Moved verbatim from SKILL.md. Read it only in online tracker mode, when a
  round's section of `review.md` is about to be posted to the task's PR or
  issue. Rounds, the ledger and who may post are defined in SKILL.md.

`review.md` is the authority. A copy of a round may live on the PR or its issue
as a comment, but only the **main session** posts it and only after the round is
recorded. `review.md` is an append-only ledger, so post **just the round you are
closing** — never re-post the whole file: each round would leave another copy
and the PR would fill with a growing duplicate of every earlier round.

```bash
# one round, one comment — push only the latest round's section
awk '/^### Round 3 /{f=1} f' review.md | specrune task tracker comment <task> --stdin
specrune task tracker link-pr <task> <PR URL>       # once, to point later rounds at the PR
```

Adjust the `Round N` pattern to the round being pushed. **Posting one comment
per round is a hard requirement**, not a style choice: the ledger is append-only
and the cloud copy must mirror that structure. If a posted round needs a
correction, post a new comment saying what changed — never edit or delete the
old one.

A round that posts to the tracker is not a fresh check any more (it wrote
outside `review.md`), so the check agent never posts — it appends the round and
returns. Posting is not a review action either: comments carry no review state
(no approve / request changes), because those would record the agent's verdict as
the user's.
