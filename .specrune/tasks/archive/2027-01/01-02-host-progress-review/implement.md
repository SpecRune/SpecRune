# 实施顺序
1. 核对 #242 基线，隔离 HOME 与工具环境。用旧代码、临时占用注入和可控的宿主事件顺序记录失败条件。
2. 将桥测试的最终目录清理与场景内标记恢复分开。验证 Pi 派发、失败、取消、普通工具结果。
3. 验证 OpenCode 中断和同会话恢复、DSH 消息交叠。按确认范围修复实证问题，覆盖反例和旧事件。
4. 在 core 运行 go test ./internal/cli -run 'TestInjectionBridgeParityE2E/(pi|oc)/(e2e|receipts)'，重复 receipts，执行 DSH、插件镜像与 task pr。无 Windows 主机时记录平台缺口。固定差异独立复审，按授权交付。
