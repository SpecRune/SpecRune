# Codex Goal 使用同一个 SpecRune 命令

## Goal

[上游复审](https://github.com/SpecRune/SpecRune/pull/224#pullrequestreview-6538701806)要求把 Codex Goal 守卫、工作树锁、回执、隔离收尾与 Hook 收进主 CLI。下游项目安装原有插件后仍能使用 Goal，插件包不再附带第二套 Go 程序。

## Confirmed Facts

以 #224 的 815736ca 为起点。第三轮复审后同步主线 #228、#229，整体验收以 f3cf298a 为开发基线。

- `plugins/codex/goal-runtime/main.go:273–279` 再次查找 CLI，`guard.go:98` 和 `stage.go:68–72` 分别回调核心命令。生命周期还自行解析其他会话引用（`lifecycle.go:140`）。
- `plugins/codex/src/bundle.mjs:67–70,93–99` 中普通 Hook 接受指定路径，Goal Hook 运行随包程序。实际临时导出中 3 个事件用了指定路径，PreToolUse 没有使用它。安装互斥依赖随包程序（`plugins/codex/src/goal-lock.mjs:11–21`）。
- `plugins/codex/build-goal.mjs:8–25` 和 `npm/stage.mjs:222–226` 给同一个安装包构建四份可执行文件。`Taskfile.yml:34–44,72–80,96–107` 的核心发布、lint 和第二模块检查路径不同。
- 主 CLI 路由在 `core/internal/cli/cli.go:100–171`，已有任务解析见 `core/internal/specrune/paths.go:304–334`。跨进程测试 `plugins/codex/goal-runtime/isolation_test.go:19–45` 验证首次绑定、收尾中断和锁。
- `plugins/codex/src/goal-install.mjs:206–262` 依清单摘要判断旧项目文件归属。`native-plugin.mjs:239–274` 核对市场源与缓存。原 npm 启动器 `npm/cli/lib/launcher.js:160–163` 只继承标准流，安装器依赖的目录描述符需另行验证。

## Requirements

- 四个客户端仍按原方式启动。Codex 的 Goal 技能、普通 Hook、Goal Hook 和安装锁使用同一选定 CLI。保留明确路径，支持带空格的项目与 CLI 路径。CLI 不满足要求时应明确停止可能破坏状态的操作。
- 将守卫、回执、锁、隔离收尾和 Bash 前置检查放回 core，正常请求直接调用已有的核心逻辑。保留实际工作树的边界，审批和检查条件不变。只在隔离与崩溃恢复需要时启动同一份主程序的子进程。
- 仅清理有归属证明、内容未改的旧资产。不能替用户信任 Hook。保留活动任务和不明状态，安装、升级、卸载持锁至完成或回滚。失败时说明需核对的内容，避免覆盖并发编辑。
- 主 CLI 按现有六个平台构建，所有 Go 代码进入主模块 lint、测试和发布。插件继续提供技能和宿主入口，移除独立二进制、构建脚本和分发分支。
- 自动验证沿用 Go 和 Node，测试在隔离下游项目运行。不得发布本机路径、原始会话或配置。

## 验收标准

- [x] 仅保留核心 Go 模块和可执行入口，`specrune goal` 提供原生操作、Hook 和安装锁。任务引用、验收、评审、绑定及收尾使用核心能力，无需查找另一份 CLI。
- [x] 首次绑定、已授权完成与归档、跨进程竞争、进程强制结束、恢复和重复调用均有回归。错误线程、过期证据或另一任务的锁不能推进，不能重复提交。
- [x] 在独立导出、原生市场与项目目录核对 Hook 和技能。显式 `bundle --cli` 一致指向指定路径，真实主 CLI 与 npm 入口均验证目录互斥；缺能力、旧安装、活动任务、修改过的文件和回滚路径有测试。
- [x] 无单独构建、打包和分发的 Goal 程序。六个 CLI 目标和既有 npm 包布局可用，Codex 保留技能、命令与宿主安装器，其他三个宿主及共享前台回归通过。
- [x] 通过独立检查、`task pr`、Go 静态检查、规格引用校验和隔离试装，补齐 #224 的任务、复验说明及评审回复。

## 交付物

- 单一 CLI、Codex 适配、构建与分发调整。
- Go 与 Node 测试及同步更新的说明、规格。
- 任务记录、验收证据和上游回复。

## Out of Scope

不修改模型选择、原生 Goal 和 Persistent 的授权边界、其他宿主行为或验收标准。保留现有 macOS、Linux 原生守卫支持范围，Windows 主 CLI 仍须构建，不声称新支持 Windows 上的 POSIX 锁和终端流程。没有新 UI 或合规要求。保留现有安装，不在用户环境实际迁移，不合并 PR 或发包。

## Open Questions

无。
