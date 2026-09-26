# 守护进程 create 丢 NoStart——--no-start 在 IPC 路径下仍自动绑定会话指针

## Goal

修复两个「静默不实行为」缺陷，让 create / archive 的实际行为与 CLI 输出一致：

1. **IPC 丢 `NoStart`**：`daemon/handler.go` 的 `taskCreate` 重建 `CreateParams` 时丢弃
   `NoStart` 字段（零值 false），CLI 的 `--no-start` 在守护进程路径下失效——create 拿着
   CLI 转发的会话身份自动写指针。
2. **archive 误报已提交**：`store.go` 的 `autoCommitArchive` 在 `session_auto_commit: false`
   时静默返回 nil，上层误读为 `Committed=true`，打印「✓ 已自动提交」但实际什么都没提交。

顺带给会话相关测试加宿主身份隔离，使 `go test ./...` 在任何宿主环境（pi/claude 等
注入 `TRELLIS_CONTEXT_ID` 的 shell）下稳定全绿。

## Background（已查明的事实）

- CLI 侧 `taskCreate`（`core/internal/cli/task.go`）正确解析 `--no-start` 并装入本地
  `CreateParams`；但 `a.call(ipc.MethodTaskCreate, ...)` 的 params map 未带 `noStart`。
- `ipc.TaskCreateParams`（`core/internal/ipc/methods.go`）没有 `NoStart` 字段。
- daemon `taskCreate`（`core/internal/daemon/handler.go`）重建 `CreateParams` 无
  `NoStart`（零值 false），且对空 contextKey 还会用 daemon 自身环境兜底解析。
- `CreateTask` 的守卫 `if !p.NoStart && p.ContextKey != ""`（`core/internal/trellis/store.go`
  约 :660）依赖两值；daemon 路径下 `NoStart` 恒 false。
- 仓库外直跑 CLI 不可见的原因：无宿主身份时 contextKey 为空，守卫第二条件兜住。
- 宿主注入 `TRELLIS_CONTEXT_ID` 后必现（2026-09-26 实测）：CLI 解析 env 得 contextKey
  传给 daemon → create 自动绑定 → 测试临时目录出现第二个指针
  （`$env:TRELLIS_CONTEXT_ID='pi_process_TEST'` 后 `specrune task create --no-start`
  即产生 `pi_process_TEST.json`）。
- `task_set_status_test.go` 四个用例因此在宿主内跑挂（`startForSession` 断言
  「恰有 1 个指针」）；剥掉环境变量后全绿——因果已用对照实验证实。
- `autoCommitArchive`（`core/internal/trellis/store.go` 约 :1060）：
  `if !cfg.SessionAutoCommit() { return nil }` → `ArchiveTask` 把 nil 当成功置
  `res.Committed=true` → CLI 打印「✓ 已自动提交」。实测 2026-09-26，本仓库
  `config.yaml` 即 `session_auto_commit: false`，归档后历史无该提交、移动全部挂在
  工作树，与打印不符。
- `session record` 对同一配置的输出是如实的（「session_auto_commit: false —— 跳过
  git stage/commit」），可作文案参照。

## Requirements

1. **IPC 参数补全**：`ipc.TaskCreateParams` 增加 `NoStart`（json tag `noStart,omitempty`）；
   CLI `taskCreate` 的 params map 带上 `noStart`；daemon `taskCreate` 透传给 `CreateParams`。
2. **同族审计**：逐个核对 task 变更类 IPC 参数（start / archive / set-* 族），把
   「CLI 解析了但 IPC 丢字段」的情况一并补齐——同为诚实性缺陷族，一次修完。
3. **archive 输出如实**：`session_auto_commit=false` 时 `res.Committed` 不置 true，
   CLI 不打印「✓ 已自动提交」；改为如实说明（参照 session record 的措辞风格，
   如「自动提交已禁用（session_auto_commit: false），归档移动未提交」）。
4. **默认路径零变化**：`session_auto_commit=true` 时归档自动提交的行为与文案不变。
5. **测试隔离**：会话相关测试（至少 `task_set_status_test.go` 全部用例）在测试根部
   `t.Setenv("TRELLIS_CONTEXT_ID", "")` 隔离宿主身份，不再依赖「宿主恰好没注入」。
6. **守护测试**：新增用例锁定「noStart 跨 IPC 不丢」（daemon handler 层直调或参数
   编解码断言均可，先红后绿）。
7. **规格先行**：§13/§15 及 `.trellis/spec/` 若有涉及 create 绑定与归档提交契约的
   表述，先补规格再动代码；`specs --check` 不引入新悬空。

## Acceptance Criteria

- [ ] 模拟宿主环境（`$env:TRELLIS_CONTEXT_ID='pi_process_12345'`）+ 守护进程运行中：
      `specrune task create <t> --no-start` 后 `.trellis/.runtime/sessions` 不新增任何指针
- [ ] 同环境下 `cd core && go test ./...` 全绿（修复前 `task_set_status_test` 4 用例失败）
- [ ] 守护进程停止（本地路径）行为不变：`--no-start` 照旧不绑定
- [ ] 新增守护测试锁定 noStart 跨 IPC 透传
- [ ] `session_auto_commit=false` 时 `specrune task archive` 输出不含「已自动提交」，
      含如实的禁用说明；任务移动照常完成
- [ ] `session_auto_commit=true` 时归档自动提交行为与文案不变
- [ ] `cd core && go test ./...` 全绿；`specrune specs --check` 无新悬空引用

## Notes

- 两个缺陷均于 2026-09-26 收尾 `09-26-task-cli-finish-done` 时发现（journal 会话 4）：
  NoStart 由收尾复跑测试暴露，误报由「归档声称已提交但历史无该提交」暴露。
- 修复注意与上游 Trellis 的 clean-room 纪律：只参照本仓库实现，不 import/复制
  `reference/`（若本地克隆已恢复）。
