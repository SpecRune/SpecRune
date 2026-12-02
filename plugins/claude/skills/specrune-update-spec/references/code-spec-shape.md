# Code-Spec Shape

A spec block answers one question: **what must the code do that a reader could
not guess from the code itself?** Everything below serves that question, and
anything that does not is prose the next reader pays for on every injection.

Two tiers, not a checklist to fill.

## Required two

Every triggered block carries these. They are the contract; a block missing
either is not a spec yet.

1. **Trigger** — one line: when does this block apply. Not a history of how the
   block came to exist.
2. **Constraint and its cost** — the rule as an imperative, plus what breaks for
   someone who crosses it. A rule whose cost you cannot name is a preference; it
   does not belong in a spec.

## Point at the code, do not copy it

Everything factual is read from the source. The block carries the path; the
signature, the fields and the error codes stay where they are compiled:

| Write | Not this |
|---|---|
| `internal/service/store.go` | the function signature, its parameter list, the line it sits on |
| 过期项视同不存在 | the struct fields that implement it, the error code it returns |
| the rule the payload must satisfy | the JSON keys, the env keys, the flag inventory, the counts |

A path is re-checked on every `specs --check`. Anything transcribed is checked by
nobody, and it rots silently — the sentence keeps reading well after the symbol
is renamed away. When a statement genuinely needs a symbol name, put it in an
`assert` fence where a machine judges it (see [go.md](go.md)) and nowhere else.

## Optional three

Add a section only when **getting it wrong is expensive and hard to self-check**.
Otherwise leave it out — an omitted section is not a gap, it is a decision.

| Section | Add it when |
|---|---|
| Good / Base / Bad cases | the wrong shape is plausible and would pass review |
| Tests Required | the behavior can silently regress and no existing test would catch it |
| Wrong vs Correct | the mistake is mechanical enough that a before/after pair settles it faster than a paragraph |

The pair in Wrong vs Correct is the part readers consult first — when you write
it, make both sides real code, not a description of code. It illustrates a
shape; it does not copy a live file, so it cannot fall out of sync with one.

## What never belongs in a block

- Signatures, field tables, error matrices, env key inventories, counts, and
  prose symbol names — the source answers all of them, and none of them is
  re-checked.
- The decision process — what was tried, rejected, or voted on. One pointer to
  the session record is the whole allowed form.
- Unfixed findings and "noticed along the way" lists. Those become their own
  task, or a line in `task.json`'s `notes`.
- Self-reports of absence: "not yet reviewed", "to be completed later". If a
  fact is unverified, say what you checked; do not record that you are unsure.

## Naming a concept

A term with more than one plausible spelling is a rule like any other: a package
that says `account` where the neighbouring one says `member`, a word the team
uses in one sense and the code in another. Both are drift because the two
readings meet at a seam. Write it as a block with one extra line:

```markdown
## 账本 {#term-ledger}

**触发**：代码、规范、注释或任务文本里指代这个实体。

**避用**（`Avoid`）：台账、流水、book、journal——本项目统一叫账本。

**约束**
- 同一实体只有一个名字。跨越它的代价是一次跨包的静默误解：两个词各自读得通，
  没有任何报错，所以没人会回头查。
```

- The anchor is `{#term-<word>}` on a heading. That prefix is the whole
  vocabulary mechanism: `specrune specs --terms` lists every block with the
  spellings its `Avoid` line forbids, so there is no `glossary.md` to keep and
  none to leave stale. The listing is current whenever it runs — the failure
  mode is that it runs only when a step says to, which is why the block sits
  next to the rule that gets injected instead of in a file of its own.
- It prevents a listed spelling from coming back. It does not discover a
  spelling nobody listed: given a word that is not in the vocabulary, ask what
  it means instead of coining a synonym for it.
- Write it where the concept is owned — `spec/<pkg>/<layer>/` when the package
  has layers, `spec/<pkg>/` when it does not, the root of `spec/` for words
  crossing the whole repository. Multi-package repositories need no index of
  glossaries: `--terms` spans the tree, so a term defined in one package is
  visible from the next.
- Write it only when the ambiguity is real. A word nobody has ever spelled two
  ways is a preference, and a preference costs every reader on every injection.
- One word standing for two entities on either side of a seam is the reverse
  drift, and an `Avoid` line cannot fix it: give each side its own name and let
  each block forbid the shared spelling. Reusing a word in an unrelated topic is
  not drift — do not open a block for it.
- The `Avoid` line is prose, not a gate: `specs --check` does not report a
  synonym used elsewhere, so list only spellings that actually appear in this
  repository. A synonym invented for completeness is the start of a second
  vocabulary.
- `--terms` reads `.specrune/spec/` and everything under it, `guides/`
  included: a commit message, a code comment, or a doc outside the spec tree is
  outside the listing. The block records what the spec calls things, not every
  word in the repository.
- `term-` is a convention, not a reserved namespace: the checker reads the slug
  literally, so an ordinary anchor such as `{#term-limits}` is reported as a
  term. Do not borrow the prefix for sections that are not concepts.
- `anchor-duplicate` compares slugs within one file only, so the same
  `{#term-<word>}` in two files passes the gate. One definition per concept is
  a reading the health pass does, not something `specs --check` will catch.

## Appendix boundary

A trailing `## 附录` / `## Appendix` heading marks the part of the file that is
history rather than contract: how a rule came to be, the long argument behind
it, quotes from the incident. Injection cuts that section out and leaves one
line pointing at `read <path>:<start>-<end>`, so the body keeps costing what the
contract costs and the history costs nothing until someone asks for it.

- The heading must be the file's last section. Anything after another `#` / `##`
  heading makes it a mid-file appendix: the whole file is injected unchanged and
  the run warns `appendix-not-trailing`, because cutting there would drop the
  contract that follows.
- The heading is `## 附录` or `## Appendix` — case-insensitive, optional
  `{#anchor}` suffix, optional `：` / `:` subtitle (`## 附录：命令清单` counts).
  `###` subheadings inside the section belong to it. Headings inside a fenced
  block are examples, not the appendix; so is `## 附录怎么用`, which has no
  separator.
- The contract stays in the body. A `spec:req` block, an assertion fence or an
  acceptance criterion moved into the appendix is still checked by
  `specs --check` — it reads the whole file — but it is never injected. That is
  legal and silently ineffective, which is the worst combination.
- Put it in deliberately. An appendix is where you park what you are unwilling
  to delete, not a license to keep history in the body.

## Length

A block should be readable in one screen. If it does not fit, it is two
contracts sharing a heading — split it before adding another subsection.

## Example

```markdown
## 契约：缓存读取不得返回过期项 {#cache-expiry}

**触发**：任何经缓存读取值的调用路径。

**约束**
- 过期项视同不存在：返回空值，不触发回源。跨越它的代价是一次静默的陈旧读，
  调用方无从察觉。
- TTL 单位为秒，0 表示永不过期。把 0 读成「立即过期」会让缓存永久失效，
  且全链路没有任何报错。

实现与签名读 `cache/`，本块不复述。
```

Note what the example does **not** have: a signatures section, a field table, an
error matrix, a background section, or an alternatives section. None is
required, and the four factual ones are now forbidden — add a section only if
the rules above say it pays for itself.
