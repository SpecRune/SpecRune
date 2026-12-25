# 规格树的健康度报告

> 从 [consistency.md](./consistency.md) 拆出；引用校验的分类与退出码见 req:consistency#spec-ref-check。本文件全篇讲「退役块」概念，只用二级标题，避免把整节算成自己的退役块。

## 历史沉积预算（`retired-budget`） {#retired-budget}

单文件里退役块行数占非空行 ≥ 10% 时报 `retired-budget`，**警告级，不计退出码**。退役块判定只认标题结构（`#{2,4}` 标题到下一个同级/更高级标题之间，围栏内伪标题不算）：块内有 `>` 行提到「已被」「墓碑」「已废弃」，或标题含「已废弃」「退役」「墓碑」。

为什么是警告：刚退役一个大块是合法瞬态，做成真错误会逼人为了转绿去删正文——退役正文该删，但删的时机由人定，不由闸门逼。阈值落在「正常刚退役」与「已明显发胖」之间。

验证：go test ./internal/specrune ./internal/cli（retired-budget 判定与警告级归类断言）。

## 树体积基线（`spec-tree-baseline`） {#spec-tree-baseline}

`specs --check` 每次输出一行树体积（`--json` 对应 `tree` 对象）：`files`/`bytes`/`lines` 总量、`retiredLines`（与 req:spec-health#retired-budget 同口径）、`largest`/`largestBytes`（最大的单份规格，`largest` 为仓库相对路径）。**只报告，不设闸门**：体积该多大取决于项目，价值在可 diff 的数字。

验证：go test ./internal/cli（tree 输出字段与路径形态断言）。
