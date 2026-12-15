# 实施：派生图设置与派发计划

> 定案见 design.md：方案 A。

## 第 1 步：设置存储

- [x] 新增 `src/host/store/derivedSettings.ts`：`readDerivedSettings(dataDir, name)` / `saveDerivedSettings(dataDir, name, settings)`（原子写）。
- [x] `deriveGraph.ts` 的 `deriveDocument` 接受可选 `settings` 覆盖（默认值之上合并）。
- [x] `specruneTask.ts` / `rpc/graph.ts` 的派生图分支读设置并传给 derive。

## 第 2 步：`graph/save` 对派生图

- [x] 派生图不写图文件，写 `derived-settings`；文件图行为不变。
- [x] `outputRoot` 的 `.` 存得下（写路径时保留 `WORKSPACE_ROOT`）。

## 第 3 步：派发计划

- [x] `rpc/plan.ts`：先查派生实例 document / 投影；有就用它编译，没有走原文件路径。
- [x] `compileWorkflow` 抽出能直接吃 document 的入口（或加可选参数）。

## 第 4 步：测试

- [x] 设置写入后 derive 仍保留（不被覆盖）。
- [x] `.` 存下、读回是工作区根。
- [x] 派生图 `plan/build` 出计划；文件图不变。

## 第 5 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删设置读取与 plan 的派生分支。
