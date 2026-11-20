# 审查记录：全局 CLI 定位与缺失时自动安装

审查者：`acp_delegate` reviewer（read-only，独立进程；本机 `specrune_subagent` 不可用）
被审对象：`npm/cli/lib/installer-core.mjs`、`npm/cli/test/global-cli.test.mjs`、`npm/stage.test.mjs`、两个任务 PRD
基线：全量 `node --test npm/ plugins/...` = 421 tests / 418 pass / 3 skipped（本切片改动前）

## Round 1（黄：4 major，15 minor）

结论：逻辑正确、`install()` 一行未动、AC 能跑的项都真跑过；但 4 条 major 要在提交前修。

| F | 级别 | 问题 | 处置 |
|---|---|---|---|
| F1 | major | 工作树混入与本切片无关的改动（`.specrune/.version`、K11 的中立文件与 `plugins/claude/README.md`、未跟踪的 `command_pointer_test.go`），`git add -A` 会把它们一起带走 | 提交时逐路径 `git add`，K11 与 `.version` 单独提交 |
| F2 | major | "过旧 + TTY"装完重探不验版本 → 打印"已安装 1.0.0"却仍用 0.9.0（实测复现：`SPECRUNE_BIN` 指向旧二进制，install 返回 0、stdout 有"已安装"、无告警） | 抽出 `installAndReprobe()`：重探后读版本，仍低于要求就 `ctx.warn("已装到 X，但 <path> 指向的仍是 Y（source）…")`，只有验过或读不出才打"已安装"；补两条用例（重探到新版 vs 仍指旧版） |
| F3 | major | 非 TTY 判定漏 `CI`：带伪终端的 CI 会当场 `npm i -g`（design 风险表点名的场景），实现里 `grep CI` 零命中 | 判据改为 `ctx.stdout.isTTY && !env.CI`；告警文案按 CI / 非交互分开；补 `CI=1 + TTY` 用例 |
| F4 | major | 测试隔离失效：`cleanEnv` 塞的是注入 env 的 `HOME`，实现走 `homedir()`，开发者本机真实 `~/.dsh` 会让 6 个用例转红（审查者实测复现后已清理） | `dshHome()` 按 `DSH_HOME` → `env.HOME`/`USERPROFILE` → `os.homedir()` 取，注入 env 优先；`cleanEnv` 本来就给 HOME，测试从此与真实 `$HOME` 无关 |
| F5 | major | Windows 安装路径零覆盖：`makeCtx` 硬编码 `platform:"linux"`，`npmCommand("win32")` 与 `cmd /d /s /c` 包装两条变异都不转红 | `makeCtx` 加 `platform`/`arch`；新增 win32 用例断言 `cmd.exe` + `["/d","/s","/c", ""npm.cmd" "install" …"]` + `windowsVerbatimArguments: true`，以及 `<root>/specrune-windows-x64/bin/specrune.exe` 的拼接 |
| F6 | minor | dry-run"绝不执行 npm"被两道闸互相掩盖，任一变异都不红；"过旧 + dry-run"一格无用例；缺失 + dry-run 只断言没 install，而 `npm root -g` 其实仍 spawn | 两道闸各留一条断言：dry-run 用例断言 `spawnSync.calls` 完整为 `[["root","-g"]]`；补"过旧 + --dry-run"用例（只读版本、打计划、告警措辞改成 `--dry-run 不自动升级`） |
| F7 | minor | `SPECRUNE_BIN` 档不校验存在性：指错 → 读不出版本 → 当占位符 → 静默通过（正是 `missingBinaryWarning` 描述的事故） | env 档加 `exists()` 判断，不存在则 `resolveGlobalCli` 报 `SPECRUNE_BIN 指向的路径不存在` 后继续下一档；新增用例 |
| F8 | minor | `isPlaceholderVersion` / `readCliVersion` 与 Go 不完全等价：JS 多判 `UNKNOWN`、`-dev.2`、`-dev-`；`readCliVersion` 丢掉 `v0.3.0-2-g4d09c2d`（Go 侧算非占位符），导致 git-describe 版本永不比较 | `isPlaceholderVersion` 逐字对齐 Go（空串 / 恰好 `unknown` / `-dev` 后缀，大小写敏感）；`readCliVersion` 接受 `v?x.y[.z][-+suffix]` 形态，占位判定交给 `isPlaceholderVersion`；用例表照 Go 的；新增 git-describe 版本参与比较的用例 |
| F9 | minor | `npm-root` 档固定拼 `bin/<binary>`，与 `TARGETS.binary` 无对账 | `npm/stage.test.mjs` 同一用例加 `path.posix.join("bin", cliBinaryName(...)) === target.binary` 逐项对账（导出 `cliBinaryName`） |
| F10 | minor | `installGlobalCli` 内的 dryRun 分支是死代码（两个调用点都在 `canInstall` 之后） | 删掉分支，"dry-run 绝不装"的单点防线留在 `canInstall` |
| F11 | minor | 全局安装最长 5 分钟静默（stdio 被捕获） | 安装前先打 `正在安装共享 CLI <version>（npm i -g …）…` |
| F12 | minor | dry-run + TTY 时打"当前不是交互环境"，与事实不符 | `staleCliWarning()` 按 dry-run / CI / 非交互分三套文案 |
| F13 | minor | 版本串不校验就拼进 npm spec（Windows 还过一层 cmd 引号） | `installGlobalCli` 前置 `x.y.z[-+suffix]` 校验，畸形串抛错且不碰 npm；补用例 |
| F14 | minor | 任务文档行号漂移；`design.md:52` 仍写"直接 import 该表"，与本切片做法相反 | PRD 改为"按函数名 grep，行号不承诺"；design.md 同段改写为"现算 + 测试对账"，并补 legacy 档缺省目录口径 |
| F15 | minor | legacy 档的 `homedir()` 回退 PRD 未写，且与 dsh 运行时 `locate.js` 口径不一致 | 在 design 写明缺省 `~/.dsh` 口径；dsh 运行时统一留到切片 4（已写进 Out of Scope） |
| F16 | minor | 平台对账从上到下变窄：以前扫 installer-core 文本，现在只验现算函数 | 加负面断言 `assert.doesNotMatch(coreText, /"specrune-(linux|darwin|windows)-…"/)` |
| F17 | minor | win32 用例里 `mkdirSync(join(winDir,"specrune"))` 是死 fixture | 保留目录但补注释说明"同名目录不是可执行文件，PATHEXT 展开要跳过"，用例仍在断言命中 `.cmd` |
| F18 | minor | `options.exists` 只覆盖一半档位（PATH 档仍用真实 `existsSync`） | `findCommandOnPath` 接受注入的 `exists`/`stat` |
| F19 | minor | `npm root -g` 取最后一行，npm 追加提示就会污染 | 改为取第一条像绝对路径的行（`isAbsolute`） |

## Round 1 修复后的验证

- `node --test npm/` → 91 tests / 91 pass
- `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/` → 428 tests / 425 pass / 0 fail / 3 skipped（3 个 skip 全在 `plugins/dsh/test/goal-host-contract.test.mjs`，与本切片无关）
- F8 之后 `isPlaceholderVersion` 反向放宽的用例已改：`UNKNOWN` / `0.10.1-dev.2` / `v0.3.0-2-g4d09c2d` 现在明确**不是**占位符，与 Go 一致。

## Deferred

- Req 7 接线（`locateBinary` 先探全局、`ensureSharedCli` 供 install 调用、抛错转 stderr + 退出 1）整体移交 `11-20-npm-cli-host-placement`，与本切片刻意不动 `install()` 的决定一致。
- 五个 `plugins/*/test/install.test.mjs` 的 `fakeSkillsCli` 不认 `--version`，接线时必须同步改（已在切片 3 PRD 记 Req 6b）。
- 真机 Windows 验证：WSL 下 `process.platform` 是 `linux`，win32 分支全部是"注入假平台"。建议接线切片在 `windows-latest` 上加一条最小 job。
- 历史遗留（非本切片引入）：`locateBundledBinary` 直接读 `process.env.SPECRUNE_BIN`，忽略注入 env，与新 `resolveGlobalCli` 口径不一——切片 3 换掉它的调用点后一并收口。

## Round 2（黄：1 major / 8 minor，均已修）

审查者确认 F1–F19 的实质修复全部成立、无回归，但本轮改动自身引入一处 major：

| F | 级别 | 问题 | 处置 |
|---|---|---|---|
| F20 | major | `ctx.arch` 是死参数：`ensureGlobalCli` 的 options 没转发 `arch`/`exists`，`resolveGlobalCli` 仍拿真实 `process.arch`，而两个 fixture 硬写 x64 → arm64 机器上必红（审查者用 arch-shim 实测 2 条失败） | options 补 `arch: ctx.arch, exists: ctx.exists`；两处 fixture 显式 `arch: "x64"` 并注明理由；用 `--import arch-shim` 复验全绿 |
| F21 | minor | `if (ctx.dryRun) planLine()` 未判 `known`：占位版本 + dry-run 会先打出安装计划再抛错 | 改成 `if (ctx.dryRun && known) planLine()` |
| F22 | minor | 导出 API 的 ctx 缺兜底：`ctx.env` 为 `undefined` 时 `ensureGlobalCli` 抛 `TypeError: reading 'CI'`；`ctx.warn` 缺失时同理 | `const env = ctx.env || process.env;`、`warn` 与 `stdout.write` 都做存在性判断 |
| F23 | minor | 版本探测 timeout 10s，非交互自动升级链路每次安装最坏阻塞 15s（含 `npm root -g` 5s） | 降到 3s 并注明理由 |
| F24 | minor | 档位标记写成 `?`、`readCliVersion` 注释说"只认整行"实际倒序扫描、PRD 里的用例数没跟上 | 注释改 `①②③④`、注释改为"从末行倒序找第一条"、PRD 改成 93 / 430 / 427 |
| F25 | minor | 两处变异不红：`npm root -g` 退回"取最后一行"无覆盖；`cmd /d /s /c` 条件收窄成 `command === "npm.cmd"` 无覆盖 | 新增"末行是另一条绝对路径"的诱饵用例；新增 win32 `.cmd` 命中的 CLI 读 `--version` 也要过 `cmd` 的用例；两条变异实测都转红 |
| F26 | nit | 畸形版本在"找到旧 CLI"的分支提前 return，永远走不到校验点 | `ensureGlobalCli` 入口对 `known` 版本调 `assertInstallableVersion()`；畸形样本表补空格 / 引号 / 换行 / `$(whoami)` |
| F27 | nit | 负面断言只匹配双引号 | 改成 `['"\`]…['"\`]` 字符类 |
| F28 | nit | `locateBundledBinary` 对未知 platform-arch 不再提前返回空（未记录的语义变化） | 写进 `resolveGlobalCli` 的注释：现算代价是几次失败的 stat |

Round 2 修复后：`node --test npm/` → 93 pass；全量 → 430 tests / 427 pass / 0 fail / 3 skipped。
三条关键变异（npm root 取末行 / cmd 包装收窄 / 不转发 arch）实测都转红，arch-shim 下全绿。

## 结论：绿

本轮交付的是"原语 + 单测"，接线与端到端行为验收按 Req 7 移交 `11-20-npm-cli-host-placement`。
