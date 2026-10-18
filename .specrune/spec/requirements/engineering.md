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
| 依赖面收敛 | 直接依赖 6 个（`charm.land/bubbletea/v2` / `huh/v2` / `lipgloss/v2` / `golang.org/x/sys` / `golang.org/x/text` / `modernc.org/sqlite`），YAML 用自写子集解析器，其余全部 stdlib | SQLite 由 mem 历史会话检索（req:scope#what-is-in-scope）引入，是依赖树与二进制体积的最大单项；逐个核过维护状态与许可，见 req:engineering#dependency-selection |
| 二进制体积 | 静态单文件约 5–12MB | 自用场景不构成问题；不为此引入压缩或裁剪 |
| 上游格式演化 | 0.7.x 仍在 beta，格式可能变动 | 读兼容 + 写扩展命名空间 |
| Pi 扩展 API 未定版 | `@earendil-works` 与 `@mariozechner` 两套包名并存 | 扩展只依赖最小 `PiApi` 接口并对全部方法做可选探测（`piplatform/extension.ts`），接真实 Pi 包时按文档核对字段 |
| 前缀缓存约束 | 字节稳定性要求需实测验证 | 用注入快照做回归验证 |
| 单人维护税 | 上游正是被这个拖垮的 | 单平台、不做生态，即是对策 |
| Windows 仓库路径大小写 | 路径大小写不敏感；子进程缓存按仓库根分桶，`C:\Repo` 与 `c:\repo` 若不折叠会各占一份缓存 | 路径比较统一做 `filepath.Abs` / `Clean` + 大小写折叠（`jscompat` 的 JS 语义，req:engineering#dependency-selection）；缓存键与会话文件路径一并规范化（req:architecture#bridge-no-cache、req:injection-chain#task-state-machine-binding） |
| 长跑后无界增长 | 快照与内存缓存随运行时长累积 | 单仓库快照保留 50 份；内存缓存设上限（桥内会话上下文缓存 256 条，req:architecture#bridge-no-cache） |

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
| JSON 编解码 | `encoding/json` | stdlib。CLI 的 `--json` 输出与快照存储在用 |
| **stdio 分帧** | **自写 Content-Length 分帧（`ipc/frame.go`，约 80 行）** | stdlib。**必须保留**——`hook-serve` 桥在用（req:architecture#injection-bridge-process-shape），载体是 stdio 管道 + `os.File` |
| HTTP 客户端 | `net/http` | stdlib——`upgrade` 的 GitHub Release 下载在用（req:cli-commands#upgrade-command） |
| 并发与同步 | goroutine + `sync` + `context` | stdlib |
| 子进程（宿主拉起 `hook-serve`） | `os/exec` | stdlib。宿主每次调用现开一个子进程（req:architecture#bridge-no-cache）；子代理运输层是 pi-subagents 进程内派发，不经 `os/exec` |
| 交叉编译与分发 | `go build` | stdlib |
| 命令行参数解析 | 手写子命令分发与参数解析（`internal/cli/cli.go`，未用 `flag` 包） | 实际采用。`flag` 在第一个位置参数后停止解析选项，不满足「子命令 + 位置参数 + 任意位置长选项」的组合（`task create <title> --slug x` 会直接失败）；支持布尔短选项聚合与可重复选项 |
| **frontmatter YAML** | 自写 YAML 子集解析器（`internal/trellis/yaml.go`，约 340 行） | **实际采用（v0.1.1 校准）**。config.yaml 与 frontmatter 只用到注释、`key: value` 标量、缩进嵌套、块/内联序列、单双引号字符串、布尔整数；不支持的形态（多行标量、锚点别名、标签）**明确报错**而非静默出错。原定 `goccy/go-yaml` 未引入——备选 `gopkg.in/yaml.v3` 的低维护判断仍然成立 |
| **跨平台会话读取（mem）** | **`modernc.org/sqlite` v1.37.0**（纯 Go SQLite 驱动） | **采纳（v0.1.1，随 req:scope#what-is-in-scope 转正）**。无 CGO，`CGO_ENABLED=0` 静态交叉编译矩阵不受影响；代价是依赖树扩大（8 个 indirect）与二进制体积上升，自用场景可接受 |
| **终端样式（CLI 交互样式体系）** | **`charm.land/lipgloss/v2`** | **采纳（随 req:cli-contract#cli-interaction-style 转正，2026-09-27）**。颜色降级链（TrueColor→256→16→无色）、终端 profile 探测、NO_COLOR 支持是最难手写对的兼容性长尾；v2 支持独立使用（`lipgloss.Println/Sprint`），不引入 Bubble Tea 运行时；MIT。仅用于人类可读输出，`--json` 与非 TTY 路径禁用（req:cli-contract#cli-interaction-style）。代价（实测）：直接依赖 +1，但 indirect 依赖树 +约 18（ultraviolet / colorprofile / x·ansi / termios / uniseg …）——与原估「+3–6」有出入，已按实测记录 |
| **交互组件（prompt）** | **`charm.land/huh/v2`** | **采纳（随 req:cli-contract#cli-style-contract 修订，2026-09-27）**。Bubble Tea 生态的表单库，直接提供 `MultiSelect` / `Select` 与可访问模式；自研输入循环的手感明显更差（用户实测反馈）。其底层 `bubbletea v2` / `bubbles v2` 随之引入——而 bubbletea 的传递依赖（colorprofile / ultraviolet / x-ansi / cancelreader）**已由 lipgloss v2 带入**，所以边际新增集中在 huh 自身（bubbles、catppuccia、x/xpty、hashstructure 等）。仅用于交互式问答，不用于输出（req:cli-contract#cli-style-contract） |
| **JS 语义兼容** | **`golang.org/x/text` v0.41.0** | **采纳（v0.1.1）**。服务 req:architecture#components 的 `jscompat` 层：与 JS 逐位等价的大小写折叠、编码转换，保证与上游互相认得对方写下的磁盘格式。缓存键按仓库根分桶，Windows 上大小写不折叠会各占一份缓存（req:engineering#risk-and-open-items） |

**直接依赖共 6 个**（`charm.land/bubbletea/v2` / `huh/v2` / `lipgloss/v2` / `golang.org/x/sys` / `golang.org/x/text` / `modernc.org/sqlite`），YAML 为自写子集解析器，其余全部 stdlib。bubbletea / lipgloss / huh 随 req:cli-contract#cli-interaction-style 体系引入；`x/sys` 供平台差异收敛点（进程存活探测等）使用。各自维护状态与许可已核对，无 copyleft 传染风险。

### 运行时目录（已废弃，2026-09-27） {#runtime-directory-retired}
### Windows 与 Go 的实现要点 {#windows-go-implementation}

| 事项 | 说明 |
|---|---|
| 教训：启动时探测 + 可操作报错 | 「启动时探测 + 可操作报错，不静默降级」是做任何平台能力分支时的通用做法（原载体 `platform.AFUnixSupported()` 探针随守护进程删除） |
| 子代理启动方式 | **不再由守护进程拉起子进程**（v0.1.1 裁决）：子代理是 pi 主进程内的子会话（pi-subagents），`.cmd` shim、`CREATE_NO_WINDOW`、窗口隐藏等 Windows 专有补丁随 `os/exec` 运输层一并删除。**继续有效** |
| 进程树取消 | 子代理取消走进程内 `abort(id)`（req:injection-chain#subagent-dispatch），无孙进程问题。**注**：注入链的 `hook-serve` 子进程由宿主持有的 stdio 管道管生命周期，宿主退出即随之退出（req:architecture#injection-bridge-process-shape） |
| 静态二进制 | `CGO_ENABLED=0` 出完全静态单文件；代价是体积约 5–12MB。自用场景不构成问题 |
| Windows 路径大小写 | 大小写不敏感；**缓存键与会话文件路径**比较必须统一规范化（req:architecture#bridge-no-cache），否则 `C:\Repo` 与 `c:\repo` 会各占一份缓存 |
| 留档：原子创建互斥 | `os.O_CREATE\|os.O_EXCL` 是三平台一致的原子创建手法，若将来需要任何互斥仍可直接用（原载体 `platform/lock.go` 随守护进程删除） |
| 留档教训：本地 IPC 的残留负担 | Unix 下进程崩溃会留下套接字文件，清理只能靠「取锁 → 确认无进程响应 → 删除 → 重绑」兜底；stdio 管道没有「残留文件」这个形态，是无残留排查项的净简化 |

### M0 前置验证：已实测通过（2026-09-23） {#m0-prevalidation}

一次性探测（AF_UNIX 往返、deadline 行为）随守护进程退役失效，留下两条仍被引用的教训：

- **超时语义可靠**：Go 的 deadline 真取消 I/O（「超时」可与「对端已关闭」区分）——这是 req:injection-chain#injection-pipeline-hard-constraints「超时必须真正取消、不得靠 `context` 竞速」的实测地基，载体已由 `net.Conn` 换成 stdio 管道的 `*os.File`（req:architecture#bridge-degradation-contract）。
- **按路径寻址的本地资源必须预置长度断言**：`bind: invalid argument` 完全看不出是长度问题（165 字节路径）——别等 errno 说话。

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

## `import` 装配面改为存在才装（2026-10-18 追加） {#import-assemble-presence-gated}

### 背景与裁决 {#import-assemble-presence-gated-background}

`importAssemble` 原本 claude 恒装（「壳的主宿主」）、pi/opencode 按「老装配过才装」等位替换。
恒装会在没用过 Claude Code 的项目上凭空造出 `.claude/` 与 `.agents/`。裁决（2026-10-18）：
装配面一律**存在才装**——import 是接管既有装配，不是平台分发渠道，不给没用过的项目引入
新平台目录。

### 契约 {#import-assemble-presence-gated-contract}

- claude 面（agents / commands / skills 副本 / settings 键级合并）：项目根已有 `.claude/` 才装配。
- pi / opencode：维持既有 `isDir` 门控不变。
- `.agents/` 共享技能根：`.pi/`、`.opencode/` 任一存在才装（消费方只有这两个：Pi 直读、
  OpenCode v2 作兼容源）；claude 不消费共享根——Claude Code 不扫 `.agents/skills/`，
  其技能副本在 `.claude/skills/`，只有 `.claude/` 时不得造共享根。
- 存在性判断时点在 legacy 清理之后：`LegacyTrellisCleanup` 只删 trellis-\* 痕迹不删平台目录
  本身，上游装过 claude 的项目清理后 `.claude/` 仍在，照常等位替换为 SpecRune 面。
- 跳过不报错不询问：未存在的平台面静默不装（与 pi/opencode 既有行为一致）；头部探测报告
  只列已存在的目录（`importKnownPlatforms` 名单不变）。
- 装配清单照实记录实际写入面；`import --restore` 语义不变（清单驱动）。
- init / update 的平台装配不在本契约内：init 勾选框 DefaultOn 语义不变。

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
