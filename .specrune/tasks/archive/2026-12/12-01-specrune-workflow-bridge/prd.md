# SpecRune 与 workflow-lite 对接：工作流实时跟踪可视化

**一句话**：会话进入 SpecRune 任务，workflow-lite 画布**自动**出现一张派生图，按 workflow 步骤显示进度、当前步骤高亮；换任务画布跟着换。图不落盘，打开时现场生成。

**起点**：两边都已同步上游，**没有任何既有对接代码**。本任务是从零设计。

| 仓库 | 版本 | 维护方式 |
|---|---|---|
| SpecRune | `1a7dd2eb` | 本项目维护，`plugins/dsh/` 改动合并上游 |
| dsh-workflow-lite | `5a819f4` (v0.12.1) | 别人的仓库，改动留 fork 开 PR |

## Goal

画布跟着对话走，**而 SpecRune 不碰 workflow-lite 的数据文件、不知道画布长什么样**。

## 定案

- **Q1**：workflow-lite 改动**进 fork 开 PR，不提上游**；改动必须最小（只加不改）
- **Q2**：SpecRune 用 **`ctx.provide('specrune-task')`**，不落盘
- **Q3**：**默认自动**——会话有任何任务就出图。不要指令、不要关键字、不要开关
- **Q4**：**派生图不落盘**——图从任务数据现场生成，不存副本

## 三条硬原则

1. **不改 `core/`（Go）** —— 本任务 diff 里不出现 `core/**/*.go`
2. **尽量改 workflow-lite 端** —— 见 `req:plugins/dsh-plugin-conventions#prefer-peer-side`
3. **可再生数据不落盘** —— 见 `req:plugins/dsh-plugin-conventions#derived-not-persisted`

## 调研结论（决定方案的关键事实）

### workflow-lite 0.12.1

- **不提供任何 cordis 服务**：`ctx.provide(` 零命中，只消费 `tools` / `skills` / `settings` / `connection`
- **唯一对外面是 HTTP RPC**：`/api/<endpoint>`，靠 `connection.fetch` 注册
- **`run/start` 要求传图名** → 走 HTTP 会让 SpecRune 知道图名，越界
- **图存 `~/.dsh/workflow-lite/workflows/<名>.json`**（全局，13 节点 ≈ 9.3KB）
- **`origin.channel`** 已有 `manual` / `session` / 触发器三种来源
- **执行有四条链路**：画布按钮、`run/start` RPC、触发器 `launcher`、工具
- **`workspaceRegistry.list()`** 能枚举所有工作区路径 → 可扫任务目录

### SpecRune

- 插件只 `inject = ["systemPrompt"]`，**从未 `ctx.provide`**（但有这个能力）
- 逐轮注入挂点 `system-prompt/assemble`，天然拿着 `session.id` 与 `repoRoot`
- **注入桥只有两个方法**，返回字段不带任务事实
- 会话指针：`<repo>/.specrune/.runtime/sessions/<contextKey>.json` 的 `current_task`
- **已发现双键残留**：`dsh_<uuid>.json` 与 `dsh_session-<uuid>.json` 并存，键格式必须测试钉住
- **`task rename` 会改 `id`/`name`/目录名，但 `title` 不变**

### DSH 宿主

- **`ctx.sessionQuery.readSession(sessionId)`** 返回完整事件日志，含 `tool/call`（能解析 `--step`）
- **`ctx.workspaceRegistry.list()`** 返回所有工作区（含 `path`）
- Node 26 支持 `zstdDecompress`（会话文件是 zstd 压缩的 jsonl）

## Requirements

1. **SpecRune 提供 `specrune-task` 服务**（`ctx.provide`），暴露 `currentTask(sessionId)` 与 `onTaskChange(sessionId, cb)`
2. 服务返回：`taskRef`（原样）/ `taskDir` / `repoRoot` / `title` / `status` / `phase` / `stale`；无任务返回 `null`，不抛错
3. **`stale` 与「没有任务」必须可区分**
4. **默认自动**：`assemble` 里以 `subscriberCount() === 0` 判断——没有消费者就零 IO
5. **SpecRune 不新增任何 `inject`**：缺 workflow-lite 时插件照常激活
6. **SpecRune 端不做任何解析**：不读 `workflow.md`、不读会话事件、不拼图名
7. **workflow-lite 侧**：`ctx.inject(['specrune-task'])` 消费，自己建图 / 建实例 / 推进状态
8. **派生图不落盘**：`graph/list` 追加、`graph/load` 现场生成、`graph/save`/`delete` 拒绝
9. **文件图零影响**：`workflows/` 的既有路径一行不改
10. **派生图不可执行**：四道防线（save/delete 拒绝、UI 禁用、`run/start` 拒绝、触发器拒绝）
11. **暂停/继续**：画布上，只在派生图出现；暂停 = `agent.cancel`，继续 = 发消息
12. **列表区分两类图**：`source` 字段 + 「按来源」分组

## 验收标准

- [ ] `core/` 与 `upstream/master` 逐字节一致（diff 里不出现 `core/**/*.go`）
- [ ] `currentTask` 三种情形：有任务 / 无任务（`null`）/ 指针指向不存在的目录（`stale: true`）
- [ ] `contextKey` 格式与 Go 侧一致（`session-` 前缀归一），测试钉住（含双键残留场景）
- [ ] SpecRune 插件 `inject` 数组不新增任何服务；缺 workflow-lite 时 `apply` 不抛
- [ ] **没装 workflow-lite 时 `assemble` 零文件读**（spy 断言 `readFileSync` 次数为 0）
- [ ] 会话进任务 → 画布自动出现派生图，步骤节点齐全（真机）
- [ ] 当前步骤精确高亮；三层降级（step → phase → 不标）各自可验
- [ ] 派生图**不落盘**：`workflows/` 下无对应文件；`graph/save` 被拒
- [ ] 文件图**零影响**：自己新建的图照常存盘、可编辑、可执行
- [ ] 派生图**执行被拒**：UI 灰掉、`run/start` 报错、触发器不投递
- [ ] 暂停/继续可用：暂停后 agent 停，继续后接着做（真机）
- [ ] 归档任务仍出现在列表（扫 `archive/`）
- [ ] 列表能区分「我的工作流」与「跟随任务」
- [ ] 图名 = 任务中文标题（清洗后）；标题不变时 `rename` 不重建图
- [ ] SpecRune 端不出现 workflow-lite 数据目录路径，也不出现图名字面量
- [ ] 两侧测试通过（既有失败先列基线，不计入本任务）

## 交付物

- SpecRune：`plugins/dsh/specrune_task.js` + `plugin.js` 接线 + 测试
- workflow-lite（fork）：派生图生成、列表追加、四道防线、暂停/继续 + 测试
- 契约文档：`.specrune/spec/plugins/workflow-lite-bridge.md`

## Out of Scope

- 可视化实时编排（画布改动反向影响对话执行）——下一阶段
- 修改 `core/` 下的 Go 核心
- workflow-lite 改动提上游 PR
- 跨进程/跨语言的消费者
- 手动开关/指令/关键字触发（插件开关即开关）
