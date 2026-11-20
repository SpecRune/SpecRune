# 切片 4（宿主运行时定位链改造）审查 · Round 2 复审

**结论：绿** — Round 1 的 F1（[major]：dsh 两份运行时把 `.cmd` 直接交给 `spawn`/`execFile`）已真实修好并有测试与变异兜底，F2–F9 全部落实，F10 按 Deferred 不修。本轮新增 10 条 finding 全是 minor/nit（其中 N2 是「面板不改」的推断风险，需 Windows 实机确认），无 blocker/major。

审查方式：只读代码 + 实跑全量测试 + 对工作树做 6 条指定变异与 4 条追加变异（全部还原，最终 `git diff` 的 md5 与复审开始时一致：`0d1894c7281c834a584521499a61af33`；`git status --porcelain` 仍是 22 M + 2 untracked，加上本文件 = 22 M + 3 untracked）。除本文件外未修改任何仓库文件。

## 测试证据

```
$ node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/
ℹ tests 438
ℹ pass 435
ℹ fail 0
ℹ skipped 3
ℹ duration_ms 18863.021888
```

与预期数字（438 / 435 / 0 / 3）逐项一致。3 条 skip 仍是 `goal-host-contract` 的「无 app.asar / `bin/specrune` 未构建」，与本切片无关。复审结束前再跑一次，数字相同。

## Findings 复核

| F | Round 1 判定 | 复核结论 | 证据 |
|---|---|---|---|
| F1 dsh 把 `.cmd` 直接 spawn | [major] | **已修** | `plugins/dsh/locate.js:122-139` 新增 `isCmdShim()` + `specruneSpawnPlan()`；桥 `plugins/dsh/plugin.js:103-112`、`runCliJson` `:222-230` 都改为先取 plan 再 `spawn`/`execFileAsync`。变异 ① 转红：`AssertionError: bridge 与 runCliJson 都要走 specruneSpawnPlan`（`plugins/dsh/test/package.test.mjs:204`）。面板「故意不改」的理由**成立**（见下）。注释里那条「超时只杀 cmd.exe」的限制**不可接受但影响面为零** → N1（桥也有同款泄漏）+ N6（`runCliJson` 早已无调用点） |
| F2 `locateViaState` 不校验 `isAbsolute` | [minor] | **已修**（两处） | `plugins/dsh/locate.js:70`、`plugins/dsh/panel/lib/index.js:70` 均为 `if (cliPath === "") return "";` → `if (cliPath === "" \|\| !isAbsolute(cliPath)) return "";`。变异 ②（只删 locate.js）转红：`actual: 'shared-cli'` / `expected: '/tmp/specrune-locate-state-PUjter/bin/specrune'`。**面板那份删掉后全套仍绿**（dsh 173 / 170 pass / 0 fail）→ 仍是 R1 Deferred 2 的覆盖缺口 |
| F3 状态文件无大小上限 | [minor] | **已修**（两处） | `plugins/dsh/locate.js:55`、`panel/lib/index.js:63` 的 `if (statSync(file).size > STATE_MAX_BYTES) return "";`（`STATE_MAX_BYTES = 64 * 1024`，locate.js:27）。变异 ③ 转红：`actual: '…/shared-cli'` / `expected: '…/bin/specrune'`（80KB 用例，`package.test.mjs:189`） |
| F4 二进制名无对账 | [minor] | **已修（断言偏弱）** | `npm/stage.test.mjs:212-225`：先钉 `cliBinaryName("win32") === "specrune.exe"` / `cliBinaryName("linux") === "specrune"`，再对四份镜像断言三元字面 + 负面 `/"specrune[a-z]/`。变异 ⑤（面板 `binName` 改 `specrunex`）转红：`AssertionError: plugins/dsh/panel/lib/index.js 里出现了拼错的二进制文件名`（stage.test.mjs:223）。**但正向断言只要求「存在一条正确三元」**，同文件另一条三元改错仍绿 → N3 |
| F5 `platformPackageName` 空串契约 | [minor] | **已修（无测试）** | `npm/cli/lib/installer-core.mjs:392-396`：`const pkg = platformPackageName(platform, arch); if (root && pkg) {…}`；`:367-369` 注释已改回「未知 platform-arch 仍直接跳过第三档——否则 join() 会把空包名吃掉」。探针实测：`freebsd/x64` 由 `{"path":"…/bin/specrune","source":"npm-root"}`（变异态）变回 `null`（修复态）。变异 ⑥ 全绿（`npm/` 95/95）→ N4 |
| F6 缺 `platforms.cjs` 时文案指错文件 | [minor] | **已修** | 五份 `plugins/{claude,codex,dsh,opencode,pi}/src/install.mjs:31/34/34/50/31` 统一为「无法加载共享安装核心：插件包不完整（缺少 lib/installer-core.mjs 或 lib/platforms.cjs）」，`grep` 命中 5 处，无残留旧文案 |
| F7 「项数」断言恒真 | [nit] | **已修** | `npm/stage.test.mjs:179-183` 改成镜像键集合与 `Object.keys(launcher.TARGETS)` 的 `deepEqual`。变异 ④（pi 表里加 `"win32-ia32"`）转红：`plugins/pi/src/extension.ts 的平台映射键集合与 TARGETS 不一致（有陈旧或多余的条目）`，`actual` 多出 `'win32-ia32'` |
| F8 `INSTALLER_CORE_REL` 死变量 | [nit] | **已修** | 全仓 `grep INSTALLER_CORE_REL` 0 命中；`npm/stage.mjs` 换成了 `SHARED_LIB_RELS` + `copySharedLib()` |
| F9 顺序注释漏第一档 | [nit] | **已修** | `plugins/dsh/locate.js:7-15` 现在是 ① SPECRUNE_BIN_APP → ⑦ PATH 裸名。面板侧（`panel/lib/index.js:38-47`）本来就没有编号列表（散文，开篇已提 `SPECRUNE_BIN_APP`），无编号可补，无需改动 |
| F10 五个 `provideInstallerCore` 重复 | [nit] | **按 Deferred 未修** | 符合本轮要求；见 Deferred 1 |

### F1 的追问：面板「不改」的理由是否成立

理由：面板走 DSH 的 `subprocess` 服务，而安装器写下的 `.cmd` 今天已经走这条路。

**结论：成立（仓库内无反证），但属未证推断，建议留一条实机验证项。** 证据链：

- `plugins/dsh/panel/lib/index.js:602-603`：`hostExe()` 在 win32 上 `subprocess.resolveExecutable("specrune-<host>.cmd")`，Windows 一律带 `.cmd` 后缀；
- `:493-500` `runExe()` 把该绝对路径原样作为 `argv[0]` 交给 `:495` `subprocess.spawn({ argv: [...] })`；
- `:651` 升级/装包路径同款：`subprocess.resolveExecutable(process.platform === "win32" ? "npm.cmd" : "npm")`，npm 在 Windows 上也只有 `npm.cmd`。

即「绝对路径的 `.cmd` 交给 DSH `subprocess.spawn`」在 HEAD 之前就已经是面板的既有通路（宿主状态查询、装宿主、升级 npm 全依赖它），不是本切片新引入的赌注。仓库内**没有**任何断言/注释说 DSH 处理不了 `.cmd`。

弱反证（足以要求实机确认）：`panel/lib/index.js:600` 的注释自己写着「Windows 上是 .cmd shim，`resolveExecutable` 走 PATHEXT 未必命中，显式带后缀更稳」——说明 DSH 的解析层对 Windows shim 并不完全口径正确；而 `spawn` 能否收 `.cmd` 是另一件事，全仓没有 Windows 测试覆盖（`grep -rn "\.cmd" plugins/dsh/panel/test` 只命中 `source.test.mjs:655` 的字符串断言）。→ N2。

### F1 的追问：「超时只杀 cmd.exe」这条限制是否可接受

**不可接受（但对本切片无实害）**。仓库里已有现成解法：`plugins/pi/src/extension.ts:283-315` 与 `plugins/opencode/src/plugin.ts:193-225` 的 `killSpecrune(child, viaCmd)` 在 `.cmd` 分支用 `spawn("taskkill", ["/pid", String(pid), "/T", "/F"])` 杀整棵树，且明确只在「超时 / 管道异常」路径用（成功路径必须走 `settleBridgeProcess`，否则升级进程作为 hook-serve 后代被一起杀，见 extension.ts:319-320）。dsh 的新实现没有搬这一层。

实害面：`runCliJson` 从 HEAD 起就没有任何调用点（`grep -rn "runCliJson"` 只有定义与测试断言），所以这条注释描述的代价现在是零；真正有影响的是**桥**的超时路径 → N1。

## 变异复核

全部变异改动前后用 `cp` 备份到 `/tmp/r2bak`，跑完立即写回；每条之后 `git diff | md5sum` 均回到 `0d1894c7281c834a584521499a61af33`（= 复审起点）。

| # | 变异点 | 期望 | 实测断言原文 | 转红 |
|---|---|---|---|---|
| ① | `plugins/dsh/plugin.js:222` 的 `runCliJson` 改回 `execFileAsync(locateSpecruneBinary(), args)` | dsh 用例红 | `✖ locate.js 的 spawn 计划：.cmd 必须经 cmd.exe /d /s /c`；`AssertionError [ERR_ASSERTION]: bridge 与 runCliJson 都要走 specruneSpawnPlan`（dsh 11 / 10 pass / 1 fail） | 是 |
| ② | `plugins/dsh/locate.js:70` 删 `!isAbsolute(cliPath)` | 状态档用例红 | `✖ locate.js 的状态档：只认存在的文件，其余落下一档`；`actual: 'shared-cli'` / `expected: '/tmp/specrune-locate-state-PUjter/bin/specrune'` | 是 |
| ③ | `plugins/dsh/locate.js:55` 删 64KB 上限 | 状态档用例红 | 同上用例；`actual: '/tmp/specrune-locate-state-DzZqZc/shared-cli'` / `expected: '…/bin/specrune'` | 是 |
| ④ | `plugins/pi/src/extension.ts:133` 后加 `"win32-ia32": "specrune-windows-ia32",` | 对账用例红 | `✖ 插件与安装器的平台映射不漂移`；`AssertionError: plugins/pi/src/extension.ts 的平台映射键集合与 TARGETS 不一致（有陈旧或多余的条目）` / `+   'win32-ia32'`（npm 16 / 15 pass / 1 fail） | 是 |
| ⑤ | `panel/lib/index.js:103` 的 `"specrune.exe"/"specrune"` → `"specrunex.exe"/"specrunex"` | 二进制名断言红 | `✖ 插件与安装器的平台映射不漂移`；`AssertionError: plugins/dsh/panel/lib/index.js 里出现了拼错的二进制文件名`（stage.test.mjs:223） | 是 |
| ⑥ | `npm/cli/lib/installer-core.mjs:393` 删 `&& pkg` | 应有用例红 | `npm/`：`ℹ tests 95 / pass 95 / fail 0` — **全绿，无用例覆盖**（探针证实行为确实变坏：`freebsd` 从 `null` 变成 `{"path":"/tmp/f5root-…/bin/specrune","source":"npm-root"}`） | **否**（N4） |
| 追加 A | `panel/lib/index.js:70` 删 `!isAbsolute(cliPath)` | 应有用例红 | `plugins/dsh/`：`ℹ tests 173 / pass 170 / fail 0` | **否**（面板侧无覆盖） |
| 追加 B | `panel/lib/index.js:63` 删 64KB 上限 | 应有用例红 | 同上，`173 / 170 / 0` | **否**（同上） |
| 追加 C | `panel/lib/index.js:103` 三元对调成 `? "specrune" : "specrune.exe"`（两边都是合法字面量，负面正则抓不到） | 应有用例红 | `✔ 插件与安装器的平台映射不漂移`，`npm/stage.test.mjs` 16/16 全绿 | **否**（N3） |
| 追加 D | `panel/lib/index.js` 把状态档提到 `SPECRUNE_BIN` 之前 | 面板顺序用例红 | `✔ 面板 specruneExe 含状态档与中立目录 bin 档且顺序正确`，dsh 11/11 全绿（对照组：同样变异放进 `locate.js` 会红 — `AssertionError: 状态里的 cliPath 必须排在 SPECRUNE_BIN 之后`） | **否**（N7） |

任务要求的 6 条里 ⑤ 转红、⑥ 不转红；追加 A–D 是「找新问题」时发现的四处覆盖盲区，已归入 N3/N4/N7 与 Deferred。

## 新 Findings

### N1 [minor] `.cmd` 分支下桥的超时/异常路径只杀 `cmd.exe`，真正卡死的 CLI 会残留

- 位置：`plugins/dsh/plugin.js:122-138`（`finish()` 里的 `if (child.exitCode === null) child.kill();`，`:133`）。`runCliJson` 的注释（`:227-228`）只提了超时一类代价，但**桥**的 `BRIDGE_FALLBACK_MS` 超时（`:141-144`）走同一个 `finish`，同样只 kill `cmd.exe`。
- 复现逻辑：Windows + `SPECRUNE_BIN`/状态档指向 `specrune.cmd` + `hook-serve` 卡住不回话 → 1.5s 后 `finish({ok:false,reason:"timeout"})` → `child.kill()` 杀掉的是 `cmd.exe`，被 `cmd /c` 拉起的 Go 进程仍在（且正是「卡住」的那个），每轮 hook 新增一个孤儿。
- 对照：`plugins/pi/src/extension.ts:283-315` / `plugins/opencode/src/plugin.ts:193-225` 的 `killSpecrune` 已有正解（`taskkill /pid <pid> /T /F`），且用条件限死在超时/管道异常路径（正常应答仍走 stdin EOF + 裸 kill，避免误杀 update 后代，见 `extension.ts:319-320` 的注释）。
- 修法：在 `HookBridge` 里照抄一个 `killTree(child, viaCmd)`，`finish` 里带上 `reason === "timeout" || reason === "dead"` 时走 taskkill；成功路径保持现状。`runCliJson` 若保留（见 N6）同样处理。

### N2 [minor] 「面板不用改」是未证的推断：仓库内无反证，但也无证据

- 位置：`plugins/dsh/panel/lib/index.js:602-603`（`hostExe` 的 `.cmd`）、`:651`（`npm.cmd`）、`:493-500`（`runExe` → `:495` `subprocess.spawn`）。
- 判断：理由成立——这已经是 HEAD 之前面板的既有通路（宿主状态/装宿主/升级全依赖），本切片没有新增赌注；仓库内找不到反证。但 `:600` 的注释（「`resolveExecutable` 走 PATHEXT 未必命中」）说明 DSH 的解析层对 Windows shim 并不完全正确，而 `spawn` 能否直接收 `.cmd` 全仓无测试。
- 修法（择一，成本递增）：① 面板 `specruneExe()` 的结果落在 `.cmd/.bat` 时优先改用 npm 平台包里的原生 exe（`locateViaNpmPackage()` 命中即用），彻底绕开 DSH 行为；② Windows 实机跑一次「任务列表 + 升级」确认；③ 至少把「这是推断、实机未验」写进 `:600` 附近的注释，避免下一个人又从头推一遍。

### N3 [minor] F4 的正向断言只证明「文件里有一条正确三元」，同文件其余三元改错仍绿

- 位置：`npm/stage.test.mjs:216-222`（`assert.match(text, /process\.platform === "win32"\s*\?\s*"specrune\.exe"\s*:\s*"specrune"/)`）；面板有三处这样的三元：`panel/lib/index.js:87`、`:103`、`:124`。
- 复现（追加变异 C）：把 `:103` 改成 `? "specrune" : "specrune.exe"`（分支对调，两边的字面量都合法，负面正则 `/"specrune[a-z]/` 抓不到）→ `npm/stage.test.mjs` 16/16 全绿。
- 影响：Windows 上 `locateViaNpmPackage()` 会去找 `<pkg>/bin/specrune`（无 `.exe`）→ 静默落下一档，正是 F4/F1 想防的那类漂移。
- 修法：改成集合断言——`const names = new Set([...text.matchAll(/"specrune(?:\.exe)?"/g)].map(m => m[0]))` 然后 `assert.deepEqual([...names].sort(), ['"specrune"', '"specrune.exe"'])`；或对每个 `process.platform === "win32" ?` 出现点逐个 `assert.match`（先 `matchAll` 计数再逐段断言）。

### N4 [minor] F5 的 `&& pkg` 守卫没有任何测试

- 位置：`npm/cli/lib/installer-core.mjs:393`。
- 复现（指定变异 ⑥）：删 `&& pkg` → `npm/` 95/95 全绿。行为确实变坏（探针：`platform:"freebsd", arch:"x64"` + `<npm root>/bin/specrune` 存在时返回 `{"source":"npm-root"}`，而不是 `null`）。
- 修法：`npm/cli/test/global-cli.test.mjs`（现有 npm-root 用例 `:157-174` 之后）加一条：`platform: "freebsd", arch: "x64"`，在 `<root>/bin/specrune` 放诱饵文件，断言 `resolveGlobalCli(...) === null`；再加一条 `arch: ""` 的同款。

### N5 [minor] PATH 兜底档在 Windows 上仍然找不到 `.cmd`（F1 的同类问题留在最后一档）

- 位置：`plugins/dsh/locate.js:116`（`return BIN_NAME;`，win32 上是裸名 `"specrune"`）→ `specruneSpawnPlan("specrune", …)` 不算 shim → `spawn("specrune")`。Windows 的 CreateProcess 对无扩展名只补 `.exe`，**不会**按 `PATHEXT` 找 `specrune.cmd`，于是 `npm i -g specrune`（只有 shim）且状态档/平台包档都落空时仍 ENOENT。
- 对照：`plugins/pi/src/extension.ts:250-258` 有 `findOnPath("specrune.exe")` → `findOnPath("specrune.cmd")` 两档，命中 shim 时返回 `{ command: cmd, viaCmd: true }`；opencode 同款（`plugin.ts:165-174`）。
- 影响面小（正常安装路径上状态档或 npm 平台包档会先命中），但这是同一类 bug 的残留：`locate.js:116` 的注释「由 spawn 报 ENOENT」在 Windows shim 场景下不成立。
- 修法：最后档在 win32 上按 PATH 找 `specrune.exe` 再 `specrune.cmd`，命中 shim 时返回绝对路径交给 `specruneSpawnPlan` 包 `cmd.exe`；或至少改注释说明「裸名兜底只在存在原生 exe 时有效」。

### N6 [nit] `runCliJson` 是死代码，却占了新测试「必须走 plan 的两处」之一

- 位置：`plugins/dsh/plugin.js:213-240`（定义），全仓 `grep -rn "runCliJson"` 只有定义与 `plugins/dsh/test/package.test.mjs:204` 的计数断言；`git show HEAD:plugins/dsh/plugin.js | grep -n runCliJson` 显示 HEAD 上也只有一个定义 → 不是本切片引入的死代码。
- 影响：`package.test.mjs:204` 的 `assert.equal((source.match(/specruneSpawnPlan\(/g) ?? []).length, 2)` 把「一个死函数」钉成了契约；同时 N1 的注释代价也只落在这段死代码上。
- 修法：删 `runCliJson`（及注释），断言改成 1；或在函数上方注明「当前无调用点，为下一次派发路径预留」。

### N7 [nit] 面板顺序用例的锚点被 `SPECRUNE_BIN_APP` 抢先命中，等于没测「状态档在 env 档之后」

- 位置：`plugins/dsh/test/package.test.mjs:135`（`const envAt = body.indexOf("process.env.SPECRUNE_BIN");`）vs `plugins/dsh/panel/lib/index.js:112`（`const fromApp = process.env.SPECRUNE_BIN_APP?.trim();`）、`:114`（`const fromEnv = process.env.SPECRUNE_BIN?.trim();`）。`indexOf("process.env.SPECRUNE_BIN")` 先命中 `…BIN_APP`，所以 `stateAt > envAt` 实际只证明「状态档在 APP 档之后」。
- 复现（追加变异 D）：把 `specruneExe()` 里的状态档整体提到 `fromEnv` 之前 → `✔ 面板 specruneExe 含状态档与中立目录 bin 档且顺序正确`，11/11 全绿；同样变异放进 `locate.js` 会红（那边锚的是 `process.env["SPECRUNE_BIN"]`，`"]` 把 APP 排除掉了，`package.test.mjs:119`）。
- 修法：面板侧锚成 `indexOf("process.env.SPECRUNE_BIN?.")`（`:114` 是可选链）或锚 `const fromEnv`；`locate.js` 侧不动。

### N8 [nit] 新状态档用例的探针 env 在 Windows 上过狠

- 位置：`plugins/dsh/test/package.test.mjs:168`（`{ env: { PATH: "", PATH_ORIG: "" }, cwd, encoding: "utf8" }`）。
- 风险：整体替换 env 会连 `SystemRoot`/`windir` 一起清掉，Windows 上子进程创建/网络栈偶发失败（本机是 WSL 所以本轮只验到 Linux 路径）。清 POSIX 下无害，清 Windows 下是已知坑。
- 修法：`{ ...process.env, PATH: "", SPECRUNE_BIN: "", SPECRUNE_BIN_APP: "", DSH_HOME: "" }`——目的只是屏蔽三档环境覆盖，不必清空整份 env。

### N9 [nit] 参数引号规则与仓内另三份实现同款，但末尾反斜杠仍会破坏

- 位置：`plugins/dsh/locate.js:131`（`args.map((a) => \`"${a.replace(/"/g, '""')}"\`)`）。
- 复核结果：内嵌 `"` 用 `""` 转义 → 经 `cmd /d /s /c` + batch `%*` + C 运行时二次解析后能正确还原（与 `npm/cli/lib/installer-core.mjs:1086-1088` 的 `quoteCmdArg`、`plugins/pi/src/extension.ts:264-266`、`plugins/opencode/src/plugin.ts` 的 `cmdCommandLine` 逐字同款）；非 win32 上调用无害（`isCmdShim` 只看扩展名，普通路径直接透传，新用例已钉住 `assert.deepEqual(native, { command: "/opt/specrune", args: ["hook-serve"], options: {} })`）。
- 残留：参数**末尾有反斜杠**时（`"C:\repo\"`），C 运行时把 `\"` 当转义引号，吞掉收尾引号并把后续参数并进来。仓内四份实现同病，且当前调用点的参数只有 `hook-serve` / `context compile --json …` 这类无尾反斜杠的词，实害为零。
- 修法：四份一起改（`arg.replace(/(\\+)"/g, …)` + 判尾反斜杠加倍），单独改 dsh 只会让四份再次分叉 → 放 Deferred。

### N10 [nit] `...plan.options` 放在对象末尾，未来 plan 增键会静默覆盖 `env`/`cwd`/`windowsHide`

- 位置：`plugins/dsh/plugin.js:111`（`env: { ...process.env, SPECRUNE_REPO: root }, ...plan.options,`）。
- 复核结果：**当前无害**——`specruneSpawnPlan` 的 `.cmd` 分支 `options` 只有 `{ windowsVerbatimArguments: true }`（`locate.js:135`），所以 `cwd`/`windowsHide`/`env` 全部生效；`runCliJson`（`:229`）里 `plan.options` 也排在 `signal`/`windowsHide`/`maxBuffer`/`env` 之前，同样不覆盖。
- 建议：改成 `{ ...plan.options, cwd: root, windowsHide: true, … }`，语义是「计划只补传输层参数，调用方的选项优先」，与 pi 的 `{ ...options, windowsVerbatimArguments: true }`（`extension.ts:277-278`）同构。

## 一致性核查

- **两份 `locateViaState` 仍同构**：`plugins/dsh/locate.js:50-67` 与 `plugins/dsh/panel/lib/index.js:58-77` 都是「体积上限 → JSON.parse（catch 兜住 `statSync` 的 ENOENT）→ 类型/绝对路径校验 → `statSync(...).isFile()`」，逐行对应；F2/F3 两处都改了（追加变异 A/B 证明面板侧只是没有测试，代码本身正确）。
- **`statSync(file)` 文件不存在不会抛到调用方**：`statSync` 在 `try` 内（locate.js:54-59），ENOENT 走 `catch { return ""; }`；用例 ④ 的 `locate(null)`（先 `rmSync` 删状态文件）返回 `legacyBin` 而不是非零退出，实测通过。
- **面板注释顺序**：`panel/lib/index.js:38-47` 是散文没有编号列表，开篇已提 `SPECRUNE_BIN_APP`；`locate.js:7-15` 的 ①–⑦ 与代码一致。无需为面板补号。
- **顺序断言与代码一致性**：`locate.js` 侧锚点正确（`package.test.mjs:119` 用 `"SPECRUNE_BIN"]` 避开 APP 档）；面板侧锚点错位 → N7。
- **`plugins/dsh/package.json` 的 `files` 含 `locate.js`**（`['bin','src','lib','agents','skills','plugin.js','locate.js','panel_follow.js','cordis.patch.yml','locale','panel']`），安装器 `NEUTRAL_RELS` 复制它，`plugin.js` 的 `import { … specruneSpawnPlan } from "./locate.js"` 在实装形态下能解析。

## Deferred

1. **F10 五个 `provideInstallerCore` 去重**：按要求本轮不修；纯测试重构，与功能正确性无关。
2. **面板状态档的行为测试**：`locateViaState` 在 `panel/lib/index.js` 未导出且依赖 `import.meta.url`；追加变异 A/B 实测证明面板侧 F2/F3 无覆盖。要加测试得先把它抽成可注入目录的纯函数——那是下一次面板重构的事，本轮不动。
3. **N9 参数引号统一（尾反斜杠）**：仓内四份实现逐字同款，单独改 dsh 会让四份分叉；应在一次统一重构里改。
4. **规范文档同步**：`.specrune/spec/backend/npm-distribution.md` 仍只写 Windows 插件定位顺序，未记 dsh 状态档、`platforms.cjs` 单一出处与「平台包档保留下个大版本」——属切片 5（`11-20-npm-cli-docs`）。
5. **N2 的 Windows 实机验证**：需要一台 Windows + 全局 npm 安装 + DSH 的环境，本轮（WSL）无法执行；建议在切片 5 开工前补一次，或按 N2 的方案 ① 直接绕开 DSH 的 `.cmd` 行为。
6. **3 条 skip（`goal-host-contract`）**：缺本机构建产物（app.asar / `bin/specrune`），与定位链改动无关。

## Round 2 之后的修复（主会话，逐条）与 Round 3 结论

按本报告 N1–N7 逐条处置，全部改在同一个工作树里，改完重跑全量：

| N | 处置 | 落点 |
|---|---|---|
| N1 | 已修：`HookBridge` 新增 `killTree()`，`.cmd` 分支在 `reason === "timeout" \|\| "dead"` 时走 `taskkill /pid <pid> /T /F`，成功路径仍走 stdin EOF + 裸 kill（避免误杀 update 后代，与 pi/opencode 同款） | `plugins/dsh/plugin.js` |
| N2 | 只加注（不改逻辑）：「面板把绝对路径 `.cmd` 交给 `subprocess.spawn` 是既有通路，但仓库无 Windows 测试覆盖；实机若 EINVAL，改用 `locateViaNpmPackage()` 的原生 exe」 | `plugins/dsh/panel/lib/index.js` 的 `hostExe` 注释 |
| N3 | 已修：二进制名断言从「存在一条正确三元」改成逐个 specrune 三元核对取值，并显式禁止写反形态（`? "specrune" : "specrune.exe"`）；仍保留拼写变体负面断言 | `npm/stage.test.mjs` |
| N4 | 已修并加用例：`freebsd/x64` 与 `freebsd/""` + `<npm root>/bin/specrune` 诱饵 → `resolveGlobalCli()` 必须返回 `null` | `npm/cli/test/global-cli.test.mjs` |
| N5 | 已修：dsh 的 PATH 兜底在 win32 上先 `findOnPath("specrune.exe")` 再 `specrune.cmd`（新增 `findOnPath()`），命中 shim 交给 `specruneSpawnPlan` 包 `cmd.exe`；加源码级顺序断言（该分支被 platform 挡着，Linux 跑不到行为） | `plugins/dsh/locate.js`、`plugins/dsh/test/package.test.mjs` |
| N6 | 只加注：`runCliJson` 上方写明「当前无调用点，保留给下一次派发路径，别在这里退回裸 spawn」，计数断言保持 2 | `plugins/dsh/plugin.js` |
| N7 | 已修：面板顺序用例的锚点改成 `process.env.SPECRUNE_BIN?.`，不再被 `SPECRUNE_BIN_APP` 抢先命中 | `plugins/dsh/test/package.test.mjs` |

**Round 3 结论：绿。** 全量 `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/`
→ **440 tests / 437 pass / 0 fail / 3 skipped**（相对 Round 2 的 438/435 净增 2 条：`freebsd` 守卫用例 + PATH 兜底顺序用例）。

Round 3 的变异复核（每条都先转红再恢复）：

| 变异 | 结果 |
|---|---|
| 面板 `binName` 三元写反（`? "specrune" : "specrune.exe"`） | 红：`面板的 win32/posix 二进制名写反了` |
| `installer-core.mjs` 删 `&& pkg` | 红：`freebsd/x64 不该命中 npm root 档` |
| `locate.js` 删 `!isAbsolute(cliPath)` | 红：状态档用例 `actual: 'shared-cli'` |
| `locate.js` 删 64KB 上限 | 红：状态档用例 80KB 分支 |
| `plugin.js` 的 `runCliJson` 退回裸 `execFileAsync` | 红：`bridge 与 runCliJson 都要走 specruneSpawnPlan` |
| `locate.js` 删 `findOnPath("specrune.cmd")` | 红：`再找 specrune.cmd（顺序与 pi/opencode 一致）` |

Deferred（与 Round 1/2 一致，不阻塞）：五个 `provideInstallerCore` 去重；面板块行为测试
（需先让 `locateViaState` 可注入目录）；平台包档与旧 `<neutral>/bin` 的删除（下个大版本）；
3 条 `goal-host-contract` skip（需本机构建产物）；Windows 实机验证 `subprocess.spawn` 收 `.cmd`。
