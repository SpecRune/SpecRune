# PR#110 修评审意见：规范漂移 + uninstall 文案

## Goal

按 jsfaint 对 PR #110 的评审（COMMENTED，建议合并前处理 F1/F2，F3/F4 顺手可修）修改分支
`fix/dsh-plugin-bundle-spec`。

## Confirmed Facts

评审原文（2026-11-16）：

- **F1 major**：`.specrune/spec/subagents.md:344-349` 仍把 profile 受管块写成现役接线
  （「宿主侧接线是 `~/.dsh/profiles/<...>/cordis.patch.yml` 的标记包围受管块」），
  并引用 README 里**已删除**的「手工删除指引」；`:391-396` 的冒烟核对项仍要求
  「跑完核对真 profile 的受管块仍在」。代码已改成组合包登记，规范与实现矛盾。
- **F2 minor**：`install.mjs:455-457, 808-817` —— `uninstall --dry-run` 打印
  「组合包: **将登记**」，方向说反。根因：`selectBundle` 与 `deselectBundle` 的 dry-run
  都返回 `"planned"`，而 `BUNDLE_ACTIONS.planned = "将登记"` 不分方向。
- **F3 minor**：`install.mjs:847` —— uninstall 摘要仍写 `profile: …（cordis.patch.yml）`，
  迁移后该文件可能不存在（install 侧已改成 manifest 路径）。
- **F4 minor**：`.specrune/tasks/archive/2026-11/11-13-dsh-plugin-bundle/check.jsonl`
  引用的 `.specrune/spec/dsh-host.md` 在本仓库不存在，内容实际在
  `subagents.md#dsh-host-integration`。

评审给的处理方式（F1 二选一）：①本 PR 补上 subagents.md 那两段；②先合同时开跟进任务。
采用 ①（规范是权威，合并后矛盾不可接受）。

## Requirements

- R1（F1）：`.specrune/spec/subagents.md` 的两处改成与「组合包登记」实现一致——
  接线方式、迁移语义（重装自动迁移，非手工删除）、冒烟核对项。
- R2（F2）：`uninstall --dry-run` 打印「将取消登记」而非「将登记」。
- R3（F3）：uninstall 摘要的 profile 路径改成与 install 侧一致的 manifest 路径。
- R4（F4）：`11-13/check.jsonl` 的引用改为真实存在的锚点。

## Acceptance Criteria

- [x] `subagents.md` 不再声称 profile 受管块是现役接线，也不再引用 README 的手工删除指引。
- [x] `subagents.md` 的冒烟核对项改成核对组合包登记（不是受管块）。
- [x] `specrune-dsh uninstall --dry-run` 输出「组合包: 将取消登记」（沙箱实测 + install.test.mjs:835 用例锁住）。
- [x] uninstall 摘要的 profile 路径与 install 侧一致（manifest）。
- [x] `11-13/check.jsonl` 引用的文件真实存在。
- [x] `npm --prefix plugins/dsh test` 不回归（119 pass，基线 118+新 1）；`specs --check` 通过。

## Out of Scope

- 不改 F5/F6（评审标 nit：迁移失败路径取舍、legacyBlock 夹具）。
- 不动 PR #110 已通过的核心实现（组合包登记、迁移顺序、幂等）。
