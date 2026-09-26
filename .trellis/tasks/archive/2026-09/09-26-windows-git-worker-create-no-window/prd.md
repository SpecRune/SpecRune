# Windows 无控制台子进程闪黑框——git/worker 启动补 CREATE_NO_WINDOW

## Goal

守护进程以 DETACHED_PROCESS 启动后无控制台可继承，其派生的 git.exe（会话收敛/journal 提交）每次都会分配新可见控制台，表现为注入时弹出若干黑框瞬间消失。同 bug 类共 3 处：trellis/git.go RunGitFull 无 SysProcAttr（主犯，注入路径必经）、cli/spawn_windows.go spawnDetached 缺 CREATE_NO_WINDOW、cli/channel_supervisor.go worker 启动完全没设。修复：加平台文件 hideChildWindow（Windows 设 CREATE_NO_WINDOW，其余平台空实现），三处统一套用；不叠加 DETACHED_PROCESS 与 CREATE_NO_WINDOW（互斥）。

## Requirements

- `trellis` 包新增平台分支文件对，提供 `hideChildWindow(cmd)`：Windows 设 `CREATE_NO_WINDOW`（0x08000000），其余平台空实现；`RunGitFull` 单点套用（所有 git 调用都经此函数）。
- `cli/spawn_windows.go` 的 `spawnDetached` 补 `CREATE_NO_WINDOW`，与既有 `CREATE_NEW_PROCESS_GROUP` 按位或。
- `cli` 包新增平台分支文件对，提供 `applyWorkerSpawnAttrs(cmd)`：Windows 设 `CREATE_NO_WINDOW`；`channel_supervisor.go` worker 启动处套用。
- 不叠加互斥标志：daemon 自身保持 `DETACHED_PROCESS`（无控制台），子进程用 `CREATE_NO_WINDOW`（隐藏控制台），两者不得同时给一个进程。
- 不改 Ctrl-C / 进程组语义：本任务只消灭多余可见控制台，不调整信号传播。
- 结构性测试锁死 CreationFlags（照 `hookproc_windows_test.go` 模式），不靠人工观察。

## Acceptance Criteria

- [ ] `core/` 下 Windows 原生 `go build ./...`、`go vet ./...`、`go test ./...` 全过
- [ ] `GOOS=linux` / `GOOS=darwin` 交叉编译通过（平台文件 build tag 正确，非 Windows 行为零变化）
- [ ] 结构性测试：git 调用、supervisor 启动、worker 启动的 cmd 均含 `CREATE_NO_WINDOW`
- [ ] 非 Windows 路径的 SysProcAttr 语义不变（`Setpgid` 等保持原样）

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
