# 设计：DSH 面板调研文件全量可见

## 架构与边界

改动落在三层，各管一件事：

1. **面板宿主读取层**（`plugins/dsh/panel/lib/index.js`）：`readResearchFiles(dir)` 是唯一聚合点。它把「任务根 `research.md`、任务根 `research-<slug>.md`、任务 `research/` 第一层 `.md`」合成一份文件清单，前端继续复用现有列表渲染，不改 `client.js`。
2. **CLI 校验层**（`core/internal/specrune/doctor.go`）：只对**活跃任务**的任务根 `research-<slug>.md` 报 warning，提示迁移到 `research/<slug>.md`；`research.md` 是合法的单报告兼容形态，不告警；`archive/` 维持既有豁免。
3. **规范层**（`.specrune/spec/backend/disk-format.md`、`.specrune/spec/backend/dsh-panel-state.md`）：把「规范落点」与「面板实际读取面」写成可查契约，避免后续再次漂移。

不引入新目录、新命令或新缓存。

## 数据流与契约

```text
任务详情 GET /specrune/task
  └─ readTaskDocs(dir)          → docs.research（research.md 的正文，保留既有契约）
  └─ readResearchFiles(dir)     → researchFiles（新的聚合清单）
       ├─ 任务根 research.md
       ├─ 任务根 research-<slug>.md（历史旧命名）
       └─ 任务目录 research/ 第一层 *.md（规范主形态）
  └─ client.js docKeys: docs.research || researchFiles.length > 0 → 「调研」标签
```

`readResearchFiles` 的返回项形状保持不变：

```js
{ name, at, bytes, truncated, content }
```

排序保持现有口径：按文件 mtime 从晚到早；同一任务内按文件名去重（同名时保留 `research/` 目录内的版本，避免 React `key: f.name` 冲突）。

读取上限沿用 `MAX_DOC_BYTES`（1 MiB 字节生切），与 `readTaskDocs` 一致。

## 兼容与迁移

- **规范主形态**：`<task>/research/<slug>.md`（平铺、`.md`、不建子目录）。这是新任务唯一推荐落点。
- **单报告兼容**：`<task>/research.md` 继续可读，但不再是首选；与 `research/` 并存时两者都进清单。
- **历史旧命名兼容**：任务根 `research-<slug>.md` 由面板读取展示；`doctor` 对活跃任务提示迁移，不直接改文件。
- **任务目录外不读**：`.specrune/workspace/`、`docs/` 等没有任务归属的文件不进入面板，避免把非任务产物误挂到任务详情。

## 备选方案

| 备选 | 取舍 |
|---|---|
| A. 只迁移历史文件，不改面板 | 需要改动其他项目/归档档案；今后仍会因 `research-<slug>.md` 复发。否决。 |
| B. 只做面板兼容，不补规范/doctor | 历史文件能显示，但新任务继续产生旧命名，面板读取面与规范长期漂移。否决。 |
| C. 面板兼容 + doctor 提醒 + 规范同步（本方案） | 兼顾存量与增量：存量立刻可见，增量有提醒和文档约束。采用。 |
| D. 把 `research-<slug>.md` 定为新标准 | 与 `research/` 平铺车道的既有规范冲突，且任务根命名更易与普通文档混淆。否决。 |

## 权衡与回滚

- **权衡**：`doctor` 只给 warning 不给 error——旧命名属于展示兼容面，不应让活跃任务因历史命名直接变红；强制迁移由用户决定。
- **回滚**：面板只改 `readResearchFiles` 及其测试；doctor 只加一段 warning；规范只加说明。三处可独立 revert。
- **风险**：根目录匹配正则过宽会误收无关文件；限定 `^research(-[^/]+)?\.md$`（大小写不敏感），只接受 `research.md` 或 `research-<slug>.md`。
- **部署**：面板宿主改动遵循 `req:backend/dsh-panel-state#panel-deploy-to-runtime`；本任务只改开发源，部署命令写入 `record.md` 的 Next Steps。
