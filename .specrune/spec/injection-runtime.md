# 注入运行时

## 引导任务的去模板指令 {#bootstrap-instruction-removal}

### 背景 {#bootstrap-instruction-background}

init 铺出的 `.specrune/spec/` 是按项目类型分派的候选模板集（req:scope#what-is-in-scope），引导任务
（00-bootstrap-guidelines）的 prd.md 是执行该任务的 AI 的直接指令。旧文案通篇只讲
「填」：清单为 Fill guidelines / Add code examples，"Spec files to populate" 表格列出
全部模板。照做的 AI 会把不适用的模板也填满——无数据库的项目照样产出一份
database-guidelines.md，且不会想到删文件、同步 index.md。`specrune-spec-bootstrap`
技能虽已有「delete, rename, split, or add files」规则，但那只是装了技能平台的 Step 0
路径；Step 1–3 手工回退路径同样需要这条指令。

### 契约 {#bootstrap-instruction-contract}

引导任务 prd.md 必须包含：

- **显式去模板指令**：模板是候选起点而非契约（starting point, not a contract），
  仓库里没有对应物的模板一律删除（例：无数据库删 backend/database-guidelines.md），
  并说明理由——描述项目不做之事的规范文件会被子代理当成项目事实；
- **index.md 同步要求**：删除或改名文件后更新所在层 index.md 的 Guidelines Index
  表，使其只列真实存在的文件；
- **guides 差异化措辞**：`spec/guides/` 已预填、默认保留，明显不适配才改或删；
- **清单项**：各类型与 monorepo 逐包路径的清单均含一条 Remove templates 项，
  位置在 Fill 与 Add code examples 之间（即建议的执行顺序）。

### 非目标 {#bootstrap-instruction-non-goals}

不改 init 的 spec 铺设集合与 req:scope#what-is-in-scope 的用户领地判据；不改 `specrune-spec-bootstrap`
技能内容（其规则已覆盖，prd 的 Step 0 仍指向它）；join 任务 prd 不涉及填规范，
不加此指令。

### 守护机制 {#bootstrap-instruction-guard}

`initbootstrap_test.go`：各类型与 monorepo 清单项含 Remove 项且与 prd 复选框一一
对应（既有断言延续）；专项测试锁定 prd 含「starting point, not a contract」「Delete
every template」、具体模板文件名与 index.md 同步要求。



---

## OpenCode 逐轮注入的 RPC 接线 {#opencode-rpc-injection}

> **本节标废弃（2026-09-27）**——本节修的「OpenCode 走套接字 JSON-RPC 逐轮接线」
> 随守护进程一起不存在了：OpenCode 现在经**常驻 `specrune hook-serve` 子进程的 stdio
> 桥**注入，与 Pi 完全同构（req:architecture#injection-bridge-process-shape）。**但本节的两条判断仍然有效且必须保留**：
> ① 逐轮注入只能走 `session.context` 的 stable / volatile 二分（契约本体仍有效，
> 只是载体换了）；② **「不是回归」**的判断（见 23.1 末段）——那是花了 `git log --follow`
> 才排除掉的一个错误假设，不能随节一起埋掉。

### 背景 {#rpc-injection-background}

实测发现 OpenCode 插件的逐轮 `context` 钩子调用的是 `context.compile`——那是**子代理派发专用**的方法，要求会话已绑定任务。后果分两种，都实测过：

- **无活跃任务** → 当时的服务端回业务错误「没有活跃任务，无法编译上下文」→ 插件按既有设计静默跳过 → **模型收到零上下文**。
- **有活跃任务** → 注入的是子代理视角的 manifest + 任务产物块；主会话仍拿不到 SESSION CONTEXT（DEVELOPER / PACKAGES / PATHS / GIT STATUS / CURRENT TASK / ACTIVE TASKS / JOURNAL），也**永远拿不到** `[workflow-state:*]` 面包屑。

真正的损害在引导链：`workflow.state` 在 `no_task` 时本来会回一段「若请求像任务样，先 `specrune task create`；否则直接答；不要为了显得忙而编任务」。OpenCode 侧从未收到过这段，于是**恰好在最需要引导的状态下引导为空**。2026-09-27 实录：agent 在 OpenCode 宿主里做一次跨 12 个官方文档页的对比调研，全程未建任务、未加载任何 `specrune-*` 技能，直接交付——根因即此。

Pi 扩展一直是对的：`session.context`（stable / volatile）+ `workflow.state` 走 `hook-serve` 桥（req:injection-chain#injection-pipeline-hard-constraints）。

**不是回归**（**保留，2026-09-27 复核：这条判断与本次退役无关，不可随节埋掉**）：`git log --follow core/internal/trellis/ocplatform/plugin.ts` 只有三次提交（`d2b98cc` 落地 / `fcaadcb` 子代理迁移 / `f80458b` worktree 修复 + 契约校准），`context.compile` 的接线自落地起未变。`f80458b` 修的 worktree 继承断裂症状字面相同（「OpenCode 绑不上 session、注不进上下文」），修完后症状减轻但未消失，本节才暴露真因。**留档的方法论**：症状字面相同不等于同一根因，两个问题叠在同一条链上时，**任何一个单独修好都只会让症状减轻而非消失**（同 req:injection-runtime#shell-ticket-background 末段）——这是排除「回归」假设的唯一办法是去数提交历史，不是靠推理。

### 契约 {#rpc-injection-contract}

逐轮 `context` 钩子只做两件事，与 Pi 的 stable / volatile 二分对齐：

1. `session.context` mode=**stable** → 追加到 `ev.system`。逐字节稳定，前缀缓存安全（req:injection-chain#injection-pipeline-hard-constraints）。
2. `session.context` mode=**volatile** + `workflow.state` → 合成**一条** message 追加到 `ev.messages`。
   - `workflow.state` 需要用户 prompt 判定跳过关键字，但 `context` 钩子不携带 prompt；prompt 文本由 `prompt` 钩子暂存。
   - `Message` 形状实测为 `{ id, role, content: [{type,text}], metadata }`——**字段是 `content`，不是 `parts`**。push 无运行时校验，写错字段不报错但内容不会到达模型，属静默失效。
   - `ev.messages` 的改动只影响当次模型调用，不进持久历史。与 Pi 的 append-only 消息语义不同，但都满足「易变内容不进 system」这一硬约束。
3. **删除 `context.compile` 调用。** 它在 OpenCode 插件里只有这一个用途，而该用途是错的。OpenCode 侧不做子代理派发（本就没有 `ctx.tool.transform` 注册），删除不带来能力损失。
4. 任一子步骤失败都不阻断本轮：沿用既有降级链（微缓存 → 跳过 → 子进程不可用告警），**其对象是 stdio 桥**（req:architecture#bridge-degradation-contract），与宿主运行时无关。
5. 快照语义：逐轮路径默认不落盘；稳定段字节变化时落一份会话快照（`Kind=session`，req:injection-runtime#per-round-session-snapshot）。

### 非目标 {#rpc-injection-non-goals}

- 不改 Pi 侧任何行为（实测正确，本次是照它对齐）。
- 不给 OpenCode 补子代理派发工具。
- 不动 req:injection-chain#injection-pipeline-hard-constraints 的 stable / volatile 二分原则本身。

### 守护机制 {#rpc-injection-guard}

- TS 资产文本断言：插件源码不再出现 `context.compile`。
- `env_contract_test.go` 对内嵌 TS 的 `process.env` 扫描继续通过（本次不新增读取点）。
- 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 必须打印 stable 注入字节数与面包屑状态；无活跃任务时模型可见 `task create` 引导。

---

## shell 票据的 Windows 调用形态 {#windows-shell-ticket}

### 背景 {#shell-ticket-background}

req:injection-runtime#opencode-rpc-injection 修好逐轮注入后，同一条链上暴露出下一个断点：`specrune task start` 在 OpenCode 里**始终走降级模式**——「会话身份不可用；本次未持久化活跃任务指针」，`task current` 恒空。

根因在票据写端正则：

```ts
/\bspecrune\s+task\s+(start|current|finish)\b(?:\s+([^\s;&|]+))?/g
```

它只认裸 `specrune`。而 Windows 上二进制叫 `specrune.exe`，且调用几乎总带相对路径（`& bin\specrune.exe task start <ref>`）。实测四种形态：

| 命令 | 旧正则 |
|---|---|
| `specrune task start 09-27-x` | MATCH |
| `bin\specrune.exe task start 09-27-x` | NO-MATCH |
| `& bin\specrune.exe task current` | NO-MATCH |
| `specrune.exe task finish` | NO-MATCH |

即**票据桥在 Windows 上从未生效过**。原注释写着「带路径前缀也认」，代码没做到——注释是假的。

它与 req:injection-runtime#opencode-rpc-injection 是两个独立缺陷，但症状同表（「OpenCode 绑不上 session」），且 `f80458b` 修的 worktree 缺陷也是同一句症状。三个问题叠在同一条链上，任何一个单独修好都只会让症状减轻而非消失——这正是它被拖到今天的原因。

### 契约 {#shell-ticket-contract}

- 正则改为 `/\b(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?\s+(?:task\s+(start|current|finish)|session\s+(record))\b(?:\s+([^\s;&|]+))?/g`：可选路径前缀 + 可选 `.exe`。
- 边界不可放宽到「命令里出现 specrune 就算」：`\b` 保留，`foo-specrune task start` 之类仍不匹配。
- 票据其余字段与 TTL 不变（req:cli-contract#env-extension-side-notes）。

> **2026-10-13 追加（`10-13-session-record-metadata-wiring`）**：正则的 alternation 增补
> `session record`，Go 侧白名单（`TicketBridgedCommands`，原名 `TaskSessionCommands`）
> 同步增补 `record`，`cmdSessionRecord` 改走 `sessionWithTicket("record", …)`。
>
> **理由**：会话记录 frontmatter 的 `session` / `platform` / `task` 三项全靠会话身份，
> 而 `session record` 此前用 `a.session(flags)`——**结构上读不到票据**。Pi 扩展往 bash
> 命令注入 `TRELLIS_CONTEXT_ID` 故 Pi 上正常，OpenCode 不注入、走票据通道，于是
> 「OpenCode 恒无身份」（实测 65/66 条记录 `session` 为空）。同一个缺口在两个宿主上
> 表现不同，最容易被误读成宿主 bug。
>
> **判据是「这条命令需不需要会话身份」，不是「它属不属于 task」**：名字叫
> `TaskSessionCommands` 时，`record` 加进去会让那个名字变成谎话，故一并改名。

### 顺带发现、未修（留给后续任务） {#shell-ticket-incidental-findings}

`workflow.md` 的六个 `[workflow-state:*]` 块（native 模板）与四个（tdd 模板）都含字面量 `Active task: {task}`，而**渲染侧没有任何 `{task}` 替换逻辑**（`core/internal/trellis/scaffold.go` 的 `DefaultWorkflowMD`、`core/internal/trellis/workflowtemplates.go` 的 `tddWorkflowMD`，安装副本 `.specrune/workflow.md` 的 `planning` / `planning-inline` / `in_progress` / `in_progress-inline` / `completed` / `canceled` 六个块，三处副本共 16 处）。于是逐轮面包屑给模型的是 `Active task: {task}`——一个没被填的模板槽位。两个宿主都受影响（同一 `workflow.state`）。

> **2026-10-05 更正（事实性锚点，编号与结论方向未动）**：本节原写「五个块」与 `core/internal/trellis/scaffold.go` 的 `DefaultWorkflowMD`、`core/internal/trellis/workflowtemplates.go` 的 `tddWorkflowMD`。块数与行号两处都错：native 是 **6 块**（`planning` / `planning-inline` / `in_progress` / `in_progress-inline` / `completed` / `canceled`，多了两个 codex inline 变体），tdd 是 **4 块**（无 inline 变体）；行号全部位移，按 §N 只追加规则**不改编号**——更正事实不是重排。修法与裁决见 req:breadcrumb-task-placeholder#breadcrumb-task-placeholder。
>
> **2026-10-21 再更正**：上段块数已随模板演进变为 native **8** 块（多出 `no_task` / `delegated`）、tdd **6 块**（同样多出这两块）。上段保留为当时的事实。**现行权威数字与计数命令见 req:backend/workflow-templates#workflow-block-counts**——数块必须用行首锚点，不带锚点的 `rg -c` 数的是「含前缀的行数」，不是块数。

不在本任务修的理由：它改的是两个宿主共用的面包屑渲染与三处模板，混进「OpenCode 注入接线」这个 diff 会让变更边界失焦。修法很直接（渲染时用活跃任务引用替换 `{task}`），但应单独走一次任务。

### 守护机制 {#shell-ticket-guard}

`ocplatform` 包文本断言：正则含 `(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?`，且旧形态 `\bspecrune\s+task` 已不存在；另含 `session\s+(record)`（`TestPluginTicketBridgesSessionRecord`，2026-10-13 追加）。

Go 侧行为断言在 `internal/cli`：`session record` 在存在有效票据时必须解析出 contextKey
（`TestCLISessionRecordReadsShellTicket`）。**只有文本断言是不够的**：写端正则认了
`session record` 而 Go 侧白名单没加，两侧各自单测都绿，票据照样读不到——正是
「跨语言边界两侧没有编译期检查」最典型的形态。

TS 正则用 `\b`，Go 的 RE2 不支持，**无法在 Go 侧求值**——所以这条只能是文本断言，行为验证靠 e2e：跑一次 `opencode run`，确认 `.specrune/.runtime/shell-tickets/` 落下以 `opencode_<sessionID>` 命名的文件，且随后的 `task current` 能读回任务。


---

## 逐轮会话快照 {#per-round-session-snapshot}

### 背景 {#round-snapshot-background}

逐轮注入（`session.context` stable / split）此前不落任何快照，req:injection-runtime#rpc-injection-contract 甚至明文禁止。
后果：无子代理派发的 OpenCode 宿主，注入快照恒空，前缀缓存是否失效无从观测——req:injection-chain#injection-snapshot 的
可观测性承诺在逐轮路径上是缺口。本节补上这块：**稳定段字节变化时落一份会话快照**。

### 契约 {#round-snapshot-contract}

- **记录对象**：逐轮注入的**稳定段**（`RenderSessionStable`，req:injection-chain#injection-pipeline-hard-constraints）。仅 `mode ∈ {stable, split}`
  记录；`volatile` 段与其它 mode 不记录。
- **触发时机**：渲染后计算稳定段 `sha256`；与「同一会话上一份会话快照」的 hash 相同则
  **不写盘**，不同才落一份。稳定段通常整会话不变，故写盘低频（每会话基线 + 变化点）。
- **记录位置**：`.specrune/.state/snapshots/`，与子代理快照**共用索引与最近 50 份保留额度**
  （req:injection-chain#injection-snapshot 的存储约定）。`.specrune/.state/` 仍可整目录删除。
- **类型标记**：`SnapshotMeta.Kind`；会话快照为 `"session"`，子代理快照为 `"subagent"`
  （升级前的记录无此字段，按 `subagent` 处理，不重写旧文件）。
- **身份与索引键**：会话快照以 `contextKey` 标识会话；`Latest` 索引键与子代理分命名空间
  （会话键 `session|<contextKey>`，子代理键沿用 `<taskRef>|<agent>`），互不覆盖。
- **内容**：`Block` = 稳定段全文；`Hash` = 稳定段 sha256；`Bytes` = 长度；`TaskRef` / `TaskName`
  取当轮活跃任务（可空）；`Entries` / `Dropped` / `Limits` 空；`Stable = false`——记录本身
  即「相对上一份发生了变化」，语义诚实。
- **两宿主一致**：会话快照在共用的 Go `session.context` 实现里生成，OpenCode（split）与
  Pi（stable）同时获得；宿主 TS 不感知、无改动。
- **best-effort**：落盘失败静默吞掉，绝不改变 `session.context` 的返回，绝不阻塞推理循环
  （req:architecture#bridge-degradation-contract）；不在逐轮热路径写 stderr（变化门失败会每轮重复，避免刷屏）。

### 与既有契约的关系 {#round-snapshot-relation}

- 改写 req:injection-runtime#rpc-injection-contract「逐轮路径不产生注入快照」为「逐轮路径默认不落盘；稳定段字节变化时落一份会话快照」。
- 子代理 `context.compile` 快照语义（req:injection-chain#injection-snapshot / req:injection-chain#subagent-dispatch）不变，仅补 `Kind="subagent"` 标记。
- req:architecture#bridge-non-goals「不改 trellis 领域逻辑」的 carve-out：本节新增的会话快照领域函数属本节授权范围。
- 热路径约束仍受 req:architecture#bridge-budget-tiers 预算（`session.context` 800ms）与 req:architecture#bridge-degradation-contract 降级契约支配：每轮新增一次
  索引读、仅变化时一次原子写，均为小文件，须保持廉价。

### 非目标 {#round-snapshot-non-goals}

- 不改宿主 TS（`ocplatform/plugin.ts` / `piplatform/extension.ts`）。
- 不给 OpenCode 补子代理派发（req:injection-runtime#rpc-injection-non-goals 维持）。
- 不记录 volatile 段；不引入分类保留额度或跨进程文件锁。

### 守护机制 {#round-snapshot-guard}

- `trellis` 包行为测试：同稳定段两次只落一份会话快照，变化后再落一份；`Kind="session"`、
  `Hash`、`Block` 正确，`ListSnapshots` 可见。
- `hook-serve` 往返测试：`session.context mode=stable` 后索引出现 `Kind=session` 条目，
  再调一次条目不增（扩 `TestHookServeRoundTrip` 家族）。
- 既有子代理快照测试（`context_compile_test.go`、`snapshot_test.go`）不回归；
  `plugin_contract_test.go` / `pi_extension_bridge_test.go` 文本断言不出现 `context.compile`。


## 子代理会话的注入口径一致性：workflow-state 不得与全局任务表同块矛盾 {#workflow-state-consistency}

### 问题 {#workflow-state-problem}

OpenCode 插件的逐轮注入按会话自身 ID 取身份键（`ocplatform/plugin.ts` 的
`contextKey: opencode_${ev.sessionID}`），面包屑状态由会话指针推导
（`DeriveWorkflowStatus`：无指针 → no_task）。`task start` 把指针绑在主会话键上，
子代理是宿主派生的独立 session、自己的键下永远无指针，于是每轮收到：

- `Status: no_task` 面包屑，**含「先 task create」引导**；
- 同一块 SESSION CONTEXT 里 `ACTIVE TASKS` / `MY TASKS`（全局口径）却显示任务在册且已派发，
  `GIT STATUS` 显示其本人的实现改动。

两套口径同块并存、互相矛盾。后果不是理论上的——workflow.go 注释记着上游前科：
状态误报后「AI 高高兴兴地去建了第二个任务」。no_task 的建任务引导对在岗子代理是
毒性引导：它恰好站在一个 in_progress 任务里，却被告知「建一个」。

2026-10-02 实录（外部项目任务 10-02-octagram）：子代理如实上报「工作流状态块与实际
不符」，自行核实全局任务表与 git 后继续既定工作、未建重复任务——处置正确，但正确性
依赖模型自觉，机制上每次派发都复现一次同样的仲裁。现状 OpenCode 插件对子代理会话
零特判（无 subagent / parentSession 分支）。

### 契约 {#workflow-state-contract}

- **块内自洽**：任何会话收到的逐轮注入，不得同时出现「本会话无任务」与「全局任务表
  有在册任务且派给本会话开发者」两种口径而无所指。
- **no_task 引导的作用域例外**：建任务引导不得到达在岗子代理——其指令所指任务的
  会话指针存在（无论绑在哪个会话键下）。
- **子代理角色指引**：子代理会话的注入应表明其角色：任务上下文来自 curated prompt
  （req:injection-chain#subagent-dispatch 哨兵块），create/finish 等任务生命周期操作不归它管。
- **主会话语义不变**：req:injection-runtime#opencode-rpc-injection 的修复意图（无任务的主会话仍收到 no_task 引导）与 req:task-lifecycle#task-create-slug-required 的
  `--slug` 示例要求不受本节影响。

### 机制裁决（2026-10-02：采 (b)，候选与依据留档） {#workflow-state-decision}

研究（本任务 `research/00-05`）证实两条候选在 OpenCode 侧均无宿主能力缺口：宿主持久化
`session_v2.parent_id`（opencode.db v2.0.21 第一手实证），插件 SDK `ctx.session.get`
可取 `Session.Info.parentID`，子会话创建时 `parentID` 写死不变。

- **裁决：(b) delegated 中性状态块。** 判定用 parentID（宿主持久化的权威事实，可按
  sessionID 无限缓存；agent 名单会漂移，只配辅助信号）。RPC 增加可选参数标记子代理
  形态：会话无指针 ⇒ 渲染 `delegated`（**替代** no_task，建任务引导到不了子代理）；
  会话有指针 ⇒ 现行为（子代理自己 start 了任务就如实显示）；参数缺省 ⇒ 逐字节现行为。
  判定放 TS 侧不违反 req:injection-chain#injection-pipeline-hard-constraints「TS 侧不含业务逻辑」——TS 只做「parentID 有无」的事实
  判定并显式传参（与传 contextKey 同构），delegated 的语义在 Go/模板侧。
- **(a) 父指针镜像否决留档**：技术上 Go 侧 RPC 零改动（插件换传父键即可），但三条
  方向性缺陷——① `in_progress` 块正文按主会话流程撰写（派发/验证/合并），镜像诱导
  子代理做主会话的活；② 主会话 finish 后父键被删，镜像退化回 no_task，把建任务引导
  还给可能还在收尾的子代理——毒性回归；③ volatile 块 CURRENT TASK 误读。
- **(b) 硬约束：Go 内建兜底文案。** 用户 workflow.md 缺 `[workflow-state:delegated]`
  块时 `BuildBreadcrumb` 落 `genericBreadcrumbBody`（「Refer to workflow.md」对子代理
  零信息）；`.template-hashes.json` 机制使模板迁移只覆盖新装与未改过的存量安装（tdd
  变体写入后哈希条目移除，update 不会补块）——改过 workflow.md 的用户只有内建兜底能
  覆盖。兜底正文即角色宣告的浓缩版，与「上游刻意让降级可见」哲学不冲突。

### 适用面 {#workflow-state-applicability}

OpenCode 插件确认受累，按 req:injection-runtime#workflow-state-decision 修复。pi 侧**不同病**：pi 子会话的逐轮注入整体关闭
（`piplatform/extension.ts` 子会话 `before_agent_start` 返回 undefined），任务上下文
唯一来源是 curated prompt（req:injection-chain#subagent-dispatch）——没有矛盾块，只有静默，无需修复。残留风险
（运输层不触发 session_start 时递归闸门失效）登记为观察项，随 req:subagents#transport-adapter-seam 真机验证跟踪，
不在本节展开。

**DSH 侧第三形态（2026-10-15）**：判定用 `session.header.origin === "subagent" ||
delegationDepth > 0`（宿主 `childSessionMeta` 写入的权威事实，与 OpenCode 的
parentID 同构；模型切换分叉的延续会话无 origin 且 depth 为 0，不受误伤），判定成立
同样传 `role:"subagent"` 走 Go 的 delegated 渲染；与 pi 不同，稳定段与易变段对子代理
照注（git/任务状态对在岗子代理有用），变的只是面包屑角色。实测前症状：research
子代理调查中途被灌「Status: no_task，去 task create」——正是本节裁决要防的毒性引导。
完整契约见 req:subagents#dsh-host-integration。


## 注入链缺陷修复（req:injection-chain#injection-pipeline-hard-constraints / req:injection-chain#injection-snapshot / req:injection-chain#subagent-dispatch / req:architecture#bridge-budget-tiers / req:architecture#bridge-degradation-contract / req:injection-runtime#per-round-session-snapshot 补记） {#injection-defect-fixes}

一次针对注入链的全面复核（逐行读码 + 实测）修掉 11 个缺陷，行为变更集中在本节；
req:injection-chain#injection-pipeline-hard-constraints / req:injection-chain#injection-snapshot / req:injection-chain#subagent-dispatch / req:architecture#bridge-budget-tiers / req:architecture#bridge-degradation-contract / req:injection-runtime#per-round-session-snapshot 的**编号与原文不动**，只在需要时回指本节。

### 逐轮易变段的去重服从**持久化语义**，不服从两宿主的对称（req:injection-chain#injection-pipeline-hard-constraints、req:injection-chain#subagent-dispatch） {#volatile-dedup-persistence}

> **本节 2026-10-03 已更正。** 初版标题是「两条宿主的注入必须对称」，并把
> 「OpenCode 侧无去重」写成缺陷。那是**错的**，且据此引入的 `lastTurn` 去重本身是
> 一个 bug（`10-02-injection-confirmed-defects` W1 引入，`10-03-revert-oc-volatile-dedupe`
> 撤销）。保留本节是为了让那次误判可追溯，**不得**再把「不对称」当缺陷修回去。

逐轮易变段在两宿主上的**写法相同、语义相反**：

| 宿主 | 注入载体 | 是否跨轮留存 | 去重是否正确 |
|---|---|---|---|
| Pi | `before_agent_start` 返回 `{ message }`，append-only 消息 | **进 transcript 历史** | **正确**——历史已有一份，再发是噪声 |
| OpenCode | `session/context` 的 `ev.messages` | **不进持久历史**（只影响当次模型调用） | **禁止去重**——未变不投递 = 该轮丢失易变段与面包屑 |

三处独立证据确立 OpenCode 侧语义：插件 `:20` 与 `injectContext` 内注释的显式声明、
`testdata/e2e/harness.mjs` 每轮构造全新 `ev = { messages: [] }`、
`session.hook("context")` 语义即「每轮注入」。

- **判据（改动注入前先答）**：**这份内容下一轮还在不在？** 在 → 可以去重；不在 →
  去重就是丢信息。后者不是省 token——模型会突然失去 `GIT STATUS`、当前任务与 workflow
  引导，且无任何报错，「注入偶尔不生效」正是最难归因的症状。
- **Pi 侧 `lastTurn` 继续保留**，其键按「会话 + 仓库根」复合（`scopedKey`）。
- **注入哨兵两宿主都要有**。`InjectionSentinel` 标记「以下内容由 specrune 注入」；
  此前只有 Pi 发出，跨宿主约定只对一半宿主成立。**哨兵刻意不加在 `<workflow-state>`
  面包屑上**（沿用 req:injection-runtime#workflow-state-decision 既有裁决：面包屑有自己格式，哨兵会让两处的存在性判定互相干扰）。
- **反向断言**：`TestHostDedupFollowsPersistenceNotSymmetry` 要求 OpenCode 侧**不存在**
  去重代码，且易变段组装到 push 之间不得出现条件分支——挡住「两宿主要对齐」的直觉再次
  把它加回来。该断言经变异验证（加回去重即变红）。

> 教训：「两宿主同构」是**写法**层面的对齐。持久化语义不同时，同一写法在一侧是优化、
> 在另一侧是信息丢失。跨宿主改动必须先确认语义，再对齐写法。

### 熔断必须覆盖「桥卡死」，且成功要清零（req:architecture#bridge-degradation-contract） {#circuit-breaker-covers-bridge}

req:architecture#bridge-degradation-contract 声称熔断防的是「桥卡死」。但超时路径此前不计入熔断，只有 spawn 失败计数——
**恰好漏掉了它声明要防的那一类**。卡死每轮都重试、永不冷却。

- **超时计入失败**：超时是瞬时故障，长驻插件进程里偶发超时会逐轮累积，早晚凑满三次
  把一个健康的桥打进冷却。故**成功路径必须清零连续计数**——否则「连续 3 次」与事实
  相反。真正卡死的桥每轮都超时、无成功可清，三次后照常冷却。
- **告警文案必须说清两类失败**：超时路径桥**已经启动**、只是不回话。文案写「无法启动
  注入桥」会把排障第一步引向错误方向（查 PATH），而超时的排查方向完全不同。

### 会话快照的 stable 是正面事实，不是「没有新快照」（req:injection-runtime#per-round-session-snapshot） {#snapshot-stable-positive-fact}

req:injection-runtime#round-snapshot-contract 原先记「落一份即 Stable=false」，未变时不落盘。结果是：**唯一真正依赖 prompt
前缀缓存的路径，恰恰是唯一无法记录「本次稳定」的路径**，只能靠「有没有新快照」反推。

- 未变时**不新建记录**，只把既有记录就地标 `stable: true`。新建会让 50 份额度被同一份
  内容迅速填满，看板上真正要回答的「哪一轮变了」被标记轮次淹没——那正是变化门要保住的
  信息。
- **就地更新不打乱索引顺序**：既有 ID 只替换条目、不顶到最前。同理，标记轮次若顶到
  最前，时序会被冲成一串标记。
- **淘汰时必须同步清 `Latest`**。残留指针的后果不是报错而是**静默误判**：
  `loadLatestSnapshotMeta` 读不到文件时返回 `(nil, nil)`，调用方据此认定「没有基准」——
  「基准被淘汰」与「首次编译」在返回值上无法区分，稳定性比较于是悄悄从头开始。

### 降级必须说真话（req:injection-chain#injection-snapshot） {#degradation-truthful}

req:injection-chain#injection-snapshot 的差异化承诺是「回答为什么某条规范没被注入」。以下四处让它答不出来或答错：

- **manifest 告警不得丢弃**：`readManifest` 刻意区分「清单不存在」与「读取失败」，
  丢弃返回值等于把两者一起丢进地板。**告警要进 prompt 正文**——stderr 子代理读不到。
- **丢弃原因不得沿用清单声明的 reason**：那是「为什么选中它」，不是「为什么没注入」。
  路径打错时沿用声明理由，会把一次故障显示成「精心挑选」。
- **目录上限截断必须留裁决**：被砍掉的文件既不在 `Entries` 也不在 `Dropped`，读者无从
  区分「目录里只有这么多规范」与「还有，但被上限砍了」。
- **研究导航不是正文裁剪**：`Entries[].kind == "navigation"` 表示入口实际已交付，不能因普通
  正文未预加载而再记 `Dropped` 或逐文件预算警告。研究导航本身因预算遗漏或读取故障时，
  块内汇总须可见；必需说明放不下则编译失败，不能只依赖宿主可能忽略的 warnings 字段。
- **候选按路径去重，且产物身份取并集**：同一份文件被收进来两次会双份注入并双倍计费。
  **去重保留首条时必须并上 `IsArtifact`**——该字段决定单文件上限走 `max_artifact_bytes`
  还是 `max_file_bytes`，丢失它会让大 `prd.md` 被截到一半而条目数、体积断言全绿。

### 稳定段不采集 git（req:injection-chain#injection-pipeline-hard-constraints、req:architecture#bridge-budget-tiers） {#stable-segment-no-git}

`BuildSessionContext` 在构建阶段无条件跑 git，而 `RenderSessionStable` **根本不读 git**
（易变内容禁入稳定段是前缀稳定的前提）。三个 mode 实测同档（~466ms）就是这个原因。

- 新增 `SessionBuildOptions.SkipGit`，**仅当 `mode == "stable"` 且不输出完整 JSON 时**
  开启。JSON 路径要的是给人看的完整快照，缺 git 是**数据错误**而非省时间。
- 实测：stable **466ms → 33ms**（同机 5 次平均），三档分离为 33/457/454。req:architecture#bridge-budget-tiers 的预算
  分档（`session.context` 800ms）继续有效，但不再因白跑 git 而长期贴顶。

### 两条防回归闸门 {#regression-gates}

注入体量会被「没人测就慢慢烂」地长上去，而宿主对注入的截断阈值**不透明且静默**（上游
#154：29–35KB 被截到约 2KB，任务清单与当前任务全部不可见且零报错）。故两条性质用断言
钉住：

- **体量上限 15KB**（split 两段合计）。实测 1338 字节，留约 8 倍余量。阈值取自上游维护者
  的明确要求，不是自拟。
- **稳定段不随易变事实漂移**：只动易变事实（journal 行数）时稳定段必须逐字节不变。比
  「跑两轮比相等」更强——排除了「两轮恰好都没变」这种假绿。

两条均经变异验证会红（把易变内容搬进稳定段 / 往易变段塞 56KB 填充）。

### `delegated` 的两份文案是规格要求，**不得对齐** {#delegated-wording-not-aligned}

复核初稿把 `workflow.go` 的 Go 常量与 `workflow.md` 模板块列为「文案漂移」。**这是误判**：
内建兜底正文**就是**模板块正文的浓缩版，因为 `.template-hashes.json` 机制决定了用户改过
`workflow.md` 之后就永远拿不到模板块（`update` 不覆盖被改过的生成文件），这类用户只有内建
兜底能覆盖。

把两者「对齐成逐字一致」会让改过 `workflow.md` 的用户失去兜底覆盖。同类地，`Depth` 字段
（4 处写入、0 处读取的半实现状态）选择**删除**而非接上排序——真正排序会改变既有注入顺序，
而 `candidate` 不参与序列化，故删除对下游零影响。


---
