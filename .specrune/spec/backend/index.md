# Backend 开发规范（Go · `core/`）

> 覆盖 `core/`（Go module `specrune`）的编写与组织约定。跨领域思考清单见
> `../guides/`。本文档描述**现状**，不是愿望清单。
>
> 行为与范围的权威是 `.specrune/spec/requirements/`（代码注释里的 `req:` 前缀标记指它）；
> 工程决策的来龙去脉记在会话记录与任务执行记录里（动机制前先检索，改机制后必须补笔记）。

---

## 文件清单 {#file-inventory}

| 文件 | 覆盖范围 |
|------|----------|
| [directory-structure.md](./directory-structure.md) | module 边界、internal 包职责、平台分支、落盘位置 |
| [storage-guidelines.md](./storage-guidelines.md) | `.specrune/.state` 写命名空间、清单与迁移 |
| [error-handling.md](./error-handling.md) | 错误类型、哨兵错误、降级契约、退出码 |
| [logging-guidelines.md](./logging-guidelines.md) | 输出目标、注入链 `SPECRUNE_PLUGIN_DEBUG` 观测口、降级记录 |
| [ui-guidelines.md](./ui-guidelines.md) | `internal/ui` 样式出口、降级矩阵、符号表、huh 表单契约 |
| [disk-format.md](./disk-format.md) | `.specrune/` 磁盘格式契约：task.json 键集、目录布局、`workflow.md` 占位符、快照结构（fork Rust 直读的锚点） |
| [quality-guidelines.md](./quality-guidelines.md) | 依赖纪律、静态检查（go fix / golangci-lint）、jscompat 铁律、构建入口、CI 与版本来源、分支纪律（禁直推 master、合入走 PR、建 PR 前先收尾 finish-work）、注释约定 |
| [testing-guidelines.md](./testing-guidelines.md) | 测试纪律：渲染锚定、TUI 盲区、跳过纪律、缓存契约、闸门新鲜性 |
| [ipc-protocol.md](./ipc-protocol.md) | `internal/ipc` 帧协议（64 MiB 上限、三种头部错误）、DTO 表、hook-serve 桥的帧循环与预算档位、两侧微缓存数字 |
| [injection-chain.md](./injection-chain.md) | `BuildSessionContext` 三个 mode 与区块顺序、字节预算表、候选裁剪、快照 stable 判定、`[workflow-state:*]` 推导与渲染、workflow 模板两变体与两种占位符 |
| [workflow-templates.md](./workflow-templates.md) | workflow 模板两变体（native / tdd）与两种占位符（`{task}` 填值 / `<task>` 不填）、`ValidateWorkflow` 必做步可达性 |
| [memory-guidelines.md](./memory-guidelines.md) | `internal/mem` 七宿主适配器矩阵、JSONL 契约、SQLite 只读三策略与 DSN 转义、命中统计与排序（轮级计数/广度优先）、写禁令 |
| [jscompat-primitives.md](./jscompat-primitives.md) | 逐函数原语表（为什么不能用近似）、时区分叉、UTF-8 有损解码、仓内重复实现清单 |
| [cli-command-surface.md](./cli-command-surface.md) | `parseArgs` 契约、退出码映射全表、仓库定位链、三条 stdlib `flag` 命令、外部命令、子进程三纪律（隔离时序 / 进程组信号 / 有界等待）、结构性测试锁 |
| [package-symmetry.md](./package-symmetry.md) | 主题优先 `--package` 的两本账对称（dispatch 底单与 compile 兜底回填）、slug 自动提升 |
| [cli-command-inventory.md](./cli-command-inventory.md) | 根 / task / 其余命令表、`App` 签名 |

**按主题查**：磁盘格式与跨语言契约 → `disk-format.md`；注入链内容 →
`injection-chain.md`；注入链**协议** → `ipc-protocol.md`；workflow 模板 →
`workflow-templates.md`；命令行为 → `cli-command-surface.md`；`--package` 两本账 →
`package-symmetry.md`；会话数据读取 → `memory-guidelines.md`；
JS 语义原语 → `jscompat-primitives.md`。

## 每份 code-spec 的强制形态 {#codespec-shape}

**七节，缺一节不算 code-spec**（`disk-format.md` 与 `ui-guidelines.md` 是范本）：

| # | 节 | 判据 |
|---|---|---|
| 1 | **范围与触发** | 说清「什么时候该读本文」，最好是一张「何时读 / 典型动作」的表 |
| 2 | **签名** | 类型与函数签名带 `文件:行号`；不是散文摘要 |
| 3 | **契约** | 逐条规则，每条带锚点；数字必须有出处 |
| 4 | **校验与错误矩阵** | 「条件 → 结果 → 谁负责发现」三列表；失败路径不能只有一条 |
| 5 | **正例 / 基例 / 反例** | **三者都要有**：正例（该怎么做）、基例（看似该改其实不改）、反例（错在哪，带后果） |
| 6 | **必测项与断言点** | 「测试 → 断言点」表；**同族形态必须逐条列全** |
| 7 | **Wrong vs Correct** | 对照代码块 + 一句**判据**（下次怎么自己判断） |

另加三条贯穿全文的要求：

- **所有 `file:line` 引用必须真实存在。** 自己新增的引用要 `rg` 核一遍；
  从前一轮继承的引用**假定已陈旧**，直到你跑过命令。
- **只写现状，不写愿望清单。** 发现不一致就在文中标注「疑似缺陷」并附证据，
  修复走独立任务。**退役段与生效段必须可区分**：
  「文件已删」（示范写法）与「从未复核、写错」（教训）不是一回事。
- **留余量，别贴着注入预算上限写**（2026-10-11 追加）。单文件上限 **32768 B**
  （`context_injection.max_file_bytes`，req:injection-chain#injection-budget-tiers），
  触顶即**静默截断**——超出部分对子代理不可见，规范写了等于没写。
  **规范文件应留 ≥ 2 KB 余量**（即 < 30720 B）。触顶时的成法是**按主题纯搬运拆分**：
  把能独立成题的小节整体搬进新文件，**判据与语义一字未改**，原位置留
  `req:<新文件>#<slug>` 指针（范本 req:runtime-artifact-example#runtime-artifact-example-rule、
  [workflow-templates.md](./workflow-templates.md)），并在本层 `index.md` 清单登记新文件、
  全仓更新指向被搬 slug 的 `req:` 引用（含 `core/**/*.go` 注释）。**不新增闸门**——
  超限由 `TestSpecCheckGateSpecFilesFitMaxFileBytes` 负责，本条补的是「别贴着上限写」。

**因果段落写法**（2026-10-07 追加）：

1. **正文只写当前契约**——规则、锚点、判据。不写否决过的方案。
2. **「为什么这么定」压缩成一句指针**，指向不注入的层（会话记录、历史任务记录）；
   完整理由不进 spec 正文。
3. **指针必须能定位**——文件路径 + 章节，不能只写「详见决策记录」。

**取代关系**：code-spec 块被取代时，按 req:write-time-conflict#write-time-contract 写取代行
——新块内 `取代：req:backend/<file>#<slug>`，旧块改成 `req:` 指针或加墓碑；写入前的检索与
判定（R1/R2）同该节。**backend 内部引用带层前缀**，取代行照此写。

`specrune spec check` 会校验：`index.md` 清单指向的文件都存在、本层全部 `.md` 都被清单收录
（`index-orphan` 孤儿检测，req:consistency#index-orphan）、
反引号里的路径 token 能解析、`req:` 前缀标记解析到 `.specrune/spec/<layer>/` 里存在的 `{#slug}`
（不带层前缀的按行为权威层 `.specrune/spec/requirements/` 解析；backend 内部引用形为 `req:backend/<file>#<slug>`，
锚点是各 backend 规范顶层节的 `{#slug}`）。
提交前跑它。

---

## 最容易咬人的硬约束（速览） {#hard-constraints}

1. **所有 go 命令只在 `core/` 下执行**——仓库根没有 `go.mod`，在根目录跑
   `go build` 报 `no go.mod` 是刻意的失败，提醒你换目录。
2. **禁止 import 与复制上游 Trellis 代码**——本仓库是对 AGPL 上游的 clean-room
   重写；上游语料不随仓库分发，2026-09 起本地对照克隆也已移除。
3. **JS 语义（大小写折叠、UTF-16 长度、ECMAScript 空白、ISO 毫秒时间戳、
   UTF-8 容错解码）只能 import `internal/jscompat`**，禁止就地用
   `strings.ToLower` / `len(s)` 近似——否则读不懂上游写下的磁盘格式。
   逐函数表与「为什么不能用近似」见 [jscompat-primitives.md](./jscompat-primitives.md)。
   **注意该包不做顺手优化**：每条偏离上游的可疑之处都写在注释里，别去「修正」它。
4. **写路径只进 `.specrune/.state/` 命名空间**（每仓库）。守护进程删除后
   **只有仓库内这一层**，不再有用户级目录（req:engineering#runtime-directory-retired 墓碑）。
   任何新写路径都要先改本节。
5. **`internal/mem` 永不写源库**：DSN 恒带 `mode=ro`、不加锁、不 checkpoint、
   临时副本只复制不回写。三个宿主（OpenCode / ZCode / Devin）的会话库**可能正在
   被平台写入**，一次误写就是不可逆的数据损失。见
   [memory-guidelines.md](./memory-guidelines.md) §5。
6. **注入链故障必须转化为「降级」，不是「等待」**：子进程不可用时降级到 TS 微缓存、
   再降级为跳过本轮，熔断 3 次 / 冷却 30s，**绝不阻塞 Agent 的推理循环**。
   **微缓存上限必须分两侧写**：pi 侧 **16**（LRU 式 FIFO），
   OpenCode 侧 **64**（**刻意不做 LRU**）——req:architecture#bridge-no-cache 的「16 条 LRU」
   只覆盖 pi 侧。见 [ipc-protocol.md](./ipc-protocol.md) §7。
   **熔断计数的三条契约两侧已对齐并被测试钉住**（2026-10-06 修复前 Pi 侧三条
   全部不成立：超时那一路不计入熔断、计数只增不减、告警只写「无法启动」）：
   超时计入熔断 / 成功后清零 / 告警覆盖两类故障。熔断体是纯 TS 私有状态，
   **Go 侧无从观测**，正确性只能由 `core/internal/cli/bridge_parity_e2e_test.go`
   对两侧跑同一批场景保证——这也是「两平台 TS 不做结构合并」的兜底：重复的代价
   只是「以后改要动两处」，测试保证它不会退化成行为错误。
7. **降级必须可观测**：微缓存回退、跳过注入、熔断进入冷却都留 debug 日志。
   「功能还在跑但少了东西」是最难归因的一类失败。
   观测口只有两个：用户看 CLI 的 `App.Stderr`，开发者看 `SPECRUNE_PLUGIN_DEBUG`
   （Go 侧**没有**日志层，见 logging-guidelines.md）。
   **注入桥自己不写 stderr**——业务错误带内返回进 `hookResponse.Error` 字段。
8. **含样式的输出必须经 `internal/ui` 的 `Env`**，业务代码不得手写 ANSI 转义，
   也不得 `fmt.Print` 到原始流——降级剥离发生在出口处，绕过它就会把转义序列
   漏进管道。**`--json` 绕过 ui 是纪律不是机制**：没有运行时强制，
   全包 33 处 `boolFlag("json")`（30 处出口检查点 + 3 处非出口读法）靠每个
   命令在分支里自己 `return`——**现已由测试锁逐条锁住**（2026-10-06）：
   `json_style_test.go` 表驱动真跑命令断言实际输出零 ANSI，AST 双向比对
   锁住表与源码（见 [cli-command-surface.md](./cli-command-surface.md) §3）。
9. **退出码是这个工具对 agent 的唯一机器可读契约**：`2` = 用法有误、
   `1` = 执行 / 环境失败、`0` = 成功。用法校验**必须在 `requireRepo` 之前**
   （顺序反了，agent 会先 `cd` 再重试一轮）。凡带 `--json` 的命令，
   **退出码与输出形态无关**——`specs --check` 与 `task validate` 现均为范本
   （后者曾是有 problems 也退出 0 的反例，2026-10-05 已修成两侧同返
   `silentExit`，见 [cli-command-surface.md](./cli-command-surface.md) §5）。
10. **磁盘格式改动先改 disk-format.md**：`.specrune/` 的落盘形态（task.json 键集、
    目录布局、`workflow.md` 两种占位符、快照结构）是跨语言契约
    ——fork（github.com/52mzd/SpecRune）的桌面客户端用 Rust 直读这些文件，
    Go 侧改键名 fork 运行时才炸。改磁盘格式必须**先改 `disk-format.md`**，
    再改代码，fork 按语义化版本感知。
    ~~控制台只读约束~~ 已随 v0.4.0 控制台删除而消解（本仓库零网络服务面）。
11. **禁止在 `master` 上提交，也禁止本地合并后推送**——Feature / bug 修复先开分支，
    成果经 PR 合入（平台侧无强制门禁，靠约定 + CI 可见性，见
    [quality-guidelines.md](./quality-guidelines.md)「分支纪律」）。

## 本仓记录在案的疑似缺陷 {#suspected-defects}

只记录、附证据，**不在本文件修**。修复走独立任务。

| 疑似缺陷 | 证据 | 详见 |
|---|---|---|
| ~~`task validate --json` 有 problems 也**退出码 0**~~ **已修（2026-10-05，`2753c9e`）** | 缺陷形态：json 侧 `cli/task.go:1003` 直接 return、文本侧 `:1016` 返 `silentExit{1}`。对照 `context.go:271-272` 注释：「退出码与输出形态无关，json 也不例外，否则 CI 里 `--json` 会让闸门静默失效」。**现两侧同返 `silentExit`**，下面两处锚点即修好后的代码 | [cli-command-surface.md](./cli-command-surface.md) §5 |
| ~~`.github/workflows/ci.yml` **只在 `pull_request` 触发**，master 直推不被门禁拦~~ **已修（2026-10-06，`10-06-ci-push-trigger`）** | 缺陷形态：`on:` 只有 `pull_request:`，无 push、无 schedule，与「分支纪律」构成真实缺口——约定侧禁直推，机制侧恰好不设防，绕过 PR 直推 master 可以合入任意红测试。**修法**：补 `push: branches: [master]`，触发范围只圈 master（分支上的门禁由 `pull_request` 覆盖，全分支会白烧配额）；门禁步骤逐字共用同一个 job（零个 step/job 级 `if`），故 push 路径不可能少跑一步。**注意这只是让红测试「看得见」而非「拦得住」**——后者靠 branch protection，属仓库设置（本仓该设置当前不可用：Free 私有库，见 quality-guidelines.md「分支纪律 · 合入 master 走 PR」） | [quality-guidelines.md](./quality-guidelines.md)「CI 与工具链版本来源」 |
| ~~`jscompat.String` 的注释与代码不一致~~ **已失效（2026-10-05，`10-05-dead-code-cleanup` 删除该函数）** | 缺陷形态见下：注释说「走 json 编码作为兜底」，`default:` 实际返回空串。该函数零调用方，已随死代码删除，**锚点一并消失** | ~~[jscompat-primitives.md](./jscompat-primitives.md) §10~~ |
| ~~**Windows 上消融项目锁不提供互斥**：`pidAlive` 对任何 pid 都返 false，在用锁被当 stale 回收~~ **已修（2026-10-06，`10-06-ablation-lock-windows-mutex`）** | 缺陷形态：`ablationstore.go` 的 `IsWindows()` 分支与非 Windows 分支**用同一个 `proc.Signal(syscall.Signal(0))` 探针**，而注释声称「必须真正探一次」；但 Windows 的 `os.Process.Signal` 只实现 `Kill`，其余信号一律返 `EWINDOWS`，该探针**不可能成功**（对自身 pid 也返 `EWINDOWS`）。于是 `acquireAblationLock` 走到 stale 回收分支把任何在用锁删掉重来。**修法**：探测按平台分文件（`processalive_windows.go` 走 `OpenProcess` + `WaitForSingleObject`，`processalive_unix.go` 保留 `Signal(0)`），`pidAlive` 留作跨平台入口；stale 回收加一道锁文件年龄兜底。**Windows 上两条互斥断言已解除 `t.Skip` 并实测通过** | [storage-guidelines.md](./storage-guidelines.md)「消融项目锁」 |
| ~~`mem` 里有 4 份与 `jscompat` **逐字符等价**的副本~~ **已收敛（2026-10-05，`10-05-mem-adapter-dedup`）** | 三份时间原语改为转发 / 删除 `isoFromTime`（及随之孤立的 `isoMillisFormat`）；`mem` 与 `cli` 各自内联重写的 ECMAScript 空白集都删除，改调新增的 `jscompat.IsSpace`。**`isTrue` / `isFiniteNumber` 保持原样**——`Truthy` / `Number` 已随 `10-05-dead-code-cleanup` 删除，仓内本就只剩一份 | [jscompat-primitives.md](./jscompat-primitives.md) §5 |
| ~~`--json` 绕过 ui **无任何测试锁**~~ **已修（2026-10-06，`10-06-json-bypass-ui-test-lock`）** | 缺陷形态：33 处 `boolFlag("json")` 全靠作者记得 `return`；唯一那条相关用例 `TestJSONPathNeverTouchesStyle` 在 `styled=false` 下**恒真**——测试 Stdout 是 buffer（非 TTY）且无 `CLICOLOR_FORCE`，样式层压根不渲染，**删掉 `--json` 分支的 `return` 让它走样式路径也照样全绿**。**修法**：`json_style_test.go` 表驱动 33 行逐条真跑命令，断言 stdout/stderr 实际字节无 `\x1b` 且 stdout 恰为一个 JSON 值；AST 双向比对锁住表与源码（旧用例并入表，见 R5） | [cli-command-surface.md](./cli-command-surface.md) §3 |
| ~~`context --mode` 未知值**静默落 default**~~ **已修（2026-10-06，`10-06-cli-usage-error-consistency`）** | 缺陷形态：`cli/context.go` 取 `mode` 后无校验，拼错的值直接落 `renderSessionMode` 的 `default:` 分支——白付一次 git 采集（约 372ms），且交回一个「看似正常实则错误」的结果并退出码 0（req:cli-contract#ipc-payload-contract 反对的谎报成功）。**修法**：合法 mode 提成 `sessionModes` 表，**同时**供渲染分发与用法校验读取（switch 的 case 运行时不可枚举，另抄一份字面量必然与渲染分叉）；校验点落在 `requireRepo` 之前，未知值返 `UsageError`（退出码 2）并列出全部合法值。**渲染层刻意保留 default 兜底**——hook-serve 桥不经 CLI 校验，让它报错等于把桥侧拼错的 mode 变成整个请求失败 | [injection-chain.md](./injection-chain.md) §3 |
| ~~`session` 未知子命令**不附子命令清单**~~ **已修（2026-10-06，`10-06-cli-usage-error-consistency`）** | 缺陷形态：`cli/session.go` 只有 `未知的 session 子命令: %s`，与 task / mem / snapshot 的「一次报错完成自我纠正」纪律不一致。**修法**：新增 `sessionSubcommands` 表（分发与报错清单共用同一来源）；**裁决：别名 `add` 可输入但不进清单**——它从未被 `sessionHelp` 或根帮助文档化，列进清单等于教 agent 一个非正式形态。裁决依据是 task 族对 `ls`/`get` 的同款处理（收别名、不收清单） | [cli-command-inventory.md](./cli-command-inventory.md) `## 命令表` |
| ~~清单会把**本工具从没写过的文件**登记成受管~~ **已修（2026-10-06，`10-06-manifest-ownership-scope`）** | **原表述里的删除授权论据不成立**：`.specrune/` 下任何文件在不在清单都会被整树处置（`RemoveWorkflow` 恒真 / ablate 无条件 `RemoveAll`），清单条目并未带来额外删除权，据此保留的条目也已不存在。**真实缺陷是归属与措辞**：`InitializeHashes`（`templatehash.go`）对 `.specrune/` 递归扫描、不问「谁写的」，实测一次 init 就能扫进 `.state/` 与 `.runtime/` 的运行时文件（7 条里 3 条），而清单答不出「这是我们写的吗」。**修法**：递归扫描保留（承担三向合并职责），补上唯一归属判据（`UpdateTemplateSet` ∪ 待执行迁移源），剪枝规则 1 从「`.specrune/` 恒保留」收窄为「按归属判」，dry-run 对 `.specrune/` 侧剪枝条目单独说明「照样会被整树处置」 | [storage-guidelines.md](./storage-guidelines.md)「清单归属：判据、边界与对外措辞」 |