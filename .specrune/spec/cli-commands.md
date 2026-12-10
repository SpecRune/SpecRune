# CLI 命令面与运维

### 已退役：控制台与 repo prune（v0.4.0） {#console-detail-view} {#console-full-clickable-truncation} {#console-visual-system} {#stale-repo-prune} {#repo-prune-contract-retired}

`internal/console`、`web/` 与用户级仓库登记已整体删除，本仓库回归零网络服务面。
现行 CLI 面见 req:upgrade-contract#upgrade-behavior-contract；磁盘格式以 req:core/disk-format 为锚点。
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
  `updated[]` `skipped[]` `removed[]` `refreshed[]` `warnings[]`；migrate 另有 `moved[]`
  `kept[]`（源侧绝对路径），`adapter` 为 `all`。`refreshed[]` 是被刷新或补进的副本
  文件绝对路径，没有时省略（req:cli-commands#skills-copy-refresh）。
- 清单是所有权记录：项目 `.specrune/.state/skills.json`，全局
  `~/.agents/skills/.specrune-managed.json`。删除/覆盖只认清单内且哈希匹配的文件；
  用户改过的保留并告警，`--force` 才删/覆盖。清单外文件永不碰。
- 额外落点优先目录链接，失败回退真实副本并记录 `mode=symlink|copy`；DSH 路径由
  安装器传入，CLI 不猜。复制回退的副本不随共享根走，刷新规则见下。

#### 复制形态副本的逐文件刷新 {#skills-copy-refresh}

形态看磁盘不看清单 `mode`（它只是上次的汇总）：`mixed` 落点里的副本同样刷新。落点级
判定先于逐文件判定；没带 `--force`：

| 落点状态 | 处置 |
|---|---|
| 落点根目录已不存在 | `update` 不重建（多半是有意卸载），告警并提示 `specrune skills install`；`skills install` 照常新建，其下技能都算新增 |
| 落点在，技能目录不存在，且是本次新增的技能（共享根里它的 `SKILL.md` 是本次新建） | 新建 |
| 落点在，技能目录不存在，不是本次新增 | 按用户删除：不补回，告警；`skills install --force` 才重建 |

链接形态不记逐文件基线，只凭记录分不出「被删」与「新技能」，所以新增与否看共享根。

技能目录在（复制形态）时，对共享根和基线里的每个文件按下表判定，逐文件
`WriteFileAtomic`，不整目录重建。

| 副本文件 | 判定 | 动作 |
|---|---|---|
| 等于共享根当前内容 | 已对齐 | 只补基线 |
| 等于基线；没有基线时等于覆盖前的共享根内容 | 没改过，只是落后 | 刷新为共享根当前内容，更新基线 |
| 不存在，共享根有、基线里没有 | 本次新增 | 补进，记入基线 |
| 不存在，基线里有 | 用户删的 | 不补回；告警 |
| 有，共享根与基线都没有 | 用户新增 | 不动 |
| 有，基线里有，共享根已不含 | 上游停分发 | 不删；保留并告警 |
| 其它 | 用户改动、非普通文件，或拿不到证据 | 保留；告警点名该文件，`skills install --force` 才重建 |

- **证据来源**：基线（清单 `extras[].files[]`，路径相对技能目录；可选字段，不升清单
  版本）优先。无基线的旧清单只认「覆盖共享根之前读到的共享根内容」作一次性证据：
  两个触发点在覆盖之前把「副本等于它」的文件固化进清单并保存，刷新中断后重跑才拿
  得到证据；固化或读取失败只告警，拿不到证据的文件保留并提示 `skills install --force`。
- **触发点**：`skills install`（project 与 global 两个 scope，覆盖共享根之前取快照）；
  `update`（仅项目技能清单存在且 `scope=project`，全局落点不归它管；「已经是最新的」
  出口同样执行，用来续跑；快照在写共享根之前取，取不到只告警、不阻断 update）。
- **非交互路径**：`--dry-run` 只把计划列入输出，副本、共享根、清单都不写；计划按
  本次将写出的共享根内容判定。`update --yes` 与自动升级
  （req:upgrade-contract#auto-update-contract）照常执行刷新。
- **中断续跑收敛**：已刷新的文件重跑时落在「已对齐」，没刷新的仍在「只是落后」，
  重跑即补齐。
- **输出**：逐文件说明走 `warnings[]`，点名「落点/技能/文件」。`doctor` 只是把落后
  的副本报成「落后」并给刷新出路（不叫不可用、不报漂移）；与漂移并存时分开点名。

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

## 废弃资产自愈：`safe-file-delete` 首次投入使用 {#safe-file-delete}

机制（`MigrationSafeFileDelete`、分类、展示、执行）早已完整接线，缺的只是**一条迁移条目**——
一条为废弃文件准备的机制，2026-10 之前从未被使用过。当初的审计发现、四个决策点的否决项
与代价、以及「上一轮把差集误判成缺陷」的记录，全部在 req:cli-commands#delete-background 与
req:cli-commands#delete-decision-record。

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

一批选项已实现、有读点、真生效，但帮助与规格两侧都没登记。判据只有一条：
**帮助查不到的选项等于不存在**（req:cli-contract#cli-self-discovery-contract），
而读点让它真生效——两侧不一致就是盲区。下面逐条裁决「写进帮助 / 写进规格 / 删除」。

### 登记一：init 选项写进帮助 {#init-options-documented}

P5 后 init 只建 `.specrune/`；共享技能由 `specrune skills install` 管理，平台旗标与 `--platform` 已删除。

| 选项 | 读点 | 语义 | 裁决 |
|---|---|---|---|
| `init --dir <路径>` | `cmdInit`（`internal/cli/misc.go`） | 目标目录显式覆盖；缺省当前目录，不向上寻找 | **写进帮助** |
| `init --json` | `cmdInit`（`internal/cli/misc.go`） | InitResult 以 JSON 输出；给了它**不进一屏预览**（脚本化重初始化的前提） | **写进帮助** |
| `init --verbose` | `cmdInit`（`internal/cli/misc.go`） | 打印全部写入清单与四条下一步；缺省只给一行结果加一条下一步 | **写进帮助** |

一屏预览（req:scope#cli-init-interaction）只在「交互终端 + 无 `--json` / `--force` / 任意显式旗标
（`--developer` / `--type` / `--package` / `--tracker*`）」时出现；命中任一条件即跳过此屏——**是否进屏**
与 v0.12.1 一致，但默认输出形状统一按需求 12 收成一行（逐项清单只在 `--verbose` 下出现），
`--json` 的键与顺序不变。守护：`json_style_test.go` 的检查点表登记了 `misc.go:cmdInit#1` 这处
`boolFlag("json")` 读法（取反守卫，同一个值再传给 `runInit`）；`help_test.go` 的
`TestInitHelpListsImplementedFlags` 锁住 `--verbose` 的条目行。

`--dir` 的帮助尾注为「目标目录默认当前目录（`--dir` 可显式指定），不向上寻找祖先的
`.specrune/`」。守护：`help_test.go` 的 `TestInitHelpListsImplementedFlags` 断言
initHelp 必须为三项各给出**条目行**，且关键语义落在条目行上（`--dir`↔缺省当前目录、
`--json`↔不进预览屏、`--verbose`↔全部写入清单）。断言按条目行锚定而非全文 Contains，删掉条目行即红。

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

`parseArgs` 不拒未知 flag（既有契约，见 `.specrune/spec/core/cli-command-surface.md`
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

### 登记四：外部任务追踪命令面

已拆到 req:external-tracker#tracker-command-surface：模式选择（本地 / 在线）、`task tracker` 五个子命令与 `task doc` 的契约都在那里，本文件不再重复。

### 不做 {#option-registration-not-done}

- 不给 `parseArgs` 加未知 flag 拒绝（改动波及全部命令，独立任务）。
- 根帮助不逐条列 init 选项：根帮助是组级汇总，init 细项在 `init help`，
  不重复展开。
- 不动 `--package`、`--type` 等已登记选项。

## 附录

> 本节是来历、取舍与实测记录；判据与契约在正文，锚点位置未变。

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
