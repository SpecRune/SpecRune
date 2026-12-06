# npx 引导：npx 运行落为稳定安装

父任务：`../12-05-npx-bootstrap-plugin-selfupdate/prd.md`（用户裁定 Q1：稳定的 `specrune` 只有 npm 全局安装或 PATH 上的二进制两种来源；npx 运行落到前者）。

## Goal

在新机器上，`npx --yes specrune@latest init …` 与 `npx --yes specrune-<host>@latest install …` 直接可用：命令本身照常完成，同时在交互终端里把本次运行的包落为 npm 全局安装，让之后的宿主钩子、`status` / `uninstall` / 跟随链找得到稳定的 `specrune` 与 `specrune-<host>`。非交互环境只提示，不写全局。

- 服务对象：用 npx 试装 SpecRune 的下游项目开发者。
- 成功 = 用户从 npx 进来不需要先读文档就知道「还差一步 `npm i -g`」，交互终端里这一步自动完成。
- 反目标（即使跑通也算失败）：npx 运行后没留下稳定副本、下一轮会话钩子找不到 `specrune`；任何非 TTY / CI / `--dry-run` 下的全局写入；`--json` 的 stdout 被提示污染；重执行稳定副本导致参数、退出码、信号走样。

## Confirmed Facts

### 拒绝点与注释

- `core/internal/cli/misc.go:47-52`：`InstallChannel()==npm && IsNpxTempPath(ExecutablePath())` 时 init 返回错误「npx 安装是临时的：退出后宿主钩子找不到 specrune。请先 npm i -g specrune，再重跑 init。」注释理由「init 写下的宿主钩子会指向一个很快消失的路径」自 P5 起不成立（init 只写 `.specrune/`）。没有 Go 测试覆盖这条拒绝。
- `core/internal/specrune/installchannel.go:13`（「init 拒绝 npx」）、`:45-48`（「退出即清掉」）两处注释与本任务一起改；`:49-51` `IsNpxTempPath` 保留（测试 `installchannel_test.go:40` 不动）。`core/internal/cli/misc.go:295` 另有一句「npx 的临时目录会被清理，别用 npx 常驻」需同步措辞。
- `core/internal/cli/init_preview.go:201` 来源行「specrune skills install --adapter <宿主> / npx specrune-<host> install」与本任务目标一致，不改（`init_test.go:154`、`init_preview_test.go:165` 钉住）。

### 启动器与安装器

- `npm/cli/lib/launcher.js`（CJS，189 行）：`main(argv)` 同步函数；`require("../package.json")` 取版本；`resolvePackageJson` 定位平台包；`run(binPath, args)` 以 `stdio:"inherit"` spawn 并注入 `SPECRUNE_LAUNCHER=npm`；错误统一走 `fail()` 置 `exitCode=1`；信号转发与 `reRaise`。无单测。
- `npm/cli/lib/installer-core.mjs`（ESM）：`ensureGlobalCli(requiredVersion, ctx)`（`:565`）已有「交互才自动 `npm i -g`」的判定 `interactive = Boolean(ctx.stdout && ctx.stdout.isTTY) && !env.CI`；可复用 `npmCommand`（`:367`）、`npmGlobalRoot`（`:374`，`npm root -g`，5 s 超时）、`resolveGlobalCli`（`:415`）、`readCliVersion`（`:453`）、`installGlobalCli`（`:489`，`npm install -g`，300 s 超时，EACCES/EPERM 给权限提示）、`spawnCapture`（`:344`）、`compareVersions`（`:305`）。
- 5 个适配器都经 `createInstaller(adapter)`（`plugins/claude/src/install.mjs:913`、`plugins/codex/src/install.mjs:918`、`plugins/opencode/src/install.mjs:269`、`plugins/pi/src/install.mjs:602`、`plugins/dsh/src/install.mjs:1265`）；`adapter.moduleUrl` 是各自 `install.mjs` 的 URL。`install()` 成功尾巴在 `installer-core.mjs:2105-2123`（`printWarnings(ctx)` → 技能失败置 1 → `return exitCode`）。
- 插件状态文件不记安装器自身路径；`ensureSharedCli` = `ensureGlobalCli(adapter.version, ctx)`（`installer-core.mjs:1632-1635`），即安装器要求 CLI 不旧于自身版本。
- `npm/stage.mjs` 把 `installer-core.mjs`、`platforms.cjs` 复制进 5 个插件包的 `lib/`，`npm/stage.test.mjs` 钉住镜像 → 新逻辑只能写进现有两个文件之一，不新增 lib 文件。

### npx 实测（npm 11.21.3，Windows）

- 子进程 env：`npm_lifecycle_event=npx`、`npm_command=exec`；`process.argv[1]` 在 `<cache>\_npx\<hash>\node_modules\<pkg>\bin\…`。
- 同版本已全局安装时，`npx specrune@0.12.1 …` 直接跑全局副本，不进 `_npx`（无需引导）；版本不同才落 `_npx` 缓存。
- `npx --yes specrune-pi@0.12.0 install --dry-run` 正常出计划；非 TTY 的真实 `install` 不带 `--developer` 会在自动 init 处因「名字必答」退出 1（既有非交互行为，非 npx 特有）。
- npx 缓存长期保留，但不是契约；经 npx 每次调用 1.2–2.6 s（全局 0.16–0.21 s），超过宿主桥 1.5 s 兜底 → 运行期不能经 npx（父任务 prd「桥的时限与 npx 调用耗时」）。

### 规范与文档口径

- `.specrune/spec/npm/npm-distribution.md`：§启动器 `{#launcher-contract}`（`:137-145`）未提 npx；§安装形态识别 `{#install-awareness}` 的「`init` 在 npm 的 `_npx` 临时目录拒绝，提示先全局安装」「安装器找不到共享 CLI 时…交互环境当场补装，否则打印 `npm i -g specrune` 并非 0 退出」；§反模式红线末句「判定是 `stdout.isTTY && !env.CI`，不满足就打印安装命令并失败」——需要区分「安装流程缺 CLI（失败）」与「npx 引导（只提示，命令照常）」。
- 文档：`README.md:40`（只支持全局安装、npx 不受支持、退出即清）、`README.md:84`（安装命令）、`npm/cli/README.md:17`、`plugins/pi/README.md:37`、`plugins/opencode/README.md:37`、`plugins/claude/README.md:29`、`plugins/codex/README.md:30`、`plugins/dsh/src/install.mjs:100`（用法文本「不要用 npx：它在临时目录里运行，装出来的中立目录会随缓存清理失效」）。

### 门禁

- `task pr`（`Taskfile.yml`，`.github/workflows/ci.yml:48`）= lint（`go fix -diff` + `golangci-lint`）→ Go 全量 → npm 单测（`node --test`，`npm/cli/test/`、`npm/*.test.mjs`）→ 插件测试（各 `plugins/<host>/test/*.test.mjs`）→ 本机构建。`npm/cli/package.json` 无 scripts；插件包 `test: node --test`。

## Requirements

1. **npx 判定共用一条**：`installer-core.mjs` 导出 `isNpxRun({ env, moduleUrl })`——`npm_lifecycle_event==="npx"`、`npm_command==="exec"`、或自身包根路径含 `_npx` 段，任一命中即 npx 运行。启动器与安装器都用它。
2. **落点规则共用一个函数**：`ensureGlobalPackage({ name, version, bin }, ctx)` →
   - 解析：PATH（`<bin>` / `.exe` / `.cmd` / `.bat`）→ `npm root -g` 下 `<name>/package.json`；版本不低于本次 `version` → `present`，不装。
   - 找不到或更旧：`stdout.isTTY && !env.CI && !dryRun` → `npm i -g <name>@<version>`（超时 300 s）→ 复探 → `installed`；失败 → `failed`，给手工命令与权限提示。
   - 非交互或 dry-run → `hinted`，给手工命令。
   - 所有信息只写 stderr；不抛错；不改调用方退出码。
3. **启动器**：npx 运行时在 `run()` 之前执行第 2 条（`name="specrune"`，`version`=启动器版本）；打印一行结果；向子进程注入 `SPECRUNE_NPX_BOOTSTRAP=<status>`；本次命令仍由 npx 副本执行，**不重执行**稳定副本；参数、退出码、信号透传不变。
4. **安装器**：`createInstaller.install()` 在非 dry-run 且退出码为 0 的成功尾巴上，npx 运行时执行第 2 条（`name`=适配器包名，`version`=适配器版本），提示之后可用 `<bin> status / uninstall`。`--json` 时 stdout 仍是单个 JSON 文档。
5. **Go `init`**：删除硬拒绝。仅当 `IsNpxTempPath(ExecutablePath())` 且 `SPECRUNE_NPX_BOOTSTRAP` 未设置（旧启动器或直接 `node` 调起）时向 stderr 打一行提示后继续；`--json` 的 stdout 不受影响。同步 `installchannel.go:13,45-48` 与 `misc.go:295` 的注释/文案。
6. **文档与规范**：上列文档与 `npm-distribution.md` 改为与实现一致的口径（npx 可用；交互自动落全局；非交互只提示；红线只禁非交互**新装**）。

## Acceptance Criteria

- [x] 交互终端、未全局安装时：`npx --yes specrune@<ver> init --dir <空目录> --developer <名字>` 成功，stderr 有一行落点说明；新开终端 `specrune version` 输出 `<ver>`。
- [x] 非交互（无 TTY 或 `CI=1`）同一命令成功、不写 npm 全局，stderr 含 `npm i -g specrune@<ver>`；加 `--json` 时 stdout 是单个 JSON 文档。
- [x] 交互终端：`npx --yes specrune-<host>@<ver> install` 成功后 `specrune-<host> status` 在新终端可用；`--dry-run` 与非交互不写全局、有提示。
- [x] PATH 上已有不低于本次版本的 `specrune`（npm 或二进制）时，任何 npx 运行都不触发 `npm i -g`。
- [x] 上列 README、DSH 用法文本、`npm-distribution.md` 与实际行为一致；`task pr` 通过。

## Deliverables

- `npm/cli/lib/installer-core.mjs` + `npm/cli/lib/launcher.js`：npx 识别与落点逻辑及单测。
- `core/internal/cli/misc.go`、`core/internal/specrune/installchannel.go`：init 行为、注释与 Go 测试。
- 文档与规范口径更新（上列 8 处 + `npm-distribution.md` 三节）。

## Out of Scope

- 安装器 `--version` / `upgrade`、CLI npm 渠道 `upgrade`、跟随链（子任务 B）。
- npx 常驻运行（每轮经 npx，实测超时）与「不碰 npm 全局的自管副本」布局（Q1 否决）。
- `pnpm dlx` / `yarn dlx` / `bunx` 的识别。
- 修改 PATH 或 shell 配置文件。
- 非交互环境自动 `npm i -g`（规范红线保留）。

## Open Questions

- 无。实现细节见 `design.md`。

## Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | Goal / 反目标 / Out of Scope 已写 |
| Domain & data | covered | npx 信号、解析链、状态文件（不新增字段）已核实 |
| Interaction & states | covered | present / installed / hinted / failed / skipped 五种结果及各自输出 |
| Non-functional quality | covered | npm 调用沿用 5 s / 300 s 超时；非 npx 运行零额外开销（只在 npx 运行时探测） |
| Integration & dependencies | partial | npm 11.21.3 实测；旧 npm 由 `_npx` 路径段兜底，未实测 |
| Edge cases & failure handling | covered | 装失败不改退出码；PATH 副本更旧且非交互时提示升级；`npm root -g` 失败按未找到处理 |
| Constraints & trade-offs | covered | 红线：非交互不装；不新增 lib 文件（stage 镜像） |
| Completion signals | covered | 验收标准均可观察 |

## Implicit requirements sweep

| 条目 | 判定 | 说明 |
|---|---|---|
| 崩溃后不得丢失或重复的数据 | applied | `npm i -g` 中断由 npm 自身保证旧版本可用；引导失败不影响已完成的命令 |
| 敏感 / 个人数据 | not-applying | 不接触 |
| 权限 | applied | 非交互不写全局；EACCES/EPERM 给 prefix 提示（沿用 `installGlobalCli` 文案） |
| 审计轨迹 | applied | 引导结果一行写 stderr，说明装了什么版本或为什么没装 |
| 失败时用户看到什么 | applied | 每种结果都给手工命令 |
| 依赖现有行为的人与兼容性 | applied | `install/uninstall/status` 参数面不变；`ensureGlobalCli` 行为与测试不变；全局同版本用户路径不变 |
| 无障碍 / 本地化 / 合规 | not-applying | 无新增 |
