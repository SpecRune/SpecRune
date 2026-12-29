# npm 分发

> 包清单、平台表、脚本参数与具体版本以 `npm/` 源码、各包清单与测试为准；本文只保留分发模型和兼容边界。宿主插件包是独立包，CLI 不直接安装宿主文件，只通过 protocol 与后端协作；DSH 组合包由宿主插件管理器管理，依赖精确版本 CLI，不写安装状态文件。

## 包模型 {#package-model}

父包 `specrune` 提供 JS 启动器与安装器共享核心，六个平台包各携带一个 Go 二进制；平台包只通过 `optionalDependencies` 精确锁同版本并声明 os/cpu，不声明 `exports`，其 `bin` 键不能与父包全局 shim 争名。插件安装器共享核心由 stage 复制进各包 `lib`，安装器只保留适配差异；标准 DSH 组合包改为精确 `dependencies.specrune`。安装器无参数等价 `install`（只读入口 help/version/status/dry-run 除外），Go 主 CLI 无参数打印帮助并退 0，两者不要合并。project 安装缺工作流文件时先调用自带 CLI `init`，失败则不写宿主文件；dry-run 不写盘。安装器解析共享 CLI 时优先显式 `SPECRUNE_BIN`/环境，再 PATH 和全局布局；找不到或版本不足时仅交互非 CI 可补装，否则给可操作命令并非零退出，不能留半装状态。各宿主运行时文件只写 CLI 绝对路径或占位符，不复制二进制；具体落点与解析链见 req:upgrade-contract#installer-self-update、req:guides/platform-registry#installer-package-names。

四个宿主包各带独立的 `specrune-<host>-goal` 终端入口和专属技能。stage 向三个安装器复制前台驱动模块，DSH 通过精确版本的 CLI 依赖读取同一套模块。来源为 `12-27-goal-hosts`。

`specrune-codex` 提供 Codex 专属 Goal 技能。守卫随主 CLI 的平台包提供，插件不另带原生程序。stage 只组装已有产物，不调用额外编译器。

验证：node --test npm/stage.test.mjs npm/cli/test/installer-core.test.mjs npm/cli/test/global-cli.test.mjs npm/cli/test/npx-bootstrap.test.mjs。

## 平台映射 {#platform-matrix}

平台包名、二进制名和 Node `os`/`cpu` 映射的唯一来源是 `npm/cli/lib/platforms.cjs`，启动器与 stage 复用；宿主运行时若有极小镜像必须由 `npm/stage.test.mjs` 逐项对账。npm 包名使用 `windows` 而 Node 平台标识使用 `win32`，两个命名空间不要混用。具体六平台映射由该表生成，不在本文复制。

验证：node --test npm/stage.test.mjs（平台表与运行时镜像逐项对账）。

## 启动器 {#launcher-contract}

启动器解析平台包并原样转发参数、退出码和信号，注入 `SPECRUNE_LAUNCHER=npm` 让升级识别安装渠道。经 npx 运行时，只读入口不触发引导；其余命令在缺少稳定全局安装时按规则提示或补装（仅交互非 CI），结果只写 stderr，`--json` stdout 保持纯 JSON。启动器仍执行手头副本，不重复执行刚补装的全局副本。缺平台包或版本不一致退出 1 并给出可操作错误，不打印堆栈。

Codex Goal 的子命令帮助、状态查询、内部 Hook 与安装锁均不得触发 npx 安装。用户可能只想查看收尾命令的用法，此时更新共享程序会改变正在运行的任务环境。安装器在整个变更期间持有目录描述符，只有取锁命令需要启动器转交它，避免中间进程退出后安装与运行失去互斥。见 req:codex-host#codex-native-plugin。

验证：node --test npm/cli/test/launcher.test.mjs npm/stage.test.mjs。

## 打包 {#stage-contract}

stage 从构建产物和源码生成全部 npm 包，版本来自 git tag；平台产物缺一即失败且不写任何包。stage 产物必须有标记记录版本和包清单，publish 只认 stage 产物不读仓库源码；输出目录安全守卫拒绝清空无关目录/仓库根。插件包 `files` 必须包含共享核心目录，`LICENSE` 复制进每个发布包根。详见 `npm/stage.mjs` 与 `npm/stage.test.mjs`。

验证：node --test npm/stage.test.mjs。

## 发布 {#publish-contract}

publish 只按 stage 清单发布，前置校验缺项、版本漂移或目录缺失必须报可操作错误。同版本发布按 registry 幂等跳过，只有明确 E404 视为未发布；网络/认证错误中止，不盲目重试。dry-run 不查询 registry、不发布；dist-tag 只接受受限名称，不接受语义化版本范围。发布后 registry 短暂延迟不能当失败，以完整 packument 目标版本或版本端点 200 为准。CI 发布步骤与本地 Task 入口共用 stage/publish 边界，失败不回收已建 Release。实现与测试见 `npm/publish.mjs`、`npm/publish.test.mjs`。

验证：node --test npm/publish.test.mjs。

## 自动测试覆盖 {#ci-coverage}

npm 测试由 `task pr` 串起，本地等价入口是 `task npm:test`；覆盖 stage/publish 产物、版本标记、幂等、安装器共享 CLI 解析、npx 引导与启动器行为。Go 门禁不依赖 Node。当前不恢复昂贵的三平台真实安装冒烟；需要时按 README/Taskfile 手工跑 stage→pack→隔离 prefix 安装。测试清单以 `Taskfile.yml` 和 `npm/` 测试文件为准。

验证：`task npm:test` 实际执行证明。

## 安装形态识别 {#install-awareness}

判定来源优先是启动器注入的 `SPECRUNE_LAUNCHER=npm`，其次可执行路径是否位于 node_modules，否则 standalone；实现在 `core/internal/specrune/installchannel.go`。`upgrade` 必须在任何网络请求前对 npm 渠道转 npm 升级链，`--check` 不触碰 GitHub；不能绕过 npm 直接替换全局 CLI，否则 shim 与平台包记录脱节。安装器经 npx 运行不落 npm 全局，后续提示使用 npx 形式；非 npx 才对应当前包命令。`doctor` 报告安装渠道与共享 CLI；共享 CLI 只比较路径归组，不比较插件版本，范围限 project 安装。运行期不做 npm 探测；宿主的定位顺序以各宿主运行时源码和测试为准，显式 `SPECRUNE_BIN` 覆盖优先于 PATH，PATH 优先于历史写死路径；Windows `.cmd/.bat` 必须通过兼容 spawn 方式并杀整棵进程树。详见 req:upgrade-contract#auto-update-contract 与 req:upgrade-contract#installer-self-update。

验证：go test ./internal/specrune ./internal/cli（`TestInstallChannelForMatchesNodeModules` 与升级渠道分流断言）。

## 反模式 {#anti-patterns}

- 不用 `postinstall` 下载二进制（pnpm 会拦截生命周期脚本）；
- 不把六平台二进制塞进单包；
- 不在源码目录直接 `npm publish`，必须走 stage 产物；
- 平台包不声明 `exports`，安装器包不依赖完整 CLI（标准 DSH 组合包除外）；
- 非交互环境不新装全局包；已安装 CLI 的原地升级可非交互执行，但永不新装；
- 平台表/运行时镜像不复制不对账。

验证方式：`验证：node --test npm/stage.test.mjs npm/publish.test.mjs npm/migration.test.mjs npm/cli/test/*.test.mjs` 与 `task npm:test`。
