# Agent 插件后端契约（protocol 1）

> 覆盖插件（OpenCode / Pi / Codex / DSH）依赖的后端
> 命令面、`hook-serve` 帧格式、`--json` 稳定字段、错误语义与协议演进规则。
> 不覆盖：各命令内部实现（见
> [cli-command-surface.md](../core/cli-command-surface.md)、
> [injection-chain-impl.md](../core/injection-chain-impl.md)）；插件如何安装
> （见 req:subagents#host-dispatch-agent-definition、[npm-distribution.md](../npm/npm-distribution.md)）。

---

## 为什么是协议版本，不是产品版本 {#protocol-version-policy}

插件按 `protocol` 判定兼容，按能力字段启用增量功能，**不检查 `specrune` 产品版本**：产品命令可以独立演进
（新增子命令、改人读文案、加字段），而插件依赖的只是命令面与帧里的稳定子集。
产品版本每发一版都变，拿它做门槛等于每次发版都要求插件同步升级；协议版本只在
「删字段或改语义」时升 major。

**协议版本：`1`**（`core/internal/specrune/protocol.go` 的
`specrune.ProtocolVersion`，唯一来源）。

**插件与 CLI 的代际是解耦的**：插件包不再携带 CLI 二进制，两者各自独立升级，
唯一保证仍是 `protocol == 1`。安装器的自动补装只保证"机器上那份不低于本插件
要求的版本"，不保证与插件完全同代——所以插件不能假设某个具体 CLI 版本的新字段
存在，也不能靠 CLI 版本号做分支；反过来，CLI 升级不需要跟着重发五个插件包。

| 变更 | protocol | 理由 |
|---|---|---|
| 加命令、加字段、加可选参数 | **不变** | 旧插件不会读新字段，也永远不会调用新命令 |
| 删字段、改字段语义、改错误语义 | **+1 major** | 旧插件的解析会静默拿到错误值或误判成功 |
| 修文案、改内部实现、改性能 | 不变 | 不在插件依赖面内 |

**跨 major 冻结**：插件可以只认自己声明支持的 major。同一 major 内，下面列出的
命令、字段与错误语义不得删除或改变含义；只允许追加。

验证：go test ./internal/specrune ./internal/cli（协议版本常量与升级规则断言）。

---

## 命令面 {#command-surface}

插件依赖以下命令。表里的「稳定 JSON」是插件可解析的最小面；未列出的字段可以
增删，插件不得依赖。

| 命令 | 插件用途 | 输入 | 输出 | 错误 |
|---|---|---|---|---|
| `specrune hook-serve` | 逐轮注入桥 | stdin 帧，见下节 | stdout 帧 | 帧内 `error`；超预算不写响应 |
| `specrune inject` | 逐轮面包屑（CLI 钩子） | `--prompt` `--json` `--quiet` | 面包屑正文或 JSON | 退出码 1（非项目）；`--quiet` 静默为 0 |
| `specrune context` | 会话上下文 | `--mode` `--step` `--json` | 文本或 JSON | 未知 mode → 2；非项目 → 1 |
| `specrune context compile` | 子代理上下文 | `--role` `--task` `--package` `--context-key` `--budget` | 单行 JSON | 缺/错 role → 2；`implement`/`check` 无任务 → 1（`research` 无任务走规范树概览，退出码 0） |
| `specrune dispatch` | research 派发底单 | `<slug>` `--task` `--package` `--codex` | 文本 + 底单 JSON 文件 | 无/错 slug → 2；无活跃任务 → 2 |
| `specrune task` | 任务全生命周期 | 子命令 + 任务引用 | 文本或 JSON | 未知子命令 → 2；任务不存在 → 1 |
| `specrune session` | 会话记录读写 | `record` / `log` | 文本或 JSON | 缺 `--title` → 2；记录不存在 → 1 |
| `specrune mem` | 宿主原始对话检索 | `list` / `search` / `context` / `extract` / `projects` | 文本或 JSON | 参数错 → 2；会话不存在 → 1 |
| `specrune specs` | 规范清单与校验 | `--package` `--check` `--fix` `--impact` `--since` `--files` `--verify` `--strict` `--json` | 文本或 JSON | `--check` 真错误 → 1；`--impact` 恒 0；`--verify` 仅严格模式缺失验证 → 1 |
| `specrune doctor --json` | 安装/契约自检 | `--json` `--fix` | JSON | errors>0 → 1 |

退出码语义见 req:core/cli-command-surface#exit-code-table：`0` 成功、`1`
执行/环境错误、`2` 用法错误。**退出码与 `--json` 无关**——两侧必须相同。

验证：go test ./internal/cli（命令面退出码与 `--json` 一致性断言）。

### `context` 与 `context compile` {#context-fields}

`specrune context --json` 输出**会话快照对象**（不是渲染结果）；稳定字段：

| 字段 | 类型 | 含义 |
|---|---|---|
| `developer` | string | 开发者身份 |
| `git` | object | 根仓库 git 信息 |
| `tasks` | object | 活跃任务聚合（`active` / `directory`） |
| `source` | string | 活跃任务来源，如 `session:<key>` / `none` |
| `status` | string | 面包屑状态标识 |
| `repoRoot` | string | 仓库根绝对路径 |
| `currentTask` / `myTasks` / `timeline` / `packageGit` | 可选 | 有数据时才出现 |

文本路径才按 `--mode` 渲染；`--json` 恒为同一份快照，`split` 的
`stable` / `volatile` 只在帧协议与文本路径出现。

`specrune context compile` 的 stdout 恒为**单行 JSON**：

| 字段 | 类型 | 含义 |
|---|---|---|
| `role` | string | `implement` / `check` / `research` |
| `task` | string | 任务引用；无任务时为空 |
| `context` | string | 编译出的注入块 |
| `snapshotId` | string | 本次快照 ID |
| `warnings` | string[]? | 编译期告警（如包名拼错）；无告警时缺省 |

预算触顶只写 stderr 告警，不改 stdout 契约与退出码。

验证：go test ./internal/cli ./internal/specrune（context 与 compile 稳定字段断言）。

### `task` / `session` / `mem` / `specs` 的稳定字段 {#group-fields}

`task` 插件用到的子命令与 JSON 主键：

| 子命令 | 稳定 JSON |
|---|---|
| `create` | `taskRef` `dirName` `taskDir` `activated` `createdJl` `warnings` |
| `start` | `taskRef` `degraded` `statusFlip` `revived` `branch` `worktree?` `warnings` |
| `current` | `CurrentTaskResult`：`taskRef?` `taskName?` `title?` `status?` `source` `contextKey?` `stale?` `taskPath?`；无活跃任务时退出码 1 |
| `finish` | `previousRef` `completed` `bypassed` `warnings` |
| `list` | `{tasks, archive}` |
| `show` | 任务对象（`TaskSummary`） |
| `add-context` | `added` `already` `file` `reason` `count`；批量时 `{added, already, entries}` |
| `list-context` | `{<manifest>: {entries, count}}`；读失败时为 `{<manifest>: {error}}` |
| `validate` | `{ok, problems}` |
| `set-decompose` | `{ok, decomposeReason}` |
| `archive` | `dirName` `archivedRef` `month` `committed` `warnings` |

`session record --json`：`session` `record` `state` `commit?` `resumed?` `branch?`
`package?` `commits?` `log?`。
`session log --json`：列表为条目数组；`--grep` 为 `{matches}`；`--session` 为
`{num, body}`。

`mem` 的 `--json` 顶层：`list` / `projects` 为对象数组；`search` 为
`{session, score, hit_count, user_count, asst_count, total_turns, descendants_merged, excerpts}`；
`context` 为 `{session, query?, total_turns, total_hit_turns, merged_children, turns}`；
`extract` 为 `{session, phase, windows, total_turns, groups, turns}`。

`specs --json`：列表为 `{entries, packages?, defaultPackage?, layers?}`；`--check`
为 `{problems, assertionCount, tree}`。

`doctor --json` 的稳定字段：`ok` `protocol` `version` `installChannel` `errors` `warnings`
`fixed` `promptSurface`。`protocol` 与 `version` 是新增字段，旧消费方忽略即可。
`promptSurface` 是只读提示面体量：`breadcrumbs{states,bytes,maxBytes,maxState}`、
`skills{skills,bytes}`、`spec{files,bytes}`；禁用项目为 `null`，不影响退出码。

> P5 移除了 `legacyPlugins`：CLI 不再检测项目级旧宿主文件（平台安装层已迁到
> `plugins/`，宿主安装状态归各自安装器的 `status`）。旧消费方读该字段会得到
> `undefined`，按「没有诊断」处理即可；手工清理指引见各插件 README。

验证：go test ./internal/cli（`task` / `session` / `mem` / `specs` 稳定 JSON 字段断言）。

---

## `hook-serve` 帧协议 {#hook-serve-frames}

进程形态是「每次调用 spawn 一个子进程，发一帧、读一帧、随即终止」；不做逐轮
复用，无监听端口、无鉴权面（req:architecture#injection-bridge-process-shape）。

**分帧**（LSP 式，与 ipc 套接字同一分帧）：`Content-Length: <字节数>\r\n\r\n`
后跟 JSON 体。请求体：

```json
{"id": 1, "method": "session.context", "params": {"repoRoot": "...", "mode": "split", "contextKey": "..."}}
```

| 方法 | params | 响应字段 |
|---|---|---|
| `session.context` | `repoRoot` `mode` `contextKey` | `text` / `stable` / `volatile` / `status` |
| `workflow.state` | `repoRoot` `contextKey` `prompt` `role?` | `block` / `skipped` / `status` |
| `workflow.record` | `repoRoot` `contextKey` `kind` 及动作相关字段 | 成功仅确认受理，失败带 `error` |
| `workflow.read` | `repoRoot` `epoch?` `after?` | `window` |

**响应字段**（每一帧，成功与错误都带）：

| 字段 | 类型 | 出现条件 | 含义 |
|---|---|---|---|
| `id` | int | 恒有 | 回显请求 `id` |
| `protocol` | int | 恒有 | 契约版本，当前 `1` |
| `text` | string | `session.context` | 单段渲染正文 |
| `stable` / `volatile` | string | `session.context` 的 `split` | 两段分列产物 |
| `block` | string | `workflow.state` | 面包屑块 |
| `skipped` | bool | 命中跳过关键字 | `true` 表示本轮不注入 |
| `status` | string | 上下文或状态方法 | 状态标识 |
| `workflowReceipts` | int | `session.context` | 回执能力，缺失或未知时不投递 |
| `window` | object | `workflow.read` | 按工作树隔离的只读窗口 |
| `error` | string | 失败 | 人类可读错误；没有 `id` 可回时整帧丢弃 |

**错误语义**：

- 未知方法 → 正常回一帧，带 `error`，进程退出码 0（桥不把宿主请求变成进程失败）。
- 请求 JSON 解不开 → 没有可回的 `id`，丢弃该帧后继续读；EOF 或半截帧 → 结束服务，零输出。
- 方法超预算 → **不写响应**，进程退出；迟到答案与「本轮没拿到」等价
  （req:injection-chain#injection-pipeline-hard-constraints）。

验证：go test ./internal/cli（`hook-serve` 帧往返、错误语义与超预算退出断言）。

---

### 工作流观察 v1 {#workflow-receipts}

仅在成功的 `session.context` 返回 `protocol=1` 且 `workflowReceipts=1` 时启用宿主上报。读者可以直接请求 `workflow.read`，不需要伪造一次注入。两个新方法的请求及窗口使用精确、唯一的字段名，重复键、大小写歧义和未知字段均拒绝。两个新方法都校验实际 cwd 对应的项目，拒绝替其他工作树读写。主会话显式给出身份，子代理、进程级兜底键、禁用项目和无明确身份的调用不提供主任务执行证据。任何失败都不得改变原命令、阻止工具调用或自动续轮。

`active` 和 `stop` 是宿主活动信号。`begin` 与 `end` 通过同一会话和 `operation` 配对，只描述真实工具的执行结果。核心给 `end` 和 `review` 附上同代原始请求序号 `beginSeq`，即使序列前缀已被裁剪也不重配。绑定前启动的动作可以在绑定或解绑后收到结果。普通结果仅补齐原请求，不改变当前运行或尝试计数。同会话的撤权切断当前运行，绑定前启动的动作也适用。切回同一个任务不能恢复上一段绑定的操作，即使切换时可选回执未能写入。绑定、阶段指南、任务完成、归档由核心记录。每次显式评审都要生成全新的 128 位操作号，禁止复用。核心只能在保留窗口和当前账本内检测重复。只有在新账本回合中用 `Operation` 精确关联本次审查并核实候选和最终裁决，才能给出 `verdict`，这些观察均不授予执行权限。短期窗口与原子替换规则见 req:core/disk-format#workflow-receipts。字段、保留与重放示例见 [只读消费契约](../../../docs/workflow-receipts/README.md)。

绑定、完成和阶段指南的归属以操作发生时为准。写入观察窗口时须核实物理任务目录、连续的会话绑定和运行边界。同一会话停止或撤权后，即使仍绑定同一个任务，先前发起的操作也不能记到后续运行。其他会话的停止和本会话的普通活动不切断这一运行。指南的初始状态可以是未绑定，等待期间出现的新绑定不能继承先前的指南。任务被捡回后，迟到的取消不能清除新评审。无法核实时跳过本次记录，保留原命令结果。来源为 `12-26-workflow-receipts`。

验证：go test ./internal/cli ./internal/specrune（跨作用域拒绝、无效步骤、终态重放和过期窗口）。

---

### 可选的 Goal 单步判定 {#goal-guard}

可信宿主先确认目标和分项权限，才可申请执行许可。协调接口使用 `session.context` 宣告的 `goalGuard=1` 和 `goal.guard`。工作树、绑定、任务代次、规划和流程必须连续。只采纳首次持久化本次操作的允许响应。重复、超时、撤权、证据不足均不得执行。验证评审须关联本次独立轮次、最终裁决与问题复验，工具回执无权放行。完成与归档各自核对磁盘结果。宿主负责取得并复核授权、实际执行、撤权和恢复，手动任务不受影响。详见 `docs/goal-guard/README.md`。来源为 `12-26-shared-goal-guard`。

四端共享前台入口仅从用户终端取得明确范围，按已绑定身份执行。`session.context` 的 `goalBoundWrites=1` 表示支持在 `session record --no-commit`、`task finish` 和 `task archive --no-commit` 的会话锁内复核原任务、绑定及 `SPECRUNE_GOAL_OPERATION`。该变量只约束这三个子进程。受管会话记录使用 `goal-<operation>` 作为幂等键，拒绝重放及覆盖待完成的手动记录。缺此能力不得受控收尾。普通手动命令不变。前台入口用 `snapshot show <id> --full --json` 核对编译正文和快照，任何角色缺清单、裁剪或漏项时不得派发。清单条目必须交付非空正文。按快照的 appendix.startLine 确定正文边界，省略的附录、标题栏和导航指针均不算正文。来源为 `12-27-goal-hosts`。

共享前台只在用户同意后占用守卫。子任务在执行和应用提议前复核依赖就绪，防止执行期间依赖重开。以 req:task-decomposition#task-next-contract 的无告警结果为准。已完成的同父前项归档后，后继任务须单独激活并获准。预览与正式授权分开，确认时复核同一计划、绑定和工作树。允许同一明确身份与任务查询运行号。正常到达获准终点与主动撤权分别呈现。只有在现场未变，且确认复审尚未派发或完整返回的无工具提议尚未应用时，才可暂停重选。未知结果不得重放。工作流观察须匹配已有单步许可，失败不能改变执行。来源为 `12-27-goal-workflow-fit`。

独立评审对照已授权文件的起点与现状，验收清单逐项给出可定位的依据。无需修改也要有真实位置、通过验证并独立检查，不制造空提交。审查发现问题而测试未复现时保留红灯，不伪造失败依据。来源为 `12-27-goal-workflow-fit`。

核对验收项时保留有序、无序和嵌套清单，示例代码和注释内的标题不能截断实际清单。围栏、缩进和列表标记只按 Markdown 的空格与制表符处理。行尾全角空格不能当作围栏结束标记的空白。核对列表层级须考虑普通段落能否被打断，以及列表项的续行和退层。无法确认段落与列表边界时，在授权前提示明确排版。无序清单的复选框后若同一行又开始了列表或示例块，后续缩进可能属于附加块。保留明确的同级条目，无法确认归属时提示将要求拆成独立条目。区分普通段落的行内标签与引用块、表格等结构后的独占 HTML 标签。原样 HTML 块的结束标记限于连续的 `</pre>`、`</script>`、`</style>`、`</textarea>`，大小写不敏感。无法确定标签与段落的边界时，在授权前提示用空行或代码围栏明确示例范围。若属性内的结束标记可能遮住验收项，不能仅凭后续一行形似标题就认定验收节已结束。遇到围栏、注释等复杂嵌套时，在授权前提示用代码围栏包住整个示例。来源为 `12-27-goal-workflow-fit`。

可扩大用户设定的评审上限，已到 50 轮仍有未结问题则转人工。恢复时仅可补同一操作已确认结果的幂等回执，单独查询不补记。来源为 `12-27-goal-workflow-fit`。

守卫超时即停，前台仅可只读核对原运行一次。无法确认身份或进度时保留现场，不认领、不重放。来源为 `12-29-goal-guard-timeout`。

受控替换文件须在改名前恢复已经核实的普通权限位。umask 只决定新增文件的权限。恢复与提交时发现外部权限改动须停止。

验证依据与模型摘要分开。先从完整 UTF-8 标准输出和标准错误分别提取所有含指定标识的断言行，去掉行首尾空白，保留分流、顺序与重复次数。只把指纹写进检查点。独立检查及修复前重跑必须复现同一失败，不能从截短、拼接后的展示日志重建证据。失败断言总长超过摘要预算则暂停。验证须包含长日志前缀、跨流断句与只有附录的规范反例。

明确点名的交付文件须逐项核实实际行号。清单项的正文包括归属明确的续行，不能只用首行决定交付范围。局部可选说明只约束对应文件。结果文件存在不能证明另交了说明书。多项要求可以引用同一位置并给出各自依据，可写清单中的备选文件不因此变成必交物。带空格或路由括号的名称须按字面传给 Git 和评审。选配的逐项成功行仅从原验证命令成功时的完整标准输出中逐行比对，不能用模型结论或截断的摘要代替。实施或修复后与派发复审前都要核对。缺少成功行，或初次成功而复审前返回断言失败时，只有在确认复审尚未派发且现场未变的情况下，才能保留原修改并提示核实。接续后须连续验证通过两次才派发复审。

同一绑定可省略运行号接续。在原范围内重建已确认的文件与许可，用户须再次确认。初次实施后明确返回断言失败但未指定标识时，保留文件。仅在输出中有可用的失败行时提示补充标识。空白或没有可用依据时须人工核查，不能引导用户反复执行无从匹配的验证。仅当原命令重新产生完整一致的失败输出并匹配标识时，才继续复审。任何结果未知的情况仍需人工核实。

恢复到提交、完成或归档时，先核实待确认的既有结果，再独占复验一次。核实已发生的收尾动作须遵守原授权和材料约束。新版发现漏选的交付文件不能阻止补确认已经发生的动作，仍须阻止新的收尾。宿主通过 `goalRecheck` 探测能力。确认复验只释放这次验证，不得同时确认或执行收尾。即使文件未变，依赖或环境也可能已变，验证不通过时不能推进。工作流回执不能替代许可。来源为 `12-27-goal-reliable-resume`。

共享前台自动从验收项整理交付文件。可在用户指定的验证配置中按验收编号声明必交文件。每个声明须引用现有验收项和原可写范围内不重复的项目路径，不能静默减少必交文件或违反明确排除项。未声明项沿用自动清单。预览、确认、评审和收尾核对同一份映射。验证成功行不能替代文件证据。普通任务无需配置文件。

文件指示和后面的要求分开核对。明确点名的文件即使没有扩展名也要检查原授权。先确定原文中的路径边界，再去掉开头的 `./` 核对同一个项目路径。并列路径用同一规则分组，不论是否已获授权。路径按字面匹配，空白、软换行、嵌套强调和括注说明不能反转含义。括注内引用参考文件不能截断原文件或文件组的要求。可选范围限于对应的一项或一组，不能吞掉下一分句的内容要求。并列文件之间重复文件标记或连续写几段括注时，局部要求不能跨过连词转移到另一份文件。一个要求明确禁止存在或创建的文件，不能在其他要求下改成必交。「文件不得存在」与「文件中不得存在错误」约束的对象不同。局部可选不代表全局禁止。冲突或范围不明时先提示核对或拆分，不能静默挑选一方。

文件与正文按语境区分。明确标注的函数、字段、选项或单测对象不要求额外的文件权限，包括并列的标识符。名称用哪种文字、是否加引号、符号内的点号都不能改变外层要求。文档要说明禁令时，正文或括注中的说明不能免除该文档的交付。同句另有直接针对文件的禁令仍要独立检查，不能只看第一处否定。针对输入条件或其他行为的否定不能当作文件禁令。

首次授权前按实际需要核对 CLI 能力。带空格的评审路径要求 session.context 明确声明 goalReviewPaths=1，不能从 goalRecheck 推断。请求自动提交、完成或归档须具备 goalRecheck=1，默认只到复审的路径不依赖此能力。已发生动作仍可单独核实，不能借补确认执行不兼容的新操作。只读查询要区分历史评审和当前能否接续，缺少必需依据时提示核实，不能显示可直接恢复。来源为 12-27-goal-delivery-contract。

工作流、评审和验收的解释由核心负责。共享前台在授权前及确认后核对 `session.context` 的 `goalInput=1`。共享前台把已核实来源的原文交给只读的 `task goal-input`，校验返回的版本、类别和原文摘要后再使用结果。缺少能力、来源不符或内容有歧义时，不得切回另一套解析规则或据此授予许可。原生任务的最终裁决不替代共享前台对评审操作号、历史和修复证据的核对。来源为 `12-28-goal-upstream-review`。

验证：在仓库根目录运行 task pr，含核心解析、Codex 并发与中断及共享前台的跨进程检查。

## 兼容规则 {#compatibility}

1. **只加不改**：加字段、加方法、加命令不升 major；旧插件忽略未知字段。
2. **缺省即可用**：可选字段缺省时，插件必须按零值处理；后端不得用「字段缺失」
   表达与零值不同的语义（`skipped` 缺省 = 未跳过）。
3. **删除或改义才升 major**：删字段、改字段含义、改错误形态、改退出码归属，
   都必须让 `ProtocolVersion` +1，并同步本文。
4. **`--json` 与文本同源**：同一命令两种输出形态的退出码与数据语义必须一致。
5. **不把内部字段当契约**：`context compile` 的 `entries` / `dropped` 等诊断字段
   不在稳定面内；插件需要它们时应显式登记到本文。

验证：人工审阅（兼容规则声明）与 go test ./internal/cli（协议演进断言）。

---

## 契约测试锚点 {#contract-test-anchors}

| 断言 | 测试 |
|---|---|
| `doctor --json` 带 `protocol == 1` | `core/internal/cli/` 的 `TestDoctorJSONReportsProtocol` |
| 成功帧与错误帧都带 `protocol` | `core/internal/cli/` 的 `TestHookServeFramesCarryProtocol` |
| 本文包含当前协议版本与关键命令名 | `core/internal/specrune/` 的 `TestProtocolContractDocument` |
| 常量被误改时文档守卫变红 | 同上：版本号从 `ProtocolVersion` 派生，不写死在测试里 |
| 帧字段被删时桥测试变红 | 同上桥测试按 JSON 键断言，不按 Go 字段断言 |

**变异验证**：删掉 `hookResponse` 的 `Protocol` 字段或本文的一条命令行，对应测试
必须变红；恢复后全绿。只在文档改数字、不改常量同样会红——两者共用一个来源。

验证：go test ./internal/specrune ./internal/cli（本文契约测试锚点表所列断言）；node --test plugins/*/test/*.test.mjs（跨侧行为测试）。
