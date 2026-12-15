# 派生图从工具调用推断步骤

## Goal

不依赖 agent 跑 `--step`/进度命令，从它**做事时必然留下的痕迹**（工具调用、文件写入、命令、技能、子代理派发）推断工作流步骤，补上 1.1 需求探索、1.3 配置上下文、1.5 完成标准、2.3 修复、3.2 更新规范；2.4 回滚、3.1 调试复盘不显示（审查衍生，用户接受）。

## Confirmed Facts

- SpecRune 核心**没有步骤级状态**：`task.json` 无 step 字段（`store.go:34-47`），`specrune context --mode phase` 是纯读（`context.go:239-249`），skill 几乎不跑 `--step`（真实 27 个任务只有 19 次）。
- DSH 会话 `tool/call` 有 `name` + `arguments`（JSON 字符串）；`tool/result.meta.path` 是规范绝对路径（`dsh-tool-fs` 的 write/edit）。
- workflow-lite 已有 `readTriggeredSteps`（主会话 + `traceSession` 子代理）、`followTasks` 扫任务目录、`deriveGraph` 的 ARTIFACTS。
- 真实会话统计：write 37 次、edit 58 次、prd 写入 20、design 16、implement 18、review 39、`.specrune/spec` 8、`task add-context` 18、`git commit` 31——文件/命令信号远比 `--step` 丰富。

## Requirements

1. **文件写入信号**（主会话 + 子代理的 `write`/`edit`，路径取 `tool/call.arguments.file_path` 或 `tool/result.meta.path`）：
   - `prd.md` **首次写入** → 1.1（需求探索）；
   - `implement.jsonl` / `check.jsonl` 写入 → 1.3（配置上下文）；
   - `review.md` 写入 → 2.2（审查，主会话写 Verdict 也算）；
   - `.specrune/spec/**` 写入 → 3.2（更新规范）。
2. **命令信号**（已有基础上补）：`specrune task add-context` → 1.3；`task create`→1.0、`task start`→1.4、`task finish`/`archive`→3.4、`git commit`→3.3（已有）。
3. **技能信号**：`skill` 工具调用 `specrune-brainstorm` → 1.1（辅助，与 prd 写入合并去重）；`skill specrune-break-loop` → 3.1 调试复盘（调用即证据，没调用不显示）。
4. **1.5 推断**：prd.md 内容含「验收标准」/「Acceptance Criteria」且存在非 `TBD` 的 `- [ ]`，且 `implement.jsonl`/`check.jsonl` 非空 → 1.5（标 `inferred: true`）。
5. **2.3 修复**：2.2 之后再次出现 `specrune_implement` 派发 → 2.3（替代现有 reviewed 逻辑）。
6. **2.4 回滚（组合信号，中高置信）**：
   - `git revert <commit>` → 高；`git reset --hard` → 中高；`git restore <path>`（非 `--staged`）、`git checkout -- <path>`（带 `--`）→ 中；`git stash`（无后续 `git stash pop/apply`）→ 低-中；
   - 组合条件：事件在 `task start` 后、`task finish` 前，且之前有 `specrune_implement` 或源码 `write/edit` 活动；
   - 命中 → 2.4（`inferred: true`，图上标「（可能回滚）」）；`git checkout -b`、`git stash pop`、`git reset HEAD <file>` 不命中。
7. **3.1**：只在 `skill specrune-break-loop` 被调用时显示。
7. 信号合并进 `readTriggeredSteps`（`via` 区分 main/subagent；文件信号标 `via: 'file'` 或 main）。
8. 测试覆盖：各信号映射、首次写入、边界过滤、1.5 推断、2.3、2.4/3.1 不出现。

## Acceptance Criteria

- [ ] 真实任务（如任务 F/G）的图上出现 1.1（prd 写入）、1.3（add-context/jsonl）、3.2（spec 写入）等有证据的步骤，不依赖 `--step`。
- [ ] 1.5 在有 prd 验收标准 + manifests 非空时显示，并标「推断」。
- [ ] 2.3 在 2.2 之后再次 implement 派发时出现。
- [ ] 2.4：`git reset --hard` / `git revert` 在 implement 活动后命中；`git checkout -b` / `git stash pop` / `git reset HEAD <file>` 不命中。
- [ ] 3.1 只在 `skill specrune-break-loop` 调用时出现，没调用不显示。
- [ ] 主会话与子代理的文件写入都算；边界（task create）前的写入不并入。
- [ ] 既有测试 + 新增测试通过（基线失败除外）。

## 交付物

- `src/host/stepSignals.ts`（多信号解析）与 `readTriggeredSteps` 合并
- 1.5 推断（读任务文件）与 `shownSteps` 标记
- 测试（信号映射、边界、推断、2.4/3.1 不出现）

## Out of Scope

- 修改 SpecRune 核心/技能
- 新增 `specrune progress` 命令（上游提案，另议）
- 2.4/3.1 的启发式显示

## Open Questions

- 1.5 的「推断」标记在图上怎么显示：description 加「（推断）」——design 选此。
