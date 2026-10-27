# 模板层：下游 init 即带锚点与断言

## Goal

让任何项目 `specrune init` 之后，拿到的 spec 就自带可被 `specs --check` 校验的护栏，而不是一份零锚点、零断言的裸文档。

## Confirmed Facts

- `spectemplates.go` 生成的模板里 `req:` 锚点 **0 个**、`assert` 围栏 **0 条**。
- 填法指导（`fillInstructions`）只有三条：写实际做法、引用真实代码、删空段落。**无一条讲引用防腐**。
- 模板是英文输出的（`fillInstructions` 明写 Write these documents in English）。
- 已知腐化形态：行号引用、缺 `core/internal` 前缀的路径、指向已删文件的引用。

## Requirements

- **R1** 至少一份生成的 spec 文件内含 `req:` 锚点，且该锚点能被 `specs --check` 的 anchor-ref 解析。
- **R2** 至少一份生成的 spec 文件内含 `assert` 围栏，且围栏内容对**下游项目**可求值为真——不得写死只在 specrune 仓库成立的字面量。
- **R3** 填法指导补上引用防腐规则：先符号、后文件；行号不作定位手段。
- **R4** 断言样例须自带注释说明「这是样例，按项目实际替换」，避免下游照抄一个无意义的断言。

## Acceptance Criteria

- [ ] `init` 生成的 spec 模板含至少 1 个 `req:` 锚点。
- [ ] `init` 生成的 spec 模板含至少 1 条可求值的 `assert` 围栏。
- [ ] 在全新空目录 `init` 后立即跑 `specs --check`，真错误为 0，且 `assertionCount` > 0。
- [ ] 填法指导含引用防腐规则。
- [ ] 相关模板测试全绿。

## Out of Scope

- 不改 `specs --check` 的检查逻辑（属检测层）。
- 不引入语言相关的模板分支。

## Open Questions

- 无。
