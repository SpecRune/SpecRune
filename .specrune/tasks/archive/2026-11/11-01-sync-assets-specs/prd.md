# 宿主资产、规格同步与全量回归

## Goal

把前两步（协议/持久化字面量、内部 API 与文案）的改名同步到嵌入资产、安装副本、生成模板与规格，刷新受管文件哈希，并跑全量回归。完成后，除上游遗留白名单外，仓库内不再出现 `trellis` 字样。

## Confirmed Facts

- 需要同步的嵌入资产：`core/internal/specrune/piplatform/extension.ts`（`TRELLIS_CONTEXT_ID` 与 `trellis.*` 注释）、`ocplatform/plugin.ts`、`dshplatform/plugin.js`（`INJECTION_SENTINEL`）、`dshplatform/dispatch_role.test.mjs`、`piplatform/testdata/e2e/harness.mjs`。
- 对应安装副本：`.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts`。仓库内 `git grep -ln 'TRELLIS_\|trellis-hook-injected'` 只命中这两个副本（agents/skills 副本无命中）。
- 生成模板：`.specrune/workflow.md:27` 的 `TRELLIS_DEVELOPER`、`.specrune/config.yaml:95` 的 `skip_keyword` 注释示例（`DefaultConfigYAML()` / `DefaultWorkflowMD()` 的产物）。
- 规格里仍引用旧名：`cli-contract.md`（12 处）、`backend/injection-chain-impl.md`（5 处）、`subagents.md`（3 处）、`engineering.md`、`naming-review.md`、`architecture.md`、`backend/ipc-protocol.md`、`guides/codex-dispatch-consistency.md`、`guides/quality-guidelines.md`、`injection-chain.md`、`injection-runtime.md`、`sessions-memory.md`。
- 第一步已建立 `core/internal/specrune/legacycompat.go`：旧名只读常量集中地。
- 第二步已把输出前缀改为 `[SpecRune]`，内部 API 去掉 `Trellis` 字样。

## Requirements

1. **嵌入资产同步**（源与安装副本逐字节一致）：
   - `piplatform/extension.ts` ↔ `.pi/extensions/specrune/index.ts`：`TRELLIS_CONTEXT_ID` → `SPECRUNE_CONTEXT_ID`；`trellis.InjectionSentinel` / `trellis.EnvContextID` 注释改为新名。
   - `ocplatform/plugin.ts` ↔ `.opencode/plugins/specrune.ts`：`INJECTION_SENTINEL` 改 `<!-- specrune-hook-injected -->`。
   - `dshplatform/plugin.js`：`INJECTION_SENTINEL` 改新值；`dispatch_role.test.mjs`、`piplatform/testdata/e2e/harness.mjs` 的断言同步。
   - 资产里的注入/检测逻辑要**新旧双认**（与 Go 侧一致），不能只写新值就丢掉旧块识别。
2. **生成模板**：`DefaultConfigYAML()` 的 `skip_keyword` 示例改 `no-specrune`；`DefaultWorkflowMD()` 的开发者覆盖说明改 `SPECRUNE_DEVELOPER`（用常量生成，别硬编码）。
3. **规格同步**：
   - `cli-contract.md` 的环境变量表：`SPECRUNE_*` 归「本工具自有（权威）」，`TRELLIS_*` 归「legacy 兼容读（只读）」。
   - `injection-chain-impl.md`：哨兵改新值并写明「旧哨兵只读识别」；默认跳过词改 `no-specrune`，旧词说明保留。
   - `engineering.md` / `naming-review.md`：把「协议名沿用旧名」的表述改为「上游遗留名保留（`.trellis`、`trellis-session:`、上游文件/二进制前缀）；本工具协议已改 specrune，旧名只读兼容」。
   - `architecture.md` / `backend/ipc-protocol.md`：`SPECRUNE_PLATFORM` 权威、`TRELLIS_PLATFORM` 只读兼容的优先级说明。
   - `subagents.md` / `injection-chain.md` / `injection-runtime.md` / `sessions-memory.md` / `guides/*`：正文引用的旧名改新名，兼容说明保留一处。
4. **哈希刷新**：把所有被改动的受管文件（嵌入资产对应的安装副本、安装副本里的 agents/skills/commands 若有改动）在 `.specrune/.template-hashes.json` 里的记录按 `ComputeHash`（CRLF→LF 后 SHA256）刷新；JSON 形状与键序不变。
5. **测试与回归**：
   - `platform_test.go` / `active_test.go` / `session_add_test.go` 等仍用旧名构造场景的测试，改成新名为权威、旧名兼容的成对用例；旧名兼容用例显式标注 legacy。
   - `breadcrumb_skip_test.go` 的 `no-trellis` 用例保留（它测旧词兼容），但新增 `no-specrune` 默认词用例。
   - 全量测试、spec 闸门、build/vet/gofmt。

## Acceptance Criteria

- [ ] 嵌入源与安装副本逐字节一致（`piplatform/extension.ts` ↔ `.pi/extensions/specrune/index.ts`、`ocplatform/plugin.ts` ↔ `.opencode/plugins/specrune.ts`）
- [ ] `.template-hashes.json` 里所有本次改动的受管文件哈希与工作区一致（用 `ComputeHash` 复算）
- [ ] `.specrune/spec/` 里 `TRELLIS_*` 只出现在「旧名只读兼容」说明处；`no-trellis` 只在兼容说明与兼容测试里
- [ ] `.specrune/workflow.md` 与 `.specrune/config.yaml` 的生成模板不再写旧名
- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .`、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、`go test -count=1 ./...` 全绿
- [ ] 残留 grep 只剩白名单：`.trellis` 路径、`trellis-session:`、`trellis-check.md` 等上游文件识别、上游产品名 `Trellis`、`@mindfoldhq/trellis`、`10-02-trellis`、`commands/trellis/`、旧二进制名、`legacycompat.go` 的 legacy 常量

## Out of Scope

- 前两步已完成的 Go 侧协议与 API 改名
- 上游遗留本身的改名（`.trellis` 目录、`trellis-session:` 标记、上游文件前缀识别）
- 已归档任务与 session 历史记录里的旧名

## Open Questions

- 无
