# 评审台账

> 每轮一个 fresh 的 `specrune_check`；`Candidate` 由 check 子代理记录，`Verdict` 只由主会话写。

## Findings

### F1 · minor · plugins/dsh/panel/lib/index.js:1225-1257
Evidence: clone 路由用 readdir 前后差集定落点。若用户 clone 到一个**已存在的空目录**（`git clone <url>` 允许落进已存在空目录），clone 成功但 `added.length === 0`，路由走到 `if (!dir)` 返回 500「无法从磁盘判定落点」。行为上符合 R3「不可判定时给出可读错误而不是静默 init 到错目录」，但结果是磁盘上已 clone 成功、向导却报失败，用户需手动处理这个已落盘的目录。
- R1 open: 属可接受的设计取舍（宁可报错不猜），未达 major 门槛；记录供主会话决定是否要在错误文案里提示「目录可能已 clone，请手动选择」。
- R2 open: 未变文件，现状与 R1 一致，维持 open（可接受取舍）。
- R3 open: 未变文件（`index.js` clone 路由差集 + `!dir` → 500 仍在 1369-1377 段），维持 open；非阻塞。
- R4 open: `index.js` clone 路由自 Round 3 未变（`git log a56eddfd..HEAD` 仅 `3ed37aca` 一次超时改动，diff 空）。现场复核：readdir 差集在 1232/1239，`added.length===1`→取该目录 1243-1244，`>1`→500 1245-1251，`!dir`→500 1258-1264。行为与 R1 裁定取舍一致（克隆已落盘但 `added.length===0` 时报 500）。维持 open、非阻塞。（附注：R3 记录的行号 1369-1377 已随文件演进漂移，当前实际为 1225-1266 段；不影响结论。）

### F2 · nit · plugins/dsh/test/wizard-chain.test.mjs:94-101
Evidence: 源码守卫用正则 `chain\(\s*steps\(\s*\[` 抓数组误传。若未来有人把 `chain(steps(...))` 拆成多行或经中间变量调用（如 `const s = steps([...]); chain(s)`），正则会漏抓。当前调用形态可覆盖，属将来脆弱点。
- R1 open: nit，不影响当前验收。
- R2 open: 未变文件，正则 `chain\(\s*steps\(\s*\[` 仍在 96 行，维持 nit。
- R3 open: 未变文件（Round 2 后 `wizard-chain.test.mjs` 无改动，正则仍在 96 行），维持 nit；非阻塞。
- R4 open: `wizard-chain.test.mjs` 自 Round 3 未变（`git log a56eddfd..HEAD -- wizard-chain.test.mjs` 为空），源码守卫正则 `chain\(\s*steps\(\s*\[` 仍在 96 行。仍属「多行/中间变量误传会漏抓」的将来脆弱点，不影响当前验收。维持 nit、非阻塞。

### F3 · nit · .specrune/spec/backend/dsh-panel-state.md:92
Evidence: R2 记「测试形态沿用**下方**『真装配优先』」方向词错误（被引段在上方）。
- R2 open: nit，建议主会话改为按锚点引用。
- R2 fixed: 主会话把「下方」改为 `req:backend/dsh-panel-state#real-assembly-tests`（锚点引用）。
- R3 verified: 本轮核实第 92 行为 `测试形态沿用 req:backend/dsh-panel-state#real-assembly-tests「真装配优先」`，准确指向 `## 测试形态：真装配优先 {#real-assembly-tests}`（第 59 行），`specs --check` 通过。verified。

### F4 · nit · .specrune/spec/backend/dsh-panel-state.md:118
Evidence: 新增段 `#panel-deploy-to-runtime` 写 `**与 req:injection-chain#... 「永远走安装器、不要手工 cp」不冲突**`——`req:injection-chain#...` 是**字面省略号占位**，未指向 injection-chain 里真实存在的标题锚点（对应内容在 `injection-chain.md:170` 的「永远走安装器，不要手工 cp」，无显式 `{#anchor}`）。`specs --check` 通过（校验器未把 `#...` 判成坏引用），不影响代码行为与验收。
- R3 open: nit。规范文档非 check 子代理职责，仅报告；建议主会话改为引用真实锚点（或给 injection-chain 该节补一个 `{#...}` 锚点后引用），不阻塞。
- Fix(R3后 主会话): 已改为 `req:injection-chain#subagent-skill-guard`（该 bullet 属 `### 守护机制 {#subagent-skill-guard}`）。`specs --check` 复跑通过，需下一轮 fresh 复核。
- R4 verified: 复核当前 `dsh-panel-state.md:118` 写 `req:injection-chain#subagent-skill-guard 「永远走安装器、不要手工 cp」不冲突`。核对 `.specrune/spec/injection-chain.md`：`### 守护机制 {#subagent-skill-guard}` 在 147 行，其 bullet「两者都**永远走安装器，不要手工 cp**：manifest 的基线哈希会对不上…」在 170-171 行，确属该节（下一个 `###` 标题在 217 行 `{#budget-tier-guard}`，故 170 在 147 节内）。锚点真实存在且指向准确，`specrune specs --check` 通过（exit 0，无悬空引用）。verified。

### F5 · nit · .specrune/spec/backend/dsh-panel-state.md:130-141（#panel-git-timeout 节）
Evidence: 该节与提交信息把「clone / fetch / push」并列为「网络型 git 命令必须走 runGitLong」，但实发代码中**不存在任何 fetch / push / pull 调用点**（`grep '"fetch"\|"push"\|"pull"' index.js` 无命中），当前只有 `POST /specrune/project/clone` 一处 `runGitLong`（index.js:1233）。规范属「规则前瞻 + 现状说明」性质（明确写了「当前 .../clone 已走 runGitLong；其余快速查询仍用 runGit」），非事实错误，只是把尚不存在的命令提前列举为契约对象。
- R3 open: nit。不影响行为与验收；建议主会话或将来引入 fetch/push 时再校正措辞，不阻塞。
- Fix(R3后 主会话): 措辞已改为「网络型长命令（当前如 clone；将来若加 fetch/push 同理）」，契约段改为「网络型 git 命令（当前仅 clone；将来引入的 fetch/push 同样）」，不再把 fetch/push 声明为现存。需下一轮 fresh 复核。
- R4 verified: 复核当前 `dsh-panel-state.md:128` 为「网络型长命令会被 15s 掐断**（当前如 `clone`；将来若加 `fetch` / `push` 同理）」，`:131` 契约段为「网络型 git 命令（当前仅 clone；将来引入的 fetch / push 同样）必须走 `runGitLong`」，`:133` 仍写「当前 `POST /specrune/project/clone` 路由的 `git clone` 已走 `runGitLong`；其余快速查询仍用 `runGit`」。已明确把 fetch/push 归为「将来」，不再声明为现存命令。复核实发代码 `grep '"fetch"\|"push"\|"pull"' index.js` → 无命中（exit 1），与「当前仅 clone」一致。verified。

## Rounds

### Round 1 — 2026-11-14
Diff: working tree vs HEAD（`plugins/dsh/panel/lib/client.js`、`plugins/dsh/panel/lib/index.js`、新增 `plugins/dsh/test/wizard-chain.test.mjs`）
Reviewer: specrune-check (check-wizard-r1)
Candidate: green
Verdict: green（主会话裁定：无 blocker/major；F1/minor 为「宁可报错不猜」的可接受设计取舍，不阻塞；F2/nit 是将来脆弱点，不影响当前验收。本轮仅写台账，未改代码，green 成立）
New: F1, F2
Verified: none

Notes:
- 独立复跑全部验证命令，结果均绿：
  - `node --test plugins/dsh/test/wizard-chain.test.mjs` → 12 pass / 0 fail
  - `npm --prefix plugins/dsh test` → 180 pass / 0 fail（168 基线 + 12 新）
  - `node --check plugins/dsh/panel/lib/client.js` / `index.js` → OK
  - `grep -rn nextDir plugins/dsh/panel/lib` → 无命中（exit 1，clean）
- 变异测试确认测试有牙齿（在临时副本上做，事后恢复并以 sha256 校验工作树与原交付逐字节一致）：
  - 把 clone 调用点改回数组形态 `steps([...],[reg()])` + 恢复 nextDir → 源码守卫 2 条测试转红。
  - 把 `advanceDir` 优先级改成 `r.dir` 高于 `step.dir()` → 优先级测试转红。
- 逐条核对验收标准：
  - CR1/CR2（两 tab 不再抛 step.fn）：`steps` 委托 `buildSteps`，clone/create 均传单对象；`buildSteps` 对数组显式 throw。✓
  - CR3（落点契约唯一、nextDir 无残留）：`nextDir` 已删，`advanceDir`（step.dir() > r.dir > 保持 d）统一推进，grep 干净，测试守卫覆盖。✓
  - CR4（落点取自事实、不可判定报错）：clone 路由 readdir 差集 + `rev-parse --show-toplevel`，>1 新增或 0 可判定 → 500 错误不猜；create 路由返回真实 `{ok:true, dir}`。✓（见 F1 取舍）
  - CR5（可测纯单测 + 改坏即失败）：`buildSteps`/`advanceDir` 从源码真实区间提取求值，变异测试证其有牙齿。✓
  - CR6（local tab 不变）：diff 未触碰 local 按钮（加入清单/导入并加入/初始化并加入），`steps(localInit(),[reg()])` 单对象形态保留。✓
- DSH host 契约（`.specrune/spec/dsh-host.md`）：改动仅触及 panel 的 clone 路由与前端步骤装配，未触碰插件技能发现链接（`<home>/skills` 相对符号链接/junction）或 `specrune-goal` 宿主断言，无契约破坏。
- 本轮未编辑任何生产代码/规范/任务工件/模板；仅在临时副本做变异测试并恢复。唯一写入为本台账。

### Round 2 — 2026-11-14
Diff: working tree vs HEAD（同 Round 1 三个代码文件）+ 自 Round 1 后新增的规范段 `.specrune/spec/backend/dsh-panel-state.md` 的 `## 向导步骤链 {#wizard-chain}`（纯文档，无代码改动）
Reviewer: specrune-check (check-wizard-r2)
Candidate: green
Verdict: green（主会话裁定：Round 2 复核最终树，代码+规范全绿，无 blocker/major。F3/nit 已当场修复：把 `.specrune/spec/backend/dsh-panel-state.md` 的「下方」改为按锚点引用 `req:backend/dsh-panel-state#real-assembly-tests`，`specrune specs --check` 复跑仍通过。F1/minor、F2/nit 维持 open-but-not-blocking（Round 1 已裁定设计取舍/将来脆弱点，不影响验收））
New: F3
Verified: F1（carry forward，见下）, F2（carry forward，见下）

Notes:
- **F1 / F2 复核**：两者均针对未在 Round 2 改动的代码/测试，现状与 Round 1 记录一致——F1 的 clone 路由 readdir 差集 + `!dir` → 500 错误文案仍在 `index.js:1224-1256`；F2 的源码守卫正则 `chain\(\s*steps\(\s*\[` 仍在 `wizard-chain.test.mjs:96`，仍是「多行/中间变量误传会漏抓」的将来脆弱点。两条均未升级、未新增证据，维持 open（F1 minor 属可接受设计取舍；F2 nit 不影响验收）。按台账规则 open 非 terminal，故本 round 不自行宣布全绿，但这两条是 Round 1 主会话已裁定「不阻塞」的记录，Candidate 仍为 green。
- 独立复跑全部验证（当前最终树），结果均绿：
  - `node --test plugins/dsh/test/wizard-chain.test.mjs` → 12 pass / 0 fail
  - `npm --prefix plugins/dsh test` → 180 pass / 0 fail
  - `node --check plugins/dsh/panel/lib/client.js` → OK（exit 0）
  - `node --check plugins/dsh/panel/lib/index.js` → OK（exit 0）
  - `grep -rn nextDir plugins/dsh/panel/lib` → 无命中（exit 1，clean）
  - `specrune specs --check` → 通过：无悬空引用、无未被 index 收录的孤儿规范；`{#wizard-chain}` 段未引入坏链
- **核对新规范段与实发代码一致**（逐一比对）：
  - 签名 `buildSteps(init, hostSteps, extra)`（client.js:2022）与 `advanceDir(step,r,d)`（client.js:2032）名称、参数与实发一致；`steps()` 委托 `buildSteps(init, hostSteps(), extra)`（client.js:2181）一致。✓
  - 优先级「step.dir() > r.dir > 保持 d，空串视为未给出回退」与 `advanceDir` 实现一致（client.js:2032-2037）。✓
  - clone 路由 readdir 前后差集、唯一新增目录再跑 `rev-parse --show-toplevel`、多/零新增返回 500；create 返回 `{ok:true, dir}`（index.js:1290）——均与段描述一致。✓
  - 测试从 `#region wizard-chain-pure` 提取真实纯函数求值 + 源码守卫——与 `wizard-chain.test.mjs` 实现一致。✓
- **F3 · nit · .specrune/spec/backend/dsh-panel-state.md:92**
  Evidence: 新段结尾写「测试形态沿用**下方**「真装配优先」」，但被引用的 `## 测试形态：真装配优先 {#real-assembly-tests}` 位于本段**上方**（第 59 行，新段在第 70 行）。方向词「下方」应为「上方」，属文档事实性措辞错误，不影响 `specs --check`（锚点本身可用），也不影响任何代码行为。
  - R2 open: nit。规范文件的编辑不在 check 子代理职责内（skill 明确：不改规范，报告漂移由主会话决定是否走 specrune-update-spec），故仅记录，建议主会话把「下方」改为「上方」或改为按锚点 `#real-assembly-tests` 引用，不阻塞 green。
- 逐条复核验收标准（Round 2 无代码变动，结论沿用且现场复验）：
  - CR1/CR2（两 tab 不再抛 step.fn）：`buildSteps` 对数组 throw，clone/create 传单对象；12 条测试含源码守卫。✓
  - CR3（落点契约唯一、nextDir 无残留）：grep nextDir exit 1；advanceDir 统一。✓
  - CR4（落点取自事实、不可判定报错）：clone 路由差集 + rev-parse + 500；create 返回真实 dir。✓（F1 取舍）
  - CR5（可测纯单测 + 改坏即失败）：12 条测试全绿；Round 1 变异测试已证有牙齿，Round 2 复跑一致。✓
  - CR6（local tab 不变）：diff 未触碰 local 按钮。✓
- 未发现新的 blocker/major；生产代码相对 HEAD 与 Round 1 一致，无回归。本轮仅写台账，未编辑代码/规范/任务工件/模板。Candidate: green（F3 为文档 nit，不阻塞；F1/F2 为 Round 1 已裁定不阻塞的 open 记录，未升级）。

### Round 3 — 2026-11-14
Diff: HEAD 上自 Round 2 后的全部改动 = 提交 `3ed37aca`（`index.js` clone 超时修复：新增 `runGitLong`/`GIT_NET_TIMEOUT_MS=300_000`，clone 路由 `git clone` 改走 `runGitLong`）+ 提交 `d3c4f580`（规范 `dsh-panel-state.md` 增 `#panel-deploy-to-runtime`、`#panel-git-timeout` 两节，`injection-chain.md` 加面板指针）。`client.js`、`wizard-chain.test.mjs` 自 Round 2 基准 `a56eddfd` 起**无改动**（`git log a56eddfd..HEAD -- <两文件>` 为空）。
Reviewer: specrune-check (check-wizard-r3)
Candidate: green
New: F4, F5
Verified: F3

Notes:
- **F1 / F2 复核**（针对未变文件）：
  - F1（minor，clone→已存在空目录 `added.length===0` → 500）：`index.js` clone 路由自 Round 1 未变，差集 + `!dir` 分支仍在 1369-1377 段；Round 1 已裁定为「宁可报错不猜」的可接受设计取舍，维持 open、非阻塞。
  - F2（nit，源码守卫正则 `chain\(\s*steps\(\s*\[` 抓数组）：`wizard-chain.test.mjs` 自 Round 2 未变，正则仍在 96 行，维持 open、非阻塞。
- **F3 verified**：第 92 行现为 `测试形态沿用 req:backend/dsh-panel-state#real-assembly-tests「真装配优先」`，改为真实锚点引用，与 `## 测试形态：真装配优先 {#real-assembly-tests}`（第 59 行）一致，`specs --check` 通过。
- 独立复跑全部检查（HEAD 最终树），均绿：
  - `node --test plugins/dsh/test/wizard-chain.test.mjs` → 12 pass / 0 fail
  - `npm --prefix plugins/dsh test` → 180 pass / 0 fail
  - `node --check plugins/dsh/panel/lib/client.js` → OK（exit 0）
  - `node --check plugins/dsh/panel/lib/index.js` → OK（exit 0）
  - `grep -rn nextDir plugins/dsh/panel/lib` → 无命中（exit 1，clean）
  - `specrune specs --check` → 通过（无悬空引用/孤儿规范，62 条示例）
- **重点审克隆超时修复**（3ed37aca）：
  - `runExe` 签名 `(cwd, exe, args, timeoutMs = SPAWN_TIMEOUT_MS, logFile)`（index.js:468）——**第 4 参是 timeoutMs**，默认 15_000ms（`SPAWN_TIMEOUT_MS`，第 24 行）。`runGit = (cwd, ...args) => runExe(cwd, exe, args)` 不传 timeoutMs → 走默认 15s（正确）；`runGitLong = (cwd, ...args) => runExe(cwd, exe, args, GIT_NET_TIMEOUT_MS)` 正确把 300_000 传给第 4 参（正确）。两封装形态同为 `(cwd, ...args)`，一致。✓
  - `GIT_NET_TIMEOUT_MS = 300_000`（第 661 行）与本文件 npm 安装 `runExe(cwd, npm, npmArgs, 300_000)`（第 627 行）、update `run(..., 300_000, logFile)`（第 1111 行）**同量级一致**；定义为具名常量，无 magic number 隐患。✓
  - **仅 clone 一处改走 runGitLong**：grep 全文件 `await runGit(` 共 22 处，均为 `runGit(cwd, "subcmd", ...)` 形态（status/rev-parse/for-each-ref/worktree/merge/checkout/branch/init/remote 等），仅第 1233 行 clone 改用 `runGitLong(parent, "clone", url_)`；其余 22 个 runGit 调用形态未被误伤。✓（对照提交信息「clone/fetch/push」，代码中实无 fetch/push 调用点，见 F5。）
  - 结论：超时修复正确、最小侵入，符合 prd「不改 local/import 链」的 out-of-scope 约束。
- **规范两节 vs 实发代码一致性**：
  - `#panel-git-timeout`：`runGitLong`/300s/「clone 已走 runGitLong、其余快速查询仍用 runGit」与代码一致（index.js:1233 / 655-664）。✓
  - `#panel-deploy-to-runtime` 三层链路经现场核实路径均真实存在且一致：开发源 `plugins/dsh/panel/lib/`、全局包 `$(npm root -g)/specrune-dsh-host/panel/lib/`（=/opt/homebrew/lib/node_modules/specrune-dsh-host/panel/lib，独立 npm 安装）、运行时副本 `~/.dsh/specrune/panel/lib`（=/Users/Dae/.dsh/specrune/panel/lib）。三层 `index.js` 均已含 `runGitLong`（各 3 处），说明规范论断（改源不会自动跟到运行时、须经安装器）与当前部署状态一致。✓
  - **「勿手工 cp」矛盾已解释清楚，非真冲突**：injection-chain 禁手工 cp 是禁到**中立目录**（绕 manifest、哈希失配）；`#panel-deploy-to-runtime` 的手工同步是 cp 到**全局包源**（安装器输入），再由 `specrune-dsh install` 写中立目录，manifest 正常更新。两处口径一致，规范已显式说明理由。✓
- **F4 · nit · .specrune/spec/backend/dsh-panel-state.md:118**
  Evidence: `**与 req:injection-chain#... 「永远走安装器、不要手工 cp」不冲突**` 的 `req:injection-chain#...` 是字面省略号占位，未指向 injection-chain 里真实存在的标题锚点（对应内容在 `injection-chain.md:170`，无显式 `{#anchor}`）。`specs --check` 通过（校验器未把 `#...` 判坏引用），不影响代码/验收。
  - R3 open: nit。规范非 check 子代理职责，仅报告；建议主会话改为引用真实锚点（或先给 injection-chain 该节补 `{#...}`），不阻塞。
- **F5 · nit · .specrune/spec/backend/dsh-panel-state.md:130-141（#panel-git-timeout）**
  Evidence: 该节与提交信息把「clone / fetch / push」并列声明为「必须走 runGitLong 的网络型命令」，但实发代码**无任何 fetch / push / pull 调用点**（`grep '"fetch"\|"push"\|"pull"' index.js` 无命中），当前仅 clone 一处 runGitLong（index.js:1233）。属「规则前瞻 + 现状说明」措辞（已写明「当前 .../clone 已走 runGitLong；其余仍 runGit」），非事实错误，只是提前列举尚不存在的命令。
  - R3 open: nit。不影响行为/验收；建议将来引入 fetch/push 时校正，不阻塞。
- 逐条核对 prd 验收标准（HEAD 最终树，均有证据）：
  - CR1（Clone tab 不抛 step.fn、落真实目录）：`buildSteps` 对数组 throw；clone 调用点单对象；clone 路由 readdir 差集 + rev-parse + 500 兜底；12 条测试含源码守卫。✓
  - CR2（新建项目 tab 全链）：create 单对象 + create 路由返回 `{ok:true, dir: target}`（index.js:1299）。✓
  - CR3（落点契约唯一、nextDir 无残留）：grep nextDir exit 1；advanceDir 统一。✓
  - CR4（落点取自事实、不可判定报错）：clone 路由差集 + rev-parse + 500（多/零新增）；create 返回真实 dir。✓（F1 取舍）
  - CR5（可测纯单测 + 改坏即失败）：12 条测试全绿；Round 1 变异测试已证有牙齿。✓
  - CR6（local tab 不变）：diff 未触碰 local 三按钮；`steps(localInit(),[reg()])` 单对象保留；180 全绿。✓
- 跨层/契约：check.jsonl 指向 `.specrune/spec/dsh-host.md`（宿主插件中立目录/技能链接契约）；本轮改动仅触及 panel clone 路由超时与文档，未触碰技能发现链接、`specrune-goal` 宿主断言，无契约破坏。✓
- 本轮**未编辑任何生产代码/规范/任务工件/模板**；唯一写入为本台账。F4/F5 均为 nit（文档引用精度 / 措辞前瞻），无新 blocker/major。**Candidate: green**（F1/F2/F4/F5 均 minor/nit 且 F1/F2 为历史已裁定不阻塞；F3 已 verified；无代码改动回归）。

### Round 4 — 2026-11-14
Diff: working tree vs HEAD，仅两处改动——`.specrune/spec/backend/dsh-panel-state.md`（F4 把 `#panel-deploy-to-runtime` 的 `req:injection-chain#...` 改为 `req:injection-chain#subagent-skill-guard`；F5 把 `#panel-git-timeout` 节「clone/fetch/push」措辞改为「当前如 clone；将来若加 fetch/push 同理」/「当前仅 clone；将来引入的 fetch/push 同样」）+ `review.md`（本台账）。**无代码改动**：`git log a56eddfd..HEAD -- client.js wizard-chain.test.mjs` 为空；`index.js` 仅 `3ed37aca`（Round 3 已审的超时修复）。
Reviewer: specrune-check (check-wizard-r4)
Candidate: green
Verdict: green（主会话裁定：Round 4 fresh 复核，无代码改动，F4/F5 均 verified，无新 blocker/major。F1/minor、F2/nit 为历史已裁定可接受的 open 项，不阻塞。至此代码 9ce62328+3ed37aca、测试、规范 d3c4f580+本轮措辞修正 全部绿。用户已实测 clone 与新建项目均正常。）
New: none
Verified: F4, F5

Notes:
- **F1 复核**：`index.js` clone 路由自 Round 3 未变，差集 + `!dir` → 500（现 1258-1264；R3 记账行号已漂移，行为一致）维持 open、minor、非阻塞。
- **F2 复核**：`wizard-chain.test.mjs` 自 Round 3 未变，正则 `chain\(\s*steps\(\s*\[` 仍在 96 行，维持 open、nit、非阻塞。
- **F4 verified**：`dsh-panel-state.md:118` 现为 `req:injection-chain#subagent-skill-guard`；`injection-chain.md:147` 有 `### 守护机制 {#subagent-skill-guard}`，其 170-171 行 bullet「永远走安装器，不要手工 cp」确在该节（下个 `###` 在 217 行）。锚点真实、指向准确。
- **F5 verified**：`dsh-panel-state.md:128/131` 措辞已把 fetch/push 归为「将来」，不再声明为现存；`grep '"fetch"\|"push"\|"pull"' index.js` 无命中（exit 1），与「当前仅 clone」一致。
- 独立复跑全部检查（HEAD 最终树 + 本轮规范措辞），均绿：
  - `node --test plugins/dsh/test/wizard-chain.test.mjs` → 12 pass / 0 fail
  - `npm --prefix plugins/dsh test` → 180 pass / 0 fail
  - `node --check plugins/dsh/panel/lib/client.js` → OK（exit 0）
  - `node --check plugins/dsh/panel/lib/index.js` → OK（exit 0）
  - `grep -rn nextDir plugins/dsh/panel/lib` → 无命中（exit 1，clean）
  - `specrune specs --check` → 通过（exit 0，无悬空引用/孤儿规范，62 条示例）；F4 新锚点可解析。
- **自 Round 3 以来无代码改动**：`git status` 仅两个 M 文件（规范 + 台账）；`git diff` 内容确认仅 F4/F5 措辞与台账追加，未触任何生产代码。
- 逐条复核 prd 验收（代码未变，结论沿用且现场复验）：CR1–CR6 均有证据（`buildSteps` 对数组 throw、clone/create 单对象调用点、clone 路由差集+rev-parse+500、create 返回 `{ok:true,dir}`、12 条测试含源码守卫、grep nextDir 干净、local 三按钮未触、180 全绿）。✓
- 跨层/契约：check.jsonl 指向 `.specrune/spec/dsh-host.md`；本轮仅规范措辞与台账改动，未触碰宿主技能发现链接、`specrune-goal` 断言，无契约破坏。✓
- 按 rubric 无新 finding 依据（未引入新标准；F1–F5 均已登记且为 minor/nit）。**本轮仅写台账，未编辑代码/规范/任务工件/模板。Candidate: green**（F1/F2 为历史已裁定不阻塞的 open；F4/F5 本轮 verified；无新 blocker/major；无代码回归）。
