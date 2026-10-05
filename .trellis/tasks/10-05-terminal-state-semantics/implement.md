# 执行计划

按依赖顺序。每步完成即验证，不攒到最后。

## 步骤

| # | 动作 | 验证 |
|---|---|---|
| 1 | **规格先行**：`docs/需求规格.md` 新增 §36（终态语义与解绑解耦） | §36 六小节齐；§N 只追加，未动既有编号 |
| 2 | `task.go`：白名单去 `done`；新增解绑谓词语义（仅 `canceled`）；`IsTerminalStatus` 留 `done` | `go build ./...` |
| 3 | `store.go` `FinishTask`：转 `completed` + 写 `completedAt`（幂等）+ **不**清指针 + 写失败报错 | 新增单测 |
| 4 | `store.go` `ArchiveTask`：`completedAt` 已有值则不重写（防 R4 回归）；`canceled` 仍不覆盖 | 新增单测 |
| 5 | `cli.go`：`task finish` 帮助文本改写（现文案是「清除本会话的任务绑定（不改任务状态）」，与新行为相反）；`statusLabel` 留 `done` 分支 | `--help` 文本断言 |
| 6 | 存量兼容测试：构造含 `status: "done"` 的 `task.json`，验证 `list` / `[n/m done]` / 展示 | 新增单测 |
| 7 | 端到端守护测试：`finish` → 指针存活 → `DeriveWorkflowStatus` 返回 `completed` → `BuildBreadcrumb` 产出 `[workflow-state:completed]` 正文 | **必须测注入产物，不能只测函数返回** |
| 8 | 改 `set-status` 现有测试：`set-status done` 用例改为断言退出码 2 | `go test ./...` 全绿 |

## 顺序理由

1 必须最先：仓库规则「改行为先改规格」，且步骤 2–5 的每处语义都要能指回 §36。
3 在 4 之前：两者都写 `completedAt`，先定 `finish` 的幂等写法再改 archive 的防覆盖，同一套判据。
7 放最后：它是本次任务的**核心断言**。前六步都可能「函数返回正确但注入仍是 no_task」——
   审计结论正是在这个缝隙里错的，只测函数等于重犯。

## 刻意不做

- 不改 `finish-work.md`（session 级命令，3.3 由恢复可达的 `completed` 面包屑承载）
- 不改面包屑**内容**（补 skill 名 / step id）→ C3
- 不动 `ValidateWorkflow` → C5
- 不给 `done` 做别名映射或写入兼容层 → 那是 workaround，词表会永不收敛

## 已知会连带失效的测试

`task_set_status_test.go` 有 6 处断言 `status == StatusDone`（第 104/272/365/375 行附近），
步骤 2 之后必然红。这是**预期内**的：那些用例断言的行为正是本次要删的。步骤 8 统一改写。