# 评审台账

> 每轮一个 fresh 的 `specrune-check`；`Candidate` 由 check 子代理记录，`Verdict` 只由主会话写。

## Findings

### F1 · major · README.md:92-96、110-115；plugins/opencode/README.md:68-72、plugins/pi/README.md:64-68、plugins/claude/README.md:55-59、plugins/codex/README.md:54-58、plugins/dsh/README.md:54-59

Evidence: R5 要求「同步 `README.md` 与五个 `plugins/<adapter>/README.md` 的安装示例为
`npm i -g <包> && <命令>`」。本轮只改了根 `README.md:84` 的一句散文和五个插件 README 的**顶部**
示例；根 README 的 project 模式（92-96）与 global 模式（110-115）示例块仍是「`npm i -g` 一行 +
`<命令> install ...` 一行」，五个插件 README 的「Windows 完整示例（PowerShell）」也仍是两行并保留
`install`。结果是同一份根 README 里 84 行说「安装命令统一是 `npm i -g <包> && <安装器>`」，
92-96 行马上给出一个非链式反例，读者无法判断哪条是推荐形式。AC#7「安装示例已同步」因此只算部分
完成。注意 Windows 块中间夹着 `cd`（如 opencode:69-71 先 `npm i -g` 再 `cd`），不能机械地把
`cd` 塞进 `&&` 链；但至少应把第二行的 `<命令> install` 改成 `<命令>`，与「不再需要第二条命令」
一致。根 README 的 project 块已经 `cd` 在前，本可直接改成
`npm i -g specrune-opencode && specrune-opencode --developer 你的名字`。

- R1 open: 文档未改完。建议主会话补一轮：根 README 92-96、110-115 与五个 Windows 块统一为不带
  `install` 的形式（注意保持 `cd` 顺序），或明确判定 Windows 块保留 `install` 属于「显式 install
  仍可用」的示例，并在块前注明，消除与 84 行的自相矛盾。
- R1 fix: 选了第一种（统一为不带 `install`），`cd` 顺序保持原样不动。
  - `README.md:92-96` project 块第二行改为 `npm i -g specrune-opencode && specrune-opencode --developer 你的名字`。
  - `README.md:109-113` global 块第二行改为 `npm i -g specrune-opencode && specrune-opencode -g   # -g 等价 --scope global`。
  - `README.md:119-123` 散文里的 `specrune-pi install -g` / `specrune-claude install -g` / `specrune-dsh install` / `specrune-opencode install` 全部去掉 `install`，并把「裸跑 … install 会沿用 global」改成「裸跑 `specrune-opencode`」。
  - 五个插件 README 的 Windows 块：`plugins/opencode/README.md:71`、`plugins/pi/README.md:67`、`plugins/claude/README.md:58`、`plugins/codex/README.md:57`、`plugins/dsh/README.md:58` 的第二行去掉 `install`，行尾注释标「不带子命令等价 install」（dsh 那块是 `specrune-dsh   # 只能 global；不带子命令等价 install`）。
  - Windows 块的 `npm i -g` 与 `cd` 之间保留独立行：`cd` 是切目录，塞进 `&&` 链会让「先装包再进项目」的语义变得难读，且 `cd <项目>` 是占位符，不是可执行段。
  - 复核：`Select-String -Path README.md,plugins/*/README.md -Pattern 'specrune-(opencode|pi|claude|codex|dsh) install'` 剩余命中全部位于「选项/子命令参考」段（`specrune-opencode install [-g|--scope …]`）与「显式 install 仍可用」的说明句，不再是安装示例；根 README 84 行、92-96、109-113 三处已同一形式。
- R2 verified: `README.md:84` 的「安装命令统一是 `npm i -g <npm 包> && <安装器>`」与 `README.md:94`（`npm i -g specrune-opencode && specrune-opencode --developer 你的名字`）、`README.md:112`（`npm i -g specrune-opencode && specrune-opencode -g`）同形，不再自相矛盾。五个插件 README 顶部示例（opencode:26/34、pi:26/34、claude:20/26、codex:13、dsh:18）均为 `npm i -g <包> && <命令>`；五个 Windows PowerShell 块第二行也已去掉 `install`（opencode:71、pi:67、claude:58、codex:57、dsh:58）。`specrune-(opencode|pi|claude|codex|dsh) install` 的剩余命中只在「入口命令不变」、npx 试装警告与用法参考段，属显式 install 仍可用的说明，不是安装示例。

### F2 · minor · plugins/opencode/test/install.test.mjs:293-304；plugins/dsh/test/install.test.mjs（无 `[]` 用例）

Evidence: 验收只要求「至少一个真实 adapter（opencode）」，opencode 已覆盖并断言了自动 init。但
`testing-guidelines.md` 的 §same-family-members（166-181）要求同族成员逐个枚举，刻意漏掉的要写进
测试 doc comment。本轮五个 adapter 共用同一处归一化，`-g` 与 dsh 的 `--home`/`--profile` 只有
parse 层和 fake adapter 覆盖：dsh 的 README 顶部旗舰示例 `npm i -g specrune-dsh-host && specrune-dsh`
没有任何自动化端到端用例，而 `plugins/dsh/test/install.test.mjs:172-173` 的 `run()` 夹具已支持
`HOME`/`USERPROFILE`，补一条 `run([])` 成本很低。手工执行
`DSH_HOME=<tmp> node plugins/dsh/bin/specrune-dsh.mjs` 已确认退出 0、提示 scope=global、目标
`<DSH_HOME>/specrune`、落盘中立目录，行为本身正确。

- R1 open: 不改变需求，属覆盖缺口；建议补 dsh `[]`（以及可选 `-g`）的 e2e，或在测试 doc comment
  里写明只挑 opencode 的理由。
- R1 fix: 补 dsh e2e 并留下 doc comment 说明取舍。`plugins/dsh/test/install.test.mjs:405-421`
  新增 `不带子命令等价 install：默认落 <HOME>/.dsh 的 desktop profile`：`run([], { pathEnv, env: { HOME: home, USERPROFILE: home, SPECRUNE_FAKE_PNPM_LOG: s.log } })`，
  断言 exit 0、stdout 含 `未指定子命令，按 install 执行` 与 `scope=global`、存在
  `<home>/.dsh/specrune/plugin.js` 与 `<home>/.dsh/profiles/desktop/package.json`、
  `bundlesOf(dshHome, "desktop")` 等于 `["specrune-dsh-host"]`。doc comment 写明只挑 opencode + dsh
  的理由：五个适配器共用同一处归一化，dsh 的默认 home/profile 全靠环境变量兜底，最容易在
  「无参 + 默认值」组合上漂移。`-g` 未另加 e2e：它是 parse 层别名，已有 `parse：-g 等价 --scope global`
  与 `-g 只装 global，不创建项目核心` 两条用法覆盖，再补一条只重复 dsh 的 global 断言。
  验证：`node --test plugins/dsh/test/install.test.mjs` → 55 tests / 55 pass。
- R2 verified: `plugins/dsh/test/install.test.mjs:405-421` 真实启动隔离副本并 `run([])`（`HOME`/`USERPROFILE`
  指向临时 home，`DSH_HOME`/`DSH_PROFILE` 已在夹具里清空），断言 exit 0、提示行、`scope=global`、
  `<home>/.dsh/specrune/plugin.js`、`profiles/desktop/package.json` 与 `bundlesOf(...) === ["specrune-dsh-host"]`。
  单跑该用例 1 pass，整文件 55/55。

### F3 · minor · npm/cli/test/installer-core.test.mjs:245-266

Evidence: AC#3 写的是「`main([])` 在 project + global 同时存在时非 0 退出，错误文案与显式 `install`
相同」。新用例用 stub `detectOtherScope` 模拟 global 已装，且只
`assert.match(h.stderr(), /已有 fake 安装/)`，没有断言与显式 install 的输出逐字相同；同文件
348-393 的既有互斥用例也是同样的正则风格。代码层面 1819-1836 与显式 install 走同一分支，
`defaultCommand` 不参与文案，本轮用真实 core + 真 dual-scope 临时目录复跑，`main([])` 与
`main(["install"])` 的 stderr 逐字节相同，所以风险在「测试表达力」而非现行行为。

- R1 open: 建议加一条断言：同一 fixture 分别跑 `main([])` 与 `main(["install"])`，比较
  `stderr()` 全等；或至少在用例里注明「文案同构由共享分支保证」。
- R1 fix: 加了逐字比较用例。`npm/cli/test/installer-core.test.mjs:277-299` 新增
  `main：无参数的冲突文案与显式 install 逐字相同`：同一 harness、同一 stub（`detectOtherScope`
  返回已装），先 `main([])` 取 `h.stderr()`，再 `h.clear()`，然后
  `main(["install", "--scope", "project", "--dir", root])`，断言两段 stderr 全等。
  注意 harness 的重置方法叫 `clear()`（`npm/cli/test/installer-core.test.mjs:131-134`），不是 `reset()`。
  验证：`node --test npm/cli/test/installer-core.test.mjs` → 41 tests / 41 pass。
- R2 verified: `npm/cli/test/installer-core.test.mjs:294-298` 在**同一 harness、同一 root** 下先跑 `main([])`
  取 `bareStderr`，`h.clear()` 后跑 `main(["install", "--scope", "project", "--dir", root])`，断言
  `assert.equal(bareStderr, h.stderr())`，确为逐字比较而不是正则。另用真实 opencode adapter 造真双 scope
  临时目录复跑：`main([])` 与 `main(["install"])` 均 exit 1，归一化临时路径后 stderr 逐字相同。

### F4 · nit · .specrune/spec/backend/npm-distribution.md:30

Evidence: 新增段落用 `cli-command-surface.md:85` 的行号引用退出码表。`.specrune/spec/` 其它交叉引用
一律用 `req:<file>#<slug>`（如 `req:backend/cli-command-surface#open-questions`），且
`cli-command-surface.md:79` 已有 `{#exit-code-table}` 锚点；行号引用会随表格增行立刻漂移，
`specs --check` 也不校验它。本段其余内容与代码一致，`cli-command-surface.md:85` 本身未被本任务改动。

- R1 open: 建议改为 `req:backend/cli-command-surface#exit-code-table`。
- R1 fix: 已改为 `` `req:backend/cli-command-surface#exit-code-table` ``（`.specrune/spec/backend/npm-distribution.md:30`）。
  验证：`cd core; go run ./cmd/specrune specs --check` → 「规格引用校验通过：没有悬空引用，也没有未在 index 收录的孤儿规范文件」，
  文档示例 79 条，spec 体积 3 文件 / 699.8 KB。
- R2 verified: `.specrune/spec/backend/npm-distribution.md:30` 已是
  `` `req:backend/cli-command-surface#exit-code-table` ``；`cli-command-surface.md:79` 确有
  `{#exit-code-table}` 锚点；`cd core && go run ./cmd/specrune specs --check` 通过（79 条文档示例）。

### F5 · nit · npm/cli/lib/installer-core.mjs:1812-1815

Evidence: 提示行无条件拼「加 --dry-run 可先看计划」。用户已经执行
`specrune-opencode --dry-run` 时，输出仍是「未指定子命令，按 install 执行……加 --dry-run 可先看
计划」，让用户加一个已经加过的参数（实测 `main(["--dry-run"])` 复现）。

- R1 open: 建议 `opts.dryRun` 时省掉最后一句，或改成「已按 --dry-run 输出计划」。
- R1 fix: 改成三元，`--dry-run` 时明确说本次只打印计划。`npm/cli/lib/installer-core.mjs:1817-1823`
  现在是：
  `if (opts.defaultCommand) { ctx.stdout.write(\`${displayName(adapter)}: 未指定子命令，按 install 执行（scope=${targets.scope}，目标 ${targets.root}）。\` + (opts.dryRun ? "本次只打印计划，不写盘。\n" : "加 --dry-run 可先看计划。\n")); }`
  验证：`npm/cli/test/installer-core.test.mjs` 的 `main：无参数完成安装` 用例断言 stdout 含 `--dry-run`（非 dry-run 分支）；
  `node --test npm/cli/test/installer-core.test.mjs` → 41 tests / 41 pass。
- R2 verified: `npm/cli/lib/installer-core.mjs:1817-1823` 确为三元分支，`opts.dryRun` 时输出「本次只打印计划，不写盘。」。用真实 bin 复跑
  `specrune-opencode --dry-run`、`specrune-codex --dry-run`、`specrune-dsh --dry-run`：提示行均为「未指定子命令，按 install 执行（scope=…，目标 …）。本次只打印计划，不写盘。」，
  不再出现「加 --dry-run」；非 dry-run 分支（`main([])` 真实安装）仍输出「加 --dry-run 可先看计划。」。

### F6 · nit · plugins/opencode/src/install.mjs:106、plugins/pi/src/install.mjs:108、plugins/claude/src/install.mjs:113、plugins/codex/src/install.mjs:105、plugins/dsh/src/install.mjs:119；npm/cli/lib/installer-core.mjs:643-644

Evidence: 同一句「不带子命令时等价 install，先打印本次 scope 与目标目录」在五个 adapter 的 `usage`
与核心 fallback 里各存一份，全仓没有测试锁住这段措辞。`testing-guidelines.md` 的 §surface-wording
（188-201）记录过同类教训：文案多份副本、行为改了而文案没改，测试仍绿。当前六份措辞一致，属将来
漂移风险。

- R1 open: 可考虑把该句提成共享常量（adapter 只覆盖差异），或加一条最小的 usage 断言；不阻塞。
- R1 fix: 提成共享常量 + 加断言，两件都做了。
  - `npm/cli/lib/installer-core.mjs:67-71` 新增导出：
    `export const DEFAULT_COMMAND_NOTE = "不带子命令时等价 install，安装前会打印本次 scope 与目标目录。";`
    注释说明措辞只留这一份（引 §surface-wording）。
  - 五个 adapter 的解构各加 `DEFAULT_COMMAND_NOTE,`，USAGE 里原句改成 `${DEFAULT_COMMAND_NOTE}`：
    `plugins/opencode/src/install.mjs:106`、`plugins/pi/src/install.mjs:108`、`plugins/claude/src/install.mjs:113`、
    `plugins/codex/src/install.mjs:105`、`plugins/dsh/src/install.mjs:119`。
  - 核心 fallback 的 `commandUsage()`（`npm/cli/lib/installer-core.mjs:649-650`）也改为
    `${DEFAULT_COMMAND_NOTE}` 起头 + 「不属于上面任何子命令、也不带 -h/--help 的调用同样按 install 执行。」
  - 断言：`npm/cli/test/installer-core.test.mjs` 的 import 加 `DEFAULT_COMMAND_NOTE`，
    `parse：--help 输出用法并返回 0`（`:191-207`）新增三条：`typeof DEFAULT_COMMAND_NOTE === "string"`、
    `DEFAULT_COMMAND_NOTE.includes("install")`、`h.stdout().includes(DEFAULT_COMMAND_NOTE)`；
    最后一条能抓住「核心升级了但 adapter 的 lib 副本没同步，USAGE 里剩 undefined」这类错配。
  - 踩坑记录：最初在 `commandUsage` 的模板字符串里直接写反引号包住 `npm i -g <包> && <命令>`，
    导致 `SyntaxError: Unexpected identifier 'npm'`（`node --check` 立即报错）；最终删掉该反引号片段。
  - 验证：`node --check` 核心 + 五个 adapter 全通过；`node --test npm/cli/test/installer-core.test.mjs`
    → 41 tests / 41 pass；五个插件 install 测试合并 → 217 tests / 217 pass。
- R2 verified: 常量 `DEFAULT_COMMAND_NOTE`（`npm/cli/lib/installer-core.mjs:70-71`）确被六处共用：五个 adapter 的
  `USAGE` 插值（opencode/src/install.mjs:107、pi:109、claude:114、codex:106、dsh:120）与核心 fallback
  `commandUsage()`（installer-core.mjs:649）。`grep '不带子命令'` 在 `npm/**`、`plugins/**` 的 `.mjs` 里除
  常量定义与注释外无第二份字面量副本。插值失败可被抓住：`installer-core.test.mjs:202-205` 断言
  `h.stdout().includes(DEFAULT_COMMAND_NOTE)`（`undefined` 不会命中）；五个真实 adapter 的 `--help` 逐个复跑，
  均含该整句且不含 `undefined`（exit 0 / stderr 空）。

### F7 · nit · npm/cli/test/installer-core.test.mjs:230-252

Evidence: 验收标准第 2 条要求「`main([])` 与显式 install 行为一致」。用例确实锁了 exit 0、
`.fake/plugin.txt` 内容、state 文件存在与提示行，但 `makeAdapter` 的模板有两个文件
（`installer-core.test.mjs:68` `plugin.txt`、`:69` `agents/a.txt`），断言只读了 `plugin.txt`
（`:237`、`:247-250`）；且第二段用了另一个 `tempDir`（`:243`）而不是同一 root 重跑，也没有比较
state 文件内容或 stdout 的其余行。真正锁住「其余文件与状态一致」的只有人工验证，不是测试。
不是行为缺陷——两条路径共用同一个 `install()`，实测 9 个产出文件 0 处差异——只是断言覆盖面偏窄。

- R2 open: 可把第二段改成「先快照 `bare` 下全部相对路径+内容哈希，再在同一 root 上补一次显式
  `install` 或换新 tempDir 后做全集比较」，并把 `.specrune/.state/plugins/fake.json` 的内容也纳入。
- R2 deferred: nit 且不改变验收结论；本轮不写代码（check 角色只允许写台账），留给后续整理。

### F8 · nit · plugins/dsh/src/install.mjs:96-98

Evidence: `--help` 里写「安装（插件包自带 specrune CLI，不需要另装）: npm i -g specrune-dsh-host /
specrune-dsh install」。但 `plugins/dsh/package.json` 无任何 `dependencies`（已读全文，只有
`bin`/`files`/`dsh` 等字段），`.specrune/spec/backend/npm-distribution.md:18` 明写「**插件包不带
CLI**：不声明 `dependencies.specrune`」；`plugins/dsh/README.md:10-11` 说整机共用**一份**全局
`specrune`，`:24-25` 说缺失时安装器当场 `npm i -g` 补装本包版本，失败则非 0 退出并打印
命令（`plugins/dsh/src/install.mjs:257`）。同一份 help 的示例也仍是 `specrune-dsh install`，与
本轮统一的无参写法不一致。

- R2 open: 把该段改成「整机共用全局 specrune，缺失时安装器会补装」，示例与 README 对齐成
  `npm i -g specrune-dsh-host && specrune-dsh`；`plugins/dsh/panel/README.md:11-17` 同句同改。
- R2 deferred: pre-existing 文案（本 diff 只在 `:120` 追加了 `${DEFAULT_COMMAND_NOTE}`），
  不影响命令行行为；不在本任务 R5 要求的「根 README + 五个插件 README」范围内，建议并入后续
  文档整理，而不是在本轮扩大改动面。

## Rounds

### Round 1 — 2026-11-25

Diff: working tree vs HEAD（15 个跟踪文件，+151/−25）
Reviewer: specrune-check
Candidate: red
New: F1–F6
Verified: none

Notes:

- 本轮只写了本台账；未改代码 / 规范 / 任务其它文件，未提交。
- 独立复跑：`node --test npm/cli/test/installer-core.test.mjs` 40 pass；
  `node --test plugins/opencode/test/install.test.mjs` 35 pass；
  `node --test plugins/dsh/test/install.test.mjs` 54 pass；pi / claude / codex 三个 install 测试
  127 pass；`task npm:test` 106 tests / 105 pass / 1 skipped（既有 Windows 信号跳过）；
  `task lint`、`task test`、`task plugins:test`、`task build` 均 exit 0；
  `go test ./internal/cli -run "TestHelp|TestInitHelp"` ok；`go run ./cmd/specrune specs --check`
  pass；`go run ./cmd/specrune doctor` exit 0，仅 1 条既有「同一技能同时装在 global 与 project
  两处」告警。
- 行为核对（临时目录 + 真实 core / fake adapter）：`main([])` 与 `main(["install"])` 产出文件逐
  字节相同、stdout 除提示行外相同、stderr 相同；双 scope 已装时 `main([])` exit 1，stderr 与显式
  install 逐字节相同，不写盘、不触发 skills 安装；`--help` / `-h` / `help` exit 0、无提示行、零
  写盘；`status` 不写盘；`--dry-run` 零写盘；`-`、`--`、空串、`--version`、`--json` 等边界均为
  exit 2 或帮助且无写盘；`-g`、`--developer`、`--home`/`--profile`（含 `=` 形式）在无子命令下解析
  与显式 install 一致；codex 的 `-g` 纠正为 project 后，提示行显示纠正后的 scope。
- 环境副作用（已清理）：为验证 dsh 无参路径，在真实
  `%USERPROFILE%\.agents\skills\.specrune-managed.json` 留下过一条临时 extraRoot，已删除该条并复跑
  doctor 恢复 exit 0；仓库文件未受影响。
- F1 是本轮唯一 major，故 Candidate 记 red。

### Round 2 — 2026-11-25

Diff: working tree vs HEAD（16 个跟踪文件，+223/−38；另 5 个任务目录未跟踪）
Reviewer: specrune-check
Candidate: green
New: F7, F8
Verified: F1, F2, F3, F4, F5, F6

Notes:

- 本轮只写了本台账；未改代码 / 规范 / README / 任务其它文件，未提交。F7/F8 均为 nit 且已
  逐条给出 `- R2 deferred:` 理由，故全部 finding 已 terminal，Candidate 记 green。
- 门禁（全部本机实跑）：`task lint` → 0 issues；`task test` → exit 0（TestSpecCheckGate 实跑
  1.194s，`./...` 全绿）；`task npm:test` → 107 tests / 106 pass / 1 skipped（既有 Windows 信号
  用例跳过）；`task plugins:test` → exit 0，6 个测试文件合计 322 tests / 319 pass / 3 skipped；
  `cd core && go run ./cmd/specrune specs --check` → 通过，79 条文档示例，3 文件 / 699.8 KB；
  `go run ./cmd/specrune doctor` → exit 0，仅 1 条既有「同一技能同时装在 global 与 project 两处」
  告警；`go run ./cmd/specrune`（无参）→ exit 0 并打印帮助，与 Node 安装器无参=install 的分界
  一致。`node --check` 核心 + 五个 adapter + 五个测试文件 → exit 0；`git diff --check` 干净。
- 单文件计数：installer-core 41/41、global-cli 32 pass、dsh install 55/55、opencode install 35/35。
- 行为等价（真实 opencode adapter + fake CLI 提供 `--version` / `init` / `skills`，隔离 HOME 与
  两个临时项目）：`main([])` 与 `main(["install"])` 均 exit 0，各产出 9 个文件、文件集相同、
  内容 0 处差异，把临时路径归一化后 stderr 逐字相同，stdout 只多一条计划行。
- 双 scope 冲突（先 global 装好，再 `--force` 往另一个项目装 project，然后无参）：`main([])` 与
  `main(["install"])` 均 exit 1，归一化后 stderr 逐字相同；无参那次 stdout 带计划行。
- help 只读：`--help` / `-h` / `help` 在五个真实 bin 上均 exit 0、stderr 空，cwd 与临时 home
  零写盘；五份帮助都含 `DEFAULT_COMMAND_NOTE` 整句且不含 `undefined`。
- `--dry-run`：opencode `--dry-run`、`-g --dry-run`、codex `--dry-run`（`-g` 纠正为 project）、
  dsh `--dry-run`（含 `--home` / `--profile` 覆盖）均 exit 0，提示行只打印计划，项目零文件，
  临时 home 里只有 Node 自建的 `AppData/Roaming` 空目录。
- 边界：`bogus`、`--bogus`、`--scope`（缺值）、`--scope bad`、`--json`、`status --dry-run` 均
  exit 2 并打用法；`-g` 无参得 scope=global；已有 global 时无参沿用 global、只补项目
  `.specrune/`；dsh 显式 `--scope project` 被纠正为 global 并给告警。
- 环境副作用：真实 `%USERPROFILE%` 未被碰——`~/.dsh` 不存在、
  `~/.config/opencode/specrune-install.json` 不存在、`~/.agents/skills/.specrune-managed.json`
  的 mtime 未变；所有验证都在 `%TEMP%` 下的临时目录完成。仓库内只有 `dist/`（gitignore，
  `git check-ignore dist` exit 0）是旧文案的构建产物，不属跟踪改动。
Verdict: green
Confirmation: 主会话确认 Round 2 的 Candidate 与证据链——F1–F6 全部 verified，F7/F8 为本轮新增
nit 且已 deferred（frozen 结论：都不改变验收标准，F8 是 pre-existing 文案）。任务可进入 Phase 3。
Open: F7（等价用例断言面窄）、F8（dsh help 与 panel README 仍称「插件包自带 CLI」，与
`npm-distribution.md:18` 矛盾）留作后续文档整理，不阻塞本任务归档。
