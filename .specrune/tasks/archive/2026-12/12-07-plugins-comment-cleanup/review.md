# Review ledger

任务 `12-07-plugins-comment-cleanup`。过程台账（七个单元的删除日志、单元评审合并表、证明脚本）在
`.specrune/.runtime/comment-cleanup/`（git-ignored，不入库）；本文件是评审轮次之间唯一的交接物。

第一波按工作单元并行评审，每个单元一个只读 reviewer，结论由主会话合并（合并表
`.specrune/.runtime/comment-cleanup/review-wave1.md`）。单元编号：U1 dsh panel `client.js`；U2 panel
`index.js` + `panel_follow.js` + `locate.js`；U3 dsh `plugin.js` + bin；U4 dsh `src/install.mjs`；U5 opencode
三文件；U6 pi 三文件；U7 claude + codex 各 `src/install.mjs` + bin。

严重度口径：`major` = 删了一条为真且有用的约束、搬移不逐字 / 搬错位置、悬空句、diff 里有日志没记录的
删除、动了代码；`minor` = 漏网的 `req:` / 历史叙述 / 过程叙述、序号标点残留、日志记录不精确；`nit` = 纯风格。

## Findings

### F1 · major · plugins/dsh/plugin.js（U3）
Evidence: 搬移块里「**推模式**」闭合的 `**` 被删，加粗不成对，日志无记录（单元评审 F1）。
- R1 open: 未记录的删除。
- Fix1 fixed 09:24: 随 F2 整段删除（基线 L830-833，含上方 ` *` 空行）。

### F2 · minor · plugins/dsh/plugin.js（U3）
Evidence:「正文用 Pi 版而非 Claude 版…DSH 走推模式，与 Pi/OpenCode 同构，所以取它们的正文」与事实不符——Pi 版代理正文自 `72374d14` 起是拉模式，dsh / opencode 是推模式，三个 agents 目录互不相同。
- R1 open: 与代码对不上的叙述。
- Fix1 fixed 09:24: 删整段；「DSH 走推模式」的约束在 `prefixPromptWithRole` doc 与 provider doc 里已有。

### F3 · minor · plugins/dsh/plugin.js（U3）
Evidence: seed 残留——「其余逻辑（编译、组种子、报错）」，而 `compileSeed` 返回 `{}`；「编译种子后委托 startInProcessRun」。
- R1 open: 与代码对不上。
- Fix1 fixed 09:24: 只删「编译、组种子、」「编译种子后」。

### F4 · minor · plugins/dsh/plugin.js（U3）
Evidence:「退化成「注入到 home 的 AGENTS.md」」对不上——`createRepoRootResolver` 找不到 `workflow.md` 返回 undefined，`assemble` 跳过注入。
- R1 open: 与代码对不上。
- Fix1 fixed 09:24: 删从句，句号留在上一行。

### F5 · nit · plugins/dsh/plugin.js:605（U3）
Evidence: 搬来的「waterfall 里 await 完再落」句末无标点（原以冒号引出列表，列表已删）；只删不改不能补句号。
- R1 rejected: 规则所限（只删不改）。

### F6 · nit · plugins/dsh/plugin.js（U3）
Evidence: 句中删词后变短，不影响通读。
- R1 rejected: 无需处理。

### F7 · nit · log-U3.md（U3）
Evidence: 日志不精确——`subagents.md:158` 实为 `:156`；空行 L825 实为 L824；L832 行原文不逐字。
- Fix1 fixed 09:26: 已改日志。

### F8 · minor · log-U5.md（U5）
Evidence: 三处不精确——L17-19 条写「规范与 README 都没写」，实际 `.specrune/spec/injection-runtime.md:53` 已写 Message 形状；L566-569 条原文末尾的 `//` 是空行；主会话删掉空 `//` 行后 L830 之后 7 处新行号比实际大 1。
- Fix1 fixed 09:41: 改依据（搬仍成立：`design.md` 备选方案 1 点名这条要搬到 push 点）、注明空行、新行号 −1。

### F9 · nit · plugins/opencode/src/plugin.ts（U5）
Evidence: 定位顺序表整句删掉时括注「（让 spawn 自己报 ENOENT）」一并丢了，是裸名档为何不返回 `undefined` 的唯一说明。
- R1 rejected: `BinarySpec` 不可空、spawn 在 try 里、`plugin.ts:497-501` 的告警自带排查步骤，评审建议不必还原。

### F10 · nit · plugins/opencode/src/plugin.ts（U5；基线 `:457`，现为 `:425`）
Evidence:「（req:… 无鉴权面）」连「无鉴权面」三字一起摘，超出「只摘标记」口径。
- R1 rejected（理由已更正，终审 F59）: 「无鉴权面」在 Go 侧写着（`core/internal/cli/hookserve.go:22`「`jsonrpc` 字段与访问令牌，宿主侧实现没有、也不该有鉴权面」）；原先写的「pi 侧孪生句同样整括号删，两宿主一致」不成立，两宿主的一致性由 F59 的补删补齐。

### F11 · nit · plugins/opencode/src/plugin.ts:8（U5）
Evidence: 删句后孤零零一行 `// .cmd。`。
- Fix1 fixed 09:41: 并回上一行（只删一个换行和 `// `）。

### F12 · nit · plugins/opencode/src/plugin.ts:1020-1021（U5；评审时 `:1021-1022`）
Evidence: 搬来的「落盘在 `.opencode/plugins/specrune.ts`…」只对 project 安装成立，global 落在 `defaultGlobalRoot()`（`plugins/opencode/src/install.mjs:162`、`:186`，定义 `:147`；评审时把 `:162` 写成了 `:130`）。
- R1 deferred: 原有措辞，本任务不改写；写进最终汇报。

### F13 · nit · plugins/opencode/src/plugin.ts:398（U5）
Evidence: 错字「若相干」（疑为「若干次」）。
- R1 deferred: 只删不改修不了；建议单独 fix 提交。

### F14 · minor · plugins/pi/src/extension.ts:445（U6）
Evidence:「桥的 error 是裸字符串…：hook-serve 刻意不走守护进程那套带 jsonrpc 字段与令牌的自研协议。」——「守护进程」已退役。
- R1 open: 与代码对不上。
- Fix1 fixed 09:54: 删冒号后的解释从句，保留「桥的 error 是**裸字符串**（不是 JSON-RPC 的那个对象）。」；原因代码旁有，规范 `architecture.md#bridge-no-cache` 也写了。

### F15 · minor · plugins/pi/src/extension.ts:33-34（U6）
Evidence:「格式与 `plugins/opencode/src/plugin.ts` 逐字对齐」——「逐字」不实（警告行多「注入桥」三字、STABLE 微缓存行尾不同）。
- R1 open: 与代码对不上。
- Fix1 fixed 09:54: 删「逐字」二字。

### F16 · minor · log-U6.md（U6）
Evidence: 旧 L40-41 整行记「删｜规范已写」，但末半句「误关会让子会话收到主会话的注入」因果写反，应记「对不上」。
- Fix1 fixed 09:54: 日志拆成两行、计数订正；代码不动。

### F17 · nit · log-U6.md（U6）
Evidence: 依据不实两处——旧 L17-19 应归「规范已写」（`injection-chain.md:63`）；旧 L967-969 的「约束半句…规范未载」不准（`subagent-dispatch.md:35-38` 已写）。
- Fix1 fixed 09:54: 改日志依据；代码不动。

### F18 · nit · plugins/pi/bin/specrune-pi.mjs:5（U6）
Evidence:「它不写 settings.json」的「它」与文件头主语「安装器」之间隔了一行 `try {`。
- R1 rejected: 仍能追溯，读成下一行的 `main` 也成立。

### F19 · nit · plugins/pi/src/extension.ts:57-59（U6；修后 `:57-58`）
Evidence: 摘括号后「// .cmd。定位顺序见」只剩半句、折行别扭；`:1002`（JSDoc 内，显示宽 135）、`:1042`（宽 130）过长（评审时写的 `:1004`、`:1043` 偏了 2 行，Round 3 更正）。
- Fix1 fixed 09:54: 并句——只删换行与注释前缀，三行并成两行。
- R1 rejected: 过长行不动（重排要先放宽「只删不改」）。

### F20 · minor · plugins/dsh/panel/lib/index.js（U2）
Evidence:「排在 repo 守卫之前：」对不上——repo 守卫（`index.js:981-983`）对所有路由先生效，宿主路由靠 `REPO_FREE_ROUTES`（`index.js:803-804`）才过。
- Fix1 fixed 10:11: 删该短语。

### F21 · minor · plugins/dsh/panel/lib/index.js:1382（U2）
Evidence:「`..` 之前都能越界」的「之前」读起来像「现在不能了」。
- Fix1 fixed 10:11: 删「之前」。

### F22 · minor · plugins/dsh/panel/lib/index.js（U2）
Evidence: 漏网日期括注「（10-19 用户需求）」；同单元同类括注已删成「（用户需求…）」。
- Fix1 fixed 10:11: 删「10-19 」。

### F23 · minor · plugins/dsh/panel/lib/index.js:245（U2）
Evidence: 时间戳口径块（`:244-249`）与规范 `.specrune/spec/plugins/dsh-panel-state.md:20-23` 冲突（既有问题，非本任务引入）：「面板要精确到时分秒，只能取文件系统时间」与两个箭头释义都不成立——任务行只取 `createdAt` / `completedAt`，`client.js` 不消费 `dirAt` / `dirEnd`。
- R1 deferred: 只删不改修不了，整块删会连带丢 `files.*` 的机械描述；另开改措辞任务，`:1526`「给每条任务补上目录时间」一并补「兼容字段、列表不得消费」。

### F24 · nit · plugins/dsh/panel/lib/index.js:546-547（U2）
Evidence:「（」落在行尾。
- Fix1 fixed 10:11: 挪到下一行行首（只动空白）。

### F25 · nit · plugins/dsh/panel/lib/index.js:816（U2）
Evidence: 句末「。」随括注整行删时被带走。
- Fix1 fixed 10:11: 补回（「漏豁免会把轮询全部 400，升级明明在跑却报「缺 repo」退出。」）。

### F26 · nit · plugins/dsh/panel/lib/index.js:527（U2）
Evidence:「，所以整段挪进 promise 链」带变更口吻。
- Fix1 fixed 10:11: 删（结构由下面的 `.then(` 自解释）。

### F27 · nit · plugins/dsh/panel/lib/index.js:909-912（U2）
Evidence:「拓扑兜底推导已删：」是历史引导语（基线 L931 还带「，10-19 两轮实录证伪」）。
- Fix1 fixed 10:11: 删引导语与日期实录，「别加回来」的依据（merge-base==tip 两种形状分不清）与结论原样保留，仍是基线原有的括号块。

### F28 · nit · plugins/dsh/panel/lib/index.js:1168（U2）
Evidence: 删主语「升级」后偏电报体（「**异步 + 日志落盘**（死锁修法见 runExe 的 logFile 注释）：立即回 runId…」）。
- R1 rejected: 原文是「升级改为**异步 + 日志落盘**」，只删不改没法只还原主语；所在处理器就是 `POST /specrune/project/update`，不歧义。

### F29 · minor · plugins/dsh/src/install.mjs（U4）
Evidence:「迁移前的 dry-run 顺序是…」的历史参照；顺序现在仍成立（`npm/cli/lib/installer-core.mjs:2280-2292` 先 `installExtra` 后 `installSummary`）。
- Fix1 fixed 10:20: 删「迁移前的」。

### F30 · minor · plugins/dsh/src/install.mjs（U4）
Evidence:「…在旧输出里有固定顺序」的「旧输出」指已删除的 Go 安装路径（`c4913471`）；仓库内消费方都按字段名取值。
- Fix1 fixed 10:20: 删「在旧输出里」。

### F31 · nit · plugins/dsh/src/install.mjs:671（U4）
Evidence:「profile 现在是两层混合所有权：」——只删「现在」即通顺，日志「删后不通顺」的理由不成立。
- Fix1 fixed 10:20: 删「现在」。

### F32 · major · plugins/claude/bin/specrune-claude.mjs、plugins/codex/bin/specrune-codex.mjs（U7）
Evidence: pnpm 10 理由从句被按「规范已写」删，但 `.specrune/spec/npm/npm-distribution.md:253` 约束的是「用 postinstall 下载二进制」，不是「安装器不走 postinstall 写宿主配置」；opencode / dsh / pi 三个 bin 都留着。
- R1 open: 删了一条为真且规范没写的约束。
- Fix1 fixed 10:33: 逐字还原。claude 回到文件头 L3-4（破折号从句，仍是一句）；codex 原文是独立的第二句，整句搬进 `try {`、import 之上（`:5`，pi bin 先例），文件头仍一句。五个 bin 口径一致。

### F33 · major · plugins/codex/src/install.mjs（U7）
Evidence:「// mergeHooks 补上共享 CLI 的命令改写。」——移植来源删掉后剩半截话，「补上」没有参照物。
- R1 open: 悬空句。
- Fix1 fixed 10:33: 删该行与其下的空 `//` 行；后面的行为说明（`:322-324`）完整。

### F34 · minor · plugins/codex/src/install.mjs:316（U7）
Evidence: `sameMatcher` doc「对齐 Go 的 reflect.DeepEqual」是悬空指针（Go 侧调用方已删），且与 `JSON.stringify(a ?? null) === JSON.stringify(b ?? null)` 语义并不相同；后半句解释 `?? null` 的必要，不能整句删。
- Fix1 fixed 10:33: 只删「对齐 Go 的 reflect.DeepEqual」，留「sameMatcher：模板里 SessionStart / UserPromptSubmit 没有 matcher（undefined），SubagentStart 是字符串。」

### F35 · minor · plugins/claude/src/install.mjs:10、plugins/codex/src/install.mjs:10（U7）
Evidence: BUNDLED_CORE 句 2「插件不依赖 specrune 包——CLI 是机器上的全局共享二进制，不由每个插件各带一份。」规范 `npm/npm-distribution.md:20-22`、`platform-registry.md:39-45` 已写。
- R1 rejected: 该块在 import 之后属正文注释，`design.md` §2 的删除类不含「规范已写」，U4 / U5 评审都留。反向统一：pi `install.mjs` 当初因「不再」整句删了，现已逐字补回（`:8`，只少「再」字），五个宿主一致。

### F36 · minor · plugins/codex/src/install.mjs（U7）
Evidence: `bundledRel` doc 第二句「放进 `<项目根>/.codex/specrune/bin/`：这个目录只归本工具，卸载时整目录清掉…」与首句「不往里写东西」矛盾，是旧版还往里写时的理由。
- Fix1 fixed 10:33: 整句删（现 `:122-123`）；卸载清场的说明 `uninstallExtra` doc 已有。

### F37 · minor · log-U7.md（U7）
Evidence: 日志行号 / 行数不精确——两条「L170」应为 L197；`wc -l` 是 912→902、917→907；bin `@@ -1,12 +1,11 @@` 是 12→11。
- Fix1 fixed 10:33: 已改日志（worker 汇报里的同款数字一并订正）。

### F38 · major · plugins/dsh/panel/lib/client.js（U1，基线 L1610）
Evidence: 整行「// 排序切换：默认从晚到早，点一下翻成从早到晚；」被删，日志无记录；内容复述 Tooltip 文案与 onClick。
- Fix1 fixed 10:50: 不还原，补日志。

### F39 · major · plugins/dsh/panel/lib/client.js（U1，基线 L3274）
Evidence: 整行「// 详情页整体交给 TaskDetailView（它内部渲染 head + body）：函数组件」被删，日志只记了 L3275 后半；两行冒号相连，删后半后前半没有谓语，连删是必要的；约束在 `renderTaskDetail` 处与 TaskDetailView doc 都在。
- Fix1 fixed 10:50: 不还原，日志原文补全为 L3274-3275。

### F40 · minor · plugins/dsh/panel/lib/client.js（U1）
Evidence:「现在按」的「现在」失去对照物。
- Fix1 fixed 10:50: 删「现在」。

### F41 · minor · plugins/dsh/panel/lib/client.js（U1）
Evidence:「（10-22 实录：ad90d929 … 两次都是空 bump）」带日期与提交号的括注漏处理，同类括注口径不一。
- Fix1 fixed 10:50: 删括注，留句号。

### F42 · minor · plugins/dsh/panel/lib/client.js（U1）
Evidence:「（10-19 关键修正）」漏处理（实现者称只对旧版 prove 成立；评审用当前版 prove 实测只删括注无违规）。
- Fix1 fixed 10:50: 删括注，首句保留。

### F43 · nit · log-U1.md（U1）
Evidence: 基线 L2、L4 两条空分隔行 `//` 随文件头搬走被删，未入日志。
- Fix1 fixed 10:50: 补记。

### F44 · nit · log-U1.md:30（U1）
Evidence: 理由「复述下一行 IconCodeOutlineRegular 的用途」不对——该符号全文件只有解构、没有使用处，实为「对不上」。
- Fix1 fixed 10:50: 更正分类。

### F45 · nit · log-U1.md:2591（U1）
Evidence: 理由「复述」不对——代码是 `variant: "outline"`，注释写 primary，实为「对不上」。
- Fix1 fixed 10:50: 更正分类。

### F46 · nit · log-U1.md:1899（U1）
Evidence:「句号随括注一起删」事实相反——右括号删了，句号留着。
- Fix1 fixed 10:50: 更正。

### F47 · nit · log-U1.md:3275（U1）
Evidence:「TaskDetailView doc L1374–1375」实为 `renderTaskDetail` 的 doc。
- Fix1 fixed 10:50: 更正。

### F48 · nit · log-U1.md:1003 / 1004（U1）
Evidence: 原文栏是描述「（3 个续行对齐空格）」，不是逐字原文。
- R1 rejected: 并句类条目的约定写法。

### F49 · nit · plugins/dsh/panel/lib/client.js（U1）
Evidence: 删掉「注册失败原来是静默的——」后句子略生硬但成立。
- R1 rejected: 只删不改。

### F50 · nit · plugins/dsh/panel/lib/client.js（U1）
Evidence: 删从句后断行变碎（评审时新 L2369-2372、L972-975、L1171-1172）。
- R1 rejected: 重排要先放宽「只删不改」，不改规则。

### F51 · nit · plugins/dsh/panel/lib/client.js（U1，范围外）
Evidence: 同一个 Tooltip 对象里 `portal: true` 写了两次，基线就有（评审时新 L2511-2512）。
- R1 deferred: 代码问题，超出「只删注释」范围；转告用户另开任务。

### F52 · minor · plugins/dsh/src/install.mjs:272（任务外）
Evidence: 错字「test/ 与 README 不进行使能目录」（疑为「不进使能目录」）。
- R1 deferred: 只删不改修不了；写进最终汇报。

### F53 · minor · plugins/dsh/test/install.test.mjs:1131（任务外）
Evidence: 用例名「profile 名校验对齐 Go：首字符与保留名」仍指向不存在的 Go 实现。
- R1 deferred: 测试文件，`prd.md` Out of Scope；写进最终汇报。

### F54 · minor · core/internal/specrune/active.go:216-218（任务外）
Evidence: Go 注释点名已不存在的 `sanitizeDshSessionKey`（现名 `normalizeDshSessionId`）；`:216`「（10-31 实录）」是规范点名禁止的日期括注。
- R1 deferred: `core/` 不在本任务范围；写进最终汇报。

### F55 · minor · .specrune/spec/subagents.md:175-176（规范漂移）
Evidence:「裸包名 import 从项目目录不可达」措辞偏松——插件实际装在 `<DSH home>/specrune/`（`plugins/dsh/src/install.mjs:210` `neutralDir = join(home, "specrune")`；说明见 `:61-62`、`:309-311`。评审时写的 `:111-118` 指向帮助文本，已更正）。
- R1 deferred: 属规范措辞而非行号重锚，评审角色不改规范；已报主会话，由用户决定是否走 `specrune-update-spec`。

### F56 · nit · plugins/pi/src/extension.ts:118-120、plugins/opencode/src/plugin.ts:74-76
Evidence:「迁移期保留，下个大版本删：…」是前向弃用说明（不是变更历史），两宿主同款；规范里没有对应条目。
- R1 rejected: 仍然成立的取舍说明，留；是否落规范由用户在归档时决定。

### F57 · nit · plugins/dsh/panel/lib/client.js:129、:190、:416 等（范围外；评审时 `:130`、`:191`、`:417`，F61 之后各减 1）
Evidence: 样式模板串（`st.textContent = \``，`:124` 起）里的 CSS 注释带日期括注 17 处（「（10-19 用户反馈…）」「（10-22 定稿）」等）。
- R1 rejected: R1 规定字符串、模板字面量一个字符不动；如实记录，写进最终汇报。

### F58 · nit · 本文件 Round 1 Notes（过程记录）
Evidence: 写「同样的声明仍在同文件 `injectContext` 内，`:586`、`:884-885`」，实际 `async function injectContext(` 在 `plugins/opencode/src/plugin.ts`（评审时 `:831`），`:586` 在模块顶层，只有 `injectContext` ② 那两行在函数内；规范 `.specrune/spec/injection-runtime.md:214`、`:334-335` 靠那两行已成立。
- Fix1 fixed 13:10: Notes 改为「`:883-884` 在 `injectContext` 内，`:585-587` 在模块顶层」（`async function injectContext(` 现在在 `:830`）；规范不动。

### F59 · minor · 本文件 F10 拒绝理由 + plugins/opencode/src/plugin.ts:425-427（U5，漏网）
Evidence: F10 的拒绝理由写「pi 侧孪生句同样整括号删，两宿主一致」，实际 pi 侧 F14 删的是冒号后整个解释从句；opencode 侧留着「：hook-serve 刻意不走守护进程那套带 jsonrpc 字段与令牌的自研协议。」，与 U6 L784、F14 同类（守护进程已退役）。主会话核对时另见下一行「——所以也绝不能复用 ipc/jsonrpc.go」：该文件已随 `86d091b1` 删除，`core/internal/ipc/` 现在只有 `frame.go`、`frame_test.go`、`methods.go`。
- Fix1 fixed 12:58: 同口径删——冒号后从句整句删（连同换行与注释前缀），并删「——所以也绝不能复用 ipc/jsonrpc.go」；现为两行「桥的 error 是**裸字符串**（不是 JSON-RPC 的那个对象）。」「两侧形状不同是设计，不是 bug。」（`:425-426`）；镜像同步；`log-U5.md` 补两条并更正 L457 那条的理由。现行理由在 `plugins/opencode/src/plugin.ts:466`「刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样」与 `core/internal/cli/hookserve.go:22`。F10 的拒绝理由已改写。

### F60 · minor · 删除日志的搬移目标行号（log-U1.md:10、log-U3.md:18、:33、log-U5.md:14、:18、:26）
Evidence: 「搬到 L…」写的是单元评审时的行号，后续修正后偏了 1–7 行（如 `log-U3.md:18`「搬到 L608-610」实为 `plugins/dsh/plugin.js:603-605`）。
- Fix1 fixed 13:10: 六处改为最终树行号——`plugins/dsh/panel/lib/client.js:3414-3415`、`plugins/dsh/plugin.js:603-605`、`:406-413`（函数在 `:414`）、`plugins/opencode/src/plugin.ts:1020-1021`、`:1022`、`:1023-1024`。同类一并改过：`log-U1.md`「评审后修正」里的「现为新 L…」与文末锚点行号、`research/comment-deps.md` A 表 6 个锚点行号、F12 / F55 / F57 的证据行号。
- R3 fixed（只落地一半）: `del_mxe8u357_au3l` 核出只有 `log-U5.md:14 / :18 / :26` 改了，`log-U1.md:10`、`log-U3.md:18`、`:33` 仍是旧行号。
- Fix2 fixed 13:40: 余下三处改为最终树行号（`client.js:3414-3415`、`plugin.js:603-605`、`:406-413`），并按内容核对。

### F61 · minor · plugins/dsh/panel/lib/client.js:92-94（master 原有，漏网）
Evidence:「执行用 -y -n（非交互 + 冲突另存 .new）」对不上——执行参数是 `update -y -f --allow-downgrade`（`plugins/dsh/panel/lib/index.js:1210`、`:1290`），没有 `-n`，冲突不另存而是覆盖。
- Fix1 fixed 12:58: 删该从句（连同换行与注释前缀），现为 `:92-93`；「迁移由新版 update 默认执行。」为真，保留。`log-U1.md` 终审补记。

### F62 · minor · plugins/dsh/panel/lib/index.js:1201、:1206（master 原有，漏网）
Evidence: `catch { /* 同上 */ }` 在 `dedupeSkills`（`:1195-1209`）里，同函数上方没有可「同」的 catch 注释（最近的 `/* 读不到留空 */` 在 `:627`、`:640`，别的函数）。
- Fix1 fixed 12:58: 两处删注释，现为 `catch { }`。`log-U2.md` 终审补记。

### F63 · minor · plugins/dsh/panel/lib/client.js（master `:3040`；U1 漏删）
Evidence: `log-U1.md:163` 只删了「（不再有详情页导航）」，留下的「会话行按钮点开 → 展开该会话项目并滚动到组。」同样对不上——会话行按钮走 `viewStore.set({ repo, taskRef })`（`:2529`），订阅里带 taskRef 进任务详情（`:2999`）；`expandProject(v.repo, true)`（`:3001`）没有活触发点（全文件 `viewStore.set` 只此一处、必带 taskRef）；展开并滚动是「跟随当前」按钮（`:3428`）的行为。
- Fix1 fixed 12:58: 整行删。`log-U1.md` 终审补记。

### F64 · minor · log-U1.md:170 / plugins/dsh/panel/lib/client.js:3211（master `:3256`；误删）
Evidence:「（展开即「正在看它」，无详情页可进）」被按「对不上：详情视图存在（viewStack → TaskDetailView）」删了后半。但 `TaskDetailView`（`:1363`）是任务详情页，viewStack 条目全带 taskRef（`:2899`、`:2999`），项目没有详情页，「无详情页可进」为真，是「跟随 = 展开态」的理由。
- Fix1 fixed 12:58: 还原「，无详情页可进」（相对 master 仍是只删，F32 先例）；`log-U1.md:170` 的处置改为「留（原文）」并写明原判错在哪。

### F65 · minor · AC1 闸门（prove.mjs P6）
Evidence: 12:40 全量 `RED: 27 项`，全是 `review.md` 里的行指针——P6 把台账里按工作树写的行号当成基线行号去对，指针本身多数是对的（逐条核过：真不对的只有 F10 标题、F12 证据、F55 证据、F19 标题）。
- Fix1 fixed 13:02: `prove.mjs` 加 `--tree-based <文档>`：指定的文档按工作树计行号、只查越界（AC1 的全量命令带上本文件）；真不对的指针按 F58 / F60 改掉；自检加 2 例（基线行挪位不报、越界报），29 → 31 例（当时记成 30 → 32，见 F68）。

### F66 · minor · `prove.mjs` 自检（Round 3，`del_mxe8u357_au3l`）
Evidence: `--tree-based` 的两个自检都直接调 `p6TreeCheck`，结果与已有的「新写在册行号通过 / 越界行号红」两例相同——把 `p6Reanchor` 里的分支换回基线检查照样全 ok；路由分支没有用例覆盖。
- Fix1 fixed 13:35: `p6Reanchor(refEntries, oldLines, newLines, { treeBased, writtenAt })` 把路由和「写下时文本」做成可注入参数；自检改成对照例（同一输入 `p6TreeCheck` 0 红、`p6Check` 2 红）加 2 个路由例（列了的文档只查越界并计入 `treeBased`、没列的照查；一个都不列时红 4），夹具的新文件加长到 8 行。31 → 33 例。

### F67 · minor · `log-U1.md` 条数块（Round 3）
Evidence: 终审补记行写「删 +1、对不上 +1 −1、留（原文）+1」，但两条补记都归「对不上」；按行实际统计是 删 142 / 搬到 3 / 对不上 25 / 留 5。
- Fix1 fixed 13:40: 四个数直接改成 142 / 3 / 25 / 5，补记行改写为「上面四个数已含补记，共 175 行；补记前是 142 / 3 / 24 / 4」。

### F68 · nit · `prd.md:33`（AC1）、本文件 F65 Fix1、Round 2 Notes（Round 3）
Evidence: 三处写「30 → 32 例」，实际 29 → 31 例。
- Fix1 fixed 13:40: 改成 29 → 31；F66 之后是 33 例，AC1 已同步。

### F69 · minor · `prove.mjs` `p6Reanchor`（主会话修 F66 时自查发现）
Evidence: 入库文档的判定写的是 `p.replace(`^${BASE}:`, "")`——`replace` 的第一个参数是字符串时按字面匹配，`^master:` 永远匹配不上，入库文件集恒为空，入库文档一直走的是「首次见到时快照」这条路；而且只 grep 了 md / txt / toml / yml，带行号引用的入库代码文件也从没取过 BASE 版。与 P6 节首注释写的规则（「BASE 里有的文档取 BASE 版」）不符。Round 4 读码补记（2026-12-08）：更前的根因是 `git grep -E` 吃不下 JS 正则——原生 Windows git 对 `REF_RE.source` 报 `fatal: command line, '…': Invalid preceding regular expression`（exit 128），被 `catch {}` 吞掉，入库文件集在 `replace` 之前就已是空的；只把 `replace` 改成正则修不好（同一正则用 `-P` 才有 61 个条目）。
- Fix1 fixed 13:34: 入库文件集改成 `git ls-tree -r --name-only -z <BASE>`（惰性、只取一次），入库的一律 `gitShow(BASE)`。修前修后全量结果相同（GREEN，P6 统计逐项相同：已重锚 8、随句删除 2、重锚后/新写 8、按工作树计 37）；Round 4 用修前等价副本与修后副本各跑一遍全量，输出 193 行逐行相同。

### F70 · minor · `prove.mjs` 自检：`docWrittenAt` 的入库分支没有用例（Round 4，`del_mxe9tw18_5sry`，从活动流恢复的实测）
Evidence: 自检里所有 `p6Reanchor` 调用都注入 `writtenAt: () => W`，`docWrittenAt` 本体从未被调用；变异实验 (a) 把路由分支换成 `if (false)` 会红，(b) 删掉 `if (tracked.has(f.path)) return gitShow(BASE, f.path);` 不红（exit 0，33 例全 ok）。F69 修的分支在当前全量语料上也从未命中：除 `review.md` 外，只有 `research/comment-deps.md`（未入库）含指向源文件的行号引用。
- Fix1 fixed 14:16: `docWrittenAt(f, curRefs, tracked, { snapDir, base, show })` 与 `p6Reanchor(…, { trackedSet })` 可注入；自检加 4 例直调（入库文档取基线版且不写快照、未入库有引用时首次快照、无引用时不快照、已有快照时用快照；快照目录用 `mkdtempSync` 建在系统临时目录，跑完删除），路由例改走真实的 `docWrittenAt`。33 → 37 例。四个变异各自变红：路由分支（36 ok / 1 FAIL）、入库分支（35 / 2）、去掉 `trackedSet` 注入（34 / 3）、快照目录写死（36 / 1）。全量 GREEN，P6 统计、`prove-result.json`、快照目录与修前逐字节相同。

### F71 · nit · `prove.mjs` 文档清单的路径编码（Round 4 读码）
Evidence: `buildDocs` 用不带 `-z` 的 `git ls-files`，在 `core.quotePath=true`（git 默认值）的机器上非 ASCII 路径会被转义成 `"\xxx"`，与 `ls-tree -z` 的原始路径对不上，入库文档会被误判成未入库。本机 `core.quotePath=false`，当前语料里没有非 ASCII 路径，不触发。
- Fix1 fixed 14:14: 三处 `git ls-files` 调用改成 `-z` 分隔（文档清单两处、P0 改动路径一处）。全量结果不变。

### F72 · nit · `log-U3.md:33`（Round 5）
Evidence:「搬到 L406-413」改对了，同一括号里的「现紧贴 `function readAgentBody(role) {`，新 L418」没跟着核——函数头在 `plugins/dsh/plugin.js:414`，`:418` 是函数体里的 `const parts = raw.split(/^---\s*$/m);`。
- Fix1 fixed 14:35: 改为「新 L414」。

### F73 · nit · 本文件 Round 3 Notes（Round 5）
Evidence:「20 余处行号记账与最终树不符」——上轮报告列 16 条失配，加条数块与 `log-U5.md:126` 的陈述共 18 处。
- Fix1 fixed 14:35: 改为「18 处」。

## Rounds

### Round 1 — 2026-12-08
Diff: working tree vs master `b9c685e4`（分支 `feature/plugins-comment-cleanup`，尚未提交）；20 个文件，+438 / −764
Reviewer: specrune-check（七个只读 reviewer 并行，各评一个单元：U3 `del_mxdzpy4e_fcdo`、U1 `del_mxe1k2gq_874b`、U5 `del_mxe05p20_b70b`、U2 `del_mxe085jy_2zx1`、U6 `del_mxe0erip_eti4` → 续跑 `del_mxe1bkm2_zns2`、U4 `del_mxe1nrwl_dh1l`、U7 `del_mxe28hlf_epw4`）
Candidate: red
Verdict: red
New: F1–F57
Verified: none
Notes:
- 三个单元候选 red（U3 major 1、U7 major 2、U1 major 2），四个候选 green（U5、U6、U2、U4，均只有 minor / nit）。major 全部是「diff 有删除、日志没记录」或「把规范没写的真话当废话删 / 删出悬空句」，没有还原需求以外的代码变动。
- 主会话按评审逐条处置（修正记录挂在各发现下，时间为 2026-12-08）。单元评审之后主会话另做的、同样需要新鲜轮次复核的改动：
  - `.specrune/spec/injection-runtime.md:214`、`:334-335`：证据表述「插件 `:20` 与 `injectContext` 内注释的显式声明」改为只指向 `injectContext` 内注释（R7 / AC7；被引用的 `plugins/opencode/src/plugin.ts` 文件头声明句已按「规范已写」删，同样的声明仍在同文件，`:883-884` 在 `injectContext` 内，`:585-587` 在模块顶层；终审 F58 更正）。
  - `.specrune/tasks/12-07-plugins-comment-cleanup/prd.md:16`、`research/comment-deps.md`（A 表 6 个行号、`:49`、`:53`、`:59`、`:60`、`:77-78`）：行号重锚或改述，只改数字 / 去掉已不存在的行指针。
  - F35 的跨单元修正：pi `plugins/pi/src/install.mjs:8` 逐字补回 BUNDLED_CORE 句 2。
- 证明脚本（不入库）在本轮期间修了两处：`commentUnits()` 合并连续注释行时没更新 `prev.end`（P2 误报）；P6 改为按引用去向判定并快照未入库文档。`--selftest` 由 21 例扩到 30 例，全过（AC1 写的 21 例是其子集）。
- 主会话在最终树上的全量验证（日志在 `.specrune/.runtime/comment-cleanup/*.txt`）：`cd core && go test -count=1 ./...` exit 0；`task npm:test` 160 pass / 0 fail / 1 skipped；`task lint` 0 issues；WSL 干净 PATH `node --test plugins/dsh/panel/test/*.test.mjs plugins/dsh/test/wizard-chain.test.mjs` 119 / 119；WSL `task plugins:test` 六组全过；全量 `prove.mjs` GREEN；`node --check` 15 个 .js / .mjs 源文件通过（另 2 个源文件是 .ts）；两份镜像与源文件哈希相同；`git diff --check` 干净；`specrune specs check` exit 0。
- 已知环境事实：面板测试在 Windows 原生跑有 17 个用例失败（用 `#!/bin/sh` 假命令），master 基线原生跑同样 17 个失败（`panel-test-master-native.txt`），与本任务无关；AC6 以 WSL 结果为准。
- Decision promotion: none（本任务学到的都是过程经验，已记在过程台账；没有需要写进规范的跨任务规则）。

### Round 2 — 2026-12-08
Diff: working tree vs master `b9c685e4`（未提交）；与 Round 1 末相比只多了过程文件的改动（本文件、删除日志、`prove.mjs`），源文件未动。
Reviewer: specrune-check（`del_mxe4x8nq_hinr` 在 75 分钟上限被看门狗终止、没有汇报；`del_mxe7ndei_yqdw` 续跑，exit 0，调查全部 inline）
Candidate: green（附 1 条收尾条件 F65）
Verdict: red——闸门未 GREEN（F65），且本轮之后主会话又改了源文件（F59、F61–F64），改过的轮次不能 green；终态交 Round 3。
New: F58–F65
Verified: F1–F9、F11–F18、F20–F54、F56、F57；F10 的现状成立、拒绝理由不成立（转 F59）；F55 的 deferred 成立
Notes:
- 复核范围：台账 57 条逐条复核；独立脚本核「新 = 旧删片段」（.js / .mjs 抠掉注释后逐字节比较，11 个全同、4 个只差空行；.ts 变更行全是整行注释）；文件头、`req:`、测试锚点、`#region`、JSDoc 标签、镜像、被删片段对账、「对不上」59 条全核；17 个文件注释块通读。
- 机械检查（12:40，WSL node，仓库根）：`prove.mjs --selftest` 31 例 exit 0（评审汇报写 30 例，实得 31，见 F68）；全量 exit 1，唯一红项是 P6 的 27 处、全在本文件；`node --check` 15 个文件 0 失败；`git diff --check` exit 0。
- P6 的 27 处逐条对最终树核过：真不对的只有 F10 标题（`:427`）、F12 证据（`install.mjs:130`、`:147`）、F55 证据（`install.mjs:111-118`）和 F19 标题（修后行数变了）；其余是脚本把按工作树写的行号当成基线行号去对（例如 `plugin.ts:8`、`extension.ts:445`，指针本身是对的）。
- 主会话处置（2026-12-08）：F59、F61、F62、F63 删；F64 还原；F58、F60 改记录；F65 给 `prove.mjs` 加 `--tree-based`（评审台账按工作树计行号、只查越界），自检 29 → 31 例（当时记成 30 → 32，见 F68）。
- 不立案、写进最终汇报的存疑：`.specrune/spec/subagents.md:175` 写「start 编译种子后委托…」而 `compileSeed` 返回 `{}`（规范漂移）；`.specrune/spec/injection-runtime.md:215` 的第二处证据 `testdata/e2e/harness.mjs` 从未入库；`client.js` 的「展开」偏松、注释符后无空格与并句短断行属纯风格；`plugins/dsh/plugin.js:433-434` 连续两个空行是 master 原样。
- Decision promotion: none。

### Round 3 — 2026-12-08
Diff: working tree vs master `b9c685e4`（未提交）；与 Round 2 末相比是 F59、F61–F64 的源文件修正加过程文件（增量 diff 存 `.specrune/.runtime/comment-cleanup/r3-delta.diff`；Round 2 末的镜像在 `r2-snapshot/`）。
Reviewer: specrune-check（`del_mxe8u357_au3l`，exit 0，调查全部 inline）
Candidate: green
Verdict: green（新鲜检查、闸门 GREEN、无新 major、F58–F65 全部 verified，当场成立）。之后主会话为落实 F60 余量和 F66–F69 又改了过程文件、`prd.md` 的例数和 `prove.mjs`——源文件没动，但这些改动不在本轮覆盖内，交 Round 4。
New: F66、F67、F68（评审建议 deferred，主会话选择全部修掉）；F69 是主会话修 F66 时自查发现
Verified: F58、F59、F61、F62、F63、F64、F65
Notes:
- 机械检查（评审在原生 Windows 跑）：selftest exit 0（31 例）；全量带 `--tree-based` exit 0 GREEN；`node --check` ×3 = 0；镜像字节相等（specrune.ts 52163 B、index.ts 51907 B）；`git diff --check master` = 0；不带 `--tree-based` 全量 exit 1、`RED: 22 项`全在本文件（选项是纯 opt-in）。
- 指针抽查：源码里的指针全部命中；本文件与过程台账里 18 处行号记账与最终树不符——本文件 F19 证据、F63 证据；`log-U1.md:10`、`:179`、条数块；`log-U3.md:18`、`:33`；`log-U5.md:16`、`:21`、`:22`、`:23`、`:27`、`:79`、`:80`、`:89`；`research/comment-deps.md:49`、`:60`。全部在 Round 3 之后改掉，见 F60 Fix2、F66–F68 与 Round 4 的 Diff。
- 源码增量 fresh read（`client.js`、`index.js`、`plugin.ts`、`extension.ts` 四处改动）无悬空、错句。
- 不立案、写进最终汇报：`.specrune/spec/subagents.md:175` 写「start 编译种子后委托…」而 `compileSeed` 返回 `{}`（规范漂移）；`.specrune/spec/injection-runtime.md:215` 的第二处证据 `testdata/e2e/harness.mjs` 从未入库。
- Decision promotion: none。

### Round 4 — 2026-12-08
Diff: 与 Round 3 末相同（19 个源文件与 `r3-snapshot/` 同路径副本逐字节相同，评审实测）。
Reviewer: specrune-check（`del_mxe9tw18_5sry`，30 分钟上限被看门狗终止，**没有汇报**；下面的结果是从它的活动流里恢复的实测记录，不构成候选结论）
Candidate: 无（未完成）
Verdict: red（未完成的检查不算通过）
New: F70、F71（恢复的实测）；F69 的根因补记
Verified: 第 1 项（19 / 19 相同）；第 3 项机械检查（selftest 33 例 exit 0、全量 GREEN 且 P6 统计同 Round 3、`node --check` ×4 = 0、镜像哈希相等、`git diff --check master` = 0）；F66 的路由分支有区分力（变异 (a) 红）；F69「修前修后全量结果相同」属实
Notes:
- 没做完的：行号记账逐条核对（原第 4 项）、与本文件 Round 3 记录的文字对照（第 5 项）、`prd.md:33` 的例数（第 6 项）——交 Round 5。
- 第 2 项的变异 (b) 没红 → F70；读码另见 F71。主会话 14:14–14:17 修 F70、F71，源文件没动。

### Round 5 — 2026-12-08
Diff: 与 Round 3 末相同（19 个源文件与 `r3-snapshot/` 同路径副本逐字节相同，评审实测）；本轮只改过程文件（F72、F73）。
Reviewer: specrune-check（`del_mxebe5r0_h5m4`，续跑 Round 4 的会话，exit 0；原生 Windows node v26.14.0 + git.exe，master = `b9c685e4`）
Candidate: green（新增 major 0 / minor 0 / nit 2）
Verdict: green——源文件自 Round 3 起未动（19 / 19）；闸门 GREEN（selftest 37 例、全量 193 行 RED 0、P6 统计 8 / 2 / 8 / 37、`git diff --check master` = 0）；两条 nit 都在过程台账里，当场改掉并核过目标行，不影响入库 diff。
New: F72、F73
Verified: F70（四个变异 36 / 1、35 / 2、34 / 3、36 / 1 与 Fix1 逐项一致；代码与描述一致；自检快照建在系统临时目录并删除，仓库 `p6-doc-snapshot/` 跑前跑后都是 3 个文件）、F71（`git ls-files -z`）、F19 / F62 / F63 的证据行号、`log-U1.md:10` 与条数块（142 / 3 / 25 / 5，共 175）、`log-U3.md:18`、`log-U5.md` 八处、`research/comment-deps.md:49`、`:60`、Round 3 / Round 4 记录与两份报告及活动流一致、F66–F69 的数字、`prd.md:33` 的 37 例
Notes:
- Round 3 报告里把 `research/comment-deps.md` 的行号写成 `:397`、`:408`（该文件只有 81 行），台账写的 `:49`、`:60` 才对——以台账为准。
- 顺带的观察（不立案）：自检里 `rmSync(tmp, …)` 不在 `finally` 里，中途抛异常会留临时目录；把快照目录写死回仓库的版本（变异 (d)）只能在仓库外副本上跑。
- F70 末句「`prove-result.json` 与修前逐字节相同」只部分验证：评审验了本轮跑前跑后相同（103216 B），修前版本的结果文件没留存。
- 没重核的：早先各条（Round 2、3 已 verified，源文件未动）；`go test`、`task …`、`node --test` 不在本轮清单，以主会话 11:5x 的结果为准（见提交信息）。
- Decision promotion: none。
