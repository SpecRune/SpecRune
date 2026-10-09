# 01 — OpenCode 侧子代理判定 / 父子关系（RQ1）

结论先行：**子代理判定在 OpenCode 插件面「可行 now」**——权威信号是会话记录的
`parentID`，经 `ctx.session.get({ sessionID })` 取得（插件 ctx 就是服务端 client）；
事件面自身的 `agent` 字段可作辅助信号。逐轮 `context` 钩子事件**不含** parentID，
但插件不需要事件携带它。本机 opencode.db（宿主 v2.0.21）已第一手实证全部关键形状。

## 1. 现状：插件对子代理零特判（确认基线）

- 钩子注册：`core/internal/trellis/ocplatform/plugin.ts:575`（`ctx.session.hook("context", …)`）、
  `:571`（`prompt`）、`:579`（`tool/execute.before`）。
- 身份键：`plugin.ts:399` `contextKey: `opencode_${ev.sessionID}``——子代理是宿主派生的
  独立 session，自己的键下永远无指针 → `no_task`。
- 全文件 grep 无 `subagent` / `parentSession` / `parentID` 分支（PRD 背景条目核实成立）。

## 2. ContextEvent 事件面字段（RQ1-1）

插件自带的类型声明（`plugin.ts:328-335`，作者标注为**实测** v2.0.15 形状）：

```ts
interface ContextEvent {
  sessionID: string;
  agent?: string;      // ← 存在但插件从未使用（injectContext 全程未读 ev.agent）
  system: Array<{ type: string; text: string }>;
  messages?: Array<{ id?; role?; content?: [{type,text}]; metadata? }>;
}
```

- `sessionID` / `system` / `messages` 三者在生产路径已被消费（`:399/:408/:437`），形状可信。
- `agent` 字段：接口声明为可选。官方文档对同族钩子的描述可佐证——`http.request` /
  `experimental.ws.handshake` 钩子「carry the same `sessionID`, `agent`, `model`, and
  `kind`」（https://opencode.ai/v2/docs/build/plugins/ ，Hooks → Native HTTP 节，
  2026-10-02 抓取）。**未证实**：`context` 事件里 `agent` 在子代理会话上的具体取值
  （高概率是子代理名，见 §4 的 db 旁证；一行 `debug()` 日志即可真机确认）。
- **未发现** parentID 类字段在事件面上。issue anomalyco/opencode#30043（请求给
  `session.status` 事件加 parentID）从反面佐证：宿主**事件流**普遍不带 parentID，
  消费者只能靠 `session.created` 自行关联——但这条限制不影响插件（见 §3）。

## 3. SDK 面：parentID 可达（RQ1-2 的决定性证据）

### 3.1 官方文档（https://opencode.ai/v2/docs/build/plugins/ ，2026-10-02 抓取）

- 「The plugin context is essentially an OpenCode server client」——setup 收到的
  `ctx` 具备 client 的全部读写方法。
- Sessions 节明确列出：`ctx.session.get({ sessionID })` 返回 `Session.Info`；
  同页引用 schema `Session.Info`。

### 3.2 Session.Info 形状（双锚点）

- 官方 OpenAPI（https://v2.opencode.ai/api-reference/session/get-session ，2026-10-02 抓取）：
  `Session.Info` 属性含 `parentID`（`type: string`，pattern `^ses`，可选）与 `agent`
  （`type: string`，可选）。
- 源码（anomalyco/opencode，原 sst/opencode，dev 分支
  `packages/opencode/src/session/session.ts`，2026-10-02 抓取）：
  `Info = Schema.Struct({ id, slug, projectID, …, parentID: optional(SessionID), …,
  agent: optional(Schema.String), … })`。

### 3.3 子会话确实带 parentID（宿主行为）

- task 工具源码（anomalyco/opencode dev 分支 `packages/opencode/src/tool/task.ts`，
  2026-10-02 抓取）：子代理会话经 `sessions.create({ parentID: ctx.sessionID, … })`
  创建——父子关联在创建时写死。
- **本机第一手实证（宿主 v2.0.21，2026-10-02）**：直查
  `%USERPROFILE%\.local\share\opencode\opencode.db`（SQLite）：
  - `session_v2` 表列含 `parent_id`（另有 `agent` 列）；
  - 本研究会话 `ses_f048520c0ffePUSaPo1jcPg6fp`（title「验证 §32 机制选型的技术未知」）
    `parent_id = ses_f049d1c78ffeg6IfE2BrUglCjZ`，后者 `parent_id` 为 NULL（主会话）；
  - 同库另有 §32.1 实录的 octagram 实现子代理（`ses_f04bdcc52ffe0UCzH30AlEavux`，
    `agent="specrune-implement"`，有 parent_id），其助手消息推理文本自述
    「ACTIVE TASKS + MY TASKS both confirm …」的同一矛盾。
- **未证实**：v2.0.15（plugin.ts 头注的实测版本）的 `Session.Info` 是否已含
  `parentID`。风险评级低：本机现役 2.0.21 已有，且该字段是 task 工具的创建入参
  （上游早已依赖它管理子会话树）。

### 3.4 第三方旁证（路线可行性）

- gotgenes/opencode-session-context（GitHub，2026-03 起）：插件工具
  `parent_session_messages` 的实现方式原文为「Reads the current session's parentID
  via the SDK」——独立插件已把「插件内经 SDK 取 parentID」跑通。
- 上游 Trellis 系项目（MaShouo/Trellis-BIOS）2026-05 的研究文档观察：子会话事件里
  `input.agent` 为子代理名（trellis-implement 等）。仅作事实性旁证引用（clean-room
  约束针对代码，不引其实现）。

## 4. 旁路评级（若不用 parentID）

| 旁路 | 可靠性 | 依据与风险 |
|---|---|---|
| `ctx.session.get` → `parentID` | **高（推荐）** | 宿主持久化事实，子会话创建后不变 → 插件可按 sessionID **无限缓存**（每会话只付一次 SDK 往返）；缺点：非事件面字段，`session.get` 失败时需降级 |
| `ev.agent` 名单匹配（specrune-implement/check/research + explore/general） | 中 | `.opencode/agents/specrune-{implement,check,research}.md`（本仓库 `mode: subagent`）+ 内置 explore/general；db 消息级 `agent` 字段实证子会话消息带子代理名。风险：名单漂移、用户自定义代理漏判、主会话也可能切到同名 agent |
| 直读 opencode.db / 存储目录 | 低 | 跨版本存储格式无契约（本项目 `internal/mem` 也只把它当 host-native 定位）；插件内嵌 SQLite 读取不可取 |

## 5. 接线形态（给 design 的输入）

```
context 钩子（每轮）
  ① parentKeyCache 有 ev.sessionID → 直接用
  ② 无 → ctx.session.get({ sessionID: ev.sessionID })（一次，容错）
       → info.parentID 存在：记 parentKeyCache.set(sessionID, `opencode_${parentID}`)
       → 失败/无父：按主会话处理（维持现行为，debug 记原因）
  ③ 后续 session.context / workflow.state 的 contextKey 按 design 选定：
     (a) 全部用父键；(b) 保持自身键 + 传角色参数（见 04）
```

- `ctx` 在 setup 闭包内，钩子处理器可直接引用（`plugin.ts:559-583` 的注册结构支持）。
- 失败方向遵循既有「宁漏关不误关」不对称：判不出子代理 = 维持现状（今天的矛盾），
  不会比现在更坏；误判主会话为子代理才是要防的，parentID 判据天然不会误报主会话
  （主会话 `parent_id` 为 NULL，db 实证）。

---

## 附录 A：活体实录（第一手证据）

本研究会话自身即子代理会话。2026-10-02 研究期间，以下注入块**逐轮**到达（每读一次
文件/每轮推理各一次，累计十余次），是 §32.1 病灶的实时复现，也是「每轮复现」论断的
实证。VOLATILE 块原文：

```
========================================
SESSION CONTEXT (VOLATILE)
========================================

## GIT STATUS
Branch: master
Working directory: 1 uncommitted change(s)
…（略，含 research/ 目录未跟踪条目）

## CURRENT TASK
(none)

## ACTIVE TASKS
- 10-02-subagent-breadcrumb-consistency/ (planning) @Jia Sui
Total: 1 active task(s)

## MY TASKS (Assigned to me)
- [P2] 子代理会话的注入口径一致性：workflow-state 与全局任务表自洽 (planning)

## JOURNAL FILE
Active file: .trellis/workspace/Jia Sui/journal-1.md
Line count: 1001 / 2000

========================================

<workflow-state>
Status: no_task
No active task. If this request is task-shaped, start Phase 1 by creating one:
  specrune task create "<title>" --slug <ascii-slug> --description "<what it delivers>"
Otherwise just answer it. Do not invent a task to look busy.
</workflow-state>
```

矛盾点齐全：`CURRENT TASK: (none)`（会话自身口径）+ `<workflow-state>` 的 no_task
建任务引导，与同块 `ACTIVE TASKS` / `MY TASKS`（全局口径，任务在册且派给本人）并存。
STABLE 段（DEVELOPER/PACKAGES/PATHS）同时到达，无会话特异信息。
