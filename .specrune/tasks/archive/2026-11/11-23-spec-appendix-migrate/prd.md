# 本仓 spec 全量搬进附录

## Goal

按 `11-23-spec-appendix-inject` 定下的「`## 附录` 是文件末节」约定，把 `.specrune/spec/` 现有
53 份 / 708KB 逐份改造：纯说明、命令清单、字段表、示例退到文末附录，契约与验收判据留在正文。
不改任何契约语义，只改文档位置。

## Confirmed Facts

- 现状 53 份 Markdown，合计 708,348 字节；最厚 7 份卡在 `max_file_bytes=24576` 边缘
  （`backend/storage-guidelines.md` 24570、`sessions-memory.md` 24567、`injection-runtime.md` 24559、
  `injection-chain.md` 24,571、`scope.md` 24435、`backend/injection-chain-impl.md` 24417、
  `task-lifecycle.md` 24257）——整文件模型已到顶。
- 全仓目前零个 `## 附录` 标题（`grep -rn "^## *附录\|^## *Appendix"` 无命中），约定从零开始。
- 注入只发生在 `context compile`；`--check` 读磁盘原文，附录改不改都不影响校验覆盖。
- 契约块的识别依据：带 `{#anchor}` 的标题及其下的断言句、跨文件 `req:` 坐标、`Wrong vs Correct` 对照。

## Requirements（口径 2026-11-23 用户裁定后收窄）

- 53 份逐份判定，但**只改真有可搬段的文件**：机器初筛后逐节读一遍，按 `design.md` 的 R0–R4
  规则定夺；26 份零可搬段（`backend/disk-format.md`、`backend/cli-command-surface.md` 等）不造附录。
- 判定单位是整节（`##` 含其下 `###`）；锚点被别处 `req:` 引用的节、含断言围栏的节、权威表
  （命令/参数/字段/键名/退出码）、判据句一律留正文——多注入只花字节，切错契约不可恢复。
- 附录内允许引用契约锚点，但不得新增契约（附录是注脚，不是第三个层级）；锚点随节搬走、**不复制**。
- 每批结束立刻验：`specs --check` 零错误、`go test ./...` 绿、该批文件 compile 后块内出现
  `appendix omitted` 且附录正文不出现。
- 逐份记录改造前后的注入字节数，形成对账表（落 `design.md`，不新建文档）。
- 闸门口径如与本约定冲突（量总字节而非注入正文）随本任务一并改成正文口径——否则搬附录会让
  `go test` 变红而注入根本没变。

## Acceptance Criteria

- [x] 53 份全部判定完毕：10 份已搬完（17 节 + 1 段，另有 3 节评审核对后回搬正文），43 份在 `design.md` 的 `## 判定记录` 里给出理由
- [x] 每批 `specs --check` 零错误：53 文件 / 693.1 KB / 10,430 行，零悬空引用、零孤儿
- [x] `go test ./...` 全绿（六包全过）
- [x] 契约零丢失：`{#...}` 标题集合是改造前的超集，契约句一字未改（`git diff` 只含段落搬家，加上评审核对后的
      5 行指针／注释改写：`injection-chain-impl.md` 补 `sessionModes` 定位注释 1 行，`injection-runtime.md` / `scope.md` /
      `task-validate-contract.md` / `workflow-surface-consistency.md` 的死 `§N` 引用改为可追索的 `req:` 引用 4 行）
- [x] 7 份贴顶文件搬完正文字节余量：4,956 / 1,378 / 554 / 1,797 / 598 / 1,149 / 519，全部 ≥500 B
- [x] 全仓注入面下降：53 份正文 708,348 → 696,617 B（−11,731 B；归档后复核更正，原记 694,659 为脚本错误，见 design.md `### 体积对账`）；块体积不作指标（本任务清单只含 1 份被搬文件，
      块的涨跌主要来自 prd/design 自身，见 design.md `### 体积对账`）

## Deliverables

1. `.specrune/spec/**` 的附录改造，按层分批提交（根目录核心 → `backend/` → `guides/` 与其余）
2. 体积对账表：逐文件改造前/后注入字节数，落 `design.md`
3. 闸门口径修正：`core/internal/specrune/speccheck_gate_test.go` 按注入正文判定，夹具补「只有附录超限→绿」

## Out of Scope

- 切分机制本身的改动（归 `11-23-spec-appendix-inject`）
- 契约内容的删减或合并（那是 `11-23-spec-cut-slim` 的口径）
- `specs --check` 规则变更
