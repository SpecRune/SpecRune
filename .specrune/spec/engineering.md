# 工程约束与迁移

## 上游缺陷的正面修复清单 {#upstream-defect-fixes}

| 上游 issue | 问题 | 本方案对策 |
|---|---|---|
| #549 / #608 | 会话身份跨嵌套继承导致任务误绑定 | 取消身份推断，绑定必须显式 |
| #511 | 创建任务时静默覆盖进行中任务 | 冲突检测并报错 |
| #415 | 多 worktree 合并时 Session 冲突 | 会话绑定文件按 worktree 天然隔离（各自 worktree 内的 `.specrune/.runtime/sessions/`） |
| #503 | 跨 OS 下 Python 命令探测结果写死进文件 | 无 Python 依赖，Go 交叉编译静态单二进制 |
| #595 | 注入导致 prompt-cache 前缀不稳定 | 字节稳定硬约束 + 快照可验证 |
| #573 | 大量任务在无规范上下文下运行 | 零条目清单门控 + 显式 bypass；scope 自动匹配经裁决不做（req:injection-chain#spec-layering-and-injection） |
| #537 | 子代理派发被误用为 Skill | 派发接口归宿主（参数面各家不同，扩展不再复制校验），角色与技能名写进 agent 定义（req:subagents#host-dispatch-detection） |
| #625 / #626 | 子进程退出码 0 但实际失败被误判成功 | 终态判定归宿主工具（扩展不再自管超时与状态映射）；派发指引要求主会话如实转述宿主的失败，不得宣称「检查过了」（req:subagents#host-dispatch-background、req:subagent-dispatch#subagent-dispatch） |
| #627 | 子代理默认不开放搜索工具 | 工具集由 `.pi/agents/*.md` frontmatter 按角色声明 |
| #597 | 任务归档后知识丢失 | 归档时生成任务摘要并回写规范 |
| #193 | 中文支持不足 | 全中文优先，文档与模板本地化 |

---

## 风险与未决项 {#risk-and-open-items}

| 项 | 说明 | 应对 |
|---|---|---|
| 依赖面收敛 | 直接依赖 3 个（`github.com/klauspost/compress` / `golang.org/x/sys` / `golang.org/x/text`），其余全部 stdlib | SQLite 引擎已移出 Go 依赖树，改由内嵌 Node 脚本（`node:sqlite`）承担；SQLite 宿主因此有 Node 22.13+ 运行时前提（缺失时告警跳过），见 req:engineering#dependency-selection |
| 二进制体积 | 静态单文件约 11.1MB（windows/amd64，`-trimpath -ldflags "-s -w"`，2026-12-16 实测 11,685,888 字节） | 较去 sqlite 前（约 14.5MB）减少约 3.4MB；剩余主要是 pclntab 与 stdlib，不为此引入压缩或裁剪 |
| 上游格式演化 | 0.7.x 仍在 beta，格式可能变动 | 读兼容 + 写扩展命名空间 |
| Pi 扩展 API 未定版 | `@earendil-works` 与 `@mariozechner` 两套包名并存 | 扩展只依赖最小 `PiApi` 接口并对全部方法做可选探测 |
| 前缀缓存约束 | 字节稳定性要求需实测验证 | 用注入快照做回归验证 |
| 单人维护税 | 上游正是被这个拖垮的 | 单平台、不做生态 |
| Windows 仓库路径大小写 | 路径大小写不敏感；`C:\Repo` 与 `c:\repo` 不折叠会各占一份缓存 | 路径比较统一 `filepath.Abs` / `Clean` + 大小写折叠（req:architecture#bridge-no-cache、req:injection-chain#task-state-machine-binding） |
| 长跑后无界增长 | 快照与内存缓存随运行时长累积 | 单仓库快照保留 50 份；内存缓存设上限（req:architecture#bridge-no-cache） |

---

## Go 工程约束与依赖选型 {#go-engineering-constraints}

### 版本与工具链 {#version-toolchain}

- **目标版本：Go 1.27.3**（`go.dev/dl` stable 首位）
- `core/go.mod`：`go 1.27` + `toolchain go1.27.3`，连补丁版一起钉死——`go fix` 门禁要
  ≥1.27.3，原因见 req:guides/quality-guidelines#go-fix
- 构建可复现：依赖版本由 `go.sum` 锁定，日常构建加 `-mod=readonly`
- **交叉编译**：`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build`；发布矩阵是
  `{windows,linux,darwin}/{amd64,arm64}` 六个目标
- **Go 1 兼容性承诺**：语言与 stdlib 向后兼容，不存在「小版本重写整个 I/O 层」的情况

### 依赖选型 {#dependency-selection}

原则：**stdlib 能覆盖的一律用 stdlib；stdlib 明显缺失、社区已有稳定实现的，直接用成熟库**。

| 需求 | 方案 | 判断 |
|---|---|---|
| JSON 编解码 | `encoding/json` | stdlib。`--json` 输出与快照存储都在用 |
| **stdio 分帧** | **自写 Content-Length 分帧（`ipc/frame.go`）** | stdlib，**必须保留**——`hook-serve` 桥在用（req:architecture#injection-bridge-process-shape），载体是 stdio 管道 + `os.File` |
| HTTP 客户端 | `net/http` | stdlib——`upgrade` 的 GitHub Release 下载在用（req:upgrade-contract#upgrade-behavior-contract） |
| 并发与同步 | goroutine + `sync` + `context` | stdlib |
| 子进程（宿主拉起 `hook-serve`、mem 的 SQLite 桥接） | `os/exec` | stdlib；子代理仍由宿主工具派发；mem 仅在读 SQLite 宿主时按库启动一个 `node` 子进程（生命周期见 req:core/sqlite-reader#bridge-contract） |
| 命令行参数解析 | 手写 `parseArgs`（req:core/cli-command-surface#parse-args） | `flag` 在第一个位置参数后停止解析选项，不满足「子命令 + 位置参数 + 任意位置长选项」 |
| **frontmatter YAML** | 自写子集解析器（`internal/specrune/yaml.go`） | config.yaml 与 frontmatter 只用到注释、`key: value` 标量、缩进嵌套、块/内联序列、引号字符串、布尔整数；`gopkg.in/yaml.v3` 的低维护判断仍然成立 |
| **跨平台会话读取（mem）** | **内嵌 Node 桥接（`node:sqlite`）** | SQLite 引擎不编进 Go 二进制，保住 `CGO_ENABLED=0` 静态交叉编译与体积（约 -3.4MB）；Go 保留适配器/校验/评分，JS 只做行级操作（req:core/sqlite-reader#bridge-contract）。代价：SQLite 三宿主需 PATH 上的 Node 22.13+（缺失/过旧告警 `sqlite-node-unavailable` 并跳过，五家 JSONL 宿主不依赖 Node），且每库一个 node 子进程 |
| **终端样式** | **自写（`internal/ui`）** | 五个语义域 = 五个固定 16 色 SGR 码，`styled` 档就是「码 + 原文 + 复位」。真彩需 color profile 推导与降采样链，那正是「同一条断言在 Windows / Linux / CI 结论不一」的根源；16 色由终端主题决定最终观感，跨平台一致（req:cli-contract#cli-interaction-style） |
| **交互组件** | **自写编号逐行问答** | 选项最多 6 个、只在人手动忽略旗标时出现；打印一屏 + 读一行就够。第三方 TUI 库要接管终端（raw mode、DECRQM/kitty 查询），11-07 DSH 面板空转就是那一类（req:cli-contract#cli-style-contract） |
| **终端判定** | **`golang.org/x/sys`** | Windows `GetConsoleMode`、Unix `IoctlGetTermios`（`TCGETS`/`TIOCGETA`）；stdlib 的 `ModeCharDevice` 会把 `NUL`、`/dev/null` 判成终端。`core/internal/ui` 是全 CLI 唯一入口（req:core/ui-guidelines#scope-and-boundaries） |
| **JS 语义兼容** | **`golang.org/x/text`** | 逐位等价的大小写折叠与编码转换（req:architecture#components） |

`x/sys` 同时供平台差异收敛点（进程存活探测、终端判定）与老 conhost 开 VT；
`klauspost/compress` 供 mem 读 DSH 的 zstd 会话；`golang.org/x/text` 供 JS 语义兼容。

2026-12-14 起，bubbletea / huh / lipgloss / `charmbracelet/x/term` 四个模块连同各自的传递依赖
（bubbles、ultraviolet、colorprofile、terminfo、runewidth、uniseg、clipboard、catppuccin、
hashstructure 等）整体退出：样式改固定 16 色、单选改编号逐行问答、终端判定改 `x/sys` 直调。
同一口径产物 windows/amd64 从 16.35MB 降到 14.5MB；各自维护状态与许可已核对，无 copyleft 传染风险。

### 已退役：套接字传输、用户级运行时目录与守护进程形态 {#transport-af-unix-retired} {#runtime-directory-retired}

三平台统一 AF_UNIX 的传输层、用户级运行时目录与守护进程一并删除。现行形态见
req:architecture#injection-bridge-percall、req:architecture#injection-bridge-process-shape
与 req:core/storage-guidelines#atomic-write。三个 slug 保留给既有引用方（各节引用面见
req:engineering#go-engineering-constraints 与 req:architecture#daemon-process-retired）。

### Windows 与 Go 的实现要点 {#windows-go-implementation}

| 事项 | 说明 |
|---|---|
| 启动时探测 + 可操作报错 | 任何平台能力分支的通用做法。原载体 `platform.AFUnixSupported()` 随守护进程删除 |
| 子代理启动方式 | 由宿主自己的派发工具决定（billion-context 的子进程、pi-subagents 的子会话），SpecRune 不派生、不探路；`.cmd` shim、`CREATE_NO_WINDOW`、窗口隐藏等补丁随运输层一并删除 |
| 进程树取消 | 子代理的取消与超时归宿主工具（`acp_delegate_cancel` 之类），SpecRune 不自管（req:subagent-dispatch#subagent-dispatch）。`hook-serve` 子进程由宿主持有的 stdio 管道管生命周期，宿主退出即随之退出 |
| Windows 路径大小写 | 缓存键与会话文件路径比较必须统一规范化（req:architecture#bridge-no-cache） |
| 原子创建互斥 | `os.O_CREATE\|os.O_EXCL` 三平台一致（原载体 `platform/lock.go` 随守护进程删除） |
| Windows 文件锁的锁范围 | 字节范围锁落在文件正文之外（`core/internal/fslock/lock_windows.go`）：持锁期间排障的人照常能读锁文件，代价是依赖锁文件长不到 2 GiB。三把锁（自动升级、消融项目、快照索引）共用这份实现；锁本身的契约见 req:upgrade-contract#auto-update-actions 与 req:core/storage-guidelines#ablation-lock；描述符不用 `f.Fd()` 取的理由同 req:core/ui-guidelines#scope-and-boundaries |
| 本地 IPC 的残留负担 | Unix 套接字崩溃会留文件，清理只能靠「取锁 → 确认无进程响应 → 删除 → 重绑」；stdio 管道没有这个形态 |

### M0 前置验证：两条仍被引用的教训 {#m0-prevalidation}

- **超时语义可靠**：Go 的 deadline 真取消 I/O——这是 req:injection-chain#injection-pipeline-hard-constraints
  「超时必须真正取消、不得靠 `context` 竞速」的实测地基，载体已由 `net.Conn` 换成 stdio 管道的 `*os.File`
  （req:architecture#bridge-degradation-contract）。
- **按路径寻址的本地资源必须预置长度断言**：`bind: invalid argument` 完全看不出是长度问题（165 字节路径）。

---

## 元数据根目录：旧根 → 新根 {#metadata-root-rename}

### 契约 {#metadata-rename-contract}

**契约**

- **元数据根**：旧根 `.trellis/` → `.specrune/`。`DirWorkflow` 常量值改为 `.specrune`，其下全部
  子路径（`spec/`、`tasks/`、`sessions/`、`workspace/`、`.runtime/`）随之。
- **内部状态子目录**：原旧根内的旧内部状态目录（snapshots / 装配清单等）改名
  `.specrune/.state/`，避免 `.specrune/.specrune/` 撞车。该目录 gitignored、用户不可见。
- **兼容姿态**：硬切。运行期只认 `.specrune/`；旧根仅在 `import` 一次性识别并迁移，
  迁完后只存于全量备份 `.backup-*`。

**影响面**：Go 常量与全部路径字面量、测试夹具、平台模板、`.gitignore` / `.gitattributes`
生成规则、规格树路径引用同步改写。

---

## `import` 升级为统一迁移入口 {#import-unified-migration}

### 定位与分流 {#import-positioning-routing}

`import` 是既有仓库接入 SpecRune 的**统一迁移入口**：识别旧根，备份后
**结构化搬迁**到 `.specrune/`，并随迁修正规则、平台装配与运行时指针。

- 旧项目：存在 `<root>/<旧根>/workflow.md` → 结构化搬迁（req:engineering#import-structured-migration）。
- 新项目：存在 `<root>/.specrune/workflow.md` → 「幂等补缺」路径（既有行为不变）。
- 两者皆无 → 「不是上游项目」诊断。

### 结构化搬迁 {#import-structured-migration}

- **先全量备份**：备份目录落在旧根内（`<旧根>/.backup-import-<ts>`），随搬迁成为
  `.specrune/.backup-import-<ts>`。
- **目录搬迁**：git 仓库优先 `git mv <旧根> .specrune`，失败或非 git 用 `os.Rename`；
  目标 `.specrune` 已存在时按 req:engineering#import-existing-merge 合并，不做整目录覆盖。
- **内部状态子目录**：旧根内部状态目录 → `.specrune/.state/`。

### 已存在 `.specrune` 时的合并策略 {#import-existing-merge}

逐顶层条目搬迁，目标已存在的**不覆盖**（记为冲突并报告，原件只存于备份）；两侧都是目录时
递归合并；相同内容按已存在处理。合并后清空旧根。

### 随迁修正 {#import-migration-fixes}

- `.gitignore` / `.gitattributes`：根文件内的旧根规则改写为 `.specrune/...`；
  内部 `.gitignore` 的旧内部目录规则改写为 `.state/`。
- host 侧平台装配：**不再重写**。P5 把平台适配整体迁到 `plugins/`，`import` 只按宿主
  目录是否存在补 `.agents/skills`（见 req:engineering#import-assemble-presence-gated）；
  项目内的旧平台文件由各插件 README 的手工清理指引处理。
- 运行时状态指针：`.specrune/.runtime/` 下的会话 JSON 与 `.current-task` 内的旧根
  前缀改写。
- 任务清单：`tasks/**/*.jsonl`（含归档）内旧根 token 整体替换（注入按清单找 spec，
  旧前缀 = 子代理零上下文且静默）。prd/design/research 不在改写面。
- **上游遗留名保留**：旧根目录、journal 标记、上游文件/二进制前缀与上游 npm 包名等
  识别面。**本工具协议与内部命名已全部 specrune，无兼容层**：`SPECRUNE_DEVELOPER` /
  `SPECRUNE_CONTEXT_ID` 环境变量与 `<!-- specrune-hook-injected -->` 哨兵只认新名，
  读取点不做旧名回退。这些字面量集中在 `internal/specrune/legacyupstream.go`，
  只在 import 识别/迁移/清理链路上引用。

### `--dry-run` / `--yes` / `--restore` {#import-dry-run-yes-restore}

- `--dry-run`：只报告将搬迁的树与将改写的条目，不落盘。
- `--yes` / `-y`：跳过确认。
- `import --restore`：回拷备份（含旧根整树）、移除 `.specrune` 补缺产物与搬迁产物
  （内部状态目录、缺失时新建的 `.developer` / `.gitattributes`、装配清单）。

### 幂等 {#import-idempotence}

已是 `.specrune` 且无旧根 → 只跑既有补缺行为，不搬迁。

---

## `import` 装配面改为存在才装 {#import-assemble-presence-gated}

**背景**：`importAssemble` 原本 claude 恒装（「壳的主宿主」）、pi/opencode 按「老装配过才装」
等位替换。恒装会在没用过 Claude Code 的项目上凭空造出 `.claude/` 与 `.agents/`。
**import 是接管既有装配，不是平台分发渠道。**

P5 之后 CLI 不再装配任何平台文件（平台适配整体迁到 `plugins/`），本契约只剩共享技能根。

**契约**

- 平台面（agents / commands / settings / hooks / extension）：**一律不写**。旧项目里的
  项目级平台文件按弃用窗口结束处理，由各插件 README 的手工清理指引清理。
- `.agents/` 共享技能根：存在性门控由 `TestImportAssemblePresenceGated`
  （`core/internal/cli/import_flow_test.go`）强制。
- 存在性判断时点在 legacy 清理之后：`LegacyCleanup` 只删上游前缀痕迹不删平台目录本身。
- 跳过不报错不询问；头部探测报告只列已存在的目录。
- 装配清单照实记录实际写入面；`import --restore` 语义不变（清单驱动）。
- init / update 同样不装平台：init 只建核心，update 只更新核心资产。

---

## 不再分发 journal `merge=union` 规则 {#legacy-merge-union-removed}

journal 已由 req:sessions-memory#journal-to-session-conversion 一次性迁移为逐会话记录、
运行期不再追加写入（req:sessions-memory#read-side-single-generation），该 `merge=union` 规则
失去对象。**本工具不再向 `.gitattributes` 分发任何规则**：

- `init`（fresh）：本就不写。
- `import`（两条路径）与 `update`：把根 `.gitattributes` 里已废弃的 journal `merge=union` 规则
  **连同本工具曾整块追加的注释一起撤除**（`RemoveJournalMergeRule`）；文件被清空到只剩空白时
  删除该文件。幂等，无文件 / 无规则时空转。
- 迁移（`RewriteLegacyRules`）在改写根 `.gitattributes` 的旧根引用之外，一并撤除该规则。

用户自己写的其它 `.gitattributes` 规则不受影响。
