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
- 平台包名表在这四份文件里各有一份镜像，已改为指向 `npm/cli/lib/platforms.cjs`。
- 已落地（本切片）：`lib/platforms.cjs` 新增（`installer-core.mjs` import 它并 re-export，
  `npm/stage.mjs` 的 `copySharedLib` 复制 `installer-core.mjs` + `platforms.cjs`）；
  dsh `locate.js` 与面板新增状态档 `locateViaState()`（读 `<neutral>/specrune-install.json`
  的 `cliPath`，存在性校验后返回，绝不在运行期 spawn npm）；五个插件的 install 测试
  隔离副本改为同时补 `lib/platforms.cjs`（否则隔离包加载期 Err；只补 installer-core
  会让隔离副本在加载期直接抛 `ERR_MODULE_NOT_FOUND`）。

## Requirements

1. 顺序按宿主分工（`SPECRUNE_BIN_APP` 只在 DSH 壳里存在）：
   - pi / opencode：`SPECRUNE_BIN` → 安装器注入的 `__SPECRUNE_BUNDLED_BIN__` →
     状态 `cliPath` → 平台包向上查找 → PATH（`findOnPath`，win32 先 `.exe` 再 `.cmd`）。
   - dsh `locate.js` / dsh 面板：`SPECRUNE_BIN_APP` → `SPECRUNE_BIN` →
     状态 `cliPath`（`<neutral>/specrune-install.json`）→ 旧 `<neutral>/bin/` →
     平台包 → `$DSH_HOME/specrune/bin` → PATH（win32 先找 `specrune.exe` 再
     `specrune.cmd`，命中 shim 时经 `specruneSpawnPlan()` 包 `cmd.exe`；都没有才交裸名）。
2. 运行时不做 npm 探测：只读安装期写进状态文件的绝对路径 / 注入路径；任一档命中即用，
   不 spawn npm（每轮 hook 都是新进程，spawn 一次 npm 实测 200–500ms）。
3. 保留平台包兜底，注释标明"迁移期保留，下个大版本删"，避免后人误删后又误判为可删。
4. 平台表单一出处是 `npm/cli/lib/platforms.cjs`（`platformPackageName` / `cliBinaryName`）：
   `installer-core.mjs` 直接 `import "./platforms.cjs"`，stage 把它复制进每个插件包的 `lib/`。
   四份运行时**保持极小镜像**而不 import：`lib/` 只在 stage 出来的包里才存在，仓库内
   link 形态的扩展/插件是从源码目录加载的，硬 import 会让开发态直接加载失败。
   一致性由 `npm/stage.test.mjs` 对着 `launcher.TARGETS` 逐项对账（四处镜像 + 现算函数）。
5. DSH 的 `createRequire` 限制不变：仍走纯 fs 查找，不引入 `createRequire`。
6. 状态文件在仓库外可被手工改：只接受「绝对路径的字符串且指向存在的文件」这一种形状，
   其余落下一档；读前先卡体积上限（64KB），避免被写坏的巨型文件拖住宿主进程。
7. `.cmd` / `.bat` 不能直接交给 `spawn` / `execFile`（Node 抛 EINVAL）：DSH 宿主桥
   （`plugins/dsh/plugin.js` 的注入桥与 `runCliJson`）必须走 `specruneSpawnPlan()`，
   即 `cmd.exe /d /s /c "<命令>"` + `windowsVerbatimArguments`。面板侧不走裸
   child_process，它用 DSH 的 `subprocess` 服务（今天安装器 `.cmd` 就走这条路），
   不重复包装。

## Acceptance Criteria

- [ ] 全局 CLI 存在时，四份实现都返回它的绝对路径，且不再命中平台包。
- [ ] 全局 CLI 不存在、平台包存在时，四份实现回退到平台包（兜底仍有效）。
- [ ] 两者都不存在时返回 PATH 裸名，Windows 上 `.cmd` 经 `cmd /d /s /c` 启动：
      四份实现里，pi/opencode 走既有 `viaCmd`，DSH 宿主桥走 `specruneSpawnPlan()`。
- [x] 平台包映射表的现算定义只有一处（`lib/platforms.cjs`），四份运行时镜像由
      `npm/stage.test.mjs` 逐项对账、漂移即失败（键集合相等 + 二进制名三元字面 +
      拼写变体禁止）。
- [ ] `plugins/pi`、`plugins/opencode`、`plugins/dsh` 的 `node --test` 全绿。

## Out of Scope

- 不改安装器与 Go 侧。
- 不删平台包兜底（下个大版本再做）。

## Open Questions

（无）
