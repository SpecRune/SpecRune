# Review ledger

## Findings

### F1 · major · npm/cli/lib/installer-core.mjs:706-708
Evidence: `ensureGlobalPackage` 的安装进度行写到 `ctx.stdout`：
`if (typeof ctx.stdout.write === "function") ctx.stdout.write(\`正在安装 ${name}@${want} 到 npm 全局（${manual}）…\n\`);`
Windows node v26.14.0 实跑（TTY + 缺失 + 假 spawnSync）：stdout = 「正在安装 specrune-probe-x@0.0.1 到 npm 全局（…）…」，stderr 为空。
PRD 需求 2（prd.md:52）「所有信息只写 stderr」；反目标（prd.md:11）「`--json` 的 stdout 被提示污染」。交互 TTY 下 `npx specrune init --json` 的 stdout 会变成「进度行 + JSON」。既有 `installGlobalCli`（:495）同样写 stdout，是先例不是豁免。
- Fix (Round 1 后): 进度行改写 `ctx.stderr`（`installer-core.mjs` `ensureGlobalPackage`），守卫 `ctx.stderr && typeof ctx.stderr.write === "function"`；`npx-bootstrap.test.mjs`「缺失 + TTY」断言改为 `stdout() === ""`、stderr 含进度行；launcher.test.mjs 加「真实安装核心 + 开发版本」用例断言 `stdoutText() === ""`。

### F2 · major · npm/cli/lib/installer-core.mjs:674-690
Evidence: `find()` 只有 PATH → `npm root -g` 两档，没有 `SPECRUNE_BIN`。但规范 §launcher-contract（npm-distribution.md:145）「按 `SPECRUNE_BIN` → PATH（跳过含 `_npx` 的条目）→ `npm root -g` 找 `specrune`」、README.md:40、npm/cli/README.md:18 三处都写了 `SPECRUNE_BIN →`。实跑：`SPECRUNE_BIN` 指向一个存在文件、PATH 为空 → 返回 hinted「未进 PATH」而不是 present。PRD 需求 2（prd.md:49）本身没写 SPECRUNE_BIN——是规范/文档超出 PRD，代码按 PRD 做，结果与验收标准 5（prd.md:65「文档…与实际行为一致」）冲突。规范 :252 的原则「`SPECRUNE_BIN` 是「就要这一份」的意图」与 `resolveGlobalCli`（:426）、`initBinary`（:1283）都尊重它，只有这个新函数不认。
- Fix (Round 1 后): `ensureGlobalPackage` 加 `binEnv` 选项，启动器传 `"SPECRUNE_BIN"`；`find()` 开头 `fromEnv && exists(fromEnv)` → `{ source: "env", version: "" }`，即存在即认、**不比版本、不探测、不装**（比建议更进一步：规范 :252「就要这一份」，比了版本就会越过用户点名的副本再装一份）；路径不存在照常往下找（`resolveGlobalCli` 已告警）。用例两条：存在即 present 且零 spawn；不存在 → hinted 且只调 `root -g`。design.md 契约同步。

### F3 · major · npm/cli/lib/launcher.js:192-197
Evidence: `bootstrapStableCopy` 传给 `ensureGlobalPackage` 的 ctx 是 `{ env, stdout, stderr, platform, spawnSync }`，没有 `dryRun`；启动器也从不看 `argv` 里有没有 `--dry-run`。README.md:40「CI、`--dry-run` 或没有终端时只打印该命令，不自动装」、npm/cli/README.md:18「CI、`--dry-run`、没有终端时只在 stderr 打印该命令」是面向 `npx specrune <命令>` 的承诺。Go CLI 带 `--dry-run` 的命令有 `task`（task.go:1377）、`skills`（skills.go:30）、`import restore`（import_flow.go:106）——`npx specrune task archive --dry-run` 在交互终端里会先 `npm i -g`。PRD 反目标（prd.md:11）「任何非 TTY / CI / `--dry-run` 下的全局写入」；验收标准 5。
- Fix (Round 1 后): `bootstrapStableCopy({ name, version }, deps, env, { dryRun })`，main 传 `dryRun: argv.includes("--dry-run")`，ctx 加 `dryRun`；launcher.test.mjs 加「带 `--dry-run` → ctx.dryRun=true / 不带 → false」。

### F4 · major · npm/cli/lib/installer-core.mjs:2271
Evidence: `if (!opts.dryRun && exitCode === 0) bootstrapSelf(adapter, ctx);` —— dry-run 下连提示都不打。但 PRD 验收标准 3（prd.md:62）「`--dry-run` 与非交互不写全局、**有提示**」；五个插件 README 都把 `--dry-run` 归入「只打印这条命令」（plugins/claude/README.md:31、codex/README.md:33、dsh/README.md:23、opencode/README.md:39、pi/README.md:39）。implement.md:48 的 M5 自己写的是「`--dry-run` 不提示」，与验收标准 3 字面相反却勾了完成。design.md 与规范 :232（「`--dry-run` 不触发」）站在实现这边——PRD 与 design 自相矛盾，需要主会话裁决。
- Fix (Round 1 后): 裁决代码侧修。`install()` 尾巴改为 `if (exitCode === 0) bootstrapSelf(adapter, ctx)`，dry-run 走 `ensureGlobalPackage` 的 hinted 分支（只提示不装）；`npx-bootstrap.test.mjs`「install：--dry-run 只提示手工命令，不落全局」断言 stderr 含 `npm i -g specrune-fake@9.9.9` 且零 npm install；规范 :232 改「`--dry-run` 只提示不装」；implement.md:17/:22/M5 口径同步。

### F5 · minor · npm/cli/lib/launcher.js:70
Evidence: `INFO_ONLY_ARGS = new Set(["version","--version","help","--help","-h"])`，缺 `-v`；Go 侧 `core/internal/cli/cli.go:110` 是 `case "version", "-v", "--version":`。`npx specrune -v` 在交互终端里会触发 `npm i -g`。design.md 的只读入口清单也漏了 `-v`。
- Fix (Round 1 后): `INFO_ONLY_ARGS` 加 `"-v"`；只读入口用例补 `["-v"]`；design.md 清单同步。

### F6 · minor · .specrune/tasks/12-05-npx-bootstrap/design.md:107
Evidence: 「全局同版本用户：npx 直接跑全局副本，`isNpxRun` 为 false，路径不变」——不成立：npx 运行时 `npm_lifecycle_event=npx` 必命中，`isNpxRun` 为 true，走 `ensureGlobalPackage` → PATH 命中 → `probeVersion` spawn 一次 `specrune --version`（Windows 实测 188 ms）→ present → 无输出、注入 `SPECRUNE_NPX_BOOTSTRAP=present`。功能正确，但 design 的陈述与每次 npx 运行的额外探测开销没被记录。
- Fix (Round 1 后): design.md 兼容段改写为「`isNpxRun` 为 true，靠 present 分支静默；每次多一次 `--version` 探测（实测约 190 ms）」。

### F7 · minor · npm/cli/lib/installer-core.mjs:735-738
Evidence: installed 文案固定「已全局安装 `<name>@<want>`，之后可直接运行 `<command>`」，但 `after.source === "npm-root"` 时（装到了 `npm root -g`、PATH 上没有）`<command>` 并不能直接运行。测试「缺失 + TTY → installed」正是这个场景（path 落在 npm root）。
- Fix (Round 1 后): 文案按 `after.source` 分支：`path`/`env` →「已全局安装 `<name>@<want>`，之后可直接运行 `<command>`」；`npm-root` →「已全局安装 `<name>@<want>` 到 `<path>`；npm 全局 bin 目录不在 PATH 里，加进 PATH 后运行 `<command>`」；用例「缺失 + TTY」断言改为后者。

### F8 · nit · .specrune/spec/npm/npm-distribution.md:281-282
Evidence: 「不满足就只打印安装命令：安装器因此失败（不落半装状态），npx 引导则提示后继续」——安装器有两条 `npm i -g` 路径：缺共享 CLI（`ensureGlobalCli` 抛错，确实失败）与自落全局（`bootstrapSelf`，非交互只提示、退出码不变）。与 §package-model（:86 附近「否则打印手打命令并非 0 退出」）不冲突，但「安装器因此失败」把自落全局那条也说进去了。
- Fix (Round 1 后): 规范 :281-283 改为「不满足就只打印安装命令，不装：找共享 CLI 的安装器因此失败（不落半装状态）；npx 引导（启动器与插件安装器的自落全局）只是附加动作，提示后继续」。

### F9 · nit · npm/cli/test/launcher.test.mjs:112
Evidence: 注入 env 的用例只覆盖 present/hinted；skipped/failed/installed 三种状态的注入没断言（代码 launcher.js:253-254 对所有非 null result 都注入，行为正确）。
- Fix (Round 1 后): 用例表扩成五种状态（present/installed/hinted/failed/skipped），并断言只有 `present` 不打印、所有状态 `stdoutText() === ""`。

## Rounds

### Round 1 — 2026-12-05
Diff: 654f2de3..9ce94fe3（feat/npx-bootstrap，6 个提交：e89edf5e 安装器核心、0af614ee 启动器、0bce30f1 Go init、fc9feaee 文档/规范、472ced1f 任务产物、9ce94fe3 提示文案修正）
Reviewer: specrune-check（reviewer 子代理 del_mxabtuqx_68jj；只读角色，账本由主会话落盘）
Candidate: red
Verdict: red
New: F1–F9（major ×4：F1 进度行写 stdout、F2 `SPECRUNE_BIN` 档缺失、F3 启动器不认 `--dry-run`、F4 安装器 dry-run 零提示；minor ×3：F5 `-v`、F6 design 陈述、F7 installed 文案；nit ×2：F8 规范措辞、F9 测试覆盖）
Verified:
- `go vet ./internal/cli/... ./internal/specrune/...` 通过；`golangci-lint run ./...`（2.15.0，go1.27.4 windows/amd64）0 issues
- `node --test npm/cli/test/` 113 pass / 0 fail；`node --test npm/stage.test.mjs` 15 pass / 1 skipped；`node --test plugins/pi/test/` 45 pass（Windows node v26.14.0）
- Windows 实跑 `ensureGlobalPackage`：真实 `npm root -g` 经 `npm.cmd` → `cmd /d /s /c` 正常；真实 PATH 上的 `specrune.CMD` 探测为 present（188 ms）；占位/畸形版本零 spawn；`_npx` PATH 条目被跳过（POSIX 与 win32 `.cmd`）
- 风险点 1–5 见审查清单答复；`probeVersion` 两处传参正确；`SPECRUNE_NPX_BOOTSTRAP` 注入对五种状态都成立；`init_test.go:118-162` 覆盖提示 / 不重复 / `--json` 纯 JSON
- CI：`ci.yml`/`release.yml` 都跑 `task pr`，`Taskfile.yml` 的 npm:test 已含两个新测试文件，与规范 :198-203 一致
- 未跑：`go test ./internal/cli/...`（可选，约 257 s）；implement.md M1–M6 手工验收未复跑（会在真实用户 npx 缓存留残留，testing-guidelines 禁止）
Notes:
- 范围纪律：代码改动都在任务范围内。diff 里另有 `.specrune/tasks/12-05-npx-bootstrap-plugin-selfupdate/**` 与 `.specrune/tasks/12-05-plugin-self-update/**`（父任务与兄弟任务的规划产物），不是本任务的多余代码改动，只记不改。
- 规范改写与既有口径：§anti-patterns 收窄为「非交互不得新装」与代码一致（`installer-core.mjs:698` 的判定与 `ensureGlobalCli` :581 同一式），与 §package-model 不冲突（两处说的是安装器的两条不同 `npm i -g` 路径），只有 F8 的措辞要分清。
- 过渡风险：「旧启动器 + 新 Go」在已发布包里不存在（启动器与二进制同包同版本），现实路径只有「直接跑 `_npx` 里的 exe」，Go 兜底提示已覆盖；design.md:105-110 没写这条风险，只记在 implement.md:56 风险表——可接受。
- 验收标准 1–4 的功能面代码与测试都落实；验收标准 5（文档/规范与实际一致）被 F2/F3/F4 拦住，F1 另违反需求 2。修复后需 Round 2。

### Round 2 — 2026-12-05
Diff: 9ce94fe3..ed74b688（1 个提交：ed74b688 质检第 1 轮修复）
Reviewer: specrune-check（reviewer 子代理 del_mxacko86_z4y5；只读；报告原文 `.specrune/.runtime/review-r2-12-05-npx-bootstrap.md`，gitignore）
Candidate: green
Verdict: green
New: F10（minor）启动器只认整串 `--dry-run`；F11（minor）README.md:40 与 npm/cli/README.md:18 仍把 `SPECRUNE_BIN` 并进「没有或更旧时装」；F12（nit）`0.0.0-test` 不在 skipped 之列
复核: F1–F9 全部 resolved（逐条证据见原子代理报告；F2 的代码/规范/design 三处一致，README 两处残留记为 F11）
Verified:
- `node --test npm/cli/test/` 117 pass；`node --test npm/stage.test.mjs` 15 pass / 1 skipped
- `cd core; go vet ./internal/cli/... ./internal/specrune/...` 通过；`golangci-lint run ./...` 0 issues
- Windows 实跑真实 `installer-core.mjs` 与真实 `launcher.js` + 真实核心：`SPECRUNE_BIN` 指存在文件/目录 → present 零 spawn；不存在 → 往下找；`--dry-run` + TTY → hinted、只一次 `npm root -g`；`task archive --dry-run` → 零 install；`--dry-run=true` / `--dry-run=yes` → 发起 `npm i -g`（F10）；`task rename -- --dry-run` → 当 dry-run（方向安全）
- `isPlaceholderVersion("0.0.0")` 与 `("0.0.0-test")` 均为 false，所以两处显式条件不冗余；线上包版本只来自 git tag（`npm/stage.mjs:85`）
- `core/internal/cli/` 里 `--dry-run` 只以旗标出现，无子命令把它吞成位置参数
Not run: `go test ./internal/cli/...`（本轮 diff 不含 Go）；M1–M6 手工验收未复跑
Notes:
- F4 四者一致：prd 验收标准 3、规范 :232-235、`installer-core.mjs:2287`、五个插件 README
- 验收标准 5 仍被 F11 拦住一半（两处 README）；F10 是反目标的边角拼写

#### F10 · minor · npm/cli/lib/launcher.js:253
Evidence: `dryRun: argv.includes("--dry-run")` 只认整串；Go 端 `parseArgs` 还接受 `--dry-run=true` / `-dry-run`（`core/internal/cli/cli.go:389-393`、`boolFlag` :478-481）。Windows 实跑：`task archive --dry-run=true` 与 `--dry-run=yes` 都发起了 `npm i -g`。
- Fix (Round 2 后): 新增 `wantsDryRun(argv)`——`--` 之后停；`--dry-run` / `-dry-run`；`--dry-run=<值>` 只认 `true / yes / 1 / on`（不分大小写）；launcher.test.mjs 表加 `-dry-run`、`=true`、`=YES`、`=false`、`-- --dry-run` 五行。`node --test npm/cli/test/` 117 pass。

#### F11 · minor · README.md:40（同 npm/cli/README.md:18）
Evidence: 两处仍写「`SPECRUNE_BIN` → PATH → `npm root -g`，没有或更旧时装」，与代码「`SPECRUNE_BIN` 存在即认、不比版本」不符。
- Fix (Round 2 后): 两处改为「`SPECRUNE_BIN` 指了就用那份（哪怕更旧）；否则按 PATH → `npm root -g` 找，没有或更旧时在交互终端里当场 `npm i -g …」。

#### F12 · nit · npm/cli/lib/installer-core.mjs:663-664
Evidence: Taskfile 本地试打包的版本是 `0.0.0-test`（`--tag v0.0.0-test`），不是 `0.0.0`；TTY 下会真去 `npm i -g specrune@0.0.0-test`（线上 E404 → failed，退出码不变）。
- Fix (Round 2 后): 条件改为 `/^0\.0\.0(?:-|$)/.test(want)`，注释改为「仓库模板与 Taskfile 本地试打包（`--tag v0.0.0-test`）的版本」；npx-bootstrap.test.mjs 占位版本表加 `0.0.0-test`。design.md 状态表同步。

Round 2 后补修（F10–F12）未再派发第 3 轮：三条都是 minor/nit，改动各有用例锁死（dry-run 别名表、占位版本表）或纯文案（README 两处）；`node --test npm/cli/test/` 117 pass、`npm/stage.test.mjs` 15 pass。
