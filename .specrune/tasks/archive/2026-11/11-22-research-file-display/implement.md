# 实施计划：DSH 面板调研文件全量可见

## 改动清单

- [x] 1. `plugins/dsh/panel/lib/index.js`：把 `readResearchFiles(dir)` 改为聚合读取三类来源——任务根 `research.md`、任务根 `research-<slug>.md`（大小写不敏感）、任务目录 `research/` 第一层 `.md`；缺失 `research/` 时仍返回根目录文件；按 mtime 从晚到早排序，同名去重（`research/` 优先）；保持 1 MiB 截断与既有字段形状。将函数导出供测试直接调用。
- [x] 2. 新增 `plugins/dsh/panel/test/research-files.test.mjs`：临时目录构造 `research.md`、`research-legacy.md`、`research/topic.md`、`research/UPPER.MD`、`research/nested/deep.md`、`research/notes.txt`、`unrelated.md`，断言只返回前三类且排除子目录/非 `.md`/无关文件；补一个 `research.md` 与 `research/` 并存用例。
- [x] 3. `plugins/dsh/panel/test/hosts.test.mjs`：加一条真装配测试——假 `specrune` CLI 返回临时任务 `path`，`GET /specrune/task` 的 `researchFiles` 同时包含 `research.md`、`research-legacy.md`、`research/topic.md`（必要时只验证路由返回，不依赖真实 CLI）。
- [x] 4. `core/internal/specrune/doctor.go`：在 `doctorTask` 扫描任务根目录，对 `research-<slug>.md` 追加 warning（提示移到 `research/<slug>.md`）；`research.md` 不告警；不要把 warning 升级成 error。
- [x] 5. `core/internal/specrune/doctor_test.go`：新增用例覆盖「活跃任务根 research-legacy.md → warning」「无旧文件 → 零告警」「归档任务 → 不告警」。
- [x] 6. `.specrune/spec/backend/disk-format.md`：在 `directory-layout` 段落补「调研文件可显示性」：`research/<slug>.md` 为唯一标准落点，`research.md` 为单报告兼容，`research-<slug>.md` 为历史旧命名（面板兼容读取、新任务不用），`workspace/`/`docs/` 不读。
- [x] 7. `.specrune/spec/backend/dsh-panel-state.md`：新增「任务详情的调研读取面」小节，写清三类来源、前端标签条件、`research.md` 与 `research/` 并存不遮蔽、子目录/非 `.md` 不读；用 `req:backend/dsh-panel-state#task-research-read` 锚点供代码注释引用。
- [x] 8. 若 `subagents.md` 的 research 车道文字与上述兼容语义冲突，补一句「任务根 research-<slug>.md 为历史兼容，不是新产物形态」；无冲突则跳过，不重复改写。

## 验证命令

```bash
node --test plugins/dsh/panel/test/
go test ./core/internal/specrune -run TestDoctor
specrune specs --check
```

## 风险文件与回滚点

- `plugins/dsh/panel/lib/index.js`：只改 `readResearchFiles`，不碰 `DOC_FILES`/`readTaskDocs`/路由结构；若异常，整段 revert。
- `core/internal/specrune/doctor.go`：只加 warning 分支；不要改 `research/` 既有 error 判定与 archive 豁免。
- 规范改动为说明性文字，不影响 CLI 解析；回滚时删对应段落。

## 开工前检查

- 确认 `specrune task validate` 通过、`implement.jsonl`/`check.jsonl` 各有真实条目且引用的规范文件存在。
- 确认面板测试基线：改动前 `node --test plugins/dsh/panel/test/` 应为绿，避免把既有失败算到本次改动。
- 不部署运行时副本（部署链在任务收尾后按 `.specrune/spec/backend/dsh-panel-state.md#panel-deploy-to-runtime` 执行）。
