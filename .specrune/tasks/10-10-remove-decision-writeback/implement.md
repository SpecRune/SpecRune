# Implement: 移除 decisions 投影机制

> 顺序铁律：**先改规范（含锚点引用），再删代码与文件**。反序会让中途的 `specs --check`
> 因悬空引用报红，掩盖真实进度。

## 有序清单

### 阶段 1 — 规范（先做，保证引用自洽）

1. `requirements/task-workflow.md`：删除 `## 归档时把决策回写进 decisions/ 分区` 整节
   （:328-431，含 6 个子节与 {#decision-writeback} 锚点）；清理 :283 对
   `req:task-workflow#decision-writeback` 的引用；:465「完整来龙去脉见 decisions/」改为只指任务记录。
2. `requirements/consistency.md`：删 :29 的 decisions 豁免句、:59 孤儿检测说明、:78 裁决 5
   对 `req:backend/decision-writeback#layer-inference` 的引用。
3. `requirements/index.md`：改 :6（去掉 decisions），删 :31 / :53 的 decisions 引用。
4. `backend/index.md`：文件清单删 `decision-writeback.md` 行；「因果段落写法」:61 的指针目的地
   去掉 `.specrune/spec/decisions/`，保留会话记录 / 历史任务记录。
5. `backend/disk-format.md`：删与 decisions 骨架重复的段落（§7）。
6. 删除 `backend/decision-writeback.md`。

### 阶段 2 — 代码

7. 删 `core/internal/trellis/decisionrecord.go` 与 `decisionrecord_test.go`。
8. `store.go`：删 `ArchiveTask` 的 `var decisionFiles`(:994)、`prepareDecisionRecord` 调用与
   注释(:997-1011)、落盘块(:1105-1118)；`autoCommitArchive` 去 `extraPaths` 形参(:1209)、
   append(:1230-1232) 与注释(:1206-1208)；更新 :1121 调用点。
9. `speccheck.go`：删 decisions 豁免注释(:190-201)、`skipRefs`(:202)、`if skipRefs`(:208-210)。
10. `workflowtemplates.go`:281 与 `scaffold.go`:569：删「It also writes a decision record …」句。
11. `.specrune/workflow.md`:423：删同句。

### 阶段 3 — 数据与清单

12. 删除 `.specrune/spec/decisions/`（25 份文件）。
13. 核 `.specrune/.template-hashes.json` 是否纳入 workflow.md；需要则同步哈希。

### 阶段 4 — 残留扫描与校验

14. 全仓 grep 残留（应为空，历史 task/archive 除外）：
    `decisions/`、`decisionrecord`、`specDecisionsDir`、`writeDecisionRecord`、
    `prepareDecisionRecord`、`decisionFiles`、`extraPaths`、`writeback-decisions-exempt`、
    `decision-writeback`。
15. 跑下方全部校验命令。

## 校验命令

```bash
cd core && go build ./... && go vet ./... && go test ./...
bin/specrune.exe specs --check          # 退出码 0
bin/specrune.exe context --mode packages # 输出含 "Spec layers: backend, requirements"，无 decisions
bin/specrune.exe packages                # 不再列出 decisions 层
```

**归档行为回归**：跑 `go test ./core/internal/trellis/ -run Archive` 确认归档路径不含
decisions 相关断言；或本地归档一个临时任务，确认 `spec/decisions/` 不新增文件。

## 风险文件 / 回滚点

- `core/internal/trellis/store.go` — 核心归档路径，删钩子时勿碰 `validateBranchMetadata` /
  `completedAt` / `ClearTaskFromSessions` 等无关逻辑。
- `core/internal/trellis/speccheck.go` — 闸门；删豁免后确认未误伤 `proseLayer`(requirements)
  的既有行为。
- `.specrune/spec/backend/index.md` — 清单 + 指针双改，漏一边即 index-orphan 或悬空。
- **回滚**：`git revert <本任务提交>` 可整体恢复（源 design.md 均在归档中）。无需预置保留期。

## 开工前检查

- [ ] 当前分支为任务分支（非 master 直改）。
- [ ] 25 份 decisions 文件的内容确已在对应归档 `design.md` 中（无独有信息）。
- [ ] 确认无其它活跃任务正在改同一批文件（store.go / speccheck.go / index.md）。

## 完成判据

见 `prd.md` 的 Acceptance Criteria 全部打勾，且阶段 4 的残留扫描与校验命令全绿。
