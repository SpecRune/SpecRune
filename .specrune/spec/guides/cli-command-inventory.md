# 命令清单（`internal/cli`）

> 命令全集、别名和子命令清单以生产源码中的分发表与 `core/internal/cli` 的 parity/help 测试为准，本文不复制清单。

## 命令面的清单是唯一来源 {#command-inventory}

根命令分发与各子命令清单是唯一权威；测试双向锁定分发与帮助清单，新增命令必须让源码、清单、帮助和测试同批一致。

验证：go test ./internal/cli（`TestDispatchCoversEveryRootCommand` 双向锁定）。

## 子命令分发的三条纪律 {#subcommand-dispatch}

1. 分发和未知子命令帮助读同一份生产清单，禁止另抄字面量；
2. 兼容别名放在清单外映射，不进入帮助清单；
3. 未知子命令返回 `*UsageError` 并列出全部合法名，让调用方一次纠错。裸调用默认行为按命令既有约定（有的补 list、有的打组帮助、有的保持用法错），不要强行统一。

验证：go test ./internal/cli（清单与未知子命令报错断言）。

## `--help` 覆盖面 {#help-coverage}

根命令和所有已知子命令必须支持 `help`、`-h`、`--help` 短路，返回组帮助并以 0 退出；`mem search help` 等位置的 `help` 是查询数据，`--` 后和选项取值中的帮助词也保持数据。短路必须早于任何副作用、早于仓库定位和必填参数校验，因此测试要检查磁盘指纹而不是只检查退出码；子命令打所属组帮助，不复制第二份文案。`hook-serve` 的帮助需说明它是宿主 popen 的 stdio IPC 子进程、无请求时零输出不是故障。

验证：go test ./internal/cli（`TestEveryCommandShortCircuitsHelp` 与 help 覆盖面断言）。

## 根帮助 {#root-help}

根帮助必须覆盖全部分发命令、别名及其目标，子命令组按前缀精确出现，常用意图速查位于分组清单之前；这些由调用解析与帮助测试锁定。`context --mode` 的合法值/报错从生产表投影，未知值在 `requireRepo` 前返回用法错 2；`context compile` 恒输出单行 JSON，预算诊断写 stderr，不扩展机器载荷、不改变退出码。

### `snapshot --full` 的声明面大于消费面

该旗标对全部 snapshot 子命令声明但只有 `show` 消费，`list`/`diff` 静默无效；记录在 req:core/cli-command-surface#open-questions，不在此裁决。

验证：go test ./internal/cli（`TestDispatchCoversEveryRootCommand`、`TestRootHelpCoversCommands`）。
