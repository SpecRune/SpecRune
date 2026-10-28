# SpecRune token 开销优化：注入瘦身与 CLI 输出预算

## Goal

按 2026-10-28 token 账单分析，分阶段降低 SpecRune 的注入与 CLI 输出开销。目标：SpecRune 归因上限 90M token（占总账单 15.5%）降到 55-65M（9-11%），且不牺牲子代理的规范上下文质量。

## Confirmed Facts

- 账单：总 580.6M token，纯注入 19M（3.3%），CLI 输出 71M（12%）。
- 本机实测：每轮注入 363 tok（no_task）；`specs --check` 干净态 1,418 tok；`mem search` p50 666 tok；`task list` p90 453 tok。
- v0.7.4+ 的 research 渐进披露把 `context compile --role research` 从约 27.4k tok 降到约 1.2k tok/次。
- 6 个子任务：specs-check-quiet、per-turn-injection-slim、task-cmd-output-slim、cli-brief-modes、skill-agent-slim、compile-budget-ab。

## Requirements

- R1 P0 低风险项先落地：`specs --check` 摘要、每轮注入瘦身、任务命令一句话、版本验证。
- R2 P1 改默认输出：mem/task/specs/context 的 brief 模式 + 4KB 输出预算。
- R3 P1 压缩 skill 描述/正文与子代理提示词，保留触发词与关键契约。
- R4 P2 对 compile 预算 128KB→64KB 做 A/B，按子代理成功率决定默认值。
- R5 每项改动都有输出体积或 token 回归测试，防止反弹。

## Acceptance Criteria

- [ ] 6 个子任务全部完成并归档。
- [ ] 同一项目、同一口径复算，SpecRune 归因 token 上限 ≤65M。
- [ ] `specs --check` 干净态 ≤300 B；mem/task/specs/context 默认有 brief 模式。
- [ ] 每轮注入 no_task ≤200 tok，有任务 ≤350 tok。
- [ ] compile 预算变更有 A/B 数据，子代理成功率不下降。

## Out of Scope

- 不盲砍 prd/规范正文的注入。
- 不改用户项目的 skill 内容；只改 SpecRune 模板与默认值。
- 不重构宿主插件协议。

## Open Questions

- compile 默认预算是否作为 breaking change 发布，还是只加 `--budget` 让用户显式选择？
