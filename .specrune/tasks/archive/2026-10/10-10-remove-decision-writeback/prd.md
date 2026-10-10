# 移除 decisions 投影机制（revert #597）

## Goal

归档不再把 `design.md` 的「决策 / 备选方案」抽取并写进 `.specrune/spec/decisions/`。
把 2026-10-05 引入的「决策留痕」投影机制整体移除，回到 #597 之前的行为——spec 树只承载
权威契约与指南，不承载任务决策的投影副本。

## Confirmed Facts

- **引入时间**：2026-10-05（任务 `10-05-decision-writeback`，兑现上游 #597）。
- **落点**：`.specrune/spec/decisions/`，设计为「跨层分区」，与 `guides/` 同级，不带层段。
- **现有产物**：25 份决策文件（2026-10-05 ~ 2026-10-10）。
- **实现面**：
  - `core/internal/trellis/decisionrecord.go`（约 230 行）+ `decisionrecord_test.go`
  - `core/internal/trellis/store.go` 的 `ArchiveTask` 钩子：`prepareDecisionRecord` /
    `writeDecisionRecord` / `autoCommitArchive` 的 `extraPaths` 参数
  - `core/internal/trellis/speccheck.go` 对路径含 `/decisions/` 的段级豁免（path-ref +
    anchor-ref）
- **实测收益**：约 `11 分钟/周`（重提率 ~0.4 次/天 × 单次 ~10 分钟 × 有效捕获率 ~40%）；
  仅建造就约 4 个月回本。内容与 `archive/<YYYY-MM>/design.md`（源）及 `.specrune/sessions`
  部分重复。
- **当前集成缺陷**：`ScanSpecLayers` 只排除 `guides`，未排除 `decisions`，导致
  `specrune context --mode packages` 输出 `Spec layers: backend, decisions, requirements`
  ——decisions 被当成一个「规范层」泄漏（本会话上下文可复现）。
- **指针目标**：2026-10-07 决策（`10-07-spec-size-gate-and-causal-layering`）要求 spec 正文
  把「为什么这么定」压成一句指针，指向「不注入层」——`decisions/` 是其候选目标之一
  （`backend/index.md:61`），另两个目标是会话记录、历史任务记录。
- **仓库惯例**：本仓对退役机制习惯在 spec 里留带日期的墓碑（`~~…~~ **已废弃**`），见
  `requirements/scope.md` 多处。

## Requirements

- **R1 停止产出**：`task archive` 不再抽取/写入决策；归档后 `spec/decisions/` 不新增文件。
- **R2 删代码**：删 `decisionrecord.go` + 其测试；摘除 `store.go` 的抽取与落盘钩子、
  `autoCommitArchive` 的 `extraPaths` 参数。
- **R3 删豁免**：移除 `speccheck.go` 的 `/decisions/` 段级豁免（path-ref + anchor-ref）。
- **R4 删数据**：删 `.specrune/spec/decisions/`（25 份文件）。
- **R5 改规范**：删 `backend/decision-writeback.md`（同步 `backend/index.md` 文件清单，否则
  index-orphan 报红）；删 `requirements/task-workflow.md` §decision-writeback；
  `consistency.md` 移除豁免句与对 `backend/decision-writeback#*` 的引用；
  清理 `requirements/index.md`、`backend/index.md`、`backend/disk-format.md` 的相关句。
- **R6 改模板/文档**：`workflow.md`、`trellis/workflowtemplates.go`、`trellis/scaffold.go`
  里「writes a decision record into …」那一段；更新 `.template-hashes.json`。
- **R7 修指针目标**：`backend/index.md` 的「因果指针」目的地列表去掉 `.specrune/spec/decisions/`，
  保留会话记录、历史任务记录。
- **R8 去测试耦合**：`speccheck_gate_test.go` 等不再断言 decisions 相关契约。

## Acceptance Criteria

- [ ] `specrune task archive <task>` 归档后，`.specrune/spec/decisions/` 不出现新文件。
- [ ] `.specrune/spec/decisions/` 目录不存在。
- [ ] `specrune context --mode packages` 输出 `Spec layers: backend, requirements`（不含
      decisions）。
- [ ] `specrune specs` 列表与 `specrune specs --check` 通过，无孤儿/悬空引用。
- [ ] `cd core && go test ./...` 全绿。
- [ ] 代码中不再有 `decisionrecord`/`writeDecisionRecord`/`specDecisionsDir` 等符号；
      `speccheck` 不再有 `/decisions/` 豁免分支。
- [ ] 规范/模板/文档中无指向 `.specrune/spec/decisions/` 的活引用（历史任务记录与
      归档 design.md 除外）。

## Out of Scope

- 不新建替代「为什么」的机制：不引入 DSH 式 `.agents/notes/`，不新增注入通道。
- 不做**其它仓库**的迁移清理（`.specrune/spec/` 是用户资产，工具不自动删用户内容；
  其它仓库若已有 decisions 文件，由使用者自行处理）。
- 不动 `ops.go` 的 `AlternativesHeadings` / `scanMarkdownSections`（design.md 别名机制在用，
  与 decisions 无关）。
- 不引入「before-dev 检索 decisions」这类新检索步骤（收益不可测，另案决定）。

## Key Decisions

| # | 决策 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 移除程度 | **全删，revert #597** | 保留机制只修 leak：省一次跨层改动，但 wart 本身留下，与本仓「spec 树只装契约与指南」的定位冲突 |
| 2 | 是否留墓碑 | **彻底抹除，不留残迹** | 留一行带日期墓碑（合本仓退役标注惯例、直接防「被否方向重提」）：会留残迹，与「revert 到 #597 之前」不一致 |
| 3 | 其它仓库的 decisions 文件 | **不迁移** | 工具自动删用户内容：违反 `.specrune/spec/` 是用户资产的定位；代价是旧安装可能残留冗余文件，由使用者自清 |

## Open Questions

（无。）
