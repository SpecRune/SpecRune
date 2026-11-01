# 把 trellis 字面量压缩到单一常量定义

## Goal

core 与 spec 里的 trellis 命中从 266 处（core 236 / spec 30）压到个位数。所有必须的上游字符串集中到一处常量定义；其余位置——注释、测试名、测试 fixture、规格表述——改为引用常量或使用「上游」「旧根」「旧版」等不点名说法。import 命令行为逐字不变（只换字面量来源）。

## Confirmed Facts

- core 19 文件 236 处，集中在：`import_flow_test.go` 56、`legacycleanup_test.go` 36、`import_flow.go` 24、`legacycleanup.go` 24、`importbackup_test.go` 14、`legacymigrate.go` 13、`manifestprune.go` 12、`importbackup.go` 7、`import_legacydirs_test.go` 6，其余各 1-2。
- spec 7 文件 30 处：`engineering.md` 20、`naming-review.md` 3、`cli-command-surface.md` 2、`disk-format.md` 2、`cli-commands.md` 1、`consistency.md` 1、`injection-chain.md` 1。
- 必须保留的字符串（集中定义后由引用点使用）：
  - `LegacyDirWorkflow = ".trellis"`（`paths.go:74` 已存在）
  - journal 标记 `trellis-session:`
  - 上游文件前缀 `trellis`（`legacycleanup.go` 的 `HasPrefix`）
  - 二进制名 `trellis` / `trellis.exe`
  - 迁移条目 From 路径 `trellis-implement.md` / `trellis-check.md` / `trellis-research.md` 等
  - 块标记 `TRELLIS:START` / `TRELLIS:END`
  - npm 包名 `@mindfoldhq/trellis`（只许出现在集中定义的注释里一次）
- `ablationstore_test.go:885` 与 `pi_extension_bridge_test.go:53` 的「旧名不得回流」拼接钉子：硬切后代码里已无旧名常量，回归风险为零，删除。
- 测试 fixture 里大量 `".trellis/..."`、`"trellis-check.md"` 内联字面量；改用常量拼接可一次性消掉绝大多数命中且不改变测试语义。

## Requirements

1. **集中定义**：在 `core/internal/specrune/` 新增 `legacyupstream.go`（或并入 `paths.go` 常量区），定义全部必须的上游字符串常量与派生列表（迁移条目 From 路径、上游 hook 脚本名等）。注释说明「只在 import 识别/迁移/清理链路上使用」。
2. **引用点替换**：`import_flow.go`、`legacycleanup.go`、`legacymigrate.go`、`legacyroot.go`、`legacyjournal.go`、`importbackup.go`、`manifestprune.go`、`ccplatform/embed.go`、`ccplatform_install.go`、`paths.go`、`cli.go` 里所有内联字面量改为常量/常量拼接。
3. **测试**：`import_flow_test.go`、`legacycleanup_test.go`、`importbackup_test.go`、`import_legacydirs_test.go`、`undistributed_test.go`、`timeline_test.go` 的 fixture 与断言改用常量拼接；测试名、变量名、注释改为不点名。
4. **删钉子**：删除 `ablationstore_test.go` 的旧键拼接测试与 `pi_extension_bridge_test.go` 的旧名断言（或改为不依赖 trellis 字样的等价覆盖）。
5. **注释改写**：上述文件注释里的「trellis」→「上游」「旧根」「旧版」；不得改变语义。
6. **规格**：
   - `engineering.md`：import 章节保留契约，但把 `.trellis` 的重复表述压缩到最少（「旧根 `.trellis`」一两处点名即可），其余改「旧根」。
   - `naming-review.md`：删除识别面清单罗列。
   - `cli-command-surface.md`、`disk-format.md`：`.trellis` 只保留 import 分流/识别契约的必需点名。
   - `cli-commands.md`、`consistency.md`、`injection-chain.md`：历史备注改写为不点名。
7. **行为等价**：import、迁移、清理逻辑逐字等价，`TestImport*`、`TestLegacy*` 全过。

## Acceptance Criteria

- [ ] `git grep -c "trellis" -- core/ .specrune/spec` 只剩集中定义文件（≤10 处）与规格里必须点名的迁移契约（≤5 处）
- [ ] `git grep -n "trellis" -- core/` 每一行都是常量定义或常量拼接表达式，无注释/测试名/fixture 内联字面量
- [ ] `go build ./...`、`go vet ./...`、`gofmt -l .`、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、`go test -count=1 ./...` 全绿
- [ ] import 行为等价（`TestImport*` 全过），嵌入资产无改动（改到资产要同步副本与哈希，本任务不应触发）

## Out of Scope

- 删除 import 命令或其功能
- `.specrune/tasks`、`.specrune/sessions` 归档历史
- 上游产品名之外的其他改名

## Open Questions

- 无
