# task 状态终结无 CLI 通路——finish 只清指针，无法置 done/记备注

## Goal

给「任务状态终结」一条正式的 CLI 通路：新增 `specrune task set-status <task> <status> [--note <text>]`，
把置终态、记备注、解绑会话收敛为一条命令，替代手改 task.json；同时修正 `finish`
帮助文案与实际行为的失真（它只解绑、不改状态）。**先补需求规格 §15 再动代码**
（§N 只追加，当前最大 §14）。

## Background（已查明的事实）

- status 只有三个写入者：create→`planning`、start→`in_progress`、archive→`completed`。
  **`done` 没有任何写入者**——读侧（子任务进度、MY TASKS 过滤）却都认它；上游同样是只读不写。
- `task finish`（`core/internal/cli/task.go:366` → `trellis.FinishTask`）只清会话指针，
  与上游 `after_finish ≠ a status change` 的约定一致；**但帮助文案写「完成当前活跃任务」，与行为不符**。
- `notes` 字段存在（create 置空），`specrune-session-insight` skill 明确指示
  「Append to task notes」，同样没有 CLI 写入口。
- 会话身份并非总可得（本会话实测 `task current` = `(无)`）：依赖活跃指针的写路径覆盖不了这类场景；
  `set-branch/set-scope/set-meta` 族按任务引用写、不依赖身份，是可对齐的先例。
- 面包屑没有 `[workflow-state:done]` 块（模板与本仓库都没有），而 MY TASKS 视图（`sessionctx.go:207`）
  排除 `done`——**「指针仍绑定 + 状态已是 done」是一个三处不一致的中间态**。
- §14 约束：新子命令必须进 `taskSubcommands` + `taskHelp`，`help_test.go` 锁死清单与文案一致。
- `specs --check` 基线为 0 悬空引用。

## Requirements（已裁决）

1. **命令面**：新增 `specrune task set-status <task> <status> [--note <text>] [--json]`。
   与 `set-branch/set-scope/set-meta` 同族：按任务引用解析、纯本地写文件（不走守护进程 RPC）、
   不依赖会话身份。**不新增其他命令**，`finish` 行为零变化——仅把帮助文案
   「完成当前活跃任务」改为如实描述（清除本会话的任务绑定，不改状态）。
2. **取值白名单**：status 仅接受 `planning / in_progress / completed / done`；其余报 UsageError
   （退出码 2）并在错误里列出全部可用值（§14.2 一次报错即可自我纠错）。
   **不做状态转移图校验**——终态可设回 `in_progress`，可逆优先。
3. **备注追加**：`--note` 追加进 task.json 的 `notes` 字段，绝不覆盖已有内容；
   字段非空时换行接续，每条形如 `- [YYYY-MM-DD] <text>`。`--note` 可随任意状态值使用。
   不做 note-only 专用命令。
4. **终态即解绑**：status ∈ {`done`, `completed`} 时解除所有指向该任务的会话指针
   （与 archive 的 `ClearTaskFromSessions` 同一行为）；写入非终态不改动指针
   （已解绑的不自动恢复，重新 `task start`）。
5. **完成日期跟随状态**：写 `done`/`completed` → `completedAt=今天`；
   写 `planning`/`in_progress` → `completedAt` 置空（保证可逆，不留脏日期）。
6. **start 行为不变**：`task start` 对非 `planning` 状态不改写 status（与上游一致）。
   终态任务重启的路径是 `set-status <task> in_progress` + `task start`，写进 §15。
7. **规格先行**：先在 `docs/需求规格.md` 追加 §15（命令面、白名单、追加规则、解绑规则、
   与 finish/archive 的分工），再改代码；§N 只追加、不重排，§1–§14 编号不动。
8. **帮助与自发现**：`taskSubcommands`、`taskHelp` 同步加入 `set-status`（含参数形态与示例），
   使 §14.2 两条契约继续成立。
9. **读侧兼容不变**：task.json 仍读兼容任意 status 字符串（§4.2 原文不动），白名单只约束写入口。
10. **输出对齐同族**：人读输出 `✓ status = <status>` 形态（追加一行解绑提示，仅在真有指针被清时）；
    `--json` 输出 `{status, completedAt, clearedPointers, notes, warnings}`（同族的 `set-*`
    解析了 `--json` 却不生效，本命令按契约真正输出）。

## Acceptance Criteria

- [ ] `docs/需求规格.md` 新增 §15，§1–§14 编号未重排；`specrune specs --check` 保持 0 悬空
- [ ] `specrune task set-status <task> done --note "为啥"` 一次执行完成三件事：
      status=done、completedAt=今天、notes 追加一行（原内容未被覆盖）
- [ ] 该命令执行后，指向此任务的会话指针被清除；`specrune task current` 对绑定会话返回 (无)
- [ ] `specrune task set-status <task> in_progress` 复原 status 并清空 completedAt（可逆性用例）
- [ ] 非法取值（如 `donee`）与缺 status 参数均报退出码 2，错误文本含全部四个可用值
- [ ] 连续两次 `--note` 后 `notes` 含两行且首条原文完好
- [ ] 无会话身份（缺 context-key）时 set-status 照常成功——按任务引用写，与身份无关
- [ ] `specrune task finish` 帮助文案不再声称「完成当前活跃任务」，且实测 finish 仍不改 status（行为零变化）
- [ ] `specrune task help` 输出含 `set-status` 及参数形态；未知子命令报错含 `set-status`
      （help_test / parity_test 全绿）
- [ ] `cd core && go test ./...` 全绿，含新增用例：终态解绑、completedAt 可逆、白名单报错、notes 追加
- [ ] 存量任务未受影响：`specrune task list --all` 输出与改动前一致

## Notes

- 四条决策由 Jia Sui 于 2026-09-26 逐题裁决：命令面=新增 set-status（不做 finish 扩展、不做 note 独立命令）、
  取值=四值白名单、备注=set-status 附带追加、终态=即解绑。
- 关联线索：09-26 幻觉命令 `task record --status done --note`（见 §14.1 背景）；本任务是它的真实需求登记。
