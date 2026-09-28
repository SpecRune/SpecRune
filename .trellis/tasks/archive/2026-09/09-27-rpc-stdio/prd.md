# 移除守护进程与 RPC，注入链改为常驻 stdio 子进程

> **终态说明（2026-09-28 收口）**：标题保留「常驻」是历史原貌——该方案已被
> 实测推翻，终态为 **per-call（每帧一进程、用完即毁）且缓存整条删除**。
> 见文末「执行结果」的 D6/D7 与正文 Goal/R1/R2 的对照；正文不改写，它是决策记录。

## Goal

把 SpecRune 的注入链从「全局单例守护进程 + AF_UNIX 套接字 + 自研 JSON-RPC」改成
「宿主进程各自 popen 一个常驻 `specrune hook-serve` 子进程 + stdio 帧」，
然后删掉整个守护进程层。净减约 3,700 行 Go，消掉一整类进程/套接字/令牌故障。

**价值不只是行数**：守护进程唯一不可替代的能力是 §25 会话上下文缓存，而缓存只需要
「一个活得够久的进程」，不需要「一个跨进程共享的进程」。换成父子同生共死的子进程后，
2026-09-25 递归拉起事故（两分钟倍增出上百进程）的整类成因在结构上消失。

## 已确认事实

以下全部来自本仓库代码与规格，不含推测。

### 1. 守护进程有四类客户端，没有一类是正确性必需的

| 客户端 | 锚点 | 移除后 |
|---|---|---|
| Go CLI 自调（20 处 `a.call`） | `cli/cli.go:476-486` | 17 处已有进程内 fallback，升为唯一路径；3 处 `local=nil` 见下 |
| OpenCode 插件 | `ocplatform/plugin.ts:190` `DaemonClient` | 改 popen `hook-serve`，复用 Pi 侧已有实现 |
| Pi 扩展 | `piplatform/extension.ts:120` | **已经是 stdio `hook-serve`，零改动** |
| 看板 console | `console/console.go:284,485` | 已有 `--no-daemon` 读盘模式 + 5s tick（`cli/daemon.go:376`、`console.go:161,312-324`） |

3 处硬依赖（`local=nil`）中，2 处是假依赖、1 处是死的：

- `repo.register` / `repo.unregister`（`cli/misc.go:360,382`）：注册表本质是
  `repos.json` 一个文件，内存副本是守护进程带来的**危害**而非能力。
- `subagent.list`（`cli/misc.go:669`）：handler 返回常量 `[]`（`daemon/handler.go:126-130`），
  自研 spawn 链路删除后已无生产者。

### 2. 38 个 RPC 方法里 10 个零调用者

`daemon.reload`、`workflow.phase`、`task.rename`、`task.listContext`、`task.validate`、
`task.setBranch`、`task.setScope`、`task.setMeta`、`snapshot.get`、`snapshot.diff`
—— 服务端仍在 dispatch，全仓库无客户端。`docs/功能对比-与上游Trellis.md:253,256`
已把它们标为偏离。其中 8 个在 CLI 侧已有直连 `trellis.*` 的等价实现。

### 3. 唯一真会退化的是 §25 缓存，且有更便宜的补法

`daemon/sessionctxcache.go`：TTL 1s（`:21`）、上限 256 条（`:26`）。
`BuildSessionContext` 每次跑 git（status / for-each-ref / log），**实测净成本 372ms**
（`需求规格.md:236` 勘误：原 200ms 预算从来没成立过）。

- 缓存搬进常驻子进程在本仓库**已有先例**：`plugin.ts:198` 已有 16 条 LRU 微缓存
  （失败降级路径），Pi 侧 `extension.ts:503-519` 已有 `stableCache`/`lastTurn`（16 条上界）。
  单仓库场景下「daemon 缓存」与「子进程缓存」是同一个东西。
- **失效质量会下降**：现在 `broadcastStateChanged`（`daemon/server.go:301-320`，
  9 个调用点）是唯一失效漏斗；改后 `task start` 跑在另一个短命进程里，
  子进程永远听不到，失效退化为纯 TTL。
- **补法比现状更简单**：写操作在 `.trellis/.runtime/` 落一个带 mtime 的哨兵文件，
  子进程每次请求 `os.Stat` 一次（~0.1ms）比对 mtime。省掉 226 行 fsnotify
  （`daemon/watch.go`）+ 9 处 broadcast 收口，且 CLI 写操作天然被覆盖——
  现在的 watcher 恰恰看不见 CLI 写操作（这正是它需要 broadcast 漏斗的原因）。

### 4. `repo.*` 的内存副本是危害，删掉即修好

`需求规格.md:1182-1190` 与 `cli/misc.go:392-400` 记录：守护进程把名单存在内存里，
CLI 本地兜底改完文件后，下一次持久化会把死路径原样写回——用户却已看到「已清理」
（2026-09-27 实测）。没有进程持有内存，`repos.json` 天然是唯一真相。
§22.2 整节 cautionary tale 与「prune 必须经 RPC」的约束随之消失。

### 5. 可删体量（实测行数）

| 组件 | 行数 | 处置 |
|---|---|---|
| `internal/daemon/` prod | 2,353 | 全删 |
| `internal/ipc/jsonrpc.go` | 319 | 全删 |
| `internal/ipc/methods.go` | 443 | 大部分；`*Params`/`*Result` 类型被 CLI 结构体引用，需保留 |
| `internal/ipc/frame.go` | 78 | **保留**（`hook-serve` 在用） |
| `platform/afunix.go` + `peercred*` | 273 | 全删 |
| `platform/lock.go` | 127 | 全删（只护 daemon 单例） |
| `platform/autostart*` | 338 | 全删（语义就是「登录时拉起 `daemon run`」） |
| `internal/console/` prod | 1,209 | **保留**，改为自带 fsnotify 或接受 5s tick |
| 净减 | **≈ 3,700** | 新增约 100 行（hook-serve 加缓存 + 哨兵 + 插件侧 stdio 客户端） |

### 6. 现有测试挡不住这次改动

`ocplatform/plugin_contract_test.go:8-14` 说明 TS 无运行时，5 条全是**文本断言**；
换 transport 一条都不会红。唯一真跑往返的是
`cli/hookserve_test.go:44` `TestHookServeRoundTrip`。**改之前应先扩它**，
否则改完没有任何自动验证能说明没坏。

### 7. 结构性收益：递归拉起事故消失

2026-09-25 事故根因是 spawn 一个 detached 全局进程
（`daemon/client.go:279-281` 注释记录，为此加了 `SPECRUNE_NO_DAEMON_SPAWN` 闸门）。
改成「spawn 我自己的子进程」后父子同生共死，该类事故不可能再发生，
`SPECRUNE_NO_DAEMON_SPAWN` 可随之删除。

### 8. Pi 侧至今没吃到 §25 的预算分档（本次顺带修掉的活 bug）

§25.2 定的分档是「`session.context` 800ms，其余 200ms」。OpenCode 侧落实了
（`plugin.ts:374-375` 两个常量、`:525` 显式传高档）。Pi 侧**没有**：

```typescript
// extension.ts:46-51 —— 单一常量，send() 对所有方法统一使用
const CONTEXT_DEADLINE_MS = 200;
// extension.ts:238    —— session.context 与 workflow.state 共用
}, CONTEXT_DEADLINE_MS);
```

`send()` 不区分方法，所以 Pi 的 `session.context` 仍是 200ms 对 372ms 实测成本。
按 §25.1 自己的推理，**Pi 的稳定段与易变段至今每轮静默超时**，症状与修复前
的 OpenCode 完全一样，只是没人再测一遍（`plugin_contract_test.go:5` 个用例
全在 ocplatform，piplatform 侧无预算断言）。

两个宿主即将共用同一个 `hook-serve` 桥，预算分档必须在**桥这一侧**统一，
而不是让两个 TS 侧各写一份常数。

### 9. Pi 侧 hook-serve 协议不是 JSON-RPC

`extension.ts:241` 的 `encodeFrame({id, method, params})` 不发 `jsonrpc` 字段、不发 `token`；
`:212` 把 `error` 当裸字符串读，而 `ipc.Error` 是对象。两侧形状不兼容——
这不是 bug（`cli/hookserve.go:75-79` 明写「刻意不走守护进程」），但改造时
不能假设可以复用 `ipc/jsonrpc.go`。

## Requirements

### R1 注入链统一为常驻 stdio 子进程

- OpenCode 插件改为 popen `specrune hook-serve`，stdio 双向管道，
  协议与分帧对齐 Pi 侧 `HookBridge`（`extension.ts:113-248`）。
- 子进程绑定宿主生命周期，宿主退出即随之退出，不做 detached。
- 沿用现有熔断语义：连续 3 次 spawn 失败 → 冷却 30s（`plugin.ts:116-120`、
  `extension.ts:70-71,152-158`）。
- 保留 `plugin.ts:198` 的 16 条微缓存作为失败降级路径。

### R2 缓存与失效

- `sessionctxcache` 移入 `hook-serve`，TTL 与上限沿用（1s / 256）。
- 失效改为哨兵文件 mtime 比对，删除 `daemon/watch.go` 与 `broadcastStateChanged`。
- 缓存键沿用 `cleanPath + "\x00" + contextKey`（`sessionctxcache.go:60-62`），
  NUL 分隔的防路径歧义理由保留。

### R2.1 预算分档在桥这一侧统一（顺带修 Pi 的活 bug）

见「已确认事实 8」。这是 §25.2 已经授权的修复，不是本次新增的需求，
但必须落在**桥**上而不是两个 TS 侧各写一份常数——两个宿主即将共用同一个
`hook-serve`，预算只有一个来源：

- `session.context` → 800ms，其余方法 → 200ms，与 §25.2 表格一致。
- 生效点在 `cli/hookserve.go` 侧（按方法查表），TS 侧不再自带 deadline 常数；
  扩展只保留「等不到响应就降级」的超时兜底。
- `plugin.ts:374-375` 的两个常量删除（改为不在 TS 侧判定），
  `plugin_contract_test.go` 对应断言同步调整。
- 验收：Pi 侧 e2e 首次出现「注入 STABLE / 易变段」两行，
  而不再只有面包屑（§25.1 描述的正是这个症状）。

### R3 跨进程自调用塌陷

- `cli/cli.go:476-486` 的 `a.call` 间接层删除，20 处调用点改为直接调
  `trellis.*` / `cli` 内的进程内实现。
- 10 个死方法从 `ipc/methods.go` 与 `daemon/handler.go` 移除。
- `session.handshake` 随守护进程一起消失（协议版本协商失去对象）；
  其 `repoRegistered` 副作用按 R4 重新安置。

### R4 删除仓库注册表（已决策：脚手架，删）

- 删除 `repos.json` 及其全部读写路径：`cli/misc.go:296-437` `cmdRepo`（4 个子命令）、
  `cli/misc.go:727-731` 注册表 fallback、`daemon/repo.go`（240 行）、
  `ipc` 的 `repo.*` 4 个方法常量与 handler 分支。
- 规格 §22 / §22.2 标「已废弃」，编号不重排。
- **连带消失**：`session.handshake` 的 `repoRegistered` 副作用没有了对象——
  handshake 本身随守护进程一起删除（见 R3）。
- **净效果**：§22.2 记录的「清理了但守护进程又把死路径写回」这一整类静默出错
  从此不可能发生。死路径积累问题回到「用户自己管文件」的常态。

### R5 看板去守护进程化

- 看板在无守护进程下必须仍能工作：`--no-daemon` 读盘 + 5s tick 已是既有实现
  （`cli/daemon.go:376`、`console/console.go:161,312-324,543`），
  本任务需保证它成为**唯一**路径而非降级分支。
- 删掉 SSE / `daemon.status` / `subagent.list` 客户端调用
  （`console.go:172-201,284,485`）与 `daemon/notify.go`（127 行）。
- 看板只服务当前 cwd 的仓库，不做跨仓库聚合（承 D1）。

### R6 删掉看板的守护进程状态区，改显构建版本（D3）

`web/src/types.ts:167` 的 `daemon: StatusResult` 与 `:36` 的 `daemonVersion`
无数据源。删除以下 UI 元素，不留占位：

| 位置 | 内容 | 处置 |
|---|---|---|
| `web/src/app.ts:93` | 状态点 `<span class="muted daemon">` + 「守护进程」文案 | 删 |
| `app.ts:317` | 版本号取自 `s.daemon.daemonVersion` | 改为读构建期常量（`specrune version` 的同一来源） |
| `app.ts:319-325` | pid / 运行时长 / 文件监听器状态 | 删 |
| `app.ts:330-331` | 控制台地址 / 协议版本 | 删 |
| `app.ts:286` | 子代理计数（`subagent.list` 恒返回 `[]`，本就恒为 0） | 删 |
| `web/src/types.ts:36,167-168` | `daemonVersion` / `daemon` / `daemonUp` 字段 | 删 |

**这是纯删减，不是替换成别的东西**：删掉守护进程后「后台有没有东西在跑」这个
问题恒为「无」，任何替代显示都是在一个不存在的问题上撒谎。`web/` 是前端子项目，
改完需确认其构建产物 `internal/console/webroot/assets/` 同步更新。

### R7 契约与文档同步（AGENTS.md 要求先改规格）

- `docs/需求规格.md`：§3.2（单例/自启）、§3.3（38 行方法表）、§3.4、§4.3-3、
  §4.4-4.5、§10.2（AF_UNIX）、§10.4、§10.7、§10.11（令牌轮换）、§13.3
  （`SPEC_RUNE_SOCKET`）、§20、§22/§22.2、§23、§24、§25。
  **§N 编号只追加不重排**，被移除的节保留编号并标「已废弃」。
- `.trellis/spec/backend/`：`directory-structure.md`、`error-handling.md`、
  `index.md`、`logging-guidelines.md`、`quality-guidelines.md` 五份均提到 daemon。
- `docs/功能对比-与上游Trellis.md:62,65,92,108,252-274`。
- 环境变量契约：`SPEC_RUNE_SOCKET`、`SPECRUNE_NO_DAEMON_SPAWN` 删除；
  `SPECRUNE_BIN`、`SPECRUNE_REPO`、`SPECRUNE_PLUGIN_DEBUG` 保留。
  `core/internal/cli/env_contract_test.go:56` 需同步。

### R6 删除清单

- `internal/daemon/` 整目录、`internal/ipc/jsonrpc.go`、
  `platform/afunix.go`、`platform/peercred*.go`、`platform/lock.go`、
  `platform/autostart*.go`。
- CLI 命令族：`daemon run/start/stop/status/logs/restart/install-autostart/uninstall-autostart`
  （`cli/daemon.go` 446 行）。连带 `cli/help_test.go`、`cli/parity_test.go:56,64`、
  `cli/entrypoint_test.go:13,52`、`cmd/specrune/main.go:3` 的单二进制说明。
- `cli/misc.go:296-437` `cmdRepo`（依 Q1 结论）、`:646-710` `cmdSubagent`、
  `:727-757` 注册表 fallback + `ensureDaemonForConsole`。

## Acceptance Criteria

- [ ] `core/internal/daemon`、`platform/afunix.go`、`platform/peercred*.go`、
      `platform/lock.go`、`platform/autostart*.go` 在仓库中不存在。
- [ ] `grep -ri "daemon" core/` 除历史注释外无命中；`specrune daemon` 子命令不存在。
- [ ] `go build ./...` + `go vet ./...` 在 Windows 通过（仓库 spec 要求双平台）。
- [ ] `go test ./...` 全过，且**新增**的 hook-serve 往返测试覆盖：
      split 模式、缓存命中、哨兵 mtime 变化后失效、子进程异常退出后重建。
- [ ] OpenCode 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run` 下
      STABLE 与 VOLATILE 两段都正确注入（§23.2 验收口径）。
- [ ] 守护进程缺席时，注入链**完整工作**——这是 `hook-serve` 存在的原意
      （`cli/hookserve.go:75-79`），改造后必须继续成立。
- [ ] 连续两轮注入（间隔 > 1s，触发 git 变化）时 volatile 段的 GIT STATUS 是最新的
      ——验证哨兵 mtime 失效管道有效，不吃纯 TTL 的亏。
- [ ] `specrune console` 在无守护进程下能启动并正确显示任务状态。
- [ ] `specrune task start` 后 1s 内的下一次注入不显示旧任务状态
      ——覆盖 Q 中已知的失效质量退化点。
- [ ] `docs/需求规格.md` 相关节已改写或标「已废弃」，编号未重排。
- [ ] `go build` 产物的净减少量 ≥ 3,000 行 prod Go（用 `cloc` 或等价手段计量）。

## Out of Scope

- 不改 `trellis` 包的领域逻辑（任务、会话、快照、git 读取）。
- 不改 Pi 扩展的注入语义（它已经是 stdio，只在必要时对齐协议细节）。
- 不改子代理派发链路（`subagent.list` 本就是常量空集，无可派发逻辑）。
- 不优化 `BuildSessionContext` 本身的 372ms（缓存解决的是重复付，不是首次付）。
- 不动 OpenCode 上游的 plugin API。

## Risks

| 风险 | 缓解 |
|---|---|
| 插件行为改动无自动验证（`plugin_contract_test.go` 全是文本断言） | 改之前先扩 `TestHookServeRoundTrip`；e2e 仍是唯一护栏 |
| 缓存失效质量下降（子进程听不到其他进程的写） | 哨兵 mtime 比对；R2 已列为硬要求 |
| 多窗口 / 多仓库并发的性能：N 个宿主 = N 个子进程 = N 份冷缓存 | 单仓库下 N=1；可接受，需在 spec 中写明 |
| `methods.go` 类型被 CLI 结构体引用，不能整文件删 | 保留类型定义，只删方法常量；implement 时逐个确认 |

## Key Decisions

- **D1（2026-09-27）**：`repos.json` + `specrune repo *` 判定为**守护进程长出来的脚手架**，
  全部删除。多仓库聚合不是需求。连带后果：§22/§22.2 标废弃；
  `session.handshake` 的 `repoRegistered` 副作用失去对象；看板只服务当前 cwd 仓库。
- **D2（2026-09-27）**：**无迁移负担**——项目尚未发布，不存在存量安装。
  `platform/autostart*`（338 行）彻底删除，不保留 Unregister 路径，
  不加迁移命令。归零而非减到 120 行。
  顺带说明：现有 `lifecycle.go` 的 uninstall 已存在同类缺口（不清
  `daemon.sock`/`pid`/`token`/`lock`），删掉 daemon 后该缺口自动消失。
- **D3（2026-09-27）**：看板顶部的守护进程状态区**整块删除**，不留占位；
  版本号改从构建期常量（`specrune version` 同一来源）显示。
  理由：删掉守护进程后「后台有没有东西在跑」恒为「无」，
  任何替代显示都是在为一个不存在的问题撒谎。
- **D4（2026-09-27，用户已确认）**：看板的 SSE 推送退化为既有的
  5s tick（`console.go:511,543` 的注释明写这是设计好的降级路径），
  删除 `daemon/notify.go`（127 行）。不为一个人眼看板加 30 行 fsnotify。
  已在 R5 中列为实现约束，并在 `09-27-spec-daemon-retire` 的 S1 续表
  （§6.1-7 / §18 SSE / §3.1 三处）与 T5 中作为前置约束引用。
- **D5（2026-09-27）**：拆成三个任务执行，本任务为父任务只做总纲与决策记录。
  - `09-27-spec-daemon-retire`（P1）——只改文档，为后两个定契约。
  - `09-27-stdio-bridge-switch`（P1）——切注入链，**两条路同时活着**，可独立 e2e 与回滚。
  - `09-27-daemon-teardown`（P2）——动刀删除。
  切分理由：合成一笔约 4,000 行 diff 时，中间过程无法独立验证，
  e2e 一旦失败分不清是新注入链坏了还是删除搞坏了别的东西。
  任务 2 结束时的「双路并存」状态就是回滚点。

## 执行结果（2026-09-28 收口）

四个子任务全部归档：`spec-daemon-retire` → `stdio-bridge-switch` →
`inject-bridge-behavioral`（补三项行为级取证，见 D6）→ `daemon-teardown`。

### 追加决策

- **D6（2026-09-28，实测推翻）**：**per-call 取代常驻，进程内缓存整条删除**
  （`stdio-bridge-switch` 的 `b25ef38`，规格 §26 改写）。推翻依据是实测中位数
  （各 5 次）：per-call 现开进程 385ms；常驻首次 378ms；常驻 TTL 1s 内命中 0ms；
  常驻睡 1.5s 后 367ms。那 0ms 要在 1 秒内连打两帧才测得出，而 `session.context`
  全仓仅 1 个调用点、每轮一次、轮次间隔秒到分钟——TTL 1s 遇秒级间隔缓存永不命中，
  常驻每轮白养，唯一收益从未兑现。**正文 R2（`sessionctxcache` 移入 hook-serve +
  哨兵 mtime 失效）随之作废**：哨兵与缓存一并删除（`cli/sessionctxcache.go` 215 行 +
  测试 188 行），失效质量问题因「新进程无状态」而消失。R2 原文保留作决策记录。
- **D7（2026-09-28）**：**R1 的「常驻子进程」改为每帧 spawn 一个、用完即毁**。
  熔断语义（3 次/30s）与 16 条微缓存（仅失败降级，不是加速器）保留；
  `stdout close` 快败新增（超预算退出/崩溃/半截帧时不再干等 1.5s 兜底）。
  同批修掉三个「长命进程状态需新鲜」类 bug：读 deadline 周期性杀桥、
  哨兵对某参数类型静默失效、改名路径不落哨兵。

### AC 逐条证据

| # | AC | 状态 | 证据 |
|---|---|---|---|
| 1 | 5 类文件不存在 | ✅ | teardown 复核：`internal/daemon/`、`afunix*|peercred*|lock|autostart*` 已删（点名类别 31 文件，全任务 D 状态共 45 文件；提交信息里的「78 文件」是**改动**文件数口径，非删除数） |
| 2 | `grep -ri daemon` 无实质命中 + `daemon` 子命令消失 | ✅ | 收口复核 5 文件 10 行（较 check pass 的 9 行多出 `console.go:18` 的 specrune-daemon 历史注释）——逐条为历史注释或反向守护断言，无实质命中；`specrune daemon` → 未知命令 |
| 3 | `go build` + `go vet` Windows 通过 | ✅ | 独立复跑 exit 0；`GOOS=linux` 交叉 build/vet 亦 0 |
| 4 | `go test` 全过 + hook-serve 往返测试 | ✅（口径随 D6 调整） | 原「缓存命中、哨兵 mtime 失效」两类用例随缓存删除作废；实际落地 5 个 per-call 用例（独立性/子进程死后重建/split/预算/往返），全绿 |
| 5 | OpenCode e2e：STABLE+VOLATILE 两段注入 | ✅ | `stdio-bridge-switch` 实测两行；teardown 后复跑仍输出（注入 STABLE 365B + 易变段 1632B），模型回 OK |
| 6 | 守护进程缺席下注入链完整工作 | ✅ | `stdio-bridge-switch` check 阶段会话内实测：停 daemon 后 OpenCode e2e 两行齐出（该次运行的持久化日志未留存，此为会话记录证据；旁证 `Temp\opencode\e2e4.log` 两行齐出且无降级行） |
| 7 | 间隔 >1s 两轮注入 GIT STATUS 现算 | ✅ | `stdio-bridge-switch` AC4 探针实测第 1 轮不含 probe（False）/ 第 2 轮含（True）；check pass 复核产物时间 7:32 晚于 per-call 提交 6:53——即该实测是 **per-call 后**的复跑，现算结论与终态一致（原「哨兵阶段」归属无法从产物确认，已修正） |
| 8 | console 无 daemon 启动显示任务状态 | ✅ | teardown 实起看板：`/api/status` 200 无 daemon 键、`/api/subagents` 恒空集、SSE `event: tick` |
| 9 | task start 后 1s 内注入不显旧状态 | ✅ | CURRENT TASK/工作区状态属**易变段**，每轮经桥现算（无跨请求状态）；pi-b3 实测印证：稳定段吃缓存（spawn=2）而易变段每轮走桥。桥失败时稳定段回退 16 条微缓存（Pi 侧 stableCache 为先查缓存）。原「哨兵 mtime 失效」退化点随 D6 缓存删除连根消失 |
| 10 | 规格标废弃、编号未重排 | ✅ | `spec-daemon-retire` 定契约 + teardown 段3 墓碑化；收口时核过 `-8` 行全为行内改写，无 `##` 标题删除、§N 零重排 |
| 11 | 净减 ≥3,000 行 prod Go | ✅ | 提交信息口径 **5,344 行**（tracked +100/-5,495 + `cli/console.go` 51 行回补）；check pass 复算 console.go 实为 58 行 → **5,337 行**（「untracked」是测量时状态，该文件随后已 tracked）。两口径均 ≥3,000，结论不受影响 |

### 遗留项核验（2026-09-28 补验，已闭合）

- **Pi 注入内容确实到达模型**：**已于 2026-09-28 14:54 补验通过**。首轮
  `inject-bridge-behavioral` 11 次尝试全被配额/403 拒（zai 429 于
  2026-09-28 22:11:38 重置，opencode 403）——注入侧 11/11 出现两行，失败纯在
  模型调用层。用户将 pi 默认模型改为 `opencode/space-bunny-free` 后一次成功：
  `--no-tools` 禁工具，模型仅凭系统提示注入内容复述出 5 项独有事实（开发者 /
  Spec 层 / 归档模板 / 最近提交 hash / journal 行数）。证据
  `Temp\opencode\bridge-evidence\results\b4-verify-*.txt`。
- 熔断/close 快败/微缓存三项的行为级证据由 `inject-bridge-behavioral`
  补齐（AC1-4 全过、check pass 判定无自证陷阱），证据文件同上目录。
