# spec 代码引用去行号化：改为文件+符号

## Goal

把 `.specrune/spec` 下 315 处 `file.go:N` 行号引用迁移为「文件 + 符号」形态，并补上防止复发的机制：`has-symbol` 断言种类与裸行号引用的闸门。

行号是规格里唯一没有任何机制守护的代码事实形态——`specs --check` 只验引用图完整性，path-ref 只判「路径是否存在」，行号偏一行、指到隔壁函数、甚至指向已不存在的符号，全部静默通过。本次把引用从「易腐且显不出错」的形态，改成「腐化时能被机械判出」的形态。

## Confirmed Facts

- 迁移前 spec 树内 `file.go:N` 引用共 **315 处**，分布 28 份文件；其中裸文件名（无目录）246 处、带路径 69 处。
- 315 处按可解析性分四类：符号可解析 152、行号落在符号外（注释/常量/类型块）30、同名文件歧义 67、路径基准缺 `core/internal` 前缀 64，另有已不存在的目标文件 1 处（`ghost.go`）。
- `internal/` 同名文件真实存在多处歧义：`task.go`、`workflow.go`、`context.go`、`session.go`、`mem.go`、`prompt.go`、`platforms.go` 各在 2–3 个包里同时存在，仅凭行号无法判定归属。
- `consistency.md` 判据④的反例栏写作 `trellis/ghost.go:12`。该文件**本就不存在**，与「基路径解析不出即真错误」的语义一致，但它的写法本身是「文件 + 行号锚点」，与新规冲突。
- `specs --check` 现有六类检查中，path-ref 只判路径存在性，`pathExampleReason` 的判据④明确把行号锚点归入 `path-example`（不计退出码），因此行号腐化**必然**逃过闸门。
- 实测样本：`store.go:461` 声称的 `Slugify` 已不存在；`cli.go:535` 实为 `App.repoRootFrom` 而非 spec 所称的 `requireRepo`；`git.go:25` 实为 `ProbeTimeout` 而非 spec 所称的 `gitWaitDelay`。
- `spec-assertion.md` 的已知边界已预先写明「只实现 `has-count`；`has-symbol`（取代行号型断言）是长期主力但今天零首批用户，不预支」，并留下叫回条件：出现一个「不绑行号也能判」的迁移目标。本次迁移**已满足**该叫回条件。
- spec 树换行在迁移前不统一：47 份 LF、2 份整份 CRLF（`task-decomposition.md`、`task-lifecycle.md`）、1 份混合（`breadcrumb-task-placeholder.md`，2 处 CRLF + 76 处 LF）。全部无 BOM。

## Requirements

- **R1 行号引用全量清除**：spec 树内不再出现反引号包裹的 `*.go:N` 形式引用，改写到「符号」或「文件」级定位。
- **R2 路径基准补全**：缺失 `core/internal` 前缀的引用修正为仓库根相对路径，与 path-ref 的解析基准一致。
- **R3 歧义消解留痕**：67 处同名文件的归属逐条按 spec 上下文与代码实际符号判定，不得按行号猜测；判定依据需可复核。
- **R4 表格与去重**：表格行的锚点列只留文件路径（表格已有符号列）；符号名已在本行出现的，不重复拼接。
- **R5 不编造符号**：行号落在符号外、且 spec 上下文未点明对象名的，保持文件级引用，不凭空补符号名。
- **R6 换行与编码统一**：全 spec 树统一为 UTF-8 无 BOM + LF。
- **R7 `has-symbol` 断言**：新增断言 kind `has-symbol <path> <symbol> <want>`，按 Go AST 判定符号存在性，不绑行号；判假为真错误，计退出码。
- **R8 裸行号闸门**：`specs --check` 把反引号内的 `*.go:N` 引用判为问题，使行号腐化在提交前可见。
- **R9 写作规则**：`spec-assertion-authoring` 补上「先符号、后文件；行号不作定位手段」的规矩。

## Acceptance Criteria

- [ ] spec 树内 `*.go:N` 引用残留为 0。
- [ ] 全 spec 树 0 个 BOM、0 处 CRLF。
- [ ] 迁移 diff 不产生整文件重写噪音（增删行数与改动处数同量级）。
- [ ] `has-symbol` 对存在的符号判真、对不存在的符号判假并退出 1，判假信息含符号名与目标路径。
- [ ] `has-symbol` 能区分「文件不存在」「符号不存在」「符号存在但重数不符」三种情形。
- [ ] 裸行号引用被 `specs --check` 报出。
- [ ] `go test ./...` 全绿。
- [ ] 规格树自身通过 `specs --check`。

## Out of Scope

- 30 处「行号落在符号外」的降级点中，spec 上下文未点明对象名的部分不强行补符号（见 R5）。
- 不改 Go 源码里的 `req:` 注释与行号无关的引用形态。
- 不为 `has-symbol` 引入块内作用域、接收者限定名之外的符号解析（保持与 `has-count` 同级的简单度）。
- 不迁移「派生性质」类事实（`Step N.M` 解析守护），仍留 Go 测试。

## Open Questions

- 无。R5 的边界已在 Requirements 中钉死：上下文未点明对象名即保持文件级。
