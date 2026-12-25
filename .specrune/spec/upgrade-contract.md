# `upgrade` 命令：自更新（GitHub Release / npm）

下面的契约连在一起读：`upgrade` 命令自身、npm 渠道与宿主安装器的取用，以及项目安装随升级自动跟随。

## 行为契约 {#upgrade-behavior-contract}

- **安装渠道分流**：启动器注入 `SPECRUNE_LAUNCHER=npm`（或可执行路径含 `node_modules` 段）时，
  本命令在任何网络请求之前转到 npm 升级链（req:upgrade-contract#installer-self-update），
  `--check` 同样只走 npm，不碰 GitHub——二进制归 npm 管，rename 替换会破坏下一次 npm
  操作，npm 用户也不该看到「可升级」却装不上（req:npm/npm-distribution#install-awareness）。
- **查询**：`GET https://api.github.com/repos/SpecRune/SpecRune/releases/latest`
  （限速对人工触发频率足够；该端点天然排除 prerelease）。**鉴权**：环境变量
  `GITHUB_TOKEN`（优先）或 `GH_TOKEN` 存在时对所有请求挂 `Authorization: Bearer`，
  覆盖 API 与资产下载；无令牌则匿名。变量名对齐 gh CLI 约定，不新设配置项。
- **版本比较**：本地版本（`main.version`，构建期经 git tag 注入）与 `tag_name` 剥离
  `v` 前缀后按 `.` 分段做数字比较，段数不齐补零。相等 → 「已是最新」退出 0；本地为
  dev 构建（含 `dev` 字样或无法解析为数字段，如 Taskfile 的 `0.0.0-dev` 回退值）→
  一律视为可升级——dev 版本号不可信，不能作为「比远端新」的依据。
- **资产选取**：`specrune_<tag>_<GOOS>_<GOARCH>`，GOOS 为 windows 时追加 `.exe`，
  与 Taskfile `release` 任务的命名严格一致。**下载走 API 资产端点**（`assets[].url`
  + `Accept: application/octet-stream`）：GitHub 收到后 302 到预签名 S3，Go 客户端
  跨域重定向自动剥离 Authorization，无需特殊处理。**不用** `browser_download_url`——
  它只认浏览器会话，Bearer 无效（2026-09-30 私有仓实测 404）。`checksums.txt`
  同为资产，从同一清单按名解析，不自拼 URL。
- **下载与校验**：资产下载到目标二进制**同目录**的临时文件（同文件系统保证 rename
  原子；文件名带 pid 防并发互踩），`checksums.txt` 进内存解析；SHA256 与之比对。
  **失败安全是硬约束**：查询、下载、校验、替换任何一步失败，现有二进制必须
  byte 级不变——删临时文件、非零退出。
- **替换**：rename 链——`当前可执行文件 → 同名+".old"`，`新文件 → 原路径`；第二跳
  失败则把 `.old` 改回原路径尽力还原。选 rename 而非覆盖写，是因为 Windows 禁止
  写/删运行中的 exe 但允许 rename。`.old` 的清理在 Windows 上常因旧进程仍在运行而
  失败，**静默容忍**，留待下次升级覆盖。升级对象取 `os.Executable()`（正在运行的
  那一份），**不做 PATH 搜索**——避免 PATH 上残留旧副本时升级错对象。
- **`--check`**：只查询并报告最新版本与本地版本的比较结果，不下载、不替换。
- **输出**：走 ui 层反馈行语法（req:cli-contract#cli-interaction-style）。升级成功后提示可运行 `specrune update` 同步
  `.specrune/` 模板，但不代劳（模板三向合并属 `update` 的交互职责，req:scope#what-is-in-scope）。

验证：go test ./internal/cli ./internal/specrune（upgrade 渠道分流、校验失败安全与版本比较断言）。

## 已知限制与边界 {#upgrade-known-limits}

- `checksums.txt` 未签名，只防**传输损坏**，不防 release 资产被投毒——防投毒依赖
  GitHub 平台侧完整性，不在本项目威胁模型（自用/小团队，req:scope#confirmed-decisions）内。
- **本仓当前为私有（2026-09-30 实测）**：GitHub 对匿名访问私有仓一律 404（与
  「不存在」不可区分），故私有阶段升级必须配置 `GITHUB_TOKEN` / `GH_TOKEN`，报错
  形态是「HTTP 404」；仓库转公开后无令牌即可匿名工作，命令行为不变。
- 不做：`upgrade` 命令自身仍不做自动/后台检查更新；项目骨架与宿主插件的自动跟随见 req:upgrade-contract#auto-update-contract。prerelease 与 beta 通道、增量更新、回滚命令（回滚靠
  手工把 `.old` 改回原名）仍不做。
- 实现仅用 stdlib（`net/http` / `crypto/sha256` / `encoding/json`），不引入
  go-selfupdate 类第三方库，与 req:engineering#go-engineering-constraints 依赖最小化取向一致。
- npm 渠道给每个宿主安装器的 300 s 超时（req:upgrade-contract#installer-self-update）在
  Windows 上经 `cmd /d /s /c` 拉起 `npx.cmd` 时只能杀掉 cmd.exe 外壳，孙进程 node 可能
  残留到自行结束。记录在案，不处理。前台同步的那条路在超时触发后最多再等 10 s（等被杀的
  进程退出、排空输出管道）才返回，所以单个宿主的安装一步实际上界是 300 s 加 10 s；后台
  跟随链不设超时，不受此影响。

验证：go test ./internal/cli（upgrade 已知限制断言）。

---

## npm 渠道与宿主安装器的取用 {#installer-self-update}

npm 安装的二进制归 npm 管，`upgrade` 不替换它。宿主安装器（五个 `specrune-<host>` 插件包）
**不常驻**：npm 全局只剩 `specrune` 一个包，安装器用一次取一次。所有取用方跑的是同一条
命令（2026-12-07 起）：

```
npx --yes <包名>@<精确版本> <子命令> [参数]
```

| 取用方 | 子命令 | `<精确版本>` 取自 | 运行方式 |
|---|---|---|---|
| `specrune upgrade` 的 npm 渠道 | `install --scope project --dir <项目根>` | 刚升到的 CLI 版本；CLI 已是最新则取自身版本 | 前台同步，输出透传，每宿主 300 s 超时 |
| 后台跟随链（req:upgrade-contract#auto-update-contract） | 同上 | 当前 CLI 版本 | detached，写日志，不设超时 |
| 用户手工 | `install` / `status` / `uninstall` | 文档不钉版本 | 直接在终端运行；global scope 的宿主安装没有自动链 |

- 旗标写在位置参数**之前**（`npx --yes pkg@1.2.3 install --scope project`），npx 才不会把
  旗标当成包的一部分。
- DSH 自己不是 npx 安装器宿主：`specrune-dsh-host` 是标准组合包，由 DSH 插件管理器
  （Plugins 页，或 `dsh plugin --profile <p> add specrune-dsh-host`）安装/更新/卸载，
  不在本表的安装器升级范围内。
- `--yes` 必须显式写出：detached 子进程没有 stdin，npx 等不到确认。
- `@<精确版本>` 必须写出：装进项目的安装器版本要和 CLI 对得上。发布顺序是插件包先、
  父包最后（req:npm/npm-distribution#publish-contract），CLI 存在时它要的安装器版本
  一定已发布。
- 子进程环境固定 `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发。
- **CLI 的 npm 渠道**（`core/internal/cli/npm.go`）：`npm view specrune@latest version`
  → 不是最新则 `npm i -g specrune@<latest>`；随后对**当前项目**里有记录
  （`.specrune/.state/plugins/<adapter>.json`）、名单内、且安装仍有实物（孤儿判据见
  req:upgrade-contract#auto-update-trigger）的每个宿主，前台同步跑上表第一行
  的命令，把安装器钉到 CLI 的目标版本。`--check` 只报告 CLI、项目内落后的安装器与
  孤儿记录，不装任何东西。不在项目里时只升 CLI，并提示在项目根重跑。超时：view 15s、install 300s、每个安装器 300s。
  找不到 `npx`（PATH → 当前 exe 同级 → 同级 `bin/`）时，每个落后的宿主记一行失败并给出
  等价的手工 `install` 命令；安装器启动失败、超时或非 0 退出同样计入失败汇总。孤儿不升、
  不计失败，逐行给出清理命令 `npx --yes <包名>@<目标版本> uninstall --scope project --dir <项目根>`。
- **安装器没有 `upgrade` 子命令**：`specrune-<host> upgrade` 落到未知命令分支（用法错，
  退出 2），也没有「升级后交接给新副本」的环境变量。曾经显式 `npm i -g specrune-<host>`
  的机器想更新那份全局副本，用 `npm i -g <包名>@latest`。

**信任边界**：adapter 名来自项目目录里的 `.specrune/.state/plugins/<adapter>.json`，
项目目录不可信（克隆来的仓库可以带任意文件）。CLI 只对内置白名单里的 adapter 调 npx：
`pi` → `specrune-pi`、`claude` → `specrune-claude`、`codex` → `specrune-codex`、
`opencode` → `specrune-opencode`。包名不从状态文件读，也不按 `specrune-<adapter>` 推导。
`dsh` 不在白名单里：它是标准组合包，更新权归 DSH 插件管理器（`selfManagedPluginAdapters`
——`upgrade` 与后台跟随链遇到 dsh 都跳过并给指引）。名单外的 adapter 跳过并说明原因
（`<adapter>: 不是已知宿主，跳过`），不计失败、不 spawn。新宿主随同一个版本集加进白名单；
这张表只做安全过滤，CLI 仍然不做宿主的安装决策（req:guides/platform-registry#scope-and-triggers）。

验证：go test ./internal/cli（npm 渠道、白名单与 300s 超时断言）。

## 项目安装自动跟随升级 {#auto-update-contract}

> **边界改写（2026-11-12）**：本节只覆盖**项目骨架与宿主插件**的自动跟随；`upgrade`
> 命令本身仍不做自动/后台检查更新；npm 安装下的升级由 npm 渠道的 `upgrade` 负责
> （req:upgrade-contract#installer-self-update）。不新增 CLI 命令，不改 `update` / `doctor`
> 主流程。

触发点只有一个：`hook-serve` 处理 `session.context` 前调用 `maybeTriggerAutoUpdate`
（`core/internal/cli/autoupdate.go`）。它只读 `.specrune/.version` 与
`.specrune/.state/plugins/*.json`，比较版本后 detached spawn 现有命令，**不执行升级
逻辑本身**；检测、加锁或 spawn 的任何失败都在内部吞掉，不影响本帧响应与预算。

验证：go test ./internal/cli（hook-serve 触发点与失败吞咽断言）。

## 触发判据 {#auto-update-trigger}

- 项目骨架落后：`CompareVersions(当前 CLI, .specrune/.version) > 0`。
- 宿主插件落后：某 `.specrune/.state/plugins/<adapter>.json` 的 `version` 低于当前 CLI，
  **且该安装仍有实物**。实物判据：宿主根（`claude` `.claude` / `codex` `.codex` /
  `opencode` `.opencode` / `pi` `.pi`）存在，且状态文件 `files[].path` 里至少一个文件
  在项目里还在（`path` 相对宿主根，越界或绝对路径不算证据；没有 `files` 的旧状态只认
  目录）。`dsh` 不在 npx 宿主白名单里（标准组合包，归 DSH 插件管理器），没有项目级
  状态文件，不做孤儿判定。
- **孤儿不触发**：状态文件还在、宿主根目录或登记文件全不在（典型现场：project → global
  迁移后手工删掉 `.opencode/` 却留下状态文件）时按已卸载处理，只记一条带 `uninstall`
  命令的跳过项，不 spawn——跟随链不得把 project 级插件装回来。`specrune upgrade` 与
  `--check` 同判据。
- 以下一律不触发：开发占位符（`*-dev` / `unknown` / 空版本）、降级（CLI ≤ 项目或插件
  版本）、项目根存在 `.specrune-disabled`、环境变量 `SPECRUNE_AUTO_UPDATE=0`。
- **去重记录单调**：`.state/auto-update.json` 的 `lastCheckedVersion` 在版本序上严格
  新于当前 CLI 时，本轮不重扫项目与插件、不覆写状态、不 spawn（只允许把上一轮的
  `started` 补成 `completed`）。记录与当前 CLI 字符串相等时，除 `disabled` 需再读
  一次开关外按终态早退；字符串不等但版本序相等（dev 构建 `0.12.0-9-g…` 与同号
  发布版 `0.12.0`）不算「更旧」，仍走全量检测，让发布版能推进 `.version`。
- 配置 `auto_update.enabled: false` 时只写 `disabled` 状态、不 spawn（抢锁失败时
  本轮直接跳过、不写状态）；重新打开后同一 CLI 版本仍可再次触发。

验证：go test ./internal/cli（触发判据、孤儿不触发与去重单调断言）。

## 动作与幂等 {#auto-update-actions}

- 项目骨架：spawn **当前可执行文件**的 `update --yes`。子进程不设 stdin，拿到的是空设备
  （`NUL` / `/dev/null`），按非交互处理（req:core/ui-guidelines#scope-and-boundaries）：冲突跳过、
  迁移按备份执行，保持「安全自动」。这条 `update` 顺带把项目里复制形态的技能副本对齐到新
  共享根（req:skills-commands#skills-copy-refresh），被改动的副本文件保留并告警。
- 宿主插件：恒一条命令
  `npx --yes <包名>@<CLI 版本> install --scope project --dir <项目根>`，包名取自内置白名单
  （信任边界见 req:upgrade-contract#installer-self-update），名单外的 adapter 跳过并
  说明原因。孤儿状态同样跳过，日志与状态里的等价命令是 `uninstall` 而不是 `install`，
  删掉状态文件后跟随链自然不再看它。`npx` 按 PATH → 当前 exe 同级 → 同级 `bin/` 定位（Windows 认 `npx.exe` /
  `npx.cmd` / `npx.bat`），detached spawn、不设超时。不加 `--force`，覆盖仍由安装器的
  状态哈希判定。找不到 `npx` 或定位失败时只写状态与手工命令，不假装成功。
- 每项目每 CLI 版本最多触发一次：`.specrune/.state/auto-update.json` 原子写
  `lastCheckedVersion`；`.specrune/.state/auto-update.lock` 上的**内核文件锁**（Unix
  `flock`，Windows `LockFileEx`）防并发：谁持有由内核记录，持锁进程一退出（含被宿主
  超时杀掉）就释放，没有过期锁，也没有接管。实现不去删锁文件（内核锁绑在这份文件上，
  删了再建就是另一把互不相知的锁），内容记录最后一次拿到锁的 pid/版本/时间，只供
  排障、不参与判定；`.state/` 可整目录删除的承诺（req:architecture#data-contract）
  不变——删的那一刻恰好有进程持锁时，最多多触发一轮升级，不丢数据。被占用时本轮
  跳过、不写状态；文件系统不支持文件锁时同样跳过，并在 `auto-update.log` 留一行。
  `disabled` 状态也在锁内写入。抢到锁后重读状态：记录严格
  更新时较旧 CLI 无条件让位（含 `disabled`），同版本只在非 `disabled` 时放弃。
  失败不重试同一版本。
- **完成判定只看项目骨架**：下一轮检测发现 `.version` 已不落后于记录的
  `lastCheckedVersion` 时，把 `started` 补成 `completed` 并写 `lastRunVersion`；
  适配器包版本不参与判定（由 detached 安装器自己写回，何时写完不可知），`started`
  分支也不再扫描插件目录。代价是安装器真失败时下一轮也会标完成，但同一 CLI 版本
  本来就不重试，失败原因已在日志里。
- 子进程 env 固定 `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发；Windows
  隐藏控制台窗口，`npx.cmd` 这类 `.cmd` 经 `cmd /d /s /c` 拉起。
- 日志追加到 `.specrune/.state/auto-update.log`，含本次命令与跳过原因；子进程的 stdout/stderr 也写
  这里。日志达到 256 KiB 时，下一次写日志之前（触发的摘要，或加锁失败的那一行）把它改名为
  `auto-update.log.1`，只留一代；
  改名失败（Windows 下旧进程仍握着句柄）照常追加，不阻断触发。轮转挡不住一次进行中的失控写入，
  只保证每次触发之前回到上限以内。

验证：go test ./internal/cli（动作幂等、锁与日志轮转断言）。

## 可见性与存量 {#auto-update-visibility}

- OpenCode / Pi 插件读取状态文件，在 `session.context` 的**易变段**追加一行：升级已
  启动 / 跳过 / 失败、宿主插件更新后需重启宿主、以及找不到 `npx` 时等价的手工命令。提示不得
  进入 systemPrompt 稳定段（req:injection-chain#injection-pipeline-hard-constraints）。
- 不新增 `doctor` 输出；排障看状态文件与日志。
- 存量 0.9.3 插件写死的二进制路径被 npm 全局升级替换后，下一次 `hook-serve` 即运行
  新触发点；路径指向 npx 缓存或项目本地 `node_modules` 时无法自动，状态与日志明确
  提示手动重装一次。
- 不负责：降级、prerelease / beta 通道、跨大版本破坏性迁移自动执行；npm 全局的升级由
  `specrune upgrade` 负责（req:upgrade-contract#installer-self-update）。
- 存量：npm 全局只剩 `specrune`；随 0.13.0 及更早版本落在全局的 `specrune-<host>` 不再被
  读取或升级，手工命令照常可用，想清理就 `npm rm -g <包名>`。

验证：go test ./internal/cli ./internal/specrune（易变段可见性与存量处理断言）。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景与裁决 {#upgrade-background-decision}

v0.1.1 曾裁决「不设 upgrade 命令、不联网下载二进制」（req:scope#non-goals、req:cli-contract#cli-self-discovery-contract 原锚点），
依据是「二进制更新以本仓库构建分发为准，不存在需要人工触发升级命令的场景」。该前提
随本仓自 release v0.1.3 起经 GitHub Releases 分发全套平台二进制（3 平台 × amd64/arm64
+ `checksums.txt`）而失效，v0.1.3 推翻该裁决，本节定义 upgrade 行为。命令面新增
`upgrade`，但**不并入** req:scope#what-is-in-scope 生命周期命令的三条纪律：显式调用即确认（防误跑靠
`--check`，非交互确认）；备份形式为改名留 `.old`（非副本）；无 dry-run（查询即
`--check`）。

安全面评估：无常驻进程、无跨进程协议（req:architecture#injection-bridge-percall），升级只替换「正在运行的这个文件」，
不引入新的常驻面或网络服务面；版本错配仍由「宿主 spawn 时拿到 PATH 上的版本」
自然消解，本命令不改变该结论。

验证：人工审阅（背景与裁决记录）。
