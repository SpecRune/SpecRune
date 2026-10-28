# continue 技能与命令更名 specrune-next

## Goal

OpenCode 的 `/continue` 是 `/sessions` 的内置别名（`/resume` 也是），与 SpecRune 的
`/specrune/continue` 共享 `continue` 词根：TUI 里输入 `/cont` 会同时出现两者，容易误选；
输入完整 `/continue` 则直接进会话列表。把**技能**与**命令**一起改名为 `specrune-next`，
消除冲突；存量安装用 `MigrationRename` 迁移，旧名不留别名。

## Confirmed Facts

- OpenCode TUI：`/sessions` 的别名是 `/resume`、`/continue`（官方 TUI 文档）。
  SpecRune 在 OpenCode 的命令落位是 `.opencode/commands/specrune/<name>.md`，命令名
  `/specrune/<name>`（`core/internal/trellis/assets/embed.go:29`）。
- `specrune-continue` 是状态路由的唯一权威（K8，
  `.specrune/spec/guides/skill-docs-package.md:41`）；命令 `continue.md` 只写“加载该技能”
  （`core/internal/trellis/assets/commands/continue.md:18`）。
- 该技能同时承担无任务时的开场（bootstrap）与有任务时的续接/路由；标题是
  “Continue Current Task”（`core/internal/trellis/assets/skills/specrune-continue/SKILL.md:5`）。
- 活引用面：技能资产与安装副本、命令资产与安装副本、`start.md`、
  `core/internal/trellis/ccplatform/embed.go` 的命令描述表、`dshplatform/plugin.js` 的硬编码
  映射、`workflow_consistency_test.go`、`skill-docs-package.md`、`breadcrumb-routing.md`、
  `docs/功能对比-与上游Trellis.md`、`.specrune/.template-hashes.json`。
- 改名迁移有现成范式：`MigrationRename`（`core/internal/trellis/manifestprune.go:149`）；
  先例是 `specrune-check → specrune-review`（0.6.7，
  `.specrune/tasks/archive/2026-10/10-24-rename-check-skill/prd.md`）。
- 历史面不能改：`.specrune/tasks/archive/`、`.specrune/sessions/`、`.specrune/.backup-*`、
  `.specrune/.state/`、`core/internal/trellis/retiredskills.go` 里的退役技能正文（测试钉死）。
- `next` 不撞 OpenCode 内置命令；`resume` 会撞 `/resume`，所以 `next` 比 `resume` 合适。

## Requirements

- R1 技能改名：`core/internal/trellis/assets/skills/specrune-continue/` →
  `specrune-next/`；frontmatter `name: specrune-next`；标题改 `Next Step`；正文自指与
  `/specrune-continue` 引用同步；description 保留 `/specrune-next`、`/specrune-start`、
  `开始会话/继续/接着干` 触发词，英文触发改为 `asks what to do next in the current task`，
  不再写裸 `continue`；保持 ≤1024 字节、无 `<`/`>`。
- R2 命令改名：`core/internal/trellis/assets/commands/continue.md` → `next.md`；标题改
  `Next Step`；正文把“加载 `specrune-continue` 技能”改为 `specrune-next`；保留“不硬编码
  workflow 步号”的说明。
- R3 活引用同步：`assets/commands/start.md`、`ccplatform/embed.go` 的命令描述表键、
  `dshplatform/plugin.js`、`.agents/skills/specrune-next/SKILL.md`、
  `.pi/prompts/specrune-next.md`、`.opencode/commands/specrune/next.md`、
  `.claude/commands/specrune-next.md`（若存在）、相关测试、`skill-docs-package.md` K8 与
  第 7 节、`breadcrumb-routing.md`、`docs/功能对比-与上游Trellis.md`（历史句加“现
  specrune-next”或改当前名）、`.specrune/.template-hashes.json`。
- R4 迁移：在 `manifestprune.go` 加 `MigrationRename`：
  - `.agents/skills/specrune-continue` → `.agents/skills/specrune-next`
  - `.pi/skills/specrune-continue` → `.pi/skills/specrune-next`（历史根）
  - `.opencode/commands/specrune/continue.md` → `.opencode/commands/specrune/next.md`
  - `.pi/prompts/specrune-continue.md` → `.pi/prompts/specrune-next.md`
  - `.claude/commands/specrune-continue.md` → `.claude/commands/specrune-next.md`

  Version 用 `0.7.5`（不加 `v`，与现有 `0.6.7` 条目一致）。本仓没有 `.claude` 目录，
  但 `.claude/commands/specrune-continue.md` 的迁移条目照加——用户项目可能装了。
  旧名不留别名。
- R5 测试：`workflow_consistency_test.go` 的 `skillAsset("specrune-continue")`、
  `optionalSample(..., "specrune-continue", ...)`、`commandAsset("continue")`、命令清单
  `{"continue","start","finish-work"}`、错误文案与 `assertContinueRouteRows` /
  `continueTableMarker` 命名同步；`ccplatform/embed_test.go` 与
  `ccplatform_install_test.go` 的 `continue` 键/清单同步；补一条回归断言：活资产里不再
  出现 `specrune-continue`（历史目录除外）。
- R6 历史面不动：归档、会话记录、备份、`.state`、`retiredskills.go` 的旧正文保持原样。

## Acceptance Criteria

- [ ] `go test ./...` 全绿；`specs --check` 真错误 0。
- [ ] `specrune init` / `update` 在干净 fixture 里只落 `specrune-next` 技能与 `next` 命令，
      不再出现 `specrune-continue`；安装副本与嵌入源逐字节一致。
- [ ] 存量项目 `specrune update` 后旧技能目录与旧命令文件被迁移；用户改过的副本保留并
      提示（`MigrationRename` 既有行为）。
- [ ] 活引用扫描（排除归档/备份/会话/退役正文）无 `specrune-continue`；
      `/specrune/next`（OpenCode）与 `/specrune-next`（Pi/Claude）是唯一入口。
- [ ] 路由表内容除自指外不变；K8 的“唯一权威”仍成立；旧名没有兼容别名。
- [ ] `specrune doctor` 的技能描述预算与 DSH 冒号规则仍通过；`task lint` 绿。

## Out of Scope

- 不改 `/specrune-start` 的职责或文件名。
- 不改路由表的状态分支、workflow 模板或 `specrune context` 的输出。
- 不改历史归档/会话/备份里的旧名。
- 不保留 `/specrune-continue` 兼容别名。

## Open Questions

- 迁移 `Version` 用哪个真实 tag：建议 `v0.7.5`（沿用 check→review 的 patch 做法）；
  若这次按 breaking 发，则用 `v0.8.0`。发布前必须落成真实 tag 字面量。
