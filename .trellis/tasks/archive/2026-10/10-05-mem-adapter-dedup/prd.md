# mem 适配器重复归并（仅纯函数层）

## Goal

消掉 `internal/mem` 里三组**机械**重复（约 180 行），并把跨包重复的
JS 语义原语收敛到 `internal/jscompat` 单一来源。

**本任务明确不碰平台差异逻辑。** 差异是结构性的，且部分是**故意**与上游对齐的
行为差异——碰错会破坏输出兼容性。

## 背景：可归并的是三组纯函数，差异必须留着

### 可归并 1：文本分片收集循环 ×7

「遍历分片 → 过滤 `type=="text"` → `utf16Length` 累加 → `stripInjectionTags` → join」
在 7 个平台各写一遍：

| 函数 | 位置 |
|---|---|
| `claudeText` | `platform_claude.go:152-178` |
| `grokText` | `platform_grok.go:161-188` |
| `piBuildTurn` | `platform_pi.go:252-290` |
| `buildTurnFromMessage` | `platform_codex.go:200-230` |
| `zcodeBuildTextTurn` | `platform_zcode.go:295-327` |
| `opencodeBuildTextTurn` | `platform_opencode.go:250-279` |
| `devinBuildTurn` | `platform_devin.go:477-498` |

内层循环约 12 行 × 7 = 84 行，可归一为一个 `collectTextParts(parts, keepEmpty)`。

**最硬的证据**——`opencodeBuildTextTurn` 与 `zcodeBuildTextTurn` 结构逐行相同，
**只差一行**：

```
opencode:263   if cleaned := stripInjectionTags(txt); cleaned != "" {   ← 条件收录
zcode:310      collected = append(collected, stripInjectionTags(txt))     ← 无条件收录
```

`platform_zcode.go:307-309` 的注释自己承认了这点（「看着像笔误，但两边输出要
逐字节一致就得照抄」）。**这正是 `keepEmpty` 参数要表达的差异，不是 bug。**

### 可归并 2：task.py 事件追加 if/else ×6

同一段 `if parsed.Action == "create" { ev.Slug = ... } else { ev.TaskDir = ... }`：

`platform_claude.go:263-278` / `platform_codex.go:473-485` /
`platform_devin.go:519-529` / `platform_zcode.go:494-502` /
`platform_grok.go:249-261` / `platform_pi.go:323-334`

`platform_pi.go:323-334` 已经抽成了 `piPushTaskEvents`——**证明抽取可行，只是没人复用**。
照它抄一个 `AppendTaskEvents` 即可，约省 38 行。

### 可归并 3：跨包重复的 JS 原语

`spec/backend/index.md:120` 已把这条记为疑似缺陷：

> `mem` 里有 4 份与 `jscompat` **逐字符等价**的副本：`isTrue`（`mem/mem.go:802`）/
> `ParseDate`（`:419`）/ `isoFromTime`（`:394`）/ `ISODatePrefix`（`:434`）；
> 另有 `mem/phase.go:194` 内联重写 ECMAScript 空白集

另有 `recency` 在 `mem/sessions.go:26-31` 与 `cli/mem.go:253-258` 各一份
（后者注释直写「复刻」）。

## Requirements

- **R1**：抽 `collectTextParts(parts, keepEmpty)` 归一 7 份文本循环。
  `keepEmpty` 必须表达 opencode/zcode 的收录差异。
- **R2**：照 `platform_pi.go` 的 `piPushTaskEvents` 抽 `AppendTaskEvents`，
  消掉 6 份 if/else 中的 5 份。
- **R3**：mem 里与 `jscompat` 逐字符等价的 4 份副本改为调 `jscompat`，
  `recency` 导出让 CLI 复用，ECMAScript 空白集三份归一。
- **R4**：**逐平台输出必须逐字节不变**。这是本任务的验收主线——
  每一处抽取都要有「抽取前后输出相同」的测试证据，不能只靠「测试没红」。

## 明确不做

- **严禁把 7 个平台适配器整体表驱动化。** 理由三条：
  1. 配置对象会比代码更复杂——要配一个含 ~12 字段的结构体，其中 5 个是函数值，
     等于把五份代码换成一个更难读的巨型配置。
  2. 表驱动会毁掉最有价值的东西——每个平台文件里的长注释解释了
     「为什么这个平台的压缩语义是这样的」，塞进共享 driver 后无法同时讲清五种契约。
  3. 差异恰好落在最不该统一的地方。ZCode 的 turnIndex 顺序
     （`platform_zcode.go:451-456`，**在文本轮之后**，与其余平台相反）与
     OpenCode 的无条件收录都是**故意对齐上游的行为差异**，
     表驱动会诱使人把它们「顺手修正」。
- 不动 SQLite 三平台的外壳（约 200 行）。它结构同构但涉及行级差异，
  抽取需保留 Devin/ZCode 的差异，**风险高于收益**——本任务只做 R1-R3。
- 不动平台独有能力：Claude 的 `sessions-index.json` 三级兜底、
  Codex 的 `absorbRetainedHistory` 按出现次数去重、Grok 的 `synthetic_reason`
  键存在性判断、Pi 的环形 parentId 防线、OpenCode 的 `PhaseSupported: false`。
- 不动 `jscompat` 自身的实现（`index.md:72` 明确「该包不做顺手优化」）。

## Acceptance Criteria

- [ ] 7 份文本循环归一为 1 个函数，`keepEmpty` 表达 opencode/zcode 差异
- [ ] task.py 事件追加从 6 份降到 1 份实现
- [ ] `mem/mem.go` 的 4 份 jscompat 副本、ECMAScript 空白集三份、
      `recency` 双份全部收敛到单一来源
- [ ] **7 个平台各自的输出逐字节不变**（须有抽取前后的对比证据，不能只靠测试全绿）
- [ ] `jscompat-primitives.md` §5 的「仓内重复实现清单」已更新
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、`gofmt -l .` 空

## Notes

- **R4 是这个任务全部价值所在。** 重复代码本身不产生 bug，
  「归并后行为不变」才是可交付的结论。R1-R3 都是达成 R4 的手段。
- `jscompat` 的铁律（`index.md:70`）：JS 语义只能 import `jscompat`，
  **禁止就地用 `strings.ToLower`/`len(s)` 近似**。R3 是把违规改成合规，不是新功能。
- 量化参照：3 组合计约 180 行，mem 包约 10%。**别把它当大重构来排期。**
