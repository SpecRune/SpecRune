# 评估适配器内嵌进 CLI

> **状态：已取消（2026-11-25）。** 用户决定关闭，理由见文末 Open Questions。除 Open Questions 外，本文是立项时的设想与调研记录，不是待办。

## Goal

调研并写出方案：把 5 个宿主适配器资源 go:embed 进单二进制，npm 只保留 specrune 一个 CLI 包，安装收敛为 specrune host install；给出 DSH 是否必须保留 npm 包的结论、installer-core 迁移到 Go 的工作量估算，以及 standalone 渠道能否获得宿主安装能力。

## Confirmed Facts

（2026-11-25 规划调研，均已核对原文）

- 这个设想就是拆分之前的架构。`.specrune/tasks/archive/2026-11/11-03-platform-plugin-split/prd.md:18`：「五个平台资产都以 `//go:embed` 进二进制，`init` 落盘」；`:5` 拆分目标是「CLI 只保留平台无关的后端与核心脚手架」；`:8`「成功的样子：改一个宿主的插件不需要发 CLI 版本」；`:19-20` DSH 面板当时随 Go 二进制发布，`:36` 的 P3「宿主桥与面板迁出，删 Go embed/link/health」，`:38` 的 P5「CLI 收敛与弃用窗口收尾」。把适配器装回二进制，等于放弃「改一个宿主的插件不需要发 CLI 版本」。
- 规范禁止恢复：`.specrune/spec/backend/platform-registry.md:76-85` 列出随 P5 删除、不得在 CLI 里恢复的安装面（`Platform` 接口、`PlatformTemplates`、`StructuredFileSpec`、`init --pi/--opencode/--claude/--codex/--dsh`、`--platform` 等）；`:18-19` 判据「CLI 里出现具体平台名用于「安装/卸载/模板落位」就是越界」；`:123-124`「CLI 的模板集合只应包含 `.specrune/` 与 `.agents/skills`；任何平台落位都是插件安装器的职责」。
- 本任务 Goal 里的 `specrune host install` 与「npm 只保留 specrune 一个 CLI 包」，分别是任务二（`11-25-host-install-command`）和任务三（`11-25-merge-host-packages`）在 2026-11-25 被取消的内容。父任务 `.specrune/tasks/11-25-simplify-install/prd.md` 的 Out of Scope 已写入「不在 Go CLI 内新增宿主安装命令」「不合并、不改名已发布的五个插件包」「不在本任务内重写安装器语言」。
- 工作量量级（按行数）：`npm/cli/lib/installer-core.mjs` 2261 行、`npm/cli/lib/platforms.cjs` 35 行、`plugins/opencode/src/install.mjs` 264 行、`plugins/pi/src/install.mjs` 597 行、`plugins/claude/src/install.mjs` 908 行、`plugins/codex/src/install.mjs` 913 行、`plugins/dsh/src/install.mjs` 1282 行，合计约 6260 行 JS 安装逻辑。嵌入资源本身不大：`plugins/` 已跟踪 111 个文件约 1.43 MB，其中测试 20 个约 0.43 MB、DSH 面板 12 个约 0.45 MB。`core/` 现有唯一的 `go:embed` 先例是 `core/internal/specrune/assets/embed.go:17`（`//go:embed skills/**`）。
- 这些 JS 在没有 Node 的机器上跑不了：要进单二进制，安装逻辑就得重写成 Go；资源文件（agents、commands、skills、面板）可以嵌入后落盘。
- DSH 不只是静态文件：`plugins/dsh/src/install.mjs:514-570` 靠 pnpm link 把中立目录接进 profile 的 `node_modules`，`plugins/dsh/panel/package.json:2-16` 的面板要注入 10 个 `@deepseek-ai/dsh-*` 包。这条链本地无法验证（DSH 本地测试用假 pnpm，见 `.specrune/tasks/archive/2026-11/11-25-merge-host-packages/prd.md`）。
- standalone 渠道装不了宿主插件是真实缺口：插件只能从 npm 获取，没有 Node 的用户用不了（`.specrune/spec/backend/npm-distribution.md` 的包模型一节）。这个缺口已记在父任务的 Open Questions（是否提供原生安装脚本）。

## Requirements

未写：任务在规划阶段取消。

## Acceptance Criteria

未写：任务在规划阶段取消。

## Out of Scope

未写：任务在规划阶段取消。

## Open Questions

- **已决定（2026-11-25）：关闭本任务。** 用户在三个选项（关闭／缩成 standalone 缺口评估／按原样评估含推翻拆分）里选了关闭。理由：
  1. 嵌入是三周前刚被 `11-03-platform-plugin-split` 拆掉的架构，装回去等于放弃「改一个宿主的插件不需要发 CLI 版本」。
  2. `.specrune/spec/backend/platform-registry.md:76-85` 明文禁止在 CLI 里恢复安装面。
  3. 目标里的 `specrune host install` 与「npm 只留一个包」正是任务二、任务三当天取消的内容。
- Goal 里三个问题的最终处置：「installer-core 迁移 Go 的工作量」只到量级（约 6260 行 JS 重写），没有细化；「DSH 是否必须保留 npm 包」与「standalone 能否获得宿主安装能力」没有继续查，因为它们只在推翻拆分的前提下才有意义。
- 没有带走的东西：没有 Node 的用户装不了宿主插件。它留在父任务的 Open Questions（是否提供原生安装脚本），需要时单独立项，不以嵌入为前提。
