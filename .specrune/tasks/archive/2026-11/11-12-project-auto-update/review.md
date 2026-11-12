# Review ledger

## Findings

### F1 · blocker · core/internal/cli/autoupdate_windows.go:14-20

Evidence: `startDetachedAutoUpdate`（`core/internal/cli/autoupdate.go:547-569`）把升级进程起成 `hook-serve` 的子进程；Windows 侧只设了 `HideWindow` / `CREATE_NO_WINDOW`，没有让子进程脱离宿主的进程树。两个宿主在**每次成功往返**的 `finish` 里都会无条件杀整棵树：`plugins/opencode/src/plugin.ts:326-338` 与 `plugins/pi/src/extension.ts:377-389` 先 `stdin.end()`，紧接着 `killSpecrune(child, viaCmd)`；`.cmd` 分支（`plugins/opencode/src/plugin.ts:184-210`、`plugins/pi/src/extension.ts:273-300`）执行 `taskkill /pid <hook pid> /T /F`。

2026-11-12 在 Windows 上实测（临时目录，未改仓库）：临时项目写旧 `.version=0.9.3` + `.state/plugins/opencode.json=0.9.3`，PATH 放一个休眠 6 秒后写 marker 的 `specrune-opencode.cmd`；用 `cmd /d /s /c "specrune.exe hook-serve"` 送入 `session.context` 帧，读到响应后按插件同样方式 `taskkill /T /F`——安装器被杀死，marker 从未出现；去掉 taskkill 的对照组 marker 正常出现。此时状态文件已写入 `lastCheckedVersion: 9.9.9`、`result: "started"`，按设计同版本不再重试，于是插件升级在该配置下**永久停摆**，且用户只会看到「已启动」。

这直接违反设计「升级进程独立于 hook 生命周期（detached + unref）」（design.md:57）与验收标准 3：「宿主插件状态版本落后时自动调用对应安装器重装」。宿主的 `.opencode/plugins/specrune.ts` / `.pi/extensions/specrune/index.ts` 与源码逐字节一致，缺陷随项目安装落盘。

- R1 open: 需要在 Windows `.cmd` 路径上验证并修复；建议成功路径不再 `taskkill /T`（关 stdin 后让桥自行退出；只有超时才杀树），或让升级进程不成为 `hook-serve` 的可杀后代（独立 launcher），并补一条「桥收尾后升级进程仍存活」的 Windows 回归。
- R2 fixed: 两个宿主成功收尾改为 `settleBridgeProcess`；新增 Windows `autoupdate-kill` parity 场景（见 Round 2 表）。
- R3 reopened (blocker): 成功路径已验证（当前树 2/2；把 `killSpecrune` 临时恢复为无条件后同一场景 1/2，marker 不出现），但 **error 响应仍杀树**：`plugins/opencode/src/plugin.ts:396` / `plugins/pi/src/extension.ts:446` 的 `error` 帧走 `finish(ok:false)`，再由 `plugin.ts:364-365` / `extension.ts:415-416` 调 `killSpecrune`；`.cmd` 分支是 `taskkill /T /F`，会把同一轮刚 spawn 的升级进程一并杀掉。临时 harness（`C:\Users\jiasui\AppData\Local\Temp\opencode\au-error-test`，`.cmd` shim + 回 error + 派生 marker）当前树 0/1、两侧皆然；同一 harness 改走 node.exe（非 viaCmd）则 marker 1/1，定位为 `.cmd` 的树杀。`session.context` 的 error 可在触发后发生（如 `core/internal/cli/context.go:124-127` 的 `LoadConfig` 失败；`core/internal/cli/autoupdate.go:218-222` 把配置错误当 enabled），状态停在 `started`，同版本早退不再重试（`autoupdate.go:161-180`），与 F1 的永久停摆同形。另：`core/internal/cli/autoupdate_windows.go:14-20` 只设 `HideWindow` + `CREATE_NO_WINDOW`，并非真正 detached；`autoupdate-kill` 的 fake bridge 用 `detached: true` 的 Node 子进程，不能证明真实 Go spawn 在树杀下存活。
- R4 fixed: 两个宿主的 `finish` 在 **error 帧**上也走 `settleBridgeProcess`（`stdin.end()` 后 1s 宽限，只有 timeout / 管道异常才 `killSpecrune`）。新增 Windows `autoupdate-error` parity 场景：`.cmd` shim + error 帧 + 升级 marker，两侧各 2/2；把收尾临时改回无条件 `killSpecrune` 后两侧各 1/2（marker 不出现）。
- R5 verified: 当前树 error 帧两侧都走 `settleBridgeProcess`（`plugin.ts:366-367`、`extension.ts:417-418`）；Windows `autoupdate-error` 两侧各 2/2，把收尾改回无条件 `killSpecrune` 后两侧各 1/2（marker 不出现），证明回归能抓到旧行为。残余风险：timeout / dead-stream 仍按设计 `taskkill /T`，真实 Go spawn 在 Windows 没有 `Setsid` 等价语义，外部树杀仍会带走升级进程；判断见 Round 5 备注，不构成未关闭的 blocker。

### F2 · major · plugins/opencode/test/package.test.mjs:66-91

Evidence: 两个插件新增的「自动升级提示」测试（`plugins/opencode/test/package.test.mjs:66`、`plugins/pi/test/package.test.mjs:54`）都只是 `readFileSync(src)` + 正则/`indexOf` 源码文本断言，没有执行 `autoUpdateNotice`。因此以下行为全部无覆盖：提示是否真的被追加、`started/completed/failed/skipped/disabled` 的分支、`SPECRUNE_AUTO_UPDATE=0` 是否真的关闭提示、子代理是否真的不提示、读坏 JSON 是否静默。项目规格 `.specrune/spec/backend/testing-guidelines.md:123-133` 明确要求「断言点选行为，不选存在性」，并点名跨语言宿主代码用子进程真跑，入口是 `core/internal/cli/bridge_parity_e2e_test.go` + `core/internal/cli/testdata/e2e/bridge_parity.mjs`；`implement.md:17` 也要求「插件测试（提示文案、SPECRUNE_AUTO_UPDATE=0）」。当前测试只能证明「字符串还在源码里」，缺一整行调用点仍会全绿。

- R1 open: 把提示构造抽成可单测的纯函数，或给 parity/e2e harness 加 auto-update 场景：写临时状态文件，断言易变段消息内容、结果分支、`=0` 与子会话不出现。仅改断言的修复无效，必须真跑一次 `autoUpdateNotice`。
- R2 fixed: 删除 `plugins/*/test/package.test.mjs` 的源码文本断言（当前文件与 HEAD 相同），并在 `bridge_parity.mjs` 新增 `autoupdate` 场景真跑两侧 `autoUpdateNotice`（见 Round 2 表）。
- R3 verified: `TestInjectionBridgeParityE2E` 全量 14 passed；`pi/autoupdate` 与 `oc/autoupdate` 各 10/10；Node package/install 测试 35 + 42 passed。started/completed/failed/skipped/disabled、`SPECRUNE_AUTO_UPDATE=0`、子代理、坏 JSON、白名单均有真实断言；但 completed 用例的断言过弱（见 F10）。

### F3 · minor · core/internal/cli/hookserve.go:56-61

Evidence: `maybeTriggerAutoUpdate` 在 `serveHookRequest` 之前同步执行（hookserve.go:56-61），而预算计时从 `serveHookRequest` 内部的 `start := time.Now()`（hookserve.go:168-179）才开始；检测阶段读 `.version`、扫描 `.state/plugins/*.json`、解析 config、读状态文件的时间不计入 800ms 判定，慢盘/网络盘上响应可能被拖长却不会被归类为超时。另外 PRD 决策写「每项目每 CLI 版本只检测一次」（prd.md:27），实现只在触发后去重，每次 `session.context` 仍会重新扫描（autoupdate.go:150-154）；design.md:61 声称「成本在注入预算内」，当前没有测量或上限。

- R1 open: 将检测纳入预算采样（或先读状态尽早短路），并把每轮固定读盘成本写进设计/测试；若「只检测一次」是硬要求，用它作为早退条件。
- R2 fixed: 先读状态；同版本 completed / failed / skipped 直接返回，disabled 仍读开关，started 保留 reconcile（见 Round 2 表）。
- R3 verified: `TestAutoUpdateEarlyReturnSkipsScan`、`TestAutoUpdateMarksCompletedWhenVersionsAlign`、`TestAutoUpdateRunsOncePerCLIVersion` 均通过；terminal 早退不扫插件目录，started 在版本对齐时补 completed，同版本不重复 spawn。首次检测仍在 `serveHookRequest` 之前、预算采样未变（R1 的「或先读状态尽早短路」分支），属残余 minor，未阻塞。

### F4 · minor · core/internal/cli/autoupdate.go:322-335

Evidence: `writeAutoUpdateLog` 在 spawn 之前调用（autoupdate.go:322）；spawn 失败只追加到 `state.Skipped` 并写最终状态（:326-335），不再写日志。更新后的规格 `.specrune/spec/cli-commands.md:244` 写「日志……含本次命令与跳过原因」，design.md:65 也写「失败只写状态与日志」。排障时日志会显示「即将执行」但没有失败原因。

- R1 open: 在 spawn 循环结束后补写失败项到日志（或把日志写入挪到结果确定之后）。
- R2 fixed: spawn 循环收集失败项，由 `appendAutoUpdateSkippedLog` 补写命令与原因（见 Round 2 表）。
- R3 verified: `TestAutoUpdateSpawnFailureIsLogged` 通过，日志包含 `specrune update --yes`、`specrune-opencode install` 与 `spawn denied`。

### F5 · minor · plugins/pi/src/extension.ts:1357-1398

Evidence: `autoUpdateNotice` 在返回前就写 `autoUpdateNoticeSeen.set(root, fingerprint)`（:1398）；调用方只有 `volatile !== null || breadcrumb !== null` 时才把提示并入消息（:1660-1664）。当桥不可用的一轮（两者都为 null）提示被计算并标记已读、却没有送达；若状态仍是 `started`，这一条提示永久丢失（OpenCode 侧在 `ev.messages` 存在时会无条件并入，不受影响）。`session_shutdown` 也没有清理这个 map（与 `stableCache` / `lastTurn` 不同）。

- R1 open: 把 `autoUpdateNotice` 移到实际投递分支内，或只在消息真正追加后标记已见。
- R2 fixed: 计算阶段不写 seen；OpenCode 在 `ev.messages.push` 后标记，Pi 只在桥可用分支读取并在消息真正追加后标记，`session_shutdown` 清理（见 Round 2 表）。
- R3 verified: 代码路径符合修复；但 parity 的 `autoupdate` 场景始终有可用桥，未覆盖「桥不可用轮次不标记 seen、下一轮恢复后送达」的回归（见 F13）。

### F6 · minor · core/internal/cli/autoupdate.go:451-477

Evidence: 过期锁接管是 check-then-remove-then-create：两个进程同时看到旧锁过期时，A 删除并新建，B 再把 A 的新锁删掉并新建；随后两边都可能通过锁后的状态重读（:186-190），并发触发同一版本升级。`release` 也无条件 `os.Remove`（:495-499），A 可能删掉 B 的锁。需求明确以「锁 + 原子状态防并发」（R5），这条窗口虽然罕见但确实存在。

- R1 open: 接管用 rename 到进程唯一名后比对内容/时间，或在 O_EXCL 成功后校验锁内容仍属于自己；release 只删除内容匹配的锁。
- R2 fixed: 锁文件增加随机 `token`，release 校验 token；过期锁接管用 `<lock>.takeover` O_EXCL 令牌串行化，删除后重新竞争主锁（见 Round 2 表）。
- R3 verified: `TestAutoUpdateReleaseOnlyRemovesOwnLock` 与 `TestAutoUpdateConcurrentTakeoverOnlyOneWins`（8 并发仅 1 个成功）均通过；takeover 串行化成立。release 仍是 read-then-remove，理论上「锁过期 + 接管恰好发生在 read 与 remove 之间」有 TOCTOU，属 nit，未阻塞。

### F7 · minor · plugins/opencode/src/plugin.ts:678-685

Evidence: 插件把项目本地 `.specrune/.state/auto-update.json` 里 `skipped[].command` 只做类型检查就原样拼进模型可见的易变段（Pi 侧同构，`plugins/pi/src/extension.ts:1385-1392`），无长度上限、无 `specrune-` 前缀校验。`.state/` 按约定是机器本地（gitignored），但文件可被提交/篡改；一条构造的状态文件即可向上下文注入任意文本或超长行。仓库文件本来就会注入，这不构成新的信任边界，但属于可低成本收紧的加固点。

- R1 open: 限制每条命令长度，并且只渲染以 `specrune-` 开头的条目或 Go 侧预生成的白名单命令。
- R2 fixed: 两侧同构 `autoUpdateManualCommands` 白名单：只接受两条精确命令形状、≤300 字符、无控制字符、最多 4 条并去重（见 Round 2 表）。
- R3 verified: parity 断言 `rm -rf /`、伪装追加文本与 400 字符命令不进入易变段，合法的 `specrune-opencode install --scope project --dir ...` 保留；两侧一致。

### F8 · minor · .specrune/spec/cli-contract.md:40

Evidence: 新环境变量行写作 `core/internal/cli/autoupdate.go`，同表相邻行使用相对 core 的 `internal/...` 写法（如 `internal/specrune/paths.go`），路径基准不一致。实现与登记本身正确（`env_contract_test.go` 的 `SPECRUNE_AUTO_UPDATE: propagate` 与两个 TS 读取点一致）。

- R1 open: 改为 `internal/cli/autoupdate.go`，与表内约定一致。
- R2 fixed: `.specrune/spec/cli-contract.md:40` 已改为 `internal/cli/autoupdate.go`（见 Round 2 表）。
- R3 verified: 同表相邻行均为相对 core 的 `internal/...` 写法；`internal/cli/env_contract_test.go` 的 `SPECRUNE_AUTO_UPDATE: propagate` 断言通过。

### F9 · minor · plugins/opencode/src/plugin.ts:673

Evidence: `result === "skipped"` 的提示固定写成「未找到可用的安装器」，但 Go 侧的 `skipped` 还覆盖项目命令 `os.Executable()` 失败（autoupdate.go:268-282）与 spawn 失败（:328-335），这些都不是「安装器缺失」。Pi 侧同构（`plugins/pi/src/extension.ts:1380`）。用户会被引向错误的手工命令。

- R1 open: 按 `skipped[].reason`/`adapter` 生成原因，或改成中性的「自动升级未执行，详见日志」。
- R2 fixed: skipped 文案改为中性的「自动升级未执行（CLI …），原因与命令详见 .specrune/.state/auto-update.log。」（见 Round 2 表）。
- R3 verified: parity 断言新文案出现且旧「未找到可用的安装器」不出现；两侧一致。

### F10 · major · plugins/opencode/src/plugin.ts:712-713 / plugins/pi/src/extension.ts:1400-1401

Evidence: R4（`prd.md:35`）要求插件在下一轮易变段提示「结果与『重启宿主后插件生效』」；`design.md:71` 也写「插件文件更新后需重启宿主才加载；状态与下一轮易变段必须明确提示」。`buildAutoUpdateNotice` 的 `completed` 分支只写「自动升级已完成（CLI x）。」，不检查 `state.plugins`，也不提重启；`started` 分支的重启提醒只在 `plugins.length > 0` 时出现。`reconcileAutoUpdateState` 会把 `started` 补成 `completed` 并保留 `Plugins`（`core/internal/cli/autoupdate.go:383-394`），所以插件升级完成后的下一轮/下一会话只看到「已完成」，没有重启提醒。parity 的 completed 用例（`core/internal/cli/testdata/e2e/bridge_parity.mjs:397-400`）连 `plugins` 都没写、只断言「自动升级已完成」，删掉重启提示也不会红。

- R3 open: 在 `completed` 分支且 `plugins` 非空时补「宿主插件更新后需重启宿主生效」；parity 的 completed 用例带 `plugins` 并断言重启文案。两侧同构。
- R4 fixed: 两侧新增 `autoUpdatePluginProgress`，按 `plugins[].status === "started"` 区分「真正启动过插件」与 `skipped/failed` 条目；`completed` 且有启动过的插件时追加「宿主插件更新后需重启宿主生效」。parity 的 completed 用例写入 `plugins: [{ adapter: "opencode", status: "started" }]` 并断言重启文案；删掉该文案后两侧各 17/18（completed 用例红）。
- R5 verified: parity 的 completed 用例带 `plugins: [{ adapter: "opencode", status: "started" }]` 并断言「重启宿主」；当前树两侧 `autoupdate` 18/18，删掉 completed 重启文案后两侧各 17/18（completed 用例红）。

### F11 · minor · plugins/opencode/src/plugin.ts:707-711 / plugins/pi/src/extension.ts:1395-1399

Evidence: `started` 分支只用 `Array.isArray(state.plugins) && state.plugins.length > 0` 判断是否说「项目骨架与宿主插件将在后台更新」。但 `runAutoUpdate` 的 `Plugins` 同时包含安装器缺失的 `status: "skipped"` 条目（`core/internal/cli/autoupdate.go:308-334`）；只要项目 update 命令启动，`Result` 就是 `started`（`:339-341`，最终结果 `:368-375`），此时 notice 仍宣称宿主插件会更新，实际只有手工命令追加在末尾。parity 的 started 用例用 `plugins: [{ adapter: "opencode" }]`，未覆盖 skipped 混合状态。

- R3 open: 按 `plugins[].status` 生成 started 文案（有 skipped 时改为「部分宿主插件需手动处理」或只宣称项目骨架），并补混合状态断言。
- R4 fixed: 两侧 `started` 文案改为按 `plugins.started / pending` 分支：有启动过的插件且无待处理项 → 「项目骨架与宿主插件将在后台更新」；混合 → 「项目骨架与部分宿主插件将在后台更新；其余宿主插件需手动处理」；插件全部 `skipped` → 只宣称「项目骨架将在后台更新」。parity 新增混合与全跳过两组断言；把判断退回 `plugins.length > 0` 后两侧各 17/18（全跳过用例红）。
- R5 verified: 当前树 `started` 按 `plugins.started / pending` 分支，parity 的混合与全跳过两组断言都过；把 `started` 分支退回「恒真」后两侧各 17/18（全跳过用例红）。stated defect（把 skipped 插件说成会更新）已关闭；plugin-only 状态下的项目骨架措辞另见 F14。

### F12 · nit · .specrune/spec/architecture.md:70

Evidence: 新契约把升级子进程描述为 `detached spawn`（`.specrune/spec/cli-commands.md:220`、`design.md:57`），但 `architecture.md:70` 仍写「父子同生共死，不做 detached：子进程绑宿主生命周期，宿主退出即随之退出」，并以 2026-09-25 detached 递归事故作为结构性收益。升级子进程是 `hook-serve` 的后代，Unix 侧 `Setsid`，属于该句未收窄的例外；spec 未同步。`architecture.md` 不在本任务 `check.jsonl` 内，按审查准则记为 nit，不阻塞本轮。

- R3 open: 在 `architecture.md` 的进程形态小节补一句「唯一例外：自动升级子进程 detached + `SPECRUNE_AUTO_UPDATE=0` 递归闸门」；由主会话决定是否走 `specrune-update-spec`。
- R4 fixed: `.specrune/spec/architecture.md` 的「父子同生共死，不做 detached」收窄为「注入桥父子同生共死」，并补「唯一例外是自动升级子进程（`hook-serve` detached spawn，Unix `Setsid`，自带 `SPECRUNE_AUTO_UPDATE=0` 递归闸门）」；指回 req:cli-commands#auto-update-contract。
- R5 verified: `.specrune/spec/architecture.md:70-75` 已把「父子同生共死」收窄为注入桥，并补自动升级子进程例外、`Setsid` 与 `SPECRUNE_AUTO_UPDATE=0` 闸门；指回 `req:cli-commands#auto-update-contract`。Windows 侧仍非真正 detached，但已在 `autoupdate_windows.go:15-17` 写明靠宿主收尾，不阻塞。

### F13 · minor · plugins/pi/src/extension.ts:1719-1733

Evidence: F5 的修复把提示计算移进「桥可用」分支、并在消息真正追加后标记 seen，代码行为正确；但 parity 的 `autoupdate` 场景始终有可用桥，没有覆盖「第一轮 `fetchContext`/`fetchBreadcrumb` 都失败（volatile/breadcrumb 均 null）→ 不标记 seen → 下一轮桥恢复后提示才送达」。F5 本身是 minor，但测试准则要求 bug fix 有回归；当前测试无法防止这个修复被回退。

- R3 open: 在 parity 的 `autoupdate` 场景加一轮 hang/失败计划，断言第一轮不出现提示、第二轮出现且只出现一次；OpenCode 侧可按同样方式覆盖。
- R4 fixed: `bridge_parity.mjs` 的假桥支持 `dead` 与按次 `{ mode: "ok", text }`；新增三段轮次——第一轮桥不可用（Pi 为 volatile/breadcrumb 均 null，OC 为无 `messages` 投递面）、第二轮恢复送达、第三轮换易变段文本后不再重复。删掉 `markAutoUpdateNoticeSeen` 调用后两侧各 17/18（第三轮重复用例红）。OC 的差异写在场景注释里：它的投递面是 `ev.messages`，不是桥返回值。
- R5 verified: 当前树 parity 的 `autoupdate` 场景真跑三段轮次：第一轮桥不可用（Pi 的 volatile/breadcrumb 均 null，OC 无 `messages` 投递面）不送达，第二轮恢复送达，第三轮换易变段文本后不重复；基线两侧 18/18，删掉 `markAutoUpdateNoticeSeen` 后两侧各 17/18（第三轮重复用例红）。

### F14 · minor · plugins/opencode/src/plugin.ts:725-733 / plugins/pi/src/extension.ts:1415-1423

Evidence: `result === "started"` 时，只要 `plugins[].status === "started"` 就宣称「项目骨架与宿主插件将在后台更新」；但 Go 侧只在 `projectOutdated` 时才 spawn `specrune update --yes`。当项目 `.version` 已对齐、只有插件状态落后时，`runAutoUpdate` 的命令列表只有安装器，`state.Result` 仍是 `started`（`core/internal/cli/autoupdate.go:291-341`），notice 却把项目骨架也算进「将在后台更新」。临时 harness（`C:\Users\jiasui\AppData\Local\Temp\opencode\r4-harness.mjs`，未改仓库）写入 `{lastCheckedVersion:"9.9.9", projectBefore:"9.9.9", result:"started", plugins:[{adapter:"opencode",status:"started"}]}`，两侧注入文本均为「项目骨架与宿主插件将在后台更新」。这是 F11 同类的可见性准确性问题，不改变升级动作；parity 没有 plugin-only 用例。

- R5 deferred: 本轮只读审查，不改产品代码/测试；属 wording-only 的次要路径。建议后续任务让 started 文案区分项目是否真的启动（Go 状态补 project 状态字段，或插件读 `projectBefore` 与 `lastCheckedVersion`），并补 plugin-only 的 parity 断言；主会话若本轮闭环，可由 implement 修。

## Rounds

### Round 1 — 2026-11-12

Diff: working tree vs HEAD（含未跟踪的 `core/internal/cli/autoupdate*.go`）
Reviewer: specrune-check
Candidate: red
Verdict: red — F1-F9 全部进入 Round 2 修复
New: F1, F2, F3, F4, F5, F6, F7, F8, F9
Verified: none
Notes: 本轮只读审查，未修改产品代码、测试或规格；唯一写入是本账本。验证命令：`cd core && go test ./internal/cli/ ./internal/specrune/ -count=1`（1843 passed）、`task lint`（go fix/golangci-lint 0 issues）、`cd plugins/opencode && node --test ...`（36 passed）、`cd plugins/pi && node --test ...`（43 passed）。范围核对：`lifecycle.go`、`cli.go`、`doctor.go` 无改动，未新增 CLI 命令；`.opencode/plugins/specrune.ts` 与 `.pi/extensions/specrune/index.ts` 和 src 副本逐字节一致。F1 的 Windows 结论来自临时目录实验（`C:\Users\jiasui\AppData\Local\Temp\opencode\au-kill-test`），未触碰仓库文件。未跟踪的 `docs/brand/*` 与本任务无关，未审查。

### Round 2 — 2026-11-12

Diff: working tree vs HEAD（Round 1 实现 + 本轮 F1-F9 修复）
Reviewer: specrune-implement（修复与自检；正式复核待 specrune-check）
Candidate: red → 待复核
Verdict: red — Round 3 复核对 F1 重新打开（error 分支仍杀树）；F2-F9 已关闭
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9

| Finding | Status | 修法 |
|---|---|---|
| F1 | closed | 两个宿主的成功收尾改为 `settleBridgeProcess`：`stdin.end()` 后给桥 1s 自行退出，只有超时/异常才 `killSpecrune`（`taskkill /T /F`）。新增 Windows 专属 parity 场景 `autoupdate-kill`：经 `.cmd` shim 拉起假桥（`viaCmd` 分支），桥派生一个 detached「升级进程」写 marker；断言桥成功返回后 marker 仍出现。旧逻辑会在收尾时杀掉它。狗食副本同步。 |
| F2 | closed | 删除 `plugins/*/test/package.test.mjs` 里的源码文本断言；在 `bridge_parity.mjs` 新增 `autoupdate` 场景，用假宿主真跑两侧 `injectContext` / `before_agent_start`，实际执行 `autoUpdateNotice` 与易变段投递，覆盖 started / completed / failed / skipped / disabled、`SPECRUNE_AUTO_UPDATE=0`、子代理不提示、坏 JSON 静默、命令白名单（两侧各 10 条断言）。 |
| F3 | closed | `maybeTriggerAutoUpdate` 先读状态：同版本 completed / failed / skipped 直接返回，不扫 `.version`、插件目录与配置；`disabled` 仍读开关，关闭时也早退，重新打开后可再次检测；`started` 是唯一例外（下一次检测补 completed）。新增 `scanOutdatedAutoUpdatePlugins` 测试接缝，`TestAutoUpdateEarlyReturnSkipsScan` 断言终态与关闭态下扫描函数未被调用。 |
| F4 | closed | spawn 循环收集失败项，循环结束后由 `appendAutoUpdateSkippedLog` 把「命令 + 原因」补写进日志；`TestAutoUpdateSpawnFailureIsLogged` 断言日志含 `specrune update --yes`、安装器命令与 `spawn denied`。 |
| F5 | closed | 提示构造不再在返回前写 `seen`：OpenCode 在 `ev.messages.push` 之后标记；Pi 只在桥可用的投递分支内读取提示，并在消息真正追加后标记；`session_shutdown` 清理 `autoUpdateNoticeSeen`。 |
| F6 | closed | 锁文件增加随机 `token`；release 只删除 token 匹配的锁。过期锁接管改为 `<lock>.takeover` 这个独立 O_EXCL 令牌串行化「重新判定 + 删除」，删除后重新竞争主锁。新增 `TestAutoUpdateReleaseOnlyRemovesOwnLock` 与 `TestAutoUpdateConcurrentTakeoverOnlyOneWins`（8 并发仅 1 个成功）。 |
| F7 | closed | OpenCode / Pi 同构增加 `autoUpdateManualCommands`：命令只接受 Go 侧生成的两条精确形状 `specrune update --yes` 或 `specrune-<adapter> install --scope project --dir <root>`、长度 ≤ 300、无控制字符、最多 4 条并去重；parity 场景断言非白名单 `rm -rf /`、伪装成 `specrune-...` 的追加文本与 400 字符命令都不进入易变段。 |
| F8 | closed | `.specrune/spec/cli-contract.md:40` 的读取点改为 `internal/cli/autoupdate.go`，与同表相对 core 的写法一致。 |
| F9 | closed | `skipped` 文案改为中性的「自动升级未执行（CLI …），原因与命令详见 .specrune/.state/auto-update.log。」，不再误报「未找到可用的安装器」；parity 场景断言旧文案不出现。 |

验证命令与结果：

- `cd core && go test ./internal/cli/ -run 'TestAutoUpdate|TestHookServeAutoUpdate' -count=1` → 23 passed
- `cd core && go test ./internal/cli/ -run 'TestInjectionBridgeParityE2E|TestAutoUpdate|TestHookServeAutoUpdate' -count=1` → 37 passed（含 pi/oc 的 `autoupdate` 10/10 与 `autoupdate-kill` 2/2）
- `cd core && go test ./internal/cli/ -count=1` → 861 passed
- `task test` → 全部包通过（最终树：`internal/cli` 211.5s；`internal/specrune` 75.7s）
- `task lint` → `go fix -diff` 无输出、`golangci-lint run` 0 issues
- `node --test plugins/opencode/test/package.test.mjs plugins/opencode/test/install.test.mjs plugins/pi/test/package.test.mjs plugins/pi/test/install.test.mjs` → 77 passed
- 狗食副本：`.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts` 与各自 `src` 逐字节一致（FileHash 相等）
- 范围核对：`lifecycle.go`、`cli.go`、`doctor.go` 无改动；未新增 CLI 命令；`hook-serve` 响应路径未改

R2 备注：F2 的负例（「调用点缺一行仍全绿」）现在由 parity 场景真跑覆盖——删掉 `autoUpdateNotice` 调用或易变段并入，对应用例立刻红在该侧。F1 的回归只在 Windows 跑（`.cmd` 分支仅在 win32 有意义），非 Windows 跳过该用例而不是伪造通过。

### Round 3 — 2026-11-13

Diff: working tree vs HEAD（Round 2 修复后的最终树；未修改产品代码、测试或规格，唯一写入是本账本）
Reviewer: specrune-check
Candidate: red
Verdict: red — F1/F10 在 Round 4 修复；F11-F13 已关闭
New: F10, F11, F12, F13
Verified: F2, F3, F4, F5, F6, F7, F8, F9
Reopened: F1

Notes:

- 验证命令：`cd core && go test ./internal/cli/ -run 'TestAutoUpdate|TestHookServeAutoUpdate' -count=1` → 23 passed；`go test ./internal/cli/ -run TestInjectionBridgeParityE2E -count=1` → 14 passed；`go test ./internal/cli/ -count=1` → 861 passed；`task lint` → `go fix -diff` 无输出、`golangci-lint` 0 issues；`node --test plugins/opencode/test/package.test.mjs plugins/opencode/test/install.test.mjs` → 35 passed；同一命令在 `plugins/pi` → 42 passed。
- F1 成功路径：`autoupdate-kill` 在当前树 pi/oc 各 2/2；把临时副本改回无条件 `killSpecrune` 后同一场景各 1/2（marker 不出现），证明该回归能抓到旧行为。临时副本在 `C:\Users\jiasui\AppData\Local\Temp\opencode\au-error-test\old-src`，未触碰仓库。
- F1 error 路径：临时 harness（`...\au-error-test\harness.mjs`，同一 parity 骨架 + `.cmd` shim + 回 error 帧 + 派生 marker）当前树 pi/oc 各 0/1（marker 不出现）；同一 bridge 改走 `node.exe`（非 viaCmd）时各 1/1（marker 存活），说明是 `.cmd` 分支的 `taskkill /T /F` 杀掉了升级后代。该场景不在仓库测试里，建议下一轮补 `autoupdate-error` 回归。
- F1 真实 Windows spawn：`autoupdate_windows.go:14-20` 仅 `HideWindow` + `CREATE_NO_WINDOW`，不是 `DETACHED_PROCESS`/`CREATE_BREAKAWAY_FROM_JOB`；`autoupdate-kill` 的 fake bridge 用 `detached: true` 的 Node 子进程，比真实 Go spawn 更 detached。成功路径不受影响（host 不杀树），但 timeout/error/外部树杀仍会带走真实升级进程，设计上的「detached + unref」在 Windows 只部分成立。
- F2：`autoupdate` 两侧各 10/10，实际执行了 `autoUpdateNotice` 与易变段投递；`package.test.mjs` 已无源码文本断言（与 HEAD 相同）。completed 用例的断言过弱，见 F10。
- F3：早退与 started reconcile 的测试均通过；首次检测仍在 `serveHookRequest` 前，不进入 800ms 采样，这是 R1「或先读状态尽早短路」分支的残余 minor。
- F5：代码路径正确（真正投递后才 mark，Pi 只在桥可用分支读取）；缺 bridge-down 回归，见 F13。
- F6：token/takeover 测试通过；release 的 read-then-remove 在 TTL 过期+接管理论窗口仍有 TOCTOU（nit），正常路径只删 token 匹配的锁。
- 范围核对：`git diff --name-only HEAD` 不含 `core/internal/cli/lifecycle.go`、`cli.go`、`doctor.go`；`cli.go` 未变，未新增 CLI 命令；`.opencode/plugins/specrune.ts` 与 `plugins/opencode/src/plugin.ts` SHA256 相同，Pi 狗食副本同样相同。
- 规格漂移：`architecture.md:70` 的「不做 detached」与新 `cli-commands.md:220`/`design.md:57` 的 detached 升级子进程未同步，见 F12（nit，主会话决定是否更新规格）。
- 本轮只读审查；临时实验均在 `C:\Users\jiasui\AppData\Local\Temp\opencode\` 下，未修改仓库产品代码/测试/规格。唯一仓库写入是本账本。

### Round 4 — 2026-11-13

Diff: working tree vs HEAD（Round 3 修复后的最终树；本轮修改插件源码与狗食副本、parity harness、Go parity 用例、`architecture.md` 与 `autoupdate_windows.go` 注释）
Reviewer: specrune-implement（修复与自检；正式复核待 specrune-check）
Candidate: red → 待复核
Verdict: red — 待 Round 5 复核；F1/F10-F13 修复已提交审查
New: none
Verified: F1, F10, F11, F12, F13

| Finding | Status | 修法 |
|---|---|---|
| F1 | closed | 两个宿主的 `finish` 对 **error 帧**也走 `settleBridgeProcess`：`stdin.end()` 后给桥 1s 自行退出，只有 `timeout` / `dead`（管道异常）才 `killSpecrune`。新增 Windows `autoupdate-error` parity 场景：`.cmd` shim + error 帧 + 升级 marker，两侧各 2/2；把收尾临时改回无条件 `killSpecrune` 后两侧各 1/2（marker 不出现）。`autoupdate_windows.go` 注释明确 Windows 无 `Setsid` 等价语义，升级进程存活靠宿主收尾而不是 detached 标志。 |
| F10 | closed | 两侧新增 `autoUpdatePluginProgress`（按 `plugins[].status === "started"` 计数）；`completed` 且本次启动过插件时追加「宿主插件更新后需重启宿主生效」。parity 的 completed 用例写入 `plugins: [{ adapter: "opencode", status: "started" }]` 并断言重启文案；删掉该文案后两侧各 17/18（completed 用例红）。 |
| F11 | closed | `started` 文案按 `plugins.started / pending` 分支：有启动插件且无待处理 → 项目骨架与宿主插件；混合 → 部分宿主插件 + 其余需手动处理；插件全部 `skipped` → 只宣称项目骨架。parity 新增混合与全跳过断言；把判断退回 `plugins.length > 0` 后两侧各 17/18（全跳过用例红）。 |
| F12 | closed | `.specrune/spec/architecture.md` 的「父子同生共死，不做 detached」收窄为「注入桥父子同生共死」，并补唯一例外：自动升级子进程由 `hook-serve` detached spawn（Unix `Setsid`），自带 `SPECRUNE_AUTO_UPDATE=0` 递归闸门，指回 req:cli-commands#auto-update-contract。 |
| F13 | closed | `bridge_parity.mjs` 的假桥支持 `dead` 与按次 `{ mode: "ok", text }`；`autoupdate` 新增三段轮次：第一轮桥不可用（Pi 为 volatile/breadcrumb 均 null，OC 为无 `messages` 投递面）不送达、第二轮恢复送达、第三轮换易变段文本后不再重复。删掉 `markAutoUpdateNoticeSeen` 调用后两侧各 17/18（第三轮重复用例红）。OC 的差异写在场景注释里：它的投递面是 `ev.messages`，不是桥返回值。 |

验证命令与结果：

- `cd core && go test ./internal/cli/ -run 'TestAutoUpdate|TestHookServeAutoUpdate' -count=1` → 23 passed
- `cd core && go test ./internal/cli/ -run TestInjectionBridgeParityE2E -count=1` → 16 passed
- `cd core && go test ./internal/cli/ -run 'TestInjectionBridgeParityE2E/(pi|oc)/(autoupdate|autoupdate-error|autoupdate-kill)' -count=1` → 7 passed
- `task test` → 全部包通过（`internal/cli` 223.619s；`internal/specrune` 77.581s）
- `task lint` → `go fix -diff` 无输出、`golangci-lint` 0 issues
- `task plugins:test` → exit 0（末包 47 passed；opencode 35、pi 42）
- `node --test plugins/opencode/test/package.test.mjs plugins/opencode/test/install.test.mjs` → 35 passed；`plugins/pi` 同一命令 → 42 passed
- 直接跑 harness：`autoupdate` pi/oc 各 18/18；`autoupdate-error` pi/oc 各 2/2；`autoupdate-kill` 由 Go parity 覆盖
- 变异验证（临时副本，未触碰仓库）：F1 改回无条件 `killSpecrune` → `autoupdate-error` 两侧 1/2；F10 删 completed 重启文案 → 两侧 17/18；F11 退回 `plugins.length > 0` → 两侧 17/18；F13 删 `markAutoUpdateNoticeSeen` → 两侧 17/18
- 狗食副本：`.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts` 与各自 `src` 的 SHA256 相等
- 范围核对：`git diff --name-only HEAD` 不含 `core/internal/cli/lifecycle.go`、`cli.go`、`doctor.go`；未新增 CLI 命令；`hook-serve` 响应路径未改

R4 备注：F1 的选择是 R3 给出的两个方案之一（error 也 settle），不是给 Windows spawn 加 `DETACHED_PROCESS`/`CREATE_BREAKAWAY_FROM_JOB`。`taskkill /T` 按父 PID 找进程，加这两个标志也不会让升级进程逃出树杀；因此 `autoupdate-error` 证明的是宿主收尾行为，真实 Go spawn 在外部树杀下的存活仍不在本回归覆盖内。`timeout` 分支按设计仍立即杀树。

### Round 5 — 2026-11-13

Diff: working tree vs HEAD（Round 4 修复后的最终树；本轮只读审查，未修改产品代码/测试/规格，唯一写入是本账本）
Reviewer: specrune-check
Candidate: green
Verdict: green — F1/F10-F13 已验证关闭；F14 minor deferred，无 blocker/major
New: F14
Verified: F1, F10, F11, F12, F13

Notes:

- 验证命令：`cd core && go test ./internal/cli/ -run 'TestAutoUpdate|TestHookServeAutoUpdate' -count=1` → 23 passed；`go test ./internal/cli/ -run 'TestInjectionBridgeParityE2E/(pi|oc)/(autoupdate|autoupdate-error|autoupdate-kill)' -count=1` → 7 passed（含两侧 `autoupdate-error`、`autoupdate-kill` 各 2/2）；`go test ./internal/cli/ -count=1` → 863 passed；`task lint` → `go fix -diff` 无输出、`golangci-lint` 0 issues；`node --test plugins/opencode/test/package.test.mjs plugins/opencode/test/install.test.mjs` → 35 passed，`plugins/pi` 同一命令 → 42 passed。
- F1：error 帧两侧都走 `settleBridgeProcess`（`plugin.ts:366-367`、`extension.ts:417-418`）；Windows `autoupdate-error` 两侧各 2/2。独立变异（临时副本，未触仓库）把 error 改回无条件 `killSpecrune` 后两侧各 1/2（marker 不出现），证明回归能抓到旧行为。**残余风险判断**：timeout / dead-stream 仍按设计 `taskkill /T`，真实 Go spawn 在 Windows 没有 `Setsid` 等价语义，外部树杀仍可能带走升级进程并让状态停在 `started`。这**不构成未关闭的 blocker**：本轮修掉的是每轮成功/error 都杀树的常态路径；timeout/dead 是桥已经降级的异常路径，AC4 明确接受「超时降级、同版本不重试」，且 Windows 上加 `DETACHED_PROCESS`/`CREATE_BREAKAWAY_FROM_JOB` 也逃不出按父 PID 的 `taskkill /T`，真正修复需要独立 launcher 或可重试的 `started`，属后续加固而非本任务回归。
- F10：parity 的 completed 用例带 `plugins: [{ adapter: "opencode", status: "started" }]` 并断言「重启宿主」；当前树两侧 `autoupdate` 18/18，删掉 completed 重启文案后两侧各 17/18（completed 用例红）。
- F11：当前树按 `plugins.started / pending` 分支，混合与全跳过断言都过；把 `started` 分支退回恒真后两侧各 17/18（全跳过用例红）。stated defect（把 skipped 插件说成会更新）已关闭；plugin-only 状态下的项目骨架措辞见 F14。
- F12：`architecture.md:70-75` 已收窄「父子同生共死」为注入桥，并补自动升级子进程例外、`Setsid` 与 `SPECRUNE_AUTO_UPDATE=0` 闸门；指回 `req:cli-commands#auto-update-contract`。Windows 仍非真正 detached，已在 `autoupdate_windows.go:15-17` 写明靠宿主收尾，属已知限制，不阻塞。
- F13：parity 的 `autoupdate` 场景真跑三段轮次（第一轮桥不可用不出提示、第二轮恢复送达、第三轮换文本后不重复）；基线两侧 18/18，删掉 `markAutoUpdateNoticeSeen` 后两侧各 17/18（第三轮重复用例红）。
- F14（新，minor，deferred）：plugin-only 的 `started` 状态（项目已对齐、只有插件落后，`projectBefore == lastCheckedVersion`）仍宣称「项目骨架与宿主插件将在后台更新」，但 Go 侧没有 spawn `specrune update --yes`。临时 harness 复现两侧文本一致。属 wording-only 的可见性准确性问题，不影响升级动作；本轮不改产品代码，建议后续任务补 Go 状态字段或让插件读 `projectBefore`，并加 plugin-only parity。因是 minor 且已记录，不阻塞本轮候选。
- 范围核对：`git diff --name-only HEAD` 不含 `core/internal/cli/lifecycle.go`、`cli.go`、`doctor.go`；未新增 CLI 命令；`hookserve.go` 只在 `session.context` 前加触发点。狗食副本 `.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts` 与各自 `src` 的 SHA256 相等。
- 本轮唯一写入是 `review.md`；未修改产品代码、测试或规格。
