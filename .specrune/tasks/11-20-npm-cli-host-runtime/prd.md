# 宿主运行时定位链改造

## Goal

四份运行时定位实现（pi / opencode / dsh locate.js / dsh panel）统一为
"全局 CLI 优先 → 平台包兜底 → PATH 兜底"，与安装器写入的路径一致。

## Confirmed Facts

- `plugins/pi/src/extension.ts:229-237`：`SPECRUNE_BIN` → 注入的平台二进制 → 状态 `cliPath` →
  平台包向上查找 → PATH。`findOnPath`（`:156-170`）读 `process.env["PATH"] ?? process.env["Path"]`，
  Windows 试 `specrune.exe` 再 `specrune.cmd`，`.cmd` 经 `cmd /d /s /c`。
- `plugins/opencode/src/plugin.ts:145-154`：同序，`findOnPath` 在 `:37-50`。
- `plugins/dsh/locate.js:1-79`：五档，`SPECRUNE_BIN_APP`（仅壳）→ `SPECRUNE_BIN` →
  同目录 `bin/` → npm 平台包（纯 fs，因 Electron `createRequire` 抛 `Invalid URL`）→
  `$DSH_HOME/specrune/bin` → PATH 裸名。
- `plugins/dsh/panel/lib/index.js:38-105`：同一契约的第四份副本，另有 `resolveExecutable` 工具。
- 平台包名表在这四份文件里各有一份镜像（注释都指向 `npm/cli/lib/launcher.js` 的 `TARGETS`）。

## Requirements

1. 四份实现统一顺序：`SPECRUNE_BIN_APP`（仅 DSH 壳）→ `SPECRUNE_BIN` →
   注入路径 / 状态 `cliPath` → 全局 CLI 探测（`findOnPath` + `npm prefix -g` 平台包路径）→
   平台包向上查找（保留兜底）→ PATH 裸名。
2. 运行时不做 npm 探测：只读安装期写进状态文件的绝对路径 / 注入路径；任一档命中即用，
   不 spawn npm（每轮 hook 都是新进程，spawn npm 会加了 200–500ms）。
3. 保留平台包兜底，注释标明"迁移期保留，下个大版本删"，避免后人误删后又误判为可删。
4. 四份实现的平台包表改为从单一来源取：JS 运行时无法 import `npm/cli`（不在包内），
   因此在插件包内新增 `lib/platforms.mjs`（stage 复制或手写镜像），四份都从它导入。
5. DSH 的 `createRequire` 限制不变：仍走纯 fs 查找，不引入 `createRequire`。

## Acceptance Criteria

- [ ] 全局 CLI 存在时，四份实现都返回它的绝对路径，且不再命中平台包。
- [ ] 全局 CLI 不存在、平台包存在时，四份实现回退到平台包（兜底仍有效）。
- [ ] 两者都不存在时返回 PATH 裸名，Windows 上 `.cmd` 经 `cmd /d /s /c` 启动。
- [ ] 平台包映射表只有一处定义，四份实现都从它导入；`plugins/*/test` 有断言守住一致性。
- [ ] `plugins/pi`、`plugins/opencode`、`plugins/dsh` 的 `node --test` 全绿。

## Out of Scope

- 不改安装器与 Go 侧。
- 不删平台包兜底（下个大版本再做）。

## Open Questions

（无）
