# 日志约定

> 覆盖日志的注入方式、去向与取舍。原则：日志给**排障**用，不给「正常.path 打点」用；
> 成功路径安静，故障路径可观测。

---

## 用注入式 `log.Logger`，不用全局 logger

logger 由构造函数注入，不引第三方日志库、不用全局 `log` 默认实例：

```go
// trellis/paths.go
func ResolveRepoRoot(...) (string, error)
// mem/filter.go
func NewFilter(logger *log.Logger) *Filter
```

- 测试去向：`log.New(io.Discard, "", 0)`，测试静音。
- 注入链的观测口在 **TS 侧**：`SPECRUNE_PLUGIN_DEBUG=1` 时把桥的启动 / 注入关键节点
  打到宿主 stderr（需求规格 §13.3）——**那是插件唯一的观测口**。

> **2026-09-27 退役**：生产日志去向原为 `daemon/server.go` 写用户级缓存目录下的
> `daemon.log`（`log.New(io.MultiWriter(lf), "", log.LstdFlags|log.Lmicroseconds)`），
> 随 `internal/daemon/` 整包删除——**没有常驻进程就没有进程级日志文件**。
> `log.New(io.Discard, ...)` 的测试静音约定继续有效。

## 什么必须记

- **降级事件**：注入回退到微缓存、跳过注入、熔断进入冷却——这些是「功能还在
  跑但少了东西」的静默失败，不记就无法归因（error-handling.md 降级契约）。
- **子进程生命周期**：spawn 成功 / 异常退出 / 熔断进入冷却。**没有日志文件兜底了**，
  这些事件只能靠 `SPECRUNE_PLUGIN_DEBUG` 打到 stderr。

> **2026-09-27 退役**：「探针与自愈（AF_UNIX 探测结果、套接字残骸清理、守护进程拉起）」
> 与「仓库注册 / watch 触发」两类随守护进程删除**整体失效**——探针对象、套接字残骸、
> 跨仓库注册表、fsnotify watcher 都不复存在（需求规格 §10.5 / §26.1）。
> **留下的教训**：「探针 + 可操作报错，不静默降级」这条做法本身继续有效，
> 只是探针对象没有了；stdio 管道在旧系统上同样可用，故无最低系统版本约束。

## 什么不记

- 每轮注入的正常成功（高频噪声，快照系统才是注入的可观测面，
  需求规格 §4.4）。
- 敏感内容：令牌、会话正文不进日志。

## CLI 面向用户的部分

- 结果走 `App.Stdout`，错误走 `App.Stderr`；成功路径安静（Unix 惯例）。
- 错误消息规范见 error-handling.md——日志消息与用户消息是两个受众，
  不混用格式。

## 前端（web/）

浏览器侧无日志文件；异常兜底策略见 `../frontend/state-management.md`
（SSE 解析失败丢弃当条、接口失败回退空默认值），不往 console 刷循环错误。
