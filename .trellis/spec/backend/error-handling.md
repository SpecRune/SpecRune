# 错误处理

> 覆盖错误类型分层、哨兵错误、降级契约与退出码。核心原则：**本地工具的故障
> 绝不让用户的 Agent 停在原地等**——一切故障转化为「降级」，且降级必须可观测。

---

## 错误类型分层

### 1. `UsageError`——调用方式有误，退出码 2

`internal/cli/cli.go`：命令参数错误用 `usagef()` 构造，与「执行失败」（退出码 1）
区分。`App.Run` 用 `errors.AsType` 判定并映射退出码（`UsageError` 在
`cli.go:137`、`silentExit` 在 `cli.go:145`）；`silentExit` 用于「结果已输出，
只需退出码」的场景。

```go
// UsageError 表示调用方式有误（退出码 2，与「执行失败」区分开）。
type UsageError struct{ Msg string }
```

### 2. 哨兵错误——`errors.Is` 判定的包级变量

跨包需要判定的失败条件定义成哨兵错误，消息带包前缀、用中文说明原因：

```go
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限")        // ipc/frame.go:24
var ErrNoBrowser       = errors.New("specrune: 找不到可用的浏览器启动器") // platform/browser.go:11
var ErrCanceled        = errors.New("交互已取消")                   // ui/prompt.go:24
```

仅包内使用的错误用非导出形式：`mem/filter.go:42` 的 `errURI`、
`trellis/active.go:916` 的 `errNoSessionIdentity`、
`trellis/active.go:1039` 的 `ErrNoTaskRecord`（**导出但属 trellis 内部约定**，
不构成跨包 API）。按平台分文件时，不支持的平台返回明确的
「不支持」错误，**不静默成功**——`platform/openurl_other.go` 走
`ErrNoBrowser` 同一路径，调用方拿到的错误与各平台实现一致。

> **2026-09-27 退役**：`ErrUnauthorized`（访问令牌，出自已删的 `ipc/jsonrpc.go`）、
> `ErrNotInitialized`（运行时目录，出自已删的 `platform/dirs.go`）——两者的对象
> （鉴权面、用户级目录）均已消失。
>
> **2026-09-29 复核**：`ErrUnsafeName`（`trellis/paths.go`）与
> `errAutostartUnsupported`（`platform/autostart_other.go`）在本文件上一版被列为
> 「继续有效 / 仍在用」，实测**两者在代码中都不存在**（`rg ErrUnsafeName
> core/internal` 零命中；`internal/platform` 下没有 `autostart_*.go`）。
> **教训**：把一条引用写进 spec 之后，它就没人再查了——「继续有效」这种措辞
> 会被下一轮当成既成事实继续引用。**退役段与生效段必须可区分**，见下表。
>
> | 引用 | 状态 | 处置 |
> |------|------|------|
> | `ErrUnauthorized` / `ErrNotInitialized` | 文件已删 | 留在退役注，示范写法 |
> | `ErrUnsafeName` / `errAutostartUnsupported` | **从未复核，写错** | 移出正文；见上一条教训 |

### 3. 包装传播——`%w` 保留因果链

跨层传播一律 `fmt.Errorf("...: %w", err)`（`rg -c "%w" core/internal` 现有 48 处），
加的上下文说明「在哪一步、对什么对象」，不重复底层已说的原因。判定语义用
`errors.Is` / `errors.As`，禁止对错误文本做字符串匹配。

> `errors.AsType[E]`（go 1.26+）在 `cli/cli.go:145` 用于 `silentExit` 这类
> 私有类型判定。**它约束 `E error`**，`errors.As` 不约束——所以不能拿它去
> 匹配「非 error 接口」的 target，`go fix` 的 `errorsastype` 会给出编译不过的
> 建议（见 quality-guidelines.md「已知坏建议」）。

## 降级契约（注入路径硬约束）

依据：需求规格 §26（终态）与 §10.7 的实测数据（超时语义仍成立，载体已变）。

- **超时必须真正取消 I/O，不能靠 `context` 竞速**：被放弃的 `Read` 仍会阻塞在系统
  调用上，**那个 goroutine 会一直挂着并占住一条管道**。载体是
  `*os.File.SetReadDeadline`（stdio 管道），不再是 `net.Conn.SetDeadline`。
  **超时即销毁并重起子进程，不在坏流上继续读。**
- **预算按方法分档，档位表只在 Go 侧**：`session.context` 800ms、其余 200ms
  （需求规格 §25.2 / §26.2）。**TS 侧不带 deadline 常数**——两个宿主共用同一座
  桥，预算只能有一个来源。扩展侧的 deadline 只是「等不到就降级」的兜底，不是决定
  成败的预算值。
- **子进程不可用 → 静默降级到微缓存**（16 条 LRU），无微缓存则跳过本轮注入。
  **绝不阻塞 Agent 的推理循环。**
- **熔断**：连续 3 次 spawn 失败进入 30s 冷却，冷却期内不重试并显式告警。
- **每轮禁止创建进程**：上下文获取走已建立的常驻子进程一次往返。
- **降级也要留日志**：微缓存回退、跳过注入、熔断进入冷却都留 debug 日志，不静默吞。

> **2026-09-27 退役**：「卡死 vs 已死」分治（`net.Error.Timeout()` vs `EOF` → 决定
> 降级本轮还是拉起进程）**不再需要**。父子同生共死下不存在「别人留下的、可能卡死的
> 全局进程」，只剩「我的子进程异常退出」一种信号，由宿主侧 `child.on('exit')` 与熔断
> 统一处理。**留下的教训**：长寿命全局进程需要「卡死/已死」分治，而这类复杂度本身就是
> 「为什么要有一个全局单例」的代价。

## 面向用户的错误消息

- 消息用中文，直接说明原因与可操作动作。点名环境变量、文件路径等具体实体：
  ~~`client.go` 的 `测试态禁止拉起守护进程（SPECRUNE_NO_DAEMON_SPAWN）：测试二进制会递归执行测试套件`
  是范本。~~ **范本随守护进程删除而留档（2026-09-27）**——`client.go` 与
  `SPECRUNE_NO_DAEMON_SPAWN` 闸门一并退休，但**范本要示范的写法不变**：
  点名具体实体 + 说清后果，而不是「操作失败」。
- 探测类失败给含系统版本提示的可操作报错（~~`platform.AFUnixSupported()` 探针失败时~~），
  不静默降级、不透出裸 errno。**该探针随守护进程删除**（stdio 管道无平台能力差异，
  无可探测项）；**做法继续有效**——将来任何「按平台能力分支」的失败都要这样报。

## 本仓库犯过的错（防重犯）

| 错误 | 教训 |
|------|------|
| 超长套接字路径直接 `Listen` | 报错是 `bind: invalid argument`，与长度毫无关联 → **凡是「按路径寻址的本地资源」都要预置长度断言与可操作报错**（实测见需求规格 §10.7）。**2026-09-27**：套接字已随守护进程删除，终态无按路径寻址的资源；但**教训继续有效**，别用裸 errno 说话 |
| 笼统「连不上就重启」思路 | 卡死会误触发拉起；两种失败可区分就分开处理（§10.7 实测）。**2026-09-27**：该分治随常驻进程退休，见上方退役注 |
| 测试二进制走 spawn 链路 | 递归拉起测试套件直至资源耗尽 → 当时的 `SPECRUNE_NO_DAEMON_SPAWN` 闸门；**闸门已随守护进程退休（2026-09-27），根治是父子同生共死**——注入链只拉起自己的子进程，递归拉起在结构上不可能 |
