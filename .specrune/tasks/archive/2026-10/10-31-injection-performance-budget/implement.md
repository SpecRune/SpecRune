# 注入性能预算账本：实施计划

## 开始前检查

1. 读取 `hookserve.go`、`context.go`、`sessionctx.go` 和现有预算/往返测试。
2. 记录当前响应 JSON、stderr 和快照格式，确保观测不改变默认契约。
3. 确认 Go 测试不会读取或写入真实 `SPECRUNE_REPO`、HOME 或用户运行时目录。

## 实施步骤

1. 增加内部样本与 p50/p95 统计类型，先写空样本、单样本、奇数/偶数样本、超时样本测试。
2. 在核心上下文构建/渲染/快照边界接入可选计时，观测错误 fail-open。
3. 在 hook-serve 请求边界记录总耗时、预算和 outcome，默认不改变响应。
4. 增加多次调用的测试样本汇总，证明统计器不共享跨调用缓存。
5. 运行相关测试、vet 和 specs check，记录本机样本限制，不自动修改预算数字。

## 验证命令

- `cd core; go test ./internal/cli ./internal/trellis -run 'Performance|Budget|HookServe|SessionContext' -count=1`
- `cd core; go test ./internal/cli ./internal/trellis -count=1`
- `cd core; go vet ./internal/cli/... ./internal/trellis/...`
- `specrune specs --check --verbose`

## 风险与回滚点

- 风险：计时字段进入默认响应，破坏宿主 JSON/帧契约。
- 风险：观测引入新的全局缓存或无界样本收集。
- 风险：p95 算法在边界样本上不稳定，导致预算误判。
- 回滚点：先回滚桥接点，保留独立统计器测试；不改协议和磁盘格式。
