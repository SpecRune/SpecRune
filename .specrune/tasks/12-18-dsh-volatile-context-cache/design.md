# 设计：时间线归属与 DSH 易变段位置

## 备选方案

| 选项 | 做法 | 否决理由 |
|---|---|---|
| B3 走 messages | 时间线只由宿主作为 user 消息注入，不进 system | 要在 pi / opencode / codex / dsh 四条注入路径各写一遍；codex 的 hook 本身就是每轮 user 上下文，等于同一件事换四种写法 |
| 不注入 | 删除 `## RECENT SESSIONS` | 每轮省 300 字节，但丢掉「上次做到哪」的召回能力，而这是 specrune 相对上游的增强之一 |
| 宿主缓存 stable | 各宿主把稳定段缓存为会话启动快照（pi 现状） | 只修宿主，核心语义不变；但 DSH 与 opencode 每轮重取，且「新会话读取旧时间线」的边界行为要在四家各解释一次 |
| 具名位置放在末尾附近 | DSH 的 order 改用 `getContextOrder("WEB_SURFACE")` | 它只是当前最大具名位置，DSH 新增更靠后的具名位置时会被越过；且「快照末尾」不是 WEB_SURFACE 的语义 |
| 方案 D 配置项 | 宿主可配置注入位置 | 多一个 API 面与一条要同步的配置路径，当前只有一个宿主一个消费者，收益不抵成本 |

## 决策 1：时间线移到 volatile（方案 B1）

选 **B1**：

- 规范硬约束（`injection-chain.md:39-48`）写的是「身份 / 包 / 路径」进稳定段，
  时间线本来就不在列；B1 是让实现回到规范，不是新发明一种结构。
- 每轮 300 字节对 15KB 预算、29 万 token 的会话都可忽略；而它会引起的重算从
  「整段 16 万 token」降到「300 字节 + 其后内容」。
- B3 的收益是零字节，但工程面覆盖四个宿主，且 codex 的 hook 本身就是每轮
  user 上下文，改造等于把同一件事换五种写法。

`RenderSessionText`（default 模式）本来就不含时间线，不受影响。

## 决策 2：时间线在 volatile 段中的位置 = CURRENT TASK 之后、TASKS 之前

volatile 现有顺序是 `GIT STATUS` → `CURRENT TASK` → `TASKS` → 结尾分隔线。
「上次做到哪」与「当前任务」是同一个问题的两半，相邻最顺；`TASKS` 是清单，
放在最后便于 `...N more` 收尾。这个顺序也让 `appendTimelineSection` 的
「无条目整段省略」语义不变。

## 决策 3：DSH 的易变 context 用 `Number.MAX_SAFE_INTEGER`

先记一条与上任分析的偏差：DSH NEXT 的 `ctx.systemPrompt.context()` 不是 system
prompt 段落，而是 user-role 快照（`RuntimeContextProjection` 只在内容变化时追加一条
`<system-reminder>` user 消息）。本会话的会话文件也证实 VOLATILE 在 `user/message`
快照里、STABLE 在 `system/message` 里。所以：
**问题 1（时间线在 system）是确定的破坏源；问题 2 的 order 只决定快照内部顺序。**

仍然改 order，因为（a）作者在 oMLX 上实测把 order 移到末尾后复用率从 0 升到 98.5%，
说明还有一条我们没完全看清的路径（宿主适配层或缓存实现）会把快照并入前缀；
（b）「最易变的内容排在最后」对任何前缀式缓存都只会更好，不会更差。

DSH 的 `CONTEXT_ORDERS` 只有 6 个具名位置，最大是 `WEB_SURFACE:210`
（`dsh-system-prompt/src/index.ts`）。没有名为「末尾」的位置，用
`WEB_SURFACE` 只是碰巧靠后，DSH 将来新增具名位置就会越过它。

`order` 接受任意 finite number 并按升序排列（`comparePromptSections` 用
`a.order - b.order`），`Number.MAX_SAFE_INTEGER` 是所有 finite 位置的上界，
且 `MAX_SAFE_INTEGER - 210` 在双精度下精确。相关约束（注册时非有限数才抛错）
已在 DSH 源码中核实。

注意：该值要写成常量并加注释，说明「必须是快照最后」，否则下一个人看到一串
数字会当成魔法值清理掉。

## 决策 4：测试怎么钉住这两条不变量

- **核心**：把 `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 的
  变化动作从「新增活跃任务」扩到「新增会话记录」。改动前它必须失败（变异
  验证：在旧实现上跑，`stableAfter != stableBefore`），改动后通过。
- **插件**：`volatile-context.test.mjs` 捕获 `apply` 注册出的 context provider，
  断言 `order === Number.MAX_SAFE_INTEGER`，并断言它大于 DSH 全部具名位置
  （测试里复制一份位置值作为参照，不 import DSH 内部模块——插件测试不能依赖
  `app.asar`）。
- 渲染层：`sessionctx_render_test.go` 里四条 stable/volatile 边界用例按新归属
  改断言；`session_add_test.go` 与 `timeline_test.go` 的注入可见性用例改看
  volatile。

## 决策 5：兼容性

`specrune context --mode stable` 的输出会少一段；`--mode split` 的两段会在
时间线上换位置。消费者只有 CLI 与四个宿主插件（analysis.md §八 已核实），
它们都按固定段名读取，不解析顺序。没有持久化格式变化，不需要迁移。

## 不做什么

- 不改 `RenderSessionText` 的逐字输出（`goldenDefaultSessionText` 是上游对齐
  闸门）。
- 不给插件加配置项切换 order（方案 D 留给以后）。
- 不动 `tauri-revive/`。
