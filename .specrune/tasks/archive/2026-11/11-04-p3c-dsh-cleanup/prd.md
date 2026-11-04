# P3c DSH Go 资产下线与 init 弃用

## Goal

移除 CLI 里的 DSH 安装路径，`specrune init --dsh` 只打印插件安装指引；保留一个窗口的旧 profile / 中立目录 / 项目 `.dsh` 卸载清理。

## Confirmed Facts

- 当前 Go 侧 DSH 安装：`dshplatform_install.go` 的 `InstallDshPlatform` 写中立目录（`<DSH_HOME>/specrune`）与 profile 受管块，并处理项目内旧 `.dsh` 迁移。
- `dshplatform/` 资产包（plugin.js、agents、embed）同时供 `dshPlatform.Templates()` 做存量清单认领。
- `HomeManagedFiles` / `ScrubDshProfile` / `DshProfilePath` / `dshNeutralDir` 是 `uninstall` 清理旧安装的通道。
- P3a/P3b 已交付 `plugins/dsh`（`specrune-dsh-host` + `specrune-panel`），新安装走 `npx specrune-dsh install`。
- `--opencode` / `--pi` 已有弃用模式：只打印指引、退出 2、不写盘。

## Requirements

1. `init --dsh` 与 `--platform dsh`：只打印 `npx specrune-dsh install` 指引并退出 2，不写任何文件。
2. 删除安装专用实现：`InstallDshPlatform`、`dshNeutralFiles`、`upsertDshProfileBlock`、`DshManagedBlock`、`spliceDshBlock`、默认头等；`dshPlatform.Install` 返回弃用错误。
3. 保留旧卸载清理一个窗口：`Templates`、`HomeManagedFiles`、`ScrubDshProfile`、`DshProfilePath`、`dshNeutralDir` 不删；`uninstall` 仍能清理旧 profile 块、中立目录与项目 `.dsh` 清单。
4. 更新帮助、测试与 `.specrune/spec/backend/platform-registry.md` 的 DSH 节：安装归 `plugins/dsh`，CLI 只做弃用提示与存量清理。
5. 新安装路径由 `specrune-dsh` 安装器承担；CLI 不再产生任何 DSH 文件。

## 验收标准

- [ ] `init --dsh` / `--platform dsh` 只打印指引、退出 2、磁盘零改动。
- [ ] DSH 的中立目录/profile 写入代码与安装测试已删除；`dshPlatform.Install` 返回弃用错误。
- [ ] `uninstall` 仍能擦除旧 profile 块、中立目录与项目 `.dsh` 清单（一个窗口）。
- [ ] 帮助、`platform-registry.md` 与测试与新行为一致。
- [ ] `go build ./... && go vet ./... && go test ./...` 全绿。

## 交付物

- DSH 安装路径下线
- `init --dsh` 弃用与测试
- 规范与帮助更新

## Out of Scope

- 不删除平台注册表本身（P5）。
- 不删除 `plugins/dsh` 包。
- 不改 `dshPlatform.Templates` / `HomeManagedFiles` 的存量清理语义。

## Open Questions

- 无。继承父任务。
