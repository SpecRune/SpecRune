# 执行记录（2026-11-22）

## 交付

- `plugins/dsh/panel/lib/index.js`：`readResearchFiles(dir)` 聚合任务根 `research.md`、任务根 `research-<slug>.md`（历史旧命名）与 `research/` 第一层 `.md`；按 mtime 从晚到早排序，同名去重时 `research/` 优先，保持 1 MiB 截断与既有返回形状；导出供单测直接调用。
- `plugins/dsh/panel/test/research-files.test.mjs`：新增 4 个单测，覆盖三类来源、`research.md` 与 `research/` 并存、同名去重、缺目录、1 MiB 截断、大小写 `.MD`、子目录/非 `.md`/无关文件排除。
- `plugins/dsh/panel/test/hosts.test.mjs`：新增任务详情 `GET /specrune/task` 真装配测试（假 `specrune` CLI + 临时任务目录），并补齐 `SPECRUNE_BIN` / `SPECRUNE_BIN_APP` 的测试环境隔离。
- `core/internal/specrune/doctor.go`：活跃任务根 `research-<slug>.md` 输出 warning（提示迁移到 `research/<slug>.md`），不升 error；`research.md` 不告警；`archive/` 继续豁免。
- `core/internal/specrune/doctor_test.go`：新增 3 个用例覆盖旧根 warning、`research.md` 零告警、归档豁免。
- `.specrune/spec/backend/disk-format.md`：新增「调研文件可显示性」，写明唯一标准落点、单报告兼容、历史旧命名兼容和任务目录外不读。
- `.specrune/spec/backend/dsh-panel-state.md`：新增「任务详情的调研读取面」及 `{#task-research-read}` 锚点。
- `.specrune/spec/subagents.md`：补「任务根 research-<slug>.md 为历史兼容，不是新产物形态」。

## 验证

- `node --test plugins/dsh/panel/test/`：tests 75 / pass 75 / fail 0。
- `node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/research-files.test.mjs`：tests 60 / pass 60 / fail 0。
- `hosts.test.mjs` 真装配用例在干净环境、`SPECRUNE_BIN=/nonexistent-specrune`、`SPECRUNE_BIN_APP=/nonexistent-specrune-app` 三种环境均 11/11 通过。
- `cd core && go test ./internal/specrune -run TestDoctor -count=1`：ok（约 1.3-1.5s）。
- `specrune specs --check`：通过，无悬空引用/孤儿规范。
- `task lint`、`gofmt -l`、`go vet ./internal/specrune`、`git diff --check`、`specrune task validate`：均通过。

## 遗留

- F2（minor，deferred）：`doctor` 对 `research/` 下车道文件的扩展名检查仍是大小写敏感的 `strings.HasSuffix(".md")`，与面板读取的大小写不敏感口径存在残留差异；R4 未要求修改，建议后续统一为 `strings.EqualFold(filepath.Ext(name), ".md")` 并补 doctor 用例。
- F3（nit，deferred）：`plugins/dsh/panel/lib/client.js:1155` 注释仍只写 `research.md` / `research/` 两类来源，未提任务根 `research-<slug>.md`；行为已由 `researchFiles` 覆盖，仅注释口径滞后。
- 本任务只改开发源，未部署 DSH 运行时副本。

## Next Steps

- 部署面板（按 `req:backend/dsh-panel-state#panel-deploy-to-runtime`）：先把修复后的 `plugins/dsh/panel/lib/{client.js,index.js}` 同步进全局包 `$(npm root -g)/specrune-dsh-host/panel/lib/`，再执行 `specrune-dsh install --force`，重启 DSH 后验证任务详情「调研」标签能列出任务根 `research-<slug>.md` 文件。
- 存量项目可逐步把任务根 `research-<slug>.md` 迁移到 `research/<slug>.md`；不迁移也能在面板看到（兼容读取）。
