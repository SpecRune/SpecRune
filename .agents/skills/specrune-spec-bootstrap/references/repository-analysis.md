# Repository Architecture Analysis

Map the codebase before writing specs — the spec boundaries should follow
structure that already exists, not a hierarchy you wish existed.

## Pass 1: Skeleton

1. **Entry points** — binaries, servers, CLIs, scripts; what starts what.
2. **Module boundaries** — directories with a coherent responsibility and a
   narrow face to the rest. Note import direction between them.
3. **Layering** — if there is a layered shape (handler → service → store, UI
   → API → core), name the actual layers and where the seams are.
4. **Data flow** — pick one representative read path and one write path and
   trace them end to end. These become your cross-layer contract specs.

## Pass 2: Evidence gathering

- **Test layout** — where tests live, what kinds exist (unit / integration /
  e2e), what they treat as unmockable. The test structure reveals the real
  contracts.
- **Change hotspots** — `git log --oneline -- <dir>` for the dirs you plan to
  spec: files that churn together are one conceptual unit even if scattered.
- **Repeated patterns** — the same error-handling shape, the same validation
  sequence, the same config-loading idiom appearing 3+ times is a convention
  worth writing down.
- **Invariants** — things every call site assumes (ordering, locking,
  encoding, lifecycle). These are the highest-value specs because violating
  them fails far from the cause.

## Pass 3: Boundary decisions

For each candidate spec file ask:

1. Would a newcomer to this directory plausibly get this wrong without the
   spec? (If not, the spec adds noise.)
2. Can the rule be pointed at concrete files? (If not, it's generic advice —
   discard it.)
3. Does it change how code is written, or only how it's reviewed? (Both are
   valid; they belong in different sections.)

Then place each unit: `<package>/<layer>/` for implementation rules,
`guides/` for cross-cutting thinking checklists.

## Output

A short map (which packages/layers exist, how they connect, which paths are
contract-heavy) plus the list of spec files you intend to write and the code
each one covers. Keep the map in the session — the specs are the durable
output, not the map.
