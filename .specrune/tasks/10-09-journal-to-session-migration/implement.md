# 实施计划：journal 迁移 + `.trellis` → `.specrune`

> 复杂任务。按仓库约定：**先改规格、再改代码**（`docs/需求规格.md` 与
> `.trellis/spec/backend/*` 先行）。所有 `go` 命令在 `core/` 下执行。

## Phase 0 预备（task start 前）

- [ ] 确认基线：`git status` 干净（本任务目录除外）。
- [ ] `cd core; go build ./...; go test ./...` 全绿，记录基线耗时。
- [ ] 处理工作区游离改动（`.trellis/.version` / `.template-hashes.json` / `.gitignore`）。
- [ ] 派 `specrune-research` 补足：`import` 重构落点、平台装配重写面、worktree 处理、
  gitignore/gitattributes 规则位置（research/ 已有 01–07，按需补 08+）。

## Phase 1 目录重命名基础（`.trellis` → `.specrune`）

- [ ] 规格先行：`docs/需求规格.md` 新增一节声明「元数据根 = `.specrune`」与 breaking 说明。
- [ ] `core/internal/trellis/paths.go`：`DirWorkflow` 值 `.trellis` → `.specrune`；
  `DirSpecrune` 子目录改名 `.state`（解决撞车）。
- [ ] 全面替换字面量 `.trellis` → `.specrune`（Go 668 处 / 资源 45 处），
  含测试 fixture、资产模板、`.gitignore`/`.gitattributes` 生成规则。
- [ ] 平台安装模板（`.opencode` / `.pi` / `.claude` / `.codex` 生成物）路径更新。
- [ ] 本仓自身：`git mv .trellis .specrune`，内部 `.specrune` 子目录 → `.state`。
- [ ] 验证：`cd core; go build ./... && go test ./...`；
  `specrune context` / `task list` / `session log` 在 `.specrune` 下正常。
- 风险：机械改动面极大；回滚 = 还原 commit。

## Phase 2 import 升级为统一迁移入口

- [ ] `core/internal/cli/import_flow.go`：检测 `.trellis/workflow.md`（旧）与
  `.specrune/workflow.md`（新）两条路径；help 契约改为「备份后结构化搬迁」。
- [ ] 新增搬迁步骤：`git mv`/`os.Rename` `.trellis` → `.specrune`，内部子目录 → `.state`。
- [ ] `--dry-run` 输出：将搬迁的树、将转换条目数、将跳过坏块。
- [ ] `import --restore`：回拷 `.trellis` 整树、移除 `.specrune` 补缺产物。
- [ ] 幂等：已 `.specrune` 无 `.trellis` → 退回补缺行为。
- [ ] 验证：`import_flow_test.go` / `importbackup_test.go` 扩展；
  在临时克隆上跑 `import --dry-run` 与真实迁移各一次。

## Phase 3 journal → 记录转换

- [ ] 新转换器（复用 `timeline.go` 的 legacy 解析）：枚举 `.specrune/workspace/*/journal-*.md`
  → 逐块转 `.specrune/sessions/<id>.md`。
- [ ] ID/时间合成：严格递增 `created`，确定性 hex，查重换随机位（见 design §7）。
- [ ] 字段映射与正文逐字保留；`developer` 取目录名。
- [ ] 坏块跳过 + 报告；幂等用 frontmatter `legacy_source =(developer,fileNum,seq)`。
- [ ] 验证：迁移前后 `session log` 条目数与顺序逐条 diff 相等（AC 1）；
  `session show` 正文逐字相等（AC 2）；重复 import 无新增（AC 4）。

## Phase 4 读侧收敛（含补齐 .specrune 路径转换 + 删 legacy 读）

- [ ] **补齐转换入口（关键）**：本仓已是 `.specrune` 且仍有 `.specrune/workspace/Jia Sui/journal-1.md`
  （61 条）。转换只挂在 `.trellis` 旧根路径（`cmdImportLegacy`）时**不会触发**。给 `cmdImportCurrent`
  （`.specrune` 补缺路径）也加**幂等**的 journal→记录转换（`legacy_source` 已可判重），使任何
  `.specrune` 仓库跑 `import` 即可转换遗留 journal。
- [ ] **迁移而非删除**：转换器 `legacyjournal.go` 复用 `journalFiles` / `splitTimelineEntries` /
  `parseTimelineEntry` / `journalFileNum` / `journalTrailingRe` / `sessionHeadingRe`——这些**保留**
  （必要时移入 `legacyjournal.go`），只删 `timeline.go` 读侧的 legacy 用法。design §8 清单按
  「删读侧引用」理解，别把转换器依赖的解析函数一起删掉。
- [ ] `timeline.go:collectTimeline` 只读记录；删 legacy 段；排序键退化为 `when` → `tie`。
- [ ] `sessionRecordNum` / `TimelineEntryBody` 跟随。
- [ ] 补 `.specrune/sessions/` 进 `ProtectedPaths` 与 hash 排除（修孤儿误报缺口，PRD R7）。
- [ ] **本仓 dogfood**：用新二进制对本仓跑一次迁移（或等价一次性转换），确认 61 条 journal 变成记录、
  `session log` 顺序不变、`workspace/` 清空、原件在 `.backup-*`。
- [ ] 验证：`cd core; go test ./...`；`specrune session log` / `context` 正常。

## Phase 5 规格与文档同步

- [ ] `docs/需求规格.md`：§51.5 / §51.6（「无回填」改为「迁移」）、§33.7；订正「§49」编号漂移。
- [ ] `.trellis/spec/backend/`：`disk-format.md`（新布局 + 迁移）、`injection-chain.md`、
  `cli-command-inventory.md`（import 语义）。
- [ ] `.trellis/workflow.md`：双代合并表述改为单代。
- [ ] 平台技能/命令模板里 `.trellis` 引用（`.agents/skills/*`、`.opencode/commands/*`）。

## Phase 6 验收

- [ ] 全量：`cd core; go build ./... && go test ./...`。
- [ ] dogfood：`specrune import --dry-run` 于本仓；真实迁移于一份临时克隆。
- [ ] 迁移后 `specrune update` 无「不再分发」孤儿误报。
- [ ] 核对 AC 1–8 逐条。

## 回滚点

- 每 Phase 一个 commit；Phase 1 可独立回滚。
- 迁移失败：`import --restore` 回拷 `.trellis` 整树。
- 代码回滚：`git revert` 对应 commit。
