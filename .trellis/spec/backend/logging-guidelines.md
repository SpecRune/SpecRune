# 日志与可观测性

> 覆盖输出目标、注入链观测口、降级事件的记录方式。原则：日志给**排障**用，
> 不给「正常路径打点」用；成功路径安静，故障路径可观测。

---

## Go 侧没有日志层——只有两个输出流

> **2026-09-29 全文重写。** 本文件上一版整节讲「用注入式 `log.Logger`，不用
> 全局 logger」，并给出 `trellis/paths.go` 的 `ResolveRepoRoot`、
> `mem/filter.go` 的 `NewFilter(logger *log.Logger)` 两个范本。**这三个东西在代码里
> 一个都不存在**：`rg "log.Logger" core` 零命中，`rg '"log"' core` 唯一命中是
> `trellis/git.go:100` 的 `git log --oneline` 字符串常量。`core/` 从未 import 过
> `log` 包，构造函数也从不接 logger 参数。
>
> **留下的纪律**（比「注入 logger」更重要的那条）：日志消息与用户消息是**两个
> 受众**，格式不混用；本仓库的默认选择是「不记」而不是「记到某个文件」。

实际结构是：`cli.App` 持有 `Stdout` / `Stderr` / `Stdin`（`cli/cli.go:24-29`），
全部输出经它流出。控制台服务另有一个 `Options.Logger io.Writer`，缺省
`io.Discard`（`console/console.go:47,62-64`）——**那是访问日志位，不是业务日志**，
当前代码没有任何写入点。

| 内容 | 去向 | 定位方式 |
|------|------|----------|
| CLI 正常结果 | `App.Stdout` | `cli.App` 字段 |
| CLI 错误 | `App.Stderr` | 同上 |
| 含样式 token 的行 | `App.Stdout` / `App.Stderr` 绑定的 `ui.Env` | `cli.go:31-34` 惰性构建的 `uiOut` / `uiErrEnv` |
| 注入链关键节点 | 宿主 stderr（TS 侧） | `SPECRUNE_PLUGIN_DEBUG=1` |

**加日志前先答一句：写给谁看。** 本仓绝大多数「排障」需求由两个口覆盖——用户看
CLI stderr，开发者看 `SPECRUNE_PLUGIN_DEBUG`。真的出现第三个受众（长期运行、
无人盯终端）时再引入日志文件，并在本节补落盘位置与轮转策略。

## 注入链的观测口在 TS 侧

`SPECRUNE_PLUGIN_DEBUG=1` 时，桥把关键节点打到宿主 stderr，**这是注入链唯一的
观测口**（需求规格 §13.3）：

- `trellis/piplatform/extension.ts:77` — `const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1"`
- `trellis/piplatform/extension.ts:79` — `debug(msg)` 包装函数
- `trellis/ocplatform/plugin.ts:295` — 同一开关，两个宿主各自一份

Go 侧**刻意不打日志**：桥是每轮对话都被拉起的短命进程，写日志文件既没有
进程级的稳定路径（写路径只有仓库内 `.trellis/.specrune/` 一层，
见 storage-guidelines.md），也会在用户没开开关时静默堆积。

## 什么必须记

记在 **TS 侧 stderr**，全部由 `debug()` 包一层，开关关闭时零输出：

- **降级事件**：注入回退到微缓存、跳过注入、熔断进入冷却——这些是「功能还在
  跑但少了东西」的静默失败，不记就无法归因（error-handling.md 降级契约）。
  熔断冷却期还会额外打一条**不经 `debug()` 包装**的 stderr 告警
  （`extension.ts:261-269`，`process.stderr.write` 直写），因为冷却是用户
  可感知的行为改变。
- **子进程生命周期**：spawn 成功 / 异常退出 / 熔断进入冷却。**没有日志文件兜底**，
  这些事件只能靠 `SPECRUNE_PLUGIN_DEBUG` 打到 stderr。

> **2026-09-27 退役**：「探针与自愈（AF_UNIX 探测结果、套接字残骸清理、守护进程拉起）」
> 与「仓库注册 / watch 触发」两类随守护进程删除**整体失效**——探针对象、套接字残骸、
> 跨仓库注册表、fsnotify watcher 都不复存在（需求规格 §10.5 / §26.1）。
> **留下的教训**：「探针 + 可操作报错，不静默降级」这条做法本身继续有效，
> 只是探针对象没有了；stdio 管道在旧系统上同样可用，故无最低系统版本约束。
> 另：上一版称生产日志写用户级缓存目录的 `daemon.log`，随 `internal/daemon/`
> 整包删除——**没有常驻进程就没有进程级日志文件**。

## 什么不记

- 每轮注入的正常成功（高频噪声，快照系统才是注入的可观测面，
  需求规格 §4.4）。
- 敏感内容：令牌、会话正文不进日志。
- `--json` 路径的任何东西（机器输出禁止接触样式层，§20）。

## CLI 面向用户的部分

- 结果走 `App.Stdout`，错误走 `App.Stderr`；成功路径安静（Unix 惯例）。
- **--json 是硬边界**：`cli.go:37-38` 明写「`--json` 路径不调用 `ui`」，
  机器输出里混进 ANSI 或人话都是契约破坏。
- 错误消息规范见 error-handling.md——日志消息与用户消息是两个受众，不混用格式。

## 前端（web/）——已随前端迁出废弃（2026-09-30）

本仓库不再分发浏览器侧代码，此日志面随之消失；原节内容（SSE 解析失败
丢弃当条、接口失败回退空默认值、异常不往 console 刷循环错误）已迁至
github.com/52mzd/SpecRune 的 fork 侧自行承载。
