# specs --check 接进 CI 闸门

## Goal

需求规格 §12 把 `specs --check` 定义为引用闸门，文档多处称其为「CI 闸门」，但
`.github/workflows/ci.yml` 只跑 `task test` / `task lint` / `task build`，且没有任何测试
拿真实规格树跑 `CheckSpecRefs`（`speccheck_test.go` 全用夹具）——闸门没有自动触发路径，
靠人记得跑。本任务交付一条拿**本仓真实** `.trellis/spec/` 与 `docs/需求规格.md` 跑
`CheckSpecRefs` 的 Go 测试，随 `task test`（`go test ./...`）自动执行，悬空引用即红。

## 现状与基线

- `CheckSpecRefs(repoRoot)` 在 `core/internal/trellis/speccheck.go`，返回 `[]RefProblem`；
  `IsExampleRef` 是退出码唯一判据入口（`path-example` 不算真错误，§12.5）。
- 真实树当前基线为绿：`go run ./cmd/specrune specs --check` 退出码 0，输出全部为
  `path-example` 分类项。
- `go test` 以包目录为 cwd；闸门测试放 `core/internal/trellis`（与被测函数同包），
  仓库根相对包目录恒为 `../../..`。

## Requirements

1. 新增闸门测试（`core/internal/trellis`，文件名 `speccheck_gate_test.go`）：以本仓根为
   repoRoot 调 `CheckSpecRefs`，存在任何**非** `path-example` 的问题即 `t.Fatal`。
2. 失败信息必须含完整问题清单（`路径:行号 [类型] 引用`），红的时候不用再跑一遍 CLI。
3. 锚点自证：测试启动时先断言仓库根标记存在（`../../..` 下同时有 `.trellis/spec/` 与
   `docs/需求规格.md`），缺失即 `t.Fatal` 而非 `t.Skip`——「找不到树就跳过」正是本任务
   要消灭的静默失效形态；注释里写明这条锚点契约与失败含义。
4. 不新增 Taskfile 目标、不改 ci.yml：测试在 `core/internal/trellis` 包内即被
   `task test` 的 `go test ./...` 覆盖，单一机制。
5. 断言 `docs/需求规格.md` 缺失时 § 检查会静默跳过（§12.3）这一点不适用：锚点契约保证
   规格文档恒在，§ 检查恒生效。

## Acceptance Criteria

- [ ] `core/internal/trellis/speccheck_gate_test.go` 存在，拿真实仓库树跑 `CheckSpecRefs`
- [ ] 任何非 `path-example` 问题使测试失败，失败输出含 `specPath:line [kind] ref` 清单
- [ ] 仓库根标记缺失时测试**失败**（不是跳过），信息说明锚点契约
- [ ] 人为在临时文件验证红灯路径：往真实规格文件写一条悬空 `§999` 引用，测试变红；
      还原后恢复绿（验证后必须还原，不留脏树）
- [ ] `cd core && go test ./...` 全绿，`golangci-lint run ./...` 无新告警

## 非目标

- 不改 `CheckSpecRefs` 本身的任何行为。
- 不把 `specs --check` CLI 输出接进 ci.yml（测试即闸门，避免双机制漂移）。
- 不清理现有 `path-example` 分类输出（那是 §12.5 设计内的审计项）。
