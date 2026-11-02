# 日志与可观测性

> 覆盖输出目标、注入链观测口、降级事件的记录方式。原则：日志给**排障**用，不给「正常路径打点」
> 用；成功路径安静，故障路径可观测。

---

## Go 侧没有日志层——只有两个输出流 {#two-output-streams}

`cli.App` 持有 `Stdout` / `Stderr` / `Stdin`（`core/internal/cli/cli.go`），全部输出经它流出。**这就是全部**
——本仓库不存在第二个输出目标，也没有任何形式的日志文件，更没有 `log.Logger`（`core/` 从未 import
`log` 包）。

| 内容 | 去向 | 定位方式 |
|------|------|----------|
| CLI 正常结果 | `App.Stdout` | `cli.App` 字段 |
| CLI 错误 | `App.Stderr` | 同上 |
| 含样式 token 的行 | `App.Stdout` / `App.Stderr` 绑定的 `ui.Env` | `core/internal/cli/cli.go` / `:37` 惰性构建 |
| 注入链关键节点 | 宿主 stderr（TS 侧） | `SPECRUNE_PLUGIN_DEBUG=1` |
| **注入桥自身** | **不写 stderr** | 业务错误**带内**返回进 `hookResponse.Error`（req:backend/ipc-protocol#stream-ownership） |

**加日志前先答一句：写给谁看。** 本仓绝大多数「排障」需求由两个口覆盖——用户看 CLI stderr，开发者
看 `SPECRUNE_PLUGIN_DEBUG`。真的出现第三个受众（长期运行、无人盯终端）时再引入日志文件，并在本节
补落盘位置与轮转策略。

**日志消息与用户消息是两个受众，格式不混用**；本仓库的默认选择是「不记」而不是「记到某个文件」。

---

## 注入链的观测口在 TS 侧 {#ts-observability}

`SPECRUNE_PLUGIN_DEBUG=1` 时，桥把关键节点打到宿主 stderr，**这是注入链唯一的观测口**
（req:cli-contract#env-contract-table）：

- `specrune/piplatform/extension.ts` 的顶层 `DEBUG` 常量 — `const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1"`，
  同文件的 `debug(msg)` 内统一判断开关；
- `specrune/ocplatform/plugin.ts` 的顶层 `DEBUG` 常量 — 同一开关，`debug()` 同文件。两个宿主各持一份。

Go 侧**刻意不打日志**：桥是每轮对话都被拉起的短命进程，写日志文件既没有进程级的稳定路径（写路径
只有仓库内两个命名空间，见 req:backend/directory-structure#runtime-paths），也会在用户没开开关时
静默堆积。

---

## 什么必须记 {#must-log}

记在 **TS 侧 stderr**，绝大多数由 `debug()` 包一层，开关关闭时零输出：

- **降级事件**：注入回退到微缓存、跳过注入、熔断进入冷却——这些是「功能还在跑但少了东西」的静默
  失败，不记就无法归因（req:backend/error-handling#degradation-contract）。
- **子进程生命周期**：spawn 成功 / 异常退出 / 熔断进入冷却。**没有日志文件兜底**，这些事件只能靠
  `SPECRUNE_PLUGIN_DEBUG` 打到 stderr。

### 熔断的冷却告警不经 `debug()`

熔断进入冷却时额外打一条 **`process.stderr.write` 直写**的告警（pi `extension.ts` 的
`HookBridge.noteFailure`、oc `plugin.ts` 的 `HookBridge.noteFailure`）。冷却是用户**可感知**的行为改变——「规范注入静默降级了」用户没理由知道，但
「接下来的 30 秒不会重试」必须知道。

**告警文案必须同时覆盖「启动失败」与「超时未回」两类故障**：只写「无法启动」时，超时熔断会打出一条
与真实故障相反的日志，而排障第一步就是读它。契约细节见
req:backend/ipc-protocol#breaker-contracts。

---

## 什么不记 {#must-not-log}

- 每轮注入的正常成功（高频噪声，快照系统才是注入的可观测面，req:injection-chain#injection-snapshot）。
- 敏感内容：令牌、会话正文不进日志。
- `--json` 路径的任何东西（机器输出禁止接触样式层，req:cli-contract#cli-interaction-style）。

---

## CLI 面向用户的部分 {#cli-user-facing}

- 结果走 `App.Stdout`，错误走 `App.Stderr`；成功路径安静（Unix 惯例）。
- **`--json` 是硬边界**：`--json` 路径不调用 `ui`，机器输出里混进 ANSI 或人话都是契约破坏
  （req:backend/cli-command-surface#json-bypass-discipline）。
- 错误消息规范见 req:backend/error-handling#user-facing-messages。

---

## 前端（web/）——已随前端迁出废弃 {#web-retired}

本仓库不再分发浏览器侧代码，此日志面随之消失；原节内容（SSE 解析失败丢弃当条、接口失败回退空默认
值、异常不往 console 刷循环错误）已迁至 github.com/52mzd/SpecRune 的 fork 侧自行承载。
