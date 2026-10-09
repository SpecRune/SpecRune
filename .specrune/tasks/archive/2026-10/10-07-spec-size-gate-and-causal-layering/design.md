# 设计：规格体量闸门与因果分层

> 覆盖三条改动的边界与契约：spec 体量闸门怎么挂、两份超限 spec 按什么边界拆、
> 因果分层约定写进哪里。
> 需求与验收见 [prd.md](./prd.md)；执行顺序见 [implement.md](./implement.md)。
> **本文描述要建的东西，不是现状。**

---

## 1. 病根：风险位置错了

现状是一条**只有读取端有防线**的链：

```
写入端                                        读取端
spec 文件随便写  ──────────────────────▶  materializeFile 按 32768 截断
（无人拦）                                     + 追加 truncateNotice
                                              （症状：后面几节读不到）
```

`truncateNotice` 说的是 `[Trellis: truncated at 32768 bytes — read <path> for the full content]`
（`context.go:119-121`）——它**告诉模型去读原文件**，但子代理拿不到文件读取能力时，
这个建议是空的。实测结果是 `quality-guidelines.md`（被引用 101 次，全仓最高频）
的 `## 提交前自检`、`## 分支开发约定` 两节**从未进入过任何子代理上下文**。

本设计把防线搬到写入端：**让超限这件事在 `task test` 里就红**。

---

## 2. 边界：闸门挂在哪

### 2.1 复用既有闸门机制，不新增第二套

`speccheck_gate_test.go` 已经解决了「读 module 外文件 + go test 结果缓存回放陈旧绿」
这个难题（文件头注记了完整契约），机制是：

| 要素 | 值 | 出处 |
|---|---|---|
| 测试名前缀 | `TestSpecCheckGate` | `speccheck_gate_test.go:34` |
| 强制前缀的守护测试 | `TestSpecCheckGateNamesMatchRunnerRegex` | `:129-177` |
| Taskfile 前置行 | `go test -run '^TestSpecCheckGate' -count=1 ./internal/trellis/` | `Taskfile.yml` test 任务首行 |

**本设计的测试加进同一个文件、用同一个前缀**，因此：

- Taskfile **一行不改**（现有 `-run` 表达式已经匹配新测试）
- 不需要为新文件再造一个「前缀守护测试」——现有那个只读
  `speccheck_gate_test.go`，新测试同文件，自动受管
- 文件头注里「本文件承载 spec 树的全部 CI 闸门」这句话需要相应扩写

代价：文件名叫 `speccheck_gate_test.go`，里面多了一个不查 speccheck 的预算闸门。
**接受这个不一致**——省掉的是一整套重复机制（第二个前缀常量、第二个守护测试、
第二行 Taskfile）。命名不一致是可见的小瑕疵，机制重复是会漂移的大隐患。

### 2.2 判据一：spec 文件不得超过 `max_file_bytes`

```go
// 闸门只报「超了」这一类事实，不引入新的魔数上限
cap := config.DefaultContextInjectionMaxFileBytes  // 32768
```

超限失败信息必须**可操作**：文件路径、实际字节、触顶字节、触顶落在第几行、
以及「注入时会在此截断」这句后果。沿用 `speccheck_gate_test.go:99-112` 的输出形态。

### 2.3 判据二：活跃任务清单不得指向超限文件

```go
// 这条覆盖 spec 树之外的文件——docs/需求规格.md 就是这样漏进来的
for 每个活跃任务的 implement.jsonl / check.jsonl:
    每个条目的 file → os.Stat → 字节数与 max_file_bytes 比
```

**为什么必须有这条**：只做判据一，`docs/需求规格.md` 可以随时被重新加进清单。
它在 `.trellis/spec/` 之外，判据一碰不到它；而它恰恰是本仓最严重的那个候选
（333965 字节，注入 32203 字节 = **10%**，48 条 reason 点名的 §7/§13/§14/§15/§18/§20/§26
全部落在截断线之外，见 prd.md F2b）。

**为什么只看活跃任务**：`readManifest` 只读活跃任务目录，归档任务的清单不再参与注入。
所以判据二不必、也不应该去动 `archive/` 里的 48 条历史条目——改它们是重写历史记录，
零功能收益（这条修正了 prd.md 里 Q2 的执行范围，见 §5）。

### 2.4 不引入的判据

| 不做 | 理由 |
|---|---|
| 绝对字数上限（照抄 DSH 的 CI 拒收） | SpecRune 的 spec 是深度 code-spec（每条带 `file:line` 锚点），硬卡字数会逼出「删锚点」这种反向激励 |
| `## 待裁决` 堆积计数 | 判据主观、阈值无原则，且与本任务的病根（截断）无因果关系 |
| `file:line` 锚点跨 spec 重复登记 | 有价值但是另一件事（规范漂移），混进来会让闸门的失败信息失焦 |
| 改 `max_file_bytes` 默认值去迁就现状 | 把截断线往上移 = 掩盖问题。默认值 32768 是运行时契约，闸门必须与它同源 |

---

## 3. 拆分：边界怎么定

### 3.1 拆分的收益是「可选性」，不是「省体积」

拆开后 `testing-guidelines.md` 单独 17502 字节——被一个只关心静态检查的任务列进清单时，
它读的是 `quality-guidelines.md` 的 19.6KB 那一份，不是 37KB 那份。
**清单能只取需要的那半，这就是全部价值。**

反过来说，**如果某个任务两个半都需要，拆分一分钱都不省**（19.6 + 17.5 = 37.1）。
所以拆分的正当性判据是「清单条目会分叉」，不是「文件太大」。

### 3.2 `quality-guidelines.md`（37146 B / 489 行）→ 拆出 `testing-guidelines.md`

| 块 | 字节 | 去处 |
|---|---|---|
| `## 测试纪律`（L260-445） | 17502 | **拆出** |
| 其余全部（构建、CI、静态检查、库选型、jscompat、注释、分支、提交前自检） | 19644 | 留在 `quality-guidelines.md` |

边界就是现成的 `## 测试纪律` 一节，不新造结构。拆完两份都远在 32768 之下
（余量 15.3KB / 13.2KB）。

命名沿用 `*-guidelines.md` 家族（`storage-guidelines` / `logging-guidelines` / `ui-guidelines`），
不叫 `testing-discipline.md`。

**连带修改**（`speccheck` 的 section-ref 会抓到一部分，但「指针文字」抓不到，必须手工过）：

| 文件 | 行 | 现状 | 改成 |
|---|---|---|---|
| `index.md` | 21 | 文件清单表含 `quality-guidelines.md` 的描述（「…测试纪律…」） | 拆表：本文去掉「测试纪律」，新增 `testing-guidelines.md` 行 |
| `index.md` | 126 | 缺陷表引用 `quality-guidelines.md`「CI 与工具链版本来源」 | 不变（该节留在原文件） |
| `test-thinking-guide.md` | 72, 176 | `../backend/quality-guidelines.md` | `../backend/testing-guidelines.md` |
| `jscompat-primitives.md` | 258, 262 | 变异验证锚点指向「测试纪律」内的用例 | 指向新文件 |
| `ui-guidelines.md` | 7, 209 | 「详见 quality-guidelines.md 测试纪律」 | 指向新文件 |
| `cli-command-surface.md` | 109, 586 | 同上 | 指向新文件 |
| `error-handling.md` | 147 | 「见 quality-guidelines.md 通知/降级项」 | 复核后大概率不变 |
| `disk-format.md` / `storage-guidelines.md` | 5 / 13 | 「见 quality-guidelines.md 依赖与生成代码」 | 不变（该节留在原文件） |

### 3.3 `cli-command-surface.md`（37235 B / 623 行）→ 拆出 `cli-command-inventory.md`

这一份不能只动一刀：单移 `## 10. 结构性测试锁死了什么`（4600 B）后剩 32635 字节，
**离 32768 只剩 133 字节余量**——下一次编辑就又红了。所以需要第二个切口。

按「清单 vs 行为」这条轴切：

| 块 | 字节 | 去处 |
|---|---|---|
| `## 2. 签名`（L32-78） | 1640 | **拆出** |
| `## 4. 命令表`（L144-316，含全部子节） | 10249 | **拆出** |
| 其余（§1 范围、§3 `--json` 与 ui、§5 `Run`、§6 `parseArgs`、§7 仓库根定位、§8 三条 stdlib flag、§9 降级、§10 结构性测试、§11-§14） | 25346 | 留在 `cli-command-surface.md` |

即：**「有哪些命令、签名是什么」与「命令怎么表现」分开**。
`## 7. 仓库根定位链` 留在原文件——它是行为契约（怎么找仓库根），不是清单。

拆完余量 7422 字节，比单纯移 §10 稳得多。

**连带修改**：

| 文件 | 行 | 改动 |
|---|---|---|
| `index.md` | 26 | 文件清单表新增 `cli-command-inventory.md`；`cli-command-surface.md` 描述去掉「根 / task / 其余命令表」 |
| `index.md` | 31 | 会话数据路由表——复核指向 |
| `index.md` | 132 | 缺陷表引用 `cli-command-surface.md` **§4**（`session` 子命令清单） | 改指 `cli-command-inventory.md` |
| `index.md` | 105 / 111 / 125 / 130 | 引用 §3 / §5 | 不变（这些节留在原文件） |
| `error-handling.md` | 95 | 「见 cli-command-surface.md 退出码映射表」 | 不变（§5 留在原文件） |
| `injection-chain.md` / `ipc-protocol.md` / `memory-guidelines.md` | 8 / 34 / 34 | 「见 cli-command-surface.md §N」 | 逐条复核指向 |

---

## 4. 因果分层：只落约定，不动存量

### 4.1 落点

`index.md` 的 `## 每份 code-spec 的强制形态` 一节。那本来就是「每份 spec 必须长什么样」
的清单，加一条「因果段落的写法」是同一类约束，不需要新文件。

### 4.2 约定内容（三条）

1. spec 正文只写**当前契约**——规则、锚点、判据。
2. 「为什么这么定 / 否决过哪些方案」压缩成**一句指针**，指向不注入的层；
   完整理由不进 spec 正文。
3. 指针本身必须能定位（文件路径 + 章节），不能只写「详见决策记录」。

### 4.3 为什么不改存量

`quality-guidelines.md` 与 `cli-command-surface.md` 的正文里因果占比很高
（`decision-writeback.md` 20KB 通篇「为什么」就是极端例子）。
压缩它们要逐条判断「这句是事实还是因果」，是高风险重写，且**现在没有实测证据**
证明「下一个会话真的重复提了已否决的方案」。

本任务只让约定存在，**闸门是它的执行载体**——新写的 spec 遵守，存量的以后再说。
这不是遗漏，是把「无证据的重写」挡在门外。

### 4.4 不做的事

| 不做 | 理由 |
|---|---|
| 开放 `decisions/` 接入注入 | `injection-chain.md:32` 与 `decision-writeback.md:153-158` 已裁决：投影内容里的 `§N` 属于当时那一份编号体系，接 glob 注入会让会漂移的投影以权威规范身份进每个会话 |
| 新建 notes 目录 | 同上——「让因果可读」的正确形态是 spec 留指针，不是新增注入通道 |
| 给 `decisions/` 建 `index.md` | `decision-writeback.md:148` 既有禁令 |

---

## 5. 对 Q2 执行范围的修正

prd.md 的 Q2 裁决写的是「48 条清单条目全部移除该条目」。**证据查完后这个范围收窄了**：

```
活跃任务中指向 docs/需求规格.md 的条目：0
归档任务中：48
```

`readManifest` 只读活跃任务目录，归档清单不再参与注入。所以：

- **不改归档的 48 条**——那是历史记录，改它是重写历史、零功能收益
- **靠判据二防复发**——任何人往活跃清单里加 `docs/需求规格.md`，`task test` 立刻红

这比原方案更省，且防线从「一次性清理」变成「结构性阻止」。

---

## 6. 关键契约汇总

| 契约 | 值 | 锚点 |
|---|---|---|
| 闸门测试名前缀 | `TestSpecCheckGate`，**不加新前缀** | `speccheck_gate_test.go:34` |
| Taskfile 改动 | **零**——现有 `-run` 已匹配 | `Taskfile.yml` test 首行 |
| 体积上限来源 | `DefaultContextInjectionMaxFileBytes`，**不新增常量** | `config.go:18` |
| 判据二扫描范围 | **只扫活跃任务**（`.trellis/tasks/*/` 深度 1） | `readManifest` 同范围 |
| 拆分依据 | **可选性**（清单会分叉），不是体积 | §3.1 |
| `需求规格.md` 处置 | 归档清单不动，靠判据二防复发 | §5 |
| 因果约定落点 | `index.md`「每份 code-spec 的强制形态」 | §4.1 |
| `decisions/` 注入 | **保持不接入** | `decision-writeback.md:153-158` |

---

## 7. 备选方案

> 记的是**被否掉的**做法与理由。这一节缺失时，下一个会读的人（和下一个 agent）
> 只会看到做了什么，看不到为什么不是别的做法——然后把它当新方案重新提一遍。

### 7.1 闸门形态

| 否决 | 理由 |
|---|---|
| 独立文件 `specbudget_gate_test.go` + 新前缀 `TestSpecBudgetGate` + Taskfile 第二行前置 | 三样新机制（第二个前缀常量、第二个前缀守护测试、第二行 `-count=1`）逐字重复现有那套。两套机制必然漂移：改 Taskfile 的人不会记得还有第二行，改前缀的人不会想到要同步守护测试。省掉的收益（命名一致）远小于机制重复的代价 |
| 接进 `.github/workflows/ci.yml` 独立 job | 与 `10-06-specs-check-ci-gate` 的 D1 同形：闸门要的是「恒跑、无逃生口」，独立 job 需要人记得加步骤。`task test` 一条机制已覆盖 |
| 做成 `specs --check` 的新子项（改 CLI 退出码） | 扩了 CLI 命令面就多一份要维护的契约，而 CI 侧根本不需要退出码——`speccheck_gate_test.go:83-91` 已证明「闸门测试与 CLI 退出码共用同一入口」就够了 |
| 只写脚本不写测试（如 `task spec-size` 目标） | 同 D1：两套机制必然漂移，单目标则不在 `go test ./...` 内 |

### 7.2 判据

| 否决 | 理由 |
|---|---|
| 绝对字数上限（照抄 DSH 的「CI 拒收超长文档」） | SpecRune 的 spec 是深度 code-spec，每条带 `file:line` 锚点。硬卡字数会逼出「删锚点」这种反向激励——为了让闸门绿而降低规范密度。DSH 的项目没有「每条契约带行号锚点」这个形态，它卡字数没这个问题 |
| 重复段落检测 / `file:line` 锚点跨 spec 重复登记检测 | 有价值，但与本任务病根（截断）无因果关系。混进同一个闸门会让失败信息失焦——修截断的人会收到一堆「顺便发现的重复」提示，然后开始忽略这个闸门 |
| `## 待裁决` 堆积计数 | 阈值无原则、判据主观。`decision-writeback.md:396` 堆了 3 条——但那不是截断，靠人读 |
| 新增独立的 `SpecFileMaxBytes` 常量 | 与运行时预算脱钩的第二个上限，就是下一次漂移的起点。闸门读 `DefaultContextInjectionMaxFileBytes`，默认值改了自动跟着变 |
| 判据二也扫 `archive/` 下的清单 | `readManifest` 只读活跃任务目录，归档清单**不参与注入**。扫它会让 48 条历史记录永久红灯，逼人加豁免——重写历史换来零功能收益 |

### 7.3 拆分

| 否决 | 理由 |
|---|---|
| 改 `max_file_bytes` 默认值去迁就现状文件 | 把截断线往上移 = 掩盖问题。真正的问题是「文件边界与清单选择不匹配」，不是「32KB 太小」 |
| 压紧现有 spec 的文字（删冗余、合并小节）到 32768 以下 | 省事，但砍的可能是锚点和判据。**质量不可量化时，「压缩」是掩盖而非解决**——真到线上是「精简掉了某个约束」 |
| 按主题重组后再拆（造新结构） | 会重排 `§N`、改全部锚点、破坏 101 处引用。现有章节边界（`## 测试纪律`、`## 2. 签名` + `## 4. 命令表`）已经是天然切口，不新造结构 |
| 合并两份超限 spec 成一份大文件（46KB），然后放宽上限 | 直接违反 `max_total_bytes` 131072 的预算模型：一份 46KB 占总预算 35%，且被引用 101 次 |
| `cli-command-surface.md` 只切一刀（移走 §10 结构性测试锁） | 剩 32635 字节，距 32768 **只剩 133 字节余量**——闸门上线时是绿的，下次编辑就又红。这不是「够用」，是「把问题推到下一次改动」。所以按「清单 vs 行为」两条轴切，余量 7422 |
| `## 7. 仓库根定位链` 一起搬去命令清单文件 | 它是行为契约（怎么找仓库根），不是「有哪些命令」。按主题归类比按字数归类重要 |
| 改名 `testing-guidelines.md` → `test-discipline.md` | 本仓是 `*-guidelines.md` 家族（`storage-guidelines` / `logging-guidelines` / `ui-guidelines`），新文件跟着家族走，不发明第三种命名 |

### 7.4 因果分层

| 否决 | 理由 |
|---|---|
| 本任务顺手把存量 spec 里的因果段落压缩掉 | 要逐条判断「这句是事实还是因果」，是高风险重写；且**没有实测证据**证明「下一个会话真的重复提了已否决的方案」。为无证据的收益做不可逆重写，是把猜测当需求 |
| 开放 `decisions/` 接入注入（照抄 DSH 的「notes 要能被下个 agent 读到」） | `injection-chain.md:32` 与 `decision-writeback.md:153-158` 已裁决：投影内容里的 `§N` 属于**当时那一份**编号体系，每次归档生成于另一个时点。接 glob 注入会让一份会漂移的投影以「权威规范」身份进每个会话 |
| 新建 `.agents/notes/` 目录照搬 DSH 的三分 | 同上——「让因果可读」的正确形态是 spec 留指针，不是新增一条注入通道。且 DSH 的 notes 是手写的，SpecRune 的 `decisions/` 是投影，后者防漂移更强 |
| 给 `decisions/` 建 `index.md` 方便查找 | `decision-writeback.md:148` 既有禁令：`IsIndex` 判据是 `Base == "index.md"`，一旦创建就被当成 Guidelines Index 列出并产生虚假 `index-ref` |
| 另建一份 `causal-layering.md` 承载约定 | 一条约定不值得一个新文件，且约定本身是「每份 spec 长什么样」的一部分，落在 `index.md` 现有小节里才是同一类约束 |
| 引入分层 `AGENTS.md`（DSH 每个关键目录一份） | SpecRune 用 `scope/globs` + 清单注入表达「什么时候读哪份」，比按目录约定精确。抄过来是退化 |

### 7.5 流程

| 否决 | 理由 |
|---|---|
| 先搬内容、再改指针 | `speccheck` 中途会报一堆悬空引用，噪声大且难分辨「本来就该报」与「搬漏了」。先改指针让红灯只剩真搬漏的 |
| 不做夹具红灯断言，只测「现状树为绿」 | 只测绿侧的闸门在**判据写反时照样绿**——本仓已有同形实录：`TestJSONPathNeverTouchesStyle`（`index.md:130`）在 `styled=false` 下恒真，删掉被测分支的 `return` 全绿。这是本计划最容易偷懒的一步 |
| 用 `t.Skip` 处理「暂时超限」 | `10-06-specs-check-ci-gate` 的 D2 已定：静默失效就是本任务要消灭的病根。锚点缺失必须 `t.Fatal` |
| 归档 48 条清单条目一并清理 | 改历史记录、零功能收益（`readManifest` 不读归档目录）。防线改为判据二结构性阻止 |

---

## 8. 风险

| 风险 | 缓解 |
|---|---|
| 拆分后 `speccheck` 报悬空引用 | 这是**预期行为**——闸门抓的就是漏改的指针，逐条修 |
| 拆分当天有任务读到搬过家的路径 | 拆分与闸门同批落地；本任务清单里不引用被拆的两个文件（改引用新文件） |
| 闸门对未来 spec 增长过敏 | 这是设计意图。触顶时人必须决定「拆」还是「这条真的需要进清单」——两个都是显式决定 |
| `max_file_bytes` 被改默认值后闸门失配 | 闸门读同一个常量，默认值改了闸门自动跟着变。这是「不新增魔数」的收益 |