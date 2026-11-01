# 真实宿主验证矩阵：实施计划

## 开始前检查

1. 运行现有 Pi、OpenCode、bridge parity e2e，记录 Node 版本、平台和 skip 原因。
2. 阅读 DSH 插件入口、安装资产和环境变量表，确定真实宿主事件入口是否可在当前环境表达。
3. 盘点现有 harness 的断言下限、假桥边界、PATH/SPECRUNE_BIN 隔离和临时家目录隔离。

## 实施步骤

1. 定义统一矩阵结果结构和场景命名，先接入已有 Pi/OpenCode 测试结果。
2. 为 Pi/OpenCode 补齐缺失的 no-task、active-task、identity/ticket、degradation 观察点，不复制两套业务逻辑。
3. 为 DSH 选择真实 host-e2e 或 adapter-e2e 路径；若环境不可表达，增加显式 skip 和替代证据说明。
4. 统一失败诊断，确保缺少 Node、宿主、二进制或配置时不会退 0 伪装通过。
5. 增加矩阵断言下限和真实缺陷反例，防止删除场景后测试仍绿。
6. 更新测试规范/任务记录，标明每个宿主当前证据等级和已知盲区。

## 验证命令

- `cd core; go test ./internal/trellis/piplatform ./internal/trellis/ocplatform ./internal/cli -count=1`
- `cd core; go test ./internal/trellis/... ./internal/cli/... -count=1`
- `cd core; go vet ./internal/trellis/... ./internal/cli/...`
- `specrune specs --check --verbose`
- 在可用环境运行 Node >=22.6 的 Pi/OpenCode/DSH smoke，并保存矩阵结果。

## 风险与回滚点

- 风险：把 adapter-e2e 或 static 误标为 host-e2e。
- 风险：为了让 CI 绿而把宿主缺失改成静默 skip。
- 风险：DSH_HOME、HOME 或 SPECRUNE_REPO 泄漏导致真实用户数据被修改。
- 风险：复用现有 POSIX 假 CLI 时误以为 Windows 已覆盖。
- 回滚点：先回滚矩阵胶水和 DSH 新测试，保留既有 Pi/OpenCode e2e；任何降级必须保留报告中的 skip 原因。
