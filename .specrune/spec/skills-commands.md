# 技能安装模式与 `skills` 子命令

> 从 [cli-commands.md](./cli-commands.md) 拆出的**纯搬运**（该文件触达注入预算上限），
> 判据与语义一字未改；`workflow` 子命令、safe-file-delete 与选项登记仍在该文件。

## 技能安装模式与 `skills` 子命令 {#skills-install-modes}

验证：go test ./internal/cli ./internal/install（`skills` 安装模式与落点断言）。

### 两种模式 {#skills-two-modes}

`specrune init` 只建 `.specrune/`，不安装技能。共享技能由 CLI 统一分发，宿主安装器调用
`specrune skills`，技能与宿主遵循相同的 `--scope`。首次无参数安装时
Codex 默认 global，OpenCode / Pi 默认 project，DSH 支持 global / project（插件自动安装用 global）。
项目安装缺 `.specrune/workflow.md` 时会先自动调用
`specrune init --dir <项目根> [--developer <名字>]`；`-g` 等价 `--scope global`
且与 `--scope` 互斥。`specrune skills` 子命令的 `--scope` 默认值仍是 global，
project 仍要求目标目录已初始化。

| 模式 | 技能落点 | 项目内资产 |
|---|---|---|
| `global`（默认） | 宿主原生用户目录：codex `~/.agents/skills/`；pi `~/.pi/agent/skills/`；opencode `~/.config/opencode/skills/`；dsh `$DSH_HOME/skills/`（默认 `~/.dsh/skills/`，`--skills-dir` 可覆盖） | 只有 `.specrune/` |
| `project` | `<项目>/.agents/skills/` | `.specrune/`、`.agents/skills/`、宿主目录 |

- `--adapter` 取 `opencode` / `pi` / `codex` / `dsh`，是**宿主适配器标识**，
  不是 OS / 机器名。四个适配器都支持 global / project。
  独立的 `specrune-codex plugin` 命令只管理 Hooks（req:codex-host#codex-native-plugin）。
- project scope 要求目标目录已有 `.specrune/`；缺失时 fail-closed 并提示
  `specrune init`，不落任何技能文件。
- 同一宿主在同一项目 global / project 互斥：project 安装检测到该宿主 global 清单非空时
  默认拒绝并提示先 remove/migrate；`skills migrate` 内部允许先写目标后删源。
  `init` / `update` 检测到两处都有受管技能时只提示迁移，不自动搬。
- global 安装不再跨宿主共享：DSH/Pi/OpenCode 只写自己的原生用户目录；Codex 的
  `~/.agents/skills` 用于用户级共享技能。project 仍统一 `.agents/skills`。
  Codex 专用技能由宿主安装器管理（req:codex-host#codex-scope-assets）。
  OpenCode 安装器在选定的配置根下单独管理 `skills/specrune-goal/SKILL.md`，
  即使与共享技能同目录也只把该文件列入插件清单。另一范围的 `skill/` 和 `skills/` 下，
  顶层 `specrune-goal.md` 与可发现的 `specrune-goal/SKILL.md` 都算冲突，探测不取得文件所有权。
  自动初始化项目前和写入宿主文件前分别检查目标路径。安装和卸载不得沿技能路径上的链接写入或删除。
  OpenCode 原生目标由用户控制。新目标草稿保留首次核实的任务路径和完整 `instance_id`（键缺失时写 `absent`）。
  续轮须复核原任务身份、项目验收与授权，实例变化或无法确认时停写。

验证：go test ./internal/cli（两种模式落点与 project 前置断言）和
node --test plugins/opencode/test/*.test.mjs（专用技能与安装边界）。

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
  文件绝对路径，没有时省略（req:skills-commands#skills-copy-refresh）。**其余数组字段即使为空
  也必须是 `[]`、不能是 `null`**：消费方按「键恒在、可能空」写代码，`null` 会把它们逼进
  双重判空；实现靠构造时初始化成空切片保证，不靠序列化层后处理。
- 清单是所有权记录：项目 `.specrune/.state/skills.json`，全局在各宿主原生目录下的
  `.specrune-managed.json`。删除/覆盖只认清单内且哈希匹配的文件；
  用户改过的保留并告警，`--force` 才删/覆盖。清单外文件永不碰。
- 清单里登记但当前嵌入资产不再分发的受管文件（如技能更名或退役后的旧名）在
  `skills install` 时清理：默认只删哈希仍等于基线的普通文件，用户改过的保留并告警，
  `--force` 才删除；`--dry-run` 只报告不落盘。只清理因此变空的技能目录，清单外文件不碰。
- 旧清单里的额外落点仍按链接/副本规则清理；新安装不再产生额外落点。旧全局
  `~/.agents/skills` 中的 pi/opencode/dsh 安装会在 install 时按 adapter 迁移：先写原生目录，
  再摘除旧清单中的该 adapter；只有最后一个 adapter 离开且哈希匹配时才删除旧文件。
- DSH 标准组合包激活时自动用随包 CLI 执行
  `specrune skills install --adapter dsh --scope global --skills-dir <DSH_HOME>/skills`
  （插件配置 `autoInstallSkills: false` 可关闭）；CLI 由组合包的精确版本
  `dependencies.specrune` 安装进 profile。失败只告警，不阻断插件启动。

验证：go test ./internal/cli（`skills` 命令四子命令、退出码与 JSON 稳定字段断言）；
node --test plugins/dsh/test/auto-install-skills.test.mjs（自动安装参数、失败降级与关闭开关）。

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

验证：go test ./internal/cli ./internal/install（副本逐文件刷新与基线证据断言）。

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

验证：go test ./internal/cli（migrate 先写后删、dry-run 与 --force 断言）。

### 禁用、旧副本与 setup {#skills-disabled-legacy-setup}

- 判据：`not isDir(root/.specrune) or exists(root/.specrune-disabled)`。标记只影响自动
  注入与宿主插件，`task` / `context` / `session` 等显式命令照常可用；`doctor` 报告
  `disabled` 状态与原因。
- 旧版项目在 `.agents/skills` / `.pi/skills` 留下的
  `specrune-spec-bootstrap` 旧副本由 `update` 的 rename-dir 迁移自动清理：源未改动才删，
  目标已存在时只删源、不改目标；用户改过的副本保留并报告（Conflict），直到用户处理。
  `doctor` 对 `.pi/skills` 里的残留副本另行告警。
- `specrune-setup` 是 explicit-only 初始化入口：Pi / OpenCode 用
  `disable-model-invocation`，Codex 用 `agents/openai.yaml` 的
  `policy.allow_implicit_invocation: false`，DSH 以正文首行规则兜底（已知边界）。
- `specrune-setup` 初始化与刷新时以对话补全缺失事实（开发者身份、未铺设规范时的类型与
  monorepo 包声明、任务追踪归属）：先读盘推导，只问缺失或需确认的项，一次一问并给出
  建议值；答案立即经 `specrune init` / `specrune task tracker init` 落盘。重跑只补缺，
  不重问已存值、不覆盖已有配置与规范，中断后可从缺失项续跑；无人可问时不猜平台、
  缺开发者身份则停下报告。另询问是否设定可选的 Jev（`decisions.enabled`）：是则按
  reference 引导写用户级配置（不写项目配置、不把 `api_key` 落进仓库或对话），已启用则
  只复述并跳过。

验证：go test ./internal/cli ./internal/install ./internal/doctor（禁用标记、旧副本清理、setup explicit-only 与交互/幂等断言）。
