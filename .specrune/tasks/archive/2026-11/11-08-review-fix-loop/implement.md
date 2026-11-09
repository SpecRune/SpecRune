# 实施清单

## 步骤

1. **`specrune-review` 技能源**：在 `core/internal/specrune/assets/skills/specrune-review/SKILL.md` 增加「Review rounds and the ledger」段与 Step 6 的修订——账本格式、finding 字段/状态、fresh 复审规则、green 定义、3 轮上限、fix 轮由 implement 执行。同步复制到 `.agents/skills/specrune-review/SKILL.md` 与 `plugins/claude/skills/specrune-review/SKILL.md`。
2. **native workflow 模板**：改 `core/internal/specrune/scaffold.go` 的 Phase 2 面包屑（`in_progress`、`in_progress-inline`、`in_progress-implement-inline`、`in_progress-check-inline`）与正文 2.1/2.2/2.3/2.4；保持基础块 ≤6 行，`Steps 2.2-2.3` 覆盖新增必做步。
3. **tdd workflow 模板**：改 `core/internal/specrune/workflowtemplates.go` 的 Phase 2 面包屑（`in_progress`、`in_progress-inline`、`in_progress-check-inline`）与正文 2.4/2.5；保持 inline 块 ≤6 行与既有 `check.jsonl` / `no specrune-check sub-agent` 锚点。
4. **安装副本**：刷新 `.specrune/workflow.md`，通过 `specrune workflow --template native --force` 或等价写入刷新 `.template-hashes.json` 的 workflow 哈希；不要手改哈希。
5. **五宿主 check agent**：在 `plugins/{claude,opencode,pi,dsh}/agents/specrune-check.md` 与 `plugins/codex/agents/specrune-check.toml` 增加账本/轮次契约；同步 `.opencode/agents/specrune-check.md`、`.pi/agents/specrune-check.md`、`.codex/agents/specrune_check.toml`。
6. **守护测试**：
   - `core/internal/specrune/workflow_consistency_test.go`：新步骤可达、6 行上限、green 关键词。
   - `core/internal/specrune/breadcrumb_content_test.go`：基础/inline 块的循环文案与 `review.md` 锚点。
   - `core/internal/specrune/tdd_dispatch_test.go`：2.4/2.5 路由与 inline 文案。
   - `core/internal/specrune/agents_consistency_test.go`：五宿主 check agent 的账本/轮次句。
   - 技能三份副本的一致性由现有 `projectdisabled_skills_test.go` / `brainstormcoverage_test.go` 覆盖；需要时补内容断言。
7. **规范**：`.specrune/spec/task-workflow.md` 增加 Phase 2 review 闭环契约；`.specrune/spec/subagents.md` 增加 check agent 的账本/轮次边界；若块数/路由变化，同步 `breadcrumb-routing.md` 或 `consistency.md` 的事实表。

## 验证命令

```bash
cd core
go test ./... -count=1 -timeout 900s
go vet ./...
go build ./...
```

```bash
.\bin\specrune.exe task validate 11-08-review-fix-loop
.\bin\specrune.exe workflow sync --check
git diff --check
```

手工抽查：

```bash
.\bin\specrune.exe context --mode phase --step 2.2
.\bin\specrune.exe context --mode phase --step 2.3
```

确认两段都包含 fresh check / review.md / green / 3 轮；面包屑基础块与 tdd inline 块均不超过 6 行。

## 风险文件

- `core/internal/specrune/scaffold.go`（native 模板字符串，改一处会影响面包屑/正文/6 行测试）
- `core/internal/specrune/workflowtemplates.go`（tdd 模板与 `tdd_dispatch_test.go` 的硬编码 2.4）
- `core/internal/specrune/assets/skills/specrune-review/SKILL.md` 及两份副本
- `plugins/{claude,opencode,pi,dsh}/agents/specrune-check.md`、`plugins/codex/agents/specrune-check.toml` 及三份安装副本
- `.specrune/workflow.md`、`.specrune/.template-hashes.json`
- `workflow_consistency_test.go`、`breadcrumb_content_test.go`、`tdd_dispatch_test.go`、`agents_consistency_test.go`

## Pre-start checks

- `git status` 除本任务目录外干净；基线 `go test ./...` 通过。
- 确认 `.specrune/workflow.md` 当前哈希匹配 `.template-hashes.json`；若不匹配，先查清是否有用户改动，不直接覆盖。
- 确认 `specrune-review` 三份副本与五宿主 check agent 源/安装副本的当前内容一致；不一致先记录，避免把既有漂移算进本任务。
- 确认 `specrune task start 11-08-review-fix-loop` 的分解闸门可通过（本任务已写不拆理由）。

## 回滚点

- 模板/技能/agent 改动集中在单 commit，可整体 revert。
- `.specrune/workflow.md` 若被覆盖，可由 `specrune workflow --template native --force` 重建；`review.md` 是普通任务文件，回滚后残留无害。
