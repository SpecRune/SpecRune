# Implement — 子代理派发迁移到 pi-subagents 进程内机制

前置：PRD 与 design.md 已就绪；`TRELLIS_DEVELOPER` 未持久化，终端命令需带 `TRELLIS_DEVELOPER=jiasui`。

## 顺序清单

### 1. 规格先行（无代码）
- [ ] `docs/需求规格.md` §2 追加决策记录：运输层换 pi-subagents；理由三条（execFileSync 卡死、子进程冷启动、自研链路维护成本）；明确放弃「主会话崩溃后子代理存活」。
- [ ] §4.5 重写：编译-派发两步模型、`context compile` 契约、pi.events 等待、parentSession 闸门。
- [ ] §4.4 快照一节核对：记录时机改为 compile，措辞同步。
- [ ] 自查：三节无矛盾。

### 2. `context compile` 子命令（daemon + CLI + ipc）
- [ ] 从 `internal/daemon/subagent.go` 剥离编译步骤为独立方法；新增 RPC 方法（ipc/methods.go 注册）。
- [ ] CLI 子命令 `specrune context compile`（cli/ 下，风格对齐现有子命令），stdout 单行 JSON。
- [ ] 快照记录挂在编译成功处，snapshotId 回传。
- [ ] research 无 task 豁免保留；implement/check 无 task 报错（文案沿用现状）。
- [ ] 编译逻辑的单测从 subagent_test.go 迁到新路径并保持通过。

### 3. 扩展重写（模板源 `core/internal/trellis/piplatform/extension.ts`）
- [ ] 删除 `execFileSync`，全部 CLI 调用改 `node:child_process` 的异步 execFile + Promise 包装。
- [ ] `trellis_subagent.execute` 按 design.md §2 骨架重写：动态 import → 服务缺失报错（含安装指引）→ compile → spawn → 事件等待（先订阅后 spawn，getRecord 500ms 轮询兜底）→ 超时 abort → 终态映射（completed/failed/aborted/timeout）。
- [ ] details.kind 仍为 `specrune-subagent`，state 取值更新；`tool_result` 钩子的失败判定同步更新。
- [ ] 递归闸门：初始化时读会话首行 `parentSession`，子会话直接 return（不注册工具、不挂钩子）；读失败按非子会话处理 + console 警告。
- [ ] 删除 `SPECRUNE_SUBAGENT_CHILD` 相关读取逻辑。

### 4. 删除 spawn 编排（Go 侧）
- [ ] 删 `internal/daemon/subagent.go` 的 spawn 编排、`pi.go` 的 `buildSubagentCommand`/`ResolvePiCommand`/`childEnv`/`hideSubagentWindow`。
- [ ] 删 `pi_unix.go` / `pi_windows.go` 及 `pi_windows_test.go`。
- [ ] 删 CLI `subagent spawn` 命令（cli/misc.go）与 ipc 的 SubagentSpawnParams / 方法注册。
- [ ] `subagent_test.go` 中 spawn 编排测试删除；编译相关测试随步骤 2 迁移。

### 5. 验证
- [ ] core/ 下 `go build ./...`、`go test ./...` 全过。
- [ ] `grep -rn "SubagentSpawn\|execFileSync\|SPECRUNE_SUBAGENT_CHILD" core/ .pi/ .agents/` 零命中。
- [ ] `specrune context compile --role research --json`（无 task）返回 spec 目录树概览 JSON，daemon 侧快照有记录。
- [ ] 重建二进制并刷新 dogfood：`.pi/extensions/specrune/index.ts` 与模板源一致（diff 为空）。

### 6. 端到端验收（主会话执行）
- [ ] 通过 trellis_subagent 派发 trellis-implement 执行轻任务（如「读 prd.md 并复述验收标准」）：派发期间 TUI 可交互、进度可见；结果完整返回。
- [ ] 检查子会话转录：无 trellis_subagent 工具注册、无工作流上下文二次注入。
- [ ] 顺手解锁挂起任务 `09-26-trellis-research`：用新机制派发其实现，作为新机制的第二个真实用例。

## 验证命令

```bash
cd core; go build ./...; go test ./...
specrune context compile --role research --json
```

## 风险文件 / 回滚点

- `internal/daemon/subagent.go` — 编译逻辑剥离时最易误删快照记录，diff 审查重点。
- `piplatform/extension.ts` — 唯一的 TS 源，无类型检查基建，靠 `node --check` 与端到端验收兜底。
- 回滚：整任务单分支 revert；规格三节随 revert 回退。

## 开工前检查

- [ ] daemon 正在运行（`daemon.pid` 新鲜）——步骤 5/6 需要。
- [ ] pi-subagents 已安装且 `getSubagentsService()` 可取（本机已装，全局 settings 里有）。
