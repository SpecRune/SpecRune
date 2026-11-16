# Design — PR#110 修评审意见

## 架构与边界

改动落在两处：`.specrune/spec/subagents.md`（规范）与 `plugins/dsh/src/install.mjs`（文案）。
不动组合包登记的核心实现。

## 备选方案

| 方案 | 为什么不选 |
|---|---|
| **A. 本 PR 补规范**（采用） | 评审明说「规范是本仓库声明的权威，合并后实现与规范直接矛盾」。改动小（两段文字 + 一个核对项），本 PR 内闭合最干净。 |
| B. 先合并 + 开跟进任务 | 评审列为备选。但会留下「实现与规范矛盾」的窗口期，且要额外管一个任务。 |
| C. 改代码回退到受管块 | 与本 PR 的核心目标（组合包交付）相反，否决。 |

F2 的修法评审已给具体方案：`deselectBundle` 的 dry-run 返回 `"planned-removal"`，
`BUNDLE_ACTIONS` 补一条「将取消登记」。直接采用。

## 契约

- `subagents.md` 的 DSH 接入段必须与 `install.mjs` 的实际行为一致：
  接线 = 组合包登记（`dsh.profile.bundles` 追加 `specrune-dsh-host`）+ 包自带
  `cordis.patch.yml`；迁移 = 重装时自动（先摘旧块再登记）。
- `uninstall --dry-run` 与 `install --dry-run` 的文案方向必须相反且正确。

## 风险与回滚

- 规范改动不影响代码行为，风险低。
- `BUNDLE_ACTIONS` 加键需确认没有其它调用点依赖 `planned` 的字面值。
- 回滚：`git revert` 单提交。
