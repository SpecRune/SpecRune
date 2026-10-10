# 决策记录：10-06-specs-check-ci-gate

- 来源任务：`.trellis/tasks/archive/2026-10/10-06-specs-check-ci-gate`
- 归档日期：2026-10-06
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`backend`（按 implement.jsonl / check.jsonl 里的 `.trellis/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 决策

**D1：Go 测试而非 Taskfile 目标。**
两条路线（测试 vs `task spec-check` 目标）都能满足「接进 task test」；选测试因为
单一机制——`go test ./...` 自动覆盖，不需要在 Taskfile 里再维护一条与 CLI 二进制
耦合的命令（还得先 build 才能跑）。Taskfile 路线的唯一优势（独立跳过）恰是反目标：
闸门应该恒跑。

**D2：失败而非跳过（锚点契约）。**
测试定位仓库根用包目录相对路径 `../../..`（`go test` 以包目录为 cwd，测试文件与
被测包同目录，锚点恒定）。找不到 `.trellis/spec/` 或 `docs/需求规格.md` 时 `t.Fatal`：
本任务的根本病因是「闸门靠人记得跑」，`t.Skip` 会在标记被改名/移动时无声熄灭，
复刻同一种失效。代价是裸 `core/` 拷贝跑不了测试——本 module 只在本仓开发，
`task test` 是仓库约定，接受。

**D3：判真错误用 `IsExampleRef`。**
`CheckSpecRefs` 把「解析不出但本来就不该解析」的 token 归为 `path-example`
（§12.5），照常输出但不进退出码。闸门测试与 CLI 退出码共用同一判据入口，
避免两处各写一份过滤逻辑后漂移。

## 备选方案

- **Taskfile 目标 `task spec-check`**（否决）：双机制（测试 + 目标）必然漂移；单目标则
  不在 `go test ./...` 内，CI 得显式加一步，且目标要依赖先构建出的二进制。
- **`t.Skip` 当找不到仓库树**（D2 否决）：静默失效 = 本任务要修的病根。
- **测试放 `core/internal/cli`**：离 `CheckSpecRefs` 远一层，且 cli 包已有大量
  CLI 契约测试；trellis 包才是 speccheck 的家。
