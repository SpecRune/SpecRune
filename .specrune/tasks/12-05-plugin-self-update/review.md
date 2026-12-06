# Review ledger

## Findings

### F1 · major · .specrune/spec/npm/npm-distribution.md:288-293
Evidence: §反模式最后一条仍是「在非交互环境里悄悄 `npm i -g`：CI、`--dry-run` 与安装器的自动升级链（detached spawn，必然非 TTY）…不满足就打印安装命令并失败」，而同文件 §install-awareness「项目安装自动跟随」已改成「先 `npm i -g specrune-<adapter>@<目标>` 再刷新」。父任务 prd 的 Q2 裁定（用户：允许带护栏）与本任务 R5 都要求红线收窄为「不新装」；两段同时成立时，规范自己判定新行为违规。
- Fix (Round 1 后): 反模式重写为「在非交互环境里**新装**全局包」——判定 `stdout.isTTY && !env.CI`，不满足只打印安装命令、不装（找共享 CLI 的安装器因此失败，不落半装状态；npx 引导只是附加动作，提示后继续）；**已安装包的原地升级不在此列**：`specrune upgrade`、`specrune-<host> upgrade` 与跟随链把已全局安装的包钉到目标版本，非交互也执行，且永不新装（req:upgrade-contract#installer-self-update）。
- verified: Round 2 报告 §F1 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F2 · major · npm/cli/lib/installer-core.mjs（`upgrade()` 的 `handoff()`）
Evidence: `handoff()` 以 `stdio: "inherit"` 调 `spawnCapture` 但没传 `timeout`，沿用默认 5000 ms。新副本要做 `npm root -g` ×2（其中 `resolveGlobalCli` 内一次，`installer-core.mjs:443`）加最多两个 scope 的 install（CLI 探测、skills 子进程、写宿主文件）；超过 5 s 即被 SIGTERM——旧进程得到 `ETIMEDOUT` 打「无法启动全局副本」退出 1，新副本刷新被中途杀死（npm 包已升、状态与宿主文件未更新）。reviewer 实证：`spawnSync` inherit + 默认 timeout 跑 6.5 s 子进程 → `{"status":null,"signal":"SIGTERM","error":{"code":"ETIMEDOUT"}}`，ms=5009。prd R2「由全局新副本接管…透传退出码」在慢机器上不成立；design.md:52-53 只写「spawn…透传退出码」，是设计遗漏转成的真实缺陷。
- Fix (Round 1 后): `handoff()` 的 spawnCapture options 加 `timeout: 0`（不套默认值；新副本自己每一步有上限：view 15 s / root 5 s / install 300 s）。design.md 流程图交接行同步；`upgrade.test.mjs` 既有交接用例加断言 `handoff.options.timeout === 0`。
- verified: Round 2 报告 §F2 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F3 · minor · npm/cli/lib/installer-core.mjs（`upgrade()` 的 `npm i -g` 调用）
Evidence: `upgrade --json` 走真升级时 `npm i -g` 仍 `stdio: "inherit"`，npm 的进度与告警直接落在 stdout，`--json` 的单一 JSON 文档被污染（logging-guidelines 的 `--json` 硬边界）。
- Fix (Round 1 后): `npm i -g` 的 options 改 `...(opts.json ? {} : { stdio: "inherit" })`——`--json` 下捕获输出，stderr 转写到 `ctx.stderr`（`if (opts.json && installed && installed.stderr) ctx.stderr.write(installed.stderr);`）。新增用例「upgrade --json 真升级：npm i -g 的输出不进 stdout，告警转写到 stderr」（harness 的假 npm 带 `installStderr: "npm WARN deprecated\n"`，替身新副本在带 `--json` 时往 stdout 打一行 JSON 模拟真实交接链），断言 `install.options.stdio === undefined`、stdout 可 `JSON.parse`、stderr 含告警、交接仍发生 1 次。
- verified: Round 2 报告 §F3 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F4 · minor · core/internal/cli/npm.go（`npmDeps.installGlobal`）
Evidence: Go 侧 `installGlobal` 走 `runNpm`（`cmd.Output()` 捕获），npm 的进度与权限报错用户当场看不到；design.md:80 / implement.md:31 都写「stdio 继承，权限错误可见」。
- Fix (Round 1 后): `npmDeps` 加 `stdout` / `stderr` 两个 `io.Writer` 字段；`installGlobal` 改走新的 `runNpmInherit(args, timeout, stdout, stderr)`（`cmd.Stdout/Stderr` 直连调用方的流，`Run()`；ExitError → 「npm %s 失败：%w（输出见上）」）；`runNpm` 改为先 `newNpmCmd(args, timeout)`（`context.WithTimeout` + `exec.LookPath(npmBinaryName())`，找不到时 `cancel()` 再报错）再 `Output()`；`runNpmUpgrade` 开头 `deps.npm.stdout, deps.npm.stderr = a.Stdout, a.Stderr`。新增 `TestRunNpmInheritStreamsToWriters`（假 npm 写 out-line / err-line；非零退出报 `npm boom 失败`；零值 `npmDeps` 的 nil 流不 panic）。
- verified: Round 2 报告 §F4 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F5 · minor · .specrune/spec/cli-contract.md（`#env-contract-authoritative`）
Evidence: 新增的进程间环境变量 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF`（installer-core.mjs:781）未登记 env 契约表；A 任务新增的 `SPECRUNE_NPX_BOOTSTRAP` 同样缺席。
- Fix (Round 1 后): 表里在 `SPECRUNE_LAUNCHER` 之后补两行——`SPECRUNE_NPX_BOOTSTRAP`（`npm/cli/lib/launcher.js` 写；`internal/specrune/installchannel.go` 常量 `NpxBootstrapEnv`，`internal/cli/misc.go` 读取；propagate；npx 引导结果五态，`init` 据此决定要不要再提示；req:npm/npm-distribution#launcher-contract）与 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF`（`npm/cli/lib/installer-core.mjs` 交接时写、新副本读；propagate；`=1` 表示本进程是升级后的全局副本，就地刷新不再交接；req:upgrade-contract#installer-self-update）。
- verified: Round 2 报告 §F5 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F6 · nit · core/internal/cli/autoupdate.go:367-370
Evidence: 旧安装器的 hint「运行 specrune upgrade 把它升到 %s」传的是 `cliVersion`（带 `v`），与同一循环里 `--to` 用的 `target`（已剥 `v`）不一致。
- Fix (Round 1 后): hint 改用 `target`；`autoupdate_test.go:641` 期望同步为「升到 0.14.0」。
- verified: Round 2 报告 §F6 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F7 · nit · core/internal/cli/npm.go:259
Evidence: 安装器退出码 2 的文案 `安装器 %s 还没有 upgrade 子命令；它已升到 npm 上的 %s`，第二个 `%s` 填的是 `target` 而不是安装器路径。
- Fix (Round 1 后): 文案改为「%s: 安装器 %s 还没有 upgrade 子命令；npm 包已升到 %s，重跑 specrune-%s install 刷新安装」，参数 `(pkg, installer.path, target, adapter)`；既有用例断言的「还没有 upgrade 子命令」仍命中。
- verified: Round 2 报告 §F7 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### F8 · nit · .specrune/spec/core/cli-command-surface.md:190
Evidence: 「**显式拒绝**：`fs.NArg() > 0` → `usagef`（`:86`）」——行号锚点陈旧（`cmdUpgrade` 实际在 upgrade.go:100）。
- Fix (Round 1 后): 括注改为「（`cmdUpgrade`）」，不再钉行号。
- verified: Round 2 报告 §F8 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### 附带 · 注释口径 · core/internal/specrune/installchannel.go:13、installchannel_test.go:10-11
Evidence: reviewer 核对「npm 渠道会拒绝」残留时指出头注释仍写「供 upgrade 拒绝自更新」、测试注释仍写「守着 upgrade 拒绝」。
- Fix (Round 1 后): 改为「供 upgrade 分流到 npm 升级链、init 识别 npx 缓存目录并决定是否提示、doctor 报告安装渠道」；测试注释同步。
- verified: Round 2 报告「附带」两项 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### 附带 · 规范注入预算 · .specrune/spec/npm/npm-distribution.md
Evidence: F1 的红线改写让文件正文到 24744 B，超过注入预算 24576 B（`TestSpecCheckGateSpecFilesFitMaxFileBytes` 红）。
- Fix (Round 1 后): 把 §包模型里「追踪旗标透传」的说明段（约 1.9 KB）搬进文件末尾的 `## 附录` → `### 追踪旗标透传（说明）`（附录不参与注入），正文原位留一行指引；原紧随其后的「旧版 `specrune` 缺少该文件时…」一并挪过去保持邻接。`TestSpecCheckGate` 转绿。
- verified: Round 2 报告「附带」两项 resolved（head efcd029c）；Round 3 回归确认仍成立（head 9c065300）。

### N1 · minor · npm/cli/lib/installer-core.mjs（`upgrade()` 的 `npm i -g` 失败分支）
Evidence（Round 2）：非 `--json` 时 `npm i -g` 走 `stdio: "inherit"`，真实 `spawnSync` 返回的 `stdout/stderr` 是 `null`，`npmFailureHint(installed.stderr)` 拿不到内容，design.md:51 / prd.md:93 承诺的「EACCES/EPERM 给 prefix 提示」只在 `--json` 路径出现。实证（真实 `createInstaller` + 假 npm）：`{"argv":"upgrade","stderr":"specrune-fake: npm install -g specrune-fake@1.1.0 失败。"}` vs `--json` 路径带「全局 npm 目录不可写…」。测试没红是因为替身在 inherit 模式下仍返回 `stderr: "npm ERR! code EACCES"` 字符串。
- Fix (Round 2 后): 不改 stdio（npm 的进度条走 stderr，pipe 它会让交互终端里最长 5 分钟的安装看起来卡死），失败分支改为「拿得到 npm 的 stderr 就按内容提示，拿不到只补通用引导」：`const npmStderr = (installed && installed.stderr) || ""`；有内容则原样转写（补结尾换行，成败都写回）；`hint = npmFailureHint(npmStderr) || "若是权限问题：在权限足够的终端里手动执行该命令后重跑。"`；失败消息不再重复 npm 输出的末 3 行（`tailLines` 已无引用，删除）。替身改为忠实于 `spawnSync`（被继承的流返回 `null`）：用例「npm i -g 失败 → 退出 1…」改断通用引导且不出现「全局 npm 目录不可写」；新增「upgrade --json：npm i -g 失败 → stderr 转写 npm 输出并按内容给权限提示，stdout 保持干净」。design.md:51 同步。
- verified: Round 3 报告 §N1 resolved（变异 8/8 被捕获，真实探针两条路径符合 design.md:51-53；head 9c065300）。失败分支的提示措辞在 N8 再收紧一次。

### N2 · nit · .specrune/spec/npm/npm-distribution.md:302
Evidence（Round 2）：附录搬家把「旧版 `specrune` 缺少该文件时，安装器提示升级 `specrune`。」一并带到文件末尾，它的先行词是正文「project 安装缺 `.specrune/workflow.md` 时自动 init」段的 workflow.md。
- Fix (Round 2 后): 该句挪回正文 `:40`（「…不写盘。」之后、追踪旗标指引句之前），附录末尾不再有它；`TestSpecCheckGate` 仍过。
- verified: Round 3 报告 §N2 resolved（npm-distribution.md:40，全文仅此一处，TestSpecCheckGate ok；head 9c065300）。

### N3 · nit · plugins/dsh/src/install.mjs:1273
Evidence（Round 2）：DSH 的导出面 `export const { install, uninstall, status, parse, main }` 少了 `upgrade`，其余四个宿主都有；命令本身可用（`main` 内部路由），只是导出面不一致。
- Fix (Round 2 后): 导出列表补 `upgrade`；`node --test plugins/dsh/test/package.test.mjs plugins/dsh/test/install.test.mjs` 69 pass。
- verified: Round 3 报告 §N3 resolved（五宿主导出行一致；head 9c065300）。Round 3 后由 npm/cli/test/plugin-exports.test.mjs 钉住，见 N6。

### N4 · nit · .specrune/tasks/12-05-plugin-self-update/prd.md:93
Evidence（Round 3）：权限一格写「EACCES/EPERM 给 prefix 提示」，与 design.md:51-53 已评审通过的取舍（非 `--json` 只补通用引导）对不上；文档滞后。
- Fix (Round 3 后): 该格改写为两条路径的差别，并补「npm 没跑完（超时 / 起不来）写出原因」。
- verified: 本地 diff 核对（head 见 Round 3 修复后的提交）。

### N5 · nit · npm/cli/test/upgrade.test.mjs:114-120
Evidence（Round 3）：替身 `inherited(stream)` 的参数没用上；数组形态 `["inherit","inherit","pipe"]` 按整体判断，会把被 pipe 的 stderr 也返回 null；成功路径固定返回空串而不是 null。
- Fix (Round 3 后): `inherited(fd)` 按下标判断；失败与成功路径在继承时都返回 `null/null`；新增 `installError` 选项模拟没跑完的 npm（`status: null` + `error`）。
- verified: `node --test npm/cli/test/upgrade.test.mjs` 30 pass。

### N6 · nit · plugins/*/src/install.mjs 导出面无测试钉住
Evidence（Round 3）：没有任何断言检查 `upgrade` 被导出；N3 那种漏词回退不会让任何用例变红。
- Fix (Round 3 后): 新增 `npm/cli/test/plugin-exports.test.mjs`，遍历五个宿主的 `src/install.mjs`，断言 `install / uninstall / status / upgrade / parse / main` 六个名字都是函数；`Taskfile.yml` 的 `npm:test` 枚举该文件。
- verified: 该文件 5 pass；`task npm:test` 185 pass / 1 skipped。

### N7 · nit · 本账本三处
Evidence（Round 3）：`:55` / `:97` 把 `package.test.mjs + install.test.mjs` 的 69 个用例标成 `node --test plugins/dsh/test/`（按目录是 105 pass / 3 skipped）；逐条只有 Fix 事件、没有 verified 事件；`:61` 的「reviewer 子代理」与 R1 报告自述「主会话内联执行」口径不一。
- Fix (Round 3 后): 命令改成两文件形态；每条补 verified 事件行；`:61` 改为「子代理会话内联执行，无再派发」。
- verified: 本脚本按行前缀插入后 `git diff` 核对。

### N8 · nit · npm/cli/lib/installer-core.mjs `upgrade()` 失败分支
Evidence（Round 3）：npm 超过 300 s 被杀（`error.code = "ETIMEDOUT"`）或起不来时也收到「若是权限问题」的引导，`error` 一个字没打出来。
- Fix (Round 3 后): 有 `installed.error` 时在失败行写出原因；提示按优先级：npm stderr 内容 → 超时提示 →「进程没有正常结束」→ 权限味通用引导。用例「upgrade：npm i -g 没跑完 → 写出原因，不再给权限味的提示」。
- verified: `node --test npm/cli/test/upgrade.test.mjs` 30 pass；`task npm:test` 185 pass / 1 skipped。

## Rounds

### Round 1 — 2026-12-05
Diff: c57fc207..ef1b5ce1（feat/plugin-self-update → feat/npx-bootstrap，PR #149 Draft；提交：a9e0b5f9 安装器 `--version`/`upgrade`、79bc3ddf 五个宿主导出 `upgrade`、40a8d23e CLI npm 渠道与跟随链、4a2c89bb 跟随链剥 `v` 前缀、ef1b5ce1 文档规范）
Reviewer: specrune-check（reviewer 子代理 del_mxag02ky_qeua 会话内联执行，无再派发；只读角色，账本由主会话落盘；报告原文 `.specrune/.runtime/review-r1-12-05-plugin-self-update.md`）
Candidate: red
Verdict: red
New: F1–F8（major ×2：F1 反模式红线与新行为矛盾、F2 交接子进程套 5 s 默认超时；minor ×3：F3 `--json` 下 npm 输出污染 stdout、F4 CLI 侧 npm 输出被捕获、F5 env 契约表缺两行；nit ×3：F6 hint 版本号带 `v`、F7 退出码 2 文案占位错位、F8 锚点行号陈旧）+ 两处注释口径
Verified:
- `go vet ./...` 通过；`golangci-lint run ./...` 0 issues
- `go test ./internal/cli/ -run 'AutoUpdate|Upgrade|Npm|GlobalRoot|EnvReads'` 60 passed（Windows，go1.27）
- `node --test npm/cli/test/` 144 pass / 0 fail；`task npm:test` 等价 178 pass / 1 skipped；`task plugins:test` 全部 pass（opencode 39、pi 47、dsh 93+67、claude 43、codex 48）
- 交接超时实证：`spawnSync` stdio inherit + 默认 timeout → 6.5 s 子进程被 SIGTERM（`ETIMEDOUT`，ms=5009）——F2 的直接证据
- 需求对照 R1–R4 全部满足（R2 交接项受 F2 影响）；R5 未满足（F1）；验收 A1–A5 全部满足；调用方点名的补充核对全部通过
- 「npm 渠道会拒绝」字面残留为零；README 文本没有被测试钉住
Notes:
- 审查期间工作区有两处未提交的注释改动（installchannel.go / installchannel_test.go），是主会话在派发后做的残留清理，不是审查造成的；随本轮修复合并提交。

### Round 1 修复后的本地验证 — 2026-12-05
- `go test ./internal/cli/ -run 'AutoUpdate|Upgrade|Npm|GlobalRoot|EnvReads'` 通过；`node --test npm/cli/test/` 145 pass / 0 fail
- `task pr` 全绿：lint（go fix + golangci-lint 0 issues）、spec 闸门、Go 全量（cli 274 s、specrune 104 s）、npm:test 178 pass / 1 skipped、plugins:test 全部 pass、build 产出 `bin/specrune.exe`（v0.12.1-67-gef1b5ce1）

### Round 2 — 2026-12-05
Diff: c57fc207..efcd029c（feat/plugin-self-update；base 在 PR #148 合入后由 GitHub 自动改回 master）
Reviewer: specrune-check（reviewer 子代理 del_mxakriki_a0u7，从被看门狗杀掉的 del_mxaik6ll_i5w0 恢复；只读角色，账本由主会话落盘；报告原文 `.specrune/.runtime/review-r2-12-05-plugin-self-update.md`）
Candidate: red
Verdict: red（仅 N1 minor 阻断；F1–F8 与两处附带全部 resolved、无回归）
New: N1（minor）、N2（nit）、N3（nit）
Verified:
- `go vet ./...` exit 0；`golangci-lint run ./...` 0 issues；聚焦 go test（AutoUpdate|Upgrade|Npm|GlobalRoot|EnvReads）ok 4.045s；`TestSpecCheckGate` ok 0.429s
- 全量 `go test ./...`：上一轮被看门狗误判时启动的那条实际跑完——`ok specrune/internal/cli 239.877s`、`ok specrune/internal/specrune 93.950s`、其余 cached，无 FAIL/panic（日志 `%TEMP%\specrune-r2\fulltest.body.log`，head efcd029c）
- `node --test npm/cli/test/` 145 pass；`task npm:test` 178 pass / 1 skipped；`task plugins:test` 全部 pass（opencode 39、pi 47、dsh 93+67、claude 45、codex 50）
- WSL 交叉（Arch，go1.27.4 linux/amd64，node v26.13.1）：聚焦 go test 61 passed、node 145 pass
- 需求对照 R1–R5、验收 A1–A5 全部 ✅（A5 的 `task pr` 整体、`go fix -diff`、`build` 本轮未重跑，引用 Round 1 修复后的本地验证）
- 未对真实 npm 缓存或全局 prefix 做安装；`specrune init` 未以终端 stdin 运行
Notes:
- 第一次派发（del_mxaik6ll_i5w0）被「5 分钟无输出」看门狗杀掉：主会话在任务里写了「全量 go test ./... 约 6 分钟，可选」，把它引向一条静默超过 5 分钟的命令——调度失误在主会话。之后给子代理的任务默认带上「单条命令 3 分钟内出结果」的纪律，长命令的产物用日志文件交接。
- reviewer 备注（不计入发现）：DSH 的 npm 包名是 `specrune-dsh-host`，而 `upgradeNpmPlugins`（`core/internal/cli/npm.go`）按 `specrune-<adapter>` 推导包名；当前不可达（DSH 只有 global scope，`.specrune/.state/plugins/` 下不会有它的状态文件），若将来 DSH 支持项目安装要先改这里。

### Round 2 修复后的本地验证 — 2026-12-06
- `node --test npm/cli/test/` 146 pass / 0 fail；`node --test plugins/dsh/test/package.test.mjs plugins/dsh/test/install.test.mjs` 69 pass；`TestSpecCheckGate` ok

### Round 3 — 2026-12-06
Diff: efcd029c..9c065300（head 9c065300，无 Go 改动）
Reviewer: specrune-check（reviewer 子代理 del_mxb1ydaw_eqis 会话内联执行，无再派发；只读角色，报告与账本由主会话落盘；报告原文 `.specrune/.runtime/review-r3-12-05-plugin-self-update.md`）
Candidate: green
Verdict: green（N1–N3 resolved，F1–F8 与两处附带无回退；新增 nit ×5：N4–N8，均不阻断）
New: N4（nit）、N5（nit）、N6（nit）、N7（nit）、N8（nit）
Verified:
- `go vet ./...` exit 0；聚焦 go test（AutoUpdate|Upgrade|Npm|GlobalRoot|EnvReads）ok 5.045s、顶层 PASS 50；`TestSpecCheckGate` ok（注入正文 21825 B / 24576 B）
- `node --test npm/cli/test/` 146 pass；`task npm:test` 179 pass / 1 skipped；`task plugins:test` 全部 pass（opencode 39、pi 47、dsh 93+3 skipped、panel 67、claude 45、codex 50）
- 变异实验 8/8 被用例捕获（替身回退、去掉兜底、非 --json 改捕获、去掉转写、不识别 EACCES、转写两遍、不补换行、--json 不转写）；真实 `spawnSync` 探针：非 `--json` 路径 npm 输出直接落终端、安装器只补失败行与通用引导；`--json` 路径 stdout 为空或只有交接副本的那一行 JSON
- 未重跑 `go test ./...`、`task pr`、`golangci-lint`（本轮无 Go 改动，引用 Round 2）；单条命令最长 99 s，看门狗纪律内
Notes:
- reviewer 没有把报告落盘（只读角色），主会话从委派输出取回存为 `.specrune/.runtime/review-r3-12-05-plugin-self-update.md`。
- 范围外：`plugins/dsh/test/wizard-chain.test.mjs`（12 个用例）没有被 `Taskfile.yml` 的 `plugins:test` 枚举（master 与本分支都如此），不在本任务处理。
- Round 2 备注的 DSH 包名 `specrune-dsh-host` 与 `upgradeNpmPlugins` 的 `specrune-<adapter>` 推导不一致（当前不可达）结论不变。

### Round 3 修复后的本地验证 — 2026-12-06
- `node --test npm/cli/test/upgrade.test.mjs npm/cli/test/plugin-exports.test.mjs` 35 pass；`task npm:test` 185 pass / 1 skipped
- nit 的补修不再派发第 4 轮：改动是失败分支的提示措辞、测试替身与一条新契约用例，没有行为面变化
