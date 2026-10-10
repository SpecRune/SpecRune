# 目录结构与模块边界

> 覆盖 `core/` 的物理布局、各 internal 包的职责边界、平台分支文件与运行时落盘位置。
> 不覆盖：存储格式与磁盘契约（见 storage-guidelines.md、disk-format.md）、
> 样式与交互契约（见 ui-guidelines.md）。

---

## module 只在 `core/` {#module-layout}

- `core/go.mod`（`module specrune`）是唯一 module，仓库根没有 `go.mod`。
  Go 工具链的递归边界就是 module 根，`go build ./...` 只扫 Go 代码，仓库其余
  目录（文档、任务、CI 配置）不进编译视野（历史上仓库根放过前端依赖目录与上游
  浅克隆，前者已随 2026-09-30 前端迁出删除、后者早已移除——独立 module
  的结论不依赖它们的存在）。
- 所有 go 命令（build / vet / test / lint）一律 `cd core` 后执行。根目录跑
  `go build` 报 `no go.mod` 是刻意的失败信号。
- 新增含 Go 文件的顶层目录＝不属于本 module；新服务应自建 module，不塞进 `core/`。

## 唯一的 main 包 {#single-main-package}

CLI 与注入桥（`hook-serve`）共用 `core/cmd/specrune/` 一个 main 包。
**加新子命令 = 在 `internal/cli/` 加文件，永远不加新的 main 包。**
这条由测试锁死：`internal/cli/entrypoint_test.go` 的 `TestSingleBinaryEntrypoint`
扫描 `cmd/` 目录断言。动机：宿主 spawn 到的必然是 PATH 上那一个二进制，两个二进制
意味着可能 spawn 到旧版本子进程，症状是随机的协议解析失败（req:architecture#daemon-process-retired「单二进制」）。

## internal 包职责 {#internal-packages}

| 包 | 职责 | 禁止 |
|----|------|------|
| `internal/cli` | 全部子命令入口、参数解析（手写分发，不用 `flag`）、help、`hook-serve` 桥 | 业务逻辑下沉到对应包 |
| `internal/ipc` | 两块底座：`frame.go` 的 LSP 式 Content-Length 分帧（stdio 桥与 cli 共用）+ `methods.go` 的跨层 JSON DTO（`TaskSummary` / `SessionContextResult` …） | 任何 TCP；~~JSON-RPC 方法注册与编解码~~ 已随守护进程删除（req:architecture#injection-bridge-process-shape），但 **DTO 保留**——它是 CLI 与注入桥两方共享的字段契约唯一定义处（~~控制台~~为第三方，已随 v0.4.0 删除；~~`RepoStatus`~~ 其唯一消费者随之删除） |
| `internal/trellis` | `.specrune/` 读写核心：任务、规范、清单、快照、迁移、init/update、YAML 子集解析 | import 任何上游 Trellis 代码 |
| `internal/mem` | 跨平台 AI 会话记忆读取（JSONL / SQLite），平台适配器 `platform_*.go` | 写任何源库 |
| `internal/jscompat` | 与 JS 运行时逐位等价的原语（唯一出处） | 各包就地近似实现 |
| `internal/ui` | CLI 唯一样式出口：语义色板、符号集、反馈行、交互表单、主题（req:cli-contract#cli-interaction-style） | 手写 ANSI 转义；在业务包自定义颜色 |

导入方向大致为 `cli → {trellis, ipc, ui} → mem → jscompat`；
`jscompat`、`ipc` 是被依赖的底座，不得反向依赖上层。**`ui` 不反向依赖 `cli`**
（`ui/env.go:136-138`：TTY 判据 `isTerminalFile` 在 `ui` 与 `cli` 各存一份，
正是因为反向依赖会形成环）。

> **2026-09-27**：daemon 包整包删除（req:architecture#daemon-process-retired / req:architecture#injection-bridge-process-shape）。注入链改为宿主
> popen `hook-serve` 子进程 + stdio 帧管道，父子同生共死、不做 detached。
> **进程形态以 req:architecture#bridge-no-cache 为准**：每次调用现开一个子进程，发一帧、读一帧、随即终止
> ——常驻的前提已被实测推翻（缓存 TTL 1s 而轮次间隔秒到分钟，命中不了）。
>
> **2026-10-01**：console 与 platform 两个包（后者是浏览器启动器，
> 唯一消费者是 `console --open`）整包删除（req:scope#what-is-in-scope 墓碑 / v0.4.0 修订记录）。
> fork 客户端 Rust 直读磁盘，本仓库回归纯 CLI、零网络服务面。

## 平台分支文件 {#platform-files}

同一能力跨平台实现时用文件名后缀分文件（build tag 分离），不写在同一文件里
运行时 if：`trellis/hookproc_unix.go` / `hookproc_windows.go`、
`trellis/childproc_unix.go` / `childproc_windows.go`。
**注入链不再是例外**：`hook-serve` 的传输层是 stdio 双向管道，三平台天然一致，
**不需要任何平台分支**（req:architecture#injection-bridge-process-shape）。
~~`platform/openurl_{darwin,unix,windows,other}.go` 及其 `ErrNoBrowser` 兜底说明~~
已随 v0.4.0 platform 包整包删除（需求规格 v0.4.0 修订记录）。

## 运行时落盘位置 {#runtime-paths}

| 内容 | 位置 | 定位方式 |
|------|------|----------|
| 快照、索引、任务运行时状态 | 仓库内 `.specrune/.state/` | `trellis/paths.go` 收敛 |
| 会话指针、shell 票据 | 仓库内 `.specrune/.runtime/` | `trellis/paths.go`（`DirRuntime`） |
| ~~缓存失效哨兵文件~~ **已随 per-call 改写删除** | ~~仓库内 `.specrune/.runtime/`~~ | req:architecture#bridge-no-cache：无进程内缓存、无 TTL、无哨兵失效 |

> **2026-09-27**：~~套接字、pid、令牌、锁、daemon.log 在用户级缓存目录；仓库注册表
> `<userConfig>/repos.json` 在用户级配置目录~~ **全部删除**（req:engineering#runtime-directory-retired 墓碑）。终态**只有仓库内
> 一层**，故**没有「按路径寻址的本地资源」，也没有 `UNIX_PATH_MAX` 108 字节的路径长度
> 约束与启动时长度断言**（stdio 管道无路径）。

### `.runtime/` 与 `.state/` 的判据：清空后能否重建

两者都被 `.gitignore` 忽略（`trellis/scaffold.go:724` 的 `TrellisGitignore()` 生成，
**已安装的 `.specrune/.gitignore` 实测 10 条**），因此「都是机器本地的运行时数据」
**不构成搬迁理由**。

**判据：这份数据被清空后能否重建？能 → `.runtime/`；不能 → `.state/`。**

**不要用「谁写的」当判据。** `.runtime/` 里的 shell 票据（`.runtime/shell-tickets/`）
是本工具的机制（上游靠 shell 前缀改写传会话身份，`docs/功能对比-与上游Trellis.md` §2.6
标 ⬆），自有数据落 `.runtime/` 完全正常——因为它 30 秒 TTL，下个钩子立刻重写，清空
无损失。同理 `ShellTicketLegacyDirName`（`trellis/active.go:56`，Cursor 专用的旧票据目录名
`"cursor-shell"`，只读不写；声明的注释在 `:53`）也在 `.runtime/` 下。
归属不构成隔离理由。

| | `.runtime/`（可重建的状态） | `.state/`（不可重建的历史） |
|---|---|---|
| 现有内容 | `.runtime/sessions/`、`.runtime/shell-tickets/` | `snapshots/*.json` + 索引 index.json（运行期产物，路径由 `core/internal/trellis/snapshot.go:145-155` 拼出） |
| 清空后 | 会话指针 → 重跑 `task start` 恢复；票据 → 下个钩子重写 | 丢「子代理实际收到了什么」的唯一记录，**无法重建** |
| 外部消费者 | 无 | fork Rust 直读 + `specrune snapshot diff`（`disk-format.md` §5） |
| 重建方式 | 随用随建 | `EnsureSpecruneDirs` 保证整目录可删可重建（`io.go:173`） |

快照之所以属于后者：**它是证据而非状态**——req:injection-chain#injection-snapshot 明确这是「上游完全缺失的
能力」（上游注入过程是黑盒）。把它放进一个语义为「清它没事」的目录是陷阱：用户为
了排查问题清 runtime，会顺手毁掉唯一的排查依据。

反向合并同样不可行：把会话指针收进 `.state/` 会破坏「整目录可删不影响状态」的
保证（req:architecture#data-contract）；而 `.runtime/sessions/` 是与上游 `paths.py` 逐字对齐的路径
（`paths.go:24`、`platform.go:51`），改它零收益。

**错误做法**：因为「快照也是 runtime 数据」把快照挪到 `.runtime/` 下面。
**正确做法**：留在 `.specrune/.state/snapshots/`，判据是它是不可重建的历史证据，
且 fork 按 `disk-format.md` §5 直读该路径。

### 改元数据根常量是结构性变更（2026-10-09 迁移实测）

`DirWorkflow`（值 `.specrune`，`paths.go:37`）不是普通常量。改它必须与「本仓目录改名 +
二进制重建 + 硬编码字面量」**原子**完成，否则规格引用闸门（`speccheck_gate_test.go` 读真实
仓库的 `.specrune/spec/`）会红、CLI 会在错的根目录找文件。

- **原子三件套**：常量值、全仓路径字面量（含测试里 `filepath.Join(root, ".specrune", ...)`
  这类硬编码）、本仓 `git mv <旧根> .specrune` 必须在同一改动落地。
- **先重建二进制再 dogfood**：`cd core; go build -o ../bin/specrune.exe ./cmd/specrune`。
  旧二进制仍按旧常量读旧根，会让你看到「改动没生效」的假象——2026-10-09 的迁移实测踩到：
  Phase 2–5 改了源码未重建，`session log` / `import --dry-run` 都还是旧行为。
- **运行时指针会失配**：`.runtime/sessions/*.json` 的 `current_task` 与 `.current-task`
  存的是**仓库相对路径（含根前缀）**，改名后必须改写（`RewriteLegacyRuntimeRefs`），
  否则 `task current` 报 stale、当前任务绑定丢失。
- 迁移入口是 `specrune import`（`disk-format.md`、req:engineering#import-unified-migration）；内部状态子目录沿用旧名
  （原本叫 `.specrune`）会与新根同名、形成同名内嵌目录，故改名 `DirState`（`.state`）。

## 反模式 {#anti-patterns}

- 在仓库根放 Go 代码或 `go.mod`。
- ~~按进程名识别守护进程（CLI 与 daemon 同名 `specrune.exe`）——身份判定走
  IPC 套接字 + `daemon status`。~~ **已随守护进程删除而失效（2026-09-27）**：全局单例
  与套接字都不存在了，「按进程名认领一个全局实例」这个反模式随之失去对象。**留下的
  纪律仍然有效**：身份判定不得依赖进程名或任何可伪造的外部特征。
- 把上游 Trellis 的代码或文案复制进任何自有路径（clean-room 纪律；上游语料不随
  本仓库分发，2026-09 起本地对照克隆也已移除）。