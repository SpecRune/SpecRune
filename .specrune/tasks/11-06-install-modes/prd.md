# 安装模式：global 与 project 双轨

## Goal

让 SpecRune 支持两种清晰的安装模式：

1. **global 安装**：宿主插件（各宿主目录）与 `specrune-*` skills 都落在机器级位置，项目内只有 `.specrune/`。
2. **project 安装**：宿主插件、skills 与 `.specrune/` 全部落在项目内。

两种模式下，skills 都必须能被对应宿主发现；存量安装要有明确迁移路径。全局安装后，未初始化 `.specrune/` 的项目必须自动完全不激活；已初始化项目可用项目根 `.specrune-disabled` 显式关闭。

## Confirmed Facts

- 现状 `specrune init` 只建项目内 `.specrune/` 与 `.agents/skills/`，没有 scope 概念；`update` 无条件把 `.agents/skills/` 纳入模板集合，`doctor` 只检查项目内 `.agents/skills/`。
- 宿主插件安装器已独立于 CLI：`specrune-opencode` / `specrune-pi` / `specrune-claude` 支持 `--scope global|project`，默认 global；`specrune-codex` 只支持 project（hooks/agents 从 `.codex/` 发现）；`specrune-dsh` 只支持机器级 `<DSH_HOME>`。
- 各插件安装器的状态文件：global 在宿主根下，project 在 `.specrune/.state/plugins/<adapter>.json`。
- skills 目前由 CLI 的嵌入资产提供，只落项目 `.agents/skills/`；Claude 插件包另带一份 skills 副本，安装到 `~/.claude/skills/` 或项目 `.claude/skills/`。
- 宿主全局 skills 发现路径（2026-11 官方文档核对）：
  - OpenCode：`~/.agents/skills/`、`~/.config/opencode/skills/`、`~/.claude/skills/`
  - Codex：`~/.agents/skills/`（当前官方文档）、`~/.codex/skills/`（旧版/社区口径）
  - Pi：`~/.agents/skills/`、`~/.pi/agent/skills/`
  - Claude Code：`~/.claude/skills/`
  - DSH：项目 `.agents/skills/` 可读；机器级技能目录待确认（插件注释提到 `.dsh/skills` 被扫）
- 项目级 skills 路径跨宿主已统一：`.agents/skills/`（Pi / OpenCode / Codex 读；Claude 读 `.claude/skills/`）。
- `specrune update` / `uninstall` / `ablate` 的受管路径清单目前只有 `.specrune/` 与 `.agents/skills/`，都相对仓库根。
- 当前非项目行为是「半静默」：OpenCode 插件仍加载并每轮 spawn 注入桥（桥返回非项目后注入消失）；Pi 入口检查 `isSpecruneProject` 后不注入但扩展仍加载；Claude 找不到 `.specrune` 会向 stderr 打降级告警；Codex / DSH 已静默返回。
- 现有 `specrune-spec-bootstrap` 只做规范建立/刷新，假定 `.specrune/` 已存在；它被 `initbootstrap_prd.go` 生成的引导任务 PRD 点名，并在 README、`.specrune/spec/`、`.agents/skills/` 与 `plugins/claude/skills/` 三处副本中出现。改名需要迁移旧目录并同步三处副本。

## Requirements

- **入口（已定）**：宿主适配器安装器是统一入口。`specrune-<adapter> install [--scope global|project]`（adapter 取 `opencode` / `pi` / `claude` / `codex` / `dsh`）同时安装插件与 skills；skills 由安装器调用自带 CLI 的新 `specrune skills install --adapter <adapter> --scope <scope> [--dir]` 落盘，CLI 仍是技能资产的唯一来源。`specrune init` 只建 `.specrune/`，不再安装 skills。
- **global skills 落点（已定）**：真实文件只写一份 `~/.agents/skills/`（OpenCode / Codex / Pi 原生发现）。Claude Code 只读 `~/.claude/skills/`，由 CLI 为每个技能建目录联接（Windows junction / Unix symlink），失败回退复制；DSH 同理落到自己的全局技能目录。更新一次全宿主生效。
- **能力差异（已定）**：安装器按宿主能力自动纠正 scope 并在输出中说明。Codex 传入 global 时自动按 project 安装；DSH 传入 project 时自动按 global 安装。其余宿主按用户传入的 scope。
- **迁移（已定）**：新增 `specrune skills migrate --scope global|project`，按受管清单只搬 `specrune-*` 技能，用户自己的技能不动；`init` / `update` 检测到项目与全局两处都有受管技能时只提示，不自动改。
- **项目级禁用（已定）**：没有 `.specrune/` 的项目自动完全不激活（不注册 hook、不 spawn 注入桥、不告警）；已初始化项目在根目录放 `.specrune-disabled` 空文件即禁用全部自动注入与宿主插件，删除即恢复。标记只影响自动注入/宿主插件，不阻止显式 CLI 命令。采用标记文件而非 `config.yaml`：每轮检测只需 `stat`、五个宿主（Go/TS/JS）都能直接判断、生命周期独立于 `.specrune/`（`update`/`uninstall` 不碰）、临时开关不污染通常提交的 `config.yaml`。
- **技能侧软禁用（已定）**：除 `specrune-setup` 外的 9 个执行型技能在正文开头加统一停止规则——当前项目缺少 `.specrune/` 或存在 `.specrune-disabled` 时，不执行技能的任何步骤；`specrune-next` 只加一行「未初始化 → `specrune-setup`」指路；`specrune-setup` 是初始化入口，不受停止规则限制，但遇到 `.specrune-disabled` 只提示、不擅自删除。宿主仍会列出技能，不做宿主级隐藏。
- **specrune-setup（已定）**：将 `specrune-spec-bootstrap` 重命名为 `specrune-setup`，职责扩展为「项目初始化 + 规范 bootstrap/refresh」。幂等、可多次调用：无 `.specrune/` 时先确认再执行 `specrune init`；已有 `.specrune/` 时跳过 init，只补/刷新规范；`.specrune-disabled` 只提示不擅自删除；不覆盖用户已写的规范内容。**只能用户显式调用**：frontmatter 加 `disable-model-invocation: true`（Claude / Pi / OpenCode），Codex 用 `agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`；description 不写自动触发词；`specrune-next` 只提示用户运行它，不自动调用。
- **CLI 全局唯一（已定）**：CLI 二进制只在全局 scope 存在（npm 全局包、独立二进制，或全局宿主目录副本）；project 模式不把 CLI 复制进项目，插件 hook 指向全局 CLI。`doctor` 报告全局 CLI、插件注入二进制与 `.specrune/.version` 的版本差。
- **冲突检测范围**：模式互斥检测覆盖插件入口文件、宿主 settings/hooks、agents/commands；`doctor` 还检测宿主私有全局技能目录（`~/.codex/skills`、`~/.pi/agent/skills`、`~/.config/opencode/skills`、`~/.dsh/skills`）中的同名副本。
- 两种模式必须由同一组语义定义，不能让「插件在 global、skills 在 project」成为默认混合态。
- global 模式下 skills 必须落在对应宿主的全局发现路径；project 模式下 skills 必须落在项目内且可被宿主发现。
- `update` / `doctor` / `uninstall` 必须能识别 skills 的实际 scope，不误删另一模式的文件。
- 每个宿主的能力差异必须显式记录：Codex 的 hooks/agents 只能项目级；DSH 是机器级；不能假装五个宿主都支持两种模式。

## 验收标准

- [ ] 在空项目执行 global 安装后，项目内只有 `.specrune/`，不出现 `.agents/skills/` 或宿主目录；共享全局技能目录存在 11 个 `specrune-*` 技能。
- [ ] 在空项目执行 project 安装后，`.specrune/`、`.agents/skills/` 与对应宿主目录都在项目内，项目中不存在指向机器级宿主的同类技能副本。
- [ ] global 与 project 模式切换时，`update` / `uninstall` 只处理目标 scope 的文件，另一处用户文件不受影响。
- [ ] `doctor` 在两种模式下都能报告 skills 的安装位置与缺失项；Claude / DSH 的链接失效或回退副本可被识别。
- [ ] 五种宿主的支持矩阵在帮助与 README 中给出；能力不足的 scope 请求被自动纠正并明确输出实际 scope。
- [ ] `specrune skills migrate` 只搬受管技能，用户技能与另一 scope 的文件保持不变。
- [ ] 在没有 `.specrune/` 的项目打开任一宿主：插件不注册 hook、不 spawn 注入桥、stderr 无 SpecRune 告警。
- [ ] 已初始化项目放 `.specrune-disabled` 后同样完全不激活；删除后恢复；`doctor` 报告「已禁用」；显式 CLI 命令仍可用。
- [ ] 除 `specrune-setup` 外的 9 个执行型技能正文开头含统一停止规则；`specrune-next` 只加一行「未初始化 → `specrune-setup`」指路；`specrune-setup` 不受停止规则限制；三处副本逐字节一致。
- [ ] 同一宿主已有 global 安装时，`--scope project` 默认拒绝并提示先 `uninstall --scope global`；反之亦然；`--force` 才允许并打印重复加载警告。
- [ ] 新项目调用 `specrune-setup`：确认后执行 init，建立 `.specrune/` 与规范骨架；再次调用不重复建任务、不覆盖用户内容。
- [ ] 已有 `.specrune/` 时 `specrune-setup` 只做规范刷新；`.specrune-disabled` 存在时提示禁用且不删除标记。
- [ ] 旧技能目录 `specrune-spec-bootstrap` 经 `update` 迁移为 `specrune-setup`，三处副本与引用一致，`doctor` 不报孤儿。
- [ ] `specrune-setup` 在 Claude / Pi / OpenCode 不出现在模型可选列表；Codex 通过 `agents/openai.yaml` 禁止隐式调用；显式调用可正常运行；DSH 降级为正文 explicit-only 规则。
- [ ] project 安装后项目内没有 CLI 二进制副本；hook 命令指向全局 CLI；`doctor` 报告当前 CLI 与 `.specrune/.version` 的版本差；插件二进制版本由各安装器 `status` 报告。
- [ ] global/project 互斥检测覆盖 settings/hooks、agents、commands，不只插件入口文件。
- [ ] `doctor` 检测宿主私有全局技能目录（`~/.codex/skills`、`~/.pi/agent/skills`、`~/.config/opencode/skills`、`~/.dsh/skills`）中的同名 `specrune-*` 副本并告警。

## 交付物

- 安装模式契约（scope 定义、各宿主 skill 落点矩阵、支持矩阵）。
- CLI 侧 skills 安装/更新/卸载的 scope 支持。
- 五个插件安装器与 skills scope 的接线（或统一入口）。
- 项目级禁用：自动检测 + `.specrune-disabled` 标记，五宿主与 CLI hook 统一语义。
- 技能停止规则：9 个执行型技能正文开头加项目检查；`specrune-next` 一行指路；`specrune-setup` 例外；三处副本同步。
- `specrune-setup` 技能：重命名、初始化 + 规范 bootstrap、幂等、旧目录迁移。
- 冲突检测矩阵与 `doctor` 报告（插件、settings/hooks、agents/commands、宿主私有技能目录、版本差）。
- 迁移说明与帮助/README 更新。
- 测试覆盖：两种模式的端到端安装、切换、卸载与 doctor。

## Out of Scope

- 让 CLI 接管宿主插件模板与安装知识（P5 已迁到 `plugins/`，不借本任务回退）。
- 改变 `.specrune/` 内部数据布局或任务/规范语义。
- 支持远程/团队级共享 skills（本任务只分机器级与项目级）。

## Open Questions

无。六个用户决策已收敛：入口归宿主安装器、global 技能共享一份 + 特例链接、能力不足自动纠正 scope、存量用显式迁移命令、项目级禁用采用「无 `.specrune/` 自动 + `.specrune-disabled` 显式标记」、初始化入口采用 `specrune-setup` 技能（重命名 `specrune-spec-bootstrap`）。
