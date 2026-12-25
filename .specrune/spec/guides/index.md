# 写作与判断指南 {#guides-index}

本层放**跨模块约定**：怎么写、什么不该写、全仓都成立的纪律，以及两侧共同遵守的边界。行为契约在 `spec/` 根，实现约定在 `spec/core/`、`spec/npm/`、`spec/plugins/`——同一条约束只写一处。

验证：go test ./internal/cli（规格索引与层级断言）。

## 文件 {#guides-files}

| 文件 | 覆盖 |
|------|------|
| [cli-command-inventory.md](./cli-command-inventory.md) | 子命令分发、根命令表、help 短路路径与裸调默认值 |
| [skill-docs-package.md](./skill-docs-package.md) | 技能 / 文档 / 包的写作禁令与判据来源 |
| [quality-guidelines.md](./quality-guidelines.md) | 构建与工具链、发布流水线、静态检查、依赖与分支纪律、篇幅预算 |
| [logging-guidelines.md](./logging-guidelines.md) | 输出目标、静默边界、故障路径的可观测口径 |
| [testing-guidelines.md](./testing-guidelines.md) | 测试纪律、断言点选择、变异验证、跨平台跳过 |
| [agent-plugin-contract.md](./agent-plugin-contract.md) | 插件依赖的后端命令面、`hook-serve` 帧格式、`--json` 稳定字段与协议演进 |
| [platform-registry.md](./platform-registry.md) | 运行时身份留在 CLI、安装归插件：`core/` 与 `plugins/` 的职责边界 |

验证：人工审阅（索引清单，不可机械判定）。

## 相关去向 {#guides-exits}

| 要查的事 | 去哪里 |
|------|------|
| `core/` 的 Go 实现约定 | [core 层](../core/) |
| npm 打包、发布与启动器 | [npm 层](../npm/) |
| 宿主插件（DSH 面板迁移与历史状态） | [plugins 层](../plugins/) |
| 子代理派发、取证与恢复 | [子代理](../subagents.md) |
| 全部规范文件的总索引 | [总索引](../index.md) |

目录增删的历史理由留在任务记录。

验证：人工审阅（导航索引，不可机械判定）。
