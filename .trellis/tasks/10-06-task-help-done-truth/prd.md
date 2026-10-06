# task help 的 done 与实现不一致

## Goal

taskHelp 把 done 列进可用状态、并演示 specrune task set-status <ref> done，而需求规格 §36 已把 done 移出写白名单——实测 set-status done 报退出码 2（本次已复核）。帮助文本说谎比不写更坏。交付：帮助的状态词表改为写白名单四值（planning / in_progress / completed / canceled），示例改用 canceled 或 completed，并加断言锁住「帮助里出现的状态都在写白名单内」。评分为中。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
