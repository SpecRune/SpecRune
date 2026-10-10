# CLI 命令面与运维

## 控制台详情视图（任务 / 规范 / 子代理与会话） {#console-detail-view}

> **本节标废弃（v0.4.0，2026-10-01，编号保留）**：本节契约描述的是 `internal/console` 的 `/api/*` 端点行为。fork 客户端已改为 Rust 直读 `.trellis/` 文件，API 失去唯一消费者，`internal/console` 整包删除（文首 v0.4.0 修订记录），本节内容保留留档。其中**路径安全语义**（`ResolveTaskRef` + within 收敛，上游 #567）由 `trellis.ResolveTaskRef` 自身承载、CLI 侧继续生效，其权威描述见该函数与 req:injection-chain#injection-core-mechanisms；fork 直读所依赖的磁盘格式以 `.trellis/spec/backend/disk-format.md` 为锚点。

### 背景 {#console-detail-background}

req:scope#what-is-in-scope 的只读控制台在 v0.1.2 交付后仍有三类「有列表、无详情」的黑盒：
任务看板点不开（prd / design / implement / record 正文与 implement.jsonl /
check.jsonl 上下文条目不可见）、规范文件只有元数据没有正文、子代理与会话
指针是纯表格（SubagentEntry 已有的 toolsSeen / message / exitCode / endedAt
字段前端未画）。另有一个键名缺陷：`trellis.SpecFile` 没有 json tag，
`/api/specs` 返回的是 Go 默认的大写开头键（`Path` / `Bytes`…），前端按
小写驼峰读取，规范覆盖视图自上线起显示的就是空白。

### 契约 {#console-detail-contract}

- **`GET /api/task?root=&ref=`**：返回任务详情 `{ ref, dir, path, meta,
  files, docs, context }`。meta 是 task.json 原样 map；files 是产物存在性；
  docs 只含固定文件名枚举（prd / design / implement / record）的正文，
  单文件 1MB 截断并标注 `truncated`——**不做目录列举**，任务目录里的
  任意文件不得因本端点而变成 API 可读面；context 是 implement.jsonl /
  check.jsonl 的解析条目（示例行保留并如实标注，不静默过滤）。
- **路径安全**：ref 经 `trellis.ResolveTaskRef`（EvalSymlinks + within，
  上游 #567 收敛点）解析后必须 within `EvalSymlinks(<root>/.trellis/tasks)`
  之内；越界与不存在统一返回 404，不向无鉴权的控制台访问者泄露仓库布局。
  归档任务以 `archive/<月>/<目录>` 引用，与 CLI 任务引用语义一致。
- **API 键名对齐**：凡是直接序列化给控制台 API 的 struct，json tag 的唯一契约
  锚点是 `.trellis/spec/backend/console-api.md`（字段名小写驼峰；**锚点改写
  （v0.1.4，2026-09-30）**：原锚点 `web/src/types.ts` 已随前端迁出删除，fork 侧
  前端类型按 console-api.md 与语义化版本对齐）；不对客户端暴露的字段用
  `json:"-"` 排除（如 `SpecFile.AbsPath`）。
- **markdown 渲染转义优先**：控制台渲染文档正文（specs / 任务产物）时，
  先整体 HTML 转义再做有限结构转换；链接 href 只放行 `http(s):`、`/`、
  `./`、`#` 前缀；未知语法保留转义后原文；渲染异常退化为 `<pre>` 转义
  文本。含 `<script>` 的文件内容不得产生可执行 HTML。维持零 npm 运行时
  依赖，不引入 markdown 库。
- **只读边界**：`/api/task` 挂在既有 `readOnly` 中间件之后，无写路径；
  详情视图全部直读磁盘，不新增守护进程依赖。**已改写（2026-09-27）**：直读磁盘**已是
  唯一路径**（D4，看板去守护进程化，req:scope#what-is-in-scope），故「不新增依赖」不再是需要声明的约束
  —— 没有可依赖的对象。

### 非目标 {#console-detail-non-goals}

- 控制台写操作（req:scope#explicitly-not-in-scope 维持）。
- 会话历史内容查看（`specrune mem` CLI 已覆盖）。
- 注入快照区改动（详情 + diff 已存在）。
- 规范正文按需拉取（内容已随 `/api/specs` 返回，文件多了再做懒加载端点）。
- markdown 全语法支持（不做图片、HTML 直通、脚注；未知语法退化为转义文本）。

### 守护机制 {#console-detail-guard}

`internal/console` 端点测试锁死：活跃与归档任务详情 200、不存在 404、
穿越与 tasks 之外路径 4xx、POST 405、`/api/specs` 序列化键为小写驼峰且
无 `absPath`、超 1MB 产物截断标记。~~前端 `npm run build`（含 tsc --noEmit）
锁类型契约~~ **已随前端迁出删除（v0.1.4）**，契约由 Go 侧测试单边锁死。

### 全量可点击与截断可见化（2026-09-27 追加） {#console-full-clickable-truncation}

> **本节标废弃（2026-09-30，前端迁出至 52mzd fork）**：本节契约描述的是随本仓库分发的 `web/` 前端的页面行为，前端迁出后没有消费者；内容保留留档，fork 侧前端不受其约束。节内涉及的 API 侧事实（`/api/task` 加载路径、`/api/specs` 返回仓库相对路径、`GET /api/subagents` 恒空集）~~继续以 req:cli-commands#console-detail-contract 与 console-api.md 为准~~ **已随 v0.4.0 控制台删除一并失效（req:cli-commands#console-detail-view 整节墓碑）；fork 直读的磁盘格式以 `.trellis/spec/backend/disk-format.md` 为准**。

req:cli-commands#console-detail-background 的「点开看详情」交付后，页面仍残留纯静态区块与坏链接：统计卡片点不动、
活跃任务面板点不开、文档正文里的相对链接产生 404 新标签、规范与快照列表静默
截断（看不到的条目无从点击）。本节把「每一个展示条目都能点开」补齐为契约：

- **统计卡片定位**：四张统计卡片（仓库 / 活跃任务 / 注入快照 / 子代理）可点击，
  平滑滚动到对应区块；纯前端跳转，无状态。
- **活跃任务面板**：仓库详情的活跃任务面板复用任务行的 `/api/task` 加载路径
  （`openTask` / `taskDetail` / `taskError` 同一状态与三态渲染），点击在面板
  内部展开 task.json kv 与产物正文；不新增端点。
- **markdown 相对链接站内解析**：规范正文与任务产物里的相对链接（`./x.md`、
  `x.md`、`../layer/x.md`）以所在文件的仓库相对目录为基准归一化，命中当前
  仓库规范列表（`/api/specs` 已返回的仓库相对路径）时渲染为站内跳转——展开
  对应规范行并滚动可见，目标行被截断隐藏时先展开全量；未命中渲染为「控制台
  内不可用」禁用态，禁止产生 404 导航。`http(s):`、仓库根绝对（`/`）与页内
  锚点（`#`）链接保持既有行为。`renderMarkdown` 经可选 `linkResolver` 参数
  接入该解析，渲染器不感知「规范 / 任务」业务概念；req:cli-commands#console-detail-contract 转义模型不变，
  resolver 返回的 HTML 中除链接文本外的动态值必须经转义后进 `data-*`。
  任务产物内指向任务目录自身文件的引用不做可读化——不扩大 req:cli-commands#console-detail-contract 收窄的
  API 可读面，一律 missing 态。
- **列表截断可见化**：规范（40）与快照（30）默认保留既有上限，超出时尾部
  渲染「显示全部（共 X 条）」按钮，点击后全量渲染；切换仓库重置展开态。
  静默丢弃渲染取消。
- **子代理活动条定位**：实时活动条（SSE 推送）的行携带实例 id，点击滚动到
  子代理表对应行并展开；~~守护进程不再持有该实例（已结束）时~~ 行内退化为空态
  提示。**已改写（2026-09-27，D4）**：本行随子代理活动条整体按 5s tick 轮询呈现
  （SSE 退化，req:scope#what-is-in-scope）；`subagent.list` 恒返回空集、无生产者，故该活动条恒为空态——
  看板侧的元素删除见 req:architecture#bridge-degradation-contract。**已删除（2026-09-28，R6）**：子代理区块（导航项、
  表、活动条、计数卡）与 `SubagentEntry` / `SubagentEvent` 前端契约整体删除——
  恒为空态的区块不是降级，是假界面；`GET /api/subagents` 端点保留恒空集
  （前端契约兼容，测试锁死），看板状态区改显构建期版本与「磁盘直读」。

**非目标维持**：不新增后端端点与 API 面；不改 req:cli-commands#console-detail-contract 转义模型；不引入 URL
路由 / 深链接；不引入弹层组件（维持行内展开范式）。本节为纯前端实现，
Go 侧零改动。

本节按 §N 只追加规则新增。

---

## 控制台视觉系统与板块导航（2026-09-27 追加） {#console-visual-system}

> **本节整体标废弃（2026-09-30，前端迁出至 52mzd fork）**：本节契约随 `web/` 前端与内嵌 webroot 一并失去对象；按 §N 只追加规则保留编号与内容，fork 侧前端的视觉契约由其自身实现承载。

### 背景 {#console-visual-background}

req:cli-commands#console-detail-view/req:cli-commands#console-full-clickable-truncation 把控制台的功能面补齐后，页面视觉仍是通用亮色 dashboard：
六类信息（仓库 / 任务 / 规范 / 快照 / 会话 / 子代理）没有可辨识的视觉分类，
「哪个板块在哪里」只能靠读标题；注入快照区的稳定/漂移计数只在警告条里出现，
列表本身不给总数。本节把重设计（任务 09-27-web）引入的用户可见行为收为契约。

### 契约 {#console-visual-contract}

- **分类色相即目录**：六个板块各占一个分类色相（仓库紫 / 任务蓝 / 规范青 /
  快照橙 / 会话绿 / 子代理粉），色相只允许出现在板块标记、表头下缘细条、
  侧栏导航色点、focus 态与徽章——不大面积铺底、不用于装饰渐变。
- **板块导航**：左栏（窄屏转顶部横排）列出板块锚点，点击做页内平滑定位并
  高亮当前区（滚动联动）。导航是纯前端滚动，**不引入 URL 路由与深链接**（req:cli-commands#console-full-clickable-truncation
  非目标维持）；目标区块随详情区重画而重建，点击时现查 DOM，元素不存在则跳过。
- **快照计数可见**：快照区工具条常驻「保留 N 份 · X stable · Y unstable」，
  计数值由同一份快照元数据算出，必须与下方每行 stable 标记的行数一致；概览的
  快照卡片在存在 unstable 时显式给出「N 份字节已变化」。
- **unstable 语义色为注意色（琥珀）**，不是错误色：字节内容变化是前缀缓存
  失效的提示，不是故障。
- **默认选中可用仓库**：仓库列表存在路径失效项（missing）时，默认展开的
  详情不得落在失效仓库上——取第一个非失效仓库，全部失效时退回第一个。
- **深浅双主题**：跟随 `prefers-color-scheme`，设计 token 整组切换；两套均
  满足正文对比度 ≥4.5:1。

### 非目标 {#console-visual-non-goals}

- 不改 req:cli-commands#console-detail-contract 的转义模型、API 键名与只读边界（本节为纯前端改动，Go 侧零改动）。
- 不引入弹层、抽屉、URL 路由；行内展开范式维持。
- 不引入前端框架或 CSS 库（零 npm 运行时依赖维持）。

### 守护机制 {#console-visual-guard}

- `npm run build`（tsc --noEmit + vite build）锁类型契约；构建产物直出
  `core/internal/console/webroot` 并随仓库提交。
- 交互回归（Playwright）：板块导航点击滚动与高亮、统计卡定位、任务行展开、
  规范行展开正文、选两份快照出 diff、实时开关切换、零 console/page error。

本节按 §N 只追加规则新增。

---

## 失效仓库条目的一键清理（repo prune，2026-09-27 追加） {#stale-repo-prune}

> **本节整体标废弃（2026-09-27，D1）**：本节的**全部内容**——命令、注册表、守护进程内的
> 内存名单——都是**守护进程长出来的脚手架**。没有进程持有内存副本后，`repos.json`
> 这个文件本身就没有存在理由（req:cli-commands#repo-prune-contract-retired 最后一条记录的「谎报成功」那一整类静默出错
> 从此不可能发生），故 `repos.json` 与 `specrune repo *` 四个子命令整体删除。
> **保留本节的理由**：它是一份 cautionary tale——「内存副本 + 磁盘文件」这个组合
> 怎样造出一个「工具说清理了、其实没清理」的静默错误。

### 背景 {#repo-prune-background}

req:engineering#runtime-directory-retired 的 `repos.json` 是「只增不减」的名单：写入路径有四条（显式 `repo register`
与守护进程侧的 handshake / contextCompile / taskCreate），移除路径只有一条——
用户逐个敲 `repo unregister <路径>`。于是删掉的目录、没挂载的盘符、测试套件
留下的临时仓库根全部沉淀成死条目：`repo list` 给它们标 `[路径不存在]`，看板把
它们计进「N 个路径失效」（req:cli-commands#console-visual-contract），真实仓库被噪声淹没。2026-09-27 实录：一次
全量测试套件就在注册表里留下 7 条残留，收尾只能手工逐条注销。

### 契约（已废弃，2026-09-27） {#repo-prune-contract-retired}
### 非目标 {#repo-prune-non-goals}

- ~~不删磁盘上的任何东西：只动注册表条目。~~ **已废弃**（无注册表）。
- ~~不做「按最后活跃时间回收」「清理 N 天未访问的仓库」等策略化回收。~~ **已废弃**。
- 不在控制台 API 加清理入口（只读边界维持）。**继续有效**（req:cli-commands#console-visual-system 已随前端迁出废弃，本条的现落点是 req:cli-commands#console-detail-contract 只读边界）。

### 守护机制 {#repo-prune-guard}

- ~~`daemon.RepoRegistry.PruneMissing` 单测……~~ **已废弃**（`daemon/repo.go` 240 行整包删除）。
- ~~CLI 本地兜底单测……（无 IPC、无 `call()`，因此不留 req:engineering#runtime-directory-retired 的残留）~~ **已废弃**。**注**：「测试不得在真实用户数据面留残留」这条纪律**仍然有效**，其现落点是哨兵文件与缓存不跨测试残留（req:architecture#bridge-no-cache 守护机制）。

**净效果（D1）**：本节记载的「清理了但守护进程又把死路径写回」这一整类静默出错，
**从此不可能发生**。死路径积累问题回到「用户自己管文件」的常态——而本项目已不需要
跨仓库名单（看板只服务当前 cwd 的仓库，req:scope#what-is-in-scope），连积累的动机都没有了。

本节按 §N 只追加规则新增。

---

## `upgrade` 命令：从 GitHub Release 自更新二进制（2026-09-30 追加） {#upgrade-command}

### 背景与裁决 {#upgrade-background-decision}

v0.1.1 曾裁决「不设 upgrade 命令、不联网下载二进制」（req:scope#non-goals、req:architecture#daemon-lifecycle-retired、req:scope#explicitly-not-in-scope、req:cli-contract#cli-self-discovery-contract 原锚点），
依据是「二进制更新以本仓库构建分发为准，不存在需要人工触发升级命令的场景」。该前提
随本仓自 release v0.1.3 起经 GitHub Releases 分发全套平台二进制（3 平台 × amd64/arm64
+ `checksums.txt`）而失效，v0.1.3 推翻该裁决，本节定义 upgrade 行为。命令面新增
`upgrade`，但**不并入** req:scope#what-is-in-scope 生命周期命令的三条纪律：显式调用即确认（防误跑靠
`--check`，非交互确认）；备份形式为改名留 `.old`（非副本）；无 dry-run（查询即
`--check`）。

安全面评估：无常驻进程、无跨进程协议（req:architecture#injection-bridge-percall），升级只替换「正在运行的这个文件」，
不引入新的常驻面或网络服务面；版本错配仍由「宿主 spawn 时拿到 PATH 上的版本」
自然消解，本命令不改变该结论。

### 行为契约 {#upgrade-behavior-contract}

- **查询**：`GET https://api.github.com/repos/jsfaint/SpecRune/releases/latest`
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

### 已知限制与边界 {#upgrade-known-limits}

- `checksums.txt` 未签名，只防**传输损坏**，不防 release 资产被投毒——防投毒依赖
  GitHub 平台侧完整性，不在本项目威胁模型（自用/小团队，req:scope#confirmed-decisions）内。
- **本仓当前为私有（2026-09-30 实测）**：GitHub 对匿名访问私有仓一律 404（与
  「不存在」不可区分），故私有阶段升级必须配置 `GITHUB_TOKEN` / `GH_TOKEN`，报错
  形态是「HTTP 404」；仓库转公开后无令牌即可匿名工作，命令行为不变。
- 不做：自动/后台检查更新、prerelease 与 beta 通道、增量更新、回滚命令（回滚靠
  手工把 `.old` 改回原名）。
- 实现仅用 stdlib（`net/http` / `crypto/sha256` / `encoding/json`），不引入
  go-selfupdate 类第三方库，与 req:engineering#go-engineering-constraints 依赖最小化取向一致。

---

## 废弃资产自愈：`safe-file-delete` 首次投入使用 {#safe-file-delete}

### 背景 {#delete-background}

2026-10-05 的闭环审计（`.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/`）
查出：`specrune-channel` 这个 **v0.1.2 已整体删除的特性**，其 skill 仍留在
`.agents/skills/` 下，且**当前可被模型加载**。

| 检查项 | 结果 |
|---|---|
| `.agents/skills/specrune-channel/` | 6 个文件在位 |
| core 资产 `skills/specrune-channel/` | 不存在（v0.1.2 `f128ae9` 随特性一并删除） |
| `specrune channel --help` | 「未知命令」 |
| 6 个文件内 `specrune channel` 命令引用 | 69 处，全部失效 |
| 模型 `<available_skills>` | 在列 |

危害不在于文件占地方，而在于它的 `description` 精准命中真实高频意图
（「派一个 agent」「跨 agent 评审」「多 agent 协作」），宿主会据此加载一份
**教模型运行不存在命令**的文档，并把会话带进死路。

**成因**：`f128ae9` 删了 core 资产，但没清本仓库自己的安装副本；`.agents/`
直到 8 天后的 `fde9055` 才首次被 git 跟踪，于是把孤儿提交进了仓库。

**它为什么至今没被自愈机制清掉**：机制其实**存在且完整接线**——
`MigrationSafeFileDelete`（枚举与语义见 `manifestprune.go:132-137`）、
分类（`updater.go:567`）、展示（`lifecycle.go:169`）、
执行（`lifecycle.go:312`，连带 `RemoveHash` 摘清单键与 `CleanupEmptyDirs` 清空目录），
外加 `PruneOrphanManifestKeys` 会自动剪掉无人认领的清单键。
缺的只是**一条迁移条目**：`AllMigrations()` 里从未有过 `safe-file-delete`。
一条为废弃文件准备的机制，从未被使用过。

### 裁决记录 {#delete-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 怎么清 | **加 safe-file-delete 迁移条目** | 手删文件 + 手改清单：只修好本仓库，所有存量仓库继续带毒 |
| 2 | 覆盖几个路径根 | **两个**：`.agents/skills/` 与 `.pi/skills/` | 只做 `.agents/`：停在 0.1.1 之前、没跑过 rename-dir 迁移（该迁移需要 `--migrate`）的用户文件仍在 `.pi/skills/` |
| 3 | 要不要提升 `ScaffoldVersion` | **不提升** | 抬高会让新 init 的项目版本高于二进制，触发「安装版本高于工具」的降级闸门。safe-file-delete 的安全性由哈希保证，不属破坏性变更 |
| 4 | 反向验证 | **必须**：改过内容的文件不被删 | 只测「能删」：哈希白名单一旦失效也不报错，留着比没有测试更坏 |

### 契约 {#delete-contract}

**新增 12 条 `MigrationSafeFileDelete` 条目**

- `.agents/skills/specrune-channel/` 下 6 个文件 + `.pi/skills/specrune-channel/`
  下同样 6 个（同一批 `AllowedHashes`）。
- `Version` 记 `0.1.2`（该特性的移除版本）。`ClassifySafeFileDeletes` 用的是
  `AllMigrations()` 全量而非按版本过滤——safe-file-delete 是幂等且哈希受控的，
  每次 update 都重新判定一遍才对。
- `AllowedHashes` 取 6 个文件的 `ComputeHash`。该值**必须**由 Go 的 `ComputeHash`
  产出：手工用 PowerShell / sha256sum 复算会因换行与 BOM 处理差异得到不同值，
  而白名单失配的后果是文件**永远不被清理**（静默失效，不报错）。

**删除是哈希受控的，不是路径匹配**

- 内容逐字节命中 `AllowedHashes` 才删（`Action = "delete"`）。
- 用户改动过的文件哈希必然不同 → `skip-modified`，**自动留下**。安全不靠
  「用户记得加 `--migrate`」，靠内容本身。
- `ProtectedPaths`（`.specrune/{workspace,tasks,spec}` 等）内的路径一律不删。
- 当前模板仍然拥有的路径不删——某个后续版本可能有意恢复这条路径。
- 命中 `update.skip` 的路径不删。

**存量交代补账**

- 文首 v0.1.2 修订记录的「存量交代」只提了 `.trellis/workflow/agents/`，
  **漏了 skills 目录**。就地补上 `.agents/skills/` 与 `.pi/skills/` 的说明：
  跑一次 `specrune update` 即自愈。

### 已知边界 {#delete-known-limits}

**`.pi/skills/` 那 6 条在多数仓库上会命中 `skip-missing`。** 这是正常且正确的：
文件已被 rename-dir 迁移搬到 `.agents/skills/`，原地没有东西。保留这 6 条是为了
覆盖「从未跑过 `--migrate`」的存量仓库，而不是为了删两次。

**本节无法验证「别的仓库」是否真的被覆盖。** 单元测试只能证明分类逻辑对
（哈希命中→delete、改过→skip-modified、缺失→skip-missing）。真实存量仓库的
自愈需要外部样本才能验证，本节不声称已验证。

### 非目标 {#delete-non-goals}

- 不改 `ExecuteSafeFileDeletes` / `ClassifySafeFileDeletes` 的删除逻辑本身
  （机制已完整，本节只是首次投用）。
- 不给 `AnalyzeChanges` 加「清单有、模板集没有」的差集报告——**上一轮的判断有误**：
  `PruneOrphanManifestKeys` 已覆盖该差集并自动剪除。误判源于把「`manifestprune.go`
  里搜不到 `channel`」读成了「没有这个文件」，而它确实存在。
- 不动其它 skill，不做孤儿文件的全仓扫描工具。
- 不为「被用户改过的 channel 文件」提供迁移路径：那是用户数据，保留即可。

### 守护机制 {#delete-guard}

- `internal/trellis/manifestprune_test.go`（或就近新建）：12 条条目存在、
  `Version` 为 `0.1.2`、`ScaffoldVersion` 未被本节改动。
- **反向断言（最关键）**：把某个 channel 文件改一个字后，
  `ClassifySafeFileDeletes` 必须给出 `skip-modified` 而非 `delete`，
  且 `ExecuteSafeFileDeletes` 执行后该文件仍在。只测「能删」的白名单是废的。
- 缺失路径给 `skip-missing`；受保护路径给 `skip-protected`；
  当前模板重新拥有的路径不产生条目。
- `.specrune/.template-hashes.json` 里不再有 `channel` 键（本仓库实跑 update 后验证）。

## 选项登记补全与未文档别名清除（2026-10-06 追加） {#option-registration-cleanup}

### 背景 {#option-registration-background}

一批选项已实现（有读点、真生效）但帮助与规格两侧都没登记。帮助不列 = req:cli-contract#cli-self-discovery-contract 自发现
契约的盲区：agent 敲 help 查不到的选项等于不存在，而平台侧提示语还在教用户跑它；
规格不记 = 现状漂移。本节逐条裁决「写进帮助 / 写进规格 / 删除」并落登记。

编号说明：按 §N 只追加规则本节应为「末节 +1」；撰写时 req:cli-contract#task-validate-exit-code（task validate 退出码
契约）与 req:scope#manifest-template-diff（清单与模板集合的差集）已先占号，故落为 47。

### 登记一：init 三个选项写进帮助 {#init-options-documented}

| 选项 | 读点 | 语义 | 裁决 |
|---|---|---|---|
| `init --dir <路径>` | `cmdInit`（`internal/cli/misc.go`） | 目标目录显式覆盖；缺省当前目录，不向上寻找 | **写进帮助** |
| `init --platform pi\|opencode\|none` | `cmdInit`（`internal/cli/misc.go`） | 存量单选；与 `--pi`/`--opencode` 互斥（同时给报错）；`piplatform/extension.ts` 的提示语在让用户跑 `init --platform pi`，帮助却查不到——req:cli-contract#cli-self-discovery-contract 的活体违反 | **写进帮助** |
| `init --json` | `cmdInit`（`internal/cli/misc.go`） | InitResult 以 JSON 输出；给了它**不弹重初始化菜单**（脚本化重初始化的前提） | **写进帮助** |

写进帮助而不是删：三个都有真实语义与消费方；`--dir` 的帮助尾注原本就暗示了它
（「目标目录是当前目录」是默认值表述）。尾注据此改为「目标目录默认当前目录
（`--dir` 可显式指定），不向上寻找祖先的 `.specrune/`」。

守护：`help_test.go` 的 `TestInitHelpListsImplementedFlags` 断言 initHelp 必须为三
选项各给出**条目行**，且关键语义落在条目行上（`--dir`↔缺省当前目录、`--platform`↔
互斥、`--json`↔菜单抑制）。断言按条目行锚定而非全文 Contains：旗标名还会出现在
用法梗概（`[--json]`）、语义词还会出现在别的选项行（「不弹菜单」也在 `--force` 行），
只查 Contains 删掉条目行照样全绿——首轮变异验证实测过这个假绿，断言已收紧；
三个选项的条目行逐一删除均红（变异验证：删行 → 红，还原 → 绿）。

### 登记二：规格侧原缺登记的已实现选项 {#spec-side-options-registered}

以下选项此前只存在于代码与部分帮助文本里，无任何规格锚点，现收进本节：

| 选项 | 读点 | 语义 |
|---|---|---|
| `init --json` | `cmdInit` / `runInit` | 见 47.2 |
| `snapshot show --full` | `cmdSnapshot` show 分支（`internal/cli/misc.go`） | 缺省只列元数据与注入条目/被裁清单，**不打印正文**；`--full` 追加打印完整注入块正文（条目上的「已截断」标记反映的是注入时的预算截断，不是显示截断） |
| `inject --quiet` | `cmdInject`（`internal/cli/context.go`） | 非 SpecRune 项目 / workflow 出错时静默返回 nil——全局钩子注册时不污染终端 |
| `mem --include-children` | `cmdMem`（`internal/cli/mem.go`） | search / context：把 OpenCode 子智能体的子会话合并进父会话（消费点在 search 与 context 两个 handler；`list` 不读取） |
| `session record --content-file <路径>` | `cmdSessionRecord`（`internal/cli/session.go`） | 从文件读正文 |
| `session record --stdin` | `cmdSessionRecord`（`internal/cli/session.go`） | 从 stdin 读正文 |
| `session record --idempotency-key <键>` | `cmdSessionRecord`（`internal/cli/session.go`） | 幂等键 |
| `context --mode` 取值清单 | `sessionModes` 表（`internal/cli/context.go`，唯一来源） | 七值：`default / stable / volatile / split / record / packages / phase`；`--step` 仅 phase 用 |

### 裁决：五个未文档别名删除 {#undocumented-aliases-removed}

| 别名 | 正名 | 读点 |
|---|---|---|
| `--dev` / `--assignee` | `--developer` | `cmdInit`（`internal/cli/misc.go`） |
| `--desc` | `--description` | `taskCreate`（`internal/cli/task.go`） |
| `--root` | `--repo` | `repoRoot`（`internal/cli/cli.go`，影响全部命令） |
| `--contextKey` | `--context-key` | `session` / `sessionForTask`（`internal/cli/cli.go`）、`cmdSessionRecord`（`internal/cli/session.go`） |

删除理由：别名是隐藏面——用了不报错、帮助规格都不提、读代码要维护两份真相；
登记别名则徒增噪音（每加一个都要过一遍帮助）。删除前全仓核实零使用（`.pi/`、
`.opencode/`、平台资产、docs、parity 测试；检查轮 rg 复证仍零命中，命中仅为
本节的删除记录自身）。
项目早期是删除的最低成本窗口：越晚删，假想的存量脚本越多。每处删除点留一句
代码注释引用本节。

### 边界影响与自我纠错 {#option-registration-boundary}

`parseArgs` 不拒未知 flag（既有契约，见 `.specrune/spec/backend/cli-command-surface.md`
req:scope#v01-feature-scope）：删除后旧别名写法**静默失效**——不会报「未知选项」。自我纠错闭环仍成立
（req:cli-contract#cli-discovery-contract）：误用别名的典型形态会让正名侧的既有报错接住——例：`task create --desc "x"`
因标题为空触发 usagef，报错文本列出正名 `--description`；`init` 缺 `--developer`
时交互询问 / 非交互报错。给 `parseArgs` 加未知 flag 拒绝是独立任务，不在本节范围。

### 不做 {#option-registration-not-done}

- 不给 `parseArgs` 加未知 flag 拒绝（改动波及全部命令，独立任务）。
- 根帮助不逐条列 init 选项：根帮助是组级汇总，init 细项在 `init help`，
  不重复展开。
- 不动 `--package`、`--type` 等已登记选项。
---
---
