# prd: 技能文档瘦身 —— 剥离给维护者的论证，保留给模型的行为契约

## Goal

`specrune init` 写进用户仓库的 14 个 `specrune-*` 技能与 3 个共享命令模板，
正文里混着大量「给维护者看」的内容：解释「为什么当初这样设计」的辩护段、
和别处逐条重复的清单、励志式口号、把同一规则讲两遍的段落。使用这些技能的是
模型，它需要的是「何时触发、按什么顺序做、守住哪条硬约束」。本任务把这些文档
压到只剩行为契约，不改任何行为、不改任何命令语义。

价值：模型每次加载技能消耗的上下文更少；规则更醒目，不容易被论证淹没。

## Confirmed Facts

- 两份载体必须逐字节一致：仓库根 `.agents/skills/`（安装副本）与
  `core/internal/trellis/assets/skills/`（嵌入源，`go:embed`）。
  由 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 强制。
- 命令模板只有嵌入源一份：`core/internal/trellis/assets/commands/`。
- 多条测试钉住技能里的稳定标记，改写不能删小节与标记词：
  - `brainstormcoverage_test.go`：`## Coverage taxonomy` 的 8 个类目、
    `## Convergence gates` 的 anti-goals / deferred / Open Questions /
    Out of Scope / not-applying、`## Question rules` 的 open-ended。
  - `prdskeleton_test.go`：`## Artifact rules` 里 design.md 条目声明的
    `## 备选方案` / `## Alternatives considered` 字面量必须能过闸；
    并要点名 prd 的六章节。
  - `workflow_consistency_test.go`：`finish-work` 两份载体都要含
    `Record before archiving` / `session pointers`；`continue` 的去编号说明
    要含 per-turn breadcrumb / tdd / native，且引用的编号序列必须是真实存在的。
  - `speccheck_gate_test.go`：`specrune-update-spec` 必须含
    `session log --grep` 与 `取代：`。
- 首轮改写（16 个文件）已在工作区完成并验证通过；brainstorm 与 board
  由 implement 子代理完成。

## Requirements

- R1 每个技能去掉：设计史与辩护段、与别处逐条重复的清单、励志口号、
  同一规则的第二遍解释；保留：触发条件、执行序列、硬约束（闸门、顺序、
  不可省略的字段）。
- R2 测试钉住的标记词与小节标题一个不丢。
- R3 frontmatter 的 `name` / `description` 不改（宿主发现契约）。
- R4 嵌入源与安装副本逐字节一致。
- R5 不修改任何 Go 代码；测试若因措辞失败，只能改文档措辞，不改测试。

## Acceptance Criteria

- [ ] `go build ./...`、`go vet ./...` 通过。
- [ ] `go test ./internal/trellis/ -count=1` 中除 `TestDsh*`（另一未完成任务
      10-16-dsh-neutral-mount 的既有失败）外全部通过。
- [ ] `.agents/skills/**/*.md` 与 `core/internal/trellis/assets/skills/**`
      哈希逐一相同。
- [ ] 技能+命令正文总量较基线（74,150 B）下降 ≥ 10%。
      注：实际约 -14.4%（63,491 B），未达初定的 20% 目标；用户明确接受该结果，
      不再继续压缩——再降只能靠删掉真实生效的约束，与 Anti-goals 的第一条冲突。
- [ ] 无任何 Go 源码改动（`git diff --stat -- '*.go'` 为空）。

## Out of Scope

- 不动 `.specrune/spec/` 下的规范（那是代码契约，另立任务）。
- 不动 `specrune-board.html` 资产。
- 不改技能触发的行为、命令语义、工作流步骤编号。
- 不修 `TestDsh*` 的既有失败。

## Open Questions

无。

## Anti-goals

- 为了减字数删掉一条真实约束（闸门、顺序、字段要求）——那是引入缺陷，不是瘦身。
- 改动扩散到 Go 代码或测试断言。
