# 技能面收敛：删 start 技能、session-insight 并入 update-spec

## Goal

按「工具装进别人仓库后的首次体验」重审 13 个 `specrune-*` 技能，收敛安装面：
删除与命令逐字重复的 `specrune-start` 技能（唯一信息并入 `specrune-continue`），
把 `specrune-session-insight` 的分流表并入 `specrune-update-spec`（保留口语触发词），
13 → 11 个技能。外部项目安装后技能更少、无重复表面。

## Confirmed Facts

- 实测 `init`（临时目录 + probe 二进制）：铺设 `spec/<layer>/index.md` + `spec/guides/index.md`，
  与各技能教的 `cat .specrune/spec/<package>/<layer>/index.md` 一致。
  **前一轮"外部项目 file not found"的判断不成立，不作修改。**
- `assets/skills/specrune-start/SKILL.md`（49 行）与 `assets/commands/start.md`（51 行）
  逐行 diff 仅 frontmatter + 一句话差异；技能 Step 3 已把路由权威交给 continue（10-20）。
- DSH `plugin.js` 的 `/specrune-start` 读 `.agents/skills/specrune-start/SKILL.md` 正文
  （`readSkillBody`）——删技能必须同步改插件，否则 DSH 手势报错。
- session-insight 独有内容：两源分流表、顺序判据、"when not to use"、
  `references/cli-quick-reference.md`（33 行 mem CLI）。三个消费者点名它：
  brainstorm 第 2 步、break-loop 第 2 节、commands/start.md:17。
- update-spec 第 3 步已有 `session log --grep`（speccheck_gate_test.go:647 钉住），
  与分流表天然同域；description 现 187 B，远低于 1024 B 上限（K1）。
- 既有删除范式：`manifestprune.go` `channelSkillDeletes()`（safe-file-delete + AllowedHashes，
  哈希必须来自 `ComputeHash`，两根 `.agents/skills` + `.pi/skills` 都列）。
- 守护面：`assertContinueRouteRows` 只钉终态两行；`TestContinueRoutingTableLivesOnlyInSkill`
  钉 `continueTableMarker`；`TestContinueExplainsWhyNumbersAreAbsent` 钉 breadcrumb/tdd/native
  三个词；prdskeleton_test 把 brainstorm 字面量锚钉在 SKILL.md——brainstorm 不动。
- 版本线 v0.6.6（tag），迁移 Version 用 `0.6.7`。

## Requirements

- R1 删 `specrune-start` 技能（assets + .agents 安装副本）；continue 技能 description
  吸收「开始会话/start a session」触发与 no-task-bound 场景；路由表 no-task-bound 行
  内联开场两步（`specrune context` + `specrune session log`）。
- R2 DSH `/specrune-start` 改读 `specrune-continue` 技能正文。
- R3 删 `specrune-session-insight` 技能（2 文件 + 安装副本）；两源分流表、顺序判据、
  何时不查并入 update-spec 正文；`cli-quick-reference.md` 迁为
  `specrune-update-spec/references/mem-cli.md`；description 补口语触发词。
- R4 三个消费者指向改到合并后的形态；命令资产 `start.md` 保留（用户可敲的入口）。
- R5 两个被删技能各生成 safe-file-delete 迁移条目（逐文件、AllowedHashes、双根）。
- R6 本仓 spec 同步：`sessions-memory.md` 路由落点行、`skill-docs-package.md` 技能份数行。

## Acceptance Criteria

- [ ] `go test ./...`（core）全绿；`specs --check` 真错误 0。
- [ ] `assets/skills/` 与 `.agents/skills/` 均为 11 个技能目录，逐字节一致（既有闸门验证）。
- [ ] 临时目录 `init --pi` 后 `.agents/skills/` 无 specrune-start / specrune-session-insight。
- [ ] 存量项目（含被删技能文件）跑 `update` 后文件被摘除：哈希一致即删，被改过则保留并提示。
- [ ] update-spec 技能 description 含「上次怎么解的」等触发词且 ≤1024 B。

## Out of Scope

- brainstorm 瘦身：128 行低于 500 硬线、内容触发即用、字面量锚点钉在 SKILL.md——不动。
- `specrune-check` 技能与子代理同名歧义：跨 5 平台改名，另立任务。
- Pi/OpenCode/Claude 命令资产（start/continue/finish-work）不动。
