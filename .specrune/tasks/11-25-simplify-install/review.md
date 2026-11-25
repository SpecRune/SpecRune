# Review ledger

## Findings

### F1 · nit · .specrune/tasks/11-25-simplify-install/prd.md:33
Evidence: AC3 的证据句写「`specrune-opencode install --developer <名字>` 在全新项目安装成功；重复执行无变化」，但有效证据里唯一一次重复执行用的是无参写法，不是显式 `install`。追溯：AC3（证据充分性）。
- `<SB>\v5.txt`（15:52:40，全新 project3）：显式 `install`，`文件: 新增 7`、`技能: 新增 30`，没有默认命令提示行。「全新项目安装成功」成立。
- `<SB>\v4.txt`（15:52:39，project）第 1 行是 `specrune-opencode: 未指定子命令，按 install 执行（scope=project，目标 …\project\.opencode）`。这一行只在 `opts.defaultCommand` 为真时打印（`npm/cli/lib/installer-core.mjs:698-705`、`:1817-1819`），所以它是无参重跑。
- 显式 `install` 的重复执行没有端到端抓取，只有单元测试覆盖：`plugins/opencode/test/install.test.mjs:552`、`plugins/pi/test/install.test.mjs:411`、`plugins/claude/test/install.test.mjs:454`（本轮 `task plugins:test` 通过）。
- AC3 本身成立；问题只在证据句会让人以为重跑的是显式命令。
- R1 open: 证据句与实际抓取的命令形式不一致。
- R1 deferred: nit，不影响结论。建议把 prd.md:33 改成「重复执行（无参写法）无变化；显式 `install` 的重复安装由单元测试覆盖」，或在沙箱里补一次显式重跑。

### F2 · nit · .specrune/tasks/11-25-simplify-install/prd.md:17（同 :34）
Evidence: PRD 把「支持 `npx`」算进 `npm-distribution.md` 的「反模式清单」，并称其为「四条红线」；规范里没有这一条。追溯：AC4。
- `.specrune/spec/backend/npm-distribution.md:215-227` 的反模式一节共 7 条：`:217` postinstall 下载、`:218` 单包塞 6 个二进制、`:219` 在 npm/cli 里 publish、`:220` 平台包声明 exports、`:221-222` 插件包声明 `dependencies.specrune`、`:223-225` 非交互里悄悄 `npm i -g`、`:226-227` 平台表不对账。没有 npx 条目，merge-base `3f907e17` 上也没有。
- 四条里有三条对应 `:217`、`:218`、`:221-222`；npx 的出处是 `README.md:40` 与 `npm/cli/README.md:17`（项目内安装与 `npx specrune init` 不受支持），以及 `core/internal/cli/misc.go:49-50` 的 init 拒绝。
- 四条约束本身都真实存在，分支一条都没碰（见 Round 1 的 AC4），AC4 成立；错的只是出处。
- R1 open: PRD 把不在清单里的一条说成清单里的红线。
- R1 deferred: nit，只改 PRD 措辞。建议 prd.md:17 与 :34 把 npx 单列为「README 与 init 的既有约束」。

### F3 · nit · .specrune/tasks/11-25-simplify-install/prd.md:42
Evidence: 「验证范围与遗留」只点了子任务评审的 F7，漏了 F8；F8 被 `354e9180` 修了一半。追溯：R5（README 与实际命令一致）、子任务台账 F8。
- `.specrune/tasks/archive/2026-11/11-25-plugin-default-install/review.md` 的 F8（deferred）有两点：help 与 panel README 误称「插件包自带 specrune CLI」；同一份 help 的示例仍是 `specrune-dsh install`。台账结尾把 F7、F8 都列为未结。
- `354e9180` 修了第一点：`plugins/dsh/src/install.mjs:96`、`plugins/dsh/panel/README.md:11`。
- 第二点还在：`plugins/dsh/src/install.mjs:97-98` 与 `plugins/dsh/panel/README.md:14-16` 的示例是两步写法 `npm i -g specrune-dsh-host` / `specrune-dsh install`，而 `README.md:120` 写的是「DSH 装好后直接跑 `specrune-dsh`」。显式写法仍然有效，只是没对齐本任务主推的一条命令形式。
- R1 open: 遗留清单不全，F8 剩余部分没人承接。
- R1 deferred: nit。建议 prd.md:42 补上 F8 的剩余部分（DSH 示例对齐），或在下次文档整理时一并处理。

### F4 · nit · core/internal/cli/misc.go:236
Evidence: `specrune init --help` 仍写「（插件自带 CLI；npx 的临时目录会被清理，别用 npx 常驻）」，正是 `354e9180` 在 DSH 帮助与 panel README 里修掉的那句过时说法。追溯：`check.jsonl` 的 `npm-distribution.md:18`（插件包不带 CLI），以及清单的「同层一致性」。分支出现之前就有：分支没有改 `core/` 下任何文件。
- 同一处 help 的 `misc.go:229-236` 列的五个示例是显式 `install` 写法，仍然有效。
- 同一句过时说法还留在两处注释里：`npm/cli/lib/installer-core.mjs:1055`（「否则调用自带 CLI 的 init」）、`plugins/dsh/src/install.mjs:327-329`（「bin/specrune[.exe] 是插件自带的 CLI」，与同函数 `:337-338` 的说明矛盾）。
- 相邻的既有问题：`misc.go:41-43` 对已删除的平台旗标提示「再运行 `npx specrune-<host> install`」，而 `README.md:40`、`npm/cli/README.md:17`、`plugins/dsh/src/install.mjs:100` 都劝用户别用 npx；`core/internal/cli/init_test.go:154` 断言了这句文案。
- R1 open: Go CLI 的用户可见文案与规范 `npm-distribution.md:18` 相反。
- R1 deferred: nit，既有问题，不在本任务改动面与 R1–R5 之内（R5 只管 README）。修法是改 Go 文案并同步 `init_test.go:154`，留给主会话决定是否单独立项。

### F5 · nit · .specrune/spec/backend/npm-distribution.md:33
Evidence: 「`help` / `-h` / `--help` 仍是唯一只读入口」字面不准确。追溯：`check.jsonl` 的 `npm-distribution.md`（本分支新增段落）。
- `status` 与 `--dry-run` 同样只读：`npm/cli/lib/installer-core.mjs:644`（`--dry-run` 只打印计划，不写盘）、`:646`；沙箱 `status.txt`、`dryrun-raw.txt` 印证。
- 代码自己的说法更窄且准确：`:650`「不属于上面任何子命令、也不带 -h/--help 的调用同样按 install 执行」。
- 同段写「无参数等价 `install`」，实现与 `README.md:94`、`:112` 还把「只带选项」的调用（`specrune-opencode --developer <名字>`、`-g`）也按 `install` 执行（`installer-core.mjs:702-705`）。代码、README、help 三方一致，只有规范这句说得偏窄。
- R1 open: 规范措辞与实现不一致。
- R1 deferred: nit，属规范措辞，评审代理不改规范。主会话决定是否在下次 `specrune-update-spec` 时改成「无子命令的调用里，只有 `help` / `-h` / `--help` 不触发 install」。

## Rounds

### Round 1 — 2026-11-25
Diff: `master...HEAD`（`feat/plugin-default-install`，merge-base `3f907e17` → `06d40a77`），42 个文件 +1102/−42；工作区干净
Reviewer: specrune-check
New: F1, F2, F3, F4, F5
Verified: none（首轮，无既有 finding）

Notes:

`<SB>` = `C:\Users\jiasui\AppData\Local\Temp\opencode\specrune-e2e`。

**验收标准**

- AC1 verified。四个子任务都在 `.specrune/tasks/archive/2026-11/`：`11-25-plugin-default-install`（completed，台账 `Verdict: green`）；`11-25-host-install-command`、`11-25-merge-host-packages`、`11-25-embed-adapters-eval`（均 canceled，各自 `prd.md` 写明取消原因，分别 2、4、3 条）。
- AC2 verified，勾选成立。`<SB>\install.txt`（15:15:47）：无参带 `--developer` 一条命令完成自动 init（新建 14 项）、`文件: 新增 7`、`技能: 新增 30`。`doctor.txt`（15:16:08）没有错误行，只有 1 条警告。判断依据：
  1. AC 文字自 `36781078`（12:43）起未改，证据产生于 15:13–15:52，不存在事后放宽标准。
  2. 退出码只由错误数决定（`core/internal/cli/doctor.go:47-50`、`core/internal/specrune/doctor.go:48`），输出自身标注「不拦退出码」。`doctor.txt` 没有记录退出码，「退出 0」是由代码和这一行标注推出的，不是直接抓取。
  3. 警告的对象是项目版本戳（`.specrune/.version` 与 CLI 版本），不是安装：安装渠道 npm、共享 CLI、技能 scope 都正常，`status.txt` 显示 7 个文件「正常」。
  4. 成因在 Go 侧，分支未改 `core/`，属既有行为，prd.md:40 已如实披露。
- AC3 verified。旧路径显式 `install` 在全新项目可用（`v5.txt`），显式路径的代码本轮没有改动，既有单元测试全部通过。证据句有一处措辞不精确，见 F1。
- AC4 verified。
  - 源码：`npm/cli/package.json` 与五个 `plugins/*/package.json` 没有任何生命周期脚本，也没有 `dependencies`；`npm/stage.mjs:192-194` 是拒绝 `dependencies.specrune` 的守卫。分支没有改任何 package.json、stage、publish 文件。
  - 打包产物：`<SB>\stage\` 下五个插件包的 `package.json` 只有 `test` 脚本，无 `dependencies`、无 `postinstall`；包内没有 .exe/.dll/.node/.so/.dylib，最大的文件 249082 字节。`specrune` 包靠 `optionalDependencies` 指向 6 个平台包，`specrune-windows-x64` 没有 `exports`。
  - npx：`npm/cli/lib`、`npm/*.mjs`、`plugins/*/bin` 里没有 `npx`；分支新增的行里也没有。`core/internal` 与 `plugins/dsh` 里的命中都是既有的「劝阻或拒绝 npx」逻辑。
  - `git diff master...HEAD -- .specrune/spec/backend/npm-distribution.md` 只落在 `:22-36`（+7/−2），反模式一节 `:215-227` 与 master 相同。
- AC5 verified。门禁结果见下。

**门禁**（HEAD `06d40a77`）

| 命令 | 退出码 | 结果 |
| --- | --- | --- |
| `task npm:test` | 0 | 107 项：106 通过、1 既有跳过、0 失败 |
| `task plugins:test` | 0 | 6 轮 `node --test`：37/37、43/43、94（91 通过、3 跳过）、57/57、43/43、48/48；合计 322 项，319 通过，3 跳过，0 失败 |
| `task test` | 0 | `go test -run '^TestSpecCheckGate' ./internal/specrune/` ok；`go test ./...` 6 个包 ok、2 个无测试文件、0 FAIL |
| `task lint` | 0 | `go fix -diff ./...` 无输出；`golangci-lint run ./...` 0 issues |
| `go run ./cmd/specrune specs --check`（在 `core/`） | 0 | 规格引用校验通过 |

**分支改动**

- 42 个文件 = 18 个非任务文件 + 24 个任务文件。18 个非任务文件全部与安装相关，没有夹带无关改动。
- `36781078` 之后非任务文件只动了 3 个、共 3 行，全部来自 `354e9180`。`npm/cli/lib/installer-core.mjs`、它的测试、`README.md`、五个插件 README、opencode 与 dsh 的测试在子任务评审之后没有再改。
- `354e9180` 的三处措辞对照代码都准确：
  - `.specrune/spec/backend/platform-registry.md:37`「入口命令仍是 `specrune-<adapter>`（不带子命令等价 `install`）」。
  - `plugins/dsh/src/install.mjs:96` 与 `plugins/dsh/panel/README.md:11`「插件包不带 specrune CLI；找不到时，交互终端会在首次安装时自动补装同版本」，对应 `installer-core.mjs:580`（`stdout.isTTY && !env.CI`）与 `:494`。CLI 过旧时也会补装，「找不到时」说得略窄，不算错。
- PRD「验证范围与遗留」的行号全部准确：`core/internal/specrune/scaffold.go:16`、`:1012`，`core/internal/cli/doctor.go:36-44`，`npm/cli/lib/installer-core.mjs:1925`、`:1993`。
- `parseArgs` 的边界：只带选项的调用补 `install`，`-h` / `--help` 保持原义；选项后面再跟子命令会报「未知参数」并以用法错误退出（`installer-core.mjs:790-792`），不会误装。

**沙箱证据**

- 10 份有效证据里的 77 个绝对路径全部在 `<SB>` 内，沙箱外 0 个。`rerun.txt`、`explicit-install.txt`、`noarg-second.txt` 没有当作证据使用。
- 产物与 HEAD 对得上：`<SB>\stage\` 与 `<SB>\prefix\node_modules\` 里的 `installer-core.mjs`、`platforms.cjs`、opencode 的 `install.mjs` 与 `plugin.ts`、dsh 的 `install.mjs` 与 panel `README.md`、`launcher.js`，SHA-256 都与仓库源文件相同。六个平台的二进制构建于 14:59:44–15:00:58，晚于最后一个代码提交 `354e9180`（14:46:06）。
- `<SB>\project2` 是空目录，印证 `v7a.txt` 的「本次未写入任何宿主文件」。

**已知问题**（prd.md:39-42 已记录，不重复立项）

- 四条的描述都与代码一致。补一个细节：「新装项目 doctor 必有一条版本警告」只对发布版成立；`0.1.0-dev`、`0.0.0-dev` 这类占位版本被 `core/internal/specrune/manifestprune.go:509-515` 排除，不会触发。

**本轮写入**：只有本文件。没有改代码、规范或任务文件，没有 commit。

Candidate: green

## Verdict

Verdict: green

主会话确认（2026-11-25）：五条验收标准全部 verified；F1–F5 都是 nit 且已延后，没有 blocker 或 major。门禁在 `06d40a77` 上全部通过（见 Round 1）。

延后项的处置：

- F1、F2、F3 是本任务 `prd.md` 的措辞问题，已在 Phase 3 随评审结论一并修正（证据句的命令形式、npx 约束的出处、遗留清单补 F8）。验收标准第二条、第四条的勾选依据不变。
- F5 是规范措辞，已在 Phase 3.2 修正 `.specrune/spec/backend/npm-distribution.md` 那一句（不带子命令的调用、只读入口的范围）。这项修正发生在评审之后，没有经过评审轮复核，随 PR 人工评审。
- F4 仍然延后：`core/internal/cli/misc.go:236` 的「插件自带 CLI」是 master 上就有的问题，要改 Go 文案和 `init_test.go:154`，不在本任务范围内。
- 子任务台账 F8 的剩余部分（DSH 帮助与 panel README 的示例仍是两步写法）仍然延后。

本轮之后的改动只有 `prd.md`、本文件和上面那一句规范，没有改代码。
