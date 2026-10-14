# 修复 design.md 备选标题的写入侧缺口

## Goal

让「标题必须叫什么」这件事在**写下 design.md 的那一刻**就已知，而不是等 `specrune task
start` 拒绝后才从报错里反推。规划 agent 写完 design.md 就能过闸，不再出现「自己发明标题
（`## 权衡与取舍` / `## 备选方案（否决记录）`…）→ 被闸门判红 → 按提示改写成裸标题 →
下一个任务重来一遍」的往复。

## Confirmed Facts

**症状与机制**

- 闸门只认两个别名（`## 备选方案` / `## Alternatives considered`）加三处放宽（编号前缀、
  英文大小写、双语双锚），其余一律判红：`.specrune/spec/requirements/task-workflow.md:253-278`
  （`req:task-workflow#design-alias-convention`）。
- 写出 design.md 的是 Phase 1 的规划 agent，而**它的写入指引里没有这个标题**：
  - `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md:139-140`（与安装副本
    `.agents/skills/specrune-brainstorm/SKILL.md` 同哈希）的 design.md 条目只列
    「architecture and boundaries, data flow and contracts, compatibility/migration notes,
    trade-offs, rollback considerations」，全文零 `备选` 命中；
  - `core/internal/trellis/scaffold.go:427-438` 的 workflow §1.1 明列 prd 的六个章节，
    design.md 只有一句「add `design.md` for real technical decisions」。
- 规格自己记着这件事的规模：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却「各写各的」
  （「权衡记录」「取舍」「权威约束 / 取舍」「关键决策与权衡」「权衡与回滚」…）——
  `task-workflow.md:259-261`。
- 写入侧权威只对 prd 定过：`task-workflow.md:334-346`（`req:task-workflow#prd-skeleton-alignment`）
  规定 prd 骨架以 brainstorm skill 的 `## Artifact rules` 为唯一权威，design.md 没有对等契约。

**上一轮修的是症状**

- `4eec1f2` 把 `designAlternativesGuidance()`（`core/internal/trellis/ops.go:470-477`）改成
  「`加一节 ## 备选方案` + `（正文写清：否决了哪些做法、为什么否决）`」。标题不再被折进括号，
  但**括号说明仍然留在提示里**，于是它换个位置继续传播：
  - 归档 14 篇 design.md 的备选段正文行是 `（否决了哪些做法 + 为什么）`
    （如 `archive/2026-10/10-11-fix-storage-sweep/design.md:96-98`、
    `msime-legacy/.specrune/tasks/archive/2026-10/10-12-fix-quanpin-autocorrect-off-and-insertion/design.md:71-73`）；
  - 最新一篇把新措辞抄成了空句：`archive/2026-10/10-13-spec-assertion-check/design.md:140-142`
    「本任务否决了哪些做法、为什么。」
- 修复提示只补文案，没有让规划 agent **在写的时候**知道标题——所以「发明 → 拒绝 → 改写」
  的往复照旧发生。本次要消除的正是这个往复。

**排查结论（排除其他假设）**

- 现盘**零篇** design.md 的标题带括号（全仓 `^\s*#{1,6}\s*[0-9.]*\s*备选方案（` 零命中）。
  用户看到的是「写出来又被闸门挡住」的半路状态，不是残留文件。
- 不是陈旧二进制在念旧提示：`bin/specrune.exe`（10-13 17:04 构建）的字符串表已含
  「正文写清」，且 `否决了哪些做法` 只出现一次。旧措辞只存在于 10-13 之前的 shell 记录里。
- 不是归档文件在传染标题：归档里带括号的是**正文行**，不是标题。

**工程约束**

- 技能有两份：嵌入源 `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` 与
  安装副本 `.agents/skills/specrune-brainstorm/SKILL.md`，当前哈希相同
  （`e4c788b8efd4ee39f5c3ba34f8cc3a0faf47e812f61a65eb54b32508aff352cc`）。
- 改技能正文必须同步 `.specrune/.template-hashes.json`：`f4c8033` 就是「改了 SKILL.md
  漏刷指纹」导致 `specrune update` 把技能误判成「用户改过」而返工。
- 已有三处同构守卫，照它们的形状加断言即可：
  - `core/internal/trellis/prdskeleton_test.go`——prd 骨架 ↔ workflow 模板 ↔ skill 三处同说一套；
  - `core/internal/trellis/brainstormcoverage_test.go`——skill 必含指定小节与条目；
  - `core/internal/trellis/ops_alternatives_test.go:247-270`——修复提示里每个 `##` 字面量必须过闸。

## Requirements

- **R1 写入侧点名标题。** brainstorm skill 的 `## Artifact rules` 的 `design.md` 条目必须点名
  唯一合法标题 `## 备选方案`（可接受 `## Alternatives considered`），并说明标题只承载锚点、
  理由写在这一节的正文里，`specrune task start` 会拒绝不符的 design.md。
- **R2 两份一致 + 指纹同步。** 嵌入源与安装副本内容逐字节一致，`.specrune/.template-hashes.json`
  的对应条目刷新到新哈希。
- **R3 规格补写入侧契约。** 在 `req:task-workflow#design-alias-convention` 所属文件新增带
  `{#slug}` 的契约块：标题形态的写入侧唯一权威是 skill 的 `## Artifact rules`（与
  `req:task-workflow#prd-skeleton-alignment` 同构），闸门不放宽，标题带括号注记判红。
- **R4 提示不再留可抄的括号。** `designAlternativesGuidance()` 给出的标题形态逐字可过闸，
  且不得留下会被折进标题或抄进正文的括号说明。
- **R5 测试锁死。** 至少覆盖：① skill 里声明的标题字面量能过 `hasAlternativesSection`；
  ② 修复提示承载标题的那一行不含括号注记；③ 两份 skill 文件内容一致。

## Acceptance Criteria

- [ ] `cd core && go test ./...` 全过。
- [ ] 新增断言具备证伪能力：把 skill 声明改成 `## 备选方案（否决记录）` 时测试变红；
      把提示改回「加一节 ## 备选方案\n（正文写清：…）」时测试变红。
- [ ] `cd core && go test ./internal/trellis -run Alternatives -v` 中，修复提示的标题断言
      与「提示里每个 `##` 字面量过闸」两条同时为绿。
- [ ] `rg -n "备选方案（" core/internal/trellis/ops.go` 在**运行时常量**里零命中
      （注释里的历史记录可以留）。
- [ ] 端到端反向验证闸门未被放宽：造一个只有结论、不带备选段的 design.md → `specrune task
      start` 仍拒绝；把标题改成 `## 备选方案` 后放行。
- [ ] 两份 skill 与 `.specrune/.template-hashes.json` 三者一致（无清单差集告警）。
- [ ] `specrune specs --check` 不因新增契约块产生悬空引用。

## Out of Scope

- **不放宽闸门**：不认任意括号注记（`## 备选方案（否决记录）` 仍判红）。2026-10-12 已裁定
  「放宽只有编号前缀、大小写、双语双锚三处」，本次不动这条判据。
- **不批量改写归档 design.md** 的历史标题与括号正文行：那是给一个月前的决策补写「当时否掉了
  什么」，属于编造（同 `req:task-workflow#design-active-tasks-only` 的理由）。
- 不动 `headingIsAlternatives` / `splitTrailingParen` 的匹配逻辑，不新增 CLI 旗标或配置项。
- 不改动 `req:task-workflow#prd-skeleton-alignment` 自身的契约，只引用它。

## Open Questions

（空）
