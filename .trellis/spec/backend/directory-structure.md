# 目录结构与模块边界

> 覆盖 `core/` 的物理布局、各 internal 包的职责边界、平台分支文件与运行时落盘位置。
> 不覆盖：存储格式（见 storage-guidelines.md）、样式与交互契约（见 ui-guidelines.md）、
> 控制台 API 面（见 console-api.md）。

---

## module 只在 `core/`

- `core/go.mod`（`module specrune`）是唯一 module，仓库根没有 `go.mod`。
  Go 工具链的递归边界就是 module 根，`go build ./...` 只扫 Go 代码，仓库其余
  目录（文档、任务、CI 配置）不进编译视野（历史上仓库根放过 `web/node_modules/`
  与上游浅克隆，前者已随 2026-09-30 前端迁出删除、后者早已移除——独立 module
  的结论不依赖它们的存在）。
- 所有 go 命令（build / vet / test / lint）一律 `cd core` 后执行。根目录跑
  `go build` 报 `no go.mod` 是刻意的失败信号。
- 新增含 Go 文件的顶层目录＝不属于本 module；新服务应自建 module，不塞进 `core/`。

## 唯一的 main 包

CLI、注入桥（`hook-serve`）与控制台共用 `core/cmd/specrune/` 一个 main 包。
**加新子命令 = 在 `internal/cli/` 加文件，永远不加新的 main 包。**
这条由测试锁死：`internal/cli/entrypoint_test.go` 的 `TestSingleBinaryEntrypoint`
扫描 `cmd/` 目录断言。动机：宿主 spawn 到的必然是 PATH 上那一个二进制，两个二进制
意味着可能 spawn 到旧版本子进程，症状是随机的协议解析失败（需求规格 §3.2「单二进制」）。

## internal 包职责

| 包 | 职责 | 禁止 |
|----|------|------|
| `internal/cli` | 全部子命令入口、参数解析（手写分发，不用 `flag`）、help、`hook-serve` 桥 | 业务逻辑下沉到对应包 |
| `internal/ipc` | 两块底座：`frame.go` 的 LSP 式 Content-Length 分帧（stdio 桥与 cli 共用）+ `methods.go` 的跨层 JSON DTO（`RepoStatus` / `TaskSummary` / `SessionContextResult` …） | 任何 TCP；~~JSON-RPC 方法注册与编解码~~ 已随守护进程删除（需求规格 §26.1），但 **DTO 保留**——它是 CLI、注入桥、控制台三方共享的字段契约唯一定义处 |
| `internal/trellis` | `.trellis/` 读写核心：任务、规范、清单、快照、迁移、init/update、YAML 子集解析 | import 任何上游 Trellis 代码 |
| `internal/mem` | 跨平台 AI 会话记忆读取（JSONL / SQLite），平台适配器 `platform_*.go` | 写任何源库 |
| `internal/jscompat` | 与 JS 运行时逐位等价的原语（唯一出处） | 各包就地近似实现 |
| `internal/platform` | 平台差异收敛点：浏览器启动器定位（`browser.go`）、`openurl` 分支（4 个平台文件） | 业务逻辑。~~用户级目录定位、套接字路径、peer credentials、单例锁、自启~~ 前者与 `dirs.go` 一同随守护进程删除，其余同上 |
| `internal/ui` | CLI 唯一样式出口：语义色板、符号集、反馈行、交互表单、主题（§20） | 手写 ANSI 转义；在业务包自定义颜色 |
| `internal/console` | 只读 HTTP + SSE 服务（纯 JSON/SSE API，前端已迁出至 52mzd fork，契约锚点 console-api.md） | 任何写操作（`readOnly` 中间件在路由层拦） |

导入方向大致为 `cli/console → {trellis, ipc, ui} → mem → jscompat`；
`jscompat`、`ipc` 是被依赖的底座，不得反向依赖上层。**`ui` 不反向依赖 `cli`**
（`ui/env.go:136-138`：TTY 判据 `isTerminalFile` 在 `ui` 与 `cli` 各存一份，
正是因为反向依赖会形成环）。

> `internal/platform` 现有 5 个文件：`browser.go`（唯一哨兵 `ErrNoBrowser`，
> `browser.go:11`）与 `openurl_{darwin,unix,windows,other}.go`。
> `other.go` 走 `ErrNoBrowser` 同一路径，不静默成功。

> **2026-09-27**：`internal/daemon/` 整包删除（需求规格 §3.2 / §26.1）。注入链改为宿主
> popen 常驻 `hook-serve` 子进程 + stdio 帧管道，父子同生共死、不做 detached。

## 平台分支文件

同一能力跨平台实现时用文件名后缀分文件（build tag 分离），不写在同一文件里
运行时 if：`trellis/hookproc_unix.go` / `hookproc_windows.go`、
`trellis/childproc_unix.go` / `childproc_windows.go`、
`platform/openurl_{darwin,unix,windows,other}.go`。
**注入链不再是例外**：`hook-serve` 的传输层是 stdio 双向管道，三平台天然一致，
**不需要任何平台分支**（需求规格 §26.1）。

`other.go` 兜底不是「不支持就什么都不做」——它与各平台实现走同一个
`ErrNoBrowser` 路径，调用方拿到的错误一致。

## 运行时落盘位置

| 内容 | 位置 | 定位方式 |
|------|------|----------|
| 快照、索引、任务运行时状态 | 仓库内 `.trellis/.specrune/` | `trellis/paths.go` 收敛 |
| 缓存失效哨兵文件 | 仓库内 `.trellis/.runtime/` | `trellis/paths.go`（`DirRuntime`） |

> **2026-09-27**：~~套接字、pid、令牌、锁、daemon.log 在用户级缓存目录；仓库注册表
> `repos.json` 在用户级配置目录~~ **全部删除**（需求规格 §10.4 墓碑）。终态**只有仓库内
> 一层**，故**没有「按路径寻址的本地资源」，也没有 `UNIX_PATH_MAX` 108 字节的路径长度
> 约束与启动时长度断言**（stdio 管道无路径）。

## 反模式

- 在仓库根放 Go 代码或 `go.mod`。
- ~~按进程名识别守护进程（CLI 与 daemon 同名 `specrune.exe`）——身份判定走
  IPC 套接字 + `daemon status`。~~ **已随守护进程删除而失效（2026-09-27）**：全局单例
  与套接字都不存在了，「按进程名认领一个全局实例」这个反模式随之失去对象。**留下的
  纪律仍然有效**：身份判定不得依赖进程名或任何可伪造的外部特征。
- 把上游 Trellis 的代码或文案复制进任何自有路径（clean-room 纪律；上游语料不随
  本仓库分发，2026-09 起本地对照克隆也已移除）。
