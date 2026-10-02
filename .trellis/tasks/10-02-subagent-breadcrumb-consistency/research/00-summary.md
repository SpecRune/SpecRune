# 00 — 裁决矩阵：机制 (a)/(b) × 平台 (opencode/pi)

结论先行：**两条机制在 OpenCode 侧都「可行 now」，pi 侧两条都不必要（不同病）**。
推荐 OpenCode 采 **(b) delegated 中性块**，子代理判定用 **parentID（`ctx.session.get`，按会话缓存）**；
pi 记录「不同病」回填 §32.4。两案都不需要等宿主新能力。

## 裁决矩阵

| 机制 × 平台 | 判定 | 关键依据 |
|---|---|---|
| (a) 父指针镜像 × OpenCode | **可行 now**（无宿主缺口，但不推荐） | parentID 在插件 SDK 面可得（本机 opencode.db v2.0.21 实证 + 官方文档锚点，见 01）。**Go 侧 RPC 零改动**：插件把 `workflow.state` / `session.context` 的 `contextKey` 换成 `opencode_<parentID>` 即可，Go 本来就按任意键查（`cli/hookserve.go:173-188` → `cli/context.go:336-372` → `active.go:1107-1112`）。风险：① `in_progress` 块正文按主会话流程撰写（派发/验证/合并，`scaffold.go:293-297`），镜像给子代理诱导它做主会话的活（§32.3 已列）；② 主会话 finish 后父键文件被删（`active.go:925-934`），镜像退化为 no_task——恰好又把建任务引导还给可能还在收尾的子代理 |
| (a) × pi | 不必要 | pi 子会话**逐轮注入整体关闭**（`piplatform/extension.ts:1297` `if (childSession) return undefined`），本来就没有面包屑可镜像 |
| (b) delegated 块 × OpenCode | **可行 now（推荐）** | 与 (a) 共享同一判定前置，且该前置已满足（见 01）；接缝小：`workflow.state` 加一个可选参数 + 状态常量 + 模板块 + Go 内建兜底文案（见 04）。与 §4.5 curated-context 哲学同构：子代理的任务上下文来自编译产物，不来自指针 |
| (b) × pi | 不必要（不同病，记录即可） | pi 子会话零逐轮注入（稳定段/易变段/面包屑全无），任务上下文唯一来源是 curated prompt——**没有矛盾块，只有静默**。残留风险见 02 |

## 推荐与依据

1. **采 (b)**：(a) 技术上更省（Go 零改动），但把主会话的 in_progress 正文原样投给子代理，与 §32.2「子代理角色指引」的意图相悖——PRD Q1 的倾向（(b)）经查证后维持。
2. **判定机制选 parentID 而非 agent 名单**：parentID 是宿主持久化的权威事实（`session_v2.parent_id` 列，本机 v2.0.21 实证；子会话一经创建不变，插件侧可按 sessionID 无限缓存）；agent 名单会漂移（内置 general/explore + 用户自定义 + 未来版本改名），只配做辅助信号（见 01 的旁路评级表）。
3. **pi 不同病**：§32.4 回填内容建议就写一句「pi 子会话不收逐轮注入（递归闸门关闭 before_agent_start），无此矛盾」，附残留风险一句（见 02）。
4. **留一个 design 层决策**：volatile SESSION CONTEXT 块里 `CURRENT TASK: (none)` 与 `ACTIVE TASKS` 的并存（见 01 附录的活体实录）——(b) 的 delegated 块给矛盾提供了「所指」（角色声明），按 R1 的口径已可自洽；是否进一步对子会话改传父键或抑制 volatile，属 design 裁量，本文档不预设。

## 本文档的证据链

- 活体实录：本任务的研究会话本身就是一个子代理会话，2026-10-02 研究期间**每一轮**都收到
  「`Status: no_task` + 建任务引导」与「`ACTIVE TASKS: 10-02-subagent-breadcrumb-consistency/ (planning) @Jia Sui`」同块并存的注入（全文见 `01-opencode-subagent-detection.md` 附录 A）。PRD「机制上每次派发都复现一次同样的仲裁」在研究者身上逐轮复现。
- opencode.db 直查：本机 `%USERPROFILE%\.local\share\opencode\opencode.db`（宿主 **v2.0.21**）`session_v2` 表含 `parent_id` 列；本研究会话 `ses_f048520c0ffe…` 的 `parent_id` 指向主会话 `ses_f049d1c78ffe…`（后者 `parent_id` 为 null）。库里另有 §32.1 实录的 octagram 实现子代理会话（`ses_f04bdcc52ffe…`，`agent="specrune-implement"`，`parent_id` 指向其主会话），其推理文本自述了同一矛盾。
- 外部锚点：anomalyco/opencode（原 sst/opencode）dev 分支 `packages/opencode/src/tool/task.ts`（`sessions.create({ parentID: ctx.sessionID, … })`）、`packages/opencode/src/session/session.ts`（`Session.Info` 含 `parentID`/`agent`）、v2 官方插件文档（`ctx.session.get` 返回 `Session.Info`）。第三方插件 gotgenes/opencode-session-context 已实证「插件经 SDK 读当前会话 parentID」路线可用。逐条详见 01。

## 分文档索引

- `01-opencode-subagent-detection.md` — RQ1：事件面字段、parentID 可达路径、旁路评级
- `02-pi-subagent-breadcrumb.md` — RQ2：pi 子会话零注入的实证与残留风险
- `03-parent-pointer-seam.md` — RQ3：(a) 的接缝——RPC 形状、finish/stale 语义
- `04-delegated-block-seam.md` — RQ4：(b) 的接缝——缺块兜底行为、要加的每一处
- `05-test-assets.md` — RQ5：现有回归资产盘点与「子代理注入」用例的生长路径
