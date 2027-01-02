# Review ledger

任务：01-02-extract-spec-context（抽出 internal/spec 上下文包）
分支：refactor/extract-spec-context，diff 基线 HEAD（4c461946），改动全在工作区（46 个已跟踪文件 + 未跟踪 core/internal/spec/）。

## Findings

### F1 · minor · core/internal/spec/spec.go:1-21
Evidence: HEAD 的 `core/internal/specrune/spec.go:1-36` 是 specrune 的包级文档，逐项列出本仓对齐的**全部** `.specrune/` 磁盘格式（`config.yaml` / `.version` / `.developer` / `workflow.md` / `tasks/<task>/{task.json,prd.md,design.md,implement.md,implement.jsonl,check.jsonl,research/*.md}` / `archive/` / `sessions/<id>.md` / `.runtime/sessions/<key>.json`，并说明 `workspace/` 与 `scripts/` 已退役）。该文件整体迁入 `core/internal/spec` 后，包级文档被改写为只描述规范子树，这 30 行格式清单**没有搬到 specrune 剩下的包级文档**（`core/internal/specrune/active.go:1` 的 `// Package specrune —— 活跃任务解析。` 不含它）；全仓非测试 Go 源码里已搜不到 `.specrune/.developer` 之类的清单（`grep -rn "对齐的格式\|\.specrune/\.developer" --include=*.go internal/{spec,specrune,disk}` 零命中）。行为、JSON tag、磁盘格式均无变化，属文档信息丢失。
- R1 open: 记录为 minor。建议父会话在 fix pass 里补回（在 `core/internal/specrune` 新增 `doc.go`，或并入 `active.go` 的包级注释）；不在本轮修（本轮只读，且这不是行为缺陷）。
- R1 deferred: doc-only，无行为影响；不阻塞 Candidate，由父会话决定是否顺手补回。

### F2 · minor · core/internal/specrune/speccheck_gate_test.go:801-889
Evidence: `findProblems`（:801）、`checkGoSourceAnchorsInRoot`（:818）、`goComment`/`goCommentsInFile`（:871）约 90 行 dogfood 夹具，与 `core/internal/spec/speccheck_test.go:62,1901,1954` 逐字重复。design 决策 7 只论证了 `writeSpecFile`/`writeFileT` 的 10 行重复（「真实重复只有这一个」），这处规模更大；两副本一旦漂移，「仓库 Go 注释 req: 标记」的判据会出现两套口径。缓解事实：两份都由 `spec.*` 导出 API 组装（`IsGateExcluded`/`ReqMarkerRe`/`AnchorTargetExists`），判据本身没有分叉；且 Go 测试按包编译、design 已否决共享 testutil 包，去重只能靠把该 dogfood 助手放进 spec 的导出测试面，代价更差。
- R1 deferred: 结构性重复，去重代价高于收益；如需收敛，下一步是让 spec 侧只保留 fixture 用的最小函数、specrune 侧保留仓级 dogfood 版本（本任务范围外）。

### F3 · minor · core/internal/disk/paths.go:374,387
Evidence: 新导出的 `disk.RepoRelative` / `disk.FileExists` 没有直接单测（`ls core/internal/disk/*_test.go` 为空，该包目前零测试文件）。两者是 HEAD `specrune/session.go:178-190` 与 `specrune/task.go:620-623` 的逐字搬移（diff 仅包限定符变化），覆盖面来自 30 处调用方的既有测试。
- R1 deferred: 该包此前无任何测试文件，为两个搬移助手新建首个测试文件属超范围；建议后续给 `internal/disk` 建测试时一并补 `RepoRelative` 的「仓库外返回 ""」分支。

### F4 · nit · core/internal/spec/speccheck.go:788-791
Evidence: `FenceState` 导出时只导出 `Length` 字段，`char` 保持未导出；唯一外部消费者 `core/internal/specrune/agenttext_gate_test.go:195` 只用 `f.Length == 0` 判「是否在围栏外」。导出面可以更小：加一个 `InFence() bool`（或 `Open() bool`）方法而不是把内部长度字段变公开。
- R1 deferred: nit，纯导出面口味；不改也能工作，且 `Length` 的语义（开栏标记长度）已写在类型注释里。

### F5 · nit · core/internal/specrune/task.go:621-624
Evidence: 新增私有 `pathExists`（`os.Stat` 成功即可，目录也算存在）与 `core/internal/spec/speccheck.go:1097-1100` 逐字重复 4 行。语义核对无误：`store.go:1393` 与 `legacymigrate.go:110,141` 原先解析到 spec 包那份（目录算存在），迁包后解析到这份，判据一致，没有翻转。选择复制而不是导出 `spec.PathExists`，与「导出面最小」一致。
- R1 deferred: nit，4 行重复换取不扩大导出面，可接受。

## Rounds

### Round 1 — 2026-11-08
Diff: working tree vs HEAD（4c461946）
Reviewer: specrune-check（fresh check，只读；唯一写入 = 本 review.md）
Candidate: green
Verdict: green（主会话确认：无 blocker/major，F1-F5 均 minor/nit 且已 deferred）
New: F1, F2, F3, F4, F5（全部 minor/nit，deferred）
Verified: none（首轮，无历史 finding）

核对记录（逐项对 prd/design/check.jsonl）：

- **搬移是纯搬移**：9 个源文件（spec/speccheck/specfix/specassert/specverify/specimpact/spectemplates/terms/appendix）与 HEAD 逐文件 diff，除 `package specrune → package spec`、包级文档改写、`disk.RepoRelative`/`disk.FileExists` 限定符外，只有导出化改名（`firstHeading→FirstHeading`、`isGateExcluded→IsGateExcluded`、`reqMarkerRe→ReqMarkerRe`、`reqAnyRe→ReqAnyRe`、`anchorTargetExists→AnchorTargetExists`、`specRefCandidates→SpecRefCandidates`、`fileHasAnchor→FileHasAnchor`、`fenceState→FenceState`、`fenceLine→FenceLine`、`splitAppendix→SplitAppendix`、`appendixDeferred→AppendixDeferred`、`appendixNotice→AppendixNotice`、`resolveSpecProjectType→ResolveSpecProjectType`、`resolvePkgSpecProjectType→ResolvePkgSpecProjectType`、`writeSpecDocs→WriteSpecDocs`），无逻辑、文案、JSON tag、错误消息改动。
- **导出面**：15 个新导出符号全部有 spec 包外的调用方（cli/context.go、cli/init_preview.go、cli/misc.go、specrune/{context,scaffold,packages,research_navigation,store}.go、agenttext_gate_test.go、compile_appendix_test.go、speccheck_gate_test.go、review_mutation_gate_test.go），无冗余导出。
- **无兼容别名/转发函数**：`grep` specrune/cli 内 `type|var|const X = spec.*` 与 `func ... { return spec.* }` 零命中；`ListSpecs`/`SnapshotAppendix`/`SpecProjectType`/`CheckSpecRefs`/`IsExampleRef`/`SanitizePkgName` 等在 specrune 侧已彻底移除（HEAD 定义已删，新位置唯一）。
- **依赖方向**：`go list -f '{{join .Imports "\n"}}' ./internal/spec` = 标准库 + `specrune/internal/{config,disk}`（含既有 `golang.org/x/text`）；`direction_test.go` 增 `cli → spec`、`specrune → spec`；`spec: {config, disk}` 未加边。spec 包测试文件不 import 任何上下文包。
- **尺寸门禁**：spec 非测试源合计 3702 行（≤7000），最大文件 `speccheck.go` 1100 行（≤1200）；`size_test.go` 未改，spec 未被加入豁免表。
- **测试账**：`core/internal/spec` 11 个 `_test.go`（10 迁入 + `fixtures_test.go`）；`internal/specrune` 119、`internal/archtest` 3、`internal/cli` 87；全仓 `^func Test` 计数工作区 1837 == HEAD 1837（`git grep -h "^func Test" HEAD -- 'core/**/*_test.go'`）。
- **测试拆分**：`spectemplates_test.go` 拆为 5（spec：SpecIndexLinksResolve / SpecDocsContainNoSpliceJunk / ParseSpecProjectType / SanitizePkgName / SpecTemplatesCarryGuards）+ 6（specrune：SpecFileSetPerProjectType / SpecDocsAreLF / SpecDocsNeverOverwriteUserEdits / MonorepoPerPackageSpecType / MonorepoConfigIsAppendedNotRewritten / FreshInitPassesSpecCheck）。`TestSpecTemplatesCarryGuards` 由「走盘」改为直接遍历 `SpecDocsForLayer`，与 `WriteSpecDocs` 的写集等价（`writeSpecDocs` 只写 `SpecDocsForLayer` 的产出，init 不写 guides），未丢覆盖面。迁入的 9 个测试文件 diff 只有包名与导出符号改名。
- **夹具**：`fixtures_test.go` 的 `writeSpecFile`/`writeFileT` 与 HEAD `compile_admission_test.go:49` / `monorepo_test.go:10` 逐字一致。
- **Taskfile 闸门**：`Taskfile.yml:97` 仍为 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`，未改；所有 `TestSpecCheckGate*` 仍在 specrune。
- **3 个规格文件**：`consistency.md`（IsExampleRef / pathExampleReason 指向 `core/internal/spec/speccheck.go`、`FenceState`/`fencedLines` 段、`eachIndexTable`/`indexListRows` 指向 `core/internal/spec/spec.go`、围栏守护测试指向 `core/internal/spec/speccheck_test.go`）、`spec-assertion.md`（`isLineAnchorPath` 指向 `core/internal/spec/speccheck.go`）、`write-time-conflict.md`（`TestSupersedesLineAnchorIsChecked` 指向 `core/internal/spec/speccheck_test.go`）——逐条对源码核实，符号与文件都对得上。
- **遗留旧路径 = 5 处**（与 prd Out of Scope「留下 5 处旧路径由 01-02-retire-specrune-package 统一处理」相符，不计 finding）：`architecture.md:8` 组件段仍把「规范索引」写在 specrune 名下；4 条 `验证：go test ./internal/specrune（…）` 仍指已迁入 spec 的测试（`consistency.md:49`、`consistency.md:106`、`core/disk-format.md:43`、`write-time-conflict.md:111`）。`check.jsonl` 点名的 `core/directory-structure.md` 未改，核对后无需改（它只说「导入方向由 direction_test.go 的允许表守护」，未抄表内容）。
- **未跑的长耗时项**：全量 `go test ./...`、`go vet ./...`、`golangci-lint`、`task build` 沿用主会话已核实结果（本轮按要求避开本机 git 子进程偶发挂起拖死的长命令）。

本轮实际执行的命令与结论：

| 命令 | 结果 |
|---|---|
| `specrune context compile --role check --task 01-02-extract-spec-context --json` | 通过，context 非空 |
| `go test -count=1 -timeout 180s -run 'TestSourceFileSizeLimit\|TestPackageSizeLimit\|TestInternalImportDirection\|TestOnlyOneGoModule' ./internal/archtest` | ok 0.120s |
| `go test -count=1 -timeout 180s -run 'TestSplitAppendix\|TestFileHasAnchorSharesFenceState\|TestParseSpecProjectType\|TestSanitizePkgName\|TestSpecTemplatesCarryGuards\|TestSpecIndexLinksResolve' ./internal/spec` | ok 0.079s |
| `go test -count=1 -timeout 180s -run 'TestSpecCheckGateNamesMatchRunnerRegex\|TestSpecCheckGateIsGreen$\|TestSpecCheckGateExcludesHistoryTrees\|TestSpecCheckGateGoReqMarkerIsRed' ./internal/specrune` | ok 0.342s |
| `go list -f '{{join .Imports "\n"}}' ./internal/spec` | 仅 stdlib + config + disk |
| `gofmt -l core/internal/{spec,specrune,cli,disk,archtest}` | 空 |
| `git diff --cached --name-only` | 空（无暂存文件） |
| 逐文件 diff（HEAD vs 工作区，9 源 + 9 测试 + spectemplates 两侧） | 仅改名/限定符/文档 |
| `git grep -h "^func Test" HEAD -- 'core/**/*_test.go' \| wc -l` | 1837（工作区同为 1837） |
