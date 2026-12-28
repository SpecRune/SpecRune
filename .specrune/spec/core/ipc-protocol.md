# 注入桥协议（`internal/ipc` + `hook-serve`）

> 帧格式、DTO 字段、method 表和超时常数以 `core/internal/ipc`、`core/internal/cli/hookserve.go` 与 TS 插件源码为准；本文只保留跨语言/跨进程必须一致的契约和失败方向。

## 为什么需要契约 {#why-code-spec}

TS 扩展写帧、Go 桥读帧，两侧无共享类型与编译期检查；method 名、DTO 字段、上限、预算和缓存容量若任一侧改动不同步，只会在宿主真机每轮对话中表现为“注入消失”。数字必须在两侧分列，不能把 pi 与 OpenCode 的不同上限合并成一份。

验证：go test ./internal/ipc ./internal/cli（跨侧 parity 行为测试）。

## 范围与触发 {#scope-and-triggers}

改分帧、DTO、hook-serve 帧循环、超时/熔断或排查“注入没发生/内容不全”时先按本文核对两侧边界，具体实现细节看对应源码与跨侧行为测试。

验证：人工审阅（阅读触发说明，不可机械判定）。

## 帧协议 {#framing}

采用 `Content-Length` 头加 `\r\n\r\n` 分隔、随后 payload 的帧格式，不能换行分帧（payload 含任意换行）。读侧对头键大小写不敏感，写侧统一规范格式；消息有总大小上限，超限返回专用错误。头部缺分隔、无长度、非法长度或越界都是可诊断错误；只有干净 EOF 才结束，读到一半断流必须返回真实错误，不能把半个消息当结束。上限与错误分类见 `core/internal/ipc/frame.go` 及测试。

验证：go test ./internal/ipc（`TestWriteReadRoundTrip` 与解帧错误分类用例）。

## 三个流的归属 {#stream-ownership}

桥是宿主 popen 的短命子进程：stdin 读请求帧、stdout 写响应帧、stderr 桥不写。业务错误必须带内写入响应 `Error` 字段，不能让 stderr 噪声冒充降级信号或改变协议；调试输出只能走受控通道。桥自己不 spawn 其他进程。

验证：go test ./internal/cli（hook-serve 流归属与带内错误断言）。

## 帧循环 {#frame-loop}

多帧但一问一答：读一帧、派发、写一帧，再继续读直到对端关闭。无 stdin 是启动错误；EOF 与不可恢复解帧错误同走正常退出，宿主靠收不到响应判定失败；JSON 无法解析的帧无 id 可回只能丢弃；写失败正常结束；派发错误带内返回且进程存活。

超预算时不写响应帧，进程以专用退出码主动放弃（不是故障，宿主不得计入熔断）。预算按方法分档、只有一个 Go 侧来源；预算判定事后测派发耗时，不用假取消竞速。方法预算、默认预算、stdio 写预算与退出码以 `core/internal/cli/hookserve.go` 常量为准；超时后下一轮是新进程。

验证：go test ./internal/cli（帧循环、预算退出码与桥往返断言：`TestHookServeRoundTrip`）。

## method 表 {#method-table}

桥接受 req:guides/agent-plugin-contract#hook-serve-frames 列出的上下文、状态和工作流回执方法。未知 method 带内报错、进程存活。所有响应含 `id` 与 `protocol`。宿主用协议主版本判断兼容性，增量能力须显式探测，不读产品版本。DTO 对跨包重复类型必须用类型别名指向 `specrune` 的定义，禁止复制同名字段；入参 DTO 负责逐字段搬运调用方已算出的值，不得在数据层重新探测并丢弃它（例如 platform 必须来自 CLI 边界）。不引入 JSON-RPC、令牌或监听端口。

验证：go test ./internal/cli（method 表、未知 method 与 DTO 搬运断言）。

## 微缓存与熔断数字在 TS 侧，不在 Go 侧 {#cache-breaker-numbers}

Go 侧无跨调用缓存，缓存/熔断状态都在两个 TS 实现中，容量与淘汰策略以各侧源码和跨侧行为测试为准；pi 与 OpenCode 的容量不是同一个数。宿主兜底等待时间不是 Go 预算。Go 侧只保留自己的 stdio 写预算和方法预算。

验证：go test ./internal/cli（预算表唯一来源与 TS 侧无预算常数断言）。

### 熔断计数的三条行为契约 {#breaker-contracts}

1. 超时未回与启动失败都计入连续失败；
2. 一次成功往返清零失败计数，因为熔断判的是连续失败；
3. 告警文案必须同时涵盖启动失败与超时未回。

两侧桥接实现可以重复，但必须跑同一批跨侧行为场景/断言；只改一侧要让对应测试立刻变红。

验证：node --test plugins/dsh/test/bridge-timeout-count.test.mjs；go test ./internal/cli（熔断计数断言）。

## 校验与错误矩阵 {#validation-error-matrix}

解帧错误由调用方发现，桥统一正常退出；启动失败才是非零退出；未知 method 为带内错误；超预算由专用退出码表达；写帧失败让宿主超时。宿主侧连续失败进入冷却并直接告警。详细矩阵以源码和测试为准。

验证：go test ./internal/ipc ./internal/cli（错误矩阵与降级行为断言）。

## 验证方式

`验证：go test ./internal/ipc ./internal/cli`（含 bridge parity 行为测试与 `TestWriteReadRoundTrip`）。
