# 合并 continue 命令与技能的两份路由文本

## Goal

`continue` 这条路径现在有两份措辞不同的正文：面向模型自动加载的 skill
`specrune-continue/SKILL.md`，与面向用户手势 `/specrune-continue` 的命令
`assets/commands/continue.md`。同一张状态表被写了两次，改一处必忘另一处。
让两份共享同一份路由权威，用户敲命令和模型自动加载读到的是同一套判据。

## Confirmed Facts

- 两个落点：
  - 技能：`core/internal/trellis/assets/skills/specrune-continue/SKILL.md`（57 行）
  - 命令：`core/internal/trellis/assets/commands/continue.md`（57 行）
- 内容差异：技能版是九行状态表 + Phase rules；命令版是同样九行状态表，但把
  「去编号说明」写得更细（`native`/`tdd` 分歧、`--step` 对不存在编号返回空且退出 0）。
- 命令版由 `assets/commands/` 出，经 `CommandFile` 落成各平台的斜杠命令
  （`.pi/prompts/`、`.opencode/commands/specrune/`、`.claude/commands/`），
  与技能同样逐字节镜像。
- `specrune-start` 的 skill 与 `start.md` 现在都写「路由权威在 `specrune-continue`
  skill」，未把命令当成模型可调用入口。
- 现有闸门（`workflow_consistency_test.go`）：
  - `TestContinueExplainsWhyNumbersAreAbsent` 读 `commandAsset(t,"continue")`，
    要求含 `per-turn breadcrumb`、`tdd`、`native`。
  - `TestTerminalStatusesHaveRoutingBranches` 要求 continue/start 的命令正文
    含 `canceled`、`done`、`completed`。
  - `TestSharedCommandsDoNotHardcodeStepNumbers` 禁止 `**N.N**` 形态。
- `assets/embed.go` 的 `Comments()`/`Skills()` 是两条独立装载通道；技能内
  不能用相对路径引用 `assets/commands/` 下的文件——技能目录是独立分发单元。
- 反向同理：命令正文也不能 `cat` 技能目录（命令在各平台目录下，与
  `.agents/skills/` 的相对位置因平台而异）。

## Requirements

- R1 两份正文的**状态路由表只有一份定义**。落点二选一由用户决定（见 Open Questions）：
  技能持有、命令指路，或命令持有、技能指路。
- R2 指路必须对读者成立：命令指路时写「加载 `specrune-continue` skill」，
  不写「运行 `/specrune-continue`」；技能指路时写「用户可运行 `/specrune-continue`」。
- R3 去编号说明（`native`/`tdd` 分歧、`--step` 静默返回空）不丢失——它是这一份
  路由的回归护栏，必须有唯一落点。
- R4 既有闸门全部继续通过；若某条闸门读的是被清空的那一侧，改成读权威那一侧，
  断言内容一条不减。
- R5 嵌入源与安装副本（技能 `.agents/skills/`、命令 `.pi/prompts/` 等）保持一致。

## Acceptance Criteria

- [ ] 状态表（`planning, no prd.md` 到 `no task bound` 九行）在一处定义，
      另一处只出现指路句；由 `rg -c "planning, no \`prd.md\`"` 证明总数由 2 变 1。
- [ ] 两份正文都能让读者到达路由判据：命令版含加载 skill 的指引，技能版
      若被清空则含 `specrune context --mode phase` 的取号指引。
- [ ] `test -n "$(rg 'per-turn breadcrumb' <权威侧>)"` 成立，`tdd`/`native` 说明未丢。
- [ ] `go test ./internal/trellis/ -count=1` 全绿。
- [ ] `.agents/skills/**` 与 `.pi/prompts/*continue*` 两侧内容与嵌入源一致。

## Out of Scope

- 不改路由表**内容**（状态分支一条不动），只改它住在哪。
- 不合并 `start.md` 与 `specrune-start/SKILL.md`（上一任务已处理，只留跳转）。
- 不动 workflow 模板（`native`/`tdd`）。
- 不做「技能与命令自动同步」的构建期生成机制——那是另一个量级的改动。

## Open Questions

- **路由权威放哪一侧？** 见下方提问，待答。

## Anti-goals

- 为了让两边"看起来一样"而在两处各写一份精简版——那还是两份。
- 交叉引用写成相对路径（技能目录与命令目录不共享根）。
- 清空一侧时把去编号说明也一起删了。
