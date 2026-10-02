# 02 — pi 侧是否同病（RQ2）

结论先行：**pi 不同病**。GG/NB 进程内子会话**收不到任何逐轮注入**（稳定段、易变段、
面包屑全无），任务上下文唯一来源是 §4.5 的 curated prompt——没有「no_task 引导 +
全局任务表」的同块矛盾，只有静默。OpenCode 修完后 pi 无需同批改；§32.4 建议记录
「不同病」并附一条残留风险（见 §4）。

## 1. 递归闸门：子会话逐轮注入被整体关闭

`core/internal/trellis/piplatform/extension.ts`：

- `session_start`（`:1257-1276`）→ `isChildSession(ctx)`（`:961-972`）：读
  `ctx.sessionManager.getHeader()` 的 `parentSession` 字段（`:829` 类型声明），
  非空字符串即判子会话；读失败按主会话处理并告警（「宁漏关不误关」，`:966-970`）。
- 判定为子会话的两件事：① 从活动工具集摘除 `specrune_subagent`（`:1260-1266`）；
  ② 置 `childSession = true`（`:1258`）。
- `before_agent_start`（`:1296-1297`）**第一行** `if (childSession) return undefined`
  ——稳定段（stable）、易变段（volatile）、workflow-state 面包屑三条注入链对子会话
  整体不发生。这就是「零注入」的实现点。
- 逐轮注入的主会话路径（`:1296-1358`）与 OpenCode 插件同构（stable 进结构化 prompt
  段、易变段+面包屑走 append-only 消息），身份键同样取会话自身（`getKey`，`:941-953`
  → `:1064/:1075` 传给桥）——若闸门不关，子会话将收到与 OpenCode 同款的矛盾注入。

## 2. parentSession 检测的实现位置（RQ2-2）

- **TS 侧**：`extension.ts:961-972`（判定）+ `:824-831`（`PiContext.sessionManager.
  getHeader` 类型面）。判据是会话头 `parentSession` 字段——GG/NB 进程内子会话与
  `/fork`、`/clone` 同经 `newSession({parentSession})` 产生（`:37-38` 文件头注释、
  §30.3 接口前提）。
- **Go 侧：没有**。全 `core/` grep `parentSession|ParentSession` 仅命中
  `extension.ts` 与 `harness.mjs`——递归闸门与父子感知完全在 TS 侧，Go 侧会话表
  （`.trellis/.runtime/sessions/`）对父子关系一无所知。pi 子会话若真走到查询，
  身份键形态是 `pi_<childSessionID>`（`getKey` 从事件/ctx 捞 sessionId）。
- §13.3 契约表 `TRELLIS_CONTEXT_ID` 行的「子代理继承后供 parentSession 检测」是
  环境变量闸门时代的历史表述（§4.5 已明说旧闸门随进程内化失效、不保留）；现行
  检测只认会话头字段。回填 §32.4 时不必纠正 §13.3（该行语义仍在），但引用时以
  extension.ts 实现为准。

## 3. 子会话有没有自己的逐轮注入链（RQ2-1/RQ2-3）

- 形式上有：`before_agent_start` 对**每个**会话触发（宿主事件模型），链路与主会话
  共用；实际上没有：闸门第一行就返回 `undefined`。
- 任务上下文不缺位：子代理的 prd/design/规范清单经 `specrune context compile`
  一次性编译进 curated prompt（§4.5 哨兵块），不走逐轮链——所以「零注入」在 pi
  的设计里是**预期行为**，不是缺失。
- e2e 覆盖：`testdata/e2e/harness.mjs:121/:132/:629-633`（用例 16）以
  `childHeader = "parent-xyz"` 模拟子会话，断言 session_start 后 `specrune_subagent`
  被摘除。**未证实**（harness 层面）：`before_agent_start` 在子会话返回 `undefined`
  没有单独断言——若有人日后把 `:1297` 那行删掉，现有 24 条断言不会红（工具摘除
  断言仍在，注入闸门断言缺位）。这是一个便宜的补测点（见 05）。

## 4. 残留风险（§32.4 回填时值得带一句）

闸门正确性依赖「子会话必触发 `session_start` 且 `getHeader` 可读」。若某运输层
（或未来宿主）的子会话触发了 `before_agent_start` 却不触发 `session_start`，
`childSession` 保持缺省 `false` → 子会话拿到完整注入 → **OpenCode 同款病灶在 pi
重现**。守门机制：§30.3 的 `SubagentTransport` 接口前提（「实现必须保证其子会话可被
session_start 的 parentSession 判据识别」）。这是契约前提而非运行时自证——若本任务
之后做统一抽象，值得把「子会话注入判定」也收进运输层接口前提。

## 5. §32.4 回填建议（一句话版）

> pi 侧不同病：GG/NB 进程内子会话经 session_start 的 parentSession 判据被递归闸门
> 识别，`before_agent_start` 首行即返回，稳定段/易变段/面包屑对子会话整体不注入；
> 任务上下文唯一来自 curated prompt（§4.5），不存在 OpenCode 式的 no_task 与全局
> 任务表同块矛盾。残留风险：子会话不触发 session_start 的运输层会令闸门失效重现
> 同病，已由 §30.3 接口前提约束。
