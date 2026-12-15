# 派生图资源预览与步骤编号

## Goal

派生图的资源卡能预览 Markdown 内容（当前点击无内容），步骤节点显示 SpecRune 编号（`1.1 需求探索`、`2.1 实现`），SpecRune 示例同步。

## Confirmed Facts

- `run/file` 的路径解析在 `src/host/runs/files.ts:214`：`resolve(join(cwd, display))`——`display` 是**工作区相对路径**时正确；派生图资源 items 用的是**绝对路径**（`join(task.taskDir, file)`），`join(cwd, '/abs/path')` 会拼成 `/repo/abs/path` → 文件不存在 → 预览无内容。
- 派生图资源节点（`deriveGraph.ts` 的 `artifactNodes`）：`items[0].value = join(task.taskDir, file)`（绝对路径）。
- 步骤节点 `label` 是预设中文名（如「需求探索」），没有编号；旧图 label 是「1.1 需求探索」。
- SpecRune 示例（`specruneStarterGraph`）同样没有编号。

## Requirements

1. **资源路径改相对**：派生图资源 items 的 `value` 改为相对 `task.repoRoot` 的路径（`.specrune/tasks/<taskDir>/<file>`），`run/file` 的 `join(cwd, display)` 可正确解析。
2. **步骤编号**：派生图步骤节点 `label = \`${step.id} ${preset.label}\``（如 `1.1 需求探索`）；未知预设回退 `\`${step.id} ${step.title}\``。
3. **示例同步**：SpecRune 示例的 14 步节点 label 同样加编号。
4. 资源卡的 `note` 保持任务引用说明。
5. **归档回退**：SpecRune 端 `resolveTaskDir` 在 `tasks/<task>` 不存在时，回退查找 `tasks/archive/<YYYY-MM>/<task>`（指针未清空/旧格式时仍能找到归档任务）；`followTasks` 已扫归档目录，派生图资源路径用归档 taskDir 的相对路径。
6. **派生图布局持久化**：拖动派生图节点/移动画布时，`graph/save` 对派生图不再返回 `blocked`，而是把 `position`/`viewport` 写入 `dataDir/layouts/<图名>.json`（**只存布局，不存图内容**；目录与命名规则与 `workflows/<名>.json` 一致：`checkName`/`normalizeName`、原子写）；`graph/load` 生成图后应用该布局；重启后位置保留。整图仍不落盘（无节点/边/提示词副本）。

## Acceptance Criteria

- [ ] 派生图资源卡点击能显示 md 内容（`run/file` 成功返回文本）。
- [ ] 派生图步骤节点显示「1.1 需求探索」「2.1 实现」等编号。
- [ ] SpecRune 示例 14 步节点显示编号。
- [ ] 归档任务（指针仍指向 `tasks/<task>` 但已归档）时，`currentTask` 返回归档目录、资源可预览。
- [ ] 拖动派生图节点/移动画布不再提示「保存失败」；重启后位置保留（布局文件）；`workflows/` 下无整图副本。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- 派生图资源路径改相对（deriveGraph.ts）
- 步骤节点编号（deriveGraph.ts + specruneStarterGraph）
- SpecRune 端归档回退（specrune_task.js）与测试
- 派生图布局持久化（rpc/graph.ts + derived-layouts 存储）与测试

## Out of Scope

- 修改 `run/file` 的路径解析（不引入绝对路径支持）
- 资源卡的文件预览 UI（已有 FileViewer，只修路径）
- 修改 SpecRune 的 workflow.md

## Open Questions

- 无。
