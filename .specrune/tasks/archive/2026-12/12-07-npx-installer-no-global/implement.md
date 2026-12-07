# 实施计划：安装器经 npx 一次性取用

契约以 `prd.md`（R1–R8）与 `design.md`（取用契约表、D1–D8）为准；本文件只管顺序、验证和回滚。行号写于规划时，动手前按符号名重新定位。

## 开工前检查

- [ ] 基线：`cd core && go test ./...`、`node --test npm/cli/test/*.test.mjs`、各插件 `node --test plugins/<host>/test/`，先知道改之前红在哪。
- [ ] 面板基线以 Linux 为准。Windows 原生跑 `plugins/dsh/panel/test/` 六个文件有 11 条环境性失败（假 CLI 是 sh 脚本、测试用 `:` 拼 PATH）；WSL 带着 Windows PATH 跑有 3 条（PATH 上的真 `specrune` 抢在假 CLI 前面）。干净 PATH 下 HEAD 是 99/99：
  `wsl -e env -i HOME="$HOME" PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin node --test plugins/dsh/panel/test/*.test.mjs`
- [ ] `golangci-lint` 在 PATH 上（`task lint` 缺它即失败）。规划时本机已有：`C:\Users\jiasui\scoop\shims\golangci-lint.exe`。
- [ ] 写 Go 前按 `use-modern-go` 的当前版本指引（`core/go.mod`：`go 1.27`，`toolchain go1.27.3`）。

## 顺序清单

每步结束都要能编译、相关测试全绿，再进下一步。

### S1 信任边界（纯新增，无行为变化）

- [ ] 新建 `core/internal/cli/plugin_packages.go`：`pluginPackages` 表（pi→specrune-pi、claude→specrune-claude、codex→specrune-codex、opencode→specrune-opencode、dsh→specrune-dsh-host）与 `pluginPackageName(adapter string) (string, bool)`。
- [ ] `autoUpdatePluginCandidate` 加 `pkg` 字段，`installedAutoUpdatePlugins` 只收名单内 adapter，名单外的打印「不是已知宿主，跳过」。
- [ ] `TestPluginPackagesMatchPluginManifests`：读 `../../../plugins/*/package.json` 的 `name`，表与清单漂移即失败。
- [ ] 验证：`cd core && go test ./internal/cli/ -run 'PluginPackages|AutoUpdate' -count=1`。

### S2 CLI 的两条取用路径

- [ ] `findAutoUpdateInstaller(adapter)` 泛化为 `findToolNearSelf(name string)`（PATH → 当前 exe 同级 → 同级 `bin/`，Windows 后缀 `.exe/.cmd/.bat` 保留）；`resolveAutoUpdateInstaller`、`upgradeDeps.locateInstaller` / `installerFor` 没有调用方后一并删，不留死代码。
- [ ] 新增包级变量 `resolveNpx` 与 `upgradeDeps.locateNpx`（测试缝），`npxInstallCommand(adapter, pkg, version, repoRoot, npx)` 生成 `npx --yes <pkg>@<version> install --scope project --dir <repoRoot>`；`autoUpdateCommand` 加 `manual` 字段，`manual()` 与日志取它。
- [ ] `core/internal/cli/npm.go`：`upgradeNpmPlugins` 删 `npm root -g` 判定、`installGlobal(pkg)` 与 `runInstallerUpgrade`，改为对名单内宿主前台跑 npx；`runAutoUpdateCommandSync` 加超时（默认 300 s，测试可注入），超时与「找不到 npx」文案按 PRD R3.4。
- [ ] `core/internal/cli/autoupdate.go`：跟随链恒一条 npx 命令（钉 CLI 版本、detached、`SPECRUNE_AUTO_UPDATE=0`）；删 `installerSelfUpdateVersion`、`installerSupportsSelfUpdate`、`manualPluginCommand` 的版本分支与「旧安装器」日志行。
- [ ] 测试：`upgrade_installchannel_test.go` 用 `writeFakeNpx`（照 `writeFakeInstaller` 的写法）替换 `locateInstaller` 注入；`autoupdate_test.go` 改断言 npx 形态；新增「名单外 adapter 两处都不调 npx」「前台超时」用例。
- [ ] 验证：`cd core && go test ./internal/cli/ -count=1`。

### S3 安装器共享核心

- [ ] `npm/cli/lib/installer-core.mjs`：删 `bootstrapSelf` 及 `install()` 末尾的调用；经 npx 成功时 stderr 打一行事后提示。
- [ ] 新增 `selfCommand(adapter, ctx, { pinVersion })`，`rerunInstallCommand` 与 install/status/uninstall 的后续命令提示改走它。
- [ ] 删 `upgrade` 子命令、`UPGRADE_HANDOFF_ENV`、`targetsForUpgradeScope`、用法与旗标说明；`silent` / `refreshing` 若无人再用一并删。
- [ ] `isNpxRun`、`ensureGlobalPackage` 保留（启动器 `npm/cli/lib/launcher.js` 还在用）。
- [ ] 测试：删 `npm/cli/test/upgrade.test.mjs` 与 `Taskfile.yml` 里对它的引用；`npx-bootstrap.test.mjs` 里「安装器成功后自落全局」改成「不落全局、stderr 有提示」；`plugin-exports.test.mjs` 的 `COMMANDS` 去掉 `"upgrade"`。
- [ ] 验证：`node --test npm/cli/test/*.test.mjs`。

### S4 五个入口

- [ ] `plugins/{pi,claude,codex,opencode,dsh}/src/install.mjs` 的解构导出去掉 `upgrade`；`plugins/dsh/src/install.mjs` 用法文本与 `:51`、`:97`、`:100` 附近的安装指引改 npx 首选。
- [ ] 各插件 `test/install.test.mjs` 删掉 upgrade 用例（pi 4、claude 5、codex 5、dsh 4、opencode 4 处命中）。
- [ ] 验证：每个宿主 `node --test plugins/<host>/test/`。

### S5 DSH 面板

- [ ] `plugins/dsh/panel/lib/index.js`：`npxExe()`、`cliVersion(dir)`（`specrune version` 去 `v`，失败回退面板包自身版本）、`runInstaller(host, args, dir, timeout)`；`hostStatus` / `runHost` 与全局宿主路由改经 npx；删 `missing` 与 `install` 提示字段；超时 status 60 s、install/uninstall 300 s。
- [ ] `plugins/dsh/panel/lib/client.js` 删 `row.missing` 分支。
- [ ] 测试：`test/hosts.test.mjs`、`test/source.test.mjs` 里锁 `hostExe`、`HOST_PKG`、`npm i -g` 的断言随实现改。
- [ ] 验证：WSL 干净 PATH 跑六个面板文件（命令见上）。

### S6 文档与帮助文本

- [ ] `README.md`、`npm/cli/README.md`、五个插件 README、`plugins/dsh/panel/README.md:19`：首选 `npx specrune-<host> install`，`npm i -g` 标为可选，删「落成 npm 全局」与 `specrune-<host> upgrade` 的说法。
- [ ] `core/internal/cli/misc.go` `initHelp()` 的安装指引改 npx 首选；`help_contract_test.go` 的 wanted 列表同步。
- [ ] 验证：`cd core && go test ./internal/cli/ -run Help -count=1`；`ffgrep "specrune-<host> upgrade|落成 npm 全局|specrune-\w+ upgrade"` 只剩历史归档命中。

### S7 规范

- [ ] `.specrune/spec/upgrade-contract.md`：`#installer-self-update` 一节改题改文（锚点不动），跟随链「按安装器版本分流」与「旧安装器」条删除。
- [ ] `.specrune/spec/npm/npm-distribution.md`：upgrade 渠道、安装器经 npx、跟随链三段改写；反模式条改为「非交互环境不得新装全局包（跟随链经 npx 取用安装器不在此列）」。
- [ ] `.specrune/spec/cli-contract.md` 删 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF` 行。
- [ ] `.specrune/spec/guides/platform-registry.md`：越界判据下补一句「adapter → 包名白名单是信任边界，不是安装表」；`:33-37` 安装器定位链加「经 npx 取用」。
- [ ] `.specrune/spec/plugins/dsh-panel-state.md`：三层表与部署顺序里「全局 npm 包」这一层改成 npx 缓存/指定版本取用。
- [ ] 验证：`specrune specs --check`；`cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`。

### S8 收口

- [ ] `Taskfile.yml`：`npm:test` 去掉 `upgrade.test.mjs`；`plugins:test` 面板一行补齐六个文件。
- [ ] `task pr` 全绿（Windows 原生的面板环境性失败用 WSL 结果作证）。
- [ ] 实机抽查（design.md「验证方式」）：隔离 `npm_config_prefix` 下 `npx --yes <tarball> install`，前后 `npm ls -g --depth=0` 不多出 `specrune-<host>`。

## 风险文件

| 文件 | 风险 | 处置 |
| --- | --- | --- |
| `npm/cli/lib/installer-core.mjs` | 五个入口共用，`install()` 行为不能被顺手改到 | `installer-core.test.mjs` 全绿之外，逐个入口跑 install 冒烟 |
| `core/internal/cli/autoupdate.go` | Windows 下 detached + `cmd /d /s /c` 的引号 | 沿用 `quoteWindowsArg` / `windowsCommandLine()`，不另拼字符串 |
| `plugins/dsh/panel/lib/index.js` | `source.test.mjs` 用正则锁代码形状 | 改实现的同时改断言，不留「跳过」 |
| `.specrune/spec/upgrade-contract.md` | 锚点被三处引用 | 只改标题文字，`{#installer-self-update}` 不动 |

## 回滚点

- 整体一个提交，revert 即回滚；新行为不写任何持久状态。
- 0.13.0 已落在用户机器全局的安装器包不处理，回滚后它们重新变得可用。
