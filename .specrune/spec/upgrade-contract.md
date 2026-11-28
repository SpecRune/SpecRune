# `upgrade` 命令：从 GitHub Release 自更新二进制

下面的两条契约连在一起读：`upgrade` 命令自身，以及项目安装随升级自动跟随。

## 行为契约 {#upgrade-behavior-contract}

- **安装渠道守卫**：启动器注入 `SPECRUNE_LAUNCHER=npm`（或可执行路径含 `node_modules` 段）时，
  本命令在任何网络请求之前拒绝，退出 1，提示改跑 `npm i -g specrune@latest`；`--check` 同样
  拒绝——npm 用户不该看到「可升级」却装不上（req:npm/npm-distribution#install-awareness）。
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

---

## 项目安装自动跟随升级 {#auto-update-contract}

> **边界改写（2026-11-12）**：本节只覆盖**项目骨架与宿主插件**的自动跟随；`upgrade`
> 命令本身仍不做自动/后台检查更新，npm 全局包仍由 `npm i -g specrune@latest` 负责
> （req:upgrade-contract#upgrade-known-limits）。不新增 CLI 命令，不改 `update` / `doctor`
> 主流程。

触发点只有一个：`hook-serve` 处理 `session.context` 前调用 `maybeTriggerAutoUpdate`
（`core/internal/cli/autoupdate.go`）。它只读 `.specrune/.version` 与
`.specrune/.state/plugins/*.json`，比较版本后 detached spawn 现有命令，**不执行升级
逻辑本身**；检测、加锁或 spawn 的任何失败都在内部吞掉，不影响本帧响应与预算。

## 触发判据 {#auto-update-trigger}

- 项目骨架落后：`CompareVersions(当前 CLI, .specrune/.version) > 0`。
- 宿主插件落后：某 `.specrune/.state/plugins/<adapter>.json` 的 `version` 低于当前 CLI。
- 以下一律不触发：开发占位符（`*-dev` / `unknown` / 空版本）、降级（CLI ≤ 项目或插件
  版本）、项目根存在 `.specrune-disabled`、环境变量 `SPECRUNE_AUTO_UPDATE=0`。
- **去重记录单调**：`.state/auto-update.json` 的 `lastCheckedVersion` 在版本序上严格
  新于当前 CLI 时，本轮不重扫项目与插件、不覆写状态、不 spawn（只允许把上一轮的
  `started` 补成 `completed`）。记录与当前 CLI 字符串相等时，除 `disabled` 需再读
  一次开关外按终态早退；字符串不等但版本序相等（dev 构建 `0.12.0-9-g…` 与同号
  发布版 `0.12.0`）不算「更旧」，仍走全量检测，让发布版能推进 `.version`。
- 配置 `auto_update.enabled: false` 时只写 `disabled` 状态、不 spawn（抢锁失败时
  本轮直接跳过、不写状态）；重新打开后同一 CLI 版本仍可再次触发。

## 动作与幂等 {#auto-update-actions}

- 项目骨架：spawn **当前可执行文件**的 `update --yes`（非交互下冲突跳过、迁移按备份
  执行，保持「安全自动」）。
- 宿主插件：定位 `specrune-<adapter>`（PATH → 当前 exe 同级 → 同级 `bin/`），spawn
  `install --scope project --dir <项目根>`；不加 `--force`，覆盖仍由安装器的状态哈希
  判定。找不到安装器时只写状态与手工命令，不假装成功。
- 每项目每 CLI 版本最多触发一次：`.specrune/.state/auto-update.json` 原子写
  `lastCheckedVersion`；`.specrune/.state/auto-update.lock`（记录 pid/版本/时间）
  防并发，30 分钟过期；`disabled` 状态也在锁内写入。抢到锁后重读状态：记录严格
  更新时较旧 CLI 无条件让位（含 `disabled`），同版本只在非 `disabled` 时放弃。
  失败不重试同一版本。
- **完成判定只看项目骨架**：下一轮检测发现 `.version` 已不落后于记录的
  `lastCheckedVersion` 时，把 `started` 补成 `completed` 并写 `lastRunVersion`；
  适配器包版本不参与判定（npm 全局安装器不随 CLI 升级，会永久落后），`started`
  分支也不再扫描插件目录。代价是安装器真失败时下一轮也会标完成，但同一 CLI 版本
  本来就不重试，失败原因已在日志里。
- **安装器无法推进版本时给日志提示**：为适配器 spawn 安装器时，若该适配器上一份
  状态为 `started` / `failed`（确实跑过安装器）、其 `from` 与本次相同且非空，在
  `auto-update.log` 追加一行
  `! <adapter>: 安装器未能推进版本（<from>），可能需要 npm i -g specrune-<adapter>@latest`；
  不新增状态字段、不改注入提示。
- 子进程 env 固定 `SPECRUNE_AUTO_UPDATE=0`，安装器再调 CLI 时不会递归触发；Windows
  隐藏控制台窗口，`.cmd` 经 `cmd /d /s /c` 拉起。
- 日志追加到 `.specrune/.state/auto-update.log`，含本次命令与跳过原因。

## 可见性与存量 {#auto-update-visibility}

- OpenCode / Pi 插件读取状态文件，在 `session.context` 的**易变段**追加一行：升级已
  启动 / 跳过 / 失败、宿主插件更新后需重启宿主、以及缺失安装器的手工命令。提示不得
  进入 systemPrompt 稳定段（req:injection-chain#injection-pipeline-hard-constraints）。
- 不新增 `doctor` 输出；排障看状态文件与日志。
- 存量 0.9.3 插件写死的二进制路径被 npm 全局升级替换后，下一次 `hook-serve` 即运行
  新触发点；路径指向 npx 缓存或项目本地 `node_modules` 时无法自动，状态与日志明确
  提示手动重装一次。
- 不负责：npm 全局包自升级、降级、prerelease / beta 通道、跨大版本破坏性迁移自动执行。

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
