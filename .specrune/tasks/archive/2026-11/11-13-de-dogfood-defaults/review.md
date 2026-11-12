# Review ledger

## Findings

### F1 · major · core/internal/specrune/scaffold.go:105 (also .specrune/config.yaml:79)
Evidence: 改动后的产品扫描面只有 `.specrune/spec/**`（`CheckSpecRefs` 只遍历 `ListSpecs`，不再调用 Go 注释扫描），但配置模板与仓库配置仍写着「The specs --check gate scans .specrune/spec/** plus Go comments under the source roots.」。实现只删了 `spec_check.source_roots` 示例键，没删这句描述；它既是对用户错误的扫描面说明，也是 `source_roots` 概念在配置模板/仓库配置中的残留。
- R1 open: 核对 `.specrune/config.yaml:79-80` 与 `core/internal/specrune/scaffold.go:105-106`，两句均与 `CheckSpecRefs` 实际行为矛盾；`rg "source roots|Go comments under"` 仅命中这两处产品文案。
- Fix1 fixed: 两处改为「The specs --check gate scans .specrune/spec/**.」并保持后两行自动修复描述不变；`git diff --check` 通过。(needs a fresh round)
- R2 verified: `.specrune/config.yaml:79-84` 与 `core/internal/specrune/scaffold.go:105-110` 均只写扫描 `.specrune/spec/**`，`spec_check:` 示例只剩 `auto_commit`；全仓（排除任务工件与归档）检索 `source roots|Go comments under|plus Go comments` 无产品命中。

### F2 · major · core/internal/specrune/speccheck_gate_test.go:466
Evidence: 原先 `TestSpecCheckGateGoReqMarkerIsRed` 与 `TestGoCommentScanningCoversBlockAndTrailing` 都经 `CheckSpecRefs` 断言 Go 注释扫描；改动后两者直接调用 `checkGoSourceAnchorsInRoot`，产品路径不再有任何测试断言「Go 注释不进 `specs --check`」。如果未来把 `checkGoSourceAnchors` 重新接回 `CheckSpecRefs`，现有测试仍会全绿，违反验收标准「`specs --check` 不扫描 Go 源码根；有 Go 项目与无 Go 项目的检查面一致」。
- R1 open: 两个测试均改为直接调用 helper（`speccheck_gate_test.go:466`、`speccheck_test.go:1027`），没有保留产品入口断言；删除的 `TestCheckWithoutCoreDirAndNoConfig` 也不覆盖这一点。
- Fix1 fixed: 新增 `TestCheckSpecRefsDoesNotScanGoComments`（`core/internal/specrune/speccheck_test.go:988`）：在 `core/internal/foo/foo.go` 注释里写悬空 `req:scope#go-comment-ghost`，断言 `CheckSpecRefs` 不报；把扫描重新接回产品路径会让它变红。定向测试与 `go test ./...` 均通过。(needs a fresh round)
- R2 verified: `core/internal/specrune/speccheck_test.go:990-1005` 的 `TestCheckSpecRefsDoesNotScanGoComments` 在夹具 `core/internal/foo/foo.go` 写入悬空 `req:scope#go-comment-ghost` 并断言 `CheckSpecRefs` 不报；`speccheck_gate_test.go:452` 负例与 `:478` 真实仓库正例仍经测试专用 `checkGoSourceAnchorsInRoot`（`speccheck_test.go:1553`）覆盖。定向测试和 `go test ./...` 通过。

### F3 · minor · .specrune/spec/consistency.md:134
Evidence: 覆盖率裁决表第 4 行仍写「Go 侧「文档限定」的裸 `§N` | 做（限定 Go 侧） | 注释里明确命名 backend 规范的裸 `§N` 收敛为 `req:backend/<file>#<slug>`」。Go 注释扫描已整体移出产品 `specs --check`（同表第 1 行已标「已退役」；:48 的扫描面段落也明确写了不属于产品扫描面），这一行的「做」仍会被读成产品覆盖，和新的扫描面叙述不一致。
- R1 open: 规范正文属于 spec 树；check 角色不编辑 spec，仅报告。权威扫描面段落（`.specrune/spec/consistency.md:48`）已正确，本行只需把「做（限定 Go 侧）」改成「本仓库书写约定（不进产品扫描面）」之类的措辞。
- R1 deferred: 纯规范措辞/叙述一致性问题，不影响代码或验收行为；交主会话决定是否随本次 spec update 一并修正。
- R2 verified: `.specrune/spec/consistency.md:134` 已改为「本仓库书写约定」并明写「不进产品 `specs --check` 扫描面」；`:48` 的扫描面段落与 `:131` 的「已退役」表述一致，`specs --check` 通过。

## Rounds

### Round 1 — 2026-11-13
Diff: working tree vs HEAD（21 个已修改文件；任务目录未跟踪）
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none（首轮）
Notes:
- 已核对 `CheckSpecRefs` 产品路径：`speccheck.go` 不再调用 `checkGoSourceAnchors`（该函数已删除）；`checkGoSourceAnchorsInRoot` 未导出，仅被 `speccheck_test.go:1027`、`speccheck_gate_test.go:466,483` 使用，未进入 CLI。临时仓库探针（`core/foo.go` 注释写悬空 `req:scope#nope`）跑 `specs --check` 退出 0、无 anchor-ref，确认产品面不扫描 Go 注释。
- `source_roots` / `GoSourceRootRel` / `SpecCheckSourceRoots` 在代码、配置模板、`.specrune/config.yaml`、`.specrune/spec/**`、技能资产中均无命中；仅 `.specrune/tasks/archive/2026-10/...` 的历史 PRD 保留旧描述，属冻结历史。
- 本仓库 Go 注释守护正反两面均通过：`TestSpecCheckGateRepoGoCommentsAreGreen`（真实 `core/**/*.go` 绿）与 `TestSpecCheckGateGoReqMarkerIsRed`（夹具悬空红）；新增的产品路径反向测试也通过。
- 技能资产逐字节一致：`.agents/skills`、`core/internal/specrune/assets/skills`、`plugins/claude/skills` 各 30 个文件 SHA256 全部相同；CLI 帮助文本与技能文档中无 `core/internal/...`、`desktop-remote-terminal` 示例（`core/internal/cli` 非测试源码检索无命中）。
- `.specrune/spec/consistency.md:48` 的扫描面描述与代码一致，未发现「默认 core/自动发现」旧叙述；剩余为 F3 的表格行。
- 全量验证：`go test ./...`、`go vet ./...`、`golangci-lint run ./...`（0 issues）、`go run ./cmd/specrune specs --check` 全部通过；`git diff --check` 干净。
- 残余风险（均在本任务明确验收面之外，记录备查）：`plugins/{pi,opencode,claude,dsh,codex}/agents/specrune-research.*` 仍以 `core/internal/specrune/context.go` 作为证据卡示例（属 agent 模板，不是技能/CLI 帮助）；`core/internal/specrune/doctor_skills.go:192` 的运行时告警仍把用户指向 `core/internal/specrune/assets/skills/...`（不是帮助文本）；gitignored 的 `dist/npm/specrune-claude/skills` 副本仍是旧文案，假定由发布构建重新生成。
- 可选卫生项（非 finding）：`checkGoSourceAnchorsInRoot` / `goCommentsInFile` 仍在生产文件 `speccheck.go` 中，虽未导出且仅测试调用；若迁到 `_test.go`，可让产品文件不再引入 `go/scanner`、`go/token`。

### Round 2 — 2026-11-13
Diff: working tree vs HEAD（27 个已修改文件；任务目录未跟踪）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3
Notes:
- 产品面：`speccheck.go` 只 import `fmt/os/path/filepath/regexp/sort/strings`，不再有 `go/scanner`、`go/token`；`checkGoSourceAnchors` 已删除，`checkGoSourceAnchorsInRoot` / `goComment` / `goCommentsInFile` 仅存在于 `speccheck_test.go:1553-1624`。`go/token` 仅剩 `specassert.go` 的断言解析用途（产品既有功能，与本扫描无关）。
- 配置与配置模板：`scaffold.go:105`、`.specrune/config.yaml:79` 均只声明 `.specrune/spec/**`；`source_roots` / `GoSourceRootRel` / `SpecCheckSourceRoots` / 自动发现逻辑在产品代码、配置模板、仓库配置、`.specrune/spec/**` 中无命中（仅任务 PRD/review 与 archived 历史保留）。
- 测试正反两面：`TestSpecCheckGateRepoGoCommentsAreGreen`（真实 `core/**/*.go` 绿）、`TestSpecCheckGateGoReqMarkerIsRed`（夹具悬空红）、`TestCheckSpecRefsDoesNotScanGoComments`（产品入口不扫 Go 注释）均通过；`TestGoCommentScanningCoversBlockAndTrailing` 仍覆盖整行/行尾/块注释且排除字符串字面量。
- 资产与文案：`.agents/skills`、`core/internal/specrune/assets/skills`、`plugins/claude/skills` 各 30 个文件 SHA256 全部一致；五宿主 research 模板统一为 `internal/service/context.go`；技能资产与 CLI 帮助无 `core/internal`/`desktop-remote-terminal`（`plugins/dsh/panel/README.md:48` 的 `core/internal/specrune/dshplatform/panel/` 是既有迁移说明，非技能/帮助文本，未改）；`doctor_skills.go:192` 告警改为指向 `specrune update` 与宿主技能路径。
- 全量验证：`go test ./...` 退出 0；`go vet ./...` 退出 0；`golangci-lint run ./...` 0 issues；`go run ./cmd/specrune specs --check` 退出 0（55 文件）；`git diff --check` 退出 0。
- 非 finding（nit）：`speccheck_test.go:1030` 的「都必须在闸门内」措辞在 Go 扫描移出产品闸门后略含糊，但测试已直接调用测试专用 helper，且同文件开头已注明非产品面；纯文案，不影响行为。
