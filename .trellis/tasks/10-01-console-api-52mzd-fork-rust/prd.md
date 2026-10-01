# 删除 console API（52mzd fork 已 Rust 直读文件）

## 背景

52mzd fork（统一工作台 + Tauri 桌面壳）已改为 Rust 直读 `.trellis/` 文件，不再消费本仓库 `/api/*` 九端点与 SSE。console API 的唯一消费者消失——按仓库归零哲学（D2 先例：删守护进程层时「归零而非减到 120 行」）整体删除，不加迁移壳。

用户裁决（2026-10-01）：fork 直读所依赖的**磁盘格式契约新设独立 spec 文件** `.trellis/spec/backend/disk-format.md` 锚定；Go 侧改磁盘格式先改该文件。

版本：**v0.1.6**（breaking：删 CLI 子命令；0.x 阶段沿用 v0.1.4 前端迁出先例，进修订记录）。

## 删除范围（Go 代码，已逐符号查证消费者）

| 目标 | 依据 |
|---|---|
| `core/internal/console/` 整包（5 文件，约 1173 行） | API 无消费者 |
| `core/internal/cli/console.go`（cmdConsole） | 命令归零 |
| `cli/cli.go`：`case "console"` 分支 + help「观察」段 console 行 | 挂载点 |
| `cli/help_test.go` 根命令清单 `"console"` | §14.5 清单与帮助两侧同步 |
| `cli/env_contract_test.go`：`SPECRUNE_CONSOLE_ADDR` 行 | env 契约消失 |
| `core/internal/platform/` 整包 5 文件（browser.go + openurl_{darwin,unix,windows,other}.go） | 唯一消费者是 `console --open` 的 `platform.OpenURL`（cli/console.go:47），连带归零 |
| `ipc/methods.go`：`RepoStatus` 结构 + 相关注释 | 唯一消费者是 `/api/status`、`/api/tasks` |

**保留（有活消费者，仅注释改写）**：
- `ipc.TaskSummary`（cli/task.go）、`ipc.SessionContextResult`（cli/context.go、hookserve.go）
- `trellis.SpecFile` / `LoadSpecFile` / `ListSpecs`（`cmdSpecs --json`、`specs --check`）——`spec.go:13-16` 与 `:39` 注释锚点（console-api.md / §18.2）改写为 `specs --json` 输出契约
- `trellis.TaskSummaryOf`（cli/task.go:593）

## 新建

`.trellis/spec/backend/disk-format.md`——fork Rust 直读的磁盘格式锚点，内容与写盘代码逐键核对：
- `task.json` 键名 = `trellis.Task` json tag（写盘方 task create/start/finish/archive）
- 任务目录布局：`MM-<slug>`（§28 大小写映射）、活跃 `.trellis/tasks/`、归档 `archive/<YYYY-MM>/`
- 产物四件套 `prd/design/implement/record` + `implement.jsonl` / `check.jsonl` 行格式
- 快照落盘结构（`.trellis/.specrune/`）与索引 JSON 键
- spec frontmatter 键（scope/globs/tags/priority/always）
- 纪律：Go 改上述键名/布局先改本文件，fork 按语义化版本感知
- 边界声明：只覆盖磁盘形态；已删除的 HTTP API 不再有任何契约

## 删除/改写范围（spec 与文档）

- `.trellis/spec/backend/console-api.md` 整文件删除
- `index.md`：文件清单行 console-api.md → disk-format.md；硬约束第 8 条（控制台只读）改写
- `directory-structure.md`：头部「不覆盖」清单、唯一 main 行（去控制台）、ipc DTO「三方共享」→「两方」并去 RepoStatus、包职责表删 platform 与 console 行、导入方向改写、platform 5 文件注删除
- `test-thinking-guide.md:72`：console-api.md 链接改指 quality-guidelines.md
- `quality-guidelines.md` 测试纪律节：迁入 console-api.md §6 的「两条假绿陷阱」（EvalSymlinks 不解析 Windows junction、跳过必须自证前提可表达；t.Chdir 全进程级 → 包内禁 t.Parallel）——知识留、宿主换
- `docs/功能对比-与上游Trellis.md`：258（record.md 枚举）、259（console --no-daemon）、260（console --json）三行改写

## 需求规格改写清单（docs/需求规格.md，先规格后代码，§N 只追加不重排）

1. 行 3：状态 v0.1.5 → v0.1.6，日期追加「v0.1.6 修订：2026-10-01」
2. 行 18 后：追加 v0.1.6 修订记录（API 删除 + platform/RepoStatus 连带归零 + 契约锚点 console-api.md → disk-format.md）
3. §1.3（:47）：去「附带一个只读控制台 API…」
4. §1.4（:51）：「控制台保持只读」项改写
5. §2 产品形态（:62）、进程形态尾句（:66）、控制台深度（:68）：改写/标废弃
6. §3.1（:88-92 命令列表去 console；:107 console/ 包行删）
7. §3.2 单二进制（:134）：组成改写（CLI + hook-serve）
8. §6.1-7（:318）：整条标已废弃（v0.1.6，编号保留）
9. §6.2（:327）：「控制台写操作」项改写
10. §9 里程碑 M3（:382）：留档标注
11. §13.3（:630）：SPECRUNE_CONSOLE_ADDR 行删除 + v0.1.2 样式尾注
12. §14.5（:744-749）：根命令清单去 console + 墓碑标注
13. §18 整节（:964 起）：节头加墓碑注（v0.1.6 整节废弃，编号保留，磁盘契约迁 disk-format.md）
14. §18.5 墓碑注尾句（:1020）：「以 §18.2 与 console-api.md 为准」改写
15. §26 验收（:1594）：「specrune console 启动」项标注删除

## 验收标准

- AC1 规格先行：v0.1.6 修订记录与上述锚点全部改写完成；§N 零重排；历史留档（§3.2 留档、§21、§22、§26 墓碑区）一字不动
- AC2 代码归零：`grep` `internal/console`、`SPECRUNE_CONSOLE_ADDR`、`platform.OpenURL`、`RepoStatus`（ipc 定义处）零命中；无关同名（hookproc_windows.go console 子系统、mem.go console.log 注释）不动
- AC3 构建测试：`cd core && gofmt -l`、`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿；`specrune help` 不含 console
- AC4 spec 同步：console-api.md 删除；disk-format.md 与写盘代码逐键一致；index / directory-structure / test-thinking-guide / quality-guidelines 同步且无死链
- AC5 文档同步：功能对比三行改写

## 不做

- 不加迁移壳或占位输出（`specrune console` 直接落入「未知命令」）
- 不动仅提「看板」的历史注释（mem.go:22、context_compile_test.go:86 等——如实记录当时动机）
- 不动 §28（落盘键大小写映射）既有内容，disk-format.md 引用它而非复制它
