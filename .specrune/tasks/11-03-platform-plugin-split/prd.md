# platform 拆分：宿主插件独立分发，CLI 收敛为后端

## Goal

把五个宿主适配从 CLI 中拆成各自独立分发的插件包。CLI 只保留平台无关的后端与核心脚手架。
先冻结契约，再按宿主分批迁移。

成功的样子：改一个宿主的插件不需要发 CLI 版本；卸载时插件自己的 `uninstall` 能把文件清干净。

## Confirmed Facts

- 内置适配器 5 个：claude / codex / dsh / opencode / pi（`core/internal/specrune/*_platform_install.go`）。
- `platform` 现在混了两件事：
  - 运行时身份：`DetectPlatform` / `ResolveSession` / `platformFromContextKey`（`platform.go`），每个命令都用。
  - 安装与脚手架：`Platform` 接口 / `Templates` / `StructuredFileSpec` / `HomeManagedFileProvider`（`platform_registry.go`），只有 `init` / `update` / `uninstall` / `platforms` 用。
- 运行时识别 14 个宿主（`platformProjectEnv`），安装只覆盖 5 个。两者不是同一层抽象。
- 注册表在 CLI 里只有 4 个文件、约 10 个调用点：`misc.go` 的勾选与帮助、`lifecycle.go` 的卸载、`init_flow.go` 的重装。
- 五个平台资产都以 `//go:embed` 进二进制，`init` 落盘。因此「Go 文件多」不等于整合深。
- DSH 是唯一写仓库外的平台：机器级中立目录、profile managed 块、pnpm link、链接体检、版本戳。
- DSH 面板 4002 行 JS，随 Go 二进制发布；`panel/lib/index.js` 自己用裸 git 实现 worktree 的 list/create/merge/delete。
- CLI 没有 `worktrees` 子命令，但面板预热会 spawn `specrune worktrees list --json`。该命令不存在，失败被 fire-and-forget 吞掉。
- npm 发布体系已存在：`npm/cli` + 6 个平台包，`npm/stage.mjs` / `npm/publish.mjs`，版本唯一来源是 git tag。
- `update` / `uninstall` / `prune` 依赖清单与 `.template-hashes.json`，以及 `StructuredFileSpec` / `HomeManagedFileProvider` 两条擦除通道。
- 共享技能 `.agents/skills/` 归 `PlatformShared`，不属于任何平台；`platform_registry.md` 明确禁止每平台重复登记。
- 宿主全局能力已核实：OpenCode 读 `~/.config/opencode/plugins/` 与 `opencode.json` 的 `plugin` 数组；Pi 读 `~/.pi/agent/extensions/`，`pi install npm:...` 写用户级 `settings.json`；Claude 有 `~/.claude/` 用户级配置。Codex 现有规范明确不写全局 `config.toml`；DSH 只有机器级 profile。

## 拆分判定

父任务 + 有序子任务。当前只完成契约与试点设计，实施按子任务推进。

| 阶段 | 子任务 | 依赖 |
|---|---|---|
| P0 | 冻结后端契约与版本协商 | 无 |
| P1 | `specrune-opencode`：插件 + 安装器 + e2e | P0 |
| P2 | `specrune-pi`：插件 + `settings.json` 合并 | P0, P1 |
| P3 | `specrune-dsh`：宿主桥与面板迁出，删 Go embed/link/health | P0, P1 |
| P4 | `specrune-claude` / `specrune-codex`：npx 安装器 | P0 |
| P5 | CLI 收敛与弃用窗口收尾 | P1–P4 |

存量认领在每个插件的 P1–P4 内完成（哈希一致才接管）；P5 只做清理与窗口收尾。

## Requirements

1. **稳定后端面**：`hook-serve` / `inject` / `context` / `context compile` / `dispatch` / `task` / `session` / `mem` 的输入输出与 `--json` 载荷写成契约文档，并有 Go 契约测试锁住。
2. **插件包模型**：每个宿主一个包，包含运行时 glue、安装与卸载脚本、agent 定义、测试。安装位置**全局优先**（2026-11-03 裁决）：OpenCode / Pi / Claude 写入宿主用户级目录，DSH 写机器级 profile；Codex 因现有规范保持项目级。claude / codex 形态是 `npx specrune-<host> install|uninstall`。
3. **CLI 不装插件**（2026-11-03 裁决）：`specrune init` 只建 `.specrune/` 核心与 `.agents/skills`；平台旗标与 registry 安装面按阶段下线，不再写任何宿主目录。
4. **清单与卸载**：全局安装器自己记录写入的宿主配置与文件；`specrune uninstall` 只清理核心资产。项目级插件的旧文件由项目内的迁移/诊断命令清理。
5. **共享资产归属**（2026-11-03 裁决）：`.specrune/workflow.md`、spec/task 骨架与 `.agents/skills` 留 CLI `init`；commands 与各宿主 agent 定义随插件包走。
6. **分批迁移**：opencode 试点（最小、最常用），再 pi 与 DSH（最大、依赖 pnpm），最后 claude / codex（需要新安装器形态）。每批自身可合、可回滚。
7. **兼容与升级**（2026-11-03 裁决）：插件与 CLI 的契约改为**协议版本**（`doctor --json` 与帧响应带 `protocol`），插件只检查协议，不检查产品版本。存量项目里 CLI 装过的项目级插件文件由迁移命令清理；旧平台旗标保留一个 minor 的弃用窗口，只打印安装指引。

## 验收标准

- [ ] 契约文档落地：后端命令的输入、输出、错误码与 `--json` 载荷有唯一定义，契约测试覆盖。
- [ ] 试点完成：`specrune-opencode` 装进宿主全局目录，`init --opencode` 只打印安装指引，不再写 `.opencode/`。
- [ ] 改插件不发 CLI：试点宿主的插件代码变更只发插件包，不发 `specrune` 二进制。
- [ ] 卸载可验证：插件自带的 uninstall 能清掉全局配置与文件，dry-run 列出计划。
- [ ] 存量不重复加载：旧项目里的项目级插件文件被迁移命令清理，或由插件检测并告警。

## 交付物

- ADR 与契约文档（合并进 `.specrune/spec/`）
- 后端契约测试与试点插件包
- 迁移脚本与存量认领测试

## Out of Scope

- 不重写 CLI 的 task / session / mem / specs 核心命令。
- 不引入常驻服务、监听端口或鉴权面。
- 不改 `.specrune/` 磁盘格式与任务目录命名。
- 不自建插件市场或分发服务端。
- 不强制所有宿主共用一套安装机制：有包管理器的用宿主插件管理器，没有的用 `npx` 安装器包。

## Open Questions

- ~~Q1：拆分后 `specrune init --<platform>` 还负不负责安装宿主插件？~~ 2026-11-03 裁决：CLI 完全不装，插件由各宿主侧安装。
- ~~Q2：共享资产（`.agents/skills`、commands、workflow 模板）由谁安装？~~ 2026-11-03 裁决：`.agents/skills` 与 workflow 留 CLI `init`；commands 与 agent 定义随插件。
- ~~Q3：claude / codex 没有插件包管理器，它们的安装归谁？~~ 2026-11-03 裁决：独立安装器包（`npx @specrune/<host> install`），与其他插件同一模型。
- ~~Q4：版本兼容窗口怎么定？~~ 2026-11-03 裁决（全局安装后修订）：插件只检查**协议版本**，不检查产品版本；协议跨 major 冻结。
- ~~Q5：存量项目里 CLI 装过的文件怎么处理？~~ 2026-11-03 裁决：项目级旧文件由迁移命令清理；与旧模板一致才自动接管，被改过的保留并告警。
- ~~Q6：插件装在哪？~~ 2026-11-03 裁决：全局优先。OpenCode / Pi / Claude 写宿主用户级目录，DSH 写机器级 profile；Codex 因现有规范保持项目级。

## Coverage

### Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | Goal / Out of Scope / 验收标准 |
| Domain & data | covered | 插件状态文件、目标文件清单、legacy 哈希 |
| Interaction & states | covered | install / uninstall / status / 弃用窗口 |
| Non-functional quality | covered | 原子写、dry-run、离线失败、无 sudo |
| Integration & dependencies | covered | 后端命令面、协议版本、宿主全局目录 |
| Edge cases & failure handling | covered | 半装、重复加载、多宿主、无 Node、registry 不可用 |
| Constraints & trade-offs | covered | 单二进制卖点、Node 依赖、发布矩阵 |
| Completion signals | covered | 五条验收标准 |

### Implicit requirements sweep

| 条目 | 判定 | 处理 |
|---|---|---|
| 崩溃后数据不丢不重 | applied | 安装器先写临时文件再 rename；状态文件最后写，重跑时对账 |
| 敏感/个人数据处理 | not-applying | 插件不接触凭据与用户数据 |
| 权限与可做范围 | applied | 只写本宿主目录与 DSH 领地；不要求 sudo |
| 审计痕迹 | deferred | 暂只保留状态文件（version + 文件哈希），不写操作日志 |
| 失败时用户看到什么 | applied | 退出码 + 明确错误 + 指回 dry-run |
| 谁依赖现有行为 | applied | 现有用户与旧插件；靠弃用窗口与哈希认领承接 |
| 无障碍/本地化/合规 | not-applying | 安装器只输出终端文本 |

## Risks / Anti-goals

- 失败定义 1：拆完后用户仍必须跑 `specrune init --all` 才能用——说明只搬了目录，没解耦。
- 失败定义 2：拆完后 `uninstall` 留下孤儿文件——说明卸载契约没落地。
- 失败定义 3：全局插件与旧项目级插件同时加载，hook 执行两次——说明迁移没清干净。
- 风险：全局安装是机器级副作用，升级与卸载影响所有项目。
- 风险：团队与 CI 的插件版本可能不一致；靠协议版本与 `doctor` 诊断兜底。
- 风险：Codex 仍是项目级，安装模型不统一。
- 风险：打破「单二进制、一条命令」的卖点；claude / codex 用户需要 Node。
- 风险：平台安装测试约 70KB Go，需要改成「打包后 e2e」而不是重写成 TS。
- 风险：发布包从 7 个增长到 12 个以上，版本矩阵与兼容窗口要有人管。
