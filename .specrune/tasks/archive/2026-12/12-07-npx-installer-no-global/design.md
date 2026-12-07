# 设计：安装器经 npx 一次性取用

## 结论

安装器包不再常驻。四个取用方（`specrune upgrade`、后台跟随链、DSH 面板、用户手工）统一用同一条命令取安装器：

```
npx --yes <包名>@<版本> <子命令> [参数]
```

包名只来自 CLI 内置的白名单，版本只来自 CLI 自身版本，两者都不取自项目目录里的状态文件。常驻的仍然只有 `specrune` CLI（Q1 不变）。

## 架构与边界

| 层 | 改动 | 不变 |
|---|---|---|
| 安装器共享核心 `npm/cli/lib/installer-core.mjs` | 删 `bootstrapSelf`、`upgrade` 子命令、交接环境变量；自身提示改 npx 形式 | `install` / `uninstall` / `status` 的行为、状态文件格式、`isNpxRun`、`ensureGlobalPackage` |
| 五个插件入口 `plugins/<host>/src/install.mjs` | 导出集合去掉 `upgrade`；DSH 用法文本 | adapter 定义、落点、模板 |
| CLI（Go）`core/internal/cli/` | 新增 adapter → 包名白名单；npm 渠道与跟随链改为生成 npx 命令；npx 定位 | 状态文件 schema、幂等与失败语义、`SPECRUNE_AUTO_UPDATE=0`、detached 机制 |
| DSH 面板 `plugins/dsh/panel/lib/` | 宿主管理经 npx；删 `missing` 状态 | 路由形状（`installed` / `error` 字段）、超时之外的调用方契约 |
| 规范与文档 | 五份规范、README 等口径同步 | 启动器落全局 CLI（Q1） |

边界没有移动：CLI 仍然不认识「怎么装某个宿主」，只负责把「哪个宿主落后了」翻译成一条 npx 命令；宿主差异全部留在安装器包里。

## 唯一的取用契约

| 取用方 | 命令 | 版本来源 | 运行方式 |
|---|---|---|---|
| `specrune upgrade`（npm 渠道） | `npx --yes <包名>@<CLI 目标版本> install --scope project --dir <项目根>` | 刚升到的 CLI 版本；CLI 已是最新时是自身版本 | 前台同步，输出透传，300 s 超时 |
| 后台跟随链 | 同上 | 当前 CLI 版本 | detached，写日志，不设超时（沿用） |
| DSH 面板宿主管理 | `npx --yes <包名>@<本机 CLI 版本> status\|install\|uninstall …` | `specrune version` 去掉 `v` 前缀；取不到用面板包自身版本 | 同步；status 60 s，install / uninstall 300 s |
| 用户手工 | `npx specrune-<host>[@<版本>] status\|uninstall` | 文档不钉版本 | 终端 |
| 安装器自己的提示 | 「重跑」钉本次运行的版本；事后 status / uninstall 不钉 | `adapter.version` | 终端 |

约束（全部来自 npm 官方文档与实测，见 prd Confirmed Facts）：

- 旗标在位置参数之前：`npx --yes <包>@<版本> …`。
- 必须显式 `--yes`： detached 进程没有 stdin，不能依赖「非 TTY 默认 yes」。
- 必须带 `@<精确版本>`：跟随链要求安装器与 CLI 同版本；带说明符的包名不会被当前项目的本地依赖截胡。
- 子进程环境带 `SPECRUNE_AUTO_UPDATE=0`：安装器内部调 CLI 时不许再触发跟随链。

## 数据流

```
                     ┌──────────────── specrune CLI ────────────────┐
宿主钩子 / 面板 ───▶ │ 读 .specrune/.state/plugins/*.json           │
                     │   adapter 名（不可信） + 记录的版本            │
                     │ 白名单过滤：adapter → 包名；名单外 → 跳过并说明 │
                     │ 落后判定：记录的版本 < CLI 版本                │
                     │ 定位 npx：PATH → exe 同级 → 同级 bin/          │
                     └───────────────┬──────────────────────────────┘
                                     │ npx --yes <包名>@<CLI 版本> install --scope project --dir <根>
                                     ▼
                       npm 缓存 _npx/<哈希>/node_modules/<包名>
                                     │ 已有的那份直接复用
                                     ▼
                       安装器 install（与 CLI 同版本）
                                     │ 调 specrune skills / init
                                     ▼
                       宿主文件 + 写回状态（版本 = CLI 版本）
```

变化只在「中间那一格」：以前跟随链定位的是 PATH 上的 `specrune-<adapter>`，现在定位的是 `npx`，安装器由 npx 按版本取。

## CLI（Go）

### 白名单

```go
// core/internal/cli/plugin_packages.go
package cli

// pluginPackages 是升级链唯一允许交给 npx 的包名。adapter 名取自项目目录里的
// 状态文件，经 npx 执行等于从 registry 取代码运行：名单外的名字不拼进命令行。
var pluginPackages = map[string]string{
	"claude":   "specrune-claude",
	"codex":    "specrune-codex",
	"dsh":      "specrune-dsh-host",
	"opencode": "specrune-opencode",
	"pi":       "specrune-pi",
}

func pluginPackageName(adapter string) (string, bool)
```

`autoUpdatePluginCandidate` 加一个 `pkg` 字段：`installedAutoUpdatePlugins` 填它，名单外的留空串。两个调用方各自处理空值：

- `specrune upgrade`（`npm.go`）：`Printf("%s: 不是已知宿主，跳过", adapter)`，不计失败。
- 跟随链（`outdatedAutoUpdatePlugins` → `runAutoUpdate`）：落后的名单外 adapter 进 `state.Skipped`，原因同上，不 spawn。

`TestPluginPackagesMatchPluginManifests` 读 `../../../plugins/*/package.json` 的 `name`，与 `pluginPackages` 的值集合逐项比对，多一个少一个都失败。

### 定位 npx

`findAutoUpdateInstaller(adapter)` 泛化为 `findToolNearSelf(name string) (autoUpdateInstaller, error)`，候选名 Windows 下为 `name + ".exe" / ".cmd" / ".bat"`，其它平台为 `name`；PATH → `os.Executable()` 同级 → 同级 `bin/`。两个调用点：

- 跟随链：包级变量 `resolveNpx = func() (autoUpdateInstaller, error) { return findToolNearSelf("npx") }`，测试可替换（取代 `resolveAutoUpdateInstaller`）。
- npm 渠道：`upgradeDeps.locateNpx func() (autoUpdateInstaller, error)`，零值走真实定位（取代 `locateInstaller` / `installerFor`）。

`autoUpdateInstaller` 这个类型名保留，少动测试；它是「一个可执行文件 + 是否经 cmd 包装」的通用形状。

### 命令构造

```go
func npxInstallCommand(adapter, pkg, version, repoRoot string, npx autoUpdateInstaller) autoUpdateCommand
// args: --yes <pkg>@<version> install --scope project --dir <repoRoot>
// manual: npx --yes <pkg>@<version> install --scope project --dir <quoteDisplayArg(repoRoot)>
```

`autoUpdateCommand` 加 `manual string` 字段；`manual()` 在它非空时直接返回，否则沿用旧逻辑（`specrune update --yes`）。日志与状态里显示的就是实际执行的命令。

### `specrune upgrade` 的 npm 渠道（`npm.go`）

```
upgradeNpmPlugins(deps, target, checkOnly):
  root := a.repoRootFrom("")
  不在项目内 → 提示「在项目根目录重跑 specrune upgrade，或运行 npx specrune-<host>@<版本> install」
  plugins := installedAutoUpdatePlugins(root)
  名单外 → 「%s: 不是已知宿主，跳过」
  outdated := 记录版本 < target 的名单内宿主
  checkOnly → 每个 outdated 打印「%s: %s -> %s」，返回
  outdated 为空 → 返回
  npx := deps.locateNpx()；失败 → 每个 outdated 一行「<包名>: 找不到 npx（需要 Node.js）；手动执行: <manual>」，返回错误
  每个 outdated：runAutoUpdateCommandSync(cmd, 300s, a.Stdout, a.Stderr)
    0 → 下一个；超时 / 启动失败 / 非 0 → 「<包名>: …」并计入失败汇总
```

删除：`npm root -g` 读取、`readPackageJSONVersion` 在这条路径上的调用、`runInstallerUpgrade`、退出码 2 分支。

`runAutoUpdateCommandSync` 加 `timeout time.Duration`，内部用 `exec.CommandContext`。已知限制：Windows 上经 `cmd /d /s /c` 启动时，context 超时只杀 `cmd.exe`，孙进程 `node` 可能残留；本任务的处置是记录在案，不引入 Job Object。

### 跟随链（`autoupdate.go`）

- 删除 `installerSelfUpdateVersion`、`installerSupportsSelfUpdate`、`manualPluginCommand` 的版本分支、`hints` 里的「旧安装器」一行。
- `runAutoUpdate` 开头定位一次 npx；定位失败时每个落后宿主进 `Skipped`，原因「找不到 npx（需要 Node.js）；手动执行: …」。
- 每个落后的名单内宿主恒一条 `npxInstallCommand(adapter, pkg, cliVersion, repoRoot, npx)`。
- 幂等、锁、先落盘再 spawn、失败不重试同一版本：全部不动。

## 安装器（JS）

删除项（`installer-core.mjs`，行号见 prd 代码位）：`bootstrapSelf` 与调用、`upgrade`、`targetsForUpgradeScope`、`UPGRADE_HANDOFF_ENV` 与交接、用法与旗标说明里的 upgrade、命令集里的 `upgrade`、upgrade 专属的旗标拒绝、`install()` 的 `silent` / `refreshing` 选项（只剩 upgrade 在用）。

新增一个小函数决定「怎么称呼自己」：

```js
// 经 npx 运行时用户没有 specrune-<host> 这个命令，提示里只能给 npx 形式。
function selfCommand(adapter, ctx, { pinVersion = false } = {}) {
  if (adapter.packageName && isNpxRun({ env: ctx.env, moduleUrl: adapter.moduleUrl })) {
    return ["npx", adapter.packageName + (pinVersion ? "@" + adapter.version : "")];
  }
  return [commandName(adapter)];
}
```

- `rerunInstallCommand` 用 `selfCommand(adapter, ctx, { pinVersion: true })`：重跑必须还是本次这份代码。
- 卸载与 status 的后续命令提示用 `selfCommand(adapter, ctx)`。
- `install` 经 npx 成功后，stderr 一行：`安装器经 npx 取用，未装进 npm 全局；之后：npx <包名> status | uninstall`。`--json` 时 stdout 只有 JSON。
- 用法文本删除 upgrade 两行；`upgrade` 落到未知命令分支，退出 2。
- 五个入口导出 `{ install, uninstall, status, parse, main }`；DSH 的用法文本（`plugins/dsh/src/install.mjs:97-126`）同步。

## DSH 面板（JS）

```js
const npxExe = () => subprocess.resolveExecutable(process.platform === "win32" ? "npx.cmd" : "npx");
// 与 npmRun 解析 npm.cmd 同一条路；解析方式沿用现有做法。
const cliVersion = async (dir) => {
  // specrune version 输出形如 v0.13.0
  …去前导 v；失败回退面板包自身版本…
};
const runInstaller = async (host, args, dir, timeout) =>
  runExe(dir, npxExe(), ["--yes", `${HOST_PKG[host]}@${await cliVersion(dir)}`, ...args], timeout);
```

- `hostStatus`：`runInstaller(host, ["status", ...scopeArgs, "--json"], dir, 60_000)`；任何失败 → `{ installed: false, error }`。`missing` 与 `install` 提示字段删除。
- `runHost`：install / uninstall 都走 `runInstaller(…, 300_000)`；不再 `npm i -g` / `npm rm -g`。
- 找不到 `specrune` CLI（`specruneExe()` 落到裸名且执行失败）→ `error`，文案提示先装 CLI（`npx specrune init`）。
- 前端 `client.js:3457` 删 `row.missing` 分支。
- 一个请求里多个宿主的版本只解析一次。

## 兼容与迁移

| 场景 | 结果 |
|---|---|
| 机器上已有全局 `specrune-<host>`（0.13.0 留下的） | 手工命令照常可用；CLI 不再读、不再升它；用户可自行 `npm rm -g` |
| 新安装器 + 旧 CLI（0.13.0） | 旧跟随链在 PATH 上找不到安装器 → 记 skipped（与今天没装安装器一样）；升 CLI 后恢复 |
| 旧安装器 + 新 CLI | 新 CLI 不再调用安装器的 `upgrade`，不触发它的退出码 2 |
| 全局 scope（`-g`）安装 | 自动链从不覆盖，仍靠手工 `npx specrune-<host>@latest install` |
| 离线 | 升级与面板宿主管理不可用；今天同样要联网，只少了「全局安装器恰好是目标版本」这个特例 |
| 状态文件 schema | 不变；`Skipped` 里多一种原因文本 |

## 失败模式

| 条件 | `specrune upgrade` | 跟随链 | 面板 |
|---|---|---|---|
| 名单外 adapter | 打印跳过，不计失败 | 进 skipped，不 spawn | 不适用 |
| 找不到 npx | 每宿主一行手动命令，计入失败汇总 | 进 skipped，带手动命令 | `error` |
| npx 非 0（含 404、网络） | 透传输出，计入失败汇总 | 记 `failed` 与 stderr 尾部，该版本不再重试 | `error` |
| 超时 | 300 s 后终止，计入失败汇总 | 不设超时 | `error` |
| 安装器内部失败（技能没装上） | 安装器退出 1，同上 | 同上 | 同上 |
| 没有 `specrune` CLI | 不适用（自己就是） | 不适用 | `error`，提示 `npx specrune init` |

## 权衡

- **少一个全局包，多一次 npx 解析**：暖缓存 1.2–2.6 s，冷缓存更久。升级和宿主管理本就是低频操作，值得。
- **白名单 vs 「CLI 不认识宿主」**：白名单让 CLI 里出现五个包名。它只做安全过滤，不做安装决策；新宿主本来就要与 CLI 同版本发布，不增加发版约束。
- **删除 `upgrade` 子命令**：显式全局安装安装器的用户失去原地升级，改为 `npx … install` 或 `npm i -g <包名>@latest`。调用方只有 CLI，而 CLI 已不再走这条路。
- **前台加 300 s 超时**：今天没有超时，卡住的 npx 会让 `specrune upgrade` 永远挂着；代价是慢网络下的大包下载可能被误杀，手动命令随失败信息给出。

## 回滚

一个提交整体 revert。不留持久残留：npm 全局没有新增写面，npx 缓存可丢，状态文件 schema 不变。revert 后 0.13.0 的行为原样恢复（安装器经 npx 成功后自落全局、CLI 读全局包版本并调 `upgrade`）。

## 决策摘要

| 决策 | 选择 | 原因 | 代价 / 权衡 | 影响范围 | 重新评估条件 |
|---|---|---|---|---|---|
| D1 安装器是否常驻 | 不常驻，四条路径经 `npx --yes <包名>@<版本>` 取用 | 用户要的正是去掉多余的全局包；安装器只在装/升/卸时用，没有常驻的时延约束 | 每次取用联网解析 1–3 s | installer-core、npm.go、autoupdate.go、DSH 面板、全部文档 | 安装器变成每轮钩子都要跑的东西 |
| D2 安装器的 `upgrade` 子命令 | 删除 | 唯一调用方是 CLI 的 npm 渠道，该渠道已改 npx；保留等于维护一条无人走的原地升级路径 | 显式全局安装者改用 `npm i -g <包名>@latest` | installer-core、五个入口、upgrade 相关测试 | 重新出现「必须原地升级已装包」的调用方 |
| D3 包名来源 | CLI 内置 adapter → 包名白名单 | adapter 名来自项目目录，经 npx 会变成从 registry 取代码执行；不设白名单等于把执行权交给克隆来的仓库 | CLI 里出现五个宿主包名；新宿主要随版本集加表 | 新文件 plugin_packages.go、两个调用方、platform-registry 规范 | npm 提供「只允许某个发布者/范围」的执行约束 |
| D4 版本 | 钉 CLI 版本 | 跟随链与 npm 渠道要求安装器与 CLI 同版本；`@latest` 可能比 CLI 新 | registry 上没有该版本时 404；发布脚本已保证父包最后发 | 命令构造 | 安装器与 CLI 解除同版本发布 |
| D5 npx 定位 | PATH → exe 同级 → 同级 bin/ | 与现有安装器定位同一形状；npm 全局安装的 CLI 与 `npx.cmd` 同目录 | standalone 渠道且无 Node 时找不到，给手动命令与「需要 Node.js」 | findToolNearSelf | CLI 自带 npm 运行时 |
| D6 超时 | 前台 300 s，detached 沿用不设 | 前台没有超时会让 upgrade 挂死；detached 今天就不设 | 慢网络误杀；Windows 下 cmd 包装的孙进程可能残留 | runAutoUpdateCommandSync | 需要可靠的进程树终止时引入 Job Object |
| D7 面板钉哪个版本 | 本机 CLI 版本，回退面板包版本 | 面板的宿主管理与跟随链同一语义：插件跟 CLI 走 | 多一次 `specrune version` 调用（每请求一次） | DSH 面板 | 面板与 CLI 版本脱钩 |
| D8 文档首选 | `npx specrune-<host> install` 首选，`npm i -g` 可选 | 与新行为一致，新机器只多一个 `specrune` | 老用户要改习惯 | README 等 | — |

## 备选方案

| 方案 | 结论 | 放弃原因 |
|---|---|---|
| 保留 `bootstrapSelf`，只是默认关闭 | 不采用 | 用户明确要安装器不落全局；关闭后事后路径仍找不到安装器，等于没解决 |
| CLI 加 `specrune plugin <cmd> <host>` 门面 | 不采用 | 触碰 11-25 已取消的 R2 边界（CLI 里出现具体平台名的安装面）；可作独立后续提案 |
| 包名按 `specrune-<adapter>` 推导，不建白名单 | 不采用 | DSH 包名对不上；adapter 名不可信，经 npx 即代码执行 |
| 状态文件里写 `packageName`，CLI 照着调 | 不采用 | 状态文件在项目目录内，不可信，等于让仓库指定要执行的包 |
| 把安装器 go:embed 进 CLI | 不采用 | 11-25 已取消的 R4：推翻三天前的插件拆分，约 6000 行 JS 要重写成 Go |
| 保留 `upgrade` 供显式全局安装的用户 | 不采用 | 没有调用方；维护两条升级路径的交接与版本分流正是 12-05 任务的复杂度来源 |
| 事后路径用 `@latest` 不钉版本 | 不采用 | 安装器可能比 CLI 新，状态格式与 `REQUIRED_CORE_VERSION` 校验都会打架 |
| 反转 Q1，让 `npx specrune init` 也不落全局 CLI | 不采用 | 宿主每轮 spawn CLI，桥只等 1.5 s，npx 慢 6–13 倍 |
| pnpm dlx / yarn dlx / bunx 适配 | 不采用 | Out of Scope；npx 随 Node 自带，覆盖面最大 |

## 验证方式

- 单元：假 `npx` 脚本记录 argv 与环境（Go、JS 两侧各自现有的假 npm 手法）；白名单防漂移测试；面板断言 npx 调用形态与超时。
- 全量：`go test ./...`、`go vet ./...`、`npm/cli`、五个插件、DSH 面板的 `npm test`、`specrune specs --check`。
- 实机（Windows，Node 经 scoop 安装，`npx.cmd` 与 `node.exe` 同目录）：隔离 `npm_config_prefix` 下 `npx --yes specrune-pi@<版本> install --scope project --dir <临时项目>`，断言全局只剩 `specrune`；在临时项目里放 `.specrune/.state/plugins/pi.json` 记旧版本后跑 `specrune upgrade`，断言状态版本前进；再放一份 `evil.json`，断言只打印跳过。
