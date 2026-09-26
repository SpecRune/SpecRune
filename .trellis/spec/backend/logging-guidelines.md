# 日志约定

> 覆盖日志的注入方式、去向与取舍。原则：日志给**排障**用，不给「正常.path 打点」用；
> 成功路径安静，故障路径可观测。

---

## 用注入式 `log.Logger`，不用全局 logger

logger 由构造函数注入，不引第三方日志库、不用全局 `log` 默认实例：

```go
// daemon/repo.go
func NewRepoRegistry(path string, logger *log.Logger) *RepoRegistry
// daemon/watch.go
func NewWatcher(logger *log.Logger, notify func(ipc.StateChangedEvent)) *Watcher
```

- 生产去向：`daemon/server.go` 用 `log.New(io.MultiWriter(lf), "", log.LstdFlags|log.Lmicroseconds)`
  写到运行时目录的 `daemon.log`（用户级缓存目录，见 directory-structure.md）。
- 测试去向：`log.New(io.Discard, "", 0)`，测试静音。

## 什么必须记

- **降级事件**：注入回退到微缓存、跳过注入、熔断进入冷却——这些是「功能还在
  跑但少了东西」的静默失败，不记就无法归因（error-handling.md 降级契约）。
- **探针与自愈**：AF_UNIX 探测结果、套接字残骸清理、守护进程拉起。
- 守护进程排障所需的生命周期事件（启动、仓库注册、watch 触发）。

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
