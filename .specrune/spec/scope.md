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
| 并发模型 | goroutine + 阻塞式 I/O（stdlib） | 全阻塞式 I/O 是 Go 的默认范式，不需要额外抽象层；传输载体是 stdio 管道（`os.File`），不存在「被寻址的长连接」这类对象，故也没有它的 deadline 语义（req:architecture#injection-bridge-process-shape） |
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
  都能看见并处置（req:core/manifest-diff#manifest-diff）。

---

## v0.1 功能范围 {#v01-feature-scope}

### 做什么 {#what-is-in-scope}

1. `cli init` — 生成 `.specrune/` 骨架；技能安装不在 init 内，由 `specrune skills install --adapter <adapter> --scope global|project` 单独管理（global 落 `~/.agents/skills`，project 落 `<项目>/.agents/skills`），Claude / DSH 的额外落点链接优先、复制回退。技能命令含 `install` / `remove` / `status` / `migrate`：`migrate` 搬整份清单，先写目标 scope、后删源清单内哈希匹配的文件，用户改过的文件保留并告警；项目与全局两处同时受管时 init / update 只提示迁移，不自动搬。`--adapter` 是宿主适配器标识（opencode / pi / claude / codex / dsh），不是 OS；DSH 技能只支持 global（project 自动纠正）；Codex 默认宿主安装只支持 project（仅安装原生 Hooks 见 req:codex-host#codex-native-plugin），但技能本身两种 scope 都支持，插件安装器会纠正并打印实际 scope。项目根存在 `.specrune-disabled`（或缺少 `.specrune/`）时自动注入与宿主插件关闭，显式 CLI 命令仍可用。平台适配（Pi / OpenCode / DSH / Claude Code / Codex）已迁到 `plugins/`，init 不写任何宿主文件、不识别平台旗标；可重复执行且幂等。`--force` 对 `.specrune/config.yaml` 的合并语义由 `TestInitForceMergesConfigPreservingUserSections`（`core/internal/specrune/init_reinit_test.go`）强制。交互语义见 req:scope#cli-init-interaction（一屏预览：全部推导值连同来源一次列出，回车即接受）。引导任务（00-bootstrap-guidelines）**仅在全新初始化（init 开始前 `.specrune/` 不存在）时创建**，任务目录已存在的重跑（无论目录是否为空）不再生成引导任务，新开发者加入（本机无 `.developer`）仍创建 join 任务——接受的取舍：init 中断的恢复路径收窄为「重跑补齐脚手架但不补建引导任务」，需要时手动 `specrune task create` 或删除 `.specrune` 重新 init；config.yaml 已声明包的重跑不再写仓库根规范目录；`.specrune/spec/` 的「已存在即用户领地」判据（含 `--force` 与 monorepo `spec/<pkg>/`）由 `TestInitSkipsExistingSpecDir` / `TestInitSkipsExistingSpecDirMonorepo` / `TestInitRecreatesMissingSpecDir`（`core/internal/specrune/init_reinit_test.go`）强制
2. ~~Go 常驻守护进程~~ ——**已废弃（2026-09-27，编号保留以免条目漂移）**：整层删除（本地套接字 JSON-RPC、惰性单例、崩溃自愈、版本一致性重启、访问令牌校验、仓库路径白名单），承接见 req:architecture#injection-bridge-percall。
3. 规范索引 + 上下文编译 + 注入快照
4. 任务状态机（create / start / current / finish / archive，绑定入口为 `task start`，见 req:injection-chain#task-state-machine-binding）
5. Pi 扩展薄壳（`plugins/pi/src/extension.ts`，由 `npx specrune-pi install` 落全局 `~/.pi/agent/`；安装器引导安装常驻的 `specrune` CLI 并注入平台二进制）：`session_start` 提示、`before_agent_start` 注入（稳定内容进 systemPrompt、逐轮变化走 message，保前缀缓存；派发指引进独立的 `specrune-dispatch` 段）、`tool_call` 给 bash 带会话标识。**不注册任何模型工具**（req:subagent-dispatch#subagent-dispatch；CLI 调用全部异步，扩展内禁止 `execFileSync`）
6. 子代理派发（implement / check / research）走宿主的派发工具，识别与降级正确（探不到就明说、不幻觉工具），子代理按角色定义自行编译上下文，子会话内闸门生效（无二次注入）
7. ~~只读控制台 / 只读 API~~ ——**已废弃（v0.4.0，2026-10-01，编号保留以免条目漂移）**：`internal/console` 整包与 `cli console` 命令整体删除，`/api/*` 失去唯一消费者，本仓库零网络服务面；fork 的客户端改 Rust 直读 `.specrune/` 文件。
8. **多平台宿主适配（v0.1.1 转正；P5 迁到插件）**——CLI 核心平台无关，只保留会话身份识别（平台环境变量审计表 / 钩子载荷 / shell 票据三通道）与 `platforms` 查询命令；Pi / OpenCode / DSH / Claude Code / Codex 的运行时 glue、agent 定义、命令与安装器都在 `plugins/`，由各插件的 `install` 默认写宿主用户级目录（Codex 项目级）。`session/prompt` 握手已删（`session.handshake` 随守护进程一起消失，协议版本协商失去对象，req:architecture#daemon-rpc-retired）；两个宿主改由**同一座 `hook-serve` stdio 桥**承载逐轮注入（req:architecture#injection-bridge-process-shape）
9. **`mem` 跨平台历史会话检索（v0.1.1 转正）**——读取各宿主本地会话记录（JSONL / SQLite，八家平台适配器），提供 `list` / `search`（加权讨论广度优先、同广度密度破平，见 req:mem-search-scoring#mem-search-scoring）/ `context`（命中轮下钻）/ `extract`（含 `--phase` / `--grep` 过滤的导出）/ `projects`；SQLite 三宿主（OpenCode/ZCode/Devin）经内嵌 Node 脚本（`node:sqlite` 行级桥接，需 Node 22.13+）读取，Node 不可用时告警跳过且不影响五家 JSONL 宿主；核心不链接 SQLite 驱动，`CGO_ENABLED=0` 静态构建不受影响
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

## 清单与模板集合的差集 {#manifest-template-diff}

清单登记的路径与当前模板集合对不上时，差集必须被 `update` 报告——它不报，这些路径就只能等到
`uninstall` 按清单逐条 unlink 时才第一次被碰到。由
`TestAnalyzeChangesReportsUndistributedPaths`（`core/internal/specrune/undistributed_test.go`）强制。
契约、三类排除项、文案约束与守护测试见 req:core/manifest-diff#manifest-diff。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 上游现状 {#upstream-status}

对标的上游项目是 AGPL-3.0、单点主导、平台适配税很重：2026-09 收尾时提交面已静止、issue 面
仍在涨（「静止」只指代码，不指社区）。**结论：它是低频维护状态，不是稳定规格**——上游恢复
活动时积压的 issue 里可能带格式变更，故上游格式仍是演化风险（req:engineering#risk-and-open-items）。
具体 star / 版本 / 提交数这类数字不写在这里：它们按天变化，读完就假。
