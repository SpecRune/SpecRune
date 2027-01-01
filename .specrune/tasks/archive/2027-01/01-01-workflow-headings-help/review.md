# 独立复审记录

## Findings

无。

## Rounds

### Round 1 — 2027-01-01
Diff: 3f21ea2e → 3c004054
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Reopened: none
Verified: none

- 独立检查者核对五个变更文件。单步和清单共享标题和切段判据，仅忽略开头的一个 BOM，修订仍取原始字节。`core/internal/specrune/workflow_project_source_test.go:79–117` 覆盖正文 BOM、CRLF 和原有分隔边界。
- `core/internal/cli/workflow.go:43–54` 并列展示 describe 和 sync，先于项目定位返回。`core/internal/cli/workflow_describe_test.go:16–144` 覆盖三个帮助令牌、模板选项、独立同步帮助、名为 help 的目录、目录指纹、原文修订、双 BOM、重号及无效编码。命令约定已同步。
- 检查者隔离用户目录并清除会话覆盖后，在 core 运行 `go test -count=1 -run 'TestWorkflow|Test.*Help|TestStdlibFlagCommandsPositionalArgs' ./internal/specrune ./internal/cli`，两包通过。格式和差异检查通过。未改动文件或索引。
- 协调会话确认暂存树、工作区与任务材料未变，对比基线与修复版的独立 CLI 读取、帮助和错误结果。清单与单步读取的长期约定已写入现有 `workflow-command-contract`，无其他待提升决定。
