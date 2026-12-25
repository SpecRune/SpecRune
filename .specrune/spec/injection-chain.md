# 注入链与上下文编译

## 核心机制设计 {#injection-core-mechanisms}

### 规范分层与清单注入 {#spec-layering-and-injection}

规范文件位于 `.specrune/spec/**/*.md`，包与层从路径推导，两种布局（单仓库与 monorepo 多一层包，判据见 req:core/disk-format#spec-layout-shapes）。规范选取沿用上游机制、**不做自动匹配**：

- **显式清单优先**：每个任务有 `implement.jsonl` / `check.jsonl` 两份清单（create 时创建为空，规划阶段逐条填充「文件 + 选中原因」），子代理注入按清单逐条物化并受单文件上限与总字节预算裁剪。
- **任务产物**：`prd.md` / `design.md` / `implement.md` 存在即注入，顺序固定（prd → design → implement）。
- **研究代理**：不要求任务目录，先交付精简规范导航再按调查问题读取正文。导航覆盖规范根与嵌套 Markdown，用路径及简短标题定位，无 index.md 时仍可发现；不自动预加载普通规范正文；根目录公共规范在前，主题目录按 req:injection-chain#research-package-priority 排序。
- **研究导航的预算与失败**：正常未预加载正文不记淘汰、不逐文件报警；只有导航本身遗漏或真实读取故障才记诊断并在块内给一条汇总及规范根路径；必需说明无法装入预算时编译失败，不返回看似完整的空块；标题读取与正文读取采用相同路径沙箱，稳定输入产生稳定块。
- **零条目门控**：清单为零条目时 `task start` 报错拒绝，确要留空须显式 `--allow-empty-context`（堵住「大量任务在无规范上下文下运行」主路径）。

规范文件可有 frontmatter（`scope` / `globs` / `tags` / `priority` / `always`），但它只展示、不参与注入选择——缺失时按路径推导兜底，与上游一致（曾规划的自动匹配经核查上游没有，已裁决不做）。

验证：go test ./internal/specrune ./internal/cli（清单物化、产物顺序、研究导航与零条目门控断言）。

### 任务状态机与显式绑定 {#task-state-machine-binding}

task.json 的 `status` 保留任意字符串（读兼容上游与自定义扩展），已知值做语义判断；工作流阶段语义由 `workflow.md` 承载。`done` 已并入 `completed`：写入口四值为 planning / in_progress / completed / canceled，读侧仍认 `done`（req:task-lifecycle#terminal-state-done-merge）；`canceled` 是独立状态（req:task-lifecycle#task-cancel-and-setmeta）。

- **单一绑定源（每会话一份）**：`.specrune/.runtime/sessions/<contextKey>.json` 存当前任务引用，原子写入（崩溃不留半截文件）。
- **绑定必须显式**：切换任务通过 `task start`；禁用「会话目录里只有一个文件，那它就是活跃任务的」single-session fallback。
- **会话身份三通道（按可靠度排序）**：扩展/调用方显式传入 → 环境变量（权威名与经审计的平台原生变量表）→ 30 秒 shell 票据（须「新鲜 + 属本仓库 + 匹配当前子命令」三条件同时成立且唯一命中）。无身份即无活跃任务，绝不推断。CLI 无显式覆盖且原生身份候选冲突时明确报错，不按变量顺序择一或退回票据（req:codex-host#codex-session-injection）。
- **worktree 天然隔离**：会话文件位于各自 worktree 的运行时目录内，多窗口各持独立指针、互不覆盖。

上游多个 issue（跨嵌套继承、fallback 误绑定、静默覆盖、多 worktree 冲突）全部源自「靠会话身份推断 active 任务」；本方案取消 fallback 与一切猜测路径，解析不出就明确返回无活跃任务。

验证：go test ./internal/specrune ./internal/cli（会话身份三通道、冲突报错与 worktree 隔离断言）。

### 注入管线与硬约束 {#injection-pipeline-hard-constraints}

1. **前缀逐字节稳定**：注入 systemPrompt 的内容必须逐字节稳定，否则 provider 的 prefix cache 从 byte 0 失效。稳定内容写进宿主的结构化 prompt 段（宿主按段名 diff 只追补 delta；返回整个 systemPrompt 是重手段，只作宿主无 sections 时的退化），易变状态（git / 任务进度 / 计数 / 时间戳 / 自动升级提示，req:upgrade-contract#auto-update-contract）一律走 append-only 消息，禁止进 systemPrompt。会话上下文据此拆成 stable 与 volatile 两档。
2. **注入幂等**：注入块用哨兵包裹，重复注入可被识别去重并在 compaction 后依然存活；主会话的两条注入同样以哨兵起头。
3. **逐轮现开进程，超时必须真正终止 I/O**：每次调用现开 `specrune hook-serve`，经 stdio 帧管道一次往返后退出（req:architecture#injection-bridge-percall）；超时不得只靠 context + 协程竞速——桥超时后必须结束当前子进程，宿主侧杀掉未响应子进程并降级，不能在坏流上继续读。预算按方法分档——`session.context` 800ms、其余 200ms（req:injection-chain#budget-tier-contract）——因为构建上下文每次要跑 git，用 200ms 会每轮静默丢失稳定段与易变段。
4. **DSH 是第三座桥上宿主**，分档 deadline 与熔断复用同一套桥实现；其坑在易变段：必须注册 text 回调 + 进程内 per-session 缓存（宿主每次请求准入前会重读 provider 文本，静态 text 加 waterfall 覆写会被空串刷掉，面包屑因此到不了模型；`plugins/dsh/test/volatile-context.test.mjs` 锁两种姿势差别）。
5. **不污染用户可见输入**：禁止改写 bash 命令传递上下文标识，改用扩展侧内存键与核心侧会话表。
6. **单实现**：上下文编译只存在于 Go 一处，TS 侧不含业务逻辑。

验证：go test ./internal/specrune ./internal/cli（稳定段不变、幂等哨兵与预算分档断言）；node --test plugins/dsh/test/volatile-context.test.mjs。

### 注入快照（可观测性） {#injection-snapshot}

每次 `context.compile` 成功时落一份快照：注入块全文；实际交付条目清单逐条附「为何被选中」（`kind: "navigation"` 表示仅交付入口，不能解释为已注入正文或代理已阅读）；因字节预算被裁的候选逐条附原因；有意切出的末段附录（条目带起止行/字节/原因，与截断、被裁各自独立可并存）；本次任务与 agent 标识。存储于 `.specrune/.state/snapshots/`，默认保留最近 50 份；`.state/` 默认写入 `.gitignore`。

**记录时机在编译成功处**：`context.compile` 返回的快照 id 由子代理在报告里回指（扩展不再经工具结果透传），让「子代理实际收到的上下文」永远可反查；派发方崩溃或子代理未跑完，快照与原因分析已在磁盘上。

**快照读取**由 `specrune snapshot diff` 与 fork 直读 `.state/` 承担（上游完全缺失：注入过程是黑盒）。除子代理快照外，逐轮注入的稳定段在字节变化时也落一份会话快照（`Kind=session`），与前者共用索引与保留额度——见 req:injection-runtime#per-round-session-snapshot。

验证：go test ./internal/specrune ./internal/cli（快照字段、附录条目与保留额度断言）。

## 子代理派发与角色技能加载 {#subagent-dispatch}

派发归宿主模型工具：扩展不注册模型工具、不自带运输层，只做「解析项目根 + 转发 + 摆结果」。子代理先编译自己的上下文（`context compile` 单行 JSON）再干活交付；终态、超时、取消、并发归宿主。递归闸门的误关代价、失败语义的归属、research 三条触发线与产物形状见 req:subagent-dispatch#subagent-dispatch。

验证：go test ./internal/specrune ./internal/cli（角色技能加载与派发指引断言）。

## 逐轮注入的预算分档与会话上下文缓存 {#injection-budget-tiers}

### 背景 {#budget-tier-background}

预算数字由历史实测校准；现行分档、缓存与守护见下方契约及 `architecture.md`，完整测量记录留在任务/会话。

验证：人工审阅（背景指针）。

### 契约 {#budget-tier-contract}

**预算按方法分档**，依据是「这个方法要付多少钱」：`session.context` 800ms（实测 372ms 串行 / 317ms 并发的 2 倍余量）；其余纯读盘方法 200ms（不跑 git，短到子进程卡死也不拖慢调用）。800ms 仍远小于「推理循环不可阻塞」可接受的量级。

生效点在桥这一侧（req:architecture#bridge-budget-tiers）：档位表只有 Go 侧一份，TS 侧不再自带 deadline 常数、只保留「等不到响应就降级」的兜底（此前 Pi 对所有方法用单一 200ms 常数，`session.context` 从未吃到 800ms 档）。

逐轮桥**不缓存上下文**：每次调用现开子进程并退出，没有 TTL、哨兵失效、缓存上限或跨调用状态；桥不可用时只能按 req:architecture#bridge-degradation-contract 降级到宿主微缓存或跳过注入。

验证：go test ./internal/cli ./internal/specrune（桥侧分档与无缓存断言）。

### 性能账本 {#injection-performance-ledger}

性能观测是进程内诊断数据，不进默认 IPC 响应、stdout、快照格式或预算裁决；结果至少区分 success / fallback / timeout。观测失败不得阻塞或改变注入结果；debug 走 stderr，测试通过进程内 sink 读。p50/p95 用 nearest-rank；空样本返回明确的 empty；统计前复制并排序不改调用方样本。样本有固定上限并淘汰最旧，per-call 进程退出即消失，不形成无界历史。p50/p95 只用于预算校准，**不据单机单次测量自动改 800ms / 200ms**。

验证：go test ./internal/specrune ./internal/cli（性能账本统计与上限断言）。

### 非目标 {#budget-tier-non-goals}

不改 req:injection-chain#injection-pipeline-hard-constraints 的其余内容（超时必须真正取消 I/O）；不给已删除的调用恢复预算；不追求缓存命中率指标；**不优化 `BuildSessionContext` 本身的耗时**——缓存解决的是重复付而不是首次付。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#budget-tier-guard}

- `TestHookServeRoundTrip` 及 per-call 用例覆盖：每次调用独立、子进程退出后下一次调用可用；不再保留已退役的 TTL、哨兵或进程内缓存断言。
- 断言方向反转：预算移到桥侧后 TS 侧不应再存在预算常数，档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）。
- 端到端：调试开关下 `opencode run` 必须出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行，而不只是面包屑。

验证：go test ./internal/cli（`TestHookServeRoundTrip`、`TestPiExtensionHasNoBudgetConstant`）。

---

## 面包屑 `{task}` 槽位的填值契约

> 已拆到 req:breadcrumb-task-placeholder#breadcrumb-task-placeholder。

---

## 主题优先装配（--package / slug 提升） {#research-package-priority}

research 的主题目录导航采用加权轮转：主题优先包每轮各取 1 个、普通包每 2 轮取 1 个；无优先声明时退化为纯轮转。根目录公共规范先于主题组，组内涵盖嵌套 Markdown、index.md 优先，其余按路径稳定排序。权重只影响导航顺序，不要求预加载正文也不排除其它主题。

- **两个主题信号源**：显式声明（`dispatch --package` 与 `context compile --role research --package` 同 flag 同语义）；slug 的分隔段恰为规范包名时自动提升。两源合并去重（保持首次出现序）后生效。
- **优先信号必须落在真实规范包上**：与实际 spec 目录取交集，拼错的包名**告警不静默**——「以为优先了实际没有」比不传更糟；dispatch 打 stderr，compile 进单行 JSON 的 warnings 键。
- **两本账闭环**：dispatch 落底单记有效优先集（无信号时不落字段）；裸 compile 自动采用本任务最近一张带信号底单的有效集并在 warnings 标出来源——显式声明优先、底单不覆盖人的决定；最近底单无信号时不回溯更早的信号（派发语境的「无信号」是显式结论）。
- **装配序**：第 0 轮优先包与普通包各取第 0 个（index.md 入口保底进）；循环上限预先算定——优先包先取尽时奇数轮天然为空，那不是全部取尽，按空轮提前退出会静默截断尾部条目。
- **落账**：dispatch stdout 为单行摘要（含被裁或导航未交付计数），明细在底单 JSON 与快照里；**已交付与未交付必须明确区分**。
- **底单只记编译出的上下文清单**（条目、优先集、被裁候选），不含调用方提示词与后续读取日志；`kind: "navigation"` 与实际导航字节数须从快照同源透传——列出入口不等于交付全文。启动交付看底单，结论依据看报告证据卡，两者不能替代实际读取审计。

验证：go test ./internal/specrune ./internal/cli（`TestInterleaveGroupsPureRoundRobin` 等加权轮转与底单回填断言）。

---

## 实现约定

Go 侧的签名、区块顺序、字节预算表、候选构造与裁剪、快照判定、面包屑渲染分支、必测项与反例：见 [core/injection-chain-impl.md](./core/injection-chain-impl.md)。拆到子目录的文件不参与 path-ref 校验（散文层豁免判据是根目录下的 .md）。
