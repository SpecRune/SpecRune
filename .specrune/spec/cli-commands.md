# CLI 命令面与运维

### 已退役：控制台与 repo prune（v0.4.0） {#console-detail-view} {#console-full-clickable-truncation} {#console-visual-system} {#stale-repo-prune} {#repo-prune-contract-retired}

`internal/console`、`web/` 与用户级仓库登记已整体删除，本仓库回归零网络服务面。
现行 CLI 面见 req:cli-commands#upgrade-command；磁盘格式以 req:backend/disk-format 为锚点。
保留的教训：只增不减的名单必然沉淀死条目；凡「内存副本 + 磁盘文件」的双真相结构，先问清理路径是否对称。

---

## `workflow` 子命令：模板切换与块补齐 {#workflow-command-contract}

`core/internal/cli/workflow.go` 的 `App.cmdWorkflow` 同时承担模板切换与 `sync` 两种职责。
`sync` 是 `workflow.md` 块补齐的唯一入口。

### 命令面

```text
specrune workflow [--list] [--template <id>] [--force] [--create-new] [--repo <路径>]
specrune workflow sync [--check] [--dry-run] [--repo <路径>]
```

- 第一个参数恰为 `sync` 时进入 `sync` 子命令；其余位置参数静默忽略。
- `--template` 的 id 由 `specrune.ResolveWorkflowTemplate` 决定；未知 id 报错并列出可用模板。
- `--create-new` 写 `<原名>.new`，不碰当前文件和哈希清单。

### sync 契约 {#workflow-sync-contract}

- 输入：`.specrune/workflow.md` 与内置模板（native / tdd）。
- 模板选择：按块正文逐字命中数投票，标题作平票兜底；都改过才回到 native。
- 输出：只把所选模板中缺失的 `[workflow-state:*]` 块追加到文件末尾。
- 已有块（含用户改过的正文）一个字不动；追加段以
  `<!-- Added by specrune workflow sync -->` 标记。
- 幂等：第二次运行读到块已齐，计划为空，不写盘。
- 行尾：追加段跟随原文件（CRLF / LF），不产生混合行尾。
- `--check`：只报告缺失块，缺块时退出码 `1`；`--dry-run`：打印将追加内容，不写盘。
- `update` 自动调用同一函数；`--skip-all` / `--create-new` / `update.skip` 命中时
  不落盘；`--force` 或模板整份覆盖时不追加。
- tdd 项目只补 tdd 自己的块，不注入 native 的 inline / mixed 块。

### 错误矩阵

| 条件 | 行为 | 退出码 |
|---|---|---|
| `workflow.md` 不存在 | 提示先 `init` 或 `workflow --template native` | 1 |
| `--check` 有缺失块 | 列出块名，不写盘 | 1 |
| `--check` 无缺失块 | 报「已包含全部内置状态块」 | 0 |
| `--dry-run` | 打印追加内容，不写盘 | 0 |
| 正常 sync 有缺失 | 追加并报告块名 | 0 |
| 正常 sync 无缺失 | 报「已包含全部内置状态块」 | 0 |

### 测试断言点

- `TestWorkflowSyncAppendsAndIsIdempotent`：追加后块齐全，第二次运行不写盘。
- `TestWorkflowSyncCheckReportsWithoutWriting`：`--check` 缺块退出码 1 且不写盘。
- `TestWorkflowSyncDryRunPrintsWithoutWriting`：`--dry-run` 只打印。
- `TestApplyWorkflowSyncHandlesMissingTrailingNewline`：无尾换行时追加段与旧内容隔开。
- `TestWorkflowSyncRefreshesCleanHash`：未改动文件在 sync 后刷新哈希。
- `TestUpdateRunsWorkflowSync`：`update` 自动补齐。
- `TestUpdateRespectsUpdateSkipForWorkflowSync`：`update.skip` 不落盘。
- `TestUpdateDoesNotInjectNativeBlocksIntoTDDWorkflow` / `TestPlanWorkflowSyncFillsMissingTDDBlocksFromTDDTemplate`：
  tdd 只补自己的块。
- `TestWorkflowSyncTemplateUsesTitleWhenBodiesAreEdited`：正文全改时标题兜底。

### `dispatch` 配置与 Phase 3 边界 {#dispatch-config-boundaries}

`dispatch` 下只读 `mode` / `research` / `implement` / `check` 四个键。Phase 3
（收尾 / commit / archive）没有派发行为，不存在 `finish` 键；未知键被忽略，
`specrune doctor` 逐条告警且仅 warnings 不拦退出码（0）。tdd 模板只有 check
侧的两个 inline 变体，见 req:consistency#breadcrumb-routing R1b。

---

## 技能安装模式与 `skills` 子命令 {#skills-install-modes}

### 两种模式 {#skills-two-modes}

`specrune init` 只建 `.specrune/`，不安装技能。技能由 CLI 统一分发，宿主安装器调用
`specrune skills`；安装模式只有一个决策点（`--scope`）。宿主安装器裸跑时默认
project（dsh 仍 global），缺 `.specrune/workflow.md` 会先自动调用
`specrune init --dir <项目根> [--developer <名字>]`；`-g` 等价 `--scope global`
且与 `--scope` 互斥。`specrune skills` 子命令的 `--scope` 默认值仍是 global，
project 仍要求目标目录已初始化。

| 模式 | 技能落点 | 项目内资产 |
|---|---|---|
| `global`（默认） | `~/.agents/skills/`；Claude 额外 `~/.claude/skills/`，DSH 额外 `$DSH_HOME/skills/` 或 `--skills-dir` | 只有 `.specrune/` |
| `project` | `<项目>/.agents/skills/`；Claude 额外 `<项目>/.claude/skills/` | `.specrune/`、`.agents/skills/`、宿主目录 |

- `--adapter` 取 `opencode` / `pi` / `claude` / `codex` / `dsh`，是**宿主适配器标识**，
  不是 OS / 机器名。技能 scope 能力：OpenCode / Pi / Claude / Codex 双 scope；
  DSH 只 global（project 自动纠正）。插件安装器的能力另算：Codex 插件只有 project、
  DSH 插件只有 global；技能 scope 不受插件 scope 限制（Codex 技能可全局共享）。
  纠正发生在插件安装器层，必须输出实际 scope。
- project scope 要求目标目录已有 `.specrune/`；缺失时 fail-closed 并提示
  `specrune init`，不落任何技能文件。
- 同一宿主 global / project 互斥：两处同时启用会重复注入；`init` / `update` 检测到
  两处都有受管技能时只提示迁移，不自动搬。

### 命令契约 {#skills-command-contract}

```text
specrune skills install --adapter <adapter> [--scope global|project] [--dir <路径>] [--skills-dir <路径>] [--dry-run] [--force] [--json]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <路径>] [--skills-dir <路径>] [--dry-run] [--force] [--json]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <路径>] [--skills-dir <路径>] [--json]
specrune skills migrate --scope <global|project> [--dir <路径>] [--skills-dir <路径>] [--dry-run] [--force] [--json]
```

- `--scope` 默认 `global`；project 时 `--dir` 缺省当前目录。migrate 的 `--scope` 是
  **目标** scope，源是另一侧；migrate 不接受 `--adapter`，搬的是整份清单。
- 退出码沿用全局契约：`0` 成功、`1` 执行/环境错误、`2` 用法错误。
- `--json` 稳定字段：`adapter` `scope` `sharedRoot` `extraRoots[]` `created[]`
  `updated[]` `skipped[]` `removed[]` `warnings[]`；migrate 另有 `moved[]` `kept[]`
  （源侧绝对路径），`adapter` 为 `all`。
- 清单是所有权记录：项目 `.specrune/.state/skills.json`，全局
  `~/.agents/skills/.specrune-managed.json`。删除/覆盖只认清单内且哈希匹配的文件；
  用户改过的保留并告警，`--force` 才删/覆盖。清单外文件永不碰。
- 额外落点优先目录链接，失败回退真实副本并记录 `mode=symlink|copy`；DSH 路径由
  安装器传入，CLI 不猜。

### `migrate` 的先写后删 {#skills-migrate-contract}

1. 读源 scope 清单；源不存在或不含技能且目标也未受管 → 明确报「没有可迁移的受管技能」，
   不写盘；目标已受管时按成功报告无需迁移（同方向重跑幂等）。
2. 按源清单的 adapter 解析目标落点；任一 adapter 不支持目标 scope（如 DSH → project）
   → 拒绝迁移，避免留下悬空全局链接。
3. 先写目标共享根与额外落点，更新目标清单。
4. 再删源清单内哈希匹配的文件与额外落点；用户改过的文件保留并告警。
5. 更新源清单：已搬条目移除，保留条目留下以便后续 `--force` 收敛。

`--dry-run` 只输出计划。迁移不做自动备份：「先写后删」保证失败时源仍在，重跑收敛。
切换模式不要求删除项目 `.specrune/`。

### 禁用、旧副本与 setup {#skills-disabled-legacy-setup}

- 判据：`not isDir(root/.specrune) or exists(root/.specrune-disabled)`。标记只影响自动
  注入与宿主插件，`task` / `context` / `session` 等显式命令照常可用；`doctor` 报告
  `disabled` 状态与原因。
- 旧版项目在 `.agents/skills` / `.claude/skills` / `.pi/skills` 留下的
  `specrune-spec-bootstrap` 旧副本由 `update` 的 rename-dir 迁移自动清理：源未改动才删，
  目标已存在时只删源、不改目标；用户改过的副本保留并报告（Conflict），直到用户处理。
  `doctor` 对 `.claude/skills` / `.pi/skills` 里的残留副本另行告警。
- `specrune-setup` 是 explicit-only 初始化入口：Claude / Pi / OpenCode 用
  `disable-model-invocation`，Codex 用 `agents/openai.yaml` 的
  `policy.allow_implicit_invocation: false`，DSH 以正文首行规则兜底（已知边界）。

---

## `upgrade` 命令：从 GitHub Release 自更新二进制 {#upgrade-command}

### 背景与裁决 {#upgrade-background-decision}

v0.1.1 曾裁决「不设 upgrade 命令、不联网下载二进制」（req:scope#non-goals、req:cli-contract#cli-self-discovery-contract 原锚点），
依据是「二进制更新以本仓库构建分发为准，不存在需要人工触发升级命令的场景」。该前提
随本仓自 release v0.1.3 起经 GitHub Releases 分发全套平台二进制（3 平台 × amd64/arm64
+ `checksums.txt`）而失效，v0.1.3 推翻该裁决，本节定义 upgrade 行为。命令面新增
`upgrade`，但**不并入** req:scope#what-is-in-scope 生命周期命令的三条纪律：显式调用即确认（防误跑靠
`--check`，非交互确认）；备份形式为改名留 `.old`（非副本）；无 dry-run（查询即
`--check`）。

安全面评估：无常驻进程、无跨进程协议（req:architecture#injection-bridge-percall），升级只替换「正在运行的这个文件」，
不引入新的常驻面或网络服务面；版本错配仍由「宿主 spawn 时拿到 PATH 上的版本」
自然消解，本命令不改变该结论。

### 行为契约 {#upgrade-behavior-contract}

- **安装渠道守卫**：启动器注入 `SPECRUNE_LAUNCHER=npm`（或可执行路径含 `node_modules` 段）时，
  本命令在任何网络请求之前拒绝，退出 1，提示改跑 `npm i -g specrune@latest`；`--check` 同样
  拒绝——npm 用户不该看到「可升级」却装不上（req:backend/npm-distribution#install-awareness）。
- **查询**：`GET https://api.github.com/repos/SpecRune/SpecRune/releases/latest`
  （限速对人工触发频率足够；该端点天然排除 prerelease）。**鉴权**：环境变量
  `GITHUB_TOKEN`（优先）或 `GH_TOKEN` 存在时对所有请求挂 `Authorization: Bearer`，
  覆盖 API 与资产下载；无令牌则匿名。变量名对齐 gh CLI 约定，不新设配置项。
- **版本比较**：本地版本（`main.version`，构建期经 git tag 注入）与 `tag_name` 剥离
  `v` 前缀后按 `.` 分段做数字比较，段数不齐补零。相等 → 「已是最新」退出 0；本地为
  dev 构建（含 `dev` 字样或无法解析为数字段，如 Taskfile 的 `0.0.0-dev` 回退值）→
  一律视为可升级——dev 版本号不可信，不能作为「比远端新」的依据。
- **资产选取**：`specrune_<tag>_<GOOS>_<GOARCH>`，GOOS 为 windows 时追加 `.exe`，
  与 Taskfile `release` 任务的命名严格一致。**下载走 API 资产端点**（`assets[].url`
  + `Accept: application/octet-stream`）：GitHub 收到后 302 到预签名 S3，Go 客户端
  跨域重定向自动剥离 Authorization，无需特殊处理。**不用** `browser_download_url`——
  它只认浏览器会话，Bearer 无效（2026-09-30 私有仓实测 404）。`checksums.txt`
  同为资产，从同一清单按名解析，不自拼 URL。
- **下载与校验**：资产下载到目标二进制**同目录**的临时文件（同文件系统保证 rename
  原子；文件名带 pid 防并发互踩），`checksums.txt` 进内存解析；SHA256 与之比对。
  **失败安全是硬约束**：查询、下载、校验、替换任何一步失败，现有二进制必须
  byte 级不变——删临时文件、非零退出。
- **替换**：rename 链——`当前可执行文件 → 同名+".old"`，`新文件 → 原路径`；第二跳
  失败则把 `.old` 改回原路径尽力还原。选 rename 而非覆盖写，是因为 Windows 禁止
  写/删运行中的 exe 但允许 rename。`.old` 的清理在 Windows 上常因旧进程仍在运行而
  失败，**静默容忍**，留待下次升级覆盖。升级对象取 `os.Executable()`（正在运行的
  那一份），**不做 PATH 搜索**——避免 PATH 上残留旧副本时升级错对象。
- **`--check`**：只查询并报告最新版本与本地版本的比较结果，不下载、不替换。
- **输出**：走 ui 层反馈行语法（req:cli-contract#cli-interaction-style）。升级成功后提示可运行 `specrune update` 同步
  `.specrune/` 模板，但不代劳（模板三向合并属 `update` 的交互职责，req:scope#what-is-in-scope）。

### 已知限制与边界 {#upgrade-known-limits}

- `checksums.txt` 未签名，只防**传输损坏**，不防 release 资产被投毒——防投毒依赖
  GitHub 平台侧完整性，不在本项目威胁模型（自用/小团队，req:scope#confirmed-decisions）内。
- **本仓当前为私有（2026-09-30 实测）**：GitHub 对匿名访问私有仓一律 404（与
  「不存在」不可区分），故私有阶段升级必须配置 `GITHUB_TOKEN` / `GH_TOKEN`，报错
  形态是「HTTP 404」；仓库转公开后无令牌即可匿名工作，命令行为不变。
- 不做：`upgrade` 命令自身仍不做自动/后台检查更新；项目骨架与宿主插件的自动跟随见 req:cli-commands#auto-update-contract。prerelease 与 beta 通道、增量更新、回滚命令（回滚靠
  手工把 `.old` 改回原名）仍不做。
- 实现仅用 stdlib（`net/http` / `crypto/sha256` / `encoding/json`），不引入
  go-selfupdate 类第三方库，与 req:engineering#go-engineering-constraints 依赖最小化取向一致。

---

## 项目安装自动跟随升级 {#auto-update-contract}

> **边界改写（2026-11-12）**：本节只覆盖**项目骨架与宿主插件**的自动跟随；`upgrade`
> 命令本身仍不做自动/后台检查更新，npm 全局包仍由 `npm i -g specrune@latest` 负责
> （req:cli-commands#upgrade-known-limits）。不新增 CLI 命令，不改 `update` / `doctor`
> 主流程。

触发点只有一个：`hook-serve` 处理 `session.context` 前调用 `maybeTriggerAutoUpdate`
（`core/internal/cli/autoupdate.go`）。它只读 `.specrune/.version` 与
`.specrune/.state/plugins/*.json`，比较版本后 detached spawn 现有命令，**不执行升级
逻辑本身**；检测、加锁或 spawn 的任何失败都在内部吞掉，不影响本帧响应与预算。

### 触发判据 {#auto-update-trigger}

- 项目骨架落后：`CompareVersions(当前 CLI, .specrune/.version) > 0`。
- 宿主插件落后：某 `.specrune/.state/plugins/<adapter>.json` 的 `version` 低于当前 CLI。
- 以下一律不触发：开发占位符（`*-dev` / `unknown` / 空版本）、降级（CLI ≤ 项目或插件
  版本）、项目根存在 `.specrune-disabled`、环境变量 `SPECRUNE_AUTO_UPDATE=0`。
- 配置 `auto_update.enabled: false` 时只写 `disabled` 状态、不 spawn；重新打开后同一
  CLI 版本仍可再次触发。

### 动作与幂等 {#auto-update-actions}

- 项目骨架：spawn **当前可执行文件**的 `update --yes`（非交互下冲突跳过、迁移按备份
  执行，保持「安全自动」）。
- 宿主插件：定位 `specrune-<adapter>`（PATH → 当前 exe 同级 → 同级 `bin/`），spawn
  `install --scope project --dir <项目根>`；不加 `--force`，覆盖仍由安装器的状态哈希
  判定。找不到安装器时只写状态与手工命令，不假装成功。
- 每项目每 CLI 版本最多触发一次：`.specrune/.state/auto-update.json` 原子写
  `lastCheckedVersion`；`.specrune/.state/auto-update.lock`（记录 pid/版本/时间）
  防并发，30 分钟过期。失败不重试同一版本。
- 子进程 env 固定 `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发；Windows
  隐藏控制台窗口，`.cmd` 经 `cmd /d /s /c` 拉起。
- 日志追加到 `.specrune/.state/auto-update.log`，含本次命令与跳过原因。

### 可见性与存量 {#auto-update-visibility}

- OpenCode / Pi 插件读取状态文件，在 `session.context` 的**易变段**追加一行：升级已
  启动 / 跳过 / 失败、宿主插件更新后需重启宿主、以及缺失安装器的手工命令。提示不得
  进入 systemPrompt 稳定段（req:injection-chain#injection-pipeline-hard-constraints）。
- 不新增 `doctor` 输出；排障看状态文件与日志。
- 存量 0.9.3 插件写死的二进制路径被 npm 全局升级替换后，下一次 `hook-serve` 即运行
  新触发点；路径指向 npx 缓存或项目本地 `node_modules` 时无法自动，状态与日志明确
  提示手动重装一次。
- 不负责：npm 全局包自升级、降级、prerelease / beta 通道、跨大版本破坏性迁移自动执行。

---

## 废弃资产自愈：`safe-file-delete` 首次投入使用 {#safe-file-delete}

### 背景 {#delete-background}

2026-10-05 的闭环审计（`.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/`）
查出：`specrune-channel` 这个 **v0.1.2 已整体删除的特性**，其 skill 仍留在
`.agents/skills/` 下，且**当前可被模型加载**。

| 检查项 | 结果 |
|---|---|
| `.agents/skills/specrune-channel/` | 6 个文件在位 |
| core 资产 `skills/specrune-channel/` | 不存在（v0.1.2 `f128ae9` 随特性一并删除） |
| `specrune channel --help` | 「未知命令」 |
| 6 个文件内 `specrune channel` 命令引用 | 69 处，全部失效 |
| 模型 `<available_skills>` | 在列 |

危害不在于文件占地方，而在于它的 `description` 精准命中真实高频意图
（「派一个 agent」「跨 agent 评审」「多 agent 协作」），宿主会据此加载一份
**教模型运行不存在命令**的文档，并把会话带进死路。

**成因**：`f128ae9` 删了 core 资产，但没清本仓库自己的安装副本；`.agents/`
直到 8 天后的 `fde9055` 才首次被 git 跟踪，于是把孤儿提交进了仓库。

**它为什么至今没被自愈机制清掉**：机制其实**存在且完整接线**——
`MigrationSafeFileDelete`（枚举与语义见 `core/internal/specrune/manifestprune.go` 的 `PruneOrphanManifestKeys`）、
分类（`core/internal/specrune/updater.go` 的 `fileSafeToReplace`）、展示（`core/internal/cli/lifecycle.go` 的 `App.printSafeFileDeleteSummary`）、
执行（`core/internal/cli/lifecycle.go` 的 `App.cmdUpdate`，连带 `RemoveHash` 摘清单键与 `CleanupEmptyDirs` 清空目录），
外加 `PruneOrphanManifestKeys` 会自动剪掉无人认领的清单键。
缺的只是**一条迁移条目**：`AllMigrations()` 里从未有过 `safe-file-delete`。
一条为废弃文件准备的机制，从未被使用过。

### 裁决记录 {#delete-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 怎么清 | **加 safe-file-delete 迁移条目** | 手删文件 + 手改清单：只修好本仓库，所有存量仓库继续带毒 |
| 2 | 覆盖几个路径根 | **三个**：`.agents/skills/`、`.claude/skills/` 与 `.pi/skills/` | 只做 `.agents/` + `.pi/`：旧版 Claude 安装层真实写过 `.claude/skills/`，该根下未改动的副本会永久残留；`.pi/` 则服务 0.1.1 之前没跑过 rename-dir 迁移的用户 |
| 3 | 要不要提升 `ScaffoldVersion` | **不提升** | 抬高会让新 init 的项目版本高于二进制，触发「安装版本高于工具」的降级闸门。safe-file-delete 的安全性由哈希保证，不属破坏性变更 |
| 4 | 反向验证 | **必须**：改过内容的文件不被删 | 只测「能删」：哈希白名单一旦失效也不报错，留着比没有测试更坏 |

### 契约 {#delete-contract}

**当前共 27 条 `MigrationSafeFileDelete` 条目：channel 18 条 + 退役技能 9 条**

- `specrune-channel`：`.agents/skills/`、`.claude/skills/`、`.pi/skills/` 三个根下各
  6 个文件，共 18 条（同一批 `AllowedHashes`）。
- 退役技能：`specrune-start` 1 个文件 + `specrune-session-insight` 2 个文件，
  三个根下共 9 条；由退役登记簿与当前资产表现算，技能回到资产即自动失效。
- `specrune-channel` 条目 `Version` 记 `0.1.2`（该特性的移除版本），退役技能条目记
  登记簿里的 `0.6.7`。`ClassifySafeFileDeletes` 用的是
  `AllMigrations()` 全量而非按版本过滤——safe-file-delete 是幂等且哈希受控的，
  每次 update 都重新判定一遍才对。
- `AllowedHashes` 取 6 个文件的 `ComputeHash`。该值**必须**由 Go 的 `ComputeHash`
  产出：手工用 PowerShell / sha256sum 复算会因换行与 BOM 处理差异得到不同值，
  而白名单失配的后果是文件**永远不被清理**（静默失效，不报错）。

**删除是哈希受控的，不是路径匹配**

- 内容逐字节命中 `AllowedHashes` 才删（`Action = "delete"`）。
- 用户改动过的文件哈希必然不同 → `skip-modified`，**自动留下**。安全不靠
  「用户记得加开关」，靠内容本身。
- `ProtectedPaths`（`.specrune/{workspace,tasks,spec}` 等）内的路径一律不删。
- 当前模板仍然拥有的路径不删——某个后续版本可能有意恢复这条路径。
- 命中 `update.skip` 的路径不删。

**存量交代补账**

- 文首 v0.1.2 修订记录的「存量交代」只提了旧根的 workflow/agents/，
  **漏了 skills 目录**。就地补上 `.agents/skills/`、`.claude/skills/` 与 `.pi/skills/`
  的说明：跑一次 `specrune update` 即自愈。

### 退役技能自动登记 {#retired-skill-sweep}

判据只有一个：`assets.Skills()` 里没有同名技能即视为退役残留（磁盘内容无法区分
「退役残留」与「用户自装的同名技能」，只有资产表能回答）。

- 登记簿存正文不存哈希：`AllowedHashes` 由 `ComputeHash` 现算，避免手抄错。
- `Version` 必须是人写字面量（不用 `git describe`），只用于诊断。
- 同批退役的技能，其更名条目必须按 `From` 精确匹配剔除，不做前缀匹配。
- 守护测试双向：登记簿有而资产无 → 红；资产消失但登记簿没写 → 红。演练落字节用
  `git cat-file blob`，不要用会加 BOM 的 PowerShell `Set-Content`。

### 已知边界 {#delete-known-limits}

**`.pi/skills/` 那 6 条在多数仓库上会命中 `skip-missing`。** 这是正常且正确的：
文件已被 rename-dir 迁移搬到 `.agents/skills/`，原地没有东西。保留这 6 条是为了
覆盖「从未跑过 rename-dir 迁移」的存量仓库，而不是为了删两次。

**channel 的 `.claude/skills/` 6 条同样经常 `skip-missing`。** 新安装模型把该根作为 Claude
额外落点，链接优先、复制回退：链接或未安装时原地没有真实副本；旧版 Claude 安装层
写过的真实副本若字节匹配则删除，改过的 `skip-modified`。

**本节无法验证「别的仓库」是否真的被覆盖。** 单元测试只能证明分类逻辑对
（哈希命中→delete、改过→skip-modified、缺失→skip-missing）。真实存量仓库的
自愈需要外部样本才能验证，本节不声称已验证。

### 非目标 {#delete-non-goals}

- 不改 `ExecuteSafeFileDeletes` / `ClassifySafeFileDeletes` 的删除逻辑本身
  （机制已完整，本节只是首次投用）。
- 不给 `AnalyzeChanges` 加「清单有、模板集没有」的差集报告——**上一轮的判断有误**：
  `PruneOrphanManifestKeys` 已覆盖该差集并自动剪除。误判源于把「`manifestprune.go`
  里搜不到 `channel`」读成了「没有这个文件」，而它确实存在。
- 不动其它 skill，不做孤儿文件的全仓扫描工具。
- 不为「被用户改过的 channel 文件」提供迁移路径：那是用户数据，保留即可。

### 守护机制 {#delete-guard}

- `internal/specrune/manifestprune_safedelete_test.go`：
  `TestChannelSkillDeleteEntriesAreWellFormed` 断言 channel 18 条（6 文件 × 3 根）且
  三个根齐全、`Version` 为 `0.1.2`；`TestRetiredSkillDeletesKeepPublishedShape` 断言
  退役 9 条及字面量版本；`TestRetiredSkillDeletesCoverClaudeRoot` 钉 `.claude/skills`
  根；`ScaffoldVersion` 未被本节改动。
- **反向断言（最关键）**：把某个 channel 文件改一个字后，
  `ClassifySafeFileDeletes` 必须给出 `skip-modified` 而非 `delete`，
  且 `ExecuteSafeFileDeletes` 执行后该文件仍在。只测「能删」的白名单是废的。
- 缺失路径给 `skip-missing`；受保护路径给 `skip-protected`；
  当前模板重新拥有的路径不产生条目。
- `.specrune/.template-hashes.json` 里不再有 `channel` 键（本仓库实跑 update 后验证）。

---

## 选项登记补全与未文档别名清除 {#option-registration-cleanup}

### 背景 {#option-registration-background}

一批选项已实现（有读点、真生效）但帮助与规格两侧都没登记。帮助不列 = req:cli-contract#cli-self-discovery-contract 自发现
契约的盲区：agent 敲 help 查不到的选项等于不存在，而平台侧提示语还在教用户跑它；
规格不记 = 现状漂移。本节逐条裁决「写进帮助 / 写进规格 / 删除」并落登记。

### 登记一：init 选项写进帮助 {#init-options-documented}

P5 后 init 只建 `.specrune/`；共享技能由 `specrune skills install` 管理，平台旗标与 `--platform` 已删除。

| 选项 | 读点 | 语义 | 裁决 |
|---|---|---|---|
| `init --dir <路径>` | `cmdInit`（`internal/cli/misc.go`） | 目标目录显式覆盖；缺省当前目录，不向上寻找 | **写进帮助** |
| `init --json` | `cmdInit`（`internal/cli/misc.go`） | InitResult 以 JSON 输出；给了它**不弹重初始化菜单**（脚本化重初始化的前提） | **写进帮助** |

`--dir` 的帮助尾注为「目标目录默认当前目录（`--dir` 可显式指定），不向上寻找祖先的
`.specrune/`」。守护：`help_test.go` 的 `TestInitHelpListsImplementedFlags` 断言
initHelp 必须为两项各给出**条目行**，且关键语义落在条目行上（`--dir`↔缺省当前目录、
`--json`↔菜单抑制）。断言按条目行锚定而非全文 Contains，删掉条目行即红。

### 登记二：规格侧原缺登记的已实现选项 {#spec-side-options-registered}

以下选项此前只存在于代码与部分帮助文本里，无任何规格锚点，现收进本节：

| 选项 | 读点 | 语义 |
|---|---|---|
| `init --json` | `cmdInit` / `runInit` | 同「登记一」 |
| `snapshot show --full` | `cmdSnapshot` show 分支（`internal/cli/misc.go`） | 缺省只列元数据与注入条目/被裁清单，**不打印正文**；`--full` 追加打印完整注入块正文（条目上的「已截断」标记反映的是注入时的预算截断，不是显示截断） |
| `inject --quiet` | `cmdInject`（`internal/cli/context.go`） | 非 SpecRune 项目 / workflow 出错时静默返回 nil——全局钩子注册时不污染终端 |
| `mem --include-children` | `cmdMem`（`internal/cli/mem.go`） | search / context：把 OpenCode 子智能体的子会话合并进父会话（消费点在 search 与 context 两个 handler；`list` 不读取） |
| `session record --content-file <路径>` | `cmdSessionRecord`（`internal/cli/session.go`） | 从文件读正文 |
| `session record --stdin` | `cmdSessionRecord`（`internal/cli/session.go`） | 从 stdin 读正文 |
| `session record --idempotency-key <键>` | `cmdSessionRecord`（`internal/cli/session.go`） | 幂等键 |
| `context --mode` 取值清单 | `sessionModes` 表（`internal/cli/context.go`，唯一来源） | 七值：`default / stable / volatile / split / record / packages / phase`；`--step` 仅 phase 用 |

### 裁决：五个未文档别名删除 {#undocumented-aliases-removed}

| 别名 | 正名 | 读点 |
|---|---|---|
| `--dev` / `--assignee` | `--developer` | `cmdInit`（`internal/cli/misc.go`） |
| `--desc` | `--description` | `taskCreate`（`internal/cli/task.go`） |
| `--root` | `--repo` | `repoRoot`（`internal/cli/cli.go`，影响全部命令） |
| `--contextKey` | `--context-key` | `session` / `sessionWithTicket`（`internal/cli/cli.go`）、`cmdSessionRecord`（`internal/cli/session.go`） |

删除理由：别名是隐藏面——用了不报错、帮助规格都不提、读代码要维护两份真相；
登记别名则徒增噪音（每加一个都要过一遍帮助）。删除前全仓核实零使用（`.pi/`、
`.opencode/`、平台资产、docs、parity 测试；检查轮 rg 复证仍零命中，命中仅为
本节的删除记录自身）。
项目早期是删除的最低成本窗口：越晚删，假想的存量脚本越多。每处删除点留一句
代码注释引用本节。

### 边界影响与自我纠错 {#option-registration-boundary}

`parseArgs` 不拒未知 flag（既有契约，见 `.specrune/spec/backend/cli-command-surface.md`
req:scope#v01-feature-scope）：删除后旧别名写法**静默失效**——不会报「未知选项」。自我纠错闭环仍成立
（req:cli-contract#cli-discovery-contract）：误用别名的典型形态会让正名侧的既有报错接住——例：`task create --desc "x"`
因标题为空触发 usagef，报错文本列出正名 `--description`；`init` 缺 `--developer`
时交互询问 / 非交互报错。给 `parseArgs` 加未知 flag 拒绝是独立任务，不在本节范围。

### 登记三：任务拆分的命令面 {#decomposition-command-surface}

req:task-decomposition#task-decomposition-gate 落地的命令形态，规格与帮助两侧都要有：

| 形态 | 读点 | 语义 |
|---|---|---|
| `task next [<父任务>] [--json]` | `taskNext`（`internal/cli/task.go`） | 列可开工子任务；无参数时取活跃任务的父任务（活跃任务本身是父任务则取自己），都推不出就 UsageError（2）。纯读 |
| `task set-decompose <任务> "<理由>"` | `taskSetDecompose` | 写 `decompose_reason`；空理由 = UsageError，且在 `requireRepo` 之前判 |
| `task create --depends-on <T>` | `taskCreate` → `specrune.CreateParams.DependsOn` | 可重复或逗号分隔；只能指向同一 `--parent` 下已存在的兄弟任务，无 `--parent` 时拒绝。解析全部在任何写入之前 |
| `task finish --force` | `taskFinish` | 越过「子任务未全部完成」的父任务闸门；`Bypassed` 在文本与 `--json` 两条路径都输出 |

`task next` 与 `set-decompose` 已登记进 `taskSubcommands` 与两级帮助。**这里不记数**——清单
只有 `taskSubcommands` 一张（纪律见 req:guides/cli-command-inventory#subcommand-dispatch），
文档里的计数只会变成一个被忘记更新的数字。

### 不做 {#option-registration-not-done}

- 不给 `parseArgs` 加未知 flag 拒绝（改动波及全部命令，独立任务）。
- 根帮助不逐条列 init 选项：根帮助是组级汇总，init 细项在 `init help`，
  不重复展开。
- 不动 `--package`、`--type` 等已登记选项。
