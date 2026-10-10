# design — 子代理会话注入口径一致性（delegated 块，裁决 (b)）

## 0. 裁决与边界

§32.3（2026-10-02）：采 (b) delegated 中性状态块；子代理判定 = 宿主 parentID。
修改面：OpenCode 插件（判定 + 传参）、Go（RPC 可选参数、状态常量、内建兜底）、
模板源 ×2（native / tdd）、安装副本 `.trellis/workflow.md`、测试三处。
pi 侧零改动（§32.4 不同病）。fork（52mzd Rust 直读）不消费面包屑（逐轮生成、不落盘），
零影响面。

## 1. 判定（plugin.ts，research/01 §3/§5）

- `ctx.session.get({ sessionID: ev.sessionID })` → `Session.Info.parentID`。
- parentID 非空 ⇒ 子代理会话。按 sessionID 缓存判定结果：宿主持久化、创建后不变，
  每会话只付一次 SDK 往返；缓存丢失只多一次查询，无正确性风险。
- 失败方向不对称（宁漏关不误关）：`session.get` 失败/超时 ⇒ 按主会话处理（= 现状，
  不会比今天更坏）；parentID 判据天然不误报主会话（主会话 parent_id 为 NULL，db 实证）。
- `ev.agent` 只作 debug 观测，不参与判定（名单漂移，research/01 §4）。

## 2. RPC 契约（Go 侧）

- `workflow.state` params 增可选 `role`（取值 `"subagent"`）：
  - 会话无指针 ⇒ 状态 `delegated`，**替代** no_task——R2 的落地点，建任务引导到不了子代理；
  - 会话有指针 ⇒ 现行为（子代理自己 start 了任务就如实显示，语义诚实）；
  - 参数缺省（主会话）⇒ 逐字节现行为（R5，§23/§31 语义锁定）。
- `StatusDelegated = "delegated"` 进 DerivedStatuses（workflow.go:291-300）。
- 面包屑头部天然正确：delegated 无 TaskID，走 `Status: <status>` 分支
  （workflow.go:406-409，research/04 §3 已核）。
- 语义位置：TS 只传事实（§4.3-5「TS 侧不含业务逻辑」合规），delegated 的语义
  （宣告什么、禁什么）在 Go/模板侧。

## 3. delegated 块正文与内建兜底

- 块正文要点（三处同步：native 模板、tdd 模板、安装副本 `.trellis/workflow.md`）：
  宣告「你是子代理会话，任务上下文在 curated prompt（§4.5 哨兵块）」；禁
  create/start/finish/set-status 等任务生命周期操作；异常如实上报主会话，不自行建任务补救。
- **内建兜底**：状态 delegated 且缺块时，用 delegated 专用正文常量替代
  `genericBreadcrumbBody`（workflow.go:348-353 常量区、:390-396 分支特化）。
  兜底正文 = 块正文的浓缩版。依据 research/04：§1 缺块行为链 + §4 模板三条命运
  （新装有 / 未改过 update 后有 / 改过永远没有）——第三类用户只有内建兜底能覆盖。
- workflow.md 文件整体缺失的退化档（纯状态标记，context.go:351-359）同样走内建兜底。
- **no_task 块一字不动**（§31 的 `--slug` 示例在其中：scaffold.go:256、
  workflowtemplates.go:121、.trellis/workflow.md:116）——这是红线。

## 4. volatile 块不动（设计裁量，research/04 §5）

`CURRENT TASK (none)` + `ACTIVE TASKS` 并存由 delegated 面包屑提供「所指」，R1
「无所指才算矛盾」口径已自洽。子会话 volatile 改传父键会引入 (a) 缺陷②的 finish 后
退化面；抑制 volatile 则丢掉 git status 等有用实况。都不做，留作后续增量观察。

## 5. 测试策略（research/05）

- AC1/AC2/AC3 行为回归 = **路径 B**：新建 OpenCode 插件 harness（仿 pi e2e：假 ctx
  mock `session.hook` / `session.get`、假 specrune CLI 说 Content-Length 帧、
  `SPECRUNE_BIN` 指过去 + PATH 隔离；node ≥22.6 type-stripping 加载 plugin.ts；
  Windows 跳过条件同款；不与 pi harness 复用——两份 TS 宿主 API 不同）。用例：
  ① 主会话 start 后的子会话轮——修复前断言矛盾口径（红），修复后断言 delegated
  到达且无 no_task 引导（绿）；② 主会话无任务——no_task 引导 + `--slug` 示例在场
  （R5）；③ `session.get` 失败——降级主会话行为。
- 文本断言追加（plugin_contract_test.go）：`ctx.session.get` 在场、`role` 传参在场、
  no_task 模板源含 `--slug`（R5 防回归）。
- pi 侧：补「子会话 before_agent_start 返回 undefined」断言（research/05 缺口 1，
  假宿主前提齐备，成本极低）。
- Go：role × 指针四象限、内建兜底两档（缺块 / workflow.md 整缺）、role 缺省兼容。

## 6. 权衡与回滚

- 内建兜底 vs 纯模板迁移：多一个常量一个分支，换改过 workflow.md 用户的确定覆盖
  （research/04 §4 决定性）。
- role 参数 vs Go 自行判定：Go 拿不到宿主父子关系，插件是唯一知情者；TS 传事实合规。
- 回滚：步骤化提交，单步 revert 即回现状；无磁盘格式变更（task.json / 快照不动）、
  RPC 只增可选参数、无新常驻面。
