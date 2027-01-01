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

桥保留 `session.context` 与 `workflow.state`，并提供可选的 `workflow.read` 和 `workflow.record`。未知方法在帧内报错，进程存活。所有响应含 `ID` 与 `Protocol`。宿主核对协议与可选能力，不读产品版本。DTO 对跨包重复类型必须用类型别名指向 `specrune` 的定义，禁止复制同名字段；入参 DTO 负责逐字段搬运调用方已算出的值，不得在数据层重新探测并丢弃它（例如 platform 必须来自 CLI 边界）。不引入 JSON-RPC、令牌或监听端口。

验证：go test ./internal/cli（method 表、未知 method 与 DTO 搬运断言）。

## 工作流回执 {#workflow-receipts}

协议 1 的 `session.context` 可返回 `workflowReceipts=1`。宿主仅在确认支持后上报。只读工具可直接请求 `workflow.read`，核对响应协议和 `window.schema`。省略 `schema` 或传 1 保持原窗口，传 2 才返回修订信息。其他版本在帧内报错。旧桥可能拒绝此参数，调用方可省略它重读，修订保留未知。

- 两种方法的 `repoRoot` 只核对当前工作目录所属项目。不得跨越独立仓库、家目录或借用其他工作树。
- 读取不写文件。首次请求取快照，之后带上相同工作树的 `epoch` 和上次 `seq` 作为 `after`。遇到 `reset` 整体替换，否则按序追加并丢弃 `first` 之前的记录。
- 上报需显式 `contextKey`。只接受宿主观察到的活动、停止与操作起止。任务和时间由核心确定。同一操作的结束结果须对应原请求。失去绑定、停止或过期后不能追认成功。停止只结束该会话已有的活动或在途请求。强制覆盖后不接续原操作，普通规划编辑不切换任务身份。
- 指南读取只代表查看。普通工具成功不表示评审通过。评审须另有同一操作开始后新增且可核对的账本结论。回执不授予修改、提交或归档权限。

窗口 2 的 `workflowRevision` 与 `workflow describe --json` 的 `revision` 同源，增量为空也核对当前定义。每条有步骤且有版本依据的事件另带 `workflowRevision`。指南取实际渲染的文档，开始取当时定义，结束及账本结论沿用开始修订。修订缺失或不一致时只展示历史事实，不能归到当前步骤。上报方不能指定修订。全篇须为有效 UTF-8 且步骤编号唯一。指南长度不受回执文件大小限制，编号超过 24 字节仍可查询定义，上报返回以 `workflow_step_too_long:` 开头的 `error` 字符串。

窗口包含 `schema`、`repo`、`worktree`、`epoch`、`first`、`seq`、`reset` 和按序排列的 `events`。最多保留 24 小时内的 256 项。活动有效期 90 秒，操作有效期 30 分钟。消费端以 `expiresAt` 判断过期，不能凭过期推断结果。

| 上报的 `kind` | 除项目和会话外的字段 |
| --- | --- |
| `active`、`stop` | 无 |
| `begin` | 每次操作新生成 32 位小写十六进制 `operation`。`action` 默认为 `tool`，可带项目中实际存在的 `step`。显式 `review` 必须带步骤 |
| `end` | 原 `operation` 和 `outcome`，取值为 `succeeded`、`failed`、`canceled`、`revoked` 或 `unknown` |

工具号按会话核对。窗口内及仍有配对或防重依据的操作中，同一账本路径或同一任务代次的两个评审不得共用操作号。开始已裁出时，仍可凭有效依据闭合，`beginSeq` 可小于 `first`。停止、撤权、任务取消或归档后不得追认，失去原绑定的已绑定请求也不得接续。重开时须使用新操作号。

评审须有成功的显式操作，账本保留原前缀并新增对应的一轮。单视角在 `Reviewer: specrune-check` 后写 `Operation: <操作号>`。双视角在操作号前或后连续写 `Mode: fan-out (requirements, engineering)`、`LensCandidate: requirements green|red`、`LensCandidate: engineering green|red` 三行。两个视角全绿才合为绿，任一红则合为红。两种格式均须接同色的 `Candidate` 与 `Verdict`，不得带着未解决的问题报绿。缺失、重复或相互矛盾的证据只保留工具结果。

验证：go test ./internal/cli ./internal/specrune -run Workflow（原方法兼容、身份、窗口和回执归属）。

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
