# Repository Architecture Analysis

Map the codebase before writing specs — boundaries follow existing structure.

## Skeleton

1. **Entry points** — binaries, servers, CLIs, scripts; what starts what.
2. **Module boundaries** — coherent directories with narrow outward faces; note
   import direction.
3. **Layering** — name layers/seams from the tree (see "Which layers" in
   `SKILL.md`); no `backend/` means no backend layer. Purpose-split repos have
   no layers; block files sit at `spec/` root.
4. **Data flow** — trace one read and one write path; they become cross-layer
   contract specs.

## Evidence

- **Test layout** — unit / integration / e2e; what is unmockable.
- **Change hotspots** — `git log --oneline -- <dir>`; files that churn together
  are one conceptual unit.
- **Repeated patterns** — the same error handling, validation or config idiom
  3+ times is a convention worth writing down.
- **Naming drift** — one entity under two names, or one word with two meanings
  across a seam. Record as `{#term-<word>}` (see `specrune-update-spec`); do not
  invent synonyms.
- **Invariants** — what every call site assumes (ordering, locking, encoding,
  lifecycle); violating them fails far from the cause.

## Boundary decisions

For each candidate spec file:
1. Would a newcomer plausibly get this wrong? If not, noise.
2. Can it point at concrete files? If not, generic advice.
3. Does it change writing or only review? Both valid; different sections.

Place units under `<package>/<layer>/` for implementation rules, `guides/` for
cross-cutting checklists, or `spec/` root (with an `index.md` row) when there is
no seam worth a layer.

## Output

A short map (packages/layers, connections, contract-heavy paths) plus spec files
and the code each covers. Keep the map in the session — specs are durable.
