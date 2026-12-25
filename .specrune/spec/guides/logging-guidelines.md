# 日志与可观测性

> 日志用于排障，正常成功路径保持安静；写之前先确定受众和输出通道。

## Go 侧没有日志层——只有两个输出流 {#two-output-streams}

CLI 只通过 `App.Stdout` 输出结果、`App.Stderr` 输出错误，带样式行经绑定的 `ui.Env` 落地；`core/` 不引入 `log` 包。注入链观测只在 TS 侧通过 `SPECRUNE_PLUGIN_DEBUG=1` 打开；注入桥自身不写 stderr，业务错误带内写入响应。自动跟随升级是唯一日志文件受众：写 `.specrune/.state/auto-update.log`（触发摘要、子进程输出、非锁被占用的锁异常），达到上限轮转为 `.log.1`，具体策略见 req:upgrade-contract#auto-update-actions。日志消息与用户消息受众不同，不混用；默认选择是不记，除非确有长期运行/事后排障受众。

验证：go test ./internal/cli ./internal/ui（输出流与日志轮转断言）。

## 注入链的观测口在 TS 侧 {#ts-observability}

`SPECRUNE_PLUGIN_DEBUG=1` 时把关键节点打到宿主 stderr；Go 桥是每轮新建的短命进程，刻意不打日志、不写仓库外稳定路径。

验证：node --test plugins/opencode/test/package.test.mjs（调试开关断言）。

## 什么必须记 {#must-log}

TS 侧 stderr（多数经 `debug()`，开关关闭零输出）必须记录降级事件（微缓存回退、跳过注入、熔断冷却）和子进程生命周期（spawn 成功、异常退出、进入冷却），否则静默失败无法归因。熔断冷却的告警不走 `debug()`，必须用 stderr 直写且让用户看见；文案同时覆盖“启动失败”和“超时未回”。契约见 req:core/error-handling#degradation-contract 与 req:core/ipc-protocol#breaker-contracts。

验证：node --test plugins/dsh/test/bridge-timeout-count.test.mjs；go test ./internal/cli（降级事件与告警断言）。

## 什么不记 {#must-not-log}

正常成功注入（高频噪声，快照是可观测面）、敏感内容（令牌、会话正文）、`--json` 路径的任何人类日志。机器输出不得经过样式层。

验证：go test ./internal/cli（`--json` 输出字节与敏感内容不落日志断言）。

## CLI 面向用户的部分 {#cli-user-facing}

结果走 stdout，错误走 stderr；成功安静。错误信息规范见 req:core/error-handling#user-facing-messages。

验证：go test ./internal/cli（stdout/stderr 分流与成功安静断言）。

## 前端（web/）——已随前端迁出废弃 {#web-retired}

本仓库不再分发浏览器侧代码，该日志面不再存在。

验证方式：`验证：go test ./internal/cli ./internal/ui` 与 TS 侧插件行为测试。
