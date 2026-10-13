# 增强 brainstorm skill 的边界条件覆盖

## Goal

为 specrune-brainstorm 引入覆盖分类学、隐式需求扫描与未覆盖记账，减少漏边界条件的长尾问题（事后才暴露的边界 bug 与返工）。

## Confirmed Facts

- 权威源：`core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md`；安装副本 `.agents/skills/specrune-brainstorm/SKILL.md` 内容一致（本地实测逐行相同）。
- 现 skill 结构：Planning contract / Evidence rule / Preconditions / Planning flow（单问循环）/ Question rules / Artifact rules / Convergence gates（7 条）/ Quality bar。
- 缺口：无「必查覆盖清单」，深不深全凭临场判断；收敛门只有正向项（outcome、in/out-of-scope、AC、技术未知），无 anti-goals、无「未覆盖项记账」；提问规则未约束「开放式 vs 选项」。
- 三方契约 `req:task-workflow#prd-skeleton-alignment`：prd.md 六章节集（Goal / Confirmed Facts / Requirements / Acceptance Criteria / Out of Scope / Open Questions）由 `DefaultPRDContent`（`core/internal/trellis/io.go`）× workflow §1.1（`scaffold.go` + `workflowtemplates.go` native&tdd + 安装副本 `.specrune/workflow.md`）× **skill 的 Artifact rules** 三处共述，`core/internal/trellis/prdskeleton_test.go` 守护；改任一而其余未跟即红。
- 多处把 skill 的 Artifact rules 当权威引用：`req:backend/disk-format#artifacts-and-manifest`、`req:requirements/injection-chain`（research 触发线）、`req:requirements/task-lifecycle`。
- prd.md 既有 `## Open Questions` 与 `## Out of Scope` 两节，可复用做「未覆盖项记账」的落点，无需新增章节。
- 业界调研结论（本次会话，外部来源）：
  - spec-kit `/speckit.clarify`：先做分类学覆盖扫描（Clear/Partial/Missing），按 `Impact × Uncertainty` 排序提问，结束时输出覆盖表，未覆盖显式记 Resolved/Deferred/Outstanding。
  - groundwork `elicitation`：隐式需求目录逐行主动扫描；未决项记 OPEN QUESTION + 安全默认值，不许静默跳过。
  - superpowers `brainstorming`：开放式提问优先（"Options steer"）、anti-goals、red-flags。
  - BMAD `bmad-spec`：五字段内核含 Non-goals；preservation 校验。
  - RequireCEG（arXiv 2507.14969）：条件枚举找出「取反条件无对应效果」= 缺失边界场景。
  - 风险提醒（Martin Fowler 对 SDD 工具实测）：文件越多、指令越繁，agent 越容易不遵守 → 分类学要短、可执行。

## Requirements

- R1 在 skill 内引入一份**短小的覆盖分类学**（建议 6–8 类），要求对每类判定已覆盖 / 部分 / 缺失。
- R2 收敛门增加两条：① 不得留下未记账的「部分/缺失」项（要么解决，要么显式记入 Deferred）；② 新增 anti-goals（"就算能跑，什么会让这次交付算失败"）。
- R3 增加「隐式需求目录」主动扫描（崩溃后不可丢/重复的数据、敏感数据、权限、审计痕迹、失败时用户可见行为、旧行为依赖、合规/无障碍等），逐行判定适用性，不适用的也留痕。
- R4 提问规则调整：默认开放式（让用户用自己的话描述），仅当存在真实互斥选项时才用「推荐 + 选项」；**不设全局问题上限**（上限由覆盖表决定）。
- R5 覆盖记账的落点（已定案）：分类学内化在 skill；未决项复用 prd 既有 `## Open Questions` / `## Out of Scope` 留痕，不改 prd 骨架契约。

## Acceptance Criteria

- [x] skill 源含 `## Coverage taxonomy`（八类，含 `Edge cases & failure handling`）与 `## Implicit requirements sweep` → `brainstormcoverage_test.go` 断言
- [x] `## Convergence gates` 含 anti-goals 与「未覆盖项显式记账（deferred → Open Questions / Out of Scope）」两条 → 守卫测试断言
- [x] `## Question rules` 含「意图类问题开放式」一条 → 守卫测试断言
- [x] `## Artifact rules` 六章节名未变 → `TestBrainstormSkillDeclaresSkeletonSections` 绿
- [x] 安装副本与嵌入源逐字节一致 → `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 绿

## Out of Scope

- 不改 prd.md 骨架（`DefaultPRDContent`）、不改两份 workflow 模板 / 安装副本 §1.1、不改 `prdskeleton_test.go`（Q1 定案为方案 1 的直接结论）。
- 不引入独立的 prd Coverage 章节（同上）。

## Open Questions

- 无阻塞项。Q1（覆盖落点）定案方案 1；Q2（R4 幅度）定案窄版。
