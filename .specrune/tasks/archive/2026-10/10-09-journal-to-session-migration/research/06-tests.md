# 既有测试

## 1. timeline / session 读侧

`core/internal/trellis/timeline_test.go`（fixture 用 `timelineEntry` 拼 journal 真实形状，
`timeline_test.go:33-60`）：

| 行 | 测试 | 覆盖点 | 迁移影响 |
|---|---|---|---|
| 74 | `TestTimelineParsesFullEntry` | legacy 条目字段解析 | 删 legacy 读后需改/删 |
| 109 | `TestTimelineToleranceForMissingFields` | 缺字段容错 | 同上 |
| 135 | `TestTimelineCRLFJournal` | CRLF 回归 | 同上 |
| 162 | `TestTimelineNumericOrderAcrossRotation` | journal 轮转数字序 | 同上（**最重要的 legacy 用例**） |
| 196 | `TestTimelineIgnoresNonJournalFiles` | index.md 不参与 | 同上 |
| 209 | `TestTimelineEntryBodyLookup` | legacy 正文取回 | 同上 |
| 245 | `TestTimelineMergesRecordsAndLegacy` | **双代合并** | 迁移后应改为「纯记录」或保留跨代 |
| 284 | `TestTimelineRecordsOnly` | 纯记录投影 | 保留 |
| 297 | `TestTimelineNoJournalOrIdentity` | 空态/无身份 | 无身份部分保留，journal 部分改 |
| 325 | `TestBuildSessionContextCarriesTimeline` | 磁盘→注入接线 | 改用记录造数据 |
| 357 | `TestBuildSessionContextEmptyTimelineWhenNoJournal` | 空时间线 | 保留 |
| 374/398/416 | 渲染/截断/检索 | 不涉 legacy 数据源 | 保留 |

`core/internal/cli/session_log_test.go`：fixture `sessionLogFixture` **只造 journal**
（`session_log_test.go:20-49`）。全部用例（60/87/106/124/154/185/231/265）都以 journal
为数据源，删 legacy 读后**必须整体改为记录 fixture**。

## 2. 写侧 / 记录

- `core/internal/trellis/sessionrecord_test.go`：
  - 34 往返、58 CRLF、73 空 developer、90 畸形跳过、105 ID 生成/查重、
    121 `findSessionRecordBySession`。
- `core/internal/trellis/session_add_test.go`：
  - 42 无身份写记录、72 同 session 收敛、110 不触碰 workspace（用 `journalFiles`
    断言旧文件不被改，`session_add_test.go:142`）、148 记录进注入。
- `core/internal/trellis/session_test.go`：
  - 17 `PyReadLines`、46 `parseCommitTokens`、74 `SafeTrellisPathsScope`（断言
    workspace 不再被 stage）。

## 3. 注入不变量

- `core/internal/trellis/injection_invariants_test.go`：
  - 34 注入体量上限（用 legacy journal 造量，`injection_invariants_test.go:50-57`）。
  - 90 stable 段不随 volatile 漂移（用一条 legacy journal 保证 stable 非空，
    `injection_invariants_test.go:102-108`）。
  - 迁移删 legacy 后这两处 fixture 需改用记录。

## 4. 迁移机制

- `core/internal/trellis/lifecycle_test.go`：
  - 734 `SortMigrationsForExecution`、752 `ClassifyMigrationsNeverMovesProtected`、
    762 `ClassifyMigrationsRenameDirRequiresManifest`、780 `ClassifySafeFileDeletesHashGate`、
    804 `...RespectsCurrentTemplateOwnership`、817 `ExecuteMigrationsRenameAndDelete`、
    857 `CompareVersions`、877 `IsPlaceholderVersion`、897 `VersionFileRoundTrip`。
  - 478 `IsProtectedPath`（受保护路径清单）。
  - 146 `ShouldExcludeFromHash`（hashExcludePatterns）。
- `core/internal/trellis/manifestprune_safedelete_test.go`：
  - 23 条目形状、72 白名单删/跳、188 哈希 golden、230 **safe-file-delete 排除版本区间**、
    250 仅 safe-delete 不算 breaking、258 尊重保护。
- `core/internal/trellis/importbackup_test.go`：全量备份含用户数据（含 `workspace/*/journal`,
  `importbackup_test.go:14-51`）、restore 往返。
- `core/internal/cli/import_flow_test.go`：61/69/131/168/193/254/263/280/308/320（导入、
  幂等、restore、dry-run、help）。
- `core/internal/cli/upgrade_test.go`：全部针对**二进制 upgrade**，与本次迁移无关。

## 5. 迁移需要新增/改动的测试（事实性提示，不含方案）

- 改：所有以 journal 为 fixture 的读侧用例（`timeline_test.go`、`session_log_test.go`、
  `injection_invariants_test.go`、`session_add_test.go:110` 的 `journalFiles` 断言）。
- 改：`TestTimelineMergesRecordsAndLegacy` 的语义（若运行期只读记录，合并对象消失）。
- 新：迁移的幂等/可重入、条目数与顺序守恒、`developer`/`created` 派生、畸形 journal
  处理、无身份、多开发者目录、CRLF。
- 新：`.trellis/sessions/` 的 Protected / hash-exclude 断言（补 PRD R7 缺口）。
- 保留：`sessionrecord_test.go`、`session_test.go`（写侧/行切分）基本不动。
