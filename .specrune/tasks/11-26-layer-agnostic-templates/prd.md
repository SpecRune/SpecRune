# 层 index 模板与引导任务由层集合推导

## Goal

`core/internal/specrune/` 里造规范骨架的三处代码按层名分叉：`backendIndexDoc` / `frontendIndexDoc` 是两份逐字近似相同的模板，`bootstrapChecklistItems` 与 `bootstrapRelatedFiles` 各写一遍层名 switch，`bootstrapPRDContent` 又把层名 switch 写第三遍。本任务把层名收拢到 `SpecLayersForType` 一个出口，其余全部从它推导。

## Confirmed Facts

- `spectemplates.go:407-539`：`backendIndexDoc(pkg)` 与 `frontendIndexDoc(pkg)` 的差异只有五行 —— H1（`# Backend Specs` / `# Frontend Specs`）、定位语里的举例（Signatures/fields/env keys/counts 对 Props/types/hook signatures）、两个示例块、`specFileRef(pkg, "backend")` 对 `specFileRef(pkg, "frontend")`。`fillInstructions()`、`## Block shape`、`## Files in this layer` 三段逐字相同。
- `spectemplates.go:256-263`：`SpecLayersForType(t)` 已经是唯一的层集合出口，返回 `{"frontend"}` / `{"backend"}` / `{"backend","frontend"}`。
- `spectemplates.go:275-291`：`SpecDocsForLayer` 用 `switch layer` 分派到两份 `*SpecDocs`，default 返回 nil。
- `initbootstrap.go:98-118`：`bootstrapChecklistItems` 的三分支里两分支只差 "backend"/"frontend" 一个词。
- `initbootstrap.go:127-146`：`bootstrapRelatedFiles` 同理，default 分支手写两条路径。
- `initbootstrap_prd.go:99-114`：`backendSpecSection()` / `frontendSpecSection()` 只差层名一词；`initbootstrap_prd.go:78-89` 的 switch 再次列层名。
- 测试面：`spectemplates_test.go:237-239`、`specfix_test.go:859-860` 直接调 `backendIndexDoc("")` / `frontendIndexDoc("")`；`initbootstrap_test.go:279-288` 断言清单项字面量；`wantSpecFiles` 表（`spectemplates_test.go:21-24`）锁文件集合。
- `counts are read from the code` 那句定位语在 SpecRune 里带层角色举例，合并后必须换成不认角色的措辞（Lite 的 `assets/spec/layer-index.md` 就是这种形态：只列「Signatures, fields, env keys, error codes and counts」）。

## Requirements

- 新增一个 `layerIndexDoc(layer, pkg string) string`：H1 用真实层名的 title 形式（`# Backend Specs` / `# Frontend Specs`，有品牌层名则 `# <Layer> Specs`），正文与层名无关。
- 删掉 `backendSpecDocs` / `frontendSpecDocs` / `backendIndexDoc` / `frontendIndexDoc` 四组按层名分叉的函数，改为 `specDocsForLayer(layer, pkg)`。
- `SpecDocsForLayer` 的分派条件保留（`Backend` 类型不出 `frontend/`，反之亦然），但不再是三处 switch：类型与层集合的关系只由 `SpecLayersForType` 决定。
- `bootstrapChecklistItems` 从层集合推导 `"Fill <layer> guidelines"`，monorepo 分支不变。
- `bootstrapRelatedFiles` 从层集合推导目录清单。
- `bootstrapPRDContent` 的层段落从层集合推导，标题用层名的 title 形式。
- `specFileRef(pkg, layer)` 的调用点跟着新函数签名走。
- 生成的文件内容与今天**行为等价**：`--type backend` 仍是 `backend/index.md` 且 H1 仍是 `# Backend Specs`，断言里的路径与 `{#no-leftovers}` 计数不变。

## Acceptance Criteria

- [x] `cd core && go test ./...` 全绿；`go fix -diff ./...` 无输出、`golangci-lint run ./...` 0 issues
- [x] `grep -n '"backend"\|"frontend"' core/internal/specrune/spectemplates.go` 只命中 `SpecLayersForType` 内的返回值（外加 `SpecTypeBackend`/`SpecTypeFrontend` 常量声明，那是项目类型不是层名）；`initbootstrap.go` 与 `initbootstrap_prd.go` 零命中
- [x] `init` 产出的层 index H1 仍是 `# Backend Specs` / `# Frontend Specs`，锚点、活引用、assert 围栏与今天逐字相同（backend-only 与 fullstack 产物与旧二进制逐字对拍通过；frontend-only 只差示例块与定位语，已记在 PRD 的语义张力里。后续 `0ee871a0` 又改了 `## Files in this layer` 段散文，那句「逐字相同」对散文不再成立，锚点与 assert 未动）
- [x] `TestFreshInitPassesSpecCheck` 四种形态通过且 `assertionCount > 0`；`TestSpecTemplatesCarryGuards` 三种类型通过
- [x] monorepo 逐包产物与今天一致（`api/backend/index.md`、`web/frontend/index.md`、`plain/backend+frontend`、`scoped/backend`）

## Out of Scope

- 改 `--type` 取值面、加 `--layer` 参数。
- 改层 index 的示例块内容（除为去角色化而必须改的措辞）。
- 动 `specfix` / `speccheck` 的解析逻辑。

## Open Questions

- 无。frontend 的 `{#no-fetch-in-render}` 示例随合并删除，层模板统一保留 `{#atomic-write}` 与 `{#no-leftovers}` —— 这两条是「块形状」的教学样本，不绑定角色；前端项目会拿到两个文件系统约束，需填的人自己替换（`fillInstructions` 第 2 条已经写了这条要求）。
