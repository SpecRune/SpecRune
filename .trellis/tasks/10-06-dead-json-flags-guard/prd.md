# 死 --json flag 与单向 json 护栏

## Goal

update --json 与 uninstall --json 声明即死（两文件内无 boolFlag 读点）；task set-branch / set-base-branch / set-scope / set-meta 的 --json 同样声明即死（taskSetField 无任何 json 分支，§15.2 自认是同族怪癖）。根因：json_style_test.go 自称覆盖「全部 33 处 boolFlag(json)」，但它扫的是调用点而非 flag 声明点——「用了 json 必须 return」有守护、「声明了 json 必须用」没有，护栏只锁了一个方向，于是给出「已覆盖」的错觉。交付：逐条裁决这三条 flag 是实现还是删除，并把护栏扩到声明点方向，使同类死 flag 不再能悄悄通过。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
