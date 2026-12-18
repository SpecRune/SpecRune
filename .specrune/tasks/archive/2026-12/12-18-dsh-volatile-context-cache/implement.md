# 实施计划

按序执行；每步可单独回滚。

## 1. 核心渲染：时间线从 stable 移到 volatile

`core/internal/specrune/sessionctx.go`

- `RenderSessionStable`（:347）：删掉 `lines = appendTimelineSection(lines, ctx)`；
  注释改成「只渲染会话内不变的上下文：身份、包布局、路径」并补一句为什么时间线
  不在这里（会话记录会被并行会话/收尾写入，长会话中途会变）。
- `RenderSessionVolatile`（:366）：在 `appendCurrentTaskSection` 之后、
  `appendTasksSection` 之前插入 `lines = appendTimelineSection(lines, ctx)`；
  函数注释补上「会话时间线」。
- `appendTimelineSection`（:641）：注释里的「stable 专用」改成「volatile 专用」，
  并写清归属理由（每轮付 300 字节换前缀稳定）；正文不变。
- `BuildSessionContext` 里 `ctx.Timeline` 的赋注释（:316）：`stable 段消费` →
  `volatile 段消费`。

## 2. 渲染测试按新归属改断言

`core/internal/specrune/sessionctx_render_test.go`

- `TestRenderSessionStableExcludesVolatile`：forbidden 里加 `"RECENT SESSIONS"`。
- `TestRenderSessionVolatileExcludesStable`：want 里加 `"## RECENT SESSIONS"`
  （需要 fixture 带时间线，见下条）。
- `TestRenderSessionStableIncludesRecentSessions` →
  `TestRenderSessionVolatileIncludesRecentSessions`，断言对象换 volatile，注释
  说明「已发生过什么属于逐轮面」。
- `TestRenderSessionStableOmitsEmptyTimeline` →
  `TestRenderSessionVolatileOmitsEmptyTimeline`。
- `TestRenderSessionStableKeepsOneRecentSession` →
  `TestRenderSessionVolatileKeepsOneRecentSession`。

`core/internal/specrune/session_add_test.go`

- `TestAddSessionRecordAppearsInInjection`：断言换到 volatile；注释从「记录只进
  stable」改成「记录只进 volatile，不进 system prompt 稳定段」。

`core/internal/specrune/timeline_test.go`

- `TestBuildSessionContextCarriesTimeline`：渲染面断言换 volatile；default 断言
  保留。
- `TestBuildSessionContextEmptyTimeline`：断言换 volatile。

## 3. 新增前缀稳定闸门

`core/internal/specrune/injection_invariants_test.go`

- 新增 `TestStableSegmentSurvivesSessionRecordWithoutByteDrift`：构造一条记录 →
  构建上下文取 stable → 再写一条记录 → 重建 → 断言 stable 逐字节不变、volatile
  发生变化。注释写明它是 #199 的回归闸门，且在旧实现上必须失败。
- 更新 `TestInjectedVolumeStaysUnderSilentTruncationThreshold` 与
  `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 里「时间线（stable，
  …）」的注释为 volatile。

## 4. DSH 插件：易变 context 排到快照最后

`plugins/dsh/plugin.js`

- 新增常量（在 `VOLATILE_CONTEXT` 附近）：
  `const VOLATILE_CONTEXT_ORDER = Number.MAX_SAFE_INTEGER;`，注释说明它是快照的
  最后一位，不能换成具名位置（`CONTEXT_ORDERS` 最大 `WEB_SURFACE:210`，DSH 将来
  新增具名位置会越过它）。
- `disposeVolatile` 的 `order` 改为该常量。

`plugins/dsh/test/volatile-context.test.mjs`

- `captureRegistrations` 记录注册的 order；新增用例断言易变 context 的
  `order === Number.MAX_SAFE_INTEGER`，且大于测试里列的 DSH 具名位置最大值
  （210）。另断言稳定段注册名不变，避免误改。

## 5. 验证

```bash
cd core && go test ./...
cd plugins/dsh && npm test
```

再跑一条变异验证：把 `RenderSessionStable` 里的 `appendTimelineSection` 临时
加回去，确认第 3 步的闸门变红，然后恢复。

## 6. 规范同步

- `.specrune/spec/core/injection-chain-impl.md:63-71`：stable/volatile 的段清单与
  「三条不可调换的顺序纪律」第 2 条改成「`RECENT SESSIONS` 只在 volatile 段」，
  保留理由（记录会被并行会话/收尾写入）。
- `.specrune/spec/sessions-memory.md:47`：把「用 `## RECENT SESSIONS`」的归属从
  stable 改成 volatile。
- `.specrune/spec/plugins/dsh-plugin-conventions.md`：如无冲突则补一行「易变
  context 必须注册在 `Number.MAX_SAFE_INTEGER`」的约定（只在确实缺这条时加）。

## 7. 提交

代码、测试、规范一个提交；commit message 说明前缀缓存动机与两处改动。PR 走
任务分支，body 带 `Closes #199`。
