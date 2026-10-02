# 注入链已验证缺陷清单（W1–W11）

调研日期 2026-10-02。每条均由本人读码确认，附 file:line。**未经确认的推测不在此列。**

## 一处已排除的「证据」

explore 子代理报告「实测观察到易变段逐字节相同地重注入 9 次」，并据此断言 Pi 的 `lastTurn` 去重失效。

**该证据判定为不可靠，已排除**：Pi 的 `extension.ts:1338` 正是按字节比较，字节相同必被拦下；且该会话期间有提交持续落地，而易变段内含 `RECENT COMMITS` + `GIT STATUS`（`sessionctx.go:289`），内容本就在变。

结论：W1 只以**代码事实**成立，不依赖任何运行时观测。

## W1 · OpenCode 缺易变段去重（最高优先级）

Pi 侧有去重：

```ts
// piplatform/extension.ts:1338
if (combined && combined !== lastTurn.get(scoped)) {
```

OpenCode 侧无等价物，无条件投递：

```ts
// ocplatform/plugin.ts:513-521
if (parts.length > 0) {
  ev.messages.push({ id: `specrune_${ev.sessionID}_${ev.messages.length}`, ... });
}
```

`plugin.ts` 全文无 `lastTurn` 声明。修复方式：照抄 Pi 的 `lastTurn` + 有界 Map。

## W2 · 前缀稳定性不可观测

子代理路径有 `Stable` 字段，逐轮路径没有：

```go
// snapshot.go:296  内容未变 → 不落盘
if prev != nil && prev.Hash == hash { return nil, nil }
// snapshot.go:311  落盘即恒 false
Stable: false,   // 记录本身即「相对上一份发生了变化」
```

唯一真正依赖前缀缓存的路径，恰恰是唯一无法记录「本次稳定」的路径，只能靠「没有新快照」反推。

## W3 · 淘汰只动 Items，Latest 残留

```go
// snapshot.go:199-205
if len(items) > MaxSnapshotIndex {
    for _, m := range items[MaxSnapshotIndex:] { _ = os.Remove(...) }
    items = items[:MaxSnapshotIndex]
}
```

`idx.Latest` 从不清理。残留键最终落到 `loadLatestSnapshotMeta` 读文件失败 → 返回 `(nil, nil)` → 被当成首次编译。50 份额度用满后稳定性比较静默重置。

## W4 · manifest 告警被丢弃

```go
// context.go:305
manifestEntries, _ := readManifest(repoRoot, taskDir, agent)
```

`readManifest` 构造的「清单不存在」（`context.go:428`）与「读取失败」（`context.go:430`）被丢弃。

## W5 · 丢弃原因张冠李戴

`context.go:321` 把「文件读不到」的原因记成清单里声明的 `c.Reason`。路径打错时报告显示的是「精心挑选」，掩盖真实故障，抵消快照层设计意图。

## W6 · 清单无去重

`context.go:301-311` 无 `seen` 集合，重复路径双份注入并双倍计费。

## W7 · 目录超限静默丢弃

`context.go:652-654`：超出 20 的文件既不在 Entries 也不在 Dropped，违反「每个候选都有裁决」契约。

## W8 · 超时不计入熔断

`plugin.ts:186` 超时路径不走 `noteFailure`，只有 spawn/stdin 错误计数。§26.5 写的是防「桥卡死」，而卡死不计入 → 持续静默降级且无告警。

## W9 · delegated 两份文案漂移

`workflow.go:397` 的 `delegatedBreadcrumbBody` 与 `workflow.md:123` 的 `[workflow-state:delegated]` 块措辞不同。本仓库走模板分支，Go 常量在此为死代码；改过 workflow.md 的用户拿到另一份措辞。

## W10 · OpenCode 侧无哨兵

`context.go:219` 定义 `InjectionSentinel`，Pi 四处使用（`extension.ts:1342,1366,1376,1564`），`plugin.ts` 全文无。跨宿主去重约定只对 Pi 成立。

## W11 · stable 模式照样跑 git（实测）

2026-10-02 实测（5 次取样）：

| 模式 | 平均 | 最小 | 最大 |
|---|---|---|---|
| `context --mode stable` | 470ms | 461ms | 498ms |
| `context --mode volatile` | 465ms | 457ms | 473ms |
| `context --mode split` | 466ms | 456ms | 480ms |

三档持平 → git 在 `BuildSessionContext` 阶段就跑完（`sessionctx.go:36-49`），**与 mode 无关**。`stable` 模式本不需要 git。

## 注入体量实测（用于确立「体量不是瓶颈」）

| 模式 | 字节 | 行数 |
|---|---|---|
| stable | 995 | 24 |
| volatile | 830 | 31 |
| split（逐轮实际投递） | 1,825 | 54 |
| default | 1,049 | 44 |

对照上游：其注入从 29–35KB 降到 13.5KB 才算修复，并要求维护者加 `< 15KB` 断言防回归（mindfold-ai/Trellis #154）。**我们比其修复后目标还小一个数量级**——省 token 路线无收益，真实空间在正确性与可观测性。

注：`workflow state` 单次实测 758ms，`hookserve.go:84` 的默认档为 200ms、`session.context` 档为 800ms（`hookserve.go:80`）。`hookserve.go:77` 注释自述「实测净成本 372ms，原定的 200ms 从写下那天起就没成立过」。W11 若修复，逐轮成本应显著下降；验收时需重新实测。