# Review ledger

任务：让 `plugins/dsh/test/install.test.mjs` 在 Windows 上真绿。
被审 diff：`plugins/dsh/test/install.test.mjs`（+103 −57，working tree vs HEAD，未提交）。

## Findings

### F1 · minor · plugins/dsh/test/install.test.mjs:1706-1738
`test("<home>/skills 读不了时：卸载告警，不静默跳过")` 在 Windows 上是**空转**：
`chmodSync(skillsDir, 0o000)` 不改 ACL，`readdirSync(skillsDir)` 仍成功 → `probe` 为 `false` →
`install.test.mjs:1726-1727` 复原权限后 `return`，用例体一行断言都不跑（计 pass、不计 skip）。

Evidence:
- 本机实测探针：`chmodSync(dir, 0o000)` 后 `readdirSync` 仍成功
  （`platform win32 readdir-after-chmod000 succeeded: true`）。
- 该用例在 HEAD 里同为 1660-1680，属于**改动前既有行为**，不在 prd 的 10 个失败行号
  （533/1343/1378/1436/1472/1480/1515/1543/1602/1626）之内；本次 diff 未触碰它。
- 产品侧只在 `err.code !== "ENOTDIR"` 时告警（`plugins/dsh/src/install.mjs:951`、`:999`），
  把 `<home>/skills` 占成普通文件只会得到 ENOTDIR（已被 install.test.mjs:1689 的用例覆盖），
  造不出非 ENOTDIR 的读失败。

判定：**minor**（既有覆盖盲区，非本次引入，prd Requirement 1 的「不整段跳过」作用域是那十处
失败）。不违反 prd 验收标准：AC1 要求 `fail 0` 且 `tests ≥ 54`（实测 54/54、skipped 0），
没有减少用例；AC3/AC4/AC5/AC6 与它无关。若把「不许靠空转达标」读成整份文件级别，则应升为
major——这条留给主会话按你对 prd 的解释定级。
- R1 deferred：无 portable 等价注入。可选方向（都不建议在本任务做）：(a) Windows 上 `icacls`
  拒绝当前用户 RD 再在 finally 里 `/remove:d`——侵入环境、异常时留 ACL 残留、非确定；
  (b) 给产品加可注入的 fs/告警 seam——prd Req 5 明确不改产品行为；(c) 改成显式 `skip`——违反
  「skipped 0」。建议单开任务，把「读不了」的判定与注入点一起重新设计。
- R2 deferred（复核确认仍 defer）：`install.test.mjs:1717` `chmodSync(skillsDir, 0o000)`、
  `1718-1725` 的 `readdirSync` 探测、`1728` 的 `return; // root：权限不生效` 三处与 Round 1
  逐字一致，diff 里没有覆盖 1690-1739 的 hunk（末个 hunk 是 `+1679` 的 dry-run）。本机跑该用例
  计 pass，属空转，与 F1 原文陈述吻合。defer 理由不变。

### F2 · minor · plugins/dsh/test/install.test.mjs:1477-1478
`test("绝对目标的链接（Windows junction 形态）认作本安装器的链接")` 的夹具守卫只断言
`lstatSync(link).isSymbolicLink()`，**没有断言目标确实是绝对路径**；而上方注释
（1475-1476）声称「用绝对目标重建 … 同一个夹具两个平台都能表达『目标写成绝对路径』」。
若 `makeDirLink` 在 POSIX 侧被改成传相对写法，夹具会静默退化为相对链接，用例名与注释同时
失真，测试仍绿（Windows 上因为走 junction 仍能过）。

Evidence：`makeDirLink(source, link)` 只在 `process.platform === "win32"` 分支强制 `resolve`；
POSIX 分支（`install.test.mjs:281-283`）原样透传 `target`。守卫没有观测这一点。
建议一行修复（属 fix round 范围）：
```js
assert.ok(isAbsolute(readlinkSync(link)), "夹具目标必须是绝对路径");
```
- R1 open：等 fix round。

**Fix record（fix round，2026-11-17）**

- 改了什么：`plugins/dsh/test/install.test.mjs:1479` 在既有 `lstatSync(link).isSymbolicLink()`
  守卫之后补一行
  `assert.ok(isAbsolute(readlinkSync(link)), "夹具目标必须是绝对路径");`。
  `isAbsolute` 早已在 `install.test.mjs:22` 的 `node:path` import 里（上一轮就为发现链接用例
  加过），`readlinkSync` 在 `install.test.mjs:15` 也已在 import 中，故 import 无需改动——比建议
  的修法还少一次编辑。
- 为什么：注释（1475-1476）承诺夹具「两个平台都能表达目标写成绝对路径」，但守卫原先只观测
  「是链接」。`makeDirLink` 的 POSIX 分支（`install.test.mjs:281-283`）把 target 原样透传，
  一旦有人把它改成相对写法，POSIX 上夹具静默退化为相对链接、用例仍绿，注释的承诺就落空。
  断言 `readlinkSync` 的**原样返回值**（不经 `resolve`）正是这一点：win32 上 junction 的 readlink
  本就是绝对路径；POSIX 上 `symlinkSync(target, dest)` 写入什么就返回什么，而本用例的
  `source` 是 `join(s.home, "specrune", "skills", "specrune-goal")` 的绝对路径，所以两平台断言
  都成立。
- 验证输出（本机 Windows 11，node v26.13.1）：
  ```
  ℹ tests 54
  ℹ pass 54
  ℹ fail 0
  ℹ cancelled 0
  ℹ skipped 0
  ℹ duration_ms 39600.1849
  ```
- **变异证明新断言有牙**（均完整还原，还原后 sha256 =
  `8EEE99B8E03405BEB4A04D70785666860B68C6A4BEA913AF12F2CB8F54887E00`）：
  | # | 变异 | 结果 |
  |---|---|---|
  | F2-a | 断言改成对**相对化后**的值取 `isAbsolute`（`isAbsolute(relative(dirname(link), readlinkSync(link)))`，等价于「夹具退化成相对链接」时的观测） | 红：`fail 1` / `AssertionError [ERR_ASSERTION]: 夹具目标必须是绝对路径` at `install.test.mjs:1479` |
  | F2-b | 反向对照：暂不还原断言，只把 `makeDirLink` 的 win32 分支改成
  `symlinkSync(relative(dirname(dest), absolute), dest, "junction")` | **绿**（预期）：win32 上 junction 的相对目标按 dest 目录解析，`readlinkSync` 仍返回**绝对**路径——说明本轮断言在 Windows 上观测不到「POSIX 分支被改成相对写法」，该变异的杀伤力由 F2-a 代偿证明；真正的守卫在 POSIX 侧，需 ubuntu CI 验 |
- 还原核对：`git diff --stat` = `plugins/dsh/test/install.test.mjs | 161 ++++---`、
  `104 insertions(+), 57 deletions(-)`；相对上一轮只多一行（+104 vs +103），其余文件未动。
- 状态：F2 保持 open（fix round 不自证），留待下一轮 fresh check 判定。
- R2 verified：断言写对了，且它守的正是 F2 指出的那处退化。三点的独立核对见 Round 2 段
  「F2 复核」。简言之：(a) 用 `readlinkSync` 原样返回值而非 `linkTarget()`——`linkTarget`
  （`install.test.mjs:292-294`）自己就 `resolve` 一次，经它洗过的值 `isAbsolute` 恒真，这条
  断言若走它就成了空断言，实测确认它没走；(b) 把断言改坏（对相对化后的值取 `isAbsolute`）
  确实红；(c) 修复者对 F2-b 的解释成立（本机探针：junction 传相对目标，`readlinkSync` 仍返
  绝对路径），但**这不构成断言无力**——F2-b 是语义等价变异（Windows 上产能观测到的状态就只有
  绝对那一种），绿是对的；F2 真正的回归面（POSIX 分支被改成相对写法）由这条断言在 POSIX 上
  抓住，已用 `path.posix` 数值验证判别为假 → 会红。故终态 verified。

### F3 · nit · plugins/dsh/test/install.test.mjs:1532-1551
建链失败用例替换 chmod 方案的**等价性评估**：新注入（`<home>/skills` 预置普通文件 →
`mkdirSync(dirname(link.dest))` 抛 EEXIST，`plugins/dsh/src/install.mjs:885/891`）跨平台确定性
成立，断言面（「建发现链接失败」/目标路径/源路径/退出码 0）与原来一致，且比 chmod 强在
Windows 上不再假绿——这一点认可。两处小损失，均可接受：
- 原 POSIX 路径覆盖的是「父目录已建、`symlinkSync` 本身抛 EACCES」，新路径在 **mkdir 阶段**
  就抛，`symlinkSync` 从未执行；catch 分支同一段代码，回归风险低，但覆盖面确实收了。
- 告警模板里的 `err.code`（此处是 `EEXIST`）没有断言；可顺手加
  `assert.ok(out.includes("EEXIST"))`（不必须，AC3 未要求）。
- R1 deferred：不影响 AC，留作后续打磨。
- R2 deferred（复核确认仍 defer）：`install.test.mjs:1533-1552` 与 fix 回合后的形态逐字未变
  （diff 的 `@@ -1487,18 +1540,5 @@` 与 `@@ -1512 +1551 @@` 两个 hunk 都是 Round 1 那一轮的
  内容，本轮没有新增 hunk 覆盖它）；`git diff --numstat` 只从 103 涨到 104。defer 理由不变。

### F4 · nit · plugins/dsh/test/install.test.mjs:283 / 287
`makeDirLink` 两个分支都 `return dest;`，但 11 个调用点（`569`、`570`、`980`、`981`、`1429`、
`1474`、`1567`、`1598`、`1599`、`1600`、`1655`、`1656`）全部裸调、丢弃返回值。返回值是死代码，
读代码的人会以为有调用点在用它的落点（尤其和 `pathExists` 那种「返回布尔」的辅助函数相邻时）。

Evidence：`Select-String 'makeDirLink\('` 的输出里除定义行 `280` 外无一处出现在赋值/实参位置。
只影响可读性，不影响任何断言或跨平台语义。
- R2 deferred：本任务范围内不构成需求缺口（prd 的 AC 与 Req 1-6 均不涉及），且删返回值
  会再动一次被测文件、把本轮推向 red。建议后续顺手清理（两处 `return dest;` 各删一行）。
  按 skill 的「minor/nit 可由 reviewer 带理由 defer」，本条记为 deferred。

## Rounds

### Round 1 — 2026-11-17
Diff: working tree vs HEAD（仅 `plugins/dsh/test/install.test.mjs`）
Reviewer: specrune-check（sub-agent，第一轮，无历史 review.md）
Candidate: red
New: F1, F2, F3
Verified: none

**本机实测（Windows 11，node v26.13.1，无开发者模式）**

1. `node --test plugins/dsh/test/install.test.mjs`
   ```
   ℹ tests 54
   ℹ pass 54
   ℹ fail 0
   ℹ skipped 0
   ℹ duration_ms 42713.3051
   ```
   HEAD 同文件也是 54 个 `test(`，用例数未减。
2. `task pr`（整条闸门，lint → go test → npm:test → plugins:test → build）
   `EXIT=0`；日志确认 `[build] CGO_ENABLED=0 go build … -o ../bin/specrune.exe` 已跑到。
3. 跳过面审计：`process.platform` 出现在
   `install.test.mjs:93/105/142/238/281/707/805/1373/1517`，其中 **本次新增的两处**
   （1373-1381、1517-1529）两侧都有实质断言；无 `t.skip`/`ctx.skip`；唯一裸 `return`
   是 1727（F1，既有）。

**变异验证（改动后均完整还原，`git diff --stat` 与开始时一致：103 insertions / 57 deletions；
`install.test.mjs` sha256 = B1D03206ED9EE4D53CBFE43E6109AE76966BCBD6B1817C347714978913CF8AC8，
`install.mjs` sha256 = 4207E29C88792226EA9602B2DB4884BFA335D8D853321C273C60B5AC4AA9C3F9）**

| # | 变异 | 结果 |
|---|---|---|
| A | 假 pnpm `%~1` 改回 `%1` | 红：`ℹ fail 1` / `AssertionError [ERR_ASSERTION]: node_modules 里的宿主链接应移除`（即 533 行用例确实靠这条判 remove 分支真被执行，日志里的 `remove` 字符串本身抓不住） |
| B | `makeDirLink` 的 `resolve(dirname(dest), target)` 改成 `resolve(target)` | 红 3 条：`指向已删技能的链接应被清掉` / `本安装器的悬空链接应清掉` / `CLI 链接应保留`——证明 Windows 分支「按落点目录解析」是载荷，不是装饰 |
| C | 撤掉建链失败用例的 `writeFileSync(join(s.home,"skills"), …)` | 红：`ℹ fail 1` / `AssertionError [ERR_ASSERTION]: 应告警说明建链失败` at `install.test.mjs:1547`——EEXIST 注入是唯一让该用例进告警分支的开关 |
| D | 产品 `linkPluginSkills` 的 `sourceRoot` 指到 `neutralDir/panel` | 红：`Error: ENOENT … lstat '…\dsh-home\skills\specrune-goal'` at `install.test.mjs:1364`——发现链接用例抓得住「链接没建/建错」 |
| E | 产品 `linkSkillOrWarn` 里 `symlinkSync(link.relative, …)` 改成指 `../panel` | 绿（**无效变异**，非缺陷）：Windows 上第一次 `symlinkSync` 必 EPERM，走 junction 回退用的仍是 `link.source`，被改的那行在 Windows 不可达。该断言在 Windows 上的验证力由 D 与 linkTarget 断言承担；POSIX 侧需 CI 才验得到 |

**POSIX 语义未在本机验证**：本机无 WSL（`wsl -e bash` 报 Hyper-V/内核不可用）、无 docker。
POSIX 分支按代码路径核对（`makeDirLink` POSIX 侧 `symlinkSync(target, dest)` 原样透传，与 HEAD
一致；`linkTarget` 对相对 readlink 等价于 `resolve(dirname(dest), …)`），但仍需 ubuntu CI 实测。

**其余重点核查结论（未成 finding）**
- `makeDirLink` POSIX 分支保留 target 原形态（`install.test.mjs:281-283`）；Windows 分支先
  `resolve(dirname(dest), target)` 再建 junction（285-286），符合 Node 相对 junction 目标按
  cwd 解析的坑（变异 B 实证）。
- 发现链接用例（1354-1383）：共同契约 = `lstat().isSymbolicLink()` + `linkTarget()` 落在
  `<home>/specrune/skills/<name>` + 能读到 `SKILL.md`；win32 追加「readlink 绝对」，
  POSIX 追加「readlink 恰为 `../specrune/skills/specrune-goal`」。与 `install.mjs:883-903`
  的两级建链语义一致，无空分支。
- `normalizeLinkPath`（1499-1530）：与 `install.mjs:864`（仅 win32 小写化）一致；分隔符不变量
  两平台断言，大小写按平台断言相等/不相等，均非字面量、非恒真。
- dry-run 计划行（1668-1687）：`join("..","specrune","skills","specrune-goal")` 与产品
  `install.mjs:801` 的 `relative(dirname(dest), source)` 同源同分隔符，实测绿。
- `%~1` 之外没有第二处假 pnpm（`makeFailingPnpm` 不判 remove）。

Notes: 本轮只写了 `review.md`，未改任何代码/任务工件；所有变异已还原并核对哈希与
`git diff --stat`。F2 是一条一行的夹具守卫，建议 fix round 一并处理后再进下一轮 fresh check。

### Round 2 — 2026-11-17
Diff: working tree vs HEAD（仅 `plugins/dsh/test/install.test.mjs`，+104 −57；
`sha256 = 8EEE99B8E03405BEB4A04D70785666860B68C6A4BEA913AF12F2CB8F54887E00`）
Reviewer: specrune-check（sub-agent，第二轮；依据 Round 1 的 `review.md` 复核）
Candidate: green
New: F4（nit）
Verified: F2
Deferred（复核后维持）: F1、F3

**F2 复核（本轮首要职责）**

1. 断言写对了，而且它必须用 `readlinkSync` 的**原样返回值**——这点成立。
   `linkTarget`（`install.test.mjs:292-294`）的实现是
   `return resolve(dirname(dest), readlinkSync(dest));`，即它自己就 `resolve` 过一次；
   任何经 `linkTarget` 洗过的值（或对 `readlinkSync` 手动 `resolve` 过的值）`isAbsolute`
   恒为真，断言立刻变空。核对结果：`1479` 用的是裸 `readlinkSync(link)`，调用点正确；
   同一形态在 `1373-1381` 的 win32 分支也是裸 `readlinkSync`，一致。
2. 断言有牙：把 `1479` 改成
   `assert.ok(isAbsolute(relative(dirname(link), readlinkSync(link))), ...)`
   （等价于「夹具退化成相对链接」时的观测），跑
   `node --test --test-name-pattern="绝对目标的链接"` → `tests 1 / pass 0 / fail 1`。
   只跑了单条用例，未逐字抓断言文案；红的位置是该用例唯一的失败点。
3. 修复者对 F2-b 的解释经实测成立。临时探针（`%TEMP%\f2probe`，已删；
   `Test-Path` 复核为 False）：
   ```
   relative arg = ..\a
   readlink    = C:\Users\jiasui\AppData\Local\Temp\f2probe\a
   isAbsolute  = true
   lstat isSymLink = true
   ```
   即 `symlinkSync(<相对目标>, link, "junction")` 后 `readlinkSync` 仍返回绝对路径——
   Windows 上相对写法被系统归一，本机观测不到「传给 junction 的是相对串」这件事。
   本轮也复跑了一次 F2-b（只改 `makeDirLink:286` 传 `relative(dirname(dest), absolute)`，
   断言不动）：`tests 1 / pass 1 / fail 0`，与修复回合一致。
4. 判定：**verified**，且 F2 并没有被这次观察结果架空。理由是 F2 的命题是「夹具必须是
   绝对目标，否则用例名与注释同时失真」——那处失真的真实回归面是 **POSIX 分支**
   （`install.test.mjs:281-283` 原样透传 target）。该分支若被改成
   `symlinkSync(relative(dirname(dest), target), dest)`，POSIX 上 `readlinkSync` 返回
   `../specrune/skills/specrune-goal`，`path.posix.isAbsolute` 判假 → 断言翻红。
   数值核对（`path.posix`，与 ubuntu CI 语义一致）：
   ```
   POSIX 夹具=绝对目标 -> readlink: /home/u/.dsh/specrune/skills/specrune-goal isAbsolute: true
   POSIX 夹具退化为相对 -> readlink: ../specrune/skills/specrune-goal isAbsolute: false => 断言会红: true
   ```
   而 Windows 侧那种变异（F2-b）产出的是**与正确写法完全相同的可观测状态**
   （同一绝对 readlink），属于语义等价变异，绿是正确结果，不是断言无力。要把 Windows 侧
   也变成可观测，唯一办法是拆开 `makeDirLink` 把「传入 junction 的字符串」暴露给断言，
   那是在为测试重构夹具（并让断言去测夹具自己），对本任务无收益。故不升格为「F2 未真正
   解决」。

**次要职责核查（未成 finding）**

- 夹带面：`git diff --stat` = `1 file changed, 104 insertions(+), 57 deletions(-)`，
  `git status --short` 只有 ` M plugins/dsh/test/install.test.mjs` 与任务目录
  `?? .specrune/tasks/11-17-dsh-tests-windows-portable/`。相对 Round 1 的 +103 只多 F2 那一行；
  diff 的 hunk 头（`@@ -22` / `-111` / `-275` / `-549` / `-961` / `-1340` / `-1353` / `-1406` /
  `-1448`（含 `+1474,6` 与 `+1479` 的那一行）/ `-1472` / `-1475` / `-1487` / `-1507` / `-1512` /
  `-1528` / `-1559` / `-1616` / `-1622` / `-1635`）与 Round 1 属同一批，唯一新增是 F2 那一行。
- 用例数：源文件 `^test\(` 计数 = 54；实跑 `tests 54 / pass 54 / fail 0 / cancelled 0 /
  skipped 0 / todo 0`（`duration_ms 40174.6848`）。无 `test.skip` / `t.skip` / `ctx.skip`；
  唯一 `^\s*return;` 是 `1728`（F1 的既有裸 return），本轮未新增。
- F1：`1690-1739` 无 diff hunk（末个 hunk 是 `+1679` 的 dry-run），未被动；`chmodSync 0o000`
  + `readdirSync` 探测 + `return` 三件套与 Round 1 逐字一致。**deferred 维持。**
- F3：`1533-1552` 未被动，两个相关 hunk 属 Round 1。**deferred 维持。**
- 状态标记纪律：修复回合在 `review.md` 里明写「状态：F2 保持 open（fix round 不自证）」，
  未自封 verified/fixed；`implement.md` 的 fix 记录也只写「修 review F2」，没有改 F2 状态。
- 闸门：`task pr` 本次实跑 `EXIT=0`，日志走到
  `[build] CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=v0.10.0-19-g25e2929" -o ../bin/specrune.exe`。

**本轮自己做的变异（均完整还原，还原后 `sha256` 与 `git diff --numstat` 逐字回原）**

| # | 变异 | 结果 |
|---|---|---|
| M1 | `1479` → `isAbsolute(relative(dirname(link), readlinkSync(link)))` | 红：`tests 1 / pass 0 / fail 1`（单跑该用例） |
| M2 | 只把 `makeDirLink:285-286` 的 junction 目标改成 `relative(dirname(dest), absolute)`，断言不动 | 绿：`tests 1 / pass 1 / fail 0`——语义等价变异，与修复回合的 F2-b 结论一致 |

还原核对：`sha256 = 8EEE99B8E03405BEB4A04D70785666860B68C6A4BEA913AF12F2CB8F54887E00`、
`git diff --numstat` = `104 57`、`git status --short` 同上；临时备份与探针目录（`%TEMP%\f2.orig`、
`%TEMP%\install.test.mjs.bak`、`%TEMP%\f2probe`）全部删除并 `Test-Path` 复核为 False。

Notes: 本轮只写了 `review.md`；M1/M2 与探针均已还原并核对哈希。F1/F3 维持 deferred，
F2 判 verified，唯一新增是 F4 nit。无 blocker/major，所有发现到终态 → Candidate: green。

## Verdict

**Verdict: green**（主会话 2026-11-17 确认 Round 2 的 Candidate）

- F2 已 verified；无新增 blocker/major；F1 / F3 / F4 均 deferred 且理由成立。
- F1 是本任务改动前的既有空转（Windows 上 chmod 不改 ACL）。PRD 的十处失败行号与 Req 1 都限定在失败用例本身，产品对 ENOTDIR 刻意静默是既定契约，不在本轮顺手改产品语义；已列入后续任务（见 prd.md Out of Scope 的第二条）。
