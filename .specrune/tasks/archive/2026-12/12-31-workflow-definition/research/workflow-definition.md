# 现有工作流的读取边界

- 状态 VERIFIED
- 基线 dfe9e80a571a59430eed7842941734589df118e9
- 来源 见下方生产代码与自动化测试
- 核实方式 协调会话直接复核源码。外层工作树的研究会话没有本任务绑定，未提供调查结论。

`core/internal/specrune/workflow.go:98-105` 从项目读取文档。第 139 至 167 行以步骤编号取首个匹配标题和正文，按下一个标题或分隔线终止。单步 API 没有列举步骤的返回值。

`core/internal/cli/workflow.go:24-55` 区分同步与模板操作，裸命令可交互。旧版忽略一些位置参数。脚本必须校验退出码和 JSON 结构，退出码零不足以声明支持新能力。

`core/internal/cli/cli.go:278` 列出同步命令。`core/internal/cli/json_style_test.go:565,639,676` 和 `core/internal/cli/help_test.go:345` 分别校验 JSON 分支与帮助短路。
