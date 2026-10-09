# task/daemon 子命令帮助与未知子命令清单

## Goal

agent 是本 CLI 的第一用户，靠「试一下 + 看报错」自我纠错。现状 `specrune task --help`
报「未知的 task 子命令: --help」，未知子命令报错也不给可用清单——agent 记错子命令名
（实例：凭空调用 `task record --status done --note`，实为 `session record` / `task
finish` / `task set-meta` 的记忆混合体）后没有自助发现路径。本任务把「用法可自发现」
变成四个命令组的硬契约。

## Requirements

- `task`、`daemon` 组与既有的 `channel`、`mem` 对齐：
  - `help` / `-h` / `--help` 位于子命令位时打印该组完整用法到 stdout，退出码 0；
  - 未知子命令的报错（UsageError，退出码 2）附该组完整子命令清单；
  - 裸调用组名行为不变（usagef 列清单，退出码 2）。
- 帮助文本必须覆盖子命令清单全部条目，一致性由测试锁死（清单加项漏改帮助 → 测试红）。
- 行为契约进需求规格 §14（规格先行，编号只追加）。

## Acceptance Criteria

- [ ] `specrune task help|–h|--help`、`specrune daemon help|-h|--help` 退出码 0，输出含各自清单全部子命令
- [ ] `specrune task record` 报错文本包含全部 task 子命令名；`daemon` 同理（用清单外的名字断言）
- [ ] 裸 `task` / `daemon` 仍为 UsageError 退出码 2
- [ ] channel / mem 帮助路径回归不破坏（同批纳入帮助一致性测试）
- [ ] `cd core && gofmt -l . && go vet ./... && go test ./... -count=1` 全绿

## Notes（变更边界）

- 预期改动：`core/internal/cli/task.go`（help 分支 + taskHelp + 未知报错带清单）、
  `core/internal/cli/daemon.go`（同构）、`core/internal/cli` 新增帮助一致性测试、
  `docs/需求规格.md`（追加 §14）。
- 明确不做：裸调用行为变更、did-you-mean 近似建议、逐子命令帮助、顶层 help 改动、
  mem/channel 行为变更（仅纳入测试）。
- 帮助文本与 printHelp 汇总段并存（channelHelp 先例），不抽公共文本。
