# Review ledger

## Findings

### F1 · blocker · plugins/opencode/src/plugin.ts:888

Evidence: 同一子会话首次可查到父会话，第二次查询失败。基线两次均交付子角色，候选在第二次丢失角色和技能兜底。

- R1 open: 保留已确认的子会话注入语义。回执仍须核对本次身份。
- R1 fixed: OpenCode 按项目和会话保留已确认的子身份，最多 64 项。查询暂时失败时仅用于注入，回执仍要求当次查询成功。
  Proof: `plugins/opencode/src/plugin.ts:890`，`TestInjectionBridgeParityE2E/oc/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:386` 先因二次查询失败后缺少子角色与技能指引而红，修复后 15/15 通过。

### F2 · blocker · plugins/pi/src/extension.ts:1059

Evidence: 最终停止时项目暂时禁用或会话头不可读，旧运行仍在内存。恢复后新轮没有活动，旧请求仍可收到成功。

- R1 open: 停止时释放本地运行。即使无法上报也不接续旧请求。
- R1 fixed: Pi 最终停止时先清除本地运行与就绪标记，再判断能否报告停止。
  Proof: `plugins/pi/src/extension.ts:1059`，`TestInjectionBridgeParityE2E/pi/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:421` 先因禁用和会话头缺失两组恢复后未得到独立活动而红，修复后两组均通过。

### F3 · blocker · plugins/pi/src/extension.ts:1268

Evidence: 模拟两个客户端先停止，再复用同一工具调用标识。旧请求的成功迟到，新请求的失败随后到达，只有成功落入新操作。OpenCode 对应 plugins/opencode/src/plugin.ts:1162。真实 Pi 六个操作的开始和结束均给出相同的信号对象，模拟轮次间信号不同。

- R1 open: 仅接收可证明归属的结果。遇到无法区分的调用保持未知。正常的新请求仍可上报。
- R1 fixed: Pi 仅接受同一个 AbortSignal 对应的结果。OpenCode 按会话、消息和调用标识跨轮保留最多 256 项配对，优先移除已结束项，丢弃不能区分的结果。
  Proof: `plugins/pi/src/extension.ts:1269` 与 `plugins/opencode/src/plugin.ts:1158,1182`，`TestInjectionBridgeParityE2E/{pi,oc}/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:438` 两端先误报 succeeded 而红。修复后 Pi 只接收新轮失败，OpenCode 跳过歧义结果，下一次独立调用都成功，两端各 15/15 通过。

### F4 · major · plugins/dsh/plugin.js:680

Evidence: DSH 接受纯图片用户消息。先领取文本再领取图片，组装两次只看到一次活动，后一次还带着旧文本。

- R1 open: 分开处理真实用户消息和文本提取，非文本消息清除旧文本，不携带内容。
- R1 fixed: DSH 领取非空用户消息时更新活动和本轮文本，纯图片以空文本覆盖旧内容。
  Proof: `plugins/dsh/plugin.js:680`，`plugins/dsh/test/hook-bridge.test.mjs:74` 的“只为同一项目主会话新领取的用户消息上报一次，旧桥或上报失败不影响注入”先因纯图片缺少活动而红。修复后活动仅增加一次，两次组装的状态查询均收到空文本。

## Rounds

### Round 1 — 2026-12-31

Diff: staged against 2110745b, tree 7dd14959
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F1, F2, F3, F4
Verified: none

### F1 · R2 reopened

`plugins/opencode/src/plugin.ts:892` 仅在回执处核对返回的会话号。注入仍会采用其他会话的 parentID，还会把它写入当前缓存。以真实桥接口替身对照基线，先确认子会话，下一次返回其他主会话时子角色和指引丢失。主会话查到其他子会话时也会误发子角色。明确的会话号不符应同查询失败处理。

- R2 fixed: OpenCode 在读取会话时即丢弃明确错配的结果。查询失败仍可对已知子会话注入角色，旧 SDK 省略 id 时保留原注入，两者均不发回执。
  Proof: `plugins/opencode/src/plugin.ts:639`，`TestInjectionBridgeParityE2E/oc/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:394-396` 修前两个方向的角色错配与后续缓存污染均红。修复后 19/19 通过，包含旧 SDK 对照。

### F2 · R2 verified

停止时先释放本地运行，再尝试上报。项目临时禁用与会话头缺失均有恢复回归，修前失败及定位见 F2。

### F3 · R2 reopened

`plugins/pi/src/extension.ts:1243` 每次建新映射，1269 行的信号属于当前运行。Pi 1.12.0 的运行上下文动态返回当前信号。第一轮未闭合就停止，第二轮复用调用号，旧成功再到达，四次回调看到信号依次为 A、B、B、B。通过真实扩展入口得到第二轮 succeeded。原夹具手动把第三次信号改回 A，漏掉了这个情形。OpenCode 的跨轮同号回归通过。

- R2 fixed: Pi 以项目、会话和调用号跨轮保留配对，信号只用于判断取消。跨轮复用而无法区分的结果不上报。两端的 256 项配对表满时允许淘汰已停止的调用，保留当前在途请求。
  Proof: `plugins/pi/src/extension.ts:1053,1254,1279`，`TestInjectionBridgeParityE2E/pi/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:441-448` 取消手动切换信号后先误报 succeeded，修复后复用编号没有结果，独立编号仍成功，15/15 通过。另以 Node 模拟桥实跑两端 256 项未闭合后停止再启动，`plugins/opencode/src/plugin.ts:1166` 修前缺少新 begin，修复后两端各有一次新 begin。

### F4 · R2 verified

`plugins/dsh/plugin.js:680` 将纯图片计作新输入并清除旧文本，连续组装仍只有一次活动。定向测试通过，修前对照见 F4。

### Round 2 — 2026-12-31

Diff: staged against 2110745b, tree b92f2669
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: none
Verified: F2, F4
Reopened: F1, F3

### F1 · R3 reopened

`plugins/opencode/src/plugin.ts:638` 已拒绝其他会话号，但对已确认的子会话第二次查询无限等待。真实桥对照基线，3.2 秒后仍未开始注入。同号而明确位于其他项目时，891 行先采用了其他项目角色，技能与委派提示丢失。

- R3 fixed: OpenCode 并行读取身份和上下文，查询沿用桥的等待上限。明确错目录的结果与超时都按查询失败处理，注入可保留已确认的子角色，回执不会使用缓存。
  Proof: `plugins/opencode/src/plugin.ts:636,895,900`，`TestInjectionBridgeParityE2E/oc/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:412-424` 修前双向错目录导致角色误用和缓存污染，查询不返回时 3 秒内无注入。修后 31/31 通过，超时仍有稳定段、面包屑和子角色指引，无回执。

### F3 · R3 reopened

`plugins/pi/src/extension.ts:1251` 和 `plugins/opencode/src/plugin.ts:1157` 在上一轮未获回执能力时没有历史记录，下一轮复用标识，迟到的成功仍会覆盖失败。另可用 256 个未结束调用停止后淘汰首项复现。先前两轮都能上报并且没有淘汰的对照通过。单靠调用号和更大的表无法证明一次调用的归属。

- R3 fixed: 两端以同一输入对象的弱引用配对，核实运行、会话、工具和调用号，去掉按编号保留历史及淘汰逻辑。Pi 在 tool_call 注入命令身份并上报开始，tool_result 只读结果。OpenCode 继续把后台启动视为未知。
  Proof: `plugins/pi/src/extension.ts:1052,1243,1261` 与 `plugins/opencode/src/plugin.ts:709,1101,1177,1183`，`TestInjectionBridgeParityE2E/{pi,oc}/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:488-504` 修前两端正常跨轮同号时漏报，降级后同号和克隆输入时均误报成功。修后旧成功被丢弃，新失败正确配对，克隆和错配不报结果。371 行另覆盖后台启动退出零，修前失败，修后 Pi 20/20、OpenCode 31/31 通过。

### F5 · blocker · plugins/opencode/src/plugin.ts:1128

Evidence: 在项目 A 领取含跳过关键字的提示，切到 B 后以相同会话号组装。B 的 workflow.state 已收到 A 的提示原文，且真实桥对照 B 的正常输入确实缺失面包屑。1137 行的目录核对太迟。

- R3 open: 在交付提示前核对当前项目，切换后不继承旧提示。
- R3 fixed: OpenCode 按当前项目和目录核对提示，错配时在注入前删除旧提示及其运行，切回原项目也不恢复。
  Proof: `plugins/opencode/src/plugin.ts:1103,1140-1141`，`TestInjectionBridgeParityE2E/oc/receipts` 在 `core/internal/cli/testdata/e2e/bridge_parity.mjs:437` 修前 A→B 与 B→A 两次组装均带出旧提示，修后两次 workflow.state 提示均为空且没有活动回执，31/31 通过。

### Round 3 — 2026-12-31

Diff: staged against 2110745b, tree efe43457
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F5
Verified: none
Reopened: F1, F3

### 第三轮复盘与调整

之前假定调用号和当前信号可以一起定位请求，退化和窗口淘汰使这个假设失效。以 Pi 1.12.0 和 OpenCode 2.6.7 的真实宿主检查两个回合、六次操作，包含写入、失败、读取、中断、恢复。Pi 的 tool_call 与 tool_result、OpenCode 的 execute.before 与 execute.after 分别收到同一次调用的同一个 input 对象，十二次都相符。改用对象弱引用核对操作，继续核实会话、运行、工具与原生调用号，去掉历史字符串表及其淘汰策略。不保留参数，不匹配不报结果。另一类错误来自先使用后核对，改为在注入前区分当前项目，避免可选查询阻断注入。原验收标准不变。

### F1 · R4 verified

`plugins/opencode/src/plugin.ts:636-650,894-905` 排除错号与错目录，身份查询有上限，只有注入可按已知子身份降级。回归覆盖不返回的查询及两个方向的错配。

### F3 · R4 verified

`plugins/pi/src/extension.ts:1243,1261` 与 `plugins/opencode/src/plugin.ts:1177,1183` 以真实调用对象和运行核对，多份输入内容相同也不能相互认领。使用真实 Pi 执行器复现从错误成功到正确失败的变化。工程复审用 257 个未闭合请求、停止后复用编号、旧成功、新失败和重复成功验证两端只记录该次失败。修前反例见 R3 Proof。

### F5 · R4 reopened

OpenCode 已在调用前按项目和目录核对提示。DSH 仍有同类问题。`plugins/dsh/plugin.js:755-757,789` 明确换目录后，状态查询仍会传递前一个项目的提示。732 和 845 行的易变段缓存只核对会话号。用真实桥让 A 领取跳过关键字，换到 B 的同号会话会跳过本应存在的 B 指引。A 正常组装后切到未初始化的 C，重读 provider 仍得到 A 的内容。基线也存在该问题，本次正好改动此缓存，按原项目隔离标准一起修正。

- R4 fixed: DSH 把提示、待上报标记和易变段放在同一份 64 项会话缓存中。领取和组装时核对项目、目录及主子角色，切换或禁用后丢弃旧状态。同步刷新不访问磁盘，迟到的组装无法覆盖或清除新目录的缓存。
  Proof: `plugins/dsh/plugin.js:670,726,748,788,838`，`plugins/dsh/test/hook-bridge.test.mjs:78-176` 修前 A→B→A 的两次状态请求均带出 A-SECRET，切换到未初始化目录后同步刷新仍有 B-main。迟到组装的对照在 176 行先因 B-main 被清空而红。修后上述场景和已消费提示、子角色切换、禁用恢复均通过，桥接、易变段与禁用定向测试 16/16 通过。

### Round 4 — 2026-12-31

Diff: staged against 2110745b, tree 5519a322
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering green
Candidate: red
Verdict: red
New: none
Verified: F1, F3
Reopened: F5

### F5 · R5 reopened

`plugins/dsh/plugin.js:737,748` 的首次等待在取得作用域之前。旧项目的组装等待 next 期间，另一项目已用相同会话号领取消息。旧组装恢复时仍会清除新缓存。已交叉复现新项目尚未组装时丢提示和活动，以及已组装后刷新内容消失。原回归只延迟了之后的桥调用。应在首次等待前固定本次作用域，两个等待点恢复时都只核对归属。

- R5 fixed: DSH 在调用 next 前取得会话和当前项目的缓存项。next 和桥各自返回后用同一个只读判断核对会话、目录、角色和缓存项，过期组装立即返回。
  Proof: `plugins/dsh/plugin.js:747-755,793`，`plugins/dsh/test/hook-bridge.test.mjs:181-192` 两组在修前均红。A 等待 next 时，B 刚领取的 B-NEW 变成两次空提示，B 已组装时刷新得到空串。修后两组均保留 B-NEW、一次 B 活动和 B-main，含原桥延迟对照的 DSH 定向测试 18/18 通过。

### Round 5 — 2026-12-31

Diff: staged against 2110745b, tree 252ebe7a
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: none
Verified: none
Reopened: F5

### F5 · R6 reopened

`plugins/dsh/plugin.js:677-678,726`。两处等待已能保护另一项目的缓存。DSH 在组装结束后还会同步读提供器，旧的 A 读取会错误地删除 B 的缓存。给 R5 的两个用例各补一次旧项目的 provider 重读，B 领取后的活动消失，已组装的 B 刷新为空。真实桥对照也从 8 项通过变成 6 项通过。只读刷新必须没有副作用。

- R6 fixed: DSH 将同步读取和项目切换分开。只有领取消息与开始组装能选择新的项目，旧上下文刷新时只读取所属会话、目录和角色匹配的内容。
  Proof: `plugins/dsh/plugin.js:670,675,726`，`plugins/dsh/test/hook-bridge.test.mjs:181-193` 加入旧 A 的提供器重读后，修前 B 已领取时提示变空，已组装时刷新变空。修后两组均保留 B-NEW、一次 B 活动和 B-main，A 的重读返回空串。

### F6 · blocker · plugins/dsh/plugin.js:747

Evidence: 领取消息后等待 next，期间项目放上禁用标记。原基线和 R5 没有任何桥调用。R6 的缓存仍可通过归属判断，向两条桥发送调用，并写入稳定和易变内容。855 行的判断只挡住了活动，没有保留原禁用行为。

- R6 open: 按验收第三项保留禁用标记的效果。核实两个等待点的禁用和随后重新启用。
- R6 fixed: DSH 在 next 和桥返回后先核对原缓存归属，再复查禁用状态。项目禁用时清除本项目的缓存和预填的易变段，未发出的请求直接跳过，已返回的内容不应用。
  Proof: `plugins/dsh/plugin.js:751-760,792`，`plugins/dsh/test/hook-bridge.test.mjs:198-225` 修前等待 next 时禁用仍发出两次调用，两组均写入稳定段和易变段，恢复后仍传 DISABLED。修后等待 next 时禁用为零调用，等待桥时禁用仅有已发出的两次调用，两组均无注入或活动，重新启用后提示为空且正常注入。DSH 定向测试 20/20 通过。

### Round 6 — 2026-12-31

Diff: staged against 2110745b, tree e9e04c09
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F6
Verified: none
Reopened: F5

连续三轮均涉及 DSH。一处带布尔开关的缓存函数同时承担只读查询与状态切换，读取也会删键。改成只读查询和明确的状态切换，按宿主实际顺序覆盖领取、组装、等待和刷新。保留原来禁用时的短路，不扩大观察范围。

### F5 · R7 verified

`plugins/dsh/plugin.js:670-680,726` 将读取和切换分开。R6 Proof 有效。用真实桥在旧组装返回后重读，B 尚未组装和已组装的两种状态均得以保留。需求复审另以两个项目和同项目不同目录复验，错配读取均为空，新提示和单次活动不变。

### F6 · R7 reopened

`plugins/dsh/plugin.js:859-861` 的活动上报还有一次等待。原两个等待点的禁用用例均通过。真实桥在回执返回之前放入禁用标记，组装仍写出两段且下一轮传递旧提示。实际启用时发出的活动无需撤回。最后的交付应在全部异步请求结束且确认仍属已启用项目之后，再一次性写入。

- R7 fixed: DSH 在写入稳定段和易变段之前等待活动回执，再用同一个 resumeAssembly 核对项目归属和禁用状态。项目仍启用时，回执失败照常交付上下文。
  Proof: `plugins/dsh/plugin.js:794-801,813,852`，`plugins/dsh/test/hook-bridge.test.mjs:199-233` 新增 record 等待时禁用的回归，修前交付 STABLE 和 A-main，重新启用后仍传 DISABLED。修后已发出的活动保留一次，两段和刷新内容均为空，重新启用后不传旧提示。三个等待点和回执失败对照均通过，DSH 定向测试 21/21 通过。

### Round 7 — 2026-12-31

Diff: staged against 2110745b, tree 7038812e
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements green
LensCandidate: engineering red
Candidate: red
Verdict: red
New: none
Verified: F5
Reopened: F6

### F6 · R8 verified

`plugins/dsh/plugin.js:751-760,792-813,852` 在应用任何一段内容前完成所有异步等待。核对 `plugins/dsh/test/hook-bridge.test.mjs:199-234` 与 R7 Proof，DSH 定向测试 21/21 通过。另以实际桥在三个等待点分别禁用，均未交付内容，后续重新启用无旧提示。工程复审另核对上报成功、失败及等待期间切换项目的四组对照。项目仍启用时，回执错误不会影响原本的上下文。

### Round 8 — 2026-12-31

Diff: staged against 2110745b, tree 1f91de6a
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements green
LensCandidate: engineering green
Candidate: green
Verdict: green
New: none
Verified: F6

主会话核对全部六项均已复验。两个视角覆盖四端真实事件、证据边界、隔离、降级、镜像和测试。复审前后暂存树、原任务材料和工作副本一致。
