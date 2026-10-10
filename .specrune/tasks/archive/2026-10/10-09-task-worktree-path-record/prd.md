# 任务记录 worktree 路径——start 时写入、上下文与详情展示

来源：GitHub issue [#12](https://github.com/jsfaint/SpecRune/issues/12) 及讨论。讨论已收敛：
原提案的「CLI 建树 / 归档清场」两块被否（owner 明确：强行绑定 worktree 是上游 Trellis
废弃的路子），只保留**记录**一件事。

## Goal

会话在 linked git worktree 内 `task start` 时，把「这个任务在哪棵树开工」写进
`task.json.worktree_path`，并让 `context` 与 `task show` 把这行显示出来。纯记录：
不建树、不限制操作、不阻止任何人。

价值：workflow 约定「所有修改新开 worktree」，但开完之后没有任何工具记得住
「这个任务在哪棵树」。三天后回来只能翻 shell 历史或逐个 `git worktree list`。
任务单上本就有 `worktree_path` 这个空格子，把它用起来是一行写入就能拿到的信息。

## Confirmed facts（已核对锚点）

- `worktree_path` 每份 `task.json` 都有且恒为 `null`（`core/internal/trellis/store.go:573`），
  规范标注「上游字段占位」（`.trellis/spec/backend/disk-format.md:106`）。
- 同构先例已存在：`recordStartState` 已经「在 `branch` 为空时记录当前分支」
  （`core/internal/trellis/store.go:790`，只填空逻辑 `:823-838`）。新记录挂在它旁边即可。
- `MainWorktreeRoot(repoRoot)` 能判定当前是否 linked worktree 并返回主检出根
  （`core/internal/trellis/worktree.go:28`）；`Developer` 已借此继承身份（`paths.go:199`）。
- 数据层 `SetTaskField` 已允许写 `worktree_path`（`core/internal/trellis/ops.go:136-141`），
  但 CLI 的 `task set-field` 分发只开了 `branch`/`base_branch`/`scope`/`meta`
  （`core/internal/cli/task.go:1129-1144`）。
- 三个展示点：`context` 的 CURRENT TASK 段（`core/internal/trellis/sessionctx.go:352`）、
  `task show`（`core/internal/cli/task.go:696` + `summaryFrom` `:660`）、
  `task start` 输出（`core/internal/cli/task.go:246`，分支提示在 `:308-310`）。
- `context --mode split` 一次构建两段渲染，CURRENT TASK 进 volatile 段
  （`core/internal/trellis/sessionctx.go:308-320`）。

## Requirements

- **R1 写入**：`task start` 时，若当前 checkout 是 linked worktree 且 `worktree_path`
  为空，写入该 worktree 根的绝对路径（`filepath.Clean`）。
- **R2 不写**：不在 worktree（主检出）时不动该字段，保持 `null`。
- **R3 不覆盖**：字段非空时绝不改写——与 `branch` 同纪律，手工/先前写下的值必须挺过后续 start。
- **R4 宽容失败**：写入失败不得让 `start` 失败；以 `Warnings` 如实报告（与分支写失败一致，
  `store.go:843-850` 的形态）。
- **R5 start 反馈**：人读输出在本次确实记录了路径时给一行反馈（对齐「已记录分支」）。
- **R6 context 展示**：CURRENT TASK 段在有值时增列 `Worktree:`；无值时不出现（保证未用
  worktree 的任务 default 输出逐字不变）。
- **R7 show 展示**：`task show` 在有值时增列 worktree；无值时不出现。
- **R8 JSON 形态**：`context --json` 的 `CurrentTask` 与 `task show --json` / 列表的
  `TaskSummary` 增加 `worktreePath` 键，空值时省键（omitempty）。
- **R9 规范先行**：先改 `.trellis/spec/backend/disk-format.md` 的字段语义，再改代码；
  `docs/需求规格.md` 追加一节（§49，只追加不重排）。

## Acceptance Criteria

- [ ] 在 linked worktree 内、`worktree_path=null` 的任务上 `task start` →
      该任务的 `task.json.worktree_path` 等于该 worktree 根的绝对路径；stdout 有对应提示。
- [ ] 同一任务已有非空 `worktree_path` 时再次 `task start` → 字段逐字节不变。
- [ ] 在主检出内 `task start` → `worktree_path` 保持 `null`（不写）。
- [ ] `task.json` 读/写失败时 `task start` 仍返回成功语义（退出码 0），stderr 有警告，
      且 `worktree_path` 未被改动。
- [ ] `specrune context`（default）与 `specrune context --json` 在记录存在时展示该路径；
      不存在时输出与改动前逐字相同。
- [ ] `specrune task show <task>` 与 `--json` 在记录存在时展示；不存在时不展示。
- [ ] `cd core && go build ./... && go vet ./... && go test ./...` 全绿。
- [ ] `specrune spec check` 通过（新增 `§49` 与磁盘格式引用都能解析）。

## Out of Scope

- CLI 开 / 删 git worktree（原提案的建树，owner 已否——agent 自己开树更顺）。
- 归档时自动清场，或报告「worktree 仍在 / 分支未合并」。
- start 时检测「另一 worktree 已占用同一任务」并提示或阻止（无锁，不做门禁）。
- 相对路径 / 便携化 / 跨机器路径解析（owner 已选绝对路径）。
- 新增 CLI 子命令或开放 `task set-field worktree_path`（本任务只由 `start` 自动写，
  不扩大命令面）。

## Risks / Deferred

- **可见性**：记录写进「发起 `start` 的那个 checkout」的 `task.json`。若任务在
  worktree 内创建，主检出于合并前看不到该记录——「回主树发现」场景依赖任务建立方式。
  本次按「`start` 在 worktree 内执行、记录随之提交」的假设实现；该假设由用户确认（见 Notes）。
- **绝对路径含机器本地信息**（用户名 / 盘符），进 git 后对他人无意义。用户已接受
  （方案 1）：`task.json` 里 `creator`/`assignee` 等已是本地信息，量级相当。

## Notes

- 2026-10-09 决策（用户裁定）：**复用 `worktree_path` 字段 + 记录绝对路径**。备选
  （相对主检出根 / 新字段）已评估：相对路径基准依赖目录布局、不可直接 `cd`；新字段
  只换来命名干净，却要改规范字段表并处理老文件兼容，收益为零。
- 本任务的范围以 issue #12 讨论的**收敛版**为准（记录 + 展示）。
