# 执行记录（2026-09-26）

## 交付（worktree 分支 feat/spec-hygiene）

- `docs/需求规格.md` §12「规格引用校验（specs --check）」：命令面、三类检查、
  token 过滤规则（宁漏报不误报）、退出码契约（悬空即 1，与 --json 无关）。
- `core/internal/trellis/speccheck.go`：`CheckSpecRefs` 纯函数 + `RefProblem`/`CheckOutput` 契约类型。
- `core/internal/cli/context.go`：`cmdSpecs --check` 接线，进程内实现不经守护进程；
  `cli.go` 用法行更新。
- 测试：`speccheck_test.go`（trellis 包，三类检查/基准链/模块路径排除/需求规格缺失降级）、
  `spec_check_test.go`（cli 包，退出码与 JSON 契约）。

## 实测（对本仓库）

- 暴露 16 个真悬空：15 个 `.agents/notes/**`（笔记目录丢失，含被 journal 记录的
  2026-09-25 两条）+ `daemon/subagent_test.go`（fcaadcb 收窄 daemon 时被删，规格仍引用）。
- 误报修除过程反哺了规格：基准链补 `core/internal/`，域名首段（golang.org/x/sys）、
  `|` 分隔、任务工件名（implement.jsonl 等）三类排除规则入 §12.3。
- 途中修复一个契约缺陷：--json 分支曾提前 return 绕过退出码，悬空时 CI 会静默放行。

## 遗留

- 16 个悬空引用的处置（笔记内容已丢失：恢复 or 改写引用）由人决策，本任务只暴露。
