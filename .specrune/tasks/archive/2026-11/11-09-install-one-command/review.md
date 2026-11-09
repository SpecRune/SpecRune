# Review ledger

## Findings

### F1 · blocker · npm/cli/lib/installer-core.mjs:1291
Evidence: `install()` 原先在 `detectOtherScope` 互斥检测之前调用 `ensureProjectCore`。显式
`--scope project` 且 global 已装时，安装器会先运行 `specrune init` 写出 `.specrune/`，随后
才因互斥返回 1，留下「项目被 init 了但安装失败」的副作用（PRD 验收第 6 条要求互斥先于
自动 init）。回归测试 `互斥先于自动 init：显式 project + global 已装时不初始化项目`
（npm/cli/test/installer-core.test.mjs:285）在修复前失败（init 被调用 1 次），修复后通过。
- R1 open: 复现：构造 `detectOtherScope: installed=true`、未初始化项目、显式
  `install --scope project`，spawnInit 被调用且 `.specrune/` 被创建。
- Fix1 fixed: 把互斥检测与拒绝整体上移到 `ensureProjectCore` 之前
  （installer-core.mjs:1291-1308），并补上述回归测试；`npm/cli/test/installer-core.test.mjs`
  35 项全绿。（needs a fresh round）
- R2 verified: 当前 `install()` 的互斥探测与拒绝在 installer-core.mjs:1291-1308，
  `ensureProjectCore` 在 1313-1326，顺序成立。回归测试「互斥先于自动 init：显式 project +
  global 已装时不初始化项目」断言 `initCalled === 0`、`.specrune` 与 `.fake` 均不存在，
  测试通过（35/35）。

### F2 · major · plugins/claude/src/install.mjs:109, plugins/codex/src/install.mjs:102, plugins/dsh/src/install.mjs:115
Evidence: 三个适配器的 usage 仍写「project 模式要求目标目录已有 .specrune/（先运行
specrune init）」和「技能失败只告警，插件安装仍成功」。与本次实现相反：project 缺
workflow.md 会自动 init；install 技能失败会写状态后退出 1。opencode/pi 的 usage 已同步，
这三个漏改，违反 PRD 需求 7（五个安装器 usage 同步新默认值与行为）。
- R1 open: 帮助文本与实际退出码/自动 init 行为矛盾。
- Fix1 fixed: 统一改成「缺 .specrune/workflow.md 时先自动运行 specrune init …
  初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install 退出非 0 并给出重跑命令」。
  （needs a fresh round）
- R2 verified: 五个 USAGE 与实际行为一致：opencode / pi / claude / codex 都写明缺
  `.specrune/workflow.md` 时自动运行 `specrune init --dir <项目根>`、失败不写宿主文件、
  技能失败状态仍写入但退出非 0 并给重跑命令；dsh 正确省略自动 init，并标注
  `--developer` 接受但不参与。

### F3 · major · README.md:65
Evidence: 根 README 的「安装模式：global 与 project」表格仍把 global 标为「（默认）」，
与同文件下方「### project 模式（默认）」及本次默认值变更矛盾，违反 PRD 需求 7。
- R1 open: 表格 `| **global**（默认） |`。
- Fix1 fixed: 改为 `| **global**（`-g`；dsh 默认） |` 与 `| **project**（安装器默认） |`。
  （needs a fresh round）
- R2 verified: README.md:65-66 表格已改为 `global（-g；dsh 默认）` 与
  `project（安装器默认）`，与下方「### project 模式（默认）」一致。

### F4 · minor · README.md:188
Evidence: 「global ↔ project 切换流程」仍保留 `cd <项目> && specrune init --developer <name>`
再 `install --scope project` 的旧指引；install 已会自动 init，属于验收要求里「残留先运行
specrune init 的旧指引」。
- R1 open: 切换示例多一步已不需要的手动 init。
- Fix1 fixed: 删除该行，改为 `cd <项目>` + `specrune-opencode install --scope project
  # 缺 .specrune/ 会自动 init`。（needs a fresh round）
- R2 verified: README.md:186-191 切换流程已无手动 `specrune init`，改为 `cd <项目>` 后
  `install --scope project` 并注明缺 `.specrune/` 会自动 init。

### F5 · minor · core/internal/cli/misc.go:238-247
Evidence: init 帮助原文「用 specrune-opencode install -g 或 --scope project（适配器取 …）
或 specrune skills install --scope project 切换」把方向混在一句里，读者无法判断 `-g`
与 `--scope project` 各切到哪边；且「宿主安装器默认按 project」漏了 dsh 例外。
- R1 open: 帮助文本语义含糊、dsh 默认值未说明。
- Fix1 fixed: 改为「默认按 project 安装（dsh 仍 global）」与「用 install -g 切到 global，
  或用 install --scope project 切到 project … 技能也可用 specrune skills install
  --scope global|project 单独切换」。（needs a fresh round）
- R2 verified: core/internal/cli/misc.go:221-236 明确区分 `project（插件安装器默认）`、
  `global（用 -g；skills 子命令仍默认 global）`，并写明「dsh 仍 global」；
  `go test ./internal/cli -run "TestInitHelp|TestHelp" -count=1` 通过。

### F6 · minor · npm/cli/test/installer-core.test.mjs:404
Evidence: 「skills 失败：状态仍写入…」只断言状态文件存在与输出，没有真正重跑，无法证明
「状态仍可重跑」——设计的关键论点是重跑时宿主文件仍被视为本安装器产物。
- R1 open: 缺少失败后重跑成功的断言。
- Fix1 fixed: 用可切换的 skills stub：先失败（exit 1），再成功重跑，断言重跑退出 0、
  不出现「已存在且内容与当前模板不同」、状态记录 skills。（needs a fresh round）
- R2 verified: 测试 404-435 先让 skills 失败（exit 1、状态仍写），再重跑（exit 0），
  断言 `doesNotMatch(/已存在且内容与当前模板不同/)` 且状态 `skills.sharedRoot` 已写入；
  用例通过。reconcileFiles 的状态所有权路径与 project/global 共用。

### F7 · nit · npm/cli/test/installer-core.test.mjs:618
Evidence: PRD 要求 `install`/`uninstall`/`status` 都接受 `-g`，原解析测试只覆盖 install。
- R1 open: uninstall/status 的 `-g` 没有断言。
- Fix1 fixed: 补 parse(["uninstall","-g"]) 与 parse(["status","-g"]) 断言。
  （needs a fresh round）
- R2 verified: parse 用例（661-688）断言 `uninstall -g` / `status -g` 的 scope=global，
  `uninstall` 的 scopeExplicit=true；`-g` 与 `--scope` / `--scope=` 双向冲突均抛错，
  `main` 返回 2 且不写文件。

### F8 · nit · npm/cli/lib/installer-core.mjs:577
Evidence: `probeGlobalInstall(adapter, opts, ctx, projectRoot)` 的 `projectRoot` 参数从未使用。
- R1 open: 死参数。
- Fix1 fixed: 删除该参数与调用处多余实参。（needs a fresh round）
- R2 verified: `probeGlobalInstall(adapter, opts, ctx)` 三参定义（installer-core.mjs:577），
  唯一调用处 606 也只传三个实参；无残留死参数。

### F9 · minor · npm/cli/lib/installer-core.mjs:598
Evidence: 兼容性观察——无状态（状态文件被删）的旧 global 安装，裸跑 `uninstall` 不再清理
global：两个 scope 的探针都以状态文件存在为判据，均未命中时回落到 defaultScope project
（opencode/pi/claude），而本次改动前默认 global。适配器测试相应改为显式 `--scope global`
（如 plugins/opencode/test/install.test.mjs 无状态卸载用例）。
- R1 deferred: 默认 scope 变更本身是有意的（PRD 需求 1），无状态时无法区分 global；
  `-g` / `--scope global` 仍保留原清理路径，README 已写明默认值。建议保留观察，不在本任务改。

### F10 · nit · npm/cli/lib/installer-core.mjs:752
Evidence: `defaultRequireProject` 的错误文案仍是「请先运行 specrune init」，在自动 init
之后几乎不可达；若 init 以 0 退出却未创建 `.specrune/`，用户会收到与自动 init 叙事不一致的
指引。
- R1 deferred: 仅极端异常路径可达，改文案收益低，记录备查。

### F11 · minor · .specrune/spec/backend/platform-registry.md:34
Evidence: 该行仍写「入口命令仍是 `specrune-<adapter> install`，参数、输出、退出码与状态格式
不变。」本次改动新增 `-g` / `--developer`、默认 scope 从 global 改为 project、自动 init
产生新输出，且技能失败从退出 0 改为 1；与本任务的实际契约直接矛盾（PRD 需求 7 要求相关
spec 同步新默认值与 `-g`）。
- R2 deferred: check 角色不改 spec；同文件上一段已写明新默认值、`-g`、自动 init 与互斥。
  建议主会话在收尾前把该句改为「入口命令不变；参数/输出/退出码的本次变更见上」或直接
  删去「参数、输出、退出码与状态格式不变」。按本轮规则不阻塞 green。

### F12 · nit · plugins/opencode/test/install.test.mjs:694, plugins/pi/test/install.test.mjs:671, plugins/claude/test/install.test.mjs:714, plugins/codex/test/install.test.mjs:663, plugins/dsh/test/install.test.mjs:895
Evidence: 五个插件测试名仍为「skills 失败时安装仍成功并给出重跑命令」，但断言已改为
`res.status === 1`；名字与语义相反，后续读者容易误判技能失败仍算成功。
- R2 deferred: 仅测试命名，断言正确且全部通过；改名会触碰五个测试文件，留待顺手整理。

### F13 · nit · npm/cli/lib/installer-core.mjs:35,484-485
Evidence: 顶部编排注释仍写「skills（fail-open）」，但 install 在技能失败时已退出 1；
`findProjectRoot` 注释仍说「这里只用于互斥检测」，实际 `detectProjectRoot` 也调用它。
- R2 deferred: 注释过期，不影响行为；留待下一轮或收尾整理。

## Rounds

### Round 1 — 2026-11-09
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
New: F1–F10
Verified: none
Notes: 已修复 F1–F8；F9/F10 记录为 deferred。修复涉及 installer-core、三个适配器 usage、
README、init 帮助与核心测试，按规则本轮不能是 green，需下一轮 fresh check 验证 F1–F8。
验证命令与结果：`node --test npm/cli/test/installer-core.test.mjs`（35 pass）；
`node --test plugins/{opencode,pi,claude,codex,dsh}/test/install.test.mjs`
（32/39/40/44/33 pass）；`cd core && go test ./internal/cli -run "TestInitHelp|TestHelp" -count=1`
（ok）；`git diff --check` 干净。未跑完整 `task test` / `task lint`。

### Round 2 — 2026-11-09
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: green
New: F11, F12, F13
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Notes: fresh check。F1–F8 全部对当前 diff 复核通过；F9/F10 维持 deferred；新增 F11（minor，
spec 旧句，已记录并建议主会话收尾前修正）、F12/F13（nit，测试名与注释过期），均 deferred。
四种状态走查：project 已装 → project；仅 global 已装 → global（install 在当前项目补 core，
不写项目宿主文件，技能仍走 global 一次）；双装 → install 按 project 后由互斥拒绝，
status/uninstall 报冲突且两边都不删；都没装 → defaultScope（opencode/pi/claude/codex 为
project，dsh 为 global）。显式 `--scope` 原有行为保留（project 仅新增项目根识别与自动 init）；
`-g` 单独使用只装 global、不建 `.specrune/`；`-g` 与 `--scope` 双向冲突退出 2。dry-run 不
init、不写盘；自动 init 失败退出 1 且不写宿主文件。uninstall 的技能失败仍 fail-open（只告警、
退出 0）；install 技能失败写状态后退出 1。`plugins/dsh/panel/**` 零改动。
验证命令与结果：`node --test npm/cli/test/installer-core.test.mjs`（35 pass）；
五个插件 install 测试（188 pass）；`cd core && go test ./internal/cli -run
"TestInitHelp|TestHelp" -count=1`（ok）；`cd core && go test ./internal/cli -count=1`（ok，
230s）；`task npm:test`（61 tests：60 pass / 1 skip，Windows 无 POSIX 信号语义）；
`task plugins:test`（全绿）；`task lint`（0 issues）；`git diff --check` 干净。

### Round 3 — 2026-11-09

Diff: working tree vs HEAD
Reviewer: main session cleanup（只改文案/测试名/注释，行为仅错误文案变化）
Candidate: green
New: none
Verified: F10, F11, F12, F13
Notes:

- F10 fixed: `defaultRequireProject` 的错误文案改为「自动初始化未创建该目录，请手动运行
  `specrune init`」，不再把用户引回已由安装器代劳的步骤。
- F11 fixed: `.specrune/spec/backend/platform-registry.md` 删去「参数、输出、退出码与状态
  格式不变」，改为默认 project / `-g` / `--developer` / 自动 init / 技能失败退 1 的现行契约。
- F12 fixed: 五个插件测试名统一为「skills 失败时安装退出非 0 并给出重跑命令」，与断言一致。
- F13 fixed: 顶部编排注释改为「install 失败退非 0；uninstall 仅告警」；`findProjectRoot`
  注释改为同时服务 `detectProjectRoot` 与互斥探测。
- F9 closed as accepted limitation：默认 scope 改为 project 是有意行为；状态文件被删的旧
  global 安装无法自动识别，显式 `-g` / `--scope global` 仍可清理，README 已写明。不是本轮
  可修的歧义，保留为已知边界。

验证命令与结果：`task test`（spec 闸门 + Go 全量全部 ok，internal/cli 246s）；
`task npm:test`（全部 pass，1 个既有 Windows skip）；`task plugins:test`（全绿）；
`task lint`（0 issues）；`git diff --check` 干净。
