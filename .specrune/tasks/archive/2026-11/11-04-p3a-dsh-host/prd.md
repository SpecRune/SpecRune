# P3a specrune-dsh-host 宿主桥包与安装器

## Goal

从 PR #84 分支提取 DSH 宿主桥资产，落成独立 npm 包 `specrune-dsh-host`，提供中立目录、profile 受管块与 pnpm link 的全局安装器。面板与 Go 下线分别留给 P3b / P3c。

## Confirmed Facts

- 素材在 `pr84-review`：`core/internal/specrune/dshplatform/{package.json,plugin.js,locate.js,panel_follow.js,locale/*}`；profile/link/health 的 Go 逻辑在 `dshplatform_install.go`、`dshplatform_extra.go`、`dshplatform_link.go`、`dshplatform_health.go`。
- DSH home 默认 `~/.dsh`，`DSH_HOME` 覆盖；profile 默认 `desktop`，`DSH_PROFILE` 覆盖。
- profile 受管块标记：`# --- specrune managed（删除下面这条 insert 即可卸载）---` / `# --- end specrune managed ---`。
- 块内挂 `specrune-dsh-host`、三个 subagent（provider `specrune-<role>`）与（P3b 的）`specrune-panel`。
- `plugin.js` 相对导入 `./locate.js` / `./panel_follow.js`，必须与它同目录落盘；角色正文从同目录 `agents/specrune-<role>.md` 读取，中立目录必须包含 `agents/`。
- 裸包名需要 pnpm 把包链进 profile 的 `node_modules`；市场实装（实体目录）时跳过 link，避免覆盖 npm 依赖树。
- P0 已冻结 `protocol: 1`；P1/P2 已建立 `plugins/` 布局与安装器模式。

## Requirements

1. 新建 `plugins/dsh/`：`package.json`（`specrune-dsh-host`）、`plugin.js`、`locate.js`、`panel_follow.js`、`locale/`、`agents/specrune-{implement,check,research}.md`、`bin/specrune-dsh.mjs`。
2. 安装器：`install` / `uninstall` / `status`，支持 `--home`、`--profile`、`--dry-run`、`--force`。写 `<home>/specrune/`，splice profile 受管块，跑 `pnpm add` link；状态文件记录 `{protocol, version, home, profile, files}`。
3. profile 块：精确标记、幂等整体替换、块外内容一字不动、缺文件时建目录与默认头；只有首/尾标记的残块报错不写。
4. 卸载：擦块、删中立文件与状态、`pnpm remove`；市场实装或实体目录时保守跳过并告警。
5. 测试：Node e2e 用临时 home/profile 与假 pnpm；覆盖安装、重复安装幂等、块外内容保留、卸载、残块、pnpm 缺失。

## 验收标准

- [ ] `plugins/dsh` 包可独立安装；`install` 写中立目录六件套（含 `agents/`）与 profile 块。
- [ ] 重复 `install` 幂等；块外用户内容一字不动；残块报错且不写盘。
- [ ] `pnpm` 缺失或失败时给出可执行错误；市场实装时跳过 link 并告警。
- [ ] `uninstall` 擦块并清掉中立目录，保留 profile 其它内容。
- [ ] Node e2e 与 `task plugins:test` 全绿；`go build/vet/test` 不受影响。

## 交付物

- `plugins/dsh` 宿主桥包
- profile 安装器
- Node e2e

## Out of Scope

- 不迁移面板（P3b）。
- 不删除 Go 资产、不改 `init --dsh`（P3c）。
- 不改 `plugin.js` 的注入逻辑，只搬位置与安装方式。

## Open Questions

- 无。素材来源已裁决；其余继承父任务。
