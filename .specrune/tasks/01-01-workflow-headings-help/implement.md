# 实施与验证

- [x] 核实工作树、任务和基线。用临时文件及 Go 用例复现标题跨步、BOM 首步漏识和帮助未列 sync，保留原断言中其他分隔边界的覆盖。
- [x] 在 `core/internal/specrune/workflow.go` 共享读取逻辑，在 `core/internal/cli/workflow.go` 统一展示两个子命令。同步 CLI 约定，不动同步写入与其他命令。
- [x] 检查三种帮助令牌、模板选项、sync 独立帮助、命名为 help 的目录、只读与退出码。核对 BOM、正文字符、CRLF、不同标题与分隔线、重号、无效编码和修订值。
- [x] 从 core 运行 `go test -count=1 -run 'TestWorkflow|Test.*Help' ./internal/specrune ./internal/cli`，从独立项目核对实际命令与原件。独立复审后运行规范检查、`go vet ./...`、构建和 `task pr`。归档时保留修复前后的证据。出现兼容性偏差时只撤销本项差异。
