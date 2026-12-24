# 目录结构与模块边界

> 覆盖 `core/` 的物理布局、各 internal 包的职责边界、平台分支文件与运行时落盘位置。
> 不覆盖：存储格式与磁盘契约（req:core/storage-guidelines#atomic-write、req:core/disk-format#directory-layout）、
> 样式与交互契约（req:core/ui-guidelines#scope-and-boundaries）。

---

## module 只在 `core/` {#module-layout}

- 所有 go 命令（build / vet / fix / test / lint）一律 `cd core` 后执行。

唯一 module、module 名、根目录无 `go.mod` 与无 Go 文件由
`core/internal/specrune/dirstructure_test.go` 的 `TestOnlyOneGoModule` 锁死。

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
| `internal/specrune` | `.specrune/` 读写核心：任务、规范、清单、快照、迁移、init/update、YAML 子集解析、平台注册表 | 引入任何上游代码 |
| `internal/decisions` | 可选语义判断适配：请求包、响应评估、审计记录（默认后端是 TypeSafe 的 System One 接口） | 默认联网；仅用户级 `decisions.enabled` 为 true 时发请求 |
| `internal/mem` | 跨平台 AI 会话记忆读取（JSONL / SQLite），平台适配器 `platform_*.go` | 写任何源库 |
| `internal/tracker` | 外部任务追踪平台客户端（GitHub / GitLab / Azure DevOps）：issue 与 work item 的建/改/评与状态映射，纯 stdlib HTTP | 写本地任务状态（`status` 只由 `task set-status` 写，req:external-tracker#tracker-command-surface）；反向依赖 `cli` |
| `internal/jscompat` | 与 JS 运行时逐位等价的原语（唯一出处） | 各包就地近似实现 |
| `internal/ui` | CLI 唯一样式出口：语义色板、符号集、反馈行、交互表单、主题（req:cli-contract#cli-interaction-style） | 手写 ANSI 转义；在业务包自定义颜色 |

导入方向（实测图：`cli→{decisions,fslock,ipc,jscompat,mem,specrune,tracker,ui}`、`decisions→specrune`、
`mem→{jscompat,specrune}`、`specrune→{fslock,jscompat,tracker}`、`ipc→specrune`，
`fslock`/`tracker`/`ui`/`jscompat` 无内部依赖）由
`core/internal/specrune/dirstructure_test.go` 的 `TestInternalImportDirection` 锁死；新增内部包要在
该测试的允许表里登记。`ipc` 是被依赖的底座，不得反向依赖上层。**`ui` 不反向依赖 `cli`**：终端判定
只有一份（`core/internal/ui` 的 `IsTerminal`），`cli` 经 `ui` 调它，方向 `cli→ui` 已在允许表里
（req:core/ui-guidelines#scope-and-boundaries）。

**零网络服务面**：daemon 与 console / platform 两个包都已整包删除
（req:architecture#daemon-process-retired / req:scope#what-is-in-scope 墓碑）。注入链是宿主 popen
的 `hook-serve` 子进程 + stdio 帧管道，父子同生共死、不做 detached；**每次调用现开一个子进程**，
发一帧、读一帧、随即终止（req:architecture#bridge-no-cache）。fork 客户端 Rust 直读磁盘。

## 平台分支文件 {#platform-files}

同一能力跨平台实现时用文件名后缀分文件（build tag 分离），不写在同一文件里运行时 `if`：
`specrune/hookproc_unix.go` / `hookproc_windows.go`、`specrune/childproc_unix.go` /
`childproc_windows.go`、`fslock/lock_unix.go` / `fslock/lock_windows.go`。

**注入链不是例外**：`hook-serve` 的传输层是 stdio 双向管道，三平台天然一致，**不需要任何平台
分支**（req:architecture#injection-bridge-process-shape）。

## 运行时落盘位置 {#runtime-paths}

| 内容 | 位置 | 定位方式 |
|------|------|----------|
| 快照、索引、装配清单 | 仓库内 `.specrune/.state/` | `specrune/paths.go`（`DirState`） |
| 会话指针、shell 票据 | 仓库内 `.specrune/.runtime/` | `specrune/paths.go`（`DirRuntime`） |

**运行时落盘只有仓库内一层**（req:engineering#runtime-directory-retired 墓碑）：不存在「按路径
寻址的本地资源」，故没有 `UNIX_PATH_MAX` 的路径长度约束与启动时长度断言（stdio 管道无路径）。

### `.runtime/` 与 `.state/` 的判据：清空后能否重建

两者都被 `.specrune/.gitignore` 忽略（`DefaultGitignore()` 生成），因此「都是机器本地的运行时数据」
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
| 外部消费者 | 无 | fork Rust 直读 + `snapshot diff`（req:core/disk-format#snapshot） |
| 重建方式 | 随用随建 | `EnsureSpecruneDirs` 保证整目录可删可重建 |

快照之所以属于后者：**它是证据而非状态**（req:injection-chain#injection-snapshot）。把它放进一个
语义为「清它没事」的目录是陷阱：用户为了排查问题清 runtime，会顺手毁掉唯一的排查依据。

反向合并同样不可行：把会话指针收进 `.state/` 会破坏「整目录可删不影响状态」的保证
（req:architecture#data-contract）；而 `.runtime/sessions/` 是与上游 `paths.py` 逐字对齐的路径。

**错误做法**：因为「快照也是 runtime 数据」把快照挪到 `.runtime/` 下面。
**正确做法**：留在 `.specrune/.state/snapshots/`。

### 改元数据根常量是结构性变更 {#metadata-root-constant}

`DirWorkflow`（值 `.specrune`，`core/internal/specrune/paths.go` 的同名常量）不是普通常量。改它必须与「本仓目录改名 + 二进制重建 +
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

## 技能落点与受管边界 {#skills-landing}

技能正文唯一来源是 `core/internal/specrune/assets/skills/`（`go:embed`），由
`specrune skills install` 写入共享根，`init` 不再安装技能：

| scope | sharedRoot | 额外落点（链接优先、复制回退） | 受管清单 |
|---|---|---|---|
| global | `~/.agents/skills/` | Claude `~/.claude/skills/`；DSH `$DSH_HOME/skills/` 或 `--skills-dir` | `~/.agents/skills/.specrune-managed.json` |
| project | `<项目>/.agents/skills/` | Claude `<项目>/.claude/skills/`；DSH project 纠正为 global | `<项目>/.specrune/.state/skills.json` |

- `.agents/` 是受管根但**永远不由清理流程删除**：它可能早于本工具存在，用户自己的技能也住在那儿；删除面只认清单登记且哈希匹配的具体文件。
- 项目清单的路径相对项目根（键带 `.agents/skills/` 前缀）；全局清单的路径相对共享根。两份清单都是所有权记录，清单外文件永不碰。
- `update` 只在项目技能清单存在且 `scope=project` 时把 `.agents/skills` 纳入模板集合；全局技能由 `skills install` 或插件升级更新，`update` 不动。同一条件下 `update` 也把复制形态的额外落点逐文件对齐到新共享根（被改动的副本文件保留并告警），规则见 req:skills-commands#skills-copy-refresh。
- `skills migrate --scope global|project` 是整机切换：读源 scope 清单，先写目标共享根与额外落点、更新目标清单，再删源清单内哈希匹配的文件；用户改过的保留并告警。源清单与目标都为空时明确报「没有可迁移的受管技能」，不写盘；同方向重跑时目标已受管，按成功报告无需迁移（幂等）。项目与全局两处同时受管时 `init` / `update` 只提示，不自动搬。
  **波及面是所有仓库**：在任何一个项目里跑，其他仓库的项目级副本同时被删（11-09 实录：在 wallpaper 收拢后，开发仓自己的项目副本与 .codex 适配一并消失，删除差点混进无关提交）。先 `--dry-run` 看「从源删除」清单，跑完后涉及多仓工作区时逐仓核对 `git status`，不要整仓 `git add -A`。
- 项目根 `.specrune-disabled` 是本地禁用标记：存在（或缺少 `.specrune/`）即关闭自动注入与宿主插件，删除即恢复；它不属于技能清单，也永不由技能清理流程删除。
- 旧版项目在 <项目>/.agents/skills、<项目>/.claude/skills、<项目>/.pi/skills 留下的 specrune-spec-bootstrap 副本由 `update` 的 rename-dir 迁移清理：未改动的删除（目标已存在时只删源、不改目标），改过的保留并报告；<项目>/.claude/skills、<项目>/.pi/skills 的残留副本由 `doctor` 告警。
- CLI 二进制全局唯一：`project` 安装不把 CLI 复制进项目，插件 hook 指向全局 CLI；`doctor` 报告当前 CLI 与项目 `.specrune/.version` 的版本差；插件注入二进制的版本由各安装器 `status` 报告（`doctor` 不执行外部二进制）。
- 宿主私有全局技能目录（`~/.codex/skills` / `~/.pi/agent/skills` / `~/.config/opencode/skills` / `$DSH_HOME/skills`）中的同名副本由 `doctor` 告警，不自动删除。
- 链接与复制两种落点形态的行为不同：链接跟着共享根走、不记逐文件基线；复制才按
  req:skills-commands#skills-copy-refresh 逐文件判定。改落点逻辑时两种形态都要实跑——Windows
  普通用户天然是复制形态，WSL / Linux / CI 天然是链接形态；需要符号链接权限的用例在
  Windows 上 Skip，只在 Windows 上绿不算验证过（来历：任务 12-10-agent-text-budget-generic 的
  R2-A、R4-1，两条 major 都是在另一种形态上才暴露）。

## 反模式 {#anti-patterns}

- 在仓库根放 Go 代码或 `go.mod`。
- 身份判定依赖进程名或任何可伪造的外部特征（「按进程名识别守护进程」的对象已消失，但**纪律仍然
  有效**）。
- 把上游的代码或文案复制进任何自有路径（clean-room 纪律；上游语料不随本仓库分发，本地
  对照克隆也已移除）。
