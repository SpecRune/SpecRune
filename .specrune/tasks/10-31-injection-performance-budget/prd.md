# 建立注入性能预算账本

## Goal

记录注入链各阶段耗时并以 p50/p95 数据校准预算，不改变 per-call 桥的进程模型

## Confirmed Facts

- 当前 `hook-serve` 按方法使用 800ms/200ms 预算；`session.context` 的主要成本来自 Git 与 `BuildSessionContext`，历史单机测量约 372ms。
- `BuildSessionContext` 已在 `trellis/context.go` 返回 `CompileMillis` 类似的编译耗时字段，但逐轮 `session.context` 和桥侧阶段没有统一的 spawn/git/render/fallback 账本。
- 现有 per-call 架构明确禁止常驻 daemon、跨调用缓存和依赖缓存命中率的预算推理。
- 本任务依赖已完成的宿主验证矩阵，但只增加性能观测，不改变宿主行为。

## Requirements

- 记录注入调用的阶段耗时：进程启动、核心上下文构建/Git、渲染、快照/写入和降级路径（能测到的阶段才记录）。
- 提供可审阅的样本汇总或测试统计，支持 p50/p95 计算，不把单次测量当作预算依据。
- 默认不改变机器可读响应、用户可见输出、快照格式和 per-call 进程模型。
- 观测失败不得阻塞或改变注入结果。

## Acceptance Criteria

- [x] 性能账本能记录核心注入阶段耗时，并区分成功、超时和降级样本。
- [x] 测试或工具能从多次样本计算 p50/p95，并覆盖空样本、奇数样本和超时样本。
- [x] 默认关闭或仅 debug 可见时，不改变现有 hook 响应和 CLI 输出契约。
- [x] 验证证明没有引入常驻进程、跨调用缓存或全局无界历史。
- [x] 规格记录预算校准方法和测量限制；不根据本机单次数字自动改预算。

## Out of Scope

- 不改 800ms/200ms 的默认预算数值。
- 不恢复常驻 daemon、进程内跨调用缓存或 watcher/哨兵失效机制。
- 不修改宿主插件 API、hook-serve 帧协议和快照磁盘格式。
- 不在本任务中优化 Git 本身；若账本定位到瓶颈，另建优化任务。

## Open Questions

- 无。采用低风险的 debug/测试观测，预算调整只做数据记录，不自动裁决。
