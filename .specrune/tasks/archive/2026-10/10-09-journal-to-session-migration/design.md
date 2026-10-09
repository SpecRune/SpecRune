# 设计：旧 journal 历史迁移 + `.trellis` → `.specrune` 重命名

## 1. 目标

一次 breaking change（从上游 Trellis 分叉、独立演进）：

1. 元数据根目录 `.trellis/` → `.specrune/`（品牌与所有权切换）。
2. `import` 升级为**统一迁移入口**：接管既有 `.trellis` 项目（上游 Trellis 或旧 SpecRune），
   备份后整体搬迁到 `.specrune/`。
3. 旧 journal 会话历史**一次性逐字转换**为逐会话记录 `.specrune/sessions/<id>.md`。
4. 迁移后运行期读路径只认新记录；**删除 legacy journal 读代码**。

## 2. 已裁决（用户）

| 决策 | 结论 |
|---|---|
| 迁移还是丢弃 | **迁移，尽量保留历史** |
| 触发方式 | `import` 升级为统一迁移入口 |
| 迁移后终态 | 工作区**只剩 `.specrune`**；旧树/原件仅存 import 全量备份 |
| 保真底线 | 全部可解析条目**逐字保留**；坏块跳过并**逐条报告**；顺序不变 |
| 兼容姿态 | **硬切** `.specrune`，`.trellis` 仅 import 一次性识别；legacy 读代码本次删除 |

## 3. 现状锚点（详见 `research/`）

- `DirWorkflow = ".trellis"`（`paths.go:38`），引用 257 处；Go 字面量 `.trellis` 668 处；
  资源模板 45 处。
- 记录权威存储：`.trellis/sessions/<id>.md`（`sessionrecord.go`），写侧唯一落点。
- 旧 journal：`.trellis/workspace/<dev>/journal-N.md`；条目标题 `## Session N: <title>`，
  字段 `**Date**:`（**仅日粒度**）`**Task**` `**Branch**`，正文节与记录同构。
- 读侧：`timeline.go:collectTimeline` 双代合并；legacy 段 139-164。
- 内部状态：`.trellis/.specrune/`（snapshots / 日志 / 装配清单）+ `.trellis/.runtime/`（运行时指针），
  两者均 gitignored。
- import 现状：`import_flow.go:87`；检测 `.trellis/workflow.md`；契约「既有文件一律不动」；
  先 `CreateFullBackup` 全量备份。
- 迁移机制 `MigrationItem` **不适用**（只搬静态路径，无法 1→N 展开）；先例
  `migrateLegacyWorkspaceIndex`（`scaffold.go:628`）。

## 4. 新磁盘布局

```
.specrune/
  config.yaml  workflow.md  .gitignore  .version  .developer  .current-task
  spec/        规格层
  tasks/       任务
  workspace/   旧 journal（迁移后为空；不再写）
  sessions/    逐会话记录（权威）
  .runtime/    运行时指针（原 .trellis/.runtime）
  .state/      内部状态（原 .trellis/.specrune：snapshots / 日志 / 装配清单）
  .backup-*/   全量备份
```

- `DirWorkflow` 常量值：`.trellis` → `.specrune`。
- **撞车解决**：原 `DirSpecrune = ".specrune"` 子目录改名 `.state`，避免 `.specrune/.specrune/`。
  该目录 gitignored、用户不可见，故为设计期决定。

## 5. import 作为统一迁移入口

```
检测(<root>/.trellis/workflow.md 旧 | <root>/.specrune/workflow.md 新)
  → 报告 → 确认/--dry-run
  → CreateFullBackup(含 .trellis 整树)
  → 目录搬迁 .trellis → .specrune（内部 .specrune 子目录 → .state）
  → journal → sessions 转换
  → .gitignore/.gitattributes 规则改写 + 平台装配重写
  → 报告（含跳过/失败条目）
```

- 契约变更：help 由「既有文件一律不动」改为「**备份后结构化搬迁**」。
- 幂等：已是 `.specrune` 且无 `.trellis` → 退回现状的「幂等补缺」行为。
- 回滚：`import --restore` 回拷备份（含 `.trellis`）、移除 `.specrune` 补缺产物。
- `--dry-run` 必须展示：将搬迁的树、将转换的条目数、将跳过的坏块。

## 6. 目录重命名

- 在 git 仓库用 `git mv .trellis .specrune`；非 git 用 `os.Rename`。
- 内部 `DirSpecrune` 子目录 → `.state`（先迁移或改名）。
- `.gitignore` / `.gitattributes`：规则内 `.trellis` → `.specrune`；journal `merge=union` 规则
  随 journal 退役（既有仓库由 import/update 清）。
- 平台文件：import 的 `importAssemble` 以新路径重装（模板改好后天然生效）。
- **worktree 风险**：linked worktree 各自有独立工作树，重命名需在每棵树同步；迁移只在当前树做，
  记录为风险（§10）。

## 7. journal → 记录转换

- **解析**：复用 legacy 解析（`splitTimelineEntries` / `parseTimelineEntry` / `timelineSections`），
  按 `journalFiles` 顺序（fileNum 升序，块内 seq 升序）——与迁移前 `collectTimeline` 排序一致。
- **保序**：为每条合成**严格递增**的 `created`：同一天按全局序号递增秒（`Date` + `00:00:00+seq`）。
  ID = `YYYYMMDDT<HHMMSS>-<4hex>`，hex 由 `(developer, fileNum, seq)` 确定性派生，查重后换随机位。
  迁移后 `collectTimeline` 排序（`when` → `tie`）须与迁移前逐条一致（AC 1）。
- **字段映射**：`title/Date/Task/Branch/Status/commits` → frontmatter + 正文；正文原文逐字保留。
  `developer` 取来源目录名（枚举 `.specrune/workspace/*/`）。
- **坏块**：`Num==0` / 无标题 / 畸形 → **跳过并记入报告**，不失败。
- **幂等**：记录 frontmatter 记来源 `(developer, fileNum, seq)`（如 `legacy_source`），已存在即跳过；
  且迁移仅在存在 `.trellis` 时触发一次。

## 8. 读侧收敛

- `collectTimeline` 只读 `sessionRecordFiles`；删 legacy 段。
- 删除死代码：`sessionHeadingRe` / `journalTrailingRe` / `journalFiles` / `journalFileNum` /
  `splitTimelineEntries` / `entryTimelineNum` / `parseTimelineEntry` / `timelineDateRe` /
  `timelineTaskRe` / `timelineBranchRe` / `timelinePackageRe` / `timelineChunk`；
  `timelineItem.fileNum` 冗余可去。
- `timelineSections` 及其 commit/status/bullet 正则保留（记录解析复用）。
- 排序键退化为 `when` → `tie`。

## 9. 契约与兼容

- 硬切：`DirWorkflow=".specrune"`；运行期不再识别 `.trellis`（仅 import 一次性识别并迁移）。
- `.trellis/sessions/` 加入 `ProtectedPaths` 与 `hashExcludePatterns` 的等价项
  （迁移后即 `.specrune/sessions/`），修掉孤儿误报缺口。

## 10. 风险

- **重命名面**：668 处字面量 / 257 处 `DirWorkflow`，机械但回归面大；靠测试与 dogfood 兜底。
- **worktree**：多工作树需分别同步；迁移期其它树上的旧路径可能失配。
- **平台配置残留**：host hook / settings 里写死的 `.trellis/...` 若未随迁重写，注入链静默失效。
- **测试 fixture**：`timeline_test.go`、`cli/session_log_test.go`、`injection_invariants_test.go`
  大量依赖 journal fixture，需改。
- **编号漂移**：代码注释把记录写作「§49」，实为 §51，需订正。

## 11. 备选方案

（否决了哪些做法 + 为什么）

| 决策点 | 否决的方案 | 为什么否决 |
|---|---|---|
| 旧 journal 兼容 | 永久双代读（分支现状） | 上游格式长期驻留运行期热路径，与「独立演进」冲突；成本虽冻结但格式分裂不解决 |
| 旧 journal 兼容 | 直接丢弃 | 抹掉本仓 60+ 条与外部用户真实历史，`session log` 回忆能力归零；用户明确要保留 |
| 迁移机制 | 复用 `MigrationItem`（rename/delete） | 该模型只搬静态路径，无法把 1 个 journal 展开成 N 条记录、不能合成 ID/时间 |
| 迁移触发 | 专用 `specrune migrate` / `update` 自动 / `init` 自动 | 用户裁决取 `import` 统一入口：上游与旧 SpecRune 通吃，一次到位；`update` 只搬模板路径，`init` 覆盖不到既有仓库 |
| 迁移后终态 | 保留旧 `.trellis` 原地 | 双根歧义、与硬切冲突；历史已由新记录 + 全量备份双重保留 |
| 保真策略 | 只保结构化字段 / 全有或全无 | 用户要求「尽量保留」：逐字 + 坏块报告，不让个别坏块卡住整批 |
| 内部状态子目录 | 保留 `.specrune/.specrune/` | 撞车且丑陋；该目录 gitignored、用户不可见，改名 `.state` 无外部影响 |
| 目录重命名 | 只改代码常量、目录交用户手工 `git mv` | 手工搬迁易漏；由 import 统一搬迁更稳、可 dry-run、可回滚 |

## 12. Out of Scope

- 改新记录格式本身。
- 上游 journal 的持续同步。
- 工作区保留旧 `.trellis` 树。
- 与上游 Trellis 双活。
