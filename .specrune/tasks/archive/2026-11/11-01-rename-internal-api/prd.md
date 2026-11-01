# 内部 API 与输出文案改名

## Goal

把 Go 内部命名与用户可见输出里指代**本工具**的 `trellis` 全部改为语义准确的新名。上游遗留（`.trellis` 目录、`trellis-session:` journal 标记、`@mindfoldhq/trellis` 装的 `trellis-*` 文件、旧二进制名、上游产品名 `Trellis`）一律保留。

## Confirmed Facts

- `LegacyTrellisCleanup`（`core/internal/specrune/legacycleanup.go:50`）删的是上游 `trellis-*` 装配，但函数名里的 Trellis 是本工具历史名，可改为 `LegacyCleanup`。
- `removeTrellisPrefixed`（同文件 `:67`）按文件名前缀 `trellis` 识别上游文件；**函数体里的 `"trellis"` 字面量必须保留**，只改函数名。
- `TrellisGitignore`（`core/internal/specrune/scaffold.go:587`）返回 `.specrune/.gitignore` 内容；内容首行注释 `# Trellis: ...` 是本工具生成的文案。
- `SafeTrellisPathsToAdd`（`core/internal/specrune/session.go:500`）返回可安全 `git add` 的路径；`isTrellisPath`（`core/internal/cli/lifecycle.go:1087`）判断路径是否在 `DirWorkflow` 下。
- `collectUncommittedTrellisData`（`core/internal/cli/lifecycle.go:851`）、局部变量 `trellisAbs`、测试变量 `trellisOrphan` / `trellisDir` 都是本工具自有命名。
- 输出文案 `[Trellis: ...]` / `[Trellis] ...` 在 `context.go:121/125/129/461/470/910/983`；`compile_research_stale_test.go:80` 与 `cli/context_budget_test.go:15` 有对应断言。
- `context.go:284` 的错误文案「这不是一个 Trellis 项目」指当前目录没有 `.specrune`，应改为 SpecRune。
- `speccheck_test.go:974` 的 `trellis/speccheck.go:...` 是判据④的**正例**，必须指向真实文件；`platform_registry_test.go:52/57` 的注释仍写 `.trellis`，与 `DirWorkflow=".specrune"` 不符。
- 保留项：`import_flow.go` / `import_flow_test.go` 里「上游 Trellis 项目」「不是 Trellis 项目」的诊断文案（import 的语义就是识别上游）、`workflowtemplates.go:3` 的「上游 `trellis workflow` 命令」、`active.go:126` 的「Snow 为 Trellis 准备」、`parity_test.go:227` 的「上游 Trellis 输出」、`timeline_test.go:36` 的 `<!-- trellis-session: -->`、`undistributed_test.go` 的 `trellis-check.md`（旧版安装残留识别）。

## Requirements

1. **函数/变量改名**：
   - `LegacyTrellisCleanup` → `LegacyCleanup`
   - `removeTrellisPrefixed` → `removeUpstreamPrefixed`
   - `TrellisGitignore` → `DefaultGitignore`
   - `SafeTrellisPathsToAdd` → `SafePathsToAdd`
   - `isTrellisPath` → `isWorkflowPath`
   - `collectUncommittedTrellisData` → `collectUncommittedData`
   - 局部变量 `trellisAbs` → `workflowAbs`、`trellisDir` → `workflowDir`
   - 测试变量 `trellisOrphan` → `managedOrphan`
2. **输出文案**：`[Trellis: …]` / `[Trellis] …` → `[SpecRune: …]` / `[SpecRune] …`；`context.go:284` 的「这不是一个 Trellis 项目」→「这不是一个 SpecRune 项目」。
3. **生成内容**：`DefaultGitignore()` 首行注释 `# Trellis: …` → `# SpecRune: …`；`gitattributes_test.go` 的断言同步。
4. **注释与示例**：`platform_registry_test.go` 的 `.trellis` 注释改 `.specrune`；`speccheck_test.go` 的判据④示例 `trellis/speccheck.go` → `specrune/speccheck.go`；`cli/context_budget_test.go` 的回归注释同步新前缀。
5. **保留上游识别字面量**：`legacycleanup.go` 的 `strings.HasPrefix(e.Name(), "trellis")`、`name == "trellis" || name == "trellis.exe"`、`legacyHookScripts`；`.trellis` 路径；`trellis-session:`；`trellis-check.md`；上游产品名 `Trellis`。

## Acceptance Criteria

- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .` 全绿
- [ ] `git grep -nE '\b[A-Za-z_]*[Tt]rellis[A-Za-z_]*' -- core/` 只剩白名单：`.trellis` 路径、`trellis-session:`、`trellis-check.md`、上游产品名 `Trellis`、`@mindfoldhq/trellis`、`10-02-trellis`、`commands/trellis/`、`legacycleanup.go` 的上游前缀/二进制识别、`legacycompat.go` 的 legacy 常量、`trellis.full` / `trellisVersion`
- [ ] 输出前缀不再出现 `[Trellis`（`git grep -n '\[Trellis' -- core/` 为空）
- [ ] `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 与 `go test -count=1 ./internal/specrune/ ./internal/cli/ ./internal/mem/` 全绿

## Out of Scope

- 协议与持久化字面量（已完成：`11-01-rename-protocol-persistence`）
- 嵌入资产、安装副本、清单哈希、规格同步（`11-01-sync-assets-specs`）
- `import` 命令里指上游 Trellis 的诊断文案与产品名

## Open Questions

- 无
