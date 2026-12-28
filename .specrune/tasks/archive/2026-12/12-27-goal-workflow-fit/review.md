# Review ledger

## Findings

### F1 · major · npm/cli/lib/goal-work.mjs:297
Evidence: PRD:11,20,22 和 .specrune/spec/guides/agent-plugin-contract.md:201。隔离 Pi 脚本完整返回 `{}`、`{"writes":{}}` 或只含范围外文件的写入提议，当前 CLI 下均未写目标及账本。此处的 `changes` 抛普通异常，goal-runner.mjs:315-319 只处理 InvalidProposal。三例 status 都保留 `pending=implement, recovery=inspect`，同范围 resume 失败，且没有可补交的检查点。对照同环境返回非 JSON 会正常暂停。
- R1 open: 对已完整返回、确认未写且现场未变的写入提议，将应用前的结构或范围错误纳入暂停。测试、实施和修复都经此路径。继续保留传输失败、结果未知和实际写入异常的在途状态。

### F2 · blocker · npm/cli/lib/goal-review.mjs:9
Evidence: PRD:22、.specrune/spec/core/disk-format.md:142 与 .specrune/spec/guides/agent-plugin-contract.md:203。第 9–24 行先 trim 再识别标题和围栏。PRD 依次写 `## Requirements`、空行、缩进四个空格的三个反引号、空行、`## Acceptance Criteria`、`- [ ] Must provide guide`，缩进代码示例被当成打开围栏。实跑检查请求的 criteria 为空，无指南也无逐项依据，CLI 已确认评审通过。另测两条验收之间出现缩进四空格的 `## Example` 只剩首项，GFM 有序清单 `1. [ ]`、`2. [ ]` 也变成零项，均可取得绿灯。
- R1 open: 保留 Markdown 结构信息，避免缩进示例吞掉真实验收项。有明确清单但无法可靠解释时应停止，不能按无约束的旧 PRD 放行。用缺第二项证据的反例覆盖。

### F3 · blocker · npm/cli/lib/goal-runner.mjs:123
Evidence: PRD:15,20,22 和 .specrune/spec/core/disk-format.md:35。第 123–147、328–332 行写出的新检查点签名和 completed 形态仍能被 9a1600c1 的前台读取。隔离实跑当前 CLI 和新前台，完整无效回复后用 hosts.py 的 fault_cli 在送达前丢掉 pause。检查点含 paused=true，status 为 pending=implement、recovery=reconcile。取 9a1600c1 的 Pi 入口和三个驱动模块，原参数 resume --steps 1。旧前台把暂停凭据作为 confirm 提交，收到 confirmed、next=review，实际根本没有目标文件。另测新版完成实施并停在 --steps 1，旧前台接续评审，两个验收项都没有依据仍收到 confirmed、next=finish。
- R1 open: 新写检查点须阻止不认识新语义的旧驱动接管，尤其不能将暂停按成功补交。保留新驱动对可核实旧检查点的保守读取。覆盖两种跨版本方向和丢暂停请求。

### F4 · major · npm/cli/lib/goal-runner.mjs:192
Evidence: PRD:20。隔离 HOME 中用当前模块的 saveCheckpoint、status、budget、options 验证边界。已复现失败、next=fix 且 round=rounds=50 时，status 给出 recovery=extend-rounds，第 350 行仍建议提高上限，但第 54 行拒绝 --rounds 51。现有 resilience.py 的 50 轮用例最后一轮通过，未覆盖最后一轮红灯。
- R1 open: 区分可显式扩大的用户上限与已耗尽的硬上限。后者保留未结问题并指向人工核查，状态和终端提示均不应建议不可执行的恢复命令。

## Rounds

### Round 1
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码和任务材料。首次评审，无历史待核项。
Reviewer: specrune-check
Operation: 496823436dffe6f9471e7e37f7284e79
Candidate: red
New: F1, F2, F3, F4
Verified: none

本轮读取指定 check 快照 20261227T050234Z-347b2c 和 8 份对应规范原文。git diff --check、涉及 Go 文件的 gofmt -l 均无输出。隔离 HOME 下共享前台、Pi 和 OpenCode 15 项测试及 DSH 模板两项测试通过。反例使用本树 bin/specrune、临时本地项目、脚本回复与伪终端，复用既有 Git 基线，未提交或进行外部调用。F4 为模块边界验证。未重跑协调会话正在执行的全套回归或离线试装。设计摘要中的守卫、核对与观察分工已在本次规范改动中体现，无额外取代关系。

## Findings（第 1 轮补记）

### F5 · major · core/internal/specrune/goal_guard.go:168
Evidence: PRD:20 和 .specrune/spec/guides/agent-plugin-contract.md:201。已核对协调会话的 edges.py:51–65 及 edges.2.log:1–9。在同一工作树归档旧任务后，同一会话激活新任务。新任务 preview 成功，指定旧引用仍能取回已结束的运行，新任务 status --current --context-key pi_fixture 却退出并显示“无法确认原运行 identity”。第 168–175 行只允许无记录或种子状态返回 idle，上一任务的 done 记录使新任务被当作身份冲突。
- R1 open: 没有传 --run、旧运行已结束且无待确认操作、当前新绑定已核实时，查询新任务应返回 idle，不披露旧任务运行号。显式查旧任务仍可返回原结果，其他运行、错误身份、在途状态及失效绑定须保持保护。

第 1 轮追加发现 F5。本轮共 F1、F2、F3、F4、F5，候选不变。

Verdict: red

### F5
- Fix1 fixed: 无运行号且旧运行已结束或已撤权、无待确认操作时，按会话、物理目录和绑定号核对新绑定，仅返回 idle。保留原引用查询归档结果和显式运行号核对。
  Proof: core/internal/specrune/goal_workflow_test.go:183 TestGoalWorkflowStopAtLimit 和 TestGoalWorkflowStatusAfterRevoke 修前查询新绑定得到 identity，期望 idle。第 242 行 TestGoalWorkflowStatusStaleBinding 修前失效指针返回旧运行号，期望 binding。修后两包 go test ./internal/specrune ./internal/cli -run '^TestGoal' -count=1 均通过。

### F1
- Fix1 fixed: 写入前只把提议中缺少内容、结构不符、超出范围或无效变更归为 InvalidProposal。测试、实施和修复都在现场核对后暂停，未知结果、材料变化及实际写入错误仍保留待核状态。
  Proof: docs/goal-guard/resilience.py:85 test_invalid_writes_pause_each_step 修前首个断言收到 reserved，期望 paused。修后三步均在原步骤暂停，未部分写入，逐次确认接续后完成。npm/cli/test/goal.test.mjs:47 写入前拒绝完整但无效的提议 修前收到普通 Error，修后各项均为 InvalidProposal。

### F2
- Fix1 fixed: 按缩进列和列表正文层级识别标题、围栏及有序和无序任务项，拒绝格式不明的复选项。保留嵌套、已勾选条目及围栏示例的处理。
  Proof: npm/cli/test/goal.test.mjs:106 缩进代码中的围栏和二级标题不能吞掉验收项 修前得到空数组，期望 One、Two。docs/goal-guard/resilience.py:245 test_missing_ordered_evidence_after_indented_examples 修前期望拒绝却以零项确认绿灯，修后两次均交付两项验收，空证据和仅有 AC1 均暂停且不写入账本。13 项 Node 测试和 7 项相关 CLI 回归通过。

### F3
- Fix1 fixed: 新检查点在授权摘要前加 v2: 标记，校验覆盖完整签名。旧驱动无法恢复新版检查点，新驱动仍核对旧格式的原授权、轮数和在途操作，缺逐项验收依据的旧绿灯不能收尾。
  Proof: npm/cli/test/goal-resume.test.mjs:35 暂停请求未送达的检查点不能被旧驱动按原范围恢复 等三例修前签名均等于旧授权摘要，修后均不等且能按原状态读回。实跑旧版 Pi，修前丢暂停会误进评审、已实施可无依据通过评审，修后两例均拒绝且未改变状态。旧版默认和显式三轮检查点可按原范围接续。

### F4
- Fix1 fixed: 第 50 轮仍红时保留未结问题与账本，查询返回 inspect，终端提示人工核查。未达硬上限时仍可在获准轮次用尽后显式加轮并核对其余授权。
  Proof: npm/cli/test/goal-resume.test.mjs:80 第 50 轮仍红时 status 指向核查 修前实际为 extend-rounds，第 91 行预算提示仍建议提高 --rounds。修后两项通过。隔离 CLI 实跑 100 次提议、8 次分段恢复，保留 50 条红灯，查询为 inspect，再次接续要求人工核查且不提示加轮。

### F2
- Fix1 fixed: 补充处理 HTML 注释。忽略块注释内的标题、清单和围栏。标题与条目保留行内注释外的可见文字及代码示例，块注释未闭合或跨出列表项时停止。
  Proof: npm/cli/test/goal.test.mjs:126 块注释中的标题、清单与围栏不改变真实验收项 修前只返回 One，期望 One、Two。第 138 行行内注释用例修前得到空清单，期望保留四项。修后两项与原回归共 15 项 Node 测试通过。

### F2
- R2 reopened: 检查者实跑两条清单之间的 HTML pre/code 样例，样例内二级标题使第二项漏读，只有 AC1 也能归档。另测同一行上多个列表标记，例如无序项中紧接有序分组，分组下六列缩进的第二项被略过。见 npm/cli/lib/goal-review.mjs:54–80 和 guides/agent-plugin-contract.md 的验收要求。支持能明确识别的结构，无法可靠判断的清单须给出纠正办法。

### F6 · major · npm/cli/lib/goal-runner.mjs:134
Evidence: PRD:20,22。检查者报告归档后的 status 在读到更早的进度记录时把最后一步显示成了评审。现有读取仅在 pending 情况核对步骤版本，report 从 next 推导颜色，恢复旧备份时会给出与实际步骤不符的报告。
- R2 open: 读取本地检查点须核对同一运行和对应修订。证据不一致时保留守卫可核实的状态，不推断最后一步或评审结论。保持可识别旧版本的正常接续。

### Round 2
Diff: 9a1600c1 至当前工作树，含 F1–F5 修复、回执复核、试装和新增测试。检查者已回报 69 项 Node 和两包定向 Go 测试通过，原有反例已核对。独立会话在完成账本前被平台中止。以上为协调会话据已返回消息记录的部分发现。此轮无完整候选，未作问题关闭，下一轮须重新核实全部条目。
Reviewer: specrune-check
Operation: 8c1333bab3deef4ef4fe36f6b7e5f398
New: F6
Verified: none
Verdict: red

### F6
- Fix2 fixed: 新检查点将运行号和目标修订纳入校验，待确认操作按下一修订保存。读取时核对运行号、修订和上一步版本，错放的备份不再提供完成步骤或评审结论。旧格式首版允许尚无完成步骤，后续仍核对上一步修订及待确认操作。
  Proof: npm/cli/test/goal-resume.test.mjs:122 归档后读到更早的复审备份时拒绝把复审当成终点 修前没有抛错，第 130 行同修订跨运行和第 159 行旧格式错版也未被拒绝，第 138 行待确认检查点缺运行号。修后 12 项定向测试和 6 项新旧 Pi 接续回归全部通过。

### F2
- Fix2 fixed: 逐层处理同一行的有序和无序列表标记，按实际列宽识别嵌套项，区分分隔线与列表。HTML 示例按块类型识别结束位置，边界不明时提示闭合或分隔。标准验收标题允许一对非空短括注，独立的验收草案等其他标题不匹配。
  Proof: docs/goal-guard/resilience.py:254 reject_missing_second 由第 261、264、267 行分别传入 HTML 示例、有序嵌套、无序嵌套。修前三例仅有 AC1 仍以成功退出并归档，修后三例均识别两项、暂停在评审且不落账。npm/cli/test/goal.test.mjs:148 HTML 示例及第 158 行同一行多层列表修前只得 One，第 196 行标准标题带括注修前得到空清单，修后均得 One、Two。25 项 Node 测试、6 项 CLI 回归和两项中英文括注终端复验通过。

## Findings（第 3 轮）

### F1
- R3 verified: 已核对 Fix1 的两处 Proof。npm/cli/lib/goal-work.mjs:40–56 在写入前统一拒绝提议错误，goal-runner.mjs:378–399 复核现场后才暂停。真实 CLI 回归中测试、实施和修复的无效提议均未部分应用，可在原步骤重新确认。材料变化、宿主非零退出仍停在待核状态。

### F2
- R3 verified: 已核对 Fix1、Fix2 全部 Proof。npm/cli/lib/goal-review.mjs:9–130 保留缩进与多层列表，分开处理围栏、注释和 HTML 块。Node 回归覆盖括注、有序项、嵌套及示例，真实 CLI 复验缩进示例、HTML 示例和两种多层列表均收到完整两项。漏 AC2 时停在 review，不写账本或归档，未闭合 HTML 在确认前停止。

### F3
- R3 verified: 已核对 Fix1 的 Proof 和 9a1600c1 旧读取逻辑。npm/cli/lib/goal-runner.mjs:148–189 的 v2: 签名、校验和及在途操作比对均有回归。实跑旧版 Pi 拒绝新实施检查点，丢失暂停请求后新版只补同一暂停。另从旧驱动无逐项依据的绿灯恢复，新版在完成前拒绝。旧版原范围恢复、非默认轮数及越权扩容反例通过。

### F4
- R3 verified: 已核对 Fix1 的 Proof。npm/cli/lib/goal-runner.mjs:231–237,411–418 和 goal-resume.test.mjs:80–96 对照第 49、50 轮。末轮仍红时给 inspect 和人工核查提示，未建议超过 50。真实 CLI 到 1 轮上限后省略参数无法继续，明确增至 2 轮可继续。

### F5
- R3 verified: 已核对 Fix1 的 Proof。core/internal/specrune/goal_guard.go:167–187 和 goal_workflow_test.go:174–244 核实新绑定、同名复用、错号、失效指针和原结果。实际跑完归档后，同一键下新任务查询得到 idle，附上旧运行号查询新任务被拒，原引用仍能取回 done。

### F6
- R3 verified: 已核对 Fix2 的 Proof。npm/cli/lib/goal-runner.mjs:142–179,224–229 校验运行号、目标修订、完成步骤和待确认动作。独立实跑归档后把同运行的早期评审检查点放到归档修订，status 保留 done，省去 completed 与 verdict。跨运行、旧格式错版、初始和在途修订的 Node 回归通过。

### F7 · major · core/internal/specrune/goal_workflow_test.go:260
Evidence: PRD:23、docs/goal-guard/README.md:142 和 guides/testing-guidelines.md 的测试环境与夹具约定。macOS 默认 TMPDIR 位于 /var/folders 下，物理路径位于 /private/var/folders。隔离 HOME 执行 go -C core test ./internal/specrune -run '^TestGoalWorkflowPause$' -count=2，两次均在第 262 行报“工作流回执不可用”。goal_guard_test.go:17 的 goalFixture 返回 t.TempDir() 原路径。生产守卫将根目录转为物理路径，新增测试在 fix 步却直接把原路径交给 readReview，已有账本触发 workflow_store.go:81–83 的路径校验。相同环境仅把 TMPDIR 设为其真实路径后两包定向测试通过。既有 TestGoalGuardWriteFailure 在默认目录也因同一夹具失败。
- R3 open: 让 Goal 测试夹具先解析临时根目录的物理路径，再供测试直接读取。保留生产路径校验，复验默认 macOS 临时目录和物理路径两种环境。

本轮使用指定快照 20261227T054520Z-d92040，八份清单原文与快照逐份匹配。git diff --check、变更 Go 文件 gofmt -l、前台与打包模块 node --check、Pi 和 OpenCode 技能副本比对通过。Node 前台 37 项，Pi、OpenCode 和 DSH 8 项，隔离项目中真实 CLI 配 Pi 脚本回归及补充场景共 23 项通过。临时项目复用本地 Git 基线，未创建提交。两包 ^Test(Goal|WorkflowGoal) 在物理临时路径通过，默认路径失败见 F7。全仓、真实宿主回环与离线试装证据由协调会话验收。已对照设计摘要与本轮规范改动，无额外取代关系。

### Round 3
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料和 F1–F6 修复。
Reviewer: specrune-check
Operation: 76e57bab2b011b0bc9cd9759003e8a49
Candidate: red
New: F7
Verified: F1, F2, F3, F4, F5, F6

Verdict: red

### F7
- Fix3 fixed: core/internal/specrune/goal_guard_test.go:17 的 goalFixture 复用 realRootOf，将临时根目录解析为物理路径后再建夹具，供 loadGoal 和 readReview 直接读取。保留生产路径校验及原断言。
  Proof: 隔离 HOME 和 USERPROFILE，修前在 macOS 默认 /var/folders 下运行 go -C core test ./internal/specrune -run '^Test(GoalWorkflowPause|GoalGuardWriteFailure)$' -count=2。TestGoalWorkflowPause 两次在 goal_workflow_test.go:262 报“工作流回执不可用”，TestGoalGuardWriteFailure 两次在 goal_guard_test.go:245 报 missing authorization。仅将 TMPDIR 设为 /private/var/folders 下的对应物理目录即通过。修后两种路径下重复同一命令均通过，internal/specrune 和 internal/cli 的 ^Test(Goal|WorkflowGoal) 定向回归均通过，TestWorkflowReceiptBindingRootAlias 和 TestWorkflowReceiptSymlink 也均通过。

## Findings（第 4 轮）

### F7
- R4 verified: 核对了 Fix3 的 Proof。core/internal/specrune/goal_guard_test.go:17 在建夹具前调用 realRootOf，生产路径校验未放宽。隔离 HOME 和 USERPROFILE，用 macOS 默认 /var/folders 与对应物理 /private/var/folders 目录分别运行 TestGoalWorkflowPause、TestGoalGuardWriteFailure、TestWorkflowReceiptBindingRootAlias 和 TestWorkflowReceiptSymlink，各重复两次均通过。两种路径下 internal/specrune 和 internal/cli 的 ^Test(Goal|WorkflowGoal) 也全部通过。

### F2
- R4 reopened: PRD:22 和 .specrune/spec/guides/agent-plugin-contract.md:203–205 要求逐项核实，示例标题不能截断清单。npm/cli/lib/goal-review.mjs:41–43 以 [^<>]* 判断独占一行的 HTML 标签，漏掉了属性引号内有大于号的合法标签。复现用 `## Acceptance Criteria\n- [ ] Write OK\n\n<code title="a > b">\n## Example\n</code>\n\n- [ ] Supply a separate guide\n`。Pandoc 的 GFM 读取给出两项，示例内标题保持原文。实际运行本树新编译的 CLI 和脚本 Pi，检查请求中只有 Write OK。仅提供 `AC1=result.txt:1 contains OK` 时，未提供指南或 AC2 仍通过复审、完成并归档。应当识别带引号的合法属性，边界无法判明时提示用户核对 PRD。补充只有 AC1 时不能归档的反例。

F1、F3、F4、F5、F6 维持已核实。已对照先前 Proof 与当前代码，复跑写入未应用、确认与回执丢失、轮数上限、绑定切换、待确认操作和错版备份等测试。另用 9a1600c1 的 Pi 入口和驱动模块实跑。旧驱动拒绝在途的新版暂停，新版按原三轮范围继续旧版红灯，缺少逐项证据的旧绿灯在收尾前停止。归档后置入早期复审备份，查询仍显示 done，省略完成步骤与评审结论。

本轮快照 20261227T060205Z-36e4df 中的八份正文与指定工作树逐份一致。git diff --check、变更 Go 文件的 gofmt -l、前台与打包模块的 node --check、Pi 与 OpenCode 技能副本比对通过。45 项 Node 测试、临时项目的 20 项离线 CLI 回归和上述四项补充接续检查通过。临时项目复用已有本地 Git 基线，未创建提交。另测的带引号 HTML 属性反例见 F2。已核对原生与共享边界、设计摘要及验收记录，未见待提升的取代关系。完整宿主回环和试装由协调会话验收。

默认目录下全仓另有七项既有失败。已对照 mac-default-all.log 和 base-default.1 至 .3 的记录，并在当前树隔离复跑。core/internal/specrune/skillsinstall_test.go:206,247、core/internal/cli/skills_copy_refresh_test.go:540,623 与 core/internal/cli/upgrade_installchannel_test.go:251,338,388 在默认路径下与基线同样失败，换物理目录后全部通过。三处测试和对应安装、更新逻辑都不在本次变更中，保留为全仓验证限制，未列作本轮 Goal 回归。

### Round 4
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料和 F7 修复。本轮重新打开 F2。
Reviewer: specrune-check
Operation: e861e2068fa27fb342253327eac4a0c3
Candidate: red
New: none
Verified: F7

Verdict: red

### F2
- Fix4 fixed: 按 GFM 识别独占一行的开闭标签、空白分隔的属性名和带引号或不带引号的值。扫描 HTML 块的结束标记时跳过完整开标签，避免将属性里的尖括号和闭标签当作示例边界。无法判断时提示核对 PRD 属性和引号或改用代码围栏。
  Proof: npm/cli/test/goal.test.mjs:260 独占一行的 HTML 标签允许属性含尖括号，示例标题不截断验收项，修前只得 Write OK，缺少 Supply a separate guide。docs/goal-guard/resilience.py:276 test_missing_evidence_after_quoted_html_attribute 经第 254 行调用真实 CLI，修前仅有 AC1 仍归档成功，触发 docs/goal-guard/hosts.py:74 退出码断言。修后请求含两项，缺 AC2 时暂停在 review，未落账或归档。resilience.py:282 test_ambiguous_html_attribute_stops_before_consent 在属性引号未闭合且含伪结束标记时，修前预览误报一项，修后授权前停止。86 项 Node 测试和 7 项离线 CLI 回归通过。4096 组合法属性由漏读 3072 组、误拒 128 组降至均为零，原 7488 组清单回归通过。

### F8 · major · npm/cli/lib/goal-runner.mjs:61
Evidence: 第四轮后协调会话补查。PRD:20–23 和 task-decomposition.md 的取活、依赖满足规则要求已完成的同父依赖不再阻塞。真实 CLI 创建父任务和三个串联子任务，每项单独启动和确认。第一项归档后，第二项已由 task next 判为 ready，但仍带第一项不在活跃树的告警。共享前台因存在告警而在授权前停止。
- R4 open: 可靠区分已完成且已归档的同父子任务与缺失、记录异常、跨父、歧义或未完成的任务。不要按提示文字过滤告警或放宽共享前台复核。补回归覆盖成功接续与不应推进的情况。

### F8
- R4 open: 同一反例也影响 DSH 原生 Goal 派发前的 task validate。第一项返回 ok=true，正常完成并归档后，第二项已绑定且在 ready 中，validate 却退出 1，报“依赖指向不存在的任务”。参见 plugins/dsh/skills/specrune-goal/SKILL.md:314、core/internal/specrune/ops.go:556 和 task-decomposition.md 的依赖表校验。复用同一条严格判断，保留悬空、跨父、歧义、取消等异常的校验错误和现有活跃树环检测。

### F8
- Fix4 fixed: core/internal/specrune/decompose.go:220、262、364 在活跃目录移走后按完整目录名核对归档。每次查询只建一次目录索引，先判重再读记录，只有唯一同父且 completed 或 done 的归档子任务免告警。已知未完成的依赖仍列入 waitingOn。core/internal/specrune/ops.go:574 复用该查找，并核对父任务仍列出双方。保留活跃树环检测、手动收尾和共享前台的依赖复核。
  Proof: core/internal/specrune/decompose_test.go:384 TestNextSubtasksArchivedDependency 修前 completed 与 done 均误报告警，修好取活后第 394 行仍报依赖不存在。docs/goal-guard/resilience.py:383 test_archived_dependency_chain 用真实 CLI 复现第二项 warnings 非空，修好取活后第 384 行调用第 405 行校验断言仍得退出码 1，期望 0。两处修复后，三项依次单独激活、校验、授权、评审、提交和归档，后项未提前启动。六个 CLI 依赖场景均通过，取消和同名残缺归档在授权前停止，提议中重开依赖未写目标或账本。两包定向 Go 测试、task lint 和 go vet 通过。

## Findings（第 5 轮）

### F8
- R5 verified: 核对 Fix4 的 Proof 与两次修前断言。core/internal/specrune/decompose_test.go:384,394 和 docs/goal-guard/resilience.py:383–384,405 分别捕获了同父前项归档后的误告警和误报依赖不存在。decompose.go:220–308,364–425 按完整目录名和唯一记录核对归属、终态，ops.go:574 另核对父任务列出的双方。定向 Go 回归通过。协调会话的六项 CLI 依赖回归通过，三项依次单独授权、校验与归档，取消、同名歧义和提议期间重开均阻止了推进。未放宽共享前台的无告警要求。

### F2
- R5 reopened: 核对 Fix4 的 Proof，含引号属性的原例和未闭合属性反例已通过。另有合法 GFM 清单仍会漏掉第二项，违反 PRD:22 与 guides/agent-plugin-contract.md:203–205。输入为 `## Acceptance Criteria\n- [ ] Write OK\n\n> ### Note\n<code>\n## Example\n</code>\n\n- [ ] Supply a separate guide\n`。实测 `pandoc -f gfm -t html` 输出两个复选项，引用块只包含三级标题，示例中的二级标题保留为代码。npm/cli/lib/goal-review.mjs:146 把引用块标题当成普通段落，第 127、59 行因而忽略下一行独占的开标签，第 137–139 行把示例标题当成验收节终点。实调生产函数 acceptanceCriteria 只得 Write OK。传给 review 的文件仅有 result.txt 内容 OK，验证成功且只有 `AC1=result.txt:1 contains OK`，返回的账本仍判通过且无未结项。应保留第二项，无法确认块边界时应在授权前提示检查空行或围栏。回归需同时保留普通段落内标签不截断清单的用例。

F1、F3–F7 维持已核实。对照前轮 Proof 和当前代码，复验无效提议、旧驱动隔离、轮数上限、错版备份、切换绑定、暂停与观察失效。已核对四端技能、原生与 TDD 步骤、打包清单及安装夹具。设计摘要已在本轮规范改动体现，无新增取代关系。

指定快照 20261227T064335Z-e612a1 的十份材料和原文相符，49 项非任务文件与派发清单逐项匹配。git diff --check 及 Pi、OpenCode 技能副本比对通过。隔离低优先级串行运行 31 项 Node 及 internal/specrune 的 11 项定向 Go 测试均通过。F2 新例为 Pandoc 与生产函数单例对照，本轮未执行该例的 CLI 归档。全仓检查、离线脚本、真实宿主回环与试装以协调会话证据为准。

### Round 5
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料及 F2、F8 修复。本轮重新打开 F2。
Reviewer: specrune-check
Operation: 36e27e1a4dc013903b4e122295c2f62a
Candidate: red
New: none
Verified: F8

Verdict: red

### F2
- Fix5 fixed: npm/cli/lib/goal-review.mjs:34–51、90–95、152–164 按列表层级区分普通段落、引用和脚注、标题及表格。独占标签后的示例标题、围栏和注释不再截断清单，普通段落和链接引用定义仍可延续行内标签。续行归属或表格边界不明时，在授权前提示加空行或改用代码围栏。
  Proof: npm/cli/test/goal.test.mjs:302 引用块后的独占 HTML 标签开启示例，示例二级标题不截断清单，修前只得 Write OK，缺少 Supply a separate guide。第 320 行普通段落缩进续行也漏掉 Two。docs/goal-guard/resilience.py:508 test_missing_evidence_after_blockquote_and_html 经第 254 行调用真实 CLI 与脚本 Pi，修前仅有 AC1 仍通过并归档，退出码 0 触发 docs/goal-guard/hosts.py:74 的断言。修后识别两项，缺 AC2 时暂停在 review，未落账或归档。resilience.py:514 test_ambiguous_html_after_continuation_stops_before_consent 修前预览成功且只报一项，修后授权前停止。33 项 Node 和两项 CLI 回归通过。协调会话复验 2160 组 GFM 对照，漏读从 504 降至 0，多读 0，保留原有 68 组明确提示。

## Findings（第 6 轮）

### F2
- R6 reopened: 已核对 Fix5 的 Proof 和 npm/cli/test/goal.test.mjs:302,320、docs/goal-guard/resilience.py:508,514。引用块、普通段落和边界提示的原例通过，既有 2,160 组对照中 2,092 组一致、68 组明确提示。另有原样 HTML 块仍会漏掉第二项，违反 PRD:22 与 .specrune/spec/guides/agent-plugin-contract.md:203–205。输入为 `## Acceptance Criteria\n- [ ] Write OK\n\n<pre>\n<textarea>demo</textarea >\n## Example\n</pre>\n\n- [ ] Supply a separate guide\n`。实测 `pandoc -f gfm -t json` 只产生一个二级标题，两个复选项之间是完整的 RawBlock。npm/cli/lib/goal-review.mjs:65,73,83 把普通 HTML 闭标签允许的尾部空白也用在原样块终止判断上，读到 `</textarea >` 就提前结束示例，继而在第 174–176 行将示例标题当作验收节终点。实调 acceptanceCriteria 只得 Write OK。传给 review 的文件只有 result.txt 内容 OK，验证通过且仅给出 `AC1=result.txt:1 contains OK`，返回的账本仍判通过且无未结项。应区分 GFM 原样块结束标记与普通 HTML 闭标签，保留两项或在边界不明时提前停止，补上缺 AC2 的反例。

F1、F3–F8 维持已核实。已按先前 Proof 核对无效写入与未知结果、旧版驱动和新版检查点、错版备份、评审上限、切换绑定、物理路径夹具和已归档依赖。核对了四端技能、正常与 TDD 流程、守卫复核、观察归属、打包清单和设计摘要，未见新的规范取代关系。

指定 check 快照 20261227T070434Z-47e7fe 的 10 份材料与原文一致，49 项非任务文件与派发清单和哈希一致。git diff --check 及 Pi、OpenCode 技能副本比对通过。隔离环境、低优先级串行执行前台、恢复、DSH、Pi 和 OpenCode 共 91 项 Node 测试，全部通过。新反例只对照 Pandoc 和生产模块，未执行 CLI 归档。Go、依赖链、50 轮及既有清单矩阵核对协调会话提供的日志，未重跑全仓、真实宿主或试装。中断的检查不计通过。

### Round 6
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料及 F2 Fix5。本轮重新打开 F2。
Reviewer: specrune-check
Operation: cacab19e87f16357e7b3c3c590bff1c2
Candidate: red
New: none
Verified: none

Verdict: red

### F2
- Fix6 fixed: npm/cli/lib/goal-review.mjs:70–78、85–115 区分普通闭标签和原样块的四种连续结束标记。允许异名和大小写混用，名称和右尖括号间有空格、制表符或换行时继续读取示例。保留完整属性值内的标记，若属性中的标记可能遮住验收标题或清单，则在授权前提示改用代码围栏。第 175–182 行复用顶层二级标题判断，缩进代码不能解除歧义。
  Proof: npm/cli/test/goal.test.mjs:347 原样 HTML 块内带空白的闭标签不能截断验收清单，修前只得 Write OK，缺少 Supply a separate guide。第 380 行属性中的结束标记可能遮住清单时，修前未抛错，修后提示围栏。docs/goal-guard/resilience.py:519 test_missing_evidence_after_spaced_raw_html_end 经第 254 行调用真实 CLI 与脚本 Pi，修前只报一项，仅有 AC1 仍通过复审并归档，退出码 0 触发 docs/goal-guard/hosts.py:74 断言。修后请求含两项，缺 AC2 时暂停在 review，未落账或归档。39 项 Node 测试和该 CLI 回归均通过。

## Findings（第 7 轮）

### F2
- R7 reopened: 已核对 Fix6 的 Proof、npm/cli/test/goal.test.mjs:347,380 和 docs/goal-guard/resilience.py:254,519。原例 `</textarea >` 已保留两项，单给 AC1 会报缺少逐项验收依据。但属性中的结束标记与示例混排仍会漏项，违反 PRD:22 及 .specrune/spec/guides/agent-plugin-contract.md:203–205。输入为 `## Acceptance Criteria\n- [ ] Write OK\n\n<pre title="</pre>">\n~~~md\n## Example\n~~~\n\n- [ ] Supply a separate guide\n</pre>\n`。把两行围栏替换为 HTML 块注释的开头与结尾也可复现。已核对协调会话的 Pandoc GFM 输出，两例均有两个复选项，示例标题分别位于代码块和注释中。npm/cli/lib/goal-review.mjs:92–98,175–182 在属性内遇到原样块结束标记后，仍将此类示例标题当成新节，把 otherSection 置真，随后跳过第二项。实调 acceptanceCriteria 两例均只得 Write OK。令验证通过，文件只有内容为 OK 的 result.txt，仅给 `AC1=result.txt:1 contains OK`，review 仍返回通过且未结项为空。边界不明时应在授权前提示使用代码围栏。复核真正章节边界时也须区分围栏、注释和其他示例块内的标题。

F1、F3–F8 维持已核实。对照先前 Proof 与当前代码，复核了提议校验和未知结果的区别、新旧检查点隔离、轮次上限、切换绑定、错版备份、物理目录夹具及已归档的同父依赖。核对了四端技能、原生与共享入口、普通与 TDD 步骤、回执匹配与丢失、打包清单及设计摘要，未发现额外的规范取代关系。

指定快照 20261227T072242Z-6faec0 的 10 份材料与原文一致，49 项非任务文件与派发清单及哈希相符。git diff --check 和 Pi、OpenCode 技能副本比对通过。低优先级串行运行 npm/cli/test/goal.test.mjs，39 项均通过。另用单进程 Node 核对 Fix6 原例及上述两例，未对新例执行 CLI 归档。核对协调会话的 Pandoc、Go、轮次、依赖、确认应答丢失、四端回环和离线试装日志，未自行重跑全仓或宿主。中断或仍在进行的验收未计入通过。

### Round 7
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料及 F2 Fix6。本轮重新打开 F2。
Reviewer: specrune-check
Operation: 00c85928b81163eec09486dd1e161547
Candidate: red
New: none
Verified: none

Verdict: red

### F2
- Fix7 fixed: npm/cli/lib/goal-review.mjs:85–109 在属性中的结束标记使原样块边界不明时，仅接受简单正文、明确的非验收二级标题及其单层示例清单。真正的结束标记须在纯闭标签行。第 183–201 行在该行后的首个空行前继续核对，防止把仍在 HTML 块里的标题或围栏当成真实边界。遇到复杂嵌套时在授权前提示使用代码围栏。
  Proof: npm/cli/test/goal.test.mjs:410 围栏和注释中的示例标题两例修前均未抛出预期异常，第 415 行真正闭标签在围栏内和第 431 行闭标签后紧接标题也未报错。docs/goal-guard/resilience.py:526 test_quoted_raw_end_with_fenced_heading_stops_before_consent 修前真实 CLI 预览只报一项并退出 0，触发 docs/goal-guard/hosts.py:74 断言。修后在预览时停止，未创建授权记录、目标文件或账本，未调用脚本模型。55 项 Node 测试和该 CLI 回归通过，直接标题和普通示例仍保留两项。

## Findings（第 8 轮）

### F2
- R8 reopened: 核对 Fix7 的 Proof 及 npm/cli/test/goal.test.mjs:410,415,431 和 docs/goal-guard/resilience.py:526。原样块属性与围栏、注释混排的原例均按预期提示，1,792 组歧义输入和 1,792 组加长围栏后的对照也符合预期。另有两种普通代码围栏仍会截断清单，违反 PRD:22 与 .specrune/spec/guides/agent-plugin-contract.md:203–205。两例均以 `## Acceptance Criteria\n- [ ] Write OK\n\n` 开始，以 `\n\n- [ ] Supply a separate guide\n` 结束。第一例中间是 `~~~md\n~~~\u3000\n## Example\n~~~`，第二行末尾为一个实际全角空格。npm/cli/lib/goal-review.mjs:181,209–211 的 trimEnd 删除了它，提前关闭围栏。第二例中间是 `Paragraph\n2. More\n   ~~~md\n## Example\n~~~`。第 9–19、215、221–223 行把普通段落内的 2. More 当成列表起点，把缩进三列的顶层围栏归到该列表下。读到顶格的示例标题时，第 190、209–213、226–227 行退出围栏并结束验收节。已核对协调会话的 Pandoc GFM 输出，两例的示例标题都在代码块内，两项均为任务清单。实调 acceptanceCriteria 两例均只返回 Write OK。验证通过、文件仅有内容为 OK 的 result.txt、只给 `AC1=result.txt:1 contains OK` 时，review 均判通过且未结项为空。应按 GFM 区分围栏允许的行尾空白及能打断段落的列表标记，无法判断时在授权前提示明确边界。补充缺 AC2 不能通过的两种反例。

F1、F3–F8 维持已核实。对照前轮 Proof 和当前代码核查了完整无效回复与未知结果、检查点版本和修订匹配、授权轮次上限、绑定切换、临时路径与已归档的同父依赖。另核对四端技能和打包清单、原生 Goal 与 Persistent 的授权边界、普通和 TDD 步骤、回执归属与丢失、设计摘要和现行规范，未见新增取代关系。

指定快照 20261227T073543Z-21afec 中的 10 份清单材料与原文一致，49 项非任务文件与派发清单及哈希相符。git diff --check 和 Pi、OpenCode 技能副本比对通过。低优先级串行运行 npm/cli/test/goal.test.mjs，55 项全部通过。新增反例使用单进程 Node 对照生产模块，未执行 CLI 归档。已核对协调会话的 GFM 对照、默认路径 Go 回归、43 项定向竞态、轮数、依赖链、16 项确认丢失、四端宿主回环及此前完整试装日志。未自行重跑全仓、真实宿主或试装，中断及未完成的验收不计通过。

### Round 8
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料及 F2 Fix7。本轮重新打开 F2。
Reviewer: specrune-check
Operation: ae5235c9f4778cb1d9e49a5dcaca9375
Candidate: red
New: none
Verified: none

Verdict: red

### F2
- Fix8 fixed: npm/cli/lib/goal-review.mjs:9–29、191–202、226–251 只移除行尾 ASCII 空格和制表符，闭合围栏须同符号且足够长。同层普通段落只允许非空无序项或起始编号为 1 的有序项打断。第 41–61、206–209、262–266 行保留列表正文省略缩进前的层级。引用、脚注续行归属不明且影响重新缩进或编号时，在授权前提示对齐缩进或加空行。
  Proof: npm/cli/test/goal.test.mjs:442、447 的全角行尾空格和段落内 2. More 两例修前都只读到 Write OK，缺少 Supply a separate guide。第 504、510 行的列表续行分别漏读和多读第二项，第 516、524 行引用续行边界不明时未报错。docs/goal-guard/resilience.py:532、536 经第 254 行运行真实 CLI 和脚本 Pi，修前只给 AC1 仍通过复审并归档，退出码 0 触发 docs/goal-guard/hosts.py:74 断言。修后两例都传入两项，缺 AC2 时暂停在 review，未落账或归档。66 项 Node 测试和上述两项 CLI 回归通过。

## Findings（第 9 轮）

### F2
- R9 reopened: 已核对 Fix8 的 Proof，含 npm/cli/test/goal.test.mjs:442,447,504,510,516,524 和 docs/goal-guard/resilience.py:254,532,536。原围栏、段落内编号及列表续行反例已通过。另有同一行中复选框后继续嵌套列表时漏掉验收项，违反 PRD:22 和 .specrune/spec/guides/agent-plugin-contract.md:203–205。输入为 `## Acceptance Criteria\n- [ ] 1. Write OK\n      - [ ] Supply a separate guide\n`，末行前有六个 ASCII 空格。也可将首项改为 `- [ ] - [ ] Write OK`。实测 pandoc -f gfm -t html 两例均在 Write OK 下保留带复选框的 Supply a separate guide，后一例两个具名条目各自有复选框。npm/cli/lib/goal-review.mjs:9–26,236–262 在首个复选框处结束列表解析，仅保留第 2 列作为列表正文起点。下一行相对该列缩进 4 列，第 221–225 行按缩进代码跳过。实调 acceptanceCriteria 分别只得到 `1. Write OK` 和 `- [ ] Write OK` 一项。文件仅有内容为 OK 的 result.txt、验证通过、仅提供 `AC1=result.txt:1 contains OK`，两例的 review 均给出通过且无未结项。应保留嵌套的真实条目，若无法判断复选框后的嵌套结构，在授权前提示拆行并明确层级。补充缺少第二项依据不能通过的反例。

F1、F3–F8 维持已核实。对照先前 Proof 和当前代码复核了完整无效回复与未知结果、检查点版本和修订、轮数上限、切换绑定、物理目录夹具和同父归档依赖。已核查原生 Goal 与 Persistent 的授权边界、四端入口、普通及 TDD 流程、回执归属和补记、打包清单及设计摘要，未发现额外的规范取代关系。

指定快照 20261227T075615Z-5e2c1f 的 10 份清单材料和三份任务正文与原文一致，49 项非任务文件与派发清单及哈希相符。git diff --check 和 Pi、OpenCode 技能副本比对通过。低优先级串行运行 npm/cli/test/goal.test.mjs，66 项全部通过。新例只对照 Pandoc GFM 和生产模块，未执行 CLI 归档。核对协调会话的围栏、结构及嵌套对照，最终 4,680 组围栏中 4,536 组一致、144 组提示，23,040 组结构中 19,416 组一致、3,624 组提示。另核对 Go 回归、竞态、依赖、轮数、确认丢失、四端回环、排版提示后接续及此前完整试装日志。未自行重跑全仓、真实宿主或试装，中断及未完成的验收不计通过。

### Round 9
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含未跟踪源码、测试、任务材料及 F2 Fix8。本轮重新打开 F2。
Reviewer: specrune-check
Operation: 7884eac76d84bb49132532ca06a09e93
Candidate: red
New: none
Verified: none

Verdict: red

### F2
- Fix9 fixed: npm/cli/lib/goal-review.mjs:8–31、155–168 区分复选框所属的有序与无序项，复用列表、围栏、HTML 和段落规则识别无序项复选框后同一行开启的块。第 223–228、262、281–294 行在判断缩进代码前核对后续行，保留独立编号、普通正文和层级明确的子清单。已进入附加块且归属不明时，在授权前提示拆成独立清单或先写普通正文。
  Proof: npm/cli/test/goal.test.mjs:537、547、574 修前对复选框后接编号、围栏及省略缩进的续行都未抛出预期异常。docs/goal-guard/resilience.py:543 使用真实 CLI 和脚本 Pi，修前仅给 AC1 仍确认评审通过并完成归档，第 552 行同一行两个复选框时预览只报一项。两例均以退出码 0 触发 docs/goal-guard/hosts.py:74 断言。修后在授权前停止，未调用模型，任务仍在原位，未写目标文件或评审账本。70 项 Node 和两项 CLI 回归通过。协调会话的 11,232 组 GFM 对照中，普通写法 5,616 组全部一致，带附加列表的写法 3,816 组一致、1,800 组明确提示，无静默漏读或多读。

## Findings（第 10 轮）

### F2
- R10 verified: 已核对 Fix9 的 Proof 和 npm/cli/test/goal.test.mjs:537,547,574、docs/goal-guard/resilience.py:543,552。npm/cli/lib/goal-review.mjs:163–168,223–228,281–294 先核对复选框后同一行开启的块和续行归属，再决定是否忽略缩进代码。独立调用生产函数，编号和第二个复选框两种原例都要求拆行，明确的子清单、先前的引用、围栏及段落编号对照均读到两项。仅给 AC1 或为 AC2 引用不存在的行号都不能通过。协调会话的真实 CLI 回归确认两种原例都在授权前停止，未调用脚本模型，未写目标文件或账本，任务留在原位。

F1、F3–F8 维持已核实。对照原 Proof 与当前实现，复核了完整无效提议和未知结果、旧驱动隔离、轮次上限、绑定切换、错版检查点、物理路径夹具和同父归档依赖。已核对 Codex Goal、Persistent 与 DSH 原生调度边界，四端终端授权，普通和 TDD 流程，回执归属及补记，打包清单和设计摘要。未发现新增的规范取代关系。

指定快照 20261227T081219Z-912ba9 中 10 份清单材料和 3 份任务正文与原文一致。49 项非任务文件与派发清单和哈希相符。git diff --check 和 Pi、OpenCode 技能副本比对通过。独立低优先级串行运行前台 70 项和恢复 12 项 Node 测试，全部通过。核对协调会话的 16 项工作流和 40 项异常回归、11,232 组复选框排版对照、16 项确认应答丢失、默认路径 Go 回归、43 项定向竞态及此前四端回环与完整离线试装记录。未自行运行全仓、真实宿主或试装。中断的试装与尚未完成的新包验收不计通过。

### Round 10
Diff: 9a1600c188550465236cc1e78307b2fcbfc83454 至 goal-workflow-fit 当前工作树，含 42 项已跟踪变更、7 项未跟踪源码与测试、任务材料及 F2 Fix9。
Reviewer: specrune-check
Operation: 652b3174d2259b25bddd365889a6ddbc
Candidate: green
New: none
Verified: F2

Verdict: green
