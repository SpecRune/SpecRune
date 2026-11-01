# 实施清单：加速 Go 短测试路径

## 顺序

1. 创建独立分支并确认工作区只包含本任务产物。
2. 为已确认的重型测试增加 `testing.Short()` 跳过点，保持完整模式代码路径不变。
3. 更新测试运行说明，给出短测和完整测试命令。
4. 运行 `go fix ./...`、`task lint`。
5. 运行 `go test ./... -short -count=1`，确认短测完成且重型测试被跳过。
6. 运行 `go test ./... -count=1`，确认完整测试通过。
7. 提交、推送并创建新 PR，说明测试边界与验证结果。

## 风险文件

- `core/internal/cli/bridge_parity_e2e_test.go`
- `core/internal/trellis/ocplatform/plugin_e2e_test.go`
- `core/internal/trellis/piplatform/extension_e2e_test.go`
- `core/internal/trellis/git_waitdelay_test.go`
- 测试运行说明文件（按仓库现有文档位置选择）

## 验证重点

- skip 只在 `testing.Short()` 为真时发生。
- 完整模式下每个原有测试仍被发现并执行。
- 不修改测试场景、断言、超时常量或产品代码。
