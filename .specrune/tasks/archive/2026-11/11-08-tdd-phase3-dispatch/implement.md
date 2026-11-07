# 实施清单

## 步骤

1. `core/internal/specrune/workflowtemplates.go`：在 tdd 的 `in_progress` 块后新增 `in_progress-inline` 与 `in_progress-check-inline`；正文明确 2.1-2.3 由本会话执行、2.4 不派子代理。
2. `core/internal/specrune/config.go`：新增 `UnknownDispatchPhases()`，允许集 `mode` / `research` / `implement` / `check`，结果按字典序排序。
3. `core/internal/specrune/doctor.go`：加载 config；对未知 `dispatch.*` 键追加 warning；配置解析失败进 errors。
4. `core/internal/specrune/scaffold.go`：Dispatch 段加 Phase 3 边界注释。
5. 测试：
   - `workflowtemplates` 或 `dispatch_mode_test.go`：tdd 的路由矩阵、块存在性。
   - `config` 测试：`UnknownDispatchPhases` 的允许集、未知键、非 map 输入。
   - `cli` 测试：doctor 对 `dispatch.finish` 输出 warning 且退出码 0。
6. spec：`breadcrumb-routing.md` R1b 补 tdd check 侧；`backend/workflow-templates.md` 的 tdd 块数 6 → 8；`cli-commands.md` 或 `subagents.md` 补 doctor 的 dispatch 警告。

## 验证命令

```bash
cd core
go test ./... -count=1 -timeout 900s
go vet ./...
go build ./...
```

```bash
.\bin\specrune.exe specs --check
git diff --check
```

## 风险文件

- `core/internal/specrune/workflowtemplates.go`
- `core/internal/specrune/config.go`
- `core/internal/specrune/doctor.go`
- `core/internal/specrune/scaffold.go`
- `core/internal/cli/doctor.go`
- `.specrune/spec/backend/workflow-templates.md`

## Pre-start checks

- `grep -rn "tddWorkflowMD" core/` 确认模板只有一份来源。
- 确认 `Doctor` 在 `ProjectDisabledReason` 之后加载 config，禁用项目不产生配置警告。
- `go test ./core/...` 基线通过。
