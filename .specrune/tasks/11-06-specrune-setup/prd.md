# specrune-setup：项目初始化与规范 bootstrap

## Goal

把 `specrune-spec-bootstrap` 重命名为 `specrune-setup`，职责扩展为「项目初始化 + 规范 bootstrap/refresh」。幂等、可多次调用：无 `.specrune/` 时确认后执行 `specrune init`；已有 `.specrune/` 时只刷新规范；`.specrune-disabled` 只提示不擅自删；不覆盖用户已写内容。同步三处副本、引用与旧目录迁移。

## Confirmed Facts

- 现有 `specrune-spec-bootstrap` 只做规范建立/刷新，假定 `.specrune/` 已存在。
- 三处副本：`core/internal/specrune/assets/skills/specrune-spec-bootstrap/`、仓库根 `.agents/skills/specrune-spec-bootstrap/`、`plugins/claude/skills/specrune-spec-bootstrap/`。
- 引用点：`README.md`、`initbootstrap_prd.go`、`initbootstrap_test.go`、`.specrune/spec/injection-runtime.md`、`.specrune/.template-hashes.json`、技能哈希清单/一致性测试。
- `init` 生成的引导任务 PRD 会点名该技能；改名后必须同步。
- `specrune-next` 是高频入口；初始化流程放 `setup` 以避免每会话 token 开销。

## Requirements

- 重命名目录与 frontmatter：`name: specrune-setup`；description 覆盖「新项目初始化 + 规范 bootstrap/refresh，safe to re-run」。
- 状态机：
  - 无 `.specrune/`：询问确认；收集 developer（默认 `git config user.name`）；执行 `specrune init --developer <name>`；继续规范 bootstrap。
  - 有 `.specrune-disabled`：提示禁用；不删除标记；用户明确要求启用才删。
  - 有 `.specrune/`：跳过 init，只做规范 bootstrap/refresh。
- 幂等：不重复创建引导任务；已有规范先读后改，不整份覆盖；不覆盖 `config.yaml` 用户段落；二次调用等价 refresh。
- 三处副本同步；`manifestprune.go` 加 rename 迁移；`initbootstrap_prd.go` / 测试引用更新。
- `specrune-next` 只加一行「未初始化 → `specrune-setup`」指路，不复制完整流程。
- `specrune-setup` 是初始化入口，不受技能停止规则限制；遇到 `.specrune-disabled` 只提示，不擅自删除。
- explicit-only：frontmatter `disable-model-invocation: true`；Codex 加 `agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`；description 不写自动触发词；`specrune-next` 只提示用户显式运行，不自动调用。

## Acceptance Criteria

- [ ] 新项目调用 `specrune-setup`：确认后执行 init，建立 `.specrune/` 与规范骨架；再次调用不重复建任务、不覆盖用户内容。
- [ ] 已有 `.specrune/` 时只做规范刷新；`.specrune-disabled` 存在时提示禁用且不删除标记。
- [ ] 旧技能目录 `specrune-spec-bootstrap` 经 `update` 迁移为 `specrune-setup`；三处副本与引用一致；`doctor` 不报孤儿。
- [ ] `specrune-next` 的指路只有一行，不复制完整初始化流程；`specrune-setup` 在无 `.specrune/` 项目可正常执行，不受停止规则限制。
- [ ] 测试覆盖首次调用、二次幂等、禁用标记、旧目录迁移。
- [ ] setup 在 Claude / Pi / OpenCode 不出现在模型可选列表；Codex 通过 `agents/openai.yaml` 禁止隐式调用；显式调用可正常运行；DSH 降级为正文规则。

## Deliverables

- 重命名后的技能资产与三处副本。
- 旧目录迁移与引用更新（`initbootstrap`、README、spec、哈希清单）。
- 测试：首次 / 二次 / 禁用 / 迁移。
- explicit-only 元数据：frontmatter `disable-model-invocation: true` + Codex `agents/openai.yaml`。

## Out of Scope

- 改变 `specrune init` 的参数与交互。
- 宿主级技能隐藏。
- 新增独立 init 技能。

## Open Questions

无。
