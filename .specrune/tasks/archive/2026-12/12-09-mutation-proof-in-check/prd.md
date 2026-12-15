# 把变异验证纳入 specrune-check 清单

## Goal

让「改坏了会红」成为**每个修复的准入门槛**，而不是靠人想起来。

## Confirmed Facts（2026-12-07 ~ 09 这一轮的实测失败模式）

| 形态 | 实例 | 结果 |
|---|---|---|
| 声称修好但没修到位 | `assertGraphShape` 没接生产路径 | 核查抓到 |
| 修复引入新回归 | 替代边与相邻链产生重复边 | 核查抓到 |
| 说了没做 | 声称删了 `shownSteps` import，实际还在 | 核查抓到 |
| 夹具避开出问题形状 | 新用例都让 `3.2` 在，碰不到入边去重 | 核查抓到 |
| 纯函数测不到接线 | effect 改回旧写法，测试仍全绿 | 核查抓到 |
| 测不到「稳定性」 | `useRef` 换成普通对象，tsc 与测试都不报 | 核查抓到 |
| 变异没打上 | 多行替换没匹配，「绿」是假的 | 自己发现 |

**共同根因**：都是「测试绿了」被当成「修好了」，没有一步强制证明**测试能变红**。

## Requirements

1. `testing-guidelines.md#mutation-proof` 已写清四种形态与操作纪律（DONE）。
2. `specrune-check` 的派发模板里加一条**必查项**：每个修复至少一个变异，报告里给「变异 → 红的用例名」。
3. 核查报告必须区分「验证过」与「只是跑绿了」——没有变异证据的 finding 不能标 `verified`。

## Acceptance Criteria

- [ ] `specrune-check` skill 的「必查项」含变异要求，且写清报告格式（变异描述 + 红的用例名）。
- [ ] 核查代理的 `verified` 判定条件里加上「有变异证据」。
- [ ] 用下一次真实核查验证：报告里出现「变异 → 红」的表格。

## 交付物

- `.agents/skills/specrune-check/SKILL.md` 的必查项与 verified 判据
- （可选）`specrune-review` 的 checklist 同步

## Out of Scope

- 自动化变异工具（stryker 之类）：本仓多语言、成本高，先靠人工 + 报告格式约束。
