# Review ledger — 11-24-manifest-bad-row-visibility

## Rounds

### Round 1 — 2026-11-24 · specrune-check（`del_mwu3q8cl_uhdt`，续跑自两次 429 阵亡的 `del_mwu0r36h_7dhd` / `del_mwu1247l_0vnm`）

Diff: `62ad673..6a18511`（实现 `5af8194` + 需求对齐 `6a18511`）
Verdict: **red**（F1 major；F2/F3 minor；F4/F5/F6 nit）
注：该会话角色定义禁止写文件，账本以文本交回主会话落盘。

### Round 2 — 待跑（F1–F6 修复后复核）

## Findings 与处置

### F1 · major · `core/internal/specrune/task.go:380` · 已修复

`"contextCnt": len(implRows) + len(checkRows)` 数的是 `ReadContextFile` 的原始行，没走 `RealEntries`；坏行进返回值后（`task.go:486`、`:495`）也被数进去：1 合法 + 2 坏行 → 3（改动前 1）。与 PRD「合法条目的行为逐字节不变」冲突；`tasksummary_test.go:46-47` 无坏行用例。看板 / Rust fork 读这个计数。

处置（本提交）：
- `task.go` 新增 `countEffectiveRows`（只排除 `Skipped != ""`；种子行照旧计入，保持看板口径——不改走 `RealEntries`，否则干净清单的含种子行数字也会变），`TaskSummaryOf` 改用它。
- `tasksummary_test.go` 夹具补 2 条坏行，`contextCnt` want 仍为 6（消息注明「2 条坏行不计」）。
- 变异验证：`if true || r.Skipped == ""` → `contextCnt = 8，want 6` 红，恢复后绿。
- PRD 订正：Confirmed Facts 的 `RealEntries` 过滤描述补 `Skipped != ""`，并从「统一入口」消费者里移除 `TaskSummaryOf`；Out of Scope 的「TaskSummaryOf 经 RealEntries 自动正确」改为如实描述 `countEffectiveRows`。

### F2 · minor · `task.go:486,495` 与 `context.go:565,575` 判据重复 · 已修复

两个解析器各自手写同一套坏行判据、原因字面量、行号计数，只共享 `skippedRowReason`（`task.go:566`），且无跨路径一致性测试。

处置（本提交）：抽出 `parseManifestRow(lineNo int, line string) ContextEntryRow`（`task.go`）作为唯一行分类器；`ReadContextFile` 与 `readManifest` 都只消费分类结果（`readManifest` 经新增的 `ContextEntryRow.Kind` 拿 `type`）。顺带把 F5 的 `null` 误报修在分类器里（非对象的合法 JSON 值归「不是合法的 JSON 对象」）。既有测试（钉两侧同一字面量）不变即为一致性证据。

### F3 · minor · 测试缺口 · 部分修复

处置（本提交）：list-context 文本断言补原因字面量与「第 N 行未生效」整串；doctor 坏行用例改 2 条坏行并逐条断言行号；`_example` 行补 `Line` 断言；新增 `TestReadContextFileCRLF`、`TestReadContextFileBOM`（BOM 修复见 F5）。
延期：list-context 文本未钉「列在条目之后」的顺序断言（纯排版）。

### F4 · nit · 文案动词不统一 · 部分修复

处置（本提交）：`cli/task.go` list-context 文本「第 N 行没有生效」→「第 N 行未生效」（与 compile 出口同词，可 grep）。
延期：doctor「格式坏了，没有生效」/ validate「被跳过（格式坏了，没有生效）」保留从句里的「没有生效」——主词是「被跳过/格式坏了」，统一动词属文案轮。

### F5 · nit · 原因文本边角 · 部分修复

- `null` 行误报「没有 file/path 键」→ 已修（F2 分类器里 `obj == nil` 归 JSON 坏行支）。
- BOM 不被 `TrimSpace` 去掉 → 已修（两处读取点 `TrimPrefix(raw, "\ufeff")`，附 `TestReadContextFileBOM`）。
- 原文摘录未转义直接进终端 → 延期（改 `%q` 会同时改四个出口的文案与 PRD 钉的文案格式，属文案轮）。

### F6 · nit · 提交卫生 · 备注

`6a18511` 在实现之后改 prd.md / implement.jsonl / check.jsonl，内容为三处需求侧订正：`.specrune/spec/backend/task-validate-contract.md` 路径修正为根目录 `.specrune/spec/task-validate-contract.md`（PRD 与两份清单的引用；该错误恰是本任务要显式化的悬空引用，改前 `task validate` 不查存在性故恒绿）；R1 措辞改 `Line`/`Skipped` 分字段；AC1「3 行」改「4 行（含 _example）」。属规划文档跟随实现，无代码混入。

## Round 1 已验证（复核自 check 报告）

| 项 | 结果 | 依据 |
|---|---|---|
| R1–R6 / AC1–AC5 对照测试正文 | 全部落实 | AC1 `TestReadContextFileKeepsSkippedRows`；AC2 `TestValidateProjectReportsSkippedRows` / `ReportsDanglingFileReference` / `CleanManifestStaysGreen`；AC3 `TestManifestBadRowWarnsWithoutFailingHeader`；AC4 `TestTaskListContextReportsSkippedRows`（`task_output_slim_test.go:408`）；AC5 `TestDoctorManifestBadRowIsError` |
| AC3 的「未能读取」头断言有效 | 是 | `strings.Contains(res.Block, "未能读取")` 是干净反向断言；Block 与无坏行基线逐字节相同 |
| 范围 | 符合 | 产物只有 task.go / ops.go / context.go / doctor.go / cli/task.go + 3 规格；新增 JSON 键只有 list-context 的 `skipped`（`cli/task.go:1528`） |
| 行为锁 | 通过 | `ok specrune/internal/specrune`；`ok specrune/internal/cli` |
| 规格（R6）三处 | 准确 | disk-format.md:269 起、injection-chain-impl.md:87、task-validate-contract.md:44 起，未碰 `## 附录`；`specs --check` exit 0 |
| `Line` / `Skipped` 分字段设计 | 合理 | 两字段 `json:"-"`，行 JSON 形态不变 |
| `ReadContextFile` 调用点 | 6 处非测试 | 仅 `TaskSummaryOf` 绕过 `RealEntries`（→ F1，已修） |

## Round 1 未验证 / 本轮待验

- e2e 五项（坏清单上的 validate / list-context / compile --json / doctor / prompt 头）：主会话已在修复前用 dev 二进制实测四通道输出（validate 4 项含 2 条坏行、list-context 含 skip 明细、compile stdout warnings + Dropped 口径一致、doctor「第 1 行」「第 2 行」）；修复后版本待 Round 2 复测（注意 `.tmp/specrune-dev.exe` 是修复前构建，需重编）。
- 6a18511 的 prd diff：已补记（见 F6）。
- `repoFileExists`（`doctor.go:213-218`）与 compile 丢弃判据对绝对路径 / `..` / `type` 非 file 条目是否等价：未核（validate 误报也不拦 start/finish/pr）。
- Rust fork 对坏行的计数口径：fork 不在本仓库，无法核实。
- 全量 `go test ./...` 与 Windows 6/6：收尾前跑。
