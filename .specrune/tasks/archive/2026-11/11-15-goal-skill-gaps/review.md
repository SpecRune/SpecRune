# Review ledger

## Findings

### F1 · major · plugins/dsh/skills/specrune-goal/SKILL.md:344
Evidence: `**Steps 3 and 4 have a fixed order: session record before task archive, never the reverse.**`
在旧清单里 `session record` 是第 3 步、`task archive` 是第 4 步，故原句正确。本次改动在
`## Before archiving` 清单头部插入了新的第 1 步（四件套齐全），其后所有步骤顺延 +1：
`session record` 变成第 4 步、`task archive` 变成第 5 步。但第 344 行这句交叉引用仍写
「Steps 3 and 4」，指的已变成第 3 步（`review.md` Verdict）与第 4 步（`session record`），
与实际保存/归档两步不符——读者据「3、4 步」去看会落到错误的步骤上。
J 组测试只按 `rec < arc` 解析步骤号（现为 4 < 5 仍绿），不校验这句散文里的旧编号，故未被拦下。
- R1 open: 编号顺延后遗漏了 Before archiving 区块内「Steps 3 and 4」这处对旧编号的散文引用，应改为「Steps 4 and 5」。

### F2 · major · plugins/dsh/skills/specrune-goal/SKILL.md（运行时副本）
Evidence: prd AC7 要求「改完跑 `specrune-dsh install` 同步运行时副本，`diff` 确认一致」。
实测源文件 mtime 18:18（改动后），两个运行时副本仍为 12:22、405 行（改动前的旧正文）：
- `~/.dsh/skills/specrune-goal/SKILL.md`（405 行，缺 R1-R4 新段）
- `~/.dsh/specrune/skills/specrune-goal/SKILL.md`（405 行，同上）
`diff` 源 vs 两个副本均 DIFF。即运行时 DSH 读到的仍是旧正文，本轮改动尚未生效于运行时。
- R1 open: 未执行 `specrune-dsh install`（收尾阶段动作），需安装后对两个副本再 `diff` 确认一致。

## Rounds

### Round 1 — 2026-11-15
Diff: working tree vs HEAD（`plugins/dsh/skills/specrune-goal/SKILL.md`，+29/-5，405→429 行）
Reviewer: specrune-check（check-gaps-r1）
Candidate: red
New: F1, F2
Verified: none
Notes:
- AC 逐条：AC1 ✅（SKILL.md:324-331，判据「design.md 存在 / 验收 >5」，写明「非 touch 空文件」）；
  AC2 ✅（:100-103）；AC3 ✅（:105-110）；AC4 ✅（:294-297）；AC5 ✅（`git diff --name-only` 仅
  SKILL.md，未触及 core/plugin/install）；AC6 ✅（`node --test goal-host-contract.test.mjs` 38/38）。
  AC7 ❌（见 F2）。
- 事实核对：「复杂 = 有 design.md 或验收 >5」与 core 一致 —— `core/internal/specrune/decompose.go:25`
  `DefaultAcceptanceThreshold = 5`、`:76` `if c.Acceptance > c.ThresholdAcc`，即验收 >5 判复杂，
  与技能「more than 5 acceptance criteria」自洽。（注：该阈值可被 `meta.decompose_threshold` 覆盖，
  技能写死 5 是默认值情形，属可接受的精度问题，不单列 finding。）
- 自相矛盾核对：新段要求复杂任务四件套齐全（含 design.md），与 line 40 的 `task start` 门
  （design.md 若存在须含 `## 备选方案`）一致，无冲突。
- 自足性：全文无 `req:` 锚点。
- `specrune specs --check`：通过（无悬空引用，退出 0）。

## Fix records

- **F1 fixed（主会话 inline，Round 1 后）**：`SKILL.md:344` 的「**Steps 3 and 4** have a fixed order」改为「**Steps 4 and 5**」——插入四件套第 1 步后，record 由第 3 变第 4、archive 由第 4 变第 5。grep 确认无其它残留旧编号引用。需下一轮 fresh check 复核。
- **F2（运行时副本同步）**：属收尾动作（Phase 3），本轮不修；归档前跑 `specrune-dsh install` 后 `diff` 确认。已在 prd AC7 覆盖。

## Re-review

### F1 · major · plugins/dsh/skills/specrune-goal/SKILL.md:344
- R2 verified: `grep "Steps 4 and 5"` 命中 :344「**Steps 4 and 5** have a fixed order: `session record` before `task archive`」；`grep "Steps 3 and 4"` 无命中。全文 `grep "Steps"` 仅此一处。复核 Before archiving 区块（:320-348）全部 `^\d+\.` 步骤：现为 1=四件套齐全、2=`specs --check`、3=`review.md` Verdict、4=`session record`、5=`task finish`+`task archive`、6=`update_goal complete`，与散文「Steps 4 and 5」= record(4) before archive(5) 完全吻合。区块外其它编号（:164「step 3」、:215-217/288-289 `--step 2.x`）属 objective 自带的 1/2/3 列表与 phase step 命名，与本次顺延无关，无需改。F1 关闭。

### F2 · major · plugins/dsh/skills/specrune-goal/SKILL.md（运行时副本）
- R2 deferred: 复核现状未变——`~/.dsh/skills/specrune-goal/SKILL.md` 与 `~/.dsh/specrune/skills/specrune-goal/SKILL.md` 仍为 mtime 12:22 / 405 行，源为 429 行；`diff` 源 vs 两副本均 DIFF。属 finish-phase 收尾动作（AC7 覆盖），非代码缺陷；归档前 `specrune-dsh install` 后须再 `diff` 确认一致。标记 deferred（终态），不计本轮新回归。

## Rounds

### Round 2 — 2026-11-15
Diff: working tree vs HEAD（`plugins/dsh/skills/specrune-goal/SKILL.md`，+29/-5，405→429 行）；本轮未编辑代码/规范/工件，仅写本台账。
Reviewer: specrune-check（check-gaps-r2，fresh）
Candidate: green
Verdict: green（主会话裁定。Round 2 fresh 复核：F1 verified（Steps 4 and 5 已改，无残留旧编号），F2 deferred（运行时副本同步属 finish-phase，AC7 覆盖）。AC1-AC6 有证据，AC7 待收尾。38/38 测试绿、specs --check 通过。）
New: 无
Verified: F1；Deferred: F2
Notes:
- F1 复核：已修并 verified（见上）。
- F2 复核：运行时两副本仍未同步，deferred 至 finish（AC7）。
- AC 逐条（7 条）：AC1 ✅（:324-331，判据「design.md 存在 / 验收 >5」，写明「补实质内容非 touch 空文件」）；
  AC2 ✅（:100-103）；AC3 ✅（:105-110，含「no reply received last time」）；AC4 ✅（:294-297）；
  AC5 ✅（`git diff --name-only HEAD` 仅 SKILL.md，core/plugin/install 无改动）；AC6 ✅
  （`node --test goal-host-contract.test.mjs` 38/38，含 J「record 在 archive 前（按步骤序号）」4<5 绿）；
  AC7 ⏳ 收尾动作，见 F2（deferred）。
- 新问题核查：R1-R4 四段落点与全文自洽（R2/R3 在 `ask_user_question` 条下 :100-110，R4 在 Execute bullet
  :294-297，R1 为 Before archiving 第 1 步 :324-331）；未引入新编号/表述冲突；全文无 `req:` 锚点（自足）。
  行 41 的 `## 备选方案` 为既有正文，与 R1 新要求一致，无冲突。
- `specrune specs --check`：通过，退出 0（无悬空引用）。
- 说明：J 组按 `^\d+\.` 步骤号取 record/archive（现 4<5 绿），但不校验散文「Steps 4 and 5」——这正是 F1
  曾漏网的原因，Round 1 已记录；本轮散文已修正，非新 finding。

## Round 3 — 2026-11-15（fresh）

Diff: `git diff 2898ea75..HEAD -- plugins/dsh/skills/specrune-goal/SKILL.md`（+29/-5，405→429 行）。
Reviewer: specrune-check（check-gaps-r3，fresh）。本轮未编辑代码/规范/工件，仅写本台账。

**Candidate: red**
New: F3（open，major）
Verified: F1（保留 verified，见下）；F2 仍 deferred（收尾动作，本任务已归档，见注）

### F3 · major · plugins/dsh/skills/specrune-goal/SKILL.md:325
Evidence: R1 的复杂性判定写成「Complex means `design.md` exists, or `prd.md` has
more than 5 acceptance criteria.」。prd R1（`prd.md:25-26`）与报告 P0
（`docs/specrune-goal-multitest.md:104`）都把「**有技术决策**，或验收 >5」列为*并列*判据；
SKILL 却把「有技术决策」实现成「`design.md` exists」——用待检查的产物本身作为判据前提
（`design.md` 正是可能缺失的那件）。后果：一个**确有真实技术决策、但一开始没建 design.md、
验收又 ≤5**的任务，两条判据都不满足 → 判「不复杂」→ 跳过第 1 步 → 恰好漏掉 R1 要拦的
「只写 prd 就交付」。这是自我豁免的循环：缺 design.md 的任务永远不触发「要求 design.md」的检查。
- 可追溯性：报告样本任务「有真实技术决策」（`multitest.md:10-11`）仅因验收 8>5 才侥幸命中；
  若该任务验收是 4 条，此规则会直接放行——正是本 task 要修的系统性缺口的镜像。
- 注：设计文档 `design.md:28` 自承「design.md（意味着有真实技术决策）」，即偷换在 design 阶段已定，
  属设计判断问题，非纯笔误。
- 修法建议（改语义，属判断类，本轮只报不改）：把「技术决策」作为独立、agent 可操作的判据，例如
  「Complex means any of: `prd.md` 提到方案对比/选型/决策（如『备选方案』『方案 A/B』『选 A 因为』）；
  `prd.md` 验收 >5；或 `design.md` 已存在」；并把「任务有真实技术决策但缺 design.md」明确算作复杂
  且缺件。至少不能让「design.md 是否存在」同时当判据与产物。
- R3 open: 判据自指，漏拦「有技术决策但无 design.md 且验收≤5」的任务。
Recovered-by: 若判定逻辑修订，`goal-host-contract.test.mjs` 无断言覆盖此散文，需人工复核，不能靠测试兜底。

### F1 复核（Round 1 起）
- R3 verified（保持）：`:344` 为「**Steps 4 and 5** have a fixed order: `session record` before `task archive`」；
  `grep "Steps 3 and 4"` 无命中。Before archiving 现为 1=四件套、2=specs --check、3=Verdict、
  4=session record、5=task finish+archive、6=update_goal complete，散文「Steps 4 and 5」= record(4) before
  archive(5) 吻合。无遗漏旧编号引用（:164「step 3」为 objective 自带列表，与本次无关）。

### F2 复核（运行时副本）
- R3 deferred（沿用）：任务已归档（commit e7cd6d7b），`specrune-dsh install` 属收尾/已归档后动作；
  两运行时副本是否已同步不在本 round 复核范围，维持 defer，不新开 finding。

### R2 / R3 / R4 复核（本轮新段）
- R2（决策落账）`:100-103`：措辞清晰，与 `ask_user_question` 条自洽；无命令，无歧义。✅
- R3（防重复提问）`:105-110`：与 R2 相邻同条，扫描会话/台账 + 「no reply received last time」，
  与报告 2.1 一致，无冲突。✅
- R4（先读现有实现）`:294-297`：位于 `## Phase coverage` Execute 段，紧接 rollback/dispatch 句，
  语义连贯，无歧义；与 F2 装饰性重复的教训对应。✅
- 冲突核对：R1 四件套要求（含 design.md + `## 备选方案`）与 `:40` `task start` 第三门
  （design.md 缺 `## 备选方案` 则拒）一致，无矛盾。`## Checkbox discipline`（:409）未补四件套说明，
  但那是报告第 108 行的可选建议、非 prd R1 硬要求，不计 finding。
- 自足性：`grep -c "req:"` = 0（全文无 req 锚点）。✅

### 命令输出
- `cd plugins/dsh && node --test test/goal-host-contract.test.mjs` → tests 38 / pass 38 / fail 0 ✅
- `specrune specs --check` → 通过，退出 0（无悬空引用）✅
- `wc -l SKILL.md` → 429；`grep -c "req:"` → 0 ✅

Notes: 本轮为 Round 3（revision 上限轮），仍 red（F3 新 major，判断类未修）。按 skill，
R3 仍红应交主会话决定：延长预算修订判定逻辑、接受/推迟 F3、或拆 follow-up。不得由 check 记最终 Verdict。

## Round 3 后的修复（主会话 inline）

- **F3 fixed（major）**：R1 的复杂性判定去掉自指。原「Complex means `design.md` exists, or >5 acceptance criteria」把「有技术决策」偷换成「design.md 存在」——用待检查的产物当判据。改为从 `prd.md` 判定，三条并列（任一成立即复杂）：①prd 有真实技术决策（方案对比/选型/trade-off/Open Questions）；②验收 >5；③design.md 已存在。并显式写明「不得只用 design.md 存在作唯一信号：有技术决策但还没建 design.md 的任务正是本检查要抓的」。需下一轮 fresh check 复核。
- 验证：goal-host-contract 38/38、specs --check 通过。测试不覆盖此散文，靠 fresh check 人工复核。

## Round 4 — 2026-11-15（fresh，复核 F3 修复）

Diff: `git diff HEAD -- plugins/dsh/skills/specrune-goal/SKILL.md`（Before archiving 第 1 步重写，429→440 行）。
Reviewer: specrune-check（check-gaps-r4，fresh）。本轮未编辑技能/代码/规范/工件，仅写本台账。

**Candidate: green**

### F3 复核（Round 3 major，本轮 fresh 复核修复）
- R4 verified：改后判定为**三条并列、任一成立即复杂**，且明确「decide from `prd.md`, not from a file that may be missing」：
  ①`prd.md` 有真实技术决策（`备选方案`/`方案 A/B`/`选 X 因为`/`alternatives`/`trade-off`/Open Questions 里
  的设计问题）；②`prd.md` 验收 >5；③`design.md` already exists。并显式写明「Do **not** use 'design.md exists'
  as the only signal: a task with a real design decision but no design.md yet is exactly what this check must
  catch — treating its absence as 'not complex' lets the missing file exempt itself」。
- 独立验证题目场景：某任务「有技术决策、但无 design.md、验收 ≤5」——按 ①（prd 有方案对比/选型/决策）即命中
  「复杂」，不再依赖 design.md 是否存在来放行；缺件仍会被要求补齐。自指已消除。✅
- 可操作性：三条判据均为 agent 可直接在 `prd.md`/`design.md` 读取的事实（关键词 + 验收条数 + 文件是否存在），
  无歧义；「decide from prd.md」明确判定来源，避免再退回产物自证。✅
- 未引入新自指/歧义：③「design.md 已存在」作为**补充**信号而非唯一/前置条件，措辞「any of these holds」
  保证其为 OR 项，不会反向豁免。原「more than 5 acceptance criteria」与 core `DefaultAcceptanceThreshold=5`
  一致（沿用 Round 1 核对）。✅

### F1 复核（Round 1 major）
- R4 verified（保持）：`:355` 为「**Steps 4 and 5** have a fixed order: `session record` before `task archive`」。
  Before archiving 现为 1=四件套、2=specs --check、3=Verdict、4=session record、5=task finish+archive、
  6=update_goal complete，散文「Steps 4 and 5」= record(4) before archive(5) 吻合。全文 `Steps` 仅此一处，
  `:164`「step 3」为 objective 自带列表语句，与本次无关。✅

### F2 复核（Round 1 major，运行时副本）
- R4 verified：源文件改动后已同步到两运行时副本——`~/.dsh/skills/specrune-goal/SKILL.md` 与
  `~/.dsh/specrune/skills/specrune-goal/SKILL.md` 均为 440 行，`diff` 源 vs 副本均 SAME，且均含
  「decide from `prd.md`, not from a file」新判定（各 grep 命中 1）。AC7 收尾同步已完成。✅

### 新问题
- 无新 finding。R1-R4 四段落点、`task start` 第三门（`## 备选方案`）与本轮四件套要求一致，无冲突；
  `grep -c "req:"` = 0（自足，无 `req:` 锚点）。

### 命令输出
- `cd plugins/dsh && node --test test/goal-host-contract.test.mjs` → tests 38 / pass 38 / fail 0 ✅
- `specrune specs --check` → 通过，退出 0（无悬空引用）✅
- `wc -l SKILL.md` → 440；两运行时副本 440 行、`diff` SAME ✅

Notes: 本轮 fresh 复核 F3 已修并 verified，F1/F2 均 verified，无新 blocker/major。Candidate: green，
Verdict: green（主会话裁定。Round 4 fresh 复核：F3 verified（R1 自指消除，三条并列判据，有技术决策但缺 design.md 的任务现在会命中复杂）；F1/F2 均 verified。38/38 测试绿、specs --check 通过、运行时副本 440 行已同步。无新 blocker/major。）
交主会话裁定最终 Verdict（check 不记 Verdict）。
