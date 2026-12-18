# Review ledger

## Findings

### F1 · blocker · README.md:115
Evidence: 验收标准 5 要求「仓库文档与 CLI 帮助不再指导用户用 `npx specrune-dsh-host install` 管理 DSH」。仓库根 `README.md:115` 仍写「DSH 装好后直接跑 `npx specrune-dsh-host install`（只有 global）」；`README.md:88` 仍写「面板随 `specrune-dsh install` 一起装配到 `<DSH_HOME>/specrune/`」；`README.md:84` 仍说「首选的安装命令是 `npx <npm 包> install`」。`plugins/dsh/panel/README.md:15-16` 仍有 `npx specrune-dsh-host install`（另见 :21-22、:26-30、:35-36、:44 的 npm i -g / pnpm link / 中立目录 / 宿主管理 npx 说明）。两个文件都不在 `git status --porcelain` / `git diff` 中（本轮未改）。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: 已按新契约改两个 README —— 根 README.md :84/:88/:115 改为 DSH 走 Plugins 页（或 `dsh plugin --profile <profile> add specrune-dsh-host`）、面板与宿主桥同包；plugins/dsh/panel/README.md 全篇重写（并入主包、state 目录、旧中立目录已废）。
- Proof: 修前 README.md:115 仍写 `npx specrune-dsh-host install`；修后 grep `npx specrune-dsh-host install` 在两个 README 0 命中，改见 README.md:84/88/115 与 panel/README.md「安装」节。

### F2 · major · .specrune/spec/npm/npm-distribution.md:230
Evidence: PRD R8 明列「更新 … 相关 `.specrune/spec`」；本轮 `git status --porcelain` 没有任何 `.specrune/spec` 文件改动（.specrune 下只有 task 目录）。规范与新实现直接冲突：`npm-distribution.md:230` 把「插件包声明 `dependencies.specrune`」列为反模式（新 stage 对 specrune-dsh-host 必写该依赖），`:20-25` 仍说五包都 `copySharedLib()`、`:47-49` 与 `:202-205` 仍写 DSH 的 `specrune-install.json` cliPath 定位链；`upgrade-contract.md:71` 仍写「DSH 面板的宿主管理 `status`/`install`/`uninstall`」经 npx，`:99-103` 白名单仍含 `dsh → specrune-dsh-host`；`plugins/dsh-panel-state.md:133-167` 仍按旧中立目录 `~/.dsh/specrune/panel/lib/` 部署（`:150` 的 `install --force`、`:153` 的 `npx specrune-dsh-host@<版本> install`）；`subagents.md:138-139`、`guides/platform-registry.md:50,76-78` 同。相关 spec 未更新，R8 部分未完成。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: 已更新 5 个 spec 文件：npm/npm-distribution.md、upgrade-contract.md、plugins/dsh-panel-state.md（§panel-deploy-to-runtime 段重写）、subagents.md（DSH 宿主接入/派发契约）、guides/platform-registry.md。
- Proof: 修前 `git status --porcelain .specrune/spec` 为空；修后 5 个 spec 文件 modified（npm-distribution 4 处、upgrade-contract 3 处、dsh-panel-state 1 段、subagents 2 段、platform-registry 4 处），不再有 dependencies.specrune 反模式/老 cliPath/npx 安装器字样。

### F3 · major · plugins/dsh/test/package.test.mjs:315
Evidence: D2/R5 的 `subagent/start` 角色正文注入（`plugins/dsh/plugin.js:817-843`：监听事件 → `inner.agents.get(id)` → `agent.ctx.systemPrompt.section({name: ROLE_SECTION, ...})`）没有行为级测试。`package.test.mjs:315-317` 只是三条源码正则（subagent/start、ROLE_SECTION、DEPLOYMENT_PERSONA_PREFIX）；`:325-406` 的假 ctx apply 测试里 `on: () => () => {}`（:341、:352）把事件吞掉，从未调用监听器，也未断言 `systemPrompt.section` 收到 `specrune:role` 与正文。design §7 第 1 条同样把「是否进入子代理首轮」列为未验证。新增行为只有形状断言 → 逻辑无真实测试（弱测试）。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: plugins/dsh/test/package.test.mjs 新增「subagent/start 行为：按 provider 在子代理自己的 ctx 注册 specrune:role section」：假 ctx apply 捕获 subagent/start 监听器后调用（fake agent ctx + systemPrompt.section 桩），断言 section.name=`specrune:role`、order=42=getSectionOrder("DEPLOYMENT_PERSONA_PREFIX") 的返回值、text 含 implement 正文与 specrune-before-dev；check 用 check 正文；非 specrune-* provider 不注入；插件 cleanup 会调用 section 的 disposer。
- Proof: 该测试走：监听器从未被调用/没注册 section/section name、order、text 不对都会 fail。修前 package.test 只有源码正则（无行为级断言）；修后 node plugins/dsh/test/package.test.mjs 通过（含此用例）。

### F4 · minor · plugins/dsh/bin/specrune-dsh.mjs:99
Evidence: design §4 承诺「profile 里的 `specrune-panel` link 依赖成为孤儿，README 与 `specrune-dsh cleanup` 输出提示移除（`dsh plugin --profile <p> remove specrune-panel` 或 `pnpm remove`）」。`specrune-dsh cleanup`（bin/specrune-dsh.mjs:83-101）只打印「已隔离 N 项到 …」与「确认不再需要后，可整体删除该备份目录。」，全文没有 `specrune-panel` 字样（只有 README 有该提示）。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: plugins/dsh/bin/specrune-dsh.mjs 的 cleanup 在 dry-run 与 moved 分支输出 panelOrphanHint（`dsh plugin --profile <profile> remove specrune-panel`（或 pnpm remove））；package.test 的 bin main 用例断言输出含 specrune-panel、dsh plugin --profile。

### F5 · minor · core/internal/cli/cli.go:241
Evidence: 改动把 `<adapter> 是宿主适配器（opencode/pi/claude/codex）`（cli.go:241）与 `适配器取 opencode / pi / claude / codex`（misc.go:307）里的 dsh 删掉，但 `specrune skills install --adapter dsh` 仍是有效命令：`.specrune/spec/skills-commands.md:22` 的 `--adapter` 取值含 `dsh`，`core/internal/cli/skills_test.go:281` 也以 `--adapter dsh` 断言（project 纠正为 global）。帮助文案少列了一个仍然合法的 adapter。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: core/internal/cli/cli.go:241 改回 `<adapter> 是宿主适配器（opencode/pi/claude/codex/dsh），不是 OS` 并加注「（skills --adapter 五个都收；npx 宿主安装器只有前四个）」；core/internal/cli/misc.go:307 的「适配器取 opencode / pi / claude / codex」补回 `/ dsh` + 同注。

### F6 · minor · plugins/dsh/test/package.test.mjs:490
Evidence: 新增的 `bin/specrune-dsh.mjs` 的 `cleanup` / `status` / `--version`（128 行）没有测试：仓库里唯一提到它的是 package.test.mjs:21 对 `pkg.bin` 的字符串断言（`git grep specrune-dsh.mjs plugins/dsh/test` 只有这一行），无一条用例调用 `main`。同批新增的 apply→quarantineLegacy 调用路径也只有 quarantineLegacy 的直调单测（:490-533），apply 的假 ctx 测试没有造旧安装断言它真的被隔离。core 行为的新增入口缺回归。
- R1 open: 2026-12-18 Round 1 报出（新）。
- fix: plugins/dsh/test/package.test.mjs 新增 3 个行为测试：bin/specrune-dsh.mjs 的 main（--version/status/cleanup --dry-run/cleanup/未知命令）、apply→quarantineLegacy（假 ctx apply 后 backup-* 存在、state 原地）、subagent/start 行为；fake ctx 的 effect/inject 收集了回调。

## Rounds

### Round 1 — 2026-12-18
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5, F6
Verified: none

本轮为首次 round（review.md 原不存在）。核过（依据：PRD Acceptance Criteria 5 条、8 份 check.jsonl spec、implement.md、design.md）：
- AC1 部分有据：lead 报告干净 profile `dsh plugin --profile <tmp> add <tgz>` 成功、`--dump-config` 5 行、web HTML 含 `specrune-dsh-host` client 条目、`/specrune/{projects,ui-state,hosts}` 200；插件页标题/描述/图标与 5 个组件实际加载、面板路由 UI 渲染未实际看过 → unverified。
- AC2：未验证（未见本轮运行证据：真实注入、`specrune-goal` 出现在技能目录、三角色 provider 注册并跑通一个角色工具）。
- AC3：实现/单测有据——`plugins/dsh/test/package.test.mjs:185-276` 覆盖 locate 的依赖树三布局与顺序，`:475-534` 覆盖 state-dir 与 quarantineLegacy（dry-run/幂等/state 原地），`:304-323` 覆盖 provider 形状；升级/重装后状态保留、首次激活的真实隔离端到端 → unverified。
- AC4：unverified（无第二构建更新、禁用/卸载端到端证据）。
- AC5：本轮实测 `node npm/stage.test.mjs` 16 pass / 1 skip；`node plugins/dsh/test/package.test.mjs` 19/19；WSL `node --test plugins/dsh/panel/test/*.test.mjs plugins/dsh/test/*.test.mjs` 162 tests / 159 pass / 0 fail / 3 skipped；`go test ./internal/cli -run 'TestAutoUpdate|TestInitHelp|TestUpgradeNpmChannel|TestNpxInstallCommandShape|TestPluginPackagesMatchPluginManifests' -count=1` exit 0；`go build ./...` exit 0；`task lint` exit 0（0 issues）；`npm pack --dry-run --json` 27 个文件含 state-dir.mjs/quarantine.mjs/panel/lib/*/locale/icon/skills。`task pr` 未跑 → unverified；文档部分 **未满足 → F1**；市场条目 `plugins/dsh/market-entry.yml` 的 slug/url/category/单行 description.en 已对过形态，无 CI 实际校验 → unverified。

总结：本轮新报 6 条（1 blocker、2 major、3 minor），全部 open，无已终态 finding，Candidate: red。

### Round 2 — 2026-12-18

Diff: working tree vs HEAD（相对 HEAD 0ebdee73 的全部未提交改动；本轮只 append 本块，未改代码/spec/task 文档）
Reviewer: specrune-check
Candidate: red
Verified: F1, F2, F3, F4, F5, F6
New: F7 (blocker), F8 (minor), F9 (minor), F10 (nit), F11 (minor)

旧 finding 本轮状态（逐条）：

- F1 R2 verified: 读 `git diff README.md`：:84 加 DSH 例外（Plugins 页或 `dsh plugin --profile <profile> add specrune-dsh-host`，不走 npx 安装器）、:88 面板改为同包 `./panel` + `./client` 随组合包安装、:115 改 DSH Plugins 页/`dsh plugin ... add`。`plugins/dsh/panel/README.md` 全篇重写（安装节 :13-17 只写 Plugins 页 / `dsh plugin add`；并写明状态目录与旧中立目录搬迁）。`Select-String` 在 root README、plugins/dsh/README.md、panel/README.md 无 `npx specrune-dsh-host install` / `specrune-dsh install` / `pnpm link` 命中；`core/internal/cli/help_contract_test.go:152` 也断言 init help 不含该串，`go test ./internal/cli` 通过。AC5 的文档一半已满足（残留措辞另见 F8/F9，不影响本条）。
- F2 R2 verified: `git diff .specrune/spec` 的 5 个文件都有实质更新：npm-distribution 去掉 dsh 依赖反模式、改成精确版本 `dependencies.specrune` + 自身依赖树定位顺序（:26-28/:40-54/:207-215/:236-241）；upgrade-contract dsh 从 npx 表格与白名单移出并写自管（:71/:76-78/:99-104/:126-129）；dsh-panel-state `#panel-deploy-to-runtime` 重写为 profile 的 `node_modules/specrune-dsh-host` + `./panel`/`./client` 导出，删中立目录副本/install --force/npx 部署（:131-149）；subagents.md DSH 范围与派发契约改为标准组合包/continuable provider/`subagent/start`（:138-146/:169-186）；platform-registry.md dsh 移出 npx 白名单与安装器清单（:15-26/:43-54/:75-83）。F2 证据行覆盖的问题已解决（头部残句另见 F8）。
- F3 R2 verified: 读 `plugins/dsh/test/package.test.mjs:537-637`：假 ctx 的 `subagent/start` 监听器被真实调用，断言 `section.name === "specrune:role"`、`order === 42`（fake `getSectionOrder("DEPLOYMENT_PERSONA_PREFIX")` 的返回值）、implement 正文含 `specrune-before-dev` 与 `Implement Agent`、check 正文含 `specrune-review` 且不含 `Implement Agent`、非 specrune provider 0 section、cleanup 后 section 的 disposer 被调用 1 次。对照 `plugins/dsh/plugin.js:776-859` 的实现（三个 provider、`roleOfProvider`/`roleText`/`readAgentBody`、`agent.ctx.effect(... systemPrompt.section ...)`、`roleSections` 集合）一致。该测试在 `node plugins/dsh/test/package.test.mjs` 中通过（22/22）。
- F4 R2 verified: `plugins/dsh/bin/specrune-dsh.mjs:88-92` 的 `panelOrphanHint`（`dsh plugin --profile <profile> remove specrune-panel（或 pnpm remove）`）在 `dry-run` (:102) 与 `moved` (:107) 分支都输出；`package.test.mjs:673/:680-681` 断言含 `specrune-panel` 与 `dsh plugin --profile`，测试通过。`none` 分支无可移除的旧安装，不输出合理。
- F5 R2 verified: `core/internal/cli/cli.go:241-242` 与 `core/internal/cli/misc.go` initHelp 均补回 `dsh` 到 adapter 列表并注明「skills --adapter 五个都收；npx 宿主安装器只有前四个 / DSH 走 Plugins 页」；`help_contract_test.go` 改为遍历 `pluginInstallerPackageNames()` 并断言 init help 不含 `npx specrune-dsh-host install`。`go test ./internal/cli -count=1` ok（264.596s）。
- F6 R2 verified: `package.test.mjs:639-691` 调 `main` 覆盖 `--version`/`status`/空 `cleanup`/`cleanup --dry-run`/真 `cleanup`/未知命令 exit 2，并断言旧代码被搬、state 原地；`:693-724` 用假 ctx `apply` 后断言生成 `backup-*`、旧 `plugin.js` 移走、`state/active-repo` 保留；`:537-637` 覆盖 subagent/start。三处在 `node plugins/dsh/test/package.test.mjs` 22/22 通过。

New findings（本轮新报）：

#### F7 · blocker · plugins/dsh/panel/test/hosts.test.mjs:400-401
Evidence: `ui-state 落服务端文件` 测试的收尾 `const home = process.env.DSH_HOME || join(homedir(), ".dsh"); rmSync(join(home, "specrune", "state"), { recursive: true, force: true });` 用真实用户 home/DSH_HOME，且该测试前面的 `boot({...process.env, PATH})` 是**进程内** import `panel/lib/index.js`（`boot` 在 :84 动态 import）。改后的 `state-dir.mjs` 让 `writeUiState()` 写 `<DSH_HOME | ~/.dsh>/specrune/state/ui-state.json`（跨案：`plugins/dsh/panel/lib/index.js` 的 `writeUiState` → `uiStateFile()`），测试既不把 DSH_HOME 指到临时目录，收尾还 `rmSync(..., {recursive:true,force:true})` 整个 state 目录。复现（WSL，env -i）：`mkdir -p /tmp/fakehome-r2/.dsh/specrune/state && echo keep > /tmp/fakehome-r2/.dsh/specrune/state/sentinel`；`env -i HOME=/tmp/fakehome-r2 PATH=... node --test plugins/dsh/panel/test/hosts.test.mjs` → pass 19 fail 0 exit 0，随后 `ls` 该 state 目录：`No such file or directory`（sentinel 整个目录被删）。本轮 WSL 全量测试后 `~/.dsh/specrune` 为空、mtime 16:13 也与此吻合。违反 AC3「不删除任何用户文件」/ R6「状态不得丢」与 review checklist 的 data loss（测试套件会清掉真实的 active-repo 与 ui-state.json，并把测试 key 写进真实 ui-state）。修法：该用例先把 `process.env.DSH_HOME` 指到 `mkdtempSync` 假 home（finally 恢复），只在临时目录断言/清理，绝不对真实 home 做递归 rm。
- R2 open: 2026-12-18 Round 2 新报（blocker，data loss，须修）。

#### F8 · minor · .specrune/spec/npm/npm-distribution.md:5-11
Evidence: 文件头 blockquote 仍写「宿主插件是另一组独立包：… `specrune-dsh-host` … **各自带运行时 glue 与安装器**；CLI … 升级链只是经 npx 取用安装器，宿主文件由安装器落」以及「面板 `specrune-panel` 是 `specrune-dsh-host` 内的嵌套目录」。与同一文件已更新的正文（:26-28 dsh 无安装器、:51-54 依赖树 CLI、:236-241）以及实现（package.json exports `./panel`、无 panel/package.json、无 src/install.mjs、CLI 自管 dsh）矛盾。属 F2 同一 spec 文件的收尾残句（R8）。
- R2 open: 2026-12-18 Round 2 新报（minor，文档一致性；建议顺手改）。

#### F9 · minor · plugins/dsh/panel/README.md:27
Evidence: 「`lib/index.js` 由 DSH 按包名加载（组合包 patch 里的 `name` 是裸包名）」与同文件 :10（Host 半侧是 `./panel` 子路径行 `name: "specrune-dsh-host/panel"`）、:16 与 `plugins/dsh/cordis.patch.yml` 的 `specrune-panel` 行 name `specrune-dsh-host/panel` 矛盾；实装是子路径行加载 Host 半边，裸包名行承载 client/宿主桥。属 F1 README 重写引入的措辞错误（R8 文档）。
- R2 open: 2026-12-18 Round 2 新报（minor；改成「Host 半侧按 `./panel` 子路径的 `specrune-dsh-host/panel` 行加载」即可）。

#### F10 · nit · core/internal/cli/cli.go:229-233
Evidence: 本轮改 rootHelpText 的 init 段时，:229-233 五行比上下行（:226-228、:234-235）多一个前导空格：帮助文本缩进错位一列（`go test` 的 help 契约不查排版，故未红）。`core/internal/cli/cli.go:229-233`。
- R2 open: 2026-12-18 Round 2 新报（nit，纯排版）。

#### F11 · minor · plugins/dsh/quarantine.mjs:140-163
Evidence: `quarantineLegacy()` 的 entries 把 `specrune-install.json` 追加在最后（:140），逐条 move 的循环（:150-158）在某个条目失败后继续，随后仍会搬走清单本身；若 `plugin.js`（或其它条目）因锁定/权限失败而 manifest 成功，下一次激活 `:130` 因 `specrune-install.json` 不在而返回 `action: "none"`，剩余代码永远不再被隔离/重试（R6 要求旧安装被隔离、支持失败重试；失败不阻断启动不等于放弃重试）。属新代码边界缺陷（未实际用锁定文件复现，按代码路径可确定）。
- R2 open: 2026-12-18 Round 2 新报（minor；建议失败时不要移走 manifest / 保留可重试状态）。

核过的验收标准与检查（本轮）：

- AC5 测试面：`node plugins/dsh/test/package.test.mjs` exit 0，22 tests / 22 pass；`node npm/stage.test.mjs` exit 0，17 tests / 16 pass / 1 skipped（Windows POSIX signal 用例）/ 0 fail；WSL `wsl.exe -e bash .tmp-wsl-test.sh` exit 0 → `.tmp-wsl-out.txt` tests 165 / pass 162 / fail 0 / skipped 3；`go test ./internal/cli -count=1` exit 0（ok specrune/internal/cli 264.596s）；`go build ./...` exit 0。未跑 `task pr`（未验证）。
- AC5 文档：root README / plugins/dsh/README.md / panel/README.md 与 init help 无 `npx specrune-dsh-host install`；F8/F9 的残句见上。market-entry.yml 形状读过（url `https://github.com/SpecRune/SpecRune/tree/master/plugins/dsh`、name `SpecRune/SpecRune#dsh`、category `workflow`、description.en/zh 单行）——未跑 awesome-dsh-plugin CI 实际校验。
- AC3 单测：state-dir、quarantineLegacy（dry-run/幂等/state 原地/清单外不动）、locate 依赖树三种布局、apply→quarantineLegacy 均通过；但 F7 说明这次新增的状态路径在测试收尾会删真实 state；真实干净 profile 的端到端（AC1/AC2/AC4）本轮未重做，仍 unverified（Round 1 的 lead 证据仍成立）。
- 其余（本轮未新增验证）：真实 Desktop 中 subagent/start section 进入子代理首轮、子路径/client 行图标 locale 实际加载、同名技能覆盖、send_message 续聊、task pr、市场 CI 校验 —— 未验证。

总结：旧 6 条全部 verified（F1/F2/F3/F4/F5/F6）；本轮新报 1 blocker（F7）、3 minor（F8/F9/F11）、1 nit（F10），均 open → **Candidate: red**（下一轮修 F7 并顺带处理 F8–F11 后再判）。

## Round 2 finding fixes（主会话 2026-12-18 追加；不改动以上既有 finding 行）

- F7 fix: `plugins/dsh/panel/test/hosts.test.mjs` 的 `ui-state 落服务端文件` 用例改为 `const home = mkdtempSync(join(tmpdir(), "sp-uistate-home-"))` → `process.env.DSH_HOME = home` → `try { ... } finally { 恢复 prevHome; rmSync(home) }`；断言 `ui-state.json` 落在临时 `<home>/specrune/state`。不再读/删真实 `<DSH_HOME|~/.dsh>/specrune/state`。
  Proof: 修前（checker2 复现）假 HOME=/tmp/fakehome-r2 的 sentinel 被删；修后 WSL `HOME=/tmp/fakehome-r3` 预置 `.dsh/specrune/state/sentinel` → 跑 hosts.test.mjs 19 pass 0 fail → `SENTINEL_PRESENT`。
- F8 fix: `.specrune/spec/npm/npm-distribution.md:5-11` 文件头 blockquote 重写——四宿主（opencode/pi/claude/codex）带安装器经 npx；`specrune-dsh-host` 是 DSH 标准组合包（无安装器、dsh plugin manager 管、精确 `dependencies.specrune`、自身依赖树定位 CLI）；`./panel` 与 `./client` 同包导出。
- F9 fix: `plugins/dsh/panel/README.md` 改为「`lib/index.js` 由 DSH 按 `./panel` 子路径加载（patch 行 name 是 `specrune-dsh-host/panel`）；裸包名行承载宿主桥与 client」。
- F10 fix: `core/internal/cli/cli.go:229-233` 去掉多出的一列前导空格（帮助缩进对齐）。
- F11 fix: `plugins/dsh/quarantine.mjs` 的 `quarantineLegacy()`：`specrune-install.json` 只在其它条目**全部成功**后才搬；有失败时不搬清单，下次激活可重试。
- 复测：WSL 全量 165 tests / 162 pass / 0 fail / 3 skip；`node plugins/dsh/test/package.test.mjs` 22/22；`go test ./internal/cli -run 'TestFlagHelpParity|TestHelp|TestRootHelp'` exit 0。

### Round 3 — 2026-12-18

Diff: working tree vs HEAD（HEAD 0ebdee73；相对 R2 仅 16:27 的 5 处修复改动：hosts.test.mjs、quarantine.mjs、npm-distribution.md 文件头、panel/README.md、cli.go 缩进；本轮只 append 本块，未改代码/spec/task 文档）
Reviewer: specrune-check
Candidate: green
Verified: F7, F8, F9, F10, F11（F1–F6 在 R2 已 verified，仍 terminal）
New: F12 (minor, deferred), F13 (minor, deferred)

旧 finding 本轮状态（逐条）：

- F7 R3 verified: `plugins/dsh/panel/test/hosts.test.mjs:389-412` 现在是 `mkdtempSync(join(tmpdir(), "sp-uistate-home-"))` → 记 `prevHome` → `process.env.DSH_HOME = home` → `try { boot(...); POST/GET ui-state; assert ui-state.json 在 home/specrune/state } finally { 恢复 prevHome; rmSync(home) }`。`state-dir.mjs` 的 `uiStateFile()` 每次调用读 `process.env.DSH_HOME`（非 import 时缓存）。WSL 复现（`HOME=/tmp/fakehome-r3check`，预置 `.dsh/specrune/state/sentinel`）：`env -i ... node --test plugins/dsh/panel/test/hosts.test.mjs` → 19 pass / 0 fail，`SENTINEL_PRESENT`，该 state 目录只有 sentinel（真实 home 未写入 ui-state）。全仓 `panel/test`+`dsh/test` grep `ui-state`/`DSH_HOME`：运行时只此用例打 ui-state 路由，其余 DSH_HOME 都已指 mkdtemp。
- F8 R3 verified: `.specrune/spec/npm/npm-distribution.md:5-15` 的 header blockquote 已改：4 个安装器包经 npx + `specrune-dsh-host` 自 0.3.0 起是标准组合包（无安装器、DSH 插件管理器、精确 `dependencies.specrune`、自身依赖树定位 CLI），`./panel` 与 `./client` 同包导出；与正文 :20-31/:44-56/:207-216/:238-246 及 `plugins/dsh/package.json`（version 0.3.0）一致。同文件 stage-contract 段还有旧「五个插件安装器」残句 → F12。
- F9 R3 verified: `plugins/dsh/panel/README.md:26-28` 已改为「`lib/index.js` 由 DSH 按 `./panel` 子路径加载（组合包 patch 里那一行的 `name` 是 `specrune-dsh-host/panel`）；裸包名行承载宿主桥与 client」，与同文件 :8-11 及 `plugins/dsh/cordis.patch.yml`（根行 `specrune-dsh-host` + 子路径行 `specrune-dsh-host/panel`）一致；「裸包名」误述已无残留。
- F10 R3 verified: `core/internal/cli/cli.go:226-235` 实测每行前导空格都是 27 列（与 :225 同列），:229-233 多出的一列已无；`go test ./internal/cli -run 'TestFlagHelpParity|TestHelp|TestRootHelp' -count=1` → ok（2.292s）。
- F11 R3 verified: `plugins/dsh/quarantine.mjs:139-175`：主循环跳过 MANIFEST 并收集 `failed[]`；只有 `failed.length === 0` 才 `moveEntry(...specrune-install.json...)`，失败时返回 `action:"failed"` 且清单原地保留；下一次 `collect()` 用 `existsSync` 过滤已搬项，可重试余项后再搬清单。WSL 注入失败探针（/tmp 的 import 定向副本：仅替换 import specifier，`renameSync` 对目录项 `panel` 抛错）：R1 `failed ["plugin.js"] "未搬走 panel"`、manifest=true/panel=true；R2（撤掉注入）`moved ["panel","specrune-install.json"]`；R3 `none`；`state/active-repo` 全程保留。注：未新增失败路径回归单测 → F13。

New findings（本轮新报，均非 blocker/major）：

#### F12 · minor · .specrune/spec/npm/npm-distribution.md:131-135
Evidence: stage-contract 段仍写「`platforms.cjs` 是五个插件安装器的共享核心」与「`copySharedLib()` 把它们复制成每个插件包内的 `lib` 目录，所以插件包的 `files` 必须含 `"lib"`」，与同文件 :26-31（dsh 标准组合包「stage 不往它复制共享核心」）及实现 `npm/stage.mjs:230`（`if (!BUNDLE_PACKAGES.has(manifest.name)) copySharedLib(sourceDir, dir);`，只对 4 个安装器包）矛盾；同类 `五个 … 安装器` 残句也在 `.specrune/spec/upgrade-contract.md:59`（「宿主安装器（五个 `specrune-<host>` 插件包）」）；`guides/platform-registry.md:16` 仍写「DSH 插件只支持 global」。属 R8 的 spec 同步残句（与 F8 同源，F8 只修了文件头）。
- R3 deferred: 纯文档残留、不影响实现/验收/测试；建议主会话收尾或 follow-up 时改文案（stage-contract 数字改 4 个安装器包、dsh 不复制 lib；upgrade-contract 改 4 个安装器）。

#### F13 · minor · plugins/dsh/test/package.test.mjs（quarantine 失败可重试用例缺）
Evidence: F11 的修复改了运行时行为（部分失败时不再搬走 manifest），但 `plugins/dsh/test/package.test.mjs` 末次修改 15:31 早于修复 16:27，未加失败注入用例；现有 `quarantineLegacy：只搬代码类条目…`（:490-533）只覆盖成功路径与幂等（grep `failed`/`quarantine` 无失败断言）。`check.jsonl` 的 `guides/testing-guidelines.md` 判据「bug fix → 回归测试 / 把被测处改坏，用例必须红在断言上」。本轮由 WSL 注入失败探针实测修复成立（见 F11），该缺口仅影响回归防护。
- R3 deferred: 修复已实测正确，缺的是回归单测；建议后续给 `quarantineLegacy` 加一个失败注入用例（可像 F11 探针那样在 mock fs 层抛错），不阻塞本轮 green。

核过的验收标准与检查（本轮）：

- AC5 测试面本轮复跑：WSL `wsl.exe -e bash .tmp-wsl-test.sh` exit 0 → `.tmp-wsl-out.txt` 165 tests / 162 pass / 0 fail / 3 skipped；`node plugins/dsh/test/package.test.mjs` 22/22；`node npm/stage.test.mjs` 17 tests / 16 pass / 1 skipped（Windows 无 POSIX signal 语义）/ 0 fail；`go test ./internal/cli -run 'TestFlagHelpParity|TestHelp|TestRootHelp' -count=1` ok（2.292s）。`task pr` 仍未跑 → unverified（本轮未改代码，沿用 R2 的全量 `go test ./internal/cli` ok 记录）。
- AC3：F7 的 sentinel 复现与 F11 的注入失败重试探针均通过；state 原地、清单可重试成立。
- AC1/AC2/AC4 端到端、`task pr`、市场 CI 实际校验 —— 本轮未重做，仍 unverified（沿用 R1/R2 记录）；本轮只验证了上述修复与测试面。

总结：旧 F7–F11 全部 verified（F1–F6 R2 已 verified）；新报 2 条 minor（F12 spec 残句、F13 缺失败路径单测）均 deferred（非 blocker/major）→ **Candidate: green**（Verdict 留给主会话）。

## Final verdict

Verdict: green（主会话 2026-12-18 确认 Round 3 的 Candidate: green；无 blocker/major 遗留，F1–F11 verified，F12/F13 minor deferred）
