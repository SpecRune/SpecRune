# 命名核查记录

> 从 [engineering.md](./engineering.md) 拆出的**纯搬运**（该文件触达注入预算上限）；
> 上游缺陷修复、风险未决项、Go 工程约束与迁移见 req:engineering#go-engineering-constraints。

## 命名核查记录 {#naming-review}

**结论：采用 `SpecRune`。** 三个平台均无冲突——Go 不经过中心化注册表（`go get` 直取 VCS，
proxy 只做缓存），npm 与 crates.io 的 `specrune` 均空闲，GitHub 仅 2 个无关仓库（最高 1★）。
需同步的命名面：Go module 路径与可执行文件名 `specrune`、运行时目录 `.specrune/.state/`、
npm 扩展包名。上游遗留名只保留在 import 的识别面（旧根目录、journal 标记、上游文件/
二进制前缀等），字面量集中在 `internal/specrune/legacyupstream.go`，其余位置不点名。
本工具的协议名与内部命名已全部
specrune、**无兼容层**：`SPECRUNE_*` 环境变量与 `<!-- specrune-hook-injected -->`
哨兵只认新名，读取点不做旧名回退（req:engineering#metadata-rename-contract）；
`hook-serve` 是唯一常驻进程入口
（req:architecture#injection-bridge-process-shape）。

**为何弃用曾用名 `SpecForge`**：GitHub 检索命中 354 个仓库，其中至少 7 个与「AI / 规范驱动
开发」直接同域（最重的 MingYuePop/SpecForge 268★，同为中文 AI 开发工作流，与本项目「中文优先」
定位高度重叠）；npm 侧 `specforge` 及 4 个 scope 包均被占用。该名在赛道内已被通用化、无法独占，
对外发布时会持续「搜不到自己」。crates.io 空闲一项仅作旁证（本项目已不走 Rust）。

**可复用的经验**：在 AI 编程工具赛道，`Spec*` 前缀的好名字基本已被耗尽。备选 `SpecAnvil` /
`SpecKeel` / `SpecVault` / `SpecMill` 当时实测均可用；`anvil` / `kiln` / `cairn` / `runestone` /
`whetstone` / `lodestar` / `quench` / `runeforge` 在三大平台均被大量占用，
`specsmith` / `specloom` / `specweave` / `ruleforge` 的 npm 包名已被占用。

> 2026-10-24：本节原先有 4 个独立小节（最终命名 / 曾用名占用 / 同领域撞名 / 其余备选），
> 四个子锚点实测零引用，压缩成一段。完整的候选表与逐项实测记录在
> `.specrune/tasks/archive/` 的命名核查任务里。
