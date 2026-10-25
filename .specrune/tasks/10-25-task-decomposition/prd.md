# 复杂任务拆分机制

## 目标与价值

创建任务时，如果需求过大，**必须**先拆成多个任务再做，而不是开一个大任务硬做：

- **有关联** → 父子任务（父承载总目标与依赖图，子承载可独立实现验收的切片）
- **无关联** → 彼此独立的平级任务（不加父子链接，只共享同一来源）

价值：单个任务的 PRD/范围足够小，实现 agent 不会因为需求过大跑偏；关联信息（谁依赖谁、谁先做）落成机器可读的数据，agent 才能自主迭代。

## 已确认事实（现状）

| 事实 | 证据 |
|---|---|
| 父子关系机制**已经存在**：`task create --parent`、`task add-subtask`、`task remove-subtask`、`task.json` 的 `parent`/`children`、`[n/m done]` 进度、归档时解链 | `.specrune/spec/task-lifecycle.md`；`core/internal/trellis/ops.go:66` `LinkSubtask` |
| 改挂已有父任务的子会被**拒绝**（需先 remove-subtask），不是静默改挂 | `ops.go:84-96`；`core/internal/trellis/task_lifecycle_fix_test.go:121` |
| 父子链接只表达**归属**，不表达**先后**：没有任何字段能说「A 做完才做 B」 | `task.json` 无依赖字段；`task.go:299` `ChildrenProgress` 只算完成数 |
| `task validate` 已是非零退出码的闸门形状（problems 非空 → exit 1，`--json` 也是） | `core/internal/cli/task.go:1054` |
| 引导面（brainstorm skill、workflow 模板、task 帮助）**没有任何**「什么时候该拆、怎么拆、拆完父任务怎么收」的规则 | `.agents/skills/specrune-brainstorm/SKILL.md` 无「拆分/粒度/父任务」字样 |
| 现存任务几乎不用父子链接 → 拆分不是能力缺口，是**流程与判据缺口** | 活跃任务列表无嵌套 |

## 已定决策

### D1 姿态 = 规划期强制闸门

brainstorm 规划期必须判定「是否拆分」；超阈值时 `task start` 拒放行，除非已拆成子任务或显式声明不拆的理由。

- 否决：仅提供引导（靠模型自觉，正是当前问题）；`task create` 时硬校验（创建瞬间信息最少，误拦率最高）。
- 已接受的代价：多一道用户必须表态的关口；判据写错会误拦简单任务。

### D2 关联表达 = 依赖表 + `task next` 取活

子任务的先后落成机器可读的依赖列表；新增「现在哪些子任务可开工」的查询动作，支撑 agent 的自主迭代循环（next → start → 实现 → finish → next）。

- 否决：只靠父子链 + 顺序写进父清单（不可机读，agent 判断不了先做哪个）；全自动 `drain` 命令（多一个大命令，自动 commit/archive 需额外决策）；只按顺序取下一个（表达不了并行与「c 要等 a 和 b」）；只加序号字段（形状不够，同上）。
- 已接受的代价：新字段 + 盘格式变更 + 无环校验。
- 未做：不做自动调度器（`task start` 仍需显式调用），不自动 commit / archive。

### D3 父任务 = 容器

父承载目标、拆分理由、验收总纲与依赖图；子任务全部完成后父才可 `finish`，否则拒绝（`--force` 可越）。`archive` 仍允许单独做——清指针与移目录是会话收尾动作，与「做完没有」是两件不同的事（req:task-lifecycle#terminal-contract 的核心不变量）。

- 否决：父子完全独立（父先走则进度条与依赖表悬空，回溯不知道子任务属于谁）；父任务不可单独存在（探索型需求开头不知道要拆几块）。
- 边界：`canceled` 的子任务**不计入**「子任务全部完成」——放弃的切片不算做完。

### D4 判据 = 阈值 + 强制记录理由

两层叠加：

1. **硬阈值**：数 PRD 里的结构化信号，超阈值即拒，除非已挂上子任务。信号取**验收条目数**与**交付物数**。
2. **强制理由**：未超阈值也必须写「不拆的理由」，否则 `task start` 同样拒放行。

- 否决：只要强制表态、不设阈值（不拦跑偏，只把跑偏变成显式决定）；只数 `implement.jsonl` 条数（清单在规划尾部才成形，拦得晚，且条数不等于工作量）；只数验收标准（单一信号易被改写）。
- 已接受的代价：把大需求压缩成一两条验收标准就能绕过门槛——这是可预期的规避路径，靠硬阈值 + 强制理由 + 事后审计（理由落盘）双层兜住，不追求无漏洞。

### D5 理由落点 = `task.json` 独立字段

「不拆的理由」写进 `task.json` 的独立字段，`task show` / `task list` 能回声，doctor 能查空。可机读、可审计、不污染 PRD 正文。

- 否决：写进 PRD 的固定段落（正则解析 markdown 脆弱，agent 改写 PRD 时容易碰坏）；不落盘只口头确认（无痕迹，事后不知道当初为何不拆）。

## 需求

### R1 拆分的规划规则（引导面）

brainstorm skill 的规划流新增一步「拆分判定」：在写 PRD 前先判断需求是否可作为一个任务做完；需要拆时先建父任务，再建子任务并挂链、写依赖。

- 无关联的切片 → 不做父子链接，各自独立
- 有关联的切片 → 同样挂父任务，同时在依赖表里写明先后

### R2 `task.json` 新字段

- `decompose_reason`：不拆的理由（字符串，空 = 未判定）
- `depends_on`：本任务依赖的兄弟任务目录名列表
- 老仓库无这两个字段时按「未判定 / 无依赖」读，不前向兼容性报错

### R3 `task next` 查询动作

列出当前可开工的子任务：状态为 planning/in_progress、全部依赖已完成、父任务未终结。带 `--json`。

### R4 `task start` 闸门

- 超阈值且无子任务且无 `decompose_reason` → 拒绝，报错文案给出拆与不拆两条可执行路径
- 未超阈值但 `decompose_reason` 为空 → 同样拒绝
- 有子任务的父任务 → 放行（父做规划不做实现）

### R5 父任务 `finish` 闸门

子任务未全部完成（终态或 canceled）时 `task finish` 拒绝，`--force` 可越，并在输出里说明越过了什么。

### R6 依赖表校验

`task validate` 增加：依赖指向不存在的任务、依赖不是同一父下的兄弟、依赖成环，三者都报 problem。

## 验收标准

- [ ] brainstorm skill 与 workflow 模板都能引导 agent 在建任务时做拆分判定，示例里同时出现「拆父子」与「独立多任务」两种形态
- [ ] `task create --parent X --depends-on Y` 能一次写完父子链接与依赖
- [ ] `task validate` 对悬空/跨父/成环依赖各报一条 problem，退出码 1
- [ ] 超阈值无子任务无理由时 `task start` 退出码非零，报错含拆与不拆两条路径
- [ ] 未超阈值但 `decompose_reason` 为空时 `task start` 同样拒绝
- [ ] 写了 `decompose_reason` 的任务 `task start` 放行，`task show` 能回声该理由
- [ ] 子任务未完成时父任务 `task finish` 拒绝；全部完成后放行；`--force` 越过时输出说明
- [ ] `task next` 在给定依赖图下只返回依赖已满足的计划中子任务，`--json` 形状稳定
- [ ] 不含新字段的老任务目录，`task list` / `task show` / `task start` 行为与改动前一致
- [ ] `rename` 重命名后 `depends_on` 里的目录名同步更新，依赖不悬空

## 风险

| 风险 | 处置 |
|---|---|
| 阈值误拦简单任务 | 阈值可配置（`task set-meta` 或 `.specrune/config`），且报错文案明说如何绕过 |
| 依赖表与父子链指向不同父 | `validate` 硬报，`task next` 忽略并告警 |
| 父任务容器化后，单子任务的常见形态多一层壳 | 允许无子任务的任务正常走完全流程，闸门只看阈值 |
| 引导面与代码闸门不一致（文档说拆、代码不拦） | 同一提交落地，spec 里写明两侧判据同源 |

## Out of Scope

- 不做自动调度器 / 自动 commit / 自动 archive
- 不引入甘特图或时间估算
- 不改 slug / 目录命名格式
- 不迁移存量任务的 task.json（读取时补默认值即可）
- 不为 fork 客户端改代码

## Open Questions

（已在 D1–D5 收口，无阻塞项）
