# Review ledger

## Findings

### F1 · major · plugins/pi/test/install.test.mjs:272-301, :358-370
Evidence: prd.md 验收标准 1「全新 global / project 安装后宿主根下没有 `settings.json`」把「project 安装不动用户已有的 settings.json…」列为证据，但该用例在 :363 预置了 settings.json，:370 断言的是「逐字节不变」，从未断言「不存在」；表驱动 4 例全部走 `installGlobal`（:291）。变异验证（仓库外副本，`node --test install.test.mjs` 49 例）：给 adapter 加回只在 `targets.scope === "project"` 且文件不存在时写 settings.json 的 `mergeOwnedConfig` → 49/49 全绿；同一变异去掉 scope 限制 → 红 2 例。project 侧「含旧挂载时 install 不顺手清理」同样无断言（:397 用例只在 uninstall 后断言，install 时顺手擦掉也绿）。
- R1 open: 表驱动改为 scope × 形态（global/project × 不存在/用户挂载/旧挂载/非法 JSON），project 用 `projectDir` 夹具 + `--scope project --dir`；「不存在」一档断言 `!existsSync(join(project, ".pi", "settings.json"))`。

### F2 · major · plugins/pi/test/install.test.mjs（缺用例）· plugins/pi/src/install.mjs:365-368
Evidence: R4「非法 JSON 不动并告警」；prd.md 验收标准 4 勾选并称「（…非法 JSON 不动）」的用例「全部保留并通过」；check.jsonl 第 2 条核对项点名「非法 JSON 不动」。文件内没有任何「uninstall + 非法 JSON」用例——HEAD 上的「非法 JSON 不被覆盖，安装仍继续并告警」是 install 侧，本次按 design.md 删掉后没有用例补位。变异验证：把 :365-368 的 `scrubbed.error` 分支改成直接 `unlinkSync(settingsAbs)` 并返回 removed → 49/49 全绿。
- R1 open: 新增用例：install 后把非法 JSON 写进 settings.json，`uninstall` 退出 0、文件逐字节不变、stderr 匹配 /未改动/ 与 /不是合法 JSON/。

### F3 · major · .specrune/spec/guides/platform-registry.md:59-61
Evidence: 规范写「互斥检测把这两条旧挂载算作『那个 scope 装过』的证据」，但 `plugins/pi/src/install.mjs:235-240` 的 `settingsHasOurMount` 只看 `extensions`（:240 `return arrayHasMount(parsed.doc.extensions, EXTENSION_MOUNT);`），`installedAt`（:283）只用它；`prompts` 挂载刻意不作证据（:235-236 注释：约定俗成名，拿它当唯一证据会误伤）。用例 :580 也只覆盖扩展挂载。按规范字面去「修」实现，会让只挂了 `./prompts` 的用户被判成已安装。同段「`uninstall` 仍按键擦除…`prompts` 两条挂载」也漏了 R4 的「prompts 挂载只在有本工具 prompts 文件作证据时才摘」。
- R1 open: 改为「互斥检测把旧版留下的扩展挂载算作『那个 scope 装过』的证据（`prompts: ["./prompts"]` 可能是用户自己的目录，只凭它不算）；`uninstall` 仍按键擦除——扩展挂载直接摘，`prompts` 挂载要有本工具 prompts 文件作证据——其它键是用户的」。

### F4 · minor · plugins/pi/test/install.test.mjs:397-414
Evidence: 标题「…用户条目与文件保留」，但用例没有创建任何用户文件，:412-414 断言的是 `.pi/extensions/`、`.pi/agents/`、`.pi/prompts/` 三个目录整体不存在；uninstall 误删用户文件时本用例不红，「文件保留」没有断言支撑。
- R1 open: 补一个与 settings 用户条目呼应的文件（如 `.pi/extensions/mine.ts`）并断言 uninstall 后仍在；或把标题里的「与文件」去掉。

### F5 · minor · plugins/pi/test/install.test.mjs:580-594
Evidence: R5 只测了「项目 settings 残留挡 global 安装」一个方向，没有「全局 settings 残留挡 project 安装」；testing-guidelines `#same-family-members` 要求同族成员逐个立例。`otherScopeTarget` 的 global 分支与 settings 探针的组合无用例。
- R1 open: 用 `env: { HOME, USERPROFILE }` 指向假家目录，预置 `<home>/.pi/agent/settings.json` 含扩展挂载，断言 project 安装退出 1、stderr 含 `--scope global` 与「先卸载」。

### F6 · minor · plugins/pi/package.json:4 · plugins/pi/bin/specrune-pi.mjs:2-4
Evidence: description 仍写「…并合并 settings.json」；bin 头注释仍写「并在 postinstall 之外显式合并 settings.json——pnpm 10 默认拦截…装包时偷偷写用户配置」。两处都随包发布（`npm/stage.mjs` 不改写插件包 description），与 R1 的新行为相反。R6 的文件清单没列这两处，故不定 major。
- R1 open: description 去掉「，并合并 settings.json」；bin 注释改为「安装器不写 settings.json（Pi 自动发现 extensions/ 与 prompts/），只在 uninstall 摘掉旧版留下的挂载」。

### F7 · nit · plugins/pi/src/install.mjs:163-164
Evidence: `sameMount` 上方注释仍是合并语境（「按字面比较会重复插入，配置越跑越乱」）；`mergeSettings` 已删，`sameMount` 现在只服务擦除与检测，字面比较的后果是漏摘/漏认。
- R1 open: 改为「…在 Pi 眼里是同一个；按字面比较会漏摘、漏认旧挂载」。

### F8 · nit · plugins/pi/src/install.mjs:120
Evidence: USAGE「安装器只往这两个约定目录落文件」漏了 `agents/`（README:73 写三类；实际落点还有 agents/ 与状态文件）。不能顺手加「不写 settings.json」——`--help` 用例钉死 settings 行只有 1 行。
- R1 open: 改为「Pi 自动发现 extensions/、agents/ 与 prompts/，安装器只往这三个约定目录落文件。」

### F9 · nit · .specrune/tasks/12-07-pi-installer-drop-settings/design.md:3 · check.jsonl:3
Evidence: 两处都引用「A1–A8」，prd.md 的验收标准是 5 条无编号 checkbox；check.jsonl「A1–A8 每条都有对应断言」在 F1/F2 面前不成立。prd.md 验收标准 1、4 的 [x] 自述与事实不符（见 F1、F2）。
- R1 open: prd.md 给验收标准编号 AC1–AC5，design.md / check.jsonl 同步引用；修完 F1、F2 后再勾选。

### F10 · minor · plugins/pi/package.json:4
Evidence: 新 description「把扩展、子代理角色与 prompts 落进宿主目录，由 Pi 自动发现」按语法把「子代理角色」（`agents/`）也算进「由 Pi 自动发现」，违反 R6 末句与 AC5。Pi 1.8.0 `README.md:19`「Pi ships with powerful defaults but skips features like sub-agents and plan mode」；`examples/extensions/subagent/README.md:61` 角色文件只由该扩展加载。
- R2 open: 改为「扩展与 prompts 落进宿主目录由 Pi 自动发现，子代理角色落到 agents/ 供子代理扩展读取；不写 settings.json」。

### F11 · minor · plugins/pi/test/install.test.mjs（缺反向用例）· plugins/pi/src/install.mjs:238-242, :283-284
Evidence: 互斥检测只有正向用例。变异（仓库外副本，56 例）：M5 `settingsHasOurMount` 恒 `true`、M7 探针改成「settings.json 存在即算」、M8 `./prompts` 挂载也算——三项均 56/56 全绿。后果：另一 scope 只有用户自己的 settings.json 时会被判「已安装」并拒绝安装（退出 1），与 `install.mjs:272-273`、`platform-registry.md:66-67` 相反。
- R2 open: 补两个方向的反向用例：另一 scope settings 仅含用户挂载 → 退出 0、stderr 无「先卸载」；仅含 `prompts: ["./prompts"]` → 退出 0。

### F12 · nit · .agents/skills/specrune-meta/references/platform-files.md:21（三副本同）
Evidence: 表行「sub-agent definitions for native dispatch」与同文件 :15-16「Pi itself ships without sub-agents」自相矛盾；Pi 没有 native dispatch，派发来自另装的子代理扩展。订正同一张表时漏掉。
- R2 open: 「sub-agent role definitions, read by a sub-agent extension (not by Pi itself)」。

### F13 · nit · plugins/pi/src/install.mjs:166-172
Evidence: `sameMount` 的归一化（去 `./`、反斜杠、首 `/`）无任何测试：M9（删两条 `replace`）56/56 全绿。本次重写了它的注释（:164-165）却没钉住行为。
- R2 open: 旧挂载写成 `extensions/specrune/index.ts`（无 `./`）与 `.\\extensions\\specrune\\index.ts` 时断言被摘、`settingsHasOurMount` 为真。

### F14 · nit · plugins/pi/src/install.mjs:121
Evidence: USAGE「安装器只往这三个约定目录落文件」漏了状态文件（README:96-98：`<宿主根>/specrune-install.json` / `.specrune/.state/plugins/pi.json`）。
- R2 open: 去掉「只」或补上状态文件。

## Rounds

### Round 1 — 2026-12-07
- Diff: `git diff HEAD | sha256sum` = `759a60654310bf375f6a026e04f4e497e9fdaadd72072e0c49a8da0cc324b55f`（11 files, +181/−223：`plugins/pi/src/install.mjs`、`plugins/pi/test/install.test.mjs`、`plugins/pi/README.md`、specrune-meta 三副本各 2 个文件、`.specrune/spec/guides/platform-registry.md` +16、`.specrune/spec/core/storage-guidelines.md` +2）；未跟踪 `.specrune/tasks/12-07-pi-installer-drop-settings/`（check.jsonl、design.md、implement.jsonl、prd.md、task.json，无 review.md）。审查末复核：`git diff HEAD` 与 `git status --porcelain` 的哈希均与审查开始时一致，本轮未改任何文件。
- Reviewer: specrune-check（主会话经 acp_delegate 派发的 `reviewer` 子代理，runId `del_mxcv2rib_ik8c`；子代理只读，台账内容由主会话落盘）。
- Candidate: red
- New: F1（major）、F2（major）、F3（major）、F4（minor）、F5（minor）、F6（minor）、F7（nit）、F8（nit）、F9（nit）
- Verified:
  - R1：实现侧成立——`defaultSettings` / `mergeSettings` / `mergeOwnedConfig` 已删，adapter 不再登记它们，共享核心在钩子缺席时 `merge = null`（`npm/cli/lib/installer-core.mjs:2224-2227`）。global 侧四形态（不存在/用户挂载/旧挂载/非法 JSON）有逐字节断言；project 侧缺口见 F1。
  - R2：dry-run 计划、安装摘要、`--help` 的 install 说明不含 `settings.json` / `settings:`（`install.mjs:119-121` USAGE；`installPlanLines` / `installSummary` 已无 merge）；变异「计划加回 settings 行」「`--help` 加回合并句」各红 1 例。`--help` 保留 uninstall 擦除旧挂载的一句。
  - R3：`status --json` 键集 deepEqual 恰为 scope / root / statePath / installed / protocol / version / cli / files / skills / otherScope（`install.test.mjs:340-352`）；文本 status 无 settings（变异红 1 例）；`statusPayload` 已删，落到核心默认 payload（`installer-core.mjs:2491-2500`）。语义变化：状态文件丢失、只剩旧挂载的机器 `status` 报 `installed:false` 而互斥检测报已安装——prd D3/D4 明确接受。
  - R4：键级擦除保留且有效——变异「不摘扩展挂载」红 4 例、「prompts 恒摘」红 1 例、「prompts 恒不摘」红 2 例；非法 JSON 分支无测试（F2）。
  - R5：共享探针被覆盖（变异去掉 `installedAt` 的 settings 探针红 1 例）；反向用例缺（F5）。
  - R6：`plugins/pi/README.md:17,73,81-86,96,122`、`references/platform-files.md:12-26`、`SKILL.md:51-52` 与实现一致；三副本逐字节一致（SKILL.md sha256 `04789fb3b2d6355481415e41c1d9361cc3a9e42a8007ea3f18afdccc1fedfae1`，platform-files.md sha256 `fc2c281eb9572836265162f9e3e21e6d12fe300818c14563e46fbbae61a703d8`，`diff -rq` 整目录一致，HEAD 上亦一致，六个文件均无 CR）。包内另有两处陈旧说法（F6）。
  - 验收标准：AC1 global 半边成立、project 半边不成立（F1）；AC2 成立；AC3 成立；AC4 擦除用例通过但「非法 JSON 不动」用例不存在（F2），R5 用例保留并通过；AC5 文档成立（F6 除外），命令结果见下。
  - 规范（check.jsonl）：`platform-registry#pi-auto-discovery` 除 F3 一句外与实现一致，锚点格式与同文件一致、Go 规格引用闸门通过；`storage-guidelines.md:286-288` 新增句与实现一致；testing-guidelines：`#same-family-members` 被违反（F1、F5），「把被测改坏用例必须红在断言上」被违反（F2）。
  - 命令（Windows 侧 node v26.14.0 / go）：`node --test plugins/pi/test/` → 51/51 pass；`node --test plugins/claude/test/{package,install}.test.mjs plugins/codex/test/{package,install}.test.mjs plugins/opencode/test/{package,install}.test.mjs` → 137/137 pass；`task npm:test` → 161 例 160 pass 1 skip（「启动器把终止信号透传…」Windows 无 POSIX 信号，用例自带 skip）；`cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` → ok 0.678s。
  - 变异验证 11 项（仓库外临时副本，已清理）：V1 project 全新安装写 settings.json → 全绿（F1）；V2 uninstall 对非法 JSON 直接删文件 → 全绿（F2）；其余 9 项（任意 scope 写 settings、uninstall 不摘扩展挂载、status 文本加回 settings 行、`installedAt` 去掉 settings 探针、dry-run 计划加回 settings 行、`--help` 加回合并句、prompts 恒摘、prompts 恒不摘、install 顺手擦旧挂载）均按预期红在对应断言上。
- Notes:
  - `task plugins:test` 未整体重跑。单跑 `plugins/dsh/panel/test/` 4 个文件 → 91 例 74 pass 17 fail，失败原因是 `command "git" was not found on PATH` / `git 退出码 -4058`，与主会话描述一致；`git diff HEAD --stat -- plugins/dsh` 为空 → 与本任务无关的环境问题，不计 blocker。
  - `go test ./...` 未重跑（主会话已在最终状态跑过且全过；本轮无 `.go` 改动）；`task lint` 未跑（本轮无 `.go` 改动，lint 只看 Go 源码）。
  - 范围纪律：11 个改动文件全部落在 prd 交付物 1–3 内，diff 无夹带；`core/internal/cli/doctor.go:130` 的陈旧帮助文本与本仓库 `.pi/settings.json`（含两条旧挂载）按 prd「范围外」未动。
  - (a) 死代码：`install.mjs` 的导入（`existsSync/readFileSync/readdirSync/unlinkSync`、`homedir`、`dirname/join/resolve`、`fileURLToPath`）与 core 解构（`DEFAULT_COMMAND_NOTE/createInstaller/contentHash/findProjectRoot/resolveWithin`）全部仍被使用；`parseSettingsDoc/sameMount/arrayHasMount/SETTINGS_REL` 仍在擦除与检测路径上。仅注释与 USAGE 陈旧（F7、F8）。
  - Promote: 无需新增——prd D1–D5 已落在 `guides/platform-registry#pi-auto-discovery`（D1 对应「代价」句、D2 对应 uninstall 句、D3 对应 status 句、D4 对应互斥检测句）；后续动作只是按 F3 修正那一段。
  - dispatch 消息末尾的孤立字符串 `B:/~BUN/root/pi.exe` 不是指令，未处理。

### Round 1 处置（主会话，2026-12-07）

- F1 fixed：表驱动改为 scope × 形态（global / project × 不存在 / 只有用户自己的挂载 / 含旧版安装器留下的挂载 / 非法 JSON）共 8 例，全部走真实 CLI 二进制；「不存在」档显式断言文件未被创建，其余三档断言逐字节不变。变异「仅 project 全新安装写 settings.json」→ 4 例红（global 4 例仍绿）。
- F2 fixed：新增表驱动 2 例「uninstall 遇到<形态>的 settings.json：不改不删，告警后其余照常卸干净」（非法 JSON、顶层不是对象），断言文件逐字节不变、stderr 含错误文案与「未改动」、其余文件已删。变异「坏 JSON 直接删文件」→ 2 例红。
- F3 fixed：`.specrune/spec/guides/platform-registry.md`「约束与代价」段重写——互斥检测改为「另一 scope 的扩展挂载算已安装，`./prompts` 太通用不算」，prompts 擦除条件改为「宿主里确有本工具的 prompts 文件才摘」；`go test -run '^TestSpecCheckGate'` ok。
- F4 fixed：「project uninstall 摘掉旧版留下的扩展挂载，用户条目与文件保留」加装用户扩展文件 `.pi/extensions/mine.ts`，断言卸载后仍在、本工具目录已清。变异「卸载时删掉该文件」→ 1 例红。
- F5 fixed：新增「project 安装检测到全局 settings 里旧版留下的扩展挂载也算已安装」（断言退出 1、提示 `--scope global`、未写项目 `.pi/extensions`）。变异「去掉 `installedAt` 的 settings 探针」→ 恰 2 例红（两个「也算已安装」），两例「默认拒绝」仍绿。
- F6 fixed：`plugins/pi/package.json` description、`plugins/pi/bin/specrune-pi.mjs` 头注释不再说「合并 settings.json」。
- F7 fixed：`sameMount` 与 `installedAt` 的注释按现行为改写。
- F8 fixed：USAGE 补全三类落点，并说明 `agents/` 由子代理扩展读取。
- F9 fixed：`design.md:3`、`check.jsonl` 第 3 条改为 AC1–AC5。
- 审查外订正（事实错误）：核实「Pi 自动发现 `agents/`」不成立——本机 Pi 1.8.0 `README.md:19`、`examples/extensions/subagent/README.md:40-61`、上游文档目录无 `agents.md`。已改正 prd（Goal、Confirmed Facts、R6、验收 AC1–AC5）、task.json description、`plugins/pi/README.md`、`.agents/skills/specrune-meta` 的 `SKILL.md` 与 `references/platform-files.md`（三副本同步）、`platform-registry.md`、USAGE。
- 验证（修复后）：`cd plugins/pi && node --test test/` 58/58；`task npm:test` 161 例 160 过 1 跳过；claude 46 / codex 51 / opencode 40 全过；`cd core && go test ./...` 全过；变异基线（不改代码）15 例全绿。
- 与本任务无关：`plugins/dsh` 单跑 17 败（`找不到 npx`、并发竞争），数量与本任务动手前一致。
- 基线变化：HEAD 在本任务进行中由 `d83b5464` 前移到 `a47f023d`（另一任务 12-07-npx-installer-no-global 于 13:44–13:51 提交并归档，只提交了它自己的 hunk）。修复后 `git diff HEAD` = 13 files, +259/−229，sha256 `e1f63e145f289f57144fff8fc546d688f21d8528db1c8d1e1cd22656bc3e3e70`，全部属于本任务；未跟踪目录 `.specrune/tasks/12-07-pi-installer-drop-settings/`。

### Round 2 — 2026-12-07
- Diff: `git diff HEAD | sha256sum` = `e1f63e145f289f57144fff8fc546d688f21d8528db1c8d1e1cd22656bc3e3e70`（13 files, +259/−229）；未跟踪 `.specrune/tasks/12-07-pi-installer-drop-settings/`。审查结束时的哈希未复核：reviewer 被 30 分钟硬上限打断后 resume，按主会话指令只写报告（主会话当时已在改 `install.test.mjs`）。
- Reviewer: specrune-check（主会话经 acp_delegate 派发的 `reviewer` 子代理；runId `del_mxcxk83c_x4bw` 超时未出报告，resume `del_mxcyptqj_zscm` 出报告；子代理只读，台账由主会话落盘）。
- Candidate: red（唯一原因 F10）
- New: F10（minor）、F11（minor）、F12（nit）、F13（nit）、F14（nit）
- Verified:
  - Part A：F1–F9 逐条对着代码与变异核实为已解决（F3 / F5 的反向缺口另立 F11）。
  - R1–R5、AC1–AC4 成立；R6 / AC5 因 F10 不成立（`package.json:4`），另 F12 一处旧文案。
  - 三副本 `SKILL.md` / `references/platform-files.md` 逐字节一致（`cmp`、`diff -rq`，Go 闸门 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` PASS）；README / USAGE / bin / skill 里关于 Pi 行为的句子都能在 Pi 1.8.0 文档找到依据；无死代码（`mergeSettings|defaultSettings|mergeOwnedConfig|statusPayload` 在 `plugins/pi`、`npm/cli`、`core/internal` 只剩核心自身及其单测）。
  - 变异（仓库外副本，`test/install.test.mjs` 56 例）：M1 红 4、M2 红 2、M3 红 2、M4 红 1、M6 红 1，红集恰为预期；M5 / M7 / M8 / M9 存活（→ F11、F13）。
  - 命令：`cd plugins/pi; node --test test/` 58/58；`task npm:test` 161 例 160 过 1 跳过；claude 46 / codex 51 / opencode 40；`cd core; go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` ok；`go test ./...` reviewer 未跑（主会话在本基线上跑过，全过）。
- Notes:
  - 「Pi 对同一路径去重、只加载一次」（README:87、`platform-registry.md:55-56`、prd）在 Pi 1.8.0 的 `docs/` 里没有明文；reviewer 在本机 `pi.exe` 内嵌源码里核实：`getResourcePathKey(path)` 取真实路径的平台比较键，`loadFinalExtensionSet` / `mergePaths` 按该键去重。
  - M1 的红因：「不存在」档红在「不该创建 settings.json」；其余三档红在「输出不该再提 settings」而非逐字节断言——共享核心对「已存在且与模板不同」的文件在非 `--force` 安装时默认保留，模板里加回 settings 也覆盖不了既有文件。钉住零接触的是「不存在」档。
  - `install.mjs` 的 `uninstallSummary` 仍打印 `settings: <action>`，与 AC2（只约束 install）及 README 一致。
  - 范围外、未动：`core/internal/cli/doctor.go:130`；`plugins/dsh` 的 17 个预存失败。
  - 派发文本里的基线哈希字面量少一位（62 位），reviewer 按本台账 Round 1 处置记录的 64 位值比对。

### Round 2 处置（主会话，2026-12-07）

- F10 fixed：`plugins/pi/package.json` description 改为「扩展与 prompts 落进宿主目录由 Pi 自动发现，子代理角色落到 agents/ 供子代理扩展读取；不写 settings.json」。
- F11 fixed：新增表驱动 `FOREIGN_SETTINGS_FORMS`（只有用户自己的挂载 / 只有 `./prompts` 挂载 / 没有任何挂载）× 两个方向共 6 例「<scope> 安装：另一 scope 的 settings.json <形态>时不算已安装」，断言退出 0、stderr 无「先卸载」、本侧扩展已落、该 settings.json 逐字节不变。变异：M5 红 6、M7 红 6、M8 红 2（恰为「只有 ./prompts 挂载」两例）。
- F12 fixed：三副本 `references/platform-files.md:21` 改为「sub-agent role definitions, read by a sub-agent extension (not by Pi itself)」；三副本 sha256 一致。
- F13 fixed：新增 `LEGACY_MOUNT_SPELLINGS`（`./extensions/specrune/index.ts`、`extensions/specrune/index.ts`、`.\\extensions\\specrune\\index.ts`）；「project uninstall 摘掉旧版留下的扩展挂载（<拼法>），用户条目与文件保留」与「global 安装检测到项目 settings 里旧版留下的扩展挂载（<拼法>）也算已安装」改为表驱动各 3 例。变异：M9 红 2；只删 `./` 归一红 2（「不带 ./」两例）；只删反斜杠归一红 2（「反斜杠」两例）；只删首 `/` 归一存活——有意不立例：Pi 把首 `/` 的路径当绝对路径（`docs/settings.md:154`），`\\extensions\\specrune\\index.ts` 这类根相对写法不指向本工具的文件，没有任何安装器写过这种形态。该归一化自 8763a672 起就有，属既有行为，本任务不改，记为范围外观察（后续可收窄或补注释）。
- F14 fixed：USAGE 改为「安装器往这三个约定目录落文件，并记一份安装状态」。
- 规范与任务文档同步：`platform-registry.md` 互斥检测句改为「只认旧版留下的扩展挂载…prompts 挂载单独出现不算，另一 scope 的 settings.json 里只有用户自己的挂载时也不算」；prd 的 R4 / R5 / D5 / AC4 / AC5 按新用例改写，Confirmed Facts 补「去重在 `docs/` 无明文，依据发行二进制内嵌源码」；`check.jsonl` 第 3 条的同族成员清单补上互斥检测的正反两向与旧挂载拼法。
- 全量复跑（最终树）：`cd plugins/pi && node --test test/` 68/68；claude 46 / codex 51 / opencode 40 全过；`task npm:test` 161 例 160 过 1 跳过；`cd core && go test -count=1 ./...` 7 个包全 ok；`go test -run '^TestSpecCheckGate'` ok。
- 变异复跑（最终树，仓库外副本，13 个变异体并行，`test/install.test.mjs` 66 例，副本已清理）：BASE 66/0；M1 红 4、M2 红 2、M3 红 4、M4 红 3、M5 红 6、M6 红 1、M7 红 6、M8 红 2、M9 红 2、M9a（只删 `./` 归一）红 2、M9b（只删反斜杠归一）红 2、M9c（只删首 `/` 归一）存活（见 F13）。
- 基线：`git diff HEAD` = 13 files, +330/−245，sha256 `e3092624215910b33345164e4649aa6a48559fc33539621343875d4e062bf4ef`；未跟踪目录 `.specrune/tasks/12-07-pi-installer-drop-settings/`。

### Round 2 处置补记（主会话，2026-12-07；原会话 16:18–16:20 的增量，接手会话 16:43 入账）

- 上一段写于 16:01；此后原会话又动了三个文件，未及入账即中断（文件 mtime 为据）：
  - `plugins/pi/test/install.test.mjs`：`FOREIGN_SETTINGS_FORMS` 增加「内容损坏（不是合法 JSON）」（`'{"extensions": ['`），F11 的表驱动由 3 形态 × 2 方向 6 例变为 4 形态 × 2 方向 8 例，对应 prd R5「不是合法 JSON 时不算已安装」与 AC4「共 8 例」。
  - `plugins/pi/bin/specrune-pi.mjs`：头注释改为「扩展与 prompts 落到宿主目录，由 Pi 自动发现；子代理角色落到 agents/，供子代理扩展读取（Pi 本体不内置子代理）」，与 F10 / F12 的订正同口径。
  - `prd.md`：R5、AC4 按新形态改写；AC5 的用例数由接手会话订正为 70/70。
- 新基线：`git diff HEAD` = 13 files, +333/−245，sha256 `c3593ba363ac39ed301b9df081c4521ad38368974e2be8bd823b5131fb5803bd`（WSL `git diff HEAD | sha256sum`）；文件集合不变。
- 验证（Windows node v26.14.0，增量后的树）：`cd plugins/pi && node --test test/` → 70/70（`install.test.mjs` 68 例）。其余套件、`go test` 与变异复跑未在增量的树上重跑——增量不触及它们的被测代码（`install.mjs`、`package.json`、README 的 mtime 都早于 Round 2 处置的全量复跑），留给 Round 3 复核；新增形态下预期 M5 / M7 各红 8、M8 仍红 2。
- 分支：PR #151 已合并（`7d589361`），远端 `feat/npx-installer-no-global` 已删。本任务的改动改落新分支 `feat/pi-installer-drop-settings`（自 `a47f023d` 切出，未提交改动原样带过去，HEAD 不变），task.json 的 branch 同步。
- 环境：会话启动时 hook 报「SpecRune 自动升级已启动（CLI v0.13.0）」；核对 `.specrune/.state/auto-update.log` 自 13:26 起无写入、无 specrune 后台进程，`git status` 的文件集合与 Round 2 处置一致，未混入骨架升级的改动。提交前须再核对一次。

## Round 3 — 2026-12-07

- Diff: 开工时 `git diff HEAD | sha256sum` = `c3593ba363ac39ed301b9df081c4521ad38368974e2be8bd823b5131fb5803bd`（13 files, +333/−245），分支 `feat/pi-installer-drop-settings`，HEAD `a47f023d`，未跟踪目录只有 `.specrune/tasks/12-07-pi-installer-drop-settings/`，与派发基线一致。审查结束时复核：同一哈希、同一文件数、porcelain 仍 14 行，本轮没有改动仓库内任何文件，也没有做 git 写操作。
- Reviewer: specrune-check（主会话派发的 reviewer 子代理，只读；第一次运行被看门狗以「go test 5 分钟无输出」杀掉后 resume，台账由主会话落盘）。
- Candidate: green（前提是主会话补跑的 `go test ./...` 通过，见 Notes 第 1 条）
- New: 无。逐项核对了 16:18–16:20 的三处增量，没有发现能追溯到验收标准、check.jsonl 或审查清单的新问题。
- Verified:
  - **F1–F14 逐条**（全部 verified）：
    - F1：`install.test.mjs:281-292` 的 `SETTINGS_FORMS` 含「不存在」，`:293-321` 按 scope × 形态双重循环，`:315` 断言「不该创建 settings.json」。M1a 红 4、M1b 红 1、M1c 红 3。
    - F2：`:445-466` 两例「uninstall 遇到<形态>的 settings.json：不改不删，告警后其余照常卸干净」，`:459-461` 断言逐字节不变、错误文案、「未改动」。M2 红 2、M2c 红 2。
    - F3：`platform-registry.md:63-65`「互斥检测只认旧版留下的扩展挂载……prompts 挂载单独出现不算……只有用户自己的挂载时也不算」；`install.mjs:238-241` 的 `settingsHasOurMount` 只看 `extensions`。
    - F4：`:437` 断言「用户的扩展文件不能跟着被删」。M6 红 3。
    - F5：`:663` 与 `:677` 两个方向各有表驱动。M7 红 8，恰为 4 形态 × 2 方向。
    - F6：`plugins/pi/package.json:4`、`plugins/pi/bin/specrune-pi.mjs:2-5` 不再说合并。
    - F7：`install.mjs:164-165` 注释改为「按字面比较会漏摘、漏认旧挂载」。
    - F8：`install.mjs:120-121` USAGE 写明 extensions/、prompts/ 自动发现与 agents/ 的归属。
    - F9：`design.md:3` 写「R1–R6、AC1–AC5」，`check.jsonl` 第 3 条写「AC1–AC5 每条都有对应断言」；在任务目录里搜 `\bA[1-8]\b` 为 0 命中。
    - F10：`package.json:4`、`bin/specrune-pi.mjs:2-3`、`README.md:76,81-83`、`SKILL.md:51-53`、`platform-files.md:15-17,21`、`platform-registry.md:59-61` 都把 agents/ 写成「子代理扩展读取，Pi 本体不内置子代理」。
    - F11：`:650-653` 注释、`:654-659` 四形态（含「内容损坏（不是合法 JSON）」）、`:663-691` 共 8 例。
    - F12：`platform-files.md:21`「sub-agent role definitions, read by a sub-agent extension (not by Pi itself)」。
    - F13：`LEGACY_MOUNT_SPELLINGS`（`:56`）驱动 `:417-443` 与 `:631-648` 各 3 例。M9a 红 2、M9b 红 2、M9 红 4；M9c 存活，与台账「范围外观察」一致。
    - F14：`install.mjs:121`「安装器往这三个约定目录落文件，并记一份安装状态」。
  - **增量三处同口径**：
    - 新形态：`prd.md` R5「不是合法 JSON 时不算已安装」、AC4「共 8 例」、测试 8 例、实现 `install.mjs:176-179,238-241` 四处一致。
    - bin 头注释：与 `package.json:4`、README、`platform-files.md:15-17`、`platform-registry.md:59-61` 一致。
    - prd AC5 的数字：70/70、161 例 160 过 1 跳过、claude 46 / codex 51 / opencode 40，与实测一致。
  - **R1–R6 / AC1–AC5**：全部成立。
    - R1 / AC1：`install.mjs:151-162` 的 `templateFiles` 不含 settings.json；adapter（`:473-501`）没有登记 `mergeOwnedConfig`，核心在钩子缺席时 `merge = null`（`installer-core.mjs:2224-2227`）。
    - R2 / AC2：USAGE `:120-123`、`installPlanLines` `:417-439`、`installSummary` `:441-454` 没有 settings 行；`--help` 保留 uninstall 那一句（`:122`）。
    - R3 / AC3：adapter 没有 `statusPayload`，走核心默认 payload（`installer-core.mjs:2491-2500`）；`statusSummary` `:386-414` 不提 settings；`:363-375` 断言键集恰 10 个、文本无 `settings`。
    - R4 / AC4：`scrubSettings` `:200-233`、`scrubOwnedConfig` `:340-385`；用例 `:323-335`、`:417-466`、`:553-600`。
    - R5：`installedAt` `:279-286`、`settingsHasOurMount` `:238-241`；用例 `:631-708`。
    - R6 / AC5：`README.md:17,73-88,99,125-126`、`package.json:4`、bin `:2-5`、USAGE、`SKILL.md:17,51-54`、`platform-files.md:13-27`、`storage-guidelines.md:287-288`、`platform-registry.md:50-68` 全部不再说写或合并 settings.json，并写明 uninstall 仍擦旧残留。
  - **三副本逐字节一致**（`sha256sum`，六个文件都没有 CR，`core.autocrlf=false`）：
    - `SKILL.md`（`.agents/skills/specrune-meta/`、`core/internal/specrune/assets/skills/specrune-meta/`、`plugins/claude/skills/specrune-meta/`）：`0a5fa36dafeb2d2722b487c63020e73e2aff72ef1b29f4047c9a4e6ce72b8c32`
    - `references/platform-files.md`（同三处）：`3c429857dcf30dfcccdcbd6063203c66d1dec132a5f661373ea815468bbc6b4d`
  - **规范（check.jsonl 三份）与实现一致**：
    - `platform-registry.md#pi-auto-discovery`（`:50-68`）的每句都能对到 R1–R6；新加的「不是合法 JSON」形态被「只认旧版留下的扩展挂载」一句涵盖。
    - `storage-guidelines.md:287-288` 的指向与锚点格式和同文件一致。
    - testing-guidelines 的同族立例要求已满足：scope × 形态、双向残留、互斥正反两向、旧挂载三种拼法逐个有例。
    - 旧 `platform-files.md` 里「安装器写入 enableSkillCommands」的说法在本次 diff 中删除；核实 HEAD 的 `mergeSettings` 从未写过这个键。
  - **命令**（Windows node v26.14.0）：
    - `cd plugins/pi; node --test test/` → tests 70 / pass 70 / fail 0（`install.test.mjs` 68 例）
    - `task npm:test` → tests 161 / pass 160 / fail 0 / skipped 1（跳过的是「启动器把终止信号透传给子进程，并以同一信号退出」，用例自带 skip）
    - claude `{package,install}` → 46/46；codex → 51/51；opencode → 40/40
    - `go test ./...` 与 `TestSpecCheckGate`：本轮未做，见 Notes。
  - **变异复跑**（仓库外副本 `%LOCALAPPDATA%\Temp\specrune-r3\mut`，每个变异体是独立的 `plugins/pi` 加 `npm/cli/lib` 两文件；锚点替换必须恰好命中 1 次，并与 BASE 生成 `mutant.diff` 核对；跑 `test/install.test.mjs` 68 例）：

    | 变异 | 红 | 对照台账预期 |
    |---|---|---|
    | BASE | 0（68/68） | — |
    | M1a 仅 project 往模板加回 settings.json | 4 | 一致 |
    | M1b adapter 加回 mergeOwnedConfig（仅 project） | 1 | 一致 |
    | M1c 同上不限 scope | 3 | — |
    | M2 坏 JSON 直接删文件 | 2 | 一致 |
    | M2c 坏 JSON 分支去掉告警 | 2 | — |
    | M3 `installedAt` 去掉 settings 探针 | 4 | 一致 |
    | M4a 不摘扩展挂载 | 6 | 台账只有合计「M4 红 3」，定义未留 diff，无法逐项对照 |
    | M4b prompts 恒摘 | 1 | |
    | M4c prompts 恒不摘 | 2 | |
    | M4d 空数组留 `[]` 不删键 | 3 | |
    | M4e 只剩本工具时写空文件不删 | 1 | |
    | M5 `settingsHasOurMount` 恒 true | 8 | 一致（补记预期 8） |
    | M6 卸载时删用户的 `mine.ts` | 3 | 台账「M6 红 1」，定义未留 diff |
    | M7「settings.json 存在即算已安装」 | 8 | 一致（补记预期 8） |
    | M7b 解析失败算已安装 | 2 | 恰为新形态两例 |
    | M8 `./prompts` 挂载也算 | 2 | 一致（补记预期 2） |
    | M9 去掉 `./` 与反斜杠两条归一 | 4 | 台账「M9 红 2」与其自记的 M9a 红 2 + M9b 红 2 不自洽，按 M9a / M9b 记法报告 |
    | M9a 只删 `./` 归一 | 2 | 一致 |
    | M9b 只删反斜杠归一 | 2 | 一致 |
    | M9c 只删首 `/` 归一 | 0 | 存活，一致 |
    | M10 dry-run 计划加回 settings 行 | 1 | — |
    | M11 安装摘要加回 settings 行 | 9 | 8 例零接触 + HEAD 既有 dry-run 用例 |
    | M12 文本 status 加回 settings 行 | 1 | — |
    | M13 USAGE 加回合并句 | 1 | — |

    每个红都是断言红，没有超时或崩溃。M9b 第一次构建时锚点写错，跑的是未变异的副本（68 全绿），已改正锚点重建后重跑，上表是重跑结果。
- Notes:
  1. **没跑的检查**：`cd core; go test -count=1 ./...` 与 `-run '^TestSpecCheckGate'` 本轮未做（第一次运行被看门狗杀掉，恢复说明要求不再重跑）。Candidate 的 green 以主会话补跑通过为前提。增量三处是测试文件、bin 注释、prd，不含 `.go`，也不含 go:embed 的资产（三副本在 Round 2 处置的基线上已被那次全量 `go test` 覆盖），所以预期不变。
  2. **范围纪律**：13 个文件全部落在交付物 1–3 和 prd R6 的清单内。`install.mjs` 的 diff 没有夹带：删的是 `defaultSettings` / `mergeSettings` / `mergeOwnedConfig` / `statusPayload` 及它们的输出行，其余是注释与 USAGE。
  3. **死代码**：无。顶层声明逐个计数，`SETTINGS_REL`、`EXTENSION_MOUNT`、`PROMPTS_MOUNT`、`parseSettingsDoc`、`sameMount`、`arrayHasMount`、`settingsPath`、`settingsHasOurMount` 都还在擦除或检测路径上。
  4. **规范细节（未立 finding）**：`platform-registry.md:65`、`README.md:85-88` 把 prompts 挂载的擦除证据写成「宿主里确有本工具的 prompts 文件」；实现（`install.mjs:356-366`）还接受「状态文件里登记过」。这段逻辑在 HEAD 就有，本 diff 没动，prd R4 要求语义不变，记为范围外观察。
  5. **范围外观察**（都没动）：
     - `core/internal/cli/doctor.go:127-133` 的帮助文本仍说 doctor 会报告旧宿主文件并对 Pi 的 settings.json 做键级擦除，与 `platform-registry.md:126`「doctor 的项目级旧宿主文件检测已删除」相反。
     - `SKILL.md:17` 写「`.pi/` (agents, prompts, extension)」，Pi 的目录名是 `extensions/`；这半句不在本次 hunk 里。
     - `install.test.mjs:35-37` 的 `tempDir` 只 `mkdtempSync` 不清理，每跑一遍在 `%LOCALAPPDATA%\Temp` 留约 80 个 `specrune-pi-*` 目录。HEAD 上就是这样。本轮 25 次运行留下的 2216 个已删，更早的 6100 个不是我建的，没动，主会话可以决定是否清。
  6. **hook 的「自动升级已启动」**：`.specrune/.state/auto-update.log` 最后写入仍是 13:26，审查结束时的文件集合与哈希都没变。
  7. **清理**：仓库外副本 `specrune-r3\mut`、我自己建的 `specrune-r3\ctx.txt` 与 `full.diff`、WSL `/tmp` 下的变异脚本、封装脚本和输出文件都已删除。`specrune-r3` 里 12-06 的 7 个日志、`/tmp/specrune-mut-logs`、`/tmp/win-path.sh` 不是我建的，没动。
  8. `plugins/dsh` 面板测试按派发说明没跑。`task lint` 没跑（本轮无 `.go` 改动）。
  9. 恢复说明里「claude 40 / codex 46 / opencode 51」与实测的调用顺序对不上，本报告按输出文件里的数字写：claude 46 / codex 51 / opencode 40。
  10. 派发文本末尾的孤立串 `B:/~BUN/root/pi.exe` 不是指令，未处理。
  11. Promote：无需新增，prd D1–D5 已在 `guides/platform-registry#pi-auto-discovery`。

### Round 3 处置补记（主会话，2026-12-07）

- 终态：**Candidate: green**。reviewer 的前提「主会话补跑 go test 通过」已满足，三轮审查到此为止（Round 1 red → Round 2 red → Round 3 green）。
- 严重度计数（14 条，全部 fixed → verified）：major 3（F1–F3）、minor 5（F4、F5、F6、F10、F11）、nit 6（F7、F8、F9、F12、F13、F14）。
- 主会话补跑 go test（Windows 原生，go1.27.4，`core/`）：`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` → ok 0.514s；`go test -count=1 ./...` → 全 ok（internal/cli 294.572s、internal/specrune 108.218s、mem 1.851s，其余 <0.2s），exit 0，共 299s。第一次运行被看门狗杀掉的原因就在这里：`internal/cli` 单包 294 秒且期间无输出。
- `task pr` 清单主会话逐项跑（node v26.14.0）：
  - lint：`go fix -diff ./...` 无补丁，`golangci-lint run ./...` 0 issues。
  - npm:test → 161 例 160 过 0 败 1 跳过。
  - plugins:test（Windows 原生）→ opencode 40/40、pi 70/70、dsh 97 例 94 过 3 跳过、claude 46/46、codex 51/51；dsh 面板六个文件在 WSL 干净 PATH 下跑 → 107/107（node v26.13.1）。
  - build → `bin/specrune.exe` 生成成功。
- 数字订正：reviewer 第一次运行（被杀那次）把 npm:test、claude、codex、opencode 四条命令并行发出，输出块按完成顺序排列，不等于调用顺序；主会话在恢复说明里据此写的「claude 40 / codex 46 / opencode 51」是抄错了。prd AC5 的「claude 46 / codex 51 / opencode 40」本来就对，不改。
- Notes 4（prompts 挂载的擦除证据）：实现 `install.mjs:356-366` 还接受「状态文件里登记过」，prd R4、`platform-registry.md:65`、`README.md:85-88` 只写了「宿主里确有本工具的 prompts 文件」。这段逻辑 HEAD 就有，本任务要求语义不变，代码不动；文档措辞比实现窄，留作后续订正，不在本次 diff 里改（Round 3 已 green，不再动代码与规范）。
- Notes 5 的三个范围外观察，都不在本次 diff 里动：
  - `core/internal/cli/doctor.go:127-133` 的陈旧帮助文本：prd 已列范围外，待立项。
  - `SKILL.md:17`「`.pi/` (agents, prompts, extension)」应为 `extensions/`：HEAD 既有的半句，三副本同步改属另一任务。
  - `install.test.mjs:35-37` 的 `tempDir` 只建不清：HEAD 既有。`%LOCALAPPDATA%\Temp` 下更早的约 6100 个 `specrune-pi-*` 目录不是本次产生的，未动，由用户决定是否清。
- 范围纪律终态：Round 3 开工、结束与主会话验证跑完后三次核对，`git diff HEAD | sha256sum` 均为 `c3593ba363ac39ed301b9df081c4521ad38368974e2be8bd823b5131fb5803bd`（13 files, +333/−245），porcelain 14 行（13 个 M + 任务目录）。hook 报的自动升级没有混入任何改动。
- AC1–AC5 复核：reviewer 逐条给了 file:line（见上），主会话以 `task pr` 清单的实测数字复核 AC5，成立。
- Promote：无需新增。
