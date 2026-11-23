# 写作与判断指南 {#guides-index}

本层只放**跨模块的写作与判断约定**：怎么写、什么不该写、判断该走哪条路。行为契约在 `spec/`
根，实现约定在 `spec/backend/`——同一条约束只写一处，这里只放两边都装不下的写作纪律。

## 文件 {#guides-files}

| 文件 | 覆盖 |
|------|------|
| [cli-command-inventory.md](./cli-command-inventory.md) | 子命令分发、根命令表、help 短路路径与裸调默认值 |
| [skill-docs-package.md](./skill-docs-package.md) | 技能 / 文档 / 包的写作禁令（K1–K11）与判据来源 |

## 相关去向 {#guides-exits}

| 要查的事 | 去哪里 |
|------|------|
| 构建、静态检查、依赖选型、分支纪律与 PR | [质量规范](../backend/quality-guidelines.md) |
| 观测口、静默边界、熔断告警措辞 | [日志与可观测性](../backend/logging-guidelines.md) |
| 测试纪律、断言点选择、跨平台跳过 | [测试规范](../backend/testing-guidelines.md) |
| 子代理派发、取证与恢复 | [子代理](../subagents.md) |
| 全部规范文件的唯一总索引 | [总索引](../index.md) |

> 2026-11-23：本目录原有 12 份，删掉 7 份通用方法论（测试、故障模式、代码复用、跨层、Karpathy
> 式克制、子代理派发、多代理一致）——模型无需被告知如何思考，而其中**真正属于本仓**的少数几条已经内联进
> 它们真正生效的位置。质量与日志两份并进 backend 层：它们讲的本来就是实现约定，别处的引用
> 也一直按那一层写。
