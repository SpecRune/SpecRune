# 兼容多种 pi subagent 扩展

> 状态：调研完成（Phase 1），待收敛用户决策。调研产出见 `research/`（取证日期 2026-09-30）。

## 目标与价值

pi 生态存在多种互不兼容的 subagent 扩展，用户基数差异悬殊（周下载，2026-09-22~28，
api.npmjs.org）：`pi-subagents`（nicobailon，下称 NB）**185,674**、
`@gotgenes/pi-subagents`（下称 GG）**2,757**、`pi-subagents-lite`（下称 Lite）**545**。
SpecRune 子代理派发目前只认 GG，装 NB 的头部用户被挡在门外。
目标：运输层可插拔，兼容多种常见 subagent 扩展，降低采用门槛。

## 调研结论（证据见 research/*.md）

### 生态面（research/compat-matrix.md、ecosystem-survey.md、pkg-*.md、pi-native-subagents.md）

- **不兼容的根因是接缝三分**：GG=Symbol.for 类型化服务；NB=版本化事件 RPC
  （`subagents:rpc:v1:*`，无简单服务对象）；Lite=**零程序化接缝**（无事件无服务，
  只能降级为「模型直调 `Agent` 工具」）。上游 tintinweb 还有第四种。
- **工具名会撞车**：NB 与 GG 的模型工具都叫 `subagent`（参数还不同：`task` vs `prompt`），
  探测必须看接缝符号/ready 事件，不能看工具名。
- **唯一的公共层是文件约定**：三家都扫 `.pi/agents/*.md` + `~/.pi/agent/agents/*.md`，
  frontmatter 交集（扁平 name/description/tools/model/thinking/max_turns + 正文）三家通吃。
  注意 `.pi/agents/*.md` 是 subagent 扩展的自有约定，不是 pi 原生。
- **pi 宿主（0.99.1）无内建 subagent、无标准化 RFC**，官方只有子进程示例；等原生不是策略。
- 三包同时安装会冲突（同类工具/部件互抢），适配层应按「探测到哪个用哪个」设计。
- 次级候选：`@henryqw/pi-subagent`（周下载 17.9k）未深挖，可作为后续适配对象。

### SpecRune 依赖面（research/specrune-coupling.md、transport-seam.md）

- 对 GG 的耦合集中在扩展薄壳 `.pi/extensions/specrune/index.ts` 三块区域，共 9 类依赖
  （Symbol 键、spawn/getRecord/abort、foreground/description、record 字段、七值状态词表、
  三个事件通道、parentSession 判定、`.pi/agents/*.md` 格式、安装前提）。
- **Go 侧零耦合**：`context compile` 单行 JSON 契约、快照、context-key 均与运输无关；
  「编译—派发两步模型」就是接缝的物理基础。
- 主缝建议：`SubagentPort`（spawn/wait/abort/onProgress）接口，GG/NB 各挂一个实现；
  现有「订阅终态事件 + 轮询兜底」编排是通用逻辑，可直接复用。
- 顺手修：`steered` 是 GG 终态但不在扩展 TERMINAL_STATES 里，事件丢失时轮询会悬挂到超时。
- 历史裁决约束（mem 取证）：v0.1.1 因阻塞主进程事件循环废弃自研 spawn 子进程链路；
  v0.1.2 删除 channel 运行时（零使用，5000+ 行）。「SpecRune 内建运输」是被否决过的路线。

## 方案草案（供 design.md 展开）

Transport 适配层 + 启动时探测：GG 服务符号 → NB `subagents:rpc:v1:ready` →
其余报错引导（提示安装 NB 或 GG）。Agent 定义收敛为三家交集 frontmatter。
规格影响：§4.5 由现行裁决转墓碑，新增节钉住探测顺序与各接缝字面量契约（§N 只追加）。

## 已决事项

- **MVP 支持范围（2026-09-30 用户拍板）**：GG+NB 双完整适配器；Lite 不进本期，
  探测到时明确报错并引导换装 NB/GG；适配层保留扩展位。

## 待用户决策

1. 未探测到任何 subagent 扩展时的行为：报错引导安装（推荐，避免重走 v0.1.1 否决的
   自研路线）还是内建兜底（官方示例的子进程模式）？

## 暂不做（除非反对）

- `@henryqw/pi-subagent`（周下载 17.9k）适配：列入后续候选，不进本期。

## 验收标准（草案，实现前细化）

- 探测顺序按上述实现，GG 与 NB 下 `specrune_subagent` 行为一致（含进度、终态、中止、超时）。
- 状态归一映射含 `steered` 与 NB 的 run 工件体系，无悬挂路径。
- agent 定义在 GG/NB 下均被发现，frontmatter 为三家交集字段。
- 需求规格：§4.5 墓碑化、新节记录接缝契约；`pi_extension_bridge_test.go` 补文本守卫。
