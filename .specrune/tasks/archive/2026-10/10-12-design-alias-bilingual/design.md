# Design: 备选章节别名的双语双锚匹配

## 1. 改动面

| 文件 | 改动 |
|---|---|
| `core/internal/trellis/ops.go` | `headingIsAlternatives` 增一条双语双锚分支；新增「拆尾部括号注记」小函数与正则；更新 `headingMatchesAny` / `headingIsAlternatives` 的注释，说明为什么这不是「包含匹配」 |
| `.specrune/spec/requirements/task-workflow.md` | `{#design-two-aliases}` 判据第 3 条按新规则重写；「放宽只有编号前缀与大小写两处」改为三处 |
| `core/internal/trellis/ops_alternatives_test.go` | 认/不认两侧各加用例 |
| `core/internal/cli/task_start_alternatives_test.go` | 放行表加双语形态，拒绝表加 `（补充）` 反例 |
| `docs/功能对比-与上游Trellis.md` | 别名集合表述补双语形态 |

不改：`designAlternativesProblem()` / `designAlternativesGuidance()` 文案（仍如实——两个锚点没变，只是允许同时出现）；围栏、`archive/` 豁免、执法点位置。

## 2. 判据（仍是唯一实现）

```
headingIsAlternatives(h):
    if headingMatchesAny(h, AlternativesHeadings)        → true        # 既有：完全相等
    base, note, ok := splitTrailingParen(h)                            # 拆尾部 `(...)` / `（...）`
    if !ok                                                → false
    return headingMatchesAny(base, …) && headingMatchesAny(note, …)    # 两个合法锚点同时出现
```

`splitTrailingParen`：标题须以半角或全角右括号结尾，从右往左找最近的左括号（两种括号都算），
注记段内**不得再含括号**（不做嵌套），两侧空白 `TrimSpace` 掉。

为什么这不是「包含匹配」：包含匹配让「标题里出现过关键词」就过，`## 备选方案与风险`、
`## 关于备选方案的说明` 都会被放过——那正是 2026-10-05 刻意堵掉的模糊匹配。双语双锚要求
**两个合法锚点同时出现**，`## 备选方案与风险` 连括号都没有，走不到这条分支。

边界（都写进测试）：

| 输入 | 结果 | 理由 |
|---|---|---|
| `## 备选方案 (Alternatives considered)` | 过 | 双锚 |
| `## Alternatives considered（备选方案）` | 过 | 双锚、全角、反序 |
| `## 6. 备选方案 (Alternatives Considered)` | 过 | 与编号、大小写两处既有放宽叠加 |
| `## 备选方案（补充）` | 红 | 注记不是别名——挡在「剥任意尾部括号」之外 |
| `## 备选方案 (Alternatives considered) 与风险` | 红 | 不以括号结尾，拆不出注记 |
| `## 备选方案 (X) (Alternatives considered)` | 红 | 基础部分 `备选方案 (X)` 不是别名 |
| `## 备选方案 (备选方案)` | 红 | 同一锚点重复不算双锚——「另一个」是字面要求 |
| `## 备选方案与风险` | 红 | 既有反例，一行不删 |

括号配对不严格（左 `(` 配右 `）` 也认）——多认的只是手抄混用，没有歧义，换更严的配对检查不值一行代码。

## 3. 备选方案 (Alternatives considered)

- **A1 剥掉任意尾部括号注记**：否决。`## 备选方案（补充）` 会过，等于把「含糊后缀」放回来一半——用户在两档之间选了更窄的一档（2026-10-12）。
- **A2 改回包含匹配**：否决。`## 备选方案与风险`、`## 关于备选方案的说明` 会过，正是 2026-10-05 刻意堵掉的「标题各写各的」；一个能被绕过的门等于没有门。
- **A3 不动闸门，把写法固定成裸标题**：否决。用户在 msime-legacy 的双语标题会被照旧拒绝并诱发改写——本次要消除的正是这个症状，选它等于维持痛点。
- **A4 反过来：把双语形式定为唯一 canonical**：否决。存量 30+ 篇 design.md 全是裸中文标题，选定它等于全量重写，成本与收益倒挂。
- **A5 在标题匹配之外，另加「正文含『否决』等关键词」的兜底**：否决。启发式会腐烂，且与「判据只有一份」直接冲突。

权衡：判据从「放宽两处」变「放宽三处」，代价是多一个分支与一条正则；收益是双语标题不再被判红、
不再诱发改写。接受——第三处与另两处同性质（都是**无损的书写变体**，不改变语义），不移向模糊匹配。

回滚：改动集中在一个提交内，`git revert` 即可；规格与测试同批回滚。

## 4. 验证策略

- **trellis 层**：`ops_alternatives_test.go` 的认/不认表（认的加 3 条，不认的加 4 条，旧行不动）。
- **CLI 层**：`task_start_alternatives_test.go` 放行表加双语形态；拒绝表加 `## 备选方案（补充）`，证伪「放宽过头」。
- **端到端自证**：代码改完、`bin/specrune.exe` 重建后，把**本任务 design.md** 的标题从
  `## 备选方案` 改成 `## 备选方案 (Alternatives considered)`，`specrune task validate` 须零该问题——
  旧二进制上同一条会判红，一正一反都是证据。
- **收尾**：`cd core && go test ./...` 全绿。
