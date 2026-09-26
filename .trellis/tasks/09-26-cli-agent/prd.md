# 优化 CLI 帮助信息以提高 agent 命中

## Goal

本工具的主要调用者是 agent（需求规格 §14.1），agent 靠读帮助 + 试错来选命令。
现状的帮助信息有多处「盲区」：agent 从根帮助出发时**看不到**两个真实存在的命令、
一半的多子命令组**没有帮助路径**、`--help` 在个别命令上会**误触发执行**。
本任务把这些盲区补齐，并给根帮助加「意图 → 命令」路由段，让 agent 首击命中率提高。

## 已确认事实（2026-09-26 实测 + 代码核对）

| # | 现状 | 证据 |
|---|------|------|
| 1 | 根帮助完全缺失 `platforms`（列出已装配平台）和 `workflow`（工作流模板切换）两个命令 | cli.go switch 有分支，printHelp 文本无条目 |
| 2 | 根帮助 task 组漏 `set-base-branch`（只有 set-branch） | task.go taskSubcommands vs printHelp |
| 3 | `snapshot` / `repo` / `subagent` 是多子命令组，但 `--help` 报「未知的 X 子命令」（exit 2） | 实测 snapshot/repo/subagent --help |
| 4 | `context --help` 把 --help 当参数吞掉，**直接执行命令**输出上下文 | 实测 |
| 5 | `session --help` 打印用法但走 UsageError 通道（exit 2） | 实测 |
| 6 | 根帮助只列语法形态，没有「我想做 X → 用哪个命令」的意图路由 | printHelp 文本 |
| 7 | 根级别名（tasks→task list、spec→specs、snapshots→snapshot）未文档化 | cli.go switch |
| 8 | 根帮助内容无测试锁死（组帮助有一致性测试，根帮助没有） | help_test.go 只覆盖三组 |
| 9 | §14.2 契约枚举只写了 task/daemon/mem 三组，与「每个多子命令组」的措辞不符 | 需求规格 §14.2 |

## Requirements

1. **改规格先行**（仓库约定：改行为先改规格）：
   - §14.2 契约从枚举三组改为覆盖全部多子命令组（含 snapshot / repo / subagent）。
   - §14 新增条目：根帮助必须覆盖全部根命令与根级别名；组级 `--help` 不得触发执行；
     根帮助含意图路由段。§14.3 非目标保持不变（不做近似建议、不做逐子命令帮助）。
2. **组帮助路径统一**：snapshot / repo / subagent 补 `help` / `-h` / `--help`（打印该组
   用法到 stdout、exit 0），沿用 task/daemon/mem 既有惯例；`context` 对 `--help` 不再
   执行而是打印用法；`session` 裸调用/--help 的帮助路径退出码与组帮助对齐（exit 0）。
3. **根帮助补全**：补 `platforms`、`workflow`、`task set-base-branch`；文档化根级别名。
4. **根帮助加意图路由段**：常见意图 → 命令的速查（如「记录本轮会话 → session record」、
   「查历史会话 → mem search」、「看当前任务 → task current」），放在用法之后、分组清单之前。
5. **测试锁死**：根帮助一致性测试（覆盖全部根命令名，清单驱动防漂移）；snapshot/repo/
   subagent 纳入 helpGroups 一致性测试。

## Acceptance Criteria

- [ ] `specrune --help` 输出包含全部根命令：init/context/inject/packages/specs/task/
      session/mem/daemon/console/repo/snapshot/subagent/update/uninstall/ablate/restore/
      platforms/workflow/version/help，以及别名说明（tasks/spec/snapshots）。
- [ ] `specrune --help` 含意图路由段，每条映射指向真实命令。
- [ ] `specrune snapshot|repo|subagent --help`（及 help/-h）打印该组用法、exit 0；
      输出覆盖各自子命令清单。
- [ ] `specrune context --help` 打印用法而非执行上下文编译/输出。
- [ ] 未知根命令 / 未知组内子命令的报错行为不变（全量清单，exit 2，符合 §14）。
- [ ] `go test ./...`（core/ 下）全绿；`specs --check` 通过。
- [ ] 全部实现在新 worktree 的分支上完成，主工作区不动。

## Out of Scope

- 「你是不是想要 X」近似建议（§14.3 已明确非目标，维持）。
- 逐子命令帮助（如 `task create --help`；§14.3 非目标，维持）。
- 根帮助全量重写 / 抽公共帮助数据结构——保持「详细文本与顶层汇总并存」先例。
- `--json` 机器可读帮助（无消费方，YAGNI）。

## Notes

- 全部工作在新 worktree（分支基于 master）进行；任务生命周期也在 worktree 内走完，
  最后整体合回。
