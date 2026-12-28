# 验证记录 · 抽取跨宿主 SpecRune Goal 任务守卫

| 证据项 | 内容 |
| --- | --- |
| 状态 | VERIFIED · 仅覆盖下述基线事实和隔离试验 |
| 基线 | SpecRune `15a8645c8d` 的本地工作树，含当时尚未提交的改动 |
| 时间 | 2026-12-26 |
| 来源 | 下列源码入口和上次调研的隔离实验 |

## 源码入口

- 本地 `plugins/codex/goal-runtime/guard.go:55`、`plugins/codex/goal-runtime/lifecycle.go:19` 和 `plugins/codex/goal-runtime/hook.go:185` 分别包含任务身份、生命周期和 Codex 专属拦截。
- 本地 `plugins/dsh/README.md:62` 描述 DSH 侧技能。`.specrune/spec/phase2-review.md:5` 规定新一轮评审与问题复验的证据边界。

## 已观察到的行为

本地 Codex 守卫已有归档后同名复用、写入中断及最终评审判断用例。Pi 1.6.0 临时探针只验证单会话补一轮并结算一次，未证明重启恢复。OpenCode 的工作流注入和工具回执不证明宿主能够长时间自主继续。

## 证据边界

实验用临时项目和合成数据。进度回放、真实 CLI 测试和真实宿主加载分别记录。此处没有对计划中的功能作验收结论。
