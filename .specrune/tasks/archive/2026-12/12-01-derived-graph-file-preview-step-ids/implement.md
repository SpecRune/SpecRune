# 实施：派生图资源预览与步骤编号

> 定案见 design.md：方案 A（资源用 repoRoot 相对路径；label 加编号）。

## 第 0 步：验证前提

- [ ] `artifactNodes` 的路径生成（`join(task.taskDir, file)`）。
- [ ] `files.ts:214` 的 `join(cwd, display)` 解析。
- [ ] `deriveGraph` 的步骤 label 与 `specruneStarterGraph` 的 label。

## 第 1 步：资源路径改相对

- [ ] `artifactNodes` 的 `value` 改为 `relative(task.repoRoot, join(task.taskDir, file))`；不在 repoRoot 下回退绝对路径。
- [ ] 测试：资源 item 路径是相对路径（不以 `/` 开头），且 `join(repoRoot, value)` 等于原绝对路径。

## 第 2 步：步骤编号

- [ ] `deriveDocument` 的步骤节点 `label = \`${step.id} ${preset.label}\``；未知预设回退 `\`${step.id} ${step.title}\``。
- [ ] `specruneStarterGraph` 的 14 步 label 同样加编号。
- [ ] 测试：label 断言改「1.1 需求探索」「2.1 实现」等。

## 第 2.5 步：归档回退（SpecRune 端）

- [ ] `plugins/dsh/specrune_task.js` 的 `resolveTaskDir`：`tasks/<task>` 不存在时扫 `tasks/archive/<YYYY-MM>/<task>`，找到就用归档目录；找不到仍返回原路径（stale）。
- [ ] 测试（`plugins/dsh/test/specrune-task.test.mjs`）：归档目录存在 → taskDir 指向 archive；不存在 → stale。
- [ ] 注意：SpecRune 仓库改动需同步到 `~/.dsh/specrune`（真机验证时）。

## 第 2.6 步：派生图布局持久化

- [ ] 新增 `dataDir/layouts/<图名>.json` 存储（`{ nodes: { id: {x,y} }, viewport }`，原子写；图名 `checkName`/`normalizeName` 与 `workflows/` 同规则，路径用 `paths.ts` 的目录常量）。
- [ ] `rpc/graph.ts` 的 `graph/save`：派生图分支改为 `normalizeDocument` 校验后，写布局文件并返回 `ok`（hash 空）；文件图路径不变。
- [ ] `rpc/graph.ts` 的 `graph/load` 派生图分支：`deriveDocument` 后应用布局（节点 id 匹配的 position、viewport）。
- [ ] 测试：派生图 save 返回 ok、布局文件写入、load 应用布局、重启后仍在（新进程读文件）、`workflows/` 无整图副本。

## 第 3 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- revert 两处改动；图结构不变。
