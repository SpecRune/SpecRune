# 任务拆分与依赖

> 覆盖复杂任务的拆分判据、`depends_on` 依赖表与 `task next` 取活、父任务 finish 闸门。
> 状态词表与终态语义见 [task-lifecycle.md](./task-lifecycle.md)。

---

## 任务拆分与依赖 {#task-decomposition}

### 背景 {#decomposition-background}

父子任务机制本来就存在（`task create --parent` / `add-subtask` / `[n/m done]` / 归档解链），
缺的是**什么时候必须拆**的判据，以及「拆完之后父任务怎么收」。结果是需求越大越没人拆：
agent 一路做下去跑偏，等到发现时 PRD 与实现已经对不上。

原来这三处都是空白：任务创建没有粒度判据（D1），父子链接只表达**归属**不表达**先后**
（D2，`task.json` 里没有任何字段能说「A 做完才做 B」），父任务与子任务谁先收尾没有约定
（D3）。本节把三者一次收口。

### 裁决记录 {#decomposition-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| D1 | 强制力 | **规划期强制闸门**：`task start` 拒放行 | 仅提供引导（靠模型自觉，正是当前问题）；`task create` 时硬校验（创建瞬间信息最少，误拦率最高）。代价：多一道须表态的关口 |
| D2 | 关联表达 | **`depends_on` 依赖表 + `task next` 取活** | 顺序写进父清单（不可机读）；全自动 `drain`（自动 commit/archive 需额外决策）；只加序号（表达不了并行与「c 等 a 与 b」） |
| D3 | 父任务定位 | **容器**：子任务全部完成才可 `finish`，`--force` 可越；`archive` 仍独立 | 父子完全独立（父先走则进度与依赖悬空）。边界：`canceled` 的子任务不计入「全部完成」 |
| D4 | 复杂度判据 | **硬阈值 + 强制理由**：验收 > 5 或交付物 > 3 即拒；未超阈值也必须写理由 | 只强制表态（不拦跑偏）；只数 `implement.jsonl`（成形晚且不等于工作量） |
| D5 | 理由落点 | `task.json` 独立字段 `decompose_reason` | 写进 PRD 固定段落（正则解析 markdown 脆弱）；只口头确认（无痕迹） |

### 契约 {#task-decomposition-contract}

#### 数据契约：`task.json` 两个新字段 {#task-decomposition-keys}

| 键 | 类型 | 语义 |
|---|---|---|
| `decompose_reason` | string | 「不拆的理由」；空串 = **未判定**（缺键同此） |
| `depends_on` | string[] | 本任务依赖的**兄弟任务目录名**（如 `10-25-foo`，不是 slug） |

- 缺键按空值读：老仓库无这两个字段时，`task list` / `task show` / `task start` 行为与改动前一致，
  `validate` 不因此报 problem。
- `depends_on` 与 `parent` / `children` 同一约定——存**完整目录名**。混用 slug 会让重命名逻辑分叉。
- 新建任务**只在有依赖时**落 `depends_on` 键；`decompose_reason` 只在 `set-decompose` 写入时出现。
  两者都登记在 `taskFieldOrder` 白名单里，避免被当成未知字段排到文件末尾。
- 写入通路：`set-decompose` 写理由；`create --parent X --depends-on Y` 一次写完父子链接与依赖。
  空理由、依赖指向父任务自己、依赖跨父、无 `--parent` 却给 `--depends-on` 都在任何写入之前拒绝。

**复杂度判据（`trellis.TaskComplexity`）**

- 只数结构，不数语义：`## 验收标准` / `## Acceptance Criteria` 下的 checkbox 行数
  （`- [ ]` / `- [x]`），`## 交付物` / `## Deliverables` 下的列表行数。
- 缺省阈值 **验收 > 5**、**交付物 > 3**，任一超出即 `Over`。可被
  `task.json.meta.decompose_threshold`（形如 `5/3`）覆盖；写坏退回缺省。
- 标题不存在或内容不是列表 → 计 0、**不报错**。PRD 格式自由，闸门不能因此误拦；
  代价是「把大需求压成一两条验收标准」可以绕过阈值——由强制理由与理由落盘可审计兜住。

#### `task start` 闸门 {#task-decomposition-gate}

按顺序判定，第一条命中即生效：

| # | 条件 | 结果 |
|---|---|---|
| 1 | 已有子任务 | 放行（父做规划，不做实现） |
| 2 | `decompose_reason` 非空 | 放行 |
| 3 | 超阈值 | 拒：列出超出的信号与各自阈值，给「拆分 / 不拆」两条可执行路径 |
| 4 | 其余 | 拒：只说「先写不拆理由」，给 `task set-decompose` 的具体命令 |

- 位置：`requireRepo` **之后**（要读任务目录），会话绑定**之前**（被拒的 start 不得留指针、不得翻状态）。
- 退出码：拒绝是普通 error → **1**，不是用法错（2）。
- `--allow-empty-context` 与本闸门正交：两者各自判定，任一不过即拒。

#### `task next` 取活 {#task-next-contract}

- 形态：`specrune task next [<父任务>] [--json]`。无参数时取活跃任务的父任务（活跃任务本身是父任务则取自己）。
- 可开工 ⇔ `IsActiveTask(status)` ∧ `depends_on` 全部达到 req:task-decomposition#dep-satisfied ∧ 父任务未终结。
- 输出按 `children` 顺序稳定排序；`--json` 形状：
  `{"parent": "...", "ready": [{"ref","title","status"}], "blocked": [{"ref","title","status","waitingOn": [...]}], "warnings": [...]}`。
- 依赖指向不存在或跨父的任务 → **忽略该依赖并告警**（不因脏数据让 agent 卡死），同时由 `validate` 硬报。
- 纯读命令：不绑会话、不翻转状态、不自动 `start`——隐式副作用会让 agent 无法控制循环节奏。

#### 依赖满足的判据 {#dep-satisfied}

> 依赖 `<id>` 满足 ⇔ `<id>` 处于 `IsTerminalStatus`（`completed` / `done`）。

`canceled` **不满足**：放弃的切片不算做完，后继任务若依赖它就应当被人看见并重新判定。
这与 `ChildrenProgress` 把已归档 `canceled` 计为完成是**两条不同的谓词**——前者答「能不能往下做」，
后者答「进度条显示多少」，req:task-lifecycle#cancel-known-limits 的边界不因此改变。

#### 父任务 `finish` 闸门 {#task-parent-finish-gate}

- 父任务（`children` 非空）存在**非终态**子任务 → 拒，报错列出未完成的子任务与 `--force`。
- `--force` 越过时在 stdout 与 `--json` 载荷里都带 `bypassed: [<子任务>...]`，不静默。
- 判据是 `IsTerminalStatus`：`canceled` 子任务不算完成（与 req:task-decomposition#dep-satisfied 同源）。
- 已在活跃树里找不到的子任务（已归档、目录被删）不阻塞：归档是会话收尾动作，它搬走时进度就该收敛。
- 无子任务 → 行为不变。

#### 依赖表校验：`task validate` 三条追加条款 {#task-depends-on-contract}

1. `depends_on` 指向的任务目录在活跃树里不存在 → problem。
2. `depends_on` 指向的任务**不是同一父的兄弟** → problem（父子两侧各看到一次，文本相同）。
3. 依赖成环（DFS，从任一节点起报同一条路径） → problem，带环路径如 `a -> b -> a`。

悬空边与跨父边**不进邻接表**：它们各有自己的条款，混进去只会让环路径出现不存在的节点。

### 重命名与兼容 {#decomposition-compat}

- `planBackrefs` 遍历 `children` / `subtasks` 重写完整目录名，**`depends_on` 进同一个循环**。
  漏掉它，重命名后依赖会静默悬空——`validate` 报「依赖不存在」，而没有任何东西提示是重命名造成的。
  这是本机制最容易漏的一处，`rename_test.go` 单独钉住。
- 盘格式只增字段、不改既有键语义；无 schema 版本号提升，不做存量迁移。
- 回滚：新字段无效化即可（读侧按空值兜底）；闸门误拦严重时把 `meta.decompose_threshold`
  调大到不可能触发（如 `9999/9999`），硬阈值层即热关闭，引导层仍生效。

### 正例 / 基例 / 反例 {#decomposition-examples}

**正例**——拆分后建子任务并声明依赖：

```bash
specrune task create "prd 解析" --slug dec-schema --description "..." --parent 10-25-big
specrune task create "start 闸门" --slug dec-gate --description "..." --parent 10-25-big \
  --depends-on 10-25-dec-schema
```

父任务与子任务**两次 create、各自有 slug**：父不是「一个任务改三次名字」，
它是依赖图的根，子任务的 `parent` 字段指向它的目录名。

**基例**——必须写理由的任务：

```bash
specrune task set-decompose 10-25-small "单文件改动，三条验收都在同一个 CLI 分支内"
```

未超阈值也要写：阈值只能看见**结构**，看不见「其实很大但写得很少」。
理由落盘是为了事后能审计，不是为了取悦闸门。

**反例**——用 `depends_on` 表达「同属一个总目标」：

```text
错：两个无先后的任务互相 depends_on —— 成环，validate 报 problem
对：它们都 --parent 到同一个父任务，depends_on 留空（并行切片）
```

`depends_on` 只表达**阻塞**（A 不完成 B 不能开工）。想表达「同属一个总目标」
用 `parent`。反过来用 `parent` 表达先后也不行：父子链接不保证顺序。

**反例**——绕过闸门的两种常见写法：

```text
错1：把 8 条验收删成 3 条再 start —— 结构信号被压平，理由仍为空时会被第 4 条拦
错2：随便写一句「不拆」占位 —— 字段非空即放行，但理由进 task show，审计时看得见
```

闸门靠「阈值 + 强制理由 + 理由落盘」三层叠，不追求无漏洞；
真正能兜住的是理由要能被第三个人读懂。

### 非目标 {#decomposition-non-goals}

- 不做自动调度器 / 自动 commit / 自动 archive。
- 不引入甘特图或时间估算，不改 slug / 目录命名格式。
- 不迁移存量任务的 `task.json`。
- 不把「不拆的理由」写进 PRD 正文（D5）。

### 守护机制 {#decomposition-guard}

- `internal/trellis/decompose_test.go`：标题缺失计 0、checkbox 与普通列表区分、
  阈值覆盖与写坏退回缺省、`DepSatisfied` 对 `canceled` 返回 false、`NextSubtasks` 的
  ready / blocked / 脏依赖告警、`FindDependencyCycle` 的环路径。
- `internal/trellis/rename_test.go`：重命名后 `depends_on` 指向新目录名，不悬空。
- `internal/cli/task_decompose_test.go`：四条 `task start` 闸门分支、`set-decompose` 的
  空理由与 requireRepo 之前校验、`task next` 的文本与 `--json` 形状、父任务 `finish` 闸门与
  `--force` 的 `bypassed`、`validate` 三条条款的退出码、老任务目录行为不变。
- `internal/cli/json_style_test.go` 的 `jsonCheckpoints` 表逐条登记新增的 `--json` 出口。

