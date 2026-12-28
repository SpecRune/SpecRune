# Review ledger

## Findings

### F1 · blocker · npm/cli/lib/goal-review.mjs:284

Evidence: PRD 第 1 项与 `.specrune/spec/guides/agent-plugin-contract.md:213` 要求逐项核实点名文件。`acceptanceCriteria` 只把复选框首行加入 `criteria`，后续对齐的普通正文未进入交付映射。隔离 Pi 夹具中，第 2 项写成 ``- [ ] 新增``，下一行写 ``  `guide.md`，包含使用说明。``，同时授权 `result.txt` 和 `guide.md`。真实 CLI 预览显示 `criteria=2`、`deliverables={"AC1":["result.txt"]}`。实施只写 `result.txt`，两项用不同说明引用同一 `result.txt:1`，最终出现 `completed=archive`，`guide.md` 仍不存在。
- R1 open: 纳入归属明确的清单续行，或在无法核实归属时于授权前提示改写。补充续行中必交文件缺失、正确交付与示例代码对照。
- Fix1 fixed: npm/cli/lib/goal-work.mjs:163 与 npm/cli/lib/goal-review.mjs:292,305-317 在同一次扫描中保留清单项的可见段落，共享给模型、预览与逐项核实。默认首行 API 保持原有行为。
  Proof: npm/cli/lib/goal-review.mjs:305，npm/cli/test/goal-deliverables.test.mjs:179 “生产材料保留验收续行，错引结果文件不能代替缺失的说明书”修前在 :200 的 assert.throws(/AC2.*guide\.md/) 得到 Missing expected exception。嵌套用例修前在 :218 得到空映射。独立 CLI 反例修前错误归档，修后停在 review。
- R2 verified: goal-work.mjs:163 和 goal-review.mjs:292-317 将明确续行纳入映射。修前缺失异常和嵌套映射断言均有记录，修后错引被拦截，合法续行与示例代码对照通过。

### F2 · blocker · npm/cli/lib/goal-review.mjs:303

Evidence: PRD 第 1 项要求同时拦截漏交和允许备选文件。`deliveryIntent` 去掉右侧括号后，按 `无需` 等前缀把前一文件判为可选，`goal-review.mjs:363-366` 又把同一片段用于后一文件。真实 CLI 隔离复现中，第二项 ``新增 `guide.md`（无需修改 `notes.md`）。`` 的两个文件均已授权，但预览只列第一项的 `result.txt`。缺少 `guide.md`、评审错引 `result.txt:1` 仍得到 `completed=archive`。反向对照 ``Write `result.txt` and (optionally) `notes.md`.`` 则把两个文件都列为必交，正确交付 `result.txt` 后停在 `paused`、`next=review`。
- R1 open: 区分限定当前文件的括注和修饰后续文件或操作的括注。补两方向回归，并保留单文件 `(optional)` 的现有行为。
- Fix1 fixed: npm/cli/lib/goal-review.mjs:322-335,350,394-407 区分后置条件、局部括注与整组修饰语。
  Proof: npm/cli/lib/goal-review.mjs:322，npm/cli/test/goal-deliverables.test.mjs:222 “括注修饰下一文件时保留上一文件的交付要求”原 :227 deepEqual 得到 {}，期望 {AC1:['guide.md']}。:232 “局部可选括注只修饰对应文件，不传到相邻必交文件”原 :236 的结果多出 notes.md。另两个相邻操作与未选参考文件的用例原 :254、:262 均错误返回 {}。
- R2 verified: goal-review.mjs:322-335,350,394-407 将局部括注限定在对应文件。修前两方向映射错误均有断言，修后单测及真实 CLI 对照通过。

### F3 · blocker · npm/cli/lib/goal-runner.mjs:316

Evidence: `.specrune/spec/core/disk-format.md:37` 明确禁止缺少逐项依据的旧绿灯替代新版验收。用 `98fffd90` 的原始 v2 驱动、当前 CLI 和离线 Pi 夹具，只授权到复审，明确要求新增 `guide.md`，实际只写 `result.txt`，第二项错引 `result.txt:1`。在旧版 `review` 的 `confirm` 送达前中断，状态为 `revision=4, pending=review, recovery=reconcile`。新版带完整原参数和运行号接续后直接返回 `revision=5, next=done, completed=review, verdict=green`，后续查询仍显示绿灯，文件仍缺失。第 313 行只要求旧 `verified` 摘要存在，第 316 行跳过所有待确认动作，第 341 行直接补确认，终点为复审时不会再进入第 365 行的交付核实。
- R1 open: 补确认旧版待决绿灯前核实必要的逐项依据，证据不足时保留现场并提示人工核查。覆盖只到复审和另有收尾授权两种终点，保留对已经发生的提交、完成及归档的幂等核实。
- Fix1 fixed: npm/cli/lib/goal-runner.mjs:156-165,340,389 在待决绿灯补确认和新收尾前要求可核实的映射与交付行。保留红灯和暂停。已发生的提交、完成、归档先核实对应操作。
  Proof: npm/cli/lib/goal-runner.mjs:163，npm/cli/test/goal-reliable.test.mjs:103 “旧版待确认绿灯缺少交付依据时保留现场，授权到 review/commit”修前 assert.throws 原 :116（现 :117）均 Missing expected exception。空白行用例原 :128（现 :129）同样失败。原始 v2 入口丢确认后接续的对照也曾显示 completed=review 和 verdict=green。
- R2 verified: goal-runner.mjs:156-165,340,389 在补确认待决绿灯和新收尾前核对逐项依据。复审与提交终点的修前断言均已核实，修后旧版待决绿灯缺证据时保留现场。已执行动作的未选文件预检问题另记 F5。

### F4 · minor · npm/cli/lib/goal-runner.mjs:203

Evidence: 真实 CLI 隔离夹具在归档已搬移、`confirm` 尚未送达时中断。显式原任务查询返回 `pending=archive, recovery=reconcile`，终端仍提示 `resume --current`。按提示补原 `--verify` 和 `--assertion` 后退出 1，原因是归档已清除绑定。改用 `resume --task REF --context-key KEY --run ID` 加相同验证参数成功核实，未重做归档。`docs/goal-guard/README.md:111` 已说明归档后须用原任务引用。
- R1 open: 待确认归档时提示显式原任务、身份和运行号，避免指向失效的绑定。
- Fix1 fixed: npm/cli/lib/goal-runner.mjs:178-186,232,238,251 在终端给出原任务、身份、运行号及需要补的参数，核对活动运行号和修订。
  Proof: npm/cli/lib/goal-runner.mjs:181，npm/cli/test/goal-reliable.test.mjs:147 “待确认归档给出原任务、身份、运行号和所需验证参数，不能依赖已清除的绑定”修前 assert.ok(hint.includes(command)) 原 :147（现 :154）只收到原绑定简写提示。docs/goal-guard/reliable.py 直接按修后终端指引补确认并核对调用次数。
- R2 verified: goal-runner.mjs:178-186,232,251 对待确认归档展示原任务、身份、运行号及必要参数。修前提示断言和修后按实际终端指引补确认的 CLI 证据相符。

### F5 · blocker · npm/cli/lib/goal-runner.mjs:332

Evidence: PRD 第 2 项要求先核实已执行但未确认的动作。`materials()` 在补确认前调用 goal-work.mjs:166，goal-review.mjs:409 将新版未授权文件预检应用于旧版既有结果。用 98fffd90 的 Pi 驱动和当前核心，AC2 明确新增 guide.md，原范围仅选 result.txt。旧版实际提交后丢失确认，新版用完整原参数和运行号恢复，提示追加 --file guide.md，仍停在 revision=6, pending=commit。原范围不能增加文件。已完成任务后丢确认同样卡在 revision=8, pending=finish。证据见 review2-legacy.log、review2-legacy-next.log。
- R2 open: 先核实原操作、范围、工作树和既有结果，补确认后再对新动作执行新版交付检查。原本选中 guide.md 的对照能补确认既有提交，后续因缺逐项依据停在 finish。未点名文件且证据充足的对照按补确认、复验、完成、归档推进。均未重复提交。
- Fix2 fixed: npm/cli/lib/goal-runner.mjs:157-168,338,370-371,395、npm/cli/lib/goal-work.mjs:151,192 与 npm/cli/lib/goal-review.mjs:409 保留未选中的必交文件映射。已执行的提交与完成核对原范围、材料、工作树及账本后补确认。新收尾前发现原授权缺项即停止，待确认的复审仍严格验收。
  Proof: npm/cli/lib/goal-review.mjs:409，npm/cli/test/goal-deliverables.test.mjs:214 的“原范围未选必交文件时只核实已执行的 commit，不得继续 finish”和对应 finish 或 archive 对照修前均在 :220 的 assert.doesNotThrow 抛出 AC2 要求交付未授权的文件，并提示补充 --file "guide.md"。原版 ZIP 接续的终点和另有后续授权的四个独立命令行对照修后均通过。
- R3 verified: npm/cli/lib/goal-review.mjs:409、goal-work.mjs:192 与 goal-runner.mjs:157-168,338-346,369-371,393-395 保留漏选文件映射，先核实并补确认已发生的操作，新收尾仍须原范围与逐项依据齐全。fix2-red.log 中两项 :220 断言均因未授权 guide.md 失败。本轮定向测试通过，legacy-fix2.log 证明旧版 ZIP 的提交、完成终点及有后续授权的对照均只补确认一次，没有重复提交或扩大许可。

### F6 · major · npm/cli/lib/goal-work.mjs:66

Evidence: PRD 第 3 项要求提供可执行的失败恢复途径。验证程序 process.exit(1) 且两路输出均为空时，未传 --assertion 的首次运行仍得到 recovery=add-assertion。goal-work.mjs:278-283 同时要求输出摘要完全一致和非空标识匹配，空输出无法满足。真实 Pi CLI 先后补 TestResult、Assertion，修订 3→5→7，验证共三次，状态始终要求补断言。证据见 review2-silent.log。
- R2 open: 首次失败没有非空断言行时，保留修改并提示人工核查，避免给出无法执行的 add-assertion 指引。保留非空输出补标识的正常路径。
- Fix2 fixed: npm/cli/lib/goal-work.mjs:60-78,92 和 npm/cli/lib/goal-runner.mjs:10-11,231,262,325,475 根据已有退出码、失败摘要与补标识状态区分人工核查和可补标识。无法确认可用断言行时返回 inspect，保留已实施结果，不再运行验证。丢确认时先补确认。显式标识继续核对完整输出。
  Proof: npm/cli/lib/goal-work.mjs:60，npm/cli/test/goal-reliable.test.mjs:97 “首次失败没有可匹配断言行时只提示人工核查，接续不能再验证”修前在 :104 实得 add-assertion，期望 inspect。:124 “补断言优先核对日志末尾，候选逐个命中超长行时限制扫描量”加上限前在 :129 实得 true，期望 false。修后 133 项 Node 测试通过，无输出、空白、丢确认及有失败行的 CLI 对照均通过。
- R3 verified: npm/cli/lib/goal-work.mjs:60-78,92 与 goal-runner.mjs:258-265,325,473-476 对无法确认可用断言行的失败返回 inspect，丢确认时先核实原实施。修前 goal-reliable.test.mjs:104 实得 add-assertion，:129 实得 true，丢确认 CLI 也复现错误提示。修后本轮定向测试与 fix2-targets.log 的无输出、空白、丢确认、有效断言四项 CLI 对照均通过。

## Rounds

### Round 1 — 2026-12-27

Diff: 独立工作树相对 `98fffd90` 的全部变更及未跟踪文件
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1, F2, F3, F4
Verified: none
Checks: 首轮无旧账本。核对 check1.json 的角色、任务与九份规范原文，检查五项验收、四端技能及打包路径。git diff --check HEAD 通过。复核主会话 pr4.log、guard-race.log。通过指定 serial 串行运行生产解析器及五组隔离 Pi 真实 CLI 反例和对照，均使用离线模拟宿主。评审未改工作树、任务状态或账本。

### Round 2 — 2026-12-27

Diff: 指定工作树相对 98fffd90 的全部改动及未跟踪文件
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F5, F6
Verified: F1, F2, F3, F4
Checks: check2.json 角色与任务匹配，九份规范原文已核对。git diff --check HEAD 通过。指定串行入口运行 58 项 Node 测试全部通过，另在隔离项目运行 7 个真实 CLI 场景。已核对修复红灯、四端测试及 pr-r2.log。本轮未编辑仓库、任务或账本。未运行外部模型、真实安装或桌面目标。

### Round 3 — 2026-12-27

Diff: 指定独立工作树相对 98fffd90 的全部改动及未跟踪文件
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F5, F6
Checks: check3.json 的角色、任务和快照一致，12 份原文完整，无告警、裁剪或丢弃。按五项验收复核代码、守卫、四端技能与打包范围。git diff --check HEAD 通过，指定 serial 入口在隔离环境串行重跑 63 项 Node 测试，全部通过。核对旧版 ZIP、四端 CLI、21 组计数、修复前后对照及 pr-r2.log。旧 source-reliable.log 的验证配置夹具漏输出成功行，当前夹具已补齐，profile-r1.log 复跑通过。本轮未编辑仓库或账本，未重建、重跑全量或试装。最终全量与候选包试装由主会话核实。
