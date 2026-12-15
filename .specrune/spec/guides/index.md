# 写作与判断指南 {#guides-index}

本层放**跨模块约定**：怎么写、什么不该写、全仓都成立的纪律，以及两侧共同遵守的边界。
行为契约在 `spec/` 根，实现约定在 `spec/core/`、`spec/npm/`、`spec/plugins/`——同一条约束只
写一处，这里只放**两边都装不下**的东西。

## 文件 {#guides-files}

| 文件 | 覆盖 |
|------|------|
| [cli-command-inventory.md](./cli-command-inventory.md) | 子命令分发、根命令表、help 短路路径与裸调默认值 |
| [skill-docs-package.md](./skill-docs-package.md) | 技能 / 文档 / 包的写作禁令（K1–K11）与判据来源 |
| [quality-guidelines.md](./quality-guidelines.md) | 构建与工具链、发布流水线、静态检查、依赖纪律、注释与分支纪律、规范文件篇幅预算、改行为/改规则时的规范同步 |
| [logging-guidelines.md](./logging-guidelines.md) | 输出目标、静默边界、故障路径的可观测口径 |
| [testing-guidelines.md](./testing-guidelines.md) | 测试纪律、断言点选择、变异验证、跨平台跳过 |
| [agent-plugin-contract.md](./agent-plugin-contract.md) | 插件依赖的后端命令面、`hook-serve` 帧格式、`--json` 稳定字段与协议演进 |
| [platform-registry.md](./platform-registry.md) | 运行时身份留在 CLI、安装归插件：`core/` 与 `plugins/` 的职责边界 |

## 相关去向 {#guides-exits}

| 要查的事 | 去哪里 |
|------|------|
| `core/` 的 Go 实现约定 | [core 层](../core/) |
| npm 打包、发布与启动器 | [npm 层](../npm/) |
| 宿主插件（面板客户端状态） | [plugins 层](../plugins/) |
| 子代理派发、取证与恢复 | [子代理](../subagents.md) |
| 全部规范文件的总索引 | [总索引](../index.md) |

> 2026-11-23：本目录原有 12 份，删掉 7 份通用方法论（测试、故障模式、代码复用、跨层、Karpathy
> 式克制、子代理派发、多代理一致）——模型无需被告知如何思考，而其中**真正属于本仓**的少数几条已经内联进
> 它们真正生效的位置。质量与日志两份当时并进了实现约定层。
>
> 2026-11-26：实现约定层按代码刀口拆成 `core/` / `npm/` / `plugins/`，本层收回那两份，另加
> 测试纪律、插件协议与平台边界。判断依据是本层的定义而不是主题是否「重要」：质量/日志/测试
> 讲的是全仓（含 `npm/`、`plugins/`）都要遵守的纪律，插件协议与平台边界讲的是 `core/` 与
> `plugins/` 共同遵守的谈判结果——塞进任何单层都会让另一半成为「别处」。
