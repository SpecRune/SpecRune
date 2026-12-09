# 面向 agent 的文本审计：散文换成可执行检查，并用盲法消融定去留

## Goal

把本仓库全部面向 agent 的非结构化文本逐条分类，能机械强制的迁进 lint / 测试 / 类型后删掉散文；剩下的用盲法消融实证其是否值得占用上下文窗口，按预注册规则删除未通过者。

## Confirmed Facts

- 盘点覆盖 177 个文件、1,800,439 字节（root 28 / skill 93 / spec 56），逐条主张 1,582 条：`dup` 782、`enforce` 221、`judge` 579（`.specrune/tasks/12-08-agent-text-audit/eval/report/inventory.json`）。
- 可强制面由 33 条机制清单描述（`eval/report/enforcement-backlog.json`），分四类：测试 17、lint 规则 10、CI 断言 5、编译期 1。
- 消融装置已建成并自检：`eval/harness/verify.mjs refs` 要求基线实现至少失败 2 项探测、参照实现全过探测且盲评 M ≥ 7；`verify.mjs inject` 证明 C 条件系统提示里只有 `AGENTS.md`、B 只有根指令、A 含 skill 描述——条件隔离成立。
- 两个真实任务：T1 = pi 安装器去掉 settings.json（`a47f023d`→`b9c685e4`），T2 = init --force 合并 config.yaml（`281ebd07`）。两者都有黑盒探测、隐藏测试与构建门禁。
- run r1 已完成：T2 三条件各 ≥2 有效重复（A 9.23 / B 8.94 / C 9.00，M 中位数），T1 因「任务对象就是宿主 settings.json」与「不得访问真实宿主目录」的泄漏规则结构性冲突，严格口径下凑不满 3 例；已按 D5 记录敏感性口径作旁证。

## Requirements

- 每条 `dup` / `enforce` 主张在 ledger 里有一行结论（takeover / new-test / keep），且 `keep` 必须写明三种合法理由之一。
- 新增的强制点必须真的会因行为改坏而变红（ledger 的 `counterexample` 记录反例）。
- 消融比较只计入有效重复；每种条件至少 2 例有效，否则判「不确定 → 默认删除」并标低置信。
- 评分只基于盲法 diff（剥离分支名、SHA、条件相关路径）与构建产物，由独立评判模型打分，并有黑盒探测作为客观门禁。

## Acceptance Criteria

- [ ] `eval/enforce/ledger-*.jsonl` 覆盖 `claims/*.json` 里全部 1003 条非 judge 主张，无遗漏（脚本对账通过）
- [ ] 在 `core/` 下 `go build ./... && go vet ./internal/specrune/... && go test ./internal/specrune/ ./internal/cli/` 全绿
- [ ] `go run ./cmd/specrune specs check` 全绿，且 skills 源与五个宿主副本逐字节一致（`agents_consistency_test.go`）
- [ ] `node eval/harness/report.mjs r1` 输出评分卡：逐次试验表、条件对比、从未被打开的 agent 文本清单
- [ ] 评分卡按预注册规则对每组文档给出保留 / 删除结论，删除项在仓库里已实际删除
- [ ] 反复出现的失败模式已转成测试或 lint，而不是新写的散文

## Out of Scope

- 宿主侧（pi / claude / codex / opencode / dsh）自身的系统提示与内置工具行为。
- 非文本的代码重构；不改任何命令的行为与输出契约。
- 把 `.specrune/spec/` 的规格内容迁出 markdown（需求里只要删被强制的散文，不换载体）。

## Open Questions

无。
