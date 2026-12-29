# 范围与目标

## 背景与目标 {#background-and-goals}

### 我们为什么重写而不是 fork {#why-rewrite-not-fork}

上游采用 AGPL-3.0，fork 后的修改必须同样以 AGPL 开源（含对外提供网络服务的场景）。本项目要求可闭源、可自主演化，因此采用 **clean-room 重写**：只借鉴公开的理念与目录约定，不复制其代码、文档文案与模板内容。

验证：人工审阅（路线说明，不可机械判定）。

### 目标 {#goals}

为 AI 编码 Agent（Pi 与 OpenCode v2 为深度集成宿主，CLI 核心对多宿主保持平台无关）提供一套「规范 / 任务 / 记忆」持久化层，并在每次会话中自动、精准地注入上下文来消除注入过程的黑盒。

验证：人工审阅（目标声明，不可机械判定）。

### 非目标 {#non-goals}

不做社区市场与模板生态；自更新由 req:upgrade-contract#upgrade-behavior-contract 提供（`upgrade` 经 GitHub Release 更新二进制；模板与文件的版本更替仍走本地 `update` 命令的三向合并）。

验证：人工审阅（边界声明，不可机械判定）。

---

## 已确认的关键决策 {#confirmed-decisions}

| 维度 | 决定 | 理由 |
|---|---|---|
| 复刻路线 | Clean-room 重写 | 需闭源；不承接上游代码与演化约束 |
| 目标场景 | **以辅助其他项目开发为主；本仓库只是 dog food**（req:scope#external-project-first） | 价值发生在别的项目的日常开发里；本仓只复现问题，不能当需求来源 |
| 宿主平台 | CLI 核心平台无关；Pi 经扩展、OpenCode v2 经插件 + `hook-serve` 子进程桥深度集成（每次调用现开进程，req:architecture#bridge-no-cache） | 直接接管存量旧项目（import 迁移）带进多宿主识别；两宿主共用同一座 stdio 桥 |
| 产品形态 | **CLI（v0.4.0）** | 零网络服务面；磁盘格式契约以 `.specrune/spec/core/disk-format.md` 为锚点 |
| 数据目录 | 兼容 `.specrune` 目录格式 | 可直接吃现有项目与社区模板 |
| 核心语言 | **Go 1.27.3** | 作者最熟；交叉编译出静态单二进制，详见 req:engineering#go-engineering-constraints |
| 并发模型 | goroutine + 阻塞式 I/O（stdlib） | 传输载体是 stdio 管道，没有被寻址的长连接 deadline 语义（req:architecture#injection-bridge-process-shape） |
| 进程形态 | **无常驻进程** | 注入链是每次调用现开、父子同生共死的 `hook-serve` 子进程（req:architecture#injection-bridge-percall） |
| 子代理 | **派发归宿主模型工具：扩展不注册工具、不自带运输层**，只按活动工具名识别派发面并把角色映射与纪律注入 prompt 稳定段（req:subagents#subagent-host-dispatch） | 自研 spawn 与双适配器已删；代价明确接受：curated context 由子代理自己编译；**明确放弃**：主会话崩溃后子代理继续存活、无派发工具会话里工作流只能就地完成 |
| 项目命名 | **SpecRune** | 三平台均无同域撞名（req:naming-review#naming-review） |

验证：人工审阅（决策记录）。

### 改动取向：以辅助其他项目开发为主，本仓库只是 dog food {#external-project-first}

**判据：对 SpecRune 的任何改动都要能回答「它让哪个外部项目的哪个使用场景变好」。只在本仓库成立的需求，不驱动产品面变化。**

本仓用 SpecRune 开发 SpecRune 是 dog food，不是需求来源；本仓带着外部项目没有的历史状态（自定模板、已执行的迁移、历史任务与安装副本），故「本仓能复现」不能证明「全新 init 或旧项目 update/upgrade 后也对」。

四条可执行边界：① 只对本仓成立的捷径不写成通用契约（本仓手工状态是复现材料，处置是修数据或修通用逻辑）；② 只服务本仓工作流的功能不进产品面；③ 本仓复现是起点不是验收——涉及 init/update/upgrade/模板/技能/迁移的改动，至少再走一次全新 init 的项目与旧版本升级的既有项目；④ 模板与技能正文按「任意项目」写，不写死本仓路径、包名、任务历史与阶段编号（req:guides/skill-docs-package、req:core/disk-format#spec-template-guards）。

反例：本仓升级后残留旧文件就加一条只清该路径的补丁（其他项目的同类残留继续存在）。正例：把残留当成差集/迁移未覆盖的证据，修通用差集报告与迁移注册（req:core/manifest-diff#manifest-diff）。

验证：人工审阅（取向声明）。

---

## v0.1 功能范围 {#v01-feature-scope}

### 做什么 {#what-is-in-scope}

1. `cli init` — 生成 `.specrune/` 骨架；技能安装不在 init 内，由 `specrune skills install --adapter <adapter> --scope global|project` 单独管理（global 落各宿主原生用户目录：Codex `~/.agents/skills`、Pi `~/.pi/agent/skills`、OpenCode `~/.config/opencode/skills`、DSH `<DSH_HOME>/skills` 或 `--skills-dir`，project 统一落项目 `.agents/skills`，新安装不再产生额外落点）。技能命令含 install/remove/status/migrate：migrate 搬整份清单，先写目标 scope 后删源清单内哈希匹配的文件，用户改过的保留并告警；项目与全局同时受管时 init/update 只提示不自动搬。`--adapter` 是宿主适配器标识（opencode / pi / codex / dsh），不是 OS。项目根存在禁用标记或缺少 `.specrune/` 时自动注入与宿主插件关闭，显式 CLI 命令仍可用。平台适配已迁到 `plugins/`，init 不写任何宿主文件、不识别平台旗标；可重复执行且幂等。`--force` 对 config.yaml 的合并保留用户段落（`TestInitForceMergesConfigPreservingUserSections`）。全新初始化不创建任务（引导由 explicit-only 的 `specrune-setup` 技能或手动 `task create` 驱动，重跑 init 也不补建）；config.yaml 已声明包的重跑不再写仓库根规范目录；规范目录「已存在即用户领地」（含 `--force` 与 monorepo 包目录）由 `TestInitSkipsExistingSpecDir` / `TestInitSkipsExistingSpecDirMonorepo` / `TestInitRecreatesMissingSpecDir` 强制。
2. ~~Go 常驻守护进程~~ — 已废弃并整层删除，承接见 req:architecture#injection-bridge-percall（编号保留）。
3. 规范索引 + 上下文编译 + 注入快照。
4. 任务状态机（create / start / current / finish / archive，绑定入口为 `task start`，见 req:injection-chain#task-state-machine-binding）。
5. Pi 扩展（Pi 原生包或受管的项目与全局入口）：会话开场提示、逐轮注入（稳定内容进 system prompt、逐轮变化走 message 保前缀缓存；派发指引进独立段）、给 bash 带会话标识；**不注册任何模型工具**，CLI 调用全部异步（禁止同步调子进程）。
6. 子代理派发（implement / check / research）走宿主派发工具，识别与降级正确（探不到就明说、不幻觉工具），子代理按角色定义自行编译上下文，子会话内闸门生效。
7. ~~只读控制台 / 只读 API~~ — 已废弃并整体删除，本仓库零网络服务面（编号保留）。
8. **多平台宿主适配** — CLI 核心平台无关，只保留会话身份识别（环境变量审计表 / 钩子载荷 / shell 票据三通道）与 `platforms` 查询；Pi / OpenCode / DSH / Codex 的运行时 glue、agent 定义、命令与安装器都在 `plugins/`，由各插件按范围写入宿主目录；两宿主改由同一座 `hook-serve` stdio 桥承载逐轮注入（req:architecture#injection-bridge-process-shape）。
9. **`mem` 跨平台历史会话检索** — 读各宿主本地会话记录（JSONL / SQLite），提供 list / search（加权讨论广度优先、同广度密度破平，req:mem-search-scoring#mem-search-scoring）/ context / extract / projects；SQLite 宿主经内嵌 Node 脚本（`node:sqlite`，需 Node 22.13+）读取，Node 不可用告警跳过且不影响 JSONL 宿主；核心不链接 SQLite 驱动。
10. ~~多 Agent channel 运行时~~ — 已移除（编号保留）。
11. **生命周期管理** — `update`（三向合并：用户改过的文件逐个询问；交互选项覆盖/跳过/生成 .new 副本并可全部生效，批处理走 dry-run/force/skip-all/create-new；路径迁移默认纳入计划，重命名/删除类逐项询问，选项先备份再执行（默认）/直接执行/跳过；只剩迁移冲突时必须明确提示需手工处理且版本戳照常推进）、`uninstall`（移除全部写入文件）、`ablate` / `restore`（临时抹掉全部痕迹并可精确还原）。共享纪律：交互式确认、先备份再写、dry-run 真的不写。
12. **`workflow` 模板切换** — 列出/切换模板（native / tdd）；交互终端下无 `--template` 时弹选择列表；目标文件被改动时三选一（覆盖/写 .new 副本/跳过），非交互要求 `--force` 或 `--create-new`。外部 marketplace 模板源不在范围（req:scope#explicitly-not-in-scope）。

验证：go test ./internal/specrune ./internal/cli（init 幂等与领地断言：`TestInitSkipsExistingSpecDir`、`TestInitForceMergesConfigPreservingUserSections`）。

### init 交互：一屏预览 {#cli-init-interaction}

交互终端里的 init 不再逐项打断：把能自己算的事实（开发者身份、规范类型、monorepo 包、任务追踪模式与坐标、宿主与技能状态）连同**来源**列成一屏，回车即全接受；身份取 `git config user.name`，全空标需填写；`q` 取消（退出码 0，零写入），输序号只改那项再重绘同屏；已初始化且任务目录非空时同屏标将重初始化（只补缺失文件）。monorepo 线索命中即启用（屏上只读，手改 `packages`）；开发者、规范类型、追踪模式可改。config.yaml 追踪段已有非空值只补不改（req:external-tracker#tracker-command-surface），屏上只读并注明原因——能改的项必须真的会落盘，否则就是假成功。`--json` / `--force` / 任意显式旗标 / 非终端一律跳过此屏。宿主/技能行只读（init 绝不安装技能也不写宿主文件）；成功只剩一行结果加至多一条下一步，细节进 `--verbose`；`--json` 键序不变、新字段 `omitempty`。

验证：go test ./internal/cli ./internal/specrune（一屏预览跳过条件与零写入断言）。

### 明确不做 {#explicitly-not-in-scope}

社区市场与模板生态、全屏 TUI 进度卡片美化。曾列为不做的能力实测可行后已转正（req:scope#what-is-in-scope）；转正判据是实测过而不是觉得能做。

验证：人工审阅（边界声明，不可机械判定）。

---

## 里程碑 {#milestones}

| 阶段 | 目标 | 验收标准 |
|---|---|---|
| M0 骨架 | Go module 就位、注入链可跑 | Windows 与 WSL 双平台 `go build ./...` + `go vet ./...` 通过——仓库级构建门槛 |
| M1 注入 | 规范索引 + 编译 + 注入生效 | AI 的回答中能确认读到了指定规范 |
| M2 状态机 | 任务全生命周期 + 显式绑定 | 多 worktree 并行不串任务 |
| M4 子代理 | implement / check / research 派发 | 子代理失败能被正确识别而非误判成功 |

验证：人工审阅（里程碑记录）；`task pr` 的构建步骤作为 M0 门槛的执行。

---

## 清单与模板集合的差集 {#manifest-template-diff}

清单登记的路径与当前模板集合对不上时，差集必须被 `update` 报告——它不报，这些路径就只能等到 `uninstall` 按清单逐条 unlink 时才第一次被碰到。契约、排除项、文案约束与守护见 req:core/manifest-diff#manifest-diff。

验证：go test ./internal/specrune（`TestAnalyzeChangesReportsUndistributedPaths`）。

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 上游现状 {#upstream-status}

对标上游为 AGPL-3.0、单点主导、平台适配税重；结论是低频维护状态、不是稳定规格——上游恢复活动时积压 issue 可能带格式变更，故上游格式仍是演化风险（req:engineering#risk-and-open-items）。star / 版本 / 提交数这类数字不写在这里，它们按天变化、读完就假。

验证：人工审阅（历史记录）。
