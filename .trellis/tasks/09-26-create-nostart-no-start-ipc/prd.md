# 守护进程 create 丢 NoStart——--no-start 在 IPC 路径下仍自动绑定会话指针

## Goal

daemon/handler.go taskCreate 重建 CreateParams 时丢弃 NoStart 字段（零值 false），CLI 的 --no-start 在守护进程路径下失效：create 拿 CLI 转发的会话身份自动写指针。仓库外运行因拿不到身份被 ContextKey 守卫兜住而不可见；在注入 TRELLIS_CONTEXT_ID 的宿主（pi 等）里必现。task_set_status_test.go 四个用例因此在宿主内跑挂。修复：IPC 参数补 NoStart（或 CreateParams 全字段透传）+ 新增守护测试锁定 no-start 跨 IPC 不丢；顺带给会话相关测试加 t.Setenv 隔离宿主身份。

## Requirements

- TBD

## Acceptance Criteria

- [ ] TBD

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
