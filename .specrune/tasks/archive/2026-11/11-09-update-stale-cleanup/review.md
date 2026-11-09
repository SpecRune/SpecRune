# 复审记录：update 清理历史改名、退役与 unknown 版本残留

- 轮次：2026-11-09 复审（第 1 轮）
- 范围：工作区未提交改动（8 个 Go 文件）+ 任务 prd/design + check.jsonl 指向规范
- 结论：代码行为符合 PRD R1-R8；本轮补了两处删除安全闸与一个分类级回归测试。规范文本未同步（check 角色不写 spec），需主会话走 specrune-update-spec。
- Candidate: red（本轮改了代码/测试；下一轮复核这些修复）

## 发现

### F1 [high, fixed] 文件级 DropSource 可能 `RemoveAll` 用户目录

- `core/internal/specrune/updater.go:496`（原 495）：源存在性用 `lstat` 判定；`MigrationRename` 目标已存在时只用 `IsTemplateModified` 判断源「未改动」。
- `IsTemplateModified`（`core/internal/specrune/templatehash.go:200`）在 `os.ReadFile` 失败时返回 **false**（= 未改动）；目录/特殊文件会落进该分支。随后 `dropMigrationSource` 的 `os.RemoveAll` 会把整棵用户目录删掉。
- 修复：目标已存在分支要求源是普通文件（`updater.go:504-511`），否则 Conflict。
- 回归测试：`TestClassifyMigrationsRenameTargetExistsKeepsDirectorySource`（`lifecycle_test.go:988`）。已做变异验证：移除该 guard 后测试红在断言（DropSource 非空）。

### F2 [high, fixed] `dirSafeToReplace` 的备份排除清单不适用于删除判据

- `core/internal/specrune/updater.go:601`：`dirSafeToReplace` 用 `collectBackupFiles` 扫描，而该扫描器会跳过 `BackupExcludePatterns`（`.backup-` / node_modules / workspace / tasks / spec 等）与符号链接。
- 该函数的结论被 `applyRenameDir` 与新的 `DropSource` 直接消费为 `os.RemoveAll` 的依据：被扫描器跳过的用户内容仍会被删掉，与函数注释「只有未改动的模板文件」矛盾。
- 修复：新增 `dirHasUnscannedEntries`（`updater.go:630-650`），目录里存在扫描器会跳过的条目时判为不安全。
- 回归测试：`TestClassifyMigrationsRenameDirTargetExistsKeepsUnscannedSubdir`（`lifecycle_test.go:1011`）。已做变异验证：移除预检后测试红在断言（DropSource 非空）。
- 另补 `TestClassifyMigrationsRenameDirTargetExistsKeepsModifiedSource`（`lifecycle_test.go:963`），在分类层钉住「源目录被改过 → Conflict」，对应验收 #3。

### F3 [low, fixed] bootstrap 迁移注释与新增三落位矛盾

- `core/internal/specrune/manifestprune.go:293-296`：原注释称「旧名只在共享根留下过安装副本，其他落位由宿主安装器清理」，但其下已登记 `.pi` / `.claude` 两条 rename-dir。已改为三落位说明。

### F4 [high, spec drift — 未改] 旧 bootstrap 副本「不自动删除」的规范相互矛盾

- `.specrune/spec/cli-commands.md:135-136`：「旧版项目 `.claude/skills/specrune-spec-bootstrap` 与 `.pi/skills/specrune-spec-bootstrap` 不自动删除；README 给出手工清理命令」。
- `.specrune/spec/cli-contract.md:197`、`.specrune/spec/backend/directory-structure.md:125` 同义。
- 实现按 PRD R4 已通过 rename-dir + DropSource 自动清理。主会话需用 specrune-update-spec 同步这三处（check 角色不写 spec）。

### F5 [medium, spec drift — 未改] safe-file-delete 根数与条目数过期

- `.specrune/spec/cli-commands.md:241` 决策记录仍是「两个根：`.agents/skills/` 与 `.pi/skills/`」；`:247` 与 `:306` 仍写 12 条；`:286` 已知边界只提 `.pi`。
- 现实现：`channelSkillRoots` 三根 → channel 18 条 + 退役技能 9 条 = 27 条 safe-file-delete。规范需同步。

### F6 [medium, spec drift — 未改] K9 的迁移类型措辞过期

- `.specrune/spec/guides/skill-docs-package.md:42` 与 `:83` 仍说技能/命令改名登记 `MigrationRename`；技能目录已改 `MigrationRenameDir`（命令文件仍是 `MigrationRename`）。K9 的「覆盖每个安装落位」意图未变，文字需更新。

### F7 [medium, design deviation — 未改] 非受管目标的 `MigrationRename` 不再校验目标内容

- `updater.go:523`（`targetSafe := !IsManagedPath(item.To) || ...`）：design.md「目标被改动 → Conflict」对 `.opencode` / `.pi` / `.claude` 的 rename 不成立。
- 实际行为仍安全：只删哈希校验为未改动的源，目标一个字不动。建议主会话确认是改设计文字还是收紧实现。

### F8 [low, residual] 非本工具创建的 rename-dir 源会永久 Conflict

- `CollectOrphanedMigrations` 去掉目标存在条件后，例：项目同时有用户自建 `.pi/skills` 与 `.agents/skills` → `.pi/skills → .agents/skills` 每轮 update 都报「新旧都在」。
- 不删除、只报告，符合 R3 的保守方向；若要降噪，可在目标存在分支加 `dirHasManifestEntries(item.From)` 门槛（design 当前写的是 else → Conflict，故本轮不改）。

### F9 [low, residual] `skills.json` 里的旧技能条目不会被 DropSource 清理

- `removeManifestKeysUnder`（`updater.go:1051` 起）只清 `.template-hashes.json`；若旧技能曾由 `skills install` 记进 `.specrune/.state/skills.json`，条目会残留并被 `MergeProjectSkillHashes` 每轮重新并入、再被剪枝，产生重复剪枝提示。safe-file-delete 同样如此，属既有缺口，非本任务引入。

### F10 [low, pre-existing] 全仓 gofmt 有两个未触碰文件不干净

- `gofmt -l ./internal` 报 `internal/cli/help_test.go`、`internal/cli/prompt.go`；二者不在本任务 diff（HEAD 即如此）。本任务改动的 Go 文件全部 gofmt-clean。

## 已验证无问题

- 清单键清理：`removeManifestKeysUnder` 只删 `From` 精确键与前缀；现有一切迁移的 `To` 都不在 `From` 前缀下，目标条目不会被误删（`TestClassifyMigrationsRenameDirKeepsCurrentTarget` 断言目标键保留）。DropSource 与 Auto/Confirm 由 `continue` 保证互斥。
- bootstrap / check / continue 三落位齐全；目标已存在时只删源、目标内容不动（`TestUpdateCleansBootstrapAfterRename` 覆盖三根，`TestSkillRenameCoversAllInstallRoots` 钉住每次 live 技能改名三根齐全）。
- `.claude/skills` 加入 `channelSkillRoots` 后条目数/顺序：channel 18 条、退役 9 条；`TestChannelSkillDeleteEntriesAreWellFormed` / `TestRetiredSkillDeletesKeepPublishedShape` / `TestRetiredSkillDeletesCoverClaudeRoot` 通过。
- unknown 版本：`MigrationsForVersion` 返回空，只走 source 检查；当前无 `MigrationDelete` 条目，DropSource 要求哈希校验未改动，未发现「误执行危险迁移」路径；提示行已由 `TestUpdateUnknownVersionChecksOrphanedMigrations` 钉住。
- 新测试在旧实现上会失败：`TestCollectOrphanedMigrationsIncludesSourceWhenTargetExists`、`TestUpdateCleansBootstrapAfterRename`、`TestUpdateUnknownVersionChecksOrphanedMigrations`、`TestSkillRenameCoversAllInstallRoots`、`TestRetiredSkillDeletesCoverClaudeRoot` 均为行为断言；引用 `DropSource`/`Dropped` 的用例在旧 API 上只能编译失败（新 API 不可避免）。

## 验证结果

```
cd core && go test ./... -count=1     # 通过（cli 228.2s / specrune 77.0s）
cd core && go vet ./...               # 通过
gofmt -l <改动文件>                   # 无输出
./bin/specrune.exe specs --check      # 通过（0 悬空引用）
```

---

## 第 2 轮复核（2026-11-09）

- 范围：当前工作区 17 个未提交改动（16 个跟踪文件 + 本任务目录）+ 任务 prd/design + check.jsonl 五份规范。
- Candidate: **red**（本轮补了两处代码/测试，需第 3 轮复核；review.md 之外的写入使本轮不能判绿）。

### 旧发现状态

| id | 状态 | 复核证据 |
|---|---|---|
| F1 | verified | `updater.go:506-512`：目标已存在分支先要求源 `Mode().IsRegular()`，否则 Conflict；`TestClassifyMigrationsRenameTargetExistsKeepsDirectorySource` 仍在。 |
| F2 | verified | `updater.go:630-654` 的 `dirHasUnscannedEntries` 对符号链接 / 特殊文件 / 备份排除子目录一律判不安全；删除判据两侧（分类与 `applyRenameDir`）都经 `dirSafeToReplace`。`TestClassifyMigrationsRenameDirTargetExistsKeepsUnscannedSubdir` 通过。 |
| F3 | verified | `manifestprune.go:293-296` 注释已改为「三个安装落位 + rename-dir + DropSource 清源」。 |
| F4 | verified | `.specrune/spec/cli-commands.md:135-137`、`cli-contract.md:197-199`、`backend/directory-structure.md:125` 均改为「update 自动清理未改动副本，目标已存在只删源、不改目标；改过的保留并报告」。 |
| F5 | verified | `cli-commands.md:243` 改为三个根；`:249-258` 改为 27 条（channel 18 + 退役 9）；`:291-297` 补 `.claude/skills` 的 `skip-missing` 边界；`:315-319` 守护清单同步。全仓 grep 未再发现规范中的「12 条 / 两个根」过期表述。 |
| F6 | verified | `guides/skill-docs-package.md:42` K9 明确技能目录 `MigrationRenameDir`、命令文件 `MigrationRename`；`:83` 守护措辞同步。 |
| F7 | verified | `design.md:31-37` 已写明「目标内容永不触碰；非受管历史宿主根不判定目标内容」，与 `updater.go:519/540-542` 的 `!IsManagedPath(item.To)` 分支一致。 |
| F8 | deferred | 用户自建同名目录仍会永久 Conflict（不删除、只报告）；design 已将其定为保守路径，不阻塞。 |
| F9 | deferred | `skills.json` 旧条目残留为既有缺口（safe-file-delete 同样如此）；本轮不扩大范围。 |
| F10 | deferred | 全仓 gofmt 的两个 HEAD 既有文件不干净；本任务改动文件 gofmt-clean。 |

### 新发现

#### F11 · major · core/internal/specrune/updater.go:520（已修复，待第 3 轮复核）

- 证据：`MigrationRename` 目标已存在的 DropSource 判据原为 `!IsTemplateModified(...)`。`IsTemplateModified`（`templatehash.go:200-205`）在 `os.ReadFile` 失败时**先**返回 false（=未改动），早于「清单没记过 → 保守判 true」的分支。于是一个读不到内容的普通文件（Unix `chmod 000`、Windows 独占占用）即使清单里没有任何记录，也会进入 DropSource 并被 `RemoveAll` 删掉——与 F1 同一根因的残余分支，违反 R2/R3「源未改动才删」。
- 修复：新增 `fileSourceSafeToDrop`（`updater.go:580-596`）：读取失败一律判否，且必须清单记过且哈希逐字节一致。`MigrationRename` 的 DropSource 与 `dirSafeToReplace` 的文件级判据都改走它。
- 回归测试：`TestFileSourceSafeToDropRequiresReadableManifestMatch`（`lifecycle_test.go:985`）覆盖「哈希一致 / 无清单 / 哈希不符 / 读失败」四支。
- 备注：`dirSafeToReplace` 对「清单有记录 + 文件不可读」也从「安全」收紧为「不安全」，方向保守。

#### F12 · major · core/internal/specrune/assets_install_test.go:242（已修复，待第 3 轮复核）

- 证据：`TestSkillRenameCoversAllInstallRoots` 的循环同时接受 `MigrationRename` 与 `MigrationRenameDir`，只断言三根齐全。把任一技能目录改名错登成文件级 `MigrationRename`，测试仍绿——K9 与 design §2 的「技能目录统一 rename-dir」没有被钉住。
- 修复：路径确认为技能根改名后追加类型断言，非 `MigrationRenameDir` 直接 `t.Errorf` 并跳过（`assets_install_test.go:256-263`）；注释说明该分支的后果。
- 验证（红→绿）：类型断言若落在路径过滤之前会误报 9 条命令/agent 文件，已移到 `cutSkillMigrationPath` 过滤之后；全量测试通过。
- 变异验证：把 `.agents/skills/specrune-spec-bootstrap` 条目临时改成 `MigrationRename`，测试红（类型 + `.agents` 落位双报错）；恢复后绿。

### 本轮验证命令

```
git diff --check                                  # 通过
./bin/specrune.exe specs --check                  # 通过（0 悬空引用）
cd core && go test ./... -count=1                 # 通过（cli 230.069s / specrune 75.787s）
cd core && go vet ./...                           # 通过
gofmt -l <11 个改动 Go 文件>                      # 无输出
```

### 额外核对

- DropSource 删除面：`dropMigrationSource` 只 `RemoveAll(From)` + 清 `From` 前缀清单键；`To` 从不写入。当前全部迁移的 `To` 都不在 `From` 子树内，不存在「删源连带目标」的路径。
- 目录源安全：`dirSafeToReplace` 先过 `dirHasUnscannedEntries`（符号链接 / 特殊文件 / 备份排除目录），再要求每个文件模板匹配或清单哈希未改动；空目录不构成数据丢失。
- 用户改动保护：`TestClassifyMigrationsRenameTargetExistsKeepsModifiedSource`、`...KeepsDirectorySource`、`...KeepsUnscannedSubdir`、`TestUpdateReportsMigrationConflictAtNoopExit`（第二轮 update 仍报告）均通过。
- 规范残留：`.specrune/spec`、README、`core/internal/cli/doctor.go`、`core/internal/specrune/doctor_skills.go` 已无「12 条 / 两个根 / spec-bootstrap 不自动删 / 技能改名用 MigrationRename」的现行表述；命中只出现在 `.specrune/sessions/`、任务归档与无关文案。

---

## 第 3 轮复核（2026-11-09）

- 范围：当前工作区 17 个未提交改动（16 个跟踪文件 + 本任务目录）、任务 prd/design 与 check.jsonl 五份规范。
- Candidate: **green**（本轮只写本文件，未改代码 / 规范 / 任务产物）。

### 旧发现状态

| id | 状态 | 本轮复核证据 |
|---|---|---|
| F1 | verified（R2） | `updater.go:509-512` 仍先要求文件级源是普通文件，否则 Conflict；`TestClassifyMigrationsRenameTargetExistsKeepsDirectorySource` 仍在并通过。 |
| F2 | verified（R2） | `dirSafeToReplace` 先过 `dirHasUnscannedEntries`（`updater.go:625`），再逐个文件验模板 / 清单哈希；`Test...KeepsUnscannedSubdir` 通过。 |
| F3 | verified（R2） | `manifestprune.go:291-296` 注释仍是三落位 + rename-dir + DropSource。 |
| F4 | verified（R2） | 三份规范文本一致：`cli-commands.md:135-137`、`cli-contract.md:197-199`、`directory-structure.md:125`。 |
| F5 | verified（R2） | `cli-commands.md:249-258` 27 条（channel 18 + 退役 9）；`:291-297` 补 `.claude` 的 skip-missing；`:316-319` 守护清单同步。 |
| F6 | verified（R2） | `skill-docs-package.md:42/:83` 区分技能目录 `MigrationRenameDir` 与命令文件 `MigrationRename`。 |
| F7 | deferred（R2，用户已接受保守路径） | `design.md:31-37` 与 `updater.go:519/540-542` 的非受管目标分支一致。 |
| F8 | deferred（R2） | 用户自建同名目录仍永久 Conflict；不删除、只报告。 |
| F9 | deferred（R2） | `skills.json` 旧条目残留属既有缺口。 |
| F10 | deferred（R2） | 两个 HEAD 既有文件不 gofmt-clean；本任务 11 个 Go 文件 gofmt 无输出。 |
| F11 | **verified** | `fileSourceSafeToDrop`（`updater.go:584-596`）四支行为：无清单记录 → false；读失败 → false；哈希不符 → false；普通文件且哈希一致 → true。`TestFileSourceSafeToDropRequiresReadableManifestMatch`（`lifecycle_test.go:988-1007`）逐支断言。`ClassifyMigrations` 的 `MigrationRename` DropSource（`:509-520`）仍是「普通文件 + targetSafe + fileSourceSafeToDrop」，`dirSafeToReplace` 的文件级判据（`:640`）同源。未见过度删除或漏删。 |
| F12 | **verified** | `TestSkillRenameCoversAllInstallRoots`（`assets_install_test.go:242-283`）在 `cutSkillMigrationPath` + 同根过滤之后才做 `m.Type != MigrationRenameDir` 断言（`:261-264`），不会误报命令 / agent 文件；live 技能仍需三个技能根齐全。全量测试通过。 |

### 新发现

#### F13 · minor · .specrune/spec/guides/skill-docs-package.md:42（deferred）

- 证据：K9 的守护列写「`TestContinueRenameMigrationsRegistered`（命令文件六个落位）」。该测试覆盖六个安装落位 = 三个技能根 + 三个命令文件；同文件 `:83` 已正确写作「三个技能根用 `MigrationRenameDir`、三个命令落位用 `MigrationRename`」。当前文字把「六个落位」误挂到「命令文件」上。
- deferred：纯规范措辞，不影响实现、测试与验收；主会话可在后续 spec 更新时顺手修正（修正后需一轮新复核），本轮不阻塞。

### 本轮验证

- `fileSourceSafeToDrop`：见 F11 四支；`dirSafeToReplace` 仍先匹配当前模板（`updater.go:634-639`）再退回清单哈希（`:640`），因此「模板匹配但无清单」的旧目录仍判安全（对目标目录有效；旧源目录通常没有对应模板键，仍要求清单哈希）。未回退既有语义。
- `dirHasUnscannedEntries`（`updater.go:650-672`）：符号链接 / 特殊文件（`!e.Type().IsRegular()`）、命中 `BackupExcludePatterns` 的子目录（逐层 `ShouldExcludeFromBackup`）、不可读目录（`os.ReadDir` 错误）均判不安全，与 `collectFilesWith` 的跳过面一一对应。当前资产中的技能子目录只有 `agents` / `assets` / `references`，不命中任何备份排除模式，不会误判正常技能目录。
- 规范残留复查：现行 `.specrune/spec`、README、两处 doctor 文案中不再有「spec-bootstrap 不自动删 / 两个根 / 12 条 / 技能改名一律 MigrationRename」的表述；命中的「不自动删除」只针对全局私有技能目录（PRD Out of Scope）与无关条目。
- `prd.md` R1-R9 与 `design.md` §1-§6 的实现对照：DropSource 执行顺序 / 计数 / CLI 打印 / unknown 版本提示均一致；`MigrationsForVersion("unknown")` 仍返回空，历史源检查由 `CollectOrphanedMigrations` 承担。
- 残留风险（不阻塞）：`MigrationDelete` 分类仍用 `IsTemplateModified`（`updater.go:558-563`），读失败会按「未改动」进 Auto；当前 `AllMigrations()` 没有任何 `MigrationDelete` 条目，不可达，属未来新增删除迁移时需补的闸门。

### 验证命令

```
git diff --check                                  # 通过
./bin/specrune.exe specs --check                  # 通过（0 悬空引用）
cd core && go test ./... -count=1                 # 通过（2121 tests / 8 packages）
cd core && go vet ./...                           # 通过
gofmt -l <11 个改动 Go 文件>                      # 无输出
```
