# P5 CLI 收敛与弃用窗口收尾

## Goal

把平台安装层从 CLI 中彻底移除：CLI 只保留平台无关的后端与项目核心，`init` 只建 `.specrune/` 与 `.agents/skills`，`update`/`uninstall`/`prune` 只处理核心资产。

## Confirmed Facts

- 五个宿主的安装器已迁到 `plugins/`：opencode、pi、dsh（宿主桥 + 面板）、claude、codex。
- 当前 Go 侧仍有：`platform_registry.go`、五个 `*_platform_install.go`、五个 `*platform/` 资产目录、`PlatformTemplates` / `PlatformOfTemplate` / `StructuredFileSpec` / `HomeManagedFiles` 及平台擦除分支。
- `init` 仍有 `--pi/--opencode/--claude/--codex/--dsh`、`--platform` 与交互勾选框；opencode/pi/dsh/claude/codex 的旗标已退化为弃用提示，但注册表与安装面仍在。
- `platforms` 命令当前从注册表列安装器；应改为只报告运行时探测到的宿主（`DetectPlatform` / `platformProjectEnv`）。
- 运行时身份（`DetectPlatform` / `ResolveSession` / `platformFromContextKey`）不属于安装层，必须保留。
- 旧项目的项目级文件清理目前由 `doctor_*legacy.go` 承担；P5 是弃用窗口收尾，插件安装器负责新装，旧文件清理随平台资产一起下线。
- P0 已冻结 `protocol: 1`；P1–P4 的 Node 测试与安装器已就位。

## Requirements

1. 删除平台安装层：`platform_registry.go`、五个 `*_platform_install.go`、五个 `*platform/` 资产目录，以及只服务它们的测试。
2. `init` 只建核心：移除全部平台旗标、`--platform` 与交互平台勾选框；`InitProject` 不再接收/安装平台适配，仍落 `.agents/skills`。
3. `platforms` 命令改为只报告运行时探测到的宿主（`DetectPlatform`），不再列安装器或安装状态。
4. `update` / `uninstall` / `prune` 只处理核心资产：删除 `PlatformTemplates`、`PlatformOfTemplate`、`StructuredFileSpec`、`HomeManagedFiles`、平台目录/模板/擦除分支；`.specrune/` 与 `.agents/skills` 的行为不变。
5. 删除平台 legacy 检测与基准：`doctor_*legacy.go`、`plugins/*/legacy`（Pi 冻结扩展）与相关测试；插件安装器负责新装，旧项目文件按弃用窗口结束处理（如仍有提示，改为手工清理指引）。
6. 更新规范：`platform-registry.md` 退休或重写为「平台已迁到 plugins」；`architecture.md`、`scope.md`、`cli-commands.md`、`cli-contract.md`、`subagents.md`、`npm-distribution.md` 中平台安装描述同步。
7. 全量回归：`go build ./... && go vet ./... && gofmt -l . && go test ./... -count=1`；`task plugins:test` 全绿；无死代码/未使用导入。

## 验收标准

- [ ] `specrune init` 只建 `.specrune/` 与 `.agents/skills`；帮助里不再有平台旗标/`--platform`/平台勾选。
- [ ] 平台注册表、五个 adapter、五个资产目录与安装测试全部删除；`go build` 无残留引用。
- [ ] `update`/`uninstall`/`prune` 只处理核心资产，不再有平台模板/擦除/家目录受管分支。
- [ ] 运行时身份与 `platforms` 命令仍可用，后者只报告检测到的宿主。
- [ ] 规范同步；`go test ./...` 与 `task plugins:test` 全绿。

## 交付物

- 平台安装层删除
- `init` / `platforms` / 生命周期收敛
- 规范与测试更新

## Out of Scope

- 不改 `plugins/` 下五个安装器的行为。
- 不改 `.specrune/` 磁盘格式与运行时身份探测。
- 不做插件市场或自动更新。

## Open Questions

- 无。继承父任务 Q1–Q6 与各阶段裁决。
