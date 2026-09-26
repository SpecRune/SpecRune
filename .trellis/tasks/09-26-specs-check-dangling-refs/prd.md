# specs --check 悬空引用——reference/ 本地克隆缺失，恢复或脱钩

## Goal

让 `specrune specs --check` 恢复 0 悬空基线（退出码 0）。现状 4 个 path-ref 悬空，
均指向被 `.gitignore` 的本地 `reference/` 上游克隆——该目录当前不在磁盘上。
两条修复路径待裁决（见 Requirements）。

## Background（已查明的事实）

- 2026-09-26 实测悬空清单：
  - `.trellis/spec/backend/directory-structure.md` L11、L31、L65（`reference/`、`reference/trellis/`）
  - `.trellis/spec/backend/index.md` L27（`reference/trellis/`）
- `reference/` 是上游 Trellis 的浅克隆（AGPL-3.0），`.gitignore:24` 明确不入库，
  注释写「需要时按本地流程另行拉取」——但上游 URL 未记录在仓库任何位置，
  克隆一旦丢失，仓库自身无法自愈。
- 4 条引用由 73f1c25（dogfood `.trellis` 纳入跟踪）写入，写入时本地克隆存在、
  check 为 0 悬空；之后克隆目录从磁盘消失（升级/清理动作），引用变成环境性悬空。
  非任何一次代码提交引入的回归。
- `AGENTS.md` 仍声明 `reference/trellis/` 是只读对照语料（clean-room 纪律的前提设施）。
- 本仓库无远端（`git branch -r` 为空），无法从 git 配置反推上游 URL。

## Requirements（二选一，待裁决）

1. **恢复克隆**：拿到上游 URL 后按本地流程重新浅克隆到 `reference/`，
   `specs --check` 回到 0 悬空；同时在 `.trellis/spec/` 或 README 记录 URL 与
   拉取命令，消除「丢一次克隆就丢自愈能力」的单点。
2. **脱钩改写**：确认不再需要本地语料，把 4 条 path-ref 改为普通文本
   （去掉路径引用标记）或改写引用对象；`AGENTS.md` 对 `reference/trellis/`
   的表述同步修改。
- 无论哪条路径：不触碰 `docs/需求规格.md` 的 §N 编号；完成后长期保持
  `specs --check` 0 悬空。

## Acceptance Criteria

- [ ] `specrune specs --check` 输出 0 悬空引用（退出码 0）
- [ ] 所选路径的缘由记入任务 notes 或 journal（供后续会话检索）
- [ ] 若走恢复路径：URL 与拉取命令已落盘记录；若走脱钩路径：AGENTS.md 与
      spec 文件表述一致，无残留 `reference/` path-ref

## Notes

- 阻塞点：路径 1 需要用户提供上游 URL；路径 2 需要用户确认放弃本地语料。
  拿到裁决前本任务不可 start。
- 发现于 2026-09-26 收尾会话（journal 会话 4）。
