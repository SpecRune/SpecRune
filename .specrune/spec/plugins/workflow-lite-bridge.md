# SpecRune 任务事实出口（`specrune-task` 服务）

> `plugins/dsh/plugin.js` 经 `ctx.provide('specrune-task', …)` 把「这个会话现在在哪个任务」
> 交给同进程的下游消费者。实现是 `plugins/dsh/specrune_task.js`，数据源是会话指针
> `<repo>/.specrune/.runtime/sessions/<key>.json` 的 `current_task`。
>
> 本文是实现契约，不是新数据格式：**不落盘任何副本**（req:plugins/dsh-plugin-conventions#derived-not-persisted），
> **不做解析**（req:plugins/dsh-plugin-conventions#prefer-peer-side）。

## 服务契约 {#service-contract}

```js
ctx.provide('specrune-task', {
  currentTask(sessionId),          // → TaskFact | null（不抛）
  onTaskChange(sessionId, cb),     // → 退订函数；sessionId 传 '*' = 订阅所有会话
  // 服务内部另给本插件用（不对外承诺）：
  subscriberCount(), remember(sessionId, repoRoot), notify(sessionId, task), dispose(),
})
```

`cb` 的签名是 `(task, sessionId)`：具体会话的订阅者与通配订阅者都拿得到会话 id。
通配订阅是给「不知道有哪些会话」的消费者用的（画布就是），它不算某个会话的订阅者，
但计入 `subscriberCount()`——有人订阅才干活。回调可以返回 Promise：本服务只把它的
rejection 记进 debug，不 await——消费者处理的快慢不拖慢注入链（`assemble` 每轮一次）。

`currentTask` 的返回值（`TaskFact`）：

| 字段 | 语义 |
|---|---|
| `taskRef` | 会话指针里的 `current_task`，**原样返回**，不做归一 |
| `taskDir` | 任务目录的绝对路径（只做最小推导，见下） |
| `repoRoot` | 仓库根绝对路径（`assemble` 解析出的那个） |
| `title` | `task.json` 的 `title`；读不到退回目录名 |
| `status` | `task.json` 的 `status` 原值（`planning` / `in_progress` / `completed` / 任意自定义态） |
| `phase` | `status` 的语义映射：`planning→plan`、`in_progress→execute`、`completed→finish`、未知→`plan` |
| `stale` | 指针指向的目录已不存在 |

**`phase` 而不是让消费者映射 `status`**：`status` 是 SpecRune 的概念，它对应哪个阶段是
SpecRune 的语义；消费者只按 `phase` 绘制。`status` 保留给想显示原始状态的界面。

**路径推导只做最小一档**（不在 JS 里复刻 Go 的 `ResolveTaskRef`）：绝对路径直接用；
`tasks/` 开头补 `.specrune/`；裸名字补 `.specrune/tasks/`；其余按仓库根拼。推导不出来时
按 stale 处理，`taskRef` 仍原样交出去。

**归档回退**：`tasks/<task>` 不存在时，扫 `.specrune/tasks/archive/<YYYY-MM>/<task>`
找同名目录——归档后的任务（指针未清空或旧格式仍指向活跃路径）也能拿到真实 `taskDir`。
这是本桥对「最小推导」的唯一例外，只读、不改变 `taskRef` 原样返回的契约。

## `stale` 与「没有任务」必须可区分 {#stale-semantics}

| 情形 | 返回 | 用户该做什么 |
|---|---|---|
| 没有会话指针文件 / `current_task` 为空 | `null` | 建任务或 `task start` |
| 指针指向的目录不存在，且 `tasks/archive/<YYYY-MM>/<task>` 也没有同名目录 | `stale: true` 的 TaskFact | 修指针（或恢复目录） |
| 指针指向的目录不存在，但在 `tasks/archive/<YYYY-MM>/<task>` 找到同名目录 | `stale: false`，`taskDir` 指向归档目录 | 无需处理（归档任务仍可跟随） |
| 目录存在但 `task.json` 读不出 | `stale: false`，`title` 退回目录名 | 修 `task.json` |

任何异常（坏 JSON、权限、路径非法）一律 `null` + debug 日志，**不抛**。消费者的热路径
（每轮 `assemble`）不该因为一个坏文件中断注入。

## 缓存与会话键 {#cache-and-keys}

- **`sessionId → repoRoot` 必须缓存**：`currentTask(sessionId)` 只有会话 id，拿不到 cwd。
  缓存在 `assemble` 时写入（`remember`），上限 **64 条、FIFO**（命中刷新次序），对齐
  `volatileCache` / `lastPrompt` 的规模惯例。没有缓存 = 该会话还没跑过一轮对话 → `null` + debug。
- **会话键与 Go 侧逐字一致**：`contextKeyFor(sessionId)` 产出 `dsh_<归一后的 id>`
  （剥 `session-` 前缀 + `[^A-Za-z0-9._-]` → `_`）。读侧另带旧键回退：主键 miss 时再查
  `dsh_session-<同名>`（与 Go 侧 `readSessionCompat` 同款，只读、不迁移）。
  机器上确有双键残留（`dsh_<uuid>.json` 与 `dsh_session-<uuid>.json` 并存），测试钉住
  「主键优先、旧键回退」。
- **子代理不特殊处理**：子代理 sessionId 独立，指针通常为空 → `null` → 消费者自然不跟随。
  不推断父会话。

## 消费者与依赖方向 {#consumer}

- **SpecRune 只 provide，不 inject**：`export const inject` 恒为 `["systemPrompt"]`，缺下游时
  插件照常激活（req:plugins/dsh-plugin-conventions#optional-integration-zero-impact）。
- **下游自己 inject**：目前是 workflow-lite 的 SpecRune 适配器（该仓 sources 目录的 specrune 适配器
  的 `registerSpecruneFollow`，`ctx.inject(['specrune-task'], …)`），由它决定建不建图、图叫什么、
  怎么推进状态；画布只经 `readonly-graph-source` 注册表看结果，不再直接 inject
  （图来源扩展点在消费者那一侧，见 dsh-workflow-lite 仓库的派生图契约）。服务名带 `specrune-` 命名空间；
  cordis 对同名服务二次 `provide` 会抛错，所以这个名字不能被别的插件占用。
- **服务不承诺步骤进度**：`workflow.md` 的步骤列表与 `--step` 都由消费者自己读
  （`repoRoot` 已给出）。本插件一行解析都不加。

## 零影响与触发 {#zero-impact}

`assemble` 里只有两行：

```js
// 仓库根先记下：纯内存 Map、零文件 IO；不绑订阅者——消费者 inject 晚一步时，
// 这个会话也要能在下一轮立刻拿到任务。
specruneTask.remember(sessionId, root);
if (specruneTask.subscriberCount() > 0) {
  await specruneTask.notify(sessionId, await specruneTask.currentTask(sessionId));
}
```

- **没有消费者 → 零文件 IO**：不读会话指针、不读 `task.json`；只写一个进程内 Map
  （`remember` 的仓库根缓存），供消费者晚 inject 时使用。
- **有消费者 → 每轮一次小文件读**（指针几百字节），并且**每轮都 `notify`、不按签名去重**：
  `phase` 只在任务状态切换时变，同 phase 内的步骤推进（`--step 1.1 → 1.2`）只有消费者每轮
  重读会话事件才看得见。重复的通知是幂等的，消费者自己按状态改动签名决定要不要落动作。
- **通配订阅 `'*'`** 让消费者不必知道会话 id；每个会话的通知各自独立。
- **开关就是下游插件本身**：装了 workflow-lite 就有人订阅；禁用/卸载就没人订阅。本插件不
  另做配置项（req:plugins/dsh-plugin-conventions#optional-integration-zero-impact 的判据 2）。

## 验证 {#verification}

`plugins/dsh/test/specrune-task.test.mjs` 钉住：

- 有任务 / 无任务 / stale 三种返回，以及坏 JSON、坏 `task.json`、缓存未命中都不抛；
- 归档回退：`tasks/<task>` 不存在但 `tasks/archive/<YYYY-MM>/<task>` 存在 → `taskDir` 指向归档目录、`stale: false`；都不存在 → `stale: true`；
- `phase` 映射（含未知状态）；
- 键格式（`session-` 前缀归一、主键优先、双键残留回退旧键）；
- `onTaskChange`：每轮都通知（不按签名去重）、退订生效、任务消失通知 `null`、
  通配订阅 `'*'` 收到所有会话且回调带 sessionId；回调抛错（同步与 async rejection）
  不中断其他订阅者，`dispose` 清空订阅与缓存；
- **没装 workflow-lite 时 `assemble` 零文件读**：子进程里用 `--experimental-test-module-mocks`
  替换 `node:fs` 的 `readFileSync` 计数，跑真实 `apply` + `assemble`，断言 0 次；对照组
  （有订阅者）断言 ≥1 次且拿到 `taskRef`（Node 22.3 以下跳过这两条）；
- `export const inject` 不变（不新增服务）。

## 派生图与实例

它讲的是本仓的消费者怎么算步骤、实例归属怎么判、图来源扩展点长什么样——属于
**dsh-workflow-lite 仓库**的知识，已搬到那边的派生图契约文档，不占本仓的注入预算。

本仓这一侧只需要知道：`specrune-task` 交出去的是**任务事实**（`taskRef` / 阶段 / 状态，
不解析步骤），步骤进度与图怎么画归消费者自己（req:plugins/dsh-plugin-conventions#prefer-peer-side）。
