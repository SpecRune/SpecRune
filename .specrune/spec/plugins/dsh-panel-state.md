# DSH 面板客户端状态契约

> 面板（`plugins/dsh/panel/lib/client.js`）是打进 DSH web 应用的 client 插件。
> 本文是它的 UI 状态持久化与挂载语义的实现契约，来源是 11-08/11-09
> 「面板状态记不住」六轮拉锯的复盘（决策依据见该任务执行记录与 sessions）。

## 职责与边界 {#scope}

面板客户端状态分两类，持久化策略不同：

- **用户意图**（收起集合、宿主卡折叠、滚动位置）：必须跨「切换对话 →
  切回」存活——DSH 的 `main` 席位组件在切对话时整体卸载、切回时重新挂载，
  内存态必然清零，持久化是唯一活路。
- **数据缓存**（tasks、worktrees、真检结果）：挂载后重拉即可，不持久化。

## 任务列表的时间语义 {#task-list-time}

项目卡「工作流」段的任务行只显示与排序 `task.json` 的业务日期：活跃任务用 `createdAt`，归档任务用 `completedAt`（缺失或非法时回退 `createdAt`）；归档组头仍按 `archive/<YYYY-MM>/` 的归档月份分组（req:core/disk-format#archive-writes）。

- **不得用任务目录的 birthtime / mtime 代替任务时间**：复制、迁移、`git checkout`、批量归档都会重置这两个时间；它们只能说明「文件何时落到这台机器」，不能证明任务何时创建或完成（11-25 实测：44% 归档行的 mtime 月份与归档组头不一致，大量任务同秒聚簇）。
- **显示与排序必须同源**：活跃行显示 `创建 YYYY-MM-DD`，归档行显示 `创建 YYYY-MM-DD · 完成 YYYY-MM-DD`；行上显示的日期就是排序键。
- **日期精度由 `disk-format` 的 `createdAt` / `completedAt` 决定（只有 `YYYY-MM-DD`，req:core/disk-format#task-json-keys）**：面板若需要精确到时分秒，必须先改 `task.json` 的写入契约，不能从文件系统时间反推。
- `GET /specrune/tasks` 的 `born` / `at` 是历史文件系统字段，仅为兼容保留；任务列表不得消费，新代码也不得用目录时间补任务时间。
- 同日期按任务目录名升序稳定排序，不随「从晚到早 / 从早到晚」翻转；组内无时间任务恒排最后。

## 任务详情的调研读取面 {#task-research-read}

`GET /specrune/task` 的 `researchFiles` 由 `readResearchFiles(dir)` 聚合三类来源；前端「调研」标签的条件是 `docs.research` 或 `researchFiles` 非空：

- **任务根 research.md**：单报告兼容形态，仍同时进 `docs.research`（既有契约）；与 research/ 目录并存时两者都进 `researchFiles`，根文件不被遮蔽。
- **任务根 `research-<slug>.md`**：历史旧命名，仅为存量兼容读取展示，不是新产物形态；新任务一律写 `research/<slug>.md`，`doctor` 对活跃任务给 warning 提示迁移。
- **任务 research/ 目录第一层 `.md`**：唯一标准落点（平铺、不建子目录），扩展名大小写不敏感。

清单项形状固定 `{name, at, bytes, truncated, content}`，按 mtime 从晚到早排序；同名文件去重时 research/ 内版本优先，单文件仍按 1 MiB 字节生切。research/ 子目录、非 `.md` 条目，以及旧版 workspace 目录、`docs/` 等任务目录外文件一律不读。落点契约见 req:core/disk-format#research-file-visibility。

## 任务详情的记录读取面 {#task-record-read}

`GET /specrune/task` 的 `sessionRecords` 由 `readSessionRecords(repo, taskRef)` 产生：
扫 `<repo>/.specrune/sessions/*.md`，取 frontmatter `task` 等于任务目录名（短名兜底）的记录；
清单项形状固定 `{name, at, bytes, truncated, content, body, meta}`，按文件名（UTC 时间戳）倒序。
`content` 保留全文（含 frontmatter，兼容既有字段）；`body` 为去掉 frontmatter 段及其后空行的正文，
`content`/`body` 均按 1 MiB 字节生切；`meta` 为结构化 frontmatter 键集
（`title`/`status`/`created`/`developer`/`platform`/`branch`，空值省略）。畸形记录（缺闭合 `---`、
缺 `id`，或 `id`/`task` 为空值——空值视为缺失）跳过该条，不整体失败。
前端「记录」标签的条件是 `docs.record` 或 `sessionRecords` 非空；
任务目录的 record.md 保留为历史兼容来源，固定附在清单末尾，不参与会话记录的时间序。

## 存储介质：服务端文件，不用 localStorage {#server-side-storage}

DSH webview 的 `localStorage` 在会话切换时不保证落盘（11-08 实录：切对话
回来全丢）。面板 UI 状态一律走 `GET/POST /specrune/ui-state`，落到中立目录
state/ 下的 ui-state 状态文件（tmp + rename 原子写）。两条路由豁免 repo 守卫
（豁免必须按 `method + path` 精确匹配，见任务记录里的越权教训）。

读回必须禁缓存：服务端 `cache-control: no-store` + 客户端
`fetch(url, { cache: "no-store" })` 双保险，防内存缓存回放旧值。

## 水合闸必须是状态旗 {#hydrated-flag}

挂载时序：默认值 → fetch → apply（套用存档）→ 写 effect。写 effect 绝不能
在水合完成前落盘，否则初始默认值会覆盖存档。判据：

- **闸用 state（`hydrated`）不用 ref/consume-once 标记**：同一提交里 effect
  按声明顺序执行、闭包捕获的是本拍值——ref 标记是否已设取决于声明序，
  换个位置就漏（11-08 实录：hostsOpen 每次
  挂载被初始 true 覆盖）。`hydrated` 是 state 时，它的提交时序由 React
  保证，与声明顺序无关。
- apply 的 `setXxx(saved)` 与 `setHydrated(true)` 同拍，下一拍写 effect
  看到的已是存档值，写回同值无害。

## 预热只取数，不展开 {#warm-no-expand}

任何「进面板让内容立即可见」的预热逻辑只允许预取数据，不允许改用户意图
状态。11-09 实录：预热对每个项目调 `expandProject`，把水合回来的收起集合
清空还写回存档——这是「记不住」的最后真凶，且比持久化功能早出生，谁也
没想到它。新写预热时自查一句：**这个 effect 会不会动用户能手动改的状态？**

## 滚动位置：只在卸载时写 {#scroll-unmount-write}

scroll 事件的来源不可判定——用户滚轮、布局钳位（内容变矮浏览器夹回
scrollTop）、`scrollIntoView` 三者事件同貌。因此：

- **滚动期间不写盘**。scroll 事件只更新内存里的 `lastGood`，且须同时满足
  「1.5s 内有真实输入（wheel/touchmove/keydown）」与「scrollHeight 未收缩」
  ——前者排掉程序定位，后者排掉钳位（钳位只发生在容器变矮时）。
- **唯一落盘时机是组件卸载**（cleanup 写 `lastGood`，不写当前值——当前值
  可能已被钳到顶）。
- 还原（挂载后）：等内容长够（`scrollHeight - clientHeight >= 存档偏移`）
  再落位，逐帧探测、上限 90 帧；恢复窗口内的 scroll 事件一律不写。

## 测试形态：真装配优先 {#real-assembly-tests}

源码级正则断言钉的是**形状**（这行代码长什么样），对时序、竞态、提交序
类 bug 天然免疫——六轮拉锯里正则测试一直全绿。行为必须靠真装配端到端
验证（`plugins/dsh/panel/test/hosts.test.mjs` 的模式：假 ctx + 假 subprocess + 真 HTTP 路由）。
两类都要：正则钉契约形状防回退，端到端钉行为防假绿。宿主管理经 npx 取用安装器后也
一样：调用仍走 DSH 的 subprocess 服务，假 subprocess 截获的 argv 要能断言取用形态
（`npx --yes <包名>@<版本> <子命令>`，旗标在位置参数前）与超时（`status` 60s，
`install` / `uninstall` 300s）。

排查纪律：**同一个 bug 第二次修不死时，停止第三个假设，先上插桩**
（请求级日志 / 写入标记）拿证据。本次破案靠的就是 GET/POST 逐请求日志，
两轮无效假设的成本远高于插桩的十行代码。

## 向导步骤链：装配形状与落点契约 {#wizard-chain}

「添加项目」向导（`plugins/dsh/panel/lib/client.js` 的 `AddProjectWizard`）用
`steps(...)` 拼步骤数组、`chain(...)` 顺序执行。两处契约曾不一致，导致 clone /
新建项目两个 tab 点执行必崩（`step.fn is not a function`）：

- **`steps()` 首参必须是单个步骤对象**，不是数组。签名是
  `steps(init, extra)`——`init` 单个对象 + 勾选平台产生的 `hostSteps()` + `extra`。
  历史 bug：clone/create 两处传成 `steps([{...},{...}], [reg()])`，展开后首元素是
  数组，`chain` 里 `step.fn(d)` 抛错。装配逻辑抽成纯函数 `buildSteps(init,
  hostSteps, extra)`，首参 `Array.isArray(init)` 时**显式 throw，不静默展平**
  （静默展平会把误用藏起来，下次换成别的错形状还会崩）。local tab 一直是单对象
  形态 `steps(localInit(), [reg()])`，所以只有 clone/create 坏——不是全局回归。
- **落点推进优先级固定为 `step.dir() > r.dir > 保持上一步 d`**，由纯函数
  `advanceDir(step, r, d)` 统一实现（空串视为「未给出」回退下一优先级）。不要
  只读 `r.dir`：步骤自报的 `dir()`（如 create 的 `join(parent,name)`）优先于
  路由返回的 `r.dir`。
- **clone 落点必须来自磁盘事实，不按 URL 尾段猜**：clone 路由对 parent 做前后
  `readdir` 差集，唯一新增目录再跑 `git rev-parse --show-toplevel` 修正 worktree
  根；新增多个或零个可判定时返回 500 错误让用户手动选，绝不静默 init 到错目录。
  create 路由直接返回 `{ok:true, dir}`，与 clone 同形状。

测试形态沿用 req:plugins/dsh-panel-state#real-assembly-tests「真装配优先」：`plugins/dsh/test/wizard-chain.test.mjs` 从
`client.js` 的 `#region wizard-chain-pure` 区间提取真实纯函数求值（client.js 是
浏览器 bundle，无法 ESM import），并配源码守卫防「数组误传 / nextDir 死契约」回退。

## 面板修复必须部署到运行时副本才生效 {#panel-deploy-to-runtime}

**改了 `plugins/dsh/panel/` 的源不等于 DSH 会跑新代码。** DSH 面板是 client 插件，
运行时从**中立目录** `~/.dsh/specrune/panel/lib/`（`<DSH_HOME>/specrune/`）加载
`<DSH_HOME>/specrune/panel/lib/client.js` 与 `<DSH_HOME>/specrune/panel/lib/index.js`，
那是安装器写的**副本**，不是本仓库软链。只改仓库、
不重装，重启 DSH 加载的仍是旧副本——症状是「测试全绿、代码明明改了，真实 GUI 行为
不变」（2026-11-14 clone/create 崩溃就这样白等了一次重启）。

部署链路（三条独立副本，别漏中间层）。安装器包不落 npm 全局，中间层是**安装器入口
自己所在的包目录**：跑的是哪份安装器，输入源就是哪份。

| 层 | 路径 | 是什么 |
|---|---|---|
| 开发源 | `plugins/dsh/panel/lib/` | 本仓库，改这里 |
| 安装器包目录 | `<包根>/panel/lib/`：npx 缓存副本 `<npm 缓存>/_npx/<hash>/node_modules/specrune-dsh-host/`、显式全局安装的 `$(npm root -g)/specrune-dsh-host/`，或仓库工作区 `plugins/dsh/` | `install` 的**输入源**，取自 `plugins/dsh/src/install.mjs` 自身所在的包根 |
| 运行时副本 | `~/.dsh/specrune/panel/lib/` | **DSH 实际加载**，安装器的输出 |

**正确部署顺序（本仓库 dogfood）**：直接从仓库工作区跑安装器的 bin 入口
`node plugins/dsh/bin/specrune-dsh.mjs install --force`（它读 `plugins/dsh/`、写中立目录并更新
`<DSH_HOME>/specrune/specrune-install.json` 的哈希、重建 profile 链接）→ 重启 DSH。改完用
`diff` 确认运行时副本与修复源逐字节一致再收工。不需要、也不要再把开发源手工同步进任何
全局包。部署之后别顺手跑 `npx specrune-dsh-host@<版本> install`（面板里的宿主安装走的就是
它）：那会取 registry 上的版本，把运行时副本覆盖回发布版，修复悄悄消失。

**注意不要手工 cp 到中立目录**：那会绕过 manifest——默认 `install` 会跳过它
（`--force` 才覆盖并留 `.bak`），且 manifest 条目会丢失（`status` 报「已修改」）。要部署
的修复留在开发源，由安装器从工作区写中立目录，manifest 正常更新。

**断链点在哪（根因，2026-11-14 break-loop；2026-12-07 随安装器不落全局而改）**：安装器
只保证「包目录 → 运行时副本」一段（`plugins/dsh/test/install.test.mjs` 断言中立文件与
包源逐字节一致）。过去「开发源 → 全局包」是**手工同步、无任何保护**：改了仓库源、测试
全绿、评审 green，草稿却从未进全局包，安装器把旧代码重装一遍。现在从工作区跑安装器时
输入源就是开发源，这一段不再存在。剩下的口子有两个：仍从缓存或全局那份包跑安装器
（部署的就不是工作区修复），以及部署之后又经 npx 重装（被发布版覆盖）。**部署漂移守卫
测试仍未加**：它应在本机存在运行时副本时比对开发源与运行时副本，漂移即红并打印上面的
部署命令。开发者侧自查：改完手工 `diff` 一次开发源与运行时副本，逐字节一致才算收工。

## 面板 git 长命令要显式放宽超时 {#panel-git-timeout}

`index.js` 的子进程统一走 `runExe`，默认超时 `SPAWN_TIMEOUT_MS`（15s）——对
`status` / `rev-parse` / `worktree` 这类秒回查询足够，但**网络型长命令会被 15s
掐断**（当前如 `clone`；将来若加 `fetch` / `push` 同理），clone 大仓库或慢网络时
报「命令超时(15s)，已终止」（2026-11-14 修完装配 bug 后暴露的第二层问题）。

契约：网络型 git 命令（当前仅 clone；将来引入的 fetch / push 同样）必须走 `runGitLong`（`runExe(..., GIT_NET_TIMEOUT_MS)`，
**300s**，与同文件 npm 安装用 300_000 同量级），不要复用默认超时的 `runGit`。
当前 `POST /specrune/project/clone` 路由的 `git clone` 已走 `runGitLong`；其余快速
查询仍用 `runGit`。300s 也救不了的是**交互式凭证等待**（私有仓库要认证会一直等
stdin）——那需要另加 `GIT_TERMINAL_PROMPT=0` 之类让它快速失败并明示「需要认证」，
不是调大超时能解决的。
