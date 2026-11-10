# Review ledger

## Findings

### F1 · minor · plugins/dsh/plugin.js:400,432（HEAD 既有，非本 diff 引入）
Evidence: 注释两次引用 `context_key.test.mjs`（"导出供 context_key.test.mjs 回归"、"context_key.test.mjs 覆盖"），但全仓不存在该文件；`normalizeDshSessionId` 的实际测试消费方是本次新增的 volatile-context.test.mjs。
- R1 deferred: 既有陈旧引用，不在本任务 diff 内；建议后续顺手改为指向 volatile-context.test.mjs。不阻塞。

### F2 · minor · plugins/dsh/plugin.js:473-483（contextKeyFor）
Evidence: `contextKeyFor`（显式 id / env / pid 三分支 + 前缀归一）无直接单元测试；volatile-context.test.mjs 的 keyFor 只覆盖显式 id 分支。若未来改动 env/pid 降级分支，无测试变红。
- R1 deferred: contextKeyFor 为既有未改代码，本任务键一致性由「两侧调用同一函数同一入参形态」结构性保证（见 Round 1 核查记录）；建议后续任务导出并直测三分支。不阻塞。

## Rounds

### Round 1 — 2026-11-10
Diff: working tree vs HEAD，限 plugins/dsh/plugin.js + 新增 plugins/dsh/test/volatile-context.test.mjs（.specrune/tasks/11-10-audit-spec-dangling-refs/task.json 与 11-10-goal-step-hardening/task.json 的状态翻转为其他任务内容，父指令明示排除）
Reviewer: specrune-check
Candidate: green

核查记录（对照父指令 6 点）：

1. **diff 范围** ✓：仅 plugin.js（头注释、createVolatileCache、回调注册、waterfall 写缓存）+ 新测试文件。稳定段 sections 注册块除注释措辞外零改动，路径未动（R3）。
2. **回调正确性** ✓：
   - 回调 `contextKeyFor(c?.agent?.session?.id)` 与 waterfall 侧 `contextKeyFor(sessionId)`（`sessionId = context?.agent?.session?.id`，plugin.js:554-563）入参形态逐字一致——同一函数、同一 `agent.session.id` 字符串；refresh 与 assemble 收到的是同一 `assembleContextFor(agent)` 产物（prd Confirmed Facts）。
   - `??`：`map.get` 未命中返回 undefined → 回调回退空串；`set` 对空串删键（plugin.js createVolatileCache），保证 undefined 是唯一未命中形态，无双义。
   - 空串删键双向一致：桥无内容 → `volatileText=""` → `set` 删键 → refresh 渲染空串，不复用旧面包屑（volatile-context.test.mjs:120-122 覆盖）。
3. **waterfall 侧键一致性（重点）** ✓：两处 contextKeyFor 入参同形（显式 id 字符串）。降级路径：两侧同在 session.id 缺失时进 env 分支（同进程 env 不变）或 pid 分支（同进程 pid 不变），键恒一致，不存在回调侧拿 pid、waterfall 侧拿 env 的分叉。多会话隔离由键本身保证（测试 125-136 例覆盖不串台 + 空会话返回空串）。既有「进程级键多会话错绑」降级是原路径，且 waterfall 侧有一次性告警，非本次引入。
4. **测试质量** ✓（符合 R5「最小 spy」许可）：防回归的关键锚点是 83-95 例——对真实 apply 注册出的 provider 断言 `typeof text === "function"`，改回静态串必红；58-75 例演示静态串在 refresh 重读语义下丢失（模拟的 resolveContext `typeof text === "function"` 分支与 DSH 真实实现一致）。97-123/125-136 例用 probe（同款缓存实例 + 同款键推导）等价驱动，因真实闭包缓存只能由 waterfall 监听器写入（需真桥）——probe 的回调表达式与 plugin.js:542 逐字同构，可接受。测试弱点（真实 provider 回调未与真实缓存端到端联动）记入 F2 关联背景，不单列。
5. **复跑** ✓：`node --check plugins/dsh/plugin.js` 通过；`node --test plugins/dsh/test/` 46/46 全绿（含新 5 例）。全仓 plugins:test / npm:test 由主会话已完成（31/3、61/2 环境固有，HEAD 基线同数）。
6. **头注释** ✓：两种姿势（section 覆写存活 / context 必须回调+缓存）与实现及 prd 源码事实一致。

New: F1, F2（均 minor，deferred）
Verified: none（首轮无旧账）
Notes: 本轮未编辑任何代码/spec/任务工件，唯一写入为本 review.md。R6/R7/R8 的全仓与安装链验证依赖主会话记录，本轮未重复执行。

### Verdict — 2026-11-10 (main session)
Verdict: green
Round 1 fresh check green，无 blocker/major；F1（HEAD 既有注释失真）与 F2（contextKeyFor 分支直测）deferred 合理——键一致性由「两侧同函数同入参」结构性保证。R1-R8 全满足（R8 桥回归主会话已验；真实新会话验证留作用户手动项，需先重启 DSH 加载新 plugin.js）。
