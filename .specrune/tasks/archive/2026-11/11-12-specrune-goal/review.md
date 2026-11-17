# Review ledger

## Findings

### F1 · blocker · plugins/dsh/plugin.js:918-924
Evidence: 命令 handler 用 `agent.followup()` 注入技能正文，`source` 显式写成
`{kind: "skill-invocation", name: cmd.name, form: "instructions"}`（plugin.js:924）。DSH 的
`create_goal` 在 `execute` 里先调 `requireDirectHuman(ctx, execution)`；该判据
（`dsh-tool-goal` 的 `hasDirectHumanInput`）要求当前 open turn 内存在
`type === "user/message" && event.data.source.kind === "user"` 的事件，宿主源码注释写明
「An omitted `Agent.followup()` / `steer()` source resolves to `user`, so non-human producers
must supply their own source rather than inheriting this authority」——本插件正是「supply their
own source」的那种调用方。命令面本身也不产生 user/message：`dsh-commands` 的 `execute` 只追加
`command/run` 与 `command/done` 生命周期事件（命令文本不作为普通 prompt 投递），所以
`/specrune-goal` 之后的那个 turn 里唯一的用户消息就是 skill-invocation。按上述判据，
模型在技能 Step 4（SKILL.md:39）调 `create_goal` 会被拒绝：
`this goal operation requires a direct human turn on a top-level agent`。后果是设计里的数据流
（命令 → 正文 → `create_goal` → round-driver）在第一步就断掉；技能与 design 都没有这个分支，
只有用户再发一条真实消息（新 turn 带 `source.kind = "user"`）后才能补建 goal，这与「无人值守
一键接管」的定位不符。
- R1 open: 需要一次真实 DSH 会话复现确认（本轮证据来自已安装宿主 `app.asar` 的
  `dsh-tool-goal` / `dsh-commands` 实现，未跑端到端）。修复是设计决策，不在检查轮里改：
  (a) 技能加一个显式分支——`create_goal` 被拒时请用户回一句确认，再在新 turn 里建 goal；
  (b) 命令 handler 自己建 goal（objective 由模板 + `task current` 拼出，或先注入正文再二次触发）；
  (c) 把注入 source 改成 `user`（但会丢掉下游「这是指令注入」的语义，影响四个命令）；
  (d) 改宿主侧判据。选哪条需要主会话/用户定。
- R2 verified: 选 (a)。SKILL.md:39-46 有「打印 objective 并等用户 go-ahead」这一步，写明了
  宿主拒绝的原文，并禁止自行绕过（"Do not try to work around it by re-sending the text
  yourself — the authority has to come from the user"）。拒绝原文与已安装宿主
  `app.asar` 里的 `this goal operation requires a direct human turn on a top-level agent`
  逐字一致。design.md:58-70 的「为什么必须有一次人类确认」三方案对照（改 source ❌ /
  handler 内建 ❌ / 确认轮 ✅）与技能一致。前提仍是宿主源码验证，未跑端到端会话。

### F2 · blocker · .specrune/tasks/11-12-specrune-goal/implement.jsonl:2
Evidence: 本任务两个清单都把 `plugins/dsh/plugin.js` 列为注入条目，该文件 44,583 B，超过
`DefaultContextInjectionMaxFileBytes`（32,768）。`go test ./internal/specrune/` 报
`TestSpecCheckGateActiveManifestsFitBudget` 失败：
`plugins/dsh/plugin.js (via 11-12-specrune-goal/implement.jsonl) 44583 B (触顶 32768 B)`，
check.jsonl 同样一条。这违反 prd 验收「既有闸门测试全绿」。
- Fix1 fixed: 从 implement.jsonl 与 check.jsonl 各删掉 `plugins/dsh/plugin.js` 条目（保留
  design.md，15,923 B 在限内）。复跑
  `go test ./internal/specrune/ -run TestSpecCheckGateActiveManifestsFitBudget` 三个用例全 PASS；
  全包只剩两个既有环境失败（见 Round 1 Notes）。本轮改了任务工件，需要下一轮 fresh check。
  若要给实现/检查代理补 plugin.js 的契约，应把契约写进 `.specrune/spec/` 的小文件再挂清单。
- R2 verified: check.jsonl 与 implement.jsonl 现在都只有 design.md 一条（17,268 B，限内）；
  `go test ./internal/specrune/ -run TestSpecCheckGateActiveManifestsFitBudget` 三个用例
  （含 Fixture 与 SkipsTerminalTasks）全 PASS。

### F3 · blocker · .specrune/tasks/11-12-specrune-goal/prd.md:28
Evidence: R7 要求「四副本同步（含全局），一致性闸门不回归」，验收第一条又写
「`specrune-goal/SKILL.md` 存在，四副本逐字节一致」。这与同文件 D1「技能放
`plugins/dsh/skills/specrune-goal/`，**不进共享技能根**」以及 design.md 的架构边界、备选方案
（明确否决共享根）直接冲突。当前实现按 design 只有插件目录一份，`.agents/skills`、
`core/internal/specrune/assets/skills`、`plugins/claude/skills` 都没有它——按 AC 字面，
这条永远勾不上；按 D1 实现则 AC 必须改写。两条路都要用户同意（改验收条目属于规划变更）。
- R1 open: 建议主会话请用户确认后把 R7 改为「插件目录单副本 + 既有副本一致性闸门不回归」，
  AC1 改为「`plugins/dsh/skills/specrune-goal/SKILL.md` 存在且经安装器落到中立目录」。
  本轮未改 prd/design。
- R2 verified: prd.md:28 的 R7 已是「技能只落在 DSH 插件目录，不进共享技能根；既有副本
  一致性闸门不回归」，:34 的 AC1 是「存在，且只在插件目录（不进共享技能根）」。与 D1、
  design.md 的架构边界、实现（只有 `plugins/dsh/skills/` 一份）一致。

### F4 · major · plugins/dsh/test/package.test.mjs:17-40
Evidence: 变异验证——删掉 `SPECRUNE_COMMANDS` 里 `specrune-goal` 那一项（plugin.js:878-882），
`node --test plugins/dsh/test/` 仍是 47/47 全绿。新增用例只锁 `skillPaths` 的顺序与命中，
没有任何测试断言命令被注册；`readSkillBody` 的 frontmatter 剥离、两处都缺失时的报错文案同样
没有覆盖。另两个变异是被抓住的：删 `...skillTemplateFiles(read)` → 8 个用例红；把插件优先改成
项目优先 → 新增用例红。也就是说「skills 落盘」和「插件优先」有回归保护，「命令注册」没有。
- R1 open: 建议复用 `volatile-context.test.mjs:40-52` 的假 ctx 姿势：给 ctx 加
  `inject: (deps, fn) => { if (deps.includes("commands")) fn({ commands: { register: (d) => captured.push(d) } }) }`，
  调 `apply(ctx, {})` 后断言四个命令名齐全、`specrune-goal` 的 `skill` 是 `specrune-goal`；
  再驱动一次 handler（假 `agent.followup` 收正文）断言注入的是 SKILL.md 正文而不是
  frontmatter。检查轮未代写测试（F1 的修复可能改动 handler，先定设计再落测试）。
- R2 open（部分修复）: 命令名这一层已守住——把 `name: "specrune-goal"` 改成别的值，
  `node --test plugins/dsh/test/` 从 49/49 变 47 pass / 2 fail；删掉整项同样会红。
  但 `skill` 绑定仍无守护：把该条的 `skill` 改成 `"specrune-next"`（其余不动），
  测试仍 49/49 全绿——命令会注入错的技能正文，而且 `readSkillBody` 的 frontmatter 剥离与
  两处都缺的报错文案依旧没有用例。`register()` 只收 name/description/handler 属实，
  但 handler 可以驱动：用本轮新加的 `captureCommands()` 拿到 cmd 后调
  `cmd.handler({ agent: { session: { header: { cwd: REPO_ROOT } }, followup: (m) => injected.push(m) } })`，
  断言 `injected[0].content[0].text` 以 `# Unattended Runs` 开头、不含 `name: specrune-goal`
  ——一个用例同时锁住 skill 绑定与 frontmatter 剥离。
  另：`volatile-context.test.mjs:183-188` 的第二个用例只断言 `description.length > 20`，
  名字写「技能路由能匹配」但没有对应断言，抓不到描述文案或 skill 绑定的回归，建议并入上面
  的 handler 用例或删掉。
- R3 verified: 三种变异全红（本轮自己跑的，改完即还原，`plugin.js` sha256 `aed4f1e1…` 与备份
  逐字节相同，`git diff --stat` 仍是 9 文件 166 行）：
  - `skill: "specrune-goal"` → `"specrune-next"`：`volatile-context` + `package` 共 13 用例，
    12 pass / 1 fail，红的正是 handler 用例（`注入的应是 specrune-goal 正文`）；
  - 删掉整条注册（plugin.js:878-882）：10 pass / 3 fail；
  - `name: "specrune-goal"` → `"specrune-goalx"`：10 pass / 3 fail。
  特征串 `hands the bound task` 全仓只有 `plugins/dsh/skills/specrune-goal/SKILL.md:9` 含
  （`grep -rln` 扫过全部 `.md`），所以断言确实分得开两个技能。frontmatter 那半条另立 F13。

### F5 · major · .specrune/spec/subagents.md:383
Evidence: 规范写「工作流命令三路径读同一 `.agents/skills/<name>/SKILL.md`：`/` 菜单命令……
`/name` 手势兜底……模型经 skill 工具自动触发」。本次改动后命令路径变成
「插件目录 `<MODULE_DIR>/skills/<name>/SKILL.md` 优先，项目 `.agents/skills` 兜底」
（plugin.js:352-355），三者已不再读同一份文件；而「插件优先是安全属性、项目同名不能覆盖」
这个新契约在 `.specrune/spec/` 里没有任何落点。design.md 的 Phase 3.2 要求本次引入新契约就
更新 spec，归档前必须走这一步。
- R1 open: 交主会话走 `specrune-update-spec`：改 subagents.md:383 那句，并把查找顺序与理由
  （官方升级不被本地同名文件静默挡住）写成可引用的契约。check 角色不写 spec。
- R2 open: subagents.md:383 逐字未变，仍写「工作流命令三路径读同一 `.agents/skills/<name>/SKILL.md`」；
  插件目录优先、项目同名不可覆盖的新契约在 `.specrune/spec/` 里仍无落点。F11 补了同一批
  spec 更新里另外两处被本次改动推翻的句子，两条应在 Phase 3.2 一起改。
- R3 reopened: 句子改了，但新写法把「插件目录优先」套到了三条路径上——主语「工作流命令」后用
  冒号枚举 `/` 菜单命令、`/name` 手势兜底、模型经 skill 工具自动触发。只有第一条走 `skillPaths()`
  （plugin.js:352、:903 的 handler）；后两条由宿主的技能注册表解析（`dsh-skill-filesystem` 的
  `roots()`，已从 `app.asar` 抽出核对），不读插件目录。按 F12 已核实的事实，插件技能不在任何
  发现根里，这两条路径连 `specrune-goal` 都看不到——规范现在断言了一个与本任务台账直接矛盾的
  行为。修法与 F12 裁决绑定：要么把「插件目录优先」收窄到 `/` 命令一句、另起一句写清后两条走
  宿主发现根；要么在 F12 选 A 之后补上 `~/.dsh/skills` 这条链。check 角色不写 spec。
- R4 fixed（见 Round 4）: 三路径描述收窄为「只有 `/` 命令受本插件控制」。
- R5 verified: `dsh-host.md:53-66` 与实现逐条对得上——`skillPaths()` 全仓只有 `readSkillBody`
  （plugin.js:887）与测试引用，而 `readSkillBody` 只被命令 handler（plugin.js:903）调用；
  `/name` 手势与 skill 工具两条由宿主注册表（`dsh-skill-filesystem` 的 `roots()`）解析，不读插件
  目录。规范不再断言一个不存在的「三路径读同一文件」。

### F6 · major · plugins/dsh/skills/specrune-goal/SKILL.md:125-148
Evidence: `.specrune/spec/guides/skill-docs-package.md:40` 的 K7 规定「技能里不硬编码 workflow
的 step 编号（`Phase 2 step 2.2` 之类）」，:101-102 的判据更直接：「技能里出现 `Phase N step N.N`
就是错的，除非它是在说明『这些编号因模板而异』」。新技能正文的 Phase coverage 段落逐条点名
2.1/2.2/2.3/2.4/3.1/3.2/3.3/3.4，正是引用 workflow 步号；该技能会被安装到中立目录、供任意
项目读取，项目可自定义 `workflow.md` 的编号，编号对不上时 `context --mode phase --step N.N`
返回空且退出 0（K7 的理由）。冲突点在于 design.md:41-57 明确要求「全流程覆盖」并点名
3.1/3.2/3.3，实现是照 design 写的，所以这不是实现走偏，是 design 与项目规范打架。
- R1 open: 需要裁决：要么在 K7 里给「宿主自有技能」登记例外（spec 更新），要么把该段改成
  阶段语义（Phase 2 / Phase 3 + 动作名）而不写 N.M，并在 design 里记下偏离。检查轮未改。
- R2 verified: 选阶段语义。`grep -nE '[0-9]+\.[0-9]+' plugins/dsh/skills/specrune-goal/SKILL.md`
  无命中；Phase coverage 段落改为 Plan / Execute / Finish 三段动作语义，:136-137 写明
  「the breadcrumb names the exact step each round, so this section only says what the goal
  does with it」——编号来源交代清楚。:112 的 `--step N.N` 是 K7 边界明确豁免的占位符。
  残留：design.md:42-56 仍按 1.0-3.4 编号描述覆盖表，没有记下「技能正文改用阶段语义、不写步号」
  这一偏离；属文档 nit，不影响 K7 合规。

### F7 · minor · .specrune/tasks/11-12-specrune-goal/design.md:22
Evidence: 数据流图注释写「② `<项目>/.agents/skills/specrune-goal/SKILL.md` ← 保留
（**项目可覆盖**）」，:124 也写「项目内同名技能仍可覆盖」，但 prd D3 与实现都是**插件优先**
（plugin.js:352-355 的注释还专门解释了「项目内同名文件因此不能顶掉自带版本」）。同一份 design
里两种说法并存，下一位读者会据此判实现写反了。
- R1 open: 建议主会话把 :22 的括号与 :124 的措辞改成与 D3 一致（「项目同名不覆盖，想改请改名」）。
  纯文档一致性，无代码影响；本轮未改任务工件。
- R2 verified: design.md:22 已改为「兜底（插件没有该技能时才用）」，:139 写「插件目录优先：
  项目内同名文件不会覆盖自带版本……项目想改就换个名字」。原「项目内同名技能仍可覆盖」的
  句子已不存在（全文 grep「覆盖」只剩 :139 的否定式与无关行）。与 prd D3 一致。

### F8 · minor · plugins/dsh/skills/specrune-goal/SKILL.md:163-166
Evidence: design.md:150 的机制判定把 `task set-status` / `set-meta` / `set-branch` 三条一起标
⛔（改任务元数据），技能正文的 Never call 清单只列了前两条，漏了 `task set-branch`（CLI 确实
有该子命令，`core/internal/cli/task.go:74`）。
- Fix1 fixed: 清单补上 `task set-branch`。技能正文是交付物，本轮改动需要下一轮 fresh check。
- R2 verified: SKILL.md:174 的 Never call 清单含 `task set-branch`，与 design.md:165 的 ⛔ 一致。

### F9 · nit · plugins/dsh/skills/specrune-goal/SKILL.md:172-178
Evidence: design.md:142 把 `specrune session log` 判为 ✅（只读，需要回顾时用），技能正文的
mem 边界与 Never call 都没提它。不提不等于禁止，模型仍可用，故不影响行为。
- R1 deferred: 只是机制清单的完整性；不命名一个允许的只读命令不构成违规，下次编辑该段时顺带补一句即可。

### F10 · nit · plugins/dsh/src/install.mjs:309-327
Evidence: `skillTemplateFiles` 递归目录但只收 `entry.name.endsWith(".md")`，其余文件静默丢弃。
当前唯一技能只有 SKILL.md，没有实际损失；但技能资产未来带 `references/*.json` 或图片时，
中立目录会缺文件且安装不报错（技能读盘 404）。仓库里 `specrune-board` 就有非 md 资产。
- R1 deferred: 现状无此需求（YAGNI），且注释已声明取舍；真要防，改成非 md 文件直接抛错比
  「全收」更省状态清单。

### F11 · major · .specrune/spec/subagents.md:343-344
Evidence: 规范写 DSH 安装器「把 Cordis 宿主桥与 `specrune-{implement,check,research}.md` 三份代理
定义装到机器级中立目录……技能只落共享根 `.agents/skills/`」；`backend/directory-structure.md:111`
又写「技能正文唯一来源是 `core/internal/specrune/assets/skills/`（`go:embed`）」。本次改动新增
第二个技能正文来源 `plugins/dsh/skills/`，并由 `install.mjs:312-325` 的 `skillTemplateFiles`
装到 `<中立目录>/skills/`（即 `~/.dsh/specrune/skills/`），两句话都已不成立。design.md:54 要求
「本次引入新契约就更新对应 spec」，归档前必须处理；F5 只覆盖 subagents.md:383 的三路径句。
- R2 open: 交主会话在 Phase 3.2 一并更新：subagents.md:341-344 的中立目录资产清单加 `skills/`，
  删掉「技能只落共享根」；directory-structure.md:111 的「唯一来源」收窄成「CLI 受管技能的唯一
  来源」，并点明插件自带技能是例外。check 角色不写 spec。
- R3 verified: `directory-structure.md:111-114` 收窄为「**CLI 受管**技能的唯一来源…；**插件自带**的
  宿主专属技能是例外，真源在 `plugins/<host>/skills/`，由该插件安装器落到中立目录，不进共享根」；
  `subagents.md:344-346` 加了「**DSH 专属技能另落中立目录 `skills/`**（真源 `plugins/dsh/skills/`）」。
  两处与 `install.mjs:312-325`（`skillTemplateFiles` 落到 `<中立目录>/skills/`）、
  `plugin.js:352`（`skillPaths` 插件优先）一致。另 grep 了 `.specrune/spec/` 里其余提到中立目录的
  位置（`injection-chain.md:55`、`backend/dsh-panel-state.md:19`、`backend/npm-distribution.md:40`），
  都不涉及资产清单，无需同步。

### F12 · major · plugins/dsh/skills/specrune-goal/SKILL.md:19-20
Evidence: 技能不在宿主任何发现根里，description 的自然语言触发不可达。宿主
`@deepseek-ai/dsh-skill-filesystem` 的 `roots()` 只扫：项目 `.dsh/skills`、项目 `.agents/skills`、
`customSkillDirs`、`<DSH_HOME>/skills`、`<AGENTS_HOME>/skills`、bundled 目录——不含
`<中立目录>/skills/`。插件没有 `ctx.skills.registerProvider`（只 inject 了 subagents/commands），
profile 受管块也没有 `customSkillDirs`；`dsh-commands` 的 README 明说命令的发现、执行与输出
「add no model tokens」。所以除非用户亲手敲 `/specrune-goal`，模型看不到这个技能：
SKILL.md:19-20 的「the user says they are leaving / 无人值守/离开」永远不会触发，prd R8
「description 带触发词，保证可发现」只在人类 `/` 菜单层面成立，design.md:130 契约第 1 条
「用户明确要离开时用」不可达。本机实测布局佐证：`~/.dsh/skills/` 是宿主发现根，
`~/.dsh/specrune/` 是插件中立目录。
- R2 open: 设计裁决，两条路都要用户同意，检查轮不动。要么让插件技能进发现根（installer 在
  profile 块加 `customSkillDirs` 指向 `<中立目录>/skills`，或插件注册 skills provider）；
  要么接受「只有命令入口」，把 SKILL.md 的 When to use 收成命令触发，并同步改 prd R8 与
  design 契约第 1 条的措辞。
- R3 open（仍待用户裁决）: 四条新旁证，用于收窄选择：
  1. `~/.dsh/skills/` 那 11 条链接不是「某处统一维护的神秘机制」，就是本安装流程里
     `install.mjs:887-903` 的 `skillsArgs()` 调 `specrune skills install --adapter dsh
     --skills-dir <home>/skills` 的产物。A 不是新机制，是往安装器已经在填的目录再加一条。
  2. 没有可复用的建链/删链函数：Go 侧 `skillsinstall.go:626-651` 的 extras 循环只遍历
     `assets.Skills()`（内嵌技能），插件技能进不去；同段也不清理 extras 目录里的外来条目，
     所以插件建的链接能与 CLI 共存——反过来说 `skills remove` 也不会替你删。`install.mjs` 的
     uninstall 现在只 `rmSync(neutralDir)`，**A 必须自己实现清理**，否则删掉中立目录后
     `~/.dsh/skills/` 会留下悬空链接。Node 侧 `packageLinkState`（:547-573）只有探测
     （lstat + realpath），没有建链。
  3. A 的量比台账估的小：`resolveTargets` 已经有 `home`（:202-239）；相对链接是
     `../specrune/skills/specrune-goal`（现有 11 条是 `../../.agents/skills/<name>`），幂等用
     readlink 比对，uninstall 用同一个 readlink 判归属后 unlink。约 15-25 行 + 3 个用例
     （新建 / 幂等 / 不碰别人的链接）。
  4. B 比台账写的贵：`skill-filesystem` 的 `Config` 确实有 `customSkillDirs: string[]`，`roots()`
     也把它排在 rank 300，但 profile 受管块（`install.mjs:398-426`）只会 `- insert:` 新插件条目；
     要设 `customSkillDirs` 就得再插一个 `@deepseek-ai/dsh-skill-filesystem` 实例，而该包 `apply`
     每次都会 `ctx.skills.registerProvider`——两个 provider 扫重叠根，候选与优先级都要重新论证。
  结论：仍建议 A；C 仍是最省的一条，但要同步删掉 `SKILL.md:19-20` 与 description 里的自然语言
  触发，并改 prd R8 / design 契约第 1 条。
- R4 deferred-to-task（见「F12 处置：拆出跟进任务」）: 缺口移交 `11-12-dsh-plugin-skill-discovery`，
  规范新增 `req:dsh-host#dsh-plugin-skill-discovery`。
- R5 verified（移交工件齐备）: 跟进任务 PRD 有 Goal / Confirmed Facts / R1-R4 / 三条候选表 /
  AC / Out of Scope / Open Questions；`dsh-host.md:73-93` 与 PRD 对三条候选、后果、「缺口关闭前
  不要承诺自然语言触发」的表述一致；`~/.dsh/skills` 实测 11 条 symlink，与两边写的「11 条」一致。
  两点留给主会话：其一，defer 一个 major 需要用户同意，台账里没有这条记录；其二，R8 由「自然语言
  可发现」改成「命令面可发现」是规划变更，同样需要用户追认。F15 是同一处漏下的另一半——规范禁止
  的行为，交付物里还在做。

### F13 · minor · plugins/dsh/test/volatile-context.test.mjs:214
Evidence: 新加的 frontmatter 断言是 `assert.ok(!text.startsWith("---"))`，只挡得住「完全没剥」。
把 `readSkillBody` 的 `parts.slice(2)` 改成 `parts.slice(1)`（frontmatter 整段漏进注入正文），
`node --test plugins/dsh/test/volatile-context.test.mjs` 仍是 8/8 全绿：`slice(1)` 的正文以
`name: specrune-goal` 开头，既不以 `---` 开头、又含特征串，两个断言都放行。另外
`readSkillBody` 返回 null 的错误分支（`找不到技能正文——两处都不存在或缺 frontmatter`）在
`plugins/dsh/test/` 里没有任何引用（`grep -rn "找不到技能正文" plugins/dsh/test/` 无命中），
两处路径拼接的文案改动不会被发现。
- R3 open: 一行就能锁住 frontmatter：`assert.ok(text.startsWith("# Unattended Runs"), "注入的应是
  正文（frontmatter 已剥离）")`；错误分支可加一个用例——`cwd` 指向无技能的临时项目、断言
  `result.kind === "error"` 且文案里出现 `skillPaths()` 的两个绝对路径。本轮未改：round 已到默认
  上限，不再引入需要新一轮验证的编辑（见 Round 3 Notes）。
- R4 fixed（见 Round 4）: 断言改为 `assert.ok(text.startsWith("# Unattended Runs"), …)`。
- R5 verified: 本轮自己做变异，只动 `readSkillBody` 的 `parts.slice(2)` → `slice(1)`
  （plugin.js:890；同文件 :365 的 `readAgentBody` 不动）→ `node --test plugins/dsh/test/volatile-context.test.mjs`
  7 pass / 1 fail，红的正是 handler 用例，报「注入正文应以标题开头（frontmatter 被完整剥离），
  实际: name: specrune-goal」；还原后 8/8，`plugin.js` sha256 回到 `aed4f1e1…`（与 Round 3 记录同值）。
  残留：错误分支文案（`找不到技能正文`）仍无用例（`grep -rn "找不到技能正文" plugins/dsh/test/`
  零命中）——记为 deferred：文案级、无行为风险，等下次编辑该段时补。

### F14 · major · .specrune/spec/subagents.md:336-401
Evidence: 本次 spec 改动把该文件从 32,427 B 推到 32,766 B，而
`DefaultContextInjectionMaxFileBytes` 是 32,768 B（`core/internal/specrune/config.go:18`），
`TestSpecCheckGateSpecFilesFitMaxFileBytes` 的判据是 `info.Size() > 32768`——**余量 2 B，比任何
一行正文都短**。下一个人往这个文件加一句话就红，而 F5 残留与 F12 裁决都可能要再改同一段。
仓库已有同因拆分的先例：`spec-health.md:3` 写明「从 [consistency.md](./consistency.md) 拆出的
**纯搬运**（该文件触达 32768 B 注入预算上限）」，拆完 consistency.md 现在 27,338 B。
- R3 open: 建议与 F5/F12 同一次 spec 编辑里把 `## DSH 宿主接入`（:336-401，5,870 B）整段搬到新
  文件 `.specrune/spec/dsh-host.md`（纯搬运：判据、锚点 `#dsh-host-integration`、措辞不动），
  `index.md` 加一行、并把 subagents.md 那行里的「DSH 宿主接入」去掉。拆完 subagents.md 约
  26.9 KB。今天不红，所以不阻塞现有闸门；但下一次编辑就会红——若选择 defer 需用户同意。
- R4 fixed（见 Round 4）: 整段搬到 `.specrune/spec/dsh-host.md`，subagents.md 32,766 → 27,948 B。
- R5 verified: 4 个锚点（`#dsh-host-integration` / `#dsh-scope-assets` / `#dsh-session-injection` /
  `#dsh-dispatch-contract`）全在，层级与拆前一致；`specs --check` 退 0（56 文件 / 732.7 KB，最大
  `backend/injection-chain-impl.md` 30.9 KB，subagents.md 已退出危险区）；`index.md:54` 有行，
  孤儿检查收录；旧引用实际 **4 处**（index 1 + injection-chain 2 + injection-runtime 1，Round 4
  写的「5 处」是笔误）全部改指 `req:dsh-host#*`；`.specrune/spec`、`core`、`plugins`、`docs`、
  `.agents` 里 `subagents#dsh` 零命中，「DSH 宿主接入」除新文件与 index 行外零命中，没有别处
  引 `subagents.md` 的小节号。搬运不是逐字：F11 的句子与 F5 的三路径改写落在同一次编辑里
  （Round 4 已披露），另加 provenance 块与 F12 新节——与文件头的「纯搬运」声明不符，见 F17。

### F15 · major · plugins/dsh/skills/specrune-goal/SKILL.md:3
Evidence: description 写「Use only on /specrune-goal, or when the user says they are leaving or
wants 无人值守/离开」，:19-20 的 When to use 同样把「said they are leaving / 无人值守 / 离开」列为
触发条件。三处相反的决定：`prd.md:29` 的 R8 已改成「命令面可发现……自然语言触发依赖宿主发现根，
已拆出跟进任务，不在本任务范围」；本轮新写的 `.specrune/spec/dsh-host.md:93` 明说「在缺口关闭前，
新增插件技能时**不要**在 description 里承诺自然语言触发」；跟进任务 PRD 的 R4 又重复一遍「缺口
未关闭前不得承诺自然语言触发」。`design.md:130` 契约第 1 条「用户明确要离开 / 要无人值守时」也
没跟着 R8 改。交付物与同一提交里的规范互相打脸：按现状，只有跟进任务选 A 这条 description 才算
兑现；选 C 就必须改，而无论选哪条，它在缺口关闭前都是错的承诺。实际可达性只支持命令面
（`/specrune-goal` 已注册、handler 注入正文，用例覆盖），自然语言触发不可达——这正是 F12 的事实。
- R5 open: 两条路，需主会话/用户择一。(a) 收窄：`SKILL.md:3` 只留 `/specrune-goal`、:19-20 删掉
  「leaving / 无人值守」，`design.md:130` 同步为「用户显式敲命令」，等 A 落地再放开触发词——
  与 spec 规则和 R8 一致，代价是提前做了 C 的一半。(b) 放宽：在 `{#dsh-plugin-skill-discovery}`
  里给既有技能登记例外，R8 写成「命令面已可达；自然语言触发已承诺、待跟进任务兑现」——保留
  description，代价是规范多一条例外。检查轮不写 spec、不改交付物措辞。

### F16 · minor · Taskfile.yml:70
Evidence: `plugins:test` 显式列文件（注释说明是防 Windows 不展开 glob），dsh 那行只列
`package` / `install` / `disable` 三个文件，漏了 `plugins/dsh/test/volatile-context.test.mjs`。
本轮 F4 的命令注册与 handler 回归全在这个文件里（:156-217），也就是说 `task test` 与
`task release:check` 不会跑它们，只有手工 `node --test plugins/dsh/test/` 才会——F4 的「已守住」
在闸门上是空的。其余四个插件目录的测试文件都在闸门里，dsh 只漏这一个（该文件由上一个任务
`11-10-fix-volatile-refresh` 新增时没同步 Taskfile，属存量缺口，本轮把新用例放了进去）。
- R5 open: 一行修法——把 `plugins/dsh/test/volatile-context.test.mjs` 追加到 Taskfile.yml:70 那行。
  本轮未改：Taskfile.yml 不在本任务 prd/design 的文件面内，改它等于替所有任务改发布闸门，
  交主会话决定是否顺手接进闸门。接进去后 `task plugins:test` 的 dsh 行应仍是 50/50（本轮全目录
  跑过 50/50）。

### F17 · nit · .specrune/spec/dsh-host.md:3
Evidence: 文件头的 provenance 块写「锚点 `#dsh-host-integration` 与正文措辞未动」，但同一次编辑里
「派发契约」第一条 bullet 被整段重写（原「三路径读同一文件」→ 现「只有第一条受本插件控制」），
本节之后还新增了 `{#dsh-plugin-skill-discovery}` 一节。先例 `spec-health.md` 的同类声明
（「判据与语义一字未改」）是真的，这份不是；读者据此会跳过逐字复核。
- R5 open: 建议改成「正文只重写了『派发契约』的三路径一条（F5），其余逐字未动；另加
  `{#dsh-plugin-skill-discovery}` 一节」。纯 spec 文案，检查轮不改。

### F18 · nit · plugins/dsh/test/volatile-context.test.mjs:6
Evidence: 注释写「本文件在 plugins/dsh/test/，上两级即仓库根」，代码是三级
`join(dirname(...), "..", "..", "..")`。注释与代码差一级，读者照注释改路径会定位到 `plugins/`。
- R5 deferred: 注释笔误，不影响断言（`REPO_ROOT` 实测指向仓库根，`skillPaths(REPO_ROOT, …)`
  的回落断言能过）；下次编辑该文件时顺手改。

## Rounds

### Round 1 — 2026-11-12
Diff: working tree vs HEAD（6 个修改文件 + 未跟踪的 `plugins/dsh/skills/`、
`.specrune/tasks/11-12-specrune-goal/`）
Reviewer: specrune-check
Candidate: red
Verdict: 待主会话确认
New: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10
Verified: none（首轮）
Notes:

**契约逐条核对（design.md 为权威）**

| design 条目 | 判定 | 证据 |
|---|---|---|
| 动作序列 1-6 | 覆盖 | SKILL.md:17-40（1-5）、:92-104（第 6 步/每轮） |
| Phase 1 不接管 + 若覆盖走 1.2 落底单 | 覆盖 | SKILL.md:129-133 |
| Phase 2 2.1-2.4（2.4 默认不回滚、add-context、validate） | 覆盖 | SKILL.md:134-139 |
| Phase 3 3.1-3.4 点名（break-loop / update-spec / 代码与 spec 同提交 / record+archive） | 覆盖（步号写法见 F6） | SKILL.md:140-148、:150-156 |
| review 五条硬约束 | 覆盖 | SKILL.md:106-123 |
| 台账有非 terminal blocker/major 不许 finish | 覆盖 | SKILL.md:61-62（objective 模板） |
| 勾选纪律 3 条 + 禁止改窄验收条目 | 覆盖 | SKILL.md:193-204 |
| todo ≠ 验收清单 + composer 两张卡片 | 覆盖 | SKILL.md:180-191 |
| 父子任务链 4 条 | 覆盖 | SKILL.md:33-36、:65-70、:83 |
| 任务切走（每轮先读 task current / 改指 / 问 complete 或 pause） | 覆盖 | SKILL.md:94-97 |
| 禁止项（11 条运维命令 + 三条共同理由） | 覆盖（补 set-branch 后，F8） | SKILL.md:158-170 |
| mem 边界（brief 可用；--full/context/extract 禁止） | 覆盖 | SKILL.md:172-178 |
| 无 goal 工具失败分支（不拿 todo/reminder/plan 顶替） | 覆盖 | SKILL.md:206-212 |
| 契约四件事（何时用 / objective 模板 / 已有 goal 处置 / 中断语义） | 覆盖 | SKILL.md:17-90 |
| 机制清单 `session log` | 缺失（F9，nit） | — |
| 技能自足、无 `req:` 锚点 | 通过 | `grep req: plugins/dsh/skills/` 无命中；正文只引 SpecRune 通用原语与 `.specrune/` 约定 |
| description 触发词（/specrune-goal、无人值守、离开）与 1024 B 预算 | 通过 | 250 B，无 `: `、无 `<>` |

**代码核对**

- `skillPaths` 顺序 = 插件目录（`MODULE_DIR`，由 `import.meta.url` 还原，非 cwd）→ 项目
  `.agents/skills`；`readSkillBody` 按序 `find`，两处都没有返回 null；报错文案分别处理
  「无项目」与「有项目但两处都缺」，后者把两个绝对路径都列出来。
- 原有三个命令不回归：安装后的中立目录只有 `skills/specrune-goal/`，`specrune-next` /
  `specrune-finish-work` 仍回落到项目 `.agents/skills`（新增用例第二段已锁）。
- `install.mjs`：`templateFiles()` 加 `...skillTemplateFiles(read)`，递归、排序、`.md` 过滤，
  与 `agents/` 同一写法；条目进状态清单，`status` 可见，`uninstall` 整目录 `rmSync` 清场。
- `package.json` 的 `files` 加 `skills`，`npm/stage.mjs` 按 `manifest.files` 复制，产物能带上。

**命令与结果**

- `node --check`：plugin.js / install.mjs / 两个测试文件 均通过。
- `node --test plugins/dsh/test/`：47/47 通过。
- `task plugins:test`：整条命令红在 `plugins/opencode/test/install.test.mjs` 的
  `/var` vs `/private/var` 断言（未改动文件，环境性）。dsh 两行单独跑：42/42、55/55 通过。
- `go test ./internal/specrune/`：修 F2 后只剩两个既有环境失败
  （`TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`，
  均为 TMPDIR 的 `/private/var` 路径比较），与 prd 说的「两个环境固有失败」一致。
- 技能副本闸门不受影响：`TestSkillCopiesMatchEmbeddedSourceEverywhere`、
  `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`、`TestSkillDescriptionsFitHostBudget`、
  `TestSkillReferencesResolve` 全 PASS（新技能不在 `assets/skills` 枚举内）。
- 变异验证：删命令注册 → 全绿（F4）；删 skills 落盘 → 8 红；插件优先改项目优先 → 1 红。

**本轮改动**：F2（两个清单各删一条）、F8（技能补 `task set-branch`）。按 green 规则，
本轮改了任务工件与交付物，Candidate 只能是 red，需下一轮 fresh check 复核。

### Round 2 — 2026-11-12
Diff: working tree vs HEAD（7 个修改文件：`plugins/dsh/{README.md,package.json,plugin.js}`、
`src/install.mjs`、`test/{install,package,volatile-context}.test.mjs`；未跟踪
`plugins/dsh/skills/`、`.specrune/tasks/11-12-specrune-goal/`）
Reviewer: specrune-check
Candidate: red
Verdict: 待主会话确认
New: F11, F12
Verified: F1, F2, F3, F6, F7, F8
Notes:

**F1-F8 逐条复核（fresh，不看上轮记忆）**

| id | 判定 | 依据 |
|---|---|---|
| F1 | verified | 技能 Step 4 有确认轮 + 宿主拒绝原文 + 禁止自行绕过；design:58-70 三方案一致；原文与 `app.asar` 逐字相同 |
| F2 | verified | 两个清单只剩 design.md（17,268 B）；预算闸门三用例 PASS |
| F3 | verified | prd:28 R7 与 :34 AC1 已改成「只在插件目录」，与 D1/实现一致 |
| F4 | **open（部分修复）** | 改名/删项会红（47/49）；`skill` 绑定的变异仍 49/49 全绿 |
| F5 | open | subagents.md:383 逐字未变 |
| F6 | verified | 全文零 `N.N` 步号；Plan/Execute/Finish 语义 + 面包屑编号说明在；`--step N.N` 属 K7 豁免占位符 |
| F7 | verified | design:22 改「兜底」、:139 写插件优先；「项目可覆盖」句已删 |
| F8 | verified | Never call 含 `task set-branch` |

**本轮命令与结果**

- `node --check plugins/dsh/plugin.js`、`node --check plugins/dsh/src/install.mjs`：通过。
- `node --test plugins/dsh/test/`：49/49 通过（上轮 47，新增两个命令注册用例）。
- `specrune specs --check`：退出 0（「规格引用校验通过」，55 文件 / 730.1 KB）。
- `cd core && go test ./internal/specrune/ -run 'TestSpecCheckGate|TestSkillCopiesMatchEmbeddedSourceEverywhere|TestSkillDescriptionsFitHostBudget|TestSkillReferencesResolve'`：ok。
- `cd core && go test ./internal/specrune/`：只剩两个既有 TMPDIR `/private/var` 环境失败
  （`TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`），与 prd 一致。
- 变异验证（改完即还原，`cmp` 确认 plugin.js 与备份逐字节相同）：
  - `name: "specrune-goal"` → 改名：49 中 2 fail（47 pass），F4 的命令名层已守住；
  - 该条 `skill: "specrune-goal"` → `"specrune-next"`：49/49 全绿，F4 仍缺 handler 级用例。
- F1 的宿主判据复核：`app.asar` 内 `requireDirectHuman` 与
  `this goal operation requires a direct human turn on a top-level agent` 均存在，技能引用原文准确。
- F12 的宿主发现根复核：从 `app.asar` 抽出 `@deepseek-ai/dsh-skill-filesystem` 与
  `@deepseek-ai/dsh-commands` 两个包读源码/README；本机 `~/.dsh/` 实测
  `skills/`（CLI 受管技能）与 `specrune/`（插件中立目录）是两个目录。

**F5 / F11 / F12 的定性**

- F5、F11 都是「本次引入的契约没进 spec」，交给 Phase 3.2 的 `specrune-update-spec`；两处合起来
  才是完整面（三路径句 + 中立目录资产清单 + 技能正文来源）。
- F12 是功能可达性问题，不是文案问题：命令面不产生模型 token，技能又不在发现根，自然语言触发
  实际不存在。需要主会话/用户裁决走哪条路（进发现根 vs 收窄承诺）。

**本轮改动**：只写本台账，未改代码、spec 或任务工件。F4 仍未闭合、F5/F11/F12 待处理，
故 Candidate 为 red；F1/F2/F3/F6/F7/F8 已在本轮 fresh check 中 verified。

### F12 处置（主会话，2026-11-12 03:15）

F12 成立且是设计级问题：宿主 `dsh-skill-filesystem` 的 `roots()` 只扫项目 `.dsh/skills`、`.agents/skills`、`customSkillDirs`、`<dshHome>/skills`、`<agentsHome>/skills`、bundled——**不含 `<中立目录>/skills/`**。所以不敲 `/specrune-goal`，模型看不到技能，SKILL.md 的自然语言触发（"user says they are leaving"）不生效。

**已验证的旁证**：`~/.dsh/skills/` 里现有 12 个条目全是 symlink，指向 `~/.agents/skills/`——那是 `skills install --skills-dir <home>/skills` 的产物。也就是说宿主发现根本来就靠 symlink 挂载，插件技能没接上这条链。

**三条修法，需用户裁决**（主会话不自行选，因为改动面大于其他 finding）：

| 方案 | 做法 | 代价 |
|---|---|---|
| A | 安装器落盘后在 `<home>/skills/<name>` 建 symlink 指向 `<中立目录>/skills/<name>` | 与现有 12 个 symlink 同构；中立目录仍是真源。需改 install.mjs（插入 + 幂等 + 卸载清理 + 测试） |
| B | profile 受管块给 `skill-filesystem` 加 `customSkillDirs: [<中立目录>/skills]` | 保持真源；但 profile 块结构要变，且该插件可能由 bundle 提供 |
| C | 接受命令单入口，删掉技能里的自然语言触发说法，同步改 R8 与 design | 最省；丢掉"用户说离开就触发" |

**当前状态**：`/specrune-goal` 命令可用（端到端验证过 skillPaths 命中插件目录），只是模型不会主动发现该技能。R8「保证可发现」在命令面成立、在技能面不成立。

建议 A（与既有 symlink 机制同构，改动局限在安装器）。

### Round 3 — 2026-11-12
Diff: working tree vs HEAD（9 个修改文件：`plugins/dsh/{README.md,package.json,plugin.js}`、
`src/install.mjs`、`test/{install,package,volatile-context}.test.mjs`、
`.specrune/spec/{subagents.md,backend/directory-structure.md}`；未跟踪 `plugins/dsh/skills/`、
`.specrune/tasks/11-12-specrune-goal/`）
Reviewer: specrune-check
Candidate: red
Verdict: 待主会话确认
New: F13, F14
Verified: F4, F11
Reopened: F5
Still open: F12
Notes:

**命令与结果（本轮全部重跑）**

- `node --test plugins/dsh/test/`：50/50 通过（含新增的三个命令用例）。
- `node --check`：plugin.js、install.mjs、volatile-context.test.mjs 均通过。
- `specrune specs --check`：退出 0（「规格引用校验通过」，55 文件 / 730.6 KB，最大
  `subagents.md` 32.0 KB）。
- `cd core && go test ./internal/specrune/`：只剩两个既有环境失败
  （`TestInstallSkillsUpdatesUnmodifiedOutdatedFile` 的两个子用例、
  `TestInstallSkillsKeepsUserModifiedFile`，全是 TMPDIR `/private/var` 路径比较）。
- `cd core && go test ./...`：只有 `specrune/internal/specrune` 红，其余包全 ok；红的就是上面
  那两个环境失败（prd AC5 的「除两个环境固有失败外全绿」成立）。
- 变异验证（改完即还原，`plugin.js` sha256 `aed4f1e1…` 与备份逐字节相同）：三条见 F4 的 R3；
  另加一条 `parts.slice(2)` → `slice(1)`：8/8 全绿，记入 F13。

**F4 / F5 / F11 / F12 复核（fresh，不看上轮记忆）**

| id | 判定 | 依据 |
|---|---|---|
| F4 | verified | 改 skill 绑定 12/1 红、删整条注册 10/3 红、改命令名 10/3 红；特征串全仓唯一 |
| F5 | **reopened** | 新句子把「插件优先」套到三条路径上，只有 `/` 命令走 `skillPaths()` |
| F11 | verified | 两处 spec 与 `install.mjs:312-325` / `plugin.js:352` 一致；其余中立目录引用不涉及资产清单 |
| F12 | open | 仍待用户裁决；本轮补四条旁证（F12 的 R3），结论仍是 A |

**技能正文最终态（逐条对照 design.md）**

| 契约 | 位置 | 判定 |
|---|---|---|
| go-ahead 确认轮 + 宿主拒绝原文 + 禁止自行绕过 | SKILL.md:39-46 | 在，原文与 `app.asar` 逐字一致 |
| Phase coverage 不写步号（Plan / Execute / Finish 语义） | :134-156 | 在；`grep -nE '[0-9]+\.[0-9]+'` 零命中 |
| Never call 清单（18 项，含 `task set-branch`） | :166-178 | 在，与 design:193、:165 对齐 |
| todo ≠ 验收清单 | :188-199 | 在 |
| 勾选纪律 4 条（含禁改 AC） | :201-212 | 在 |
| 父子任务链 | :33-36、:74-79、:92 | 在 |
| mem 边界 | :180-186 | 在 |
| 无 goal 工具的宿主 | :214-220 | 在 |
| 无 `req:` 锚点 | 全文 | 0 命中 |

**余量 2 B 的定性**：今天不红，但危险。本次改动吃掉 339 B 余量（32,427 → 32,766），
`TestSpecCheckGateSpecFilesFitMaxFileBytes` 是 `> 32768` 才红，所以下一个人加一句话就撞墙，
而 F5 残留与 F12 裁决都要再动同一段。已立 F14 并给了纯搬运的拆法（先例是 spec-health.md）。

**本轮改动**：只写本台账。变异测试的临时改动已逐字节还原（sha256 对照），`git diff --stat` 与
本轮开始时一致（9 文件 / 166 插入 / 17 删除）；未改代码、spec 或任务工件。本轮是「fresh check
无编辑」，但仍有 open 的 major（F5、F12、F14）与一条新 minor（F13），故 Candidate 为 red。

**轮次上限**：这是默认 3 轮里的第 3 轮，仍红。按 specrune-review 的「Round cap」，主会话应停下
把台账交给用户：预算延期 / 接受或拆分剩余项 / 另开跟进任务，三者由用户选。

### Round 4 — 2026-11-12（主会话修复轮，非 fresh check）

按 Round 3 的三项处置：

- **F13 fixed**：`volatile-context.test.mjs` 的 frontmatter 断言改为 `text.startsWith("# Unattended Runs")`。变异验证：把 `parts.slice(2)` 改成 `slice(1)` → 红；还原 → 绿。
- **F14 fixed**：`## DSH 宿主接入`（5,870 B）纯搬运到 `.specrune/spec/dsh-host.md`，`subagents.md` 32,766 → 27,948 B；最大 spec 文件降到 30.9 KB。搬运时踩到两处连带问题并修掉：
  - 新文件用 `#` 一级标题，而 `anchorTargetExists` 只认 `## ` 及更深——改 `## `；
  - 5 处 `req:subagents#dsh-*` 引用改指 `req:dsh-host#dsh-*`；`index.md` 加一行。
- **F5 fixed（措辞，与 F12 解耦）**：`dsh-host.md` 的原句把「插件目录优先」套到了三条到达路径。改为准确描述：只有 `/` 菜单命令走 `skillPaths()`；`/name` 手势与 skill 工具两条由宿主注册表解析、不读插件目录。
- **F12**：新增 `{#dsh-plugin-skill-discovery}` 一节，把缺口、后果、三条候选修法与「缺口关闭前不要在 description 里承诺自然语言触发」写进 spec；**仍待用户裁决**。

验证：`node --test plugins/dsh/test/` 50/50；`specs --check` 退 0；`go test ./internal/specrune/` 只剩两个 /private/var 环境失败。

**当前仍不可 finish**：F12 open（major，待裁决）。F5/F13/F14 已 fixed，需下一轮 fresh check 验证。

### F12 处置：拆出跟进任务（主会话，2026-11-12 03:40）

F12 的实质是**宿主发现机制**问题，不是本任务的交付缺陷：技能文件、命令注册、安装落盘、正文内容全部就位且验证通过（`/specrune-goal` 端到端可用）。「自然语言触发」依赖宿主 `dsh-skill-filesystem` 的 `roots()`，三条修法都是宿主/安装器层决策，且 A/B 各有架构代价——不适合在用户不在场时拍板。

**处置**：拆出跟进任务 `11-12-dsh-plugin-skill-discovery`（PRD 已写全三条候选与验收），缺口本身已写进 spec 的 `req:dsh-host#dsh-plugin-skill-discovery`，并附「缺口关闭前不要在 description 里承诺自然语言触发」的约束。

**对本任务的影响**：F12 从本任务的 blocker 降为已移交项（status: deferred-to-task），本任务的验收标准 R8「description 带触发词，保证可发现」需按实际情况重新表述为「命令面可发现」。这是规划变更，已改 prd。

### Round 5 — 2026-11-12
Diff: working tree vs HEAD（12 个修改文件：`plugins/dsh/{README.md,package.json,plugin.js}`、
`src/install.mjs`、`test/{install,package,volatile-context}.test.mjs`、
`.specrune/spec/{index.md,subagents.md,injection-chain.md,injection-runtime.md,backend/directory-structure.md}`；
未跟踪 `.specrune/spec/dsh-host.md`、`plugins/dsh/skills/`、两个任务目录）
Reviewer: specrune-check
Candidate: red
Verdict: 待主会话确认
New: F15, F16, F17, F18
Verified: F5, F12, F13, F14
Notes:

**命令与结果（本轮全部重跑）**

- `node --test plugins/dsh/test/`：50/50 通过。
- `node --check`：plugin.js、install.mjs、install.test.mjs、package.test.mjs、
  volatile-context.test.mjs 全通过。
- `cd core && go test ./internal/specrune/`：只剩两个既有环境失败
  （`TestInstallSkillsUpdatesUnmodifiedOutdatedFile` 两个子用例、
  `TestInstallSkillsKeepsUserModifiedFile`，全是 TMPDIR `/private/var` 路径比较）。
- `cd core && go test ./...`：只有 `specrune/internal/specrune` 红，其余包全 ok；红的就是上面
  那两个环境失败。
- `cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`：ok（0.65s）。
- `specrune specs --check`：退出 0（56 文件 / 732.7 KB / 11,515 行；最大
  `backend/injection-chain-impl.md` 30.9 KB，subagents.md 已降到 27,948 B）。
- `task plugins:test`：**整条红**，但全部落在未改动的别的宿主测试上——opencode 3 红
  （两条「从依赖树解析平台包」+ 一条 auto-init 的 `/var` vs `/private/var`）、pi 同 3 红、
  claude / codex 各 1 红（同 auto-init 环境比较）。dsh 两行全绿（42/42、55/55）。
  `git status` 里没有 opencode/pi/claude/codex 的文件，这些红与本 diff 无关，与 Round 1
  记录的环境性失败同类。
- 变异验证（改完即还原，`plugin.js` sha256 `aed4f1e1…` 与备份逐字节相同）：
  `readSkillBody` 的 `parts.slice(2)` → `slice(1)` → volatile-context 7 pass / 1 fail；还原 → 8/8。

**Round 4 四项修复逐条（fresh，不看上轮记忆）**

| 项 | 判定 | 依据 |
|---|---|---|
| F13 frontmatter 断言 | verified | 单行变异（只动 plugin.js:890）→ 7/1 红，还原 8/8；错误分支文案仍无用例，已记 deferred |
| F14 拆分 | verified | 4 锚点在、旧引用 4 处全改指、index 有行、`specs --check` 退 0；「纯搬运」措辞不实 → F17 |
| F5 三路径 | verified | `dsh-host.md:53-66` 与 `skillPaths` 的唯一调用链（plugin.js:887←:903）一致 |
| F12 拆跟进任务 | verified（工件齐备） | 跟进 PRD 有三条候选与验收；规范那节与 PRD 一致；defer 与 R8 改写需用户追认 |

**对抗视角：F14 是否引入新的跨文件问题**

- 旧引用：`git grep "subagents#dsh" HEAD` 只有 4 处（index.md 1、injection-chain.md 2、
  injection-runtime.md 1），工作树里这 4 处全改指 `req:dsh-host#*`，`subagents#dsh` 在
  `.specrune/spec`、`core`、`plugins`、`docs`、`.agents` 里零命中。台账 Round 4 写「5 处」是笔误。
- 小节名引用：「DSH 宿主接入」除 `dsh-host.md:1` 与 `index.md:54` 外零命中，没有别处按名字指
  subagents.md 的那一节；`dsh-host-integration` / `dsh-scope-assets` / `dsh-session-injection` /
  `dsh-dispatch-contract` 四个锚点的外部引用只有上面 4 处，全部有效。
- 孤儿检查：`index.md:54` 有行即收录，`specs --check` 退 0 复证；`.specrune/spec/` 根层的
  直接子文件都有人收录。
- 体积：subagents.md 27,948 B、最大 spec 文件 30.9 KB，`TestSpecCheckGateSpecFilesFitMaxFileBytes`
  的 32,768 B 上限有余量。

**F12 的两半**

- 已做对的一半：缺口、后果、三条候选与「缺口关闭前不要承诺自然语言触发」都进了 spec 与跟进
  任务；`/` 命令这条路真实可用。
- 漏掉的一半（F15）：`SKILL.md:3` 与 :19-20 还在承诺「用户说离开 / 无人值守」，正是规范那句
  禁止的形态；`design.md:130` 同样没跟上 R8。这是同一处改动里的自相矛盾，不是新标准。

**验收标准逐条（能否 finish）**

| AC | 判定 | 证据 |
|---|---|---|
| `SKILL.md` 存在且只在插件目录 | 满足 | `.agents/skills`、`core/.../assets/skills`、`plugins/claude/skills` 三处均无；只有 `plugins/dsh/skills/specrune-goal/` |
| 正文不含 `req:` 锚点 | 满足 | `grep -n "req:"` 零命中 |
| 无 goal 工具的宿主明确不可用且不替代 | 满足 | SKILL.md 的 `## Hosts without a goal tool` 段 |
| `/specrune-goal` 注册且注入正文（handler 用例） | 满足 | 50/50 里的 handler 用例；F4 的三种变异在 Round 3 已红 |
| 既有闸门测试全绿；`go test ./...` 除两个环境失败外全绿 | 部分满足 | Go 侧成立（含 `TestSpecCheckGate` 新鲜跑）；`task plugins:test` 在本机红在未改动的别的宿主（环境性，见上）。按字面这条勾不上，需要主会话在归档记录里写明豁免依据 |

**结论：现在不可 finish。**

1. **F15 是 major 且 open**：交付物的 description 与 When to use 承诺了规范刚刚禁止的自然语言
   触发，`design.md:130` 也还停在旧口径。要么收窄交付物，要么在 spec 里登记例外——两条都动
   规划面，需要用户点头。
2. **F12 的移交与 R8 改写都需要用户追认**：defer 一个 major 是用户级决定，R8 从「自然语言可发现」
   改成「命令面可发现」也是规划变更；台账里没有这两条的用户同意记录。工件本身齐备（本轮 verified），
   缺的是授权。
3. **AC5 的「既有闸门测试全绿」按字面不成立**：红在别的宿主的安装器测试，全是 `/var` 与
   `/private/var` 的 TMPDIR 比较、以及本机缺平台包，与本 diff 无关；但勾选纪律要求「一条标准 ↔
   一处可指认的证据」，这条要么先在本机拿到干净结果，要么在 finish 记录里写明豁免。
4. F16（minor，Taskfile 闸门漏一个测试文件）、F17（nit，spec 里的「纯搬运」措辞）、
   F18（nit，注释差一级）不阻塞 finish，但 F16 会让 F4 的回归在发布闸门上失效，建议本轮顺手修。

**本轮改动**：只写本台账。变异用的 `plugin.js` 已还原并核对 sha256；`git diff --stat` 与本轮开始时
一致（12 文件 / 166 插入 / 80 删除），未改代码、spec 或任务工件。

**跟进任务 PRD 的两处小问题（不属本任务验收面，交跟进任务自己处理）**

- B 方案没有专条验收（AC 只写了 A 与 C 的分支），选 B 时验收清单是空的。
- Confirmed Facts 写「Go 侧 `addExtra` 只遍历内嵌技能」——仓库里没有 `addExtra`，实际是
  `skillsinstall.go:626-651` 的 extras 循环调 `InstallSkillExtra`（`skillslink.go:38`），
  删链侧对应 `RemoveSkillExtra`（:166）。名字写错会让实现者去找不存在的函数。

### Round 6 — 2026-11-12（主会话修复轮，非 fresh check）

按 Round 5 的 F15-F18：

- **F15 fixed（major）**：技能 description 与 When to use 收窄到命令面——删掉「用户说离开 / 无人值守」的自然语言触发承诺，改为「`/specrune-goal` 是今天唯一入口」，并说明原因（不在宿主发现根）与「缺口关闭前不得宣传自然语言触发」。正文 `req:` 仍为 0（原因用文字说，不引本仓库锚点）。**design.md:130 的契约第 1 条同步收窄。**
- **F16 fixed（minor）**：`Taskfile.yml:70` 补 `volatile-context.test.mjs`——它此前一直不在 `plugins:test` 清单里（既有缺口，本任务顺带修）。
- **F17 fixed（nit）**：`dsh-host.md` 的 provenance 块改为「锚点保留；只重写了三路径一条，其余逐字未动」。
- **F18 fixed（nit）**：测试注释「上两级」改「上三级」。

验证：`node --test plugins/dsh/test/` 50/50；`specs --check` 退 0；`go test ./internal/specrune/` 只剩两个 /private/var 环境失败。

**仍待用户追认（不阻塞技术实现，阻塞 finish）**：
1. F12 defer 到跟进任务 `11-12-dsh-plugin-skill-discovery`；
2. prd R8 从「自然语言可发现」改为「命令面可发现」。
两项都是规划变更，台账里没有用户同意的记录——按 specrune-review 规则，defer 一个 major 需要用户同意。

### 提交记录（2026-11-12 03:55）

`feat(dsh): /specrune-goal hands a SpecRune task to the host's goal driver` —— 13 文件改动 + `plugins/dsh/skills/specrune-goal/`、`.specrune/spec/dsh-host.md`、两个任务目录。工作树干净。

**未 finish、未归档**：等用户追认两处规划变更（F12 defer、R8 改写）。

### 为什么 block 而不是自行 finish

按 specrune-review 的规则，defer 一个 major 需要用户同意——这条防的是模型把 blocker 悄悄降级来蒙混过关。本例中 F12 已拆成独立任务、缺口写进 spec、交付物本身可用，不是悄悄忽略；但「R8 从自然语言可发现改为命令面可发现」确实缩小了本任务的验收面，属于用户该批的规划变更。

技术侧已全部完成并验证：插件测试 50/50、`specs --check` 退 0、Go 测试只剩两个环境固有失败、六轮台账 F1-F18 除 F12 外全部 terminal。

### 用户追认（2026-11-12 08:22）

用户回复「同意」，追认两处规划变更：

1. **F12 deferred** → 跟进任务 `11-12-dsh-plugin-skill-discovery`；
2. **prd R8 改写** → 「命令面可发现」，自然语言触发不在本任务范围。

追认后本任务无 open 的 blocker/major：F1-F11、F13-F18 全部 verified 或 fixed，F12 deferred 且有用户同意。可 finish。

### 后续修正（2026-11-16，PR#112 评审修复）

本台账 append-only，历史行不动，只在这里记后续口径：

- **F15 的「命令面唯一入口」已被取代**：`SKILL.md` 的「deliberately no slash command」保持不变；
  技能改由安装器建 `<home>/skills/<name>` → 中立目录的发现链接进入宿主发现根，`description`
  的触发词自然语言触发可达。F15 当时的收窄（「`/specrune-goal` 是今天唯一入口」）作废。
- **R8 再改回「自然语言可发现」**：`prd.md` 的 R8 现写「技能可被宿主发现根收录……不提供斜杠命令」，
  R1a 改为「不注册 `SPECRUNE_COMMANDS`」，D1/D2 同步，验收项已按事实勾选。
- **F12 的跟进物不在本 PR 范围**：`11-12-dsh-plugin-skill-discovery` 任务目录与
  `.specrune/spec/dsh-host.md` 都不在 PR#112 的分支上；本 PR 直接实现了发现链接（方案 A），
  该跟进物不再是缺口关闭的前提。
