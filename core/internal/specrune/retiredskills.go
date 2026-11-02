package specrune

// 退役技能登记簿：记录「哪些技能曾经分发过、从哪个版本起不再分发、它当时的文件正文」。
//
// 为什么不存冻结哈希：手抄十六进制串的错误在编译期暴露不出来，只会在用户机器上
// 表现为「清理静默失效」——这正是本机制要消灭的那类问题。存正文则意味着删技能时
// 只需把旧目录的内容搬进来一次。
//
// 这些正文取自 9a1fd48^ 的嵌入资产（删除前最后一次分发的内容），逐字节与
// manifestprune.go 里原手写表的哈希一致；测试把它们钉死，改动即红。
// 正文自身随二进制发布、只增不减：撤回某个技能靠把目录加回 assets/skills/，
// 条目会自动失效，登记簿里这条无需删除。

// retiredSkillSource 是登记簿的一条记录。
type retiredSkillSource struct {
	// Skill 是技能目录名。
	Skill string
	// Version 是第一个不再分发它的版本。必须是真实 tag 的字面量，不得取构建期
	// 版本：git describe 在两次 tag 之间会给出 `v0.6.6-26-g…`，写进来就成了
	// 无法回改的永久污染。
	Version string
	// Reason 是给用户看的删除理由。
	Reason string
	// Files 是相对技能目录的 POSIX 路径 → 退役时的正文。哈希在生成条目时现算，
	// 不落盘、不缓存。
	Files map[string]string
}

// retiredSkills 是全部退役技能。
var retiredSkills = []retiredSkillSource{
	{
		Skill:   "specrune-start",
		Version: "0.6.7",
		Reason: "该技能与命令资产逐字重复（specrune-start）或已并入 specrune-update-spec" +
			"（specrune-session-insight）；残留副本会与权威表面分叉",
		Files: map[string]string{
			"SKILL.md": `---
name: specrune-start
description: Bootstrap a SpecRune session in a fresh conversation — load the compact context (specrune context), review recent sessions, then pick or resume a task. Use at the start of a session when no task is bound yet, or when the user types /specrune-start or says “开始会话/start a session”. NOT for exploring a new requirement (that is specrune-brainstorm) and not for resuming an already-bound task (that is specrune-continue).
---
# Start Session

Load the compact context by hand — at the start of a conversation, or when the
host platform has no session-start hook.

## Step 1: Current state and recent sessions

` + "```" + `bash
specrune context
specrune session log
` + "```" + `

The log shows what happened recently, which task each session belonged to, and
where it left off. Hook-driven platforms get the same three entries injected
automatically; ask the user what they were working on only when both are empty.
For the reasoning behind an old decision, ` + "`specrune mem`" + ` — see
` + "`specrune-session-insight`" + ` for which source to use.

## Step 2: Workflow and spec indexes

` + "```" + `bash
specrune context --mode phase
specrune packages
specrune specs
cat .specrune/spec/<package>/<layer>/index.md   # each layer you expect to touch
cat .specrune/spec/guides/index.md
` + "```" + `

Read indexes only for areas the work will touch; the index points at the
guidelines, and ` + "`.specrune/workflow.md`" + ` holds the full flow (read on demand).

## Step 3: Decide the next action

- **No task bound** — answer simple questions directly. For work with
  requirements worth writing down, ask before creating a task:
  ` + "```" + `bash
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
  ` + "```" + `
  After creating it the task is ` + "`planning`" + ` with no ` + "`prd.md`" + `: load
  ` + "`specrune-brainstorm`" + ` and run requirement exploration.
- **Any task bound** — routing by status and artifacts belongs to the
  ` + "`specrune-continue`" + ` skill, which holds the single authoritative table. Load
  that skill instead of re-deriving the next step here.

## Skill routing

| User intent | Skill |
|---|---|
| New feature / unclear requirements | ` + "`specrune-brainstorm`" + ` |
| About to write code | ` + "`specrune-before-dev`" + ` |
| Done coding / quality check | ` + "`specrune-check`" + ` |
| Stuck / fixed the same bug multiple times | ` + "`specrune-break-loop`" + ` |
| Learned something worth capturing | ` + "`specrune-update-spec`" + ` |

Each step's full text lives in ` + "`.specrune/workflow.md`" + `; load one with
` + "`specrune context --mode phase --step N.N`" + `. The per-turn breadcrumb names the
skill for the phase you are in.
`,
		},
	},
	{
		Skill:   "specrune-session-insight",
		Version: "0.6.7",
		Reason: "该技能与命令资产逐字重复（specrune-start）或已并入 specrune-update-spec" +
			"（specrune-session-insight）；残留副本会与权威表面分叉",
		Files: map[string]string{
			"SKILL.md": `---
name: specrune-session-insight
description: Recall earlier sessions through two sources with different jobs — ` + "`specrune session log`" + ` (committed session records — what was done, which task, how it ended, where it left off) and ` + "`specrune mem`" + ` (raw host conversation logs — why a decision was made). Use whenever the user asks "how did we solve X last time", "have we discussed this before", "what was the decision on X", "where were we", "上次怎么解的", "之前讨论过吗", when starting a brainstorm that overlaps prior work, debugging a familiar bug, continuing a task across sessions, or doing a finish-work retrospective.
---

# specrune-session-insight

Two sources answer different questions, and choosing wrongly is the failure
mode: ` + "`mem`" + ` returns a week of unrelated sessions for "who touched this", a
session record summarizes what happened without the why.

A capability, not a workflow: no output file, no required write-back. What to do
with a finding is a judgement call in the moment.

## The two sources

| Question | Source |
|---|---|
| What did we do, which task, how did it end, where to pick up? | ` + "`specrune session log`" + ` |
| What did we decide, and **why**? | ` + "`specrune mem`" + ` |
| What rule does the team follow? | ` + "`.specrune/spec/`" + ` — neither source is normative |
| What is this task meant to deliver? | the task's ` + "`prd.md`" + ` |

## Order matters

Start with ` + "`session log`" + ` — a text scan over committed markdown: cheap and
deterministic. Escalate to ` + "`mem`" + ` only when the question is about reasoning: it
ranks across every session on this machine from every host, so a keyword like
` + "`config`" + ` matches a hundred sessions and none may be the one.

` + "```" + `bash
specrune session log                 # last 3: title, task, status, next step
specrune session log -n 10
specrune session log --grep slug     # scan every session
specrune session log --session 37    # one session in full
` + "```" + `

The last few are usually already injected as ` + "`RECENT SESSIONS`" + `; run the command
when you need more or the injected list is stale. Entries without **Next Steps**
were recorded before the field existed — normal, not to be backfilled.

` + "`mem`" + ` reads the platform's own stores — single-machine, per-host, gone once
those stores are cleaned. That asymmetry is why ` + "`session log`" + ` is the default and
` + "`mem`" + ` the escalation: questions about a repo should be answerable from the repo.

## ` + "`mem`" + `, concretely

Command shapes and flags live in
[references/cli-quick-reference.md](references/cli-quick-reference.md) — read it
when the question needs ` + "`mem`" + ` at all, not before.

## When not to use either

- The context is already in this turn, ` + "`prd.md`" + `, recent ` + "`git log`" + `, or open files.
- The question is about a fact in the code — ` + "`grep`" + ` / reading the file wins.
- You are a sub-agent whose dispatch prompt already carries the curated
  manifests.
- The user said not to dig through history.

## What to do with the result

Raw material, not a deliverable: quote inline with the session number so the
user can verify; fold load-bearing decisions into ` + "`prd.md`" + ` / ` + "`design.md`" + `
(surface the edit first); append to task notes; promote project-wide rules via
` + "`specrune-update-spec`" + `; or just absorb it and answer better.

Neither source edits files, and ` + "`mem`" + ` never pushes anything anywhere.
`,
			"references/cli-quick-reference.md": `# ` + "`specrune mem`" + ` — CLI Quick Reference

` + "`specrune mem help`" + ` is authoritative; these are the common shapes.

| Command | What it does |
|---------|--------------|
| ` + "`specrune mem [list]`" + ` | sessions known for this project, newest first |
| ` + "`specrune mem search \"<keyword>\"`" + ` | sessions whose contents mention the keyword |
| ` + "`specrune mem context <session-id>`" + ` | densest turns plus surrounding context |
| ` + "`specrune mem extract <session-id>`" + ` | export the cleaned dialogue |
| ` + "`specrune mem projects`" + ` | known project directories — start here when the cwd is unknown |

Flags: ` + "`--cwd <path>`" + `; ` + "`--phase brainstorm\\|implement\\|all`" + ` (on ` + "`extract`" + `,
slicing at ` + "`task create`" + ` / ` + "`task start`" + `, default ` + "`all`" + `); ` + "`--grep \"<keyword>\"`" + `
(on ` + "`extract`" + ` / ` + "`context`" + `); ` + "`--json`" + `.

## Typical sequences

` + "```" + `bash
specrune mem projects                   # don't know anything yet
specrune mem search "缓存失效"
specrune mem extract <session-id> --phase brainstorm   # the planning half
specrune mem context <session-id>       # highest-signal part first
` + "```" + `

## Failure modes

- **No sessions listed** — the host stores logs elsewhere, or the project has
  not been used with an indexed host. Fall back to git history and task
  artifacts.
- **Keyword matches nothing** — search is literal, not semantic; broaden the
  term or ` + "`context`" + ` a session you know is relevant.
- **Output too large** — use ` + "`context`" + `, or ` + "`extract --grep`" + `.
`,
		},
	},
}
