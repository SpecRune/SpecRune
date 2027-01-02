# 目录结构与模块边界

> 具体包表、路径常量和导入允许表以 `core/internal/disk/paths.go` 与结构测试为准；本文只保留模块与落盘契约。

## module 只在 `core/` {#module-layout}

所有 Go 命令在 `core/` 这一个 module 内执行；仓库根不放 `go.mod` 或 Go 文件。模块唯一性由 `core/internal/archtest/gomodule_test.go` 守护。

验证：go test ./internal/archtest（`TestOnlyOneGoModule`）。

## 唯一的 main 包 {#single-main-package}

CLI 与注入桥共用 `core/cmd/specrune/` 一个入口；新增子命令放在 `internal/cli/`，不新增第二个 main 包。宿主 spawn 的永远应是同一个二进制，避免旧子进程和协议解析失败。

验证：go test ./internal/cli（单 main 包与入口路径断言）。

## internal 包职责 {#internal-packages}

包按职责分层：`cli` 只做命令入口/参数/输出与跨上下文编排装配，业务下沉到 9 个上下文包：`disk`（路径常量/原子 IO/平台探测）、`config`（配置与任务钩子）、`spec`（活规格解析与引用校验）、`task`（任务状态机/文档/清单）、`workflow`（模板/绑定/回执/账本）、`session`（会话身份/记录/上下文编译/快照）、`install`（技能/嵌入资产安装——技能正文由 `install/assets` 内嵌——清单剪枝、迁移与自动升级）、`project`（init 脚手架、旧根迁移、导入备份、消融事务与 monorepo 探测）、`doctor`（体检与提示面统计），以及 `decisions`、`mem`、`tracker` 等领域包；`ipc` 是分帧与共享 DTO 底座；`jscompat` 是 JS 语义原语唯一出处；`ui` 是唯一样式出口；`fslock` 负责文件锁。导入方向由 `core/internal/archtest/direction_test.go` 的允许表守护：底座不得反向依赖上层，`ui` 不反向依赖 `cli`，`project → install` 是两者间唯一方向，新增内部包要登记允许关系。零网络服务面：不恢复 daemon/console 进程模型，注入桥是每次调用现开的 stdio 子进程。

验证：go test ./internal/archtest（导入方向允许表断言）。

## 平台分支文件 {#platform-files}

跨平台差异用后缀分文件（`*_unix.go` / `*_windows.go` 或 build tag）而不是同一文件里的运行时分支。stdio 注入链三平台一致，不需要平台分支。

验证：go test ./internal/cli ./internal/fslock（平台分支文件与构建约束断言）。

## 运行时落盘位置 {#runtime-paths}

机器本地运行态只落在仓库内 `.specrune/.runtime/` 与 `.specrune/.state/`，不要引入仓库外的资源路径。判据是**清空后能否重建**：能重建的放 `.runtime/`（会话指针、短 TTL 票据），不能重建的证据放 `.state/`（快照与索引等）。不要用“谁写的”判断。历史快照是排查证据，清 runtime 不应毁掉它。路径常量与生成逻辑以 `core/internal/disk/paths.go` 和 `core/internal/session/snapshot.go` 为准；`.state/`/`.runtime/` 内容由 `.specrune/.gitignore` 忽略。

验证：go test ./internal/cli ./internal/install（运行时落盘位置与可重建判据断言）。

### 改元数据根常量是结构性变更 {#metadata-root-constant}

改 `DirWorkflow` 这类根常量必须与全仓字面量、本仓目录迁移和二进制重建原子完成，否则规格闸门/CLI 会读写错的根。运行时指针保存仓库相对路径，迁移后要重写；先重建再 dogfood；统一迁移入口为 `specrune import`。

验证：go test ./internal/cli ./internal/project（元数据根常量与迁移入口断言）。

## 技能落点与受管边界 {#skills-landing}

技能正文唯一来源是 `core/internal/install/assets/skills/`（`go:embed`）；安装器写入共享根与可选的宿主落点，`init` 不安装技能。global 与 project 两种 scope 各自的清单是所有权记录：**只删除清单登记且哈希匹配的具体文件，清单外文件永不碰；`.agents/` 根目录永不整目录删除**。链接跟共享根走，复制形态逐文件刷新，改过的副本保留并告警。`skills migrate` 先写目标再删源匹配文件，用户改过的保留；项目与全局同时受管时只提示，不自动搬。`.specrune-disabled` 是本地禁用标记，删除后恢复，不归技能清理流程管。完整命令与落点表见 req:skills-commands#skills-command-contract、req:skills-commands#skills-copy-refresh。

验证：go test ./internal/install ./internal/cli（技能落点、清单归属与副本刷新断言）。

## 反模式 {#anti-patterns}

- 仓库根放 Go 代码或 `go.mod`；
- 用进程名等可伪造外部特征做身份判定；
- 把上游代码或文案复制进自有路径（clean-room 纪律）。

验证：人工审阅（反模式清单，不可机械判定）。
