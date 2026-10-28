# 目录结构与模块边界

> 覆盖 `core/` 的物理布局、各 internal 包的职责边界、平台分支文件与运行时落盘位置。
> 不覆盖：存储格式与磁盘契约（req:backend/storage-guidelines、req:backend/disk-format）、
> 样式与交互契约（req:backend/ui-guidelines）。

---

## module 只在 `core/` {#module-layout}

- `core/go.mod`（`module specrune`）是唯一 module，仓库根没有 `go.mod`。Go 工具链的递归边界就是
  module 根，`go build ./...` 只扫 Go 代码。
- 所有 go 命令（build / vet / fix / test / lint）一律 `cd core` 后执行。根目录跑 `go build` 报
  `no go.mod` 是刻意的失败信号。
- 新增含 Go 文件的顶层目录＝不属于本 module；新服务应自建 module，不塞进 `core/`。

## 唯一的 main 包 {#single-main-package}

CLI 与注入桥（`hook-serve`）共用 `core/cmd/specrune/` 一个 main 包。**加新子命令 = 在
`internal/cli/` 加文件，永远不加新的 main 包。**

这条由 `internal/cli/entrypoint_test.go` 的 `TestSingleBinaryEntrypoint` 锁死。动机：宿主 spawn 到
的必然是 PATH 上那一个二进制，两个二进制意味着可能 spawn 到旧版本子进程，症状是随机的协议解析
失败（req:architecture#daemon-process-retired「单二进制」）。

## internal 包职责 {#internal-packages}

| 包 | 职责 | 禁止 |
|---|---|---|
| `internal/cli` | 全部子命令入口、参数解析（手写分发，不用 `flag`）、help、`hook-serve` 桥 | 业务逻辑不下沉到对应包 |
| `internal/ipc` | 两块底座：`frame.go` 的 LSP 式 Content-Length 分帧（stdio 桥与 cli 共用）+ `methods.go` 的跨层 JSON DTO | 任何 TCP；**DTO 保留**——它是 CLI 与注入桥两方共享的字段契约唯一定义处 |
| `internal/trellis` | `.specrune/` 读写核心：任务、规范、清单、快照、迁移、init/update、YAML 子集解析、平台注册表 | import 任何上游 Trellis 代码 |
| `internal/mem` | 跨平台 AI 会话记忆读取（JSONL / SQLite），平台适配器 `platform_*.go` | 写任何源库 |
| `internal/jscompat` | 与 JS 运行时逐位等价的原语（唯一出处） | 各包就地近似实现 |
| `internal/ui` | CLI 唯一样式出口：语义色板、符号集、反馈行、交互表单、主题（req:cli-contract#cli-interaction-style） | 手写 ANSI 转义；在业务包自定义颜色 |

导入方向为 `cli → {trellis, ipc, ui} → mem → jscompat`；`jscompat`、`ipc` 是被依赖的底座，不得反向
依赖上层。**`ui` 不反向依赖 `cli`**：TTY 判据 `isTerminalFile` 在 `ui` 与 `cli` 各存一份，正是因为
反向依赖会形成环。

**零网络服务面**：daemon 与 console / platform 两个包都已整包删除
（req:architecture#daemon-process-retired / req:scope#what-is-in-scope 墓碑）。注入链是宿主 popen
的 `hook-serve` 子进程 + stdio 帧管道，父子同生共死、不做 detached；**每次调用现开一个子进程**，
发一帧、读一帧、随即终止（req:architecture#bridge-no-cache）。fork 客户端 Rust 直读磁盘。

## 平台分支文件 {#platform-files}

同一能力跨平台实现时用文件名后缀分文件（build tag 分离），不写在同一文件里运行时 `if`：
`trellis/hookproc_unix.go` / `hookproc_windows.go`、`trellis/childproc_unix.go` /
`childproc_windows.go`、`trellis/processalive_unix.go` / `processalive_windows.go`。

**注入链不是例外**：`hook-serve` 的传输层是 stdio 双向管道，三平台天然一致，**不需要任何平台
分支**（req:architecture#injection-bridge-process-shape）。

## 运行时落盘位置 {#runtime-paths}

| 内容 | 位置 | 定位方式 |
|------|------|----------|
| 快照、索引、装配清单 | 仓库内 `.specrune/.state/` | `trellis/paths.go`（`DirState`） |
| 会话指针、shell 票据 | 仓库内 `.specrune/.runtime/` | `trellis/paths.go`（`DirRuntime`） |

**运行时落盘只有仓库内一层**（req:engineering#runtime-directory-retired 墓碑）：不存在「按路径
寻址的本地资源」，故没有 `UNIX_PATH_MAX` 的路径长度约束与启动时长度断言（stdio 管道无路径）。

### `.runtime/` 与 `.state/` 的判据：清空后能否重建

两者都被 `.specrune/.gitignore` 忽略（`TrellisGitignore()` 生成），因此「都是机器本地的运行时数据」
**不构成搬迁理由**。

**判据：这份数据被清空后能否重建？能 → `.runtime/`；不能 → `.state/`。**

**不要用「谁写的」当判据。** `.runtime/` 里的 shell 票据（`ShellTicketDirName`）是本工具的机制，
自有数据落 `.runtime/` 完全正常——它 30 秒 TTL，下个钩子立刻重写，清空无损失。同理
`ShellTicketLegacyDirName`（`"cursor-shell"`，Cursor 专用的旧票据目录名，只读不写）也在 `.runtime/`
下。归属不构成隔离理由。

| | `.runtime/`（可重建的状态） | `.state/`（不可重建的历史） |
|---|---|---|
| 现有内容 | 会话指针、shell 票据 | 快照文件与索引（路径由 `snapshot.go` 的 `snapshotsDir` / `snapshotIndexPath` 拼出） |
| 清空后 | 会话指针 → 重跑 `task start` 恢复；票据 → 下个钩子重写 | 丢「子代理实际收到了什么」的唯一记录，**无法重建** |
| 外部消费者 | 无 | fork Rust 直读 + `snapshot diff`（req:backend/disk-format#snapshot） |
| 重建方式 | 随用随建 | `EnsureSpecruneDirs` 保证整目录可删可重建 |

快照之所以属于后者：**它是证据而非状态**（req:injection-chain#injection-snapshot）。把它放进一个
语义为「清它没事」的目录是陷阱：用户为了排查问题清 runtime，会顺手毁掉唯一的排查依据。

反向合并同样不可行：把会话指针收进 `.state/` 会破坏「整目录可删不影响状态」的保证
（req:architecture#data-contract）；而 `.runtime/sessions/` 是与上游 `paths.py` 逐字对齐的路径。

**错误做法**：因为「快照也是 runtime 数据」把快照挪到 `.runtime/` 下面。
**正确做法**：留在 `.specrune/.state/snapshots/`。

### 改元数据根常量是结构性变更 {#metadata-root-constant}

`DirWorkflow`（值 `.specrune`，`core/internal/trellis/paths.go` 的同名常量）不是普通常量。改它必须与「本仓目录改名 + 二进制重建 +
硬编码字面量」**原子**完成，否则规格引用闸门（`speccheck_gate_test.go` 读真实仓库的
`.specrune/spec/`）会红、CLI 会在错的根目录找文件。

- **原子三件套**：常量值、全仓路径字面量（含测试里 `filepath.Join(root, ".specrune", ...)` 这类
  硬编码）、本仓 `git mv <旧根> .specrune` 必须在同一改动落地。
- **先重建二进制再 dogfood**：`cd core; go build -o ../bin/specrune.exe ./cmd/specrune`。旧二进制
  仍按旧常量读旧根，会让你看到「改动没生效」的假象。
- **运行时指针会失配**：`.runtime/sessions/*.json` 的 `current_task` 与 `.current-task` 存的是
  **仓库相对路径（含根前缀）**，改名后必须改写（`RewriteLegacyRuntimeRefs`），否则 `task current`
  报 stale、当前任务绑定丢失。
- 迁移入口是 `specrune import`（req:engineering#import-unified-migration）；内部状态子目录沿用旧名
  会与新根同名，故改名 `DirState`（`.state`）。

## 反模式 {#anti-patterns}

- 在仓库根放 Go 代码或 `go.mod`。
- 身份判定依赖进程名或任何可伪造的外部特征（「按进程名识别守护进程」的对象已消失，但**纪律仍然
  有效**）。
- 把上游 Trellis 的代码或文案复制进任何自有路径（clean-room 纪律；上游语料不随本仓库分发，本地
  对照克隆也已移除）。
