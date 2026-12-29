# Review ledger

## Findings

### F1 · blocker · core/internal/goalguard/lifecycle.go:134–135,285–306
Evidence: `storage-guidelines#atomic-write` 要求完成、移动任务及更新指针使用真实工作树的 `sessions.lock`。隔离进程只在临时树内取得该锁。真实下游项目绑定后，另一进程持续独占 `.specrune/.runtime/sessions.lock`，`goal finish` 仍返回 0 并写入 `completed`。提交证据后，持锁期间 `goal archive` 仍返回 0、移除指针并创建归档提交。
- R1 open: 真实树发布须复用核心会话锁，在锁内重新核对绑定、其他会话和任务状态，补充持续持锁的跨进程回归。
- Fix1 fixed: `core/internal/specrune/goal_native.go:14–32` 复用会话锁并拒绝未决指针记录。`core/internal/goalguard/lifecycle.go:23–63,154–169,318–350` 在标记前和真实发布时持锁，复核任务、绑定及归档涉及的其他会话，写入任务或移动目录、清理指针后释放。隔离执行和 Git 提交钩子不占用会话锁。
  Proof: red first — `TestGuardProcessIsolation/SessionsLock` 在 `core/internal/goalguard/isolation_test.go:487`（初测第 449 行）的 `want refusal containing "session lock", got <nil>` 断言失败，finish 和 archive 分别返回 `finished`、`archived`。修复后两项均拒绝，回执、指针、任务、HEAD 和索引不变。第 352、499、603–645 行也覆盖提交钩子能取锁、未决记录不被恢复、隔离执行后锁被占用或新增其他会话。

### F2 · blocker · core/internal/goalguard/guard.go:26–31,173–175,227
Evidence: 验收标准禁止过期证据推进，`agent-plugin-contract#goal-guard` 要求绑定连续。同一线程绑定 A 后创建并启动 B，再启动 A，核心 `workflow_binding_id` 已变化，旧回执的 `goal status` 和 `goal finish` 仍返回 0，A 被写为 `completed`。
- R1 open: 新回执须识别绑定代次，在接续和发布前复核，并明确旧回执的兼容边界。覆盖同一线程切走再切回同一目录。
- Fix1 fixed: `core/internal/specrune/goal_native.go:37–50` 复用核心绑定检查。`core/internal/goalguard/request.go:151–153` 将代次写入 v2 回执，`core/internal/goalguard/guard.go:28–35,246–272` 在接续和发布时核对，缺字段的 v2 拒绝。v1 只允许核查、按原授权解除健康状态或对账，不能继续写任务。
  Proof: red first — `TestGuardProcessIsolation/Rebind` 在 `core/internal/goalguard/isolation_test.go:524`（初测第 486 行）切换 A → B → A 后，status 报 `want refusal containing "binding", got <nil>`，实际仍是 `running`。修复后 status、pin、release、finish 全部拒绝。第 441–446、560–601、615–627 行覆盖归档后缺字段、旧回执和隔离执行期间改绑。

### F3 · blocker · plugins/codex/src/install.mjs:597–607
Evidence: `ctx.ensureSharedCli` 可在检查工作树之前升级共享 CLI。已绑定项目中，在伪终端使用报告 `0.0.8` 且其余命令转发当前构建的 CLI 和仅记日志的 npm，先调用了 `npm install -g specrune@0.1.0`，之后才取得安装锁并因活动 Goal 退出 1。真实 npm 此时可能已替换活动任务使用的旧程序。
- R1 open: 在可能替换已有 CLI 前保护活动任务和需要恢复的状态，补充交互升级拒绝时未调用 npm install 的离线回归。
- Fix1 fixed: `npm/cli/lib/installer-core.mjs:540–543,611` 在实际调用 npm 前通知宿主。`plugins/codex/src/install.mjs:595–615` 通过现有 CLI 锁定并检查调用工作树及目标项目，只有缺失 CLI 时先只读检查。补装或升级后持锁复查。`plugins/codex/src/goal-lock.mjs:24–39` 拒绝路径变化，复用原描述符核实新版仍能加锁。旧版无法加锁时停止自动升级。
  Proof: red first — `plugins/codex/test/goal-upgrade.test.mjs:83` 的 `assert.equal(installedByNpm(), false, "拒绝安装前不得运行 npm install")` 修复前收到 `{ args: ["install", "-g", "specrune@0.1.0"], locks: [0, 0] }`，第 101 行锁断言期望 `[1, 1]` 却得到 `[0, 0]`。`npm/cli/test/global-cli.test.mjs:282` 期望宿主拒绝，实际仍调用 npm。修复后两个文件 45 项通过，包含第 142–155 行两个工作树分别有活动 Goal 的场景。

### F4 · major · core/internal/goalguard/hook.go:18, core/internal/cli/goal.go:54–60
Evidence: `codex-host#codex-input-execution-output` 要求收到完整 JSON 对象后无需等待 EOF。真实绑定后向 `goal hook` 管道写入完整的 Bash PreToolUse 事件和换行，命令为 `specrune task finish`，保持写端打开。约 500ms 后进程退出 0，stdout 为空。相同字节立即关闭写端则正确返回 deny。
- R1 open: 分开处理流式事件和磁盘回执，在输入预算内接收完整对象并保留重复键及大小检查，覆盖保持管道打开时的拒绝决定。
- Fix1 fixed: `core/internal/cli/codex_hook.go:148–173` 与 `core/internal/cli/goal.go:54–63` 共用限时的单对象读取。`core/internal/goalguard/hook.go:17–30,78–83` 严查重复键和大小，磁盘回执仍读取到文件结束。
  Proof: red first — `TestGuardProcessIsolation/OpenPipe` 在 `core/internal/goalguard/isolation_test.go:544`（初测第 506 行）报告 `open stdin: want deny, got ""`。修复后写端保持打开时收到 `deny`，重复键、超限、回执尾随对象和无输入超时测试也通过。

### F5 · blocker · core/internal/goalguard/request.go:154–155, core/internal/goalguard/guard.go:218–219
Evidence: `codex-host#codex-native-plugin` 禁止登记检查期间已经失效的结果。已有回执目录时直接跳过首次登记的锁内复核。真实 `pin`、`release` 后再次 `pin`，利用 `isolation_test.go` 的 inspect 暂停点在 PRD 读取后的 `git --literal-pathspecs symbolic-ref` 处追加验收项。第二次绑定返回 running，随后的查询立即报告范围变化。
- R1 open: 已有日志目录时新登记也须在发布前重新核实绑定和材料。失效时保留旧 released 记录，补充该竞争场景。
- Fix1 fixed: `core/internal/goalguard/guard.go:162–170,232` 与 `core/internal/goalguard/request.go:147–176,208` 让首次登记和已有目录的重新登记共用锁内复核。最后一次 Git 查询返回后再检查绑定、任务、配置、工作流和 PRD。
  Proof: red first — `TestGuardProcessIsolation/ReleasedPin` 在 `core/internal/goalguard/isolation_test.go:556`（两次初测分别为第 518、550 行）报告 `want refusal containing "PRD changed during inspection", got <nil>`，在首次或第二次 symbolic-ref 暂停时追加验收项仍返回 `running`。修复后 inspect、recheck 两种暂停均拒绝，原 released 回执逐字节保留。

### F6 · major · plugins/codex/src/session-hooks.mjs:48–52
Evidence: 主会话补测导出时，传入的绝对路径为 `a/mount/../tool`，目录链接 `a/mount` 指向 `b/dir`。系统直接执行该路径会运行 `b/tool`，当前导出的 4 个事件都运行了另一份 `a/tool`。用字符串化简含目录链接的路径会选错 CLI，违反验收第 3 项。
- R1 open: 导出时保留所选路径的文件系统语义。补充实际执行两个不同程序的回归，禁止对尚未安装的导出目标增加存在性要求。
- Fix1 fixed: `plugins/codex/src/session-hooks.mjs:51–53` 保留显式绝对路径和原有 shell 转义，允许导出后再安装目标。`plugins/codex/src/goal-lock.mjs:20–23` 通过 `realpathSync.native` 交给系统解析目录链接与 `..`，若清单规范化后会切换程序则拒绝安装。
  Proof: red first — `plugins/codex/test/goal-install.test.mjs:108` 的 `assert.deepEqual(outputs, Array(4).fill(selected.stdout))` 修复前四次输出 `other`，直接执行指定路径输出 `selected`。`plugins/codex/test/native-command.test.mjs:128` 的 `assert.equal(existsSync(env.WRONG_CLI_LOG), false, "不得通过化简后的路径探测或加锁")` 修复前实际为 `true`。修复后四个导出事件均执行 `selected`，技能保留同一路径，项目、全局、独立插件及 Goal 安装均不调用错误程序且未写宿主。

### F7 · blocker · core/internal/specrune/goal_native.go:37–46
Evidence: 验收第 2 项要求错误线程不能推进。`validTaskReference` 对中文目录名返回 false，此时 `NativeGoalBinding` 直接返回指针里的绑定号，跳过 `workflow_binding.go:226–229` 的会话归属核验。临时下游项目用线程 Fixture 启动中文任务后，在大小写不敏感的 macOS 文件系统中换成 fixture 调用 `goal pin` 和 `goal finish`，两次都成功。英文目录名对照组在绑定时即拒绝。将中文任务的原指针复制到另一会话的文件也能复现。
- R2 open: 任何受支持的任务名都须核对会话指针归属与代次。补充错误线程、大小写别名及中文目录原线程正常操作的回归。
- Fix2 fixed: `core/internal/specrune/workflow_binding.go:208–224` 将读取与归属核对提成共用函数。`core/internal/specrune/goal_native.go:34–58` 在中文目录同样核对会话、引用和代次。旧回执无法确认归属时也停止。
  Proof: red first — 实施进程留下的 `TestGuardProcessIsolation/UnicodeSession` 修前日志显示，`core/internal/goalguard/isolation_test.go:707`（现第 709 行）两种非原线程的 pin 和第 688 行（现第 690 行）旧回执 status 均报告 `want refusal containing "binding", got <nil>`，实际返回 `running`。修后同组 4 项通过，原线程能完成和归档，其他情形不改变原项目或回执。实施代理完成代码和验证后中断，主会话据两份实测日志补录。

### F8 · blocker · plugins/codex/src/install.mjs:196–198,220–231
Evidence: `codex-host#codex-scope-assets` 只允许按命令归属更新或删除。项目安装选定 `a/tool` 作为 CLI。在已有 SessionStart 同组追加用户命令 `"…/a/mount/../tool" codex-hook`，其中 `a/mount` 链接到 `b/dir`，`b/tool` 是另一程序。用 shell 实际执行确认调用的是另一份程序，但 `normalizePathForCompare` 用 `resolve` 将其判作 `a/tool`。重装退出 0，用户命令消失。另一独立项目卸载也退出 0，整个 hooks.json 被删除。
- R2 open: 清理 Hook 时保留目录链接与 `..` 的真实路径语义，归属不明时保留用户项。补充重装与卸载的独立回归。
- Fix2 fixed: `plugins/codex/src/install.mjs:201–234` 从受管 CLI 路径生成命令逐条比对，不化简用户命令里的 `..`，也不把 shell 变量或反引号展开当成转义过的字面路径。保留裸命令、旧版 CLI 及 Windows 路径兼容。无法确认归属时重装报告冲突并保留原文，卸载仅移除受管条目。
  Proof: red first — `plugins/codex/test/install.test.mjs:2194` 重装的 `assert.equal(result.status, 1, result.stdout)` 修复前实际为 0，第 2192 行卸载的 `assert.equal(existsSync(path), true, "不得删除含用户 Hook 的文件")` 实际为 false。第 2184–2186 行先用 shell 执行用户命令，覆盖目录链接与 `..`、用户程序已删除、变量与反引号展开。第 2211 行旧目录内其他用户程序也被误认。修复后新增 9 项通过，重装不改文件，卸载保留用户命令及超时字段。

### F9 · blocker · plugins/codex/src/install.mjs:668–676,723–730,768,1131–1134
Evidence: 验收第 3 项和 `codex-host#codex-native-plugin` 要求会话 Hook、Goal Hook 和技能使用同一选定 CLI。临时下游项目中，当前源码构建的 CLI 副本设为 `chmod 111`，通过 `SPECRUNE_BIN` 指定。`--version`、安装锁、技能安装均成功，`install --scope project` 退出 0。`binaryUsable` 以 `readFileSync` 判断可用性，三个会话 Hook 因而回退到裸 `specrune codex-hook`，项目清单 `cliPath` 为空。Goal Hook、技能和 `.install.json` 仍使用指定绝对路径。随后同一路径执行 `goal install` 退出 1，报项目清单使用另一份 CLI。
- R3 open: 对已成功执行安装锁的 CLI 使用一致的可用性判据和路径。无法保持一致时，应在改写宿主前停止。补充可执行但不可读的二进制回归。
- Fix3 fixed: `plugins/codex/src/install.mjs:666–673,720–729,743–765` 在宿主写入前检查执行权限和普通文件类型，不读取 CLI 内容。加锁后失去执行权限时停止。第 837–843、872–884、1117–1119 行的预览、摘要和清单复用会话 Hook 选定的路径。
  Proof: red first — `plugins/codex/test/install.test.mjs:2256` 的 `assert.equal(readJson(manifest).cliPath, cli)` 在项目、全局文件、原生插件三种模式中修复前实际均为空字符串。第 2296 行 `assert.equal(existsSync(join(cwd, ".codex")), false, "不得留下无法执行的 Hook")` 修复前实际为 true。修复后四项通过。隔离环境另用真实发布布局的 CLI 副本设置 0111 权限，三个范围分别有 4/4、3/3、4/4 个 Hook 使用指定路径，状态、重装及卸载通过，独立 Goal 重装能识别原项目清单。

### F10 · blocker · npm/cli/lib/launcher.js:274–281
Evidence: `npm-distribution#launcher-contract` 要求 npx 的只读入口不触发全局安装。临时发布布局使用当前启动器、真实 Go CLI、版本 `1.2.3`、`npm_lifecycle_event=npx`、交互 stdout 和仅记录参数的离线 npm。`goal --help` 无 npm 调用。`goal finish --help`、`goal archive help`、`goal pin -h` 和 `goal recover --ref .specrune/tasks/demo --help` 均先调用 `npm root -g` 和 `npm install -g specrune@1.2.3`，随后正常打印帮助并退出 0。`core/internal/cli/goal.go:40–43` 已将这些输入识别为帮助。
- R3 open: 在启动器引导前识别 Goal 子命令的帮助语法，加入交互 npx 零安装调用断言。
- Fix3 fixed: `npm/cli/lib/launcher.js:93–98,283–284` 只为五个带单个 ref 选项的 Goal 写操作引导安装。帮助语法仍由 Go 解析，查询、Hook、安装锁及内部隔离命令均跳过引导。
  Proof: red first — `npm/cli/test/launcher.test.mjs:119`（初测第 118 行）的 `assert.deepEqual(calls, write ? bootstrap : [], args.join(" "))` 在 `finish --help` 期望空数组，修前实际记录 `npm root -g` 和 `npm install -g specrune@1.2.3`。修后第 125–137 行的帮助、查询及 `_stage` 均无调用，12 个写命令对照仍按顺序探测并尝试安装。

### F11 · major · core/internal/goalguard/hook.go:96–105,210–218 和 npm/cli/lib/launcher.js:271–292
Evidence: 验收第 3 项及 `hook_test.go:49–50` 要求识别直接调用选定 CLI 的任务写入。将临时 npm 发布布局的 `bin/specrune.js` 链接到含空格的绝对路径 `…/selected tool`，以该路径执行 `bundle --cli` 导出。按现有 Hook 测试设置同线程 `running` 回执，实际执行导出的 `PreToolUse` 命令。事件中 Bash 命令为 `"…/selected tool" task finish` 时退出 0 且 stdout 为空。换成 `"…/launcher/bin/specrune.js" task finish` 或 `specrune task finish` 则返回 `deny`。Go 进程看到的是平台包二进制路径，无法识别用户明确选定的启动器名称。
- R3 open: 让经 npm 启动的 Hook 识别实际选定的入口，保持不误判其他同名程序。补充导出后执行真实 npm 入口的跨层测试。
- Fix3 fixed: `npm/cli/lib/launcher.js:167–177` 只在 `goal hook` 启动时用 argv0 传递实际入口。`core/internal/goalguard/hook.go:96–109,215–225` 额外按完整入口匹配，仍用 `os.Executable()` 匹配原生程序并生成提示。收尾程序选择不变。
  Proof: red first — `npm/stage.test.mjs:694`（初测第 691 行）的 `assert.equal(decision?.permissionDecision, "deny", command)` 执行真实导出 Hook 时，含空格的 npm 链接直接调用 `task finish` 修前得到 undefined，原生组通过。`npm/cli/test/launcher.test.mjs:92` 的 argv0 也为 undefined。修后两组各 6 个命令均通过，含空格的临时目录链接下复跑也通过。指向另一目录同名程序的环境变量不影响判断，帮助与该程序均无输出。

### F12 · blocker · core/internal/goalguard/request.go:165–174,199–204 和 guard.go:162–190、lifecycle.go:154–164,318–339
Evidence: 验收第 2 项禁止过期证据推进，`codex-host#codex-native-plugin` 要求配置变化时停止登记，原生技能要求项目启用且回执受 Git 忽略。通过临时 `go test -overlay` 复用 `newGoalProject`，在 `p.pause("pin","recheck")` 或 `p.pause("finish"/"archive","cleanup")` 暂停期间创建 `.specrune-disabled`。恢复后依次返回 `running`、`finished` 和带新提交的 `archived`，紧接着 `goal status` 均报 `SpecRune disabled`。另三次实验改为撤去 `.specrune/.gitignore` 的 runtime 忽略规则，三个操作同样成功，`git status --porcelain --untracked-files=all -- .specrune/.runtime/codex-goal` 显示 `??` 回执，下一次查询报 `git check-ignore: exit status 1`。这两项只在入口检查，发布前未复核。
- R3 open: 在真实工作树锁内、写入回执或发布任务前复核项目启用状态和回执忽略条件。外部 Git 检查应先于最终材料复核，覆盖首次绑定、完成、归档及失效后保留现场的回归。
- Fix3 fixed: `core/internal/goalguard/request.go:147–162,177–191` 和 `guard.go:160–166,198–211,270–275` 在会话锁内查询分支和回执忽略规则，再核对项目启用状态、绑定及材料，覆盖首次登记、重新登记和解除。`lifecycle.go:23–35,154–168,300–308,326–356,361–401` 在待发布标记、实际收尾和恢复时复用检查。隔离操作和 Git 提交钩子仍在会话锁外执行，已发生的提交可单独对账。
  Proof: red first — `TestGuardProcessIsolation/ProjectChange` 在 `core/internal/goalguard/isolation_test.go:708`（初测第 704 行）修前报 `want refusal containing "SpecRune disabled", got <nil>` 或 `want refusal containing "git check-ignore", got <nil>`。首次和重新登记、完成、归档、解除及恢复均错误放行。第 713 行（初测第 709 行）另报 `invalid project wrote a transition marker`，第 729 行在提交钩子期间禁用项目仍返回 `archived`。修后 36 个隔离用例通过，发布前失效保留原回执、指针、任务、HEAD 和索引。第 582 行覆盖最后一次 check-ignore 期间修改 PRD，第 740–746 行确认恢复时不重复提交。

### F13 · blocker · core/internal/specrune/lifecycle_test.go:218–233
Evidence: 主会话在 `task pr` 发现，复审在隔离 HOME 用当前 CLI 执行 `skills install --adapter opencode --scope global` 后复现。`TestReinitDoesNotPolluteBaselineForEditedFile` 第 232 行安装项目技能时读取了全局受管目录，第 233 行因同一宿主范围冲突失败。相同环境中改用隔离 HOME 的五个 CLI 生命周期测试通过。违反 `testing-guidelines#environments` 和验收第 5 项。
- R4 open: 使用已有 `skillsTestHome(t)` 隔离该测试，保留产品冲突检查。在隔离 HOME 预装全局技能后复跑。
- Fix4 fixed: `core/internal/specrune/lifecycle_test.go:219` 在初始化项目前调用已有的 `skillsTestHome(t)`，隔离测试的用户目录，保留原有基线断言及产品安装冲突检查。
  Proof: red first — 在临时 HOME 分别预装旧版和新版 OpenCode 全局技能，`TestReinitDoesNotPolluteBaselineForEditedFile` 修前均在 `core/internal/specrune/lifecycle_test.go:233`（现第 234 行）的 `t.Fatal(err)` 报 `同一宿主在同一项目只启用一种 scope`。修后在两种预装环境和空 HOME 各跑 5 项，均通过，含 `TestProjectInstallRefusesLegacyGlobalOwner`。两组预装环境各 35 个文件的内容摘要均未改变。

### F14 · blocker · plugins/codex/src/goal-install.mjs:212–215,239–245 和 plugins/codex/src/install.mjs:743–749,775–795,1117–1119
Evidence: 验收第 3 项及 `codex-host#codex-native-plugin` 要求会话 Hook、Goal Hook 与技能使用同一份选定 CLI。临时下游项目用当前源码构建的 CLI A 安装项目宿主，创建 `.specrune-disabled`，再用 `SPECRUNE_BIN` 指定独立副本 B 重装。退出 0，三个会话 Hook 和项目清单切换到 B，`PreToolUse`、Goal 技能与 `.install.json` 仍用 A。移除禁用标记后 `status --json` 报 `cliPath=B`、`goal.installed=true`、`goal.hook=true`。

在已安装 A 的独立项目中向 `PreToolUse` 追加缺少 `hooks` 的分组 `{"matcher":"other"}`，换 B 重装同样退出 0，两组 Hook 分别指向 B 和 A。截断 JSON、`hooks=[]` 或 `PreToolUse` 非数组时也退出 0，项目清单变 B，Goal 清单留 A。`SubagentStart` 非数组时会话合并被跳过，两组 Hook 均留 A，项目清单仍写成 B。正常重装两边均更新为 B，修改 Goal 处理器超时的对照组退出 1 并保留原文件。
- R4 open: 已有 Goal 组件的项目在写入宿主资产前一并检查 Goal 计划和会话 Hook 合并结果。无法同步时停止，保留原资产、原清单和禁用标记。保留无 Goal 清单时处理非法 JSON 的既有兼容行为。
- Fix4 fixed: `plugins/codex/src/goal-install.mjs:212–215,239–247,308–313` 在已有安装记录时拒绝因禁用、Hook 解析失败或平台不支持而跳过 Goal 的重装。`plugins/codex/src/install.mjs:742–762,788–804` 在写子代理前用 Goal 计划合并会话 Hook，失败就停止，成功则复用结果一次写回。无记录时保留原有告警或跳过行为。
  Proof: red first — `plugins/codex/test/install.test.mjs:2341,2372` 修前 8 种 v3 重装和 v1、v2 升级均报 `actual: 0, expected: 1`，第 2388 行模拟不支持的平台报 `Missing expected exception`。修后新增 12 项通过，含无清单对照。预览和正式重装被拒时保留原文件、两份清单和禁用标记，不调用技能安装。恢复配置后四个 Hook、技能和清单均切换到 B。安装、Goal 安装和升级三个测试文件共 141 项通过。

### F15 · blocker · plugins/codex/src/install.mjs:748–761, npm/cli/lib/installer-core.mjs:1779–1786,2240–2256,2300
Evidence: 验收第 3 项与 `codex-host#codex-native-plugin` 要求安装锁、会话 Hook、Goal Hook 和技能使用同一份可执行的 CLI。临时下游项目用 `f3feba9f` 的原版安装器和本轮源码构建的 CLI 生成旧项目安装及真实清单。以 `SPECRUNE_BIN` 指定旧清单登记的 `.codex/specrune/bin/specrune`，再运行新版 `install --scope project`。预览退出 0。正式安装成功取锁并检查执行权限，随后 `reconcileFiles` 将选定的程序当作过期文件删除。四个 Hook、Goal 技能和两份清单均写入已失效的路径，最后安装共享技能时 `spawnSync` 报 `ENOENT`，退出 1。

改用指向旧文件的目录外符号链接，或在旧位置手动更新 CLI 使摘要变化后加 `--force`，同样复现。改用独立目录内的 CLI 副本时退出 0，清除旧文件，四个 Hook、技能与清单均指向可执行的新程序。
- R5 open: 项目安装前核对选定 CLI 是否依赖本次待清理的旧程序，覆盖直接路径和符号链接。发生冲突时在修改宿主资产前停止，保留原安装并提示选用独立位置的 CLI，预览与正式安装保持一致。补充旧清单、手动更新后 `--force` 和正常迁移的对照回归。
- Fix5 fixed: `plugins/codex/src/install.mjs:747–757,765–769` 在写入项目前核对旧清单中的两个程序名。所选 CLI 经文件系统解析后指向同一路径，且摘要匹配或指定了 `--force` 时，预览和安装均停止并提示改用独立 CLI。升级说明见 `plugins/codex/README.md:100–103`。
  Proof: red first — `plugins/codex/test/install.test.mjs:2455`（初测第 2454 行）的 `assert.equal(existsSync(binary), true, "不得删除本次选定的 CLI")` 修前实际为 false。直接路径、文件链接、目录链接、旧 Windows 文件名和 PATH 各覆盖原摘要与手改后 `--force`，10 项均误删。修后第 2453–2464 行确认预览和正式安装均报错，旧程序、清单、用户 Hook 和子代理保持不变。第 2469–2521 行覆盖同项目改选外部 CLI 再升级、独立硬链接、未登记、手改未强制、另一安装目标，新增 15 项全过。六个 Codex 测试文件通过 214 项，另用隔离目录设置 `WF_CODEX` 复跑跳过的 3 项，全部通过。

### F16 · minor · plugins/codex/README.md:150
Evidence: `skills-commands#skills-two-modes`、根目录 `README.md:81`、`plugins/pi/README.md:45` 和 `plugins/opencode/README.md:60` 均说明 DSH 插件仅支持 global，技能支持 global 和 project。Codex 说明仍写着“DSH 的插件和技能都只支持 global”。使用本轮 CLI 在临时项目执行 `skills install --adapter dsh --scope project --dry-run --json` 退出 0，返回 `scope=project`。该旧文案在 `c3908208` 中也存在，与同步后的四宿主约定不一致。
- R5 open: 修正 Codex 四宿主矩阵前的说明，区分 DSH 插件和技能支持的安装范围。
- Fix5 fixed: `plugins/codex/README.md:151,158` 区分仅支持 global 的 DSH 插件和也支持 project 的技能。Codex、Pi、OpenCode 的四宿主矩阵逐字节一致。当前源码构建的 CLI 在临时下游项目执行 DSH 技能预览、安装和查询均返回 `scope=project`，查询确认 34 个受管文件，未创建用户级 DSH 目录。

### F17 · blocker · plugins/codex/src/install.mjs:1100–1108，npm/cli/lib/installer-core.mjs:1779–1789,2288,2427–2433,2454–2456
Evidence: PRD 要求仅清理归属可证、内容未改的旧资产。`uninstallExtra` 在清单缺失或未登记 `.codex/specrune/bin/specrune` 时，仅凭文件名及普通文件类型执行删除，绕过摘要检查。真实旧安装和新项目均可复现，以下命令均未加 `--force`。

- 用 `f3feba9f` 安装器和当前源码构建的 CLI 创建项目安装。旧清单登记摘要 `38d9772cdfae…`。用同一源码以 `-ldflags '-X main.version=99.0.0'` 重建并替换项目程序，摘要变为 `9b06b5af906b…`。新版第一次 `uninstall --scope project` 返回 0，提示“内容已被修改，未删除”，保留程序并移除清单。第二次预览列出删除路径，正式卸载返回 0 并删除手改程序。
- 手改后先用新版 `install --scope project`，明确提示“旧版本文件已被修改，保留原文件（--force 才删除）”，新清单仅登记三个子代理。随后第一次普通卸载即删除手改程序。选用该程序或另一份独立 CLI 均复现。
- 新项目里预先放入用户程序，分别测试新版清单存在但未登记、完全无清单、正常卸载后重新放回用户程序再卸载，预览均列出删除路径，实际均返回 0 并误删。正式输出未列出这笔额外删除，见 `install.mjs:928–930`。
- 对照组原摘要匹配时，已有共享核心正确列出并删除 CLI 和三个子代理，随后回收空目录。
- R6 open: 取消按文件名删除未登记旧程序的兜底。将 `plugins/codex/test/install.test.mjs:1063` 改成有可信摘要的正常清理对照，增加清单未登记、无清单、升级后卸载和重复卸载保护修改文件的回归，核对预览与实际结果。
- Fix6 fixed: `plugins/codex/src/install.mjs:916–928,1095–1134` 移除按文件名删除旧程序的 `uninstallExtra` 和专属预览输出。预览和实际卸载都列出共享安装器按清单处理的文件。保留受管旧程序的摘要核对、显式强制清理和空目录回收。`plugins/codex/README.md:202,224` 说明无归属依据时保留文件，旧 Goal 资产仍须通过摘要检查。
  Proof: red first — `plugins/codex/test/install.test.mjs:2537` 的 `assert.equal(existsSync(binary), true, "无清单依据不能删除同名程序")` 修前实际为 false。第 2566 行的 8 种无清单、损坏、未登记和用户放回同名文件场景，及第 2583、2586 行的两种升级后卸载和第二次直接卸载全部误删。修后 13 项定向测试通过，含第 1063–1084 行原始字节摘要匹配和第 2591–2605 行已登记手改程序强制删除的对照。六个 Codex 测试文件 229 项全过，含 3 项隔离的真实宿主测试。另用当前 CLI 在 8 个临时项目复验两种旧文件名，预览与实际卸载一致。

### F18 · blocker · plugins/codex/src/install.mjs:649–658,759–768，npm/cli/lib/installer-core.mjs:1101–1113,1779–1787,2380–2413

Evidence: `codex-host#codex-scope-assets` 要求损坏清单不能作为按文件名删除旧程序的依据。`plugins/codex/README.md:202` 明确说明此时即使用 `--force` 也会保留文件。项目清单只检查 `files` 是否为数组，未核实旧程序条目有合法摘要。共享安装器在强制重装和卸载时均跳过摘要比对。

用 `f3feba9f` 安装器和当前源码构建的 `1.2.3` CLI 创建旧项目安装，以同一源码构建的 `99.0.0` CLI 替换 `.codex/specrune/bin/specrune`。保留原有清单的其他内容，仅删除该程序条目的 `sha256`，或将其改为 `"bad"`。使用独立的 `1.2.3` CLI，分别在四个临时项目执行 `install --scope project --force` 或 `uninstall --scope project --force`。四次预览均列出删除，正式操作均退出 0 并删除手改程序。另两个保留合法原摘要的强制清理对照符合预期。

- R7 open: 只针对 Codex 项目清单登记的两种旧程序名，在重装和卸载处理旧文件前核实登记有合法摘要。摘要缺失或格式损坏时保留用户程序并提示核对，预览与实际行为一致。保留合法旧清单、已登记手改程序的强制清理及其他宿主既有行为。补充两类损坏登记的回归和正常清理对照。
- Fix7 fixed: `plugins/codex/src/install.mjs:634–636,651–671,783–788` 在自动初始化前及使用共享安装器实际加载的项目清单时核对旧 CLI 登记。两个文件名都只接受规范相对路径、唯一条目和 64 位小写十六进制摘要。遇到同一路径的别名、重复字段或无效摘要时停止并提示核对清单。`plugins/codex/README.md:202` 已补充说明。
  Proof: red first — `plugins/codex/test/install.test.mjs:2638`（首批初测第 2636 行）的 `assert.equal(existsSync(binary), true, "损坏的登记不能授权删除旧 CLI")` 修前实际为 false。强制重装和卸载共 22 项损坏条目及 2 项重复摘要字段均误删。修后第 2607–2666 行共 26 项通过，含两种文件名的合法强制升级对照。另在临时项目验证初始化前及初始化期间登记失效、大小写别名、重复分隔符和目录链接，均保留原程序。六个 Codex 测试文件 255 项通过，含 3 项隔离的真实宿主测试。

## Rounds

### Round 1 — 2026-12-29
Diff: 工作树相对 815736ca，61 个变更文件及任务材料
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none

独立审查运行 Go 1.27.3 当前源码构建、Go 守卫和 CLI 定向测试、Node 24.24.0 的 11 项安装、回滚、迁移、Hook 与 npm 锁用例及 `git diff --check HEAD`。这些检查均通过。另在隔离 HOME 和临时下游 Git 项目复现上述五项，未修改工作树。

主会话确认现有门禁未覆盖这些路径。另用持有真实会话锁的进程复现完成与归档均越过互斥。要求修正后重新审核。
Verdict: red

首轮修正期间，主会话另发现并复现 F6，已补入问题清单。重跑第二次 Git 查询的改动时点，确认 F5 同样需要末次外部进程后的检查。下轮一并核对 F1 至 F6。

### Round 2 — 2026-12-29
Diff: 工作树相对 815736ca，70 个变更文件及任务材料
Reviewer: specrune-check
Candidate: red
New: F7, F8
Verified: F1, F2, F3, F4, F5, F6

- F1 R2 verified: 核对修前失败断言 `isolation_test.go:487`。真实树锁被占用时完成、归档均拒绝，发布前重新取锁，未决指针、新增会话及 Git 钩子取锁用例通过。
- F2 R2 verified: 核对 `isolation_test.go:524`。切走再切回原任务，status、pin、release、finish 均拒绝。隔离期间改绑、缺少 v2 绑定及 v1 兼容用例通过。另一线程归属问题另记 F7。
- F3 R2 verified: 核对 `goal-upgrade.test.mjs:83,101` 及 `global-cli.test.mjs:282`。活动和待恢复记录会在 npm 写入前阻止替换。交互升级期间两个目录锁持续有效，路径变化及新版不支持锁时均停止。
- F4 R2 verified: 核对 `isolation_test.go:544`。写端保持打开时完整事件收到 deny，回执尾随对象、重复键、超限及无输入超时用例通过。
- F5 R2 verified: 核对 `isolation_test.go:556`。首次和第二次 symbolic-ref 暂停时修改 PRD，重新登记均拒绝，原 released 回执完整保留。
- F6 R2 verified: 核对 `goal-install.test.mjs:108` 及 `native-command.test.mjs:128`。导出后再创建的程序由四个事件正确调用，技能保留相同路径。四个安装入口拒绝改道。已有用户命令的归属问题另记 F8。

本轮只读复审。Go 1.27.3 当前源码构建与 goalguard、cli、specrune 三包定向测试通过。Node 24.24.0 两批定向检查共 115 项通过、1 项真实 Codex 宿主测试按条件跳过。`git diff --check HEAD` 通过。独立实验使用隔离 HOME 和临时下游项目。

主会话另用同名大小写差异、复制会话指针复现 F7。F8 的重装与卸载在用户程序存在或缺失时共 4 次误删。要求两项修后复核。归档前会话及底单的本机路径只保存在运行现场，公开版本改用仓库相对路径。
Verdict: red

### Round 3 — 2026-12-29
Diff: 工作树相对 815736ca，71 个变更文件及任务材料
Reviewer: specrune-check
Candidate: red
New: F9, F10, F11, F12
Verified: F7, F8

- F7 R3 verified: 已核对 `core/internal/goalguard/isolation_test.go:690,709` 的修前失败证据。复跑 UnicodeSession 四项通过。复制指针、会话名大小写别名及旧回执的错误归属均被拒绝，原线程可完成并归档中文任务。
- F8 R3 verified: 已核对 `plugins/codex/test/install.test.mjs:2192,2194,2211` 的修前失败证据。复跑九项通过。目录链接与 `..`、目标已删除、变量和反引号展开各场景下，重装保留原文并报冲突，卸载保留用户命令和超时字段。旧二进制目录内其他程序不被认领。

本轮未改工作树。Go 1.27.3 当前源码构建、goalguard、cli、specrune 三包定向测试及 `git diff --check HEAD` 通过。Node 24.24.0 定向测试 97 项通过，3 项真实 Codex 宿主测试因未提供 WF_CODEX 跳过。独立实验使用隔离 HOME、临时项目和离线替身。

主会话另用本轮打出的包核实 F9 至 F11。三个范围的清单都漏掉了可执行但不可读的路径。10 种帮助写法有 8 种调用了模拟 npm。直接入口 6 个 Hook 断言全过，同名 npm 入口通过 4 个。全仓门禁 Node 718 项均通过，仍须补充覆盖。
Verdict: red

#### 三轮复盘与方法调整

按 `specrune-break-loop` 重新检查需求、规范和逐轮证据。F6 至 F11 的共同问题是选定的 CLI 经过安装、导出、npm 后，每层仍根据不同信息推断路径和行为。F5 和 F12 则是耗时操作前后使用两份检查清单。现改为逐条核对真实入口、落盘清单及最终调用是否一致，并让提交前的复核覆盖入口时检查的项目条件。对照组保留无关程序、正常写操作及有效项目，避免仅靠全部拒绝通过测试。补充自动化断言、更新安装和只读约定，再派独立复审。

主线在此期间已合入 #228 和 #229。同步提交 [f3cf298a](https://github.com/SpecRune/SpecRune/commit/f3cf298abd0127176ecff638d07b5bb3c408d0fc) 保留四端安装约定和命令。上游新增 Pi 用例曾因查找旧的 `prompts/start.md` 而在 `plugins/pi/test/package.test.mjs:82` 失败。改为读取三个随包发布的带前缀模板，关联的 79 项 Node 测试通过。用旧 CLI 在临时用户目录安装一份 OpenCode 全局技能，重现 `core/internal/cli/lifecycle_test.go:130,192,217,244,736` 五次项目安装冲突。五个测试改用已有的隔离用户目录帮助函数，同一环境复跑五项均通过，保留产品的冲突检查。下轮核对同步结果及 F9 至 F12。

### Round 4 — 2026-12-29
Diff: 工作树相对 f3cf298a，72 个变更文件及任务材料。另核对同步提交的两个父提交 815736ca、c3908208。
Reviewer: specrune-check
Candidate: red
New: F13, F14
Verified: F9, F10, F11, F12

- F9 R4 verified: 已核查 `plugins/codex/test/install.test.mjs:2256,2296` 修前断言。复跑四项通过，项目、全局文件和原生插件模式使用可执行但不可读的指定 CLI 时清单与命令一致。加锁后失去执行权限时在写项目宿主前停止。另一个跳过 Goal 计划的路径记 F14。
- F10 R4 verified: 已核查 `npm/cli/test/launcher.test.mjs:119,125–137`。交互 npx 的帮助、状态与内部命令均未探测或安装 npm，12 个写调用对照按预期引导安装。
- F11 R4 verified: 已核查 `npm/stage.test.mjs:694` 及 `npm/cli/test/launcher.test.mjs:92`。实际导出的 npm 和原生 Hook 两组各 6 个命令通过。选定的带空格入口被识别，同名其他路径与帮助不触发拒绝。安装锁描述符传递测试通过。
- F12 R4 verified: 已核查 `core/internal/goalguard/isolation_test.go:582,708,713,729,740–746`。36 项跨进程隔离测试通过，包括 17 项项目条件变化用例。首次和再次登记、待发布标记、收尾、解除及恢复均核对启用和忽略条件。提交后失效保留未决回执，恢复确认原提交且不重放。

本轮只读。临时源码副本使用 Go 1.27.3、Node 24.24.0 和隔离用户目录。`goalguard` 包、CLI 和领域包定向检查通过，预装全局 OpenCode 的另组实验复现 F13。Node 两批分别通过 9 项和 155 项，3 项需 `WF_CODEX` 的真实 Codex 宿主测试按条件跳过。`git diff --check HEAD` 通过。核对合并后的根说明、Pi 与 OpenCode 说明、DSH 测试导入及 Pi 三个带前缀的命令模板，相关包测试通过。

主会话另在旧版全局目录复现 F13，确认两项必须修复。已同步主线的四端离线安装包各通过 5 项固定模型答复的真实前台流程，Go 竞态与独立进程复验通过。
Verdict: red

### Round 5 — 2026-12-29
Diff: 工作树相对 f3cf298a，73 个变更文件及未跟踪任务材料。二进制 diff 摘要 `d32a8789dd0f92a7f6f27342c1cf7620f5dab21e`。核对同步提交的两个父提交 815736ca、c3908208。
Reviewer: specrune-check
Candidate: red
New: F15, F16
Verified: F13, F14

- F13 R5 verified: 核对 `core/internal/specrune/lifecycle_test.go:219,233–234` 修前失败证据。隔离 HOME 中预装本轮 CLI 的全局 OpenCode 技能，重新初始化基线、旧全局归属冲突和 5 项 CLI 生命周期测试全部通过，预装的 35 个技能及清单文件内容摘要不变。原基线断言与产品范围冲突检查均保留。
- F14 R5 verified: 核对 `plugins/codex/test/install.test.mjs:2341,2372,2388` 修前失败证据。复跑 12 项新增用例和 3 项非法 JSON 兼容检查均通过。另在带空格的临时下游项目使用真实 CLI A、B，项目禁用时预览和正式重装均拒绝，`SubagentStart` 非数组时正式重装也拒绝，原 Hook、技能和两份清单保持不变。修复配置后重装成功，四个 Hook、技能和清单同步切换至 B，同一入口的独立 `goal install` 成功。选定程序本身被旧清单清理的另一路径记 F15。

本轮只读。启动钩子未提供编译上下文，已按明确派发路径读取任务和 `check.jsonl` 全部规格。临时源码副本使用 Go 1.27.3 和 Node 24.24.0。`goalguard`、`cli`、`specrune` 三包定向测试、`go vet`、`go fix -diff`、守卫目录 `gofmt -l` 及 `git diff --check HEAD` 通过，包含 36 项跨进程隔离用例。Node 分发、启动器及 Codex 测试 262 项通过，3 项真实 Codex 宿主测试因未设置 `WF_CODEX` 跳过。工作树未改动。

主会话的 `task pr`、竞态检测和六平台打包通过。指定真实 Codex 后 Node 740 项全过。用 npm 包重现 F15，直接路径、文件链接、目录链接、旧 Windows 文件名和 PATH 分别核对清单摘要匹配以及摘要已变的强制重装。十次预览均放行，正式安装均删除选定 CLI 并改写另外四个文件。独立 CLI 的对照迁移成功。F16 与 DSH 项目范围实际安装结果不符。两项一并修正。
Verdict: red

### Round 6 — 2026-12-29
Diff: 工作树相对 `f3cf298a`，73 个受跟踪变更和 9 个未跟踪任务制品，二进制 diff 摘要 `06968f56f8831b257a6a606a0193cc49dda60fd5`。核对同步提交的两个父提交 `815736ca`、`c3908208`。
Reviewer: specrune-check
Candidate: red
New: F17
Verified: F15, F16

- F15 R6 verified: 核对 `plugins/codex/test/install.test.mjs:2455` 的修前失败证据和 `install.mjs:747–769` 的安装前检查。新增 15 项回归通过。使用真实 `f3feba9f` 安装和当前 CLI，选中旧程序本身或其文件链接时，预览及正式安装均拒绝，程序、清单和 Hook 摘要不变。修改后强制重装也拒绝，选用独立 CLI 时正常迁移。后续卸载误删另记 F17。
- F16 R6 verified: `plugins/codex/README.md:151,158` 已区分 DSH 插件和技能的范围。Codex、Pi、OpenCode 矩阵逐字节一致。临时下游项目的 DSH 技能预览、安装及查询均返回 `scope=project`，查询确认 34 个受管文件，未创建用户级 `.dsh` 目录。

启动钩子未提供编译上下文，按明确派发路径读取账本、任务制品和 `check.jsonl` 全部十份规范。本轮只读，使用隔离 HOME 和临时源码副本。Go 1.27.3 当前源码构建、守卫包全部测试（含 36 项跨进程隔离）、CLI 与领域包定向测试、三包 `go vet`、`go fix -diff`、守卫目录 `gofmt -l`、规格门禁、`specs --check` 与 `git diff --check HEAD` 通过。Node 24.24.0 分发、启动器、共享 CLI 及 Codex 安装测试通过 277 项，3 项需 `WF_CODEX` 的真实宿主测试按分工跳过。未修改工作树、任务状态或用户安装。

主会话指定真实 Codex 后，`task pr` 的 755 项 Node 用例与全部 Go 检查通过。重新核对 11 个包，6 个平台程序与构建结果逐字节相同。另用临时安装包验证 F17，在程序自行更新、清单损坏或缺失、未登记等 12 组场景中，连续两次卸载后都误删了用户文件。
Verdict: red

#### 安装与卸载的复盘

F14 至 F17 显示只看一次命令的退出码不够。现在从同一个旧项目出发，核对升级、卸载、第二次卸载后文件和清单的变化。无归属证据时保留程序。旧清单明确登记且摘要相符时，由共用安装器负责清理。删除仅按文件名删除的第二条路径，同时保留正常清理的对照。

### Round 7 — 2026-12-29

Diff: 工作树相对 `f3cf298a`，73 个受跟踪变更和 9 个未跟踪任务制品，二进制 diff 摘要 `cdba77d7d3a47e8d730da1f549aaae9241de34bd`。核对同步提交的两个父提交 `815736ca`、`c3908208`。
Reviewer: specrune-check
Candidate: red
New: F18
Verified: F17

- F17 R7 verified: 核对 `plugins/codex/test/install.test.mjs:2537,2566,2583,2586` 的修前失败证据及 `plugins/codex/src/install.mjs:916–928,1095–1136`。按文件名兜底删除的路径已移除，13 项定向测试通过。另用 `f3feba9f` 旧安装器和当前 CLI 在 9 个带空格的临时项目复验。清单缺失、JSON 截断、未登记、正常卸载后放回用户文件、手改后直接卸载及两种升级后卸载均保留程序，无归属时再次强制卸载也保留。摘要匹配和合法登记后明确强制删除的对照均正常清理。可解析但旧程序登记缺少有效摘要的情形另记 F18。

启动钩子未提供编译上下文，按明确派发路径读取账本、任务制品和 `check.jsonl` 全部十份规范。本轮只读，使用隔离 HOME 和临时源码副本。Go 1.27.3 当前源码构建、守卫包全部测试（含 36 项跨进程隔离）、CLI 与领域包定向测试、单模块和入口检查、三包 `go vet`、`go fix -diff`、守卫目录 `gofmt -l`、规格门禁、`specs --check` 与 `git diff --check HEAD` 通过。Node 24.24.0 分发、启动器、共享 CLI 和 Codex 测试通过 289 项，3 项真实 Codex 宿主测试按分工跳过。Pi、OpenCode、DSH 包测试另通过 35 项。全仓门禁、竞态、六平台构建及真实宿主由主会话负责。临时副本已清理，工作树差异摘要未变。

主会话指定真实 Codex 后，`task pr` 的 Go、静态检查与 767 项 Node 用例全过。最终打包的四端固定答复补测首轮 19/20，OpenCode 在连续拒绝无效提议后，恢复时提示本地命令未成功。原包单端重跑 5/5，四端重跑 20/20。另以测试入口附加子进程记录，8 次串行、4 组双进程共 16 次通过，未定位首次失败原因。保留首测记录，未改产品验收或加自动重试。
Verdict: red

### Round 8 — 2026-12-29

Diff: 工作树相对 `f3cf298a`，73 个受跟踪变更和 9 个未跟踪任务制品，二进制 diff 摘要 `7583e724e20c0a562c96ab4204038b4d0be9a64b`。核对同步提交的两个父提交 `815736ca`、`c3908208`。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F18

- F18 R8 verified: 核对 `plugins/codex/test/install.test.mjs:2638` 的修前失败证据和 `plugins/codex/src/install.mjs:634–636,651–671,783–788` 的两次清单检查。第 2607–2666 行 26 项定向测试全过。另用 `f3feba9f` 旧安装器与当前源码构建的 `1.2.3`、`99.0.0` 两份 CLI，在 36 个带空格的临时 Git 项目交叉核对两种文件名的升级和卸载。20 组缺摘要、坏摘要、重复登记、路径别名或重复摘要字段的 `--force` 预览和正式操作均退出 1，提示核对清单，原程序、清单、Hook 和子代理逐字节不变。16 组对照中，摘要匹配和合法登记后明确强制清理均成功，未登记和手改未强制的程序经后续两次强制卸载仍保留，同目录用户文件不变。`.exe` 用例在 macOS 上模拟旧文件名。

启动钩子未提供编译上下文，按明确派发路径补读账本、任务制品和 `check.jsonl` 全部十份规范。本轮只读，使用隔离 HOME 和临时源码副本。Go 1.27.3 守卫包全部测试（含 36 项跨进程隔离）、CLI 和领域包定向测试、单模块和入口检查、三包 `go vet`、`go fix -diff`、守卫目录 `gofmt -l`、规格门禁、`specs --check` 与 `git diff --check HEAD` 通过。Node 24.24.0 分发、启动器、共享 CLI、Codex 及其他三端包测试共通过 350 项，3 项真实 Codex 测试按分工跳过。临时目录已清理，工作树差异摘要未变。

另独立核对上游 #230 `b342d14d` 和预合并树 `7c3f70b2`。相对本轮基线仅变更 README 标志、两份看板 HTML 及对应模板摘要，与本轮 73 个变更文件无交集。两份 HTML 的 SHA-256 均为 `b359c74451e8d28b118f206ced0165071ec7de6ae4981b9647270b34faffef29`，与新模板记录一致。该增量未改本轮验收规范或 Goal 行为。实际同步和合并后全量复验由主会话负责。

主会话核对 18 项问题均已独立复验。使用旧安装器生成的 40 组项目对照，32 组损坏登记此前会误删，修后预览与正式操作在写入前停止，其余 8 组合法登记仍按预期清理。指定真实 Codex 后，`task pr` 的 Go、静态检查和 793 项 Node 用例全部通过，零跳过。第八轮安装包四端固定答复补测首轮 19/20，这次 OpenCode 在原文正确的场景中报本地命令失败，原包原样整组复测 20/20。追加两种场景各 10 次、OpenCode 全组 4 次，共 40 项带诊断的用例通过。两次首测失败是否同因仍无法确认。

同步 #230 后，提交 `2d14deac` 的树与复审预检一致，各文件差异与本轮复审逐字节相同。重新执行构建、完整门禁、试装和四端检查，普通和带诊断的四端测试各通过 20/20。随后又在 `dabef4cf` 同步只改仓库首页的 #231，复核 11 份待打包目录与同步前逐文件一致。两次同步均未改变已复审的补丁。见[验收记录](verification.md)。
Verdict: green
