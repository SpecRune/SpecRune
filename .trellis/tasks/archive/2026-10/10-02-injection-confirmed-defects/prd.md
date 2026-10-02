# 注入链已确认缺陷修复：去重 / 可观测性 / 诚实降级

## Goal

修复 2026-10-02 深度调研中**已逐行验证**的 11 个注入链缺陷（W1–W11），并补两条防回归断言。核心主张有三条：

1. **宿主对称**：Pi 与 OpenCode 应对易变段投递做同样的去重，当前只有 Pi 做。
2. **可观测**：唯一真正依赖 prompt 前缀缓存的路径（逐轮稳定段），恰恰是唯一无法记录「本次稳定」的路径。
3. **诚实降级**：丢弃、跳过、读不到都必须在快照/日志里说真话，而不是显示成「精心挑选」。

依据 `research/00-verified-defects.md`（每条附 file:line）。

## 已确认事实（本轮实测，2026-10-02）

- **注入体量不是瓶颈**：`split` 模式逐轮实际投递 1,825 字节。上游把注入从 29–35KB 砍到 13.5KB 才算修复，并要求加 `< 15KB` 断言防回归。**我们比其修复后目标还小一个数量级** → 明确不追体量优化。
- **真实成本是延迟**：`stable` / `volatile` / `split` 三档实测均为 ~466ms（470/465/466），说明 git 在 `BuildSessionContext` 阶段就跑完，与 mode 无关（W11）。
- `disk-format.md` §5 **已声明** `SnapshotMeta.stable` 字段 → W2 修复是补齐契约已承诺的字段，**无需磁盘格式迁移**。
- 已排除一条不可靠「证据」：explore 子代理声称的「实测 9 次逐字节相同重注入」不成立（Pi 按字节比较必拦，且该会话期间提交持续落地）。W1 只以代码事实成立。

## Requirements

### R1 · OpenCode 补易变段去重（W1，最高优先级）

`ocplatform/plugin.ts:513-521` 无条件 `ev.messages.push`。对齐 Pi 的 `extension.ts:1338` 字节比较 + `lastTurn` 有界 Map（Pi 的有界辅助见 `extension.ts:1042-1044`）。

取舍：必须按字节比较，不能按「是否有新 commit」等启发式判断——后者会漏掉非提交类变化。

### R2 · 会话快照记录稳定状态（W2 + W3）

- 逐轮稳定段未变时，落一份 `Stable: true` 的记录，而非返回 `(nil, nil)`（`snapshot.go:296`）。
- 淘汰时同步清理 `idx.Latest` 中指向已删文件的键（`snapshot.go:199-205`）。

取舍：未变时仍会多写一份磁盘记录。换来的是「前缀稳定」可被正面查询，而不是靠「没有新快照」反推。保留额度 50 份（`snapshot.go:39-41`）需重新评估。

### R3 · 丢弃原因说真话（W4 + W5 + W7）

- 保留 `readManifest` 的告警（`context.go:305` 丢弃了 `context.go:428,430` 构造的告警）。
- 文件读不到时，`Dropped.Reason` 记「文件不存在/不可读」，**不再沿用清单声明的 reason**（`context.go:321`）。
- 目录扫描超 20 个文件时，被截断的部分要有裁决记录（`context.go:652-654` 当前既不在 Entries 也不在 Dropped）。

取舍：`Dropped.Reason` 语义变化会被 fork 的 Rust 客户端读到（`disk-format.md` §5 定义该字段）。语义收紧属改善，不破坏字段形状。

### R4 · 熔断覆盖超时（W8）

`plugin.ts:186` 超时路径不走 `noteFailure`。§26.5 声称防「桥卡死」，但卡死不计入熔断 → 持续静默降级且无告警。

### R5 · 清单去重与死字段清理（W6 + `Depth`）

- 按 canonical real path 去重，重复路径不双份注入、不双倍计费（`context.go:301-311`）。
- `Depth` 字段 4 处写入、0 处读取（`context.go:462,528,563,662`）——要么真正用于排序，要么删除。**不得留半实现状态**。

### R6 · delegated 文案单一来源（W9）

`workflow.go:397` 的 Go 常量与 `workflow.md:123` 的模板块措辞不同，导致不同用户拿到不同指令。二者必须逐字对齐，或显式记录「谁是权威、另一个为何存在」。

### R7 · 宿主契约一致（W10）

`InjectionSentinel`（`context.go:219`）在 `plugin.ts` 全文无引用。跨宿主去重约定需在两宿主都成立，或在规格里明确它只对 Pi 成立。

### R8 · stable 模式不跑 git（W11）

git 取数应按 mode 惰性化，而非在 `BuildSessionContext` 阶段无条件执行。

取舍：会改动 `BuildSessionContext` 的取数时机，`sessionctx.go:36-49` 与其调用方都需复核。这是本任务里唯一触及非平凡重构的项。

### R9 · 两条防回归断言

- 体量：vanilla 仓库下逐轮注入 `< 15KB`。
- 前缀稳定：跑 N 轮，断言第 i 轮稳定段是第 i+1 轮的字节前缀。

依据：上游维护者在 #154 明确要求过体量断言；等价的前缀断言见其 PR #392（`second.systemPrompt === first.systemPrompt`）。这两条会直接挡住 W2 那类回归。

## Acceptance Criteria

- [ ] W1：OpenCode 侧存在与 Pi 同构的字节级去重；连续两轮易变段逐字节相同时，第二轮不投递。有测试覆盖两宿主行为一致。
- [ ] W2：稳定段未变时可在快照中查到 `stable: true` 的正面记录（不依赖「无新快照」反推）。
- [ ] W3：快照淘汰后 `index.json` 的 `latest` 不残留指向已删文件的键；可构造用例证明 50 份额度用满后稳定性比较仍正确。
- [ ] W4：清单文件缺失或读取失败时，告警出现在模型可见处，且快照有对应记录。
- [ ] W5：清单声明了某文件但该文件不存在时，`Dropped.Reason` 为「读不到」类原因，不显示为清单声明的精选理由。
- [ ] W6：同一路径在清单中出现两次时只注入一次，且只计费一次。
- [ ] W7：目录扫描超出上限时，被截断项在 Entries 或 Dropped 中有明确裁决记录。
- [ ] W8：桥超时连续 3 次后进入冷却，且有可观测日志（对齐 §26.5 声称）。
- [ ] W9：`delegated` 文案在 Go 侧与模板侧逐字一致，或规格明确单一权威来源。
- [ ] W10：`InjectionSentinel` 在两宿主的行为一致，或规格记录该差异是有意的。
- [ ] W11：`context --mode stable` 实测耗时不高于修复前的 1/3（基线 ~470ms），且三档不再持平。
- [ ] R9：两条断言存在于测试套件且通过；人为制造回归时它们会失败。
- [ ] `go build ./...`、`go vet ./...`、`go test ./...` 全绿（在 `core/` 下执行）。
- [ ] `docs/需求规格.md` 与 `.trellis/spec/backend/disk-format.md` 如受影响则同步更新（§N 编号只追加不重排）。

## Out of Scope

- **任何体量优化**。实测 1,825 字节，无收益空间（上游目标 13.5KB）。
- **上游对齐项**（清单改索引、按需投递、握手拦截）→ 归 `10-02-manifest-index-upstream-alignment`。
- 身份解析子系统化（上游 #511/#549/#608 一类）——本轮未发现 SpecRune 存在同类缺陷。
- 共享 tracked 索引退役（上游 #617）——归上游对齐任务裁决。

## Risks / Deferred

- **R8 触及非平凡重构**：`BuildSessionContext` 取数时机变化可能影响非 split 模式的默认输出（该模式由 golden string 冻结，见 `sessionctx_render_test.go:13-63`）。若发现改动面超出预期，拆为独立任务。
- **R2 磁盘写入量上升**：未变也落盘会更快耗尽 50 份额度。保留额度需重新标定，或改为「仅记录 hash 变化事件 + 定期基线」。
- **R3 影响 fork 客户端**：`Dropped.Reason` 语义收紧，Rust 侧若有依赖旧语义展示会错。需在规格里记录语义变更。
- `Depth` 若选择「真正用于排序」，会改变注入顺序 → 需评估对既有任务的兼容性。

## 实施结果（2026-10-02，Phase 2 收尾时回填）

### W9 是**有意设计**，不是文案漂移 —— 不改

初稿把 `workflow.go:397` 的 Go 常量与 `workflow.md:124` 的模板块列为「两份文案漂移」。实施时读 `workflow.go:389-396` 发现该处注释已明确写出设计意图：兜底正文就是模板正文的**浓缩版**，且解释了为什么必须存在——`.template-hashes.json` 机制决定了用户改过 workflow.md 之后就永远拿不到模板块（`update` 不覆盖被改过的生成文件），这类用户只有内建兜底能覆盖。

两份文本措辞不同是**规格要求**，不是疏漏。PRD R6 的验收标准本就允许「显式记录谁是权威、另一个为何存在」，而该注释已在做这件事。**任何把两者「对齐」的改动都是错的**，会让改过 workflow.md 的用户失去兜底覆盖。

### W11 实测：466ms → 33ms

同机同命令各取 5 次平均：

| mode | 修复前 | 修复后 |
|---|---|---|
| stable | 470ms | **33ms** |
| volatile | 465ms | 457ms |
| split | 466ms | 454ms |

验收标准是「stable ≤ 1/3 基线（≤155ms）且三档不再持平」，实测 33ms 约为基线 1/14，且三档已分离。根因：`BuildSessionContext` 在构建阶段无条件跑 git，而 `RenderSessionStable` 根本不读 git（易变内容禁入稳定段是前缀稳定的前提）。修法是加 `SessionBuildOptions.SkipGit`，仅当 `mode=="stable" && !wantJSON` 时开启——**JSON 路径必须补齐 git**，那条路要的是完整快照，缺 git 是数据错误而非省时间。

### 其余

- W1/W8/W10 落在 `plugin.ts`；W2/W3/W5 落在 `snapshot.go`/`context.go`；W4/W6/W7 与 `Depth` 死字段落在 `context.go`。
- `Depth` 选择**删除**而非接上排序：它是 4 处写入、0 处读取的半实现字段，而真正排序会改变既有注入顺序（PRD 已列为风险）。删除前确认 `candidate` 不参与序列化（只有 `SnapshotEntry`/`DroppedEntry` 落盘），fork 的 Rust 客户端不受影响。
- W2 保留了原设计的额度约束：稳定段未变时**不新建记录**，只把既有记录就地标 `Stable: true`，且就地更新不打乱索引顺序——否则「哪一轮变了」的时序会被标记轮次冲掉。

## Notes

- 缺陷清单与全部 file:line 锚点：`research/00-verified-defects.md`。
- 本任务所有缺陷均经本人读码确认；**不依赖任何运行时观测结论**（唯一一条观测类「证据」已被排除，见 PRD「已确认事实」末段）。