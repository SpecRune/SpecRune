# skill 层：语言指南与形态契约对齐

## Goal

让 AI 在写 spec 时就知道「怎么引用才不会腐」，且这套指导与工具实际能验的形态严格一致。

## Confirmed Facts

- skill 随 `init` 安装到下游项目（`assets.Skills()`）。
- 现有 skill 已在用 `references/` 目录：`specrune-meta` 3 份、`brainstorm` 2 份、`spec-bootstrap` 2 份、`update-spec` 2 份、`board` 1 份。
- 工具的检查口径已定于检测层：`line-anchor` 语言无关、`path-ref` 按文件路径、`anchor-ref` 按 `{#slug}`。
- `has-symbol` 为 Go 内建，其他语言走项目自配置探测命令。

## Requirements

- **R1** 在合适的 skill 的 `references/` 下提供语言指南，至少覆盖 Go 与 TypeScript 各一份。
- **R2** 指南内容讲「该语言里怎么引用才不腐」，不重复工具的检查实现细节。
- **R3 单一真相源**：指南里提到的引用形态，必须能被 `specs --check` 判出；不得出现 skill 要求 A 而工具验 B。
- **R4** 指南须说明：行号不作定位手段；符号名优先于文件路径；非 Go 语言的符号探测由项目配置。
- **R5** 主 `SKILL.md` 只写路由（何时读哪份指南），不内联语言细节。

## Acceptance Criteria

- [x] `references/` 下存在至少两份语言指南，覆盖 Go 与 TypeScript。
- [x] 每份指南描述的引用形态，都能在 `specs --check` 中触发对应检查。
- [x] 指南明确写出「行号不作定位手段」。
- [x] 指南明确写出非 Go 语言的符号探测由项目配置。
- [x] 主 `SKILL.md` 未内联语言特定细节，只做路由（顺带修正了步骤 5 与指南矛盾的「file:line anchor」旧表述）。
- [x] 现有 skill 一致性测试全绿。

## Out of Scope

- 不为每种语言写 AST 解析器。
- 不修改工具检查逻辑（属检测层）。

## Open Questions

- 无。语言指南放 `specrune-update-spec/references/`——该 skill 已有 `references/`（`code-spec-shape.md` / `mem-cli.md`）与主 `SKILL.md` 的链接式调用约定，新增语言指南是同构扩展，不新建 skill。
