# 设计：派生图从工具调用推断步骤

## 一、数据流

```
readTriggeredSteps(query, sessionId)
  → mainStepsFrom（--step + 命令 + 派发，已有）
  → stepSignals（新）：主会话 + descendants 的 write/edit/skill/bash 事件
      → 文件信号：prd 首次写 → 1.1；jsonl → 1.3；review → 2.2；.specrune/spec/** → 3.2
      → 技能：specrune-brainstorm → 1.1
      → 命令：task add-context → 1.3（已有命令表补充）
  → 合并 TriggeredStep[]（去重，main 优先）
```

- 路径归一：`tool/call.arguments.file_path`（相对/绝对）+ `tool/result.meta.path`（绝对）；用会话 `cwd` 解析成仓库内相对路径，匹配 `<taskDir>/prd.md` 等。
- 边界：`task create` 之后的事件才算（已有 `taskBoundary`）。
- 首次写入：同一文件只取最早一次（1.1）；后续写入不算新步骤。

## 二、1.5 推断

- 读 `<taskDir>/prd.md`：含 `## 验收标准` / `## Acceptance Criteria` 且有非 `TBD` 的 `- [ ]`；且 `implement.jsonl`/`check.jsonl` 非空（条目数 > 0）。
- 满足 → `TriggeredStep { id: '1.5', via: 'main', inferred: true }`；`deriveGraph` 的节点 description 加「（推断）」。
- 只在任务已 `task start` 后（避免 planning 期间误报）。

## 三、2.3 修复

- `mainStepsFrom` 的 `reviewed` 逻辑保留：`specrune_check` 之后再次 `specrune_implement` → 2.3（已有）；补测试「2.2 后第二次 implement → 2.3」。

## 四、2.4 与 3.1（break-loop）

- 3.1：`skill` 工具调用 `specrune-break-loop` → 3.1（技能调用是明确意图）；没调用不显示（低置信启发式不做）。
- 2.4 组合信号（`rollbackStepOf`）：
  - `git revert` → 高；`git reset --hard` → 中高；`git restore <path>`（非 `--staged`）、`git checkout -- <path>` → 中；`git stash`（无 pop/apply）→ 低-中；
  - 组合：`task start` 后、`task finish` 前，且之前有 `specrune_implement` 或源码 `write/edit`；
  - 排除：`git checkout -b`、`git stash pop/apply`、`git reset HEAD <file>`；
  - 命中 → 2.4（`inferred: true`，description 加「（可能回滚）」）。

- 不产生任何信号；`shownSteps` 只画有证据的步骤 → 自然不显示。

## 五、兼容与回滚

- 新信号是 `readTriggeredSteps` 的补充；`--step`/命令/派发原有行为不变。
- 回滚：revert `stepSignals.ts` 与合并点。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 工具调用 + 文件写入 + 命令 + 技能多信号（workflow-lite 端） | 不依赖 agent 纪律、不改核心；精度 1.1/1.3/3.2 高，1.5 中 |
| B | 新增 `specrune progress` 命令（核心）+ 技能/插件提醒 | 精度最高但要改核心/技能，且 agent 不调用仍无记录 |
| C | 文件 mtime 轮询（不知道谁写的） | 无会话事件，无法区分任务/步骤，误报高 |

选 **A**：agent 做事的工具调用不可避免，信号可靠；不改 SpecRune。

## 六、决策摘要

- **选择**：方案 A（多信号）。
- **原因**：不依赖 agent 跑进度命令；文件/命令/技能是任务执行的必然产物。
- **代价/权衡**：1.5 是推断（标「推断」）；2.4/3.1 不显示；路径解析要处理相对/绝对。
- **影响范围**：`stepSignals.ts`、`workflowSteps.ts`、`deriveGraph.ts`、`followTasks.ts`（读任务文件）、测试。
- **重新评估条件**：上游接受 `specrune progress` 命令后，切到显式记录。
