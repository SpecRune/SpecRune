# 压缩规范文件，给上下文注入预算留出余量

## 目标

让接近注入预算上限的规范文件恢复结构性余量，使后续规范演进不再撞上「加了内容就静默被截断」的墙。

**这不是新问题，本仓已有成法**：`runtime-artifact-example.md` 即「从 `consistency.md` 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改」；`cli-contract.md:177` 也有 2026-09-27 的拆分说明。本任务按同一成法办理。

## 确认事实（2026-10-11 实测）

**预算三档**（`core/internal/trellis/config.go:17-19`，可经 `context_injection.*` 覆盖）：

| 档 | 默认值 | 适用 |
|---|---|---|
| `max_file_bytes` | **32768** | 单个规范文件——闸门查的就是这一档 |
| `max_artifact_bytes` | 65536 | 任务产物（prd/design/implement.md） |
| `max_total_bytes` | **131072** | 一次注入的**总量** |

**失败模式是静默的**：闸门 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`speccheck_gate_test.go:192`）判据与运行时注入预算同源（`context.go:877 materializeFile`，`:910-912` 处 `cap = maxFile`，产物走 `maxArtifact`）。超限不会报错——**该文件在注入时被截断，超出部分对子代理不可见**，规范写了等于没写。

**现状**：36 个规范文件，0 个超限，**6 个余量不足 1 KB**：

| 文件 | 字节 | 余量 |
|---|---|---|
| `backend/injection-chain.md` | 32676 | **92 B** |
| `backend/cli-command-surface.md` | 32652 | **116 B** |
| `requirements/injection-chain.md` | 32649 | **119 B** |
| `requirements/sessions-memory.md` | 32596 | **172 B** |
| `requirements/engineering.md` | 32466 | **302 B** |
| `requirements/task-lifecycle.md` | 32233 | **535 B** |

**本会话已被迫压缩三次**：`0bdc4cb`（我改 `cli-command-surface.md` 时撞线）、Task 6 实现与审查各一次。每次都是「先撞线、再回头补压缩」，是明确的跑步机。

## 需求

1. **恢复结构性余量**：上表 6 个文件各压到**余量 ≥ 2 KB**（即 < 30720 B）。选 2 KB 而非「刚好够用」：本会话三次触顶的增量都在 100–1800 B 量级，2 KB 能吸收一次正常演进。

2. **按主题纯搬运拆分，不删语义**：沿用既有成法——把能独立成题的小节整体搬进新文件，**判据与语义一字未改**，原位置留 `req:<新文件>#<slug>` 指针（`consistency.md:114` 的形态）。**不得为省字节删掉仍在生效的契约**；只允许搬走或归档**已被取代/纯历史**的内容。

3. **引用完整性**：搬动小节会改变它的 `req:<file>#<slug>` 归属。必须找出全仓所有指向被搬 slug 的引用并更新；两处都要留交叉引用。**这是本任务风险最高的一步**——漏改引用会让规范树静默断链。

4. **索引同步**：新增文件必须在 `requirements/index.md` / `backend/index.md` 的清单里登记（该清单同时被 `parseIndexRefs` 当权威来源，断链会让 `specs --check` 报错）。

5. **总量意识**：拆分不得让「同一次注入」的体积反增。`max_total_bytes` = 131072，若某任务的清单同时选中拆出的两个文件，总量不变（这是拆分的预期）；但**不要把一个大文件拆成 5 个都进同一份清单**，那会让总量逼近上限。

6. **防复发**：把「规范文件须留余量」写成一条可查的规矩（落 `backend/index.md` 的 code-spec 形态节或 `quality-guidelines.md`），并说明触顶时的成法（纯搬运拆分 + 交叉引用）。**不新增闸门**——已有闸门负责「超限即红」，本任务补的是「别贴着上限写」。

## 验收标准（可复核）

- [ ] 上表 6 个文件余量均 ≥ 2 KB；`TestSpecCheckGateSpecFilesFitMaxFileBytes` 绿。
- [ ] `specrune specs --check`（或等价命令）真错 0——含引用完整性与 index 清单。
- [ ] 全仓 `req:` 引用无指向不存在 slug 的断链（用 `specs --check` 与一次 grep 双向确认）。
- [ ] 搬走的小节在新旧两处都有交叉引用；语义未改（可逐字 diff 搬动内容）。
- [ ] 「留余量」的规矩已写进规范。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。

## 跨任务依赖

**本任务应排在 `10-11-fix-storage-sweep` 之前**：后者的 D1 需要往 `requirements/sessions-memory.md`（仅余 172 B）补「坏块存在时保留源文件」的规范，余量不够就写不进去。已在 `fix-storage-sweep/design.md` 的「规范同步」节记明该依赖。

与 `10-11-fix-mem-readers` 无冲突（它的规范目标 `memory-guidelines.md` 余 4833 B，充足）。

## 不在范围

- 调高三档预算常量——它们对应真实上下文窗口约束，不是随手可调的旋钮
- 重写规范语义（本任务只搬运与登记，不改判据）
- 新增体积闸门（已有闸门负责超限）

## 开放问题

- 拆分的具体切分线由实现时按主题定；若某个文件找不到可独立成题的小节，允许**就地压缩**（删重复表述、收编历史留档）作为退路，但须在报告里说明为何不拆。