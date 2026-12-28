# 任务拆分与依赖

> 覆盖复杂任务的拆分判据、`depends_on` 依赖表与 `task next` 取活、父任务 finish 闸门。状态词表与终态语义见 [task-lifecycle.md](./task-lifecycle.md)。

---

## 任务拆分与依赖 {#task-decomposition}

### 背景 {#decomposition-background}

父子任务机制本来就存在，缺的是「什么时候必须拆」的判据，以及「拆完之后父任务怎么收」。原三处空白：创建没有粒度判据、父子链接只表达归属不表达先后、父任务与子任务谁先收尾没有约定。

验证：人工审阅（背景说明）。

### 裁决记录 {#decomposition-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| D1 | 强制力 | **规划期强制闸门**：`task start` 拒放行 | 仅引导靠模型自觉（正是当前问题）；`task create` 硬校验误拦率最高 |
| D2 | 关联表达 | **`depends_on` 依赖表 + `task next` 取活** | 顺序写清单不可机读；全自动 drain 需额外决策；序号表达不了并行与汇聚 |
| D3 | 父任务定位 | **容器**：子任务全部完成才可 `finish`，`--force` 可越；`archive` 独立 | 父子完全独立会使进度与依赖悬空 |
| D4 | 复杂度判据 | **硬阈值 + 强制理由**：验收 > 5 或交付物 > 3 即拒；未超阈值也必须写理由 | 只强制表态不拦跑偏；只数清单一处成形晚且不等于工作量 |
| D5 | 理由落点 | `task.json` 独立字段 `decompose_reason` | 写进 PRD 段落靠正则解析脆弱；只口头确认无痕迹 |

验证：人工审阅（裁决记录）。

### 契约 {#task-decomposition-contract}

#### 数据契约：`task.json` 两个新字段 {#task-decomposition-keys}

`decompose_reason`（string，「不拆的理由」，空串 = 未判定，缺键同此）与 `depends_on`（string[]，本任务依赖的兄弟任务**完整目录名**，不是 slug）。缺键按空值读：老仓库无这两个字段时列表/展示/start 行为与改动前一致，校验不报 problem。只在有值时落键并登记字段顺序白名单；写入通路：`set-decompose` 写理由，`create --parent X --depends-on Y` 一次写完链接与依赖；空理由、依赖指向父任务自己、跨父依赖、无父任务却给依赖都在任何写入之前拒绝。

**复杂度判据**只数结构不数语义：验收标准节的 checkbox 行数与交付物节的列表行数；缺省阈值验收 > 5、交付物 > 3 即判定超限，可被 `task.json.meta.decompose_threshold`（形如 `5/3`）覆盖，写坏退回缺省；标题不存在或内容不是列表 → 计 0、不报错（格式自由不能误拦，代价是压扁验收可绕过阈值，由强制理由与落盘审计兜住）。

同一份明确的验收清单在启动提示与共享 Goal 预览中应得到同样的计数，包括中英文多节、带编号或括注的标题、有序和嵌套复选项。围栏及注释中的示例不计入，也不能提前结束验收节。计数服务于拆分提示，不能取代拆分理由。普通任务容许的模糊排版不因此被拒，Goal 对无法核实的排版仍在授权前说明原因。启动不依赖 Node。前台按 req:guides/agent-plugin-contract#goal-guard 读取同一个核心扫描器生成的正文，自动执行额外要求条目内容和续行归属明确。来源为 `12-27-goal-reliable-resume` 和 `12-28-goal-upstream-review`。

验证：go test ./internal/specrune ./internal/cli（含 `TestOldTaskWithoutNewFieldsBehavesAsBefore`、`TestTaskComplexityGoalAcceptance`、`TestGoalCriteriaParagraphs` 和 `TestGoalCriteriaAmbiguity`）。

#### `task start` 闸门 {#task-decomposition-gate}

按顺序判定，第一条命中即生效：① 已有子任务 → 放行（父做规划不做实现）；② `decompose_reason` 非空 → 放行；③ 超阈值 → 拒，列出超出信号与各自阈值，给「拆分 / 不拆」两条可执行路径；④ 其余 → 拒，只说要先写不拆理由并给具体命令。位置：仓库定位之后（要读任务目录）、会话绑定之前（被拒的 start 不得留指针、不得翻状态）。拒绝是普通 error（退出码 1）不是用法错；`--allow-empty-context` 与本闸门正交。

验证：go test ./internal/cli ./internal/specrune（`TestTaskStartDecompositionGateFourBranches`、`TestTaskStartDecompositionGateLeavesNoSideEffects`）。

#### `task next` 取活 {#task-next-contract}

形态 `specrune task next [<父任务>] [--json]`；无参数时取活跃任务的父任务（活跃任务本身是父任务则取自己）。可开工 ⇔ 处于在手工作状态 ∧ `depends_on` 全部满足（req:task-decomposition#dep-satisfied）∧ 父任务未终结。输出按子任务顺序稳定排序，`--json` 形状为父引用、ready、blocked（含 waitingOn）与 warnings 三段。依赖指向不存在或跨父的任务 → 忽略该依赖并告警（不因脏数据让 agent 卡死），同时由校验硬报。纯读命令：不绑会话、不翻状态、不自动 start（隐式副作用会让 agent 无法控制节奏）。

归档时父任务保留 `children`。活跃目录已经移走，且按完整目录名只能找到一份可读、同父、状态为 `completed` 或 `done` 的归档记录时，`task next` 将其视为已完成的前项，不再告警。目录仍在但缺记录、找不到归档、归属错误、记录无法读取或存在同名歧义时保留告警。已知未完成的依赖仍列入 `waitingOn`。共享 Goal 在有告警时停止，不能通过匹配提示文字自行放行，也不能自动启动下一项。来源为 `12-27-goal-workflow-fit`。

验证：go test ./internal/cli ./internal/specrune（`TestTaskNextListsOnlyReady`、`TestTaskNextWarnsOnDanglingDependency`、`TestNextSubtasks` 系列）。

#### 依赖满足的判据 {#dep-satisfied}

依赖满足 ⇔ 依赖方处于终态（completed / done）。`canceled` 不满足：放弃的切片不算做完，后继依赖它的任务应被人看见并重新判定。这与父任务进度把已归档 canceled 计为完成是两条不同的谓词（前者答能不能往下做，后者答进度条显示多少，req:task-lifecycle#cancel-known-limits 不因此改变）。

验证：go test ./internal/specrune（`TestNextSubtasksDependencyCompleted`、`TestNextSubtasksCanceledDependencyBlocks`）。

#### 父任务 `finish` 闸门 {#task-parent-finish-gate}

父任务存在非终态子任务 → 拒，报错列出未完成子任务与 `--force`；`--force` 越过时在文本与 `--json` 载荷里都带绕闸列表，不静默。判据是终态谓词（canceled 子任务不算完成，与依赖满足同源）；已在活跃树里找不到的子任务（已归档、目录被删）不阻塞——归档搬走时进度就该收敛；无子任务 → 行为不变。

验证：go test ./internal/cli（`TestTaskFinishParentGate`、`TestFinishParentGateRefusalText`）。

#### 依赖表校验：`task validate` 三条追加条款 {#task-depends-on-contract}

指向的任务目录在活跃树里不存在，且不能按 req:task-decomposition#task-next-contract 确认是父任务仍列出的、已完成的唯一同父归档子任务 → problem；指向的不是同一父的兄弟 → problem；依赖成环（DFS，带环路径如 `a -> b -> a`） → problem。已完成的归档前项不再参与活跃树的环检测。悬空边与跨父边不进邻接表（各有自己的条款，混进去只会让环路径出现不存在的节点）。来源为 `12-27-goal-workflow-fit`。

校验已归档的子任务时，父任务也可能已经归档。按完整目录名跨月核实，父任务须同时列出待验项和它所依赖的另一项。父任务仍活跃时，两个子任务可以按任意顺序归档。归档引用与实际读取的任务必须指向同一目录。路径中既有链接又有上级目录时，单看整理后的路径可能误用另一任务的记录。记录缺失、损坏、指向链接或存在同名歧义时，不能据此认定依赖已完成。活跃子任务仍须由活跃父任务确认归档前项。来源为 `12-28-validate-archived-dependencies`。

验证：go test ./internal/specrune ./internal/cli（`TestDependencyProblems`、`TestDependencyProblemsArchivedChild`、`TestFindDependencyCycle`、`TestTaskValidateDependencyClauses`）。

### 重命名与兼容 {#decomposition-compat}

重命名的反向引用重写必须把 `depends_on` 与子任务链接进同一个循环——漏掉它，重命名后依赖静默悬空，校验报「依赖不存在」而没有任何东西提示是重命名造成的；这是本机制最容易漏的一处，单独钉住。盘格式只增字段、不改既有键语义，无版本号提升，不做存量迁移。回滚：新字段读侧按空值兜底；闸门误拦严重时调大阈值（如 `9999/9999`）即热关闭硬阈值层，引导层仍生效。

验证：go test ./internal/specrune（`rename_test.go` 的重命名后依赖仍指向新目录名断言）。

### 正例 / 基例 / 反例 {#decomposition-examples}

- **正例**：先建父任务，再以 `--parent <父目录>` 与 `--depends-on <兄弟目录>` 建子任务；父与子各两次 create、各自有 slug——父是依赖图的根，子的 parent 字段指向它。
- **基例**：未超阈值也要用 `set-decompose` 写理由——阈值只能看见结构，看不见「其实很大但写得很少」；理由落盘是为事后可审计，不是取悦闸门。
- **反例**：用 `depends_on` 表达「同属一个总目标」——两无先后任务互依赖会成环，校验报 problem；正确写法是都挂同一个父任务、依赖留空（并行切片）。反过来用 parent 表达先后也不行（父子链接不保证顺序）。绕过闸门的常见写法：把验收删成 3 条（结构被压平，理由仍空时会被第 4 条拦）；随便写占位理由（字段非空即放行，但理由进展示、审计看得见）。闸门靠「阈值 + 强制理由 + 理由落盘」三层叠，真正兜住的是理由要能被第三个人读懂。

验证：人工审阅（示例说明）。

### 非目标 {#decomposition-non-goals}

不做自动调度器 / 自动 commit / 自动 archive；不引入甘特图或时间估算，不改 slug / 目录命名格式；不迁移存量任务的 `task.json`；不把不拆理由写进 PRD 正文。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#decomposition-guard}

- `core/internal/specrune/decompose_test.go`：标题缺失计 0、checkbox 与普通列表区分、阈值覆盖与写坏退回缺省、依赖满足对 canceled 返回 false、取活的 ready / blocked / 脏依赖告警、环路径。
- `core/internal/specrune/rename_test.go`：重命名后 `depends_on` 指向新目录名。
- `core/internal/cli/task_decompose_test.go`：四条 start 闸门分支、`set-decompose` 空理由与 requireRepo 之前校验、`task next` 文本与 `--json` 形状、父任务 finish 闸门与 `--force` 的 bypassed、校验三条条款退出码、老任务目录行为不变。
- `core/internal/cli/json_style_test.go` 的检查点表逐条登记新增 `--json` 出口。

验证：go test ./internal/specrune ./internal/cli（`TestTaskStartDecompositionGateFourBranches`、`TestTaskSetDecomposeWritesReason`、`TestTaskNextListsOnlyReady`、`TestTaskFinishParentGate`、`TestTaskValidateDependencyClauses`、`TestFindDependencyCycle`）。
