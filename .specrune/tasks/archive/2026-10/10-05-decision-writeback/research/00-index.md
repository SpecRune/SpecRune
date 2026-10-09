# 索引：归档回写决策（兑现 #597）实现落点调研

调研日期：2026-10-05　分支：`feat/decision-writeback`　只读，未改任何代码/规格。

| 文件 | 内容 |
|---|---|
| `01-b-side-start-gate.md` | B 侧：`task start` 零副作用拒绝关口、CLI/trellis 分工、design.md 模板、活跃任务判定 |
| `02-c-side-archive-writeback.md` | C 侧：`ArchiveTask` 插入点、`autoCommitArchive` pathspec 构造、`ArchiveResult`、清单读取 API |
| `03-spec-scan-and-check.md` | `.trellis/spec/` 扫描与 `LoadSpecFile` off-by-one、`specrune specs` 呈现、`path-ref` 判定 |
| `04-doc-excerpts.md` | 文档原文摘录：需求规格 #597 行、disk-format §1、workflow.md Phase 3 三处、§N 编号现状 |

## 摘要：与 PRD「已确认的事实」表不一致的 5 处

PRD 表格里的描述或指针有偏差，实现前需按下列事实校准。

| # | PRD 说法 | 实测 |
|---|---|---|
| 1 | `docs/需求规格.md:356` 是「§8 待办表 #597」 | 行号对，**节号错**。`:356` 属于 `## 7. 上游缺陷的正面修复清单`（`:343`）；`## 8.` 是「风险与未决项」（`:361`）。详见 `04-doc-excerpts.md` |
| 2 | 原指令提到的 `addPaths` 符号「在当前代码中不存在」 | **存在**，是 `autoCommitArchive` 内的局部变量，`core/internal/trellis/store.go:1133`。但它是过滤结果，改不了——真正要动的是 `paths` 初值（`:1120-1127`） |
| 3 | 单仓布局（4 段）下 Package/Layer 全空 | 对 4 段成立，但 `decisions/<name>.md` 是 **5 段**，会得到 `Layer="backend"`、`Package=""`，`decisions` 段被吞掉。详见 `03-spec-scan-and-check.md` |
| 4 | `archive/` 豁免需要新表达 | 已由 `IsWithinTasksDir`（`store.go:250-268`）内建，无需新增判断。详见 `01-b-side-start-gate.md` |
| 5 | `scaffold.go:194` 是「列出 `prd.md / design.md / implement.md` 的清单」 | 是，但它属于**生成 workflow.md 的模板正文**（Go 原始字符串），不是真模板文件。`design.md` 全仓无任何生成代码。详见 `01-b-side-start-gate.md` |

## 未找到

- `trellis.AlternativesHeadings`：`grep -i alternatives` 全仓仅 3 处命中，全部在 `prd.md` 自身（`:45` / `:99` / `:113`）。代码 0 命中，PRD 判断正确。
- `core/internal/trellis/decisionrecord.go`：全盘 0 命中，PRD 判断正确。
- 需求规格中「已兑现」字样：`grep 已兑现 docs/需求规格.md` → 0 命中。既有标记形态是「已消解」「已废弃」「已随 vX 删除」，详见 `04-doc-excerpts.md`。
