# 范围与目标

## 背景与目标 {#background-and-goals}

### 我们为什么重写而不是 fork {#why-rewrite-not-fork}

上游采用 AGPL-3.0，fork 后的修改必须同样以 AGPL 开源，包括对外提供网络服务的场景（req:cli-contract#env-inheritance-contract 网络条款）。本项目要求可闭源、可自主演化，因此采用 **clean-room 重写**：只借鉴公开的理念与目录约定，不复制其代码、文档文案与模板内容。

### 目标 {#goals}

为 AI 编码 Agent（Pi 与 OpenCode v2 为深度集成宿主，CLI 核心对多宿主保持平台无关，见 req:scope#what-is-in-scope）提供一套「规范 / 任务 / 记忆」持久化层，并在每次会话中自动、精准地注入上下文来消除注入过程的黑盒。

### 非目标 {#non-goals}

不做社区市场与模板生态；自更新由 req:upgrade-contract#upgrade-behavior-contract 提供（`upgrade` 经 GitHub Release 更新二进制；模板与文件的版本更替仍走本地 `update` 命令的三向合并）。

---

## 已确认的关键决策 {#confirmed-decisions}

| 维度 | 决定 | 理由 |
|---|---|---|
| 复刻路线 | Clean-room 重写 | 需闭源；不承接上游代码与演化约束 |
| 目标场景 | **以辅助其他项目开发为主；本仓库只是 dog food**（req:scope#external-project-first） | SpecRune 的价值发生在别的项目的日常开发里；本仓的安装副本与历史状态只能复现问题，不能当需求来源。仍不追求商业级对外交付质量，但「可容忍粗糙」不适用于外部项目上的真实故障 |
| 宿主平台 | CLI 核心平台无关（会话识别、agent 定义、命令模板对齐多宿主），Pi 经扩展、OpenCode v2 经插件 + `hook-serve` 子进程桥做深度集成（每次调用现开进程，req:architecture#bridge-no-cache） | 原定「单平台做透」；实现为直接接管存量旧项目（import 迁移），把上游的多宿主识别能力一并带了进来，v0.1.1 转正为正式范围（req:scope#what-is-in-scope）；2026-09-27 起两个宿主共用同一座 stdio 桥（req:architecture#injection-bridge-percall） |
| 产品形态 | **CLI（v0.4.0，2026-10-01）** | 零网络服务面；社区 fork（github.com/52mzd/SpecRune）的独立客户端改 Rust 直读 `.specrune/` 文件，磁盘格式契约以 `.specrune/spec/core/disk-format.md` 为锚点 |
| 数据目录 | 兼容 `.specrune` 目录格式 | 可直接吃现有项目与社区模板 |
| 核心语言 | **Go 1.27.3** | 作者最熟，以交付速度优先；关键依赖（YAML 子集、终端样式）成熟可用；交叉编译 47 个 target 出静态单二进制。详见 req:engineering#go-engineering-constraints |
| 并发模型 | goroutine + `net.Conn` deadline | 全阻塞式 I/O 是 Go 的默认范式，不需要额外抽象层；超时用内核层 deadline 实现，不存在 Zig `io.async` 那种静默降级陷阱 |
| 进程形态 | **无常驻进程** | 注入链是宿主各自持有的 `specrune hook-serve` 子进程，**每次调用现开一个、父子同生共死**（req:architecture#injection-bridge-percall、req:architecture#bridge-no-cache） |
| 子代理 | **派发归宿主的模型工具：扩展不注册工具、不自带运输层**，只按活动工具名识别本会话的派发面（`acp_delegate` → `subagent` → `Agent`）并把角色映射与纪律注入 prompt 稳定段（req:subagents#subagent-host-dispatch） | 自研 spawn 子进程链路（阻塞事件循环、冷启动、Windows 专有补丁）与 GG/NB 双适配器（约九百行接缝字面量、与宿主 delegate 工具互斥）都已删除。代价明确接受：curated context 改由子代理自己跑 `specrune context compile` 编译（快照与字段不变，记录者变了）。**明确放弃的能力**：主会话崩溃后子代理继续存活——宿主子会话随主进程消亡；没有派发工具的会话里工作流只能就地完成 |
| 项目命名 | **SpecRune** | 三平台均无同域撞名（req:naming-review#naming-review）；「规范如符文，刻录即持久」贴合「写进 git、跨会话不丢」的本质 |

### 改动取向：以辅助其他项目开发为主，本仓库只是 dog food {#external-project-first}

**判据：对 SpecRune 的任何改动（功能、修复、模板、技能、CLI 行为、迁移）都要能回答
「它让哪个外部项目的哪个使用场景变好」。只在本仓库成立的需求，不驱动产品面变化。**

本仓库用 SpecRune 开发 SpecRune，是 dog food，不是需求来源。两种现场的证据地位不同：

| 现场 | 能证明 | 不能证明 |
|---|---|---|
| 本仓库（dog food） | 问题真的会发生；修复在本仓的安装副本上有效 | 「全新 `init` 或旧项目 `update` / `upgrade` 后也对」——本仓带着外部项目没有的历史状态：自定模板、已执行的迁移、历史任务与安装副本 |
| 外部项目 | 契约在真实生命周期里成立 | 不能替代本仓复现；没有现场的问题描述无法定位 |

四条可执行边界：

1. **只对本仓成立的捷径不写成通用契约。** 本仓 `.specrune/` 里的手工状态（改过的模板、
   历史清单、安装副本）是复现材料，不是规格依据；处置是修数据或修通用逻辑，不是加一条
   「路径等于本仓某文件」的分支。
2. **只服务本仓工作流的功能不进产品面。** 一个命令 / 模板 / 技能是否值得存在，看外部项目
   是否也需要；只有本仓需要的一次性动作留在任务记录里，不扩成 CLI 表面。
3. **本仓复现是起点，不是验收。** 涉及 `init`、`update` / `upgrade`、模板、技能或迁移的
   改动，至少再走一次外部形态：全新 `init` 的项目，以及从旧版本升级的既有项目。只跑
   dog food 不算通过——本仓常年是「已经迁移过的状态」，缺文件与迁移落位这类缺陷恰恰只在
   干净项目或旧项目上出现。
4. **模板与技能正文按「任意项目」写。** 不写死本仓的路径、包名、任务历史与阶段编号；
   两个既有实例：`guides/skill-docs-package.md` 的 K8（项目状态路由不复制进技能）、
   req:core/disk-format#spec-template-guards（模板断言不得写死本仓字面量）。

**反例 / 正例**

- 反例：本仓升级后 `.agents/skills` 残留旧文件，于是加一条只清这个路径的补丁——其他项目的
  同类残留继续存在。
- 正例：把残留当成「清单差集 / 迁移未覆盖」的证据，修通用差集报告与迁移注册，让每个项目
  都能看见并处置（req:scope#manifest-diff-contract）。

---

## v0.1 功能范围 {#v01-feature-scope}

### 做什么 {#what-is-in-scope}

1. `cli init` — 生成 `.specrune/` 骨架；技能安装不在 init 内，由 `specrune skills install --adapter <adapter> --scope global|project` 单独管理（global 落 `~/.agents/skills`，project 落 `<项目>/.agents/skills`），Claude / DSH 的额外落点链接优先、复制回退。技能命令含 `install` / `remove` / `status` / `migrate`：`migrate` 搬整份清单，先写目标 scope、后删源清单内哈希匹配的文件，用户改过的文件保留并告警；项目与全局两处同时受管时 init / update 只提示迁移，不自动搬。`--adapter` 是宿主适配器标识（opencode / pi / claude / codex / dsh），不是 OS；DSH 技能只支持 global（project 自动纠正）；Codex 的插件安装只支持 project，但技能本身两种 scope 都支持，插件安装器会纠正并打印实际 scope。项目根存在 `.specrune-disabled`（或缺少 `.specrune/`）时自动注入与宿主插件关闭，显式 CLI 命令仍可用。平台适配（Pi / OpenCode / DSH / Claude Code / Codex）已迁到 `plugins/`，init 不写任何宿主文件、不识别平台旗标；可重复执行且幂等。`--force` 对 `.specrune/config.yaml` 是合并而非覆盖：补模板缺键、用户段与自定义键逐字保留，文件无法解析时报错且不改动原文件。交互语义见 req:scope#cli-init-interaction（一屏预览：全部推导值连同来源一次列出，回车即接受）。引导任务（00-bootstrap-guidelines）**仅在全新初始化（init 开始前 `.specrune/` 不存在）时创建**，任务目录已存在的重跑（无论目录是否为空）不再生成引导任务，新开发者加入（本机无 `.developer`）仍创建 join 任务——接受的取舍：init 中断的恢复路径收窄为「重跑补齐脚手架但不补建引导任务」，需要时手动 `specrune task create` 或删除 `.specrune` 重新 init；config.yaml 已声明包的重跑不再写仓库根规范目录；`.specrune/spec/` 在 init 开始前已存在时整块跳过（视为用户领地：不补铺缺文件、不覆盖、不认领清单条目，`--force` 也不例外，monorepo 的 `spec/<pkg>/` 同受此判据覆盖；删除该目录后重跑 init 可重新铺设）
2. ~~Go 常驻守护进程~~ ——**已废弃（2026-09-27，编号保留以免条目漂移）**：整层删除（本地套接字 JSON-RPC、惰性单例、崩溃自愈、版本一致性重启、访问令牌校验、仓库路径白名单），承接见 req:architecture#injection-bridge-percall。
3. 规范索引 + 上下文编译 + 注入快照
4. 任务状态机（create / start / current / finish / archive，绑定入口为 `task start`，见 req:injection-chain#task-state-machine-binding）
5. Pi 扩展薄壳（`plugins/pi/src/extension.ts`，由 `npm i -g specrune-pi && specrune-pi install` 落全局 `~/.pi/agent/`；插件包依赖 `specrune`，安装器注入平台二进制）：`session_start` 提示、`before_agent_start` 注入（稳定内容进 systemPrompt、逐轮变化走 message，保前缀缓存；派发指引进独立的 `specrune-dispatch` 段）、`tool_call` 给 bash 带会话标识。**不注册任何模型工具**（req:injection-chain#subagent-dispatch；CLI 调用全部异步，扩展内禁止 `execFileSync`）
6. 子代理派发（implement / check / research）走宿主的派发工具，识别与降级正确（探不到就明说、不幻觉工具），子代理按角色定义自行编译上下文，子会话内闸门生效（无二次注入）
7. ~~只读控制台 / 只读 API~~ ——**已废弃（v0.4.0，2026-10-01，编号保留以免条目漂移）**：`internal/console` 整包与 `cli console` 命令整体删除，`/api/*` 失去唯一消费者，本仓库零网络服务面；fork 的客户端改 Rust 直读 `.specrune/` 文件。
8. **多平台宿主适配（v0.1.1 转正；P5 迁到插件）**——CLI 核心平台无关，只保留会话身份识别（平台环境变量审计表 / 钩子载荷 / shell 票据三通道）与 `platforms` 查询命令；Pi / OpenCode / DSH / Claude Code / Codex 的运行时 glue、agent 定义、命令与安装器都在 `plugins/`，由各插件的 `install` 默认写宿主用户级目录（Codex 项目级）。`session/prompt` 握手已删（`session.handshake` 随守护进程一起消失，协议版本协商失去对象，req:architecture#daemon-rpc-retired）；两个宿主改由**同一座 `hook-serve` stdio 桥**承载逐轮注入（req:architecture#injection-bridge-process-shape）
9. **`mem` 跨平台历史会话检索（v0.1.1 转正）**——读取各宿主本地会话记录（JSONL / SQLite，七家平台适配器），提供 `list` / `search`（加权讨论广度优先、同广度密度破平，见 req:mem-search-scoring#mem-search-scoring）/ `context`（命中轮下钻）/ `extract`（含 `--phase` / `--grep` 过滤的导出）/ `projects`；SQLite 走纯 Go 驱动，`CGO_ENABLED=0` 静态构建不受影响
10. ~~多 Agent channel 运行时~~ ——**已移除（v0.1.2，编号保留以免条目漂移）**：`specrune channel` 子命令组与 `internal/channel/` 整包整体删除；spawn 场景由宿主的派发工具（第 6 项）承接。
11. **生命周期管理（v0.1.1 转正）**——`update`（模板更新，三向合并：用户改过的文件逐个询问，交互选项为覆盖 / 跳过 / 生成 .new 副本并可对剩余冲突「全部生效」，批处理走 dry-run / force / skip-all / create-new；待处理的路径迁移默认纳入计划，需要确认的重命名/删除类迁移项逐项询问，选项为先备份再执行（默认）/ 直接执行 / 跳过；只剩迁移冲突（新旧路径都在）而没有可执行项时，走「无需改动任何文件」出口也必须明确提示需手工处理，版本戳照常推进）、`uninstall`（移除本工具写入的全部文件）、`ablate` / `restore`（临时抹掉全部痕迹并可精确还原，用于对照实验）。四者共享三条纪律：交互式确认、先备份再写、dry-run 真的不写
12. **`workflow` 模板切换（v0.1.1）**——列出 / 切换 `.specrune/workflow.md` 模板（native / tdd）；交互终端下无 `--template` 时弹模板选择列表；目标文件被改动时三选一（覆盖 / 写 `.new` 副本 / 跳过），非交互要求显式 `--force` 或 `--create-new`。外部 marketplace 模板源不在范围内（req:scope#explicitly-not-in-scope）
### init 交互：一屏预览 {#cli-init-interaction}

交互终端里的 init 不再逐项打断：把能自己算的事实——开发者身份、规范类型、monorepo 包、任务追踪
模式与坐标、宿主与技能状态——连同**来源**（`git config` / `磁盘线索` /
`git-remote:<名>` / `旗标` / `缺省`，remote 认不出写「未识别 git remote」）列成一屏，回车即全接受；
身份取 `git config user.name`，全空标「需填写」。`q` 取消（退出码 0，零写入），输序号
只改那项再重绘同一屏；已初始化且任务目录非空时同屏标「将重初始化」（只补缺失文件）。
monorepo 线索命中即启用（屏上只读，手改 `packages`）；开发者、规范类型、追踪模式可改。
`config.yaml` 追踪段里已有非空值只补不改（req:external-tracker#tracker-command-surface），屏上那几行
只读并注明原因——能改的项必须真的会落盘，否则就是假成功。
`--json` / `--force` / 任意显式旗标（`--developer` / `--type` / `--package` / `--tracker*`）/ 非终端
一律跳过此屏。屏上宿主 / 技能行**只读**：技能由 `specrune skills install --adapter <宿主>` 装，
init 绝不安装技能也不写宿主文件。成功只剩一行结果加至多一条下一步（缺技能给安装命令，否则给引导
任务或 `workflow --list`），细节进 `--verbose`。落盘仍走 `InitProject` + `applyTrackerInit`；
`--json` 键序不变、新字段 `omitempty`。

### 明确不做 {#explicitly-not-in-scope}

社区市场与模板生态、TUI 进度卡片美化。

> v0.1.1 曾把多平台适配、跨平台会话记录检索、`ablate` / `restore` 列在此处，后来实测可行，
> 已转为正式范围（req:scope#what-is-in-scope）。转正的判据是**实测过**而不是「觉得能做」。

---

## 里程碑 {#milestones}

| 阶段 | 目标 | 验收标准 |
|---|---|---|
| M0 骨架 | Go module 就位、注入链可跑 | **Windows 与 WSL 双平台 `go build ./...` + `go vet ./...` 通过**——仓库级构建门槛，每次改动都要满足 |
| M1 注入 | 规范索引 + 编译 + 注入生效 | AI 的回答中能确认读到了指定规范 |
| M2 状态机 | 任务全生命周期 + 显式绑定 | 多 worktree 并行不串任务 |
| M4 子代理 | implement / check / research 派发 | 子代理失败能被正确识别而非误判成功 |

---

## 清单与模板集合的差集：孤儿必须可被报告 {#manifest-template-diff}

### 根因：`AnalyzeChanges` 只遍历本次模板集合的 key {#manifest-diff-root-cause}

差集的来历与两次发作记录见附录（`#manifest-diff-background`）：一个记在
`.specrune/.template-hashes.json` 里、已不在模板集合中的路径，既不进任何一桶、也不被报告——
直到 uninstall 按清单逐条 unlink 才第一次被碰到。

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
| **尚未执行**的迁移，其 `From` 覆盖 | `pathUnderAnyRoot(键, pendingMigrationManifestRoots(cwd))` | 一条**还没执行**的迁移，其源本来就不在当前模板集里 → 报它是孤儿 = 叫用户去删掉 update 马上要搬走的文件 |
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

理由是清单的语义：它是**所有权记录**（`specrune/templatehash.go` 包注释：「哪些文件是本工具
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
   分发」的，也有 `InitializeHashes` 对 `.specrune/` 无差别递归扫描（`core/internal/specrune/templatehash.go`）
   扫进去的、**本工具从没写过**的（`.specrune/` 下 agents 目录那 5 条即属后者，
   见 index.md 疑似缺陷表）。对后者说「曾由本工具写入」是假话，用户会去找一个
   自己没做过的写入操作——比「被你删除」更糟。

### 守护测试：差集必须为空 {#manifest-diff-guard}

模板集合与清单条目的差集必须为空（或落在明确白名单内），把这类问题挡在 CI 而不是下一次
人工审计。守卫读**真实清单 × 真实模板集合**：孤儿两次都发生在本仓库自己的安装副本上，
合成夹具证明不了「真实清单里没有孤儿」。

为此 `update` 的模板集合组装从 `cli` 包搬进 `specrune.UpdateTemplateSet(cwd)`，守卫与
`cmdUpdate` 共用同一个函数——**守卫若自己重拼一份模板集合，两处迟早漂移，而漂移的后果
恰好就是本缺陷本身**。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 清单差集的根因：覆盖面必须一致 {#manifest-diff-background}

正文只留结论；这里是完整来历。具体症状：

- 走不到 `ChangeUserDeleted` 分支——那条分支要求路径**先**在 `templates` 里；
- 进不了任何一桶，因此不会被写盘、不被清理；
- **不会被报告**。

清单说「这个文件归本工具管」，而 update 的代码**永远不会来看它**。这类路径对
`specrune update` 完全隐形，直到 uninstall 按清单逐条 unlink 时才第一次被碰到。

**同一根因已经发作两次**，两次都是人工清理：

| # | 孤儿 | 发现方式 | 处置 |
|---|---|---|---|
| 1 | `.agents/skills/specrune-channel/` 6 个文件 | 人工审计 | 已手工删（`f128ae9` 删 core 资产时漏了安装副本） |
| 2 | `.specrune/agents/*.md` 5 条 | 2026-10-05 审计 | 正文移除清单条目（定性见任务 design.md） |

`specrune/workflowtemplates.go` 顶部那条既有注释（「必须**移除**哈希条目——否则 update 会静默地
把用户选定的变体覆盖回 native」）记的是同一个坑的**另一种**症状：那次是「错误覆盖」，
这次是「彻底隐形」。**同一根因，两种症状。**

### 上游现状 {#upstream-status}

对标的上游项目是 AGPL-3.0、单点主导、平台适配税很重：2026-09 收尾时提交面已静止、issue 面
仍在涨（「静止」只指代码，不指社区）。**结论：它是低频维护状态，不是稳定规格**——上游恢复
活动时积压的 issue 里可能带格式变更，故上游格式仍是演化风险（req:engineering#risk-and-open-items）。
具体 star / 版本 / 提交数这类数字不写在这里：它们按天变化，读完就假。

### 不做 {#manifest-diff-not-done}

- **不改 `update` 的三向合并语义**：五个既有桶的分类与消费方式一字未改，差集是独立的新桶；
- **不自动清理**差集条目（req:scope#manifest-diff-report-only）；
- **不批量处理差集里的其它条目**——守护测试会把它们逐条列出来，但**逐条定性是独立决策**；
- 不改 `.specrune/workflow/agents/`（那批已在 v0.1.2 移除并有规格交代，见 req:scope#what-is-in-scope 墓碑）。

---
