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

## Requirements（已裁决：路径 2 脱钩改写，Jia Sui 2026-09-26）

不再需要本地语料，把所有 `reference/` 路径引用改为不指名本地路径的表述：

1. `.trellis/spec/backend/directory-structure.md` L11（工具链递归边界举例）、
   L31（internal/trellis 禁止列）、L65（反模式 clean-room 条目）——纪律保留，
   去掉反引号路径 token，改指「上游 Trellis」。
2. `.trellis/spec/backend/index.md` L27（硬约束速览第 2 条）——同上改写。
3. `AGENTS.md` L4——`reference/trellis/` 表述改为「上游 Trellis 代码禁止
   import 与复制（clean-room）」，注明本地克隆已脱钩移除。
4. `.gitignore` L22–24——上游参考克隆段整体删除（目录约定不复存在）。
5. `docs/需求规格.md` §3.1 两处（L72 架构图、L105 理由句，实施阶段新发现）——
   修订为脱钩后的事实，保留 web/node_modules 理由句；不触碰 §N 编号。
6. `.trellis/spec/guides/code-reuse-thinking-guide.md` 三处 `utils/`（0353d59 引入，
   实施阶段新发现）——泛指目录名被 path-ref 误判为仓库路径；去尾斜杠改写，
   语义不变，specs --check 恢复退出码 0。
- 完成后长期保持 `specs --check` 0 悬空。

## Acceptance Criteria

- [ ] `specrune specs --check` 输出 0 悬空引用（退出码 0）
- [ ] 所选路径的缘由记入任务 notes 或 journal（供后续会话检索）
- [ ] 若走恢复路径：URL 与拉取命令已落盘记录；若走脱钩路径：AGENTS.md 与
      spec 文件表述一致，无残留 `reference/` path-ref

## Notes

- 裁决：Jia Sui 于 2026-09-26 选路径 2（脱钩改写）；发现于同日收尾会话（journal 会话 4）。
- 实施阶段新发现：`docs/需求规格.md` §3.1 有两处 `reference/` 表述（L72、L105），
  已纳入 Requirements；需求规格不在 specs --check 扫描范围，但脱钩后表述过时，
  一并修订。
