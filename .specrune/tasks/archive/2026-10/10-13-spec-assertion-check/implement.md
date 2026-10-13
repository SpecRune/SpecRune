# Implement：规格断言（`has-count`）

## 前置检查

```bash
cd core && go build ./... && go test ./internal/trellis -count=1
```

基线必须绿。另记基线退出码，供 AC11 对比：

```bash
bin/specrune.exe specs --check; echo "exit=$?"
```

## 实施步骤

| # | 步骤 | 验收 | 回滚点 |
|---|---|---|---|
| 0 | **规格先行**：在 `.specrune/spec/requirements/consistency.md` 新增契约块「规格断言（`has-count`）{#spec-assertion}」，写清语法词法、求值口径、6 条写法错误、退出码归属。**代码与规格同提交** | 锚点存在；`specs --check` 认得新 kind | 删契约块 |
| 1 | `speccheck.go` 加 `RefKindAssertion = "assertion"` 常量 + 注释说明它为何**不**是 `path-example` | 常量存在，注释写清「未计入示例豁免」的理由 | 删常量 |
| 2 | 新建 `specassert.go`：围栏定位 + 词法解析（4 字段、单空格分隔、kind 分派） | `collectAssertions` 对夹具返回预期结构 | 删文件 |
| 3 | 同文件：`evaluateAssertion` 求值——路径解析、目标缺失分支（退出 1）、非重叠出现次数计数、`got != want` 且 Message 含两数 | 每条 AC6/AC7 有对应用例 | 删函数 |
| 4 | 同文件：写法错误各分支（围栏未闭合 / 字段数 / 空白 / 空字面量 / 非整数 / **未知 kind**） | AC7 专项用例；未知 kind 必报不跳过 | 删分支 |
| 5 | `speccheck.go:155` `CheckSpecRefs` 追加一次 `collectAssertions` 调用，追加其结果 | AC10：既有五类零变化 | 删一行 |
| 6 | `context.go:389` 汇总行改三分类，`E` 改为数 `IsExampleRef` 而非减法 | 文本输出文案正确 | 改回 |
| 7 | `CheckOutput` 加 `AssertionCount int`，赋值处填断言总数 | AC9 | 删字段 |
| 8 | 迁移 `breadcrumb-task-placeholder.md` 的 R2 块：散文的 `16 处`/`6 处`/`4 处` 删除，改定性陈述；加 ` ```assert ` 围栏三条 | AC1 + AC2 | 散文改回原句、删围栏 |
| 9 | 全量测试 + 实跑 AC3/AC4/AC5/AC8/AC11 | 见下「验证命令」 | 逐步 |

## 关键实现注记

- **步骤 5 是唯一动既有函数的地方**，只加不删。`CheckSpecRefs` 的返回类型、
  既有五个 `RefKind` 分支、`gateExcludedTrees` 全部不动。
- **步骤 6 的文案**：现状 `文档示例 N-M` 是减法。**更正**：立项时写的理由「减法会让断言落
  进文档示例桶、标签说谎」是**假命题**——`real` 就是 `IsExampleRef` 的补集，减法算术恒等。
  真正的理由是**判据不同源**：减法依赖「问题集恰好被二分」这个隐含不变式，将来若引入第三类
  「输出但不计退出码」的条目，减法立刻错算而标签仍言之凿凿。改动的目的是让显示值与判据同源。
  `E` 必须改成数 `IsExampleRef` 的条数。
- **步骤 8 的散文改写**：改后句子不得再含 `6 处`/`4 处`/`16 处` 任何一处（AC2 的
  `rg` 是硬判据）。保留定性陈述（「三处副本的字面量逐字保留」），数字只进围栏。
- **不要**顺手迁 `Step N.M`、行号型事实——已在 prd Out of Scope 记为否决项。

## 验证命令

```bash
cd core

# 编译 + 单测（AC10）
go build ./... && go vet ./... && go test ./internal/trellis -count=1

# 干净仓退出 0（AC11）
cd .. && bin/specrune.exe specs --check; echo "exit=$?"

# 散文里不再有裸数字（AC2）
rg '6 处|4 处|16 处' .specrune/spec/requirements/breadcrumb-task-placeholder.md
# 期望：无命中

# 判假 → 退出 1 且输出含两数（AC3/AC4）
#   临时给 scaffold.go 加一处 {task}，跑 specs --check，读输出后还原（AC5）
```

AC6 / AC7 / AC8 用 `speccheck_gate_test.go` 风格的临时夹具覆盖，不动真实规格树。

## 风险文件

| 文件 | 风险 | 缓解 |
|---|---|---|
| `core/internal/trellis/speccheck.go` | 动到既有五类 | 只在 `CheckSpecRefs` 尾部追加；AC10 逐字节回归 |
| `core/internal/cli/context.go` | 汇总文案改动 | 已确认无测试钉住；改后实跑读输出 |
| `.specrune/spec/requirements/breadcrumb-task-placeholder.md` | 改的是行为权威层 | 散文改写逐字审；AC2 的 `rg` 兜底 |
| `CheckOutput` 结构 | 加字段影响 JSON 消费者 | 已确认无逐字节断言；加字段向后兼容 |

## 完成后

- `specrune task add-context` 已在本任务 implement.jsonl / check.jsonl 填好，
  实现与检查两阶段各自带规格上下文。
- 收尾在 `specrune-check` 阶段跑全量 `go test ./...` + AC11 退出码。