# Review ledger

## Findings

### F1 · blocker · npm/cli/lib/goal-review.mjs:414
Evidence: PRD 验收第 1 项、req:guides/agent-plugin-contract#goal-guard 要求局部可选只约束相应文件。用 docs/goal-guard/contracts.py 的 DeliveryContract 离线 Pi 夹具，验收项为「交付 result.txt、notes.md（可选）和guide.md。」。四个文件 result.txt、notes.md、guide.md、extra.md 均已选。前一文件后面有括注时 joined 为假，和guide.md 被当成文件名。预览只列 result.txt，配置只声明 result.txt 也被接受。只给出 result.txt:1 的回复实际走到 confirmed archive，HEAD 只提交 result.txt，guide.md 不存在。仅在「和」后补空格即可识别指南。
- R1 open: 保留局部括注之后的并列路径，验证有授权时要求逐文件引用、缺少授权时拒绝、声明不能漏项。

### F2 · blocker · npm/cli/lib/goal-review.mjs:439
Evidence: PRD 验收第 1 项。与 F1 使用相同文件范围和回复，验收项为「交付 result.txt，可选 notes.md，guide.md 和 extra.md 都必须存在。」。第 329 行未识别「都必须存在」，第 442 行的可选状态覆盖后一整组。去掉「都」也只恢复了 extra.md。原句预览、仅声明 result.txt 的预览均只列 result.txt，实跑 confirmed archive，提交仅含 result.txt。两个并列文件都没有交付。
- R1 open: 对明确作用于后一组的必交条件核对整组。若无法确定分组，授权前提示拆分，不能把两份文件都当可选。

### F3 · major · npm/cli/lib/goal-review.mjs:396
Evidence: PRD 验收第 3 项、req:core/disk-format#goal-guard。用 docs/goal-guard/reliable.py 的 Reliable 夹具，设置「交付 README」，原参数增加 --file README，写入并引用 README:1，执行到 --steps 2 再用夹具 legacy_checkpoint() 生成缺 selection、locations、requirements 的 v2 记录。预览列出 README，但 goal-runner.mjs:284 以空 writable 查询时，裸路径模式要求扩展名。status 显示 completed=review、verdict=green、recovery=resume，同一现场用完整原参数 resume 立即拒绝「缺少原逐项交付依据」。改为「README 必须存在」同样复现，带反引号的「交付 `README`」能正确显示 inspect。
- R1 open: 缺原选择信息时也应识别该明确文件要求，提示核实。保留无文件要求的旧运行可用原参数恢复的对照。

## Rounds

### Round 1 — 2026-12-27
Diff: working tree vs f3a68a43，含未跟踪 docs/goal-guard/contracts.py 与指定任务工件，goal-review.mjs e2fd0162、goal-runner.mjs c978adfb
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Checks: git diff --check、变更文件 node --check 与 gofmt、Go 定向 vet 和测试、52 个 Node 用例、contracts.py 8 个测试（含四端离线 PTY）、reliable.py 8 个定向测试、当前源码构建的原生程序 10 个隔离测试均通过。三项反例另在临时项目复现。未运行全量门禁或真实模型。
Verdict: red

### F3
- Fix1 fixed: npm/cli/lib/goal-runner.mjs:237–238,283–289 在需要核实评审依据、清单有验收项且旧记录未保存文件范围时提示 inspect，保留已完成步骤，不显示绿灯。完整原参数仍可核实接续，已发生的操作仍能补确认。npm/cli/lib/goal-work.mjs:194–200 去掉按空范围猜测旧文件的参数。
  Proof: 修复前运行 docs/goal-guard/reliable.py:273,276,279 的 test_legacy_bare_readme、test_legacy_bare_license、test_legacy_extensionless_subpath，三例预览均列出指定文件，随后在旧检查点查询断言（修前第 238 行，现第 236 行）得到 'resume' != 'inspect'。修复后 12 项离线终端测试通过，包括第 282、286 行纯文字与无验收项旧任务实际恢复和归档，以及已提交操作只补确认。

### F1
- Fix1 fixed: npm/cli/lib/goal-review.mjs:373–391,394–412,470–483 将前项的局部后缀与下一项路径分开。括注内的排除指令按独立作用域处理，闭括号后恢复原来的并列交付要求，兼容有无反引号与中文路径。
  Proof: npm/cli/test/goal-deliverables.test.mjs:385 “局部括注后紧邻连词的路径仍属于原交付清单”修前 deepEqual（原 392 行，现 395 行）对“交付 result.txt、notes.md（可选）和guide.md。”只得 result.txt，缺 guide.md。补测“交付 result.txt（不要修改 notes.md）和guide.md。”在中间版本同样失败。修后识别两份，拒绝漏授权、漏声明或只引用 result.txt 的绿灯，保留补确认清单。

### F2
- Fix1 fixed: npm/cli/lib/goal-review.mjs:322–342,394–437 按并列关系和分句给路径分组。必交后缀核对当前组，局部括注只约束当前路径，有明确复数标记时约束整组。前一组的可选或禁止条件不覆盖后一组必交要求。
  Proof: npm/cli/test/goal-deliverables.test.mjs:411 “后一分句的并列必交条件覆盖整组文件，不继承可选或排除前缀”修前 deepEqual（原 417 行，现 424 行）对“交付 result.txt，可选 notes.md，guide.md 和 extra.md 都必须存在。”只得 result.txt，缺 guide.md 和 extra.md。第 448 行“括注的显式复数限定作用于同组文件，单项括注不能改掉其他要求”在中间版本对（均可选）仍多列 result.txt。修后含逐份漏选、错引、声明冲突和可选组对照，Node 24 串行运行 goal-deliverables、goal-acceptance、goal-reliable 共 64 项通过。

### F1
- R2 verified: 核对 Fix1 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:385–409，重跑通过。原句预览列出 result.txt 和 guide.md，省略指南授权或声明均报 AC1 与 guide.md，只引用结果文件不能评审通过。局部括注中的排除指令不再遮住后面的并列路径。

### F2
- R2 reopened: Fix1 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:411–459 相符，原句「都必须存在」已通过。但「交付 result.txt，可选 notes.md，guide.md 和 extra.md 必须都存在。」仅调整了「都」的位置，npm/cli/lib/goal-review.mjs:329–334,420–428 仍把两个明确必交的文件归入上一组可选项。「交付 `result.txt`，可选 `notes.md`，`guide.md` 必须包含示例。」也会漏掉指南。用 docs/goal-guard/contracts.py 的 Pi 离线夹具选中各句所有文件，两例自动预览及只声明 result.txt 的预览均只列 result.txt。只写入和引用 result.txt:1 实跑均 confirmed archive，HEAD 仅提交 result.txt。按 PRD 验收第 1 项，明确必交分句不能静默继承上一组可选状态。无法确定范围时应在授权前提示拆分。

### F3
- R2 verified: 核对 Fix1 的 Proof 与 docs/goal-guard/reliable.py:224–290,312–328。旧检查点缺原文件范围时，README、LICENSE、docs/notice 三例均显示 completed=review 和 recovery=inspect，未给出通过结论，查询不改检查点、快照或回执。纯文字和无验收项两例仍可用原参数恢复至归档。已提交的操作仅确认一次，证据不足时不继续完成。

### F4 · blocker · npm/cli/lib/goal-review.mjs:465
Evidence: PRD 验收第 1 项。验收项「交付 result.txt，文件 README 必须存在。」明确写明文件。未选 README 时，named 只接受路径后接句末、标点或部分连词，空格后的必交要求导致整条路径未被匹配。同样遗漏「文件 docs/notice 必须存在」。用 Pi 夹具仅选 result.txt，普通预览和只声明 result.txt 的配置预览都成功。只写入和引用 result.txt:1 即 confirmed archive，HEAD 没有 README。选中 README 或把 README 用反引号括起后则能识别。
- R2 open: 识别有明确文件指示且带后置必交要求的无扩展名路径，授权缺失时明确指出 AC 编号和文件。保留字段名与输出值的对照。

### F5 · blocker · npm/cli/lib/goal-review.mjs:336–341
Evidence: PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard。Pi 夹具选中 result.txt、guide.md 和 notes.md。验收项「交付 result.txt，guide.md 不能存在。」的配置只声明 result.txt 时反而报「AC1 的交付声明遗漏了必交文件 guide.md」，把 guide.md 加入声明后可启动，写入并引用两份文件即 confirmed archive，git show HEAD:guide.md 返回 Usage。仅把「不能存在」换成「不得存在」就能拒绝冲突。直接调用 deliverables 时，「guide.md 是可选的」也会误判必交，而「guide.md 可选」正确。
- R2 open: 明确禁止存在的文件不能成为必交目标。核对同义否定及可选后缀，保留「不能为空」「不能缺少」等必交要求。

### F6 · blocker · npm/cli/lib/goal-review.mjs:471–474,502–513
Evidence: PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 要求声明不能违反明确排除项。Pi 夹具同 F5。AC1 为「交付 result.txt，guide.md 不得存在。」，AC2 为「交付文档。」。把 guide.md 声明在 AC1 会报冲突，改用 {"AC1":["result.txt"],"AC2":["guide.md"]} 则预览成功。按映射分别引用两份文件后实际 confirmed archive，HEAD 含被禁止的 guide.md。当前仅比较同一编号下的 requested，已识别的禁止存在条件在另一项失效。
- R2 open: 对明确禁止存在或创建的路径核对整个生效声明，冲突在授权前指出涉及的验收项与文件。保留局部可选在不同要求下的独立含义。

### Round 2 — 2026-12-27
Diff: working tree vs f3a68a43，含未跟踪 docs/goal-guard/contracts.py 与指定任务工件，goal-review.mjs 4a606dd9、goal-runner.mjs d75949e9
Reviewer: specrune-check
Candidate: red
New: F4, F5, F6
Reopened: F2
Verified: F1, F3
Checks: git diff --check、变更文件 node --check 与 gofmt、定向 Go vet 和测试均通过。Node 24 串行 66 项、contracts.py 与 reliable.py 定向 14 项、当前源码构建的原生程序 9 项隔离测试均通过。另在临时下游项目用真实 CLI 和离线 Pi 回复复现以上问题。全量门禁、整包与完整跨版本矩阵留给主会话。未调用真实服务或模型。
Verdict: red

### F2
- Fix2 fixed: npm/cli/lib/goal-review.mjs:322–358,416–472 按语气和并列关系判定单项或整组的内容要求。区分正文引用和紧接下一路径的创建操作。逗号后仅靠前项继承的可选分句若另有不明正文，授权前提示拆分。
  Proof: npm/cli/test/goal-deliverables.test.mjs:501 “必交条件按语气作用于分句，不依赖内容动词或复数标记位置”修前 deepEqual（原 514 行，现 523 行）对“必须都存在”只得 result.txt，漏掉 guide.md、extra.md。中间版本也复现“都要交付”、内容要求后跟路径和“不能存在错误”的漏判。修后核对完整映射、补确认、缺授权和漏声明。第 573、581 行保留后一操作的独立含义，遇到不明正文显式要求拆分。

### F4
- Fix2 fixed: npm/cli/lib/goal-review.mjs:475–488,504,523–543 依据文件指示和完整后置条件识别未选择的无扩展名路径，含紧邻中文、括注和并列场景。
  Proof: npm/cli/test/goal-deliverables.test.mjs:531 “有文件指示的无扩展名路径保留其后置要求，未选时不能跳过”修前 throws（原 527 行，现 537 行）对“文件 README 必须存在”未抛异常。修后 README、docs/notice 等未选路径均报 AC1 和 --file，补确认保留完整要求。第 461 行及其后的字段、输出文本、函数和普通英文对照通过。

### F5
- Fix2 fixed: npm/cli/lib/goal-review.mjs:338–380,445–468,544–553 分开识别禁止存在或创建、局部可选或无需修改、内容必交。仅将明确禁止的路径及编号交由 goal-work.mjs:199–207 核对普通和测试可写范围。
  Proof: npm/cli/test/goal-deliverables.test.mjs:545 “禁止存在或创建和局部可选均不能被本项声明覆盖，只有明确禁止传给写入检查”修前 deepEqual（原 546 行，现 562 行）对“guide.md 不能存在”多列 guide.md。npm/cli/test/goal-reliable.test.mjs:268 在第 277 行修前未抛预期异常，修后普通与测试可写项都拒绝，含大小写别名。可选、无需修改及“不能为空”“不能存在错误”各自保持预期。

### F6
- Fix2 fixed: npm/cli/lib/goal-review.mjs:544–569 在合并自动识别和声明后统一核对明确禁止的文件。goal-work.mjs:194–214、goal-runner.mjs:164–169 对旧操作补确认延迟报告冲突，申请后续许可前仍拦截。
  Proof: npm/cli/test/goal-deliverables.test.mjs:589 “明确禁止与整份交付清单核对，声明和自动识别都不受验收顺序影响”修前 throws（原 562 行，现 594 行）对 AC1 禁止、AC2 声明 guide.md 未抛异常。npm/cli/test/goal-reliable.test.mjs:286 修前第 301 行也未抛预期异常。修后正反顺序、显式与自动清单均拒绝，核对补确认与拒绝继续执行。Node 24 串行运行 goal-deliverables、goal-acceptance、goal-reliable 共 74 项通过。独立交付矩阵从 414 项中失败 171 项到全部通过，另 384 组并列和括注组合通过。

### F1
- R3 verified: 再核 Fix1 的 Proof、npm/cli/test/goal-deliverables.test.mjs:385–409 和 contracts.py 的并列预览。原句仍要求 result.txt、guide.md，两份文件缺授权、声明或正确引用均不能通过。

### F2
- R3 verified: Fix1、Fix2 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587 相符，串行重跑通过。原句及「必须都存在」「必须包含示例」均核对必交文件。离线 Pi 仅交 result.txt 时，内容要求的用例停在 review，未写通过记录或提交。

### F3
- R3 verified: 再核 Fix1 的 Proof 与 docs/goal-guard/reliable.py:224–290,312–360。README、LICENSE、docs/notice 旧记录均提示 inspect 且不改快照、检查点或回执。无交付文件要求的对照可用完整原参数接续。旧提交只补确认，缺依据的待确认通过结论不放行。

### F4
- R3 reopened: Fix2 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:531–543 相符，原句已修。但 npm/cli/lib/goal-review.mjs:475–481,523–533 仍用特定后缀筛掉有文件指示的无扩展名路径。用 docs/goal-guard/contracts.py 的 DeliveryContract 临时项目，分别写「交付 result.txt，文件 README和LICENSE 必须存在。」和「交付 result.txt，文件 README 中必须包含示例。」。仅选 result.txt，自动预览及只声明 result.txt 的配置预览均只列 result.txt。只写入与引用该文件，两个运行均 confirmed archive，HEAD 仅有 result.txt 的变更。前一句只在「和」两边补空格即要求补选 README。按 PRD 验收第 1 项和 req:guides/agent-plugin-contract#goal-guard，这两种明确文件要求应核对授权或在授权前要求拆分。

### F5
- R3 reopened: Fix2 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:545–571 及 goal-reliable.test.mjs:268–284 相符，原句「不能存在」已拒绝冲突。但 npm/cli/lib/goal-review.mjs:325–343,445–468 以整段条件匹配否定动作，没有分开处理并列动作或尾注。用同一离线 Pi 夹具，分别写「交付 result.txt，guide.md 不得创建或修改。」和「交付 result.txt，guide.md 不得存在（旧版已废弃）。」。选中 result.txt、guide.md、notes.md，自动预览均把 guide.md 列为必交。配置声明结果和指南后仍可启动，写入并引用两份文件均 confirmed archive，HEAD 含 guide.md。PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 要求拦截明确禁止的文件，不能回落为必交。

### F6
- R3 verified: 核对 Fix2 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:589–608、goal-reliable.test.mjs:286–306。已识别的禁止路径跨项检测不依赖顺序。离线 Pi 将被禁止的 guide.md 改在 AC2 声明仍拒绝预览和启动，局部可选的对照可正常归档。F5 的问题发生在识别禁止条件之前。

### F7 · blocker · .pi/skills/specrune-goal/SKILL.md:26, .opencode/skills/specrune-goal/SKILL.md:22
Evidence: PRD 验收第 5 项、req:guides/testing-guidelines#surface-wording。项目副本仍为旧文案，缺少按 AC 补充声明、compatibilityIssue 和旧记录完整原参数提示。Node 24 运行 node --test --test-concurrency=1 --test-name-pattern='项目技能同源|受管安装、包和项目' plugins/pi/test/package.test.mjs plugins/opencode/test/goal.test.mjs，两项均在 strictEqual 失败，断言位于 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19。
- R3 open: 同步两个受版本控制的项目技能副本与本次变更的插件源，保留同源断言并复跑。

### Round 3 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py，goal-review.mjs 049c61c1、goal-runner.mjs 24fb4853
Reviewer: specrune-check
Candidate: red
New: F7
Reopened: F4, F5
Verified: F1, F2, F3, F6
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 与测试通过。Node 24 串行 Goal 86 项、离线 contracts.py 与 reliable.py 定向 19 项、临时构建原生程序的 9 项隔离测试通过。另复现 4 个错误归档和 2 项同源测试失败。全量门禁、完整四端、跨版本及打包由主会话核实。未调用真实模型或改动用户安装。
Observation: plugins/codex/goal-runtime/main.go:215–247 在首次登记前复核了指针、分支和任务身份。用 test_isolation.py 的 pause_cli("task doc") 挂起首次 pin，分别给 .specrune/workflow.md 或 .specrune/config.yaml 追加一行注释再继续。两次都返回 running，同一原生入口立即查询均报 task instance, scope, CLI, config or workflow changed，共享预览报 legacy。基线也在取 doc 之前读取两份文件。这里保留了完整记录且拒绝继续，属于既有的并发改动边界，未计入空占位回归。建议首次发布前复核已采集的两项指纹。
Verdict: red

### F8 · major · plugins/codex/goal-runtime/main.go:215–247
Evidence: 第三轮观察指出，首次登记等待 task doc 时更新 workflow.md 或 config.yaml，pin 返回 running，随即 status 拒绝，shared preview 被互斥记录阻挡。旧版也存在这个时间窗口。按验收第 4 项与 req:codex-host 的首次占用约定，本次在已有的发布前核对中一起验证工作流和配置。
- R3 open: 复用原生已采集的指纹，在锁内发布之前核对。变动时拒绝首次登记，保持已有历史保护，不能在会话锁内嵌套调用 CLI。用暂停的真实 CLI 和共享预览做对照。

### F7
- Fix3 fixed: .pi/skills/specrune-goal/SKILL.md:26–32 和 .opencode/skills/specrune-goal/SKILL.md:22–28 已逐字同步各自插件源，补全逐项交付声明、兼容性提示和旧检查点按完整原参数接续的说明。保留原同源断言，未更改用户安装。
  Proof: Node 24.22.0 运行 node --test --test-concurrency=1 --test-name-pattern='项目技能同源|受管安装、包和项目' plugins/pi/test/package.test.mjs plugins/opencode/test/goal.test.mjs，修前 plugins/pi/test/package.test.mjs:71 与 plugins/opencode/test/goal.test.mjs:19 均在 strictEqual 失败，修后原命令 2 项通过、0 跳过。两份副本各自与插件源 cmp 一致。

### F8
- Fix3 fixed: plugins/codex/goal-runtime/main.go:244–251 在既有会话锁内、首次发布前复核工作流和配置指纹。复用 plugins/codex/goal-runtime/guard.go:122–124,139–147,155–169 的文件读取逻辑，区分配置缺失与空文件。锁内不再调用 SpecRune CLI，旧记录和互斥规则不变。
  Proof: plugins/codex/test/goal/test_isolation.py:264,267 的 test_workflow_change_during_first_pin 和 test_config_change_during_first_pin 暂停真实 task doc 并分别修改两份文件。修前均在第 255 行 assertNotEqual 失败，退出码为 0 且返回 running。修后第 255–262 行均通过，拒绝登记且没有原生目录，恢复原文件后共享预览返回 consent，原参数重试 pin 和 status 均返回 running。定向隔离测试 15 项、Go TestGuard 与 TestFirstPin、go vet、gofmt 和 git diff --check 均通过。

### F4
- Fix3 fixed: npm/cli/lib/goal-review.mjs:376–392,447–469,534–547,561–599 先按显式文件标记与相邻并列关系保留完整路径，再分开处理位置短语和后置要求。普通词、输入、字段与备选对照不增加交付要求。
  Proof: npm/cli/test/goal-deliverables.test.mjs:610 “文件标记保留整组无扩展名路径，位置、空格和后置条件不影响授权”修前 throws（原 626 行，现 628 行）对“文件 README和LICENSE 必须存在”未抛异常。修后有无授权、自动与显式映射、单个漏选、补确认均符合预期。离线 Pi 在修前 049c61c1 的 docs/goal-guard/contracts.py:51,115（原 114 行）对紧邻并列及“文件 README 中必须包含示例”均得到 0 == 0，只预览 result.txt。修复后终端用例通过，完整选择与声明的预览列出全部路径。

### F5
- Fix3 fixed: npm/cli/lib/goal-review.mjs:322–410,415–424,473–493 前后置禁令共用动作与宾语判断，区分文件本身和内容约束。保留并列动作，按括注层级找分句边界，无法判断的否定语气提示拆分。明确禁止的路径继续参加整份清单的冲突检查。
  Proof: npm/cli/test/goal-deliverables.test.mjs:651 “禁止动作逐个作用于同一文件或文件组，前置、后置、括注和尾注保持一致”修前 deepEqual（原 659 行，现 669 行）对“guide.md 不得创建或修改”多列 guide.md。中间版本第 669 行对“不得存在（旧版 v1.0，已废弃）”也多列了指南。第 679 行的内容约束测试修前在原 674 行（现 684 行）错误要求拆分。离线 Pi 修前 docs/goal-guard/contracts.py:51,140（原 139 行）两条禁令均得 0 == 0，预览可交付被禁的指南。修复后终端用例通过。最终 742f8b38 上 Node 24 串行执行 goal-deliverables、goal-acceptance、goal-reliable 共 77 项通过。第三轮矩阵从 92 项中失败 52 项到全部通过，另 414、28、384、440 组回归通过。

### F1
- R4 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409。原括注、紧邻中文连词和括注内排除指令均保留后续 guide.md，缺少授权、声明或引用均被拒绝。无扩展名路径的候选识别另见 F4。

### F2
- R4 verified: Fix1、Fix2 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587 一致。测试覆盖了「都必须存在」「必须都存在」和「必须包含示例」的原分组及错引反例。语气词之后有软换行的识别问题与否定条件同因，统一记录在 F5。

### F3
- R4 verified: 核对 Fix1 的 Proof，重跑 docs/goal-guard/reliable.py:224–360 的旧检查点和损坏依据测试。README、LICENSE、docs/notice 缺原范围都提示 inspect 且未显示通过，快照索引、检查点和回执未变。完整原参数可恢复纯文字与无清单的对照。旧提交仅补确认一次，证据不足时不推进。

### F4
- R4 reopened: Fix2、Fix3 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649 及 docs/goal-guard/contracts.py:106–122 相符。原紧邻并列和位置短语已识别。但「交付 result.txt，文件 README（可选）和 LICENSE 必须存在。」只选 result.txt 时，npm/cli/lib/goal-review.mjs:579–584 将「（可选）和」整体当作连接词判断，未先分离局部括注，未选的 LICENSE 在分组前就被丢弃。用 docs/goal-guard/contracts.py 的 DeliveryContract 隔离 Pi 项目，普通预览及只声明 result.txt 的预览均只列 result.txt。仅写入和引用 result.txt:1 即 confirmed archive，git show --name-only HEAD 只有 result.txt。选中 LICENSE 时则列为必交。按 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard，局部可选不应影响后一文件的授权检查。未确认范围时应在授权前提示拆分。

### F5
- R4 reopened: Fix2、Fix3 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712、goal-reliable.test.mjs:268–284 及 docs/goal-guard/contracts.py:133–145 相符。并列动作及已有尾注反例已修。npm/cli/lib/goal-review.mjs:326–329,376–409 去掉语气词后没有处理余下的空白，否定标记偏移非零时直接返回，未识别的后置要求会继承前项。按 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard，明确禁令、必交条件和局部可选不能因此反转。
  Evidence: 用 DeliveryContract 隔离 Pi 项目，选中 result.txt、notes.md、guide.md 和 extra.md。「交付 result.txt，guide.md 和 extra.md 都 不得创建。」自动及配置预览均将后两份列为必交，写入并引用三份文件实际 confirmed archive，HEAD 含两个被禁文件。只去掉「都」后的空格即可正确禁止。另两例「交付 result.txt，guide.md 绝对不得存在。」和「交付 result.txt，guide.md（可选，仅供参考）。」均把指南列为必交，含指南的声明获得授权并提交归档。相反，在「交付 result.txt，请勿修改 notes.md，guide.md 和 extra.md 都」后接缩进两格的普通续行「必须存在。」时，自动和仅声明 result.txt 的预览均漏掉两份必交文件，单独写入和引用 result.txt 也 confirmed archive。应统一处理空白、语气和括注中的明确限定，无法判断时提示拆分。

### F6
- R4 verified: 核对 Fix2 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:589–608、goal-reliable.test.mjs:286–306。已识别禁令跨项核对不受顺序影响，冲突时只允许核实已发生动作，不得确认通过或开始下一步。F5 在生成全局禁止清单以前出错。

### F7
- R4 verified: 核对 Fix3 的 Proof，Pi 和 OpenCode 项目技能分别与插件源 cmp 一致。用 Node 24.22.0 重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 对应同源用例，两项均通过、无跳过。

### F8
- R4 verified: 核对 Fix3 的 Proof、plugins/codex/goal-runtime/main.go:230–251 和 guard.go:122–169。临时构建本轮原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。两种改动均拒绝登记，没有原生占位，恢复原文件后共享预览为 consent，原生重试 pin 和 status 均为 running。锁内比对原指纹时没有重新调用 SpecRune CLI。

### Round 4 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py，goal-review.mjs c2250938、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8
Checks: git diff --check、变更文件 node --check 和 gofmt、Go 定向 vet 与测试通过。Node 24 串行 Goal 90 项及同源 2 项、原生隔离 12 项、reliable.py 定向 11 项均通过。额外五个临时下游项目用真实 CLI、离线 Pi 回答复现以上错误归档。完整 DeliveryContract、四端、全量门禁、跨版本与打包由主会话核实。未调用真实模型或改动用户安装。
Verdict: red

### F4
- Fix4 fixed: npm/cli/lib/goal-review.mjs:486–531,624–644 将路径之间的正文分成前一项的局部限定和剩余连接词。识别未选文件与分组使用同一切分。并列动作或内容中的裸词在没有独立要求时留在原谓语中，明确的文件标记、单项可选括注后继承的文件标记仍然有效。
  Proof: npm/cli/test/goal-deliverables.test.mjs:714 “文件标记穿过局部限定继续约束并列路径，未选后项时不能从预览消失”修前第 721 行对“文件 README（可选）和 LICENSE 必须存在”报 Missing expected exception。隔离 Pi 的 docs/goal-guard/contracts.py:176,101,51 在 c2250938 上也得到 0 == 0，预览仅列 result.txt。修后未选 LICENSE 和声明漏项均拒绝，完整映射与补确认只要求 result.txt 和 LICENSE。第 790 行核对并列动作、正文和输出值不会多列为文件。

### F5
- Fix4 fixed: npm/cli/lib/goal-review.mjs:322–418,486–503 仅归一化路径外的空白和强调格式。统一分辨语气、括注内说明和正文对象，否定标记不受位置短语或语气副词影响。保留路径内部的下划线和连续空格。
  Proof: npm/cli/test/goal-deliverables.test.mjs:732,764 修前两个 deepEqual（原 747、773 行，现 748、774 行）分别把“都 不得创建”的两份文件及“绝对不得存在”的指南列作必交。修前 docs/goal-guard/contracts.py:176,101,51 对这两句、可选说明及软换行也得到 0 == 0。修后 5f7d3c4e 上 Node 24 串行运行 goal-deliverables、goal-acceptance、goal-reliable 共 82 项通过。排版与语气矩阵由 334 项中失败 289 项到全部通过，既有 414、28、92 组及另 384、440 组回归均通过。

### F1
- R5 verified: 核对 Fix1 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:385–409。局部括注后紧接和guide.md 的原句在自动预览和配置预览均保留指南。缺少授权、声明或逐文件引用时拒绝。

### F2
- R5 verified: 核对 Fix1、Fix2 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762。原分组、「必须都存在」和软换行的并列要求均保留两份必交文件。「必须包含示例」只交结果文件时实际停在 review。包含否定动作的正文另见 F10。

### F3
- R5 verified: 核对 Fix1 的 Proof，重跑 docs/goal-guard/reliable.py:224–360。README、LICENSE、docs/notice 缺旧范围时均显示 inspect，不报绿灯，不改快照索引、检查点或回执。纯文字及无清单对照可用完整原参数接续。旧提交只补确认，缺依据的待确认通过结论未推进。

### F4
- R5 verified: 核对 Fix2、Fix3、Fix4 的 Proof 及 npm/cli/lib/goal-review.mjs:486–531,624–644。重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805 和 docs/goal-guard/contracts.py:106–122,161–180。文件 README（可选）和 LICENSE 必须存在的原句在未选 LICENSE 时拒绝预览和启动，声明漏项也被拒绝。全选时只要求结果和 LICENSE。没有文件标记的普通代码文字另见 F9。

### F5
- R5 verified: 核对 Fix2、Fix3、Fix4 的 Proof、npm/cli/lib/goal-review.mjs:322–418,486–503 及 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788。原并列动作、尾注、「都 不得创建」「绝对不得存在」「可选，仅供参考」和软换行场景在单测及 docs/goal-guard/contracts.py:133–145,161–180 的终端用例通过。否定确实约束文件时能阻止冲突。否定属于其他对象时另见 F10。

### F6
- R5 verified: 核对 Fix2 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:589–608、goal-reliable.test.mjs:268–306。明确禁令跨项、正反顺序和普通或测试可写路径均拦截。已执行的动作仍可单独核实。离线终端的局部可选跨项对照成功归档。

### F7
- R5 verified: 核对 Fix3 的 Proof。Pi、OpenCode 项目技能与各自插件源 cmp 一致。Node 24.22.0 重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 同源断言，两项均通过。

### F8
- R5 verified: 核对 Fix3 的 Proof、plugins/codex/goal-runtime/main.go:230–251 和 guard.go:122–169。当前源码临时构建的原生程序通过 plugins/codex/test/goal/test_isolation.py:247–268。读取期间更改配置或工作流均拒绝首次登记且不留占位。还原后共享预览为 consent，原生重试 pin 和 status 均为 running。锁内未嵌套调用 CLI。

### F9 · major · npm/cli/lib/goal-review.mjs:574–584,634–656
Evidence: PRD 验收第 1 项及日常任务无需额外配置的要求。用 docs/goal-guard/contracts.py 的 DeliveryContract 临时项目和当前源码构建的 CLI，对照 git archive f3a68a43 取出的 Pi 入口。验收项分别为「交付 result.txt，新增 `parseConfig` 单测覆盖空输入。」和「交付 result.txt，新增 `--mode current` 选项。」。基线预览均只列 result.txt。新版仅选 result.txt、另加 --file parseConfig.test.mjs、再用验证配置显式声明 AC1 只交 result.txt，三种预览都退出 1，分别要求补充 --file "parseConfig" 和 --file "--mode current"。fileCandidate 仅依赖前面的新增动词，忽略代码文字后明确的单测、选项语境。把 parseConfig 改成 parseConfig() 即不再要求补选。
- R5 open: 区分普通符号和实际文件，避免引导扩大写权限。保留明确文件标记、路径和并列交付要求的正例，覆盖普通预览与显式声明。

### F10 · blocker · npm/cli/lib/goal-review.mjs:330–356,407–410,435–437,533–534
Evidence: PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 要求区分文件和内容约束。同一离线 Pi 夹具选中 result.txt、guide.md、notes.md，验收项「交付 result.txt，guide.md 必须列出哪些字段不得修改。」在 f3a68a43 预览要求结果与指南。新版只列 result.txt，未选指南或只声明结果文件也能预览。正确声明两份反报指南属于可选或排除项。只写入和引用 result.txt:1 实跑得到 confirmed archive，git show --name-only HEAD 只有 result.txt，guide.md 不存在。「交付 result.txt，可选 notes.md，guide.md 必须说明如何禁止修改。」也能只提交结果并归档。deniedActions 已判定 embedded，仍在第 349–350 行将内容中的「不得修改」归为 excluded。
  对照：验收项「交付 result.txt，清单不可用时 `schema.yaml` 保持不变。」和「交付 result.txt，缺失 config.json、仅草稿或撤权不能触发后续动作。」的否定修饰条件或流程行为。基线预览均只列 result.txt，新版在 F9 的三种选择下均退出 1，分别报 schema.yaml、config.json 的否定要求不明确。前后文中的否定词被无条件关联到路径。
- R5 open: 先确定否定的对象。文件必须说明的规则仍要求该文件和真实引用，其他条件或动作不能变成文件禁令。保留真正禁止创建、存在、修改及有歧义时提示拆分的对照。

### Round 5 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含任务工件和未跟踪 docs/goal-guard/contracts.py，goal-review.mjs 5f7d3c4e、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: F9, F10
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 82 项与技能同源 2 项、原生隔离 13 项、旧检查点 11 项、DeliveryContract 定向 7 项通过。另用临时项目与同一 CLI 对照基线及新版，复现四例预览误拒和两例漏交归档。完整四端、跨版本、打包及全量门禁由主会话核实。仅使用离线回复，本轮仅追加本账本。
Verdict: red

### F9
- Fix5 fixed: npm/cli/lib/goal-review.mjs:516–551,663–684 在套用交付动作前，按文件标记、路径形态和并列符号组两侧的语境区分文件、测试对象、字段、函数和选项。显式交付的文件不受后一个测试对象影响，已选、未选同名文件采用相同判断。
  Proof: npm/cli/test/goal-deliverables.test.mjs:807,819 修前对“新增 parseConfig 单测覆盖空输入”要求补选 --file "parseConfig"。第 898、904 行在中间版本 dc58797c 上还漏掉“交付 README 和 parseConfig 单测”的 README，带文件指示时反而多要 parseConfig。修后两种写法都只保留明确交付的文件。第 827 行同名文件正例核对漏授权和漏声明。修前 5f7d3c4e 的隔离 Pi 在 docs/goal-guard/contracts.py:185–192,54 对单测和选项的普通、配置预览均得 1 != 0。dc58797c 复跑 test_symbols_and_conditions_need_no_file_permission 通过。6cca0386 的语境矩阵由原 63 项中失败 39 项到含新增混合对照的 69 项全部通过。

### F10
- Fix5 fixed: npm/cli/lib/goal-review.mjs:330–358,432–452,565–571 先判断否定约束的对象。文档要列出或解释的禁令仍要求交付文档。输入、条件和读取行为的说明不引入新文件义务。保留针对文件的禁止创建、禁止修改和不明操作的拆分提示。
  Proof: npm/cli/test/goal-deliverables.test.mjs:843,857 修前“必须列出哪些字段不得修改”漏掉 guide.md，868、880 行对“清单不可用时”误报 schema.yaml 的否定要求不明确。修后还核对了并列文档、未选文件、遗漏声明、错引、临时目录和条件后的直接禁令。隔离 Pi 在 5f7d3c4e 的 docs/goal-guard/contracts.py:190,54 对两条输入条件的两种预览均得 1 != 0，第 199 行预览漏列指南，第 200 行原应停在评审的运行却 confirmed archive。dc58797c 的两项终端用例通过，包括第 201–206 行核对未写指南时不完成评审或提交。最终 6cca0386 的 Node 24 串行 goal-deliverables、goal-acceptance、goal-reliable 共 88 项通过，另 274、60、414、28、92、384、440 组回归全部通过。

### F1
- R6 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部括注后的和guide.md 保留在自动及配置清单，省略授权、声明或证据均被拒绝。

### F2
- R6 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:74–85,161–180。后一分句的并列必交、内容要求与软换行对照均通过。

### F3
- R6 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。docs/goal-guard/reliable.py:224–360 定向复验 README、纯文字、损坏依据、待确认通过结论及已提交动作。旧记录缺依据提示 inspect，纯文字按完整原参数可恢复，已提交动作仅确认一次。

### F4
- R6 verified: 核对 Fix2、Fix3、Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805 和 docs/goal-guard/contracts.py:161–180。带文件指示的无扩展名路径及局部可选后的 LICENSE 均核对原授权。

### F5
- R6 verified: 核对 Fix2、Fix3、Fix4 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788。针对文件的并列禁令、尾注、排版与局部可选对照通过。说明禁令的括注另见 F10。

### F6
- R6 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别禁令跨项核对，拒绝声明及普通或测试可写范围冲突。待确认既有写入与后续许可分开核实。

### F7
- R6 verified: 核对 Fix3 的 Proof，Pi、OpenCode 项目副本与各自插件源 cmp 一致，plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 同源用例通过。

### F8
- R6 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。当前源码临时构建后重跑 plugins/codex/test/goal/test_isolation.py:247–268，变更工作流或配置均拒绝占用，恢复后共享预览与原生重试正常。

### F9
- R6 reopened: Fix5 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910、docs/goal-guard/contracts.py:182–193 相符，原单测对象和选项均已修。npm/cli/lib/goal-review.mjs:521–532,665,679–682 把末段形似扩展名的行内代码排除在符号判断之外，后置「必须存在」又被直接应用于文件。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 对明确字段、方法语境的约定。
  Evidence: 用 docs/goal-guard/contracts.py 的隔离 Pi 项目和同一真实 CLI，验收项分别为「交付 result.txt，字段 `user.name` 必须存在。」和「交付 result.txt，方法 `config.parseConfig` 必须存在。」。git archive f3a68a43 的 Pi 入口只列 result.txt。当前版仅选 result.txt 的普通预览及声明 AC1 只交 result.txt 的配置预览均退出 1，要求补 --file "user.name" 或 --file "config.parseConfig"。补选后同名符号成为必交文件。将「字段」「方法」明确改成「文件」也得到相同结果。应区分有明确角色的带点标识符与同名文件，并保留现有测试文件正例。

### F10
- R6 reopened: Fix5 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:843–896,912–922、docs/goal-guard/contracts.py:182–206 相符，原用例均通过。npm/cli/lib/goal-review.mjs:330–358,396–415,592–601 仅在说明前有「必须」等标记或判定为内容位置时识别内嵌否定。明确的前置交付要求加说明性括注时，括注内的禁令仍会覆盖整个文件。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 中说明禁令仍须交付文档的约定。
  Evidence: 同一隔离 Pi 夹具，验收项分别为「交付 result.txt 和 guide.md（列出哪些字段不得修改）。」及「交付 result.txt 和 guide.md（说明哪些文件禁止创建）。」。基线未选指南时报 AC1 缺 guide.md，选择后列出两份。当前版未选指南时，普通及仅声明结果文件的预览均放行。选中指南时第一句仍只列结果，第二句反报指南禁止创建。两句正确声明两份文件都被拒绝。第一句在选中指南时、第二句仅选结果时只写入和引用 result.txt:1，均得到 confirmed archive，git show --name-only HEAD 仅含 result.txt，guide.md 不存在。在说明前加「必须」则能识别指南。应保留直接禁止创建或修改的括注对照。

### Round 6 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件及未跟踪 docs/goal-guard/contracts.py 061385bd，goal-review.mjs 6cca0386、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F9, F10
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Checks: git diff --check、变更文件 node --check 与 gofmt、定向 Go vet 和测试均通过。Node 24.22.0 串行 Goal 88 项及技能同源 2 项、DeliveryContract 定向 4 项、旧检查点 5 项、原生隔离 5 项通过。另以当前源码构建的真实 CLI 和预设回复对照基线及新版，复现两项误要权限和两项漏交归档。完整四端、跨版本、打包与全量门禁由主会话核实。本轮仅追加本账本。
Verdict: red

### F9
- Fix6 fixed: npm/cli/lib/goal-review.mjs:526–552,682–699 对显式文件标记、链接和目录路径保留文件判断。其余候选按并列组两端的角色判定字段、方法、函数、参数和选项，覆盖带点的普通文本、行内代码和中文连写。同名文件已授权与否不改变符号角色。单测仍核对已点名的测试文件。
  Proof: 6cca0386 上新增的 npm/cli/test/goal-deliverables.test.mjs:935,960 对单个和并列字段误报 AC1 要求补充 --file "user.name"。隔离 Pi 的 docs/goal-guard/contracts.py:186,191,54 对 user.name、config.parseConfig 的普通和配置预览共四次 1 != 0。fb33aa9d 上第 924–968 行中英文、同名文件、分组与测试文件对照通过。角色矩阵中符号误报由 75 项降为 0，另 15 项同名文件对照通过。

### F10
- Fix6 fixed: npm/cli/lib/goal-review.mjs:330–344,399–425,608–622 在正文和括注中按否定所指的对象区分内容说明和直接文件禁令，说明无须带“必须”。保留外层交付和明确可选，括注内另有直接禁令时仍核对该禁令。
  Proof: 6cca0386 上新增的 npm/cli/test/goal-deliverables.test.mjs:979 对“交付 result.txt 和 guide.md（列出哪些字段不得修改）”漏列 guide.md。隔离 Pi 的 docs/goal-guard/contracts.py:213,200–201 预览漏列且仅写结果仍 confirmed archive，第 218,54 行误报指南禁止创建，第 220,51 行漏授权仍退出 0，第 221 行误归档。fb33aa9d 上第 970–1007 行正文、括注、交付、可选、直接禁令和缺证据对照通过。说明误判由 30 项降为 0，60 项说明及 24 项直接禁令均通过。合计角色矩阵 174 项通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 92 项通过，另 274、60、414、28、92、69、384、440 组回归全部通过。两份 JS 的 node --check 及 git diff --check 通过。

### F1
- R7 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 与 docs/goal-guard/contracts.py:74–85。局部括注后的和guide.md 保留为必交，漏选、漏声明及仅引用结果文件均拒绝。

### F2
- R7 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:74–85。后一分句的并列必交、内容要求、软换行均保留原要求。

### F3
- R7 verified: 核对 Fix1 的 Proof、npm/cli/lib/goal-runner.mjs:157–175,270–295 和 docs/goal-guard/reliable.py:224–360。重跑旧 README、纯文字、已提交操作和待确认通过结论。缺依据提示 inspect，纯文字可用完整参数接续，已提交操作只确认一次。

### F4
- R7 verified: 核对 Fix2、Fix3、Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805。带文件指示的无扩展名路径及局部可选后的 LICENSE 在未授权时均能拦截。

### F5
- R7 verified: 核对 Fix2、Fix3、Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007 和 docs/goal-guard/contracts.py:133–145。实际禁止创建的括注、并列动作、尾注、空白和局部可选均通过。说明涉及带点字段时另见 F10。

### F6
- R7 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 与 npm/cli/test/goal-reliable.test.mjs:268–306。已识别禁令拦截跨项冲突和普通或测试可写范围，保留已发生动作的补确认。

### F7
- R7 verified: 核对 Fix3 的 Proof。Pi 和 OpenCode 项目副本与插件源分别 cmp 一致，Node 24 重跑 plugins/pi/test/package.test.mjs:71、plugins/opencode/test/goal.test.mjs:19 同源用例均通过。

### F8
- R7 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建的两份程序重跑 plugins/codex/test/goal/test_isolation.py:247–268，工作流或配置变化阻止首次占用，恢复后共享预览、原生重试正常。首次失败、共享竞争、异常退出对照也通过。

### F9
- R7 reopened: Fix5、Fix6 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968 和 docs/goal-guard/contracts.py:182–194 相符。单个带点字段、方法与同名文件的正反对照通过。npm/cli/lib/goal-review.mjs:526–547 的角色分组遇到英文并列逗号终止，后续字段被「must exist」转成文件。明确标注「单测对象」时也没有保留符号角色。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 中明确字段、单测对象不得要求额外权限的条款。
  Evidence: 用当前源码构建同一 CLI，在 docs/goal-guard/contracts.py 的临时 Pi 项目对照 git archive f3a68a43 的入口。验收项为「Deliver result.txt. The fields `user.name`, `user.age` and `user.id` must exist.」和「交付 result.txt，单测对象 `config.parseConfig` 必须存在。」。仅选 result.txt 时基线均只列结果。当前版普通预览及仅声明结果的配置预览均退出 1，分别要求补 --file "user.age" 和 --file "config.parseConfig"。选中所有同名文件时第一句列出结果、user.age、user.id，第二句列出结果和 config.parseConfig。去掉中间字段或将「单测对象」换成「方法」，选与不选同名文件均只列结果。

### F10
- R7 reopened: Fix5、Fix6 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007 和 docs/goal-guard/contracts.py:196–223 相符，原括注说明及直接禁止创建的对照通过。但 npm/cli/lib/goal-review.mjs:557–563,572,400–425 过滤字段候选后重新解析原文，按句点切开括注中的字段名，导致否定与说明动词分离，直接解除外层交付要求。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 中说明禁令不能免交文档的条款。
  Evidence: 同一隔离 Pi 夹具的两个项目，验收项分别为「交付 result.txt 和 guide.md（说明字段 `user.name` 不得修改）。」和「交付 result.txt 和 guide.md（解释字段 `user.name` 禁止创建）。」。基线只选结果时报 AC1 缺 guide.md，选中后列出两份。当前版只选结果时普通及仅声明结果的预览均放行。选中指南时第一句只列结果，第二句反报禁止创建指南，两句正确声明两份均拒绝。第一句选中指南、第二句只选结果，预设回复均仅交付和引用 result.txt:1，实际两次 confirmed archive，git show --name-only HEAD 仅有 result.txt，guide.md 不存在。把 user.name 换成 name，当前版两句均重新要求指南。应保留字段内的点号和说明的完整作用域，核对独立的直接禁令。

### Round 7 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含任务工件及未跟踪 docs/goal-guard/contracts.py bfa4c4b5，goal-review.mjs fb33aa9d、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F9, F10
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Checks: git diff --check、变更文件 node --check、gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 92 项及技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项、原生隔离 5 项通过。另在临时下游项目用真实 CLI 与预设回复对照基线，复现两项预览误要权限和两次漏交归档。完整四端、跨版本、打包及全量门禁由主会话核实。本轮仅追加本账本。
Verdict: red

### F9
- Fix7 fixed: npm/cli/lib/goal-review.mjs:529–564 从完整上下文判断角色。英文复数角色可延续到带有末项连词的逗号列表，保留列表后另起的文件要求。明确的单测对象与实际测试文件分开判断。
  Proof: fb33aa9d 上新增的 npm/cli/test/goal-deliverables.test.mjs:1016,1044 分别误要 --file "user.age" 和 --file "config.parseConfig"。隔离 Pi 的 docs/goal-guard/contracts.py:198,54 对两句的普通及配置预览共四次 1 != 0。299545ec 上第 1009–1053 行核对普通及牛津逗号、同名授权与声明、逗号后文件、独立禁令以及测试文件。literals 矩阵的 10 个列表和 6 个测试对象从全部失败到全部通过，3 个分句边界和 9 个文件禁令也通过。

### F10
- Fix7 fixed: npm/cli/lib/goal-review.mjs:329–337,436–439,537–590,713–722 用等长占位符保留符号组和非文件行内代码的边界。合并路径间正文和分析末尾要求时，不再把代码内的点号、括号、逗号和否定词当作外层条件。文档说明保留明确可选，独立文件禁令仍生效。
  Proof: fb33aa9d 上新增的 npm/cli/test/goal-deliverables.test.mjs:1068 对“说明字段 user.name 不得修改”漏列 guide.md，第 1089 行还漏掉同一括注中“本文件禁止存在”。隔离 Pi 的 docs/goal-guard/contracts.py:223,207–208 预览漏指南且只交结果仍 confirmed archive，第 239,228,54 行误报指南禁止创建，第 230,51 行漏选仍退出 0，第 231 行误归档。299545ec 上第 1055–1092 行核对说明、可选、声明、缺证据、补确认与独立禁令。literals 矩阵 72 个说明和 18 个可选由 67 项失败降为 0，全表 118 项通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 96 项通过，原 1111 组、384 和 440 组回归及额外 1296 组角色与说明交叉检查均通过，另核对 150 和 1500 个字段的长列表。两份 JS 的 node --check 及 git diff --check 通过。
### F1
- R8 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部括注后紧接的 guide.md 仍为必交，遗漏授权、声明或引用均被拒绝。

### F2
- R8 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 与 docs/goal-guard/contracts.py:74–85。后一分句的并列必交要求和软换行均保留原有文件范围。

### F3
- R8 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–360 中旧 README、纯文字、已提交操作和待确认评审终点。缺少依据时提示 inspect，纯文字可按原参数恢复，既有提交只补确认。

### F4
- R8 verified: 核对 Fix2、Fix3、Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805。带文件指示的无扩展名路径和局部括注后的 LICENSE 在漏选时均被拦截。

### F5
- R8 verified: 核对 Fix2、Fix3、Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007。实际作用于文件的并列禁令、尾注、排版和局部可选对照通过。括注中明确说明其他对象的禁令另见 F10。

### F6
- R8 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁令能拦截跨项冲突与可写范围冲突，既有操作仍能补确认。

### F7
- R8 verified: 核对 Fix3 的 Proof。Pi、OpenCode 两份项目技能与插件源分别 cmp 一致。Node 24 重跑 plugins/pi/test/package.test.mjs:71、plugins/opencode/test/goal.test.mjs:19 两项同源测试通过。

### F8
- R8 verified: 核对 Fix3 的 Proof 与 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。用临时构建的 CLI 与原生程序重跑 plugins/codex/test/goal/test_isolation.py:247–268 及共享竞争、原生占用对照。配置或工作流发生变化时拒绝首次登记，恢复后共享预览和原生重试正常。

### F9
- R8 reopened: Fix5–Fix7 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053 和 docs/goal-guard/contracts.py:182–201 相符。原英文并列、单测对象与同名文件对照重跑通过。npm/cli/lib/goal-review.mjs:531–542,550–564 的 symbolPrefix 只接受角色紧贴末尾，常用的角色标签后有冒号时，后置必交要求又作用到同名文件。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 中明确字段、单测对象不得要求额外权限的条款。
  Evidence: 用 docs/goal-guard/contracts.py 的隔离 Pi 项目和当前源码构建的 CLI，对照 git archive f3a68a43 的 Pi 入口。验收项分别为「交付 result.txt，字段：`user.name` 必须存在。」和「交付 result.txt，单测对象：`config.parseConfig` 必须存在。」。仅选 result.txt 时基线均只列结果。当前版普通预览和仅声明结果的配置预览均退出 1，要求补 --file "user.name" 或 --file "config.parseConfig"。补选后对应标识符成为必交文件。只将角色后的冒号换成空格，当前版又只要求结果文件。

### F10
- R8 reopened: Fix5–Fix7 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092 和 docs/goal-guard/contracts.py:203–239 相符。原带点字段的说明和独立文档禁令重跑通过。npm/cli/lib/goal-review.mjs:333–344,402–408,421–426,633–636 在括注中按逗号切分后，第二个明确标注的字段一旦后接「的值」，就把该字段值的禁令改作指南本身的排除项。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 中说明禁令不能免交文档的条款。
  Evidence: 同一 CLI 的两个隔离 Pi 项目，验收项分别为「交付 result.txt 和 guide.md（说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改）。」和「交付 result.txt 和 guide.md（说明字段 `user.name` 的值不得修改，字段 `user.id` 的值不得修改）。」。基线只选结果时报 AC1 缺 guide.md，选中指南后列出两份。当前版无论是否选中指南，普通预览及只声明结果文件的预览均仅列 result.txt，正确声明两份反报指南冲突。两例选中结果、指南、备注后仅写入和引用 result.txt:1，均 confirmed archive，git show --pretty=format: --name-only HEAD 只有 result.txt，guide.md 不存在。只去掉第二个字段后的「的值」即恢复两份。应保留明确字段对象及文档本身的独立禁令，无法确定作用对象时在授权前提示核实。

### Round 8 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py dd71fd35，goal-review.mjs 299545ec、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F9, F10
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Checks: git diff --check、变更文件 node --check 和 gofmt、Go 定向 vet 和测试均通过。Node 24.22.0 串行 Goal 96 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项、原生隔离 4 项通过。另用临时下游项目、同一真实 CLI 与预设回复对照基线，复现两项误要权限与两次漏交归档。完整四端、跨版本、打包和全量门禁由主会话核实。本轮仅追加本账本。
Verdict: red

### F9
- Fix8 fixed: npm/cli/lib/goal-review.mjs:545–568 在已归一化的正文中去掉角色标签末尾的中英文冒号和空格，再核对单个与并列标识符。保留显式文件标签和原始路径。
  Proof: 299545ec 上新增的 npm/cli/test/goal-deliverables.test.mjs:1094「中英文冒号与强调格式不改变单个或并列标识符的角色」在第 1106 行对“字段：user.name 必须存在”误报 AC1 要求补充 --file "user.name"。隔离 Pi 的 docs/goal-guard/contracts.py:200,54 在 test_symbols_and_conditions_need_no_file_permission 中，普通及配置预览分别误要 user.name 和 config.parseConfig，共四处 1 != 0。3ae5a7d9 上第 1094–1119 行核对冒号、空白、强调、英文并列和同名文件。literals 中 32 项单个标签与 8 项列表由全部失败降为 0，另 4 项文件对照通过。

### F10
- Fix8 fixed: npm/cli/lib/goal-review.mjs:330–349,408–415,540–541,574–588,702–741 将已识别的符号角色带到括注分句中，即使有修饰语仍按该分句的实际主语判定。独立文件禁令和明确可选优先，内容否定不延续到下一个并列文件。原始路径与正文副本分开，输入中的占位字符没有内部角色含义。
  Proof: 299545ec 上新增的 npm/cli/test/goal-deliverables.test.mjs「说明中后续分句的字段性质不改变外层文档的交付要求」原第 1134 行漏列 guide.md，「字段性质说明后直接限制文档本身时仍按实际文件要求处理」原第 1156 行漏记本文件禁止生成。隔离 Pi 的 docs/goal-guard/contracts.py:228,231 两例均在第 209 行预览缺指南，第 210 行仅写结果仍 confirmed archive。3ae5a7d9 上第 1121–1177 行核对修饰语、同名授权、可选、缺交、后续并列文件、同句禁令及 U+E000、U+FFFC。literals 中两组各 48 项由合计 84 项失败降为 0，全表 258 项通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 100 项通过，原 1111、384、440、1296 组回归及额外 1680 组交叉检查通过。两份 JS 的 node --check 及 git diff --check 通过。

### F1
- R9 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部可选的括注未影响后续的和guide.md。漏授权、漏声明和错引均被拦截。

### F2
- R9 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:74–85。后一组明确必交文件、内容要求和软换行未被前面的可选项覆盖。

### F3
- R9 verified: 核对 Fix1 的 Proof 与 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、已提交操作和待确认评审终点。缺少依据提示 inspect，纯文字按完整原参数接续，已提交的操作只补确认。

### F4
- R9 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805。带文件指示的无扩展名路径及局部括注后并列的 LICENSE 仍要求授权。

### F5
- R9 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007 及 docs/goal-guard/contracts.py:133–145。直接禁止文件的并列动作、尾注和排版对照均通过。括注中多个不同对象的否定另见 F10。

### F6
- R9 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 与 npm/cli/test/goal-reliable.test.mjs:268–306。识别出的禁令仍会拦截跨项冲突和普通或测试可写范围冲突，旧操作可单独核实。

### F7
- R9 verified: 核对 Fix3 的 Proof。Pi、OpenCode 两个项目副本与插件源的 cmp 和 plugins/pi/test/package.test.mjs:71、plugins/opencode/test/goal.test.mjs:19 两项同源断言均通过。

### F8
- R9 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建两份程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268 及首次失败、两种占用竞争和异常退出。工作流或配置变化时未登记，恢复后共享预览和原生重试通过。

### F9
- R9 verified: 核对 Fix5–Fix8 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119 和 docs/goal-guard/contracts.py:182–203。中英文冒号、强调格式、并列字段和单测对象未额外要求文件权限。标注为文件的同名路径仍核对授权和声明。普通及配置预览均通过。

### F10
- R9 reopened: Fix5–Fix8 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1177 和 docs/goal-guard/contracts.py:205–247 相符。第八轮两条原句实跑仅写结果时均停在 review。但 npm/cli/lib/goal-review.mjs:515–517 去掉相邻汉字间的空格，第 541 行的 labelledSubject 要求角色后保留空格、冒号或「的」。第 337–349,407–415 行因此将明确注明的中文字段值禁令当成对指南的直接限制。违反 PRD 验收第 1 项和 req:guides/agent-plugin-contract#goal-guard 中说明禁令不能免交文档、文字空白不能反转要求的条款。
  Evidence: 用 docs/goal-guard/contracts.py 的隔离 Pi 项目和当轮源码编译的 CLI，对照 git archive f3a68a43 的 Pi 入口。验收项是「交付 result.txt 和 guide.md（说明字段 门店名 必须存在，字段 订单号 的值不得修改）。」。基线只选结果时报 AC1 缺 guide.md，选中后列两份。当前版只选结果或选中结果、指南和备注时，普通预览均只列结果。只声明结果也获准预览，正确声明两份反报指南与排除项冲突。选中三份只写入和引用 result.txt:1，实际 confirmed archive，git show --pretty=format: --name-only HEAD 仅有 result.txt，guide.md 不存在。只给订单号加反引号，当前版又要求两份文件。
  对照: 同一夹具另设「交付 result.txt 和 guide.md（说明字段 `user.name` 必须存在，字段 `user.id` 的值不得修改且本文件禁止创建）。」。在「且」前加逗号会拒绝给指南写权限。无逗号时第 409 行只检查首个否定，预览及声明均要求指南，实跑写入并引用两份后 confirmed archive。基线也未识别这条独立禁令，此例用来核对两种不同作用对象，非新增回归。建议保留原字段角色，并单独识别明指文件的后续禁令。无法确认时在授权前要求拆分。

### Round 9 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py bf1c6909，goal-review.mjs 3ae5a7d9、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F10
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9
Checks: git diff --check、变更文件 node --check 与 gofmt、Go 定向 vet 和测试通过。Node 24.22.0 串行 Goal 100 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项及原生隔离 6 项通过。另用两个临时下游项目和本地预设回复对照基线、新版及标点变化，复现上述漏交与禁令冲突。完整四端、跨版本、打包和全量门禁由主会话核实。仅追加本账本。
Verdict: red

### F10
- Fix9 fixed: npm/cli/lib/goal-review.mjs:331–379,408–456,548–595,700–701,748–751 按角色判断每个否定的主语，保留中文名称两端的字段角色，不依赖名称是否成为路径候选。并列动作沿用同一主语，另指本文件时单独核对，括注各分句与正文使用同一套判定。保留独立的禁止创建、禁止修改和局部可选，无法分清动作时提示拆分。角引号只在明确文件标签后主动收集完整名称。
  Proof: 3ae5a7d9 上新增的 npm/cli/test/goal-deliverables.test.mjs「字段名的语言、引号、角色位置和空白不影响指南交付」第 1189 行对“字段 订单号 的值不得修改”漏列 guide.md。「字段限制与文档禁令在同一句分别生效」原第 1213 行在“且本文件禁止创建”后反而误要 --file "guide.md"。隔离 Pi 的 docs/goal-guard/contracts.py:234,209–210 预览只列结果且漏交指南仍 confirmed archive，第 242 行自动与声明预览均未拦截被禁指南，第 243 行交付两份仍 confirmed archive。中间版的普通角引号测试名在新增第 1206 行误报 --file "Start 前隔离已就位"。00ec5fce 上第 1179–1267 行复跑通过，包括字段前后置、同名授权、独立禁令换序、文档内字段、可选和不明动作。扩展 literals 从 614 项中 214 项失败到全部通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 104 项，原 1111、384、440、1296、1680 组及新增 1136 组交叉核对通过。两份 JS 的 node --check 和 git diff --check 通过。

### F1
- R10 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 与 docs/goal-guard/contracts.py:74–85。局部可选括注后紧邻的 guide.md 仍必交，漏授权、漏声明或只引用 result.txt 均被拒绝。

### F2
- R10 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。后一组必交文件不继承前面的可选状态，含语气词换序、内容要求和软换行。

### F3
- R10 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 的旧 README、纯文字、已提交操作和待确认评审终点。缺少依据时查询提示 inspect，纯文字可用完整原参数恢复，已提交操作只补确认。

### F4
- R10 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805。明确的文件标签及其并列项继续核对无扩展名文件，局部可选后的 LICENSE 未选时仍拦截。

### F5
- R10 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007。禁止存在或创建的并列动作、尾注及空白变体仍拦截，内容要求和局部可选保持原义。

### F6
- R10 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 及 npm/cli/test/goal-reliable.test.mjs:268–306。明确禁令与跨项声明、普通或测试可写范围冲突时均拦截，保留核实已发生操作的途径。

### F7
- R10 verified: 核对 Fix3 的 Proof。Pi、OpenCode 项目技能分别与插件源 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 的同源断言通过。

### F8
- R10 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。用当前源码临时构建两份程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间更改配置或工作流均未占位，还原后共享预览和原生重试正常。

### F9
- R10 reopened: Fix5–Fix8 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119 及 docs/goal-guard/contracts.py:182–203 相符，旧例仍通过。npm/cli/lib/goal-review.mjs:552,564–565,705,726–734 的裸路径可包含「说明字段」，但附着的角色只在路径开头匹配。第 546–551,574–583,687–701 行对测试名的判断又随引号和是否已选同名文件变化。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 对明确字段、测试对象不要求额外文件权限的约定。
  Evidence: 临时下游项目中用同一真实 CLI 对照 git archive f3a68a43 的 Pi 入口与当前入口。验收项「交付 result.txt 和 guide.md（说明字段user.name 必须存在）。」选中结果和指南时，基线只列两份。当前版普通预览与正确声明两份的预览均退出 1，要求补 --file "说明字段user.name"。补选后该虚构路径成为第三份必交文件。只在「字段」后加一个空格，当前版选与不选同名文件均只列结果和指南。
  对照: 将 npm/cli/test/goal-deliverables.test.mjs:1205 的测试名称改用中文双引号，验收项为「交付 result.txt，新增“Start 前隔离已就位”的结构测试。」。基线只列结果，当前普通及仅声明结果的预览均退出 1，要求补 --file "Start 前隔离已就位"。换成角引号时不补选即可预览，但补选同名文件后两种引号都将它列为必交。改成明确的「文件“Start 前隔离已就位”必须存在」与角引号对照则都正确核对授权。应在路径之外保留明确的字段和测试角色，兼顾显式文件标签。

### F10
- R10 verified: 核对 Fix5–Fix9 的 Proof，尤其是 npm/cli/test/goal-deliverables.test.mjs:1179–1267 和 docs/goal-guard/contracts.py:205–246。重跑未加引号的中文字段、带点字段、前后两个字段的值限制和同句独立文件禁令。只交结果时仍停在 review，指南未交付时没有提交或归档。明确禁止创建指南时，普通和配置预览及实际启动均被拦截。另见 F9 的角色识别误报。

### Round 10 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件及未跟踪 docs/goal-guard/contracts.py 913e8f3a，goal-review.mjs 00ec5fce、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F9
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F10
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 及测试通过。Node 24.22.0 串行 Goal 104 项、技能同源 2 项、DeliveryContract 定向 8 项、旧检查点 4 项和原生首次登记隔离 2 项通过。另用临时项目、同一真实 CLI 与离线 Pi 入口对照基线，复现上述误要权限。完整四端、跨版本、打包和全量门禁由主会话核实。本轮在工作树仅追加本账本。
Verdict: red

### F9
- Fix10 fixed: npm/cli/lib/goal-review.mjs:329–330,553–611,700–711,723–734,763 在中文说明与带点名称的交界处保留角色，明确交付的中文路径仍按原名核对。统一处理不同引号下的测试名称和界面文字。普通引文不自动要求新权限，已选路径仍需文件证据。保留显式文件标签、目录、链接、并列交付及后置测试文件的要求。
  Proof: 00ec5fce 上新增的 npm/cli/test/goal-deliverables.test.mjs「紧连说明文字与带点符号时保留角色」第 1280 行误要 --file "说明字段user.name"，「新增普通引文不要求同名文件」第 1305 行误要 --file "Start 前隔离已就位"，第 1326 行未选 README 时漏掉“新增 README 测试文件”。隔离 Pi 的 docs/goal-guard/contracts.py:187,201,54 和 207,211,54 普通及配置预览分别误要“保存成功”和“说明字段user.name”，共四处 1 != 0。中间版 fb6c1cb1 在「已选无扩展名文件仍需交付」原第 1341 行又漏列已选 README。30e68763 上第 1269–1371 行核对同名授权、文件正例、无扩展名禁令及漏声明，均通过。扩展 literals 的 770 项由修前 42 项失败到全部通过，含 18 项已选路径对照。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 109 项，原 1111、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 及 git diff --check 均通过。

### F1
- R11 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 与 docs/goal-guard/contracts.py:74–85。局部括注未遮住和guide.md，缺授权、漏声明或只引用结果均被拦截。

### F2
- R11 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。前项可选未改变后续并列组的必交要求，含内容要求及软换行。

### F3
- R11 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、旧提交和待确认评审终点。缺依据提示 inspect，纯文字用完整原参数可恢复，旧提交仅补确认。

### F4
- R11 reopened: Fix2–Fix4 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805 相符，原无扩展名用例通过。但 npm/cli/lib/goal-review.mjs:513–519,727–755 中，带扩展名时 bare 会连同前置的「文件」一起匹配。没有前置动作时 pathPrefix 在识别文件标记前已经返回，后续必交条件和禁令因而落在错误的路径上。违反 PRD 验收第 1 项及 req:guides/agent-plugin-contract#goal-guard 的文件指示、空白和明确禁令约定。
  Evidence: 以 docs/goal-guard/contracts.py 的临时下游项目、当前源码构建的 CLI 及离线 Pi 入口，只选 result.txt、guide.md。验收项「交付 result.txt，文件guide.md 必须存在。」在 git archive f3a68a43 的基线入口列出这两份。当前版普通预览和声明 {"AC1":["result.txt","guide.md"]} 的配置预览均退出 1，要求再补 --file "文件guide.md"。把「文件」后加一个空格，或给 guide.md 加中文引号，两种预览均只要求原两份。
  对照: 同一选择和声明，验收项改为「交付 result.txt，文件guide.md 不得存在。」或「交付 result.txt，文件guide.md 禁止创建。」。普通预览接受指南写权限，配置预览接受两份必交。第一句用上述配置实际写入并引用两份后 confirmed archive，git show --pretty=format: --name-only HEAD 含 guide.md 和 result.txt，git show HEAD:guide.md 为 Usage。加空格或给路径加引号时，普通和配置预览均退出 1 并指出 AC1 与 guide.md 冲突。建议以「文件README必须存在」已有的标记边界核对带扩展名的路径，保留明确点名的完整中文文件名。无法区分时在授权前要求核实。

### F5
- R11 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007。明确路径上的并列禁令、尾注、空白和局部可选判断通过。文件标记被并入路径导致的禁令失效记在 F4。

### F6
- R11 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 与 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁止路径会拦截跨项声明及普通或测试可写范围冲突，旧操作仍可单独核实。

### F7
- R11 verified: 核对 Fix3 的 Proof。Pi 和 OpenCode 的项目副本与插件源分别 cmp 一致，plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 的同源断言通过。

### F8
- R11 verified: 核对 Fix3 的 Proof 与 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建两份程序并重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间配置或工作流变化时均拒绝占位，还原后共享预览、原生重试通过。

### F9
- R11 verified: 核对 Fix5–Fix10 的 Proof，尤其是 npm/cli/test/goal-deliverables.test.mjs:1269–1371 与 docs/goal-guard/contracts.py:182–214。重跑中文连写、普通引文、并列角色、真实测试文件、同名文件和漏声明对照。隔离 Pi 项目中「说明字段user.name 必须存在」只需结果和指南。「新增“Start 前隔离已就位”的结构测试」及角引号原例，选与不选同名文件时普通及配置预览均只列结果。改成文件标记加引号时按真实路径检查。未加分隔的文件标记回归见 F4。
  Observation: 去掉引号并在名称两侧留空格写「新增 Start 前隔离已就位 的结构测试」，未选同名文件时无需额外授权，已选时基线和当前版都列出该文件，当前版仅声明结果会报遗漏。此处是已选无扩展名路径与测试标题的既有歧义，未计为新增权限回归。

### F10
- R11 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267，及 docs/goal-guard/contracts.py:216–257 中第二个字段值、中文字段与同句文档禁令三项。仅写结果时未交指南会停在 review，明确禁止创建指南时在授权前即拒绝。对说明字段user.name 的空白、引号、已选与未选、独立文件禁令另做 72 组对照，均符合预期。

### Round 11 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py 028d3d00，goal-review.mjs 30e68763、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4
Verified: F1, F2, F3, F5, F6, F7, F8, F9, F10
Checks: git diff --check、变更文件 node --check 与 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 109 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项和原生隔离 2 项通过。另对照基线及新版 Pi 入口，用同一真实 CLI 和预设回复复现 F4 的错误权限提示与错误归档。四宿主全量、跨版本、打包及完整门禁由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix11 fixed: npm/cli/lib/goal-review.mjs:500–520,721–729,741–766 将连写的“文件”与有无动作的正文一起分离。已有文件标记后保留名称内的“文件”“更新”等词，完整授权、引号和显式路径优先。带标记的无扩展名文件与下一路径连写时，从连词继续读取，必交和禁令共用同一组路径。
  Proof: 30e68763 上新增的 npm/cli/test/goal-deliverables.test.mjs:1382 误要 --file "文件guide.md"，并列用例原第 1406 行把“文件README和文件guide.md”当成一条路径。隔离 Pi 用真实 CLI 重跑 docs/goal-guard/contracts.py:216–233，第 223 行普通和声明预览各报 1 != 0，第 227 行两种禁令预览各报 0 == 0，第 229 行实际写入和引用两份文件后仍 confirmed archive。8345fda1 上单测第 1373–1419 行核对标点、动词、并列、原名、缺授权、漏声明及禁止写入。literals 的 956 项从必交与禁令各错 15 项变为全部通过。另交叉核对八种文件组合、两个标记各四种分隔、八种连词写法、四种前后要求和两种授权共 8192 项，均通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 111 项，原 1111、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 和 git diff --check 均通过。

### F1
- R12 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部括注之后的 guide.md 仍须授权、声明和单独引用。

### F2
- R12 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。前项可选未吞掉后一组并列必交文件，语气换序、内容要求及软换行对照通过。

### F3
- R12 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、已提交操作及待确认评审终点。旧记录缺依据提示 inspect，纯文字可用完整参数恢复，旧提交只确认一次。

### F4
- R12 reopened: 核对 Fix2–Fix4、Fix11 的 Proof 和 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1419。重跑 docs/goal-guard/contracts.py:106–122,216–233，「文件guide.md」原句已按正确路径核对必交与禁令。但 npm/cli/lib/goal-review.mjs:728–733 中，startPath 先吃掉 ./，无扩展名的 named 再向前核对「文件」标记便匹配不到。即便名称已选，第 777–778 行还用去除 ./ 后的中文首字与 ./ 之前的「件」判断是否连词，整条路径仍会被跳过。PRD 验收第 1 项与 .specrune/spec/guides/agent-plugin-contract.md:221 明确要求无扩展名文件核对原授权，文字空白不能反转要求。
  Evidence: 在 docs/goal-guard/contracts.py 的临时下游项目，用当前源码构建的 CLI 和离线 Pi 入口，仅选 result.txt。验收句「交付 result.txt，文件 ./README 必须存在。」与「交付 result.txt，文件 ./docs/notice 必须存在。」的普通预览和仅声明结果的配置预览都只列 result.txt，两次按配置只写入并引用结果文件均 confirmed archive。HEAD 只提交 result.txt，目标文件不存在。只去掉 ./ 或给原路径加反引号，两种预览都报 AC1 缺相应文件。补选 README 后原句也能识别两份。
  对照: 选中 result.txt 和「说明」，验收句「交付 result.txt，文件./说明 必须存在。」仅声明、写入及引用结果文件仍 confirmed archive，说明未交。改为「交付 result.txt，文件./说明 禁止创建。」时普通预览接受两份写权限，声明两份也通过，实际写入并分别引用两份后 confirmed archive，git show HEAD:说明 为 Usage。仅在文件标记后补空格或将 ./说明 用反引号括起，必交漏声明、禁令与写权限或声明冲突均在预览时被拒。用同一 CLI 和 git archive f3a68a43 的 Pi 入口对照，基线也漏识别上述未选路径及紧连中文路径。这里是明确文件约定仍未覆盖的原 F4，涉及既有的 ./ 字面路径写法。建议在去除 ./ 前判定显式文件标记与名称边界，保留原路径和引号内名称。

### F5
- R12 verified: 核对 Fix2–Fix4 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007。已识别路径上的并列禁令、尾注、排版和可选限定通过。漏识别文件导致的禁令失效见 F4。

### F6
- R12 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别禁令会阻止跨项声明、普通及测试可写范围冲突，旧操作仍可单独核实。

### F7
- R12 verified: 核对 Fix3 的 Proof。Pi、OpenCode 两个项目副本与各自插件源 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71、plugins/opencode/test/goal.test.mjs:19 的两项同源断言通过。

### F8
- R12 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建 CLI 与原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间变更工作流或配置均未占位，恢复后共享预览、原生重试正常。

### F9
- R12 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 和 docs/goal-guard/contracts.py:206–214。明确的字段、单测对象、普通引文未要求额外授权。文件标记、同名真实测试文件和中文连写的原对照通过。

### F10
- R12 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:263–276。中文字段约束未免除指南交付，遗漏指南停在 review。同句明确禁止创建指南时在写入前拒绝。

### Round 12 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py dcc0f0e2，goal-review.mjs 8345fda1、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4
Verified: F1, F2, F3, F5, F6, F7, F8, F9, F10
Checks: git diff --check、变更文件 node --check 与 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 111 项及技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项、原生隔离 2 项通过。另核对 3168 组已选并列路径的必交与禁止，均符合预期。单独用临时项目、同一 CLI 和预设回复复现 F4 的四次错误归档。全量门禁、跨版本、打包和四宿主完整回归由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix12 fixed: npm/cli/lib/goal-review.mjs:328–331,732–742,750–789 先按原文定位文件标记、显式 ./ 与名称边界，再以同一相对名称核对授权、声明和禁止范围。无扩展名的中文、拉丁、带点目录及路由目录也沿用项目路径校验。正文里的“本文件”“来源文件不得修改”和连接词不自动要求额外文件，保留明确路径及引号内的字面名称。
  Proof: 8345fda1 上 npm/cli/test/goal-deliverables.test.mjs:1429 的“文件 ./README 必须存在”未报缺授权，原第 1452 行“文件./说明”漏列说明。隔离 Pi 用真实 CLI 重跑 docs/goal-guard/contracts.py:235–268，第 258 行预览漏列已选说明，第 260 行漏选 README、docs/notice 及禁止说明三项均未拦截，第 263 行四份漏声明或冲突配置均通过，第 264 行四次均 confirmed archive，共 12 处失败。中间版 78c735fa 上第 1429 行将 README中文版 截为 README，第 1463 行误把正文连接词“与”认成路径。c3a6968d 上第 1421–1472 行全部通过，literals 从原 1244 项中必交和禁止各错 108 项到扩充后 1259 项全部通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 113 项，另 792 组相对路径、8192 组并列以及原 1111、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 和 git diff --check 均通过。

### F1
- R13 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。单项可选括注之后紧连的 guide.md 仍须授权、声明和独立引用。

### F2
- R13 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。可选项之后整组必交文件、语气词换序、内容要求和软换行对照通过。

### F3
- R13 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、已提交操作与待确认评审终点。缺依据时提示 inspect，纯文字按完整原参数恢复，既有提交仅补确认。

### F4
- R13 reopened: 核对 Fix2–Fix4、Fix11、Fix12 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1472 与 docs/goal-guard/contracts.py:216–268。第十二轮四个误归档场景均已在写入前拦截。另在相同原句下补选、声明、写入并各自引用 README、docs/notice 或「说明」，禁止创建「说明」时只授权和交付 result.txt，四个正确对照均归档且 HEAD 内容符合预期。
  Evidence: npm/cli/lib/goal-review.mjs:731–742,750–789 先按项目路径匹配下划线。成对强调标记中的右侧下划线被认作另一份文件或并入已有文件名。与 PRD 验收第 1 项和 .specrune/spec/guides/agent-plugin-contract.md:219–221 的路径边界、强调格式及明确禁令要求不符。在 docs/goal-guard/contracts.py 的隔离 Pi 项目中选中 result.txt、README，用同一当前源码构建的 CLI 对照 git archive f3a68a43 的入口。验收项为「交付 result.txt，`__文件__` 后接反引号内的 ./README 必须存在」，实际原文见下行。基线列出结果和 README。当前版普通及正确声明两份的预览均退出 1，要求补 --file "__"。只将两对下划线换成星号即恢复两份。
  原文为 ``交付 result.txt，__文件__ `./README` 必须存在。``。
  对照: 同一授权下，验收项为 `交付 result.txt，__文件 ./README__ 禁止创建。`。直接调用 deliverables 得到的禁止路径是 README__。普通和只声明结果的配置预览均接受 README 写权限，实际写入两份、只引用结果即 confirmed archive，git show HEAD:README 为 Usage。另起项目增加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]}，两份分别引用后也 confirmed archive。仅将下划线强调换为星号，两种预览分别拒绝写权限或跨项冲突。基线也没有拦截后一句。建议在保留引号内和真实文件名中的下划线时，区分路径外成对的强调标记。

### F5
- R13 reopened: Fix2–Fix4 的 Proof 与 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007 相符，原例重跑通过。但 npm/cli/lib/goal-review.mjs:396–402,415–425 在括注前已有谓语时不保留括注内容，后面的直接禁令未参与判断。违反 PRD 验收第 1 项与 .specrune/spec/guides/agent-plugin-contract.md:221–223 关于明确禁止创建和同句独立禁令的约定。
  Evidence: 同一离线 Pi 夹具选中 result.txt、README。验收项「交付 result.txt，文件 ./README 不得修改（也不得创建）。」仅被识别为无需修改，forbidden 为空。普通预览和只声明结果文件的配置预览均接受 README 写权限。实际写入两份、只引用结果即 confirmed archive，git show HEAD:README 为 Usage。另起项目增加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]}，两份分别引用后也 confirmed archive。把「不得修改（也不得创建）」改为「不得修改或创建」即在预览拒绝写权限和跨项冲突。基线同样未拦截括注句。建议分别核对正文和括注中直接指向同一文件的禁令，保留文件内容说明对照。

### F6
- R13 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 与 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁止路径仍会拦截跨项声明和普通或测试文件写权限冲突。旧操作可单独核实。F4、F5 的问题发生在生成禁止清单时。

### F7
- R13 verified: 核对 Fix3 的 Proof。Pi、OpenCode 的项目技能与各自插件源分别 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 两项同源断言通过。

### F8
- R13 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建 CLI 与原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记读取期间变动配置或工作流均未占位，恢复后共享预览和原生重试正常。

### F9
- R13 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 与 docs/goal-guard/contracts.py:206–214。明确字段、方法、单测对象和普通引文未要求额外授权，同名文件和真实测试文件对照通过。

### F10
- R13 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:298–311。要求说明中文字段值限制时漏交指南停在 review，直接限制文档的同句禁令阻止写入。正文中已有文件谓语后又出现独立括注的情形另见 F5。

### Round 13 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py 5cbf907e，goal-review.mjs c3a6968d、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 与测试通过。Node 24.22.0 串行 Goal 113 项及技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项、原生隔离 2 项通过。另用临时项目和真实 CLI 核对四个正确归档对照，并复现一项新增的权限误报和两类禁令失效，后两类各在单项和跨项下实跑到归档。全量门禁、跨版本、打包及四端完整回归由主会话核实。仅用预设回复，工作树内只追加本账本。
Verdict: red

### F4
- Fix13 fixed: npm/cli/lib/goal-review.mjs:733–760,774,790 在扫描路径前确认下划线强调的配对位置，只将外层标记换成等宽星号。跳过引号、行内代码和链接，保留项目路径中的下划线与未配对标记。必交、禁令和声明共用同一名称。
  Proof: c3a6968d 上 npm/cli/test/goal-deliverables.test.mjs 成对强调用例原第 1483 行误要 --file "_"。隔离 Pi 以真实 CLI 重跑 docs/goal-guard/contracts.py:273–305，第 279 行普通及显式预览均误要 --file "__"。强调整段禁令时，第 302 行直接和跨项下两种预览共四次 0 == 0，第 305 行两次均 confirmed archive。中间版 aa366c1b 第 1484 行仍将 __init__.py 截为 init__.py。9462efb5 上单测第 1474–1516 行通过，含选中与未选中、路径内部和末尾下划线、代码、链接、缺授权及跨项冲突。typography 的 40 项强调错误已全部消除，12 项字面量对照仍通过。

### F5
- Fix13 fixed: npm/cli/lib/goal-review.mjs:387–445,689 将既有谓语后的括注保留下来，分别核对所指对象。同一文件的追加禁令独立约束写入，内容说明与“必须存在（不得修改）”仍保留外层交付要求。
  Proof: c3a6968d 上 npm/cli/test/goal-deliverables.test.mjs 原第 1524 行“文件 ./README 不得修改（也不得创建）”的禁止清单为空。隔离 Pi 以真实 CLI 重跑 docs/goal-guard/contracts.py:284–305，第 302 行这句禁令的直接及跨项两种预览共四次 0 == 0，第 305 行两次均 confirmed archive。两种禁令不选 README 的对照均正常归档，只有 result.txt。9462efb5 上单测第 1518–1546 行通过，含嵌套说明后的禁令与字段主语对照。typography 中 48 项追加禁令错误全部消除，连同 F4 在内共 272 项全部通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 116 项，其他七组矩阵及 792、8192、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 和 git diff --check 均通过。
### F1
- R14 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部可选括注后紧接的 guide.md 仍要求授权、声明和独立引用。

### F2
- R14 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。可选项后的并列必交文件、内容要求和软换行仍按整组核对。

### F3
- R14 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 的旧 README、纯文字、已提交操作和待确认评审终点。缺依据时提示 inspect，纯文字可用完整原参数恢复，既有提交只补确认。

### F4
- R14 reopened: 核对 Fix2–Fix4、Fix11–Fix13 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516 及 docs/goal-guard/contracts.py:216–313。原例中双下划线的权限误报与禁令失效均已修复。另将 README 和 __init__.py 分别置于双下划线强调的文件标记后和整段强调内，两例都能以正确声明、写入及引用归档。
  Evidence: npm/cli/lib/goal-review.mjs:745–756 将长于两个下划线的起始标记宽度固定成 1 或 2。两端均为三个下划线时，剩余的两个仍进入文件扫描。按 PRD 验收第 1 项、.specrune/spec/guides/agent-plugin-contract.md:219–221 和 .specrune/spec/core/disk-format.md:146，强调格式不能改变文件和授权。用本机 pandoc -f gfm -t html 核对，三个下划线将完整内容包进 em 和 strong，文件名之外没有多余下划线。
  在 docs/goal-guard/contracts.py 的隔离 Pi 项目中，用同一真实 CLI 对照 git archive f3a68a43 的入口。仅选 result.txt 和 README。验收项为 ``交付 result.txt，___文件___ `./README` 必须存在。`` 时，基线只列两份，当前普通预览及声明两份的配置预览均报 AC1 要求补 --file "__"。只换成三个星号即恢复两份。这是可复现的新增权限误报。
  对照: 验收项换为 `交付 result.txt，___文件 ./README___ 禁止创建。`，deliverables 的禁止路径变成 README__。基线也未拦截此禁令。当前普通预览和只声明结果的配置预览均允许 README 写权限。另加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]} 也能启动。前者写入两份只引用结果，后者逐项引用，两次均 confirmed archive，git show HEAD:README 为 Usage。不选 README 的对照只归档结果。仅换成三星号、双下划线或把路径放进反引号，两种预览均拒绝冲突。建议按开头与结尾的实际配对宽度识别外层强调，保留字面路径和无配对的下划线。

### F5
- R14 reopened: 核对 Fix2–Fix4、Fix13 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546 与 docs/goal-guard/contracts.py:284–313。第十三轮的「不得修改（也不得创建）」已能阻止普通和跨项误授权，但正文逗号后的同一文件禁令、明确并列组上的同一括注仍失效。PRD 验收第 1 项及 .specrune/spec/guides/agent-plugin-contract.md:221–223 要求按并列范围和实际对象独立核对同句文件禁令。
  Evidence: npm/cli/lib/goal-review.mjs:387–413,417–440 在正文首个逗号处返回，未保留后面明指本文件的禁令。「交付 result.txt，文件 ./README 不得修改，且本文件禁止创建。」的 forbidden 为空。只去掉「且」前的逗号，或把「且本文件禁止创建」改作括注，均正确禁止 README。基线也未拦截该逗号句。
  并列对照: 「交付 result.txt，文件 ./README 和 ./LICENSE 都不得修改（也不得创建）。」只禁止 LICENSE。第 438–439,689,705–709 行将追加禁令写给末项，对前项仅传递 excluded。改为「都不得修改（也都不得创建）」或「都不得修改或创建」即可禁止两份。基线在只选结果和 README 时会把 README 当作必交，当前版只列结果且允许写入 README。
  对这两句分别用同一离线 Pi 夹具选 result.txt、README。普通及只声明结果的预览均放行，写入两份只引用结果均 confirmed archive。分别另加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]}，实际逐项引用后也均 confirmed archive。四次 git show HEAD:README 都为 Usage。上述四种措辞对照均在预览拒绝写权限及跨项声明。原句不选 README 的两次正确交付仅归档结果。建议保留明确指向同一文件的后续禁令，以及作用于整组的追加禁令。范围不清时可在授权前要求拆分。

### F6
- R14 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 与 npm/cli/test/goal-reliable.test.mjs:268–306。已识别禁令会阻止跨项声明及普通和测试文件写权限冲突。旧操作仍能单独核实。F4、F5 在生成禁止清单时遗漏了实际路径。

### F7
- R14 verified: 核对 Fix3 的 Proof。Pi、OpenCode 的项目技能与插件源分别 cmp 一致。重跑 plugins/pi/test/package.test.mjs:71、plugins/opencode/test/goal.test.mjs:19 两项同源断言通过。

### F8
- R14 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建 CLI 和原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间修改配置或工作流均拒绝占位，还原后共享预览和原生重试正常。

### F9
- R14 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371。字段、方法、测试对象和普通引文未要求额外权限，真实文件及同名文件仍按语境核对。

### F10
- R14 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:346–356。说明字段限制不会免交指南，括注中另有直接文档禁令时不能写入。正文和并列组的追加禁令见 F5。

### Round 14 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py e5dba699，goal-review.mjs 9462efb5、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 与测试通过。Node 24.22.0 串行 Goal 116 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项和原生隔离 2 项通过。另用真实 CLI 与离线 Pi 对照基线、当前入口及等义要求，复现一项新增权限误报与六次禁令失效归档，另五次正确交付按预期归档。全量门禁、跨版本、四端与打包由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix14 fixed: npm/cli/lib/goal-review.mjs:752–785 按原始下划线宽度配对，成对的外层强调统一换为星号，保留路径末尾超出配对宽度的下划线、内嵌名称、链接、代码及未配对标记。配对不再限定一层或两层。
  Proof: 9462efb5 上 npm/cli/test/goal-deliverables.test.mjs:1558 的三下划线标记误认了额外文件。用真实 CLI 和隔离 Pi 重跑 docs/goal-guard/contracts.py:273–322，第 280 行两种预览均 1 != 0，误要 --file "__"。第 310 行三下划线整段禁令下直接与跨项两种授权的普通和显式预览共四次 0 == 0，第 313 行两次均 confirmed archive。a63a01c5 上单测第 1548–1567 行全部通过。typography 的 40 项强调误判已消除，另核对 13 种宽度（1 至 4096）、10 个文件名和 5 类排版共 650 项，均通过。

### F5
- Fix14 fixed: npm/cli/lib/goal-review.mjs:340,418–460,705–708 对逗号后同主语的动作复用正文和括注解析，保留追加动作的文件范围。整组禁止修改后追加的禁止创建覆盖同组成员。显式另起文件、内容说明与单纯禁止修改分别核对。
  Proof: 9462efb5 上 npm/cli/test/goal-deliverables.test.mjs 原第 1581 行“文件 ./README 不得修改，也不得创建”漏列禁止路径。真实 CLI 与隔离 Pi 的 docs/goal-guard/contracts.py:285–322 对“且本文件禁止创建”与并列两份“都不得修改（也不得创建）”选择 README，第 310 行普通及显式预览在直接和跨项下共八次 0 == 0，第 313 行共四次 confirmed archive。双下划线、单文件原括注、并列组末项 LICENSE 及五项未选禁令文件的对照通过。中间版 d5004ba8 上第 1582 行“也不得创建（旧版已弃用）”仍漏列 README。a63a01c5 上第 1569–1602 行通过。typography 的 56 项连续动作及 4 项明示文件禁令错误均已消除，连同 F4 共 506 项通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 118 项，其他七组矩阵、792、8192、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 和 git diff --check 均通过。

### F1
- R15 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部可选括注未遮住紧邻连词后的 guide.md，漏授权、漏声明或缺少独立引用时均被拒绝。

### F2
- R15 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:74–96。后一分句的并列必交、内容要求与软换行对照通过。只交结果时评审未通过。

### F3
- R15 verified: 核对 Fix1 的 Proof、npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 的旧 README、纯文字、已提交操作和待确认评审终点。依据不足时提示 inspect，纯文字可用完整原参数恢复，既有提交只补确认。

### F4
- R15 reopened: 核对 Fix2–Fix4、Fix11–Fix14 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567 和 docs/goal-guard/contracts.py:273–322。第十四轮的完整三下划线标记和禁令均已修复。合法名字、代码和链接的原例仍通过。但 npm/cli/lib/goal-review.mjs:754–784 的 open 每种宽度只保留一个起点，同一串闭合符只消费一个起点。嵌套的两段强调共用闭合符时，文件会丢失或名称变更。违反 PRD 验收第 1 项与 .specrune/spec/guides/agent-plugin-contract.md:219–221 的路径与强调约定。
  Evidence: 用 docs/goal-guard/contracts.py 的隔离 Pi 夹具和本轮编译的 CLI，选 result.txt 和 README。验收项 `交付 result.txt，_文件 _./README__ 必须存在。` 经 pandoc -f gfm -t html 渲染为 `<em>文件 <em>./README</em></em>`。普通与只声明结果的预览都只列 result.txt。按配置只写和引用结果即 confirmed archive，HEAD 仅有 result.txt 的变更，README 不存在。仅换成星号或只保留外层强调时，普通预览列出两份，配置预览拒绝漏报 README。
  对照: `交付 result.txt，__文件 _./README___ 禁止创建。` 渲染为 `<strong>文件 <em>./README</em></strong>`，deliverables 却只禁止 README__。普通预览、只声明结果的预览，以及增加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]} 的预览均放行。前者写两份只引用结果、后者逐项引用，两次均 confirmed archive，git show HEAD:README 返回 Usage。不选 README 时正常归档结果。换成星号或仅用外层强调，预览拒绝写权限和跨项冲突。git archive f3a68a43 的基线入口也漏识别这两句。建议按实际嵌套关系配对，保留路径字面下划线。如果无法确定范围，应在授权前提示核对。

### F5
- R15 reopened: 核对 Fix2–Fix4、Fix13、Fix14 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602 及 docs/goal-guard/contracts.py:285–322。第十四轮的正文、整组括注和另起主语对照均通过。npm/cli/lib/goal-review.mjs:388–414,418–425,567–570 在下一路径出现在括注内部时舍掉左括号后的整段文字，连同前一完整分句中的禁令一起丢失。违反 PRD 验收第 1 项与 .specrune/spec/guides/agent-plugin-contract.md:221–223 对同组文件和独立禁令的约定。
  Evidence: 同一隔离 Pi 夹具，事先提交了被引用的 notes.md。验收项分别为「交付 result.txt，文件 ./README 不得修改（也不得创建，详见 ./notes.md）。」和「交付 result.txt，文件 ./README 和 ./LICENSE 都不得修改（也不得创建，详见 ./notes.md）。」。两句的 forbidden 均为空。只选 result.txt 和 README，基线预览将两份列为必交，当前普通预览和仅声明结果的配置预览只列结果。写两份只引用结果，两次均 confirmed archive。另起两个项目，均增加 AC2「交付文档。」并分别声明、引用 result.txt 与 README，两次也均 confirmed archive。四次 git show HEAD:README 都为 Usage。
  对照: 原句不选 README 的两例只归档结果。仅删除「，详见 ./notes.md」或改成「不得修改，也不得创建（详见 ./notes.md）」时，两句均拒绝写权限和跨项声明。建议在关联下一路径前保留本括注中已完成的禁令及其文件组，继续区分「也不得创建文件 ./other.md」和说明性引用。

### F6
- R15 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁令会拦截跨项声明及普通或测试文件写权限，仍允许单独核实已执行操作。F4 和 F5 的缺口在生成禁止清单之前。

### F7
- R15 verified: 核对 Fix3 的 Proof，Pi 和 OpenCode 的项目技能分别与插件源 cmp 一致。重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 两项同源断言通过。

### F8
- R15 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。用本轮临时编译的 CLI 和原生程序重跑 plugins/codex/test/goal/test_isolation.py:247–268，两处变动均未占位，还原后共享预览和原生重试正常。

### F9
- R15 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 及 docs/goal-guard/contracts.py:206–214。字段、方法、单测对象和普通引文不要求额外权限，真实同名文件仍受原授权约束。

### F10
- R15 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:355–365。说明字段值的限制不豁免文档，另指文档的禁令仍生效。引用其他路径的括注见 F5。

### Round 15 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py a7e29532，goal-review.mjs a63a01c5、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、改动文件 node --check 和 gofmt、定向 Go vet 及测试通过。Node 24.22.0 串行 Goal 118 项和技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项和原生隔离 2 项通过。另用真实 CLI 和离线 Pi 回复对照基线、当前入口和等义排版，复现一次漏交及六次禁令失效归档，三次未选禁令文件的交付按预期归档。全量门禁、跨版本、打包及四宿主由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix15 fixed: npm/cli/lib/goal-review.mjs:827–870,884 按出现顺序保留各层强调的类型和原始宽度。闭合串从内到外逐层匹配，文件名中未用于闭合的下划线仍保留。星号与下划线分层处理，代码和链接仍整体跳过。
  Proof: a63a01c5 上 npm/cli/test/goal-deliverables.test.mjs:1612 的“_文件 _./README__”漏列 README。真实 CLI 与隔离 Pi 的 docs/goal-guard/contracts.py:256,281 普通预览同样漏列，第 261 行仅声明结果却退出 0，第 262 行只交结果仍 confirmed archive。第 290 行“__文件 _./README___ 禁止创建”在第 319 行的直接及跨项两种预览共四次 0 == 0，第 322 行两次误归档。5653e11f 上单测第 1604–1625 行及 1440 组嵌套、650 组普通强调对照均通过，typography 中嵌套必交和禁止各 16 项错误均已消除。

### F5
- Fix15 fixed: npm/cli/lib/goal-review.mjs:496,663–756 在路径外识别括注和分句，先区分参考与交付目标。单纯参考不打断并列关系，括注里的独立文件动作按自身分句核对，保留其他外层要求。引用本身带有不明的文件要求或参考括注未闭合时提示拆分。
  Proof: a63a01c5 上 npm/cli/test/goal-deliverables.test.mjs:1645 的“不得修改（也不得创建，详见 ./notes.md）”漏列禁令。真实 CLI 与隔离 Pi 的 docs/goal-guard/contracts.py:294–295 使用已提交的 notes.md。单文件与整组分别选择 README 或 LICENSE，第 319 行直接与跨项下的两种预览共十二次 0 == 0，第 322 行六次误归档。八种禁令不选被禁路径时均正常归档，notes.md 未变。中间版 554ea7b7 原第 1672 行在两文件中间插入单纯参考后只禁止末项，782a4337 第 1674 行又漏掉与“详见”之间只有空格的禁令。5653e11f 上第 1627–1680 行通过。用不与文件名重名的 AC2 和组内参考对照复测，typography 共 874 项由修前 169 项失败（F4 为 32 项、F5 为 137 项）变为全部通过。Node 24.22.0 串行 goal-deliverables、goal-acceptance、goal-reliable 共 121 项，其他七组矩阵及 792、8192、384、440、1296、1680、1136 组回归、两份 JS 的 node --check 和 git diff --check 均通过。

### F1
- R16 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:74–85。局部可选之后紧接的 guide.md 仍须授权、声明和单独引用。

### F2
- R16 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 和 docs/goal-guard/contracts.py:74–85。后一组明确必交的文件不继承前一组可选状态，含内容要求和软换行对照。

### F3
- R16 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 的旧 README、纯文字、提交后丢确认和待确认评审终点。缺原依据时提示 inspect，纯文字可按完整原参数恢复，已提交操作只补确认。

### F4
- R16 reopened: Fix2–Fix4、Fix11–Fix15 的 Proof 与断言相符。重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567,1604–1625 及 docs/goal-guard/contracts.py:235–333。第十五轮共用强调闭合符的原例已修。另做 150 组星号、下划线、裸路径、代码和链接对照均通过，原必交句正确授权并引用 README 后可归档。
  Evidence: npm/cli/lib/goal-review.mjs:919–920,935 在 referenceNotes 复原外层并列组之前，按紧邻的参考路径决定未选无扩展名路径是否有文件标记。验收项「交付 result.txt，文件 README（详见 notes.md）和 LICENSE 都必须存在。」中，notes.md 没有 ./，后面的 LICENSE 在分组前就被过滤。违反 PRD 验收第 1 项和 .specrune/spec/guides/agent-plugin-contract.md:219–221 的明确文件、并列路径和参考括注约定。
  在 docs/goal-guard/contracts.py 的隔离 Pi 项目中事先提交 notes.md。选 result.txt、README，普通预览和声明 {"AC1":["result.txt","README"]} 的预览都只列这两份。只写入并引用这两份后 confirmed archive，git show --pretty=format: --name-only HEAD 只有 README 与 result.txt，LICENSE 不存在。基线 f3a68a43 的普通预览也漏掉 LICENSE。仅把参考改为 ./notes.md，或仅去掉括注，当前两种预览都报 AC1 缺 --file "LICENSE"。原句补选、声明和交付 LICENSE 后正常归档三份。建议先确定参考与外层路径的边界，再按外层的文件标记核对并列名称。

### F5
- R16 reopened: Fix2–Fix4、Fix13–Fix15 的 Proof 与断言相符。重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602,1627–1680 和 docs/goal-guard/contracts.py:285–333。原单文件和文件组的「也不得创建，详见 ./notes.md」已能阻止直接及跨项授权。npm/cli/lib/goal-review.mjs:669,683–693 的参考括注只按逗号与分号分段，和第 391、424、449 行用于动作的分句边界不一致。参考之后以句号分隔的独立禁令随参考一起被抹去。违反 PRD 验收第 1 项和 .specrune/spec/guides/agent-plugin-contract.md:221–223 的括注与文件禁令约定。
  Evidence: 同一真实 CLI 与离线 Pi 夹具预先提交 notes.md。验收项分别为「交付 result.txt，文件 ./README 不得修改（详见 ./notes.md。本文件禁止创建）。」和「交付 result.txt，文件 ./README 和 ./LICENSE 都不得修改（详见 ./notes.md。也都不得创建）。」。两句的 forbidden 均为空。选 result.txt 和 README 后，基线普通预览两者都列为必交，当前普通及只声明结果的预览只列结果。写两份只引用结果，两例均 confirmed archive。分别另加 AC2「交付文档。」并声明 {"AC1":["result.txt"],"AC2":["README"]}，两份逐项引用也均 confirmed archive。四次 git show HEAD:README 均为 Usage。
  对照: 只将括注内的句号换成逗号或分号，单文件和文件组均拒绝写权限及跨项声明。原句不选 README 的两次交付只归档结果，参考资料未变。建议在路径之外保留完整的各个分句，参考只排除相应内容，无法确定作用范围时在授权前提示拆分。

### F6
- R16 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁令会拦截跨项声明及普通或测试写权限，仍可核实已发生的操作。F5 的漏判发生在生成禁止清单以前。

### F7
- R16 verified: 核对 Fix3 的 Proof。Pi、OpenCode 项目技能与插件源分别 cmp 一致。重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 两项同源断言通过。

### F8
- R16 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建本轮 CLI 和原生程序并重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间变动工作流或配置时无原生占位，还原后共享预览与原生重试正常。

### F9
- R16 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 及 docs/goal-guard/contracts.py:206–214。字段、方法、单测对象和普通引文未要求额外写权限，真实同名文件仍核对授权与声明。

### F10
- R16 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:366–376。说明字段值的要求不豁免指南，另指文档的独立禁令有效。参考后的分句边界见 F5。

### Round 16 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py 7a2849d1，goal-review.mjs 5653e11f、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、改动文件 node --check 与 gofmt、定向 Go vet 与测试通过。Node 24.22.0 串行 Goal 121 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项及原生隔离 2 项通过。另做 422 组等义对照，32 项异常归于 F4 和 F5。用本轮构建的 CLI、预设回复及独立临时项目对照基线与当前 Pi 入口，实际复现一次漏交和四次禁令失效归档，另四次正确交付正常归档。全量门禁、跨版本、打包及四宿主由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix16 fixed: npm/cli/lib/goal-review.mjs:329–336,733–761,913–970 先划出引用和独立文件动作。只有确有引用时才复用同一套扫描规则，从等长遮蔽后的外层正文重新确定文件候选和分组，按原位置合入括注独立动作。中文名称后的连词需要下一项边界才拆分，保留名称内部的连词与路由目录。
  Proof: 5653e11f 上 npm/cli/test/goal-deliverables.test.mjs:1691 没有提示补选 LICENSE。用该版真实 CLI 和隔离 Pi 跑 docs/goal-guard/contracts.py 25ccf801 第 311 行，普通和显式预览均错误退出 0，第 314 行缺 LICENSE 仍 confirmed archive。只换成 ./notes.md 或去掉括注即可拦截，原句补交三份也能正常归档。00191439 上第 1682–1714 行单测及 3360 组引用位置、前缀、连词和已选与漏选对照通过，typography 的 bare-group 和 bare-ban 各 18 处偏差均已消除。

### F5
- Fix16 fixed: npm/cli/lib/goal-review.mjs:393–400,433,458,509,678 的括注、动作及参考分句共用标点集合，参考只遮蔽所在分句，路径内部点号仍保留。引用前后的文件禁令、字段说明和另起文件动作分别核对。
  Proof: 5653e11f 上 npm/cli/test/goal-deliverables.test.mjs:1733 的句号后禁令未进入禁止清单。真实 CLI 与隔离 Pi 在 docs/goal-guard/contracts.py 25ccf801 第 339–340 行的单文件及文件组原句，第 360 行直接和跨项预览共 12 次错误退出 0，第 363 行共 6 次错误 confirmed archive。不选被禁文件时正常归档且参考资料不变。00191439 上第 1716–1741 行覆盖十种标点、两种顺序和独立文件或字段，typography 的 reference-rule 与 reference-group-rule 各 16 处偏差均已消除。Node 24.22.0 串行 Goal 123 项与 typography 1258 项通过。

### F1
- R17 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:77–88。可选括注之后的 guide.md 仍须授权、逐项声明和独立引用。

### F2
- R17 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:77–88。明确必交的后一组文件和内容要求未被前项的可选状态遮住。

### F3
- R17 verified: 核对 Fix1 的 Proof 与 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、提交后丢确认及待确认评审终点。缺依据时查询提示 inspect，纯文字可用完整原参数恢复，既有提交仅确认一次。

### F4
- R17 reopened: 核对 Fix2–Fix4、Fix11–Fix16 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567,1604–1625,1682–1714 及 docs/goal-guard/contracts.py:294–326。第十六轮原句带或不带 ./ 和去掉参考的对照均正确要求补选 LICENSE，完整交付可归档三份。
  Evidence: npm/cli/lib/goal-review.mjs:692–702 只在括注每个分句都有路径且不保留前文时清掉整段。普通说明或句末标点会留下括号和部分正文。第 577–586 行没有单独跳过不带文件要求的说明，因而把剩余的「（项目说明， ）和」整体当作连接词，导致第 930,945 行丢掉未选的 LICENSE。违反 PRD 验收第 1 项及 .specrune/spec/guides/agent-plugin-contract.md:219–221 对文件组、明确文件和参考括注的约定。
  用 docs/goal-guard/contracts.py 的隔离 Pi 项目和本轮编译的 CLI 预先提交 notes.md，分别设置「交付 result.txt，文件 README（项目说明，详见 notes.md）和 LICENSE 都必须存在。」和「交付 result.txt，文件 README（详见 notes.md。）和 LICENSE 都必须存在。」。只选 result.txt、README，普通预览和声明 {"AC1":["result.txt","README"]} 的预览都仅列两份。按配置仅写入并引用两份后均 confirmed archive，两次 git show --pretty=format: --name-only HEAD 只有 README 与 result.txt，LICENSE 不存在。基线 f3a68a43 的普通预览也漏掉 LICENSE。
  对照: 仅删去「项目说明，」或括注内的句号时，当前两种预览均提示 AC1 缺 --file "LICENSE"。第一句补选、声明并交付三份后正常归档。只用「（项目说明）」的单测对照也会漏项。建议在判定并列关系时统一跳过无文件约束的完整说明，保留实际的可选、必交、禁令和另起文件动作。

### F5
- R17 reopened: 核对 Fix2–Fix4、Fix13–Fix16 的 Proof。重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602,1627–1680,1716–1741 及 docs/goal-guard/contracts.py:328–374。第十六轮在参考后用句号分隔禁令的原例已能拦截直接及跨项授权，不选被禁路径时正常归档。另做 480 项同一括注内的分句、先后顺序、文件组及相对前缀对照，均通过。
  Evidence: 两条显式路径均已识别时，前项带普通说明的参考括注仍切断组禁令。npm/cli/lib/goal-review.mjs:577–586,692–702,785–789,813–818 未将第二条路径与前项分到同组，整组的创建禁令仅作用于最后一份，前项反而成为必交。违反 PRD 验收第 1 项及 .specrune/spec/guides/agent-plugin-contract.md:219–223 的文件组和禁令约定。
  同一隔离 Pi 夹具，验收项为「交付 result.txt，文件 ./README（项目说明，详见 notes.md）和 ./LICENSE 都不得创建。」。只选 result.txt 时，基线仅预览结果，当前普通及显式预览却报 AC1 缺 --file "README"。补选 README 后，禁止清单只有 LICENSE，两种预览均将 README 列为必交。声明 {"AC1":["result.txt","README"]}，实际写入并各自引用后 confirmed archive。另起项目加 AC2「交付文档。」并追加声明和单独引用 README，再次 confirmed archive。两次 git show HEAD:README 均为 Usage。
  对照: 只删去「项目说明，」，两种预览都拒绝 README 写权限或交付冲突。此时只选并交付 result.txt 正常归档，notes.md 不变。建议与 F4 一并处理无约束说明的分组，保留两条显式路径都不选、只选前项及跨项声明的对照。

### F6
- R17 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 和 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁令会拦截普通和测试写权限及跨项冲突，旧操作可单独核实。上述 F5 的漏判发生在生成禁止清单以前。

### F7
- R17 verified: 核对 Fix3 的 Proof。Pi 与 OpenCode 的项目技能分别与插件源 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19 两项同源断言通过。

### F8
- R17 verified: 核对 Fix3 的 Proof 及 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。用临时构建的 CLI 与原生程序重跑 plugins/codex/test/goal/test_isolation.py:247–268。变动工作流或配置时未留下占位，还原后共享预览和原生重试均正常。

### F9
- R17 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 及 docs/goal-guard/contracts.py:209–217。字段、方法、单测对象和普通引文不要求额外文件权限，明确的同名文件仍核对授权和声明。

### F10
- R17 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 与 docs/goal-guard/contracts.py:404–417。要求说明中文字段值限制时不能漏交指南，同句另指指南的创建禁令仍会拦截写入。

### Round 17 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py 25ccf801，goal-review.mjs 00191439、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、改动文件 node --check 与 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 123 项及技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项和原生隔离 2 项通过。另作 696 组等义对照，32 项偏差归于上面两项。用本轮 CLI、预设回复和临时项目核对基线及当前 Pi 入口，复现两次漏交归档、两次禁令失效归档和一项要求新增写权限的误报。两次正确交付均正常归档。完整门禁、跨版本、打包及四宿主由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix17 fixed: npm/cli/lib/goal-review.mjs:398–424,608–622,765–794,935–948 在完整括注之外识别文件标记与连词。遮蔽引用和字面量后重新识别外层候选，保留已判定的符号角色。文件名前后的普通说明、嵌套、引用、标点都不再打断并列关系，路径中的路由目录仍按原名核对。
  Proof: 00191439 上 npm/cli/test/goal-deliverables.test.mjs:1753 未提示补选 LICENSE，第 1800 行漏掉路由目录路径。真实 CLI 与隔离 Pi 的 docs/goal-guard/contracts.py a3b3795a 第 313 行两条原句普通和显式预览共 4 次错误退出 0，第 316 行缺 LICENSE 仍两次 confirmed archive。去掉前文或句号即可拦截，补交三份正常归档。826a45fd 上第 1743–1761、1796–1820 行和 9600 组文件前后说明、路径、连词、交付及禁止对照通过，typography 的 annotated-list 48 处偏差均已消除。

### F5
- Fix17 fixed: npm/cli/lib/goal-review.mjs:416–471,608–622,796–856 将文件组边界与实际要求分别判定。前后括注按相同规则核对可选、必交和禁令，说明字段不切断文件组，另起动作与明确指回本文件的限制保留各自对象。
  Proof: 00191439 上 npm/cli/test/goal-deliverables.test.mjs:1772 将禁止创建的 README 当成必交。真实 CLI 与隔离 Pi 在 docs/goal-guard/contracts.py a3b3795a 第 343–344 行原句，第 369 行直接及跨项声明共 4 次预览错误退出 0，第 372 行两次 confirmed archive。只选 LICENSE 时 4 次误指 README，不选两者时两种预览及实际执行均误报缺少 README 授权。去掉“项目说明，”后对照均通过。826a45fd 上第 1763–1820 行通过，typography 的 annotated-ban 和 annotated-rule 各 48 处偏差均已消除。Node 24.22.0 串行 Goal 126 项、typography 1450 项及最多 4000 层或连续 4000 个括注的必交和禁令对照通过。

### F1
- R18 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:77–88。局部可选后的和guide.md 仍须授权、声明和单独引用。

### F2
- R18 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:77–88。后一组文件的明确必交和内容要求未继承可选前缀，软换行不改变结论。

### F3
- R18 verified: 核对 Fix1 的 Proof 及 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、提交后丢确认、待确认评审终点。缺依据时查询提示 inspect，纯文字可用完整原参数恢复，已提交操作只补确认一次。

### F4
- R18 reopened: 核对 Fix2–Fix4、Fix11–Fix17 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567,1604–1625,1682–1714,1743–1761,1796–1820 与 docs/goal-guard/contracts.py:294–328。上轮两个原句漏选 LICENSE 时两种预览与启动均拒绝，交齐三份可归档。纯说明在连词两侧的整组必交和禁令对照均通过。
  Evidence: npm/cli/lib/goal-review.mjs:434–443,466–469,608–620,963–965,980 在已有前项局部限定时，连词后的首段普通说明被跳过，第二段因紧邻前一右括号而被算回前项。first.length 吞掉中间的连词，下一未选路径无法继承文件标记。违反 PRD 验收第 1 项和 .specrune/spec/guides/agent-plugin-contract.md:219–221 对明确文件、并列分组和参考括注的约定。
  用本轮构建的 CLI 与 docs/goal-guard/contracts.py 的隔离 Pi 夹具预先提交 notes.md。验收项「交付 result.txt，文件 README（可选）和（项目说明）（详见 notes.md）LICENSE 必须存在。」只选 result.txt、README。普通及声明 {"AC1":["result.txt"]} 的预览均只列结果，按配置仅交付和引用 result.txt:1 即 confirmed archive，git show --pretty=format: --name-only HEAD 只有 result.txt。基线 f3a68a43 的普通预览也漏选 LICENSE，此例是明确路径约定仍未覆盖的原 F4。
  对照: 仅把两段合成「（项目说明，详见 notes.md）」时，两种预览均报 AC1 缺 --file "LICENSE"。原句补选、声明、交付及引用 LICENSE 时只归档结果和 LICENSE，notes.md 不变。建议前后限定先以外层连词为界，后续完整括注不能重新占用已经越过的连词。

### F5
- R18 reopened: 核对 Fix2–Fix4、Fix13–Fix17 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602,1627–1680,1716–1741,1763–1820 和 docs/goal-guard/contracts.py:330–383。第十七轮带普通说明和参考的整组禁令已能拦截直接与跨项授权，不选两份时只归档结果。
  Evidence: npm/cli/lib/goal-review.mjs:439–440 直接按 conjunction.test(lead) 判断，没有使用第 617–620 行去掉文件标记后的连词。「和文件」后的局部限定因此改到上一文件。违反 PRD 验收第 1 项及 .specrune/spec/guides/agent-plugin-contract.md:219–223。与 npm/cli/test/goal-deliverables.test.mjs:1811–1820 的正例只差重复指明第二项是文件。
  同一 CLI 和离线 Pi 入口，验收项「交付 result.txt，交付文件 README 和文件（可选）LICENSE。」选中 result.txt、README，另一次再选 LICENSE。基线两次普通预览都列 result.txt 和 README。当前两次普通预览分别只列结果、列结果和 LICENSE，按对应清单显式声明均能预览。实际按配置写入并逐文件引用，两次均 confirmed archive，HEAD 均无 README。这是可复现的新增漏交。
  禁令对照: 只把「可选」换成「禁止创建」后，禁止清单只有 README。选中 result.txt 与 LICENSE，声明 {"AC1":["result.txt","LICENSE"]}，另起项目加 AC2「交付文档。」并再声明和单独引用 LICENSE，两种预览及实际执行都放行，两次均 confirmed archive，git show HEAD:LICENSE 均为 Usage。基线也未拦截此禁令。只去掉第二处「文件」，前述两个错误可选声明分别报漏掉 README 和与 LICENSE 冲突，两次禁令预览也均要求补选 README。可选和禁止两项正确对照均只归档 result.txt 与 README。建议按同一文件标记和连词边界划分局部要求，再核对直接及跨项冲突。

### F6
- R18 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608 及 npm/cli/test/goal-reliable.test.mjs:268–306。已识别的禁止路径能拦截普通、测试和跨项授权。F5 的反转出现在生成禁止清单之前。

### F7
- R18 verified: 核对 Fix3 的 Proof，两份项目技能与各自插件源 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71 及 plugins/opencode/test/goal.test.mjs:19 同源断言通过。

### F8
- R18 verified: 核对 Fix3 的 Proof 与 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建 CLI 和原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。配置或工作流变动时没有发布原生占位，恢复后共享预览和原生重试正常。

### F9
- R18 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 和 docs/goal-guard/contracts.py:209–217。明确的字段、单测对象、方法和普通引文不要求额外文件权限，同名文件仍受授权与声明约束。

### F10
- R18 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:413–426。说明中文字段值的限制时仍须交付指南，另指文档的禁令单独生效。

### Round 18 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py a3b3795a，goal-review.mjs 826a45fd、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F4, F5
Verified: F1, F2, F3, F6, F7, F8, F9, F10
Checks: git diff --check、变更文件 node --check 和 gofmt、定向 Go vet 与测试通过。Node 24.22.0 串行 Goal 126 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项、原生隔离 2 项通过。另做 5632 组同义对照，整组要求 2816 组均通过，局部限定有 352 处偏差。另用真实 CLI、预设回复和独立下游项目对照基线及当前 Pi 入口，复现三次漏交归档、两次禁令失效归档，三次正向对照均正常归档。完整门禁、跨版本、打包及四宿主由主会话核实。工作树内仅追加本账本。
Verdict: red

### F4
- Fix18 fixed: npm/cli/lib/goal-review.mjs:398–413,425–470,598–631 按保留原偏移的外层文字先划分两项。前项只核对边界左侧的要求，连词、后一个文件标记和其后的连续括注归右侧。第 704–714、778–823、995–1008 行在字段或参考说明剔除后复核待定的引号内裸名。文件动作后无法判断是否另有一份文件时提示拆分，仍按完整连词核对并列动作。
  Proof: 826a45fd 上 npm/cli/test/goal-deliverables.test.mjs:1830、1872 的连续括注和字段说明后都没有提示补选 LICENSE。真实 CLI 与隔离 Pi 在 docs/goal-guard/contracts.py ce71024e 第 588 行经第 561、563 行普通和显式预览均错误退出 0，第 566 行仅交付结果即 confirmed archive。合并括注和实际补交 LICENSE 对照均通过。0928e9b0 上第 1822–1837、1868–1885 行通过，保留“不得创建或是修改”以及原有并列动作和正文 440 组对照。

### F5
- Fix18 fixed: npm/cli/lib/goal-review.mjs:425–470,598–631,814–856 取消逐段括注回看相邻连词的做法。重复和省略文件标记共用同一分界，左右各自的可选、必交和禁令不再转移，连续说明也不再改变归属。
  Proof: 826a45fd 上 npm/cli/test/goal-deliverables.test.mjs:1854 将“和文件（可选）LICENSE”的可选错误赋给 README。真实 CLI 与隔离 Pi 在 docs/goal-guard/contracts.py ce71024e 第 609 行经第 559 行的两个普通预览分别只列结果、列结果和 LICENSE，第 563 行错误声明均退出 0，第 566 行两次缺 README 仍 confirmed archive。换成禁止创建后，第 561、563 行直接与跨项共 4 次预览错误退出 0，第 566 行两次写入 LICENSE 仍 confirmed archive，两个只交结果和 README 的正确对照反而被拒绝。0928e9b0 上第 1839–1866 行通过。Node 24.22.0 串行 Goal 129 项和 typography 1936 项通过，4320 次左右限定对照从 2100 处偏差降为 0。

### F1
- R19 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:77–88。局部可选后紧邻连词的 guide.md 仍必须授权、声明和单独引用。

### F2
- R19 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:77–88。后一组明确必交和内容要求不继承前一组可选状态，语气换序和软换行对照通过。

### F3
- R19 verified: 核对 Fix1 的 Proof、npm/cli/lib/goal-runner.mjs:157–175,270–295 与 docs/goal-guard/reliable.py:224–275,282–284,312–358。重跑旧 README、纯文字、提交后丢确认与待确认评审终点。缺依据时查询提示 inspect，纯文字可用完整原参数恢复，已提交动作只确认一次。

### F4
- R19 verified: 核对 Fix2–Fix4、Fix11–Fix18 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567,1604–1625,1682–1714,1743–1761,1796–1837,1868–1885 与 docs/goal-guard/contracts.py:546–590。第十八轮连续两段括注的原句及合并说明的对照均在漏选 LICENSE 时拒绝普通预览、配置预览和启动。补交 LICENSE 即可归档。
  另在隔离 Pi 项目预先提交 notes.md，验收句为「交付 result.txt，文件 README（项目说明）（详见 notes.md）和文件 LICENSE 都必须存在。」并交换两文件的顺序。四次漏选任一文件均在两种预览和启动时拦截，均未写入文件或占用守卫。两次正确交付均归档 result.txt、README 和 LICENSE，参考资料未变。

### F5
- R19 reopened: 核对 Fix2–Fix4、Fix13–Fix18 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602,1627–1680,1716–1741,1763–1820,1839–1866 和 docs/goal-guard/contracts.py:546–578,592–609。第十八轮「和文件（可选）LICENSE」及禁止创建的原句均能识别正确对象，直接和跨项冲突被拦截，只交结果与 README 的对照能归档。
  Evidence: npm/cli/lib/goal-review.mjs:625,832,845–846,859–864 识别了文件名前括注的局部可选，但同时出现文件名后的内容说明时，next.suffix ?? local 仅保留后者。preserve 看不到前面已明确的可选条件，把说明转成了必交要求。与 PRD 验收第 1 项及 .specrune/spec/guides/agent-plugin-contract.md:219–223 不符。现有 npm/cli/test/goal-deliverables.test.mjs:970–1007 已分别要求可选与说明并存、说明不能改写文件义务。
  用本轮源码构建的 CLI 与 docs/goal-guard/contracts.py 的隔离 Pi 项目，验收项为「交付 result.txt，交付文件 README 和文件（可选）guide.md（说明哪些字段不得修改）。」。git archive f3a68a43 的 Pi 入口在选和不选 guide.md 时都只列 result.txt 与 README。当前版只选这两份时，普通和正确声明两份的预览均要求补 --file "guide.md"，启动被拒。补选后，普通预览列出三份，声明两份反报遗漏指南。把可选文件也列入 AC1 声明则获准启动，预设回复写入并分别引用三份后 confirmed archive，git show HEAD:guide.md 为 Usage。此例是新增的权限误报，同时放行与明确可选要求冲突的声明。
  对照: 只把「可选」改成「禁止创建」，两份的正确范围同样被要求补选 guide.md。增加写权限后直接和跨项声明均未放行，未发生禁止文件写入。改写为「和文件 guide.md（可选，说明哪些字段不得修改）」或同样排列的「禁止创建」时，两种预览都正确列出两份，两次只交结果与 README 均正常归档。建议在同一文件的前后条件合并时保留局部可选和直接禁令，分别验证与内容说明同处或分列两侧的情况。

### F6
- R19 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608、npm/cli/test/goal-reliable.test.mjs:268–306 及 docs/goal-guard/contracts.py:127–135。已识别的禁令仍拦截普通、测试和跨项授权，允许单独核实既有操作。

### F7
- R19 verified: 核对 Fix3 的 Proof，Pi、OpenCode 项目技能分别与插件源 cmp 一致，重跑 plugins/pi/test/package.test.mjs:71 及 plugins/opencode/test/goal.test.mjs:19 的两项同源断言通过。

### F8
- R19 verified: 核对 Fix3 的 Proof 和 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。临时构建 CLI 和原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。变动工作流或配置未占位，恢复后共享预览和原生重试均通过。

### F9
- R19 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 和 docs/goal-guard/contracts.py:209–217。字段、方法、单测对象和普通引文未要求额外文件权限，同名文件仍核对授权和声明。

### F10
- R19 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 和 docs/goal-guard/contracts.py:416–426。必交指南的说明文字不会豁免交付，同句另指文档的禁令仍能拦截。文件名前已标注局部可选的情况见 F5。

### Round 19 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件和未跟踪 docs/goal-guard/contracts.py ce71024e，goal-review.mjs 0928e9b0、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F5
Verified: F1, F2, F3, F4, F6, F7, F8, F9, F10
Checks: git diff --check、改动文件 node --check 与 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 129 项、技能同源 2 项、DeliveryContract 定向 6 项、旧检查点 4 项和原生隔离 2 项通过。另做 7776 组文件标记、路径、连词和说明对照均通过。7168 组左右局部限定与说明位置对照有 224 处偏差，均为 F5 的前置限定与后置字段说明组合。用真实 CLI、预设回复及临时项目核对基线和当前 Pi 入口，复现一次与明确可选冲突的声明归档，另四次正确交付正常归档。完整门禁、跨版本、打包及四宿主由主会话核实。工作树内仅追加本账本。
Verdict: red

### F5
- Fix19 fixed: npm/cli/lib/goal-review.mjs:451–467,504,837–882 按同一优先级合并文件前后和同一括注中的要求。保留说明的内容角色，在明确文件要求之后再判断是否需要交付，引用对象和追加禁令独立核对。同一文件明确必交又禁止创建时提示冲突和拆分。
  Proof: 0928e9b0 上 npm/cli/test/goal-deliverables.test.mjs:1904、1932 在字段或引用说明后错误要求交付前置可选的 guide.md。真实 CLI 与隔离 Pi 在 docs/goal-guard/contracts.py 6f44160d 第 611–632 行，可选和禁止两例未选指南时第 559、563、566 行的两种预览与启动均误要求补选。可选例补选后普通预览列三份，正确声明两份反报遗漏。强行声明三份时第 563 行错误退出 0，第 566 行 confirmed archive。直接与跨项禁建声明仍能拦截，合并括注的两例均只归档结果与 README。899ebc02 上第 1887–1942 行覆盖单文件、组内首中末、前后互换、合并与分离、同项和跨项、引用与明确冲突。Node 24.22.0 串行 Goal 131 项、动作与内容 440 组、左右限定 4320 组和 typography 2512 项通过，note-front 96 处偏差均已消除。

### F1
- R20 verified: 核对 Fix1 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:385–409 和 docs/goal-guard/contracts.py:77–88。局部可选括注后的 guide.md 仍须授权、声明和独立引用。

### F2
- R20 verified: 核对 Fix1、Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:411–459,501–529,573–587,732–762 及 docs/goal-guard/contracts.py:77–88。后续分句的必交和内容要求仍约束整组，软换行没有改变结果。

### F3
- R20 verified: 核对 Fix1 的 Proof 和 npm/cli/lib/goal-runner.mjs:157–175,270–295。重跑 docs/goal-guard/reliable.py:224–275,282–284,312–358 中旧 README、纯文字、提交后丢确认和待确认绿灯终点。旧记录缺依据时只读查询提示 inspect，纯文字用完整原参数接续成功，已提交的操作只确认一次。

### F4
- R20 verified: 核对 Fix2–Fix4、Fix11–Fix18 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:531–543,610–649,714–730,790–805,1373–1516,1548–1567,1604–1625,1682–1714,1743–1761,1796–1837,1868–1885 与 docs/goal-guard/contracts.py:580–590。带标记的无扩展名路径、显式相对路径和强调格式对照通过。局部可选后连续两段说明与合并说明在漏选 LICENSE 时都拦截普通预览、配置预览和启动，补齐即可归档。

### F5
- R20 verified: 核对 Fix2–Fix4、Fix13–Fix19 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:545–571,651–712,732–788,995–1007,1518–1546,1569–1602,1627–1680,1716–1741,1763–1820,1839–1866,1887–1942。Fix19 修前第 1904、1932 行的失败与 npm/cli/lib/goal-review.mjs:451–467,504,837–882 的改动对应。同一文件的前后条件先合并，明确可选、禁止创建和必交均不会被字段说明覆盖。文件自身的矛盾要求提示核实和拆分。
  用本轮编译的 CLI 和隔离 Pi 重跑 docs/goal-guard/contracts.py:546–578,592–632。第十九轮原句无论是否选中指南，普通预览和正确配置都仅列 result.txt 和 README，按配置只交这两份可归档。把可选的指南硬列为本项必交时拒绝启动。前置禁止创建时直接与跨项声明均被拦截，指南未写入。合并括注的两例也只归档结果与 README。
  另测 12,960 条等义验收句，共 73,440 次核对。涵盖同一文件前后限定合并、分离和换序，单独交付及组内首中末的位置，普通、反引号、中文相对路径及链接，字段和参考说明，已选与未选、声明、跨项冲突和漏项，均与预期一致。再用四个独立临时项目预先提交 notes.md。把带字段说明和引用的指南置于 LICENSE 之前时，可选或禁止创建的两次无配置运行都只归档结果和 LICENSE。可选指南在 AC2 单独声明，或 AC1 明确必交时，两次配置运行都归档三份。逐项核对 Git 提交文件和参考资料均无偏差。

### F6
- R20 verified: 核对 Fix2 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:589–608、npm/cli/test/goal-reliable.test.mjs:268–306 及 docs/goal-guard/contracts.py:127–135,452–464。全局禁令阻止跨项声明和普通或测试文件写权限，局部可选不影响另一项独立要求，仍可核实已发生的操作。

### F7
- R20 verified: 核对 Fix3 的 Proof，Pi、OpenCode 项目技能分别与插件源 cmp 一致。重跑 plugins/pi/test/package.test.mjs:71 和 plugins/opencode/test/goal.test.mjs:19，两个同源断言通过。

### F8
- R20 verified: 核对 Fix3 的 Proof 及 plugins/codex/goal-runtime/main.go:230–251、guard.go:122–169。用本轮源码临时构建 CLI 和原生程序，重跑 plugins/codex/test/goal/test_isolation.py:247–268。首次登记期间变更工作流或配置均不发布原生目录，恢复后共享预览和原生重试正常。

### F9
- R20 verified: 核对 Fix5–Fix10 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:807–841,898–910,924–968,1009–1053,1094–1119,1269–1371 与 docs/goal-guard/contracts.py:209–217。明确的字段、方法、单测对象及普通引文未索要额外权限，同名真实文件仍按原要求核实。

### F10
- R20 verified: 核对 Fix5–Fix9 的 Proof，重跑 npm/cli/test/goal-deliverables.test.mjs:843–896,970–1007,1055–1092,1121–1267 与 docs/goal-guard/contracts.py:416–426。说明字段限制的指南仍需交付，同句明指文件的独立禁令仍能阻止写入。与 F5 组合的前后限定对照也通过。

### Round 20 — 2026-12-27
Diff: working tree vs f3a68a432eb73dea8859579c8fbabaab44307877，含指定任务工件与未跟踪 docs/goal-guard/contracts.py 6f44160d，goal-review.mjs 899ebc02、goal-runner.mjs 24fb4853、goal-runtime/main.go c176ac95
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10
Checks: git diff --check、改动文件 node --check 与 gofmt、定向 Go vet 和测试通过。Node 24.22.0 串行 Goal 131 项及技能同源 2 项、DeliveryContract 定向 8 项、旧检查点 4 项和原生隔离 2 项通过。另作 F5 等义与实际归档对照。仅用临时项目和预设回复，工作树内只追加本账本。全量门禁、打包、跨版本、竞态及完整四宿主矩阵由主会话核实。
Verdict: green
