# Phase 2 review 闭环：账本、fresh 复审与 green

## 契约 {#phase2-review-contract}

**R1 轮次与账本**

Phase 2 的 review 不是一次性的 check，而是由主会话驱动的循环：fresh check →
fix → fresh check。每轮 findings 记入任务目录的 `review.md`（`<task>/review.md`），
它是跨轮唯一交接物；不新增 CLI 命令，不改 task schema。

- finding 字段：id（`F1`、`F2`… 跨轮稳定、单调递增）、severity（`blocker` /
  `major` / `minor` / `nit`）、`file:line`、证据、状态。
- 状态机：`open` → `fixed`（已改，未验证）→ `verified`（fresh 轮确认；修复改变了运行时行为的
  blocker/major 还要有修复方留下的 `Proof:` 行，见 R7）；或 `rejected` / `deferred`（记录理由）。
  `reopened` 视为 `open`。`open` / `fixed` 都不算关闭。
- 只追加：旧事件不删不改；finding 的当前状态 = 最后一条事件。`Round N` 是一次
  fresh check，fix 记录挂在 finding 下，不单独算轮。
- 账本经 `task add-context` 进入 `implement.jsonl` / `check.jsonl` 后，与其它清单文件一样受
  注入预算（req:guides/quality-guidelines 的篇幅预算节；
  `go test -run TestSpecCheckGate ./internal/specrune/`）。账本只增不减，多轮之后要把已到终态的
  finding 整段移入文件末尾的 `## 附录`，`## Findings` 只留未结案的；事件原文与顺序不变，
  只挪位置，否则门禁必红、注入时被截断（来历：任务 12-10-agent-text-budget-generic）。
- 角色不允许写文件时（如 Codex check 默认只报告），由子代理把账本内容返回主会话
  落账。

**R2 fresh 复审**

每轮先验证旧 finding（`open` / `fixed`）再找新问题；同一问题引用原 id，不新开。
finding 必须能追溯到 (a) `prd.md` 的验收标准/需求、(b) `check.jsonl` 里的规范/
指南、(c) `specrune-review` 的固定清单；追溯不到的只能是 nit，不能阻断 green。

**R3 green 判定**

一轮同时满足才算 green：

1. 是 fresh check（新派发；inline 模式为从账本出发的独立一遍）；
2. 本轮没有编辑代码、规范、任务工件或模板——`review.md` 是唯一允许的写入，写账本不使该轮
   变红；fan-out 轮次两个只读视角零写入，由主会话唯一写 `review.md`；就地修过
   mechanical/local 的一轮 verdict 必须为 red 并标注待下轮验证；
3. 本轮没有新的 blocker/major；
4. 账本里所有 finding 都处于终态（`verified` / `rejected` / `deferred`）；
5. check 子代理在 `Round N` 记 `Candidate: green`；主会话确认后在 `Round N`
   记最终 `Verdict: green`。fan-out 轮次由主会话在确认两个视角后记 `Candidate` 与
   `Verdict`（见 R8）。check 子代理从不写最终 verdict，也不宣布任务 green/finished。

只有主会话写最终 `Verdict` 并决定运行 `specrune task finish`。check 子代理可以
宣布某轮 red；在条件 1-4 成立时可以报 green candidate。

minor/nit 可由 reviewer 记录理由后直接 `deferred`；blocker/major 不得被
`rejected` / `deferred`，只能修到被下一轮 fresh check 标 `verified`。

**R4 fix 轮由 implement 执行**

fix 轮默认由 implement 子代理执行：读 `review.md` 的 open findings，逐条修复并追加
fix 记录，不自行把 finding 标为 closed；`dispatch.implement=inline` 时由主会话就地
修。下一轮 fresh check 才能关闭。check 子代理只修 mechanical/local 并标 `fixed`
（待验证），fan-out 只读视角不修任何文件；设计/判断 finding 交主会话的 fix 轮；
子代理不互相派发，也不自行宣布 green；单 check 子代理只报 `Candidate: green|red`，
fan-out 视角只报 `LensCandidate: green|red`，最终 `Verdict` 与 `task finish`
由主会话决定。

**R5 策略检查点与硬死锁**

激活后不再询问用户：默认在第 **3 轮**仍 red 时做一次策略检查点——重读 `prd.md`、规范与
账本，加载 `specrune-break-loop`，改变方案（回滚自己改坏的形状、把缺失上下文补进
manifest），然后继续 fresh 轮；不得把账本交给用户，也不得用相同方案开第 4 轮。只有
硬死锁（互斥的验收标准、缺凭据/权限）才结束运行：证据写入 `review.md` 与会话记录并报告；
不得改验收标准强行变绿。inline 模式的 fresh 新鲜度较弱，账本要标
`inline: weaker freshness`，最终 green 最好切回子代理再确认一次。

**R6 模板落地**

两套模板（native / tdd）的 Phase 编号与面包屑变体名是源码事实（`core/internal/specrune/` 的
`DefaultWorkflowMD` 与 tdd 模板），本文件不抄。要守的是四条：每个 Phase 2 面包屑变体都必须
表达 **fresh → fix → repeat**；基础块 ≤ 6 行，必做步用 `Steps 2.x-2.y` 或单点引用保证可达；
`dispatch.implement=inline` 时 fix 轮由主会话就地执行，其余由 implement 子代理执行；面包屑与
正文必须写「never ask the user」与「策略检查点换方案、不交账本」。文案权威在
`specrune-review` 技能，模板只承载流程与账本位置。

**R7 变异证据**

`verified` 对「修复改变了运行时行为的 blocker/major」多一道要求：修复方留下 `Proof:` 行，证明测试能抓到这个
bug——测试在修复之前因预期原因红（先写的测试），或修复之后把修复改坏、看到用例红在断言上（红在编译上
不算——那种变异只证明代码互相引用）。没有这一行的修复停在 `fixed`；其余 finding（minor/nit，以及改名、注释、
文案、规范句子这类没有行为可改坏的修复）靠 fresh 轮读 diff 确认。终态枚举不因此增加。

- **谁是修复方**：谁改的代码谁留证据——主会话派发的 implement 子代理、inline 模式的主会话，或就地修 mechanical/local 的
  check 子代理（它那一轮已因编辑而 red，证据仍由它记）。证据紧跟该 finding 的 fix 记录：
  `Proof: …`，带 `file:line`、测试名、红在哪个断言。变异后测试仍全绿等于没验证：finding 停在 `fixed`，缺的
  或太弱的测试成为新 finding。
- **还原纪律**：只还原自己改的那一处，不得用会冲掉未提交修复的 `git checkout -- .` / `git stash` /
  `git reset --hard`；中途失败先还原再继续；还原后 `git diff` 与 `git diff --cached` 和变异前逐字节一致。
- **check 只读证据**：核对测试存在、`file:line` 确是修复处、套件现在绿；可重跑测试，不重做变异（check 轮
  零写入不变）。证据不充分则 reopen 并写明原因。
- **成本边界**：范围只到行为类 blocker/major，因为每次变异是「改坏-跑-还原」；归档账本里代码类 minor/nit 过半
  没有可改坏的断言，一刀切会让它们只剩 `deferred`。操作细则在 `specrune-review` 技能的 references，本节只定契约。

**R8 并行只读 fan-out check**

两种检查模式：单 check（现有默认，可按契约写 `review.md`，仅在父代理授权时就地修局部问题）
与 fan-out 只读 check（同一冻结 diff 上并发两个只读视角）。fan-out 仅用于非 inline、
宿主能真正同时启动两个子代理、且改动足够大并跨需求/规范与工程质量维度的轮次；小改动、
单一维度、inline、宿主不能并发或上下文不完整时直接走单 check，不把两个视角顺序跑一遍冒充并行。

- **两个固定视角**：`requirements` 负责需求/验收逐项落地、范围纪律、`check.jsonl` 规范与平台
  契约、spec sync 与决策提升、研究证据卡使用、需求到行为/测试追踪；`engineering` 负责代码质量、
  lint/typecheck/聚焦测试、测试覆盖与强度、回归/边界/平台假设、跨层数据流/复用/导入/同层一致性。
  每个视角还负责被分配到本视角的旧 finding 复验。两个视角并集覆盖完整 `specrune-review` 清单，
  每个强制项只有一个主责视角；重复报告由主会话合并。主会话派发前把每个 `open` / `fixed`
  finding 恰好分给一个视角并写明。检查命令默认由 `engineering` 执行；`requirements` 仅在验收
  无法靠读代码/规范确认时运行针对性的只读命令，不重复完整套件。
- **冻结 diff 与只读**：主会话先确认 implement/fix 已结束且没有其它写入者，选定本轮 diff 基线与
  轮次号，再同一轮并发派发两个带 lens 的 check，传入同一任务路径、轮次、diff 基线、
  read-only 模式与视角。两个视角都不得改源码、测试、规范、任务工件、模板或 `review.md`；
  只返回报告与 `LensCandidate: green|red`，不得写最终 `Candidate` / `Verdict`、宣布 green 或运行
  `task finish`。报告含 `Lens`、`Coverage`、`Existing findings`、`Findings`、`Checks`、
  `LensCandidate`。
- **主会话唯一写账本与裁决**：主会话等两个视角都返回，核对覆盖无缺口、上下文完整并比较派发
  前后工作树/diff。任一视角缺失、失败、超时或只交部分覆盖时，该轮不能判绿；在同一冻结 diff 下
  可重试缺失视角、改派单 check 完成本轮，或记 red 后重跑。任一视角写文件或 diff 在轮中变化时，
  该轮无效：记 red、丢弃结果，待工作树稳定后重开新轮，不得在同轮改派单 check 洗成有效轮。主会话合并同一问题并保留
  互相印证的证据，严重度取更高者，沿用稳定 id 或从下一个 `F#` 单调分配。两个视角结论冲突时
  不搞多数通过，按证据裁决；无法补足则单 check tie-break 或判 red 重跑。fan-out 轮次仍
  append-only，在 `Rounds` 记 `Mode: fan-out (requirements, engineering)`、两个 `LensCandidate`
  以及既有 `Candidate` / `Verdict` / `New` / `Verified` 字段，旧账本无需迁移。
- **green 条件**：两个视角都返回且都为 `LensCandidate: green`、覆盖并集无缺口、没有未解冲突、
  没有视角编辑文件、diff 未变、没有新 blocker/major 且全部 finding 终态时，主会话才在 fan-out
  轮次写 `Candidate: green` 并确认最终 `Verdict: green`；缺任一条件记录 red/无效轮与原因，
  主会话不得跳过视角或替缺失视角补结论。单 check 模式的 `Candidate` 仍由 check 子代理写、
  主会话确认。red 后由 implement 或 inline fix 修复，下一轮必须重新派发 fresh check。

## 已知边界 {#phase2-review-known-limits}

**没有硬闸门。** `task finish` 不检查 `review.md`；模型仍可能跳过循环或停下询问。
缓解是面包屑的「never ask the user / repeat until green」、技能/agent 双契约、账本可审计与
测试锁关键句。若实测仍失效，再加 `task finish` 闸门（需 task schema/CLI 改动，本契约不做）。

**轮次成本。** 单 check 每轮两次派发（check + fix）；fan-out 轮次多派一个只读视角，随后仍由
implement 或 inline 修复。策略检查点强制换思路；minor/nit 可 defer，避免 nit 绑架收尾；硬死锁才停。

**inline 新鲜度弱。** 同一会话无法获得全新上下文；账本标注 weaker freshness，
最终 green 优先切回 subagent。

验证：人工审阅（已知边界）。

## 非目标 {#phase2-review-non-goals}

- 不改 `task finish` / task schema / CLI；不做硬闸门。
- 不新增 review 专用 CLI 命令；`review.md` 是普通 markdown。
- 不新增超过两个视角或无界 fan-out、可写多 check 并发、同任务多 implement 并行或自动合并；
  并发仍归宿主工具，不加调度器、队列或文件锁。
- 不由 check 子代理自动派发下一轮；循环由主会话驱动。

验证：人工审阅（边界声明，不可机械判定）。

## 守护机制 {#phase2-review-guard}

- `workflow_consistency_test.go` 的 `TestPhase2ReviewLoopContract`：
  两份模板的 review/fix 步骤正文必须含 `review.md`、fresh、green、
  `only permitted write` / `does not make the round red`、
  `no new blocker/major`、`strategy checkpoint`、`never ask the user`、
  `Candidate:`/`Verdict:`、状态词与「does not close」；fan-out 触发/降级、两个 lens、
  `LensCandidate`、只读与主会话唯一写账本；并反向禁止
  `hand the ledger`、`needs the user's agreement` 与旧双轴非目标文案回流。
- `TestPhase2BreadcrumbsCarryReviewLoop`：native 四个 / tdd 三个 Phase 2
  面包屑变体都含账本、fresh、green、closed、`never ask the user` 与 `task finish`，且 ≤ 6 行。
- `breadcrumb_content_test.go` 的 `TestImplementInlineBlockFixesInSession`：
  implement-inline 块的 2.3 由主会话就地修，且块内不得再出现
  `dispatch specrune-implement`。
- `agents_consistency_test.go` 的 `TestCheckAgentsCarryReviewLoopContract`：
  四宿主源与安装副本都含账本/轮次边界，且锁定 `Candidate:`/`Verdict:` 分工
  （check 不写最终 verdict、不运行 `task finish`）；fan-out 模板锁定只读 lens、
  `LensCandidate` 与不写最终 Verdict；Codex 保持「默认只报告」。
- `specrune-review` 三份副本逐字节一致（现有技能副本测试）。
- `review_mutation_gate_test.go` 的 `TestReviewVerifiedNeedsProofEverywhere`：技能源与两份 references、本文件的
  R1/R7、两套模板的 review 与 fix 步骤、`.specrune/workflow.md` 都含 `Proof:` 规则的 token，且都不引入新的终态词。

验证：go test ./internal/specrune（`TestPhase2ReviewLoopContract`、`TestPhase2BreadcrumbsCarryReviewLoop`、`TestReviewVerifiedNeedsProofEverywhere`）。

## 兼容与迁移 {#phase2-review-migration}

`workflow sync` 只补缺失块、不改已有块正文；存量项目通过 `specrune update` 的
三向合并（文件未被用户改过时）或 `specrune workflow --template native --force`
拿到新 Phase 2。本仓库的 `.specrune/workflow.md` 是安装副本**加本仓定制**（比 CLI 模板多 3 行：归档提交
随 PR 合并），`.template-hashes.json` 记的 workflow 哈希是模板渲染结果，与它不一致是如实状态——工具据此
把它当用户改过的文件保护。改模板时只手工同步变化的句子，逐字与渲染结果一致；不要 `--force`（会冲掉
定制），不手改哈希。未跑过 check 的旧任务没有
`review.md`；第一轮 check 创建它，trivial 任务不受影响。`Proof:` 行只是账本里的一种事件，存量 `review.md`
不受影响；fan-out 不新增强制账本字段，旧账本无需迁移，降级不依赖迁移；技能随 CLI 下发，
本仓库的已安装副本同批改。DSH 的 `specrune-goal` 技能在原生目标模式同步新契约：
`task start` 确认的同一人类轮创建 goal，评审策略检查点与 `specrune-review` 一致，不再 3 轮交账本。

验证：go test ./internal/specrune ./internal/cli（workflow sync 与模板哈希断言）。
