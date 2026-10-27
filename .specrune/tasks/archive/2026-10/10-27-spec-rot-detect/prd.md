# 检测层：检查越过 Go 边界

## Goal

让 `specs --check` 的引用失效类检查对**任意项目**生效，不再依赖「这是个 Go 仓库」。

## Confirmed Facts

- 语言无关的检查已有：`index-ref`、`path-ref`、`index-orphan`、`anchor-duplicate`、`retired-budget`。
- 语言绑定的只有两类：
  - `checkGoSourceAnchors`：扫描面写死 `GoSourceRootRel = "core"`。
  - `line-anchor`：正则 `^(.+\.go):(\d+(?:[/-]\d+)*)$` 写死 `.go`。
- `resolveSpecRef` 纯按文件路径解析，天然语言无关。
- `config.yaml` 当前没有任何可配置项，新增无兼容负担。

## Requirements

- **R1** `line-anchor` 扩展为语言无关：任意 `<file>:<行号锚>` 形态都报。行号锚口径沿用现有 `N` / `N-M` / `N/M`。
- **R2** Go 注释扫描面改为可配置（源码根列表）；未配置时用默认值 `core`，保证本仓库行为不变。
- **R3** 非 Go 项目不配置源码根时，`specs --check` 不得报错、不得跳过其他检查。
- **R4** `line-anchor` 仍为警告级（不计退出码），与既有 `path-example` 同桶。
- **R5** 扩展后的 `line-anchor` 不得把「代码围栏内的示例文本」误报为腐化。

## Acceptance Criteria

- [x] `foo.ts:42` / `bar.py:10-12` / `baz.md:5` 形态的引用被 `line-anchor` 报出。
- [x] 代码围栏内的同类文本不被报出。
- [x] `config.yaml` 配置源码根后，该目录下注释里的 `req:` 锚点被纳入校验。
- [x] 未配置源码根且不存在 `core/` 时，`specs --check` 正常完成、不报错。
- [x] 本仓库默认配置下 `specs --check` 结果与改动前一致（真错误 0；警告 36 → 58，新增均为语言无关化后首次显形的存量行号引用，逐条核实合理）。
- [x] `go test ./...` 全绿。

## Out of Scope

- 不实现非 Go 的符号解析（属自愈层的探测命令配置）。
- 不改模板生成逻辑。

## Open Questions

- 无。
