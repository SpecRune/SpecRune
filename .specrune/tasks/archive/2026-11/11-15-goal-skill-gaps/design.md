# Design — specrune-goal 补四件套齐全检查与决策落账

## 架构与边界

改动**只落在技能正文**：`plugins/dsh/skills/specrune-goal/SKILL.md`（当前 405 行）。

不动的东西及理由：

| 不改 | 理由 |
|---|---|
| `core/internal/specrune/*` | R1 的四件套判定是「agent 该不该建文件」，不是 CLI 该不该拒绝 start——后者要改 Go，且会把阈值写死在代码里 |
| `plugins/dsh/plugin.js` / `install.mjs` | 与本次缺口无关 |
| DSH 宿主 | `ask_user_question` 回答丢失是宿主行为，技能只能缓解（R3），不能修 |
| 已有 Checkbox discipline / Review 五条 | 只增不减，避免破坏已校正的内容 |

## 改动落点（四处，对应 R1-R4）

| 需求 | 落点 | 改动方式 |
|---|---|---|
| R1 四件套齐全 | `## Before archiving` 有序清单 | 在 `specs --check` 之前插入一步 |
| R2 决策落账 | `## Stopping`（ask_user_question 条）或新增段 | 在 ask 相关处加一句 |
| R3 防重复问 | 同上 | 与 R2 相邻 |
| R4 先看已有什么 | `## Phase coverage` 的 Execute 段 | 补一句 |

## 契约：R1 的判定要可执行

「复杂任务」必须可判，不能模糊。采用两条并列判据（满足其一）：
1. 有 `design.md`（意味着有真实技术决策）；
2. `prd.md` 的验收标准 > 5 条。

四件套齐全 = `prd.md` + `design.md` + `implement.md` + `review.md` 都存在且非空。
`design.md` 至少含 `## 备选方案`；`implement.md` 至少有勾选项。

**关键**：缺失时的动作是「回到对应阶段补实质内容」，不是 `touch 一个空文件`——
这正是本次测试暴露的教训（只写了 prd，评审也没抓）。

## 兼容与迁移

- 技能正文是纯文本资产，改完必须 `specrune-dsh install` 同步运行时副本，否则 DSH 读旧正文。
- 新增段不得破坏 `goal-host-contract.test.mjs` 的 J/K 组断言（锁定的是「无面包屑假设」
  「禁 sleep」「record 在 archive 前」等既有新语义）。改完必跑该测试。

## 备选方案

| 方案 | 为什么不选 |
|---|---|
| **A. 纯技能加「四件套齐全」检查**（采用） | 零上游改动；判定由 agent 在收尾时自查，成本低。缺点：依赖 agent 遵守（但配了「缺失即不算完成」的硬话）。 |
| B. 改 `task start` 在 Go 里强制要求四件套 | 会把「复杂」的阈值写死进 CLI，且 `task start` 时机太早（那时 design 可能还没写）；改 Go 违背少改上游。 |
| C. 用一个 hook 在归档前拦截检查 | 要改 DSH 或插件，且现在没有合适的归档前 hook；纯技能已够。 |
| D. 只在 objective 里写四件套要求 | objective 跨轮持久是好载体，但四件套是「收尾」的事，放在 objective 会让每轮都念一遍，且 objective 已很长。放技能正文的 Before archiving 更合适。 |

采用 A。R2/R3/R4 都是小句补充，无第二种合理做法。

## 风险与回滚

| 风险 | 处置 |
|---|---|
| 新增段让正文变长，模型照做率下降 | 用短句、判断前置；R1 放清单里（清单本来就会被逐条读） |
| 改坏 J/K 组锁定的既有句 | 改完必跑 `goal-host-contract`，38/38 才算过 |
| 忘记重装，运行时是旧正文 | AC 里加了 diff 校验 |
| 回滚 | `git revert` 单提交；运行时用 `specrune-dsh install` 回落 |
