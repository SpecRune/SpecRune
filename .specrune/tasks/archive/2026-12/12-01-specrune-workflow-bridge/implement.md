# 对接方案 · 实施

> 定案见 design.md：**Q1** fork 开 PR；**Q2** `ctx.provide`；**Q3** 默认自动；**Q4** 派生图不落盘。
> 三条硬原则：不改 `core/`、尽量改 workflow-lite、可再生数据不落盘。

## 第 0 步：验证技术前提（**不通过就停**）

- [x] 确认 `ctx.provide` 可用：
  ```js
  ctx.logger?.info?.(`provide 可用: ${typeof ctx.provide}`);
  ```
  - `function` → 继续
  - `undefined` → **停**，退回「SpecRune 落盘 `.state/current-task.json` + 对方轮询」
- [x] 确认 `specrune-task` 服务名无冲突（启动后看有没有 FAILED 日志）
- [x] 确认 `ctx.workspaceRegistry.list()` 在 workflow-lite 侧可用（返回带 `path` 的实体）

## 第 1 步：SpecRune 侧（~90 行 + 8 行接线）

- [x] **新增** `plugins/dsh/specrune_task.js`（约 90 行）
  - `createSpecruneTaskService({ contextKeyFor, debug })`
  - `remember(sessionId, repoRoot)`：缓存 `sessionId → repoRoot`（上限 64，FIFO）
  - `subscriberCount()`：有几个订阅者——`assemble` 据此决定要不要干活
  - `currentTask(sessionId)`：
    1. 查缓存；没有 → `null` + debug
    2. 读 `<repoRoot>/.specrune/.runtime/sessions/<contextKeyFor(sessionId)>.json` 的 `current_task`
    3. 指针为空 → `null`
    4. 判 `stale`：目录不存在 → `true`；否则读 `task.json` 取 `title` / `status`
    5. `phase` 映射：`planning→plan`、`in_progress→execute`、`completed→finish`；未知 → `plan`
    6. 返回 `taskDir` / `repoRoot`（绝对路径）——**只是路径，不做任何解析**
  - `onTaskChange(sessionId, cb)` / `notify(sessionId, task)`
  - **任何异常都不抛**，一律 `null` + debug
  - **`taskRef` 原样返回**，不做归一
- [x] **改** `plugins/dsh/plugin.js`（约 8 行）
  - 顶部 import（放 `panel_follow.js` 旁边）
  - `apply` 内 `ctx.provide("specrune-task", service)`
  - `assemble` 里（拿到 `root` 后）：
    ```js
    if (service.subscriberCount() > 0) {
      service.remember(sessionId, root);
      service.notify(sessionId, await service.currentTask(sessionId));
    }
    ```
  - **不动任何既有逻辑**
- [x] **新增** `plugins/dsh/test/specrune-task.test.mjs`（约 110 行）
  - 有任务 / 无任务 / `stale` 三种
  - 坏 JSON / 文件不存在 / 缓存未命中 → `null` 不抛
  - 键格式（含双键残留场景）
  - `onTaskChange`：每轮都通知（不按签名去重）、退订生效、任务消失通知 `null`
  - **没装 workflow-lite 时 `assemble` 零文件读**：spy `readFileSync`，断言 0 次
- [x] **新增** `.specrune/spec/plugins/workflow-lite-bridge.md`：字段、`stale` 语义、缓存限制、谁消费

## 第 2 步：workflow-lite 侧（fork，~700 行）

- [x] 从上游拉 feature 分支（**不动 `main`**）
  ```bash
  cd /Users/Dae/Downloads/codes/dsh-workflow-lite
  git checkout -b feat/specrune-derived-graph upstream/main
  ```

### 派生图生成

- [x] **新增** `src/host/workflowSteps.ts`（约 90 行）
  - `parseWorkflowSteps(markdown)`：`/^####\s+(\d+\.\d+)\s+(.+)/` → `{ id, title }[]`（纯函数）
  - `readCurrentStep(sessionQuery, sessionId)`：`readSession` → 从后往前找 `tool/call` → 正则 **`specrune\s+context.*--mode\s+phase.*--step\s+(\d+(?:\.\d+)?)`**（必须同时要求两段，防误匹配）
  - 任何异常 → `null`
- [x] **新增** `src/host/deriveGraph.ts`（约 120 行）
  - `deriveDocument({ task, steps })` → `WorkflowDocument`（当前步骤不进图，见文末偏差）
  - 步骤节点 + 资源节点（prd/design/implement/review）+ 边 + 位置（每步 y+132）
  - `settings.outputRoot = task.taskRef`
  - `workflowNameFor(task)`：标题清洗（空格/非法字符 → `-`、截断 64、冲突加目录名后缀）
- [x] **新增** `src/host/followTasks.ts`（约 90 行）
  - `listFollowEntries(ctx)`：遍历 `workspaceRegistry.list()` → 扫 `tasks/` + `tasks/archive/` → `WorkflowEntry[]`（带 `source: 'specrune'` / `workspace`）
  - `workspaceRegistry` 不可用且没给 fallback → **不列**（不拿宿主 cwd 冒充会话工作区；见文末偏差）

### RPC 接线

- [x] **改** `src/host/rpc/graph.ts`（约 40 行）
  - `graph/list`：`[...(await repository.list()).workflows, ...followEntries]`（**追加**）
  - `graph/load`：派生图 → `deriveDocument(...)` 现场生成
  - `graph/save` / `graph/delete`：派生图 → 拒绝
- [x] **改** `src/host/rpc/run.ts`（约 5 行）：`run/start` 对派生图返回错误
- [x] **改** `src/host/triggers/launcher.ts`（约 8 行）：投递前检查派生图，是就跳过并记原因（**第四条链路**）

### 消费与推进

- [x] **新增** `src/host/specruneTask.ts`（约 110 行）
  - `ctx.inject(['specrune-task'])` 订阅 `onTaskChange`
  - 有任务 → 确保实例存在 → 按 `step`/`phase` 推进节点状态
  - **图只建一次**：后续只改实例状态
  - `readSession` 每次通知都调一次（以本任务最近一次 `task start` 为边界）
- [x] **改** `src/index.ts`（约 5 行）：接线

### 客户端

- [x] **改** `src/shared/types.ts`（约 4 行）：`WorkflowEntry` 加 `source` / `workspace`
- [x] **改** `src/client/ui/shell/workflowView/useLaunch.ts`（约 4 行）：`launchBlocked` 加派生图分支
- [x] **改** `src/client/model/listView.ts`（约 25 行）：加「按来源」分组维度
- [x] **改** `src/client/ui/hub/workflows/WorkflowRow.tsx`（约 40 行）：派生图标记 + 暂停/继续按钮
  - 暂停 → `agent.cancel({ kind: 'user' })`（需给 `SessionPort` 加 `stop`，`AgentLike` 加 `status`/`cancel`）
  - 继续 → 发 `继续。当前任务 <taskRef>，进行到步骤 <step>（<标题>）。`
- [x] **改** `src/client/i18n/*.ts`（约 8 行）：文案

### 测试

- [x] `tests/host/deriveGraph.spec.ts`：图生成（步骤、资源、边、位置、图名清洗与冲突）
- [x] `tests/host/workflowSteps.spec.ts`：步骤解析、step 提取、误匹配不中、三层降级
- [x] `tests/host/followTasks.spec.ts`：扫任务目录、归档、跨工作区、registry 缺席
- [x] `tests/host/specruneTask.spec.ts`：订阅、实例推进、图只建一次
- [x] `tests/host/graphDerived.spec.ts`：list 追加、load 生成、save/delete 拒绝、`run/start` 拒绝、**触发器拒绝**
- [x] `tests/client/listView.spec.ts`：按来源分组

## 第 3 步：验证

```bash
# ① 上游零改动（必须为空）
cd /Users/Dae/Downloads/codes/SpecRune && git diff --name-only upstream/master..HEAD -- core/

# ② SpecRune 测试
node --test plugins/dsh/test/

# ③ workflow-lite 测试 + 格式
cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit

# ④ 真机：进任务 → 画布自动出图 → 换任务跟着换 → 暂停/继续 → 归档后仍可看
```

**基线（2026-12-01 实测，改动前）**：
- SpecRune：`133 total / 132 pass / 1 fail`（`locate.js` 状态档，macOS 符号链接，与本任务无关）
- workflow-lite：`1818 total / 1815 pass / 3 fail`（`watchKit` 1、`listView` 2，既有失败）

## 回滚

- SpecRune：`plugins/dsh/` 改动可独立回退；`core/` 从未改过
- workflow-lite：feature 分支删掉即回滚，`main` 始终等于上游

## 历史参照（**不要重新应用**）

```bash
git -C /Users/Dae/Downloads/codes/SpecRune show backup-workflow-interface-20261201:plugins/dsh/plugin.js
git -C /Users/Dae/Downloads/codes/dsh-workflow-lite show backup-local-11-commits-20261201:src/host/specruneService.ts
```

那套方案错在哪，见 design.md「十三、上一轮的墓碑」。


## 实施偏差与 Round 2 修复记录

计划定稿后实施时做了这些调整（都是实现层，不改变 Q1-Q4 与三条硬原则）：

1. **`deriveDocument({ task, steps })` 没有 `step` 参数**：当前步骤写进图会让实例的 `planId`
   随进度变、每次推进都重建实例，违背 design 五-7「图静态、状态动态」。步骤高亮由实例状态表达。
2. **「按来源」分组落在 `client/model/workflowList.ts` + `workflowView.tsx`**（`ListSpec` 的分组
   维度在那里），不是 `listView.ts`。
3. **新增 `follow/control` RPC**（`shared/wire/follow.ts` + `host/rpc/follow.ts`）：暂停/继续需要
   host 动作，现有端点没有落点；`SessionPort` 同时加 `stop`（`agent.cancel({ kind: 'user' })`）。
4. **通配订阅 `onTaskChange('*', cb)`**：画布不知道有哪些会话，必须能订阅所有会话；回调签名
   `(task, sessionId)`，具体会话订阅者也收到第二个参数。已写进桥规范并有测试。
5. **派生实例只在内存**（R1-4 修复）：不写 `runs/<id>/graph.json`、不写 `state.yaml`、
   不创建 `.workflow-lite/.gitignore`、不进 `instances.json`、不占 `index.current[session]`；
   实例 id 由图名确定性推导，重启后由会话事件与任务阶段重建。见 `host/runs/derived.ts`。
6. **每轮通知、不去重**（R1-1 修复）：`phase` 只在任务状态切换时变，同 phase 内的步骤推进只有
   每轮重读会话事件才看得见；消费者自己按 patch 签名决定要不要写。
7. **`readCurrentStep` 以本任务的 `task start` 为边界**（R1-2 修复）：找不到边界回 `null`，
   不把上一个任务的 `--step` 标到新任务上。
8. **额外保护**：`graph/create` / `graph/rename` 撞派生图名返回 `conflict`；`graph/versions` 对派生图
   返回空表；`graph/tags` 对派生图拒绝；派生图名分配避开存量文件图。
9. **测试夹具**：`tests/host/triggers.spec.ts` / `tests/trigger-skill-samples.mts` 各加一行 `stop`；
   `tests/shared/wire.spec.ts` 端点数 89 → 90（新增 `follow/control`）。
10. **新增 `src/host/runs/derived.ts` 偏离 design 的「不碰 `runs/`」**：派生实例只在内存，不进
    `instances.json`、不写 `graph.json` / `state.yaml` / `.gitignore`；这是 R1-4 的修复，design 的
    改动边界已同步。
11. **`workspaceRegistry` 缺席时不列**（R1-9 / R2-1）：`createFollowPort` 不再用 `process.cwd()` 兜底。
