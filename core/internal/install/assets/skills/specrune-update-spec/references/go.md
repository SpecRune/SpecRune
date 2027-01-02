# Reference Shapes for Go Specs

A reference in a spec survives only if a machine can still judge it after the
code moves. This file lists the shapes that hold for Go code, and the shapes
that rot silently. `specs --check` evaluates the references written in spec
files; `req:` markers in Go comments are a SpecRune-repo convention and are
not part of the product scan.

## Never locate with a line number

Backtick tokens shaped like `path.go:123`, `path.go:123-130` or
`path.go:123/140` are the single worst form: the checker only warns about the
shape itself. If the code gains one line, the number now points at the next
function — or at a symbol that no longer exists — and nothing fails. Line
numbers are the only reference form with **no correctness mechanism at all**.

Wrong → Correct:

```text
Wrong:   `internal/service/store.go:951`
Correct: `internal/service/store.go` — slug generation must be deterministic
```

State the behavior the file must satisfy instead of pointing into it. If the
fact needs mechanical guarding, add an assertion (below).

## A prose symbol name is the shape with no checker

`store.go`'s `Slugify` reads better than `store.go` — and is judged by nothing.
`specs --check` evaluates two things in a spec file: backtick **paths**
(path-ref) and `req:` anchors (anchor-ref). A symbol name written in prose is
neither, so it keeps reading fine after the rename; the only person who notices
is a reader who happens to run `rg`.

The rot is not theoretical. On a 778 KB spec tree, 4.3% of backtick identifier
references pointed at symbols that no longer existed anywhere in the repository,
and every gate stayed green.

So write the path and the rule:

```text
Wrong:   `Slugify` in `internal/service/store.go` must not allocate
Correct: `internal/service/store.go` — slug generation must not allocate
```

When the fact really is "this declaration exists", bind it with an assertion
fence — that is the only place a symbol name earns its keep.

## The shapes and what guards them

| You write | Check that judges it |
|---|---|
| `req:<file>#<slug>` | anchor-ref — fails when the anchor is gone |
| backtick repo path, e.g. `` `internal/cli/xxx.go` `` | path-ref — fails when the file is gone |
| `assert` fence with `has-symbol <path> <symbol> <n>` | assertion — exits 1 when false |
| `assert` fence with `has-count <path> <literal> <n>` | assertion — exits 1 when false |
| `` `path.go:951` `` | line-anchor — warning only; never rely on it |
| prose symbol name, e.g. `` `Slugify` `` | nothing — do not write it |

## Symbol assertions: the one place a symbol name lives

If a constraint can only be stated as "this declaration exists", it goes in an
`assert` fence — never in prose. `has-symbol` parses the target file with Go's
own AST, so it works natively on this language. The third field is a symbol name
— a Go identifier or a receiver-qualified `Recv.Method` — not a free-text
literal:

```text
has-symbol internal/service/store.go Slugify 1
has-symbol internal/service/store.go Store.CreateTask 1
```

It counts named top-level declarations: `func Foo`, `func (r *Recv) Foo`
(counted as `Recv.Foo`), `type Foo struct{}`, `var`/`const` names. It does not
count call sites, strings, comments, struct fields, or local variables. A parse
failure is an error, not a skip.

Use it when the fact is "this symbol exists (N times)"; use `has-count` for
literal occurrences such as an env key string or a flag name. Assertions are
opt-in per block — write them next to the prose they pin, never let the prose
keep the number while the fence holds a copy.

## Non-Go notes

None of this file's symbol machinery extends past Go today. For anything
outside Go, see [typescript.md](typescript.md) — symbol probing there is a
project-configuration matter, and the fallback is `has-count` on a literal.
