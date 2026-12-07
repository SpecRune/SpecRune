# npm 分发

> 覆盖 npm 包的物理布局、平台映射、启动器契约、打包与发布脚本、安装形态识别。

> 本文的「平台」是 OS/arch（`specrune-<os>-<arch>`）。宿主插件是另一组独立包：
> `specrune-opencode` / `specrune-pi` / `specrune-dsh-host` / `specrune-claude` /
> `specrune-codex`，各自带运行时 glue 与安装器；CLI 不直接安装或更新它们（升级链只是经
> npx 取用安装器，宿主文件由安装器落），只通过 `protocol` 与后端命令面协作。安装器包不常驻，
> npm 全局只剩 `specrune`，首选 `npx <包名>[@<版本>] <子命令>`（契约见
> req:upgrade-contract#installer-self-update，包名记法见 req:guides/platform-registry#installer-package-names）。面板 `specrune-panel` 是 `specrune-dsh-host` 内的
> 嵌套目录，不是独立发布的包。

## 包模型 {#package-model}

- 父包 `specrune` 含 JS 启动器与安装器共享核心 `npm/cli/lib/installer-core.mjs`；6 个平台包
  `specrune-<os>-<arch>` 各含一个 Go 二进制。
- 5 个插件安装器包（`specrune-opencode` / `specrune-pi` / `specrune-dsh-host` /
  `specrune-claude` / `specrune-codex`）也由 stage/publish 统一打包发布，注入同一 tag 版本。
  `specrune-dsh-host` 的 `files` 携带嵌套 `panel` 目录，不单独发布 `specrune-panel`。
  **插件包不带 CLI**：不声明 `dependencies.specrune`，也不在运行时携带二进制；
  整机共用一份全局安装的 `specrune`。stage 把共享核心 `npm/cli/lib/installer-core.mjs`
  与平台表 `npm/cli/lib/platforms.cjs` 复制成每个插件包内的 `lib` 目录（`copySharedLib()`），
  插件包的 `files` 必须含 `"lib"`，否则 `npm pack` 会把这层依赖丢掉、发布后的插件
  在 import 阶段直接失败。五个插件的安装器（如 `plugins/opencode/src/install.mjs`）
  只保留 adapter 差异（落点、模板、settings/hooks 合并），通用编排从随包的 `lib` 目录里的安装核心导入（仓库里源头是
  `npm/cli/lib/installer-core.mjs` 与 `npm/cli/lib/platforms.cjs`）；入口仍是
  `specrune-<adapter>`（显式写 `install` 等价），stage 不新增包、不改包数量与发布顺序。adapter 契约中的 `defaultScope` 决定
  裸跑 `install` / `status` / `uninstall` 的默认 scope：opencode / pi / claude /
  codex 为 project，dsh 为 global；`-g` 等价 `--scope global` 且与 `--scope`
  互斥，不带 scope 的 install 会沿用已安装的 project / global，其它命令优先
  project、两处都装时报冲突。
  **无参数语义与 Go 主 CLI 不同**：`req:core/cli-command-surface#exit-code-table` 规定 `specrune` 无参数
  退出 0 并打印帮助；宿主安装器（`specrune-<adapter>`）不带子命令时等价 `install`
  （无参数，或只带 `-g`、`--developer` 这类选项；`-h` / `--help` 除外），让
  `npm i -g <插件包> && <安装器>` 一条链装完。安装器在写盘前打印本次 scope 与目标
  目录；只读的入口是 `help` / `-h` / `--help`、`--version`、`status` 与 `--dry-run`。两条规则
  服务于不同入口，不要合并。
  project 安装缺 `.specrune/workflow.md` 时，共享核心
  先调用自带二进制执行 `specrune init --dir <项目根> [--developer <名字>]`，失败
  则不写宿主文件；`--dry-run` 只打印计划，不 init、不写盘。
  旧版 `specrune` 缺少该文件时，安装器提示升级 `specrune`。
  安装器对追踪旗标只透传、不解析；两道入口的归一、告警与退出码分工见附录「追踪旗标透传」。
  升级覆盖的判据是「安装器状态或项目 `.specrune/.template-hashes.json` 记录的
  内容与磁盘一致」——旧版 init/update 管理过的宿主文件没有安装器状态，但项目
  清单仍能证明用户没改过；两处都对不上则保留并列出，`--force` 覆盖前把原文件
  备份为 `<文件名>.bak`。
  **CLI 落点统一**：五个 adapter 都把"机器上那份 specrune"的绝对路径写进宿主文件
  （Claude/Codex 的 hook 命令、OpenCode/Pi 注入的 `BUNDLED_SPECRUNE`、DSH 状态文件的
  `cliPath`），谁都不复制二进制、谁都不在宿主根建 `specrune` 子目录。
  - Claude：hook 命令是 `"<全局 CLI>" hook-claude`；旧版留下的 `<claude-root>/specrune/`
    在卸载时清掉，安装不再创建。
  - Codex：`<项目>/.codex/hooks.json` 里写 `"<全局 CLI>" codex-hook`；旧版写在项目
    `.codex` 下的 specrune 副本目录同样只清不建。
  - OpenCode / Pi：global 注入绝对路径；project 保留占位符（宿主文件随仓库提交，
    绝对路径换台机器即失效），本机路径写进 `.specrune/.state/plugins/<adapter>.json`
    的 `cliPath`（`.state/` 在 gitignore 内）。
  - DSH：写进 `<中立目录>/specrune-install.json` 的 `cliPath`，`locate.js` 与面板
    都先读它；旧版 `<中立目录>/bin/` 副本卸载时清掉。
  安装期的解析顺序是 `SPECRUNE_BIN` → PATH → `npm root -g` 推出的平台包二进制 →
  旧 DSH 中立目录（迁移档），每档都校验"存在且是文件"。npm 全局档要同时认两种布局：
  提升（`<root>/<平台包>`）与 `npm i -g` 默认的嵌套
  （`<root>/specrune/node_modules/<平台包>`，用 `require.resolve` 以 `specrune`
  包根为锚解析）。找不到时分两种情况（**只在
  安装期**，运行期绝不探测 npm）：交互终端且非 `--dry-run`、不在 CI 里 → 当场
  `npm i -g specrune@<同版本>` 补装并重探，补装后版本仍旧则告警；否则打印
  手打命令并非 0 退出，一个宿主文件都不写。找到但版本低于本插件要求时同理：能装就
  装，不能装只告警继续用旧的（自动升级是 detached spawn，必然非 TTY，这里硬失败
  会把项目安装搞挂）。`EACCES` / `EPERM` 不重试，直接给"在权限足够的终端里手动执行"。
- Windows 上拼 `cmd /d /s /c` 前必须把经 PATH 解析的 `.cmd` / `.bat` 命令名换成
  绝对路径：cmd 不展开被引号包住的裸命令名，批处理里的 `%~dp0` 会退化成当前工作
  目录，npm 的 shim 因而去当前仓库找 npm 本体并以 `MODULE_NOT_FOUND` 崩溃。
- 平台包声明 `os` / `cpu` / `preferUnplugged`，不写 `exports`。
- 平台包的 `bin` 键是 `specrune-native`。它只用于让 npm 安装时恢复可执行位；
  键不能叫 `specrune`，否则会与父包的全局 shim 抢链接，启动器可能被覆盖。
- 父包 `optionalDependencies` 精确锁同版本，不用 `^`。
- 版本唯一来源是 git tag：包版本去掉 `v`，产物名保留 `v`。
- 许可证为 MIT：仓库根 `LICENSE` 是唯一文本来源，包元数据 `license` 为 `MIT`。
  stage 时把 `LICENSE` 复制进父包与每个平台包的根目录——npm 只自动收录包根目录的
  LICENSE，仓库根那份不会进 tarball。GitHub Release 同样附一份 `LICENSE`。

## 平台映射 {#platform-matrix}

| Node 平台 | npm 包 | 二进制 |
| --- | --- | --- |
| linux-x64 | `specrune-linux-x64` | `bin/specrune` |
| linux-arm64 | `specrune-linux-arm64` | `bin/specrune` |
| darwin-x64 | `specrune-darwin-x64` | `bin/specrune` |
| darwin-arm64 | `specrune-darwin-arm64` | `bin/specrune` |
| win32-x64 | `specrune-windows-x64` | `bin/specrune.exe` |
| win32-arm64 | `specrune-windows-arm64` | `bin/specrune.exe` |

包名与二进制名的唯一出处是 `npm/cli/lib/platforms.cjs`（`platformPackageName` /
`cliBinaryName` + `PLATFORM_OS` 映射）：`installer-core.mjs` 直接 import 并复出口，
`npm/stage.mjs` 也读它。`npm/cli/lib/launcher.js` 的 `TARGETS` 是启动器自己的解析表
（另含 `os`/`cpu`/`goos`/`goarch` 元数据），由 `npm/stage.test.mjs` 与现算函数逐项
对账，漂移即测试失败。

四份宿主运行时（`plugins/pi/src/extension.ts`、`plugins/opencode/src/plugin.ts`、
`plugins/dsh/locate.js`、`plugins/dsh/panel/lib/index.js`）**保持极小镜像而不 import**：
包内 `lib` 目录只在 stage 出来的产物里存在，仓库内 link 形态的扩展是从源码目录加载的，硬
import 会让开发态直接加载失败。镜像同由 `npm/stage.test.mjs` 对账：键集合与
`launcher.TARGETS` 相等、每个 specrune 三元分别等于 `cliBinaryName("win32")` /
`cliBinaryName("linux")`、写反形态与拼写变体都算失败。

包名用 `windows` 而非 `win32` 是 npm 的硬约束：新包名带 `win32` 会被判成垃圾名，
`npm publish` 直接回 403 `Package name triggered spam detection`，重试无用（git-cliff
等包有过同样遭遇）。平台包元数据里的 `os` 字段反过来必须是 Node 的平台名 `win32`，
写成 `windows` 会让 npm 在任何平台都不安装该包。两者是两个不同命名空间，不要统一。

## 启动器 {#launcher-contract}

- `require.resolve("<pkg>/package.json")` 定位平台包，兼容 npm / pnpm / Bun 的
  `node_modules` 布局。
- spawn 使用 `stdio: "inherit"`；参数、退出码、信号原样透传。
- 注入 `SPECRUNE_LAUNCHER=npm`，供 `upgrade` 识别安装渠道。
- 经 npx 运行时（`npm_lifecycle_event=npx`、`npm_command=exec`、自身包根含 `_npx` 段，
  三者任一，判定函数是安装核心的 `isNpxRun`）启动器在执行命令之前先调安装核心的
  `ensureGlobalPackage` 把自己落成稳定安装：`SPECRUNE_BIN` 指的那份存在即认（
  「就要这一份」，不比版本、不探测、不装）；否则按 PATH（跳过含
  `_npx` 的条目）→ `npm root -g` 找 `specrune`，版本不旧于启动器就直接用；没有
  或更旧时，交互终端（`stdout.isTTY && !env.CI && !--dry-run`）当场 `npm i -g specrune@<启动器
  版本>`，否则只打印命令。结果（`present / installed / hinted / failed / skipped`）
  与进度行都只写 stderr（`--json` 的 stdout 保持纯 JSON），并以
  `SPECRUNE_NPX_BOOTSTRAP` 注入子进程。启动器仍执行手头这份
  副本、不重执行稳定副本（每次 npx 运行多一层转发换不来收益）；`version` / `help`
  这类只读入口不触发引导。
- 缺平台包或版本不一致时给可操作报错，退出 1，不打印堆栈。
- POSIX 下 best-effort `chmod 0755` 兜底。

## 打包 {#stage-contract}

- `node npm/stage.mjs --tag v0.8.0` 从
  `bin/specrune_<tag>_<goos>_<goarch>[.exe]` 与 `plugins/` 生成 `dist/npm/` 十二个包。
- 插件包按各自 `plugins/<source>/package.json` 的 `name` 建目录、按 `files` 白名单复制并注入 tag 版本；
  `files` 缺失时整包复制（排除 `node_modules` / `test` / `tests`），并复制根 `LICENSE`。
- 父包 `files` 必须保留 `npm/cli/lib/`：`npm/cli/lib/installer-core.mjs` 与
  `npm/cli/lib/platforms.cjs` 是五个插件安装器的共享核心，漏掉会让发布后的插件在
  import 阶段失败。`copySharedLib()` 把它们复制成每个插件包内的 `lib` 目录，所以插件包的
  `files` 必须含 `"lib"`（漏写时 `npm pack` 只收 12 个文件，产物少一层依赖）。
  `npm/stage.test.mjs` 断言产物里两个文件都与仓库源逐字节一致。
- 6 个平台产物缺一即失败，且不写任何包。
- `.specrune-npm-stage` 标记同时记录 `version` 与 `packages` 清单（父包 + 6 平台包 +
  5 插件包）。publish 只认这份清单，不回读仓库源码。
- 输出目录非空且没有 `.specrune-npm-stage` 标记时拒绝清空；`--out` 不能是仓库根、
  仓库根的上级、`npm/` 源码目录，也不能与 `--artifacts` 互相包含。
- `task npm:stage` 要求 HEAD 正好在 tag 上；本地试打包直接跑
  `node npm/stage.mjs --tag v0.0.0-test`。
- `dist/` 是构建产物，不入库。

## 发布 {#publish-contract}

- `node npm/publish.mjs [--dir dist/npm] [--tag latest] [--dry-run]` 发布 stage 产物。
- 发布计划只读 `--dir` 下各包的清单文件与 `.specrune-npm-stage` 清单，不回读
  `plugins/` 源码；清单缺项、版本漂移或包目录缺失时给可操作报错。
- 顺序：平台包与插件包按包名排序，父包最后。任一包失败即中止，不碰父包。
- 幂等：发布前查 `npm view <pkg>@<version> version --json`。同版本跳过；只有 `E404`
  视为未发布；网络或认证错误中止，不盲目重试。
- **发布后 registry 可能短暂显示 `0.0.0-stage` 占位或查不到新版本**：这是 registry
  登记与 CDN 传播延迟，不代表发布失败。以完整 packument 的 `time` 出现目标版本、或
  `https://registry.npmjs.org/<包>/<版本>` 返回 200 为准；`npm view` 可能延迟数分钟。
- `--dry-run` 只打印计划，不查 registry、不发布。
- `--tag` 允许 `latest` / `next` / `beta.1`；语义化版本范围（`1.2.3`、`x.x`、`^1`）拒绝。
- `.github/workflows/release.yml` 在 GitHub Release 之后执行 stage 与 publish。`NPM_TOKEN` 缺失时用
  `::error::` 退出 1；npm 失败只让 job 变红，不回收已建的 Release。
- 预发布 tag（含 `-`）发 `next`，稳定 tag 发 `latest`。
- Actions 不可用时的本地入口：`task release:npm:stage TAG=vX.Y.Z` 生成 `dist/npm/` 并打印
  dry-run 计划，`task release:npm:publish TAG=vX.Y.Z CONFIRM=yes` 才真正发布。stage 与
  publish 刻意分离，publish 只认 stage 标记，重复执行按 registry 幂等跳过已发布版本。
- 私有仓不生成 provenance。仓库转公开后再改用 Trusted Publishing。

## 自动测试覆盖 {#ci-coverage}

- npm 相关测试跑在两条流水线上，命令都来自 `task pr`：
  `.github/workflows/ci.yml`（PR 与直推 `master`）与 `.github/workflows/release.yml`
  （推 `v*` tag，构建前）。两者都在 Node 24（`setup-node@v7`）下执行
  `node --test npm/stage.test.mjs npm/publish.test.mjs npm/migration.test.mjs npm/cli/test/installer-core.test.mjs npm/cli/test/global-cli.test.mjs npm/cli/test/launcher.test.mjs npm/cli/test/npx-bootstrap.test.mjs`
  （`task pr` 的 `npm:test` 一步）。本地等价入口是 `task npm:test`。
  `launcher.test.mjs` 与 `npx-bootstrap.test.mjs` 覆盖 npx 引导：判定信号、
  `ensureGlobalPackage` 的五种结果、启动器注入 `SPECRUNE_NPX_BOOTSTRAP`、
  安装器经 npx 成功后不落全局且 stderr 给出事后提示。
  `npm/migration.test.mjs` 覆盖共享 CLI 的解析顺序（`SPECRUNE_BIN` → PATH →
  `npm root -g` → 旧 DSH 目录）、缺 CLI 时"交互就装 / 非交互就失败"、以及版本落后
  时的降级语义；它用假 `spawnSync` 与假 PATH，从不真的跑 npm。
- 单测覆盖 stage 的产物结构、标记与输出路径守卫，publish 的发布顺序、幂等判定与
  dist-tag 校验，以及安装器的共享 CLI 解析 / 补装语义。这些断言不进 `task test`：
  Go 门禁不该依赖 Node。
- 原 `npm-smoke` 三平台安装冒烟不再恢复：它要起三平台矩阵，是额度消耗最大的部分。现有门禁
  不覆盖「stage → pack → 隔离 prefix 安装」这一层；需要时在本地执行
  `task release VERSION=v0.0.0-test` → `node npm/stage.mjs --tag v0.0.0-test` → `npm pack` →
  隔离 prefix 安装，再跑 `specrune version`。
- 两条流水线都不跑 `npm pack` 与真实安装：那需要 6 个平台产物和三平台矩阵，成本不再由
  GitHub Actions 承担。

## 安装形态识别 {#install-awareness}

- 判定在 `core/internal/specrune/installchannel.go`：启动器注入的
  `SPECRUNE_LAUNCHER=npm` 优先；否则看可执行文件路径是否含 node_modules 段；
  都不是则 standalone。
- `upgrade` 在任何网络请求之前把 npm 安装转到 npm 升级链（`npm view` / `npm i -g`，
  再经 `npx --yes <包名>@<同一版本> install --scope project --dir <项目根>` 把项目内已装的
  宿主插件钉到同一版本；安装器包不落 npm 全局），`--check` 只走 npm、不碰 GitHub。
  共享 CLI 之后这条更要紧：五个宿主指向的是同一个可执行文件，绕过 npm 直接替换它会让
  npm 的 shim 与平台包记录脱节（req:upgrade-contract#installer-self-update）。
- `init` 从 npm 的 `_npx` 缓存目录运行、且没有 `SPECRUNE_NPX_BOOTSTRAP`（绕过启动器
  直接执行缓存里的二进制）时只在 stderr 提示 `npm i -g specrune`，不再拒绝；经启动器
  来的 npx 运行已由启动器引导过，不重复提示。
- 安装器经 npx 运行（`npx <包名> install`）时**不落 npm 全局**，成功后在 stderr
  末尾给一行事后提示（`npx <包名> status | uninstall`），提示不改退出码；`--json` 的
  stdout 仍只有 JSON。安装器给出的后续命令随运行形态变：经 npx 运行时，重跑本次安装的
  命令、`status`、`uninstall` 都是 `npx <包名>[@<版本>] …`（重跑提示钉本次运行的版本，
  事后提示不钉）；非 npx 运行时仍是 `specrune-<host> …`。npx 引导只剩启动器把 CLI
  `specrune` 落成全局这一处（见 §launcher-contract），安装器自己不再调 `ensureGlobalPackage`。
- `doctor` 人读输出「安装渠道」，`--json` 增加 `installChannel`。
- `doctor` 另报「共享 CLI」：`sharedCli` / `sharedCliVersion`（当前进程自己的可执行
  文件与版本），并把 `.specrune/.state/plugins/<adapter>.json` 记录的 `cliPath` 归组
  比对——**只比路径**（CLI 全局唯一，各宿主版本天然一致；且记录里的 `version` 是插件
  版本，与 CLI 版本不可比），多组时列「谁指向哪」，另报"记录的文件已删"、"没有记录
  CLI 路径（旧版安装）"，以及照 `cliPath` 推出来的旧版空壳
  `<...>/node_modules/specrune`（只提示，不自动删）。路径比较走字符串 + Windows
  大小写折叠 + `os.SameFile`，认 symlink 与 shim。**范围只到 project 安装**：global 装的
  记录在宿主目录的 `<宿主根>/specrune-install.json`，`doctor` 不跨宿主扫盘，所以
  global-only 的机器上看不到这一行——是范围，不是故障。
- 宿主运行时定位顺序（四份实现同一契约，`SPECRUNE_BIN_APP` 只有 DSH 壳有）：
  `SPECRUNE_BIN_APP` → `SPECRUNE_BIN` → 安装期写入的绝对路径（OpenCode/Pi 的注入值、
  DSH 状态文件的 `cliPath`）→ 旧版副本（OpenCode/Pi 向上找 `node_modules` 的平台包、
  DSH 的旧 `<中立目录>/bin/`）→ `$DSH_HOME/specrune/bin`（仅 DSH）→ 裸名。
  PATH 排在安装期写入的绝对路径**之前**：那条路径一旦写死，用户换安装方式（scoop、
  `npm i -g`、自建 bin、新版本）就全部失效，症状是「换了新版本、注入却永远走旧的那份」，
  且没有任何报错可追——而 PATH 是用户唯一能自己拨动的杆杆。显式覆盖仍优先于 PATH：
  `SPECRUNE_BIN` 是「就要这一份」的意图，PATH 是「不确定时按环境走」的默认。
  平台包档与旧副本档是迁移期兜底，下个大版本删。运行期不做 npm 探测——每轮 hook
  都是新进程，spawn 一次 npm 实测 200–500ms，会把这层延迟翻倍。
- Windows：`.cmd` / `.bat` 不能被 `spawn` / `execFile` 直接执行（Node 抛 `EINVAL`）。
  OpenCode/Pi 的 `findOnPath` 命中 shim 后走 `cmd /d /s /c`；DSH 宿主桥统一用
  `specruneSpawnPlan()` 拿计划再 spawn，超时用 `taskkill /T /F` 杀整棵进程树
  （只杀 cmd.exe 会把真正的 CLI 留成孤儿）；DSH 面板把路径交给 DSH 自己的
  `subprocess` 服务，不重复包装。PATH 档在 win32 上自己按 `specrune.exe` →
  `specrune.cmd` → `specrune.bat` 找绝对路径，因为 CreateProcess 对裸名只补 `.exe`；
  面板不包 cmd.exe，所以它的 PATH 档只认 `specrune.exe`，只有 `.cmd` 时落回裸名交给
  `resolveExecutable`。
- 安装器找不到共享 CLI 时**不**注入空串、不落半装状态：交互环境当场补装，否则打印
  `npm i -g specrune` 并非 0 退出（见 §package-model）。
- **项目安装自动跟随**：`.specrune/.state/plugins/<adapter>.json` 的 `version` 与
  `cliPath` 是机器本地基准。`hook-serve` 检测到插件版本落后时，定位 `npx`（PATH →
  当前 exe 同级 → 同级 `bin/`）并 detached spawn
  `npx --yes <包名>@<CLI 版本> install --scope project --dir <项目根>`，不设超时；包名只取
  CLI 内置的 adapter → 包名白名单，名单外的 adapter 跳过并说明原因，不 spawn；安装器仍按
  状态哈希判定覆盖，不加 `--force`；找不到 `npx` 时只写状态与手工命令。插件文件更新后必须重启宿主才加载
  （req:upgrade-contract#auto-update-contract）。

## 反模式 {#anti-patterns}

- 用 `postinstall` 下载二进制：pnpm 10 默认拦截依赖的生命周期脚本。
- 单包塞 6 个平台二进制：每个用户下载约 95 MB。
- 在 `npm/cli` 里直接 `npm publish`：模板标了 `private: true`，产物由 stage 摘掉。
- 平台包声明 `exports`：启动器要解析包清单子路径。
- 插件包声明 `dependencies.specrune`：会把约 60 MB 的二进制塞进五个插件包，且与
  "整机共用一份"的落点契约冲突。
- 在非交互环境里**新装**全局包：CI 与 `--dry-run` 里既没终端可确认、也没人看回滚，
  装失败会把整条安装流程拖死。判定是 `stdout.isTTY && !env.CI`，不满足就只打印安装
  命令，不装：找共享 CLI 的安装器因此失败（不落半装状态）；npx 引导（只剩启动器把 CLI
  `specrune` 落成全局）只是附加动作，提示后继续。**已安装包的原地升级不在此列**：
  `specrune upgrade` 把已全局安装的 `specrune` 钉到目标版本，非交互也执行，且永不新装。
  跟随链与 npm 渠道对宿主插件的升级都不写 npm 全局（经 npx 取用，见
  req:upgrade-contract#installer-self-update）。
- 把平台表抄进运行时却不对账：包内 `lib` 目录只在 stage 产物里存在，镜像不可避免，但镜像
  必须被 `npm/stage.test.mjs` 钉住，否则改名、写反都不报错。

## 附录

### 追踪旗标透传（说明）

同一处还透传追踪旗标：`--tracker` / `--tracker-type` / `--tracker-owner` /
`--tracker-project` / `--tracker-token-env` / `--tracker-base-url` 原样拼进
`init` 参数——「安装器只透传，解析与落盘都在 init」是 `--developer` 已确立的纪律，
追踪旗标进共享核心而不是 per-adapter `adapter.options`（后者是宿主私有旗标的位置，
如 dsh 的 `--home`）。不传这些旗标时 `init` 参数数组逐字不变。安装器侧只做形态
校验（`--tracker` 值域；online 时 `--tracker-type` / `-owner` / `-project` 三件套
齐不齐），语义权威仍是 `tracker.Config.Validate()`；非交互自动 init 走
`init` 的非交互分支（不给 `--tracker` 就什么都不写）。安装器不需要 `--no-probe`：
`init` 只在两处看一眼 git remote——新建追踪段且平台/owner/repo 有空位时（旗标齐全就连
`git` 都不跑），以及段已存在但字段有空位时回填；自动 init 不带追踪旗标
且目录里还没有 `external_tracker` 段，探测根本不会被触发。用户在仓库里跑
`init --tracker online` 时拿到 remote 里的坐标是预期行为，不是需要关掉的副作用。
已初始化（存在 `.specrune/workflow.md`）的项目不会再跑自动 init，追踪旗标就没了落点：
安装器**不报错**（install 必须可重复执行，同一行命令重跑不该突然退出 2），而是往
stderr 打一行告警，点明旗标本次未生效并给出 `specrune init --tracker …` 与
`task tracker init …` 两条补救命令——静默丢弃会让「带了 `--tracker` 却什么都没配」
看起来像成功。同理，自动 init 失败时的补救提示要带上本次的追踪旗标（`initHint` 与
自动 init 共用 `trackerInitArgs` 拼参），照提示手跑能复现同一个意图。
安装器侧的 `--tracker` 取值判定按 `trim().toLowerCase()` 归一，与 `init` 的
`strings.ToLower(strings.TrimSpace(...))` 对齐：同一个旗标在两条入口上一次成功、
一次退出 2 是 bug。取值本身仍原样透传，归一在 Go 侧做。
因为追踪旗标的落点只在自动 init，安装器在两种情况下把它当**用法错（退出码 2）**
而不是静默接受：显式 `--scope global`，以及根本不支持 project 的适配器（dsh 裸跑
install 就是 global）。不能按「scope 等于 global」一刀切：裸跑 install 时 scope 先按
`defaultScope` 预置，真实落点要等 `detectMode` 才知道。同一条纪律的第三种情形：
`status` / `uninstall` 带上追踪旗标也是退出 2——这两个子命令不初始化项目核心，
静默忽略会让人以为那一步改了追踪配置。
形态校验里的 `wantsOnline` 认全部五个平台字段（type / owner / project / token-env /
base-url）：单给 `--tracker-token-env` 已经隐含 online 意图，放行给 `init` 只会因缺
三件套报错，安装器整体退出 1，与「形态错就是 2」的分工矛盾。
