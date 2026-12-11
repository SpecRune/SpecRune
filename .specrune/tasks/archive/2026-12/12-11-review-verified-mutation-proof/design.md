# 设计：verified 的变异证据怎么落地

## 边界

- **规范的权威**在 `.specrune/spec/phase2-review.md`（R1 状态机 + 新增 R7）；`subagents.md` 只留 check 子代理视角的一句。
- **技能是执行入口**，随 CLI 下发给任何仓库：规则本体必须在 SKILL.md 里自足，不引用本仓的 `testing-guidelines`；
  操作细节进 `references/mutation-proof.md`。
- **模板只承载流程与账本位置**（`req:phase2-review#phase2-review-contract` R6）：两套模板各加两处半句——review 步骤写
  「有 `Proof:` 行才能 `verified`」，fix 步骤写「修复方记 `Proof:` 行，仍不关闭 finding」。面包屑块不动（≤ 6 行约束，且不含
  verified 定义）。
- **check 轮零写入不变**：证据由修复方产出，check 只读。Green 第 2 条、Sub-agent boundaries 的写入规则、五宿主 check 子代理
  定义都不改——它们复述的「唯一允许写 `review.md`」仍然成立。
- 终态枚举 `verified / rejected / deferred` 不变：没有 schema、模板面包屑或存量账本的迁移。

## 各面写什么

| 面 | 写多少 | 为什么 |
|---|---|---|
| `SKILL.md` | Status 规则本体（范围、二选一证据、判据句、`Proof:`、不带证据停在 fixed）；Every round 第 1 步「核对证据、不重做」；Fix rounds 一句「修复方记证据」；账本示例一行 `Proof:` | 每轮都要用，不能下沉 |
| `references/mutation-proof.md` | 两种证据怎么做、变异六步与还原纪律、谁是修复方、check 读什么、账本行示例、不要求的情形 | 只在修复与核对行为类 blocker/major 时需要 |
| `references/cloud-mirror.md` | 现 Cloud mirror 节原文（纯搬运） | 只在在线追踪模式需要；下沉是为 SKILL.md 腾预算 |
| `phase2-review.md` | R1 状态机改写；新增 R7「变异证据」；守护机制节登记新测试；迁移节一句 | 权威 |
| `subagents.md` | :207-208 一句改写（check 读证据、不重做） | check 子代理视角 |
| 两套模板正文 | review 步骤与 fix 步骤各半句 | fix 步骤原本写「修复方只管修、不关闭」，必须同步成「修复方还记证据」 |
| `.specrune/workflow.md` | 同步同样两处；保留 `bdea3375` 的 3 行定制 | 安装副本是「模板 + 本仓定制」 |

## 证据的契约

1. 适用对象：修复改变了运行时行为的 blocker/major。其余 finding 靠 fresh 轮读 diff。
2. 两种证据，二选一，都由**修复方**（主会话派发的 implement 子代理，或 inline 的主会话）留下：
   - **先红**（test-first）：测试在修复之前因预期原因失败——记测试名、断言、失败处。
   - **变异**（代码先行）：修复到位、套件绿之后，把修复改坏到能重现 bug，跑最窄的相关测试，看到它红在断言上；红在编译上不算。
3. 变异后还原：只还原自己改的那一处；不得用 `git checkout -- .`、`git stash`、`git reset --hard`（会冲掉未提交的修复）；
   中途失败先还原再继续；还原后 `git diff` 与 `git diff --cached` 和变异前逐字节一致。
4. 账本：证据写在该 finding 的 fix 记录下一行 `Proof: …`，带 `file:line`、测试名、红在哪个断言。变异后测试全绿 = 没验证：
   finding 停在 `fixed`，缺的或太弱的测试成为新 finding。
5. fresh 轮：读证据——测试存在、`file:line` 确是修复处、套件现在绿；可以重跑测试，不重做变异；证据不足则 reopen 并说明。
   一条变异可以覆盖同源的多条 finding，各写一行。

## 决策摘要

### D1 范围：只有修复改变了运行时行为的 blocker/major 需要证据

- **选择**：其余 finding（minor/nit；没有行为可改坏的修复）fresh 轮读 diff 确认即可。
- **原因**：账本统计里代码类 minor/nit 66 条过半没有可改坏的断言；一刀切会让它们只剩 `deferred` 一条路，账本失真并打破
  「minor/nit 可 defer，避免 nit 绑架收尾」的已知边界。每次「改坏-跑-还原」的成本只值得花在会阻断 green 的 finding 上。
- **代价/权衡**：minor/nit 仍可能「绿着但没修好」——它们不阻断 green，影响有限。
- **影响范围**：技能、规范 R1/R7、模板一句。
- **重新评估条件**：归档账本里出现「minor/nit 被 verified 后 reopened 为 blocker/major」的案例累计到可观的数目。

### D2 修复方自证：先红或变异二选一；check 零写入

- **选择**：证据由修复方产出并写进 fix 记录；fresh 轮只读、可重跑测试、不重做变异。
- **原因**：TDD 的硬要求是写修复的人亲眼看到测试因预期原因红——「先红」与「事后变异」是同一证据的两种拿法，产出者都应是
  修复方；仓库 `testing-guidelines` 的通用判据（把被测处改坏，用例必须红在断言上）执行者也是写测试的人。check 保持零写入，
  就不需要「变异不算编辑」的豁免，Green 第 2 条与五宿主 check 定义不动，规则更短、只读宿主天然适用。
- **代价/权衡**：fresh 轮对证据的独立核验是「核对 + 可重跑」而不是「亲手改坏」——账本用 `file:line` 与断言让证据可抽验。
- **影响范围**：技能 Status / Every round / Fix rounds；references；规范 R7；`subagents.md` 一句。
- **重新评估条件**：账本里出现伪造或错误的 `Proof:` 行而 fresh 轮未能发现——那时再让 check 重做变异。

### D3 不新增 `(prose)` 终态词

- **选择**：终态枚举保持 `verified / rejected / deferred`。
- **原因**：范围收窄后，纯文字修复走「fresh 轮读 diff」即可 `verified`；枚举硬编码在两套模板正文、面包屑、规范与技能的
  Green 第 4 条，新增一个词就是一次多处同步。
- **代价/权衡**：账本里看不出一条 `verified` 靠的是哪种确认——看 finding 下的 `Proof:` 行即可。
- **影响范围**：无迁移。
- **重新评估条件**：出现必须区分「读 diff 确认」与「有证据确认」的审计需求。

### D4 预算：Cloud mirror 节下沉，而不是压措辞或上调棘轮

- **选择**：把只在在线追踪模式需要的 Cloud mirror 节纯搬运到 `references/cloud-mirror.md`；证据细则进
  `references/mutation-proof.md`。SKILL.md 目标 ≤ 11788 B。
- **原因**：SKILL.md 余量 157 B，规则本体至少要 ~900 B；压到 157 B 内表达不了范围、二选一与判据。棘轮「只允许往下收紧」，
  上调违背它的意图。Cloud mirror 是技能里唯一「只在某一分支才需要」的大段，正是 `req:guides/skill-docs-package` 正例的形状。
- **代价/权衡**：技能结构多两个 references 文件（三处副本各两个）；在线模式的读者多读一层。
- **影响范围**：三份技能副本；`TestSkillReferencesResolve`、K5 一层、文本闸门。
- **重新评估条件**：SKILL.md 再贴顶（余量 < 500 B）时，把账本示例或 Step 4 的长句也下沉。

### D5 守护：只锁稳定 token，技能不点名本仓契约锚点

- **选择**：新增一个 Go 测试，token 一律取各面**独有**的短语（泛词如 `R7`、`逐字节`、`Proof:` 在同一文件里本就另有
  出现，删掉规则本体也不会红——负例实测发现）：技能源 SKILL.md 含 `needs the fixer's Proof: line`、`red on an assertion`、
  `build does not count`、`file:line`、`evidence to check`、两个 references 路径、账本示例 `Proof: mutation`；
  `references/mutation-proof.md` 含 `byte-for-byte`、`git stash` 等；`phase2-review.md` 含 `R7 变异证据`、
  `变异前逐字节一致`、`不重做变异`；两套模板 review 步骤含 `only when its Proof: line is there`、fix 步骤含 `a mutation`；
  `.specrune/workflow.md` 同；以上各面都不含 `(prose)`。现有 `TestPhase2ReviewLoopContract` 的关键句清单加 `Proof:`。
- **原因**：先例 `TestSpecCheckGateWriteTimeConflictConventionMatchesSkill`：锁 token 不锁措辞，reword 不假红；技能是产品，
  不写 `req:phase2-review#…`。
- **代价/权衡**：token 太少漏检、太多假红——取规则里不可替换的词。
- **影响范围**：`core/internal/specrune/review_mutation_gate_test.go`、`workflow_consistency_test.go`；`phase2-review.md` 守护机制节。
- **重新评估条件**：任一面改措辞换掉 token 时同步更新清单。

## 兼容与迁移

- 技能随 CLI 下发：下游项目升级 CLI 并 `specrune update` 后拿到新技能与 references。本仓库的已安装副本
  `.agents/skills/specrune-review/` 在装上含本改动的 CLI 之前，会被 `update` / 自动升级按「副本刷新」规则处理——我们的改动
  使文件不等于基线哈希，按规则判为用户改动、保留并告警；新增的 references 文件同样保留。提交前核对该目录 diff 完整。
- `.specrune/workflow.md` 只同步一句，保留 `bdea3375` 的 3 行定制；哈希清单保持「不一致」（如实），不手改。
- 存量任务的 `review.md` 不受影响：终态枚举不变；已 `verified` 的 finding 不回溯。

## 回滚

单提交可整体 revert。`.specrune/workflow.md` 的一句由 git 恢复；三份技能副本由同一次 revert 恢复。没有数据迁移。

## 备选方案

- **全部代码类 finding 都要变异证据（PR #157 第一版）**：被否，见 D1。
- **保留 `verified (prose)`**：被否，见 D3。
- **check 亲手做变异，逐字节还原不算编辑（维护者 12-11 评审意见第 1 点）**：要给 Green 第 2 条加豁免、同步五宿主 check 定义，
  只读宿主还要特例分支；把「证明测试有效」从修复者剥离给审查者，不是 TDD 的一部分。被否，见 D2。
- **只有主会话在两轮之间做变异，证据挂轮级 `Mutations:`，用 `git status` 对照（作者 `0c0ec2eb`）**：`git status` 看不出内容差异；
  轮级一行放不下多条 finding；子代理模式下修复方是 implement 而不是主会话。被否，取其文本的解释段。
- **把规则压进 157 B**：表达不了范围、二选一与判据；被否。
- **上调 `agentTextClasses.skills.perFile`**：棘轮只许往下收紧；被否。
- **只改技能，规范与模板后补**：技能越过规范权威；被否。
- **`specrune workflow --template native --force` 刷新安装副本**：会冲掉本仓库的 3 行定制；被否，改为只同步一句。
