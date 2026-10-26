# import 清理 .specrune 下上游遗留的 scripts 与 workspace 目录

## Goal

`specrune import` 完成备份与搬迁之后，把上游 Trellis 遗留、随新旧根改名落到
`.specrune/` 下的两个目录清干净：

- `.specrune/scripts`（`.` + 上游 `.trellis/scripts` → 搬迁后 `.specrune/scripts`）
- `.specrune/workspace`（上游 `.trellis/workspace` → 搬迁后 `.specrune/workspace`）

用户裁决（2026-10-26）：`instructions/scripts` 目录可以直接删除；`workspace`
在 journal/index 迁移完成之后可以删除。两者在 SpecRune 之后都不再需要。

## Confirmed Facts

- 现场证据：本仓库 `.specrune/` 下既无 `workspace/` 也无 `scripts/`，两次历史
  备份 `.backup-2026-10-24T11-50-30`、`.backup-2026-10-25T06-15-08` 的
  `.specrune/` 子目录里也没有。说明这两个目录**在本仓已经从磁盘消失**——但
  不是 import 删的（`import-2026-10-09T09-51-07.log` 无任何相关清理记录），
  且 2026-10-26 这次 import 后用户仍在对存量项目里残留的同名目录提出异议。
  「谁删的」查不出来也无从复现，本任务不追查；只保证 import 从此覆盖它们。
- 上游实证（`SDDKKK/Trellis_Hiskens_backup_20260413` 树 + 其
  `.claude/skills/trellis-meta/references/core/workspace.md`）：
  - `.trellis/scripts/` 是上游 Python 运行时（`task.py` / `add_session.py` /
    `get_context.py` / `common/*.py` / `multi_agent/*` / `hooks/*`），本 CLI
    已全部实现其语义。上游文档明确该目录可入库。
  - `.trellis/workspace/` 结构：`index.md`（总索引）+
    `{developer}/index.md`（个人索引，带 `@@@auto-*` 标记）+
    `{developer}/journal-N.md`（唯一被允许写正文的会话日志）。
    上游 `workflow.md` 把 workspace 描述为「个人工作区目录」，从无「可删除」
    字样——**内容必须迁移，不能整树硬删**。
- 清理面缺口（根因）：
  - `trellis/legacycleanup.go:27` `legacyManagedFaces = {.claude,.pi,.opencode,.agents}`
    只扫平台面且只认 `trellis` 前缀；`.specrune` 根下的 `scripts` / `workspace`
    两个名字前缀都对不上，永久不被看见。
  - `cli/import_flow.go:565` `importEnsureDirs` 仍在补建
    `.specrune/workspace`，与 `trellis/scaffold.go:915`「不建 workspace」
    的声明自相矛盾：删完下一次 import 又长出来。
- `ConvertLegacyJournals`（`trellis/legacyjournal.go:207`）只删
  `workspace/*/journal-*.md` 并逐个报告 `Removed`；`workspace/index.md`、
  `workspace/*/index.md`、开发者目录本身都留着。
- `importCleanupAssemble`（`cli/import_flow.go:298`）在两条 import 路径
  （新根补缺、旧根迁移）上都跑，且在全量备份之后。
- 备份面：`FullBackupExcludePatterns`（`trellis/importbackup.go:33`）与
  `BackupExcludePatterns`（`trellis/updater.go:321`，`contains "/workspace/"`
  双向都命中）都不排除 `.specrune/scripts`；`/workspace/` 被排除——但 import
  的全量备份按 `importbackup.go` 的口径本就不该窄化。
- `ProtectedPaths`（`trellis/manifestprune.go:375`）含
  `DirWorkflow + "/" + DirWorkspace`，`IsProtectedPath` 对 `workspace/` 前缀
  恒真。这是「不再需要」与「永不删」之间唯一的直接冲突点。
- 平台模板与清单面均不含 `scripts` / `workspace` 路径
  （`UpdateTemplateSet`、`PlatformTemplates` 都不产出），所以删除不影响
  uninstall 的所有权记录。

## Requirements

- R1 `specrune import` 在备份之后删除 `.specrune/scripts` 整树，不区分内容
  （被用户改过也删）。删除逐条进操作日志（`清理 → .specrune/scripts`），被
  占用/权限不足时如实报 `失败/锁定` 且不中断后续步骤。
- R2 `specrune import` 在 journal→记录转换完成之后删除 `.specrune/workspace`
  整树（含 `index.md`、开发者目录、残留 journal）。原因：旧 journal 已转成
  `sessions/<id>.md`，`index` 是 journal 的派生投影；坏块场景下源 journal
  的处理见 R3。
- R3 `workspace/` 存在坏块导致源 journal 被保留（`LegacyJournalReport.Retained`
  非空）时，**不删 workspace**：保留现场并报告「因存在坏块，workspace 已保留
  未删除」。理由与既有「报告 ≠ 保护」同源——删掉唯一存有坏块原文的文件等于
  静默丢内容，备份虽有但用户不知情。
- R4 `specrune import` 不再补建 `.specrune/workspace`
  （`importEnsureDirs` 清单去掉该路径），与 `scaffold.go` 同口径；首次
  import 与重复 import 幂等（无这两个目录时不产生噪声日志）。
- R5 `ProtectedPaths` / `IsProtectedPath` 不再把 `workspace/` 当用户数据保护，
  与 R2 同口径改动；`index.md` 解析、`sessionctx` 的 `Workspace:` 行等其它
  行为不变（不在本任务范围）。
- R6 `import --restore` 之后 `.specrune/scripts` 应回到原样：要么备份确实收了
  它（`FullBackupExcludePatterns` 不排除），要么 restore 不需要特判。
- R7 帮助文案（`importHelp`）与「计划」行如实说明会清理这两处；`--dry-run`
  打印这两个目录的存在与将删除（不落盘）。

## Acceptance Criteria

- [ ] 新根 import 夹具：`.specrune/scripts/x.py` 与
      `.specrune/workspace/alice/{index.md,journal-1.md}` 存在 → 跑
      `cmdImport --yes` → 两者均不在磁盘上，`sessions/` 里有转换出的记录，
      日志含两条 `清理 → ` 行。
- [ ] 同一夹具追加 `.specrune/scripts/` 与 `.specrune/workspace/` 再跑一次
      import → 不报错，也不重新创建它们（`importEnsureDirs` 不得复活
      workspace），日志无对应「清理」行（幂等）。
- [ ] 坏块夹具：`workspace/alice/journal-1.md` 内含无法解析的块 →
      import 后该文件仍在、日志同时出现「保留源 journal」与「workspace 已保留
      未删除」，`scripts` 照常被删。
- [ ] `import --restore` 夹具：篡改前的备份存在 → import 后 restore →
      `.specrune/scripts/x.py` 回拷到原位（内容一致）。
- [ ] `--dry-run`：打印将删除的这两处，磁盘上两者都还在。
- [ ] `TestImportReportAccountsForEveryPlannedCleanup`（增量执行计划报告测试）
      或等价守护：日志「清理」行数与实际删除项一一对应，既不漏报也不虚报。
- [ ] `go test ./...` 全绿；`IsProtectedPath(".specrune/workspace/alice/x.md")`
      返回 false 的守护测试存在。

## Deliverables

- `trellis`：`.specrune/scripts` 与 `.specrune/workspace` 的清理函数
  （进 `LegacyTrellisCleanup` 结果或新的独立函数，二者取一，见
  `## Open Questions`），带逐项日志与坏块保护。
- `cli`：`importCleanupAssemble` 接线、`importEnsureDirs` 去 workspace、
  冲突检测里的 `--dry-run` 预览、`importHelp` 文案。
- `trellis/manifestprune.go`：`ProtectedPaths` 去掉 workspace 并同步规格。
- `.specrune/spec/backend/disk-format.md`、`.specrune/spec/sessions-memory.md`：
  更新「workspace 是只读历史」的表述为「import 后不再存在」。

## Out of Scope

- 追查本仓库这两个目录当初是谁、哪次操作删掉的（不可复现，且不改变结论）。
- 上游 `.trellis/scripts` 之外的其它上游运行时残留（如 `.trellis/agent-traces/`，
  已有排除面）的清理评估。
- `workspace` 从 `sessionctx` 的 `Workspace:` 行、`timeline` 的 legacy 源中
  彻底摘除（读侧单代聚合已废弃旧 journal，属另一议题）。
- `.specrune/workspace` 内容与现有 `sessions/` 记录的**去重合并**（index 是
  派生投影，不新增记录）。

## Open Questions

（无阻塞项。实现归属按下条裁决执行）
