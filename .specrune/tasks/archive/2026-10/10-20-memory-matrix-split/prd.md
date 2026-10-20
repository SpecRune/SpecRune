# 拆分 memory-guidelines：宿主矩阵按格式落两份新文件

## Goal

memory-guidelines.md 28488 B 距 32768 B 静默截断上限仅 4 KB 余量。按上一轮记录的成法（再涨按宿主拆矩阵，不挑单节搬运）把八宿主矩阵沿宿主边界拆出：JSONL 五宿主连同其解析契约落 memory-hosts-jsonl.md，SQLite 三宿主落 memory-hosts-sqlite.md；母文件保留跨宿主内容（抽象、不对称性、加宿主流程、命中排序、校验矩阵、parity 方法论），并消掉与 sqlite-reader.md 重复的两条 DSN 反例。目标：母文件 < 18 KB，两份新文件有完整范围与指针，specs --check 零真错误。

## Confirmed Facts

- 拆分纪律（req:backend/index#codespec-shape）：能独立成题的小节整体搬进新文件，**判据与语义一字未改**，原位置留 `req:<新文件>#<slug>` 指针，index.md 登记新文件，全仓更新指向被搬 slug 的引用。
- 全仓指向 memory-guidelines 各 slug 的在役引用只有 4 处：storage-guidelines.md:96 与 sqlite-reader.md:4 指向 `#sqlite-reader`（正文权威位，本轮不动）；其余两处（`#adding-a-host`、`#source-kinds-order`）在 memory-guidelines.md 自身内部。core/ 的 Go 注释零引用（rg 已核）。
- `#jsonl-parsing`、`#validation-error-matrix`、`#examples`、`#test-assertions` 无任何外部 `req:` 指向，可整体迁移或拆行而不破坏引用。
- memory-guidelines.md `#examples` 里的两条 DSN 反例（immutable=1、hash#tag）与 sqlite-reader.md `#examples` **逐字重复**——正是 10-20 拆分教训里「先复制后忘删」的残留。
- 母文件 `#signatures` 里 jsonl.go 与 sqlite.go 两个签名块随各自主题迁移：jsonl.go → memory-hosts-jsonl.md；sqlite.go → sqlite-reader.md（该文件目前没有签名节，正好补齐）。
- 八宿主详表（`#adapter-matrix` 的 8 行大表）约占 7.5 KB，是母文件体积的主体。

## Requirements

- R1 整体迁入 memory-hosts-jsonl.md（判据一字未改）：五个 JSONL 宿主详表行（Claude/Codex/DSH/Grok/Pi）、`#jsonl-parsing` 整节（含包头两条性质、一句话契约、三个读取器、时间戳三来源、区间过滤两原语）、jsonl.go 签名块、必测表中 JSONL 侧行（jsonl_test.go / jsonwire_test.go / TestInRange）、`#examples` 的 inRange 基例。
- R2 整体迁入 memory-hosts-sqlite.md（判据一字未改）：三个 SQLite 宿主详表行（Devin/OpenCode/ZCode）。
- R3 sqlite.go 签名块迁入 sqlite-reader.md，作为其 `## 签名` 节（该文件唯一新增结构，正文其余不动）。
- R4 母文件保留跨宿主内容：why-code-spec、scope-and-triggers、跨宿主签名（platforms.go / mem.go / filter.go）、`#adapter-matrix` 改为宿主一览紧凑表（每宿主一行：宿主 | 格式 | 详表指针）+ 三条不对称性 + source-kinds-order + TurnsAndEvents + 函数字段结构体 + 命中统计、adding-a-host、校验与错误矩阵**全表**、加宿主正例、必测项中跨宿主行（家目录隔离 / collectAdapter / parity 三件套）与 golden 方法论、warning-vs-silent。
- R5 `#jsonl-parsing` 原位置留一行 `req:backend/memory-hosts-jsonl#jsonl-parsing` 指针；五宿主行迁走后 `#adapter-matrix` 的 scope-and-triggers 指向改到两份新文件。
- R6 消重：母文件 `#examples` 删除两条与 sqlite-reader.md 逐字重复的 DSN 反例，留一行指针。
- R7 index.md：文件清单登记两份新文件、改写 memory-guidelines.md 与 sqlite-reader.md 的覆盖描述、「按主题查」行补宿主详表指向。
- R8 两份新文件头部有范围引言与指回母文件（跨宿主总览）的指针；sqlite-reader.md（打开/快照）指针仅 memory-hosts-sqlite.md 需要——JSONL 文件混入读取器指针属混题（见 design.md），不补。

## Acceptance Criteria

- [x] memory-guidelines.md < 19 KB → 实测 **19169 B**（< 19456 ✓，距 30720 B 余量线 11.5 KB）
- [x] memory-hosts-jsonl.md（8723 B）、memory-hosts-sqlite.md（4146 B）存在，各有范围引言 + 指针，index.md 已登记（orphan 检测同证）
- [x] `#jsonl-parsing` 锚点在 .specrune/spec/ 内恰一次（memory-hosts-jsonl.md:35），母文件 L132 原位留指针
- [x] 母文件 `#examples` 不再含 DSN 反例正文；与 sqlite-reader.md 无逐字重复块（check 逐段核过）
- [x] 迁移内容判据一字未改——超出「抽 3 处」口径：check 用 `git diff --no-index` 对七段全部字节级比对 PASS，母文件 7 个 hunk 零夹带，18 个已迁标识符零残留
- [x] `specrune specs --check` 真错误 0（30 条均为 path-example 文档示例，EXIT=0）
- [x] core 体量闸门 `TestSpecCheckGateSpecFilesFitMaxFileBytes` 通过（2 passed in 12 packages）

## 裁决：Goal 的「< 18 KB」粗估让位于 AC 的 < 19456 B

母文件终值 19169 B：满足验收线（< 19456 B、留 11.5 KB 余量），差 Goal 规划期粗估 18432 B 约 737 B。
差额来自母文件合法保留的跨宿主内容（校验矩阵全表、golden 方法论按 R4 留驻），不再为凑整数删内容——
留余量的目的是防触顶静默截断，AC 的口径已覆盖该目的。

## Out of Scope

- 不改 core/ 的 Go 代码（core/ 无指向被搬 slug 的注释，已核）。
- 不动 `#sqlite-reader` 正文权威位（上一轮三轮返工的定形，不再折腾）。
- 校验与错误矩阵保持全表在母文件，不按宿主拆行——排查需要单一看板。
- 不新增闸门，不改 specs 厚度信号。

## Open Questions

- 无。拆法裁决见 design.md。
