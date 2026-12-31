# 工作流标题和帮助的现有行为

- 状态 VERIFIED
- 基线 3f21ea2e26f8309e349d23021a6c3a841a21aa1d
- 来源 [上游评审](https://github.com/SpecRune/SpecRune/pull/236#pullrequestreview-6570772403)、所列源码和真实 CLI
- 核实方式 协调会话复核。研究会话所在的外层工作树没有本任务绑定，因此按规则停止，未提供结论。

`core/internal/specrune/workflow.go:23,151–197` 的步骤标题允许空白，切段按字面前缀或分隔线判断。修订取自完整原文。单步只匹配第一个编号，清单对重号报错。单步旧断言在 `core/internal/specrune/workflow_project_source_test.go:79–99`。

将 1.0、2.0 两步写入临时下游项目。普通空格、首行留空、CRLF 和带 BOM 的独立文档标题都能读取两步。第二个标题井号后跟制表符时能找到两步，但 1.0 还包含 2.0。首行是带 BOM 的 1.0 标题时只能找到 2.0。旧版单步、#236 单步和清单行为相符。

`core/internal/cli/workflow.go:25–49,143–151,178–188` 在工作流组帮助之后追加 describe，sync 有自己的选项。实测组帮助未列出 sync。`core/internal/cli/cli.go:535–563` 中裸 help 重建选项清单，-h 与 --help 使用标准库输出。两条路径都先于项目定位。`core/internal/cli/workflow_describe_test.go:101–125` 要求 describe 沿用组帮助、名为 help 的目录仍是数据。`core/internal/cli/workflow_sync_test.go:34–46` 要求同步帮助列出检查参数。
