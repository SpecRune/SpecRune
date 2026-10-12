# 范围与目标

## 背景与目标 {#background-and-goals}

### 上游现状 {#upstream-status}

对标项目 [mindfold-ai/Trellis](https://github.com/mindfold-ai/Trellis)，2026-09-23 实测数据：

| 指标 | 数值 |
|---|---|
| Star / Fork / 开放 issue | 14,784 / 841 / 64 |
| 贡献者 | 56（绝大多数提交来自单一作者） |
| 建仓时间 | 2026-01-26 |
| 最新稳定版 | 0.6.17（2026-09-11），同日发布 0.7.0-beta.4 |
| 代码规模 | CLI 源码 26,835 行 TS；测试 41,855 行；Python 脚本 11,568 行 |
| 平台适配 | 25 个适配器文件、226 个模板文件 |
| 许可 | **AGPL-3.0** |

月度提交数：1 月 9、2 月 203、3 月 298、4 月 258、5 月 256、6 月 128、7 月 119、8 月 87、9 月（至 20 日）8。
**结论：从高速扩张期降为低频维护**，瓶颈是单点主导与平台适配税。

### 我们为什么重写而不是 fork {#why-rewrite-not-fork}

上游采用 AGPL-3.0，fork 后的修改必须同样以 AGPL 开源，包括对外提供网络服务的场景（req:cli-contract#env-inheritance-contract 网络条款）。本项目要求可闭源、可自主演化，因此采用 **clean-room 重写**：只借鉴公开的理念与目录约定，不复制其代码、文档文案与模板内容。

### 目标 {#goals}

为 AI 编码 Agent（Pi 与 OpenCode v2 为深度集成宿主，CLI 核心对多宿主保持平台无关，见 req:scope#what-is-in-scope）提供一套「规范 / 任务 / 记忆」持久化层，并在每次会话中自动、精准地注入上下文来消除注入过程的黑盒（~~附带一个只读控制台 API（HTTP + SSE）~~ **控制台已随 v0.4.0 整体删除**——fork 的桌面客户端改为 Rust 直读 `.specrune/` 文件，API 失去唯一消费者，本仓库回归零网络服务面）。

### 非目标 {#non-goals}

不做社区市场与模板生态；~~控制台保持只读，不做写操作~~ **已随 v0.4.0 控制台整体删除而消解**——本仓库不再有任何网络服务面，该非目标自动成立；~~不做任何形式的自更新——不设 `upgrade` 命令、不联网下载二进制~~ **自更新禁令已被推翻（v0.1.3，req:cli-commands#upgrade-command）**——`upgrade` 命令经 GitHub Release 自更新二进制；模板与文件的版本更替仍走本地 `update` 命令的三向合并。

---

## 已确认的关键决策 {#confirmed-decisions}

| 维度 | 决定 | 理由 |
|---|---|---|
| 复刻路线 | Clean-room 重写 | 需闭源；不承接上游代码与演化约束 |
| 目标场景 | 自己或小团队提效 | 不追求对外交付质量，可容忍粗糙 |
| 宿主平台 | CLI 核心平台无关（会话识别、agent 定义、命令模板对齐多宿主），Pi 经扩展、OpenCode v2 经插件 + ~~常驻~~ `hook-serve` 子进程桥做深度集成（进程形态以 req:architecture#bridge-no-cache 为准：每次调用现开进程） | 原定「单平台做透」；实现为直接吃现有 `.trellis` 项目，把上游的多宿主识别能力一并带了进来，v0.1.1 转正为正式范围（req:scope#what-is-in-scope）；2026-09-27 起两个宿主共用同一座 stdio 桥（req:architecture#injection-bridge-percall） |
| 产品形态 | ~~CLI + 本地 Web 控制台~~ → ~~CLI + 只读 API（v0.1.4，前端迁出至社区 fork github.com/52mzd/SpecRune 独立实现）~~ → **CLI（v0.4.0 改写，2026-10-01：API 已删）** | fork 的独立客户端（含 Tauri 桌面壳）已改为 Rust 直读 `.specrune/` 文件，不再消费 `/api/*`——本仓库回归纯 CLI，零网络服务面；fork 直读的磁盘格式锚点是 `.specrune/spec/backend/disk-format.md` |
| 数据目录 | 兼容 `.specrune` 目录格式 | 可直接吃现有项目与社区模板 |
| 核心语言 | **Go 1.27.1** | 作者最熟，以交付速度优先；`net` 对三平台 AF_UNIX 是一等支持；关键依赖（文件监听 / YAML）成熟可用；交叉编译 47 个 target 出静态单二进制。**代价是主动放弃「挑战」这一项与 1–2MB 的体积**。详见 req:engineering#go-engineering-constraints |
| 并发模型 | goroutine 每连接 + `net.Conn` deadline | 全阻塞式 I/O 是 Go 的默认范式，不需要额外抽象层；超时用内核层 deadline 实现，不存在 Zig `io.async` 那种静默降级陷阱 |
| 进程形态 | ~~常驻守护进程（惰性单例）~~ **已废弃（2026-09-27，req:architecture#injection-bridge-percall）** | 理由「控制台可随时跨仓库监控；文件监听与状态缓存全局唯一」与 D1（不做跨仓库聚合）直接冲突，且守护进程整层已删除。终态：**无常驻进程**——注入链是宿主各自持有的~~常驻~~ `specrune hook-serve` 子进程，父子同生共死（**进程形态以 req:architecture#bridge-no-cache 为准**：每次调用现开进程，「常驻」已废弃 2026-09-28）（~~控制台读盘 + 5s tick~~ 控制台已随 v0.4.0 删除） |
| 子代理 | ~~**运输层换 pi-subagents 进程内派发**（v0.1.1 裁决，2026-09-26）：`specrune_subagent` 经其 `SubagentsService` 在 Pi 主进程内起子会话~~ → **改写（2026-09-30，req:subagents#subagent-transport-compat）**：运输层可插拔（`SubagentTransport` 接口），GG（`@gotgenes/pi-subagents`，进程内服务接缝）与 NB（`pi-subagents`，nicobailon，版本化事件 RPC 接缝）双完整适配器，每次派发现场探测、探测到哪个用哪个；自研的 spawn 子进程链路维持删除 | 自建链路的三处结构性病灶（v0.1.1 理由，继续成立）：① 同步等待阻塞 pi 主进程事件循环；② 子进程冷启动重复加载全局包；③ Windows 专有补丁累积。改写理由：pi 生态的 subagent 扩展互不兼容且基数悬殊（周下载 NB 约 18.6 万、GG 约 0.28 万、Lite 约 0.05 万，2026-09-30 取证），单一 GG 接缝把头部用户挡在门外；Lite 无程序化接缝，明确报错引导换装，不做内建兜底运输（v0.1.1 否决过的自研路线不复活）。**明确放弃的能力（不变）**：主会话崩溃后子代理继续存活——进程内子会话随主进程消亡 |
| 控制台深度 | ~~只读 API + 注入快照（看板可视化由 fork 前端承担，v0.1.4）~~ **已随 v0.4.0 控制台删除而消解**（快照回放由 fork 直读磁盘承担） | 先坐实差异化，写操作留后续——该裁决的载体（API）已不存在 |
| 项目命名 | **SpecRune** | 三平台均无同域撞名（req:naming-review#naming-review）；「规范如符文，刻录即持久」贴合「写进 git、跨会话不丢」的本质 |

> **2026-09-27 逐行说明**（守护进程退役，req:architecture#injection-bridge-percall）：本表三行含相关字样，处置各不相同——
> 「宿主平台」行**改写**（插件 + 守护进程 → 插件 + stdio 子进程桥）；「进程形态」行
> **整行标废弃**（理由见该行与 D1）；「子代理」行尾句「守护进程不再持有子代理生命周期」
> 是**已消解史，保留**——它记的是 v0.1.1 那次裁决的事实，与本次删除无关，删掉反而
> 让人以为子代理生命周期至今仍由守护进程持有。「核心语言」行的 `AF_UNIX` 属传输选型
> 理由，随 req:engineering#transport-af-unix-retired 一并标废弃（换 Go 的其余收益不变）。

---

## v0.1 功能范围 {#v01-feature-scope}

### 做什么 {#what-is-in-scope}

1. `cli init` — 生成 `.specrune/` 骨架，写入 `.pi/settings.json` 注册扩展与 prompts，落地 Pi 侧 `.pi/agents` / `.pi/prompts`，OpenCode 侧 `.opencode/{plugins,agents,commands}`；技能不分平台各落一份，只落共享根 `.agents/skills`（OpenCode v2 经兼容发现路径读取，不再往 `.opencode/skills` 写副本）（经 `--opencode` 或 `--platform` 选择）；可重复执行且幂等。交互语义（交互终端才启用，非交互一律要求显式旗标，v0.1.1 补齐）：①无 `--developer` / 环境变量 / `.developer` 身份时询问开发者姓名，名字必答，`git config user.name` 作为回车默认建议（**不静默采用**，避免共享机器上认错身份）；②无 `--package` 且 config 未声明包时探测 monorepo 线索（go.work / pnpm-workspace.yaml / package.json workspaces / .gitmodules），命中则展示包清单并确认是否启用（默认是）；③对已初始化且任务目录非空的项目重跑时提供菜单：补装平台 / 重设本机开发者身份（覆写 `.developer`）/ 完整重初始化；引导任务（00-bootstrap-guidelines）**仅在全新初始化（init 开始前 `.specrune/` 不存在）时创建**，任务目录已存在的重跑（无论目录是否为空）不再生成引导任务，新开发者加入（本机无 `.developer`）仍创建 join 任务——接受的取舍：init 中断的恢复路径收窄为「重跑补齐脚手架但不补建引导任务」，需要时手动 `specrune task create` 或删除 `.specrune` 重新 init；config.yaml 已声明包的重跑不再写仓库根规范目录；`.specrune/spec/` 在 init 开始前已存在时整块跳过（视为用户领地：不补铺缺文件、不覆盖、不认领清单条目，`--force` 也不例外，monorepo 的 `spec/<pkg>/` 同受此判据覆盖；删除该目录后重跑 init 可重新铺设）
2. ~~Go 常驻守护进程：本地套接字 JSON-RPC、惰性单例启动、崩溃自愈、版本一致性重启、访问令牌校验、仓库路径白名单~~ ——**已废弃（2026-09-27，编号保留以免条目漂移）**。整层删除，理由与逐项承接见 req:architecture#injection-bridge-percall；残留能力（崩溃自愈→熔断、资源上限→缓存 256 条）已分别落到 req:architecture#bridge-degradation-contract 与 req:architecture#bridge-no-cache。
3. 规范索引 + 上下文编译 + 注入快照
4. 任务状态机（create / start / current / finish / archive，绑定入口为 `task start`，见 req:injection-chain#task-state-machine-binding）
5. Pi 扩展薄壳（`core/internal/trellis/piplatform/extension.ts`，经 `go:embed` 由 init 落 `.pi/extensions/specrune/index.ts`）：`session_start` 提示、`before_agent_start` 注入（稳定内容进 systemPrompt、逐轮变化走 message，保前缀缓存）、`tool_call` 给 bash 带会话标识、`tool_result` 如实标出子代理失败、`specrune_subagent` 派发工具（编译—派发两步模型，req:injection-chain#subagent-dispatch；CLI 调用全部异步，扩展内禁止 `execFileSync`）
6. 子代理派发（implement / check / research）经可插拔运输层（GG/NB 双适配器，req:subagents#subagent-transport-compat）派发，终态判定与失败呈现正确，子会话内闸门生效（无派发工具、无二次注入）
7. ~~只读控制台 → **收敛为只读 API（v0.1.4 改写，2026-09-30）**：`/api/status|tasks|task|snapshots|snapshot|specs|sessions|subagents|events` 九个端点 + 5s tick SSE。任务看板、规范覆盖视图、注入快照回放与 diff 等**可视化由社区 fork 的前端消费本 API 实现**，`web/` 前端与内嵌 webroot 已删除；~~从守护进程取即时状态，守护进程不在时回退读磁盘~~ → **改写（2026-09-27，D4）**：**读盘是唯一路径**（不再有「进程在不在」这个分支），实时性由既有的 5s 兜底 tick 提供（`console/console.go` 既有设计好的降级路径），`daemon/notify.go`（127 行）删除。只服务当前 cwd 的仓库，不做跨仓库聚合（承 D1）~~ ——**已废弃（v0.4.0，2026-10-01，编号保留以免条目漂移）**：fork 的客户端改为 Rust 直读 `.trellis/` 文件，`/api/*` 失去唯一消费者，`internal/console` 整包与 `cli console` 命令整体删除（理由与连带归零见文首 v0.4.0 修订记录）；磁盘格式契约迁 `.trellis/spec/backend/disk-format.md`。
8. **多平台宿主适配（v0.1.1 转正）**——CLI 核心平台无关：会话身份识别（平台环境变量审计表 / 钩子载荷 / shell 票据三通道）、agent 定义与命令模板按宿主落位、`platforms` 查询命令；Pi 仍是扩展 + **stdio 子进程桥**深度集成的首要宿主，OpenCode v2 经 `.opencode/plugins/specrune.ts` 插件（`session/context` stable/volatile 注入、`workflow.state` 面包屑、`tool/execute.before` 审计与 shell 票据写端，`specrune init --opencode`（终端裸跑弹平台勾选框，`--platform` 为存量单选）落盘）成为第二个深度集成宿主。~~`session/prompt` 握手~~ 已删（`session.handshake` 随守护进程一起消失，协议版本协商失去对象，req:architecture#daemon-rpc-retired）；两个宿主改由**同一座 `hook-serve` stdio 桥**承载逐轮注入（req:architecture#injection-bridge-process-shape）
9. **`mem` 跨平台历史会话检索（v0.1.1 转正）**——读取各宿主本地会话记录（JSONL / SQLite，七家平台适配器），提供 `list` / `search`（加权讨论广度优先、同广度密度破平，见 req:mem-search-scoring#mem-search-scoring）/ `context`（命中轮下钻）/ `extract`（含 `--phase` / `--grep` 过滤的导出）/ `projects`；SQLite 走纯 Go 驱动，`CGO_ENABLED=0` 静态构建不受影响
10. **多 Agent channel 运行时**——**已移除（v0.1.2）**：`specrune channel` 子命令组与 `internal/channel/` 整包整体删除，编号保留以免后续条目漂移；spawn 场景由 pi-subagents 进程内派发（第 6 项）承接，理由与存量交代见文首 v0.1.2 修订记录
11. **生命周期管理（v0.1.1 转正）**——`update`（模板更新，三向合并：用户改过的文件逐个询问，交互选项为覆盖 / 跳过 / 生成 .new 副本并可对剩余冲突「全部生效」，批处理走 dry-run / force / skip-all / create-new；`--migrate` 的重命名/删除类迁移项逐条询问，选项为先备份再执行（默认）/ 直接执行 / 跳过）、`uninstall`（移除本工具写入的全部文件）、`ablate` / `restore`（临时抹掉全部痕迹并可精确还原，用于对照实验）。四者共享三条纪律：交互式确认、先备份再写、dry-run 真的不写
12. **`workflow` 模板切换（v0.1.1）**——列出 / 切换 `.specrune/workflow.md` 模板（native / tdd）；交互终端下无 `--template` 时弹模板选择列表；目标文件被改动时三选一（覆盖 / 写 `.new` 副本 / 跳过），非交互要求显式 `--force` 或 `--create-new`。外部 marketplace 模板源不在范围内（req:scope#explicitly-not-in-scope）

### 明确不做 {#explicitly-not-in-scope}

社区市场与模板生态、~~任何形式的自更新（不设 `upgrade` 命令、不联网下载二进制；版本更替以本仓库构建分发 + 本地 `update` 模板合并为准）~~（自更新禁令已被推翻，v0.1.3，req:cli-commands#upgrade-command）、TUI 进度卡片美化、~~控制台写操作（v0.1.4 起本仓库连前端也不再分发，`/api/*` 只读边界不变）~~ **已随 v0.4.0 控制台整体删除而消解**（本仓库零网络服务面，「控制台写操作」失去对象）。

> v0.1.1：原列表中的多平台适配、跨平台会话记录检索、临时剥离与恢复（ablate / restore）已实现，经确认转为正式范围，移入 req:scope#what-is-in-scope（同期转正的多 Agent channel 运行时已于 v0.1.2 移除，见 req:scope#what-is-in-scope 墓碑）。同批补齐上游既有而本版缺失的交互命令面：init 的姓名询问 / monorepo 探测确认 / 重初始化菜单（req:scope#what-is-in-scope）、update 的冲突六选一与迁移逐条询问（req:scope#what-is-in-scope）、workflow 的选择器与冲突三选一（req:scope#what-is-in-scope）。

---

## 里程碑 {#milestones}

| 阶段 | 目标 | 验收标准 |
|---|---|---|
| M0 骨架 | ~~Go module 就位，守护进程支持惰性启动 / 单例 / 崩溃自愈，TS 扩展能连接并握手~~ **已废弃（2026-09-27，里程碑已过，编号保留）** | ~~反复启动只得到一个实例；手动杀掉守护进程后下次请求自动恢复；守护进程不可用时注入降级但 Agent 不阻塞；~~启动时断言套接字路径 < 108 字节；AF_UNIX 可用性探测在旧系统上给出可操作报错而非静默失败~~~~。**仍然有效且必须保留**：**Windows 与 WSL 双平台 `go build ./...` + `go vet ./...` 通过**——这是仓库级构建门槛，与守护进程无关，每次改动都要满足。其中 AF_UNIX 可用性、路径长度、200ms 超时、故障区分四项**已于 req:engineering#m0-prevalidation 前置验证通过**（记录见 req:engineering#m0-prevalidation 墓碑） |
| M1 注入 | 规范索引 + 编译 + 注入生效 | AI 的回答中能确认读到了指定规范 |
| M2 状态机 | 任务全生命周期 + 显式绑定 | 多 worktree 并行不串任务 |
| ~~M3 控制台~~ **已随 v0.4.0 删除** | ~~只读看板 + 快照回放与 diff~~ | 能解释「上一轮注入了什么、为何」（该职责由注入快照 + fork 直读承担） |
| M4 子代理 | implement / check / research 派发 | 子代理失败能被正确识别而非误判成功 |

---

## 清单与模板集合的差集：孤儿必须可被报告（2026-10-06 追加） {#manifest-template-diff}

### 背景：清单与模板集合的覆盖面必须一致 {#manifest-diff-background}

`AnalyzeChanges` 的分类循环遍历的是**本次模板集合的 key**（`trellis/updater.go`）。
一个记在 `.specrune/.template-hashes.json` 里、但已不在模板集合中的路径，于是：

- 走不到 `ChangeUserDeleted` 分支——那条分支要求路径**先**在 `templates` 里；
- 进不了任何一桶，因此不会被写盘、不被清理；
- **不会被报告**。

清单说「这个文件归本工具管」，而 update 的代码**永远不会来看它**。这类路径对
`specrune update` 完全隐形，直到 uninstall 按清单逐条 unlink 时才第一次被碰到。

**同一根因已经发作两次**，两次都是人工清理：

| # | 孤儿 | 发现方式 | 处置 |
|---|---|---|---|
| 1 | `.agents/skills/specrune-channel/` 6 个文件 | 人工审计 | 已手工删（`f128ae9` 删 core 资产时漏了安装副本） |
| 2 | `.specrune/agents/*.md` 5 条 | 2026-10-05 审计 | 本节移除清单条目（定性见任务 design.md） |

`trellis/workflowtemplates.go` 顶部那条既有注释（「必须**移除**哈希条目——否则 update 会静默地
把用户选定的变体覆盖回 native」）记的是同一个坑的**另一种**症状：那次是「错误覆盖」，
这次是「彻底隐形」。**同一根因，两种症状。**

### 契约：`update` 必须报告差集 {#manifest-diff-contract}

`specrune update` 的改动扫描必须覆盖**双向**差集：

| 方向 | 归属 | 现状 |
|---|---|---|
| 模板集有、清单没有 | `CollectUnchangedFileHashRepairs` | 已有（修错值 / 补缺失） |
| **清单有、模板集没有** | **`AnalyzeChanges` 的第 6 桶 `NoLongerDistributed`** | **本节新增** |

`NoLongerDistributed` 是**唯一一个不来自模板集合的桶**——其余五桶的元素都由模板集的 key
产生，所以这个方向只能单独算。

### 三条排除项：缺一条，报告就变成噪声 {#manifest-diff-exclusions}

差集**不等于**孤儿。三类键必须排除，各自对应一类「看起来像孤儿、实际不是」：

| 排除项 | 判据 | 不排除的后果 |
|---|---|---|
| `update.skip` 覆盖 | `pathSkipped` | 调用方已用 skip 过滤过 `templates`，「被 skip」与「不再分发」在 map 里完全同形 → 用户每加一条 skip 就凭空多一批假警报 |
| **尚未执行**的迁移，其 `From` 覆盖 | `pathUnderAnyRoot(键, pendingMigrationManifestRoots(cwd))` | 一条**还没执行**的迁移，其源本来就不在当前模板集里 → 报它是孤儿 = 叫用户去删掉 `--migrate` 马上要搬走的文件 |
| 受保护路径 / 刻意不进清单的路径 | `IsProtectedPath` / `ShouldExcludeFromHash` | 按定义不是「本工具分发的资产」→ 把用户数据搅进清单差集 |

**迁移的 `To` 绝不排除。** `To` 是迁移**完成后**受管文件的当前落位，它理应在模板集合里；
不在，就说明它确实已停分发，必须被报出来。把 `To` 也豁免会在 `.agents/skills`
（v0.1.1 `rename-dir` 的目标）整棵树上开一个**永久盲区**——而那正是孤儿第一次发作
（`specrune-channel`）的目录。排除项本意是保护「待执行的源」，把已完成迁移的目标一并豁免，
等于在出事的路径上留了一个永远看不见的地方。「这条迁移是否已应用」是可复用判定
（`migrationApplied`，判据：源还在不在，与 `CollectOrphanedMigrations` 同源）。

**排除项的来源必须唯一**：迁移根与剪枝保留规则 2（`PruneOrphanManifestKeys`）读**同一个**
`pendingMigrationManifestRoots(cwd)`。两边各遍历一遍 `AllMigrations()` 看着无害，但任一侧漏掉
`safe-file-delete` 的 `From`，就会得到自相矛盾的局面——剪枝刚保留的键，在同一次运行里被
报成孤儿。**报告与剪枝对同一个键给出相反结论，是本节最该防的次生缺陷。**

### 只报告，不自动清理（但 prune 会先剪掉非 `.specrune/` 的键） {#manifest-diff-report-only}

差集**只报告**，本身不写盘：既不写出也不删除文件，也不被计入「已经是最新的」的提前返回条件。

理由是清单的语义：它是**所有权记录**（`trellis/templatehash.go` 包注释：「哪些文件是本工具
写的」的唯一权威记录）。删一条 = 宣称「这个文件我们不再负责」，而 orphan 文件可能仍在磁盘上、
且可能已被用户改过。

- 自动删**条目** → uninstall 不再 unlink 它，把隐形孤儿换成一个看得见却无人管的残留；
- 自动删**文件** → 可能删掉用户的东西。

两者都不可逆。处置留给两条已有路径：人或 req:cli-commands#safe-file-delete 的 `safe-file-delete`——后者用**内容哈希白名单**
保证删除安全，恰恰是这里缺的东西。

**但「差集不进任何写盘路径」这句话只对 `.specrune/` 成立，必须连同执行顺序一起记，否则是假话。**
`cmdUpdate` 的顺序是：**先剪枝（`PruneOrphanManifestKeys`，落盘）→ 后分析（`AnalyzeChanges`）**，
而 `hashes = prune.Hashes` 会把剪枝结果喂给分析。剪枝保留规则 1 恒保留 `.specrune/`，规则 2
保留待执行迁移的源，规则 3 剪掉其余——于是：

- `.specrune/` 下的差集键：剪枝保留 → 分析能看到 → 出现在本节报告里，且清单条目确实不受影响；
- **非 `.specrune/`**、非待执行迁移的差集键：剪枝先剪掉，**在非 dry-run 下 persist 到
  `.template-hashes.json`**（dry-run 下只在内存里剪，不写盘），分析根本看不到它们。

所以本报告**只可能包含 `.specrune/` 的键**；其余键由**剪枝自己的逐条列表**告知用户——
同一个 `printPrunedManifestKeys` 在 update / uninstall / ablate 三处都把每条被剪掉的路径
打出来，标记与本节的 `·` 相同。**只报计数（「剪掉 N 条」）不成立为「告知」**：那仍然把
「是哪一条」藏起来，用户既无法判断本工具是否误认了所有权，也无法自行处置；而剪枝是**写盘**
动作（撤销 uninstall 的 unlink 授权），一个看不见的写盘动作比不写更糟。

这是**既有交互，不是本节引入的**（本节只把剪枝的告知从计数补成逐条），且净效果是改善的：
剪枝的作用是放弃所有权、撤销 uninstall 的 unlink 授权（方向本身是安全的），而用户现在
得到了每一条的路径。**不调整剪枝与 `AnalyzeChanges` 的先后**——那会牵动 req:scope#manifest-diff-report-only 明写要守的
uninstall 安全边界，把上述范围差异一次抹平，代价（一条错认的 unlink 授权）远大于收益。

### 报告文案必须说清「谁不再分发」 {#manifest-diff-wording}

```
  清单登记为受管、当前版本不再分发：
    · .specrune/agents/architect.md
    （这些路径在清单里被记为受管，但当前版本的模板集合里没有它们。
      本次更新不写出、不删除，磁盘上的副本与清单条目都不受影响。）
```

四条硬约束：

1. **不得复用 `✕`**（那是「被你删除」的符号）与 `○`（「未变化 / 保留」），新用 `·`；
2. **不得写成「被你删除」**——用户会去找一个自己没做过的操作；
3. **必须点明「磁盘上的副本不受本次更新影响」**，否则会被读成故障；
4. **不得替清单断言所有权**——文案只能说「清单登记为受管、当前版本不再分发」，
   不能说「本工具曾写入 / 曾分发」。两类条目来源不同：既有「本工具写过、后来停
   分发」的，也有 `InitializeHashes` 对 `.specrune/` 无差别递归扫描（`templatehash.go:282`）
   扫进去的、**本工具从没写过**的（`.specrune/` 下 agents 目录那 5 条即属后者，
   见 index.md 疑似缺陷表）。对后者说「曾由本工具写入」是假话，用户会去找一个
   自己没做过的写入操作——比「被你删除」更糟。

### 守护测试：差集必须为空 {#manifest-diff-guard}

模板集合与清单条目的差集必须为空（或落在明确白名单内），把这类问题挡在 CI 而不是下一次
人工审计。守卫读**真实清单 × 真实模板集合**：孤儿两次都发生在本仓库自己的安装副本上，
合成夹具证明不了「真实清单里没有孤儿」。

为此 `update` 的模板集合组装从 `cli` 包搬进 `trellis.UpdateTemplateSet(cwd)`，守卫与
`cmdUpdate` 共用同一个函数——**守卫若自己重拼一份模板集合，两处迟早漂移，而漂移的后果
恰好就是本缺陷本身**。

### 不做 {#manifest-diff-not-done}

- **不改 `update` 的三向合并语义**：五个既有桶的分类与消费方式一字未改，差集是独立的新桶；
- **不自动清理**差集条目（见 46.4）；
- **不批量处理差集里的其它条目**——守护测试会把它们逐条列出来，但**逐条定性是独立决策**；
- 不改 `.specrune/workflow/agents/`（那批已在 v0.1.2 移除并有规格交代，见 req:scope#what-is-in-scope 墓碑）。

---
