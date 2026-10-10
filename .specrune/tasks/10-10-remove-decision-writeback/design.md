# Design: 移除 decisions 投影机制

## 架构与边界

本任务是一次**跨层减法**：删除一条「归档 → 抽取 design.md → 写 spec 树」的写路径，
并清掉它带来的所有特殊照顾。改动面 = 代码 + 规范 + 模板文案 + 数据，四个面必须同批收敛，
否则会留下悬空引用或孤儿闸门红条。

**不引入任何替代机制。** 移除后，「否决了什么」只存在于归档任务的 `design.md` 与
`.specrune/sessions`（mem）——这正是 #597 之前的状态。

### 代码面（core/internal/trellis）

| 文件 | 动作 | 说明 |
|---|---|---|
| `decisionrecord.go` | **删除** | 整个文件（`extractDecision`/`inferLayer`/`decisionsDirFor`/`prepareDecisionRecord`/`writeDecisionRecord`/`decisionRecordBody`/`specDecisionsDir` …） |
| `decisionrecord_test.go` | **删除** | 随实现删除 |
| `store.go` | 改 | 删 `ArchiveTask` 里的 `var decisionFiles []string`(:994)、`prepareDecisionRecord` 调用与整段注释(:997-1011)、落盘块(:1105-1118)；`autoCommitArchive` 去掉 `extraPaths` 形参(:1209) 与其 append(:1230-1232) 及注释(:1206-1208) |
| `speccheck.go` | 改 | 删 `/decisions/` 段级豁免：注释(:190-201)、`skipRefs` 计算(:202)、`if skipRefs { continue }`(:208-210) |
| `workflowtemplates.go` | 改 | 删 :281 的「It also writes a decision record into …」句 |
| `scaffold.go` | 改 | 删 :569 同句（嵌入副本） |

### 规范面（.specrune/spec）

| 文件 | 动作 |
|---|---|
| `backend/decision-writeback.md` | **删除**（同步 `backend/index.md` 文件清单，否则 index-orphan 报红） |
| `backend/index.md` | 文件清单删 decision-writeback 行；「因果段落写法」(:61) 指针目的地去掉 `.specrune/spec/decisions/`，保留会话记录 / 历史任务记录 |
| `backend/disk-format.md` | 删 §7 里与 decisions 骨架重复的段落 |
| `requirements/task-workflow.md` | 删 §decision-writeback(:328-431)；清理 :283 等对它的引用 |
| `requirements/consistency.md` | 删 :29 豁免句、:59 孤儿检测里 decisions 的说明、:78 裁决 5 对 `req:backend/decision-writeback#layer-inference` 的引用 |
| `requirements/index.md` | :6「来龙去脉在 decisions/ 与任务执行记录里」改为只指任务执行记录；删 :31/:53 对 decisions 的引用 |

### 模板/文档面

| 文件 | 动作 |
|---|---|
| `.specrune/workflow.md` | 删 :423 决策回写段 |
| `.specrune/.template-hashes.json` | 若 workflow.md 属受管模板则同步哈希（需核） |

### 数据面

- 删除 `.specrune/spec/decisions/`（25 份文件）。

## 数据流与契约

删除后的归档路径：`validateBranchMetadata` → 状态写入 → 子任务解链 → `ClearTaskFromSessions`
→ `mkdirAll` → `moveDir` → `autoCommitArchive`。**不再有**「抽取」与「落盘」两段，也没有
指向未归档任务的孤儿记录问题——因为不再产生这类文件。

`autoCommitArchive(taskName, repoRoot, modifiedChildren, cfg)`：去掉 `extraPaths`。
pathspec 回退为「源 + 归档目的地 + modifiedChildren + archiveDestRel」，覆盖本仓归档的全部
真实产物。

## 兼容与迁移

- **本仓**：删除 25 份文件即可。
- **其它仓库**：不做自动迁移。`.specrune/spec/` 是用户资产（`manifestprune.ProtectedPaths`），
  工具不删用户内容；旧安装残留的 decisions 文件由使用者自行清理。移除豁免后，那些文件若
  仍有悬空引用，`specs --check` 会报红——这是「诚实优先于方便」的有意取舍（本仓目标场景是
  自己 / 小团队，可容忍）。
- **磁盘格式契约**：`disk-format.md`/`CLI` 相关描述需与删除后的形态一致，避免"规范说的东西
  不存在了"。

## 备选方案

| 决策 | 选定 | 否决项与代价 |
|---|---|---|
| 全删 vs 只修 leak | 全删 | 只修 leak：省一次跨层改动，但 spec 树仍留一个不进清单、不吃闸门、还漏成层的分区，与本仓「spec 树 = 契约 + 指南」定位冲突 |
| 留墓碑 vs 彻底抹除 | 彻底抹除 | 留墓碑：合本仓退役标注惯例、能防「被否方向重提」，但会留残迹，与「revert 到 #597 之前」不一致 |
| 迁移其它仓库 vs 不迁移 | 不迁移 | 自动迁移：违反 spec 是用户资产；代价是旧安装可能残留冗余文件 |

## 回滚

改动**可逆**：`git revert` 本任务提交即可恢复机制（25 份文件在提交历史里，`archive` 里的
`design.md` 源也都在）。故不设保留期，直接删。

## 风险点

- **悬空引用**：`requirements/*.md` 与 `backend/index.md` 里有对 `decisions/` 与
  `req:backend/decision-writeback#*` 的活引用，漏清即 `specs --check` 红。
- **孤儿清单**：删 `decision-writeback.md` 必须同步 `backend/index.md` 清单。
- **文案重复**：`workflow.md` 与两处 Go 嵌入副本（`workflowtemplates.go`/`scaffold.go`）
  是同一句话的多份拷贝，漏一处即漂移。
- **删除顺序**：先改规范（含锚点引用）再删文件，避免中途 `specs --check` 因悬空而红。
