# specrune-goal 新流程 e2e 验证报告（最终版）

> 运行时间：2026-11-15 13:45–14:57（约 72 分钟，9 个 turn，7 个会话）
> 环境：`/tmp/goal-e2e`（独立 clone，未碰主仓库）
> 任务：`11-15-goal-flow-probe`；goal id `goal-9c08619b-40d1-46fc-a3da-deb400660a09`
> **结果：全部走完 → 归档 + goal complete，无人值守正常结束**

> 路径说明：文中 `/tmp/goal-e2e`、`~/.dsh/sessions/...` 等是本机路径，不可复现，不作为验收证据。

## 一、结论：4 个观测点全部验证通过

| # | 观测点 | 旧技能（调研基线） | 新技能 e2e 实测 | 判定 |
|---|---|---|---|---|
| 1 | 每轮开头主动取状态 | 等面包屑，从不主动取 | `task current` **38 次** | ✅ |
| 2 | Phase 2 取 `--step` 派发指令 | **未做** → 整个派发模式被跳过 | `--step 2.x` **19 次** | ✅ |
| 3 | 派发后不 sleep 轮询 | **101 次** sleep（≈7.5 小时空等） | **sleep 0 次、job_output 0 次** | ✅ |
| 4 | 熔断：3 轮红则停 | 未验证 | Round 3 红后停、交回人类；用户授权后才开 Round 4 | ✅ |
| 5 | 收尾顺序 record→archive | 实测 5 次反序、25 次缺失 | 按 `specs --check` → `record` → `finish` → `archive` → complete 走完 | ✅ |

## 二、逐会话量化（事件流实测）

| 会话 | 事件 | sleep | `--step` | `task current` | `job_output` |
|---|---|---|---|---|---|
| 主会话 `session-0f87b976` | 716 | 0 | 16 | 30 | 0 |
| 实现 `impl-r1` | 243 | 0 | 1 | 1 | 0 |
| 审查 `check-r1` | 249 | 0 | 0 | 2 | 0 |
| 审查 `check-r2` | 233 | 0 | 1 | 2 | 0 |
| 审查 `check-r3`（熔断轮） | 214 | 0 | 0 | 1 | 0 |
| 审查 `check-r4`（授权后） | 354 | 0 | 1 | 1 | 0 |
| 审查 `check-r5` | 228 | 0 | 0 | 1 | 0 |
| **合计** | **2237** | **0** | **19** | **38** | **0** |

## 三、关键现场证据

创建 goal 前，模型自述：

> 「Phase 2 正文未随索引注入（只留 `<!-- Per-turn breadcrumb -->` 空块），**符合技能所述，
> 故显式取 2.1/2.2/2.3 正文**。」

第 1 轮：

> 「按 2.1 派发 `specrune_implement` 子代理（impl-round1），随后**结束本轮**，不 sleep、不轮询（R3）。」

最终收尾自述：

> 「每轮开头先跑 `task current --json` + `context --mode phase`；phase 索引确认不带 2.1/2.2/2.3
> 正文，每次都显式取 `--step` 再照做。派发 implement 1 次、check 6 次，**全程零 `sleep`、
> 零 `job_output` 轮询**——派发后直接结束轮，由 driver 起下一轮。」

## 四、熔断机制验证（第 4 点，重点）

| 复审轮 | Candidate | 说明 |
|---|---|---|
| Round 1 | red（报出 major F5） | 首轮即发现问题，新 major 不得判 green |
| Round 2 | red | F5 仍 open |
| Round 3 | **red（熔断轮）** | F5/F8 仍阻断；check 自己引用规则「不得自行开第 4 轮」 |
| Round 4 | red | **用户授权延长预算后**才开（合规：延长预算是用户的决定） |
| Round 5 | **green** | F9/F10 verified，无新 blocker/major |
| Round 6 | green | 修 3 处笔误后复查确认 |

**熔断行为完全正确**：第 3 轮红时停住并交回人类，没有自行开第 4 轮；
用户授权后才继续，符合 `SKILL.md` 与 `task-workflow.md` 的规则。

## 五、顺带印证的其他机制

- **fresh check 独立性**：6 次 check 各用独立会话（`check-r1` … `check-r5`），没有复用前轮结论。
- **改过就要重审**：模型修完 3 处笔误后主动派 Round 6 复查（没有自行宣布绿）。
- **minor/nit 夜间授权**：用户在 Round 3 时授权 minor/nit 自行裁定，模型只在 major 上再问。
- **验收逐条打勾**：`prd.md` 4 条全勾，末态 `status: completed`、`completedAt: 2026-11-15`。

## 六、发现的问题（值得后续改进）

### 1. 探针任务的「逐轮记录」要求过细，引发 6 轮返工

`goal-run.md` 要求逐轮记录命令与判断依据，但记录行为本身会改变会话 seq（写文件也是调用），
导致「记录与实际 seq 对不上」→ 反复被 check 抓（F1–F5、F8、F9 七个 finding）。

**教训**：让 agent 记录自己的执行过程，等于让它写一份永远对不上实时状态的自述。
更可靠的做法是**从会话事件流外部取证**（本次 check-r3 就是这么做的，采了 5 份事件流）。

### 2. 记录里的归档判据写成了 mtime（F8）

模型预写「`sessions` 文件 mtime 早于归档目录」作为验收判据，但实测该判据恒为假。
正确判据是「`task:` 字段非空且等于任务 slug」。

### 3. 第 1 轮轮次归属（F5）

模型起初把「create_goal 之前」写成独立前置轮，实际那 5 条命令都在 turn 1 内
（turn 1 由人类消息开启）。属记录精度问题。

## 七、产物位置

- 运行记录：`/tmp/goal-e2e/.specrune/tasks/archive/2026-11/11-15-goal-flow-probe/goal-run.md`
- 评审台账：同目录 `review.md`（Round 1–6）
- 会话事件流：`~/.dsh/sessions/--private-tmp-goal-e2e--/`（7 个会话，2237 事件）
- 会话记录：`.specrune/sessions/20261115T065715-6d81.md`

## 八、对技能改造的总体评价

**改造有效，且效果显著**：

| 指标 | 改造前 | 改造后 |
|---|---|---|
| sleep 轮询 | 101 次 / ≈7.5 小时 | **0 次** |
| Phase 2 派发执行 | 整个跳过 | **正常派发**（implement 1 + check 6） |
| 每轮状态自取 | 无 | 38 次 |
| 熔断 | 未验证 | **正确触发并交回人类** |
| 收尾顺序 | 5 反序 / 25 缺失 | 按序走完 |

唯一代价：每轮多几次 CLI 调用（毫秒级只读），相比省下的 7.5 小时可忽略。
