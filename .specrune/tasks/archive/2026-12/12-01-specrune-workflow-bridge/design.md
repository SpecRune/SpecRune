# 对接方案 · 设计（定稿）

**结论先行**：SpecRune **provide** `specrune-task`（任务事实），workflow-lite **inject** 消费并自己决定建图与跟随。

**三个定案**：
- **Q1**：workflow-lite 的改动**进 fork 开 PR，不提上游**（`xiaoso456/dsh-workflow-lite` 是别人的仓库）
- **Q2**：用 **`ctx.provide`**，不落盘
- **Q3**：**默认自动**——会话有任何任务就建图跟随，不要指令、不要关键字、不要开关

**改动边界**：`core/`（Go）零改动。`plugins/dsh/` 由本项目维护、改动合并进上游。

## 一、为什么是这个方向

### 谁拥有什么

| 数据 | 归属 | 形态 |
|---|---|---|
| 哪个会话在做哪个任务、状态 | **SpecRune** | 会话指针 `<repo>/.specrune/.runtime/sessions/<key>.json` 的 `current_task` |
| 图长什么样、实例什么状态、画布跟随谁 | **workflow-lite** | `~/.dsh/workflow-lite/` 下 `workflows/`、`instances.json` |

判据只有一条：**改对方的数据 = 越界；调对方暴露的面 = 正常**。

### 为什么不是甲（SpecRune 走 HTTP 调 `run/bind`）

调研确认 workflow-lite 唯一的对外面是 HTTP RPC（`/api/<endpoint>`，靠 `connection.fetch` 注册）。不走它的三个理由：

1. **`run/start` 要求传图名** —— SpecRune 就得知道画布怎么命名，越界
2. **依赖 web 服务** —— 没有 `connection` 的 profile 里 RPC 根本不挂
3. **端口与鉴权是隐式契约** —— 对方改前缀就断

### 为什么不是乙（对方 provide 服务、SpecRune 消费）

上一版的做法，也是被废弃的原因：**SpecRune 去 inject 别人的服务**，对方不装就永远等不到，依赖方向反了。

### 为什么不是丁（SpecRune 写文件、对方轮询）

**会造出第二份「当前任务」数据**。`current_task` 已经在会话指针里了，再写一份到 `.specrune/.state/` 就是两份真相源。而且轮询对「进任务」这种瞬间事件必有盲区。

### 选丙的好处

- **依赖方向正**：SpecRune 交数据，workflow-lite 做决定
- **SpecRune 侧零外部依赖**：只 provide，不新增 `inject`
- **跟随决策全在画布**：图叫什么、要几张、绑哪个实例，都是画布自己的事
- **不新增数据**：直接读唯一真相源

## 备选方案

考虑过但否掉的，以及为什么。

### A · SpecRune 走 HTTP RPC 调 `run/bind`

workflow-lite 唯一的对外面是 `/api/<endpoint>`。SpecRune 理论能发请求。

**否**：① `run/start` 要求传图名 → SpecRune 得知道画布命名，越界；② 依赖 web 服务，没 `connection` 的 profile 里 RPC 不挂；③ 端口与鉴权是隐式契约。

### B · workflow-lite provide 服务、SpecRune inject

上一版的做法（已废弃）。

**否**：依赖方向反了——SpecRune 去等别人，对方不装就永远等不到。而且每次同步上游要重加。

### C · SpecRune 写文件、workflow-lite 轮询

**否**：会造出第二份「当前任务」数据。`current_task` 已在会话指针里，再写一份就存在不一致；且轮询对「进任务」这种瞬间事件必有盲区。

### D · 派生图存成文件

实现最简单（直接 `repository.save`）。

**否**：按 `req:plugins/dsh-plugin-conventions#derived-not-persisted`，可推导的数据不存副本。存了要付三笔账——积累（9.3KB/任务只增不减）、漂移（任务改了图没跟上）、孤儿（任务删了图还在，机器上已有实证）。

### E · 派生图不落盘，但 `graph/list` 加 `cwd` 入参

第一版设想。

**否**：画布调 `graph/list` 的三处都传 `{}`，要改 client。改用 `workspaceRegistry.list()` 枚举工作区后，client 一行不用改。

### F · 只防 `run/start`（三道防线）

**否**：执行有四条链路——画布按钮、`run/start`、触发器 `launcher`、工具。触发器走 `SessionPort.send`，不经过 `run/start`，只防一条等于没防。

### G · 派生图可删（加 tombstone 防重建）

**否**：派生图是任务的投影，不是用户的数据。没有文件就没有"删除"这个动作，也就不需要 tombstone。

## 二、定案一：workflow-lite 改动进 fork

`xiaoso456/dsh-workflow-lite` 是别人的仓库。上次失败的根因就是「改了别人的仓库 + 要求同步上游」，这次明确：**改动留 fork，不提上游**。

### fork 维护纪律

- fork 的 `main` 永远等于上游 `main`，**我们的改动只在 feature 分支上**
- 同步上游：`git fetch upstream && git rebase upstream/main`
- **改动必须最小**：只加消费逻辑，不改任何既有函数签名、不动数据格式
- 本地打 tag 标记每次改动的基线

因此实现上：**只在 `src/index.ts` 加一处 `ctx.inject`，逻辑放新文件**；不碰 `store/` 的落盘逻辑，
`rpc/graph.ts` / `rpc/run.ts` 只加派生图分支，派生实例走新增的 `src/host/runs/derived.ts`（内存）。

## 三、定案二：cordis provide

| 维度 | provide | 落盘 |
|---|---|---|
| 数据源 | ✅ 直接读唯一真相源 | ❌ 造第二份，可能不一致 |
| 时机精度 | ✅ 事件驱动，零轮询 | ❌ 轮询周期，瞬间事件有盲区 |
| 落盘契约 | ✅ 无 | ❌ 格式版本、原子写、清理、残留 |
| 跨进程 | ❌ 仅同进程 | ✅ 任何进程可读 |

**当前需求同进程**（两个插件同在 desktop profile 的 `bundles` 里，已核实），跨进程优势用不上，而落盘的三项成本全要付。

### 技术前提（已核实）

- `ctx.provide(name, value)` 在同一个宿主的 cordis Context 上**已验证可用**（workflow-lite 旧版真机跑通过）
- `ctx.inject([name], cb)` 是**可选依赖**：服务出现时执行、消失时回滚
- ⚠️ **SpecRune 插件从未用过 `ctx.provide`**——实施第一步验证，不可用则退回落盘方案

### 接口是通用的，不是为 workflow-lite 定制

`specrune-task` 是 SpecRune 的**通用能力**：任何下游消费者（面板、CLI、别的画布）都能用。不得把 workflow-lite 的命名规则、目录布局写进这个服务。

## 四、触发模型：默认自动

**没有任何开关、指令、关键字。** 判断条件只有一个：**有没有消费者**。

```js
// assemble 里第一句
if (service.subscriberCount() === 0) return;   // 没装 workflow-lite → 零 IO
// 装了 → 有任务就自动建图 + 跟随
```

### 为什么不需要开关

**workflow-lite 插件本身就是开关**：

| 用户想要 | 做法 | SpecRune 侧行为 |
|---|---|---|
| 要画布 | 安装并启用 workflow-lite | 有人订阅 → 自动跟随 |
| 不要画布 | 禁用/卸载 workflow-lite | 无人订阅 → 零 IO |

在 SpecRune 里再叠一个开关是多余的——两处开关状态可能不一致，而插件开关是系统级的、用户本来就会用。

### 两种场景的开销

| 场景 | 行为 | 开销 |
|---|---|---|
| **装了 workflow-lite** | 每轮 assemble 读一次会话指针（几百字节），有订阅者就每轮 notify | 一次小文件读（~0.5ms） |
| **没装** | `subscriberCount() === 0` → 立刻返回 | **零 IO** |

装了之后的读是必要的——要检测任务变化，就得每轮看一次指针。

### 触发条件

**会话有任何任务就建**（`current_task` 非空），不区分 `planning` / `in_progress`。理由：planning 阶段也画出来，用户能提前看到任务长什么样；而且不用解析 status，实现更简单。

## 五、接口契约

```ts
ctx.provide('specrune-task', {
  /** 这个会话现在在哪个任务。没有返回 null，不抛错。 */
  currentTask(sessionId: string): Promise<{
    taskRef: string   // 仓库内相对 POSIX 路径，原样返回，不做归一
    taskDir: string   // 绝对路径，方便对方直接拼产物
    repoRoot: string  // 绝对路径，对方读 workflow.md 用
    title: string     // task.json 的 title，读不到退回目录名
    status: string    // 原始状态：planning / in_progress / completed
    phase: 'plan' | 'execute' | 'finish'   // status 的语义映射，见下
    stale: boolean    // 指针指向的目录已不存在
  } | null>

  /** 订阅任务切换；返回退订函数。`sessionId` 传 `'*'` = 订阅所有会话，回调第二个参数是会话 id。 */
  onTaskChange(
    sessionId: string,
    cb: (task: TaskFact | null, sessionId: string) => void,
  ): () => void
})
```

**服务内部另有三个方法**（不对外，供 SpecRune 插件自己用）：

- `subscriberCount()`：有几个订阅者——`assemble` 据此决定要不要干活
- `remember(sessionId, repoRoot)`：缓存 `sessionId → repoRoot`
- `notify(sessionId, task)`：有订阅者时**每轮**都推（不按签名去重；同 phase 内的步骤推进只有每轮重读才看得见）

### 关键设计点

**0. 为什么给 `phase` 而不只给 `status`**

`status` 是 SpecRune 的概念，它对应哪个 workflow 阶段也是 SpecRune 的语义。让 workflow-lite 自己把 `planning` 映射到「Phase 1」等于把 SpecRune 的内部语义外泄。

所以 SpecRune 直接给出 `phase`：

| `status` | `phase` |
|---|---|
| `planning` | `plan` |
| `in_progress` | `execute` |
| `completed` | `finish` |

`status` 仍保留（画布可能想显示原始状态），但**绘制只用 `phase`**。

**1. `sessionId → repoRoot` 必须缓存**

`currentTask(sessionId)` 只有 sessionId，拿不到 cwd，就不知道是哪个仓库。所以 `assemble` 时把 `sessionId → repoRoot` 记进进程级缓存（上限 64，FIFO，对齐 `volatileCache` 惯例）。

- 缓存没有该会话 → 返回 `null` + debug 日志（会话还没跑过一轮对话，本来也不该有任务）

**2. `stale` 必须如实报**

- 指针为空 → `null`（没有任务）
- 指针指向的目录不存在 → `stale: true`
- 两者对用户意味着完全不同的动作：前者要建任务，后者要修指针

**3. 不在 JS 里复刻 Go 的路径解析**

交出去的 `taskRef` **原样返回**。只有判断 `stale` 需要绝对路径，做最小推导：绝对路径直接用；相对路径 `join(repoRoot, ref)`；以 `tasks/` 开头则先补 `.specrune/`。无法判断时**保守按 stale 处理**。

**4. 不暴露步骤进度——连解析都不做**

「当前在第几步」由 workflow-lite 自己拿：它有 `repoRoot`（本服务给）可以读 `workflow.md` 解析步骤列表，也能 `ctx.inject(['sessionQuery'])` 读会话事件解析 `--step`。

**SpecRune 侧一行解析都不加**——这是 `req:plugins/dsh-plugin-conventions#prefer-peer-side` 的直接应用：能放到对方端的逻辑就放过去，本插件只交数据。

**5. 子代理不特殊处理**

子代理的 sessionId 独立，指针通常为空 → `currentTask` 返回 `null` → 消费者自然不跟随。**不推断父会话**。

**6. `notify` 的触发点**

`assemble` 每轮读指针，**有订阅者时每轮都 notify（不按签名去重）**：`phase` 只在任务状态切换时变，
同 phase 内的步骤推进（`--step 1.1 → 1.2`）只有每轮重读会话事件才看得见。任务变化来自对话里的
命令，所以不会有「对话不活跃导致漏事件」。

**7. 图是静态的，状态是动态的**

- **图定义**（三个节点的结构）只在任务第一次被跟随时建一次
- **当前阶段**通过实例状态（`run_state` 的节点状态）表达，不重建图

这样画布不会因为阶段变化而重建，历史记录也不会丢。

## 六、画什么图：派生图（不落盘）

**一张图一个任务，按 workflow 步骤建节点，当前步骤高亮。图不存盘，打开时现场生成。**

### 两类图并存

| | 文件图（用户建的） | 派生图（SpecRune 任务） |
|---|---|---|
| 来源 | 用户在 workflow-lite 新建 | 会话进入 SpecRune 任务 |
| 存储 | `workflows/<名>.json` | **不存**，现场算 |
| 列表来源 | 扫 `workflows/` 目录 | 扫工作区的 `.specrune/tasks/` + `archive/` |
| 可编辑 | ✅ | ❌ 只读 |
| 可执行 | ✅ | ❌ 禁用 |
| 可删除 | ✅ | 任务删了图就没了 |
| 标记 | 无 | `source: 'specrune'` |

**文件图的代码路径一行不改**，`graph/list` 是「磁盘图 + 派生图」**追加**，不是替换。

### 为什么派生图不落盘

按 `req:plugins/dsh-plugin-conventions#derived-not-persisted`：能从真相源推导的不要存副本。

图里的每一项都可算：

| 图里的内容 | 从哪推导 |
|---|---|
| 步骤节点（1.1 / 1.3 / 2.1 …） | `<repoRoot>/.specrune/workflow.md` 的 `#### N.N 标题` |
| 节点 `prompt` | 模板 + `taskRef` |
| 资源节点（prd / design / implement / review） | 任务目录里的文件 |
| 边 | 步骤顺序 |
| `position` | 按序计算 |
| `settings.outputRoot` | `taskRef` |

存它要付三笔账：**积累**（每任务 9.3KB，只增不减）、**漂移**（任务改了图没跟上）、**孤儿**（任务删了图还在——机器上就躺着一个实证：`specrune-11-30-workflow-interface.json`）。

### 历史图怎么查（含归档）

```
graph/list
  → ctx.workspaceRegistry.list()        // 所有工作区路径
  → 每个工作区扫 .specrune/tasks/ 与 tasks/archive/
  → 每个任务生成一条 WorkflowEntry（source: 'specrune'）
```

- **归档任务在 `archive/` 里，一样扫得到**——「归档后还能看」天然成立，不需要路径兜底
- **任务删了图自然消失**——不存在孤儿
- **跨项目天然隔离**——按工作区分组

### 入口区分（列表里怎么分得清）

`WorkflowEntry` 加两个字段：

```ts
export interface WorkflowEntry {
  // ...现有字段
  /** 图的来源：缺省 = 磁盘上的文件图；'specrune' = 跟随任务生成的派生图。 */
  source?: 'specrune'
  /** 派生图来自哪个工作区（列表分组用；文件图没有）。 */
  workspace?: string
}
```

列表用已有的通用分组机制（`ListSpec` 的 `keep`/`sort`/分组函数）加一个维度：

| 组 | 内容 | 能做的操作 |
|---|---|---|
| **我的工作流** | `source` 缺省 | 全部（编辑/执行/删除/打标签） |
| **跟随任务** | `source === 'specrune'` | 只看（打开看进度） |

行的视觉标记：派生图带一个「跟随」标记，与文件图区分。

### 图名

= 任务中文标题，清洗后：

| 原文 | 处理后 |
|---|---|
| `SpecRune 与 workflow-lite 对接：工作流实时跟踪可视化` | `SpecRune-与-workflow-lite-对接-工作流实时跟踪可视化` |

- 空格与 `<>:"/\|?*` → `-`
- 保留中文（`checkName` 是禁止集）
- 超 64 码点截断
- **冲突时加任务目录名后缀**（不同项目/不同任务同标题）

### 当前步骤怎么确定（三层降级）

| 数据源 | 手段 | 精度 |
|---|---|---|
| 会话事件里的 `--step` | `ctx.inject(['sessionQuery'])` → `readSession()` → 找最后的 `tool/call`，正则 `specrune\s+context.*--mode\s+phase.*--step\s+(\d+(?:\.\d+)?)` | **精确到步骤** |
| `phase` | SpecRune 提供的 `phase` 字段 | 到阶段 |
| 都没有 | 只画不标 | 无高亮 |

- 正则**必须同时要求 `specrune context` 与 `--mode phase`**，否则 `echo "--step 2.1"` 之类会误匹配
- `readSession` **每次通知都调一次**（异步；R1-1 修复后不按 `taskRef`/`phase` 缓存），并以本任务的
  `task start` 为事件边界，读不到边界回 `null`（宁可不标）

## 七、不可执行：四道防线

**跟随图不能执行。** 画布的「执行」按钮会新建会话 + 把计划发进去 + agent 重新开任务执行——正是要防的事。

| 防线 | 位置 | 行为 |
|---|---|---|
| ① 派生图只读 | `graph/save` / `graph/delete` 拒绝 | 没有文件可写/可删 |
| ② UI 禁用 | `useLaunch.ts` 的 `launchBlocked` 加一种原因 | 按钮灰掉，提示「这是跟随 SpecRune 任务的图，请在对话里继续」 |
| ③ host 拒绝 | `run/start` 检查图是否派生图 | 就算绕过 UI 也执行不了 |
| ④ **触发器也拒绝** | `triggers/launcher.ts` 投递前检查 | 触发器走 `SessionPort.send`，**不经 `run/start`**；不检查就会绕过所有防线 |

④ 是最容易漏的一条——触发器是另一条执行链路。

**文件图不受影响**：三道防线只对派生图生效，用户自己建的图照常可执行。

## 八、暂停 / 继续

画布上的按钮，**只在派生图上出现**：

| 按钮 | 动作 | 等同 |
|---|---|---|
| 暂停 | `agent.cancel({ kind: 'user' })` | 用户按停止 |
| 继续 | 发一条消息进会话 | 用户发消息 |

**继续发的消息**：

```
继续。当前任务 <taskRef>，进行到步骤 <step>（<step 标题>）。
```

- 没解析到 step 时降级为：`继续。当前任务 <taskRef>。`
- 以 `user` 来源发进会话；正文末尾注明「（来自工作流画布）」——DSH 的 `MessageSource` 是封闭的
  已知 kind（`user` / `model` / `tool` / `system-prompt`），不新增自定义来源；模型看到的是正文，
  不是 source 元数据（R1-16 的落点）

**为什么不是一句「继续」**：agent 上下文被压缩后可能不知道停在哪。

## 九、生命周期

| 时机 | 行为 |
|---|---|
| 任务 `planning` | 派生图出现，当前步骤按 `phase` 或 step 高亮 |
| 任务 `in_progress` | 同上，进度推进 |
| 任务 `completed` | 实例标记完成；图仍在（可回看） |
| 任务归档 | 任务搬到 `archive/`，图跟着走（扫得到） |
| 任务删除 | 图自然消失（没有文件） |
| 任务 `rename` | **`title` 不变 → 图名不变 → 直接复用**；判断「是否同一张图」用 `title`，**不用 `taskRef`**（rename 会改目录名） |

## 十、用户删了图怎么办

派生图没有文件，删不掉。但用户可以「不想看到这张图」：

- **不提供删除**（派生图是任务的投影，不是用户的数据）
- 想不看 → 结束会话/离开任务，或禁用 workflow-lite 插件

这样也就不需要 tombstone 机制——**没有"删了又被重建"的问题**，因为根本删不了。

## 十一、落地位置与改动量

### SpecRune（本项目维护，改动合并上游）

| 文件 | 动作 | 规模 |
|---|---|---|
| `plugins/dsh/specrune_task.js` | **新增**：服务实现（读指针、判 stale、缓存、订阅、subscriberCount）——**不做任何解析** | ~90 行 |
| `plugins/dsh/plugin.js` | import + `ctx.provide` + assemble 里一段（subscriberCount 判断 → remember → notify） | ~8 行 |
| `plugins/dsh/test/specrune-task.test.mjs` | **新增**测试 | ~110 行 |
| `.specrune/spec/plugins/workflow-lite-bridge.md` | **新增**契约文档 | — |
| `core/**` | **零改动** | 0 |

接线模式照抄仓库既有的 `panel_follow.js`（独立成文件，`plugin.js` 只留一行 import 与一处调用）。

### workflow-lite（fork，改动最小）

| 文件 | 动作 | 规模 |
|---|---|---|
| `src/host/deriveGraph.ts` | **新增**：从任务数据现场生成 `WorkflowDocument`（步骤 + 资源 + 边 + 位置） | ~120 行 |
| `src/host/workflowSteps.ts` | **新增**：解析 `workflow.md` 步骤 + 从会话事件解析 `--step` | ~90 行 |
| `src/host/followTasks.ts` | **新增**：遍历 `workspaceRegistry.list()` → 扫 `tasks/` + `archive/` → 出 `WorkflowEntry[]` | ~90 行 |
| `src/host/specruneTask.ts` | **新增**：消费任务事实、订阅变化、推进实例状态 | ~110 行 |
| `src/host/rpc/graph.ts` | `graph/list` 追加派生图；`graph/load` 动态生成；`graph/save`/`delete` 拒绝 | ~40 行 |
| `src/host/rpc/run.ts` | `run/start` 拒绝派生图 | ~5 行 |
| `src/host/triggers/launcher.ts` | 投递前拒绝派生图（**第四条执行链路**） | ~8 行 |
| `src/shared/types.ts` | `WorkflowEntry` 加 `source` / `workspace` | ~4 行 |
| `src/client/ui/shell/workflowView/useLaunch.ts` | `launchBlocked` 加派生图分支 | ~4 行 |
| `src/client/model/listView.ts` | 加「按来源」分组维度 | ~25 行 |
| `src/client/ui/hub/workflows/WorkflowRow.tsx` | 派生图标记 + 暂停/继续按钮 | ~40 行 |
| `src/client/i18n/*.ts` | 文案 | ~8 行 |
| `src/index.ts` | 加 `ctx.inject(['specrune-task'], …)` | ~5 行 |
| `tests/host/deriveGraph.spec.ts` | 图生成（步骤、资源、边、位置、图名清洗） | ~90 行 |
| `tests/host/workflowSteps.spec.ts` | 步骤解析、step 提取、三层降级 | ~90 行 |
| `tests/host/followTasks.spec.ts` | 扫描任务目录、归档、跨工作区 | ~70 行 |
| `tests/host/specruneTask.spec.ts` | 订阅、实例推进 | ~70 行 |
| `tests/host/graphDerived.spec.ts` | list 追加、load 生成、save/delete 拒绝、run/start 拒绝、触发器拒绝 | ~90 行 |

**不碰** `store/repository.ts` 的既有逻辑（只在 `graph/list` 的 RPC 层追加）；不改任何既有函数签名；文件图的代码路径一行不改。

## 十二、风险

| 风险 | 缓解 |
|---|---|
| **`ctx.provide` 在 SpecRune 的 ctx 上不可用** | 实施第一步验证；不可用则退回落盘方案 |
| `contextKeyFor` 与 Go 侧 `SanitizeKey` 漂移 → 静默读不到 | 复用已有 `normalizeDshSessionId`；**已发现真实双键残留**（`dsh_<uuid>.json` 与 `dsh_session-<uuid>.json` 并存），测试钉住键格式 |
| 路径语义在 JS 里重写会与 Go 的 `ResolveTaskRef` 分叉 | 只做最小推导，交出去的值原样；无法判断时保守 stale |
| 缓存没有该会话 → 静默返回 null | debug 日志 + 契约写明「会话需先跑过一轮对话」 |
| **触发器绕过执行**（第四条链路） | `launcher.ts` 投递前检查派生图；测试钉住 |
| **`rename` 后图重复建** | 判断「同一张图」用 `title` 不用 `taskRef`；`title` 不在 `renameIdentityFields` 里 |
| **`--step` 误匹配**（`echo "--step 2.1"`） | 正则同时要求 `specrune context` 与 `--mode phase` |
| **`workspaceRegistry` 不可用** | 不列派生图（不拿宿主进程的 cwd 冒充会话工作区）；不崩 |
| **`graph/list` 每次扫目录变慢** | 按 mtime 缓存；任务数上百时再优化 |
| 会话事件格式（`tool/call` 的 `data.arguments`）随 DSH 升级变化 | 解析失败只退回 `phase` 级别，不崩；测试用固定样本钉住 |
| `sessionQuery` 服务在部分 profile 不存在 | `ctx.inject` 可选依赖，不在就退回 `phase` |
| 图名冲突（跨项目同标题） | 冲突时加任务目录名后缀 |
| 中文标题超 64 码点 | 截断；截断后仍冲突则加后缀 |
| 装了 workflow-lite 后每轮一次文件读 | 必要成本（要检测变化）；指针文件只有几百字节 |
| fork 改动被上游同步冲掉 | 改动只在 feature 分支、只加不改、每次同步后跑测试 |
| 同名服务二次 provide 会让后一个插件 FAILED | 服务名带 `specrune-` 命名空间 |
| **worktree 清理后路径悬空** | 派生图每次现场生成，路径取自当前 `taskRef`；worktree 删了任务本身也没了，图跟着消失 |

## 十三、上一轮的墓碑（不要重蹈）

1. **不要在 SpecRune 侧拼图名**（`specrune-<名字>`）——图名是画布的文件名
2. **不要直写 `instances.json` / `state.yaml`**——那是人家的数据格式
3. **不要靠改 Go 来过桥**——`core/` 零改动是硬约束
4. **不要假设上游有现成服务**——0.12.1 里 `ctx.provide` 零命中
5. **不要在 JS 里复刻 Go 的路径解析**——会漂移，只做透明传递
6. **不要让 SpecRune inject 对方**——依赖方向反了
7. **不要在 SpecRune 里加开关/指令/关键字**——插件本身就是开关
8. **不要把可推导的图存成文件**——会积累、漂移、成孤儿（机器上就有一个实证）
9. **只防 `run/start` 不够**——执行有四条链路，触发器那条最容易漏
10. **判断「同一张图」别用 `taskRef`**——`rename` 会改目录名，用 `title`
