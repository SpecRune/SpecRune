# P3 specrune-dsh 宿主桥与面板迁出

## Goal

把 DSH 宿主桥与任务面板移出 Go 资产，改成独立分发的 npm 包；CLI 只保留一个弃用窗口的 `init --dsh` 提示与旧卸载清理。

## Confirmed Facts

- 素材来自 PR #84 的分支（`pr84-review`）：`dshplatform/` 下的 `package.json`、`plugin.js`、`locate.js`、`panel_follow.js`、`locale/`、`panel/`，以及 profile/link/health 的 Go 实现。
- 当前 `feature/platform-plugin-split` 分支只有旧的 `dshplatform/`（`plugin.js` + agents + embed）与 `dshplatform_install.go`；PR #84 的新增资产尚未合入。
- 2026-11-04 裁决：以 #84 分支为素材实现 P3，不把 4000 行面板与 link/health 过渡代码合进主线；#84 标记为 superseded。
- DSH 只有机器级 profile：`~/.dsh`（或 `DSH_HOME`）/ `profiles/<DSH_PROFILE 或 desktop>/cordis.patch.yml`。
- `plugin.js` 相对导入 `./locate.js` 与 `./panel_follow.js`，必须与它同目录落盘。
- profile 挂载用裸包名 `specrune-dsh-host` 与 `specrune-panel`，包经 pnpm 链进 profile 的 `node_modules`。
- P0 已冻结 `protocol: 1`；P1/P2 已建立 `plugins/` 布局与安装器模式。

## 拆分判定

父任务 + 三个有序子任务：

| 子任务 | 内容 | 依赖 |
|---|---|---|
| P3a `11-04-p3a-dsh-host` | 宿主桥包与安装器：中立目录、profile 块、pnpm link | 无 |
| P3b `11-04-p3b-dsh-panel` | 面板包：迁移、挂载、评审修复 | P3a |
| P3c `11-04-p3c-dsh-cleanup` | Go 资产下线、`init --dsh` 弃用、旧卸载清理 | P3a、P3b |

## Requirements

1. `plugins/dsh` 成为 DSH 宿主桥与面板的唯一源码；Go 侧不再 embed DSH 资产。
2. 安装器负责中立目录、profile 受管块、pnpm link 与卸载；项目内不写 DSH 文件。
3. 面板作为 `specrune-panel` 子包挂进 profile，并修掉评审发现的路径与参数校验问题。
4. `init --dsh` 只打印安装指引并退出 2；旧安装的 profile/中立目录仍能被 `uninstall` 清理一个窗口。
5. 每个子任务自带 Node e2e 与 Go 回归；全量 `go test ./...` 与 `task plugins:test` 绿。

## 验收标准

- [ ] DSH 插件与面板从 Go 资产移出，`plugins/dsh` 可独立安装。
- [ ] 新项目装完插件即可用，`init` 不再写 `~/.dsh` 或项目文件。
- [ ] 面板经 profile 正常挂载，评审发现的路径/参数问题已修。
- [ ] `init --dsh` 只打印指引；旧安装仍可卸载干净。
- [ ] 删除 DSH 的 Go embed/link/health 资产，CLI 不再携带 DSH JS。

## 交付物

- `plugins/dsh`（宿主桥 + 面板）
- DSH 安装器与 profile 挂载
- Go 资产下线与测试

## Out of Scope

- 不迁移 claude / codex（P4）。
- 不删除平台注册表本身（P5）。
- 不改 DSH 插件/面板的产品行为，只搬位置与安装方式。

## Open Questions

- 无。2026-11-04 已裁决素材来源；其余继承父任务 Q1–Q6。
