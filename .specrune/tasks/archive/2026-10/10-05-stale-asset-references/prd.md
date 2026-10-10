# 失效资产引用清理 + parity 护栏补全

## Goal

清掉嵌入资产里指向不存在目标的引用，并补上让这类漂移**在 CI 里红起来**的护栏。
两者必须同一个任务——只清理不加护栏，下一个删掉的命令会重演。

## 背景：两个死链 + 一个测试盲区

### 死链 1：`console.md` 教用户运行 v0.4.0 已删除的命令

```
core/internal/trellis/assets/skills/specrune-meta/references/console.md:10-11
  specrune console          # print the URL
  specrune console --open   # print and open in the default browser
```

已核实：`cli.go:80-132` 的分发表**无 `console` 分支**，根帮助无此命令，
`.template-hashes.json:10` 确认这是受管文件（模板与安装副本各一份）。

删除已归档：`.trellis/tasks/archive/2026-10/10-01-console-api-52mzd-fork-rust/prd.md:16-18`
明确「`specrune console` 直接落入『未知命令』」。

**整份 53 行里大部分失效**：`:14-24`（看板、SSE 5s tick、书签 URL）与
`:48-53`（board 数据来源整段）都在描述一个不存在的组件。
只有 `:26-46` 的 `task list` 段还有效。
`specrune-meta/SKILL.md:35` 仍在引导读它。

### 死链 2：`start.md:93` 指向 workflow.md 里不存在的表

```
core/internal/trellis/assets/commands/start.md:93
  Full rules and anti-rationalization table in `.trellis/workflow.md`.
```

已核实：`.trellis/workflow.md` 全文（412 行）**无任何 anti-rationalization 表**。
这一行的位置在 skill 路由表的**紧邻页脚**——读者刚读完 5 行 skill 路由
（含 update-spec），被告知完整规则在别处，点过去找不到。**削弱的是整张路由表的可信度。**

### 测试盲区：parity_test 只覆盖 task/mem

`core/internal/cli/parity_test.go:54-63` 的白名单与正则都只含 `task|mem`：

```
specrune (task|mem) ([a-z][a-z0-9-]*)
```

所以 `console.md` 这类**根命令**的失效引用 100% 漏网。将来删任一根命令都不会有测试变红。

## Requirements

- **R1**：处置 `console.md`。二选一并说明理由：
  (a) 删除该文件 + 同步删 `specrune-meta/SKILL.md:35` 的引导；
  (b) 重写为只讲仍然存在的 `task list` 段（`:26-46`）。
  判据：文件里不得再出现任何不存在的命令。
- **R2**：修 `start.md:93` 的死链。指向 `.trellis/workflow.md` 里**真实存在**的
  锚点，或删除该行。不得保留任何指向不存在内容的指引。
- **R3**：`parity_test.go` 的校验扩到**全部根命令**，白名单从分发表派生而非硬编码。
  断言：资产里出现的每一条 `specrune <组> <子命令>` 都能在 CLI 里找到。
- **R4**：R3 的护栏须覆盖**根命令**（`console` 这类），不只是 task/mem 子命令。
  这是本任务能防住同类问题的关键。
- **R5**（追加自 `cli-help-surface` 的 check 阶段）：修
  `.trellis/spec/backend/cli-command-surface.md` 里**已陈旧**的 `file:line` 锚点。
  已核实约 20 处失效（如 `cli.go:401`/`cli.go:419` 实为 456/474、
  `task.go:1176` 实为 1199、`session.go:79`、`misc.go:300`/`:385`，
  以及 §2 签名块与 §5/§6 行号表）。它们在本次改动**之前**就已失效，
  不是 `cli-help-surface` 的回归，故不在那个任务里还债。
  判据：每个锚点要么修正到真实行号，要么删除；**不得改成模糊引用**。

  > 依据 `index.md`「每份 code-spec 的强制形态」：*所有 `file:line` 引用必须真实
  > 存在……从前一轮继承的引用**假定已陈旧**，直到你跑过命令*。本条是那份纪律
  > 对本仓自身的第一次实际执行。

## 明确不做

- 不动 OpenCode / Pi 两平台的 assets 安装机制（embed 单源 → 两处落盘）——
  该机制工作正常：实测 21/21 资产副本与 core 源逐字一致，零漂移。
- 不修 `start.md` 路由表的覆盖缺口（9 个 skill 只有 5 个在表内）。
  那是**可达性设计**问题，不是失效引用，本任务只管「引用了不存在的东西」。
- 不给 `mem` 之外的命令加新的 parity 断言维度（flag / mode 值）——
  属另一类漂移，见 `cli-help-surface` 任务。

## Acceptance Criteria

- [ ] `console.md`（或重写后的版本）全文不含任何不存在的命令
- [ ] `specrune-meta/SKILL.md:35` 的引用与 R1 的处置一致（不留悬空指引）
- [ ] `start.md:93` 不再指向 `anti-rationalization` 表
- [ ] `parity_test.go` 的白名单从分发表派生，不再硬编码 `task|mem`
- [ ] **护栏有效性可证**：临时在资产里塞一条 `specrune nosuchcmd x`，
      `parity_test.go` 必红；移除后转绿（须在 PR 描述里留证据）
- [ ] 模板侧与安装副本两侧同步（`.agents/` 下不残留旧版本文件）
- [ ] R5 的约 20 处陈旧锚点逐条修正或删除；每个存活锚点经命令核实存在
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空、
      `specrune spec check` 过

## Notes

- **R3 的做法有陷阱**：`rootHelpText`（`cli.go:162-264`）里也有命令清单，
  但 `parity_test.go` 断言的是**资产 → 命令**方向，不是**命令 → 帮助**方向。
  两者不是一回事，别顺手扩到 help 文本（属 `cli-help-surface`）。
- 死链 1 的删除是**破坏性**的：`.template-hashes.json:10` 有它的哈希条目。
  删文件后该条目会成为「清单有、模板集没有」的孤儿——
  **这正是 `manifest-orphan-detection` 任务要处理的差集**。两个任务有依赖顺序：
  本任务先做（或至少同步清条目），否则会多造一个隐形孤儿。
- 相关 spec：`disk-format.md`（模板受管文件与哈希清单）、
  `cli-command-surface.md` §14.5（根帮助是 agent 唯一入口的契约）。
