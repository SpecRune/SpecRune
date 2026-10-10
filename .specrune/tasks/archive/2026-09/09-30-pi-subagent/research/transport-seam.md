# 可替换运输层的接缝分析 · §4.5 规格影响 · 多平台对比

前置阅读：`specrune-coupling.md`（依赖面清单 D1–D19 与全链路时序，本文件直接引用其编号）。

---

## 1. 核心结论（先说结论）

1. **运输层耦合全部集中在 pi 扩展薄壳的一个连续区域**（`index.ts` 的 D1–D14，`index.ts:277-306` 接口/常量区 + `index.ts:582-676` 派发 + `index.ts:444-456` 闸门：`SubagentsService` 接口声明、`getSubagentsService`、`dispatchSubagent`、`isChildSession`）。**Go core 侧零耦合**——`context compile` / 快照 / 会话绑定对「子代理怎么跑」完全无感知。这是 v0.1.1「编译—派发两步模型」裁决的结构性收益，抽象接缝应顺着这条已有裂缝切，而不是新开。
2. 最难替换的不是 spawn/wait 的形状，而是**两个隐式契约**：
   - **递归闸门判据**（D14）：`parentSession` 依赖「pi 进程内子会话」这一物理事实。换成任何进程外运输层，子会话头不再有该字段，`isChildSession` 必须换判据——这不是改一行，是换一类证据。
   - **agent 定义的加载归属**（D15–D17）：工具约束（`tools:` front-matter）由 pi-subagents 原生加载。换运输层后「谁来给子代理摘工具/限工具」没有现成答案。
3. **不值得为抽象而抽象的接缝**：`context compile` CLI 已是稳定契约（§4.5 单行 JSON），任何运输层都原样复用；`ContextCompiler` 不需要成为接口，它已经是。
4. 多平台现状：OpenCode **没有**派发工具（规格 §24.1 明确不补）；channel 运行时 **v0.1.2 已整体删除**，其 skill 文档是主仓不入 git 的残留。所以「可替换运输层」今天的唯一真实需求方仍是 Pi——抽象的最小目标是「让 §4.5 的裁决可被下一次裁决替换」，不是「支持 N 个宿主」。

---

## 2. 接缝候选（按切口位置）

### 候选 A：Transport 接口（spawn / wait / abort）——**推荐的主缝**

```ts
// 形状示意（非实现建议）
interface SubagentTransport {
  spawn(agentType: string, prompt: string,
        opts: { description?: string }): { id: string };        // D3/D6/D7
  wait(id: string, opts: { timeoutMs: number; signal?: AbortSignal;
        onUpdate?: (r: PiToolResult) => void }):
    Promise<{ state: "completed"|"failed"|"aborted"|"timeout";
              result?: string; error?: string }>;               // D9/D11/D12
  abort(id: string): boolean;                                   // D5
}
```

- 把 `dispatchSubagent`（`index.ts:582-676`）拆成两层：**等待编排**（订阅/轮询/超时/中止四路收敛，settled 一次性）是运输层无关的通用逻辑；**事件通道名 + record 状态词表 + getRecord** 是 pi-subagents 专属。当前实现把两者揉在一个函数里，抽象时只需把专属部分下沉为 `SubagentsTransport` 的一个实现。
- `state` 四值（completed/failed/aborted/timeout）已经是与 PS 词表解耦的**扩展自有词表**（规格 §4.5 明文），接口返回它即可把 D9 的七值词表关进实现内部——包括 §1.3 指出的 `steered` 悬挂缝隙，可在实现内修复而不动接口。
- 必须动：`index.ts` 派发区域；守卫测试补文本断言（现有 159 行断言零涉及派发区）。
- 不用动：Go 全部；注入桥；`tool_call` 身份注入；`tool_result` 的 isError 映射（消费的是 `details.state`，接口化后形状不变）。

### 候选 B：AgentResolver 接缝（角色名 → 可用性 + 定义）

- 现状：`AGENT_ROLES / normalizeAgent / roleOf / hasDefinition`（`index.ts:494-518`），预判 PS 的加载结果（D15/D16）。接口形状 `resolve(name) → {ok, role} | {error}` 平台无关。
- 但注意：工具约束的**执行者**换不掉。Pi 平台上是 PS 按 front-matter 建子会话时施加；OpenCode 原生 agent 是宿主施加。若抽象，接口只能覆盖「校验 + 报错文案」，管不了执行——把执行职责留给运输层实现是唯一诚实的切法。
- 必须动：校验区几行 + 缺定义报错文案。收益低，**可缓做**。

### 候选 C：ChildSessionGate 接缝（递归闸门）

- 现状：`isChildSession`（`index.ts:444-456`）+ session_start 摘除（`index.ts:686-696`）。判据 D14 是 pi 会话头字段。
- 关键事实：只要运输层仍经 `newSession({parentSession})`（PS、/fork、/clone 共用机制），判据就成立且**不该被接口化**——它是 pi 宿主契约，不是 PS 契约。只有换到进程外运输层时才需要新判据（如环境变量标记、进程树检查），那时「宁漏关不误关」的原则与判定调用点不变，变的只是证据来源。
- 结论：**现在不动**；在 Transport 接口的文档里写明「实现必须保证子会话可被 session_start 识别，或自行承担递归风险」。

### 候选 D：ContextCompiler——**不是接缝**

- `specrune context compile --role --json --context-key [--task]` 是 §4.5 定的机器契约（单行 JSON `{role,task,context,snapshotId}`），CLI 进程边界本身就是解耦层。为它建 TS 接口只加间接层，不加可替换性。维持现状。

### 候选汇总表

| 候选 | 切口 | 换运输层时 | 建议 |
|---|---|---|---|
| A Transport（spawn/wait/abort） | `index.ts:277-306, 582-676` | 接口不变，换实现 | **主缝，做** |
| B AgentResolver | `index.ts:494-518` | 校验可复用，工具执行跟运输层走 | 可缓做 |
| C ChildSessionGate | `index.ts:444-456, 686-696` | 进程内运输层共享现判据；进程外才换证据 | 现在不动，写明前提 |
| D ContextCompiler | `index.ts:941-961` ↔ CLI 契约 | 原样复用 | 不做 |

### 改动面清单（若落地候选 A）

**必须动**：
- `.pi/extensions/specrune/index.ts`（= embed 源 `core/internal/trellis/piplatform/extension.ts`，同一文件两处呈现）：派发区域重排为接口 + PS 实现；D1/D9/D11 三处字面量集中为常量区。
- `core/internal/cli/pi_extension_bridge_test.go`：按既有模式补「Transport 接口存在、字面量未散落」类文本断言。
- 规格 §4.5（见下节）。

**不用动**：
- Go core 全部（`internal/cli/context.go`、`internal/trellis/context.go`、`internal/trellis/snapshot.go`、hook-serve 桥 `internal/cli/hookserve.go`）。
- `.pi/agents/*.md` 三份定义与 embed 源（agent 格式是 PS 约定，但只要运输层仍叫 pi-subagents 就不变）。
- OpenCode 插件（无派发，无涉）。
- 主仓用户 settings 的 packages 列表（部署前提 D19 不变）。

---

## 3. §4.5 规格影响与「§N 只追加」的约束

### 3.1 现行 §4.5 是什么性质

§4.5（`docs/需求规格.md`，worktree 内）不是中性的设计描述，是**裁决记录**：2026-09-26 v0.1.1 裁决「运输层换 pi-subagents 进程内派发」，以「~~删除线~~ → **改写** + 日期」的就地改写模式保留了被替代的旧方案（自研 spawn 链路、守护进程持有生命周期）。同一裁决辐射的关联条目：§3 决策表「子代理」行、§6.1-5/6、§7 #625/626/627、§13.3、§21/§23 相关行、§24.1、§26（排除子代理路径）、§27（快照 Kind）。

### 3.2 「§N 只追加不重排」对这次改动意味着什么

1. **改行为先改规格**：运输层若动，第一步是改 §4.5，不是改代码。§4.5 的编号不变——追加约束的是新节号或节内追加段落，不是把 §4.5 挪位重排。
2. **旧裁决不删**：若新裁决替换 pi-subagents，pi-subagents 方案本身要按既有模式转为墓碑（删除线 + 日期 + 理由），§3 决策表追加新行；已废弃的内容保留编号。§4.5 将累积成三层历史（自研 spawn → pi-subagents → 下一层），节会变长但谱系可查——这是仓库刻意选择的代价。
3. **措辞一致性义务**：§4.5 的「research 触发契约」条款声明自己是三处消费文案的权威（workflow 模板、brainstorm skill、工具 promptGuidelines，「措辞可因载体不同，语义必须一致」）。抽象 Transport 时 `promptGuidelines` 若随工具描述重写，须回对这条权威。
4. **不必动的外围**：§26 的 hook-serve 契约已明确排除子代理路径（「子代理的 context compile 非逐轮，仍走异步 CLI」）——Transport 抽象不触及逐轮注入预算表；§27 快照 Kind 与运输层无关。

### 3.3 换运输层时规格侧的最小改动集（假设性预案）

- §4.5：pi-subagents 段转墓碑，追加新裁决段（新节内小节号或带日期小标题）。
- §3 决策表：追加「子代理」新行。
- §6.1-6、§7 #625/626/627：行为变化处按「删除线 + 改写」微调；#627（工具集由 front-matter 声明）**只在换 agent 格式时才动**。
- 新增节：若引入 Transport 接口作为契约，按 §26 的先例给「扩展—运输层接口」一个独立节号（追加，如 §30），把 D1/D9/D11 类字面量契约钉进去。

---

## 4. 多平台对比结论

| 维度 | Pi（主宿主） | OpenCode | 已删除的 channel |
|---|---|---|---|
| 派发机制 | pi-subagents 进程内子会话（§4.5） | **无**。`​.opencode/plugins/specrune.ts` 只做逐轮注入 + 审计，全文无 `registerTool`、无派发逻辑 | 曾有 `specrune channel` 自有运行时（spawn worker 进程、事件日志、forum） |
| agent 定义 | `.pi/agents/*.md`（PS 自有约定，文件名即类型名） | `.opencode/agents/*.md` 是 **OpenCode 原生**格式（front-matter `mode: subagent`），可经宿主原生 task 机制手动使用，SpecRune 不派发 | 曾有 `.trellis/workflow/agents/`（随 v0.1.2 一并移除，存量孤儿文件需手动删） |
| 递归闸门 | parentSession 会话头字段 | 不需要（无派发） | 曾靠进程隔离/环境变量（已随链路删除失效） |
| 规格态度 | §4.5 深度集成 | §24.1 明确「不给 OpenCode 补子代理派发工具」 | §6.1-10 墓碑：spawn 场景由 pi-subagents 承接，`subagent.event` 已无生产者 |

三点判断：

1. **OpenCode 无等价物**是 v0.1.x 的显式裁决而非缺口（§24.1，含「context.compile 被插件逐轮误用」的根因复盘）。若未来给 OpenCode 补派发，接缝 A 的 Transport 接口是唯一合理挂点——OpenCode 原生 agent（mode: subagent）可作为一个 Transport 实现，Go 侧与 `context compile` 契约原样复用。**这是接缝 A 唯一可预见的第二消费者**，也是它相对「直接内联 PS 调用」的全部增量价值。
2. **channel 是被替代者，不是并存选项**。主仓 `.agents/skills/specrune-channel/SKILL.md`（不入 git）仍描述 `specrune channel list/spawn/forum` 等命令，但 worktree 的 Go 代码已无 channel 子命令（`internal/cli/cli.go`、`cmd/specrune/main.go` 零匹配），二进制里跑这些命令只会报未知命令。它是 v0.1.2 删除后在磁盘上的残留文档，不构成第四条运输路径；调研结论仅此，不建议在本任务顺手清理（不属于本任务范围）。
3. **Go 侧的「subagent」字样全部与运输无关**：`internal/console/console.go:355-358` `/api/subagents` 恒返回空集（兼容壳）；`internal/trellis/store.go:158-186` `SubagentConfigDirs/HasSubagentPlatform` 只判断「装没装平台目录」；`internal/mem/platform_zcode.go:22-38` 排除第三方平台的子代理会话记录。Transport 抽象不需要触碰 Go 侧任何一行——规格 §4.5 两步模型当初就是为了把这个自由度留在 TS 薄壳里。

---

## 5. 遗留风险备忘（与接缝决策相关）

- **字面量失联风险**（D1/D9/D11）：Symbol 键、状态词表、事件通道名在扩展里都是裸字符串，PS 升级改名只会静默失联（服务取不到 → 走「未安装」降级文案，尚有兜底；事件名变了 → 事件路径死、轮询路径活，半失效更难察觉）。抽象为常量区 + 守卫断言的收益真实存在。
- **steered 悬挂**（见 coupling 文档 §1.3）：事件丢失 + 纯轮询时等待悬挂到 timeout。属于实现缝隙而非设计错误，Transport 化时顺手修（把终态词表收进实现并覆盖全部终态）。
- **claim 语义未用**：扩展用 `spawn` + 自管等待而非 PS 的 `spawnAndWait`（其内部会 `record.claim()` 抑制广播）。当前靠 `foreground:true` 达成类似效果；Transport 接口若未来接第二个实现，应在接口注释里写明「完成通知由实现方收敛，不得重复打扰父会话」。
