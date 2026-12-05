# Design — npx 引导：npx 运行落为稳定安装

对应 `prd.md` 需求 1–6。父任务的用户裁定（Q1、Q2）不在本页重议。

## 架构与边界

```
npx specrune …                      npx specrune-<host> …
   │                                    │
   ▼                                    ▼
launcher.js (CJS)                 plugins/<host>/src/install.mjs
   │ 动态 import                        │ 静态 import
   └──────────► installer-core.mjs ◄────┘
                 isNpxRun()            ← 需求 1
                 ensureGlobalPackage() ← 需求 2
                 │
                 ├─ present  → 不装
                 ├─ installed→ npm i -g <name>@<version>（仅 TTY、非 CI、非 dry-run）
                 ├─ hinted   → stderr 一行手工命令
                 └─ failed   → stderr 一行 + 手工命令
   │
   ▼
Go 二进制：init 只在「npx 临时目录 且 没收到 SPECRUNE_NPX_BOOTSTRAP」时兜底提示（需求 5）
```

- **JS 层负责识别与落点，Go 层只留兜底提示。** 原因：npm 全局目录的解析器（`npm root -g`、PATH 档、`.cmd` 处理）只在 JS 里有；每轮 hook 不做 npm 探测是规范（spawn npm 实测 200–500 ms，`npm-distribution.md` §install-awareness）。
- 逻辑只进现有的 `npm/cli/lib/installer-core.mjs`：stage 把它与 `platforms.cjs` 镜像进 5 个插件包的 `lib/`，`npm/stage.test.mjs` 钉住文件清单。启动器是 CJS，用 `await import("./installer-core.mjs")` 复用，不新增文件。

## 契约

### `isNpxRun({ env, moduleUrl }) → boolean`

任一命中即 npx 运行：

| 信号 | 适用 | 备注 |
|---|---|---|
| `env.npm_lifecycle_event === "npx"` | 启动器、安装器 | npm 11.21.3 实测有 |
| `env.npm_command === "exec"` | 同上 | npm 7+ |
| 自身包根路径含 `_npx` 段 | 同上 | 与 Go 的 `IsNpxTempPath`（`installchannel.go:49-51`）同一判据；旧 npm 或自定义 `npm_config_cache` 兜底 |

包根：启动器 = `path.join(__dirname, "..")`；安装器 = `moduleUrl`（`install.mjs`）所在包的 `package.json` 目录。

### `ensureGlobalPackage({ name, version, bin, probeVersion, binEnv }, ctx) → { status, path?, message }`

1. **解析稳定副本**（跳过命中 `_npx` 的 PATH 条目与结果——npx 运行时 npm 会把 `<cache>\_npx\<hash>\node_modules\.bin` 前置进 PATH，不跳过就会把自己认成「已安装」）：
   - `binEnv`（启动器传 `SPECRUNE_BIN`）指向的路径：存在即认，不比版本、不探测、不装（规范 §install-awareness：它是「就要这一份」的意图）；不存在照常往下找；
   - PATH：`<bin>`、`<bin>.exe`、`<bin>.cmd`、`<bin>.bat`；
   - `npm root -g` 下 `<name>/package.json`。
2. **读版本**：CLI 走 `readCliVersion(path)`（spawn `--version`，3 s）；插件包读 `package.json` 的 `version`；读不到按「已存在、版本未知」处理，**不装**（宁可不升级，不制造第二份副本）。
3. **判定**：

| 情况 | 结果 | 动作 |
|---|---|---|
| 找到且 `compareVersions(found, version) >= 0` | `present` | 无 |
| 找不到或更旧，`stdout.isTTY && !env.CI && !dryRun` | `installed` / `failed` | `npm i -g <name>@<version>`（300 s）→ 复探；失败给手工命令 + EACCES/EPERM 的 prefix 提示（沿用 `installGlobalCli` 文案） |
| 找不到或更旧，非交互或 dry-run | `hinted` | stderr：`npm i -g <name>@<version>` |
| 本次副本的版本是占位（空 / `unknown` / `-dev`）、未 stage 的 `0.0.0`、本地试打包的 `0.0.0-test`，或不是 `x.y.z` | `skipped` | 无：npm 上没有这个版本，不自动装，只提示手动安装 |

4. 只写 stderr，不抛错，不改调用方退出码（`--json` 的 stdout 保持纯 JSON）。`SPECRUNE_BIN` 那份版本读不到按「已存在」处理（`present`）；占位版本只看本次副本的（上表 `skipped`）。
5. `probeVersion`（仅启动器传 `true`）：PATH 上找到的 CLI 才 spawn `--version` 读版本。插件包的 shim 不支持 `--version`（B 之前），一律不探测，只认 `npm root -g` 下的 `package.json`。

### 启动器（需求 3）

`main(argv, deps)` 变 async，在 `run(binPath, argv)` 之前：

```js
if (await core.isNpxRun({ env, moduleUrl })) {
  const result = await core.ensureGlobalPackage(
    { name: "specrune", version: launcherVersion, bin: "specrune", probeVersion: true, binEnv: "SPECRUNE_BIN" },
    { ...ctx, dryRun: argv.includes("--dry-run") },
  );
  stderr.write(result.message + "\n");
  childEnv.SPECRUNE_NPX_BOOTSTRAP = result.status;
}
```

- `deps`（测试注入）：`env`、`stdout`、`stderr`、`spawn`、`spawnSync`、`loadCore`、`resolvePackageJson`；生产入口不传。
- 启动器**每次**都动态 import 安装核心来调 `isNpxRun`（实测 node 基线 66 ms → 73 ms，约 +7 ms；钩子每轮本就付约 66 ms 的 node 启动），不在启动器里复制判定。规范禁的是运行期 spawn npm（200–500 ms），不是这次 import。
- `version` / `-v` / `--version` / `help` / `--help` / `-h` / 无参数不触发引导（只读入口不该有安装副作用）。
- argv 带 `--dry-run` 时引导按 dry-run 跑：只提示不装（用户说了只看计划，就不能顺手写全局）。判定与 Go 端 `parseArgs` 同一语法：`--` 之后不算旗标；`--dry-run` / `-dry-run`；`--dry-run=<值>` 只认 `true / yes / 1 / on`。
- `ensureGlobalPackage` 传 `probeVersion: true`：`specrune` 是唯一支持 `--version` 的 bin，PATH 上的副本可以读版本；`present` 不打印，其余结果把 `message` 写到 stderr；五种结果都注入 env。
- **不重执行稳定副本**：本次命令由用户点名的那份 npx 副本跑完。钩子、安装器、跟随链各自按 PATH → `npm root -g` 找稳定副本，不需要「当前进程就是稳定副本」。
- 异常全部在 `main` 内 `catch` → `fail()`（退出 1、不打印堆栈），与现有错误风格一致。

### 安装器（需求 4）

`createInstaller.install()` 成功尾巴（`installer-core.mjs:2105-2123`，`printWarnings` 之后、`return exitCode` 之前）：

```js
if (exitCode === 0) bootstrapSelf(adapter, ctx); // 内部：npx 运行且有 adapter.packageName 才调 ensureGlobalPackage；dry-run 由它判成 hinted（只提示）
```

- 包名直接取 `adapter.packageName`：实现时核对 5 个适配器都已声明该字段（DSH 是 `specrune-dsh-host`，与命令名不同），不再从 `moduleUrl` 向上找 `package.json`；头注释的 adapter 契约登记该字段。
- 版本占位或不是 `x.y.z`（stage 之前的仓库内副本 `0.0.0`）→ `skipped`，零 spawn。
- 提示文案：`installed` →「已全局安装 `<name>@<ver>`：之后用 `<bin> status / uninstall`」；`hinted` →「本次经 npx 运行，`<bin>` 未进 PATH；要长期使用：`npm i -g <name>@<ver>`」。
- `--json`：提示与「正在安装 …」进度行都只进 stderr，stdout 仍是单个 JSON 文档（`ctx.stdout` 与 `ctx.stderr` 分离）。

### Go `init`（需求 5）

```go
if runningFromNpxCache() && os.Getenv(specrune.NpxBootstrapEnv) == "" {
    fmt.Fprintln(a.Stderr, "提示：正在从 npx 临时目录运行 specrune；宿主钩子需要一份稳定的 specrune：npm i -g specrune。")
}
```

- `runningFromNpxCache` 是包级 `var`（测试接缝）：`InstallChannel()==npm && IsNpxTempPath(ExecutablePath())`；`specrune.NpxBootstrapEnv` 是常量 `SPECRUNE_NPX_BOOTSTRAP`。
- 提示不带版本号：绕过启动器时拿不到可靠版本（占位版本会拼出不存在的包）；写 `a.Stderr` 而不是 `ui`，`--json` 的 stdout 保持纯 JSON。
- 有 `SPECRUNE_NPX_BOOTSTRAP` 说明启动器已经说过，不重复。

## 兼容与迁移

- 全局同版本用户：npx 命中已装的 `specrune@<版本>` 时 npm 直接跑全局副本，不经启动器；若 npm 仍解到缓存副本，`isNpxRun` 为 true 但启动器在 PATH 上读到同版本，结果 `present` 静默通过（代价：多一次 `specrune --version`，实测约 190 ms）。
- 已全局安装的旧安装器：不经 npx，行为不变。
- `SPECRUNE_NPX_BOOTSTRAP` 只是信息量，旧 Go 二进制忽略它。
- 直接 `node <_npx>/…/bin/specrune.js` 仍由路径段识别。

## 权衡

- **信号三选一而非只信 env**：env 名随 npm 大版本变过；路径段跨版本稳定，但用户自定义缓存目录时仍含 `_npx`，所以两者都留。
- **读不到版本按已存在处理**：避免对 pnpm 全局等非 npm 布局重复安装；代价是那种布局下的旧副本不会被引导升级（B 的跟随链也只认 npm 全局包，口径一致）。
- **引导放在命令之前（启动器）与之后（安装器）**：CLI 先有稳定副本，安装器写状态时 `cliPath` 指向的就是稳定副本；安装器自己落全局放在成功之后，失败安装不留全局残留。

## 决策摘要

| 项 | 内容 |
|---|---|
| 选择 | JS 层（`installer-core.mjs`）单点实现识别与落点；启动器动态 import；Go 只留兜底提示；不重执行稳定副本 |
| 原因 | 解析器只在 JS；stage 镜像限制新增文件；重执行只增加参数/退出码/信号管道，没有功能收益 |
| 代价 / 权衡 | 启动器 `main` 变 async（全部异常在 `main` 内 catch，`bin/specrune.js` 不改）；每次启动多一次动态 import（实测 +7 ms）；npx 运行多一次 `npm root -g`（仅 npx 路径，约 200–500 ms） |
| 影响范围 | `npm/cli/lib/launcher.js`、`npm/cli/lib/installer-core.mjs`（镜像进 5 个插件包）、`core/internal/cli/misc.go`、`core/internal/specrune/installchannel.go`、8 处文档、`npm-distribution.md` 三节 |
| 重新评估条件 | 若 npm 在新版本移除 `npm_lifecycle_event=npx` 且 `_npx` 目录改名，需补信号；若出现第二种稳定落点（Q1 的乙），`ensureGlobalPackage` 的解析链要加档 |

## 备选方案

- **乙：不碰 npm 全局，自管副本 `~/.specrune/bin`** —— 用户否决（Q1）：`specrune` 不在 PATH，技能 / agent 定义 / 文档的命令全要按模式改写，5 个适配器多认一套布局。
- **丙：纯 npx 常驻运行** —— 实测否决：经 npx 每次调用 1.2–2.6 s，超过宿主桥 1.5 s 兜底，注入每轮降级。
- **只改 Go 提示、不做 JS 引导** —— 否决：用户仍需手跑 `npm i -g`；Go 侧没有 npm 全局解析器，自己 spawn npm 又违反「运行期不探测 npm」。
- **引导后重执行稳定副本** —— 否决：参数、退出码、信号、stdio 都要再接一遍；`doctor` 报 npx 路径是如实的，不需要伪装。
- **新增 `lib/npx.cjs` 放判定** —— 否决：要改 `npm/stage.mjs` 与镜像测试；放进 `installer-core.mjs` 零成本。
- **非 TTY 也自动 `npm i -g`** —— 否决：规范红线（CI / detached 链没有人看回滚）。

## 回滚

- 代码回滚即恢复硬拒绝；没有新增磁盘状态。
- 用户在交互终端里被引导装上的 npm 全局包，与手动 `npm i -g` 等价，`npm uninstall -g` 可清。
