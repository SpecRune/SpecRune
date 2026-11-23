# DSH 面板调研文件全量可见：统一 research 落点并兼容旧命名

## Goal

让 DSH 面板任务详情的「调研」维度不再受文件放置形态影响：任务内所有调研报告——规范落点 `research/<slug>.md`、单文件 `research.md`、历史旧命名 `research-<slug>.md`——都进入同一份调研文件清单并可展开阅读；同时把 `research/` 下的平铺 `.md` 定为唯一标准落点，`doctor` 对活跃任务的旧根命名给出迁移提醒，避免新任务继续产生面板读不到的调研文件。

## Confirmed Facts

- 面板宿主侧 `DOC_FILES` 只登记固定文件名 `research.md`，任务根目录其他 `research-*` 文件不会被 `readTaskDocs` 读取（`plugins/dsh/panel/lib/index.js:219-226`、`:299-314`）。
- 面板宿主侧 `readResearchFiles(dir)` 只枚举 `dir/research/` 第一层的 `.md` 文件；目录不存在时直接返回空数组，任务根目录的调研文件不在扫描面内（`plugins/dsh/panel/lib/index.js:272-298`）。
- 前端「调研」标签仅在 `docs.research` 或 `researchFiles` 非空时出现（`plugins/dsh/panel/lib/client.js:1155-1157`）；`researchFiles` 非空时优先使用文件清单，任务根 `research.md` 被遮蔽（`plugins/dsh/panel/lib/client.js:1278-1280`）。
- `specrune doctor` 当前只检查活跃任务 `research/` 下的子目录与非 `.md` 条目；任务根目录的 `research-<slug>.md` 不在任何检查面内（`core/internal/specrune/doctor.go:108-121`）。
- 规范已把调研产物定义为任务 `research/` 下的平铺 `<slug>.md`，不建子目录（`.specrune/spec/backend/disk-format.md:32`、`.specrune/spec/subagents.md:303-305`）。
- 本机历史数据中确实存在任务根 `research-<slug>.md` 形态（如 `research-duo-api.md`、`research-tinycast.md`、`research-claude-code.md`）和 `.specrune/workspace/52mzd/research-review-doc-display.md`；按当前面板规则均不会显示。详见本任务 `research/research-file-read-surface.md`。

## Requirements

- R1：`readResearchFiles(dir)` 合并三类来源：任务根 `research.md`、任务根 `research-<slug>.md`（`.md` 大小写不敏感）、任务目录 `research/` 第一层 `.md`；每项保持 `{name, at, bytes, truncated, content}` 形状并按 mtime 从晚到早排序。
- R2：同一任务同时存在 `research.md` 与 `research/` 时两者都进入 `researchFiles`，`research.md` 不再被前端遮蔽；同一文件不重复出现。
- R3：面板只读任务目录内文件；`research/` 子目录、非 `.md` 条目、`.specrune/workspace/`、`docs/` 等任务目录外文件保持不读。
- R4：`specrune doctor` 对活跃任务根目录的 `research-<slug>.md` 输出 warning（不是 error），提示迁移到 `research/<slug>.md`；`research.md` 不告警；`archive/` 继续豁免。
- R5：规范文档同步：`disk-format.md` 写明调研产物的规范落点与面板可见范围；`dsh-panel-state.md` 写明面板任务详情读取调研文件的三类来源与兼容语义。

## Acceptance Criteria

- [x] `node --test plugins/dsh/panel/test/` 全绿，且新增 `research-files` 单测证明任务根 `research.md`、任务根 `research-<slug>.md`、`research/*.md` 都进入返回列表，`research/` 子目录与非 `.md` 文件不进入。
- [x] 面板 `GET /specrune/task` 真装配测试（假 `specrune` CLI + 临时任务目录）返回的 `researchFiles` 同时包含 `research.md`、`research-legacy.md` 和 `research/topic.md`，证明任务详情接口能让前端出现「调研」标签。
- [x] `go test ./core/internal/specrune -run TestDoctor` 全绿；新增用例证明活跃任务根 `research-legacy.md` 产生 warning 而非 error，无该文件时不告警，归档任务不告警。
- [x] `specrune specs --check` 通过，且 `disk-format.md` / `dsh-panel-state.md` 已写明规范落点、兼容形态和任务目录外文件不读的边界。
- [x] `node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/research-files.test.mjs` 与 `go test ./core/internal/specrune -run TestDoctor` 均通过，改动未回退既有审查/调研/文档维度行为。

## Out of Scope

- 迁移其他项目或归档任务里的历史 `research-<slug>.md` 文件（本任务只保证面板能读到，迁移由各项目自行决定）。
- `.specrune/workspace/`、`docs/` 等任务目录外调研文件的展示（它们没有任务归属，面板不建立项目级文件浏览器）。
- 真实 DSH 运行时副本的安装/重启（按 `req:backend/dsh-panel-state#panel-deploy-to-runtime` 的部署链在收尾后由安装流程完成，本任务记录命令与下一步）。
- 修改调研文件的业务内容，或让 `research/` 支持子目录。

## Open Questions
