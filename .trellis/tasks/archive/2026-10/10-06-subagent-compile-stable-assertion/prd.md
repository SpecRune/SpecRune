# 子代理路径的字节稳定闸门

## Goal

需求规格 §4.3-1 把「前缀逐字节稳定」定为对外硬约束。逐轮路径已由 §27 闭环
（`session_snapshot_test.go` 锁死「同段不落、变段落」），但子代理 context compile 一侧的
`CompileResult.Stable` 与 `PreviousSnapshotID` 已实现（`trellis/context.go:393-394`）却零
测试断言——全仓 `*_test.go` 无任何引用。本任务为编译结果补行为断言，让该硬约束在两条
路径上都有自动化闸门。

## 现状与机制

- `CompileContext` 算出 `Block` 后取 sha256，与 `LoadLatestSnapshotMeta(repoRoot, taskRef, agent)`
  的上一次快照比较：`Stable = prev.Hash == res.Hash`（`context.go:393-394`）。
- Latest 索引按 `(kind, taskRef, agent, contextKey)` 分键（`snapshot.go`），不靠时间戳排序，
  同秒多次编译无排序风险。
- 同包 `compile_admission_test.go` 已有全套夹具：`compileFixture` / `writeManifest` /
  `writeSpecFile` / `compileFor`，可直接复用。
- 本测试输入全部在 `t.TempDir()` 内，行为只依赖 module 内代码——无缓存新鲜性问题，
  不需要 Taskfile 前置行。

## Requirements

1. 新增测试文件 `core/internal/trellis/compile_stable_test.go`（同包，复用既有夹具），
   锁四条行为：
   - **首次编译基线**：`Stable == false` 且 `PreviousSnapshotID == ""`——没有前一次就
     谈不上「稳定」，这条是下面真值分支有意义的支点；
   - **同段两次**：同内容二次编译 `Stable == true` 且 `PreviousSnapshotID` 非空、等于
     第一次落盘快照的 ID；
   - **内容变化段**：改被清单引用的规范文件正文后编译 `Stable == false`；
   - **角色隔离**：同任务换 agent（如 implement → research）首次编译不继承 stable。
2. 同时断言 `Snapshot` 落盘的 `Meta.Stable` 与 `CompileResult.Stable` 一致（产物说谎
   与结果说谎同罪）。
3. 断言落在行为上：让第二次编译真的走「与前次比较」的路径，而不是只看字段非零。

## Acceptance Criteria

- [x] `compile_stable_test.go` 存在，四条行为各有命名用例或明确子断言
- [x] 变异验证：把 `Stable` 计算改坏（如恒置 false），用例红在**断言**上（不是编译失败）；
      还原后恢复绿
- [x] `cd core && go test ./... -count=1` 全绿，`golangci-lint run ./...` 0 issues
- [x] 不改任何生产代码；不改 Taskfile（本测试无缓存新鲜性问题）

## 非目标

- 不覆盖逐轮路径（§27 已有闸门）。
- 不为 `Hash` 字段单独立闸门——它是 Stable 的载体，随用例顺带断言格式即可，不另立用例。
- 不处理快照保留额度（eviction 已有 `TestSnapshotEvictionPrunesLatestKeys`）。
