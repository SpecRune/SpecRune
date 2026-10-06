# 规格体量闸门与因果分层：拆超预算 spec 并防复发

## Goal

把「规范写入端无约束、读取端静默截断」的风险倒过来：让**超预算这件事在写入时就被发现**，
而不是等到子代理拿到的上下文被悄悄砍掉一半。同时把 spec 正文里的「因果」段落迁到不注入的层，
让 spec 变薄、因果完整、两者不再互相拖累。

来源：2026-10-06 读 DeepSeek Harness（DSH）源码维护实践一文。它的核心判据是
**docs 写事实（现在怎么运转）、notes 写因果（为什么写成这样、否决过什么），混写就腐化**。
本文只取其中与 SpecRune 自身硬约束相撞的三点，不抄它的目录形态。

## 已确认事实

### F1 注入预算会在运行时静默截断，且命中的是最高频文件

`max_file_bytes` 默认 **32768**（`core/internal/trellis/config.go:18`），
`max_artifact_bytes` 65536，`max_total_bytes` 131072（`config.go:19-20`，
预算表见 `.trellis/spec/backend/injection-chain.md:180-187`）。

`materializeFile` 对非 artifact 候选按 `maxFile` 截断，截断后追加 `truncateNotice`
（`core/internal/trellis/context.go:717-726`）。总预算耗尽时更极端：整份退化成一行索引
（`context.go:730-742`）。

### F2 三份文件当前就在被截断，其中一份被引用 101 次

| 文件 | 磁盘字节 | 相对 `max_file_bytes` | 清单引用次数 |
|---|---|---|---|
| `.trellis/spec/backend/quality-guidelines.md` | 37146 | **114%** | **101** |
| `.trellis/spec/backend/cli-command-surface.md` | 37173 | **113%** | 16 |
| `docs/需求规格.md` | 328000 | **1001%** | 48 |

引用次数统计自 `.trellis/tasks/**/{implement,check}.jsonl` 全量条目。
`quality-guidelines.md` 是全仓被引用最多的 spec——**截断命中的正是最高频那份**。

实测截断落点：`quality-guidelines.md` 在第 426 行触顶，而该文件 446 行之后还有
`## 注册保护约定`、`## 分支开发约定`、`## 提交前自检` 三节，**整节丢失**。
`docs/需求规格.md` 只注入到约 10%。

### F3 现状没有任何写入端约束

- `speccheck` 闸门只查**悬空引用**（`speccheck_gate_test.go:46-113`），不查体量。
- 没有任何测试或 lint 检查 spec 文件大小。
- `truncateNotice` 只在**读的时候**告知，写入时无人拦。

### F4 需求规格的墓碑占了显著篇幅

`docs/需求规格.md`：3852 行 / 177064 字符 / **60 行含「已废弃」** / **133 行含删除线 `~~`**。
§3.2、§3.3、§3.4、§10.2 等整节为墓碑。

编号不可变是硬约束（根 `AGENTS.md`：`§N` 只追加、不重排，代码注释按 §N 引用），
所以**不能删，只能搬**。

### F5 `decisions/` 明确不接入注入，这是刻意决策

`injection-chain.md:32` 把 `decisions/` 列为边界外；`decision-writeback.md:153-158`
记了理由：投影内容里的 `§N` 属于**当时那一份**编号体系，每次归档生成于另一个时点，
接进 glob 自动注入会让一份会漂移的投影以权威规范身份进入每个会话。

因此「让因果可读」的正确形态不是开放 `decisions/` 注入，而是
**spec 正文留一句指针，因果留在不注入处**。

## Requirements

### R1 写入端体量闸门（最高优先）

新增一条随 `task test` 恒跑的闸门，检查 spec 体量，把 F2 的截断从运行时搬回写入时。

判据取向：**卡膨胀形态而非绝对字数**。理由：SpecRune 的 spec 是深度 code-spec
（每条带 `file:line` 锚点），照抄 DSH 的绝对字数上限会逼出「删锚点」这种反向激励。
候选判据：

- 单文件字节数与 `max_file_bytes` 的关系（与运行时判据同源，不新增魔数）
- `## 待裁决` 类长期堆积段（如 `decision-writeback.md:396` 已堆 3 条）
- 同一 `file:line` 锚点在多个 spec 中重复登记

**待裁决**：见 Open Question Q1。

### R2 因果分层约定

spec 正文的「为什么」压缩成一句指针；完整否决理由留在不注入层。
本任务**只落约定与闸门**，不大规模重写既有 spec。

### R3 墓碑外迁

`docs/需求规格.md` 的墓碑内容迁到独立文件，主体留一行指向。
**编号不变**，`§N` 引用全部继续有效。

## Acceptance Criteria

- [ ] 存在一条随 `task test` 恒跑的 spec 体量闸门，命名与挂载方式与
      `speccheck_gate_test.go` 的既有契约一致（`gateTestPrefix` 前缀 + `-count=1` 前置行）
- [ ] 闸门对 F2 三份文件中的任意一份超限时给出**可操作的**失败信息
      （指出文件、实际字节、判据来源），不是只报「超标」
- [ ] 闸门对**故意超限**的夹具为红，对现状树为绿（两侧都要有断言，不是只有一侧）
- [ ] 判真逻辑与 CLI 退出码共用同一入口（沿用 `IsExampleRef` 那一节的纪律）
- [ ] spec 正文里，因果段落的写法约定有落点（写进哪份 spec 需在 design.md 定）
- [ ] `docs/需求规格.md` 的墓碑迁出后，全部 `§N` 引用仍然解析得到
      （由既有 `speccheck` 闸门证明，不另写检查）

## Out of Scope

- 不开放 `decisions/` 接入注入（F5：刻意决策，理由成立）
- 不引入分层 `AGENTS.md`（DSH 的做法。SpecRune 用 `scope/globs` + 清单注入表达
  「什么时候读哪份」，比按目录约定精确，抄过来是退化）
- 不给 `decisions/` 建任何 `index.md`（`decision-writeback.md:148` 既有禁令）
- 不照抄 DH 的绝对字数上限（理由见 R1）
- 不动 `max_file_bytes` 默认值去迁就现状文件——那等于把截断线往上移，掩盖问题

## Risks / Deferred

| 风险 | 缓解 |
|---|---|
| 闸门一上就红（R1 落地时现状树超标） | 拆文件与闸门同批落地；或闸门带显式豁免清单且豁免必须写理由 |
| R2 只落约定不重写，存量超预算文件继续超 | R1 闸门负责暴露；重写另立任务 |
| `quality-guidelines.md` 被引用 101 次，拆分要同步大量清单 | `add-context` 批量改；拆分时优先按**现有章节**切，不新造结构 |

## Open Questions

- **Q1**：闸门对现状超标文件怎么处理——同批拆分让闸门直接绿，还是带豁免清单先只卡增量？
- **Q2**：`docs/需求规格.md` 328KB 且被引用 48 次，只注入 10%。这是不是本来就不该进清单
  （它是 `§N` 的对齐目标，`speccheck.go:129` 自己会读），从清单里摘掉是否比拆分更对？

## 证据来源

- `core/internal/trellis/config.go:12-23`、`context.go:684-752`
- `.trellis/spec/backend/injection-chain.md:180-187`
- `.trellis/spec/backend/decision-writeback.md`（§3 投影不变式、§7 绝不写 frontmatter、§14 待裁决堆积）
- `core/internal/trellis/speccheck_gate_test.go`（既有闸门契约与新鲜性约束）
- 磁盘实测：spec 文件字节数、清单引用计数、截断落点
