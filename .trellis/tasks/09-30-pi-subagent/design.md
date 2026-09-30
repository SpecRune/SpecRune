# design — 多运输层兼容（GG+NB 双适配器）

> 依据：`research/transport-seam.md`（接缝候选 A–D）、`research/compat-matrix.md`（三包差异）、
> `research/specrune-coupling.md`（依赖面 D1–D19）、`research/pkg-pi-subagents.md`（NB 接缝细节）。
> 已决：MVP=GG+NB 双完整适配器；Lite 与裸装报错引导；`@henryqw` 后续候选。

## 1. 架构与边界

**主缝 = SubagentPort 接口**（transport-seam 候选 A），落在扩展薄壳
`core/internal/trellis/piplatform/extension.ts`（embed 源；`​.pi/extensions/specrune/index.ts`
为落盘呈现，同一文件两处同步改）：

```ts
interface SubagentTransport {
  readonly name: "gotgenes" | "nicobailon";
  detect(): boolean;                       // 接缝存在性探测
  spawn(agentType: string, prompt: string,
        opts: { description?: string }): { id: string };
  wait(id: string, opts: { timeoutMs: number; signal?: AbortSignal;
        onUpdate?: (r: ToolResultUpdate) => void }):
    Promise<{ state: "completed" | "failed" | "aborted" | "timeout";
              result?: string; error?: string }>;
  abort(id: string): boolean;
}
```

- **等待编排归通用层**：现有 `dispatchSubagent`（index.ts:582-676）拆两层——
  订阅/轮询/超时/中止四路收敛的编排是运输无关的；事件通道名、状态词表、record 查询
  下沉进各实现。
- **状态归一**：接口只出口扩展自有四值词表（§4.5 明文）。GG 七值（含 `steered`）与
  NB 的 run 工件 outcome/acceptance 体系都关进实现内部；Lite 式 `turn_limited` 类软失败
  映射为 `failed` 并附 error 说明。
- **不做的接缝**：AgentResolver 缓做（校验文案保留现状）；ChildSessionGate 不动
  （`parentSession` 判据对 GG/NB 的进程内子会话都成立，接口文档写明此前提）；
  ContextCompiler 不是接缝（CLI 进程边界即解耦层）。

## 2. 两个适配器

### GG（现状下沉，行为不变）
- 探测：`globalThis[Symbol.for("@gotgenes/pi-subagents:service")]` 可取且含 spawn 方法。
- spawn/wait/abort：现路径原样——服务 `spawn`（foreground）、事件
  `subagents:completed/failed`、`getRecord` 轮询兜底、`abort`。
- **顺手修复**：终态词表补 `steered`（悬挂缝隙，specrune-coupling §1.3）。
- **实测修正（见 research/gg-service-unpublish-repro.md）**：GG 在任一 in-process
  子会话关停时会 unpublish 共享服务，接缝在本进程内永久失效且无再发布路径。
  因此：①每次派发现查服务，**禁止缓存探测结果**（原「惰性探测+会话内缓存」仅适用于 NB）；
  ②降级文案区分「从未安装」（引导安装）与「服务已被子会话关停撤销」（提示重启 pi
  或改用 NB）两种态。

### NB（新增）
- 探测：`pi.events` 上 `subagents:rpc:v1:ready` 事件（或 emit ping 得 `version:1` 回信）。
  ⚠️ 不能用工具名判别——NB 与 GG 的模型工具同名 `subagent`（compat-matrix §6.3）。
- spawn：RPC `spawn`（**仅异步**，无阻塞式）——前台语义由通用编排的 wait 达成，
  与现有异步等待模型天然吻合，不阻塞主进程。
- wait：`subagent:async-complete`（单数前缀）+ RPC `status` 轮询兜底；
  终态判别读 run 工件 outcome（process-terminal 工件判别成功/失败）。
- abort：RPC `stop`。
- payload 形状差异（DTO 与 GG record 完全不同）全部收进实现。

### 探测与降级（已决行为）
- 派发时惰性探测 + 按会话缓存（扩展加载时 NB ready 事件可能尚未出现，不能只在加载时探）。
- 探测顺序：GG 符号 → NB ready → 都无则报错引导：文案附两条安装命令；
  若检测到 `Agent` 工具注册而无上述接缝，点名「pi-subagents-lite 暂不受支持」。
- 不做内建兜底运输（2026-09-30 用户拍板；v0.1.1 自研路线已否决）。
- 互斥安装假设：探测到哪个用哪个，不尝试同时驱动多家（compat-matrix §6.4）。

## 3. 数据流（不变量）

```
specrune_subagent 调用
  → specrune context compile（CLI 契约不变，含快照/context-key）
  → 探测 Transport（惰性+缓存）
  → transport.spawn → 编排 wait（事件+轮询+超时+中止） → 四值 state
  → tool_result（details.state 形状不变）
```

Go 侧、注入桥、tool_call 身份注入、tool_result isError 映射全部不动
（transport-seam §2 候选 A「不用动」清单）。

## 4. Agent 定义

维持 `.pi/agents/*.md`（三家公共约定，文件名即类型名）。三份 specrune agent 的
frontmatter 收敛为交集字段（扁平 name/description/tools/model/thinking/max_turns + 正文），
保持 Lite 朴素解析器也能读（虽不支持 Lite 运输，定义层不排它）。GG/NB 各自加载与执行
工具约束，SpecRune 只做「校验 + 缺定义报错」。

## 5. 规格改动（实现第一步，改行为先改规格）

- §4.5：pi-subagents 单一裁决段按既有「删除线+日期」模式转墓碑，追加新裁决段
  （GG+NB 双适配 + 探测顺序）。编号不动。
- §3 决策表：追加「子代理」新行。
- **新增节（按 §26 先例取下一可用节号）**：钉住字面量契约——探测顺序、
  `Symbol.for("@gotgenes/pi-subagents:service")`、NB `subagents:rpc:v1:*` 通道名、
  单复数事件名、四值状态词表。D1/D9/D11 裸字面量失联风险由此兜底。
- §4.5 的 research 触发契约为三处消费文案的权威：`promptGuidelines` 若随工具描述
  重写，措辞回对权威（transport-seam §3.2.3）。
- 关联条目微调：§6.1-6、§7 #625/626/627（仅行为变化处，#627 不涉 agent 格式则不动）。

## 6. 权衡与回滚

- 取舍：双实现带来的代码增量 ≈ 一个 NB 适配器（GG 是现状下沉）；换来的头部覆盖
  （18.6 万周下载）与「§4.5 裁决可被下一次裁决替换」的结构收益。
- 回滚点：单文件（extension.ts embed 源 + index.ts 同步）+ 规格段；
  守卫测试断言随实现一起回滚。
- 风险：NB 路径本机验证受限（GG/NB 互斥安装，实装 NB 需临时切换用户级 packages）；
  接缝均在演进（GG 字段只增不改、NB 标榜 v1），守卫断言 + 常量区集中是缓解。
