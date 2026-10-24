# 系统架构

## 系统架构 {#architecture}

### 组件 {#components}

```
core/               Go module 根（独立 module 的理由见下方说明）
  go.mod              module specrune，`toolchain go1.27.1`
  cmd/
    specrune/        唯一可执行文件 `specrune`：命令 init / context / inject / task /
                     session / mem / snapshot / subagent /
                     update / uninstall / ablate / restore / platforms /
                     workflow（specs / packages 为查询类别名）
  internal/
    ipc/              LSP 式 Content-Length 分帧（stdio 桥与 cli 共用）——
                      `hook-serve` 在用的传输底座（`frame.go`）
    trellis/          规范索引、任务状态机、上下文编译、快照存储、会话记录、workflow
                      （原规划的 `internal/core`；包名沿用历史名，协议名不随目录改名，
                      见 req:engineering#metadata-rename-contract。纯逻辑部分不碰全局状态，可独立 `go test`）
      piplatform/     Pi 平台资产：`extension.ts` + `settings.json` + agents（`go:embed`，
                      init 落 `.pi/extensions/specrune/index.ts`——扩展是薄壳，
                      只解析项目根、按钩子转发、调 CLI，编译/快照逻辑全在 Go 侧
                      （req:injection-chain#injection-pipeline-hard-constraints），子代理运输层可插拔：GG/NB 双适配器，req:injection-chain#subagent-dispatch / req:subagents#subagent-transport-compat）
      ocplatform/     OpenCode v2 平台资产：`plugin.ts` + agents（`go:embed`，
                      init 落 `.opencode/plugins/specrune.ts`——走 `specrune hook-serve`
                      子进程的 stdio 帧管道，每次调用现开进程，req:architecture#injection-bridge-percall / req:architecture#bridge-no-cache）
    cli/              各子命令实现
    mem/              跨平台历史会话检索：各宿主 JSONL / SQLite 的读取、清洗、
                      下钻与关键词检索（req:scope#what-is-in-scope）
    jscompat/         与 JS 运行时逐位等价的原语（大小写折叠、UTF-16 长度、
                      时间戳语义），保证与上游互相认得对方写下的磁盘格式
    platform/         平台差异收敛点：**目录定位与进程存活探测**（build tag 分文件，
                      见 req:engineering#windows-go-implementation）

bin/                构建产物（gitignore 掉的 specrune[.exe] 与交叉编译包）
```

> **Go module 为什么放 `core/` 而不是仓库根**：Go 工具会递归遍历 module 根下的所有子目录，module 收敛在 `core/` 后，工具链的递归边界就是 module 根，`go build ./...` 与 `go vet ./...` 只扫 Go 代码，仓库其余目录（文档、任务、CI 配置）不进编译视野，边界清晰本身就是收益。

运行时数据**只有一层**：内容落在 `.specrune/.state/`（自有命名空间，与上游数据隔离，见 req:architecture#data-contract）；不存在「用户级目录里的全局状态」这一层（跨仓库层随守护进程消失，见 req:engineering#runtime-directory-retired 墓碑），故也不再有「运行时目录定位」问题（req:architecture#injection-bridge-process-shape）。

### 已退役：守护进程形态（2026-09-27） {#daemon-process-retired}

进程模型、通信协议（AF_UNIX + JSON-RPC 方法表）与守护进程生命周期/安全三节随守护进程一并删除，
现行形态见 req:architecture#injection-bridge-percall。锚点 `daemon-rpc-retired` /
`daemon-lifecycle-retired` 保留给既有引用方（含 req:engineering#go-engineering-constraints
的退役清单）。

### 已退役：守护进程通信协议（2026-09-27） {#daemon-rpc-retired}

见上节 req:architecture#daemon-process-retired。

### 已退役：守护进程生命周期与安全（2026-09-27） {#daemon-lifecycle-retired}

见上节 req:architecture#daemon-process-retired。

## 数据契约 {#data-contract}

采用 **读兼容上游格式 + 写自有扩展命名空间** 的策略：

- 能读：`.specrune/spec/`、`.specrune/tasks/`、`.specrune/workspace/`、`.specrune/config.yaml`、`.specrune/workflow.md`、`implement.jsonl` / `check.jsonl`；以及各宿主的本地会话记录（mem 专用，只读不改：各家 JSONL 与 SQLite 文件，见 req:scope#what-is-in-scope）
- 自写：内容统一写入 `.specrune/.state/`（快照、索引、任务状态、日志），并在其中做版本化，不覆盖上游已有字段。**只有这一层**，不存在「跨仓库」这一类自写数据（终态见 req:architecture#injection-bridge-process-shape）
- 目的：既能直接迁移现有项目，又不被上游 0.7.x 的格式演化绑定
- 备份/清理：`.specrune/.state/` 可整目录删除并自动重建，不影响规范与任务数据

---

## 注入链终态：per-call stdio 子进程桥 {#injection-bridge-percall}

本节是守护进程退役的**终态契约**，也是 `09-27-stdio-bridge-switch`（切链）与
`09-27-daemon-teardown`（删层）两个任务的实现依据。req:architecture#daemon-process-retired / req:architecture#daemon-rpc-retired / req:architecture#daemon-lifecycle-retired / req:engineering#transport-af-unix-retired /
req:engineering#runtime-directory-retired / req:engineering#go-engineering-constraints / req:cli-commands#stale-repo-prune / req:injection-runtime#opencode-rpc-injection 的墓碑全部指向本节。

### 注入链与进程形态 {#injection-bridge-process-shape}

- **每次调用 = 一个 `specrune hook-serve` 子进程，用完即毁**。宿主（Pi 扩展 / OpenCode 插件）
  在每次请求时 `spawn` 一个子进程，经 stdin/stdout 帧管道发一帧、读一帧，随即终止它。
  **不做逐轮复用**——复用原本只为省掉重复的上下文构建，而实测证明那个节省从不发生
  （req:architecture#bridge-no-cache 的推翻过程）。
- **父子同生共死，不做 detached**：子进程绑宿主生命周期，宿主退出即随之退出。
  这是本次改造的结构性收益——2026-09-25 递归拉起事故（spawn 一个 detached 全局进程，
  两分钟倍增出上百进程）整类成因在结构上消失，`SPECRUNE_NO_DAEMON_SPAWN` 闸门随之退休
  （req:cli-contract#env-contract-table 已删该变量）。
- **无常驻进程、无监听端口、无鉴权面**：桥只与自己的父进程通信，不接受任何外部连接。
  套接字路径长度（`UNIX_PATH_MAX`）、用户级运行时目录、访问令牌、peer credentials
  四类问题一并消失（req:engineering#transport-af-unix-retired / req:engineering#runtime-directory-retired / req:architecture#daemon-lifecycle-retired 墓碑）。
- **分帧沿用 LSP 式 `Content-Length`**（`ipc/frame.go` 保留，唯一理由就是它）：单次注入块
  可达数十 KB 且内容是 markdown + 代码块，换行分帧不安全。**协议与解析代码不改**，
  载体由 `net.Conn` 换成 `os.File`。
- **两个宿主共用同一座桥**：Pi 由 Node 启动、OpenCode 由 Bun 启动，stdio 管道在两者上
  行为一致，「只有 Bun 能直连套接字」的分叉不再是设计变量（req:injection-chain#injection-pipeline-hard-constraints）。
- **二进制定位**：`PATH` 查找 `specrune`，`SPECRUNE_BIN` 可覆盖（req:cli-contract#env-contract-table）。
  仍是单二进制的一个子命令（req:architecture#daemon-process-retired「单二进制」结论继续有效）。
- **`context.compile` 不走桥**：它非逐轮（一次派发一次调用），仍走异步 CLI 直调进程内实现
  （req:injection-chain#subagent-dispatch）。

### 预算分档在桥这一侧统一 {#bridge-budget-tiers}

**分档数字沿用 req:injection-chain#budget-tier-contract（不重新裁决）**：`session.context` **800ms**，其余方法（`workflow.state` 等）
**200ms**。变的是**生效点**：

- 档位表**只存在于 Go 侧**（`cli/hookserve.go` 侧按方法查表）。
- **TS 侧不再自带 deadline 常数**：`plugin.ts` 的 `DEFAULT_BUDGET_MS` / `SESSION_CTX_BUDGET_MS`
  与 `extension.ts` 的 `CONTEXT_DEADLINE_MS` 一并删除。扩展只保留「等不到响应就降级」的
  超时兜底，**不是**一个决定成败的预算值。
- **这顺带修掉一个活 bug**：`extension.ts` 的 `send()` 对所有方法统一用单一 200ms 常数，
  故 Pi 侧的 `session.context` **至今仍在每轮静默超时**（实测成本 372ms，req:injection-chain#budget-tier-background）——按
  req:injection-chain#budget-tier-background 自己的推理，Pi 的稳定段与易变段每轮都在丢。改造后 Pi 与 OpenCode 首次吃到同一份
  800ms 档。
- **超时的实现形态随进程形态一并改写**（2026-09-28）：per-call 下不存在「等下一帧」，
  于是**不再设任何读 deadline**——「给等下一帧的读设截止时间」正是 req:architecture#bridge-no-cache 列出的
  「读 deadline 杀死常驻桥」那类 bug 的成因。真正的取消落在两处：桥侧
  `serveHookRequest` 按方法查表判定耗时，超预算即结束服务（**进程退出**才是真取消，
  管道随之关闭、宿主挂起的读被解除，不做 `context` 竞速 + 假装取消）；宿主侧
  `BRIDGE_FALLBACK_MS` 到期即杀子进程。
- 桥**只给「写一帧响应」**设尽力而为的 deadline（`SetWriteDeadline`，5s）：载体是
  Windows 上从父进程继承来的管道句柄，不支持时静默跳过，且**正确性不依赖它成立**
  （2026-09-27 实测返回 `file type does not support deadline`）。
- **没有「销毁并重起」**：per-call 没有可重起的常驻实例，下一轮自然是另一个新进程
  （同 req:architecture#bridge-degradation-contract）。**不在坏流上继续读**这一条保留（`cli/hookserve.go` 的既有口径）。
- **验收口径**：Pi 侧 e2e 首次出现「注入 STABLE / 易变段」两行，而不再只有面包屑
  （req:injection-chain#budget-tier-background 描述的正是这个症状）。

### 无缓存：每次调用现开进程 {#bridge-no-cache}

**每次调用现开进程，进程内无缓存、无 TTL、无哨兵失效**——进程内缓存恒为空，也就没有
任何东西会陈旧。每次调用付一次完整成本（约 385ms：进程启动约 18ms + `BuildSessionContext`
约 372ms），这是**诚实的价码**，不是退化；缓存 TTL 1s 而轮次间隔秒到分钟，常驻缓存永不可能
命中（推翻常驻的实测见会话记录）。

**这是「长命进程里的状态需要保持新鲜」整类 bug 的根因修复**：常驻版曾有读 deadline 杀死
常驻桥、哨兵失效空操作、漏掉的写路径三条同族缺陷；新进程没有状态，就不需要新鲜。**per-call
是根因修复，不是绕过。**

**关键取值**：

- `session.context` 全仓只有 1 个调用点（`plugin.ts` 的 `injectContext`，`mode=split` 一次拿两段），
  每轮一次；`workflow.state` 走纯读盘路径，不进缓存。
- **TS 侧的微缓存不受影响**：`stableCache` / `lastTurn` 是**失败降级路径**，不是加速器——
  桥不可用时用它兜底，必须保留（req:architecture#bridge-degradation-contract）；
  上限分两侧写（pi 16 条 / OpenCode 64 条），不跨进程共享。

### 无常驻状态：N 个宿主彼此独立 {#bridge-no-resident-state}

没有任何跨调用的进程内状态需要持有，N 个宿主完全独立——常驻版「N 个宿主 = N 份缓存」的
性能退化点不再存在。**不做的事**：不引入跨窗口共享状态（那等于把刚删掉的全局单例换个名字请回来）。

### 降级契约 {#bridge-degradation-contract}

沿用既有熔断语义（`extension.ts` / `plugin.ts` 的 `MAX_SPAWN_FAILURES = 3`、
`RETRY_COOLDOWN_MS = 30_000`）：

- **子进程不可用 → 静默降级到 TS 微缓存**（16 条 LRU，`stableCache` / `lastTurn`），
  无微缓存则跳过本轮注入。**绝不阻塞 Agent 的推理循环**——这是 req:architecture#daemon-process-retired「注入不依赖常驻进程
  的可用性」升级后的硬契约。per-call 之后**每一次调用都是一次 spawn**，所以这条降级路径
  承担全部容错责任，没有常驻进程兜底了。
- **连续 3 次 spawn 失败 → 冷却 30s**，冷却期内不再重试并显式告警，不静默失败
  （req:architecture#daemon-lifecycle-retired 健壮性改写后的落点）。per-call 下熔断**比常驻版更要紧**：常驻版一次会话只 spawn
  一次，per-call 每轮都 spawn，二进制缺失会让每轮都失败——熔断是唯一的止血手段。
- **降级也要留日志**（`.specrune/spec/backend/logging-guidelines.md`）：微缓存回退、
  跳过注入、熔断进入冷却，都是「功能还在跑但少了东西」的静默失败，不记就无法归因。
- **子进程死了就是那一次调用失败，不存在「重起」**：per-call 没有可重起的常驻实例，
  下一轮自然是全新进程。**不在坏流上恢复**（`cli/hookserve.go` 既有口径：
  出现不可恢复的解帧错误即结束服务）。
- **看板侧**：看板随 v0.4.0 控制台删除，不进本节契约。

### 非目标 {#bridge-non-goals}

- 不改 `trellis` 包的领域逻辑（任务、会话、快照、git 读取）。（**2026-09-28 追加**：req:injection-runtime#per-round-session-snapshot 的会话快照属该条之后经 req:injection-runtime#per-round-session-snapshot 授权的新增领域逻辑，不在此非目标之列。）
- 不改 Pi 扩展的注入语义（它已经是 stdio，只在必要时对齐协议细节）。
- 不改子代理派发链路（`subagent.list` 本就是常量空集）。
- **不优化 `BuildSessionContext` 本身的 372ms**——per-call 之后每次调用都要付满这笔钱
  （原设计的缓存从未命中，见 req:architecture#bridge-no-cache），但**降级契约（微缓存 / 跳过）已经兜住了它**：
  真要提速，省下的是单次 git 成本，而超预算的后果是本轮注入丢失。收益与风险的比值
  不支持在本次改造里动它。
- 不动 OpenCode 上游的 plugin API。
- 不引入跨窗口共享状态（见 req:architecture#bridge-no-resident-state）。

### 守护机制 {#bridge-guard-mechanism}

- **往返测试扩自 `TestHookServeRoundTrip`**（`cli/hookserve_test.go`）——它是全仓唯一真跑
  往返的测试（`plugin_contract_test.go` 的 7 条全是**文本断言**，换 transport 一条都不会红）。
  覆盖：split 模式一次调用拿两段、预算分档（800ms 档过 / 200ms 档判超时）、
  **每帧一进程**（两次调用互不共享状态）。
- **`sessionctxcache_test.go` 整体删除**（连同 `sessionctxcache.go`）：per-call 之后
  进程内不存在缓存，没有可测的对象。**这是删除的正确性证据，不是测试缺口。**
- **per-call 的专属用例**（替代原缓存/哨兵用例）。前两条是真跑的 Go 用例，第三条
  不是——宿主侧（TS）在本仓库没有运行时，**只能文本断言，不存在行为级覆盖**：
  - 连续两次调用各自拿到**正确且独立**的结果，不存在跨调用污染
    （`TestHookServeCallsAreIndependent`；断言方向与常驻版相反——第二次必须报改后的值）；
  - 子进程在两次调用之间被杀掉，**下一次调用照常工作**（`TestHookServeNewProcessAfterChildKilled`，
    无「重起」逻辑需要测）；
  - 熔断与微缓存降级**仅有文本断言**（`MAX_SPAWN_FAILURES` / `RETRY_COOLDOWN_MS` /
    冷却告警的字面存在），**没有行为级用例**。这是本仓 TS 无运行时留下的已知缺口，
    由 e2e 兜底，**不得**被当作已验证项。
- **文本断言方向反转**：TS 侧**不得**再出现预算常数（`BUDGET_MS` / `CONTEXT_DEADLINE_MS` 一类），
  档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）。另断言 TS 侧**不得**出现常驻复用结构
  （保存 child 引用、`pending` 请求表、按请求 id 配对响应）。
- **端到端**：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 必须出现
  「注入 STABLE N 字节」与「注入易变段 N 字节」两行，而不再只有面包屑。
- **降级路径**：子进程不可用时注入链**完整工作**（微缓存 / 跳过），Agent 不阻塞。
- **连续两轮注入时 volatile 段的 GIT STATUS 必然是最新**——不再需要验证失效管道，
  **每个进程都是全新的，没有任何可陈旧的状态**。这正是 per-call 相对常驻版
  唯一且确定的正确性收益。

---

## 落盘键的大小写映射：任务目录 slug 与平台/会话键 {#disk-key-case-mapping}

### 背景 {#disk-key-background}

上游是 **Python** 实现（`trellis/paths.py`，`trellis/paths.go` 注释多处引
`paths.py` / `paths.get_repo_root`），而 Python 的 `str.lower()` 走 Unicode **完整**
大小写映射。Go 的 `strings.ToLower` 走**简单**映射，两者会分叉。分叉一旦落到
**磁盘键**上就固化了：别的实现按完整映射写下的键，本实现按简单映射找不到。

本仓同族的 `SlugifyDeveloperName`（开发者名 → `.specrune/workspace/<dev>/`）**早已
认定该分叉不可接受**并采用完整映射（`initbootstrap.go:47-54`）。其余两处落盘键
用 `strings.ToLower`，且**零测试**：

| 位置 | 落盘去向 | 值来源 |
|------|---------|--------|
| `io.go` `Slugify`（唯一调用点 `store.go:461`，`--slug` 缺省时） | `.specrune/tasks/<MM-DD-slug>/` | 任务标题（用户输入） |
| `platform.go:45,48` `DetectPlatform` 的 env 路径 | 平台键与**会话键** `.specrune/.runtime/sessions/<key>.json` | `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM`（**任意用户输入**） |

第二处尤其容易看漏：它紧挨着 `platformProjectEnv` 那张**全 ASCII 字面量表**，
很容易被推断成「平台值必然是 ASCII」。**那张表只管回退路径**（`*_PROJECT_DIR` 探测），
管不到上面两个环境变量。

### 实测的分叉面 {#disk-key-case-forks}

逐字符对照 Python `str.lower()` 与 Go `strings.ToLower`：

| 字符 / 场景 | Python（上游） | Go 简单映射 | 判定 |
|------|---------------|------------|------|
| **U+0130 `İ`** | `i` + U+0307，**8→9 码点**（1→N） | `i`（1→1） | **分叉** |
| **U+03A3 `Σ`（词尾）** | `ς` U+03C2（Final_Sigma 上下文规则） | `σ` U+03C3 | **分叉**（1→1，上下文相关） |
| U+03A3 `Σ`（非词尾，如 `Σigma`） | `σ` U+03C3 | `σ` U+03C3 | 一致 |
| U+212A `K` | `k` | `k` | 一致 |
| U+1E9E `ẞ` | `ß` | `ß` | 一致 |
| U+00C5 `Å` | `å` | `å` | 一致 |

分叉有**两类**，不是一类：

1. **1→N 展开**（U+0130）——只有完整映射做得到，故 Python 侧确为完整映射。
2. **上下文相关的条件映射**（Final_Sigma：`Σ` 在词尾 → `ς`）。`strings.ToLower`
   没有上下文概念，恒给 `σ`；`jscompat.LowerCase` 与 Python 一致给 `ς`。

**对 `Slugify` 而言只有第 1 类可观测**：非 ASCII 一律压成 `-`，`σ` 与 `ς` 同样
落成 `-`，第 2 类不改变它的输出。真正会一路传到目录名上的也是第 1 类：
`İstanbul 功能` 一侧得到 `istanbul`、另一侧得到 `i-stanbul`。

（`SlugifyDeveloperName` 不受此掩蔽——它保留 Unicode 字母，第 2 类会实打实改变
目录名里的那个字母。该函数本就走的完整映射，无此分歧。）

### 契约 {#disk-key-contract}

- **落盘键的大小写映射一律用 `jscompat.LowerCase`**（完整映射 + ASCII 快路径）。
  禁止在这些路径上直接用 `strings.ToLower`，与 req:engineering#go-engineering-constraints 的 jscompat 铁律同源。
  `jscompat.LowerCase` 的包注释已点名 U+0130 分叉作为其存在理由。
  **判据不是「值域看起来像 ASCII」，而是「这个值从哪来、下游流到哪」**——
  `platform.go` 那处紧挨着全 ASCII 的探测表，恰恰是最容易误判为安全的一处。
- **不是** `cases.Lower` 直调：`SlugifyDeveloperName`（`initbootstrap.go:54`）是
  绕开唯一出处的既有写法，本节**不把它作为范本**，新代码走 `jscompat`。
- **`Slugify` 与 `SlugifyDeveloperName` 的其余规则不必相同**：
  后者额外做 NFKD 分解并保留 Unicode 字母数字（`SlugifyDeveloperName` 是全 Unicode
  目录名），`Slugify` 是 ASCII slug（`[a-z0-9-]`）。**统一的只有大小写映射这一项**，
  统一它是因为它决定「读不读得懂上游写下的键」，而非外观一致性。
- **首尾连字符裁剪、空串语义不变**：`Slugify` 的 `Trim(out, "-")`（`io.go:155`）与
  `store.go:463` 的 `slug == ""` 守卫均**保持现状**，本节不改。
  全非 ASCII 标题（如中文、纯希腊文）得到空串、由守卫报错要求显式 `--slug`，
  **这与上游一致**，是既定行为而非缺陷。
- **`SanitizeKey` 掩不住映射差异**：它的正则 `[^A-Za-z0-9._-]+` 只把 U+0307 换成
  `_`，`i_stanbul` 与 `istanbul` 照样是两个键。**不要因为「后面还有一层清洗」
  就认为差异被吸收了**。
- **存量键不迁移**：slug 只在 `task create` 建目录时使用，不参与查找；平台/会话键
  虽参与查找，但只有当 `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` 被设成含 U+0130 类
  字符的值时才会有存量分叉——实践中无人如此设置。两处都**不写迁移**。
- **`platformProjectEnv` 回退路径不变**：那张表的值是 ASCII 字面量，
  两个 env 分支的优先级顺序（`SPECRUNE_PLATFORM` 先于 `TRELLIS_PLATFORM`）也**维持现状**，
  本节只改映射、不改探测与优先级。

### 守护机制 {#disk-key-guard}

- `trellis` 包 `TestSlugify`：覆盖 ASCII 形态与首尾裁剪、中文 / 纯希腊文 / 纯符号
  （空串）、U+0130（`i-stanbul`）、U+212A / U+1E9E / U+00C5（两侧一致、且映射结果
  落在 ASCII 区间因而可观测）。
- `trellis` 包 `TestDetectPlatformFullCaseMapping`：U+0130 → `i_stanbul`，
  外加 ASCII 快路径；`TestDetectPlatformEnvPrecedence` 锁住两个 env 变量的取值顺序。
- **U+03A3 在 `Slugify` 上不可观测，测试不覆盖它**（见 28.2 第 2 类）：`σ` 与 `ς`
  同为非 ASCII，都被压成 `-`。现有「纯希腊文得空串」用例锁的是**空串语义**，
  不是 `Σ` 的映射一致性——不要把它当成 U+03A3 的对照证据。
  （第 2 类在 `platform.go` 上**同样不可观测**：`SanitizeKey` 正则把 `σ` / `ς` 一并
  换成 `_`。两处都没有第 2 类的测试，这是有理由的，不是遗漏。）
- 变异验证：两处任一退回 `strings.ToLower` 时，对应的 `TestSlugify` /
  `TestDetectPlatformFullCaseMapping` 的 U+0130 子用例必须变红——
  测试要能区分完整映射与简单映射，否则等于没测。
  **变异必须连带处理 import**：只改调用点会留下未使用的 `jscompat` 导入导致编译失败，
  **那叫编译不过，不叫测试变红**。
- `TestSlugifyDeveloperName`（`initbootstrap_test.go`）不回归。

### 非目标 {#disk-key-non-goals}

- 不改 `--slug` 显式传入的路径（用户自己给的名字，不做映射）。
- 不改归档目录（`archive/<YYYY-MM>/`）与日期前缀 `MM-DD`。
- 不给开发者名 slug 补 ASCII-only 约束（那是 `SlugifyDeveloperName` 的既有设计）。
- 不改 `platformProjectEnv` 的表内容与探测顺序，不改 env 变量的优先级。
- 不尝试还原上游 slugify 的实现细节（clean-room 拿不到上游语料），
  只对齐**可验证的语义差**（大小写映射）。

---
