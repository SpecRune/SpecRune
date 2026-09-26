# 错误处理

> 覆盖错误类型分层、哨兵错误、降级契约与退出码。核心原则：**本地工具的故障
> 绝不让用户的 Agent 停在原地等**——一切故障转化为「降级」，且降级必须可观测。

---

## 错误类型分层

### 1. `UsageError`——调用方式有误，退出码 2

`internal/cli/cli.go`：命令参数错误用 `usagef()` 构造，与「执行失败」（退出码 1）
区分。`App.Run` 用 `errors.As` 判定并映射退出码；`silentExit` 用于「结果已输出，
只需退出码」的场景。

```go
// UsageError 表示调用方式有误（退出码 2，与「执行失败」区分开）。
type UsageError struct{ Msg string }
```

### 2. 哨兵错误——`errors.Is` 判定的包级变量

跨包需要判定的失败条件定义成哨兵错误，消息带包前缀、用中文说明原因：

```go
var ErrMessageTooLarge = errors.New("ipc: 消息超过大小上限")   // ipc/frame.go
var ErrUnauthorized    = errors.New("specrune: 访问令牌无效")  // ipc/jsonrpc.go
var ErrNotInitialized  = errors.New("specrune: 运行时目录不存在") // platform/dirs.go
var ErrUnsafeName      = errors.New("unsafe name")             // trellis/paths.go
```

仅包内使用的错误用非导出形式（`mem/filter.go` 的 `errURI`、`platform/autostart_other.go`
的 `errAutostartUnsupported`）。按平台分文件时，不支持的平台返回明确的
「不支持」错误，**不静默成功**。

### 3. 包装传播——`%w` 保留因果链

跨层传播一律 `fmt.Errorf("...: %w", err)`（全仓 80+ 处），加的上下文说明
「在哪一步、对什么对象」，不重复底层已说的原因。判定语义用 `errors.Is` /
`errors.As`，禁止对错误文本做字符串匹配。

## 降级契约（注入路径硬约束）

依据：需求规格 §10.7 的实测数据。

- **「卡死」与「已死」分治**：`net.Error.Timeout() == true` → 卡死，只降级本轮、
  连接可继续用；`EOF` → 已死，才触发拉起守护进程。**绝不用笼统的
  「连不上就重启」兜底**。
- **严格超时预算**：拨号预算 `daemon.ClientDialTimeout = 200ms`；超时落在套接字
  deadline 上（不是 goroutine 竞速），超时即真实取消 I/O。
- **每轮禁止创建进程**：上下文获取走常驻连接一次往返。
- **降级也要留日志**：微缓存回退、跳过注入都留 debug 日志，不静默吞。

## 面向用户的错误消息

- 消息用中文，直接说明原因与可操作动作。点名环境变量、文件路径等具体实体：
  `client.go` 的 `测试态禁止拉起守护进程（SPECRUNE_NO_DAEMON_SPAWN）：测试二进制会递归执行测试套件`
  是范本。
- 探测类失败给含系统版本提示的可操作报错（`platform.AFUnixSupported()` 探针失败时），
  不静默降级、不透出裸 errno。

## 本仓库犯过的错（防重犯）

| 错误 | 教训 |
|------|------|
| 超长套接字路径直接 `Listen` | 报错是 `bind: invalid argument`，与长度毫无关联 → 路径长度必须启动时断言（需求规格 §10.7） |
| 笼统「连不上就重启」思路 | 卡死会误触发拉起；两种失败可区分就分开处理（§10.7 实测） |
| 测试二进制走 spawn 链路 | 递归拉起测试套件直至资源耗尽 → `SPECRUNE_NO_DAEMON_SPAWN` 闸门（见 quality-guidelines.md） |
