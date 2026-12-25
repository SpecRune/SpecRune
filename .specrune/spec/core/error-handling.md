# 错误处理

> 核心原则：本地工具的故障不能把用户的 Agent 停在原地；能降级就降级，降级必须可观测；用法错与环境错必须可区分。

## 错误分层 {#error-layering}

`App.Run` 是唯一退出码判定点：`*UsageError` → 2，`*silentExit` → 其 code 且不打印，其他错误 → 1，成功/帮助/版本 → 0。`silentExit` 表示结果已经输出，只需要退出码，占位错误永不打印。

用法校验必须在 `requireRepo` 等环境检查之前完成：缺参数/用法错误应退出 2，让 agent 改命令；若先探测仓库则退 1，agent 会先 cd 再错一次。新增同族校验要逐条形态测试，并在无 `.specrune` 的当前目录断言 `UsageError`、`App.Run` 退出码 2 和返回值类型。`--json` 与文本退出码必须一致；载荷与退出码是两件事，完成输出后用 `silentExit` 携带 code，不能因走 JSON 分支吞掉非零退出码。见 req:task-validate-contract#house-rule-exit-code。

验证：go test ./internal/cli ./internal/specrune（退出码分层与用法错优先断言）。

## 哨兵错误 {#sentinel-errors}

跨包需要判定的失败条件定义哨兵错误，消息带包前缀并用中文说明原因；仅包内使用的错误保持非导出。按平台分文件时，不支持的平台必须返回明确错误，不静默成功。已删除的错误类型不要重新引用。

验证：go test ./internal/cli ./internal/specrune ./internal/ui（哨兵错误判定断言）。

## 包装传播 {#error-wrapping}

跨层传播用 `fmt.Errorf("...: %w", err)` 添加“在哪一步、对什么对象”的上下文，不重复底层原因；判定语义用 `errors.Is` / `errors.As`，禁止匹配错误文本。`errors.AsType` 只用于满足 `error` 约束的目标类型；不得用它匹配非 error 接口。

验证：go test ./internal/specrune ./internal/cli（错误包装判定断言）。

## 降级契约（注入路径硬约束） {#degradation-contract}

注入桥超时必须真正取消 I/O 并销毁子进程，不在坏流上继续读；超时预算以 Go 侧为唯一来源，扩展侧只负责等不到就降级。子进程不可用时静默降级到微缓存，无微缓存则跳过本轮注入，绝不阻塞 Agent 推理；每个方法一次往返，每次调用现开子进程。降级、回退和熔断必须留 debug 日志，不能静默吞掉。具体预算、缓存上限和冷却参数以 `core/internal/cli/hookserve.go`、相关常量和测试为准。

验证：go test ./internal/cli（降级与熔断可观测断言）；node --test plugins/dsh/test/bridge-timeout-count.test.mjs。

## 面向用户的错误消息 {#user-facing-messages}

错误消息用中文，直接说明原因、涉及的实体（环境变量、文件路径等）和可执行的下一步；不要只说“操作失败”，不要透出裸 errno。探测失败应给出带系统版本或环境提示的可操作报错，不静默降级。告警与产出是两个正交维度：有告警说明结果可能不完整，不代表没有产物；判据取实际产物返回值，不能因告警丢掉已写出的结果。

验证方式：`go test ./internal/cli ./internal/specrune ./internal/ui`。
