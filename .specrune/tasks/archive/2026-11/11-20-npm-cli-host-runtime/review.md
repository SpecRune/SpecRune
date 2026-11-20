# 切片 4（宿主运行时定位链改造）审查 · Round 1

**结论：黄** — 需求与验收主体达成，全量测试绿；但发现 1 条 Windows 上的真实回归风险（[major] F1：dsh 两份运行时把安装期写下的 `.cmd` 直接 spawn），以及若干 minor。修掉 F1 或明确接受它，即可转绿。

审查方式：只读代码 + 实跑测试 + 对工作树做变异验证（全部还原，`git status --porcelain` 复查仍为 16 modified + 1 untracked）。未修改除本文件外的任何仓库文件。

## 环境与改动面

- 分支 `feature/shared-global-cli`，Node v26.13.1（`/usr/sbin/node`），WSL 下 `/mnt/c/Users/jiasui/Documents/Repos/SpecRune`。
- 改动文件：`npm/cli/lib/platforms.cjs`（新增）、`npm/cli/lib/installer-core.mjs`、`npm/stage.mjs`、`npm/stage.test.mjs`、`plugins/dsh/locate.js`、`plugins/dsh/panel/lib/index.js`、`plugins/dsh/test/package.test.mjs`、五个 `plugins/*/test/install.test.mjs`、`plugins/pi/src/extension.ts`（仅注释）、`plugins/opencode/src/plugin.ts`（仅注释）。
- 五个插件 `package.json` 的 `files` 都包含整目录 `lib`，因此发布包会带上 `lib/platforms.cjs`，不存在「测试绿但 tarball 漏文件」的隐患（已逐个核对 `files` 数组）。

## Acceptance Criteria

| # | 条款 | 判定 | 证据 |
|---|---|---|---|
| ① | 全局 CLI 存在时四份实现都返回它，且不再命中平台包 | 满足 | `plugins/dsh/test/package.test.mjs:147` 行为用例首条 `assert.equal(locate({ cliPath: shared }), shared)`（此时 `<neutral>/bin` 里也放着旧副本，仍取状态档）；我另在 `/tmp` 用 `locate.js` 副本起探针，同时造出状态档 + `node_modules/specrune-linux-x64/bin/specrune` → 返回状态档路径。pi/opencode 走同一状态文件（`plugins/pi/src/extension.ts:250`、`plugins/opencode/src/plugin.ts:166`），顺序断言在 `plugins/dsh/test/package.test.mjs:115`、`:131`。**但 Windows `.cmd` 情景下 dsh 实际不可用，见 F1** |
| ② | 两者都不存在时回退平台包 | 满足 | 探针：只造 `node_modules/specrune-linux-x64/bin/specrune` → `/tmp/rvp2/neutral/node_modules/specrune-linux-x64/bin/specrune`；`package.test.mjs:147` 用例 ②③ 断言落回旧 `<neutral>/bin`（迁移期兜底未断） |
| ③ | 都不存在返回 PATH 裸名（Windows `.cmd` 经 `cmd /d /s /c` 启动） | **部分满足** | 探针：清空所有档 → `"specrune"`。pi（`plugins/pi/src/extension.ts:250`、`:276`）与 opencode（`plugins/opencode/src/plugin.ts:166`、`:173`）都用 `viaCmd` 走 `cmd.exe /d /s /c`；**dsh 的 `locate.js` / `plugin.js` / `panel/lib/index.js` 全文没有任何 `.cmd` 处理**（`grep -rn "cmd.exe|isCmdShim" plugins/dsh/…` 无命中）→ 见 F1 |
| ④ | 平台表单一出处 + 四份镜像对账 | 满足（包名部分），二进制名有缺口 | 唯一出处 `npm/cli/lib/platforms.cjs`，唯一生产消费者 `npm/cli/lib/installer-core.mjs:72`、`:74`；`npm/stage.test.mjs:158-211` 逐项对账 + 负面断言（`installer-core.mjs` 里再抄表即红）。变异 b 转红，见下表。缺口见 F4 |
| ⑤ | 三个宿主 `node --test` 全绿 | 满足 | 见下方「测试证据」 |

### 测试证据

```
$ node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/
ℹ tests 437
ℹ pass 434
ℹ fail 0
ℹ skipped 3
ℹ todo 0
ℹ duration_ms 18454.256146
```

分目录：`npm/` 95 / `plugins/claude/` 43 / `plugins/codex/` 48 / `plugins/dsh/` 172（169 pass + 3 skip）/ `plugins/opencode/` 36 / `plugins/pi/` 43 = 437。

关于「预期 436 / 433」：实测 437 / 434，差 +1 是**正常的**，不是多出来的脏改动。本切片对测试文件的净变化是「2 条顺序用例改名 + 1 条新增行为用例」：

```
$ git diff -U0 -- 'plugins/**/test/*.mjs' 'npm/stage.test.mjs' | grep -E '^\+test\(|^-test\('
+test("locate.js 的定位链含状态档与同目录 bin 档且顺序正确", () => {
+test("面板 specruneExe 含状态档与中立目录 bin 档且顺序正确", () => {
+test("locate.js 的状态档：只认存在的文件，其余落下一档", () => {
-test("locate.js 的定位链含同目录 bin 档且顺序正确", () => {
-test("面板 specruneExe 含中立目录 bin 档且顺序正确", () => {
```

即 HEAD 基线是 436/433，本切片 +1 后为 437/434。

3 条 skip 全在 `plugins/dsh/test/goal-host-contract.test.mjs`：

```
﹣ DSH goal 宿主契约 # 本机没有 DSH 的 app.asar（DSH_ASAR 可指定）
﹣ G. 技能引用的 CLI 命令真实存在 # bin/specrune 未构建
﹣ K. 技能声明的事实可复现 # bin/specrune 未构建
```

均因缺少本机构建产物（app.asar / `bin/specrune`），与本切片改动无因果关系，确认无关。

## Findings

### F1 [major] dsh 两份运行时会直接 spawn 安装期写下的 `.cmd`，Windows 上钩子桥静默降级

- 位置：`npm/cli/lib/installer-core.mjs:387`（`findCommandOnPath("specrune")`，PATHEXT `.COM;.EXE;.BAT;.CMD`）→ `:388`（返回 `{ path, viaCmd: isCmdPath(onPath) }`）→ `:1451-1453`（`ensureSharedCli` 只取 `.path`）→ `plugins/dsh/src/install.mjs:1263-1268`（`cliPath: result.bundledBinary`）→ `plugins/dsh/locate.js:46-61`、`:88-95` → `plugins/dsh/plugin.js:102`（`spawn(locateSpecruneBinary(), ["hook-serve"], …)`）与 `:218`（`execFileAsync(locateSpecruneBinary(), args)`）；面板同构：`plugins/dsh/panel/lib/index.js:57-72`、`:106-125`。
- 现象：Windows 上 `npm i -g specrune` 后，PATH 里只有 `specrune.cmd`（npm 生成的 shim，无同名原生 exe），`findCommandOnPath` 会命中它，于是安装器把 `C:\…\npm\specrune.cmd` 写进 `cliPath`。dsh 运行时把该路径原样交给 `spawn`/`execFile` —— Node 不允许直接执行 `.cmd`/`.bat`（抛 `EINVAL`），桥接启动失败、按现有逻辑进入冷却，用户侧表现为「注入/子代理不工作」且没有明确报错。
- 影响面：Windows + npm 全局安装 + DSH 这一组合下的主功能静默失效。Linux/macOS 不受影响；pi/opencode 不受影响（它们有 `viaCmd` 分支）。
- 关键对照：同一份状态文件，`plugins/pi/src/extension.ts:250` 是 `if (fromState) return { command: fromState, viaCmd: isCmdShim(fromState) }`，`:276` 走 `cmd /d /s /c`；opencode 同款（`plugins/opencode/src/plugin.ts:166`、`:173`）。安装器侧自己也懂 `.cmd`（`installer-core.mjs:303-325` `spawnCapture`、`:1136-1151` `runSkillsCli`）。唯独 dsh 两个运行时丢了 `viaCmd` 这一信息——而 `resolveGlobalCli` 明明已经算出来了（`isCmdPath`）。
- 复现（无需 Windows）：读上述四处即可；测试侧无任何覆盖——`plugins/dsh/test/` 里没有任何 `.cmd` 用例（`grep -rn "cmd" plugins/dsh/test` 只命中无关文案），所以这个回归不会让任何用例转红。
- 修法（择一）：
  1. 运行期：`locateSpecruneBinary()` 返回 `{ command, viaCmd }`（对齐 pi/opencode），`plugin.js:102`/`:218` 与 panel 的 spawn 处对 `.cmd|.bat` 走 `ComSpec /d /s /c`；
  2. 安装期：`ensureSharedCli` 在 `viaCmd` 为真时，优先改用 npm 平台包里的原生 exe（`<npm root -g>/specrune-windows-x64/bin/specrune.exe`）写进 `cliPath`，写不到再退回 `.cmd` 并告警；
  3. 最低成本兜底：状态档若以 `.cmd|.bat` 结尾则跳过该档（落回平台包/旧 bin），并在 doctor/status 里报一条提示。
  建议 1（运行期对齐），顺带把 pi/opencode 与 dsh 的契约统一。

### F2 [minor] `locateViaState` 不校验 `isAbsolute`，相对 `cliPath` 会被原样采用并相对宿主 cwd 解析

- 位置：`plugins/dsh/locate.js:57`、`plugins/dsh/panel/lib/index.js:68`（`return statSync(cliPath).isFile() ? cliPath : ""`）。
- 复现：`/tmp` 探针，`process.chdir("/tmp/rvp2")`，状态写 `{"cliPath":"relfile"}` 且 `/tmp/rvp2/relfile` 存在 →

  ```
  cliPath 相对路径且 cwd 下存在  → locateViaState: "relfile" | 整链: "relfile"
  ```

- 影响：设计写的是「安装器写下的绝对路径」。手工编辑或第三方生成器写进相对路径时，解析基准变成宿主进程 cwd（DSH 可能是任意目录），可能 spawn 到同名意外文件；也让 `plugin.js:193` 打印的路径不可定位。
- 修法：`import { resolve, isAbsolute } from "node:path"`，条件改成 `isAbsolute(cliPath) && statSync(cliPath).isFile()`。两处一起改。

### F3 [minor] 状态文件读取无大小上限，每轮 hook 都会全量 `readFileSync`

- 位置：`plugins/dsh/locate.js:49`、`plugins/dsh/panel/lib/index.js:60`。
- 现象：文件在仓库外、可被手工写坏（例如误把别的 JSON/大文件覆盖进来）。`readFileSync` 全量读 + `JSON.parse`，几百 MB 时会阻塞事件循环（DSH main 是 Electron main 进程），每轮 hook 都要付出这份代价。
- 修法：先 `statSync(path).size` 卡一个上限（如 64KB），超限直接落下一档；成本一行。

### F4 [minor] 二进制名的四处镜像没有任何对账，只有「现算函数 vs TARGETS」被钉住

- 位置：`npm/stage.test.mjs:194-203` 只对账 `cliBinaryName()`；而镜像里的文件名各写一份：`plugins/pi/src/extension.ts:192`、`plugins/opencode/src/plugin.ts:107`、`plugins/dsh/locate.js:23`（`BIN_NAME`）、`plugins/dsh/panel/lib/index.js:82`（`locateViaBundledBinary` 内联三元）、`:98`（`binName`）、`:119`（DSH_HOME 内联三元）。
- 复现（变异 g）：把 `plugins/pi/src/extension.ts:192` 与 panel 的 `binName` 同时改成 `specrunex.exe`/`specrunex` →

  ```
  $ node --test npm/ plugins/dsh/ plugins/pi/
  ℹ tests 310   ℹ pass 307   ℹ fail 0
  ```

  全绿 → 镜像里的二进制名漂移无人发现。`plugins/dsh/locate.js` 的 `BIN_NAME` 属于例外：它被 `:147` 的行为用例间接兜住（改坏后 `✖ locate.js 的状态档：只认存在的文件，其余落下一档` 转红），但那是副作用而非对账。
- 影响：与包名漂移同级（「包名对了、文件名不对，全局探测照样静默失效」，`npm/stage.test.mjs:194` 的注释自己就这么说），只是发现渠道少了。
- 修法：在 `npm/stage.test.mjs` 的对账循环里加一条：对每个镜像文本断言 `/"specrune\.exe" : "specrune"/` 与 `cliBinaryName("win32")/cliBinaryName("linux")` 一致；或直接断言四份文本里出现的二进制名集合 ⊆ `{cliBinaryName("win32"), cliBinaryName("linux")}`。

### F5 [minor] `platformPackageName` 返回空串的契约与唯一生产调用方冲突，注释也已过期

- 位置：`npm/cli/lib/platforms.cjs:22-28`（注释：「未知平台返回空串：调用方据此跳过这一档」）vs `npm/cli/lib/installer-core.mjs:390-392`：

  ```js
  const candidate = join(root, platformPackageName(platform, arch), "bin", cliBinaryName(platform));
  ```

- 实测：`platformPackageName("freebsd","x64") === ""` → 候选退化成 `<npm root -g>/bin/specrune`（`join` 把空段吃掉）。这不再是「按命名规则算出的包名路径」，而是一个碰巧存在的目录下同名文件就可能被误判为 `source: "npm-root"`。
- 同时 `installer-core.mjs:367-369` 的注释「未知 platform-arch 组合不再提前返回空，而是照命名规则算出一个候选路径去探」在本次重构后已不成立（旧内联实现确实会拼 `specrune-freebsd-x64`）。
- 影响：非 win32/linux/darwin 目标（FreeBSD 用户正用 `go build` 自编时很常见）或 `arch` 为空时，探测语义变了；概率低但属于「注释保证的事实现已不成立」。
- 修法：`const pkg = platformPackageName(platform, arch); if (pkg) { … }`，并把 `:362-370` 的注释改回「未知组合跳过该档」。

### F6 [minor] 只缺 `platforms.cjs` 时，用户看到的报错指向错误的文件

- 位置：`plugins/claude/src/install.mjs:34`、`plugins/codex/src/install.mjs:34`、`plugins/dsh/src/install.mjs:50`、`plugins/opencode/src/install.mjs:31`、`plugins/pi/src/install.mjs:31`；文案来自本切片的 `copySharedLib` 变更面。
- 复现（变异 f）：把 `plugins/dsh/test/install.test.mjs:58-66` 的复制清单退回只复制 `installer-core.mjs` →

  ```
  原始错误: Cannot find module '/tmp/specrune-dsh-pkg-FdypgK/pkg/lib/platforms.cjs'
  imported from /tmp/specrune-dsh-pkg-FdypgK/pkg/lib/installer-core.mjs
  specrune-dsh: 无法加载共享安装核心 lib/installer-core.mjs：插件包不完整（缺少该文件）。
  ```

  → 51 条用例转红，说明「五个插件隔离副本补 `platforms.cjs`」确实必要（不是冗余改动）。但用户看到的最后一句把「缺 `platforms.cjs`」说成「缺 `installer-core.mjs`」。
- 修法：文案改成「缺少 lib/installer-core.mjs 或 lib/platforms.cjs」并把 `error.message` 原样附上（现已附 `原始错误`，但主句仍然误导）。

### F7 [nit] `npm/stage.test.mjs:175-176` 的「项数」断言恒真，多余项无法发现

- 机制：正则 `/"specrune-(?:linux|darwin|windows)-(?:x64|arm64)"/g` 只可能匹配 6 个合法包名，`Set` 去重后 `size` 恒 ≤ 6 == `targetCount`，所以这条断言对「多抄一项」永远为真。
- 复现（变异 e）：`plugins/pi/src/extension.ts` 表里加 `"win32-ia32": "specrune-windows-ia32",` → `✔ 插件与安装器的平台映射不漂移`（16/16 全绿）。虽然该包名不在 `targetCount` 语义内，但注释声称它防「陈旧或多余的包名」，实际只防不了多余项。
- 修法：改为解析镜像对象键集合后与 `Object.keys(launcher.TARGETS)` 做集合相等断言，或删掉这条（缺项已被逐项 `assert.match` 覆盖）。

### F8 [nit] `npm/stage.mjs:169` `INSTALLER_CORE_REL` 已成死变量

`const INSTALLER_CORE_REL = SHARED_LIB_RELS[0];` 全文仅此一处出现（`grep -c` = 1）。原 `copyInstallerCore` 用它拼路径，重构后无人引用。删掉，避免后来者以为还有单点语义。

### F9 [nit] `plugins/dsh/locate.js:3-18` 的顺序注释漏了第一档

注释列 ① SPECRUNE_BIN … ⑥ PATH，但代码 `:89` 的第一档是 `SPECRUNE_BIN_APP`（注释开头虽提了「壳注入的 SPECRUNE_BIN_APP 只在 Harness 壳里存在」，但编号列表里没有它）。panel 侧 `:39` 是同样写法。补一行 `① SPECRUNE_BIN_APP` 更严谨。

### F10 [nit] 五个 `provideInstallerCore` 的复制清单重复五份

`plugins/claude/test/install.test.mjs:70`、`plugins/codex/test/install.test.mjs:70`、`plugins/dsh/test/install.test.mjs:58`、`plugins/opencode/test/install.test.mjs:111`、`plugins/pi/test/install.test.mjs` 同款循环。再加第三个共享文件时又要改五处；抽一个 `SHARED_LIB_RELS` 常量（或从 `npm/stage.mjs` 导出后引用）即可。

## 变异验证

| # | 变异点 | 期望 | 实测 | 转红 |
|---|---|---|---|---|
| a | 删 `plugins/dsh/locate.js:93-95` 的 `locateViaState()` 调用点 | `plugins/dsh` 顺序用例红 | `✖ locate.js 的定位链含状态档与同目录 bin 档且顺序正确`；`AssertionError [ERR_ASSERTION]: 状态里的 cliPath 必须排在 SPECRUNE_BIN 之后`（tests 9 / pass 8 / fail 1） | 是 |
| a2 | 删 `plugins/dsh/panel/lib/index.js:111-113` 的调用点 | 面板顺序用例红 | `✖ 面板 specruneExe 含状态档与中立目录 bin 档且顺序正确`；`AssertionError: 面板的状态档必须排在 SPECRUNE_BIN 之后` | 是 |
| b | `plugins/dsh/locate.js` 表里 `"win32-x64"` 改成 `"specrune-win32-x64"` | `npm/stage.test.mjs` 红；dsh 自身是否红 | `✖ 插件与安装器的平台映射不漂移`；`AssertionError: plugins/dsh/locate.js 的平台映射缺少 win32-x64 → specrune-windows-x64`（npm/ 16 / 15 pass / 1 fail）。**`plugins/dsh/` 171/168/0 全绿** → dsh 自己的用例不看表，只有跨目录跑 `npm/stage.test.mjs` 才红（夹具漏洞，见 F7 同源） | 是（仅 npm/） |
| c | `npm/stage.mjs:165-168` `SHARED_LIB_RELS` 删掉 `lib/platforms.cjs` | 产物断言红 | `✖ stage 生成全部 12 个包…`；`Error: ENOENT: no such file or directory, open '/tmp/specrune-stage-cfCXEV/dist/npm/specrune-opencode/lib/platforms.cjs'` | 是 |
| d | `plugins/dsh/locate.js:57` 的 `isFile` 过滤改成直接 `return cliPath;` | 应有用例发现 | `✖ locate.js 的状态档：只认存在的文件，其余落下一档`（dsh 172 / 168 pass / 1 fail） | 是 |
| e | `plugins/pi/src/extension.ts` 表里加 `"win32-ia32": "specrune-windows-ia32",` | 对账用例红（注释声称防「多余包名」） | `✔ 插件与安装器的平台映射不漂移`，npm/ 16/16 全绿 | **否**（F7） |
| f | `plugins/dsh/test/install.test.mjs` 只复制 `installer-core.mjs` | 隔离副本用例红并给出真实原因 | 51 条红；`Cannot find module '…/lib/platforms.cjs' imported from '…/lib/installer-core.mjs'` | 是 |
| g | pi `:192` + panel `binName` 的二进制名改成 `specrunex` | 应有对账发现 | npm/ + dsh/ + pi/ = 310 / 307 pass / 0 fail 全绿 | **否**（F4） |

补充说明：变异 a/b/c/f 与 e/g 都在工作树内直接改、跑完立即原样写回，`git diff --stat`（`locate.js` 53+/26-、panel 34+/7-…）与初始完全一致；最终 `git status --porcelain` 仍为 16 M + 1 untracked。

## 安全与健壮性（状态文件）

`<neutral>/specrune-install.json` 在仓库外、可被手工改，`locateViaState` 的实测表现（`/tmp` 探针，`process.chdir` 到探针目录）：

| 输入 | `locateViaState()` | 整链结果 | 评价 |
|---|---|---|---|
| `{"cliPath":"/…/adir"}`（目录） | `""` | 落平台包 | 正确（`statSync().isFile()`） |
| `{"cliPath":"relfile"}`（相对路径，cwd 下存在） | `"relfile"` | `"relfile"` | **F2** |
| `{"cliPath":"/…/nope"}` | `""` | 落平台包 | 正确 |
| `{"cliPath":"  /…/relfile\n"}` | `""` | 落平台包 | 正确（不 trim，宁可落档） |
| `[{...}]` / `"hello"` / `null` / `{"cliPath":123}` / `{}` | `""` | 落平台包 | 正确，无崩溃 |
| 坏 JSON `{not json` | `""` | 落平台包 | 正确，`catch` 兜住 |
| 超大 JSON | 无上限 | — | **F3** |

路径注入的威胁模型：能写 `<neutral>/specrune-install.json` 的攻击者同样能写 `<neutral>/locate.js`、`<neutral>/plugin.js`（同目录、同权限），因此「让 dsh 去 spawn 任意可执行文件」不构成权限提升，**不按安全问题计**。真正的成本是把不可信输入当路径用的两类工程风险（F2 相对路径、F3 无上限）——都便宜可修。

## 一致性与兼容性核查

- **两份 dsh 运行时同序**：`plugins/dsh/locate.js:88-109` 与 `plugins/dsh/panel/lib/index.js:106-121` 均为 `SPECRUNE_BIN_APP → SPECRUNE_BIN → 状态档 → 旧 <neutral>/bin → npm 平台包 → $DSH_HOME/specrune/bin → PATH 裸名`，无一侧漏档或换序；两处 `locateViaState` 实现字面同构（含同样的 F2/F3）。
- **`neutralDir()` 与 panel「向上两级」等价**：`plugins/dsh/locate.js:40-42` 用 `import.meta.url` 的 dirname，panel 用 `dirname(fileURLToPath(import.meta.url))/../..`。安装产物布局是 `<neutral>/locate.js` 与 `<neutral>/panel/lib/index.js`（`plugins/dsh/test/install.test.mjs:301-317` 的 `NEUTRAL_RELS` 直接列了这两条路径），两者确实同指 `<neutral>`；profile 里是 symlink，`import.meta.url` 解析后同样落在中立目录。✅
- **迁移期兜底未删**：旧 `<neutral>/bin/specrune`（`locate.js:64-71`）、npm 平台包（`:76-85`）、`$DSH_HOME/specrune/bin`（`:99-107`）三档都在，且顺序都排在状态档之后；`package.test.mjs:147` 的用例 ②③ 正是钉这条。
- **pi/opencode 未受影响**：`git diff plugins/pi/src/extension.ts plugins/opencode/src/plugin.ts` 全是注释行，表与逻辑零改动；Windows `.cmd` 经 `cmd /d /s /c` 的既有行为仍在（`plugins/pi/src/extension.ts:268-276`、`:1201-1218`）。

## Deferred

1. **规范文档未同步**：`.specrune/spec/backend/npm-distribution.md:145-148` 仍只写「Windows 插件定位顺序」，未记录 dsh 的状态档、`platforms.cjs` 单一出处与「平台包档保留到下个大版本」。属切片 5（`11-20-npm-cli-docs`）范围，本切片不动是对的。
2. **面板侧状态档没有行为测试**：`locateViaState` 在 `panel/lib/index.js` 未导出，且依赖 `import.meta.url` 位置，测试需要引入可注入的目录参数——那是 F1 重构（契约对齐 pi）时顺手做的事，单独为它加测试会固化当前签名。
3. **旧 `<neutral>/bin` 副本与 npm 平台包档的删除**：policy 已写明「下个大版本删」，属版本策略，不在本切片。
4. **3 条 skip（`goal-host-contract`：无 app.asar / `bin/specrune` 未构建）**：需要本机构建产物，与定位链改动无关，保持现状。
5. **五个 `provideInstallerCore` 去重（F10）**：纯测试重构，与功能正确性无关，可并入下一次测试整理。
