# Implement — npx 引导：npx 运行落为稳定安装

依据：`prd.md` 需求 1–6、`design.md` 契约（`isNpxRun`、`ensureGlobalPackage`、`SPECRUNE_NPX_BOOTSTRAP`）。父任务的用户裁定（Q1 稳定来源只有 npm 全局或 PATH 二进制；Q2 后台链护栏）不在本任务重议。

## 开工前检查

- [x] `specrune task current` 指向本任务（建任务时最后绑定的是兄弟 `12-05-plugin-self-update`；本任务要用 `specrune task start 12-05-npx-bootstrap` 重新绑定）。
- [x] `specrune task validate 12-05-npx-bootstrap` 通过：implement / check 清单各至少一条。
- [x] 工作区干净；node ≥ 18、Go 1.27；`plugins/*/lib/` 不入库（`git ls-files` 只列 `npm/cli/lib/*`），插件测试走 `../../../npm/cli/lib/` 回退，不需要先跑 stage。

## 顺序清单

### 1. 安装器核心 `npm/cli/lib/installer-core.mjs`

- [x] 新增并导出 `isNpxRun({ env, moduleUrl })`、`ensureGlobalPackage({ name, version, bin, probeVersion, binEnv }, ctx)`（实际未加 `packageNameFromModuleUrl`：5 个适配器都已声明 `packageName`，引导直接用 `adapter.packageName`）；复用 `npmCommand`（`:367`）、`npmGlobalRoot`（`:374`）、`readCliVersion`（`:453`）、`compareVersions`（`:305`）与 `installGlobalCli`（`:489`）的超时和权限文案。
- [x] 解析稳定副本时跳过含 `_npx` 段的 PATH 条目与命中结果；`binEnv`（启动器传 `SPECRUNE_BIN`）指向的那份存在即认，不比版本、不探测、不装；Windows 依次试 `<bin>`、`.exe`、`.cmd`、`.bat`；读不到版本按已存在（不装）；未 stage 的 `0.0.0` 与占位版本同样 `skipped`。
- [x] `createInstaller.install()` 成功尾巴（`:2105-2123`，`printWarnings(ctx)` 之后、`return exitCode` 之前）接入引导：exitCode 0 且 npx 运行才调用；`--dry-run` 也走，由 `ensureGlobalPackage` 判成只提示不装。提示与「正在安装 …」进度行都只进 stderr。
- [x] 不升 `INSTALLER_CORE_VERSION`（只增函数，5 个适配器的 `REQUIRED_CORE_VERSION = 1` 不动）。
- [x] 测试 `npm/cli/test/installer-core.test.mjs`：
  - `isNpxRun`：三个信号各自命中、全不命中；
  - `ensureGlobalPackage`：`present`（PATH 同版本；`npm root -g` 下同版本；版本读不到）、`installed`（TTY，断言 `npm i -g <name>@<ver>` 的实际参数）、`hinted`（无 TTY / `CI=1` / dry-run 三种）、`failed`（npm 非零，返回 failed、不抛）、`_npx` 的 PATH 条目被跳过；
  - `install()` 尾巴：npx 且成功才调用；`--dry-run` 与非 TTY 都只提示不装。（以上用例放在新文件 `npm/cli/test/npx-bootstrap.test.mjs`，23 条。）

### 2. 启动器 `npm/cli/lib/launcher.js`

- [x] `main(argv, deps = {})` 变 async：npx 运行时先 `ensureGlobalPackage({ name: "specrune", version, bin: "specrune", probeVersion: true, binEnv: "SPECRUNE_BIN" }, { ...ctx, dryRun: argv.includes("--dry-run") })`，stderr 一行结果，向子进程 env 注入 `SPECRUNE_NPX_BOOTSTRAP=<status>`；`run(binPath, argv)` 的参数、退出码、信号透传不变。
- [x] `main` 内部 catch 全部异常 → `fail()`。`bin/specrune.js` 只有 `require("../lib/launcher").main();`，不处理 Promise，不能让它 reject。
- [x] 新增 `npm/cli/test/launcher.test.mjs`（注入 `deps`：假 `loadCore`、`spawn`、`env`、`stderr`、`resolvePackageJson`）：启动器每次都动态 import 核心做 `isNpxRun`（实测 +7 ms），断言非 npx 运行不调用 `ensureGlobalPackage`、不打印；五种结果各注入 env、只有 `present` 静默；`--dry-run` 透传；真实核心 + 开发版本 `0.0.0` → `skipped` 零 npm 调用；只读入口（含 `-v`）不触发；核心抛错 → `exitCode = 1` 且无堆栈。
- [x] `Taskfile.yml` 的 `npm:test` 命令加入 `npm/cli/test/launcher.test.mjs` 与 `npm/cli/test/npx-bootstrap.test.mjs`（该任务逐文件枚举测试）；`npm/stage.test.mjs` 的 `makeLauncherTree` 夹具改为整目录复制 `lib/`（启动器现在依赖 `installer-core.mjs`）。

### 3. Go `init`

- [x] `core/internal/cli/misc.go:47-52`：删除硬拒绝；条件改为 `InstallChannel()==npm && IsNpxTempPath(ExecutablePath()) && os.Getenv("SPECRUNE_NPX_BOOTSTRAP")==""` 时 `Fprintln(os.Stderr, …)` 后继续；把 npx 路径判定抽成包级 `var` 作测试接缝。
- [x] `core/internal/cli/misc.go:295` 文案、`core/internal/specrune/installchannel.go:13,45-48` 注释改为新口径；`IsNpxTempPath`（`:49-51`）与 `installchannel_test.go:40` 不动。
- [x] 测试（`core/internal/cli/` 的 init 测试文件）：npx 临时路径 + 无 env → init 继续、stderr 一行；有 env → 不打印；`--json` 的 stdout 无提示。

### 4. 文档与规范

- [x] `README.md:40`、`README.md:84`、`npm/cli/README.md:17`、`plugins/pi/README.md:37`、`plugins/opencode/README.md:37`、`plugins/claude/README.md:29`、`plugins/codex/README.md:30`、`plugins/dsh/src/install.mjs:100`（USAGE）：统一为「npx 可用；交互终端自动落 npm 全局；非交互只提示 `npm i -g <包>@<版本>`」。
- [x] `.specrune/spec/npm/npm-distribution.md`：§启动器 `{#launcher-contract}`（`:137-145`）加 npx 引导一句；§install-awareness 的「`init` 在 `_npx` 临时目录拒绝」「安装器找不到共享 CLI」两条改写；红线收窄为「非交互环境不得**新装**全局包」，写明「安装流程缺 CLI 仍按原规则非 0 退出」。
- [x] 文档断言：`npm/stage.test.mjs`、`plugins/*/test/package.test.mjs` 若钉住 README 或 USAGE 文本，同步更新断言。

### 5. 验证

- [x] `cd core; go test ./internal/cli/... ./internal/specrune/...`
- [x] `node --test npm/cli/test/`；`task npm:test`；`task plugins:test`
- [x] `task pr` 全绿。
- [x] 手工验收（本地 tgz 经 `npm exec --yes --package …`，临时 `npm_config_prefix`/`npm_config_cache`，不碰用户全局）：M1 正常 PATH 下 `version` 无提示；M2 非 TTY `init` 退出 0、stderr 一行 `npm i -g specrune@0.12.1`、`--json` 的 stdout 是单个 JSON；M3 直接跑 `_npx` 缓存里的 exe → Go 兜底提示、init 继续；M4 隐藏控制台（`stdout.isTTY === true`）→ 自动 `npm i -g specrune@0.12.1` 落进临时 prefix，stderr「已全局安装」，把 prefix 放进 PATH 再跑一次无提示；M5 插件非 TTY → 只提示，`--dry-run` 同样只提示不装（质检第 1 轮纠正后）；M6 插件在控制台 → 装完自动 `npm i -g specrune-pi@0.12.1`，退出 0。

## 风险文件与回滚点

| 文件 | 风险 | 回滚点 |
|---|---|---|
| `npm/cli/lib/installer-core.mjs` | 被 stage 镜像进 5 个插件包，改动影响所有安装器 | 新函数与 `install()` 尾巴钩子分两次提交，后者可单独 revert |
| `npm/cli/lib/launcher.js` | `main` 变 async，未处理拒绝会让 Node 打印堆栈并退出 1 | 单独提交；`bin/specrune.js` 不改 |
| `core/internal/cli/misc.go` | 删除硬拒绝后，旧启动器下 npx init 会成功但钩子找不到 CLI | 兜底提示与启动器 env 注入在各自提交里都可用 |

## 不在本任务

安装器 `--version` / `upgrade`、CLI npm 渠道 `upgrade`、跟随链升级安装器包 → `../12-05-plugin-self-update/`。
