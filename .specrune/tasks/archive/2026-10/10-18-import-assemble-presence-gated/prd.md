# import 装配改为存在才装（claude 不再恒装）

## Goal

import 装配面从 claude 恒装改为与 pi/opencode 同规则：项目已有 .claude 才装配 claude 面，.agents 共享技能根只在 .pi/.opencode 存在时装（claude 不消费共享根）；未被引入过的新平台目录一律不造

## Confirmed Facts

- 现状是代码写明的决策：`importAssemble`（core/internal/cli/import_flow.go:513）注释「claude 恒装（壳的主宿主……）」；`InstallClaudePlatform` 无条件落 .claude/agents|commands|skills + settings.json，`InstallSharedSkills` 无条件建 .agents/ 共享技能根。
- 用户裁决（2026-10-18）：改为存在才装，与 pi/opencode 的「等位替换：老装配过才装」同规则。
- legacy / current 两条 import 路径共用 `importAssemble`，一处改动全覆盖。
- 清理先于装配：`LegacyTrellisCleanup` 只删 trellis-* 痕迹不删平台目录本身，存在性判断看到的是清理后状态；上游装过 claude 的 legacy 项目清理后 `.claude/` 仍在，照常等位替换。
- init 不受影响：平台勾选框由 `DefaultOn` 驱动，是另一条装配路径。

## Requirements

- `importAssemble`：`InstallClaudePlatform` 由恒装改为项目根已有 `.claude/` 才装。
- `InstallSharedSkills` 由恒装改为 `.pi/`、`.opencode/` 任一存在才装（claude 不消费共享根，只有 `.claude/` 时不得造 `.agents/`）。
- 同步更新 `importAssemble` 注释里的「恒装」表述；规格先行，engineering.md 新增契约块。

## Acceptance Criteria

- [x] 无 `.claude` 的项目跑 import（current 与 legacy 两路）不产生 `.claude/` 与 `.agents/`；有 `.claude` 的项目行为不变（照常装配、settings 键级合并）。
- [x] 新增测试钉住上述两面；既有测试全过。
- [x] core 下 go build ./... 与 go vet ./... 通过。

## Out of Scope

- init / update 的平台装配规则（勾选框 DefaultOn 语义不变）。
- uninstall / `--restore` 语义（装配清单驱动，天然兼容）。

## Open Questions

- 无。
