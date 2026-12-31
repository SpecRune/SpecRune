# 工作流标题与帮助验收

复验基线为 #236 合并提交 `3f21ea2e`，候选代码树为 `3c004054`。在 macOS arm64 的隔离目录中构建候选 CLI，使用临时下游项目。基线 CLI 已核对 core 源码与合并版本相同。

## 先验证能发现缺陷

新增 Go 断言在修复前失败。使用相同的最终测试文件和原版两份生产文件再跑一次，仍能复现下列问题。

- `TestWorkflowStepBoundaries`、`TestWorkflowStepHeadings` 检出制表符等已识别标题跨入上一步。以空格分隔的普通标题通过。
- `TestWorkflowDescribeJSON` 的首步带 UTF-8 BOM 时只得到第二步。`TestWorkflowDescribeErrors` 的首行与后文重号时竟然成功并输出 209 字节。
- `TestWorkflowDescribeGroupHelp` 检出同步命令缺失，读取命令与选项缩进不一致。

修复后从 core 运行 `go test -count=1 -run 'TestWorkflow|Test.*Help' ./internal/specrune ./internal/cli`，两包均通过。

## 真实 CLI

| 操作 | 结果 |
| --- | --- |
| 18 组工作流输入 | 修复前 12 组符合预期，修复后 18 组全部通过。原来的六组失败分别为制表符、制表符与 BOM 及 CRLF 组合、首行 BOM、混排空白、制表符标题无末尾换行、首行 BOM 重号 |
| 单步与清单 | 逐项比较标题、正文和原始换行。正文中的 U+FEFF 保留。只移除解析视图最开头的一个 BOM，不会把第二个 BOM 或非首行的同一字符也移除 |
| 文件与错误 | 每次描述的 revision 均与文件原始字节的 SHA-256 一致。损坏编码、重号不返回部分 JSON。检查项目目录条目、文件身份、权限、大小、修改时间和内容，未改动项目 |
| 帮助 | `help`、`-h`、`--help` 在组帮助和 describe 中一致，含两项子命令及模板选项。sync 自己的帮助仍显示检查和预览参数。帮助不写文件 |
| 常规兼容 | 默认 14 步、TDD 12 步、自定义 3 步的指南均与原有单步语义一致。从根、子目录、指定路径、环境变量读取均通过。另测空文档、长指南、缺文件和非法参数 |

## 与后续进度接口配合

仅在临时副本把这五个文件的差异叠加到 #237 的 `b6ee4f2c`，未改动其分支。工作流文件首行带 BOM、第二个标题使用制表符，并使用 CRLF。原版清单仅有 2.0。修复后两个步骤都可读，预览没有回执。逐步查看后通过实际 `workflow.read` 帧读回两条指南访问，编号和修订均与清单匹配。只去掉文件开头的 BOM，步骤内容一致，空增量能看到新修订。引入重复编号后，清单报错，单步查询不产生误导性的访问记录。合成版本另跑两包工作流、步骤、回执和进度定向测试均通过。

## 仓库检查

`specrune specs --check`、差异校验、`gofmt -l`、`go vet ./...`、`task build` 和 `task pr` 通过。完整 Go 测试通过，五组 Node 测试共 461 项通过，零跳过。

首次执行 `task pr` 时，上游原有的 `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 在 200 毫秒内少记录一次模拟调用。保留首次失败记录，按相同代码、相同顺序（Go shuffle 9）、相同并发和原时限重跑。CLI 整包在 104.669 秒通过。本次未改动该测试与升级行为。
