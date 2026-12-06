# Implement — 宿主插件安装器自更新

依据：`prd.md` 需求 1–5、`design.md` 契约。前置任务 `../12-05-npx-bootstrap/` 已合入（`installer-core.mjs` 里新增的 `isNpxRun`、`ensureGlobalPackage` 与 `readPackageVersion` 可复用，`Taskfile.yml:61` 的测试枚举已加 `launcher.test.mjs`、`npx-bootstrap.test.mjs`）。

## 开工前检查

- [x] `specrune task current` 指向本任务（`specrune task start 12-05-plugin-self-update`）；`specrune task validate` 通过。
- [x] 工作区干净；`git log --oneline -1 ../12-05-npx-bootstrap` 的改动已在当前分支。
- [x] 确认发布版本号：`design.md` 的 `installerSelfUpdateVersion` 常量必须是**首个包含本任务**的 tag（当前 latest 0.12.1，预期 0.13.0；若发布号不同，以实际 tag 为准）。
- [x] 本机 `npm i -g` 的目标版本在 registry 上存在（`npm view specrune-pi@<ver> version`），否则手工验收要用本地 tgz 或 `--registry` 指向 verdaccio 之类。

## 顺序清单

### 1. 安装器 `--version` / `upgrade`（`npm/cli/lib/installer-core.mjs`）

- [x] `parseArgs` 之前处理 `--version` / `-v`：stdout 输出 `adapter.version`，退出 0。
- [x] `parseArgs` 接受子命令 `upgrade`；旗标 `--check`、`--json`、`--to <ver>`、`--dir`（`adapter.allowDir === false` 的 DSH 仍拒 `--dir`）；`--check` 拒 `--dry-run/--force`；`commandUsage` 加用法段与退出码说明。
- [x] 新增 `npmView(pkg, spec, ctx)`（`npm view <pkg>@<spec> version`，15 s 超时，`spawnCapture` 复用）；导出 `upgrade(opts)`，按 design 的流程实现：非 npm 全局包 → 退出 1 不新装；目标 ≤ 当前 → 不降级；`npm i -g` → 重读版本 → 由 `node <globalRoot>/<binRel>` 接管（`process.execPath`，透传退出码）；新副本刷新 project / global 有状态的 scope（内层 `install()`，`--json` 时内层 stdout 置空）。
- [x] `createInstaller` 返回值加 `upgrade`；5 个适配器的 `export const { install, uninstall, status, parse, main } = createInstaller(adapter)` 同步加 `upgrade`（`plugins/claude/src/install.mjs:913`、`plugins/codex/src/install.mjs:918`、`plugins/opencode/src/install.mjs:269`、`plugins/pi/src/install.mjs:602`、`plugins/dsh/src/install.mjs:1265`）；`main` 的分发加 `case "upgrade"`（兜底 `:2369-2370` 不变）。
- [x] 测试 `npm/cli/test/installer-core.test.mjs`（假 `spawnSync` 捕获 npm 调用与重执行目标；假文件系统用现有 `ctx.exists`/`atomicWriteFile` 接缝）：
  - `--version` 输出版本、退出 0；
  - `upgrade --check`：已最新 / 可升级 / `--json` 结构；npm 失败退出 1；
  - 非全局包：退出 1、没有任何 `npm i -g`、没有写盘；
  - 升级路径：`npm view <pkg>@<to>` 先于 `npm i -g <pkg>@<to>`；重执行参数逐字相等；旧进程在 `npm i -g` 之后零写盘（断言 `atomicWriteFile` 未被调用）；
  - 新副本刷新：只有状态文件存在的 scope 被重跑；不带 `--force`；DSH 无 `--dir` 也成功；
  - `--to` 低于当前：不调用 npm。
- [x] `plugins/*/test/install.test.mjs` 各加一条：`specrune-<host> --version` 与 `upgrade --check`（非全局包）走通。

### 2. CLI npm 渠道 `upgrade`（`core/internal/cli/upgrade.go` + 新 `npm.go`）

- [x] 新增 `core/internal/cli/npm.go`：`npmView(pkg, spec)`、`npmGlobalRoot()`、`npmInstallGlobal(pkg, version)`，默认实现 15 s / 5 s / 300 s 超时；Windows 上 `npm.cmd` 经 `cmd /d /s /c`（引号复用 `autoUpdateCommand` 的 `quoteWindowsArg`）；`npmInstallGlobal` 的 stdio 继承终端。
- [x] `upgradeDeps` 加上述三个接缝（默认指向真实实现）。
- [x] `runUpgrade`：npm 守卫改为调用 `runNpmUpgrade(checkOnly, deps)`，按 design 流程：`npm view specrune@latest` → 报告 / `npm i -g specrune@<latest>` → 项目内逐插件：全局包存在且更旧才 `npm i -g specrune-<adapter>@<target>` → `findAutoUpdateInstaller` → 同步 spawn `upgrade --to <target> --dir <repoRoot>`（env `SPECRUNE_AUTO_UPDATE=0`）→ 非零打印手工命令；项目外提示 `specrune-<host> upgrade`。
- [x] `core/internal/cli/upgrade_installchannel_test.go`：改为断言 npm 渠道走新路径（`--check` 查 npm、不拒绝）；`upgrade_test.go` 加：CLI 已最新但插件落后时仍跟随；插件非 npm 全局 → 跳过不新装；`npm i -g` 失败 → 退出 1 且不 spawn 安装器。

### 3. 跟随链（`core/internal/cli/autoupdate.go`）

- [x] `const installerSelfUpdateVersion`（与 tag 对齐）；`runAutoUpdate` 内按 `specrune.CompareVersions(plugin.version, installerSelfUpdateVersion)` 分支：新安装器 → `args = ["upgrade", "--to", cliVersion, "--dir", repoRoot]`；旧安装器 → 原命令 + 当场 hint「运行 specrune upgrade」。`manual()` 文本同步。
- [x] 其余（detached、`SPECRUNE_AUTO_UPDATE=0`、日志、锁、每版本一次、完成判定）不动。
- [x] `autoupdate_test.go`：两个分支各自的命令与 hint；安装器找不到仍是 `skipped` + 手工命令；`SPECRUNE_AUTO_UPDATE=0` 不触发（既有用例保持）。

### 4. 文档与规范

- [x] `.specrune/spec/upgrade-contract.md`：`:7-9` 安装渠道守卫改为「npm 渠道走 npm：`--check` 查 registry、升级 = `npm i -g specrune@<latest>` + 跟随项目内已装插件」；`:54` 已知限制；`:91` 完成判定说明、`:97` 提示文案（加「或运行 specrune upgrade」）；`:112` 不负责清单去掉「npm 全局包自升级」，保留降级 / prerelease / 破坏性迁移；auto-update-actions 加「支持自更新的安装器改跑 `upgrade --to <CLI 版本>`」。
- [x] `.specrune/spec/npm/npm-distribution.md` §install-awareness：「`upgrade` 在 npm 安装上拒绝」bullet 改写；「项目安装自动跟随」段补安装器包升级一句。
- [x] `README.md:42`（npm 下升级用 `specrune upgrade`；首次从 0.12.x 过渡：`npm i -g specrune@<ver>` 后运行一次 `specrune upgrade`）、`README.md:28,199` 命令表；`npm/cli/README.md:21-24`；`plugins/claude/README.md:56`、`plugins/codex/README.md:55`、`plugins/opencode/README.md:69`、`plugins/pi/README.md:65`、`plugins/dsh/README.md:55-56` 的升级段改为 `specrune upgrade` / `specrune-<host> upgrade`。
- [x] 钉住 README / 用法文本的断言测试（`npm/stage.test.mjs`、`plugins/*/test/package.test.mjs`）同步。

### 5. 验证

- [x] `cd core; go test ./internal/cli/...`；`go vet`；`task lint`
- [x] `node --test npm/cli/test/`；`task npm:test`；`task plugins:test`
- [x] `task pr` 全绿。
- [x] 手工验收（全局装旧版插件 + 本地构建的 CLI）：prd 验收标准 1–4；在真实项目目录里跑一次 `hook-serve` 看 `auto-update.log` 出现 `upgrade --to`。

## 实现偏离与验证记录

- 安装器的单测放在新文件 `npm/cli/test/upgrade.test.mjs`（25 条），没有塞进 `installer-core.test.mjs`；`Taskfile.yml` 的 `npm:test` 已枚举。
- CLI 侧的用例全部在 `upgrade_installchannel_test.go`（重写）：零 GitHub 请求、`--check`、钉插件顺序、安装器退 2、`npm i -g` 失败、`npm view` 失败、假 npm 脚本解析输出；`upgrade_test.go` 未动。
- 跟随链真实跑过一次（CLI 以 `-X main.version=v0.14.0` 构建，`hook-serve` 收一帧 `session.context`）：detached 的 `specrune-pi upgrade --to 0.14.0` 经假 npm 落全局、交接新副本、刷新 project，状态 version 0.13.5 → 0.14.0。由此补上：`npmTargetVersion` 剥 `v`、状态与日志里的手工命令跟实际命令一致（`manualPluginCommand`）、安装器 `--to` 容忍 `v` 前缀。
- 门禁教训：`cli-command-surface.md` 正文有 24576 B 注入预算，加内容要精简；`TestEnvReadsAreContracted` 禁止测试里 `os.Getenv("PATH")`。
- `task pr` 全绿（lint 0 issues、Go 全量、npm:test 144、plugins:test 全部 pass、build）。

- 质检第 1 轮（F2/F3/F4）：交接子进程不套 5 s 默认超时（`timeout: 0`，新副本每步自带上限）；`upgrade --json` 下 `npm i -g` 改为捕获、stderr 转写，stdout 保持纯 JSON；CLI 侧 `npm i -g` 改为输出原样落到 `App.Stdout/Stderr`（`runNpmInherit`），与设计「stdio 继承」一致。Go 侧 npm 封装的实际落点是 `npmDeps{viewVersion, globalRoot, installGlobal}`（`core/internal/cli/npm.go`）。

## 风险文件与回滚点

| 文件 | 风险 | 回滚点 |
|---|---|---|
| `npm/cli/lib/installer-core.mjs` | `parseArgs` / `main` 分发是 5 个适配器共用；改错影响所有子命令 | `upgrade` 与解析改动分提交；`--version` 单独提交 |
| `core/internal/cli/upgrade.go` | 删除守卫后 npm 用户第一次能在此命令里触发 `npm i -g` | 守卫替换单独提交；`upgrade_installchannel_test.go` 同提交 |
| `core/internal/cli/autoupdate.go` | 后台 `npm i -g` 走错分支会在无人看的环境写全局 | 版本阈值分支单独提交，`autoupdate_test.go` 覆盖两个分支 |
| `installerSelfUpdateVersion` | 填错会让旧安装器收到 `upgrade` 而退出 2 | 发布前对照 tag；错误时日志可见「未知子命令」 |

## 不在本任务

npx 引导（`../12-05-npx-bootstrap/`）、pnpm / yarn 布局、降级与 prerelease 通道、项目外 global 安装的自动枚举。
