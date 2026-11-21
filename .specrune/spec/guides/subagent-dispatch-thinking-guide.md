# Subagent Dispatch Thinking Guide

> A sub-agent's report is its product. The run's exit status is not.

SpecRune's workflow dispatches long-running sub-agents (`specrune-implement`,
`specrune-check`, `specrune-research`). They burn minutes and tokens. The
expensive failure is not "the sub-agent found a bug" — it is "the sub-agent
**did its job and you could not tell**", because the run ended in a state you
read as failure while its actual output sat on disk, complete.

---

## When to Use This Guide

- [ ] You are about to dispatch a sub-agent with whatever tool this session
      exposes (`acp_delegate`, `subagent`, `Agent`).
- [ ] A sub-agent run reported `timeout`, `failed`, or "ended without a
      readable outcome".
- [ ] You are about to **re-run** a sub-agent because the first run "failed".
- [ ] A tool warning claims a sub-agent's command has been open a long time.

---

## 1. A Timeout Is Not a Verdict — Read the Artifacts First

A timed-out sub-agent may have **already produced its full report** and simply
failed to reach the terminal `agent_end` handshake. Re-running from scratch
then wastes the entire budget a second time.

Before treating a timeout as failure:

```bash
# the run directory printed in the failure notice
ls <async-subagent-run-dir>/
# the durable artifacts (report body, transcript, metadata)
ls .pi/agent/sessions/*/subagent-artifacts/<runId>_<agent>_output.md
```

If `*_output.md` contains a complete report, **consume it** — the check did its
job. Only re-dispatch when the artifact is genuinely empty or truncated.

**Paid for this**: a `specrune-check` run wrote its full Review Report, then
hung before terminating and hit the 30-minute deadline. The report was intact
in `subagent-artifacts/<runId>_specrune-check_output.md`; reading it recovered
the entire review with zero re-work.

### Before blaming the harness, check the provider

A sub-agent that stops responding after producing its report is most often a
**local / quantized model** that stalled — not a harness defect. Check the run's
provider and model before theorising about tooling:

```bash
grep -o '"provider":[^,]*\|"model":"[^"]*"' events.jsonl | sort -u
```

If the model is a local quantized one (e.g. an `omlx` / `*oQ4e-mtp` build) and
the event stream shows **no** `error`/`retry`/`abort` records, the failure is
on the **model side**. Remedy: run heavy steps (check / implement) on a stable
provider, or split long tasks so the local model never holds a session long
enough to stall. Do not file it as a harness bug.

---

## 2. Tool Warnings Are Heuristics — Falsify with the Event Stream

A "command has been open for N seconds" warning does **not** prove the command
is stuck. A sub-agent generating a long final report can keep its tool channel
looking "open" while every command has in fact finished.

Confirm with the event stream before acting on the warning:

```bash
# in the run directory
python3 - <<'PY'
import json
for line in open('events.jsonl'):
    e = json.loads(line)
    if e.get('type') in ('tool_execution_end','turn_end','subagent.run.timed_out'):
        print(e.get('type'), e.get('toolCallId',''), e.get('ts',''))
PY
```

If the last `tool_execution_end` shows success and a `message_end` follows with
report text, the commands were never stuck — the work is **done**. Where the
run then stalled (model side vs harness) is a separate question; see the
provider check in §1.

---

## 3. Give Every Dispatch an Explicit Timeout

The default dispatch timeout is generous. For a bounded review step, set it to
what the work actually needs so a stalled run costs minutes, not half an hour.
The knob belongs to the host tool, not to SpecRune — pass it the way that tool
takes it (billion-context `acp_delegate`: the `syncTimeoutMinutes` /
`asyncTimeoutMinutes` config or a per-call value; pi-subagents: its own turn and
timeout settings). A tool without a timeout knob is a reason to keep runs small,
not a reason to skip §1.

Pair it with §1: a shorter timeout is safe **because** the artifacts survive it.

---

## 4. The Report Is the Final Message

A check/implement sub-agent should end its run **at** the report — the report
body is the last assistant message. Do not append a trailing "let me run one
more confirmation command" step; every extra round-trip is another chance for
a stalled local model to eat the remaining budget after all value has been
produced (the 30-min timeout in the incident below was exactly this: the
local omlx model stopped responding after the report — not a harness defect).

**Paid for this (10-12 orca parity, 4 dispatches in a row)**: every
`specrune-implement` run on the GLM provider hit the 30-min wall; **three of
the four had already finished the work** — code on disk, tests green,
sometimes even committed — and only the final report was lost. Two habits
made the loss near zero:

1. **Commit-per-step rhythm instructed in the dispatch prompt** ("每完成
   一步跑验证并 git commit 一次"): a timeout then costs one `git log`
   check instead of the whole run. Enforce it in the prompt — sub-agents
   without push rights will leave the tree staged for the parent to commit,
   which is fine; the artifacts are the product.
2. **`git status` before re-dispatch**: if the working tree has the change,
   dispatch a *continuation* (read the diff, finish the remaining step),
   never a re-run from scratch.

When the provider rate-limits entirely (GLM 5h cap), stop dispatching — the
parent session implementing directly is cheaper than waiting out the quota.

---

## Quick Reference

| Symptom | Do this | Not this |
|---|---|---|
| Sub-agent run timed out | Read `*_output.md`; consume if complete | Re-run from scratch |
| Tool "open N seconds" warning | Check `<runDir>/events.jsonl` last `tool_execution_end` | Assume the command hung |
| Report looks complete but run "failed" | Trust the artifact, proceed | Treat as no result |
| Long session stalls on a local model | Move heavy work to a stable provider | Blame the harness |
| Dispatching any sub-agent | Set an explicit timeout | Leave the default |
| Timed-out implement run | `git log` + `git status` first; continue from the diff | Re-run the same step |
| Dispatch prompt for multi-step work | Require commit-per-step | Let the run end with everything uncommitted |
| Provider rate-limited | Parent implements directly | Queue dispatches against the quota window |
