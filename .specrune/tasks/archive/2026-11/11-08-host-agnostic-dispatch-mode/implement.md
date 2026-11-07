# 实施清单

## 步骤

1. `config.go`：`DefaultCodexDispatchMode` 改为 `DefaultDispatchMode`；新增 `DispatchMode()` 与 `DispatchPhase(phase)`；删除 `CodexDispatchMode()`。
2. `workflow.go`：`ResolveBreadcrumbKey` 按 status 推导阶段并选择块；`ResolveEffectivePlatform` 泛化 inline 后缀；新增块名常量。
3. `scaffold.go`：配置模板改 Dispatch 段；新增 `in_progress-implement-inline` / `in_progress-check-inline` 块；`workflow.md` 注释改 `dispatch.mode=inline`。
4. `store.go`：`HasSubagentPlatform` 把 `.codex` 并入目录判断，删掉 config 分支。
5. 新增 `core/internal/cli/workflow.go` 的 `cmdWorkflowSync`，或在现有 workflow 命令下加 `sync` 子命令。
6. `cli.go`：注册 `workflow sync` 的帮助与参数。
7. `lifecycle.go`：`specrune update` 调用 workflow sync。
8. `.specrune/config.yaml`：本仓库配置同步。
9. 测试：配置读取、per-phase 路由、平台标记、sync 幂等、模板断言。
10. spec：更新 `backend/injection-chain-impl.md` 的「只有 Codex」；检查 `breadcrumb-routing.md`、`subagents.md`、`backend/workflow-templates.md`、`task-workflow.md`。

## 验证命令

```bash
go test ./core/...
go vet ./core/...
go build ./core/...
```

## 风险文件

- `core/internal/specrune/config.go`
- `core/internal/specrune/workflow.go`
- `core/internal/specrune/store.go`
- `core/internal/specrune/scaffold.go`
- `core/internal/cli/cli.go`
- `core/internal/cli/lifecycle.go`
- `core/internal/specrune/breadcrumb_taskslot_test.go`
- `.specrune/config.yaml`

## Pre-start checks

- `grep -rn "CodexDispatchMode" core/` 在实现后应为零命中。
- `grep -rn "codex.dispatch_mode" .` 的剩余命中逐个判断：模板和当前文档要改，历史任务与归档不改。
- 确认现有 `specrune workflow` 命令的子命令结构与注册方式。
- `go test ./core/...` 基线通过。
