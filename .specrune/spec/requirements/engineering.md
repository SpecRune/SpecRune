# 工程约束与迁移

## 上游缺陷的正面修复清单 {#upstream-defect-fixes}

| 上游 issue | 问题 | 本方案对策 |
|---|---|---|
| #549 / #608 | 会话身份跨嵌套继承导致任务误绑定 | 取消身份推断，绑定必须显式 |
| #511 | 创建任务时静默覆盖进行中任务 | 冲突检测并报错 |
| #415 | 多 worktree 合并时 Session 冲突 | 会话绑定文件按 worktree 天然隔离（各自 worktree 内的 `.specrune/.runtime/sessions/`） |
| #503 | 跨 OS 下 Python 命令探测结果写死进文件 | 无 Python 依赖，Go 交叉编译静态单二进制 |
| #595 | 注入导致 prompt-cache 前缀不稳定 | 字节稳定硬约束 + 快照可验证 |
| #573 | 大量任务在无规范上下文下运行 | 零条目清单门控 + 显式 bypass（与上游同构，把静默缺规范变成显式选择）；scope 自动匹配经裁决不做（上游无此机制，见 req:injection-chain#spec-layering-and-injection） |
| #537 | 子代理派发被误用为 Skill | 派发接口类型化校验 |
| #625 / #626 | 子进程退出码 0 但实际失败被误判成功 | 子代理生命周期由所探测运输层的终态体系判定并归一为扩展四值词表（GG 七值含 `steered`；NB 读顶层 `state` 与结果集、进程退出证明作底，req:subagents#transport-adapter-seam、req:subagents#transport-state-normalization），非 `completed` 一律映射 `isError`；进程内化后不再存在「退出码会说谎」的层 |
| #627 | 子代理默认不开放搜索工具 | 工具集由 `.pi/agents/*.md` frontmatter 按角色声明，pi-subagents 原生加载 |
| #597 | 任务归档后知识丢失 | 归档时生成任务摘要并回写规范 |
| #193 | 中文支持不足 | 全中文优先，文档与模板本地化 |

---

## 风险与未决项 {#risk-and-open-items}

| 项 | 说明 | 应对 |
|---|---|---|
| ~~二进制分发~~ | **已消解**：`CGO_ENABLED=0 GOOS=... GOARCH=... go build` 一条命令出静态产物，`go tool dist list` 共 47 个 target | 发布期挂 GitHub Releases，或用 `goreleaser` 出多平台归档 |
| ~~语言版本颠簸~~ | **已消解**：Go 1 兼容性承诺覆盖语言与 stdlib，不存在 Zig 那种小版本破坏性变更 | 只需锁补丁版（`toolchain go1.27.1`）；详见 req:engineering#version-toolchain |
| 依赖面收敛 | 直接依赖 4 个（`fsnotify` / `golang.org/x/sys` / `golang.org/x/text` / `modernc.org/sqlite`），YAML 用自写子集解析器，其余全部 stdlib | SQLite 由 mem 历史会话检索（req:scope#what-is-in-scope）引入，是依赖树与二进制体积的最大单项；逐个核过维护状态与许可，见 req:engineering#dependency-selection |
| ~~开发环境未就位~~ | **已消解**：本机已装 `go1.27.1 windows/amd64`（scoop），实测可用 | 见 req:engineering#version-toolchain |
| 二进制体积 | 静态单文件约 5–12MB（Zig 约 1–2MB） | 自用场景不构成问题；不为此引入压缩或裁剪 |
| 上游格式演化 | 0.7.x 仍在 beta，格式可能变动 | 读兼容 + 写扩展命名空间 |
| Pi 扩展 API 未定版 | `@earendil-works` 与 `@mariozechner` 两套包名并存 | 扩展只依赖最小 `PiApi` 接口并对全部方法做可选探测（`piplatform/extension.ts`），接真实 Pi 包时按文档核对字段 |
| 前缀缓存约束 | 字节稳定性要求需实测验证 | 用注入快照做回归验证 |
| 单人维护税 | 上游正是被这个拖垮的 | ~~控制台只读~~（已随 v0.4.0 整体删除，服务面归零）、单平台、不做生态，即是对策 |
| ~~**守护进程是单点故障**~~ | ~~它挂掉则全部会话失去注入~~ **已消解（2026-09-27，req:architecture#injection-bridge-percall）**：注入链是宿主各自的子进程，**父子同生共死**——不存在「另一个进程挂掉、全局失去注入」这个状态。取而代之的降级面是**本进程内的桥不可用**（子进程异常退出），仍由微缓存 + 预算 + 熔断兜底（req:architecture#bridge-degradation-contract） | 微缓存 + 按方法分档预算，降级而非阻塞；熔断 3 次 / 冷却 30s |
| ~~**版本错配僵尸进程**~~ | ~~换二进制后旧实例仍在跑，扩展与新核心协议不一致~~ **已消解（2026-09-27，req:architecture#injection-bridge-percall）**：无常驻进程即无僵尸；**更根本地，无跨进程版本协商故无「错配」这个对象**（协议只在父子进程之间，父子必然同版本）。用户换二进制后，下次 spawn 拿到的就是新版本 | ~~不设 `upgrade` 命令（req:architecture#daemon-lifecycle-retired、req:scope#explicitly-not-in-scope 维持该裁决）~~ **该裁决已被推翻（v0.1.3，req:cli-commands#upgrade-command）**；「错配退化为 PATH 上是旧二进制这一普通问题」的结论不变——升级只针对 `os.Executable()` 一份，不影响宿主 spawn 的解析 |
| ~~**本地套接字即权限边界**~~ | ~~守护进程可读写任意已注册仓库~~ **已消解（2026-09-27，req:architecture#injection-bridge-percall）**：**无套接字故无鉴权面**——桥只经 stdin/stdout 与自己的父进程通信，不接受任何外部连接，也就没有「谁能连上我」这个问题。四道防线（ACL / `0600` / 对端 UID / 访问令牌）随对象消失 | 无需应对；仓库根来自宿主而非网络入参，控制台侧路径越界由 `ResolveTaskRef` 收敛（req:cli-commands#console-detail-contract） |
| ~~**Windows 套接字路径上限**~~ | ~~`UNIX_PATH_MAX = 108` 字节（Go `syscall/types_windows.go` 注释注明来自 `afunix.h`），超限时 `Listen` 失败~~ **已消解（随删除失效，2026-09-27）**：stdio 管道没有路径，无 108 字节约束 | 无需应对。**留档**：该实测是真实踩过的坑（`bind: invalid argument` 完全看不出是长度问题，见 req:engineering#m0-prevalidation），若将来重启任何「按路径寻址的本地传输」须重新面对 |
| **进程树取消缺口** | ~~取消子代理可能留下孙进程~~ **随自研 spawn 链路删除而消解（v0.1.1）**：子代理是 pi 主进程内的子会话，不再有需要进程组语义的进程树 | 剩余的取消路径是 `SubagentsService.abort(id)`，进程内协作式取消，无孙进程问题 |
| Windows 仓库路径大小写 | 路径大小写不敏感，同一仓库可能被识别成两个 | **改写（2026-09-27）**：~~同一仓库可能被注册两次~~ → 注册表随 D1 删除，比对对象改为**缓存键**（`filepath.Clean(repoRoot) + "\x00" + contextKey`，req:architecture#bridge-no-cache）与会话文件路径（req:injection-chain#task-state-machine-binding）。**大小写折叠纪律继续有效**——子进程缓存按仓库根分桶，Windows 上 `C:\Repo` 与 `c:\repo` 若不折叠会各占一份缓存 | 路径比较统一做 `filepath.Abs` / `Clean` + 大小写折叠（`jscompat` 的 JS 语义，req:engineering#dependency-selection） |
| **长跑后无界增长** | 快照与内存缓存随运行时长累积 | 单仓库快照保留 50 份；内存缓存设上限（**具体值：桥内会话上下文缓存 256 条，req:architecture#bridge-no-cache**） |
| ~~名称不可独占~~ | **已消解**：改用 `SpecRune`，三平台无同域撞名 | 见 req:engineering#naming-review |

---

## Go 工程约束与依赖选型 {#go-engineering-constraints}

选 Go 之后新增的工程约束。**10.1、10.2、10.4 是硬要求，不是建议。**

### 版本与工具链 {#version-toolchain}

- **目标版本：Go 1.27.1**（2026-09-23 实测为当前最新稳定版，`go.dev/dl` 的 stable 首位）
- 本机**已装且可用**：`go version go1.27.1 windows/amd64`（scoop，路径 `~/scoop/apps/go/current`）
- `core/go.mod`：`go 1.27` + `toolchain go1.27.1`，连补丁版一起钉死
- **Go 1 兼容性承诺**：语言与 stdlib 向后兼容，不存在 Zig 0.16 那种「小版本重写整个 I/O 层」的情况。**这是从 Zig 换到 Go 最实质的收益**
- 构建可复现：依赖版本由 `go.sum` 锁定，日常构建加 `-mod=readonly`
- **交叉编译**：`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build`，`go tool dist list` 实测 47 个 target，其中 `{windows,linux,darwin}/{amd64,arm64}` 六个目标就是发布矩阵

### 传输层：三平台统一用 AF_UNIX（已废弃，2026-09-27） {#transport-af-unix-retired}
### 依赖选型：stdlib 优先，缺失能力用成熟库 {#dependency-selection}

Go 的生态成熟度正是这次换语言的核心收益，因此不再需要 Zig 那种「能不引依赖就绝不引」的纪律。原则改为：**stdlib 能覆盖的一律用 stdlib；stdlib 明显缺失、社区已有稳定实现的，直接用成熟库**。

| 需求 | 方案 | 判断 |
|---|---|---|
| JSON 编解码 | `encoding/json` | stdlib。~~JSON-RPC~~ 编解码随守护进程删除（`ipc/jsonrpc.go` 319 行）；`encoding/json` 仍被 CLI 的 `--json` 输出与快照存储使用，**保留** |
| **stdio 分帧** | **自写 Content-Length 分帧（`ipc/frame.go`，约 80 行）** | stdlib。**必须保留**——`hook-serve` 桥在用（req:architecture#injection-bridge-process-shape）。~~本地套接字 + 分帧~~ 改为 stdio 管道 + 同一套分帧，**分帧协议与解析代码一字未改**，只是载体从 `net.Conn` 换成 `os.File` |
| ~~HTTP + SSE（控制台）~~ **已随 v0.4.0 删除** | ~~`net/http` + `http.Flusher`（SSE 通道）~~ 随控制台删除；`net/http` 本身仍保留——`upgrade` 的 GitHub Release 下载在用（req:cli-commands#upgrade-command） | stdlib（v0.1.4 曾以「通道不删、删数据源」保留该行，D4；消费者归零后整行退役） |
| 并发与同步 | goroutine + `sync` + `context` | stdlib |
| 子进程（宿主拉起~~常驻~~ `hook-serve`） | `os/exec` | stdlib。~~daemon 惰性拉起自身~~ → **改写为宿主拉起自己的子进程**（req:architecture#injection-bridge-process-shape）；进程形态以 req:architecture#bridge-no-cache 为准（每次调用现开进程，不常驻）；子代理运输层已改 pi-subagents 进程内派发，不经 `os/exec` |
| ~~运行时目录定位~~ | ~~`os.UserCacheDir()` / `os.UserConfigDir()`~~ | **已废弃**（`platform/dirs.go` 与 `ErrNotInitialized` 随守护进程删除）——跨仓库那层用户级目录不再存在（req:architecture#components、req:engineering#runtime-directory-retired）。**留档**：宿主定位 CLI 二进制靠 `PATH` + `SPECRUNE_BIN`（req:cli-contract#env-contract-table），不依赖用户级目录 |
| ~~单例锁文件~~ | ~~`os.O_CREATE\|os.O_EXCL` 原子创建~~ | **已废弃**（`platform/lock.go` 127 行只护 daemon 单例）。**留档**：该手法本身是三平台一致的原子创建技巧，若将来需要任何互斥仍可直接用 |
| 交叉编译与分发 | `go build` | stdlib |
| 命令行参数解析 | 手写子命令分发与参数解析（`internal/cli/cli.go`，未用 `flag` 包） | 实际采用。`flag` 在第一个位置参数后停止解析选项，不满足「子命令 + 位置参数 + 任意位置长选项」的组合（`task create <title> --slug x` 会直接失败）；支持布尔短选项聚合与可重复选项 |
| **文件监听** | **`github.com/fsnotify/fsnotify` v1.10.1** | **采纳**（10,783★，BSD-3-Clause，2026-05-04 发布；Windows 走 `ReadDirectoryChangesW`）。Zig 方案里被迫用轮询，这里换成正真的事件监听。**注**：`daemon/watch.go`（226 行）随守护进程删除后本项无守护进程侧消费者（终态见 req:architecture#bridge-no-cache：失效改用哨兵文件 mtime 比对），实际依赖清单以删除任务实测为准 |
| **frontmatter YAML** | 自写 YAML 子集解析器（`internal/trellis/yaml.go`，约 340 行） | **实际采用（v0.1.1 校准）**。config.yaml 与 frontmatter 只用到注释、`key: value` 标量、缩进嵌套、块/内联序列、单双引号字符串、布尔整数；不支持的形态（多行标量、锚点别名、标签）**明确报错**而非静默出错。原定 `goccy/go-yaml` 未引入——备选 `gopkg.in/yaml.v3` 的低维护判断仍然成立 |
| **跨平台会话读取（mem）** | **`modernc.org/sqlite` v1.37.0**（纯 Go SQLite 驱动） | **采纳（v0.1.1，随 req:scope#what-is-in-scope 转正）**。无 CGO，`CGO_ENABLED=0` 静态交叉编译矩阵不受影响；代价是依赖树扩大（8 个 indirect）与二进制体积上升，自用场景可接受 |
| **终端样式（CLI 交互样式体系）** | **`charm.land/lipgloss/v2`** | **采纳（随 req:cli-contract#cli-interaction-style 转正，2026-09-27）**。颜色降级链（TrueColor→256→16→无色）、终端 profile 探测、NO_COLOR 支持是最难手写对的兼容性长尾；v2 支持独立使用（`lipgloss.Println/Sprint`），不引入 Bubble Tea 运行时；MIT。仅用于人类可读输出，`--json` 与非 TTY 路径禁用（req:cli-contract#cli-interaction-style）。代价（实测）：直接依赖 +1，但 indirect 依赖树 +约 18（ultraviolet / colorprofile / x·ansi / termios / uniseg …）——与原估「+3–6」有出入，已按实测记录 |
| **交互组件（prompt）** | **`charm.land/huh/v2`** | **采纳（随 req:cli-contract#cli-style-contract 修订，2026-09-27）**。Bubble Tea 生态的表单库，直接提供 `MultiSelect` / `Select` 与可访问模式；自研输入循环的手感明显更差（用户实测反馈）。其底层 `bubbletea v2` / `bubbles v2` 随之引入——而 bubbletea 的传递依赖（colorprofile / ultraviolet / x-ansi / cancelreader）**已由 lipgloss v2 带入**，所以边际新增集中在 huh 自身（bubbles、catppuccia、x/xpty、hashstructure 等）。仅用于交互式问答，不用于输出（req:cli-contract#cli-style-contract） |
| **JS 语义兼容** | **`golang.org/x/text` v0.41.0** | **采纳（v0.1.1）**。服务 req:architecture#components 的 `jscompat` 层：与 JS 逐位等价的大小写折叠、编码转换，保证与上游互相认得对方写下的磁盘格式。**删除守护进程后本项更重要**：缓存键按仓库根分桶，Windows 上大小写不折叠会各占一份缓存（req:engineering#risk-and-open-items） |
| ~~对端身份校验（Unix）~~ | ~~`golang.org/x/sys/unix`：`GetsockoptUcred`（Linux）/ `GetsockoptXucred`（macOS）~~ | **已废弃**（`platform/peercred*.go` 273 行删除，stdio 管道无对端凭据可查，req:architecture#daemon-lifecycle-retired）。**留档**：Zig 0.16 移除 `std.posix` 后做不了、Go 能做，这是当年选 Go 的净收益之一——**该收益在今天的 stdio 方案下不再需要，但选 Go 的其余理由不受影响** |

**直接依赖共 7 个**（`fsnotify` / `golang.org/x/sys` / `golang.org/x/term` / `golang.org/x/text` / `modernc.org/sqlite` / `lipgloss v2` / `huh v2`），YAML 为自写子集解析器，其余全部 stdlib。`x/term` 是早期 raw 模式勾选框就在直接 import 的（go.mod 曾误列为 indirect，随 req:cli-contract#cli-interaction-style lipgloss 引入时的 tidy 一并扶正）；lipgloss 与 huh 随 req:cli-contract#cli-interaction-style 体系引入。各自维护状态与许可已核对，无 copyleft 传染风险。

> **2026-09-27 备注**：守护进程删除后 `x/sys`（仅 peercred 用）与 `fsnotify`（仅 `daemon/watch.go` 用）的消费面可能随之消失，**最终依赖个数以删除任务（`09-27-daemon-teardown`）实测 `go mod tidy` 结果为准**，本行不在本次规格退役中预先改写——避免在未删除代码时先改数字。

### 运行时目录（已废弃，2026-09-27） {#runtime-directory-retired}
### Windows 与 Go 的实现要点 {#windows-go-implementation}

| 事项 | 说明 |
|---|---|
| ~~AF_UNIX 最低系统~~ | ~~需 Windows 10 1803（RS4）+。**启动时探测**：在临时目录 `Listen` 一个探针套接字再删除；失败则输出可操作报错（含系统版本提示），不静默降级~~ **已废弃**（`platform.AFUnixSupported()` 探针随 `platform/afunix.go` 删除）。**留下的教训：「启动时探测 + 可操作报错，不静默降级」这个做法本身继续有效**——只是探测对象没有了，stdio 管道在 Windows 10 1803 之前同样可用 |
| 子代理启动方式 | **不再由守护进程拉起子进程**（v0.1.1 裁决）：子代理是 pi 主进程内的子会话（pi-subagents），`.cmd` shim、`CREATE_NO_WINDOW`、窗口隐藏等 Windows 专有补丁随 `os/exec` 运输层一并删除。**继续有效** |
| 进程树取消 | ~~Go 没有内建进程组语义~~ 随 spawn 链路删除不再是问题：子代理取消走进程内 `abort(id)`（req:injection-chain#subagent-dispatch）。**注**：注入链的 `hook-serve` 子进程由宿主持有的 stdio 管道管生命周期，宿主退出即随之退出，**不引入新的进程树取消问题**（req:architecture#injection-bridge-process-shape） |
| 静态二进制 | `CGO_ENABLED=0` 出完全静态单文件；代价是体积约 5–12MB（Zig 约 1–2MB）。自用场景不构成问题。**继续有效**（删除守护进程后产物**变小**，实测净减约 3,700 行 Go） |
| Windows 路径大小写 | 大小写不敏感。~~仓库注册表、活跃任务绑定（会话文件）路径、路径白名单~~ → 改写为**缓存键与会话文件路径**比较必须统一规范化（req:architecture#bridge-no-cache），否则 `C:\Repo` 与 `c:\repo` 会各占一份缓存 |
| ~~单例锁~~ | ~~不用 `flock`（跨平台语义不一致）。用 `os.O_CREATE\|os.O_EXCL` 原子创建锁文件取得互斥，再配合套接字绑定做最终单例判定~~ **已废弃**（`platform/lock.go` 127 行只护 daemon 单例）。**留档**：`O_CREAT|O_EXCL` 是三平台一致的原子创建手法，若将来需要任何互斥仍可用 |
| ~~套接字文件清理~~ | ~~Unix 下进程崩溃会留下套接字文件。客户端连接失败后：取锁 → 确认无进程响应 → `os.Remove` → 重新绑定~~ **已废弃**——**stdio 管道没有「残留文件」这个形态**，这是 stdio 方案相对套接字的一处实打实的简化（无清理逻辑、无残留排查项）。**留下的教训**：「Unix 下进程崩溃留下套接字文件」是长寿命本地 IPC 的固有负担，选型时值得计一笔 |

### 从 Zig 换到 Go 的取舍（备案） {#zig-to-go-tradeoff}

保留本节是为了留下技术选型变化的依据。

| 维度 | Zig 0.16 | Go 1.27 |
|---|---|---|
| 交付速度 | 慢：HTTP/SSE、YAML 子集、文件监听、CLI 解析全部自建 | 快：这些被 stdlib 或成熟库覆盖 |
| 破坏性变更 | 0.16 重写整个 I/O 层，教程与库大面积失效 | Go 1 兼容承诺，无此问题 |
| 文件监听 | 只能轮询（第三方库未适配 0.16） | `fsnotify` 事件式监听 |
| 对端 UID 校验 | 做不了（`std.posix` 被移除） | Linux / macOS 可做（`x/sys`） |
| 套接字路径陷阱 | 编译期 `orelse false` 静默失效，需断言兜住 | 运行期明确报错 + 路径长度断言 |
| 二进制体积 | 约 1–2MB | 约 5–12MB |
| 学习挑战 | 高（这是当初选它的原因） | 低 |
| 作者熟悉度 | 低 | 高 |

**结论**：换到 Go，付出的是「挑战性」与约 10MB 的体积，换来交付速度与生态成熟度，外加两项能力的**净增加**（事件式文件监听、Unix 对端身份校验），并消除一项静默陷阱（`has_unix_sockets` 的 `orelse false`）。

### M0 前置验证：已实测通过（2026-09-23，Windows 11 专业版 Build 26200 / Go 1.27.1） {#m0-prevalidation}

下面不是文档推测，是真跑过的探测程序——`net.Listen("unix", ...)` 完成一次往返，并单独验证 deadline 行为。

| 验证项 | 实测结果 | 对方案的意义 |
|---|---|---|
| Windows 上 AF_UNIX 可用 | `Listen` + `Dial` + 往返成功（收到 `pong:ping`） | 传输层三平台一套代码成立，「Windows 另写命名管道绑定」确实不需要 |
| 用户级套接字路径长度 | `C:\Users\jia.sui\AppData\Local\SpecRune\specrune.sock` = **53 字节**（余量 55） | req:engineering#runtime-directory-retired 的目录选择可行 |
| ~~超长路径的失败形态~~ | ~~165 字节路径 → `bind: invalid argument`~~ **已废弃**（stdio 管道无路径）。**留档**：`bind: invalid argument` 完全看不出是长度问题——**凡按路径寻址的本地资源都必须预置长度断言**，别等 errno 说话（req:engineering#transport-af-unix-retired 已把该教训迁到新载体上） |
| ~~200ms 硬超时~~ → **按方法分档** | ~~实际等待 200ms 后返回~~ | **改写**：实测「超时预算可精确控制、不会拖慢推理循环」成立，但数字已由 req:injection-chain#budget-tier-contract 取代为 `session.context` 800ms / 其余 200ms，且**在桥这一侧生效**（req:architecture#bridge-budget-tiers） |
| ~~超时错误可识别~~ | ~~`net.Error.Timeout() == true`，错误文本 `i/o timeout`~~ **已废弃**（载体 `net.Error` 随 `net.Conn` 一起去；stdio 侧用 `os.ErrDeadlineExceeded`）。**留档**：**超时可与「对端已关闭」区分**这一性质不变 |
| ~~超时后连接是否可用~~ | ~~仍可继续读（对端关闭时正常返回 EOF）~~ **已废弃**——**但教训的结论反过来了**：stdio 桥超时时**直接销毁并重起子进程**，不在坏流上继续读（`cli/hookserve.go` 既有口径）。长连接 + 超时可续读的假设只在「连接寿命长于单次请求」时成立，而 stdio 桥的流绑定单个子进程，超时后的流状态不可信 |
| ~~对端已关闭~~ | ~~1ms 内返回 `EOF`，`Timeout() == false`~~ **已废弃**——子进程退出由宿主侧 `child.on('exit')` 事件判定，比「探测对端」更直接 |

**结论改写**：~~最后两条合起来是整套降级策略的地基：「卡死」与「已死」在 Go 里是两个可区分的信号，因此不必用一个笼统的「连不上就重启」去兜底。~~ **终态（req:architecture#bridge-degradation-contract）**：这层分治**不再需要**——父子同生共死下不存在「别人留下的、可能卡死的全局进程」，只剩「我的子进程异常退出」一种信号，由宿主侧的事件 + 熔断统一处理。**留下的教训**：Go 的超时语义是可靠的（真取消 I/O），这条是 req:injection-chain#injection-pipeline-hard-constraints「超时必须真正取消、不得靠 `context` 竞速」的实测地基。

---

## 命名核查记录（2026-09-23 实测） {#naming-review}

### 最终命名：SpecRune（已确认） {#final-name-specrune}

| 平台 | 状态 |
|---|---|
| Go module | Go 不经过中心化包注册表（`go get` 直接从 VCS 取，proxy 只做缓存），**不存在包名抢注问题**；`specrune` 作为 module 路径无冲突 |
| npm | `specrune` **空闲** |
| crates.io | `specrune` **空闲**（本项目已不走 Rust，此项仅作旁证） |
| GitHub | 检索命中 2 个无关仓库，最高 1★，无同域项目 |

**结论：采用 `SpecRune`。** 需同步的命名：本文档标题、Go module 路径与可执行文件名 `specrune`、仓库内运行时目录 `.specrune/.state/`、npm 扩展包名。（历史上曾同时有第二个可执行文件 `specrune-daemon`，**曾**合并进 `specrune daemon run`；2026-09-27 守护进程删除后该子命令组一并消失，只余 `hook-serve` 这一个子命令形态的常驻进程入口，见 req:architecture#daemon-process-retired「单二进制」与 req:architecture#injection-bridge-process-shape。**用户级目录 `SpecRune/` 随守护进程删除而不再有写入方**——它是套接字 / pid / 令牌 / 日志的落点，见 req:engineering#runtime-directory-retired 墓碑。）

### 曾用名 SpecForge 的占用情况（保留备查） {#specforge-name-occupancy}

> 保留本节是为了留下「为何改名」的事实依据，同时记录一条可复用的经验：**在 AI 编程工具赛道，`Spec*` 前缀的好名字基本已被耗尽**。

| 平台 | 状态 |
|---|---|
| crates.io | `specforge` **空闲** —— 若走 Rust 路线本可直接发布 |
| npm | `specforge` **已被占用**（hardware 规范类 CLI，ISC，1.0.1）；`@specforge/cli`、`@specforge/canary-cli`、`@avantmedia/specforge`、`@angelkurten/specforge` 同被占用 |
| GitHub | 组织名 `SpecForge` **已于 2016-02-25 被注册**，仓库只能置于个人账号下 |

### SpecForge 的同领域撞名（改名原因） {#specforge-collision}

GitHub 检索 `specforge` 命中 **354** 个仓库，其中至少 7 个与「AI / 规范驱动开发」直接同域：

| 项目 | 星数 | 说明 |
|---|---|---|
| MingYuePop/SpecForge | 268 | 文档驱动的 AI 开发工作流，**中文**，13 个 Skill 引导需求澄清到编码实现 |
| GodModeAI2025/specforge-ai-skill | 33 | 需求工程治理（KRITIS / NIS） |
| marcmallet/specforge | 9 | Claude Code plugin，spec-driven feature development |
| NAMEWTA/specforge | 8 | artifact gating 类规范工作流 |
| angelkurten/specforge-framework | 8 | 严格规范（PRD / ADR）写作框架 |
| cadic/specforge | 7 | AI 辅助软件开发的结构化方法论 |
| npm `@avantmedia/specforge` | — | OpenSpec 工作区浏览器，**仍在活跃发布**（2026-09-22 更新，latest 0.25.0） |

> 另有 `sgl-project/SpecForge`（1,189★），但属推测解码模型训练，与本案不同领域。

**结论**：该名在 AI 规范驱动赛道已被通用化，**无法独占**。作为内部代号使用没有法律或技术障碍，但对外发布或做检索优化时会持续「搜不到自己」——尤其撞名最重的那个项目也是中文的 AI 开发工作流，与本项目「中文优先」的定位高度重叠。故弃用。

### 其余备选（同日实测） {#other-candidates}

| 备选 | 含义 | crates.io | npm | GitHub 撞名 |
|---|---|---|---|---|
| SpecAnvil | 铁砧，延续锻造隐喻 | 空闲 | 空闲 | 0 |
| SpecKeel | 龙骨，支撑与约束 | 空闲 | 空闲 | 0 |
| SpecVault | 规范库 | 空闲 | 空闲 | 10 个，最高 1★ |
| SpecMill | 规范锻造厂 | 空闲 | 空闲 | 4 个，最高 1★ |

> 已排除的常见候选：`anvil` / `kiln` / `cairn` / `runestone` / `whetstone` / `lodestar` / `quench` / `runeforge` 在三大平台均被大量占用；`specsmith` / `specloom` / `specweave` / `ruleforge` 的 npm 包名已被占用。

---

## 元数据根目录 `.trellis` → `.specrune`（2026-10-09 追加） {#metadata-root-rename}

### 背景与裁决 {#metadata-rename-background}

本仓已从上游 Trellis 分叉、独立演进，元数据根目录由 `.trellis/` 改为 `.specrune/`
（品牌与所有权切换）。这是 **breaking change**：磁盘布局变更，新旧二进制不兼容。
触发与迁移方案见任务 `10-09-journal-to-session-migration`；本节只声明改名后的契约，
`import` 升级为统一迁移入口、journal→记录转换、legacy 读代码删除分属后续期。

### 契约 {#metadata-rename-contract}

- **元数据根**：`.trellis/` → `.specrune/`。`DirWorkflow` 常量值改为 `.specrune`，
  其下全部子路径（`spec/`、`tasks/`、`sessions/`、`workspace/`、`.runtime/`）随之。
- **内部状态子目录**：原 `.trellis/.specrune/`（snapshots / 装配清单等）改名
  `.specrune/.state/`，避免顶层改名后出现 `.specrune/.specrune/` 撞车。该目录
  gitignored、用户不可见。
- **兼容姿态**：硬切。运行期只认 `.specrune/`；`.trellis/` 仅在 `import` 一次性识别
  并迁移（后续期）。既有仓库的 `.trellis/` 树迁完后只存于全量备份 `.backup-*`。
- **本仓自身**：`git mv .trellis .specrune`，内部 `.specrune` 子目录改 `.state`。

### 影响面 {#metadata-rename-impact}

- Go 常量与全部路径字面量、测试夹具、资源/平台模板、`.gitignore` / `.gitattributes`
  生成规则、规格树路径引用同步改写；`specrune` 二进制需重建。
- 本节按 §N 只追加规则新增；req:sessions-memory#session-record-authoritative 内 `.trellis/...` 路径字面量的
  语义同步属后续期。

---

## `import` 升级为统一迁移入口（2026-10-09 追加） {#import-unified-migration}

### 定位与分流 {#import-positioning-routing}

`import` 是既有仓库接入 SpecRune 的**统一迁移入口**：识别旧根 `.trellis/`（上游 Trellis
或旧 SpecRune 通吃），备份后**结构化搬迁**到 `.specrune/`，并随迁修正规则、平台装配与
运行时指针。检测与分流：

- 旧项目：存在 `<root>/.trellis/workflow.md` → 结构化搬迁路径（req:engineering#import-structured-migration）。
- 新项目：存在 `<root>/.specrune/workflow.md` → 原「幂等补缺」路径（既有行为不变）。
- 两者皆无 → 「不是 Trellis 项目」诊断。

### 结构化搬迁 {#import-structured-migration}

- **先全量备份**：`CreateFullBackup` 的排除清单不变；备份目录落在旧根内
  （`.trellis/.backup-import-<ts>`），随后整体搬迁，成为 `.specrune/.backup-import-<ts>`。
- **目录搬迁**：git 仓库优先 `git mv .trellis .specrune`，失败或非 git 用 `os.Rename`；
  目标 `.specrune` 已存在时按 53.3 合并，不做整目录覆盖。
- **内部状态子目录**：`.trellis/.specrune/` → `.specrune/.state/`。

### 已存在 `.specrune` 时的合并策略 {#import-existing-merge}

逐顶层条目搬迁，目标已存在的**不覆盖**（记为冲突并报告，原件只存于备份）；两侧都是目录
时递归合并；相同内容按已存在处理。合并后清空旧根。

### 随迁修正 {#import-migration-fixes}

- `.gitignore` / `.gitattributes`：根文件内的 `.trellis/...` 路径规则改写为 `.specrune/...`；
  内部 `.gitignore` 的旧内部目录规则改写为 `.state/`；随后复用 `EnsureGitattributes`
  补齐 journal 归并规则。
- host 侧平台装配：复用 `importAssemble` 重装（模板已用新路径）；对已存在的受管平台
  文件（settings / agents / commands / skills / extension）内的 `.trellis/...` 引用就地
  改写为 `.specrune/...`。
- 运行时状态指针：`<root>/.specrune/.runtime/` 下的会话 JSON 与 `.current-task` 内若含
  `.trellis/` 前缀，改写为 `.specrune/`。
- 任务清单：`tasks/**/*.jsonl`（含归档）内 `.trellis` token 整体替换为 `.specrune`
  （注入按清单找 spec，旧前缀=子代理零上下文且静默）。token 式不分字段：reason 内
  叙述随之换现根；prd/design/research 不在改写面。
- **不动的协议名**：`TRELLIS_DEVELOPER` / `TRELLIS_CONTEXT_ID` 环境变量、
  `<!-- trellis-hook-injected -->` 哨兵、`internal/trellis` 包名。

### `--dry-run` / `--yes` / `--restore` {#import-dry-run-yes-restore}

- `--dry-run`：只报告将搬迁的树与将改写的条目，不落盘（旧项目路径不建备份、不搬迁）。
- `--yes` / `-y`：跳过确认，语义不变。
- `import --restore`：回拷备份（含 `.trellis` 整树）、移除 `.specrune` 补缺产物与搬迁
  产物（内部状态目录、缺失时新建的 `.developer` / `.gitattributes`、装配清单）。

### 幂等 {#import-idempotence}

已是 `.specrune` 且无 `.trellis` → 只跑既有补缺行为，不搬迁。

---

## 撤除已废弃的 journal `merge=union` 规则（2026-10-09 追加） {#legacy-merge-union-removed}

journal 已由 req:sessions-memory#journal-to-session-conversion 一次性迁移为逐会话记录、运行期不再追加写入（req:sessions-memory#read-side-single-generation），
`.specrune/workspace/*/journal-*.md` 不再产生，该 `merge=union` 规则失去对象。
**本工具不再向 `.gitattributes` 分发任何规则**：

- `init`（fresh）：本就不写（req:sessions-memory#record-init-migration）。
- `import`（旧根与新根两条路径）与 `update`：把根 `.gitattributes` 里已废弃的
  journal `merge=union` 规则**连同本工具曾整块追加的注释一起撤除**
  （`RemoveJournalMergeRule`）；文件被清空到只剩空白时删除该文件。幂等，
  无文件 / 无规则时空转。
- 迁移（`RewriteLegacyRules`）在改写根 `.gitattributes` 的 `.trellis` 引用之外，
  一并撤除该规则。

**取代 req:sessions-memory#record-init-migration** 中「`import`/`update` 对既有上游仓库仍可补 `.gitattributes` 归并规则」
一条——journal 已不再写入，无需任何 union 合并。用户自己写的其它 `.gitattributes`
规则不受影响（只删 journal 规则行及其紧邻注释）。

---
