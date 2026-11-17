# Review ledger — 11-16-pr111-fixes

## Findings

### F1 · minor · .specrune/spec/backend/dsh-panel-state.md:118
Evidence: deploy 节断言「与 req:injection-chain#subagent-skill-guard 「永远走安装器、不要手工 cp」不冲突：那条禁止的是手工 cp 到**中立目录**」。但本分支
`.specrune/spec/injection-chain.md#subagent-skill-guard`（147–160 行）只有「测试锁断言」与「技能三处副本逐字节一致」，全文没有「安装器」「手工 cp」
字样——那两条 bullet（含 panel 段）是主线 11-14 才加的，本分支没有。锚点能解析（`specs --check` 绿），但被引的条文在本分支不存在。
同段 :129「补的闸：一个部署漂移守卫测试」在本分支也没有对应文件（主线是 `plugins/dsh/test/deploy-drift.test.mjs`，本分支 `ls` 无此文件），
「补的闸」读起来像已经存在。
- R1 deferred: 属规范准确性（AC#4 点名核对的落点优先级 / 300s / 部署链路三项均与代码一致，不影响其成立）。二选一即可：① 删掉该引用半句，
  「补的闸」改成「应补的闸（本分支尚未加）」；② 连同主线 injection-chain 的两条 bullet 一并搬来（超出本任务范围）。
- R2 open（minor，部分修复）：:118 的 `req:injection-chain#subagent-skill-guard` 引用确已删除，`specs --check` 绿。
  但「**那条约定**」在本分支仍无出处——`grep -rn "手工 cp" .specrune/spec/` 只命中本句自身；该条文出自 `a441e669`
  （`git branch --contains a441e669` → 仅 `fix/panel-wizard-step-fn`），本分支 `injection-chain.md#subagent-skill-guard`
  （147–158）全文无「安装器」「手工」字样。括号里的机制解释与代码一致（`install.mjs:773-798` `statusFiles` 用
  `current === (entry.sha256 ?? templates.get(path))` 判 `modified`，install 跳过保留），故语义可理解、不产生错误结论，
  但形式上仍是「引用本分支不存在的内容」，与阻断2 同类。同段另两处也未动：:129「**补的闸**：一个部署漂移守卫测试」
  读作已存在（本分支无 `plugins/dsh/test/deploy-drift.test.mjs`，`find . -name 'deploy-drift*'` 空），且同句
  「比对 ①/②/③ 三层」的编号在 :107-111 表格里并不存在；:124「（根因，2026-11-14 break-loop）」在本分支亦无对应记录
  （11-14 归档目录与 `.specrune/sessions/` 均无 break-loop 产出，后者最新只到 2026-11-12）。
  最小修法（3 处，均在本规范内）：① :118 去掉「与「不要手工 cp 到中立目录」不冲突」的预设，改成自足提醒
  「注意：不要手工 cp 到**中立目录**（绕过 manifest，哈希对不上会被下次安装判成用户改动而保留）」；
  ② :129「补的闸」→「应补的闸（本分支尚未加）」；③ :129「①/②/③ 三层」→「上表三层」或给表格加编号。
- R3 verified：三处最小修法全部落实，悬空指代消除。① :118 现为「**注意不要手工 cp 到中立目录**：那会绕过 manifest，
  哈希对不上被下次安装判成用户改动而保留」——「那条约定」不再指向别处，`grep -rn "手工 cp" .specrune/spec/` 只命中本句自身；
  机制在 `npm/cli/lib/installer-core.mjs:1071-1090` 有依据（磁盘哈希 ≠ 模板且 ≠ manifest 记录 → 进 `skipped` 保留），
  `plugins/dsh/src/install.mjs:110` help 亦写「--force install 覆盖被改过的中立文件」（唯一不精确处见 F10）。
  ② :128「应补的闸（本分支尚未加）」——`find . -name 'deploy-drift*'` 空，本分支确无该守卫测试。
  ③ :129「比对 上表三层」——`grep -n "①\|②\|③"` 已无命中；上表（:107-111）确为三行：开发源 / 全局 npm 包 / 运行时副本。
  残余：:124「（根因，2026-11-14 break-loop）」的出处仍不可核验，另记 F11。

### F2 · minor · Taskfile.yml:71
Evidence: 新增 `plugins/dsh/panel/test/clone-route.test.mjs` 未列入 `plugins:test`（该行只列 `panel/test/package.test.mjs` 与
`panel/test/source.test.mjs`）。`.github/workflows/release.yml` 的三个测试步骤是 `task test` / `node --test npm/...` /
`task plugins:test`，都不跑 `npm --prefix plugins/dsh test` → 阻断1 的回归测试不在任何自动门禁里。
既有 `hosts.test.mjs`、`wizard-chain.test.mjs` 同样缺席（主线 Taskfile 也如此），属既有模式而非本任务引入的回归；修法是一行。
- R1 deferred: 不阻断（prd AC#7 指定的必跑命令 `npm --prefix plugins/dsh test` 确实跑到它，127 全绿）。是否顺手加一行交主会话决定。
- R2 deferred（维持）：`Taskfile.yml:70-71` 的 `plugins:test` 仍只列 `panel/test/package.test.mjs` 与
  `panel/test/source.test.mjs`；`clone-route.test.mjs`（连同既有 `hosts.test.mjs`、`wizard-chain.test.mjs`）不在任何发布门禁。
  主会话决定交 PR#112 统一处理，本轮不动。
- R3 deferred（维持）：`Taskfile.yml:71` 仍是 `node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs`，
  无 `clone-route.test.mjs`；本任务按既定决定交 PR#112。

### F3 · minor · plugins/dsh/panel/lib/index.js:1295,1307
Evidence: 同类缺陷残留——create 路由 `git init` 失败返回 `{ exitCode, err }`（无 `ok:false`/`error`），gitinit 路由的 `git init` / `commit`
失败同样。`client.js:2075` 的判定接不住，于是「✓ 创建项目目录」「✓ 初始化 git」照记，与阻断1 是同一类。prd 的 Out of Scope 明确
「不改其它 tab 行为」，故只记录。
- R1 deferred: 建议另开任务按同一返回契约补齐（克隆路由的成功/三种失败已统一，这两个路由是最后的例外）。
- R2 deferred（维持）：`index.js:1295`（create 的 `git init`）、`:1298`（`remote add`）、`:1306` 起（gitinit 的 init/commit）
  仍是 `{ exitCode, err }`，无 `ok:false`/`error`，与刚修好的 clone 路由同形；prd Out of Scope 明确「不改其它 tab 行为」。
- R3 deferred（维持）：`index.js:1295`（create 的 `git init`）、`:1298`（`remote add`）、`:1306`（gitinit 的 init）、
  `:1309`（gitinit 的 commit）仍只回 `{ exitCode, err }`；代码自 Round 1 未变。

### F4 · minor · ~/.dsh/specrune/panel/lib/index.js（运行时副本）
Evidence: 运行时副本仍是旧版：`diff` 与仓库源只差本 diff 的两处（失败分支无 `ok:false`、文案无「目录可能已 clone」）。按本任务刚补的
`#panel-deploy-to-runtime` 自己的契约，真实 GUI 行为要部署后才变。prd AC#2 允许「代码路径证据」（已满足），故不阻断。
- R1 deferred: 收工前应把源同步进全局包 → `specrune-dsh install --force` → 重启 DSH，并在真机点一次 clone 失败场景。
- R2 deferred（维持，附新观察）：`diff -u plugins/dsh/panel/lib/index.js ~/.dsh/specrune/panel/lib/index.js` 仍只差本 diff
  两处；全局包 `$(npm root -g)/specrune-dsh-host/panel/lib/index.js` 也仍是旧版——两层都未部署。另：运行时副本的
  `client.js` 反而比仓库源**新**（含 11-15 的 `.sp-actions` 窄屏 CSS，副本 11-15 19:24 vs 仓库源 HEAD 版），
  部署漂移是双向的，正好印证 :129 说的「应补的闸」有价值。
- R3 deferred（维持）：`~/.dsh/specrune/panel/lib/index.js`（mtime 11-15 12:22）与
  `$(npm root -g)/specrune-dsh-host/panel/lib/index.js`（11-15 18:43）都仍无本 diff（`diff` 只差本轮两处）；
  按本任务自己补的 `#panel-deploy-to-runtime`，真实 GUI 行为要部署后才变。

### F5 · nit · plugins/dsh/specrune-dsh-host-0.1.0.tgz
Evidence: 184 KB 未跟踪 tgz（11-15 18:43，早于本任务），`.gitignore` 未覆盖 → `git add -A` 会把它带进 PR #111。
- R1 deferred: 提交前删掉或加 ignore。
- R2 deferred（维持）：`plugins/dsh/specrune-dsh-host-0.1.0.tgz` 仍在（184695 B，11-15 18:43），`.gitignore` 未覆盖。
- R3 deferred（维持）：大小/时间不变，`.gitignore` 仍无 tgz 规则；提交时注意别 `git add -A` 带进去。

### F6 · nit · plugins/dsh/panel/test/clone-route.test.mjs:77-83
Evidence: `fakeGit` 写 `#!/bin/sh` 脚本 + `chmod 0755`，Windows 下 `execFile` 跑不了无扩展名脚本。与同目录既有
`hosts.test.mjs:96,136,189` 同一写法，属既有约定。
- R1 deferred: 与既有测试一致，暂不改。
- R2 deferred（维持）：`fakeGit` 仍写 `#!/bin/sh` + `chmod 0755`；另 `boot()` 的 `resolveExecutable` 用
  `env.PATH.split(":")` 分割，Windows 的 `;` 分隔同样不适用——与既有 `hosts.test.mjs` 同一约定，不新开 id。
- R3 deferred（维持）：测试文件自 Round 1 未变（mtime 15:30），`fakeGit` 仍是 `#!/bin/sh` + `chmod 0755`。

### F7 · nit · plugins/dsh/panel/test/clone-route.test.mjs:74
Evidence: `mkdtemp` 目录不清理（`hosts.test.mjs` 用 `rmSync` 清理），每跑一次留 4 个临时目录（含真 git 仓库）。
- R1 deferred: 只影响 /tmp 体积。
- R2 deferred（维持）：4 处 `mkdtempSync` 仍不清理（每跑一次留 4 个临时目录，含真 git 仓库）。
- R3 deferred（维持）：未变。

### F8 · nit · .specrune/tasks/11-16-pr111-fixes/prd.md:40-46
Evidence: 7 条 AC 仍全是 `[ ]`，而实现已完成（归档任务 11-14 的 prd 用 `[x]`）。
- R1 deferred: 收尾前对齐勾选。
- R2 verified：`prd.md:40-46` 七条 AC 现全部 `[x]`，逐条复核与代码/测试/命令输出一致（见 Round 2 AC 表）。
- R3 复核：`prd.md:40-46` 七条仍全部 `[x]`，本轮独立复核后与代码/测试/命令输出一致（见 Round 3 AC 表）。

### F9 · nit · .specrune/tasks/archive/2026-11/11-14-panel-wizard-step-fn/prd.md:35,38
Evidence: R5 把「真 git E2E 见 review Round 1/2」改成「见会话记录/本地实测（review Round 1/2 无 E2E 记录）」。
独立核验：`.specrune/sessions/` 最新只到 `20261112T183851-816c.md`（无 2026-11-14 会话记录）；11-14 的 review.md 全文
无 `E2E`/`真 git`/`alias` 命中；其 Round 4 只有一句「用户已实测 clone 与新建项目均正常」；11-14 implement.md:8,23
两处手工验证仍写「未做：无浏览器」。即「clone 到 my-alias-dir → rev-parse 得真实根」这个具体场景在本仓库仍无可核验记录。
- R2 deferred: nit，不影响代码与 7 条 AC（R5 不是 AC）。收尾时建议改成可核验说法：「用户 2026-11-14 在真实 GUI 手工实测
  clone 与新建项目正常（11-14 review Round 4），无脚本化 E2E 记录」。
- R3 deferred（维持）：`.specrune/sessions/` 最新仍为 `20261112T183851-816c.md`，11-14 归档目录无 E2E 记录；11-14/prd.md 的两处措辞自 Round 2 未变。

### F10 · nit · .specrune/spec/backend/dsh-panel-state.md:118
Evidence: 「哈希对不上被下次安装判成用户改动而**保留**」只在**不带 `--force`** 的 install 下成立。规范 :114 自己推荐的部署命令是
`specrune-dsh install --force`，而 `npm/cli/lib/installer-core.mjs:1075` 是 `if (oursUnmodified || opts.force)`：带 `--force` 时
被改过的中立文件会被**覆盖**（`oursUnmodified` 为假 → `forced.push` + 写 `.bak`，:1076-1083），`plugins/dsh/src/install.mjs:110`
的 help 也写「--force install 覆盖被改过的中立文件」。手工 cp 到中立目录真正持久的后果是 manifest 条目丢失
（`skipped` 不进 `nextFiles`，`installer-core.mjs:1566`）+ `status` 把它报成「已修改」（`plugins/dsh/src/install.mjs:773-798` `statusFiles`）。
- R3 deferred: 属措辞精度，不影响 AC#4 点名的三项（落点优先级 / 300s / 部署链路）。收尾可改成「默认 install 会跳过它（`--force` 才覆盖并留 `.bak`），manifest 条目也会丢」。

### F11 · nit · .specrune/spec/backend/dsh-panel-state.md:124
Evidence: 「（根因，2026-11-14 break-loop）」在本仓库无可核验产出：`grep -rn "break-loop" .specrune/` 只命中
`.specrune/.backup-2026-10-29T18-39-09/`；11-14 归档目录只有 prd/design/implement/review/task/jsonl；`.specrune/sessions/` 最新
`20261112T183851-816c.md`（无 11-14 会话）。Round 2 已提到这点但未列入其 3 处最小修法，故本轮仍未动。11-14 `review.md:126-127`
有「三层链路现场核实」与「勿手工 cp 矛盾已解释清楚」记录，可作该段内容的依据，只是「break-loop」这个出处标签查不到。
- R3 deferred: nit，不影响 AC。收尾可删「，2026-11-14 break-loop」或改成「（2026-11-14 复盘）」。

### F12 · nit · .specrune/tasks/11-16-pr111-fixes/implement.md:15
Evidence: 「`dsh-panel-state.md` 68 → 145 行」实际 **144 行**（`wc -l` = 144；`git diff --stat` = +76，68+76=144）。Round 1 的 F1
措辞修复比搬入时少了一行。纯文档数字，不影响实现与 AC。
- R3 deferred: 收尾把 145 改成 144 即可。另：`implement.md:24-25` 的「inline 修复 2（F1）」只记了第一轮「删锚点、改自足表述」，
  未记第二轮的 3 处措辞修法——与实际执行记录有出入，可一并补一句。

## Rounds

### Round 1 — 2026-11-16

Diff: working tree vs HEAD（`b606cd67`）——`.specrune/spec/backend/dsh-panel-state.md` +77、`.specrune/tasks/archive/2026-11/11-14-panel-wizard-step-fn/prd.md` ±4、
`plugins/dsh/panel/lib/index.js` +15/-4、新增 `plugins/dsh/panel/test/clone-route.test.mjs`（149 行）。
Reviewer: specrune-check
Candidate: green
Verdict: green（主会话裁定。Round 1 fresh 复核：7 条 AC 全 ✅，无 blocker/major。阻断1 经变异验证（改回旧形态第 3 条转红），阻断2 三节与代码逐条对上，inline 改写合理。F2-F8 均 deferred。127 tests 全绿、specs --check 通过、Go 闸门 ok。）
New: F1, F2, F3, F4, F5, F6, F7, F8
Verified: none（首轮）

#### AC 核对（prd 7 条）

| # | AC | 结果 | 证据 |
|---|---|---|---|
| 1 | clone 非零退出返回 `ok:false` + 可读 `error`（含退出码） | ✅ | `index.js:1240-1244`：`ok:false` + `clone 失败（git 退出码 ${r.exitCode}）：${(r.err \|\| r.out).trim().split("\n").slice(-3).join(" ")}`，保留 `exitCode/out/err`；`runExe` 恒返回字符串 `out/err`（`index.js:553-557`），拼串不会因 undefined 抛错 |
| 2 | 前端拿到 `ok:false` 会抛错 | ✅（代码路径证据） | `client.js:2075` `if (r.ok === false \|\| r.error) throw new Error(...)`；`client.js:69` `api.post` 只 `.json()` 不看状态码；clone 调用点唯一（`client.js:2238`） |
| 3 | 三节规范齐 | ✅ | 145 行 = 68 + 77；`#wizard-chain`(70)、`#panel-deploy-to-runtime`(96)、`#panel-git-timeout`(133) |
| 4 | 三节内容与代码一致 | ✅（附 F1） | 见下方「规范抽验」 |
| 5 | 落点判定有测试：唯一新增 / 多新增报错 / clone 失败 | ✅ | `clone-route.test.mjs` 4 条：唯一新增 200+真落点、多新增 500+`/多个目录/`、clone 失败 500+`ok:false`+`/clone 失败/`+`/128/`+`/does not exist/`、零新增文案 |
| 6 | 已存在空目录 500 文案含「目录可能已 clone」 | ✅ | `index.js:1272` + 测试第 4 条 |
| 7 | `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过 | ✅ | 127 pass / 0 fail（HEAD 基线 123 → +4，无其它回归）；`specs --check` exit 0 |

#### 规范抽验（AC#4）

- `buildSteps`（`client.js:2022`，`Array.isArray(init)` 显式 throw）/ `advanceDir`（`client.js:2032`，`step.dir() > r.dir > d`，空串回退）在
  `#region wizard-chain-pure`（2017–2038）内，与规范文字逐条对得上；`steps(init, extra)` 签名见 `client.js:2181`。
- clone/create 调用点确为单对象形态（`client.js:2237-2242`、`2245-2250`）；`local` 仍是 `steps(localInit(), [reg()])`（2233）。
- `nextDir` 已删：`grep -rn nextDir plugins/dsh/panel/lib` exit 1；`wizard-chain.test.mjs` 有源码守卫。
- `runGitLong` + `GIT_NET_TIMEOUT_MS = 300_000` 在 `index.js:661-665`，clone 路由走它（1233）；其余查询仍 `runGit`；npm 安装同样用 `300_000`（627）。
  本分支无 `fetch`/`push` 调用，规范「当前仅 clone」准确。
- 部署链路：`install.mjs:213` `neutralDir = join(home, "specrune")`，panel 中立文件 `panel/lib/*`、profile 链接 `link:<neutral>/panel`（582）；
  `~/.dsh/specrune/specrune-install.json` 确有 `files[].sha256`（含 `panel/lib/client.js`、`panel/lib/index.js`）；全局包
  `$(npm root -g)/specrune-dsh-host/panel/lib/{client.js,index.js}` 存在（本机 `/opt/homebrew/lib/node_modules`）；`install.test.mjs:242-257`
  确断言中立文件与包源逐字节一致。规范表格三层与代码一致。
- 主会话 inline 改写两处**判断合理**：本分支既无 `plugins/dsh/test/deploy-drift.test.mjs`，`guides/quality-guidelines.md` 也无
  `#deploy-verify-not-just-green` 锚点（主线 `fix/panel-wizard-step-fn` 才有）——若原样搬入，`specs --check` 会报悬空引用；改写后保留了
  「三层链路 / 断链点在开发源→全局包 / 手工 diff 逐字节自查」这些关键信息，只丢了具体路径与锚点。

#### 阻断1 变异验证（测试是否真锁住）

把副本 `lib/index.js` 的失败分支改回 `{ exitCode, out, err }` 后跑 `clone-route.test.mjs`：第 3 条红
（`ok` 期望 `false` 实得 `undefined`）。再叠加把文案改回无「目录可能已 clone」，第 4 条也红。→ 测试对 R1/R4 都是变异敏感的，不是空转断言。

#### 命令输出

- `npm --prefix plugins/dsh test` → `tests 127 / pass 127 / fail 0`（4 条 clone-route 均在其中且绿）
- `specrune specs --check` → exit 0（「没有悬空引用，也没有未被 index 收录的孤儿规范文件」）
- `node --check plugins/dsh/panel/lib/index.js`（及 client.js、clone-route.test.mjs）→ OK
- `cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1` → `ok specrune/internal/specrune 0.491s`
- `task plugins:test` → 3 条红（opencode/pi/claude/codex 的 `install.test.mjs` 平台包解析与 project-scope 用例）；在 HEAD 干净副本
  （`git archive HEAD`）上同样 3/3/1/1 红 → **既有环境失败，与本 diff 无关**（本 diff 未碰这些插件）。

Notes: 阻断1（`ok:false` 真被前端接住，测试变异敏感）、阻断2（三节齐且与代码一致）均判为真修好；仅剩 4 条 minor（F1-F4，其中 F1 是规范
引用错位、F2 是门禁清单缺一行、F3 是同类缺陷残留、F4 是尚未部署）与 4 条 nit，全部 deferred，无 blocker/major。本轮未编辑代码/规范/任务工件。

## Round 1 后的修复（主会话 inline）

- **F1 fixed（minor）**：`dsh-panel-state.md:118` 的
  `req:injection-chain#subagent-skill-guard「永远走安装器、不要手工 cp」` 在本分支
  `injection-chain.md` 里没有那句（主线才加的），锚点能解析但条文不存在。
  改为自足表述「**与「不要手工 cp 到中立目录」不冲突**」，不再引用该锚点。
  验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 127/127。需下一轮 fresh 复核。
- **F2（minor，Taskfile plugins:test 不含新测试）**：留给 PR#112 统一处理
  （#112 的评审项明确要求把新测试加进发布闸门，在那里一次改完更一致）。
- **F5-F8（nit）**：deferred。提交时会注意不带 tgz（F5）。

## Round 2 — 2026-11-16（fresh）

Diff: 基线同 Round 1（`b606cd67`）。相对 Round 1 的新改动：`.specrune/spec/backend/dsh-panel-state.md:118-122` 的
F1 措辞修复（删掉 `req:injection-chain#subagent-skill-guard` 引用）、`prd.md:40-46` 七条 AC 勾选（F8 修复）、
新增任务工件 `implement.md`；`plugins/dsh/panel/lib/index.js` 与 `clone-route.test.mjs` 自 Round 1 起未再变
（mtime 15:31 / 15:30，早于 Round 1 记录 16:05）。
Reviewer: specrune-check
Candidate: red
Verdict: （主会话裁定）
New: F9
Verified: F8（F1 部分修复仍 open；F2-F7 维持 deferred）

### AC 复核（prd 7 条，独立验证）

| # | AC | 结果 | 本轮证据 |
|---|---|---|---|
| 1 | clone 非零退出返回 `ok:false` + 可读 `error`（含退出码） | ✅ | `index.js:1240-1244`：`ok:false` + ``clone 失败（git 退出码 ${r.exitCode}）：…``，保留 `exitCode/out/err`；`runExe` 恒返回字符串 `out/err`（:552-557），拼串不会因 undefined 抛错 |
| 2 | 前端拿到 `ok:false` 会抛错 | ✅（代码路径证据） | `client.js:2075` `if (r.ok === false \|\| r.error) throw new Error(...)`；`api.post`（`client.js:68`）只 `.json()` 不看状态码；clone 调用点唯一（`client.js:2238`）；路由外层 catch（`index.js:1677`）对超时等异常也回 `{error}`，同样被接住 |
| 3 | 三节规范齐 | ✅ | 145 行 = 68 + 77；`#wizard-chain`(70)、`#panel-deploy-to-runtime`(96)、`#panel-git-timeout`(133) |
| 4 | 三节内容与代码一致 | ✅（附 F1） | 见下「规范抽验」 |
| 5 | 落点判定有测试：唯一新增 / 多新增报错 / clone 失败 | ✅ | `clone-route.test.mjs` 4 条；单文件跑 `tests 4 / pass 4` |
| 6 | 已存在空目录 500 文案含「目录可能已 clone」 | ✅ | `index.js:1272` + 测试第 4 条 |
| 7 | `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过 | ✅ | 127 pass / 0 fail；`specs --check` exit 0 |

### 规范抽验（AC#4）

- `buildSteps(init, hostSteps, extra)`（`client.js:2022-2027`，`Array.isArray(init)` 显式 throw）、`advanceDir`
  （`client.js:2032-2038`，`step.dir() > r.dir > d`，空串回退）都在 `#region wizard-chain-pure`（2017）内；
  `steps(init, extra)` 见 `client.js:2181`；local 仍 `steps(localInit(), [reg()])`（2233）；clone/create 为单对象（2237-2252）；
  `nextDir` 无命中。
- clone 落点：`index.js:1246-1276` readdir 差集 → 唯一新增 → `rev-parse --show-toplevel` 修正 → 多/零新增 500；
  create 返回 `{ok:true, dir}`（1300）。与规范 87-90 行逐条对上。
- 部署三层：`install.mjs` 写中立目录 `~/.dsh/specrune/`；`install.test.mjs:242-257` 逐字节断言 `panel/lib/client.js`、
  `panel/lib/index.js` 与包源一致；`$(npm root -g)/specrune-dsh-host/` 是普通目录（非软链）；
  `~/.dsh/specrune/specrune-install.json` 含 `panel/lib/*` 的 sha256。与 :107-111 表格一致。
- 超时：`SPAWN_TIMEOUT_MS = 15_000`（:24）、`GIT_NET_TIMEOUT_MS = 300_000`（:661）、`runGitLong`（:662-665）、
  clone 走它（:1233）、npm 安装 `300_000`（:627）、超时文案 ``命令超时(${timeoutMs / 1000}s)，已终止``（:521）。
  规范 135-145 行准确。
- 规范 :92 引用的 `req:backend/dsh-panel-state#real-assembly-tests` 在本文件 :59 存在。

### 阻断1 / 阻断2 复核

- 阻断1：代码形态正确；4 条测试绿；Round 1 的变异验证在代码未变（mtime 15:31 < Round 1 记录 16:05）前提下仍有效。
- 阻断2：三节齐、逐条对代码（上）；F1 R2 指出 deploy 节仍有 3 处引用本分支不存在的内容。

### 命令输出

- `npm --prefix plugins/dsh test` → `tests 127 / pass 127 / fail 0`
- `node --test plugins/dsh/panel/test/clone-route.test.mjs` → `tests 4 / pass 4 / fail 0`
- `specrune specs --check` → exit 0（「没有悬空引用，也没有未被 index 收录的孤儿规范文件」）
- `node --check plugins/dsh/panel/lib/index.js` → OK（`client.js` 亦 OK）
- `cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1` → `ok specrune/internal/specrune 0.574s`

Notes: 本轮只写台账，未改代码/规范/任务工件。**F1 复核结论：修复只完成一半**——悬空锚点已删（`specs --check` 绿），
但「不要手工 cp 到中立目录」这条约定在本分支无依据（`grep -rn "手工 cp" .specrune/spec/` 只命中本句自身；条文出自
`a441e669`，`git branch --contains a441e669` 仅 `fix/panel-wizard-step-fn`），故 :118 仍是「无依据断言」；同段 :124
「2026-11-14 break-loop」与 :129「补的闸」也未修。F1（minor）非终态 → Candidate red；主会话可 3 处措辞小修后开 Round 3，
或显式 defer F1（理由：不影响 AC#4 三项核对）。F9（nit）已 deferred。

## Round 2 后的修复（主会话 inline，按 Round 2 给的最小修法 3 处）

- **F1 fixed（minor，第二轮修）**：Round 2 指出上一轮的修法只去掉了锚点，但「那条约定」本身
  在本分支也不存在（`grep "手工 cp"` 只命中本句），仍是悬空指代。按评审给的三处最小修法：
  1. `:118` 去掉「与「不要手工 cp 到中立目录」不冲突」的预设，改成自足提醒
     「**注意不要手工 cp 到中立目录**：那会绕过 manifest，哈希对不上被下次安装判成用户改动而保留」；
  2. `:129` 「补的闸」→「**应补的闸（本分支尚未加）**」——本分支确实还没有那个守卫测试；
  3. 「①/②/③ 三层」→「**上表三层**」——编号在 :107-111 的表格里不存在。
  验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 127/127。需 Round 3 fresh 复核。
- F9（nit，11-14/prd 的 R5 改法不可核验）：维持 deferred。

## Round 3 — 2026-11-16（fresh，round cap 第 3 轮）

Diff: 基线同 Round 1（`b606cd67`）。相对 Round 2 的新改动只有 `.specrune/spec/backend/dsh-panel-state.md:118-130` 的三处 F1 措辞修复；
`plugins/dsh/panel/lib/index.js`（mtime 15:31）、`plugins/dsh/panel/test/clone-route.test.mjs`（15:30）、`prd.md`（16:05）自 Round 2 未再变。
Reviewer: specrune-check
Candidate: green
New: F10, F11, F12
Verified: F1（F8 已于 R2 verified；F2-F7、F9 维持 deferred）

### F1 复核（Round 3，逐条独立验证）

| # | Round 2 要求的最小修法 | 现状 | 证据 |
|---|---|---|---|
| ① | :118 去掉「与「不要手工 cp 到中立目录」不冲突」预设，改自足提醒 | ✅ | 现文「**注意不要手工 cp 到中立目录**：那会绕过 manifest，哈希对不上被下次安装判成用户改动而保留。」「那条约定」已消失；`grep -rn "手工 cp" .specrune/spec/` 只命中本句自身 |
| ② | :128「补的闸」→「应补的闸（本分支尚未加）」 | ✅ | 现文「**应补的闸（本分支尚未加）**：一个部署漂移守卫测试」；`find . -name 'deploy-drift*'` 空 |
| ③ | :129「①/②/③ 三层」→「上表三层」 | ✅ | `grep -n "①\|②\|③"` 对该文件 exit 1；「上表」= :107-111 表格，数据行确为三行（开发源 / 全局 npm 包 / 运行时副本） |

**语义准确性**：①的机制有代码依据——`npm/cli/lib/installer-core.mjs:1071-1090`：磁盘内容 ≠ 模板时，用 manifest 记录的 `basis`
与 `current` 比对，`oursUnmodified` 为假即进 `skipped`（默认保留）；`plugins/dsh/src/install.mjs:110` 的 help「--force install
覆盖被改过的中立文件」从反面印证默认保留。唯一精度问题在 `--force` 语境（见 F10）。②③ 无新语义问题。
→ **F1 verified**（残余 :124 出处问题另记 F11）。

### AC 复核（prd 7 条，本轮独立验证）

| # | AC | 结果 | 本轮证据 |
|---|---|---|---|
| 1 | clone 非零退出返回 `ok:false` + 可读 `error`（含退出码） | ✅ | `index.js:1240-1244`：`ok:false`(:1241) + ``clone 失败（git 退出码 ${r.exitCode}）：…``(:1242)，保留 `exitCode/out/err`(:1243)；`runExe` 的 `out/err` 恒为字符串（:551、:553-557），拼串不会因 undefined 抛错 |
| 2 | 前端拿到 `ok:false` 会抛错 | ✅（代码路径证据） | `client.js:2075` `if (r.ok === false \|\| r.error) throw`；`client.js:69` `api.post` 只 `.json()` 不看状态码；clone 调用点唯一（`client.js:2238`） |
| 3 | 三节规范齐 | ✅ | 144 行 = 68 + 76；`#wizard-chain`(70)、`#panel-deploy-to-runtime`(96)、`#panel-git-timeout`(132) |
| 4 | 三节内容与代码一致 | ✅（附 F10/F11） | 落点优先级：`buildSteps` 传数组即 throw（`client.js:2022-2025`）、`advanceDir` 空串回退（`client.js:2032-2036`）、region 2017-2038；300s：`SPAWN_TIMEOUT_MS=15_000`(:24)、`GIT_NET_TIMEOUT_MS=300_000`(:661)、clone 走 `runGitLong`(:1233)、其余 `runGit`(:749/768/823/1263/1294/1306)、npm 安装 `300_000`(:627)；部署链路：`neutralDir=join(home,"specrune")`(`install.mjs:213`)、`install.test.mjs:254-259` 逐字节断言 `panel/lib/{client.js,index.js}` 与包源一致、三层路径本机均存在 |
| 5 | 落点判定有测试：唯一新增 / 多新增报错 / clone 失败 | ✅ | `node --test plugins/dsh/panel/test/clone-route.test.mjs` → tests 4 / pass 4（唯一新增 / 多新增 500 / clone 失败 500 / 零新增文案） |
| 6 | 已存在空目录 500 文案含「目录可能已 clone」 | ✅ | `index.js:1272` + 测试第 4 条 |
| 7 | `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过 | ✅ | 127 pass / 0 fail；`specs --check` exit 0 |

### 阻断1 / 阻断2 复核（本轮措辞改动是否破坏）

- 阻断1：本轮未碰 `index.js`（mtime 15:31，与 Round 1/2 记录一致），`ok:false` 契约与 4 条测试均未受影响；前端判定路径未变。
- 阻断2：三节齐、锚点可解析（`specs --check` 绿）；本轮只改 deploy 节措辞，`#wizard-chain` 与 `#panel-git-timeout` 一字未动。

### 旧 finding 复核

- F2 deferred（`Taskfile.yml:71` 仍无 clone-route.test.mjs）；F3 deferred（`index.js:1295/1298/1306/1309` 仍无 `ok:false`）；
  F4 deferred（运行时副本 11-15 12:22、全局包 11-15 18:43 均无本 diff）；F5 deferred（tgz 184695 B 仍在）；F6/F7 deferred（测试未变）；
  F8 verified（R2，本轮复核 7 条仍 `[x]`）；F9 deferred（`.specrune/sessions/` 最新仍 11-12）。

### 命令输出

- `npm --prefix plugins/dsh test` → `tests 127 / pass 127 / fail 0`（20.6s）
- `node --test plugins/dsh/panel/test/clone-route.test.mjs` → `tests 4 / pass 4 / fail 0`
- `specrune specs --check` → exit 0（「没有悬空引用，也没有未被 index 收录的孤儿规范文件」）
- `node --check plugins/dsh/panel/lib/index.js` / `client.js` / `clone-route.test.mjs` → OK
- `cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1` → `ok specrune/internal/specrune 0.537s`

Notes: 本轮只写台账，未改代码/规范/任务工件 → 具备 green 条件。**F1 三处最小修法全部落实且语义有代码依据 → verified**；
新 3 条 nit（F10 措辞在 `--force` 语境下不精确、F11 break-loop 出处不可核验、F12 implement.md 行数 145 vs 144）全部 deferred。
**Candidate: green。round cap 第 3 轮：F10-F12 均可 defer 判 green，不必再开第 4 轮**；若主会话要求零 nit 收尾，这 3 处是
Verdict: green（主会话裁定。Round 3 fresh 复核：F1 三处全部 verified（「那条约定」/「补的闸」/「①/②/③」均已消除，语义有 installer-core.mjs:1071-1090 依据），7 条 AC 全 ✅，阻断1/阻断2 未被措辞改动破坏。F2-F9/F11/F12 deferred。127 tests 全绿、specs --check 通过、Go 闸门 ok。）
一句话措辞/数字改动，需一次 fresh 复核，或在 inline 模式下按 `inline: weaker freshness` 记录。

## Round 3 后的 inline 修复（主会话，`inline: weaker freshness`）

- **F10 fixed（nit，但属规范事实错误）**：Round 3 指出 `:118` 的「被判成用户改动而**保留**」
  只在**不带 `--force`** 时成立——规范 :114 自己推荐 `install --force`，而
  `npm/cli/lib/installer-core.mjs:1075` 是 `if (oursUnmodified || opts.force)`，带 force 会
  覆盖并留 `.bak`。真正的持久后果是 manifest 条目丢失（`skipped` 不进 `nextFiles`）。
  改为：「默认 `install` 会跳过它（`--force` 才覆盖并留 `.bak`），且 manifest 条目会丢失
  （`status` 报「已修改」）」。
  验证：`specs --check` 通过、`npm --prefix plugins/dsh test` 127/127。
- **F11/F12（nit）**：deferred——「2026-11-14 break-loop」标签出处不可核验（内容依据在
  11-14 review.md）、`implement.md` 的行数与 F1 记录轮次不准。
- **本修复为 inline，未开第 4 轮**（round cap 已用完 3 轮）；改动仅一处措辞，已跑全部命令验证。
