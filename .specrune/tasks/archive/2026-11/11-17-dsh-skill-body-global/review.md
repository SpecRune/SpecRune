# Review ledger

## Findings

（本轮无 blocker / major / minor 阻塞项。）

### F1 · nit · .specrune/spec/dsh-host.md
Evidence: `check.jsonl` 与 `implement.jsonl` 都把 `dsh-host.md` 列为「DSH 命令读技能正文的
路径契约：项目共享根 → 全局共享根」的核对对象，但该文件实际只讲**插件自带技能**
（`plugins/dsh/skills/`）的发现链接与 `specrune-goal` 宿主断言，通篇没有
`SKILL.md`/`skillPaths`/`readSkillBody`/「只找项目根」的断言。即 AC7 在该文件上
无旧断言可同步——不是遗漏，而是 jsonl 的 reason 假设与文件内容不符。
- R1 open: 记录为 nit（不影响 AC7 达成，subagents.md:385 已同步且全 `.specrune/spec/`
  grep 无「三路径读同一」「只找项目根」残留）。建议主会话后续把 jsonl 的核对对象改指向
  `subagents.md`（真正承载该断言的文件），或直接关闭。

## Rounds

### Round 1 — 2026-11-17
Diff: 工作区 vs HEAD（分支 `fix/dsh-skill-body-global`，HEAD == master == 2589f96；
`2f2e16d8` 已在 master 历史中）。本任务可见改动：`.specrune/spec/subagents.md:385`
（旧断言「三路径读同一 .agents/skills」→「项目→全局两档」）+ 新增任务目录。
Reviewer: specrune-check (check-skill-body-r1)
Candidate: green
Verdict: green（主会话裁定。Round 1 fresh 复核：7 条 AC 全 ✅，无 blocker/major。真实场景独立验证：项目无 .agents 命中全局、项目有则项目优先。报错文案经核实 join 了 skillPaths 输出（真点名两路径）。spec 残留全扫无匹配。193 tests 全绿、specs --check 通过、Go 闸门 ok。F1 nit 见下。）
Verdict: (由主会话记录)
New: F1
Verified: none

Notes:
- 逐条 AC（证据见下）全部通过。
- 独立真实场景验证通过（假 HOME + 假项目无 .agents → 命中全局；再放项目副本 → 项目优先）。
- 报错文案经核：`skillPaths(root, ...).join("、")` 真点名两个路径，非只写「两处」二字。
- 必跑命令全绿：npm 193 pass、specrune specs --check 通过、node --check OK、
  Go TestSpecCheckGateIsGreen ok。

## 重要事实（Round 1 指出，主会话确认）

- 本分支 HEAD == master（`2589f96`），`git diff master..HEAD` 为空。
- 代码修复来自 `2f2e16d8`，**已在本地 master 历史中**，但 **`git merge-base --is-ancestor 2f2e16d8 upstream/master` = NO**（上游没有）。
- 所以本任务的实际产出 = ①验证 `2f2e16d8` 完整（7 条 AC）②`subagents.md:385` 旧断言修正 ③补四件套记录 ④（后续）把 `2f2e16d8` 那套改动提 PR 给上游。

## Round 1 后的修复（主会话 inline）

- **F1 fixed（nit）**：`.specrune/tasks/11-17-dsh-skill-body-global/{implement,check}.jsonl` 原指向
  `.specrune/spec/dsh-host.md`，但该文件讲的是「插件自带技能的发现链接」，**不承载**本次
  「命令读技能正文的项目→全局两档」契约。改指向 `.specrune/spec/subagents.md`（`:385` 才是
  该契约所在）。验证：`specrune task validate` 通过。

## 后续：手写上游修复（2026-11-17，主会话）

Round 1 的 green 覆盖的是「本地 master 既有修复（2f2e16d8）的验证」。用户随后决定**把修复
正规化并提上游**。因 `2f2e16d8` 是混合提交（夹带 #112 的「插件自带优先三档」结构，上游没有），
不能直接 cherry-pick，故在从 upstream/master 分出的 `fix/dsh-skill-body-upstream` 分支上
**手写重做最小修复**：

- `plugins/dsh/plugin.js`：模块级 `export const skillPaths(root, skill)` = `[项目 .agents/skills, 全局 ~/.agents/skills]`；
  `readSkillBody` 改用 `skillPaths(...).find(existsSync)`；报错文案 `skillPaths(...).join("、")`；修两处旧注释。
- `plugins/dsh/test/package.test.mjs`：3 条回归测试（顺序 / 假 HOME 命中全局 / 项目优先）。

验证：191/191、specs --check 通过、Go 闸门 ok；变异（删全局档）→ 2 红；端到端实测命中全局。

### F2 · major · .specrune/spec/subagents.md:385
Evidence: 本上游分支 `fix/dsh-skill-body-upstream` 的 `git diff upstream/master --stat` 只含
`plugins/dsh/plugin.js` 与 `plugins/dsh/test/package.test.mjs`（外加任务目录），**没有**
`.specrune/spec/subagents.md`。`git show upstream/master:.specrune/spec/subagents.md:385` 与工作区
同一行完全一致，仍是旧断言「工作流命令三路径读同一 `.agents/skills/<name>/SKILL.md`」。
而本 PR 的插件行为已是「项目 `.agents/skills` → 全局 `~/.agents/skills` 两档、项目优先」——
该 spec 句子与本 PR 代码直接矛盾，且违反 prd R5 / AC7「同步受影响的 spec 句子，不留过期断言」。
注意：Round 1 的 green 覆盖的是「本地 master 既有修复（2f2e16d8）」，那条线改过 subagents.md；
但本上游分支是手写重做，**漏带了 spec 同步**，AC7 在本分支未达成。
- R2 open: 需在 `fix/dsh-skill-body-upstream` 上把 :385 旧断言改为「项目 .agents/skills 优先、
  全局 ~/.agents/skills 兜底（两档，非三路径读同一）」。这是设计/任务产物级改动，超出 check 角色
  的写权限，交主会话 fix pass。

### F3 · minor · plugins/dsh/plugin.js:243 / design.md:56
Evidence: design.md 风险表写「`homedir()` 在某些环境返回空 → 拼路径前判空，空则只查项目档」，
但实现 `skillPaths` 未判空：`homedir()` 为空时 `join("", ".agents", ...)` 得到**相对路径**
`.agents/skills/<name>/SKILL.md`（相对 cwd），而非跳过全局档。实测 `HOME=""` 时 `os.homedir()`
返回 `""`。影响很小（正常环境 homedir 非空；且相对路径在 cwd 无该文件时 existsSync 为 false），
但不符 design 声明的容错，属实现未落实设计的边缘分支。
- R2 open: 建议 `const h = homedir(); return h ? [projPath, join(h,...)] : [projPath]`，
  或删掉 design.md 那条风险声明使二者一致。minor，不单独阻塞，但应与 F2 一并处理。

### Round 2 — 2026-11-17（fresh）
Diff: `git diff upstream/master -- plugins/dsh/plugin.js plugins/dsh/test/package.test.mjs`（+84 行）
Reviewer: specrune-check (check-skill-body-r2)
Candidate: red
New: F2, F3
Verified: none
Notes:
- 逐条 AC 结果：
  - AC1（项目无 .agents 命中全局）？✅ 独立实测：假 HOME+假项目，`skillPaths().find(existsSync)`
    命中 `~/.agents/skills/specrune-next/SKILL.md`。
  - AC2（项目优先）？✅ 实测：项目也放副本后命中项目版；测试用例「项目版胜」通过。
  - AC3（假 HOME 回归测试、干净 CI 可跑）？✅ 3 条用例临时改 HOME/USERPROFILE，实测
    `os.homedir()` 实时读 HOME（ESM 切换即生效），不依赖真实 ~/.agents。
  - AC4（报错点名两处）？✅ `skillPaths(root, ...).join("、")` 实测输出两条绝对路径。
  - AC5（三命令覆盖）？✅ 三命令同一 `readSkillBody`，handler 唯一调用点。
  - AC6（npm test 全绿 + specs --check）？✅ 191/191、specs --check 通过、node --check OK、
    Go TestSpecCheckGateIsGreen ok。
  - AC7（受影响 spec 已同步、无旧断言）？❌ **未达成**：本分支 `subagents.md:385` 仍是
    「三路径读同一」，与本 PR 行为矛盾（见 F2）。
- 变异验证：临时删 `skillPaths` 全局档 → 2 条测试转红（「顺序固定」+「假 HOME 命中全局」），
  恢复后 191 pass。测试有牙齿。
- 未夹带 #112：plugin.js 无「三档 / plugin 自带 skills 优先」结构，diff 干净（只有两档 + 文案 + 注释）。
- 必跑命令全绿（见上 AC6）。
- AC7 是 blocker 级验收缺口，故本轮 Candidate: red。

### Round 2 后的修复（主会话 inline）

- **F2 fixed（major）**：本上游分支手写重做时**漏带 spec 同步**——`subagents.md:385` 仍是旧断言
  「工作流命令三路径读同一 `.agents/skills`」。已改为「`/` 菜单命令按 `skillPaths()` 顺序：
  项目 `.agents/skills` → 全局 `~/.agents/skills`（项目优先，全局档不可省）」。
- **F3 fixed（minor）**：`skillPaths` 的 `homedir()` 未判空——`HOME=""` 时 `join("",...)` 会得相对路径
  而非跳过全局档。改成先判 `home` 非空才 push 全局档。
- 验证：191/191、specs --check 通过、全 `.specrune/spec/` grep「三路径读同一」「只找项目根」无残留。
- ⚠️ 这是**改过代码/规范后的修复轮**，需 Round 3 fresh 复核方才 green。

### Round 3 — 2026-11-17（fresh）
Diff: `git diff upstream/master -- plugins/dsh/plugin.js plugins/dsh/test/package.test.mjs .specrune/spec/subagents.md`（+91/−13；含 Round 2 后主会话的 F2/F3 inline 修复）
Reviewer: specrune-check (check-skill-body-r3)
Candidate: green
Verdict: green（主会话裁定。Round 3 fresh 复核：F2 major verified 消除（subagents.md:385 旧断言已改两档、全 spec 无残留）、F3 minor verified（HOME="" 实测只返回项目档 1 条、无相对路径）、7 条 AC 全 ✅。变异验证测试有牙齿。191 tests 全绿、specs --check 通过、Go 闸门 ok。）
Verified: F2, F3
Notes:
- **F2 verified（major → 已消除）**：`subagents.md:385-389` 旧断言「工作流命令三路径读同一 `.agents/skills`」
  已被替换为「`/` 菜单命令按 `skillPaths()` 顺序：先项目 `.agents/skills` 再全局 `~/.agents/skills`（项目优先；
  DSH 只支持 global scope，`specrune init` 出来的项目没有 `.agents/`，故全局档不可省）」，与 prd R1/R2、
  代码两档行为一致。`git diff upstream/master -- .specrune/spec/subagents.md` 正是这一处 −4/+4 的改写。
  全 `.specrune/spec/` grep `三路径|三档|只找项目根|读同一|只查项目|只命中项目|同一 \.agents`：4 处命中均为
  无关内容（`injection-runtime.md:322` 的预算「三档分离」、`guides/cli-command-inventory.md:122/214` 与
  `backend/injection-chain-impl.md:79` 的「读同一张表」分发语义），无旧断言残留。AC7 达成。
- **F3 verified（minor → 已落实）**：`plugin.js:250-253` 现为 `const home = homedir(); if (home) paths.push(join(home, ".agents", "skills", skill, "SKILL.md"));`。
  **HOME 实测**：`HOME="" node -e 'import {skillPaths}...'` → `count: 1`，仅项目档
  `/tmp/fakeproj/.agents/skills/specrune-next/SKILL.md`，**无相对路径**；正常 HOME → `count: 2`（项目+全局绝对路径）。
  与 `design.md:56` 风险表「空则只查项目档」一致，设计-实现对齐。
- 逐条 AC：
  - AC1 ✅ 实测：假 HOME+假项目无 `.agents`，`skillPaths().find(existsSync)` 命中全局 `~/.agents/.../SKILL.md`（count 2）。
  - AC2 ✅ 实测：项目与全局都有时命中项目版（`projects` 副本胜）。
  - AC3 ✅ 3 条新用例用 `mkdtempSync` 假 HOME、临时改 `HOME/USERPROFILE`，不依赖真实 `~/.agents`。
  - AC4 ✅ 报错文案 `skillPaths(root, ...).join("、")` 点名两条绝对路径。
  - AC5 ✅ 三命令同走 `readSkillBody`（唯一 handler 调用点）。
  - AC6 ✅ `npm --prefix plugins/dsh test` 191/191、`specs --check` 通过、`node --check` OK、Go `TestSpecCheckGateIsGreen` ok。
  - AC7 ✅ 见 F2 verified。
- 变异验证：临时删全局档 push → 「顺序固定」「假 HOME 命中全局」2 条测试转红，恢复后一致（`diff -q` 与备份 IDENTICAL）。
- 本轮未改代码/规范/任务产物（仅追加本 ledger 段；plugin.js 的临时变异已恢复为备份原样）。
- 新 findings：无。F1（nit）属 Round 1 遗留、不影响 AC，维持原状。
