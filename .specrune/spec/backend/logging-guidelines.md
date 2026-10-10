# 日志与可观测性

> 覆盖输出目标、注入链观测口、降级事件的记录方式。原则：日志给**排障**用，
> 不给「正常路径打点」用；成功路径安静，故障路径可观测。

---

## Go 侧没有日志层——只有两个输出流 {#two-output-streams}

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
全部输出经它流出。**这就是全部**——本仓库不存在第二个输出目标，
也没有任何形式的日志文件。

| 内容 | 去向 | 定位方式 |
|------|------|----------|
| CLI 正常结果 | `App.Stdout` | `cli.App` 字段 |
| CLI 错误 | `App.Stderr` | 同上 |
| 含样式 token 的行 | `App.Stdout` / `App.Stderr` 绑定的 `ui.Env` | `cli.go:31-34` 惰性构建的 `uiOut` / `uiErrEnv` |
| 注入链关键节点 | 宿主 stderr（TS 侧） | `SPECRUNE_PLUGIN_DEBUG=1` |
| **注入桥自身** | **不写 stderr** | 业务错误**带内**返回进 `hookResponse.Error`，见 [ipc-protocol.md](./ipc-protocol.md) §4 |

**加日志前先答一句：写给谁看。** 本仓绝大多数「排障」需求由两个口覆盖——用户看
CLI stderr，开发者看 `SPECRUNE_PLUGIN_DEBUG`。真的出现第三个受众（长期运行、
无人盯终端）时再引入日志文件，并在本节补落盘位置与轮转策略。

> **2026-10-05 修正（区分两种失效）**：本节上一版在**生效正文**里写了
> 「控制台服务另有一个 `Options.Logger io.Writer`，缺省 `io.Discard`
> （`console/console.go:47,62-64`）」。该文件**不存在**——
> `Test-Path core/internal/console` → `False`；`rg "Logger io.Writer" core/internal`
> → 零命中。
>
> | 引用 | 状态 | 处置 |
> |------|------|------|
> | console 整包 | **文件已删**（v0.4.0，与 platform 包同批） | 移到下方退役注，示范写法 |
> | `console/console.go:47,62-64` 的**具体行号** | **从未复核、写错** —— 行号是照着一个不存在的文件写的，无法验证它对不对 | 不再引用任何行号；**教训**比示范写法更值钱，见下 |
>
> **教训**：把一条引用写进 spec 之后，它就没人再查了。见 error-handling.md
> 同一纪律（2026-09-29 复核记录）。**「继续有效」这种措辞会被下一轮当成既成事实
> 继续引用。退役段与生效段必须可区分。**

## 注入链的观测口在 TS 侧 {#ts-observability}

`SPECRUNE_PLUGIN_DEBUG=1` 时，桥把关键节点打到宿主 stderr，**这是注入链唯一的
观测口**（req:cli-contract#env-contract-table）：

- `trellis/piplatform/extension.ts:101` — `const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1"`
- `trellis/piplatform/extension.ts:103-104` — `debug(msg)` 包装函数
- `trellis/ocplatform/plugin.ts:315`（`debug()` 在 `:317-319`）— 同一开关，两个宿主各自一份

> **2026-10-05 行号修正**：上一版写的是 `extension.ts:77` / `:79` 与
> `plugin.ts:295`，实测三处均已漂移（现为 `101` / `103-104` / `315`）。
> 验证：`rg -n "SPECRUNE_PLUGIN_DEBUG" core/internal/trellis/piplatform/extension.ts
> core/internal/trellis/ocplatform/plugin.ts`。

Go 侧**刻意不打日志**：桥是每轮对话都被拉起的短命进程，写日志文件既没有
进程级的稳定路径（写路径只有仓库内 `.specrune/.state/` 一层，
见 storage-guidelines.md），也会在用户没开开关时静默堆积。

## 什么必须记 {#must-log}

记在 **TS 侧 stderr**，全部由 `debug()` 包一层，开关关闭时零输出：

- **降级事件**：注入回退到微缓存、跳过注入、熔断进入冷却——这些是「功能还在
  跑但少了东西」的静默失败，不记就无法归因（error-handling.md 降级契约）。
  熔断冷却期还会额外打一条**不经 `debug()` 包装**的 stderr 告警
  （`extension.ts:293-306` 的 `noteFailure()`、`plugin.ts:254-267`，
  `process.stderr.write` 直写），因为冷却是用户**可感知**的行为改变——
  「规范注入静默降级了」用户没理由知道，但「接下来的 30 秒不会重试」必须知道。
  告警文案**必须同时覆盖「启动失败」与「超时未回」**两类故障：只写「无法启动」
  时，超时熔断会打出一条与真实故障相反的日志，而排障第一步就是读它
  （`plugin.ts:250-253` 与 `extension.ts:290-292` 的注释是这条纪律的出处）。
- **子进程生命周期**：spawn 成功 / 异常退出 / 熔断进入冷却。**没有日志文件兜底**，
  这些事件只能靠 `SPECRUNE_PLUGIN_DEBUG` 打到 stderr。

> **2026-09-27 退役**：「探针与自愈（AF_UNIX 探测结果、套接字残骸清理、守护进程拉起）」
> 与「仓库注册 / watch 触发」两类随守护进程删除**整体失效**——探针对象、套接字残骸、
> 跨仓库注册表、fsnotify watcher 都不复存在（req:engineering#windows-go-implementation / req:architecture#injection-bridge-process-shape）。
> **留下的教训**：「探针 + 可操作报错，不静默降级」这条做法本身继续有效，
> 只是探针对象没有了；stdio 管道在旧系统上同样可用，故无最低系统版本约束。
> 另：上一版称生产日志写用户级缓存目录的 `daemon.log`，随 daemon
> 整包删除——**没有常驻进程就没有进程级日志文件**。

## 什么不记 {#must-not-log}

- 每轮注入的正常成功（高频噪声，快照系统才是注入的可观测面，
  req:injection-chain#injection-snapshot）。
- 敏感内容：令牌、会话正文不进日志。
- `--json` 路径的任何东西（机器输出禁止接触样式层，req:cli-contract#cli-interaction-style）。

## CLI 面向用户的部分 {#cli-user-facing}

- 结果走 `App.Stdout`，错误走 `App.Stderr`；成功路径安静（Unix 惯例）。
- **--json 是硬边界**：`cli.go:37-38` 明写「`--json` 路径不调用 `ui`」，
  机器输出里混进 ANSI 或人话都是契约破坏。
- 错误消息规范见 error-handling.md——日志消息与用户消息是两个受众，不混用格式。

## 前端（web/）——已随前端迁出废弃（2026-09-30） {#web-retired}

本仓库不再分发浏览器侧代码，此日志面随之消失；原节内容（SSE 解析失败
丢弃当条、接口失败回退空默认值、异常不往 console 刷循环错误）已迁至
github.com/52mzd/SpecRune 的 fork 侧自行承载。