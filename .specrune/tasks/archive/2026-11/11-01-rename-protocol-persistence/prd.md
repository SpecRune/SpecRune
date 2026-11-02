# 协议与持久化字面量改名

## Goal

把本工具**自有**的对外协议与持久化字面量从 `trellis` 改为 `specrune`，同时保留对旧名的**读取**兼容，让已安装的宿主扩展、存量仓库与存量消融记录在升级后继续工作。上游遗留（`.trellis` 目录、`trellis-session:` journal 标记、`@mindfoldhq/trellis` 装的 `trellis-*` 文件、旧二进制名）不在本任务范围。

## Confirmed Facts

- `EnvDeveloper = "TRELLIS_DEVELOPER"`、`EnvContextID = "TRELLIS_CONTEXT_ID"` 定义在 `core/internal/specrune/paths.go:80-82`；`TRELLIS_PLATFORM` 是 `DetectPlatform` 的既有优先级链之一（`platform.go`）。
- `TRELLIS_ALLOW_HOMEDIR` / `TRELLIS_ALLOW_DIRTY_UNINSTALL` 是 `core/internal/cli/lifecycle.go` 的旁路开关，`env_contract_test.go` 有登记表。
- `InjectionSentinel = "<!-- trellis-hook-injected -->"`（`core/internal/specrune/context.go:226`），被 Pi/OpenCode/DSH 三套宿主资产与 `core/internal/mem/platform_dsh.go` 的标题剥离共用。
- `DefaultPromptInjectionSkipKeyword = "no-trellis"`（`core/internal/specrune/config.go:21`）。
- `FullAblationCapability = "trellis.full"`（`ablationstore.go:33`）；消融状态结构体有 `TrellisVersion ... json:"trellisVersion"`（`ablationstore.go:216`），`ValidateAblationState` 要求非空。
- `active.go:296` 从会话 JSON 读 `_trellis_platform` / `trellis_platform` / `platform` / `source` 四个候选键。
- 宿主资产里写死了 `TRELLIS_CONTEXT_ID`：`core/internal/specrune/piplatform/extension.ts`、`ocplatform/plugin.ts`、`dshplatform/plugin.js`；安装副本在 `.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts`。
- 环境变量契约表在 `.specrune/spec/cli-contract.md`，哨兵与关键词在 `.specrune/spec/backend/injection-chain-impl.md`。

## Requirements

1. **环境变量**：新名为权威——`SPECRUNE_DEVELOPER`、`SPECRUNE_CONTEXT_ID`、`SPECRUNE_PLATFORM`、`SPECRUNE_ALLOW_HOMEDIR`、`SPECRUNE_ALLOW_DIRTY_UNINSTALL`。读取时**先新后旧**（旧名 `TRELLIS_*` 仍生效）；写入/注入只用新名。
2. **注入哨兵**：`InjectionSentinel = "<!-- specrune-hook-injected -->"`。新注入写新哨兵；识别侧（`mem/platform_dsh.go` 标题剥离、DSH/Pi/OpenCode 资产的存在性判定）必须同时认旧哨兵 `<!-- trellis-hook-injected -->`。
3. **跳过关键词**：默认值改 `no-specrune`；用户在配置里显式写 `no-trellis` 仍然生效（旧词作为兼容别名与默认词一起判定）。
4. **消融持久化**：能力名改 `specrune.full`，读取时把 `trellis.full` 当作等价的存量值；版本字段 JSON 键改 `specruneVersion`，旧记录里的 `trellisVersion` 必须仍能读入并通过校验；新写入只写新键。
5. **会话平台键**：读写顺序改为 `_specrune_platform` / `specrune_platform` 优先，其后才是旧键 `_trellis_platform` / `trellis_platform`，最后 `platform` / `source`。
6. **兼容字面量集中**：所有旧名字面量集中到一个 `core/internal/specrune/legacycompat.go`（或同职责既有文件）的 legacy 常量区块，注释写明「只用于读取上游/存量，写侧不得使用」；业务代码不得再内联这些字面量。
7. **测试**：新增/调整测试覆盖「新名优先、旧名可用、新写入不含旧名」三条；`env_contract_test.go` 的登记表同步新名与旧名。

## Acceptance Criteria

- [ ] `git grep -n '"TRELLIS_' core/` 只剩 legacy 常量定义与兼容读取辅助，没有业务内联
- [ ] 设 `TRELLIS_CONTEXT_ID` 不设新名时，`ResolveSession` 仍取到旧值；两者同时存在时新名胜出
- [ ] 旧注入块（含 `<!-- trellis-hook-injected -->`）仍被识别为注入内容，新注入块用新哨兵
- [ ] 默认跳过词为 `no-specrune`；显式配置 `no-trellis` 仍能跳过面包屑
- [ ] 存量消融记录（`trellis.full` + `trellisVersion`）能通过 `ValidateAblationState` 并 restore；新记录只写 `specrune.full` / `specruneVersion`
- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .`、`go test ./internal/specrune/ ./internal/cli/ ./internal/mem/` 全绿

## Out of Scope

- `.trellis` 目录名、`trellis-session:` journal 标记、`@mindfoldhq/trellis` 文件前缀识别、旧二进制名 `trellis` / `trellis.exe`
- Go API 函数改名（`LegacyTrellisCleanup` 等）→ 子任务 `rename-internal-api`
- 嵌入资产与安装副本的同步、清单哈希刷新 → 子任务 `sync-assets-specs`
- 规格里协议名的表述同步 → 子任务 `sync-assets-specs`

## Open Questions

- 无（兼容策略：新名权威 + 旧名只读兼容）
