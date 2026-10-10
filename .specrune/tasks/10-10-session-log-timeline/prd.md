# session log 时间线视图

> 来源：llmwiki 的 `log.md`——「append-only 的事件记录；条目用一致前缀（如
> `## [2026-04-02] ingest | Article Title`）就能用 unix 工具解析：
> `grep '^## \[' log.md | tail -5` 就是最近 5 条」。
> 我们的对应物是 `.specrune/sessions/<id>.md` + `specrune session log`。

## 目标

让「这个仓库最近发生了什么」一眼可见。现在每个会话一个权威文件、靠 `session log -n/--grep` 检索，
**没有时间线视图**。

## 证据（现状，2026-10-10 实测）

- `specrune session log` 打印最近若干条：编号 · 日期 · 标题 · 状态 · commit · `next:`。
- 没有 `--timeline`——实测该旗标不存在。
- 会话记录已带 `Git Commits / Summary / Main Changes / Next Steps` 结构（§51）——
  **时间线的素材齐了，差的只是视图**。

## 建议做法（待 design 定）

- 加 `--timeline`：按时间**正序**输出紧凑单行（`<日期> <编号> <状态> <标题>`），便于与 `grep`/`tail` 组合；
  与既有 `--grep` 复用。
- 是否给会话记录定一条**首行前缀契约**（便于 grep）——注意 §51 已定义记录结构，别另起一套并行格式。

## 优先级

**低**。当时的分析就把它列在最低：现有 `-n` / `--grep` 覆盖了大多数检索需求。
此任务的真实作用是**记录这个缺口**，不急于做。

## 验收草案

- [ ] `session log --timeline` 输出可 grep 的紧凑时间线；`--json` 形状独立、不破既有契约
- [ ] 退出码与既有命令一致；非 TTY / `--json` 路径零 ANSI
- [ ] 若引入首行前缀契约，必须与 §51 的记录结构并存且不冲突

## 不在范围

- 不改会话记录的存储格式与既有字段。
