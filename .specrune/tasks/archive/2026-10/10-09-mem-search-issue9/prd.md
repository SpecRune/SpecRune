# 修 mem search issue#9 三缺陷

来源：GitHub issue [#9](https://github.com/jsfaint/SpecRune/issues/9)（jsfaint/SpecRune）。
本任务在 linked worktree `../SpecRune-issue9-mem-search`（分支 `fix/mem-search-issue9`）上进行。

## Goal

修掉 issue #9 实证的三个 `mem search` 缺陷，让检索排序反映「真实讨论」而非词频、
让同一物理目录的不同大小写形态在大小写不敏感卷上命中同一批会话、并消除
`--cwd all` 被静默当相对路径拼成子目录的脚枪。

## Confirmed facts（已核实锚点与实测）

- **Bug 1 复现（本机实测）**：`SearchInDialogueOpts` 按 token 每次出现累加
  `UserCount/AsstCount`（`core/internal/mem/search.go:169-179`），`relevanceScore`
  以它们为分子（`core/internal/mem/search.go:21-26`）。合成会话实测：
  `injected score=450.500 u=300 a=1 turns=2` vs `discussion score=0.650 u=6 a=8 turns=40`。
- **Bug 1 的 issue 自荐修法与其实验断言互斥（本机实测）**：把分子改成「命中轮数」后
  仍是 `injected score=2.000 u=1 a=1 turns=2` > `discussion 0.650`——因为注入型
  2 轮 100% 命中，密度（命中轮数/总轮数）天然压过 40 轮 35% 命中的真讨论。
  issue 的 `TestSearchRankingNotDominatedByWordFreq`（断言真讨论排第一）在该修法下仍红。
- **Bug 2 真实存在**：`sameProject`（`core/internal/mem/filter.go:144-154`）在
  `absClean` 后做纯字符串等值/前缀比较，无大小写归一；被七个平台适配器调用
  （`platform_claude.go:133` 等）。`EvalSymlinks` 不纠正大小写，故 #2/#8 不覆盖。
- **Bug 3 前提过时**：`--global` 旗标自初始提交即已存在（`core/internal/cli/mem.go:66`，
  读取于 `memBuildFilter` `:124`），并在 `memPrintHelp` 示例中（`mem.go:739-740`）。
  真正残留的问题只有：`--cwd all` 被 `filepath.Abs` 当相对路径拼成 `<cwd>/all`。
- **任务基线**：worktree 基于 `origin/master`（`2a2eb25`），规格最高节号为 §48；本任务追加 §49。

## Requirements

- **R1 命中计数轮级化**：`Hit.UserCount` / `Hit.AsstCount` / `Hit.Count` 从
  「token 出现次数」改为「有命中的轮数」（每命中轮按角色计 1）；`Hit.Count = UserCount + AsstCount`。
- **R2 排序广度优先、密度破平**：`Match.Score` 改为加权广度
  `3*UserCount + AsstCount`；同分时按密度 `Score/TotalTurns` 降序，再按最近活跃降序。
  即：讨论该主题的轮数越多越靠前；轮数相同则更聚焦（密度高）的靠前。
- **R3 cwd 大小写归一**：darwin / windows 上 `sameProject` 比较前对两侧路径做大小写
  归一（形态归一，非 `EvalSymlinks`）；linux 行为不变。
- **R4 `--cwd all` 保留字**：`--cwd all` 等价于 `--global`（跨项目检索），并在
  `specrune mem help` 中提示；不再被拼成 `<cwd>/all`。
- **R5 对外形状不破坏**：`--json` 的键集与 `score`/`hit_count`/`user_count`/`asst_count`/
  `total_turns` 字段名不变；文本渲染格式不变。语义（计数改为轮级、score 改为广度）按 R1/R2 变更。
- **R6 规格同步**：先改 `docs/需求规格.md`（§6.1-9 措辞 + 新增 §49 契约节），再改代码；
  同步 `docs/功能对比-与上游Trellis.md` 中描述旧公式的那一行。

## Acceptance Criteria

- [ ] 注入型 vs 真讨论回归：合成一份 2 轮 300×关键词注入会话与一份 40 轮 6 user + 8 assistant
      命中的讨论会话，`SearchMemSessions("zebra", ...)` 的结果首位是讨论会话。
- [ ] 轮级计数：同一轮内关键词出现 N 次只计 1；`Hit.Count` = 命中轮数。
- [ ] 广度优先/密度破平：广度大者排前；广度相同且总轮数不同时，密度高者排前。
- [ ] 大小写归一（darwin/windows）：同一物理目录的小写形态可命中，大写形态同样命中；
      linux 上保持大小写敏感（既有行为不变）。
- [ ] `--cwd all` 与 `--global` 行为一致（`Filter.Cwd == ""`，scope 显示 `global`）。
- [ ] `go test ./...`（`core/` 下）全绿；`specrune specs --check` 通过。
- [ ] `docs/需求规格.md` §49 与 §6.1-9 描述与实际行为一致。

## Out of scope

- 符号链接基准（#2/#8 的 `EvalSymlinks` 族）——本任务只做大小写形态归一。
- 未跨平台大小写归一的其它路径比较点（`ListMemProjects` 聚合键等）——本任务只改检索
  作用域判定的 `sameProject`；若聚合侧也要归一，另开任务。
- 不引入 `--cwd all` 之外的保留字；不新增 `--global`（已存在）。

## Decisions（用户已裁定）

- **Bug 1 评分语义 = 广度优先 + 密度破平**（用户 2026-10-09 选择）。否决「只改分子保留密度」
  （注入仍排第一，top-N 误导不清除）与「回 issue 澄清」（用户要求本轮修复）。
- **Bug 3 = 保留字**（`--cwd all` → global）。理由：与 `--platform all` 对称，且 issue
  明列「设为保留字」为首选；`--global` 已存在故不新增旗标。

## Notes

- 根因分析详见 `design.md`；执行顺序与验证命令见 `implement.md`。
