# Review ledger

## Findings

无。

## Rounds

### Round 1 — 2027-01-02

Diff: `43406122` 到暂存树 `32e8d38b`，仅 DSH 技能和契约测试。
Reviewer: specrune-check，独立只读复核。
Candidate: green
Verdict: green
New: none
Verified: none

- 归档前快照按 CLI 的状态和日期规则计算预期值。保留本次成功回执、解绑、实例、其他字段、文件、历史及两种设备的目录检查。
- 用原技能复测时，新增归档断言按预期失败。修复后宿主契约测试 42 项通过，无跳过。
- 主会话核对复审前后暂存树一致，工作区无额外产品改动，`git diff --check` 通过。

### 补充验收

第一轮后用 DSH 加载候选包，另做了 11 个只读判断题。4 次误判分别漏看了日期错误、嵌套字段变化、同盘目录替换或缺少本次回执。判断题不执行归档。真实归档中，模型能识别已有日期被替换，但不能据此断定每次都会发现问题。

### F1 · minor · plugins/dsh/skills/specrune-goal/SKILL.md:337-350

Evidence: 上述对照中，笼统要求列出证据仍可能漏看具体差异。试用明确列出设备号、预期与实际日期、差异字段路径的版本，四种反例首次复测均判为停写。
- R1 follow-up open: 在原有核对步骤中点明要列出的数据，维持同样的验收条件。
- R1 follow-up fixed: 第 6 步要求并排列出两端设备号、inode 和创建时间，先按设备号选择规则。列出 `completedAt` 预期值与实际值，逐项列出差异路径（含嵌套字段），差异必须为空。
- Proof: `plugins/dsh/test/goal-host-contract.test.mjs:987` 的「J. 归档须核对本次结果和预期内容，仅跨设备时允许目录身份变化」在 `354b85a3` 的技能上因缺少并列设备信息失败（41 通过、1 失败）。同步实测版两段后，`cmp` 一致，宿主契约测试 42 项全部通过，无跳过。
- R2 verified: `SKILL.md:337–352` 与契约断言一致。设备、日期、嵌套字段和实例缺失均在核对范围内。

### Round 2 — 2027-01-02

Diff: `43406122` 到暂存树 `a22aae93`，包含相对 `354b85a3` 的 F1 修正。
Reviewer: specrune-check，重新独立只读复核。
Candidate: green
Verdict: green
New: none
Verified: F1

复核前后暂存树一致。宿主契约测试 42 项通过。原有的授权、成功回执、预期解绑和同盘与跨盘目录检查均保留。
