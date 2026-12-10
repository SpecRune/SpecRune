# Prose Audit

A protocol for auditing agent-facing prose: the text a host injects into every
session or an agent loads on demand. Use it before cutting text, before adding
a skill, and when a rule keeps being broken. It reports; it never edits, deletes
or commits.

The unit of audit is the **claim** — one sentence that could be true or false.
Files are only where claims live.

## 1. Scope

Three surfaces:

1. Spec pages — `.specrune/spec/`.
2. Project-owned skills and their references — every `SKILL.md` written in the
   project and every file it points at.
3. Host root rule files — the files a host injects into every session.

Bundled `specrune-*` skills are not a surface. The installer writes them and
`specrune update` rewrites them, so an edit made in the project is lost on the
next update. To change a rule they carry, put the rule in a project-owned
skill or in `.specrune/spec/`.

Name the surface in the request. When none is named, take all three and say so.

## 2. Inventory

List every file in scope with its size in bytes and how it is loaded: injected
into every session, or read on demand. Keep the list — the report repeats it.
For spec pages, `specrune specs --verbose` already lists each file with its
byte count: read the numbers off it instead of recounting.
Size is recorded, not judged: a large file that is never opened costs nothing,
and a small file injected everywhere spends its bytes on every turn.

## 3. Sort every claim into one of three classes

| Class | Test | Disposition |
|---|---|---|
| Duplicate | another file already makes the same claim, or a check already decides it | drop the copy; keep one full statement and point at it elsewhere |
| Enforceable | a test, a linter or the type system could decide it | land the check first, then delete the sentence or leave one line naming the check |
| Judgement | neither — a trade-off, a reason, a boundary case | keep it as prose, and make it verifiable: name the file, symbol or command a reader can open |

A claim that is both a duplicate and enforceable counts as enforceable. Before
deleting a duplicate, confirm the surviving copy says the same thing.

## 4. Enforce before you delete

A check that has never been red proves nothing. For every new check:

1. Write the check.
2. Break the rule on purpose and watch the check fail.
3. Restore the rule and watch it pass.
4. Only then delete the prose it replaces.

Keep the counterexample — as a fixture or a recorded command. It is the evidence
that the takeover is real.

## 5. Report

One report, per file, without editing anything:

- Size in bytes and the count of claims per class.
- On-demand files never opened in recent sessions, when session logs are
  available. Injected text produces no open event, so this list says nothing
  about it.
- What helped and what hurt, each with the observation behind it.
- The proposed checks, each with the counterexample that turns it red.

## 6. When the same rule keeps breaking

Do not write the sentence again, more loudly. A rule stated in prose and broken
more than once is not being held by that prose: move it into a check, or delete
the rule. A repeat failure is a request for enforcement.

## 7. When an experiment is worth running

Deleting is cheap; measuring is not. Run an experiment only when the text in
question is load-bearing — a root rule file, a whole skill — and someone defends
it with a benefit nobody has observed. Register the method before the first run
and keep to it:

- **One variable.** Only the text agents can read differs between conditions;
  code, tools, model, prompts and task are identical.
- **Isolated repeats.** At least three fresh runs per condition — fresh clone,
  fresh session. Fewer valid runs than that makes the result "uncertain", and
  uncertain defaults to deletion.
- **Blind review plus probes.** A judge that cannot see the condition scores
  each run against a rubric written beforehand; automated probes check what was
  actually built.
- **Leak audit.** Read every session's tool calls. A run that found the removed
  text or the real repository is void and is rerun.
- **A threshold fixed in advance.** Keep text only when it clears the gain it
  was kept for. Anything less is deletion at low confidence, and a handful of
  repeats only detects large effects — say so.
