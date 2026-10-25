# 设计：复杂任务拆分机制

## 架构与边界

改动分两层，**判据同源**（同一个函数算出信号，引导面只负责让 agent 提前满足它）：

```
PRD 正文（## 验收标准 / ## 交付物）
        │  解析
        ▼
trellis.TaskComplexity(prd)  ──> {AcceptanceCount, DeliverableCount, Threshold, Over}
        │
        ├──> task start 闸门（cli/task.go）
        └──> task validate 追加条款（trellis/validate.go）
        ▲
        │ 引导
.agents/skills/specrune-brainstorm/SKILL.md + workflow 模板
```

新增/修改的实体：

| 层 | 位置 | 职责 |
|---|---|---|
| 判定 | `trellis/decompose.go`（新） | 解析 PRD 结构化信号；判定是否超阈值 |
| 存储 | `task.json` 新字段 | `decompose_reason`、`depends_on` |
| 查询 | `trellis/GateSubtask`、`NextSubtasks`（新） | 「可开工的子任务」集合 |
| CLI | `task next`（新）、`task create --depends-on`、`task start` 闸门、`task finish --force`、`task validate` 条款 | 对外动作 |
| 引导 | brainstorm skill、native/tdd 模板、`task help`、`cli-commands.md` | 与代码闸门同一提交 |

## 数据契约

`task.json` 新增两个字段，缺省视为空值：

```json
{
  "decompose_reason": "单文件改动，三条验收都在同一个 CLI 分支内",
  "depends_on": ["10-25-task-decomposition-schema", "10-25-task-decomposition-gate"]
}
```

- `decompose_reason`：字符串。空 = 未判定。写了即「显式声明不拆」。
- `depends_on`：字符串数组，元素是**兄弟任务目录名**（如 `10-25-foo`），不是 slug。与 `parent`/`children` 存完整目录名的既有约定一致（`rename.go:15` 已把这条钉死）。
- 老仓库无这两个字段 → 读为空值，所有命令行为与改动前一致；`validate` 不因此报 problem。

## 复杂度判据

`TaskComplexity` 只数**结构，不数语义**：

| 信号 | 解析规则 |
|---|---|
| AcceptanceCount | PRD 里 `## 验收标准`（或 `## Acceptance Criteria`）下一个段落的 checkbox 行（`- [ ]` / `- [x]`）条数 |
| DeliverableCount | `## 交付物`（或 `## Deliverables`）下的列表行条数 |

默认阈值（写死在 `decompose.go`，可被 `task.json.meta.decompose_threshold` 覆盖）：

- 验收标准 > **5** 条
- 交付物 > **3** 个

任一超出 → `Over = true`。

解析失败（标题不存在、内容不是列表）→ 计 0，**不报错**。这是有意的：闸门不能因为 PRD 格式自由就误拦。

## 闸门语义

### `task start`

按顺序判定，第一条命中即拒：

| # | 条件 | 结果 |
|---|---|---|
| 1 | 已有子任务 | 放行（父做规划，不做实现） |
| 2 | `decompose_reason` 非空 | 放行 |
| 3 | `Over` | 拒：报错列出超出的信号与各自阈值，给两条路径 |
| 4 | 其余 | 拒：报错只说「先写不拆理由」，给 `task set-meta` 或 `--decompose-reason` 具体命令 |

拒绝文案必须可执行（req:cli-contract#cli-discovery-contract）：

```
拒绝开始：10-25-foo 未通过拆分判定
  验收标准 8 条（阈值 5），交付物 4 个（阈值 3）
  两条路径：
    拆分:  specrune task create "<子标题>" --slug <S> --description "<描述>" --parent 10-25-foo
            （无关联的切片不加 --parent，各自独立）
    不拆:  specrune task set-decompose 10-25-foo "<为什么可以一个任务做完>"
```

`--allow-empty-context` 与本闸门正交：两者都在时各自独立判定，任一不过即拒。

### `task finish`

- 任务有子任务且**存在非终态且非 canceled** 的子任务 → 拒，报错列出未完成的子任务与 `--force` 路径。
- `--force` 越过时在 stdout 与 `--json` 载荷里都带上 `bypassed: [<子任务>...]`，不静默。
- 无子任务 → 行为不变。

### `task next`

```
specrune task next [<父任务>] [--json]
```

- 无参数：取当前会话活跃任务的父任务；活跃任务自身是父任务则取自己；都不是则报错。
- 返回：该父任务下 `IsActiveTask(status)` 为真、且 `depends_on` 全部达到 `<id>#dep-satisfied` 的子任务。
- `depends_on` 里指向不存在或跨父的任务 → **忽略该依赖并告警**（不因脏数据让 agent 卡死），同时由 `validate` 硬报。
- 输出按 `children` 顺序稳定排序，`--json` 形状：`{"parent": "...", "ready": [{"ref": "...", "title": "...", "status": "..."}], "blocked": [{"ref": "...", "waitingOn": [...]}], "warnings": [...]}`。

### `task validate` 追加条款

在既有 `ValidateProject` 的 problems 里加三条：

1. `depends_on` 指向的任务目录不存在 → problem
2. `depends_on` 指向的任务不是同一父的兄弟 → problem
3. 依赖成环（DFS） → problem，列出环路径

## 依赖满足的定义 {#dep-satisfied}

> 依赖 `<id>` 满足 ⇔ `<id>` 处于 `IsTerminalStatus`（`completed` / `done`）。

`canceled` **不满足**。理由与 D3 一致：放弃的切片不算做完，后继任务若依赖它就应当被人看见并重新判定，而不是自动放行。这与 `ChildrenProgress` 把已归档 `canceled` 计为完成是**两条不同的谓词**（前者答「能不能往下做」，后者答「进度条显示多少」），req:task-lifecycle#cancel-known-limits 的边界不因此改变。

## 引导面改动

- `.agents/skills/specrune-brainstorm/SKILL.md`：Planning flow 第 1 步之后插入「拆分判定」子步；Preconditions 的 `task create` 示例补 `--parent` / `--depends-on`；Artifact rules 的 `prd.md` 条目要求 `## 验收标准` 与 `## 交付物` 两个可解析标题。
- workflow 模板（native / tdd）：`no_task` 与 1.0 步骤里出现拆分判定的问句。
- `task help` / 根帮助 / `.specrune/spec/cli-commands.md`：补 `task next`、`task set-decompose`、`task create --depends-on`、`task finish --force`。
- 安装副本（`.agents/skills/...`）与模板同提交更新（先例 dd7a5b7）。

## 兼容与迁移

- 盘格式只增字段，不改既有字段语义；`store.go:47` 的字段白名单需登记 `depends_on`。
- `rename.go:143` 遍历 `children` / `subtasks` 重写完整目录名，**必须同步覆盖 `depends_on`**，否则重命名后依赖悬空。这是本设计里最容易漏的一处。
- 无 schema 版本号提升，不做存量迁移。

## 备选方案

**不做代码闸门，只改 skill 与模板。** 否决。用户要解决的正是「模型一路做下去」；只改文档等于把拦截责任交还给被拦截的对象。

**在 `task create` 时校验。** 否决（D1）。创建瞬间只有标题和一句话描述，信号数为 0，任何阈值都不可靠。

**依赖关系用平级 `blocks` / `blockedBy` 双向边。** 否决（D2）。双向边要维护两份真相，删除与归档都要同步两边；单向 `depends_on` 加 DFS 校验就能覆盖全部场景。

**依赖用子任务 slug 而非完整目录名。** 否决。与本仓既有约定不一致——`rename.go:15` 明确记着 `parent`/`children` 存的是完整目录名，混用会让重命名逻辑分叉。

**把「不拆的理由」写进 PRD 段落。** 否决（D5）。markdown 结构解析脆弱，agent 重写 PRD 时容易碰坏；`task.json` 字段可机读、可被 `doctor` 检查。

**`task next` 顺带自动 `task start`。** 否决。start 会改会话绑定，隐式副作用让 agent 无法在循环里控制节奏。

## 回滚考量

- 新增字段无效化即可（读侧已按空值兜底），代码回滚不需数据回滚。
- 闸门若误拦严重：`meta.decompose_threshold` 调大到不可能触发，即可在不发版的情况下关闭硬阈值层；引导层仍生效。
- `task next` 是纯读命令，失败不影响任何写路径。
