# Review ledger

## Findings

### F1 · major · plugins/pi/src/extension.ts:1041
Evidence: PRD 第 21 行要求使用 Pi 当前会话的 cwd 并正确处理切换。工厂在拿到 ctx 前按 process.cwd() 提前返回，导致后面的 session_start 永远没有机会对目标目录复查。使用 Pi 1.6.0、0.18.1-local.12 原生全局包、临时 HOME、信任开启和回环固定模型，在不含 .specrune 的目录 A 启动离线 RPC，发送 switch_session 加载会话头 cwd 指向已初始化项目 B 的 JSONL，再执行 Bash 查询 PWD 和 SPECRUNE_CONTEXT_ID。切换成功，sessionId 与目标一致，三条命令可见，PWD 为 B，身份却为 UNSET，两帧稳定和易变段都为 0，B 没有回执。仅改为从 B 启动后切换到 B 的新会话，身份为 pi_<目标 ID>，两帧都是 (1,1)，B 收到 active、begin、end、stop。
- R1 open: 让实际会话目录决定是否启用，继续确保未受信任、停用或未初始化的目标项目不注入、不改命令、不投递。plugins/pi/test/package.test.mjs:38 锁死了错误的进程目录判断，需补跨目录切换行为回归。
- Fix1 fixed: 工厂只注册回调，启用判断推迟到会话事件。按目标 cwd 解析根并复查信任与停用状态，切换到有效项目后恢复上下文、命令身份和回执。待独立复审。
  Proof: red first — 修复 plugins/pi/src/extension.ts:1028 前，`node --test plugins/pi/test/workflow.test.mjs` 在 plugins/pi/test/workflow.test.mjs:133 断言失败，从非项目目录切换到受信项目后 `sections["specrune-context"]` 实得 undefined，预期匹配 /stable/。修复后该用例通过，未初始化、停用或未受信任的会话均未调用 CLI 或修改命令。

### F2 · major · plugins/pi/src/extension.ts:1048
Evidence: PRD 第 20 行要求保留受管安装的 CLI 定位。总线先到先得，原生全局包先加载时受管项目副本直接返回。原生包的 findProjectStateBinary 从自身 import.meta.url 向上找（第 149–151、213 行），无法找到目标项目已有的 CLI。真实 Pi 1.6.0 隔离测试中，先用离线 npx 安装 0.18.1-local.12 项目包，核实 .specrune/.state/plugins/pi.json 的 cliPath 文件有效。运行时取消 SPECRUNE_BIN 并从 PATH 移除 specrune，执行一次 Bash，两帧均为 (1,1)，收到 active、begin、end、stop。仅增加同一制品的原生全局安装后重跑，cliPath 仍有效、三条命令仍可见，两帧均为 (0,0)，日志出现 spawn specrune ENOENT，零回执。
- R1 open: 在多入口去重时保留已有受管副本可用的 CLI 定位信息，继续以显式覆盖与 PATH 优先，增加无 PATH 且有效受管安装的并存回归。
- Fix1 fixed: 同一轮加载的入口共享受管定位信息。先检查显式覆盖与 PATH，再检查全局注入路径和匹配当前项目的已加载受管入口对应的 cliPath。宿主与项目之间隔离注入和回执的失败冷却。待独立复审。
  Proof: red first — 修复 plugins/pi/src/extension.ts:153、:197、:1033 前，`node --test plugins/pi/test/workflow.test.mjs` 在 plugins/pi/test/workflow.test.mjs:186 的 project 和 global 两例均断言失败，日志含 `spawn specrune ENOENT`，`sections["specrune-context"]` 实得 undefined，预期匹配 /stable/。修复后两例的上下文、回执与定位优先级断言均通过，切换到其他项目未复用旧 cliPath。

## Rounds

### Round 1
Operation: c0ca3ed74641b4733659a0fea435cc4c
Candidate: red
Diff: git diff --cached vs 3186b766
Reviewer: specrune-check
New: F1, F2
Verified: none
Checks: git diff --cached --check 通过。隔离 task lint 零问题，Pi 83 项无跳过，Go 命令指针两项及 14 条事件重放通过。核对 24 组 RPC 记录与解包文件，另用临时目录和真实离线 Pi RPC 复现 F1、F2。模型使用回环固定响应，Bash 真实运行。
Verdict: red

## 第二轮复核记录

- F1 R2 verified：核对 Fix1 的 Proof 和 plugins/pi/test/workflow.test.mjs:133。修前 pib-r1.log 的 switch 两帧均为 (0,0)，目标目录正确但身份为 UNSET。修后 pic2-r1.log 的 switch 两帧均为 (1,1)，身份正确且收到 active、begin、成功 end 和 stop。停用、未信任两例均无注入、身份和回执。当前隔离回归通过。
- F2 R2 reopened · major · plugins/pi/src/extension.ts:137、:211。核对 Fix1 的 Proof 和 plugins/pi/test/workflow.test.mjs:186，原 cliPath 问题已修复。pib-r1b.log 的 coproject 两帧均为 (0,0)，pic2-r1.log 中 coproject 与 coglobal 均有两帧 (1,1) 和完整回执。去重仍会丢失同一受管入口的兼容平台包定位，违反 PRD 第 20 行保留 CLI 定位的要求。plugins/pi/README.md:7 和 extension.ts:123–132 均明确保留这一路径。
  Evidence: 用 pi-c 制品原生入口和同内容的项目 .pi/extensions/specrune/index.ts，沿用 workflow.test.mjs 的事件总线及会话夹具，实际调用 0.18.1-local.12 CLI。临时受信项目无 cliPath，清除 SPECRUNE_BIN，PATH 仅 /usr/bin:/bin。将项目 node_modules/specrune-darwin-arm64/bin/specrune 指向该 CLI，再以 node_modules/specrune/node_modules 下的嵌套布局重复。两种布局均在单受管、受管先加载时注入 specrune-context 并新增 active 和 stop。仅把原生全局入口放到受管入口之前，均出现 spawn specrune ENOENT，只剩 specrune-dispatch，窗口无新增事件。findPlatformPackageBinary 仍只从胜出入口的 import.meta.url 向上找。需在既有优先级下保留已加载且属于当前项目的受管入口的兼容定位，避免跨项目沿用，并覆盖两种布局。

Diff: git diff --cached vs 3186b766
Verified: F1
Reopened: F2
New: none
Checks: git diff --cached --check 通过。Node 24.24.0 隔离复跑 package 与 workflow 共 15 项通过、零跳过。14 条样例增量重放一致。核对 pi-c 压缩包内扩展、安装器、命令与 README 和当前源码一致，仓内扩展副本一致。核对 pic2 的五项复测、13 项主矩阵、6 项信任对照、5 项补充记录，以及 lint、npm、插件和 Go 日志。额外兼容路径复现用模拟 Pi 回调及真实 CLI，不涉及模型或联网。

### Round 2
Reviewer: specrune-check
Operation: 6da57379d99aa749a340ffae7de722d9
Candidate: red
Verdict: red

## 第二轮修复记录

- F2 Fix2 fixed: 兼容平台包按本轮已加载的入口逐个查找，保留全局和原生包的搜索路径。项目受管入口须匹配当前会话的物理项目根，切换后不再从旧项目入口查找。显式覆盖、PATH、全局注入和项目 cliPath 仍优先于平台包。待独立复审。
  Proof: red first — 修复 plugins/pi/src/extension.ts:133、:218–221 前，`node --test plugins/pi/test/workflow.test.mjs` 在提升和嵌套两种布局各有两项断言失败。原生全局入口先加载时 plugins/pi/test/workflow.test.mjs:254 预期稳定段匹配 /stable/，实际为 undefined。受管项目入口先加载时 plugins/pi/test/workflow.test.mjs:261 预期切换后的 message 为 undefined，却收到含 breadcrumb 与 volatile 的 specrune-runtime-context。修复后四项均通过，切换后的项目没有调用旧项目的 CLI。

## 第三轮复核记录

- F2 R3 verified：修前 pi-reg1/r2.log 的四处失败均为断言失败，测试文件与当前版本逐字节一致。两种布局下，原生先加载时 plugins/pi/test/workflow.test.mjs:254 缺少稳定段，受管先加载时 :261 切换后仍注入旧项目内容。plugins/pi/src/extension.ts:134–149、:208–222 已按已加载入口查找兼容平台包，并按当前物理项目根过滤受管入口。隔离复跑四种组合均通过，切换后未调用旧项目 CLI。复核 pic-r2.log 与 pid-r1.log，真实 Pi 的 copkg、copkgnested 两帧均由 (0,0) 变为 (1,1)，从无回执变为 active、begin、成功 end、stop。项目 cliPath、全局注入、显式覆盖与 PATH 优先级回归也通过。
- F1 保持 verified。跨目录切换回归通过，pid-r1.log 中 switch 的身份和两帧上下文均正确，off 和 untrusted 均无注入、身份和回执。

Diff: git diff --cached vs 3186b766
Verified: F2
New: none
Checks: git diff --cached --check 通过。隔离 Node 24.24.0 复跑 package 与 workflow，19 项通过、零跳过。Go 命令指针两项通过，样例 14 条记录在 15 个分界点增量重放一致。核实 pi-d 的 0.18.1-local.12 压缩包、解包目录与暂存源码，扩展、安装器、角色、命令和 README 一致，仓内扩展副本一致。核对 Pi 1.6.0 的 7 组复测、13 组主矩阵、6 组信任和 5 组补充记录。模型由回环服务固定响应，工具真实执行。复核 pid-final.log 与 pid-go.log，lint 零问题，npm 157 项、插件 313 项（含 Pi 90 项）通过且无跳过，Go 通过。

### Round 3
Reviewer: specrune-check
Operation: 957bcc0e845e201f0e97955570c902d2
Candidate: green
Verdict: green
