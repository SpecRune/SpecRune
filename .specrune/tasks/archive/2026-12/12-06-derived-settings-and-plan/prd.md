# 派生图设置与派发计划

## Goal

派生图（跟随 SpecRune 任务）的两处「按文件图办事」修好：**工作流设置的改动能记住**（不再每次被重算覆盖），**派发计划能生成**（不再报「图不存在」）。

## Confirmed Facts

- 用户实测三处：
  1. 「工作流设置」里改执行方式 / 产出根目录，保存后再打开**变回原样**；
  2. 产出根目录显示 `.`，点「恢复默认」保存再打开**还是 `.`**；
  3. 「派发计划」里显示 **`图 修复全项目审查发现的问题 不存在`**。
- 根因 1+2：`deriveGraph.ts` 每次现场生成都把 `settings: { outputRoot: WORKSPACE_ROOT }`（= `.`）写死，
  派生图的图内容不落盘 → **用户的设置改动没有落点**，下一次 derive 就覆盖。而 `.` 在
  `normalizeRoot` 里会被规范化成「没配」（`undefined`），所以「恢复默认」也存不下来。
- 根因 3：`plan/build` → `compileWorkflow(repository, …)` 读**磁盘上的图文件**；派生图没有文件 → `not_found`。
- 这两个是同一类：「按图名读文件」的功能对派生图失效（之前「派生图操作收口」只处理了版本/标签/改名/删除/导出，
  没处理**设置**与**派发计划**）。

## Requirements

1. **设置持久化**：派生图的用户设置存到 `<dataDir>/derived-settings/<图名>.json`（只读回退空），
   现场生成（`deriveDocument`）时**合并**这份设置——派生的默认值之上，用户改的赢。
2. **`outputRoot` 的语义**：`normalizeRoot('.')` 返回 `undefined`（= 没配）会让「明确写工作区根目录」丢失。
   存盘时保留 `.` 原样（和「没配」区分开），显示时 `.` 要能读成「工作区根目录」。
3. **派生图派发计划**：`plan/build` 对派生图用**内存实例 / 投影的 document** 编译（不读磁盘图文件）。
4. 测试：设置写入后重算仍保留；`. ` 存得下；派生图的 `plan/build` 出计划而不是 `not_found`。

## Acceptance Criteria

- [ ] 派生图里改「执行方式 / 产出根目录 / 设定目标 / 记录运行状态」，保存后重新打开**还是改后的值**。
- [ ] 产出根目录写成 `.`（工作区根目录）能存下来，重新打开仍显示工作区根目录。
- [ ] 派生图的「派发计划」能生成内容（不再报「图 X 不存在」）。
- [ ] 文件图的设置与派发计划不受影响。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `derived-settings` 存储 + `deriveGraph` 合并
- `plan/build` 对派生图的支持
- 测试

## 追加需求（问题 4 诊断出来了，和第 4 个问题同一个根因）

**现象**：画布上的资源卡点开「半天无法加载」。

**根因（已证实）**：投影里存的是**归档前**的路径。实例投影 `12-04-projection-leftovers`：

```
taskRef: .specrune/tasks/12-04-projection-leftovers        ← 活跃路径（归档前写的）
task-prd -> .specrune/tasks/12-04-projection-leftovers/prd.md
```

而该任务**已经归档**到 `.specrune/tasks/archive/2026-12/`——`.specrune/tasks/12-04-projection-leftovers/prd.md`
不存在，所以点开读不到（前端等一个永远不来的响应）。

**为什么会有这条**：`run/list` 的恢复为了「不读会话、不重算」（R1-1 的设计），**直接用投影的 `document`**——
把归档前的资源路径也一起固化了。

**修法**：恢复时**重新生成 document 的结构**：`deriveDocument(task.fact, projection.steps)`——
它是纯函数（只 `existsSync` 查文件、不读会话），资源路径会按**当前 `taskDir`**（归档路径）算对；
`steps`/时间仍来自投影。`graph/load` 的派生分支同理。

## Out of Scope

（无）

## Open Questions

（无）
