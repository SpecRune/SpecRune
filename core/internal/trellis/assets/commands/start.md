# Start Session

Bootstrap a SpecRune session by loading the compact context by hand. Use this
at the beginning of a conversation in a SpecRune project, or whenever the host
platform has no session-start hook.

---

## Step 1: Current state

Identity, git status, the session's bound task, and the journal location:

```bash
specrune context
```

## Step 2: Recent sessions

```bash
specrune session log
```

What happened recently, with the task each session belonged to and where it
left off. Hook-driven platforms get the same three entries injected into their
stable context automatically — this step is for platforms that only get
`specrune context`, and it is the same list either way.

Use it before asking the user what they were working on. For the reasoning
behind an old decision, `specrune mem` — see the `specrune-session-insight`
skill for which to reach for.

## Step 3: Workflow overview

The phase index, request triage rules, and step list parsed from
`.trellis/workflow.md`:

```bash
specrune context --mode phase
```

The full guide lives in `.trellis/workflow.md` (read on demand).

## Step 4: Spec indexes

Discover packages and their spec layers, then read the index of each layer
you expect to touch:

```bash
specrune packages
specrune specs
cat .trellis/spec/<package>/<layer>/index.md   # for each relevant layer
cat .trellis/spec/guides/index.md              # cross-cutting guides
```

Index files point at the concrete guideline docs; the index is not the
guideline.

## Step 5: Decide the next action

From Step 1 you know the bound task and its status:

- **No task bound** → classify the request. For simple conversation or a
  one-off answer, just answer it. For work with requirements worth writing
  down, ask whether to create a task:
  ```bash
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
  ```
- **Status `planning` + no `prd.md`** → Phase 1. Load the `specrune-brainstorm`
  skill and run requirement exploration (step 1.1).
- **Status `planning` + `prd.md` exists** → stay in Phase 1. Lightweight
  tasks can be PRD-only; complex tasks need `design.md` + `implement.md`.
  Curate the manifests, then activate after the user confirms:
  ```bash
  specrune task start <task>
  ```
- **Status `in_progress`** → resume at the right step:
  ```bash
  specrune context --mode phase --step 2.1
  ```

---

## Skill routing (quick reference)

| User intent | Skill |
|---|---|
| New feature / unclear requirements | `specrune-brainstorm` |
| About to write code | `specrune-before-dev` |
| Done coding / quality check | `specrune-check` |
| Stuck / fixed the same bug multiple times | `specrune-break-loop` |
| Learned something worth capturing | `specrune-update-spec` |

Full rules and anti-rationalization table in `.trellis/workflow.md`.
