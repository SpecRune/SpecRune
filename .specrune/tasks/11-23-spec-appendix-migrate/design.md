# 本仓 spec 搬进附录 — 设计

## 范围裁决（2026-11-23，用户裁定）

调研（`research/appendix-taxonomy.md`）实测：全仓「可搬的纯说明」只有 **6.6%**（46.7 KB / 27 份），
26 份可搬 0 B；本任务自身 5 份清单只减 **1.7%**。prd 原验收项「注入字节下降 ≥30%」**任何口径都到不了**
（把 108 KB「说明味标题」全搬的天花板是 15.3%）。

原因不是规则太保守，而是这批 spec 的体量本来就是契约：296 个 `##` 节里只有 16 个标题不带锚点，
`backend/disk-format.md` / `backend/injection-chain-impl.md` 这类文件 0 个入边锚点、整份都是判据。

用户裁定：**缩到真有可搬段的文件，改验收口径**（放弃「≥30%」这个假设，也放弃把字段表/投影表搬出去
的扩大方案）。真实收益改为两件事：

1. **余量**：7 份厚文件现在贴着 `max_file_bytes=24576`（余 5–18 B）。搬完要拿到 ≥500 B 的余量，
   让下次给这些文件加一行不必再删旧句（`injection-chain.md` 已经因为这个坑删过一行退役叙述）。
2. **注入面**：全仓 spec 正文（注入面）合计下降，按实测可搬量给目标，而不是拍一个百分比。

## 分类规则（判定单位＝整节）

判定单位是 `##` 节（含其下所有 `###` 子节），不是句子、不是段落。理由：附录必须是文件最后一个 `##`，
混排搬运会同时改动阅读顺序与标题层级，违反「只允许段落搬家」的 diff 约束。

按顺序执行，任一步命中就停（**不对称是有意的**：多注入只花字节，切错契约不可恢复——与
`core/internal/specrune/appendix.go:25-27` 同一条判据）：

```
R0  这是 index.md（根或任何层）?                        → 不加附录，结束
R1  本节（含子节）内有锚点被别处 req: 引用?              → 整节留正文
R2  本节含任一「不可分离物」?                            → 整节留正文
      a) ```assert 围栏
      b) 权威表：命令/参数/字段/键名/退出码/环境变量。代码改了它不会自己过期
      c) 规则句：必须 / 不得 / 禁止 / 一律 / 只有…才 / 当…时 / 判据 / 允不允许
      d) 唯一表述的示例（正文里没有同义规则句）
R3  本节只是来历、权衡、实测数字、体积统计、演示、投影表?  → 搬附录
R4  说不清                                              → 留正文
```

**R2b / R2c 的实测教训**：自动启发式在这两格上大面积误判——`帧协议`、`校验与错误矩阵`、
`降级矩阵`、`哨兵错误`、`UTF-8 有损解码`、`历史沉积预算` 都会被「标题里没有判据词」骗过，
它们全是别人照着写代码的依据。因此**判定必须逐节读**，`plan.py` 的机器判定只用来排序候选，
不能当结论。

### 边界逐条裁决

| 情形 | 处置 | 依据 |
|---|---|---|
| 带 `{#anchor}` 的标题 | 锚点随节一起搬，**不复制**；别处 `req:` 仍能解析 | `specs --check` 读全文（`speccheck.go:520-545`），`fileHasAnchor` 不看位置 |
| 锚点被引用的节 | 留正文 | 搬进附录＝它还在被引用、却不再注入，是「合法且静默失效」的唯一通道 |
| 命令清单 / 参数表 | 当权威表，留正文 | 本仓其实没有「整份都是表」的文件：`guides/cli-command-inventory.md` 8.3 KB 全是判据 |
| 字段表 / JSON schema | 留正文 | `backend/disk-format.md` 的 `task.json` 键集是写盘依据 |
| 断言围栏 ```` ```assert ```` | 留正文 | 搬走会静默失效（`req` 仍查、注入没有） |
| `Wrong vs Correct` 对照 | 多数留 | 它常是某条判据的唯一表述 |
| 退役块 `~~…~~ **已改写**` | 可搬，但需先拆开混合节 | 退役正文满 `index.md:24` 的口径本就该删，搬只是过渡 |
| 历史 / 来历 / 权衡 / 实测 | 搬 | 这是 R3 的本体 |
| `index.md` | 不加附录 | 它是索引与容器规则，本身就是导航层 |

### 搬动的机械要求（缺一条就返工）

1. 只有一个 `## 附录`，位置在文件最末；其后不得再有围栏外的 `#` / `##`。
2. 层级重编：**被搬动的最外层节一律压到 `###`**，其内部子节保持相对关系（原 `## X` + 原 `### Y`
   → 附录里的 `### X` + `#### Y`；只搬 `### Y` → 附录里的 `### Y`，不加级）。附录内不得出现
   `#` / `##`：`splitAppendix` 的终止判据是 `level <= 2`，出现即视为「附录不在末尾」，整份不切。
   `{#slug}` 锚点字符串原样保留在标题上，**不得复制**（重复锚点是 `anchor-duplicate` 真错误）。
3. 附录正文逐字保留，只在附录开头加一行指针：`> 本节为史实与实测记录；判据见正文 §X`。
4. 搬完立刻验：`specs --check` 零错误零新增警告、`go test ./...` 绿、`context compile` 块内出现
   `appendix omitted` 且附录正文不出现。
5. `git diff` 只允许段落搬家与新增标题：`{#slug}` 集合必须是改造前的**超集**，契约句一字不改。

## 候选清单（机器排序，执行时逐节复核）

口径：只列启发式认为有可搬段的文件。数字是上限，不是承诺——R2 会把其中一部分收回去。

| 文件 | 现状 B | 启发式可搬 B | 备注 |
|---|---|---|---|
| `sessions-memory.md` | 24567 | 10265 | 余量 9 B；`#session-record-authoritative` 有入边，需逐节拆 |
| `injection-runtime.md` | 24559 | 2938 | 6 节全部有入边锚点，实际可搬量可能远低于此 |
| `backend/ipc-protocol.md` | 21053 | 2188 | `帧协议`／`校验与错误矩阵` 是 R2 误判，应留 |
| `backend/memory-guidelines.md` | 20090 | 1895 | 同上（`校验与错误矩阵`） |
| `backend/ui-guidelines.md` | 10207 | 1856 | `降级矩阵` 是 R2 误判 |
| `backend/jscompat-primitives.md` | 16851 | 1776 | `UTF-8 有损解码` 是 R2 误判 |
| `engineering.md` | 14580 | 1451 | `风险与未决项` 可搬 |
| `spec-health.md` | 2608 | 1397 | `retired-budget` 被别处引用，必须留 |
| `upgrade-contract.md` | 8537 | 1104 | `背景与裁决` 可搬 |
| `backend/error-handling.md` | 9432 | 1043 | `哨兵错误` 是 R2 误判 |
| `workflow-surface-consistency.md` | 11537 | 942 | `裁决记录` 可搬 |
| `guides/cli-command-inventory.md` | 8290 | 903 | 整份是判据，估计可搬 0 |
| `backend/storage-guidelines.md` | 24570 | 848 | 余量 6 B；`已退役：平台装配判定的双依据` 可搬 |
| `backend/logging-guidelines.md` | 4617 | 804 | 逐节读后再定 |
| `backend/sqlite-reader.md` | 2597 | 765 | 同上 |
| `phase2-review.md` | 6380 | 619 | 同上 |
| `backend/injection-chain-impl.md` | 24417 | 586 | 余量 159 B；0 个入边锚点 |
| `architecture.md` | 21173 | 0（收窄后） | 唯一无锚点节 `系统架构` 是架构契约正文，留 |

其余 35 份按规则判为 0 可搬（26 份零可搬段 + 9 份 <500 B 不值单独动），在 `## 判定记录`
里逐份给理由，满足 prd 的「53 份全部判定完毕」。

## 分批（每批一个提交）

| 批次 | 文件 | 目的 |
|---|---|---|
| 1 | 7 份贴顶文件：`sessions-memory` / `injection-runtime` / `backend/storage-guidelines` / `backend/injection-chain-impl` / `injection-chain` / `scope` / `task-lifecycle` | 换余量，不追百分比 |
| 2 | 其余候选（约 10 份中量文件） | 收注入面 |
| 3 | 全仓判定记录 + 体积对账表 | 结项证据 |

批次 1 的验收是「每份搬完余量 ≥500 B」；搬不到 500 B 的文件诚实记录为「无足够可搬段」，
不为凑数把判据搬走。

## 体积对账（基线，改造前实测）

| 口径 | 字节 | 采集方式 |
|---|---|---|
| 全仓 spec 文件合计 | 708,348 | `du -b .specrune/spec/**/*.md` |
| `context compile --role implement --task 11-23-spec-appendix-migrate` | 29,717 字符 / 50,886 B | 本分支首次编译（快照 `20261123T062433Z-f63121`） |
| `context compile --role check` 同任务 | 13,412 字符 / 24,890 B | 同上 |

改造后按同一命令复测，逐文件增量落本表。

## 判定记录

判定在批次 2 之后一次收口。口径是「能否说清这一节不是判据」——说不清就留（R4）。

### 已搬（10 份，20 节）

批次 1（贴顶 7 份，换余量）与批次 2（3 份，收注入面）的明细见上两节表格。

### 已判定不搬（43 份）

按理由分组，逐份对应。所有数字是改造前正文字节。

**A. 全部 `##` 节都有入边锚点（搬走等于让引用静默失效，R1）**

`architecture.md`（4 节 21,173）、`breadcrumb-routing.md`（10,295）、`breadcrumb-task-placeholder.md`（5,928）、
`consistency.md`（19,415）、`engineering.md`（7 节 14,580）、`mem-search-scoring.md`（3,126）、
`naming-review.md`（2,359）、`runtime-artifact-example.md`（5,078）、`spec-assertion.md`（10,236）、
`spec-health.md`（2,608）、`subagents.md`（15,546）、`task-decomposition.md`（10,645）、
`task-set-status-pathway.md`（8,128）、`task-workflow.md`（21,667）、`write-time-conflict.md`（4,761）、
`backend/sqlite-reader.md`（2,597）。

**B. 零入边节全是权威表 / 必测项 / 规则句（R2b、R2c）**

| 文件 | 最大的零入边节 | 为什么留 |
|---|---|---|
| `backend/cli-command-surface.md` | `结构性测试锁` 3,304 | 测试名即判据，「哪个测试锁哪条」是改代码时的路标 |
| `backend/agent-plugin-contract.md` | `命令面` 5,297 | 命令与字段表，协议兼容的判据面 |
| `backend/directory-structure.md` | `技能落点与受管边界` 3,071 | 受管面边界，不在别处重复 |
| `backend/disk-format.md` | `读取方登记（无闸门）` 1,283 | 写盘依据的补充 |
| `backend/dsh-panel-state.md` | `面板修复必须部署到运行时副本才生效` 2,898 | 标题本身就是规则句 |
| `backend/error-handling.md` | `本仓库犯过的错（防重犯）` 1,456 | 每条教训都带一条通用判据（「凡是按路径寻址的本地资源都要预置长度断言」），删掉就是把判据藏起来 |
| `backend/ipc-protocol.md` | `微缓存与熔断数字在 TS 侧` 3,768 | 两侧数字权威表 + 一处口径冲突的裁决 |
| `backend/jscompat-primitives.md` | `仓内重复实现清单` 2,784 | 有入边（`core/internal/ui/feedback.go:97` 点名引用），且是「谁转发谁」的唯一清单 |
| `backend/logging-guidelines.md` | `什么必须记` 1,202 | 判据句 |
| `backend/memory-guidelines.md` | `必测项与断言点` 4,178 | 有入边即判据 |
| `backend/npm-distribution.md` | `平台映射` 1,874 | 包名与平台对应，发布判据 |
| `backend/package-symmetry.md` | `Wrong vs Correct` 691 | 对照是某条判据的唯一表述 |
| `backend/platform-registry.md` | `` `platforms` 命令`` 461 | 命令契约 |
| `backend/quality-guidelines.md` | `分支纪律：禁止直接在 master 上提交` 4,607 | 规则句 |
| `backend/testing-guidelines.md` | `夹具与落盘形态` 3,315 | 夹具判据 |
| `backend/ui-guidelines.md` | `反例对照：huh MultiSelect` 1,286 | 代码对照 + 三条纪律 |
| `backend/workflow-templates.md` | `` `ValidateWorkflow` `` 2,185 | 契约 |
| `backend/memory-hosts-jsonl.md` / `backend/memory-hosts-sqlite.md` | `范围与触发` 705 / 939 | 触发判据 |
| `cli-commands.md` | `技能安装模式与 skills 子命令` 5,049 | 命令面契约 |
| `cli-contract.md` | `技能安装、scope 与禁用契约` 2,914 | 契约 |
| `codex-host.md` | `输入、执行与输出等待边界` 987 | 契约 |
| `phase2-review.md` | `已知边界` 619 | 边界就是判据（「没有硬闸门」是刻意的设计事实） |
| `guides/cli-command-inventory.md` | `` `--help` 覆盖面`` 3,202 | 见下「特别说明」 |
| `guides/skill-docs-package.md` | `3. 契约` 3,503 | 契约 |

**C. 体积太小，单独开附录不划算（<500 B 且无可搬节）**

`guides/index.md`（1,592）、`index.md`（13,171，R0 明确不加附录）。

**D. docstring 型小节：搬走会让正文失去动机说明，收益 <700 B**

`backend/ipc-protocol.md#why-code-spec`（658）、`backend/jscompat-primitives.md#why-code-spec`（709）、
`backend/memory-guidelines.md#why-code-spec`（581）、`backend/ui-guidelines.md#why-code-spec`（448）。
这四节确实零入边、确实是「为什么这样设计」，但它们是文件开头的阅读入口：读者不知道「帧协议为什么要
分两侧写数字」就不会照着实现。搬进附录后正文只剩契约而不说为什么守它，得不偿失。

**E. 曾列为候选但复核后否决**

| 文件:节 | 字节 | 否决理由 |
|---|---|---|
| `backend/logging-guidelines.md#web-retired` | 318 | <500 B，且它明确「已迁至 fork 侧」，是唯一的去向记录 |
| `backend/ipc-protocol.md#retirement-notes` | 825 | 退役物清单，但末尾「留下的纪律」是判据：不写清楚，下一个人会照着留档把注册表重建回来 |

**特别说明 · `guides/cli-command-inventory.md`**

调研以为它有 8.3 KB 的命令清单可搬，实测**整份都是判据**：`--help 覆盖面` 是「哪个测试锁哪条覆盖面」的表，
`根帮助`（2,433，13 处入边）是以 `rootHelpText` 为唯一输入的渲染契约。零个 `##` 节是命令清单。

## 实施记录

### 口径变化：闸门按「注入正文」判定

批次 1 落地后 `go test ./...` 两处红：`TestSpecCheckGateSpecFilesFitMaxFileBytes` 与
`TestSpecCheckGateActiveManifestsFitBudget` 报 24,664 / 24,671 / 24,676 B 超 `max_file_bytes`。

根因是判据口径与实现不一致：两个闸门量**文件总字节**，而 `materializeFile` 先 `splitAppendix`
再 `TruncateUTF8(body, cap)`——附录本来就不占这个预算。不改闸门的话，搬附录会让闸门变红而注入
根本没变，等于用一道错的门禁止这次改造。

改法（`core/internal/specrune/speccheck_gate_test.go`）：新增 `injectedBodyBytes`，内部直接调
`splitAppendix`，判据与实现同源；`specOversizeOffenders` 抽成函数供夹具直测；夹具补三个子用例
（正文超限→红、只有附录超限→绿、正文恰好卡线→绿）。清单闸门同步改判据，并在「文件超上限但正文在限内」
时走 `t.Logf` 留痕——否则「文件 30KB 闸门却绿」看起来像闸门坏了。

### 工具的两处修正

- `move.py` 的「已有附录」判定曾写成 `t == "## 附录"`，而 `heading()` 已剥掉 `#` 前缀，该守卫
  永不触发，导致对已改造文件二次运行时把新附录当成普通节切走。改为按标题文本
  `t.strip().lower() in ("附录", "appendix")` 判定。
- `verify()` 的「正文没有变小」曾比**总字节**，中文附录头会把总量推高从而误报；改为比
  `after.split("\n## 附录\n", 1)[0]`。

### 体积对账（按注入正文计，附录不计）

| 文件 | 改造前 | 改造后 | 增减 | 余量（24,576 − 正文） |
|---|---|---|---|---|
| `task-lifecycle.md` | 24,257 | 19,619 | −4,638 | 4,957 |
| `backend/injection-chain-impl.md` | 24,417 | 20,933 | −3,484 | 3,643 |
| `backend/storage-guidelines.md` | 24,570 | 22,780 | −1,790 | 1,796 |
| `sessions-memory.md` | 24,567 | 22,778 | −1,789 | 1,798 |
| `task-validate-contract.md` | 6,351 | 4,955 | −1,396 | 19,621 |
| `injection-chain.md` | 24,571 | 23,349 | −1,222 | 1,227 |
| `upgrade-contract.md` | 8,537 | 7,433 | −1,104 | 17,143 |
| `scope.md` | 24,435 | 23,426 | −1,009 | 1,150 |
| `workflow-surface-consistency.md` | 11,537 | 10,595 | −942 | 13,981 |
| `injection-runtime.md` | 24,559 | 24,015 | −544 | 561 |
| **53 份合计** | **708,348** | **690,430** | **−17,918（−2.5%）** | — |

贴顶 7 份的正文余量：4,957 / 3,643 / 1,796 / 1,798 / 1,227 / 1,150 / 561——**全部 ≥500 B**，满足 prd 的 AC4。

`context compile` 同任务同清单对比（旧 spec 用 `git stash` 暂存后跑，新 spec 跑同一命令）：

| 角色 | 改造前 | 改造后 | 增减 |
|---|---|---|---|
| `--role implement` | 59,674 B | 58,572 B | −1,102 B |
| `--role check` | 33,678 B | 33,678 B | 0 |

增幅小于正文降幅是预期的：本任务清单只有 5 份文件有附录被切（`injection-chain.md` /
`sessions-memory.md` / `backend/injection-chain-impl.md` 等），其余 48 份的正文不减；
`check` 清单的 5 份恰好一份都没搬。**要更大降幅只能砍契约，那不在本任务口径内。**

### 验证

- `specs --check`：53 文件 / 692.8 KB / 10,430 行，零悬空引用、零孤儿（`--check` 读磁盘原文，附录照查）。
- `go test ./...`（工作树构建的二进制同会话内）：cli / ipc / jscompat / mem / specrune / ui 全绿。
- `context compile --role implement` 块内出现 3 条 `[SpecRune: appendix omitted (lines …)]`，附录正文一句都没进块。

