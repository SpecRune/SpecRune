# 层骨架与层名解耦

## Goal

SpecRune 的产品层骨架目前把 `backend` / `frontend` 写死在 Go 源码里，而层名在这套体系里本来只是目录名。吸收 SpecRune-Lite 的 `acd0f7a`（层骨架与层名解耦）与 `d817fcb`（本仓层名按代码刀口改名）两条经验，让模板、引导任务与 setup 技能都按真实代码刀口决定层名，而不是按「前后端」这个角色标签。

## Confirmed Facts

- Lite 的 `acd0f7a` 结论：两份层 index 模板除 H1、一句定位语、两个示例块与一处 `req:` 前缀外逐字相同；真正承重的是块形状，层名是抄进去的噪音。
- Lite 的 `d817fcb` 结论：层名写错（`backend/` 装的是落盘格式规范）会让后来每个会话读到一个关于架构的谎，改名只需机械重写引用。
- SpecRune 侧硬编码层名的只有三处：`core/internal/specrune/spectemplates.go`（`SpecLayersForType` 与两份 `*IndexDoc`）、`core/internal/specrune/initbootstrap.go`（清单项与 `relatedFiles`）、`core/internal/specrune/initbootstrap_prd.go`（两段 `*SpecSection` 与 monorepo 逐包行）。
- `core/internal/specrune/packages.go` 的 `ScanSpecLayers` 已经按任意子目录扫层（排除 `guides`），不认层名。
- 技能文档侧已经是 `<package>/<layer>` 占位形态，没有硬编码层名。
- `--type` 的取值面（`backend|frontend|fullstack|auto`）是 CLI 契约的一部分，`.specrune/spec/cli-commands.md:352` 有「不动 `--type` 等已登记选项」的既有约定。

## Requirements

- 两份层 index 模板合并成一个按层名生成的函数，层名字面量不再出现在模板正文里。
- 清单项、`relatedFiles`、PRD 的层段落全部由 `SpecLayersForType` 推导；default 分支自然产生多条，不再手写两条。
- `--type` 与落盘目录的**行为**不变：`Backend` 仍铺 `backend/`，`Frontend` 仍铺 `frontend/`，`Fullstack` 仍铺两者。本次只消除「模板与引导文案认层名」这件事，不改 CLI 面。
- `specrune-setup` 技能补一段层选型指引：层名取自代码里真实存在的刀口，`backend`/`frontend` 只是一对合法组合而非默认值；无层时平铺在 `spec/` 根并靠文件表管账；层名不符时的改名流程。
- `assets/skills/` 与 `.agents/skills/` 两份副本逐字一致。
- 测试跟着模板形态走：不留 `backendIndexDoc` / `frontendIndexDoc` 这类按层名分叉的函数调用。

## Acceptance Criteria

- [x] `cd core && go test ./...` 全绿，`go fix -diff ./...` 与 `golangci-lint run ./...` 无输出
- [x] `grep -rn '"backend"\|"frontend"' core/internal/specrune/{spectemplates,initbootstrap,initbootstrap_prd}.go` 只剩 `SpecLayersForType` 的层集合返回值（实测另有三处：`SpecTypeBackend`/`SpecTypeFrontend` 的常量声明——那是项目类型不是层名，必须留）
- [x] 全新项目 `init` 后 `specs --check` 退出 0、`CountSpecAssertions > 0`，四种形态（backend / frontend / fullstack / monorepo）都过（由 `TestFreshInitPassesSpecCheck` 覆盖）
- [x] 生成的层 index H1 是真实层名（`# Backend Specs` / `# Frontend Specs`），不是占位词（`layerTitle` 由层目录名生成）
- [x] `diff -r core/internal/specrune/assets/skills .agents/skills` 无输出（`plugins/claude/skills` 同样无输出）

## Out of Scope

- 改 `--type` 的取值面或加 `--layer` 参数（另一件事，会动 CLI 契约与帮助面）。
- 本仓 `.specrune/spec/backend/` 的目录改名（独立任务 11-26-split-spec-by-seam）。
- 层 index 增加第三、第四个示例块（保持两条，删比加优先）。

## Open Questions

- 无。<br>已知语义张力：合并后 frontend 专属示例（`{#no-fetch-in-render}`）消失，层模板统一用两条通用的文件写入约束。理由是模板只示范块形状，不示范某个角色的业务约束；副作用是前端项目会拿到两个文件系统示例，需要填的人自己替换。已在 PRD 记下，不再单独征求。
