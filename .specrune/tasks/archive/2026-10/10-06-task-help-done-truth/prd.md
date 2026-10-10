# task help 的 done 与实现不一致

## Goal

`taskHelp` 把 `done` 列进可用状态、并演示 `specrune task set-status <ref> done`，而需求规格
§36 已把 `done` 移出写白名单——实测 `set-status done` 报退出码 2（§36：错误文本一次列出
全部四个可用值）。帮助文本说谎比不写更坏。本任务把帮助改成真话，并加断言锁住。

## 现状（本次复核）

`core/internal/cli/task.go` 的 `taskHelp` 有三处失真：

1. 词表行：`（planning / in_progress / completed / done / canceled）`——`done` 不在
   `taskStatusWhitelist`（同文件，§15.2 写入口唯一接受的四值）。
2. 解绑描述行：「`--note 追加一条备注；终态与 canceled 都会解绑会话」——§36 收窄后
   解绑条件是 `IsUnboundStatus`（仅 `canceled`），`completed` **不解绑**（`ops.go`
   SetTaskStatus：清指针走 `IsUnboundStatus`，注释引 §35）。
3. 示例行：`specrune task set-status 09-26-rate-limit done --note ...`——照抄即报错。

全 CLI 其余帮助面（cli.go / misc.go / session.go）无 `done` 字样，`task.go:499` 是局部
变量不是帮助文本。

## Requirements

1. 词表行改为写白名单四值：`planning / in_progress / completed / canceled`。
2. 解绑描述改为真话：只有 `canceled` 解除会话绑定（`completed` 不解绑）。
3. 示例改用 `completed`（与备注「已上线，回滚窗口结束」语义最贴）。
4. 新增守护断言（cli 包）：
   - 正向：`TaskStatusValues()` 的每个值都出现在 task help 文本里——白名单将来扩充时
     帮助必须跟上，断言从白名单派生、不硬编码四值；
   - 负向：`done` 一词（词边界匹配）不再出现在 task help 全文——它是历史撒谎词，
     显式黑名单。
5. 不改 `set-status` 的任何行为代码；错误路径已是代码驱动（`TaskStatusValues()`），
   无需动。

## Acceptance Criteria

- [x] `specrune task help`（及 `task help`）输出四值词表，全文无 `done`
- [x] 解绑描述与 `SetTaskStatus` 实际行为一致（仅 canceled 解绑）
- [x] 示例行可照抄执行成功
- [x] 守护断言存在且从 `TaskStatusValues()` 派生正向清单
- [x] 变异验证：往帮助词表行加回 `done` → 断言红在**断言**上；还原后绿
- [x] `cd core && go test ./... -count=1` 全绿，`golangci-lint run ./...` 0 issues

## 非目标

- 不动 `set-status` 行为、错误文案、退出码。
- 不清理其他命令的帮助文本（本任务只管 task help 的状态词表）。
