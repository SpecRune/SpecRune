## Round 1（2026-11-20）

Diff: working tree vs HEAD（15 改 + 2 新增，未提交）
Reviewer: main session（inline，只读审查；变异验证用 /tmp 备份 + `cp` 恢复）

Candidate verdict: red
Verdict: red

本轮实测基线（恢复变异后复核）：`node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/` → 432 tests / 429 pass / 0 fail / 3 skipped；`cd core && go test ./internal/specrune/ ./internal/cli/` → 1916 passed。

### 逐条验收

| 条目 | 结论 | 证据 |
| --- | --- | --- |
| Req 1 claude 落点改共享 CLI、拿不到就失败 | 满足（附注） | `plugins/claude/src/install.mjs:189-195` `templateFiles()` 只剩 agents/commands，无二进制条目；`:599-606` `hookInfo()` 用 `ensureSharedCli()` 给的那份绝对路径，两个 scope 同解；`npm/cli/lib/installer-core.mjs:1806-1818` 抛错 → stderr + 退出 1。附注：CLI **解析到但读不到**时 `hookInfo` 仍退裸命令（`plugins/claude/src/install.mjs:601-605`），属降级而非失败，与 Req 1 字面"不再退回裸命令"有张力，实测无 CLI 时确实直接失败（`plugins/claude/test/install.test.mjs:1013`） |
| Req 2 卸载仍清 `<root>/specrune/` | 满足 | `plugins/claude/src/install.mjs:857-864`；变异 M6 转红证明有用例守着 |
| Req 3 dsh 去 bin/、cliPath 用全局 CLI | 满足 | 实测 `install --home /tmp/dsh3`：`/tmp/dsh3/specrune/` 下无 `bin/`，`plugin.js`/`panel/`/`skills/` 均在；state `"cli": "global"`、`"cliPath": "/tmp/fakecli/bin/specrune"` |
| Req 4 opencode / pi 注入全局 CLI | 满足 | 全局装：`/tmp/fakehome/.config/opencode/plugins/specrune.ts:69` 与 `/tmp/fakehome/.pi/agent/extensions/specrune/index.ts:138` 均为 `const BUNDLED_SPECRUNE = "/tmp/fakecli/bin/specrune";`；project 装保留 `__SPECRUNE_BUNDLED_BIN__` 占位（设计如此）；缺 CLI 时非交互 exit 1 且不落盘 |
| Req 5 codex 走同一解析结果 | 满足 | `plugins/codex/src/install.mjs:580-586`；实测 `/tmp/proj/.codex/hooks.json` 三条 command 全为 `"/tmp/fakecli/bin/specrune" codex-hook` |
| Req 6 五处 missingBinaryWarning 改新语义 | **部分** | claude `:145-151`、codex `:137-143`、dsh `:254-260`、共享默认 `npm/cli/lib/installer-core.mjs:1535-1540`（opencode 用它）已改；**`plugins/pi/src/install.mjs:340-345` 未改**，仍是「未找到本机平台的 specrune 二进制（缺少 specrune 依赖）…`npm i -g specrune-pi`」 |
| Req 6a install 用 ensureSharedCli、uninstall/status 不许装包 | 满足 | `npm/cli/lib/installer-core.mjs:1458-1462`、`:1812`；用记录型 stub（`npm`/`specrune` 都记日志）实测：claude/codex/opencode/pi 的 `status`、claude 的 `uninstall` 之后 `npm.log` 与 CLI 调用日志均为空 |
| Req 6b fakeSkillsCli 认 `--version`、五包用例接上 | 满足 | 五个 `plugins/*/test/install.test.mjs` 全部改（各 -0/+14 起），`npm/cli/test/global-cli.test.mjs:433/473` 两条 install 接线用例 |
| AC1 实测五宿主落点一致 | 满足 | 假 CLI `/tmp/fakecli/bin/specrune`（`--version`→9.9.9，其余 exit 0）+ PATH 前缀，project 装 claude/codex/opencode/pi、dsh `--home`：五份 state 的 `cli="global"`、`cliPath="/tmp/fakecli/bin/specrune"` 完全一致；claude settings hooks 与 codex hooks.json 同一路径 |
| AC2 卸载 claude/dsh 后全局 CLI 仍在、旧 `<root>/specrune/` 清掉 | 满足 | M6 变异（删 `rmSync(binDir)`）转红；CLI 不在落盘清单内（`templateFiles` 无二进制条目） |
| AC3 doctor 输出共享 CLI 路径+版本，且能报落点不一致 | 部分 | 实测 `cd core && go build -o /tmp/sp ./cmd/specrune && cd .. && /tmp/sp doctor` 输出 `共享 CLI: /tmp/sp（0.1.0-dev）`，并给出 `宿主 pi 记录的是 …specrune-windows-x64\bin\specrune.exe，与当前 CLI /tmp/sp 不一致…`（exit 0）。路径维度过关 |
| AC4 能报出与某宿主记录**版本**不一致 | **不满足** | 见 F1：`DoctorSharedCLI(repoRoot, cliPath, cliVersion, res)` 的 `cliVersion` 从未使用，没有任何版本比对 |
| AC5 六个目录测试全绿、用例改写不删 | 满足（数字不符） | 432/429/3 全绿；但 PRD AC 写的是「基线 430/427/3，改完仍是 430/427/3」，与本轮实测差 2 条（F10） |
| 端到端 ①裸 PATH 下五宿主 | 满足 | 同 AC1 |
| 端到端 ②npm 全局布局 | 满足 | 依赖树里的平台包不再被注入，`plugins/claude/test/install.test.mjs:879`、`plugins/pi/test/install.test.mjs:814` 断言"依赖树文件原样不动" |
| 端到端 ③缺 CLI + 非 TTY | 满足 | exit 1、`/未找到可用的共享 CLI/`、`/npm i -g specrune/`、不落盘；M1 变异转红 |
| 端到端 ④SPECRUNE_BIN 与 PATH 不一致 | 满足 | `resolveGlobalCli` 用 SPECRUNE_BIN 并只告警；`plugins/codex/test/install.test.mjs` 用例断言 `/SPECRUNE_BIN 指向的路径不存在/` 且 exit 0 |

### 变异验证

全部在 /tmp 备份原文件、`python` 原地改一行、跑目标测试、`cp` 恢复；从未用 git 回滚。恢复后已复核 `git status` 与全量基线（432/429/3、Go 1916 passed）。

| # | 变异 | 结果 | 转红的断言 |
| --- | --- | --- | --- |
| M1 | `npm/cli/lib/installer-core.mjs:1458` `ensureSharedCli` 换回 `ctx.locateBinary()` | 红 | `npm/cli/test/global-cli.test.mjs`「install：非交互且探测不到共享 CLI 时退出 1，不落盘文件」；`plugins/claude/test/install.test.mjs:1013`「机器上没有任何 CLI 且非交互：安装失败并给出安装命令，不落盘」 |
| M2 | `plugins/claude/src/install.mjs:604` hook 改回 `<root>/specrune/bin/` | 红（13 条） | claude 目录 42 tests / 29 pass / 13 fail：「全新 global 安装：落 agents、commands、settings 与状态」「project 安装不复制 CLI 二进制…状态记录 cli=global」「--dry-run 打印共享 CLI 与最终 hook 命令，不写盘」等 |
| M3 | `plugins/dsh/src/install.mjs:1246` state `cli` 写死 `"bundled"` | 红（3 条） | 「SPECRUNE_BIN 指向的 CLI 被直接使用：不写中立目录 bin/」「状态文件损坏：按无状态处理…」「--scope project 自动纠正为 global，skills 调用带 --skills-dir」 |
| M4 | `core/internal/specrune/doctor_cli.go:30` 记录目录多拼一层 `DirState` | 红 | `TestDoctorSharedCLIReportsMismatchAndLegacyLeftover`（doctor_cli_test.go:62） |
| M5 | `core/internal/specrune/doctor_cli.go:113` 空壳推导少上一层 `filepath.Dir` | 红 | `TestDoctorSharedCLIReportsMismatchAndLegacyLeftover`（doctor_cli_test.go:65「应提示可删的旧依赖空壳」） |
| M6 | `plugins/claude/src/install.mjs:860-862` 删掉卸载时 `rmSync(<root>/specrune/)` | 红 | 「卸载删除自带二进制并擦除本工具命令，用户 hooks 保留」 |

结论：落点与"不装包"这两块防线是真的（M1–M3、M6 都转红）；doctor 的路径拼接也没重犯上一轮 `.state/.state` 自证清白（`doctor_cli_test.go` 故意硬编码 `filepath.Join(repoRoot, ".specrune", DirState, "plugins")`，不走 `SpecruneDir`，M4 因此能转红）。**但版本比对维度根本不存在，所以没有可变异点**——这正是 F1。

### Findings

#### F1 [blocker] core/internal/specrune/doctor_cli.go:94 — `doctor` 没有任何版本比对，PRD AC4 未实现

`func DoctorSharedCLI(repoRoot, cliPath, cliVersion string, res *DoctorResult)` 的 `cliVersion` 形参在函数体（`:95-107`）里一次都没用；`ReadPluginCLIRecords` 读出 `record.Version`（`:56`）却只比路径。`core/internal/specrune/doctor.go:34` 的注释「SharedCLIVersion 是 CLI 版本，与各宿主记录比对用」与实现不符。

为什么是问题：PRD AC 明写「doctor 输出包含全局 CLI 路径与版本，能报出与某宿主记录版本不一致」，这是本切片的验收项之一；而 PRD Req 7 本轮被改写成只比 `cliPath`，AC 没跟着改 —— 两者互相矛盾，等于把一条验收悄悄降级。另外，`state.version` 记的是**插件版本**（`npm/cli/lib/installer-core.mjs:1881` `version: adapter.version`；实测 claude 0.1.0 / opencode 0.0.0，CLI 是 0.10.1），所以"拿记录的 version 比 CLI 的 version"在原始语义下本身也不成立——要实现必须新记一个字段。

复现：

```bash
cd core && go build -o /tmp/sp ./cmd/specrune && cd ..
mkdir -p /tmp/doc1/.specrune/.state/plugins
printf '{"protocol":1,"version":"9.9.9","cli":"global","cliPath":"/tmp/sp"}\n' \
  > /tmp/doc1/.specrune/.state/plugins/pi.json
cd /tmp/doc1 && /tmp/sp doctor        # 期望有版本不一致 warning，实际 `+ 校验通过`，零警告
```

建议修法（二选一，别两样都留）：
1. 安装期把 CLI 版本写进 state（复用 `ensureSharedCli()` 里 `ensureGlobalCli` 拿到的版本），doctor 用 `cliVersion` 比，并补 `doctor_cli_test.go` 的版本不一致用例；
2. 认定这条 AC 已过时：删掉 AC 那行，同时删掉 `cliVersion` 形参和 `doctor.go:34` 那句注释，在 review/PRD 里写明"版本一致性不做，理由是 state.version 是插件版本"。

#### F2 [major] core/internal/specrune/doctor_cli.go:77-87 + core/internal/cli/doctor.go:30-33 — 「同一 CLI」判定不认 symlink / npm shim，npm 全局安装下会长期假阳性

`sameCLIPath` 只做 `filepath.Clean`（Windows 加 `EqualFold`），而 `res.SharedCLI` 来自 `os.Executable()`——它会解析 symlink（Linux 读 `/proc/self/exe`）。更普遍：npm 全局安装暴露的是 JS 启动器（`npm/cli/package.json` 的 bin 是 `bin/specrune.js` → `lib/launcher.js:136` `spawn(binPath, …)`），进程映像是 `node` 或平台二进制，而 `resolveGlobalCli` 的 PATH 档记录的是 shim 路径。两者永远不相等。

为什么是问题：doctor 的主要用途就是给 npm 全局安装的用户看，这会让**每一个正常用户**都看到「宿主 X 记录的是 …，与当前 CLI … 不一致」——正是本切片要消灭的那种噪音，用户学会忽略之后，真不一致也看不见。

复现 A（symlink）：

```bash
mkdir -p /tmp/fc && ln -sf /tmp/sp /tmp/fc/specrune
printf '{"protocol":1,"version":"0.1.0","cli":"global","cliPath":"/tmp/fc/specrune"}\n' \
  > /tmp/doc1/.specrune/.state/plugins/claude.json
cd /tmp/doc1 && /tmp/fc/specrune doctor   # 共享 CLI 打印 /tmp/sp，并报"不一致"
```

复现 B（npm 渠道）：`npm i -g specrune` 后 `specrune doctor`，`os.Executable()` 给出 node 路径 / 平台二进制，记录里是 `…/bin/specrune`。

建议修法：加一层"同一文件"判定——`os.Stat` 两边后 `os.SameFile`（Windows 上对 `.cmd` 要先归一化到它调用的 exe，或直接比较 `EvalSymlinks` 结果）；判定不成立时再退回字符串比较。这条必须和 runtime 定位链用同一套判定，否则 doctor 说一致、runtime 却跑另一份。

#### F3 [major] plugins/pi/src/install.mjs:340-345 — pi 的 `missingBinaryWarning` 没改，且五处新文案零断言（老文案因此静默通过）

仍是：

```js
"未找到本机平台的 specrune 二进制（缺少 specrune 依赖）。扩展已写入，但运行时会回退 PATH 上的 specrune；" +
"请用 `npm i -g specrune-pi` 安装（npx 的临时目录会被清理），或设置 SPECRUNE_BIN 指向二进制。"
```

为什么是问题：PRD Req 6 与承自切片 2 的 finding F5 都点名了 `plugins/pi/src/install.mjs:342`；这句话现在既不符合新语义（不再有"自带二进制"，也不该让用户装插件包来获得 CLI），也和另外四处不一致。它没被抓住，是因为**没有任何测试断言新的告警文案**：全仓 `*.test.mjs` 里搜 `未找到本机` / `缺少 specrune 依赖` / `npm i -g specrune-`，只命中无关的「请重新安装本插件（npm i -g …）」（`plugins/claude/test/install.test.mjs:1071` 等）。旧用例被改写成"缺 CLI 直接失败"之后，这条告警就彻底没人管了。

复现：把 pi 的 `templateFiles` 强制注入不可读路径（或直接读源码）都能看到旧文案；`node --test plugins/pi/` 全绿。

建议修法：改成与 claude/codex/dsh 一致的「未找到本机上的 specrune CLI…`npm i -g specrune`」；再在 `plugins/pi/test/install.test.mjs` 或 `npm/cli/test/global-cli.test.mjs` 加一条跨五包文案断言（例如逐个 adapter 断言 `/npm i -g specrune\b/` 且 `!/specrune-pi`/），否则下次照样会漏。

#### F4 [major] plugins/dsh/src/install.mjs:1023-1027 — 「解析到但读不到」在 dsh 既不告警也不留空，不可执行路径被静默写进 state

```js
// 二进制不再进落盘清单，所以「有没有告警」只看 CLI 是否解析到；解析到但读不到
// 的故障由下面这条分支单独说清路径。
const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
if (!bundledBinary) warnings.push(missingBinaryWarning(bundledBinary));
```

注释承诺的那条分支只在 `!bundledBinary` 时进入，而"读不到"恰恰是 `bundledBinary != ""`。claude/codex 都用 `binaryUsable()` 兜住了这个场景（`plugins/claude/src/install.mjs:852`、`plugins/codex/src/install.mjs:857-859`），dsh 没有。后果：`state.cli` 写成 `"global"`、`cliPath` 指向一个不可执行文件，`locate.js` 运行时只能撞墙，doctor 也会认为它"一致"。

复现：`SPECRUNE_BIN=/tmp/broken`（存在但 `chmod 000` 或非可执行）跑 `specrune-dsh install --home /tmp/x` → 无告警，state 里写着那个路径。无测试覆盖（`plugins/dsh/test/install.test.mjs:775` 测的是"SPECRUNE_BIN 指错 → 回退下一档"，不是这条）。

建议修法：`if (bundledBinary && !binaryUsable(bundledBinary)) warnings.push(missingBinaryWarning(bundledBinary))`，并补一条用例；注释同步改。

#### F5 [minor] 文案不统一：core 与 codex 的 dry-run 行还写「specrune 二进制」，opencode 包本次压根没改

- `npm/cli/lib/installer-core.mjs:1566` `[dry-run] specrune 二进制: …`（opencode 走这份默认实现），
- `plugins/codex/src/install.mjs:661` 同款旧文案，
- claude/dsh/pi 已改成 `specrune CLI`。

任务清单里写的「`plugins/opencode/src/install.mjs`…摘要/dry-run 文案」并未发生：`git status` 里没有这个文件。`plugins/opencode/test/install.test.mjs:473` 还在断言 `[dry-run] specrune 二进制: ${bin}`，所以现状被测试锁住了。

建议修法：core 默认实现与 codex 的 plan 行统一改成 `specrune CLI`，同步改 `plugins/opencode/test/install.test.mjs:473` 与 codex 对应用例。

#### F6 [minor] 五个测试文件里存在"标题与断言相反"的用例

断言体已按新语义改写（依赖树里的平台包**不得**被注入），标题还停在旧语义：

- `plugins/claude/test/install.test.mjs:879`「从 npm 全局布局解析平台二进制（specrune 锚 + 提升的同级平台包）」
- `plugins/claude/test/install.test.mjs:989`「卸载删除自带二进制并擦除本工具命令」
- `plugins/codex/test/install.test.mjs:980`「uninstall 遇非法 hooks JSON：不覆盖文件，仍清二进制与状态」
- `plugins/dsh/test/install.test.mjs:738`「状态文件损坏：按无状态处理，自带二进制仍按模板判未变」
- `plugins/opencode/test/install.test.mjs:382` / `:414` / `:468`
- `plugins/pi/test/install.test.mjs:814` / `:846` / `:884`

为什么是问题：`node --test` 的失败行只打标题，读标题的人会得到与事实相反的结论，下一次改动很容易据此"修"错方向。

建议修法：改成「依赖树里的平台包不得被注入、且原样不动」「卸载清掉旧版 `<root>/specrune/`」这类。

#### F7 [minor] claude/codex/dsh 里残留旧概念注释（含一条悬空注释）

- `plugins/claude/src/install.mjs:165` 与 `plugins/codex/src/install.mjs:145`：`// 二进制要按字节读，不能走 utf8…` 悬空挂着，下面已是 `listMarkdown`/`templateAgents`，写二进制的函数早删了。
- `plugins/claude/src/install.mjs:265-269`：`isOurHookCommand` 的注释仍说"全局安装写进宿主目录的副本"，现在两个 scope 都不写副本，那一类只剩旧版清场用途。
- `plugins/codex/src/install.mjs:582`：「project 模式不复制二进制」——现在任何模式都不复制。
- `plugins/dsh/src/install.mjs:249`：小节标题仍是 `// ---- 自带二进制 ----`。
- `plugins/claude/src/install.mjs:197-199`：`hookCommandFor` 的 JSDoc 说"是 settings 里本工具的完整命令"，实际它只服务于旧版路径的重建/擦除（`isOurHookCommand`、legacy `wanted`）。

`bundledRel()` / `isBinaryRel` / `bundledDir()` 仍有**活引用**，不属死代码：`plugins/claude/src/install.mjs:748-750`（status 报告旧副本）、`:858`（uninstall 清场）、注释 `:188`。建议保留但把注释点明"迁移清场专用"。

#### F8 [minor] npm/cli/lib/installer-core.mjs:1826-1834 — `if (!bundledBinary)` 分支在 install 路径已是死代码，五个 `missingBinaryWarning` 实际不可达

`ensureSharedCli()` 失败时直接 `return 1`（`:1812-1816`），成功时返回非空路径；只有测试/嵌入方传 `overrides.locateBinary` 且它返回 `"" ` 才会走到这里。也就是说这五处文案（含 F3 的 pi 旧文案）在正常安装里永远不会被打印，测试又没有任何断言 —— 这正是 F3 能藏住的机制。

建议修法：明确取舍——要么删掉这段与对应 adapter 覆盖、把"读不到"统一交给 `legacyWarnings`（claude/codex 已经这么做了）；要么在 PRD/spec 里写清触发条件并为它补一条用例。

#### F9 [minor] core/internal/specrune/doctor_cli.go:96-106 — 旧依赖空壳提示只在"路径不一致"时出现，修好路径后就再也提不到

`legacyNestedCLIHints(record.CLIPath)` 只在 `sameCLIPath` 失败的分支调用。用户照着 mismatch 警告重跑一次 install 后路径一致了，33MB 的 `node_modules/<插件包>/node_modules/specrune` 空壳还在盘上，但 doctor 从此不再提 —— PRD 要的是「顺带提示……只提示，不删」。

复现：造一条一致的 `cliPath` 记录，同时存在 `<pkg>/node_modules/specrune`，跑 doctor → 零警告。

建议修法：把 hints 提到 mismatch 判断之外（对每条记录都查一次），或者只在"路径一致但空壳存在"时单独给一条 warning。

#### F10 [minor] .specrune/tasks/11-20-npm-cli-host-placement/prd.md — PRD 自身数字与实测不符，且 Req 7 与 AC4 互相矛盾

AC 写「基线 430 tests / 427 pass / 3 skipped；改完落点后仍是 430 / 427 / 3」，本轮实测 432 / 429 / 3（`node --test …` 六个目录）。Req 7 已改写为"只比 cliPath"，AC 里「能报出与某宿主记录版本不一致」还留着（见 F1）。

建议修法：把数字改成实测值并说明 430→432 的两条来自 `npm/cli/test/global-cli.test.mjs` 的新接线用例；AC4 与 F1 的取舍一起定。

#### F11 [nit] core/internal/specrune/doctor.go:32-34 — 字段注释名不副实

`SharedCLIVersion` 的注释写着"与各宿主记录比对用"，实际没有任何比对（F1）。

### Deferred

- **版本一致性（F1）**：若本轮决定不做，下一片（`11-20-npm-cli-host-runtime` / doctor 增强）必须补——安装期把 `cliVersion` 写进 state，doctor 用它比对，并写清"`state.version` 是插件版本"这一点，避免下一轮又照 AC 字面去比插件版本。
- **同一 CLI 判定（F2）**：symlink / npm shim / Windows `.cmd` 的归一化要和 runtime 定位链一起做（doctor 说一致就得和 runtime 跑的是同一份）。本轮在 WSL，Windows `.cmd` 分支**未实测**，下一片必须在真机验证。
- **空壳提示（F9）**：与 `specrune update`/清理命令一起设计，本切片只提示不删。
- **文案与标题（F5/F6/F7）**：机械修改，可与 docs 切片（`11-20-npm-cli-docs`）合并落。

## Round 2 修复记录（2026-11-20）

一轮修完 11 条。两处做了**方案变更**而非按字面修，理由写在下面，需要复审确认。

### F1 [blocker] → 取消"拿进程版本比宿主版本"，改为只守落点收敛（PRD Req 7a）

原 AC 要求 doctor 报「与某宿主记录版本不一致」。实测发现这条路本身不通：
`state.version` 是**插件版本**（`npm/cli/lib/installer-core.mjs:1881` `version: adapter.version`，
实测 claude `0.1.0` / opencode `0.0.0`，CLI 是 `0.10.1`），要比较必须新增 `cliVersion` 字段；
而 CLI 全局唯一，各宿主的 CLI 版本天然一致，版本维度压根分不出叉。

处置：删掉 `DoctorSharedCLI` 的 `cliVersion` 形参，把版本比对从 AC 与 Req 7 里去掉，并新增
PRD Req 7a 写清理由；`core/internal/specrune/doctor.go` 的字段注释改明「各宿主记录的
`version` 是插件版本，两者不可比」。AC 改成「信息行 + 落点/缺失/缺 `cliPath` 三类 warning」。

### F2 [major] → 判据从"与当前进程比"换成"宿主之间比"

原实现拿 `os.Executable()` 的路径当基准，npm 全局安装下进程是平台二进制、记录是启动器
shim，字符串永远不同 → 长期假阳性；加 symlink 归一也救不了（shim 与二进制不是同一个 inode）。

改为：`ReadPluginCLIRecords()` 把各宿主的 `cliPath` 按 `sameCLIPath()`（字符串相等 /
Windows 忽略大小写 / `os.SameFile`）归组，**组数 > 1** 才告警并点名"谁指向哪里"，
另外各自报「记录的文件已删除」与「没记 `cliPath`（旧版安装）」。这样 npm 全局安装的常态
零告警，真事故（升级只重装了一部分宿主、或还指着旧嵌套副本）照样报。

### F3 [major] → pi 文案已改，五处新文案都有断言

`plugins/pi/src/install.mjs:340-347` 改成与其余四处同形（`tail` + 「读不到（<path>）」/「未找到」）；
`plugins/opencode/src/install.mjs` 新增自己的 `missingBinaryWarning`（原先走核心默认，文本一样但
无法回显路径）。断言：四个插件各新增「SPECRUNE_BIN 指向读不到的文件：告警回显该路径」用例
（claude `plugins/claude/test/install.test.mjs:1013`、codex `:918`、opencode `:365`、pi `:794`
之前插入），断言 `解析到的 specrune CLI 读不到（<路径>`；dsh 走已有用例。

### F4 [major] → dsh 补 `binaryUsable`，被删的 state 语义一并消失

`plugins/dsh/src/install.mjs:1022-1030` 的 `legacyWarnings` 现在两档都报：
`!bundledBinary || !binaryUsable(bundledBinary)`，并补了本地 `binaryUsable`（`readFileSync` 探测）。
同一处给 `plugins/pi` / `plugins/opencode` 也加了 `legacyWarnings`——它们此前对「解析到但读不到」
完全无告警（核心只在 `!bundledBinary` 时调 `adapter.missingBinaryWarning`，
`npm/cli/lib/installer-core.mjs:1831`）。

### F5–F7 / F9–F11

- F5：`plugins/claude/src/install.mjs:680`、`plugins/codex/src/install.mjs:660`、核心 `:1566`
  的 dry-run 兜底文案统一成「（未找到，运行时回退 PATH）」；claude 摘要行 `:715` 同步。
- F6：四条标题改到与断言一致（claude「依赖树里的平台包不再被采用…」「卸载清掉旧版 CLI 副本目录…」，
  opencode/pi 的三条平台包用例与 dry-run 用例，dsh 的状态损坏用例）。
- F7：`plugins/claude/src/install.mjs:128`、`plugins/codex/src/install.mjs:123`、`plugins/dsh/src/install.mjs:136`
  的 `bundledRel()` 注释改为"旧版落点，只剩识别/清场用途"；codex `:190`、`:324` 的"自带二进制"
  改为"共享 CLI"；dsh/opencode/pi 帮助文本里的"自带 CLI"改为"整机共享的 specrune CLI"。
- F9：空壳提示改到**每条记录**都检查（`legacyNestedCLIHints` 在分组循环里逐条调用），
  不再挂在"路径不一致"分支下。
- F10：PRD 的 doctor 描述改成"读 `.specrune/.state/plugins/*.json`、按 adapter 名白名单"，
  AC3/AC4 合并为新 AC3，AC5 的固定数字换成 `fail 0` 并新增 Go 侧 AC。
- F11：见 F1（字段注释已改）。

### F8（分支可达性）

`npm/cli/lib/installer-core.mjs:1826-1834` 的 `if (!bundledBinary)` 保留：`overrides.locateBinary`
接管时仍可能返回空串（那是显式接管，不是安装期定位），`plugins/claude/src/install.mjs:849`
与 `plugins/dsh/src/install.mjs:1024` 各加一行注释写明这一点。

### 本轮验证

- `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/`
  → 436 tests / 433 pass / 0 fail / 3 skipped（+4 即新增的四条"读不到"用例）。
- `cd core && go build ./... && go vet ./...` 通过；`go test ./internal/specrune/` 1057 passed、
  `go test ./internal/cli/` 861 passed（新增 `doctor_cli_test.go` 6 条）。
- 实机 `doctor` 复验见下方复审记录。

## Round 2（2026-11-20）

Diff: working tree vs HEAD（16 改 + 3 新增，未提交）
Reviewer: main session（inline，只读审查；变异验证用 /tmp 备份 + `cp` 恢复，未用 git 回滚）

> 记录一次事故：本轮先派了 `acp_delegate` 的 reviewer（runId `del_mwp314o0_macd`）做 Round 2，
> 它在 5 分钟无输出后被看门狗 SIGTERM，产出只有「我先加载审查规范，并查看改动范围。」一句，
> 没有任何 finding 可用。于是改由主会话 inline 复审。上一轮同样形态的 reviewer 是跑通的，
> 这次是执行侧的偶发失败，不是结论。

Candidate verdict: green
Verdict: green

本轮实测基线：`node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/`
→ 436 tests / 433 pass / 0 fail / 3 skipped；`cd core && go vet ./...` 通过、
`go test ./internal/specrune/` 1058 passed、`go test ./internal/cli/` 861 passed。

### 逐条验收

| 条目 | 结论 | 证据 |
| --- | --- | --- |
| Req 1 claude 落点改共享 CLI、拿不到就失败 | 满足 | `plugins/claude/src/install.mjs:601-606` `hookInfo()` 用 `ensureSharedCli()` 的结果，两个 scope 同解；`npm/cli/lib/installer-core.mjs:1806-1818` 抛错转 stderr + 退出 1；无 CLI 用例 `plugins/claude/test/install.test.mjs:1030` 断言不落盘 |
| Req 2 卸载仍清 `<root>/specrune/` | 满足 | `plugins/claude/src/install.mjs:857-864`；Round 1 变异 M6 验过，本轮未改该路径 |
| Req 3 dsh 去 `bin/`、`cliPath` 用全局 CLI | 满足 | 实测 `--home` 安装后 `<home>/specrune/` 下无 `bin/`；state `cli="global"`、`cliPath` 为共享 CLI |
| Req 4 opencode / pi 注入全局 CLI | 满足 | 全局装时 `BUNDLED_SPECRUNE = "<共享 CLI>"`；project 保留占位符；缺 CLI 非交互 exit 1 |
| Req 5 codex 走同一解析结果 | 满足 | `plugins/codex/src/install.mjs:578-586`；hooks.json 三条 command 均为 `<CLI> codex-hook` |
| Req 6 五处告警改新语义 | 满足 | claude `:145-151`、codex `:137-143`、dsh `:254-260`、pi `:340-347`、opencode `:217-224`（新增自有覆盖，不再借核心默认）；根因路径（`install()` 只调 `adapter.missingBinaryWarning` 当 `bundledBinary` 为空）由五个 `legacyWarnings` 补上"解析到但读不到" |
| Req 6a 接线：install 装、uninstall/status 不装 | 满足 | `ensureSharedCli` 只在 `install()` 用（`npm/cli/lib/installer-core.mjs:1812`）；`uninstall`/`status` 仍 `locateBinary()`；`overrides.locateBinary` 接管时 `spawnSync.calls.length === 0`（`npm/cli/test/global-cli.test.mjs`） |
| Req 6b `fakeSkillsCli` 认 `--version` | 满足 | 五个测试文件的假 CLI 都有 `--version` 分支，回 `SPECRUNE_FAKE_CLI_VERSION || <插件 version>` |
| Req 7 doctor 报告 | 满足 | 新增 `core/internal/specrune/doctor_cli.go` + `doctor_cli_test.go`（7 条用例）；`core/internal/cli/doctor.go` 填 `sharedCli`/`sharedCliVersion` 并调 `DoctorSharedCLI` |
| Req 7a 不与进程比、不编造版本维度 | 满足 | `DoctorSharedCLI` 签名已无 `cliVersion`；`core/internal/specrune/doctor.go` 注释写明「各宿主记录的 `version` 是插件版本，两者不可比」 |
| AC1 五宿主落点一致 | 满足 | Round 1 实测五份 state 的 `cliPath` 全等；本轮改动未触碰解析链 |
| AC2 卸载后全局 CLI 仍在、旧目录清掉 | 满足 | Round 1 变异 M6 转红；本轮 claude 卸载用例保留并新增"手工造旧副本再清场"的断言 |
| AC3 doctor 信息行 + 三类 warning | 满足 | 实测四场景（见下） |
| AC4 全绿、用例不删 | 满足 | 436/433/0/3；用例数从 432 升到 436（新增 4 条"读不到"用例），Go 侧 +7 |
| 端到端 ①裸 PATH 五宿主 | 满足 | Round 1 实测；本轮无改动 |
| 端到端 ②npm 全局布局 | 满足 | 依赖树平台包不再被采用，五个插件的对应用例断言"依赖树文件原样不动" |
| 端到端 ③缺 CLI + 非 TTY | 满足 | exit 1、`/未找到可用的共享 CLI/`、`/npm i -g specrune/`、不落盘 |
| 端到端 ④SPECRUNE_BIN 异常 | 满足 | 指向不存在的路径 → 告警后继续；指向存在的目录 → 装上并告警回显路径（本轮新增覆盖） |

### doctor 实测（真二进制 `go build -o /tmp/rt/sp ./cmd/specrune`，`--repo` 指向临时仓库）

| 场景 | 期望 | 实测 |
| --- | --- | --- |
| 两宿主指向同一文件 | 无告警 | 只有 `共享 CLI: /tmp/rt/sp（0.1.0-dev）` |
| 两宿主指向不同文件 | 各点名谁指向哪里 | `各宿主指向的 CLI 不一致（claude→/tmp/rt/cli；pi→/tmp/rt/cli2）；重跑对应宿主的 install（--scope project）把它们指到同一份` |
| 记录的文件已删除 | 报"不存在" | `宿主 dsh 记录的 CLI /tmp/rt/gone 不存在；重跑该宿主的 install（--scope project）` |
| 记录缺 `cliPath` | 报旧版安装 | `宿主 codex 没有记录 CLI 路径（旧版安装）；重跑 specrune-codex install（--scope project）把它接到共享 CLI` |
| 旧依赖空壳 | 给路径不删 | `遗留的旧版 CLI 副本: /tmp/rt/node_modules/specrune-dsh/node_modules/specrune（插件包已不带 specrune 依赖，它可以删除）` |

`--json` 带 `sharedCli` / `sharedCliVersion`，其余键未动。

### 变异验证

本轮新增点（doctor 判据、以及"读不到"告警）全部做了变异，均转红后恢复：

| # | 变异 | 结果 | 转红的断言 |
| --- | --- | --- | --- |
| M1 | `core/internal/specrune/doctor_cli.go` `sameCLIPath` 开头插 `return false` | 红 | `TestDoctorSharedCLISilentWhenHostsAgree`（symlink 等价被判成分歧） |
| M2 | 删掉 `if _, err := os.Stat(record.CLIPath); err != nil { g.deleted = true }` | 红 | `TestDoctorSharedCLIWarnsWhenRecordedCLIGone` |
| M3 | `legacyNestedCLIHints` 的 `pkgRoot` 少 `filepath.Dir` 一层 | 红 | `TestDoctorSharedCLIReportsMismatchAndLegacyLeftover`、`TestDoctorSharedCLIHintsLeftoverEvenWhenHostsAgree` |
| M4 | 空壳提示挪回「不一致」分支（F9 回归） | 红 | `TestDoctorSharedCLIHintsLeftoverEvenWhenHostsAgree`（本轮为它新补的用例） |
| M5 | `plugins/pi/src/install.mjs` 的 `legacyWarnings` 条件退回 `if (!bundledBinary)` | 红 | pi「SPECRUNE_BIN 指向读不到的文件：安装继续，但告警回显该路径」 |

恢复后复核：`git status` 只有本切片的改动，`go test ./internal/specrune/ -run Doctor` 与
`node --test plugins/pi/` 均回绿。

### 上轮 finding 状态

| # | 状态 | 说明 |
| --- | --- | --- |
| F1 blocker | 已关闭（方案变更） | 版本比对不可成立（`state.version` 是插件版本、CLI 全局唯一），改为只守落点收敛；PRD Req 7a 与 AC3 同步改，`doctor.go` 注释写明 |
| F2 major | 已关闭 | 判据换成宿主之间比对 + `sameCLIPath`（字符串/Windows 大小写/`os.SameFile`）；npm 全局安装常态零告警（实测场景 1） |
| F3 major | 已关闭 | pi 文案改同形、opencode 补自有覆盖、四个插件各加"读不到就回显"用例；M5 证明断言是活的 |
| F4 major | 已关闭 | dsh 补 `binaryUsable`，pi/opencode 补 `legacyWarnings` |
| F5 minor | 已关闭 | dry-run 兜底文案三处统一为「（未找到，运行时回退 PATH）」，claude 摘要行同步 |
| F6 minor | 已关闭 | 五条标题改到与断言一致 |
| F7 minor | 已关闭 | `bundledRel()` 注释改"旧版落点"、codex 两处"自带二进制"、三个帮助文本"自带 CLI" |
| F8 minor | 已关闭（不改代码） | `if (!bundledBinary)` 分支在 `overrides.locateBinary` 接管时可达，claude/dsh 各加一行注释写明 |
| F9 minor | 已关闭 | 空壳提示改为每条记录都查，并新增"落点一致 + 有旧空壳"用例（M4 守着） |
| F10 minor | 已关闭 | PRD 的 doctor 描述、AC3/AC4/AC5 重写，去掉固定数字 |
| F11 nit | 已关闭 | 字段注释改准 |

### 本轮新 finding

- **N1 [nit] `core/internal/cli/doctor.go` — doctor 不认 `--dir`，只认 `--repo`**。验收时我第一次用
  `doctor --dir <临时仓库>` 跑，`--dir` 不在 `parseArgs(args, "json", "fix")` 里，于是静默读了 cwd
  的仓库，看起来像"记录没生效"。既有行为，帮助文本也只写 `--repo`，不属本切片范围；记下来是因为
  下一个人做 doctor 验收时极可能踩同一个坑。
- **N2 [nit] 告警里同时出现"文件不存在"与"落点不一致"两条**（实测场景 3）。同一份文件既缺又是
  分歧原因时会重复指向同一处；可读性略差，但不误导，暂不合并。

没有新的 blocker / major。

### Deferred

- 版本维度（原 F1）不再是 deferred 项，已作为 Req 7a 明确取消；若将来需要"宿主期望的最低 CLI 版本"，
  应由安装期写入独立字段（如 `cliVersion`）而不是拿 `state.version` 顶替。
- Windows 真机上的 `sameCLIPath`（`EqualFold` + `os.SameFile` 对 `.cmd` shim）**未在 Windows 本机实测**，
  当前只有 Linux/WSL 覆盖；真机 job 补上更稳。
- `specrune update` 对旧空壳的清理动作仍未设计（本切片只提示不删）。
