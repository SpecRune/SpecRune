# 设计：派生图资源预览与步骤编号

## 一、资源路径

- 现状：`artifactNodes` 用 `join(task.taskDir, file)`（绝对路径），`run/file` 的 `join(cwd, display)` 解析成 `/repo/abs/path`，文件不存在。
- 改为：`relative(task.repoRoot, join(task.taskDir, file))`，即 `.specrune/tasks/<task>/prd.md`（实例 cwd = `task.repoRoot`）。
- 兼容：文件不在 repoRoot 下（异常任务目录）时回退绝对路径，预览会失败但不影响图结构。

## 二、步骤编号

- 派生图：`label = \`${step.id} ${preset.label}\``；未知预设回退 `\`${step.id} ${step.title}\``。
- 示例：`specruneStarterGraph` 的 14 步 label 同样加 `id + 空格`。
- 节点 id 不变（`1.1` 等），只改展示 label。

## 二点五、归档回退

- `followTasks` 已扫 `.specrune/tasks/` + `.specrune/tasks/archive/`，归档任务的 `taskDir` 是 archive 路径，资源相对路径天然正确。
- SpecRune 端 `resolveTaskDir` 目前只拼 `tasks/<task>`：指针未清空或旧格式指向已归档任务时，目录不存在 → `stale: true` → 派生图不跟随。改为：`tasks/<task>` 不存在时，扫 `tasks/archive/<YYYY-MM>/<task>` 找同名目录，找到就用它；找不到仍按 stale。
- 归档回退只在 JS 侧做最小推导，不改变「taskRef 原样返回」的契约。

## 二点六、派生图布局持久化

- 现状：`graph/save` 对派生图返回 `blocked`（防线①），画布拖动节点触发自动保存 → 提示「保存失败」。
- 改为：派生图的 `graph/save` 校验 document 后，把 `nodes[].position` 与 `viewport` 写入 `dataDir/layouts/<图名>.json`（原子写），返回 ok（hash 空）；**只存布局**，不存节点/边/提示词。目录与命名规则与 `workflows/<名>.json` 一致：`checkName` 校验图名、`normalizeName` 归一、`atomic.ts` 原子写。
- `graph/load` 派生图：`deriveDocument` 生成图后应用布局（节点 id 匹配的 position、viewport）。
- 重启后布局仍在；任务内容变化时新增节点用默认位置，已有节点保持用户位置。
- 边界：布局是用户数据（不可从任务推导），存布局不违反「派生图不落盘」；整图仍不落盘。

## 三、兼容与回滚

- 只改展示与资源路径；图结构/边/坐标不变。
- 回滚：revert 两处改动。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 派生图资源用 repoRoot 相对路径；label 加编号 | 改动小，符合 `run/file` 的相对路径设计；编号只改展示 |
| B | 改 `run/file` 支持绝对路径（cwd 内直接读） | 通用但扩大路径解析面，安全边界要重新审视 |
| C | 资源卡加自定义预览组件 | 重复已有 FileViewer，成本高 |

选 **A**：根因是路径形式不匹配，改生成端最直接。

## 四、决策摘要

- **选择**：方案 A。
- **原因**：`run/file` 设计就是工作区相对路径；派生图实例 cwd 是 repoRoot，相对路径天然可读。
- **代价/权衡**：任务目录在 repoRoot 外时预览失败（异常场景，图仍可画）。
- **影响范围**：deriveGraph.ts、specruneStarterGraph、测试。
- **重新评估条件**：若 SpecRune 任务目录可能位于 repoRoot 外（worktree 等），再考虑支持绝对路径。
