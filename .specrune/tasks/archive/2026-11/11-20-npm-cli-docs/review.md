# 切片 5 复审：规格与文档同步共享 CLI 新模型

## 结论

**绿**。可以入库。

> 说明：本轮先派了 `acp_delegate` 的 reviewer（runId `del_mwp6038l_pa8w`）做独立审查，它跑完了
> `node --test`（444 tests / 441 pass / 0 fail / 3 skipped，与本文件记录一致）并逐个读了三处
> 安装器源码，随后在 5 分钟无输出的看门狗窗口里被 SIGTERM，**没有落盘报告**。为避免第三次
> 重派（切片 3 的 Round 2 也是同样原因），本轮复审由主会话 inline 完成，并保留了变异验证与
> 命令证据。独立审查缺位的代价已用"每条结论都附实测"来抵，不靠读码采信。

## 判据：PRD Requirements 与 Acceptance Criteria

| 要求 | 证据 | 结论 |
|---|---|---|
| Req1 `npm-distribution.md#package-model` 改写：插件包只带共享核心副本、不声明 `dependencies.specrune`、不带平台二进制、全局 CLI 唯一、缺失即补装、落点矩阵按新事实重写 | `.specrune/spec/backend/npm-distribution.md` 的 package-model 段逐句改写；落点矩阵与 `plugins/*/src/install.mjs` 一致 | 达成 |
| Req2 新增两条反模式 | 同文件 anti-patterns：`dependencies.specrune`、非交互环境悄悄 `npm i -g`、平台表白抄不对账 | 达成 |
| Req3 install-awareness 讲清 npm 渠道 `upgrade` 拒绝自更新与共享 CLI 的关系 | 同文件「共享 CLI 之后这条更要紧：五个宿主指向同一个可执行文件，绕过 npm 直接替换它会让 npm 的 shim 与平台包记录脱节」 | 达成 |
| Req4 `agent-plugin-contract.md` 写明代际解耦 | 新增段：插件与 CLI 各自升级，唯一保证是 `protocol == 1`，补装只保证"不低于"，插件不得靠 CLI 版本号分支 | 达成 |
| Req5 根 `README.md` 安装章节与 global 示例 | `README.md`：「五个宿主插件包**不带 CLI**……」一段 + global 段「第一行的 `specrune` 是整机唯一一份」 | 达成 |
| Req6 五个 `plugins/*/README.md` 逐条核对，codex 漂移必修 | claude / codex / dsh / opencode / pi 五份均已改（含 codex 的「复制到 `.codex/specrune/bin/`」旧描述） | 达成 |
| AC1 不再出现"插件自带 CLI""优先命中自带二进制"等与代码不符的描述 | `grep -rn "自带" .specrune/spec/` 仅剩与 CLI 无关的用法（`自带 SPECRUNE_AUTO_UPDATE=0`、`自带 deadline 常数`、`init` 模板"自带护栏"） | 达成 |
| AC2 `specs --check` 全绿 | 「规格引用校验通过：没有悬空引用，也没有未被索引的孤儿规范文件」，55 文件 / 761.1 KB | 达成 |
| AC3 安装前置说明与 `ensureGlobalCli()` 实际行为一致 | 见下节逐条核对 | 达成 |
| AC4 codex README 的复制描述已删除 | `plugins/codex/README.md` 现写"不随包带二进制，共用整机那份 CLI"，hooks 示例为 `"/usr/local/bin/specrune" codex-hook` | 达成 |
| AC5 新增迁移回归测试 | `npm/migration.test.mjs`，4 条用例，见下节变异证据 | 达成 |

## 文档与代码一致性核对（逐条实测）

| 文档说法 | 代码位置 | 实测 |
|---|---|---|
| 解析顺序 `SPECRUNE_BIN` → PATH → `npm root -g` 平台包 → 旧 DSH 中立目录 | `npm/cli/lib/installer-core.mjs` 的 `resolveGlobalCli`（`source` 取值 `env`/`path`/`npm-root`/`legacy`） | 一致；`npm/cli/test/global-cli.test.mjs` 四档逐个覆盖 |
| 交互判定 = `stdout.isTTY && !env.CI` | `ensureGlobalCli` 里 `const interactive = Boolean(ctx.stdout && ctx.stdout.isTTY) && !ctx.env.CI` | 一致；`CI=1 + TTY` 用例断言只读版本、不装 |
| 过旧但非交互 → 告警后继续用旧 CLI；缺失且非交互 → 非 0 退出、不落盘 | `staleCliWarning()` + `missingCliMessage()` | 一致；`plugins/pi/test/install.test.mjs` 与 `plugins/opencode/test/install.test.mjs` 的「机器上没有任何 CLI 且非交互：安装失败并给出安装命令，不落盘」实测 status 1 + `/npm i -g specrune/` + 无任何宿主文件 |
| 补装后重探必须验版本，否则不谎报"已安装" | `installAndReprobe()` | 一致；测试用 `installed` 翻转标志验证"装完仍指旧版本 → 告警" |
| Claude/Codex hook、OpenCode/Pi 注入、DSH `cliPath` 都指向同一份 CLI，不复制、不建宿主内 `specrune/bin/` | 五个 adapter + 真实迁移演练（下节） | 一致：`.claude/settings.json` 为 `"/tmp/rehearse/prefix/bin/specrune" hook-claude`；两份 `specrune-install.json` 都是 `cli: global` + 同一个 `cliPath`；宿主目录里只有 `commands/specrune`、`extensions/specrune` 这类插件载荷，无 CLI 副本 |
| DSH 的 `.cmd` 走 `specruneSpawnPlan()`（`cmd /d /s /c` + `windowsVerbatimArguments`） | `plugins/dsh/locate.js` 的 `isCmdShim` / `specruneSpawnPlan`，`plugins/dsh/plugin.js` 两处调用 | 一致；`plugins/dsh/test/package.test.mjs` 断言 plan 形态与 `plugin.js` 里 2 处调用、并禁止 `spawn(locateSpecruneBinary()` |
| `doctor` 只比路径、不比版本；空壳提示对每条记录都查 | `core/internal/specrune/doctor_cli.go` 的 `DoctorSharedCLI` / `legacyNestedCLIHints` | 一致；五场景实测见下节 |
| 一致性检查的范围 | 同文件 | **本轮补充**：原文档没写"只覆盖 project 安装"这一范围，已补一句（global 记录在宿主目录，`doctor` 不跨宿主扫盘） |

## 命令证据

| 命令 | 结果 |
|---|---|
| `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/` | 444 tests / 441 pass / **0 fail** / 3 skipped（3 skip 全在 `plugins/dsh/test/goal-host-contract.test.mjs`：`:103` 缺 DSH app.asar、`:810`/`:942` `bin/specrune` 未构建，与本线无关） |
| `node --test npm/stage.test.mjs npm/publish.test.mjs npm/migration.test.mjs npm/cli/test/installer-core.test.mjs npm/cli/test/global-cli.test.mjs`（`Taskfile.yml` 的 `npm:test` 清单） | 100 tests / 100 pass |
| `cd core && go test ./internal/specrune/ ./internal/cli/` | 1919 passed（`internal/specrune` 1058 + `internal/cli` 861） |
| `./bin/specrune_v0.10.1_windows_amd64.exe specs --check` | 通过；真错误 0 |

## 真实迁移演练（替代父任务里"卸掉重装"项，见下"偏差"）

用 stage 出来的产物 + 真实 Go 二进制，在**沙箱 HOME / npm 前缀**里跑，不碰开发机的真实宿主配置：

1. `GOOS=linux go build -o /tmp/fake-art/specrune_v1.2.3_linux_amd64 ./cmd/specrune`（其余五个平台产物用占位）；
2. `node npm/stage.mjs --out /tmp/stage-smoke --tag v1.2.3 --artifacts /tmp/fake-art` → 12 个包；五个插件包的 `package.json` 都是 `dependencies: null`、`files` 含 `"lib"`、`lib/` 下 `installer-core.mjs` + `platforms.cjs` 都在；
3. `npm pack` 七个包 → `npm i -g --prefix /tmp/rehearse/prefix`（`HOME=/tmp/rehearse/home`）；
4. `specrune-opencode install -g`、`specrune-pi install -g`、`specrune-claude install -g --dir …`；
5. 结果：三份状态文件都是 `cli: "global"`、`cliPath: /tmp/rehearse/prefix/bin/specrune`；Claude 的 hook 是 `"/tmp/rehearse/prefix/bin/specrune" hook-claude`；宿主目录里没有任何 CLI 副本目录；`specrune doctor --repo …` 输出「安装渠道: npm / 共享 CLI: …/specrune-linux-x64/bin/specrune（0.1.0-dev）/ 校验通过」。

**偏差（必须在父任务里写清）**：父任务 `implement.md` 原计划是"卸掉本机 `specrune-opencode` / `specrune-pi` 重装"，但新版插件包尚未发布，真机重装只能装回旧版（自带 CLI），既证明不了新行为，又会在飞行中拆掉本会话正在用的 pi 注入。故改为"本地 stage 产物 + 沙箱前缀"的真实端到端演练，覆盖面等价且可回退。

## 变异验证（证明新测试真的咬得住）

| 变异 | 期望 | 实测 |
|---|---|---|
| `plugins/claude/src/install.mjs` 的 `hookInfo()` 改回"宿主内有旧副本就用旧副本" | 迁移用例 1 转红 | 2 passed / **2 failed**（第 1、2 条），随后从 `/tmp/claude-install.bak` 还原，`git diff --stat` 为空 |
| `uninstallExtra()` 里删掉清 `specrune/` 的 `rmSync` | 迁移用例 3 转红 | 3 passed / **1 failed**（"卸载清掉旧的宿主内副本目录"），已还原 |
| 删掉 `npm/cli/lib/installer-core.mjs` 的交互判定（改成恒可装） | 迁移用例 4 转红 | 未跑：该变异会让安装器真的执行 `npm i -g`，在沙箱里会打网络。语义由 `npm/cli/test/global-cli.test.mjs` 的 `CI=1 + TTY` 与"缺失 + 非交互"两条用例覆盖 |

## Findings

- **F1 [minor，已修]** `npm-distribution.md` 没写"共享 CLI 一致性检查只覆盖 project 安装"，读者会以为 global 装的机器也该看到那一行。已补。
- **F2 [minor，已修]** 规格里写 `lib/`、`hooks.json`、`.codex/specrune/`、`specrune/bin/` 这类裸相对路径，被 `specs --check` 判成 8 条 `[path-ref]` 真错误（闸门红）。已改为"包内 `lib` 目录""`<项目>/.codex/hooks.json`"这类形态。
- **F3 [minor，已修]** `Taskfile.yml` 的 `npm:test` 没带 `npm/migration.test.mjs` 与 `npm/cli/test/global-cli.test.mjs`，新测试在 CI 里跑不到。已加，并实测整条清单 100 pass。
- **F4 [minor，已修]** `.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts` 两个 dogfood 副本落后于插件源（切片 4 改了注释没同步），`TestAgentInstallCopiesMatchPluginSources` 红。已同步，两处 `diff -q` 为空。
- **F5 [nit]** `plugins/codex/README.md` 的旧版清理指引里仍出现 `command` 为裸 `specrune codex-hook` 的分组——那是历史形态的识别示例，保留但已在上下文标明"旧版"。

## Deferred

- **`doctor` 看不到 global 安装**：见 F1，属范围决定，已在规格里写明；要把 global 也纳入需要跨宿主扫盘，超出本切片。
- **Windows 真机未验**：`.cmd` shim 的 `specruneSpawnPlan`、`sameCLIPath` 的 `os.SameFile`、npm shim 解析都只在 Linux 上跑过测试（代码按 `process.platform` 分支，行为无法在 Linux 上真跑）。建议下次 Windows CI 覆盖。
- **`task` CLI 不在本机 PATH**：`task npm:test` 无法直接跑，改用等价的 `node --test` 清单验证。
- 独立审查缺位（reviewer 看门狗超时未落盘），本轮为 inline 复审。
