# 派生图在中心页的操作收口

## Goal

工作流中心里，跟随 SpecRune 任务的派生图不再暴露「存为版本 / 标签 / 改名 / 删除」等**文件图专属**操作；host 侧补明确的 `blocked` 守卫，替换现在误导性的 `not_found`（「图 X 不存在」）。

## Confirmed Facts

- 派生图没有 `workflows/<name>.json`：内容由任务事实 + 会话事件实时生成，只读；布局另存 `layouts/`。
- 现在点「存为版本」→ `graph/versionSave` → `repository.saveVersion` → `currentContent` 读磁盘文件 → **`not_found`「图 工作流中心派生实例状态与生命周期修复 不存在」**（用户实测）。同类还会发生在 `versionLoad` / `versionDelete`。
- 已有守卫：`graph/tags`（blocked）、`graph/delete`（blocked）、`graph/rename` 只挡「目标名是派生图」（**从**派生图改名未挡）。
- 客户端 `HubWorkflows` 右栏对任何选中项都渲染 `VersionList`（含「存为版本」）、`TitleEdit`（改名）、`TagRow`（标签）、`DeleteButton`、导出按钮——不区分派生图。

## Requirements

1. **host 守卫**：`graph/versionSave`、`graph/versionLoad`、`graph/versionDelete` 对派生图返回 `blocked`，文案「跟随 SpecRune 任务的派生图实时生成，不存版本」；`graph/rename` 对**源**是派生图也返回 `blocked`（派生图名由任务标题决定）。
2. **客户端隐藏**：`HubWorkflows` 选中派生图时——不渲染版本列表与「存为版本」、不渲染标题改名、不渲染标签行、不渲染删除按钮、**不渲染导出按钮**；改为一行说明「跟随 SpecRune 任务实时生成」+「打开」。
3. **导出同样隐藏**：导出走 `pack/scan` → `pickVersions` → `repository.readVersion`，派生图没有版本 → 同样会 `not_found`。客户端隐藏导出按钮，host 侧 `pack/scan`/`pack/export` 对派生图返回 `blocked`。
4. 测试：host 三个版本端点 + rename 的 blocked；Hub 右栏对派生图不渲染版本/标签/改名/删除（SSR 断言）。

## Acceptance Criteria

- [ ] 派生图点「存为版本」不再出现 `not_found`「图不存在」；host 返回 `blocked` 且文案说明「实时生成、不存版本」。
- [ ] 工作流中心选中派生图时，右栏不显示「存为版本」输入框、版本列表、标签行、标题改名、删除按钮。
- [ ] 文件图的版本/标签/改名/删除行为不变。
- [ ] 派生图不显示导出按钮；直接调 `pack/scan`/`pack/export` 返回 `blocked`，不报 `not_found`。
- [ ] 既有测试 + 新增测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- host 守卫（`rpc/graph.ts` 三个版本端点 + `rename`）
- `HubWorkflows` 右栏按派生图分支渲染
- 测试

## Out of Scope

- 给派生图做「保存/快照/版本」功能：图内容可由任务事实 + 会话事件重建，唯一不可重建的布局已自动存
  （`layouts/<图名>.json`）；「版本」的语义是回滚，对只读图无意义。用户已确认不做（2026-12-04）。
- 派生图的导出（要一次性留档/分享，另开任务做「快照导出」）

## Open Questions

（无——范围已由用户确认：只做操作收口。）
