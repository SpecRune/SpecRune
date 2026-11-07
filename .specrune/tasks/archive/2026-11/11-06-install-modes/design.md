# 设计：安装模式 global / project 双轨

## 架构与边界

职责分为三层，保持 P5 之后的「插件安装层在 `plugins/`」边界：

| 层 | 负责 | 不负责 |
|---|---|---|
| **CLI（`core/`）** | 技能资产唯一来源；`skills` 子命令；共享目录、链接/副本、受管清单；`doctor` / `update` / `uninstall` 的 scope 感知 | 宿主插件模板、hooks、agents、commands |
| **宿主适配器安装器（`plugins/<adapter>/`）** | 安装/卸载/状态编排；scope 纠正；调用自带 CLI 的 `skills` 子命令 | 技能正文、技能落点细节 |
| **`.specrune/`** | 项目数据（任务、规范、会话、状态） | 永远不因 global 模式移出项目 |

`specrune init` 只建 `.specrune/`。技能安装从 init 中移除，改由宿主安装器触发；这样「安装模式」只有一个决策点（`--scope`），不会出现插件与技能各自为政的混合态。

## CLI `skills` 子命令契约

```text
specrune skills install --adapter <adapter> [--scope global|project] [--dir <path>] [--dry-run] [--force] [--json]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <path>] [--dry-run] [--force] [--json]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <path>] [--json]
specrune skills migrate --scope <global|project>   [--dir <path>] [--dry-run] [--force] [--json]
```

- `--adapter`：`opencode` / `pi` / `claude` / `codex` / `dsh`（宿主适配器标识，不是机器名或 OS）。
- `--scope` 默认 `global`，与插件安装器默认一致；`project` 时 `--dir` 缺省当前目录。
- `--dry-run` 只输出计划；`--force` 覆盖/删除用户改过的受管文件。
- 退出码沿用全局契约：`0` 成功、`1` 执行/环境错误、`2` 用法错误。
- `--json` 稳定字段：`adapter` `scope` `sharedRoot` `extraRoots[]` `created[]` `updated[]` `skipped[]` `removed[]` `warnings[]`。

### 落点矩阵

`sharedRoot` 是技能真实文件所在；`extraRoots` 是宿主额外发现路径，用链接优先、复制回退。

| adapter | global sharedRoot | project sharedRoot | extraRoots |
|---|---|---|---|
| opencode | `~/.agents/skills/` | `<project>/.agents/skills/` | 无 |
| pi | `~/.agents/skills/` | `<project>/.agents/skills/` | 无 |
| codex | `~/.agents/skills/` | `<project>/.agents/skills/` | 无 |
| claude | `~/.agents/skills/` | `<project>/.agents/skills/` | `~/.claude/skills/` / `<project>/.claude/skills/` |
| dsh | `~/.agents/skills/` | 不支持（纠正为 global） | `<DSH_HOME>/skills/` |

- OpenCode / Codex / Pi 原生读 `~/.agents/skills`（项目读 `.agents/skills`），所以只写共享根。
- Claude Code 只读 `.claude/skills`：为每个 `specrune-*` 技能建目录链接；Windows 无权限时回退真实副本。
- DSH 的全局技能路径由安装器传入（`DSH_HOME` / `--skills-dir`），CLI 不猜；默认 `<DSH_HOME>/skills`。
- Codex 的 **skills** 两种 scope 都支持；只有它的 **hooks/agents** 只能项目级。scope 纠正发生在插件安装器层，不在 `skills` 子命令层。

## 受管清单与所有权

两份清单，结构一致：

```json
{
  "version": 1,
  "scope": "global",
  "adapters": ["opencode", "claude"],
  "files": [
    {"path": "specrune-next/SKILL.md", "sha256": "..."}
  ],
  "extras": [
    {"adapter": "claude", "root": "/home/u/.claude/skills", "mode": "symlink"}
  ]
}
```

- 项目清单：`.specrune/.state/skills.json`，`path` 相对项目根。
- 全局清单：`~/.agents/skills/.specrune-managed.json`，`path` 相对 `~/.agents/skills`。
- 只删除清单内且哈希匹配的文件；用户改过的文件默认保留并告警，`--force` 才删。
- 清单外文件永不碰——用户自己的技能与另一个 scope 的安装都不会被误删。
- 多宿主共用一份共享清单：`remove --adapter` 只摘该 adapter 的 `adapters` 记录与额外落点；`adapters` 为空时才删共享文件。

## 生命周期

- **init**：不再调用 `InstallSharedSkills`。检测到项目 `.agents/skills` 里有受管技能时提示：项目级安装仍有效；要切全局运行 `specrune skills migrate --scope global`。
- **update**：读项目清单；`scope=project` 时把技能纳入模板更新；清单不存在则跳过技能，不凭空创建。全局清单由 `skills install` 或插件升级时更新，`update` 不动全局。
- **doctor**：项目清单存在时检查项目技能；全局清单存在时检查全局技能；报告 scope、文件数、缺失、链接目标是否失效、副本哈希是否漂移。没有清单时静默跳过，不制造噪音。
- **uninstall**：只删项目 `.specrune/` 与项目受管技能；**不碰全局技能**（共享资产，可能被其他项目使用）。
- **ablate / restore**：只处理项目受管路径，全局不参与。

## 按项目禁用

判据统一为：

```text
disabled(root) := not isDir(root/.specrune) or exists(root/.specrune-disabled)
```

- 没有 `.specrune/`：自动禁用，覆盖「这个项目不用 SpecRune」的默认场景。
- 有 `.specrune/` 且根目录存在 `.specrune-disabled`：显式禁用。空文件即可，删除即恢复。
- 标记只影响自动注入与宿主插件；`specrune task` / `context` / `session` 等显式命令照常可用（用户主动调用不是「自动打扰」）。
- `doctor` 报告 `disabled` 状态与原因（缺 `.specrune/` / 标记文件）。
- `init` 检测到 `.specrune-disabled` 时提示「初始化完成但仍处于禁用状态，删除该文件后宿主才会激活」。

各宿主实现点：

| 宿主 | 位置 | 行为 |
|---|---|---|
| OpenCode | `plugin.ts` 的 `setup` | 解析 repoRoot 后判断；禁用时直接 return，不注册任何 hook |
| Pi | `extension.ts` 的扩展入口 | 同上，返回空扩展/不注册 hooks |
| Claude | `hookclaude.go` | 找不到 `.specrune/` 或标记存在 → 静默 `return nil`，不再写 stderr |
| Codex | `codex_hook.go` | 同上 |
| DSH | `plugin.js` 的 `repoRootFor` | 返回 undefined，已有调用点自然跳过 |

为什么不用 `config.yaml`：`config.yaml` 是项目配置（通常提交、由 `update` 合并），而禁用是本地布尔开关；五个宿主跨 Go/TS/JS，标记文件只需 `stat`，`config.yaml` 需要每轮解析 YAML 或额外 spawn CLI。`prompt_injection.skip_keyword` 是单轮跳过，不是项目级禁用，二者不合并。

### 技能侧停止规则

宿主无法按项目隐藏全局技能目录，所以技能本体承担软禁用：

- 除 `specrune-setup` 外的 9 个执行型技能正文开头统一加：
  > 开始前确认当前仓库根存在 `.specrune/`，且不存在 `.specrune-disabled`；任一不满足时停止，不执行本技能的任何步骤。
- `specrune-next` 只加一行指路：`.specrune/` 缺失时使用 `specrune-setup`，不复制完整流程。
- `specrune-setup` 是初始化入口，不受停止规则限制；遇到 `.specrune-disabled` 只提示，不擅自删除。
- 三处副本必须逐字节一致：`core/internal/specrune/assets/skills/`（嵌入源）、仓库根 `.agents/skills/`（安装副本）、`plugins/claude/skills/`（Claude 包内副本）。
- 宿主仍会把技能列在 `/skills` 或工具描述里；这是已知边界，不做宿主级隐藏。
- 验证：`TestSkillDocsGate` 与 `write-time-conflict` 的副本一致性测试；新增断言覆盖 9 个停止规则、next 指路、setup 例外。

## specrune-setup 技能

`specrune-spec-bootstrap` 重命名为 `specrune-setup`，成为低频、显式的「从零到规范」入口。它不再假设 `.specrune/` 已存在。

description 覆盖两个触发面：新项目初始化、规范 bootstrap/refresh；明确 safe to re-run。

状态机：

| 当前状态 | 行为 |
|---|---|
| 无 `.specrune/` | 询问用户确认；收集 developer 名字（默认 `git config user.name`）；执行 `specrune init --developer <name>`；继续规范 bootstrap |
| 有 `.specrune-disabled` | 提示项目已禁用；不删除标记；用户明确要求启用时才删除并继续 |
| 有 `.specrune/` | 跳过 init，直接规范 bootstrap/refresh |

触发策略（explicit-only）：

| 宿主 | 机制 |
|---|---|
| Claude Code | frontmatter `disable-model-invocation: true` |
| Pi | 同 frontmatter |
| OpenCode | 同 frontmatter（等价 `metadata.opencode/autoinvoke: false`） |
| Codex | `agents/openai.yaml` 的 `policy.allow_implicit_invocation: false` |
| DSH | 无等价机制；正文首行 explicit-only 规则，技能仍可能出现在列表（已知边界） |

- description 只写用途，不写「Use when / 当用户…时」这类自动触发词。
- `specrune-next` 检测到未初始化时只提示用户显式运行 `specrune-setup`，不通过 Skill 工具自动调用（explicit-only 技能在 Claude/Codex 上会拒绝自动调用）。
- 显式入口：Claude `/specrune-setup`；Pi `/skill:specrune-setup`；OpenCode skill ID `specrune-setup`；Codex `$specrune-setup`；DSH 面板/命令。

幂等规则：

- 不重复创建 init 的引导任务（`00-bootstrap-guidelines` 只在首次 init 生成）。
- 已有规范文件先读后改，只补缺失/过时内容，不整份覆盖用户已写的规范。
- 不覆盖 `.specrune/config.yaml` 的用户段落。
- 第二次调用等价于 refresh，输出与第一次一致的可预期结果。

改名迁移：

- 三处副本同步改名：`core/internal/specrune/assets/skills/specrune-setup/`、仓库根 `.agents/skills/specrune-setup/`、`plugins/claude/skills/specrune-setup/`。
- `manifestprune.go` 增加 rename 迁移：`.agents/skills/specrune-spec-bootstrap` → `.agents/skills/specrune-setup`；旧目录内容不残留。
- 引用同步：`initbootstrap_prd.go`（init 生成的 PRD 点名）、`initbootstrap_test.go`、README、`.specrune/spec/`、技能哈希清单。
- `specrune-next` 只加一行指路：`.specrune/` 缺失时使用 `specrune-setup`；不复制完整流程，控制高频入口的 token。
- Claude 安装器升级时清理旧目录，或在 README 给出手工删除指引；不改旧版安装器。

为什么不是扩展 next：next 是高频入口，完整初始化流程每次会话都会加载；setup 是低频入口，把流程放在这里不占高频路径的 token。为什么不是新增独立 init 技能：多一个入口，用户要先知道该调哪个；setup 已经承担规范 bootstrap，合并成一个「从零到规范」的动作更自然。

## 插件安装器接线

每个安装器的 `install` / `uninstall` / `status` 增加一段：

0. **project scope 前置检查**：目标目录必须已有 `.specrune/`；不存在时直接失败并提示 `specrune init`，不落任何文件（避免「插件装好了、技能没装」的半装态）。global scope 不要求 `.specrune/`。
1. 解析实际 scope：`requested` + 宿主能力 → `actual`（Codex project、DSH global），输出 `! 已按 <actual> 安装`。
2. 落插件文件（现有逻辑不变）。
3. 查找 CLI：`locateBundledBinary()` → PATH 的 `specrune`。执行
   `specrune skills install --adapter <adapter> --scope <actual> --dir <projectRoot> --json`。
4. 状态文件增加 `skills: {scope, sharedRoot, extraRoots, version}`。
5. skills 安装失败：插件安装仍成功，stderr 告警并给出重跑命令（`specrune skills install ...`）。不把插件安装回滚成失败。
6. `uninstall`：先调 `skills remove`，再摘插件文件；共享技能只在该 adapter 是最后一个使用者时删除。
7. `status`：同时显示插件文件与 skills 落点。

## 资产冲突矩阵

| 资产 | global 落点 | project 落点 | 冲突 | 处置 |
|---|---|---|---|---|
| CLI 二进制 | npm 全局包 / 独立二进制 / 全局宿主目录副本 | 不复制 | 版本漂移 | CLI 全局唯一；`doctor` 报告全局 CLI、插件二进制与 `.specrune/.version` 的版本差 |
| 插件入口 | 宿主全局 `plugins/` | 项目 `.opencode/plugins/` 等 | 重复加载 hook | 互斥检测默认拒绝 |
| settings/hooks | 全局 `settings.json` / `hooks.json` | 项目同名配置 | 双 hook 注册 | 互斥检测默认拒绝 |
| agents/commands | 宿主全局 agents/commands | 项目 agents/commands | 同名重复/覆盖 | 互斥检测默认拒绝 |
| skills | `~/.agents/skills` + Claude/DSH 额外落点 | 项目 `.agents/skills` + `.claude/skills` | 同名两处 | 停止规则 + `doctor` + migrate |
| 宿主私有技能目录 | `~/.codex/skills` / `~/.pi/agent/skills` / `~/.config/opencode/skills` / `~/.dsh/skills` | 不写 | 旧副本同名 | `doctor` 告警，不自动删 |
| 状态文件 | 宿主根 `specrune-install.json` | `.specrune/.state/plugins/*.json` | 两处并存 | `status` 报告两处 |
| 版本戳 | 无 | `.specrune/.version` | 与全局 CLI 版本差 | `doctor` 报告 |
| 多项目 | 全局一份影响所有项目 | 每项目一份 | 全局卸载影响其他项目 | 文档/警告，不建全局注册表 |
| worktree / monorepo | 全局插件从 cwd 向上找 `.specrune` | worktree 内 `.specrune` | 注入到错误仓库 | 测试 `FindRepoRoot` 与 worktree 解析 |
| 环境变量 | `SPECRUNE_REPO` / `SPECRUNE_BIN` 全局设置 | 项目覆盖 | 全局设置劫持所有项目 | 文档提醒；不新增机制 |

- 互斥检测不能只查插件入口文件：Claude/Pi/OpenCode 的 settings/hooks、agents、commands 都要纳入；否则「插件文件没装、hook 还在」会漏检。
- `doctor` 只报告，不自动删除用户可能保留的旧副本；`uninstall` 只删清单内文件。
- `specrune update` 只更新项目 scope；全局 scope 由插件安装器 / `skills install` 更新。

## 模式互斥与切换

同一宿主在同一台机器上，global 与 project 不能同时启用：OpenCode / Pi / Claude / Codex 都会同时加载全局与项目级插件/hook，结果是每轮注入两次；skills 也会在两处同名出现。

- `install --scope project` 检测到该宿主全局安装存在 → 默认拒绝，提示先 `specrune-<adapter> uninstall --scope global`；`--force` 才允许覆盖，并打印重复加载警告。
- `install`（global）检测到当前项目已有该宿主的项目级安装 → 同样拒绝或强警告。
- 全局 skills 与项目 skills 同时存在时，`skills install --scope project` 检测全局受管技能并提示：project 模式应先把全局技能移除；`skills migrate` 是**整机切换**，会删除全局共享技能，其他项目也会失去它们。
- 切换流程（以 OpenCode 为例）：
  1. `specrune-opencode uninstall --scope global`
  2. `specrune skills remove --adapter <adapter> --scope global`
  3. `cd <项目> && specrune init --developer <name>`
  4. `specrune-opencode install --scope project`
- 只在新项目里开始用 global 模式：`cd <项目> && specrune init` 即可，不需要再装插件。
- 互斥检测覆盖插件入口、settings/hooks、agents、commands（见「资产冲突矩阵」），不只插件文件。
- CLI 全局唯一：project 模式不复制 CLI 二进制；全局安装可把二进制复制到全局宿主目录。`doctor` 报告全局 CLI、插件二进制与 `.specrune/.version` 的版本差。
- 多项目：项目级安装没有全局注册表；切到 global 前需确认其他项目也切换/卸载。全局卸载会影响仍依赖 global 的其他项目。
- `specrune update` 只更新项目 scope；全局 scope 由插件安装器 / `skills install` 更新。

## 兼容与迁移

- 旧版项目 `.agents/skills` 继续可用；新版本不自动删除。
- 旧状态文件没有 `skills` 字段 → 视为「skills 未由安装器管理」，`status` 显示 unknown，不报错。
- `specrune skills migrate --scope global|project`：
  1. 读源 scope 的清单；无清单则报「没有可迁移的受管技能」。
  2. 先写目标 scope 的共享根与额外落点，更新目标清单。
  3. 再删源清单内哈希匹配的文件；用户改过的保留并警告。
  4. 更新源清单，输出 `moved` / `kept` / `warnings`。
- `--dry-run` 只打印计划；迁移不做自动备份，因为「先写后删」保证失败时源仍在。
- 切换模式不要求删项目 `.specrune/`。

## 回滚

- 代码回滚：旧 CLI 不认识全局清单与 `skills` 子命令，但项目 `.agents/skills` 仍在时行为不变；全局 `~/.agents/skills` 可手工删除，不影响项目。
- 迁移回滚：`skills migrate` 反向执行即可；失败时源未删，重跑收敛。
- 插件回滚：安装器状态里记录了 skills 落点；旧版安装器忽略该字段。

## 风险与边界

| 风险 | 处置 |
|---|---|
| Windows 创建符号链接/ junction 需要权限 | 失败回退真实副本；`doctor` 报告 `mode=copy` |
| OpenCode 同时读 `~/.agents/skills` 与 `~/.claude/skills`，可能看到两份同名技能 | 真实文件只有一份；Claude 额外落点优先链接。`doctor` 在检测到两处同内容副本时提示，不自动删 |
| DSH 全局技能路径不确定 | 由 DSH 安装器传入 `--skills-dir`（默认 `<DSH_HOME>/skills`），CLI 不硬编码 |
| 多进程同时写全局清单 | 原子写 + 读-改-写；冲突时以磁盘最新为准，重复执行幂等 |
| 用户在共享目录里放自己的技能 | 清单外文件永不删；`install` 不覆盖已存在且内容不同的文件，除非 `--force` |
| `.specrune-disabled` 被误提交 | 默认不写入 `.gitignore`；文档说明可提交为团队统一禁用，个人临时禁用放 `.git/info/exclude` |

## 备选方案

1. **CLI 统一入口（`specrune init --scope global|project`）**：改动集中在 CLI，但要求用户跑两条命令并手动保持一致；且 init 不装插件，无法真正做到「安装模式」一致。用户已否决，选宿主安装器统一入口。
2. **每宿主一份真实副本**：实现简单，但五份副本、升级重复写、版本漂移；用户已否决，选共享一份 + 特例链接。
3. **能力不足时硬报错**：语义最干净，但用户选了自动纠正 scope；实现必须显式输出实际 scope，避免静默改变用户意图。
4. **项目 uninstall 顺带删全局技能**：会在其他项目仍在使用时删掉共享资产，明确否决。
5. **把 skills 复制进每个插件包**：能避免 CLI 依赖，但与「CLI 是技能唯一来源」冲突，且五包重复；否决。
6. **复用 `.specrune/config.yaml` 的 `enabled: false`**：配置集中，但每轮要解析 YAML、五个插件跨 Go/TS/JS 重复实现，且 `config.yaml` 通常提交、会被 `update` 合并；否决，选独立标记文件。

## 验证策略

- Go 单测：scope 解析、清单读写、链接/副本回退、`doctor` 两 scope、`update` 跳过/更新、`uninstall` 不碰全局。
- 插件 `node --test`：scope 纠正、调用 skills 的参数、状态文件合并、卸载不误删。
- 端到端：临时目录 + 隔离 HOME/`DSH_HOME`，跑 `specrune init` → `specrune-<adapter> install` → 检查两 scope 布局 → uninstall。
- 禁用：无 `.specrune/` 与 `.specrune-disabled` 两种场景下，五宿主都不注册 hook、不 spawn 注入桥、不写 stderr；`doctor` 报告禁用状态；显式 CLI 命令仍可用。
- 规格闸门：`specs --check` 与 `task test`。
