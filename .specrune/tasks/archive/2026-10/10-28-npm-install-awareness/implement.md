# 实施计划：npm 安装形态识别

## 步骤

1. 新增 `core/internal/trellis/installchannel.go` 与测试。
2. 改 `core/internal/cli/upgrade.go`：`upgradeDeps.installChannel` + `runUpgrade` 守卫；补测试。
3. 改 `core/internal/cli/misc.go` 的 `cmdInit`：`_npx` 守卫；补谓词测试。
4. 改 `core/internal/trellis/doctor.go` 与 `core/internal/cli/doctor.go`：渠道字段与输出；补测试。
5. 改 `ocplatform/plugin.ts` 与 `piplatform/extension.ts`：定位、`.cmd` 启动、进程树终止；补源码断言。
6. 跑 Go 测试与 TS 相关 e2e。

## 验证

```bash
cd core
go test ./internal/trellis/ ./internal/cli/ ./internal/trellis/ocplatform/ ./internal/trellis/piplatform/
go test ./...
task lint
```

## 风险文件

- `core/internal/cli/upgrade.go`：失败安全，守卫必须在联网前。
- 两个 TS 插件：per-call 生命周期与帧协议不能动；只改定位与终止。
- `doctor` JSON：新增字段，不删旧字段。
