# 拆分 internal/specrune 单包为按上下文分层的小包

## 目标

`core/internal/specrune` 已经长成 85 个源文件、29245 行、约 900 个导出符号的单包，包内没有任何强制边界：任务状态机写在 `store.go`、规范校验与更新器互相引用，改一处要在整个包里找影响面。把这一个包按限界上下文拆成若干兄弟包，用仓库已有的导入方向门禁守护依赖 DAG，让"改动互相干扰"在编译期和测试期就被挡住；对外行为、CLI 界面、磁盘格式零变更。

## 已确认事实

- 规模：`core/internal/specrune` 非测试源文件 85 个、31505 行、约 900 个 `func [A-Z]` 导出符号；超 1200 行的 4 个文件：`skillsinstall.go` 1993、`store.go` 1609、`updater.go` 1372、`scaffold.go` 1280（另有 `context.go` 1123、`active.go` 1101、`speccheck.go` 1097、`ablationstore.go` 1060 逼近上限）。
- 测试规模：`internal/specrune` 129 个测试文件 34023 行，`internal/cli` 87 个测试文件 27243 行；`cli` 非测试源 37 文件 16898 行（最大 `task.go` 1802、`lifecycle.go` 1545）。
- 已有门禁：`core/internal/specrune/dirstructure_test.go` 的 `internalAllowedImports` 表已强制 9 个兄弟包的依赖方向（`cli→{decisions,fslock,ipc,jscompat,mem,specrune,tracker,ui}` 等），新增包不登记即测试失败；`TestOnlyOneGoModule` 锁定唯一 go.mod。
- 依赖只有 3 个（`klauspost/compress`、`x/sys`、`x/text`），运行形态是 per-call stdio 子进程，无 DB 无端口，持久化只有 `.specrune/` 文件树（`req:architecture#injection-bridge-process-shape`、`req:engineering#dependency-selection`）。
- 耦合实况（对 85 个文件做标识符共引用统计）：耦合是弥散球而非清晰团 —— 34 个文件落进同一个强连通团，`paths.go`/`store.go`/`task.go` 是枢纽；`store.go` 里同时住着 `CreateTask/StartTask/FinishTask/ArchiveTask` 这类状态机逻辑和通用 JSON 读写。机械按相似度切文件切不出干净边界，必须按概念定边界、用依赖方向约束。
- 导出符号全部在 `internal/` 下，模块外无消费者，搬包不必保留兼容别名（证据：`core/go.mod` 的 `module specrune`，无 exported API 承诺）。
- 规格侧要被同步改动的锚点：`.specrune/spec/architecture.md` 的「组件」段、`.specrune/spec/core/directory-structure.md` 的导入方向散文，二者都由测试或人工审阅守护。
- 用户选择的方向：按限界上下文拆子包、依赖方向用测试守护、只做拆包不做 DDD 分层（用户原话：单包太大不容易维护、可能互相干扰，认可 Go 惯例式的包边界）。

## 需求

- 目标形状：`internal/specrune` 按上下文拆成兄弟包（`disk`、`config`、`spec`、`task`、`workflow`、`session`、`install`、`project`、`doctor`），沿用 `core/internal/` 现有的扁平兄弟布局，不引入 `internal/specrune/<ctx>` 嵌套导入路径。
- 分层规则：底层包（`disk`、`config`）不依赖任何上下文包；上下文包只依赖底层包与方向表允许的同层边；`cli` 在最顶层；禁止反向依赖与环。
- 门禁：`internalAllowedImports` 表迁出 `specrune` 包到独立的架构测试包，覆盖全部新包；新增包不登记、出现未登记边都必须令 `go test` 失败。
- 混放拆开：`store.go` 不再同时承载任务状态机与通用 JSON 读写；单文件超过 1200 行的必须按主题拆开（当前 6 个）。
- 零行为变更：CLI 命令全集、磁盘格式、`.specrune` 契约、注入内容、退出码都不变；现有测试断言只允许因包路径/导入而改，不允许删用例。
- 规格同步：`architecture.md` 组件段、`core/directory-structure.md` 导入方向与目录约定、`guides/quality-guidelines.md` 相关条目随最终结构更新，保持单文件篇幅预算内。

## 验收标准

- [ ] `core/internal/specrune` 目录已删除，原 85 个源文件全部落在 `core/internal/{disk,config,spec,task,workflow,session,install,project,doctor}` 之一，每个新包都 ≤ 7000 行。
- [ ] `internalAllowedImports` 表已迁到独立架构测试包并覆盖全部新包；表里缺登记的新包、以及未登记的反向或环形 import，都会让该测试失败（用现有负例机制证明一次）。
- [ ] 迁移完成后 `core/` 下没有任何源文件超过 1200 行（**例外：`core/internal/cli` 本轮不拆**——`cli/task.go` 与 `cli/lifecycle.go` 超限，由 `core/internal/archtest/size_test.go` 的 `cli` 包与这两个文件的尺寸豁免保留，另立任务评估），且 `internal/task` 里任务状态机与通用存储读写分处不同文件。
- [ ] `go test ./...`、`go vet ./...`、`gofmt -l .` 与 `task pr` 全绿；`internal/specrune` 原有 129 个测试文件、`internal/cli` 87 个测试文件全部保留，测试断言数不减少（只允许改包路径与导入）。
- [ ] 六个交叉编译目标仍构建成功，二进制体积仍在 11MB 同一量级（±15%），`specrune --help` 根命令清单不变（`TestDispatchCoversEveryRootCommand` 绿），规格与目录文档已同步到新结构。

## 交付物

- 9 个新上下文包，及退役后的 `core/internal/specrune` 删除。
- 迁出并扩展后的导入方向门禁测试（表 + 包规模/文件行数上限断言）。
- 规格同步：`architecture.md`、`core/directory-structure.md`、`guides/quality-guidelines.md` 及受影响锚点。
- 每个子任务一份 `task pr` 验证通过的提交序列（纯移动提交与逻辑改动分开）。

## 范围外

- DDD 的重型分层与端口接口抽象（entity / usecase / adapter 四层、为唯一实现定义 interface）：只做上下文拆包与依赖方向，接口继续遵循 Go 消费侧最小定义。
- `core/internal/cli`（37 文件 15695 行）内部拆分：本轮不动；本轮结束后它成为最大单包时另立任务评估。
- `internal/mem`、`internal/tracker`、`internal/decisions`、`internal/ipc`、`internal/ui`、`internal/fslock`、`internal/jscompat` 的结构不变（仅在方向表里按新包名调整允许边）。
- 任何功能行为、CLI 表面、磁盘格式、`.specrune/` 契约与宿主插件行为变更。
- 不引入新依赖或新工具，沿用现有 Go 测试门禁。

## 待确认

无（用户已确认拆包方向与按 Go 惯例落包的取舍；范围与验收在最终摘要里供批准）。
