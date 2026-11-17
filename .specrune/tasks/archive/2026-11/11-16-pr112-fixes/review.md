# Review ledger

> 任务：`11-16-pr112-fixes`（PR#112 修评审意见：打通技能可达链路）。
> 分支 `feat/dsh-specrune-goal`，HEAD `33205e9c`。账本 append-only，本文件由 check 子代理创建。

## Findings

### F1 · minor · .specrune/tasks/archive/2026-11/11-12-specrune-goal/design.md:10

Evidence: `11-12` 的 design.md 仍是「命令时代」：`:10` 表格行「命令注册 | `plugins/dsh/plugin.js` 的
`SPECRUNE_COMMANDS` 加一项 | 让 `/specrune-goal` 可用」；`:11` 把落点写成中立目录
`<home>/skills/specrune-goal/SKILL.md`（实际中立目录是 `<home>/specrune/skills/...`，`<home>/skills` 是发现链接）；
`:18-23` 数据流是「用户 /specrune-goal → 命令 handler → readSkillBody → skill-invocation 注入」；
`:30`「用户敲 `/specrune-goal` 后」；`:60`「`/specrune-goal` 是**命令**」；`:139`「`readSkillBody` 增加第一个查找位置，
插件目录优先」——本分支 `plugins/dsh/plugin.js:866` 的 `readSkillBody` 只读 `<root>/.agents/skills/<skill>/SKILL.md`，
无插件目录查找，且本 PR 决定不加命令。R3 只点了 prd.md/review.md，AC4 也只要求 prd/review，故不算未满足验收；
但同一归档任务的四件套现在自相矛盾（prd 说无命令，design 说命令），与阻断2 同类。
- R1 deferred: AC4 字面只覆盖 prd/review（R3 亦然）；修它属任务工件编辑，会让本轮变红。建议主会话在下一轮
  把 design.md 的命令表行/数据流/`:30`/`:139` 改成「无命令 + `<home>/skills` 发现链接」，或像 review.md 那样追加一段口径说明。
- R2 reopened: 主会话 inline 修复（见文末「Round 1 后的修复」）只覆盖了 evidence 的一部分——组件表、数据流、
  `:33` 与「人类确认轮」段后的「最终实现的简化」已改，但下列残留仍在（行号为当前文件）：
  1. `:11` 仍把「中立目录」写成 `<home>/skills/specrune-goal/SKILL.md`。中立目录是 `<home>/specrune`
     （`install.mjs:215` `neutralDir = join(home, "specrune")`），`<home>/skills` 只是发现链接；同文档
     `:34` 的链接目标 `../specrune/skills/<name>` 与 `:20` 的 `<中立目录>/skills/...` 都可证，故与同表 `:10` 自相矛盾。
  2. `:41` 动作序列表仍是「5 输出 objective 并等用户一句『开始』 → 6 立 goal」，与 `SKILL.md` 的
     「步骤 4 先 `create_goal`，步骤 5 仅在被拒时等确认」相反（`package.test.mjs` 新增用例名即「先建 goal、被拒才等确认」）。
  3. `:63` 仍断言「`/specrune-goal` 是**命令**」；`:71` 表格仍把「技能要求一次确认轮」标 ✅。新增段说的是「命令路径
     已放弃」，但这两处没加历史语境标注，与 `:75-78`「不再需要独立的命令确认轮」直接对读仍矛盾。
  4. `:147`「`readSkillBody` 增加第一个查找位置，**插件目录优先**」未实现：`plugins/dsh/plugin.js:866-867` 的
     `readSkillBody` 只读 `<root>/.agents/skills/<skill>/SKILL.md`，且 `install.mjs:295-296` 注释明说
     「没有斜杠命令，plugin.js 不读它」。同一口径也留在 `11-12/prd.md:49` 的 D3。
  结论：F1 未 terminal（仍 open），本轮 Candidate 因此不能绿。建议主会话把上述 4 点（含 prd D3）一次改齐后重跑 fresh 轮。
- R3 verified: 五处残留全部改到位（对照当前文件逐行核）：
  1. `:11` 中立目录 → `<home>/specrune/skills/specrune-goal/SKILL.md`，并注「`<home>/skills` 只是发现链接」；
  2. `:41-42` 动作序列 5/6 调换：5=立 goal + objective 打进回复（透明度，非授权闸门），6=仅被拒才等确认；
  3. `:63` 「`/specrune-goal` 是**命令**」→「**若走命令路径**」，并点明「这正是最终放弃命令…的原因」；
  4. `:71` 表格「技能要求一次确认轮」→「✅（**仅命令路径下**）…改用自然语言触发后这一轮不再需要（见下）」；
  5. `:147` 与 `11-12/prd.md:49`（D3）均改为「~~插件目录优先~~：**最终未实现**」。
  **全文残留排查**（这是 R2 红的原因，本轮专门做）：`grep -c '命令|slash|SPECRUNE_COMMANDS|readSkillBody|skill-invocation'`
  在 `11-12/design.md` 命中 20 行、`prd.md` 命中 11 行，逐行判定后分四类，无「命令时代」残留：
  历史/已标注（`design.md:10`「无 slash command」、`:26-28` 命令路径被放弃、`:33`「或历史上敲…」、
  `:63`「若走命令路径」、`:71`「仅命令路径下」、`:75-77`「无命令后」）、历史论证表（`:69`）、
  CLI 命令与通用词（`:39`/`:106`/`:177`/`:201-205`/`:82`/`:147`）、宿主 `/goal` 与备选方案
  （`:40`/`:42`/`:141`/`:224-226`）；`prd.md` 的 `:5`/`:15`/`:22`/`:29`/`:37`/`:48`/`:49`/`:51`
  全部显式声明「不加命令 / 不提供斜杠命令」，`:11`/`:14`/`:26` 是其他宿主事实与宿主命令。
  **与 `11-12/prd.md` 自洽**：R1a/R7/R8/D1/D2/D3 与验收 4 条口径一致；**与 `SKILL.md` 自洽**：
  动作 5/6 逐条对应 `SKILL.md:62-76` 步骤 4（`create_goal` + "Show the objective in your reply"）
  与步骤 5（"Only if `create_goal` is refused … paste it after `/goal `"）。terminal。

### F2 · minor · .specrune/spec/subagents.md:343

Evidence: 规范原文「技能只落共享根 `.agents/skills/`，项目内**不写** `.dsh/`」。本 PR 后 DSH 插件自带技能
落在中立目录 `<home>/specrune/skills/` 并在 `<home>/skills/<name>` 建发现链接，这句话对「插件自带技能」
已不成立（对 CLI 受管技能仍成立）。主线 `fix/panel-wizard-step-fn` 用 `.specrune/spec/dsh-host.md` 的
「与 subagents.md 那句…的分工」显式裁决过；该文件不在本 PR 分支（`git ls-tree feat/dsh-specrune-goal` 无此文件）。
`specs --check` 抓不到这类语义漂移。
- R1 deferred: check 角色不改 spec（specrune-review 约定）。建议主会话二选一：本 PR 里给 subagents.md 加一句
  「插件自带技能落中立目录并由 `<home>/skills` 链接进发现根」，或等主线 dsh-host.md 一并合入；不阻断本轮（行为正确）。

### F3 · minor · plugins/dsh/README.md:43

Evidence: README 的安装布局段仍写「中立目录…：宿主桥、定位链、面板跟随、locale、agents 与面板」（无 `skills/`），
卸载段只写「擦除 profile 受管块并删除中立目录」（无摘发现链接）。主线同文件已补三条（中立目录含 `skills/`、
`<DSH_HOME>/skills/<name>` 发现链接、卸载先摘链接再删中立目录）。本 PR 改了行为却没改 README。
- R1 deferred: AC/Requirements 未列 README；补两行即可，建议随 F1/F2 同一轮文档修正一起做。

### F4 · nit · plugins/dsh/src/install.mjs:1045

Evidence: `statusPayload` 的 `links` 只含 profile 的 `host`/`panel`（`profileLinkState`），不报发现链接。
端到端实测：`status` 文本列出 `skills/specrune-goal/SKILL.md: 正常`，但没有 `<home>/skills/specrune-goal` 这一行；
把链接删掉后 status 仍全绿。AC2 的「status 覆盖」由文件清单满足（`statusFiles` → `templateFiles()` 已含 skills），
且与主线实现同形，故只记 nit。
- R1 deferred: 与主线一致、非 AC 缺口；如要补，可在 `statusSummary` 加一行「技能发现链接: 存在/缺失」。

### F5 · nit · .specrune/tasks/11-16-pr112-fixes/design.md:29

Evidence: design.md `:29`/`:37` 与 install.mjs:957 的注释称「先摘链接再删中立目录，反序会留悬空链接」。
实测反序（先 `rmSync(neutralDir)` 再 `unlinkPluginSkills`）仍 47/47 通过——`unlinkPluginSkills` 用
`readlinkSync` 判归属，悬空链接也能读出目标，所以反序并不会留悬空。当前顺序正确、无害，只是理由说重了。
- R1 deferred: 措辞问题，不影响行为；可在下次碰该注释时改成「先摘链接让卸载语义更直观」。

### F6 · nit · plugins/dsh/specrune-dsh-host-0.1.0.tgz

Evidence: 工作区有未跟踪的 `npm pack` 产物（184,695 B，mtime 11-15 18:43，早于本任务），未进 `.gitignore`
（`git check-ignore` 未命中）。其 `package/package.json.files` 含 `cordis.patch.yml` 且不含 `skills` 的顺序
与主线 `fix/panel-wizard-step-fn` 一致、tgz 内还带 `package/cordis.patch.yml`，说明是主线打包残留，不是本任务的
`--dry-run` 产物（`--dry-run` 不写盘）。
- R1 deferred: 不在本任务 diff 内，且按「多会话地盘纪律」不顺手删他人产物；提交前 `git status` 注意别 `git add -A`。

### F7 · nit · Taskfile.yml:70

Evidence: R4/AC3 只要求把 `goal-host-contract.test.mjs` 加进 `plugins:test`；实际同一条命令还加了
`volatile-context.test.mjs`（该文件由更早的 `f7a88a31` 引入、此前不在发布闸门，属「重要3」同类缺口，5/5 通过）。
超出 R4 字面范围，但方向一致、无副作用。
- R1 deferred: 若主会话要求严格贴合 R4，可拆出单独说明或保留；不影响验收。

### F8 · nit · plugins/dsh/src/install.mjs:730

Evidence: dry-run 的链接计划用 `pluginSkillLinks(targets)` 全量渲染，而 `linkPluginSkills` 在
`<home>/skills/<name>` 已被用户目录/外来链接占用时只告警、不建链；因此计划里会列出实际不会创建的条目
（计划与结果不完全对应）。主线同形。
- R1 deferred: 只在冲突场景出现，dry-run 文案级问题。

### F9 · nit · .specrune/tasks/11-16-pr112-fixes/task.json:15

Evidence: 本任务 `task.json` 的 `branch` 写成 `fix/panel-wizard-clone-create-v2`，实际工作分支是
`feat/dsh-specrune-goal`（`git branch --show-current`）；父任务 `11-16-dsh-pr-review-fixes` 的 `branch` 为 `null`。
与 R6 修的 `11-15` task.json branch 漂移同类，但 R6/AC 字面只覆盖 `11-15`，故只记 nit。
- R2 open: 建议主会话提交前改 `"branch": "feat/dsh-specrune-goal"`（属任务工件编辑，本轮不做）。
- R3 verified: `task.json:15` 现为 `"branch": "feat/dsh-specrune-goal"`，与 `git branch --show-current` 一致。terminal。

### F10 · nit · .specrune/tasks/11-16-pr112-fixes/design.md:10

Evidence: 本任务 `design.md:10` 写「搬入 skills 落盘 + 发现链接（**7 个函数**及其调用点）」，
而 `implement.md:14` 写「**9 个** skills 函数」并逐一点名；`grep` 实际 9 个
（`skillTemplateFiles:315`、`pluginSkillLinks:757`、`hasMarkdown:777`、`normalizeLinkPath:797`、
`linkTargetsOurSkills:800`、`linkSkillOrWarn:816`、`linkPluginSkills:839`、`pruneStaleSkillLinks:875`、
`unlinkPluginSkills:921`）。Round 1 ledger 的「范围核对」段也记的是 9 个。任务工件内部数字不一致。
- R2 open: 建议 design.md 的 7 改为 9（或删掉数字只留函数名），nit 不阻断。
- R3 deferred（未修齐，同源残留仍在 prd）: `design.md:10` 现为「9 个函数及其调用点」，与
  `implement.md:14`（9 个并逐一点名）/`:54` 一致；实测本分支 9 个（`skillTemplateFiles:315`、
  `pluginSkillLinks:757`、`hasMarkdown:777`、`normalizeLinkPath:797`（`export const` 箭头函数）、
  `linkTargetsOurSkills:800`、`linkSkillOrWarn:816`、`linkPluginSkills:839`、`pruneStaleSkillLinks:875`、
  `unlinkPluginSkills:921`）。**但本任务 `prd.md:16`（「主线 1280 行有 7 个」）与 `:43`（「7 个函数 +
  `package.json` 的 `skills`」）仍是 7**；实测主线 `fix/panel-wizard-step-fn` 的 `install.mjs` 1280 行、
  skills 函数 9 个（`:321`/`:824`/`:844`/`:864`/`:867`/`:883`/`:906`/`:942`/`:988`）。同一问题（工件内
  数字不一致）未修齐，按 ledger 规则记在本 id 下，不开新 finding。
  理由（defer 而非继续修）：纯工件数字、不影响 7 条 AC 与任何行为；改工件会让本轮变红，且 round cap（3）已到。
  建议主会话顺手把 `prd.md:16`/`:43` 的「7 个」改「9 个」（或删数字只留函数名）。

### F11 · nit · .specrune/tasks/archive/2026-11/11-12-specrune-goal/design.md:130

Evidence: 「**第 6 步不写死"自己干"还是"派子代理"**——那由 `dispatch.mode` 与面包屑决定」。
动作序列表（`:35-43`）里「派发还是 inline 自己做」是**第 7 步**「之后每轮：只跟随面包屑」；
第 6 步现在是「被拒时等确认」，与该论断无关。HEAD 版（`:122`）当时第 6 步是「立 goal」，同样
不涉及派发，故是既有笔误；本轮 5/6 调换后错位更明显。属文档交叉引用错误，不是「命令时代」残留，
不影响 F1 的口径一致性。
- R3 deferred: nit 级；改它属工件编辑（会让本轮变红），且 cap 已到。建议把「第 6 步」改「第 7 步」。

### F12 · nit · .specrune/tasks/archive/2026-11/11-12-specrune-goal/design.md:29

Evidence: `:29` 与 `:30` 连续两个空行（F1 修复新增引用块后留下的格式残留，`awk` 实测「行 31 前有 2 个空行」）。
Markdown 渲染无影响，纯格式。
- R3 deferred: nit 级、无行为影响；可与 F10/F11 一并顺手清理。

## Rounds

### Round 1 — 2026-11-16

Diff: working tree vs HEAD（13 文件，+691/−23；`plugins/dsh/{package.json,src/install.mjs,test/install.test.mjs,test/package.test.mjs}`、
`Taskfile.yml`、`11-12` prd/review、`11-15` prd/implement/task.json、3 份 docs）
Reviewer: specrune-check（`check-pr112-r1`），fresh 首轮，无既有 ledger
Candidate: green
Verdict: green（主会话裁定。Round 1 fresh 复核：7 条 AC 全 ✅，无 blocker/major。端到端 install 实测证明技能真可达（文件落盘 + 相对链接 + 经链接可读正文 + uninstall 摘净）；从 DSH app.asar 核对 roots() 确有 join(dshHome,skills)，且本机运行中的 DSH 会话已出现 specrune-goal 技能。4 个变异全被抓。F2-F8 deferred。）
New: F1, F2, F3, F4, F5, F6, F7, F8
Verified: none（首轮）
Notes:

**AC 逐条（证据）**

1. `npm pack --dry-run`（`cd plugins/dsh`）产物含 `skills/specrune-goal/SKILL.md`（26.1 kB，总 22 文件）。✅
2. `install.mjs`（933→1174 行）有 9 个 skills 函数；`templateFiles()` 经 `skillTemplateFiles(read)` 收 `skills/`；
   `installExtra` 建链接 + 清悬空；`uninstallExtra` 先 `unlinkPluginSkills` 再删中立目录；`status` 经 `statusFiles`
   →`templateFiles()` 列出 `skills/specrune-goal/SKILL.md`。三路径齐。✅
3. `Taskfile.yml:70` 的 `plugins:test` 含 `goal-host-contract.test.mjs`（另加 volatile-context，见 F7）；YAML 可解析。✅
4. `11-12/prd.md` R1a/R7/R8/D1/D2 与「无命令 + 发现链接」一致，5 条验收全部 `[x]`；`.agents/skills/` 确无
   `specrune-goal`（`ls` 无此目录）。✅（design.md 残留见 F1）
5. `11-15` 三处对齐：`prd.md` AC7 改「440 行逐字节一致」且 `wc -l` = 440、`diff ~/.dsh/specrune/skills/...` 与
   插件源 IDENTICAL；`implement.md` 两条 `[x]`（task.json completed+归档；主线分支有
   `.specrune/sessions/20261114T104812-06a3.md`，`task: 11-15-goal-skill-gaps`）；`task.json` branch 已改本分支。✅
6. `docs/specrune-goal-e2e-report.md` Round 1 由「green（但报出 major F5）」改为「red（报出 major F5）」并给出
   「新 major 不得判 green」；3 份 docs 均加「本机路径不可复现」说明，且 3 份都确有 `/tmp/...`、`~/.dsh/sessions/...` 引用。✅
7. `npm --prefix plugins/dsh test` → tests 164 / pass 164 / fail 0 / skipped 0；`specs --check` 退出 0；
   `node --check`（install.mjs、install.test.mjs）通过；`go test ./internal/specrune/ -run TestSpecCheckGateIsGreen` ok。✅

**端到端 install（临时 HOME，非测试替身）**

`env HOME=$T SPECRUNE_BIN=<fake cli> PATH=<fake pnpm>:$PATH node plugins/dsh/bin/specrune-dsh.mjs install --home $T/dsh-home --profile work`：
退出 0，新增 16 文件；`$T/dsh-home/specrune/skills/specrune-goal/SKILL.md` 落盘（26102 B）；
`$T/dsh-home/skills/specrune-goal -> ../specrune/skills/specrune-goal`（相对链接），经链接可读正文；
`status --json` 报 `{"path":"skills/specrune-goal/SKILL.md","state":"ok"}`；`uninstall` 后链接已摘、中立目录已删、
无悬空链接。另：本机运行中的 DSH 会话技能目录里就有 `specrune-goal`（description 与插件正文一字不差），
而 `~/.dsh/skills/specrune-goal` 正是指向中立目录的链接——真实宿主确实通过该链接发现技能。

**宿主契约核对（从 DSH app.asar 抽出源码，非二手结论）**

- `@deepseek-ai/dsh-skill-filesystem` 的 `roots()` 含 `{ path: join(this.dshHome, 'skills'), source: 'user-dsh', rank: 400 }`，
  即 `<DSH_HOME>/skills` 确为发现根；`resolveDshHome` 与安装器 `resolveHome` 同为 `$DSH_HOME` / `~/.dsh`。
- 枚举对符号链接 `stat()` 跟随（`nodeEntryKind`），所以链接目录能被当作技能目录；frontmatter 由 `yaml` 解析，
  当前 SKILL.md 实测解析出 `name=specrune-goal`、description 238 字且含「无人值守」。

**测试强度（变异验证，不写仓）**

在仓库内临时副本上做 4 个变异：① `files` 去掉 `skills` → package.test 红；② 删掉 `installExtra` 的
`linkPluginSkills` 调用 → install.test 11 条红；③ `templateFiles` 去掉 `skillTemplateFiles` → 多条红；
④ `uninstallExtra` 去掉 `unlinkPluginSkills` → 3 条红。可见新测试锁的是「链接存在且可读正文/卸载摘净」，
不只是「文件存在」。

**范围核对**

diff 未带入组合包登记（`selectBundle`/`deselectBundle` 不存在；`mergeOwnedConfig`、`cordis.patch.yml` 为 HEAD
既有，非本次新增）；`package.json.files` 未加 `cordis.patch.yml`；9 个 skills 函数与调用点与主线
`fix/panel-wizard-step-fn` 逐字一致（逐函数 diff 均 SAME）；无调试输出、无 CRLF、`git diff --check` 干净。

**已知取舍**

- 本轮只写本 ledger，未改任何代码/工件 → 满足 fresh green 条件；F1–F8 全部 `deferred`，无 open/fixed。
- 未在真机 Windows 上跑 junction 分支（仓库 CI 只有 ubuntu；主线同样未跑），`normalizeLinkPath` 只有 POSIX 上
  喂 Windows 形态字符串的用例，大小写归一分支在本机不可达。

## Round 1 后的修复（主会话 inline）

- **F1 fixed（minor）**：`11-12/design.md` 仍是命令时代，与 prd 的「无命令」矛盾。改三处：
  1. 组件表「命令注册 / `SPECRUNE_COMMANDS`」→「发现链接 / `<DSH_HOME>/skills/<name>` symlink」；
  2. 数据流从「用户 /specrune-goal → plugin.js 命令 handler → skill-invocation 注入」改成
     「用户自然语言 → 宿主 skill-filesystem 扫 <DSH_HOME>/skills → 经发现链接读正文」，
     并加一段说明「命令路径为何被放弃」；
  3. 「人类确认轮」段后补「最终实现的简化」——自然语言触发时用户那句本身就是人类轮，
     `create_goal` 可同 turn 直接调，不再需要独立确认轮；`:33` 措辞同步。
  验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 164/164。需 Round 2 fresh 复核。
- F2（subagents.md「技能只落共享根」对插件自带技能已不成立）、F3（README 未补 skills 布局）
  及其余 nit：deferred——F2 是 spec 漂移、改动面在主线 dsh-host.md，超出本 PR。

### Round 2 — 2026-11-16（fresh）

Diff: 相对 Round 1 起点新增 `.specrune/tasks/archive/2026-11/11-12-specrune-goal/design.md`
（F1 修复，+16/−8）与 `.specrune/tasks/11-16-pr112-fixes/implement.md`（新增任务工件，56 行）；
其余 12 文件与 Round 1 相同（`git diff HEAD --stat`：14 文件 +707/−31）。HEAD 已从 `33205e9c`
前进到 `da274feb`（pr110/pr111 任务归档收敛，内容不在本任务 diff）。
Reviewer: specrune-check（`check-pr112-r2`），fresh 第二轮，从 ledger 起查
Candidate: red
New: F9, F10
Verified: none（F1 reopened，见上）

Notes:

**F1 修复复核（本轮重点）**

- 已修：`:10` 组件表改为「发现链接」；`:17-24` 数据流改为「自然语言 → 宿主发现根 → 经链接读正文」；
  `:26-28` 新增「命令路径为何被放弃」；`:33` 改为「用户说一句自然语言（或历史上敲…）」；
  `:75-78` 新增「最终实现的简化」。这些与 `11-12/prd.md` 的「无命令 + 发现链接」（R1a/R8/D1/D2）一致。
- 未修：F1 evidence 里的 `:11`（中立目录路径）、`:147`（readSkillBody 插件目录优先）原样保留；
  另本轮新发现 `:41`（仍「等用户一句开始」才立 goal）与 `:63`/`:71`（仍把命令当存在、确认轮标 ✅）。
  均记入 F1 的 `R2 reopened`。
- 技术论断成立（对照 `plugins/dsh/skills/specrune-goal/SKILL.md`）：
  - 「命令注入 source 是 `skill-invocation`，`create_goal` 需要人类轮，同 turn 必被拒」——
    SKILL.md:22-25 原文一致（"a command injects its body as `skill-invocation`"）。
  - 「自然语言那句本身就是人类轮，`create_goal` 可同 turn 调」——SKILL.md:67-69
    （"The user's request *is* the authorization … their sentence is one"）一致。
  - 「objective 打在回复里是透明度、不是授权闸门」——SKILL.md:68-69 只要求 "Show the objective in
    your reply so they can see what you committed to"，无「等确认」字样；步骤 5 仅在被拒时才要用户粘贴。
  - 「不再需要独立的命令确认轮」——`package.test.mjs` 新增用例「先建 goal、被拒才等确认，且不教用户敲命令」
    锁住（断言 `Only if \`create_goal\` is refused`、不含 "Print the objective and wait"）。
  - 因此论断本身无误；矛盾只在 design.md 未同步改的段落（F1）。

**AC 逐条（本轮实跑/抽查）**

1. `npm pack --dry-run`（plugins/dsh）产物 22 files，含 `skills/specrune-goal/SKILL.md`（26.1 kB，
   包 180.0 kB）。✅
2. 三路径齐：`skillTemplateFiles`（install.mjs:315）经 `templateFiles`（:334）落盘；`statusFiles`（:1017）
   用 `templateFiles` 并集；install/uninstall 走 `linkPluginSkills`/`pruneStaleSkillLinks`/`unlinkPluginSkills`
   （:757-961）。`install.mjs:295-296` 注释「没有斜杠命令，plugin.js 不读它」与实现一致。✅
3. `Taskfile.yml` 的 `plugins:test` 含 `goal-host-contract.test.mjs`（另含 volatile-context，见 F7）。✅
4. `11-12/prd.md` R1a/R7/R8/D1/D2 与「无命令」一致、5 条验收 `[x]`；`review.md` 末尾追加了
   「后续修正（2026-11-16）」段。✅（design.md 残留见 F1；prd D3 同源见 F1.4）
5. `11-15` 三处：AC7「440 行逐字节一致」、implement.md 两条 `[x]`、task.json branch =
   `feat/dsh-specrune-goal`。✅
6. `docs/specrune-goal-e2e-report.md:54` Round 1 已改「red（报出 major F5）」；3 份 docs 的
   「本机路径不可复现」说明仍在。✅
7. `npm --prefix plugins/dsh test` → tests 164 / pass 164 / fail 0（duration 33.4 s）；`specs --check`
   退 0；`node --check plugins/dsh/src/install.mjs` 退 0；`go test ./internal/specrune/
   -run TestSpecCheckGateIsGreen -count=1` → ok（0.548 s）；`git diff --check` 干净。✅

**范围与强度**

- 本轮只写本 ledger，未改代码/spec/工件 → 若 finding 全 terminal 可判绿；F1 仍 open，故 Candidate: red。
- 新增 `implement.md` 内容与实测一致：基线 149、164 总数、install.mjs 1174 行、install.test +14 条、
  package.test +1 条（+files 断言 + 技能正文闸门）、9 个 skills 函数；仅「收尾」4 项未勾（合理）。
- F2/F3（deferred）本轮复核仍成立：`subagents.md:343`「技能只落共享根 `.agents/skills/`」未改；
  `plugins/dsh/README.md:5` 中立目录布局仍无 `skills/`、:65 卸载段未提摘发现链接。F4-F8 保持 deferred。

**给主会话的下一步建议**

1. 修 F1 剩余 4 点（`11-12/design.md` 的 `:11`、`:41`、`:63`+`:71`、`:147`）并同步 `11-12/prd.md:49` D3；
2. 顺手改 F9（本任务 task.json branch）与 F10（design.md 7→9）；
3. 再跑一轮 fresh check 验证（F1 需 terminal）。上述都是文档级机械改动，不涉及代码行为。

## Round 2 后的修复（主会话 inline，按 Round 2 建议一次改齐）

- **F1 reopened → fixed（第二轮修）**：Round 2 指出上一轮只改了方向、残留未同步的段落。一次改齐：
  1. `design.md:11` 中立目录路径 `<home>/skills/...` → `<home>/specrune/skills/...`（`<home>/skills` 只是发现链接）；
  2. `design.md:41` 动作序列 5/6 调换语义：5=立 goal 并把 objective 打进回复（透明度非闸门）、
     6=仅被拒时才要用户粘贴到 `/goal `；
  3. `design.md:63` 「`/specrune-goal` 是**命令**」→「**若走命令路径**」，并点明这正是放弃命令的原因；
  4. `design.md:71` 表格「技能要求一次确认轮」标 ✅ → 「✅（**仅命令路径下**）…改用自然语言触发后不再需要」；
  5. `design.md:147` + `prd.md:49`（D3）`readSkillBody` 插件优先 → 标注「**最终未实现**」，
     理由：命令路径已放弃，`plugin.js` 不读插件技能。
- **F9 fixed（nit）**：`11-16-pr112-fixes/task.json` 的 branch 从 `fix/panel-wizard-clone-create-v2`
  改为 `feat/dsh-specrune-goal`。
- **F10 fixed（nit）**：`11-16-pr112-fixes/design.md:10` 的「7 个函数」→「9 个函数」（与实际一致）。
- 验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 164/164。需 Round 3 fresh 复核。

### Round 3 — 2026-11-16（fresh，round cap 最后一轮）

Diff: working tree vs HEAD（14 文件，+716/−38；HEAD 仍 `da274feb`）。相对 Round 2 只多出三处文档改动：
`11-12/design.md`（F1 第二次修，38 行变化）、`11-16-pr112-fixes/task.json`（F9）、
`11-16-pr112-fixes/design.md`（F10）；代码/测试/Taskfile/docs 部分与 Round 2 逐字节相同。
Reviewer: specrune-check（`check-pr112-r3`），fresh 第三轮，从 ledger 起查（先验旧、再找新）
Candidate: green
New: F11, F12
Verified: F1, F9

Notes:

**F1 复核（本轮重点，独立验证不采信自述）**

主会话自述的 F1 五处 + F9 全部对照当前文件逐条核实通过（见 F1/F9 的 `R3 verified`）；
F10 的 `design.md` 一处已改，但 `prd.md` 两处「7 个」残留（见 F10）。
本轮额外做了 R2 判红时缺的那一步——**全文残留排查**，而不只看点名的行：
`grep -c '命令\|slash\|SPECRUNE_COMMANDS\|readSkillBody\|skill-invocation'` 在 `11-12/design.md`
命中 20 行、`prd.md` 命中 11 行，逐行判定后没有一处仍把「命令」当成**现行**机制：
历史说明段都带「历史上/最终未实现/无命令后/仅命令路径下」限定，其余是 CLI 命令、宿主 `/goal`
或备选方案。与 `11-12/prd.md`（R1a/R7/R8/D1/D2/D3 + 验收 4 条）和 `SKILL.md:62-76` 步骤 4/5 三方自洽。
→ F1 terminal。

**AC 逐条（本轮实跑）**

1. `cd plugins/dsh && npm pack --dry-run` → `total files: 22`，含 `skills/specrune-goal/SKILL.md`（26.1 kB），
   package size 180.0 kB、unpacked 543.4 kB。✅
2. `install.mjs` 1174 行、9 个 skills 函数（8 个 `function` + `export const normalizeLinkPath:797`）：
   落盘 `skillTemplateFiles:315` 经 `templateFiles:334`（调用点 `:351`）；install 建链+清悬空 `:727-728`；
   uninstall 摘链 `:958`（在 `rmSync(neutralDir)` 之前）；status 经 `statusFiles:1017` 并集 `templateFiles`。
   三路径齐。✅
3. `Taskfile.yml:72` 的 `plugins:test` 含 `goal-host-contract.test.mjs`（另含 volatile-context，见 F7）。✅
4. `11-12/prd.md` 5 条验收全 `[x]`、R1a/R7/R8/D1/D2/D3 与「无命令 + 发现链接」一致；
   `11-12/review.md` 末尾「后续修正（2026-11-16，PR#112 评审修复）」段在位（13 行，含 F15 作废、
   R8 再改回自然语言、F12 跟进物不在本 PR）。✅（design.md 见 F1 已 terminal）
5. `11-15`：`prd.md:53` 写「440 行逐字节一致」，实测 `wc -l` = 440（插件源与 `~/.dsh/specrune/` 运行时副本同）；
   `implement.md` 收尾三条 `[x]`；`task.json:15` branch = `feat/dsh-specrune-goal`。✅
6. `docs/specrune-goal-e2e-report.md:54` 为「red（报出 major F5）」；3 份 docs 都有「本机路径不可复现，
   不作为验收证据」说明（`:8`/`:8`/`:7`）。✅
7. `npm --prefix plugins/dsh test` → **tests 164 / pass 164 / fail 0 / skipped 0**（33.5 s）；
   `specrune specs --check` 退 0（55 文件 / 738.8 KB / 11580 行，无悬空引用）；
   `node --check plugins/dsh/src/install.mjs` 退 0；
   `cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1` → ok（0.49 s）；
   `git diff HEAD --check` 干净、diff 无 CR。✅

**旧 finding 复核**

- F2/F3（minor，deferred）：仍成立——`subagents.md:343`「技能只落共享根 `.agents/skills/`」未改；
  `plugins/dsh/README.md:5` 中立目录布局仍无 `skills/`、`:65` 卸载段未提摘发现链接。维持 deferred。
- F4/F5/F6/F7/F8（nit，deferred）：逐条抽查仍成立——`statusFiles` 不报发现链接状态；
  `install.mjs:957` 注释仍写「反序会留悬空链接」；`plugins/dsh/specrune-dsh-host-0.1.0.tgz`
  仍是未跟踪产物（mtime 11-15 18:43，未被 ignore）；`plugins:test` 仍多带 volatile-context；
  dry-run 链接计划仍全量渲染。维持 deferred。
- F9：本轮 verified。
- F10（nit）：design.md:10 已改 9，但**同一问题在 `prd.md:16`/`:43` 仍有「7 个」**（实测主线与本分支
  都是 9 个）。按 ledger「同一问题引原 id」规则记在 F10 下，状态 **deferred**（纯工件数字、不影响 AC；
  改工件会让本轮变红且 cap 已到）。

**新 finding（均 nit，deferred）**

F11：`11-12/design.md:130`「第 6 步不写死自己干还是派子代理」交叉引用错位，应为第 7 步（既有笔误）。
F12：`11-12/design.md:29-30` 双空行（F1 修复的格式残留）。

**Candidate 判定与 cap 说明**

- 本轮只写本 ledger，未改任何代码/spec/任务工件/模板 → fresh green 条件 1、2 满足。
- 无新 blocker/major；F1/F9 verified，F2-F8 + F10-F12 全 deferred → 条件 3、4 满足。
- **Candidate: green**。round cap（3）已到；F10 的 prd 两处 + F11 + F12 都是纯文档 nit（数字/交叉引用/空行），
Verdict: green（主会话裁定。Round 3 fresh 复核：F1 verified（5 处全改到位，全文 20 行命令相关逐行判定无现行机制残留）、F9 verified，7 条 AC 全 ✅。F2-F8/F10-F12 deferred。164 tests 全绿、pack 含 skills、specs --check 通过、Go 闸门 ok。）
  不影响 7 条 AC 与任何行为，**可 defer 判绿**，不必再开第 4 轮。若主会话坚持一次改齐，
  改 `prd.md:16`/`:43`、`11-12/design.md:130`、`:29-30` 三处后需用户同意延长一轮做 fresh 验证。
- 提醒：主会话提交时注意工作区仍有他人产物 `plugins/dsh/specrune-dsh-host-0.1.0.tgz`（F6），
  别 `git add -A`。

## Round 3 后的 inline 修复（主会话，`inline: weaker freshness`）

Round 3 判 green 但留了三处纯文档 nit，一次改齐（未开第 4 轮，round cap 已用完）：
- **F10 残留 fixed**：`11-16-pr112-fixes/prd.md:16`/`:43` 的「7 个（函数）」→「9 个」（实测 9 个）。
- **F11 fixed（nit）**：`11-12/design.md` 的「**第 6 步**不写死自己干还是派子代理」→「**第 7 步**」
  ——5/6 语义调换后派发确实成了第 7 步。
- **F12 fixed（nit）**：`11-12/design.md` 一处三连换行（双空行）压成一个空行。
验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 164/164、`npm pack` 仍含
`skills/specrune-goal/SKILL.md`（22 files）。
