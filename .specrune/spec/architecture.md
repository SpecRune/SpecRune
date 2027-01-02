# 系统架构

## 系统架构 {#architecture}

### 组件 {#components}

- `plugins/`：四个宿主插件包（opencode / pi / dsh / codex）——运行时 glue、安装/卸载脚本、agent 定义、DSH 自带技能；CLI 不再内嵌平台资产。
- `core/`：Go module 根（module 收敛在 `core/` 下，`go build ./...` 与 `go vet ./...` 只扫 Go 代码，工具链递归边界清晰）。`core/cmd/specrune/` 是唯一可执行文件；命令全集以分发 switch 与 `core/internal/cli/help_test.go` 的 `rootCommands` 为准，本节不抄名单（req:cli-contract#root-help-contract）。`core/internal/ipc/` 是 LSP 式 Content-Length 分帧（stdio 桥与 cli 共用，`hook-serve` 的传输底座）；`core/internal/disk/` 是路径常量/原子 IO/锁文件/平台与子进程探测底座，`core/internal/config/` 是配置读写与任务钩子，`core/internal/spec/` 是活规格解析/引用校验/断言引擎；`core/internal/task/` 是任务状态机、任务文档、清单/依赖图/拆解/改名核心（只依赖 `config`/`disk`）；`core/internal/workflow/` 是 workflow 模板/绑定/回执/进度/账本/完整性/审核/同步（只依赖 `config`/`disk`/`fslock`/`task`）；`core/internal/session/` 是会话身份与活跃任务、会话记录、上下文编译、时间线、研究导航、注入快照、派发底单（依赖 `workflow` 与底座，`workflow` 不反向依赖它）；`core/internal/install/` 是技能/嵌入资产安装（技能正文由 `install/assets` 内嵌，经 `skills` 安装到全局或项目技能根）、清单剪枝、迁移与自动升级（依赖 `config`/`disk`/`workflow`）；`core/internal/project/` 是 init 脚手架、旧根迁移、导入备份、消融事务与 monorepo 探测（依赖 `install` 与底座，两包间方向只有 `project → install`）；`core/internal/doctor/` 是体检与提示面统计（依赖 `install`/`session`/`task`/`workflow`）；`core/internal/cli/` 是各子命令与任务/会话生命周期的跨上下文编排装配（不碰全局状态）；`core/internal/mem/` 跨平台历史会话检索（各宿主 JSONL / SQLite 的读取、清洗、下钻与关键词检索）；`core/internal/tracker/` 外部任务追踪平台客户端（纯 HTTP，不反向依赖 cli，req:external-tracker#tracker-command-surface）；`core/internal/jscompat/` 与 JS 运行时逐位等价的原语。
- `bin/`：构建产物（gitignore 掉）。
- 运行时数据只有一层：`.specrune/.state/`（自有命名空间，与上游数据隔离，req:architecture#data-contract）；不存在用户级全局状态，故没有运行时目录定位问题（req:architecture#injection-bridge-process-shape）。

验证：go test ./internal/cli ./internal/archtest（`TestOnlyOneGoModule`、`TestDispatchCoversEveryRootCommand`）。

### 已退役：守护进程形态、通信协议与生命周期（2026-09-27） {#daemon-process-retired} {#daemon-rpc-retired} {#daemon-lifecycle-retired}

进程模型、通信协议（AF_UNIX + JSON-RPC 方法表）与生命周期/安全三节随守护进程一并删除，现行形态见 req:architecture#injection-bridge-percall 与 req:engineering#transport-af-unix-retired。slug 保留给既有引用方。

验证：人工审阅（退役记录）。

## 数据契约 {#data-contract}

采用**读兼容上游格式 + 写自有扩展命名空间**策略：能读 `.specrune/spec/`、`tasks/`、`workspace/`、`config.yaml`、`workflow.md`、任务清单 jsonl，以及各宿主本地会话记录（mem 专用，只读）；自写内容统一写入 `.specrune/.state/` 并版本化，不覆盖上游字段，只有这一层；目的是既能直接迁移现有项目，又不被上游格式演化绑定；`.specrune/.state/` 可整目录删除并自动重建，不影响规范与任务数据。

验证：go test ./internal/cli（数据根与状态目录断言）。

---

## 注入链终态：per-call stdio 子进程桥 {#injection-bridge-percall}

本节是守护进程退役的终态契约，各退役墓碑与旧文档的结论全部指向本节。

### 注入链与进程形态 {#injection-bridge-process-shape}

- **每次调用 = 一个 `specrune hook-serve` 子进程，用完即毁**：宿主（Pi 扩展 / OpenCode 插件）每次请求 spawn 一个子进程，经 stdin/stdout 帧管道发一帧、读一帧，随即终止；不做逐轮复用（复用原本只为省重复构建，而实测证明那个节省从不发生，req:architecture#bridge-no-cache）。
- **注入桥父子同生共死，不做 detached**：桥绑宿主生命周期，宿主退出即退出，递归拉起事故整类成因在结构上消失。唯一例外是自动升级子进程（detached 并自带 `SPECRUNE_AUTO_UPDATE=0` 递归闸门，req:upgrade-contract#auto-update-contract）。
- **无常驻进程、无监听端口、无鉴权面**：桥只与父进程通信，套接字路径长度、用户级目录、访问令牌、peer credentials 四类问题一并消失。
- **分帧沿用 LSP 式 `Content-Length`**：单次注入块可达数十 KB 且含 markdown 代码块，换行分帧不安全；协议不改，载体为 stdio 管道。
- **两个宿主共用同一座桥**（Node 与 Bun 的 stdio 行为一致）；二进制定位为 PATH 查找 `specrune`，`SPECRUNE_BIN` 可覆盖（req:cli-contract#env-contract-table）。
- **`context.compile` 不走桥**：非逐轮，仍走 CLI 进程内实现（req:subagent-dispatch#subagent-dispatch）。

验证：go test ./internal/cli（`TestHookServeRoundTrip`）；node --test plugins/pi/test/package.test.mjs plugins/opencode/test/package.test.mjs。

### 预算分档在桥这一侧统一 {#bridge-budget-tiers}

分档数字沿用 req:injection-chain#budget-tier-contract：`session.context` 800ms，其余方法 200ms。变的是生效点：档位表只存在于 Go 侧；TS 侧不再自带 deadline 常数，只保留「等不到响应就降级」的超时兜底（此前 Pi 的 `session.context` 对所有方法用单一 200ms 常数而每轮静默超时，现两宿主同吃 800ms 档）。

超时形态随进程形态改写：**不设任何读 deadline**；取消落在两处——桥侧按方法查表判定耗时，超预算即结束服务（进程退出才是真取消，不做 context 竞速假装取消）；宿主侧兜底到期即杀子进程。桥只给写一帧响应设尽力而为的 deadline（不支持 deadline 的管道句柄静默跳过，正确性不依赖它）。**超预算回专用退出码 3**：宿主见码 3 判本轮 `reason="budget"`——不告警、不计熔断、不杀树（req:core/ipc-protocol#frame-loop）；否则正常降级会被计入熔断、规范注入白掉 30 秒。失败原因必须落到宿主日志且直写 stderr 不走异步队列（超预算那次进程立刻退出，异步行来不及落盘）。per-call 没有可重起的实例，下一轮自然是新进程；不在坏流上继续读。

验证：go test ./internal/cli（budget 退出码 3 与 hook-serve 分档断言）。

### 无缓存：每次调用现开进程 {#bridge-no-cache}

每次调用现开进程，进程内无缓存、无 TTL、无哨兵失效——没有状态就没有陈旧。每次付一次完整成本（约 360ms），这是诚实的价码；缓存 TTL 1s 而轮次间隔秒到分钟，常驻缓存永不可能命中（推翻常驻的实测见会话记录）。

这是「长命进程里的状态需要保持新鲜」整类 bug 的根因修复：常驻版的读 deadline 杀死桥、哨兵失效空操作、漏掉的写路径三条同族缺陷，新进程没有状态就不需要新鲜。

关键取值：`session.context` 全仓只有 1 个调用点（插件的逐轮注入，`mode=split` 一次拿两段），每轮一次；`workflow.state` 走纯读盘路径，不进缓存；TS 侧微缓存是失败降级路径，必须保留（req:architecture#bridge-degradation-contract），上限两侧各自写、不跨进程共享。

验证：go test ./internal/cli（`TestHookServeCallsAreIndependent`、`TestHookServeNewProcessAfterChildKilled`）。

### 无常驻状态：N 个宿主彼此独立 {#bridge-no-resident-state}

没有任何跨调用的进程内状态需要持有，N 个宿主完全独立。不做的事：不引入跨窗口共享状态（那等于把刚删掉的全局单例换个名字请回来）。

验证：go test ./internal/cli（`TestPiExtensionHasNoResidentBridgeState`）。

### 降级契约 {#bridge-degradation-contract}

- 子进程不可用 → 静默降级到 TS 微缓存（有限条 LRU），无微缓存则跳过本轮注入。**绝不阻塞 Agent 的推理循环**——per-call 下每次调用都是一次 spawn，这条降级路径承担全部容错责任。
- **连续 3 次 spawn 失败 → 冷却 30s**，冷却期内不再重试并显式告警，不静默失败。per-call 下二进制缺失会让每轮都失败，熔断是唯一止血手段。
- **「失败」判定口径完整**：spawn 抛错、挂住不回（超时）、退出而一帧未给、响应流解帧失败，四类都计熔断（旧实现漏了「退出而一帧未给」，计数永远停在零）；唯一不计的是退出码 3（按预算主动放弃）。
- 降级也要留日志（req:guides/logging-guidelines）：微缓存回退、跳过注入、熔断进入冷却都是静默失败，不记无法归因。
- 子进程死了就是那一次调用失败，不存在「重起」，不在坏流上恢复；看板侧随控制台删除，不进本节契约。

验证：go test ./internal/cli（降级口径文本断言：`MAX_SPAWN_FAILURES` / `RETRY_COOLDOWN_MS`）；node --test plugins/pi/test/package.test.mjs。

### 非目标 {#bridge-non-goals}

不改各上下文包的领域逻辑（req:injection-runtime#per-round-session-snapshot 的会话快照属其后授权的新增领域逻辑，不在非目标之列）；不改 Pi 扩展的注入语义；不改子代理派发链路（req:subagents#subagent-host-dispatch）；不优化 `BuildSessionContext` 本身的耗时（降级契约已兜住）；不动 OpenCode 上游插件 API；不引入跨窗口共享状态。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#bridge-guard-mechanism}

- 往返测试以 `TestHookServeRoundTrip` 为唯一真跑往返的用例（文本断言换 transport 一条都不会红）；进程内缓存代码与其测试整体删除是删除的正确性证据，不是测试缺口。
- per-call 专属用例：连续两次调用各自拿到正确且独立的结果（`TestHookServeCallsAreIndependent`）；两次调用之间杀掉子进程，下一次照常工作（`TestHookServeNewProcessAfterChildKilled`）；熔断与微缓存降级仅有文本断言，无行为级用例——TS 无运行时留下的已知缺口，由 e2e 兜底，不得当作已验证项。
- 文本断言方向反转：TS 侧不得再出现预算常数或常驻复用结构（`TestPiExtensionHasNoBudgetConstant` / `TestPiExtensionHasNoResidentBridgeState`，`core/internal/cli/pi_extension_bridge_test.go`）。
- 端到端：调试开关下 `opencode run` 必须出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行；降级路径下注入链完整工作、Agent 不阻塞。
- 连续两轮注入时 volatile 段的 GIT STATUS 必然最新——每个进程全新，没有可陈旧的状态。

验证：go test ./internal/cli（`TestHookServeRoundTrip`、`TestHookServeCallsAreIndependent`、`TestHookServeNewProcessAfterChildKilled`、`TestPiExtensionHasNoBudgetConstant`）。

---

## 落盘键的大小写映射：任务目录 slug 与平台/会话键 {#disk-key-case-mapping}

### 背景 {#disk-key-background}

完整映射差异的调查留在任务/会话；当前适用路径与映射规则见契约。

验证：人工审阅（背景指针）。

### 实测的分叉面 {#disk-key-case-forks}

历史对照样本仅用于解释为何必须使用完整映射；可执行规则与测试见契约和守护。

验证：人工审阅（历史对照）。

### 契约 {#disk-key-contract}

- **落盘键的大小写映射一律用 `jscompat.LowerCase`**（完整映射 + ASCII 快路径），禁止直接用 `strings.ToLower`（U+0130 分叉，判据不是「值域看起来像 ASCII」，而是「这个值从哪来、下游流到哪」——`platform.go` 紧挨全 ASCII 探测表恰是最易误判处）。
- 不是 `cases.Lower` 直调：开发者名 slug 的既有写法不作范本，新代码走 `jscompat`。
- 开发者名 slug 与已删除的标题推导 slug 的其余规则不必相同；统一的只有大小写映射这一项（它决定读不读得懂上游写下的键）。
- `--slug` 现在必填，`CreateTask` 不再推导、标题推导函数已删除（req:task-lifecycle#slug-explicit-contract），本节不再声称有 slug 折叠。
- `SanitizeKey` 掩不住映射差异：不要因为后面还有一层清洗就认为差异被吸收。
- 存量键不迁移（slug 不参与查找；平台/会话键只有被设成含 U+0130 类字符才会分叉，实践中无人如此设置）。
- `platformProjectEnv` 回退路径与优先级不变：`SPECRUNE_PLATFORM` 权威，未设置时走项目目录探测；本节只改映射。

验证：go test ./internal/cli（`TestDetectPlatformFullCaseMapping`、`TestDetectPlatformEnvPrecedence`）。

### 守护机制 {#disk-key-guard}

`TestDetectPlatformFullCaseMapping`（U+0130 → `i_stanbul` + ASCII 快路径）与 `TestDetectPlatformEnvPrecedence` 锁住映射与优先级；标题推导 slug 的测试随函数一起删除（不是改成调开发者名 slug，两件事没有继承关系）；U+03A3 在平台探测上不可观测（被清洗正则换掉），测试不覆盖；变异验证要求 U+0130 子用例能区分完整映射与简单映射，且变异必须连带处理 import（只改调用点会因未使用导入编译不过，那叫编译不过不叫测试变红）；`TestSlugifyDeveloperName` 不回归。

验证：go test ./internal/cli ./internal/project（`TestDetectPlatformFullCaseMapping`、`TestDetectPlatformEnvPrecedence`、`TestSlugifyDeveloperName`）。

### 非目标 {#disk-key-non-goals}

不改 `--slug` 显式传入的路径（用户自己给的名字不做映射）；不改归档目录与日期前缀；不给开发者名 slug 补 ASCII-only 约束；不改 `platformProjectEnv` 表内容与探测顺序、不改 env 优先级；不还原上游 slugify 的实现细节，只对齐可验证的语义差（大小写映射）。

验证：人工审阅（边界声明，不可机械判定）。
