# 目录结构与模块边界

> 覆盖 `core/` 的物理布局、各 internal 包的职责边界、平台分支文件与运行时落盘位置。
> 不覆盖：存储格式（见 storage-guidelines.md）、前端布局（见 ../frontend/）。

---

## module 只在 `core/`

- `core/go.mod`（`module specrune`）是唯一 module，仓库根没有 `go.mod`。
  Go 工具链的递归边界就是 module 根，`web/node_modules/` 因此被
  **结构性排除**在 `go build ./...` 之外，不靠任何忽略配置。
- 所有 go 命令（build / vet / test / lint）一律 `cd core` 后执行。根目录跑
  `go build` 报 `no go.mod` 是刻意的失败信号。
- 新增含 Go 文件的顶层目录＝不属于本 module；新服务应自建 module，不塞进 `core/`。

## 唯一的 main 包

CLI、守护进程、控制台共用 `core/cmd/specrune/` 一个 main 包。
**加新子命令 = 在 `internal/cli/` 加文件，永远不加新的 main 包。**
这条由测试锁死：`internal/cli/entrypoint_test.go` 的 `TestSingleBinaryEntrypoint`
扫描 `cmd/` 目录断言。动机：双二进制会出现「CLI 升了 daemon 没升」的版本错配。

## internal 包职责

| 包 | 职责 | 禁止 |
|----|------|------|
| `internal/cli` | 全部子命令入口、参数解析（手写分发，不用 `flag`）、help | 业务逻辑下沉到对应包 |
| `internal/daemon` | 常驻进程：server、client（惰性拉起/降级拨号）、watch（fsnotify）、subagent 管理 | — |
| `internal/ipc` | AF_UNIX 帧（Content-Length 分帧）、JSON-RPC、鉴权 | 任何 TCP |
| `internal/trellis` | `.trellis/` 读写核心：任务、规范、清单、快照、迁移、init/update、YAML 子集解析 | import 任何上游 Trellis 代码 |
| `internal/mem` | 跨平台 AI 会话记忆读取（JSONL / SQLite），平台适配器 `platform_*.go` | 写任何源库 |
| `internal/jscompat` | 与 JS 运行时逐位等价的原语（唯一出处） | 各包就地近似实现 |
| `internal/platform` | 用户级目录定位、AF_UNIX 探测、对端凭据、平台分支 | 业务逻辑 |
| `internal/console` | 只读 HTTP + SSE 服务，`go:embed all:webroot` 内嵌前端产物 | 任何写操作 |

导入方向大致为 `cli/daemon → trellis/mem → jscompat/platform/ipc`；
`jscompat`、`ipc`、`platform` 是被依赖的底座，不得反向依赖上层。

## 平台分支文件

同一能力跨平台实现时用文件名后缀分文件（build tag 分离），不写在同一文件里
运行时 if：`daemon/client_unix.go` / `client_windows.go`、
`trellis/hookproc_unix.go` / `hookproc_windows.go`、
`trellis/childproc_unix.go` / `childproc_windows.go`。
传输层例外：AF_UNIX 三平台一套代码（`net.Listen("unix", ...)`），**不需要**
Windows 命名管道分支。

## 运行时落盘位置

| 内容 | 位置 | 定位方式 |
|------|------|----------|
| 套接字、pid、令牌、锁、daemon.log | 用户级缓存目录（Windows `%LOCALAPPDATA%\SpecRune\` 等） | `platform/dirs.go`（`os.UserCacheDir()`） |
| 仓库注册表 `repos.json` | 用户级配置目录 | `os.UserConfigDir()` |
| 快照、索引、任务运行时状态 | 仓库内 `.trellis/.specrune/` | `trellis/paths.go` 收敛 |

套接字路径必须 < `UNIX_PATH_MAX`（108 字节），启动时断言——超长路径的
`bind` 报错是 `invalid argument`，完全看不出是长度问题，断言是必需品。

## 反模式

- 在仓库根放 Go 代码或 `go.mod`。
- 按进程名识别守护进程（CLI 与 daemon 同名 `specrune.exe`）——身份判定走
  IPC 套接字 + `daemon status`。
- 把上游 Trellis 的代码或文案复制进任何自有路径（clean-room 纪律；上游语料不随
  本仓库分发，2026-09 起本地对照克隆也已移除）。
