# 设计：拆分 internal/specrune 单包

## 目标结构

沿用 `core/internal/` 现有的扁平兄弟布局（`mem`、`tracker`、`decisions`、`ipc`、`ui`、`fslock`、`jscompat` 已在此层），新增包直接落在 `core/internal/` 下，依赖方向由测试表守护。

| 层 | 包 | 承担的上下文 | 来源文件（初判） |
|---|---|---|---|
| 底层 | `disk` | 仓库根与路径解析、原子读写、Git、忽略规则、平台探测、子进程与 hook 进程、worktree、文件锁 | `paths.go`、`io.go`、`git.go`、`gitignore.go`、`platform.go`、`hooks.go`、`hookproc_*.go`、`childproc_*.go`、`worktree.go`、`filelock.go`、`protocol.go` |
| 底层 | `config` | `config.yaml` 与用户配置解析、YAML 子集、tracker 模式、项目开关 | `config.go`、`yaml.go`、`user_config.go`、`decisions_config.go`、`mode.go`、`projectdisabled.go` |
| 上下文 | `spec` | 规范树索引、校验、修复、断言、验证、影响面、术语表、附录、规范模板 | `spec*.go`、`terms.go`、`appendix.go`、`spectemplates.go`、`templatehash.go` |
| 上下文 | `task` | 任务状态机、任务文档、清单、依赖图、拆解、重命名、研究导航、时间线 | `store.go` 的任务生命周期部分、`task.go`、`taskdoc.go`、`ops.go`、`decompose.go`、`rename.go`、`research_navigation.go`、`timeline.go`、`snapshot.go` |
| 上下文 | `workflow` | workflow 模板、绑定、回执、进度、账本、完整性、审核、同步、派发 | `workflow*.go`、`dispatch.go` |
| 上下文 | `session` | 会话身份与绑定、会话记录、上下文编译、`active` 状态、会话渲染 | `active.go`、`session.go`、`sessionrecord.go`、`sessionctx.go`、`session_pending.go`、`context.go` |
| 上下文 | `install` | 技能与资产安装、技能迁移、清理退休文件、受管路径与删除、清单裁剪、自动升级与安装渠道、消融存储 | `skills*.go`、`assets_install.go`、`retiredskills.go`、`managedpaths.go`、`managedremoval.go`、`manifestprune.go`、`updater.go`、`installchannel.go`、`ablationstore.go` |
| 上下文 | `project` | 项目初始化与脚手架、init 引导、旧根识别与迁移、导入备份、monorepo 探测、spec 包扫描 | `scaffold.go`、`initbootstrap*.go`、`legacy*.go`、`importbackup.go`、`monorepo.go`、`packages.go` |
| 上下文 | `doctor` | 体检、证据卡校验、技能体检 | `doctor.go`、`doctor_cli.go`、`doctor_skills.go` |
| 顶层 | `cli` | 命令分发与交互（本轮不动） | `core/internal/cli/*` |

初判只是起点：每个子任务在动手前用自己的 design 确认该上下文的成员与对外 API，以实际调用关系为准。

## 依赖方向

```
cli → {spec, task, workflow, session, install, project, doctor, config, disk, mem, tracker, decisions, ipc, ui, fslock, jscompat}
spec/task/workflow/session/install/project/doctor → {disk, config}（+ 方向表里逐条登记的上下文间允许边）
disk, config → {fslock, jscompat, tracker}（不含任何上下文包）
```

- 表继续写在 `internalAllowedImports`，但迁到独立的架构测试包（建议 `core/internal/archtest`，仅测试文件的包也可以由 `_test.go` 承载），避免门禁本身寄居在待拆的 `specrune` 包内。
- 同层上下文之间只允许逐条登记的真实边，禁止环。如果出现无法避免的双向依赖，说明边界划错，应把共享部分下沉到底层包而不是加边。
- 新增断言：`core/` 下源文件行数上限 1200；每个包行数上限 7000（防止又一个巨包长出来）。

## 数据流与契约

- 磁盘契约不变：`.specrune/` 目录布局、`.state/` 命名空间、任务 JSON、jsonl 清单格式、注入文本格式都不改。
- 包之间只通过导出函数与结构体交互；底层包不反向感知上下文概念（例如 `disk` 不认识 `TaskInfo`，路径常量以字符串形式留存）。
- `store.go` 的切分规则：任务生命周期（创建/启动/完成/归档与分支校验）归 `task`，通用 JSON 读写与临时目录搬迁工具归 `disk`。

## 兼容与迁移

- 无外部兼容面：所有符号在 `internal/` 下，模块外不可导入，不留类型别名与转发函数。
- 迁移顺序（每个子任务一步，步末跑全量检查）：
  1. 门禁迁出 + 底层包 `disk`/`config`（同时抽 `testutil` 承载跨包测试辅助）。
  2. `spec`。
  3. `task`（含 `store.go` 拆分）。
  4. `workflow` + `session`。
  5. `install` + `project` + `doctor`。
  6. 删除 `specrune` 包，同步规格与锚点，最终验证。
- 提交纪律：纯移动提交（`git mv` + 只改 `package` 行与导入）与逻辑改动（如 `store.go` 拆分）分开提交，保住 `git log --follow`。

## 备选方案

- **方案 A（选用）：扁平兄弟包 + 依赖方向表守护。** 对齐仓库现有布局与既有门禁机制，改动集中在搬文件与改导入，风险可逐步消化。
- **方案 B：`internal/specrune/<ctx>` 嵌套子包。** 导入路径重复（`specrune/internal/specrune/spec`），且与现有扁平布局不一致；好处只是物理上仍叫 specrune，无实际收益。
- **方案 C：完整 DDD + Clean Architecture 四层。** 端口接口在本地文件系统/stdio 这类唯一实现上只增噪音，实体层要与「读兼容上游格式」的磁盘契约来回映射；成本远超维护收益。
- **方案 D：只拆文件不拆包。** 是当前状态的微调，包级边界仍然不存在，互相干扰的问题不解决。

## 决策摘要

- **选择**：上下文兄弟包（方案 A）。
- **原因**：单包 29245 行且耦合弥散，概念边界只能靠包边界强制；仓库已有方向表测试这一现成门禁，扩表即可获得编译期+测试期的边界保护。
- **代价/权衡**：跨包符号要改导入与限定符，涉及大量调用点（`cli` 87 个测试文件在内）；`git blame` 会在移动处断代，靠纯移动提交缓解；拆后包数增加，跨包跳转变多。
- **影响范围**：`core/internal/specrune` 全量文件、`core/internal/cli` 的导入与限定符、`dirstructure_test.go` 门禁位置，以及 `.specrune/spec/` 中描述组件与目录结构的段落。
- **重新评估条件**：若某个上下文的对外 API 被证明必须双向依赖另一上下文（方向表出现环），先把共享概念下沉底层再继续，不通过加边或合并包绕过。

## 风险与回滚

- 耦合枢纽（`paths.go`/`store.go`/`task.go`）在第一、三步被切，调用点最密集：回滚单元就是一个子任务的提交，`git revert` 即可回到上一个绿状态。
- 测试辅助函数跨包共享：先建共享测试辅助包，避免每个上下文重复实现夹具。
- 规格锚点与预算：搬包后 `architecture.md` 组件段与 `directory-structure.md` 的方向表必须同分支同步，末尾子任务专门校验预算与引用。
