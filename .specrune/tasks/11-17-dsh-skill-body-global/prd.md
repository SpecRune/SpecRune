# DSH 命令在 global-only 安装下丢失技能正文

## Goal

修复 `plugins/dsh/plugin.js` 的 `readSkillBody`：它只找 `{项目}/.agents/skills/<name>/SKILL.md`，
但 DSH 的技能装在全局 `~/.agents/skills/`、`specrune init` 出来的项目里根本没有 `.agents/`。
结果 `/specrune-start`、`/specrune-next`、`/specrune-finish-work` 三个命令在**每一个** DSH 项目里
都报「找不到技能正文」。

## Confirmed Facts（2026-11-17 实测，官方最新版 0.10.1）

- `npm view specrune-dsh-host version` → **0.10.1**（官方最新）。
- 官方 0.10.1 的 `plugin.js` **没有** `skillPaths`，只有：
  ```js
  const readSkillBody = (root, skill) => {
    const file = join(root, ".agents", "skills", skill, "SKILL.md");   // ← 只有项目根
    if (!existsSync(file)) return null;
  ```
- 命令 handler（`plugin.js:883`）：
  `const body = root === undefined ? null : readSkillBody(root, cmd.skill || cmd.name);`
  `body === null` 时报：`specrune: /<cmd> 找不到技能正文——{root}/.agents/skills/<name>/SKILL.md 不存在或缺 frontmatter。`
- 注册的命令只有三个：`specrune-start`、`specrune-next`、`specrune-finish-work`。
- **实测 `specrune init`**（`/tmp` 干净目录）：只生成 `.specrune/`，**不建 `.agents/`**。
- **实测 `specrune skills install --adapter dsh`**：
  `范围: global` / `共享根: ~/.agents/skills` / `额外落点: ~/.dsh/skills (symlink)`。
  **项目里没有 `.agents/`。**
- 文件级验证：`{项目}/.agents/skills/specrune-next/SKILL.md` **不存在**；
  `~/.agents/skills/specrune-next/SKILL.md` **存在**。
- 为什么开发时发现不了：SpecRune 本仓库自己有 `.agents/skills/`，`root` 指向本仓库时文件存在。
  上游 `2f2e16d8` 的提交信息也点了这一点：「The old test missed this because it either built a
  fake project copy or ran against this repo, which happens to have `.agents/skills`.」
- 本地 master 已有修复 `2f2e16d8`（`skillPaths()` 三档：plugin → project → global），
  但它**没有独立任务/PRD/review**（归档后补的孤儿提交），也**没进上游**。

## Requirements

- R1：`readSkillBody` 的查找范围扩到「项目共享根 → 全局共享根」两档（插件目录那档由
  `specrune-goal` 的发现链接承担，不走本函数）。
- R2：查找顺序必须**项目优先**——项目里若有同名技能，不能被全局版本覆盖。
- R3：回归测试必须用**假 HOME**，不能依赖真实的 `~/.agents/skills`（否则在干净 CI runner 上红）。
- R4：报错文案要能区分「没项目」与「有项目但两处都没文件」，并点名查过的两个位置。
- R5：同步受影响的 spec 句子（`dsh-host.md` 等），不留过期断言。

## Acceptance Criteria

- [x] `plugin.js` 的 `readSkillBody` 在项目无 `.agents/` 时能命中 `~/.agents/skills/<name>/SKILL.md`。（端到端实测：假项目无 .agents、假 HOME 有技能 → 命中全局、读出正文）
- [x] 项目与全局同时存在时取**项目**版本（顺序可测）。（`package.test.mjs` 的「项目优先」用例 + 实测场景 B）
- [x] 新增回归测试用假 HOME，且在无 `~/.agents/skills` 的机器上仍通过。（3 条新用例，临时改 HOME/USERPROFILE）
- [x] 报错文案点名两个查找位置（项目 + 全局）。（`skillPaths(...).join("、")`）
- [x] 三个命令（start/next/finish-work）都有覆盖或被同一函数覆盖并有证据。（三命令都走 `readSkillBody`）
- [x] `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过。（191/191、specs 通过、Go 闸门 ok）
- [x] 受影响的 spec 句子已同步（不留「只找项目根」的旧断言）。（`subagents.md:385` 旧断言已改，全扫无残留）

## Out of Scope

- 不改 DSH 宿主的技能注册表/发现根机制。
- 不改 `specrune skills install` 的落点策略（global 是 DSH 唯一形态）。
- 不动 `/specrune-goal` 的发现链接链路（那是插件自带技能，走另一条路）。
