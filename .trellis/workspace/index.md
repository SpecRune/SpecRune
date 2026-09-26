# Workspace Index

> Records of all AI Agent work records across all developers

---

## Overview

This directory tracks records for all developers working with AI Agents on this project.

### File Structure

```
workspace/
|-- index.md              # This file - main index
+-- {developer}/          # Per-developer directory
    |-- index.md          # Personal index with session history
    +-- journal-N.md      # Journal files (sequential: 1, 2, 3...)
```

---

## Active Developers

| Developer | Last Active | Sessions | Active File |
|-----------|-------------|----------|-------------|
| (none yet) | - | - | - |

---

## Journal File Rules

- One journal file per developer, rotated by line count (`max_journal_lines` in config.yaml).
- When the active file passes the limit, the next one is created as `journal-{N+1}.md`.
- Update the personal `index.md` whenever the active journal rotates.

---

## Session Record Format

Journal entries are heading-addressed: each session starts with a
`## Session {N}: {Title}` line, followed by the date, task, summary,
commits, and status. Tooling derives the next session number from those
headings, so the heading shape is a contract, not a style choice.
