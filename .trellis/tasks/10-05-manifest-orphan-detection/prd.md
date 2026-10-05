# 清单与模板集的差集检测 + `.trellis/agents` 死资产

## Goal

让「记在清单里、但已不在模板集合中」的路径**可被报告**，并处置当前已存在的
5 条 `.trellis/agents/*.md` 死条目。

这是本轮审计里**唯一一个已发作两次的机制缺陷**（`specrune-channel` 孤儿、
`.trellis/agents` 孤儿），前两次都是手工清理的——机制不修，第三次还会来。

## 背景：清单说「我们管这个文件」，代码却永远不来看它

`core/internal/trellis/updater.go:79-83`：

```go
paths := make([]string, 0, len(templates))
for p := range templates {          // ← 只遍历「本次模板集合」
    paths = append(paths, p)
}
```

`AnalyzeChanges` 的分类循环**只遍历当前模板集合的 key**。一个记在
`.trellis/.template-hashes.json` 里、但已不在模板集合中的路径：

- 不会被判成 `ChangeUserDeleted`（那条分支要求路径先在 `templates` 里）
- 不会被清理
- **不会被报告**

清单与代码的覆盖范围不一致，孤儿对 `specrune update` **完全隐形**。

### 发作记录

| # | 孤儿 | 发现方式 | 处置 |
|---|---|---|---|
| 1 | `.agents/skills/specrune-channel/` 6 个文件 | 人工审计 | 已手工删（core 侧 `f128ae9` 删除时漏了安装副本） |
| 2 | `.trellis/agents/*.md` 5 条 | 本轮审计 | **本任务待处置** |

`core/internal/trellis/workflowtemplates.go:13` 有一条既有注释，说明同一个坑
团队踩过一次：

> 必须**移除**哈希条目——否则 update 会静默地把用户选定的变体覆盖回 native。

那次的后果是「错误覆盖」，这次的后果是「彻底隐形」。**同一根因，两种症状。**

## 待定性：`.trellis/agents/*.md` 是什么

**已证实的**：

- `.template-hashes.json:34-38` 登记了 `architect/check/implement/plan/research` 五个文件
- **无任何写入方**：`core/internal/trellis/*.go`（排除测试）grep `trellis/agents` → 0 命中。
  两个平台安装器分别写 `.opencode/agents`（`ocplatform_install.go:60`）与
  `.pi/agents`（`piplatform_install.go:61`），都不碰 `.trellis/agents/`
- 磁盘上该目录不存在

**未证实的**：它是「该删的遗留」还是「漏实现的安装目标」。

**一个容易混淆的点**：`docs/需求规格.md:12` 与 `:2694` 的存量交代提的是
**`.trellis/workflow/agents/`**（多一层 `workflow/`），并说明那批
agent 定义基建随 v0.1.2 一并移除。那是**另一个路径**，不是这 5 条。
规格从未提及 `.trellis/agents/`，所以它既不是已声明的遗留、也没有规格背书。

## Requirements

- **R1**：`AnalyzeChanges` 覆盖「清单有、模板集没有」这个差集，
  **至少要报告**。是否自动清理由设计决定，但报告是底线——
  否则任何未来删除的资产都会留同样的隐形孤儿。
- **R2**：对 `.trellis/agents/*.md` 5 条**定性**并在 PRD 或 design 里写下结论与依据。
  两种处置：
  (a) 判定为遗留 → 从模板集合与清单中移除，并补 `uninstall` 的清理路径；
  (b) 判定为漏实现的目标 → 实现安装器（**这会新增用户可见文件，需改规格**）。
  默认倾向 (a)：无规格背书、无磁盘存在、无消费方。
- **R3**：加守护测试：**模板集合与清单条目的差集必须为空**（或在明确白名单内）。
  把这类问题挡在 CI，而不是等下一次人工审计。
- **R4**：报告文案要说清「这批文件曾受本工具管理，现在不再被分发」，
  不要让用户以为是自己的文件被工具判为「用户删除」。

## 明确不做

- 不改 `update` 的三向合并语义（`AnalyzeChanges` 的分类结果如何被消费不变）
- 不动 `.trellis/workflow/agents/`（那批已在 v0.1.2 移除并有规格交代）
- 不顺手清理其他可能的差集条目——R3 的测试会把它们列出来，
  但**逐条定性是独立决策**，不在本任务批量处理

## Acceptance Criteria

- [ ] 差集路径被 `AnalyzeChanges` 报告（R1 可验证：构造孤儿后报告里有它）
- [ ] `.trellis/agents/*.md` 5 条有书面定性结论与依据（R2）
- [ ] 守护测试存在且会在差集非空时红（R3）
- [ ] 报告文案不误导用户（R4）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空
- [ ] 若 R2 选 (a)：`.trellis/.template-hashes.json` 不再含这 5 条，
      且 `specrune update --dry-run` 不再把它们列为受管文件

## Notes

- **与 `stale-asset-references` 有顺序依赖**：那个任务删 `console.md` 后，
  它的哈希条目（`.template-hashes.json:10`）会成为同类孤儿。
  若 R1 先落地，那个条目会被**自动报告**——这是好事，正好验证 R1 有效。
- 本任务的 R1 是**唯一能防住第三次发作**的改动。R2 只是清理存量。
  若时间只够做一件事，做 R1。
