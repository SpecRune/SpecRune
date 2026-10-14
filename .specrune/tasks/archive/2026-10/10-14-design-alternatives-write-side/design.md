# 设计：design.md 备选标题的写入侧契约

## 1. 架构与边界

问题不在匹配逻辑，而在**谁告诉写作者的标题形态**。分成两侧看：

```
执法侧（不动）                          写入侧（本次改）
  headingIsAlternatives                  ┌─ brainstorm skill 的 Artifact rules ← 唯一权威
  ├─ 别名表（两项）                        ├─ workflow §1.1（引用，不另写一套）
  ├─ 编号前缀 / 大小写 / 双语双锚三处放宽    └─ designAlternativesGuidance（第二现场）
  └─ 拒绝 + 提示 ────────────────────────→ 规划 agent 写 design.md
```

**改三处文本 + 一条规格 + 三条断言**，一行匹配逻辑都不动：

| # | 文件 | 改动 |
|---|---|---|
| 1 | `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` | `## Artifact rules` 的 `design.md` 条目点名标题，说明标题只承载锚点、理由写正文 |
| 2 | `.agents/skills/specrune-brainstorm/SKILL.md` | 与 1 逐字节一致（安装副本） |
| 3 | `.specrune/.template-hashes.json` | 刷新该技能条目的哈希 |
| 4 | `.specrune/spec/requirements/task-workflow.md` | 新增契约块 `{#design-alternatives-write-side}` |
| 5 | `core/internal/trellis/ops.go` | `designAlternativesGuidance()` 的标题行与说明行改措辞 |
| 6 | `core/internal/trellis/ops_alternatives_test.go` | 断言提示的标题行不含括号注记 |
| 7 | `core/internal/trellis/brainstormcoverage_test.go` | 断言 skill 声明的标题字面量能过闸（skill ↔ 闸门对齐） |

**边界（不做）**：不放宽闸门；不改 `headingIsAlternatives` / `splitTrailingParen`；不引入
新旗标、新配置、新子命令；不批量改写归档 design.md 的历史标题与正文行。

## 2. 写入侧契约：三处同说一套

标题形态只在**一处**定义（skill），另两处是引用它的现场。改完之后的文本：

**skill（权威，`## Artifact rules` 内）：**

```text
- `design.md` (complex tasks) — architecture and boundaries, data flow and
  contracts, compatibility/migration notes, trade-offs, rollback considerations.
  One section must be headed exactly `## 备选方案` (or `## Alternatives
  considered`): what was rejected, and why. The heading carries the anchors and
  nothing else — a parenthetical there is what makes it unrecognisable, and the
  reasons belong in that section's body. `specrune task start` refuses a
  design.md without it, so write it in this pass rather than after the refusal.
```

**规格（`{#design-alternatives-write-side}`）：** 写明唯一权威是 skill 的 `## Artifact
rules`、禁止第二套说法、标题带括号注记判红、提示只是第二现场。

**修复提示（`designAlternativesGuidance`）：**

```text
  修复:  在 <ref>/design.md 加一节，标题逐字写 ## 备选方案
        这一节的正文写清否决了什么、为什么否决；标题不加括号注记
```

为什么标题形态放 skill 而不是模板或 workflow：prd 骨架已经定过这条先例
（`req:task-workflow#prd-skeleton-alignment`——骨架 / workflow §1.1 / skill 三处同说一套，
**以 skill 的 Artifact rules 为唯一权威**）。design.md 没有 `DefaultDesignContent` 那样的
骨架，能同说的只有 skill 与 §1.1；权威落在 skill，§1.1 只引用。

### 2.1 提示为什么必须去掉括号

`4eec1f2` 之后提示是「标题行 + 缩进的括号说明」。两行都被当成**可抄的内容**，证据在盘上：

| 抄法 | 产物 | 见证 |
|---|---|---|
| 括号折进标题 | `## 备选方案（否决了哪些做法 + 为什么）` | 2026-10-13 之前反复出现；闸门判红后改写 |
| 括号进正文 | `（否决了哪些做法 + 为什么）` 空行 | 归档 14 篇（`10-11-*`、`10-09-*`、msime-legacy `10-12-*`） |
| 新措辞原样抄 | 「本任务否决了哪些做法、为什么。」 | `archive/2026-10/10-13-spec-assertion-check/design.md:142` |

结论：**提示里只要还有一句「写什么」的括号说明，就会被抄成文档内容。** 标题行改成
「标题逐字写 X」，说明行改成不构成标题成分的陈述句（「标题不加括号注记」），两处都不再
提供可抄的括号。

## 3. 兼容性与迁移

- **闸门判据不变**：本次不动匹配逻辑，`archive/` 豁免与「只查活跃任务」照旧；已归档的
  design.md 不受影响，也不需要迁移。
- **旧任务不被翻旧账**：靠 skill 与提示在**写入时**生效，不做存量扫描（存量扫描会把一个月
  前的任务判红，正是 `req:task-workflow#design-active-tasks-only` 拒绝的事）。
- **技能指纹**：`.specrune/.template-hashes.json` 刷新后，「记录值 vs 磁盘值」仍相等，
  `specrune update` 不会把这两个技能误判成「用户改过」而走三向合并（`f4c8033` 的坑）。
- **skill 两份**：嵌入源与安装副本同哈希，`IsManagedPath` / 清单守卫照旧认领。

## 4. 权衡取舍

| 取舍 | 选择 | 理由 |
|---|---|---|
| 写入侧点名 vs 放宽闸门 | 写入侧点名 | 放宽到「忍任意括号注记」等于承认「标题各写各的」合法，正是 2026-10-05 刻意堵掉的那类门（一个能被绕过的门等于没有门，2026-10-12 已裁定） |
| 权威放 skill vs 放 workflow 模板 | skill | prd 骨架的先例（`{#prd-skeleton-alignment}`）就是「skill 的 Artifact rules 唯一权威」；两处各写一套必然漂移 |
| 提示改措辞 vs 给提示加白名单 | 改措辞 | 白名单（提示给一个形态、闸门认另一个）就是本次要消灭的往复；一致性靠少写一处，不靠多认一处 |
| 加测试 vs 靠人记住 | 加测试 | 已有三处同构守卫（prd 骨架对齐、skill 小节、提示字面量过闸），照形状加断言是零新机制；靠人记就是 4eec1f2 的重演 |
| 改归档文本 vs 只改写入侧 | 只改写入侧 | 归档是历史记录，回头补写「当时否掉了什么」是编造（`{#design-active-tasks-only}` 同理） |

## 5. 回滚

纯文本改动 + 一条哈希刷新，无数据迁移、无状态写入：回滚 = 一条 `git revert`，或把 skill
两份恢复到旧哈希并删掉规格新块。回滚后行为退回「写入侧无指引」——即本次修复前的现状，
不会产生半新半旧的中间态（闸门自始至终没动过）。

## 6. 备选方案

| 备选做法 | 否决理由 |
|---|---|
| **放宽闸门，认任意尾部括号注记**（`## 备选方案（否决记录）` 直接过） | 2026-10-12 已裁定否决（`10-12-design-alias-bilingual` 的 A1）：`## 备选方案（补充）` 会一并过，等于把「含糊后缀」放回来一半。门一旦能绕，就会有人绕。 |
| **把标题写进 workflow 模板 / §1.1 全文**（不只 skill） | 与 `req:task-workflow#prd-skeleton-alignment` 的既有裁决冲突——写入侧只应有一处权威；两处各写一套，改一处漏一处，就是本次这种「改提示不改 skill」的翻版。 |
| **给提示加白名单映射**（提示说 A 形态，闸门额外认 A 形态） | 把「提示」升级成第二权威，正是往复的成因：提示教一种写法、闸门认另一种，agent 按提示写、按闸门改，来回翻。 |
| **在 `task create` 时就落一份 design.md 骨架**（含 `## 备选方案` 空节） | 模板会给轻量任务塞一份不该有的 design.md（`req:task-workflow#design-alias-convention` 明确「没有技术决策的任务根本不该有 design.md」），并诱发「照着空节填字」而非真写决策。 |
| **加存量扫描，把归档里的括号标题一并判红** | 归档是冻结记录，`{#design-active-tasks-only}` 已把 archive 整块豁免；回头改历史标题属于编造，且会引入「历史文档永远红」的噪音。 |
| **只加测试，不改 skill 与提示** | 锁住的是现状（写入侧无指引），测试再严也不会让规划 agent 知道该写什么；症状照旧。 |
