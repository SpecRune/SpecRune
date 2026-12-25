# 工程约束与迁移

## 上游缺陷的正面修复清单 {#upstream-defect-fixes}

上游已知缺陷的正面修复：取消身份推断、绑定必须显式；任务创建冲突检测报错；会话绑定按 worktree 隔离；无 Python 依赖的静态交叉编译；注入字节稳定与快照；零条目清单门控；派发接口归宿主、角色与技能名写进 agent 定义；终态判定归宿主工具且派发指引要求如实转述失败；工具集由 agent 定义按角色声明；归档时回写规范摘要；全中文优先。逐项对照与链接见任务归档。

验证：人工审阅（清单为历史对照；对应行为由各专题规格的测试覆盖）。

---

## 风险与未决项 {#risk-and-open-items}

已知风险与应对：直接依赖收敛为三个（压缩、`x/sys`、`x/text`），其余 stdlib，SQLite 引擎移到内嵌 Node 脚本（req:engineering#dependency-selection）；二进制体积量级约 11MB、不引入压缩或裁剪；上游格式演化用「读兼容 + 写扩展命名空间」；宿主扩展 API 未定版则只依赖最小接口并对全部方法做可选探测；前缀缓存约束用注入快照回归；单人维护税靠单平台不做生态；Windows 路径大小写统一规范化（req:architecture#bridge-no-cache）；长跑无界增长靠快照保留 50 份与内存缓存上限（req:architecture#bridge-no-cache）。

验证：人工审阅（风险登记；具体约束由所引用的规格测试覆盖）。

---

## Go 工程约束与依赖选型 {#go-engineering-constraints}

### 版本与工具链 {#version-toolchain}

- Go 模块在 `core/` 下（`core/go.mod`），`go` 与 `toolchain` 连补丁版一起钉死（`go fix` 门禁要求，见 req:guides/quality-guidelines#go-fix）；依赖版本由 `go.sum` 锁定，日常构建 `-mod=readonly`。
- 交叉编译 `CGO_ENABLED=0`，发布矩阵为 `{windows,linux,darwin}/{amd64,arm64}` 六个目标；语言与 stdlib 走 Go 1 兼容性承诺。

验证：go test ./internal/specrune（`TestOnlyOneGoModule`）。

### 依赖选型 {#dependency-selection}

原则：**stdlib 能覆盖的一律用 stdlib；stdlib 明显缺失且社区有稳定实现的，直接用成熟库**。关键取舍：stdio 分帧自写（`hook-serve` 桥在用，req:architecture#injection-bridge-process-shape）；命令行参数手写解析器（`flag` 遇到第一个位置参数即停，见 req:core/cli-command-surface#parse-args）；frontmatter YAML 自写子集解析器（只用到注释、标量、缩进嵌套、序列、引号、布尔整数）；跨平台会话读取用内嵌 Node 桥接 `node:sqlite`（保住静态交叉编译与体积，代价是 SQLite 三宿主需 PATH 上的 Node 22.13+，缺失告警并跳过，JSONL 宿主不依赖 Node，见 req:core/sqlite-reader#bridge-contract）；终端样式与交互组件自写（固定 16 色、编号逐行问答，理由见 req:cli-contract#cli-interaction-style）；终端判定用 `x/sys`（唯一入口 `core/internal/ui`，req:core/ui-guidelines#scope-and-boundaries）；JS 语义兼容用 `x/text`；压缩库供读 zstd 会话。第三方 TUI 库已整体退出。

验证：go test ./internal/specrune（依赖与导入面约束断言）。

### 已退役：套接字传输、用户级运行时目录与守护进程形态 {#transport-af-unix-retired} {#runtime-directory-retired}

三平台统一 AF_UNIX 的传输层、用户级运行时目录与守护进程一并删除。现行形态见 req:architecture#injection-bridge-percall、req:architecture#injection-bridge-process-shape 与 req:core/storage-guidelines#atomic-write。slug 保留给既有引用方。

验证：人工审阅（退役记录）。

### Windows 与 Go 的实现要点 {#windows-go-implementation}

- 任何平台能力分支的通用做法是启动时探测 + 可操作报错。
- 子代理启动、进程树取消与超时归宿主派发工具（req:subagent-dispatch#subagent-dispatch），SpecRune 不派生、不探路；`hook-serve` 子进程由宿主 stdio 管道管生命周期，宿主退出即退出。
- Windows 路径大小写：缓存键与会话文件路径比较必须统一规范化（req:architecture#bridge-no-cache）。
- 原子创建互斥用 `O_CREATE|O_EXCL` 三平台一致。
- Windows 文件锁的字节范围锁落在文件正文之外（`core/internal/fslock/lock_windows.go`）：持锁期间排障者照常能读锁文件，代价是依赖锁文件长不到 2 GiB；三把锁共用这份实现（契约见 req:upgrade-contract#auto-update-actions 与 req:core/storage-guidelines#ablation-lock）；描述符不用 `f.Fd()` 取的理由同 req:core/ui-guidelines#scope-and-boundaries。
- 本地 IPC 的残留负担（Unix 套接字崩溃留文件）随 stdio 管道消失。

验证：go test ./internal/fslock ./internal/specrune（锁与平台分支断言）。

### M0 前置验证：两条仍被引用的教训 {#m0-prevalidation}

- 超时语义可靠：Go 的 deadline 真取消 I/O——这是 req:injection-chain#injection-pipeline-hard-constraints「超时必须真正取消、不得靠 context 竞速」的实测地基，载体由 `net.Conn` 换成 stdio 管道的 `*os.File`（req:architecture#bridge-degradation-contract）。
- 按路径寻址的本地资源必须预置长度断言（`bind: invalid argument` 看不出是长度问题）。

验证：人工审阅（实测教训记录）。

---

## 元数据根目录：旧根 → 新根 {#metadata-root-rename}

### 契约 {#metadata-rename-contract}

- **元数据根**：旧根 `.trellis/` → `.specrune/`，其下全部子路径（`spec/`、`tasks/`、`sessions/`、`workspace/`、`.runtime/`）随之。
- **内部状态子目录**：原旧根内的旧内部状态目录改名 `.specrune/.state/`，避免双 `.specrune` 撞车；该目录 gitignored、用户不可见。
- **兼容姿态**：硬切。运行期只认 `.specrune/`；旧根仅在 `import` 一次性识别并迁移，迁完后只存于全量备份。

影响面：Go 常量与路径字面量、测试夹具、平台模板、`.gitignore` / `.gitattributes` 生成规则、规格树路径引用同步改写。

验证：go test ./internal/specrune ./internal/cli（旧根识别与路径常量断言）。

---

## `import` 升级为统一迁移入口 {#import-unified-migration}

### 定位与分流 {#import-positioning-routing}

`import` 是既有仓库接入 SpecRune 的统一迁移入口：识别旧根，备份后结构化搬迁到 `.specrune/`，并随迁修正规则、装配与运行时指针。分流：旧项目（存在旧根 `workflow.md`）→ 结构化搬迁；新项目（存在 `.specrune/workflow.md`）→ 幂等补缺路径；两者皆无 → 「不是上游项目」诊断。

验证：go test ./internal/cli（import 分流三分支断言）。

### 结构化搬迁 {#import-structured-migration}

- **先全量备份**：备份目录落在旧根内，随搬迁成为 `.specrune/.backup-import-<ts>`。
- **目录搬迁**：git 仓库优先 `git mv <旧根> .specrune`，失败或非 git 用 `os.Rename`；目标已存在则按 req:engineering#import-existing-merge 合并，不做整目录覆盖。
- **内部状态子目录**：旧根内部状态目录 → `.specrune/.state/`。

验证：go test ./internal/cli ./internal/specrune（备份、搬迁与合并断言）。

### 已存在 `.specrune` 时的合并策略 {#import-existing-merge}

逐顶层条目搬迁，目标已存在的**不覆盖**（记为冲突并报告，原件只存于备份）；两侧都是目录时递归合并；相同内容按已存在处理；合并后清空旧根。

验证：go test ./internal/cli（合并冲突与递归合并断言）。

### 随迁修正 {#import-migration-fixes}

- `.gitignore` / `.gitattributes`：根文件内的旧根规则改写为 `.specrune/...`；内部 `.gitignore` 的旧内部目录规则改写为 `.state/`。
- host 侧平台装配不再重写：平台适配整体在 `plugins/`，`import` 只按宿主目录是否存在补共享技能根（req:engineering#import-assemble-presence-gated）；项目内旧平台文件由各插件清理指引处理。
- 运行时状态指针：`.specrune/.runtime/` 下的会话 JSON 与 `.current-task` 内的旧根前缀改写。
- 任务清单：`tasks/**/*.jsonl`（含归档）内旧根 token 整体替换（注入按清单找 spec，旧前缀 = 子代理零上下文且静默）；prd/design/research 不在改写面。
- 上游遗留名保留在识别面；本工具协议与内部命名已全部 specrune、无兼容层：环境变量与注入哨兵只认新名，不做旧名回退。这些字面量集中在一处，只在 import 识别/迁移/清理链路引用。

验证：go test ./internal/cli ./internal/specrune（规则改写、指针改写与清单 token 替换断言）。

### `--dry-run` / `--yes` / `--restore` {#import-dry-run-yes-restore}

`--dry-run` 只报告将搬迁的树与将改写的条目，不落盘；`--yes` / `-y` 跳过确认；`import --restore` 回拷备份（含旧根整树）、移除 `.specrune` 补缺产物与搬迁产物（内部状态目录、缺失时新建的 `.developer` / `.gitattributes`、装配清单）。

验证：go test ./internal/cli（dry-run 不落盘与 restore 回拷断言）。

### 幂等 {#import-idempotence}

已是 `.specrune` 且无旧根 → 只跑既有补缺行为，不搬迁。

验证：go test ./internal/cli（重复 import 幂等断言）。

---

## `import` 装配面改为存在才装 {#import-assemble-presence-gated}

`import` 是接管既有装配，不是平台分发渠道：恒定装配会在没用过某平台的项目上凭空造出目录。

**契约**：平台面（agents / commands / settings / hooks / extension）一律不写——旧项目里的项目级平台文件按弃用窗口结束处理，由各插件清理指引手工清理；`.agents/` 共享技能根走存在性门控；存在性判断时点在 legacy 清理之后（清理只删上游前缀痕迹不删平台目录本身）；跳过不报错不询问，头部探测报告只列已存在的目录；装配清单照实记录实际写入面，`import --restore` 语义不变（清单驱动）；init / update 同样不装平台，只建/更新核心。

验证：go test ./internal/cli（`TestImportAssemblePresenceGated`）。

---

## 不再分发 journal `merge=union` 规则 {#legacy-merge-union-removed}

journal 已由 req:sessions-memory#journal-to-session-conversion 一次性迁移为逐会话记录、运行期不再追加写入（req:sessions-memory#read-side-single-generation），该 `merge=union` 规则失去对象。**本工具不再向 `.gitattributes` 分发任何规则**：`init`（fresh）本就不写；`import`（两条路径）与 `update` 把根 `.gitattributes` 里已废弃的 journal 规则连同本工具曾整块追加的注释一起撤除，文件被清空到只剩空白时删除该文件；幂等，无文件或无规则时空转；迁移改写旧根引用之外一并撤除该规则。用户自己写的其它规则不受影响。

验证：go test ./internal/specrune（`TestRemoveJournalMergeRule`）。
