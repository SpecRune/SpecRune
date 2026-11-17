# PR#112 修评审意见：打通技能可达链路

## Goal

按 jsfaint 对 PR #112 的评审（CHANGES_REQUESTED，2 阻断 + 3 重要 + 2 次要）修改分支
`feat/dsh-specrune-goal`。核心：**技能现在没有任何可达路径**，四条路全断。

## Confirmed Facts

评审原文（2026-11-16）已验证的事实：

- **阻断1 · 技能没有入口（四条路全断）**：
  - `plugins/dsh/package.json` 的 `files` 不含 `skills` → `npm pack` 不带它（已确认：
    本分支 `['bin','src','agents','plugin.js',...]` 无 `skills`；主线有）
  - `plugins/dsh/src/install.mjs` 的 `templateFiles()` 不复制 `skills/` → 中立目录没有它
    （已确认：本分支 install.mjs 933 行**完全没有** skills 落盘/链接函数；主线 1280 行有 9 个）
  - `plugin.js` 的 `SPECRUNE_COMMANDS` 没有 `specrune-goal`，而 `SKILL.md` 明确说
    「deliberately no slash command」
  - 本 PR 自带的 `11-12` 台账 F12 已核实：DSH 的 `dsh-skill-filesystem.roots()` 不扫
    插件的 `<中立目录>/skills`
- **阻断2 · 交付物与 PRD/台账矛盾**：
  - `11-12/prd.md:22` R1a 要求注册 `SPECRUNE_COMMANDS`；`:29` R8 要求 `/specrune-goal`
    命令可发现；`:37` 验收要求命令注册且注入正文
  - 交付的 `SKILL.md:22-25` 说「deliberately no slash command」，description 又承诺自然语言触发
  - 归档台账 `11-12/review.md:628` 说 F15 已修成「命令面唯一入口」，与交付物相反
  - `11-12/prd.md` 验收项全是 `[ ]`，但 `task.json` 已是 `completed`
- **重要3 · 新测试不在发布闸门**：`Taskfile.yml:63-70` 的 `plugins:test` 对 dsh 只列了
  `package`/`install`/`disable`，`goal-host-contract.test.mjs` 不会在 `task test` 跑
- **重要4 · 台账引用不存在的跟进物**：`11-12/review.md` 说 F12 已拆出
  `11-12-dsh-plugin-skill-discovery`、契约写进 `.specrune/spec/dsh-host.md`；但 PR 里
  没有该任务目录，也没有 `dsh-host.md`
- **重要5 · 11-15 工件漂移**：`prd.md` AC7 写「429 行」实际 440；`implement.md` 的
  `install` 与 `record→finish→archive` 仍 `[ ]` 但 `task.json` 已 completed；
  `task.json` 的 branch 写成 `fix/panel-wizard-step-fn`
- **次要**：`docs/specrune-goal-e2e-report.md:52` 的「Round 1 | green（但报出 major F5）」
  与 review 规则冲突；docs 引用本机路径（`/tmp/goal-e2e`、`~/.dsh/sessions/...`）

## 决策（已定，写进工件）

**采用评审给的第二条路：实现发现链接（方案 A），保持「无 slash command」。**
理由：`SKILL.md` 的设计就是无命令（命令注入是 `skill-invocation`，而 `create_goal` 需要人类轮），
所以正确做法是让技能被宿主发现根扫到，而不是加回命令。主线
`fix/panel-wizard-step-fn` 已实现这套（9 个函数 + `package.json` 的 `skills`），直接搬。

## Requirements

- R1（阻断1a）：`plugins/dsh/package.json` 的 `files` 加 `skills`。
- R2（阻断1b）：`install.mjs` 搬入 skills 落盘与发现链接（`skillTemplateFiles`、
  `linkPluginSkills`、`pruneStaleSkillLinks`、`unlinkPluginSkills` 及其调用点），
  install/uninstall/status 三条路径都要覆盖。
- R3（阻断2）：把 `11-12/prd.md`、`11-12/review.md` 的「命令注册」说法改成与
  「无命令 + 自然语言发现」一致；勾选 `11-12/prd.md` 的验收项。
- R4（重要3）：`Taskfile.yml` 的 `plugins:test` 加上 `test/goal-host-contract.test.mjs`。
- R5（重要4）：`11-12/review.md` 里引用 `11-12-dsh-plugin-skill-discovery` 与
  `dsh-host.md` 的说法改成与 PR 实际内容一致（或把该任务目录一并带上——二选一，选改台账）。
- R6（重要5）：对齐 `11-15` 三处工件漂移（AC7 行数、implement.md 勾选、task.json branch）。
- R7（次要）：e2e 报告 Round 1 的 green/red 矛盾改正；docs 标明「本机路径不可复现」。

## Acceptance Criteria

- [x] `npm pack --dry-run`（plugins/dsh）产物**含** `skills/specrune-goal/SKILL.md`。
- [x] `install.mjs` 有 skills 落盘与发现链接；install/uninstall/status 三路径覆盖。
- [x] `Taskfile.yml` 的 `plugins:test` 含 `goal-host-contract.test.mjs`。
- [x] `11-12` 的 prd/review 与「无命令」决定一致，验收项已勾。
- [x] `11-15` 三处漂移已对齐（AC7 行数、implement 勾选、branch）。
- [x] e2e 报告的 Round 1 矛盾已改；docs 标明本机路径不可复现。
- [x] `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过。

## Out of Scope

- 不改 SKILL.md 的正文规则（四件套检查等已评审通过）。
- 不加回 `/specrune-goal` 命令（设计就是无命令）。
- 不搬主线其它未合并的改动（组合包登记等，属 PR#110 范围）。
