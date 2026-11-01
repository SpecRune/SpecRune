# 删除 legacy 兼容层

## Goal

按用户决策硬切：删除 `core/internal/specrune/legacycompat.go` 及全部旧名只读兼容。除上游遗留白名单外，代码与资产里不再出现任何 trellis 字样。

## Confirmed Facts

- `legacycompat.go` 承载：5 个 `TRELLIS_*` 旧环境变量常量、旧哨兵 `<!-- trellis-hook-injected -->`、旧跳过词 `no-trellis`、`trellis.full`、`trellisVersion`、`_trellis_platform`/`trellis_platform` 旧平台键，以及 `LookupEnvCompat`/`lookupEnvCompat` 辅助。
- 兼容读取点：`paths.go`（`Developer`）、`platform.go`（`DetectPlatform`、`hasExplicitIdentity`）、`active.go`（`ResolveContextKeyFull`、`detectPlatform`）、`sessionrecord.go`、`cli/misc.go`（init 开发者解析）、`cli/lifecycle.go`（两个旁路开关）、`cli/context.go`（跳过词遍历）。
- `ablationstore.go` 有只读字段 `LegacyTrellisVersion json:"trellisVersion,omitempty"` 与 `normalizeAblationState` 归一函数。
- `context.go` 的 `HasInjectionSentinel` / `TrimInjectionSentinelPrefix` 双认新旧哨兵；`mem/platform_dsh.go` 复用它们。
- 宿主资产（`piplatform/extension.ts`、`ocplatform/plugin.ts`、`dshplatform/plugin.js` 及安装副本）在上一任务已同步为新名——硬切后宿主与 Go 一致，无中间态问题。

## Requirements

1. **删除** `legacycompat.go`、`legacycompat_test.go`、`cli/legacy_env_test.go`。
2. **读取点直读新名**：上述兼容读取点全部改为直接读 `EnvDeveloper` / `EnvContextID` / `EnvPlatform` / `SPECRUNE_ALLOW_HOMEDIR` / `SPECRUNE_ALLOW_DIRTY_UNINSTALL`，无 fallback。
3. **哨兵只认新值**：`HasInjectionSentinel` / `TrimInjectionSentinelPrefix` 只认 `InjectionSentinel`（函数保留，`mem` 包继续复用）。
4. **跳过词**：只有生效词一个（显式配置空串仍禁用逃生口）；`PromptInjectionSkipKeywords` 相应简化，调用点同步。
5. **消融**：删 `LegacyTrellisVersion` 字段与 `normalizeAblationState` 的旧值归一；`validateAblationState` 只看 `SpecruneVersion`。旧记录（只含 `trellisVersion` / `trellis.full`）将解析为缺字段被拒——这是硬切的**预期行为**，测试要显式锁定这一点。
6. **会话平台键**：候选只剩 `_specrune_platform`、`specrune_platform`、`platform`、`source`。
7. **测试**：删除全部「旧名可用」兼容用例；`injection_host_contract_test.go` 恢复「宿主哨兵与 Go 侧逐字相等」的严格断言；`main_test.go` 的 `TestMain` 只剥离新名变量；`breadcrumb_skip_test.go` 的 Unicode folding 用例改用 `no-specrune` 构造。
8. **规格**：
   - `cli-contract.md`：删除 `TRELLIS_*` 各行（规格惯例：已移除变量的登记行不再留档），正文里的「旧名只读回退」表述删除。
   - `backend/injection-chain-impl.md`：删除旧哨兵识别与旧词兼容的说明，代码块哨兵值与新代码一致。
   - `engineering.md` / `naming-review.md`：边界改为「上游遗留名保留；本工具协议与内部命名已全部 specrune，无兼容层」。

## Acceptance Criteria

- [ ] `legacycompat.go`、`legacycompat_test.go`、`cli/legacy_env_test.go` 不存在
- [ ] `git grep -n 'TRELLIS_' -- core/ .specrune/spec .pi .opencode .agents .codex` 为空（`TRELLIS:START/END` 无下划线，不受影响）
- [ ] `git grep -n 'trellis-hook-injected\|no-trellis\|trellis\.full\|trellisVersion' -- core/ .specrune/spec .pi .opencode .agents .codex` 为空
- [ ] `LookupEnvCompat` / `lookupEnvCompat` 全仓无引用
- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .`、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、`go test -count=1 ./...` 全绿

## Out of Scope

- 上游遗留：`.trellis` 目录、`trellis-session:` journal 标记、`@mindfoldhq/trellis` 的 `trellis-*` 文件识别、旧二进制名、上游产品名 `Trellis`、`TRELLIS:START/END` 块标记
- `legacycleanup.go` / `legacymigrate.go` / `legacyroot.go` / `legacyjournal.go` / `importbackup.go` 等上游迁移与清理逻辑
- 已归档任务与 session 历史记录

## Open Questions

- 无（用户已明确：不需要兼容层）
