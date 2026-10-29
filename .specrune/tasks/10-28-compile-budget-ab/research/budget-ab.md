---
status: complete
revision: ad128bb
sources:
  - path: core/internal/trellis/research_navigation.go
    note: compileResearchNavigation（渐进披露的唯一实现）
  - path: core/internal/trellis/context.go
    note: CompileParams.Budget / CompileContext 预算裁决
  - path: core/internal/trellis/config.go
    note: DefaultContextInjectionMaxTotalBytes = 131072
  - path: .specrune/.state/snapshots/
    note: 51 份本仓派发快照（2026-10-28 全天）
---

# `context compile` 预算 A/B 报告（128KB vs 64KB）

## 结论（先行）

| 决策 | 内容 |
|---|---|
| 默认值 | **保留 128KB**（`context_injection.max_total_bytes: 131072`），不降到 64KB |
| 新增能力 | `context compile --budget <bytes>` 单次覆盖；触顶或因此丢条目时向 **stderr** 告警 |
| 依据 | 11 次 implement/check 派发里 **8 次 > 64KB**，其中降级的是各任务正在改的那几条规范正文；没有证据证明这 8 次在 64KB 下仍能一次过 |

关键事实：64KB 不是「省 token 的无痛开关」。本仓 64KB 的边界恰好落在这几个任务的核心契约文件上——
`cli-contract.md`、`task-workflow.md`、`disk-format.md`、`testing-guidelines.md`、`storage-guidelines.md`。
在 128KB 下它们全文进 prompt；在 64KB 下只剩一行索引（`[Trellis: not inlined (total context limit reached) — …`），
子代理要么自己去读、要么在不知道契约的情况下改代码。前者不可测，后者是降质。PRD R4 的条件
（「若无法证明不降质」）在此成立。

---

## 1. 版本与 research 渐进披露验证（R1）

### 1.1 版本

`specrune version` → **`0.1.0-dev`**。这是本仓源码直接构建的占位版本（`Taskfile.yml` 只从 git tag 取版本，
无 tag 时退化为 `*-dev`），不是发布号，因此不能用它判断 v0.7.3 / v0.7.4。

**判据改为源码事实**：`compileResearchNavigation` 存在于 `core/internal/trellis/research_navigation.go:24`，
由 `core/internal/trellis/context.go:333` 在 `agent == "research"` 时唯一调用。即渐进披露已在当前源码落地
（对应 v0.7.4+），本仓构建的二进制也实测走该路径（下节字节数）。

### 1.2 research compile 前后对比（本仓实测）

| 版本/时点 | 形态 | compile 输出 | 估算 token |
|---|---|---|---|
| v0.7.3（PRD 基线） | 规范全文注入 | 98,496 B | ≈ 27.4k |
| 本仓 2026-10-28 14:42:36（快照 `20261028T144236Z-4fb595`） | 规范全文注入（research） | **130,895 B**，11 entries / 18 dropped / 11 warnings | ≈ 36.4k |
| 本仓 2026-10-28 14:43:53（快照 `20261028T144353Z-17564b`） | 导航（52 条 path+title） | **4,602 B**，52 entries / 0 dropped | ≈ 1.3k |
| 本仓 2026-10-29 现测（`context compile --role research`） | 导航 | context **4,602 B**（stdout 4,847 B，含 JSON 外壳） | ≈ 1.3k |

- token 估算沿用 PRD 自己的换算比例：98,496 B ≈ 27.4k ⇒ **3.6 B/token**；全文按同一比例折算，便于横向比较。
- 同一天同一仓库，research compile **130,895 B → 4,602 B（28.4×）**，这正是渐进披露在真实任务上的效果，
  与 PRD 记录的 98,496 → 4,147 B 同量级。
- 现测输出与 14:43 快照逐字节一致，说明导航块对同仓库是字节稳定的（前缀缓存友好）。

> 备注：14:42 那份 130,895 B 的 research 快照来自升级前的二进制（同一会话随后升级），它顺带证明
> 「旧版全文注入」在本仓确实持续发生过，而不是理论基线。

---

## 2. A/B：128KB vs 64KB（R2 / R3）

### 2.1 方法

- 数据源是 `.specrune/.state/snapshots/` 中**真实派发**留下的快照（`limits.maxTotalBytes = 131072`）。
  `meta.bytes` 是实际注入块字节数，`entries` 是逐条的实际块大小——这是「派发当时到底给了模型什么」的原始记录，
  不受此后仓库改动影响。
- 对 > 64KB 的派发，用**同一 manifest 在当前仓库状态**重放 `--budget 65536`，得到确切的丢弃清单与原因
  （`Dropped[].reason = "…（总预算已耗尽，仅保留索引行）"`）。重放字节数与历史字节数的差异来自仓库本身的演进，
  列在表里以便分辨。
- 估算 token 一律 3.6 B/token。64KB ≈ **18.2k token**。

### 2.2 逐次派发

| # | 任务 | 角色 | 实际编译字节 | ≈token | 64KB 下会怎样 | 64KB 重放实测 | 结果 / 返工 |
|---|---|---|---:|---:|---|---|---|
| 1 | 10-28-rename-continue-to-next | implement | 21,760 | 6.0k | 不变（余 43,776 B） | — | completed，1 commit；**该任务无 check 派发快照**（早一会话，仅 implement + research 记录） |
| 2 | 10-28-specs-check-quiet | implement | 63,692 | 17.7k | 不变（余 **1,844 B**，97.2% 占用） | — | completed，1 commit |
| 3 | 10-28-specs-check-quiet | check | 77,035 | 21.4k | **丢 `cli-contract.md` 正文**（累到 48,987 后放不下 26,790） | 51,954 B，1 条仅索引 | check 1 轮，无返工 |
| 4 | 10-28-per-turn-injection-slim | implement | 107,402 | 29.8k | **丢 3 条正文**：`breadcrumb-routing` / `sessions-memory` / `workflow-templates`（PRD 仍在） | 64,400 B，3 条仅索引 | completed，1 commit |
| 5 | 10-28-per-turn-injection-slim | check | 94,907 | 26.4k | **丢 4 条正文**：`breadcrumb-routing` / `workflow-templates` / `testing-guidelines` / PRD（累到 63,130 后每条约 +200 字节索引行，最后一条正好放不下） | 63,962 B，4 条仅索引 | check 1 轮，无返工 |
| 6 | 10-28-task-cmd-output-slim | implement | 112,252 | 31.2k | **丢 2 条正文**：`task-workflow.md` / `disk-format.md`（`testing-guidelines` 与 PRD 仍在） | 65,237 B，2 条仅索引 | completed，1 commit |
| 7 | 10-28-task-cmd-output-slim | check | 101,715 | 28.3k | **丢 2 条正文**：`task-workflow` / `testing-guidelines`（`task-decomposition` 与 PRD 仍在） | 62,475 B，2 条仅索引 | check 1 轮，无返工 |
| 8 | 10-28-cli-brief-modes | implement | 88,385 | 24.6k | **丢 `disk-format` / `testing-guidelines` 正文** | — | completed，1 commit |
| 9 | 10-28-cli-brief-modes | check | 93,636 | 26.0k | **丢 `storage-guidelines` / `testing-guidelines` 正文** | 55,338 B，2 条仅索引 | check 2 次派发（hash 相同 = 重复投递，非返工） |
| 10 | 10-28-skill-agent-slim | implement | 61,179 | 17.0k | 不变（余 4,357 B，93.4% 占用） | — | completed，1 commit |
| 11 | 10-28-skill-agent-slim | check | 79,938 | 22.2k | **丢 `testing-guidelines` 与任务 PRD 正文** | 65,377 B，2 条仅索引 | check 1 轮，无返工 |

汇总：**11 次里 8 次 > 64KB（72.7%）**，其中 3 次是 implement、5 次是 check；只有 3 次在 64KB 下完全不变
（#1 / #2 / #10），另有 1 次（#2）余量仅 2.8%（#10 余 6.6%）。

> 采样说明：11 次是本会话可举证的 implement/check 派发总数（6 个任务），已达到 PRD 的「至少各 5 次」下限；
> 但每组只有 1 次派发，**不是随机对照实验**（同一任务没有「64KB 下也跑一遍」的对照样本），结论是
> 基于「会丢什么」的定向推断，不是统计显著的成功率差异。

### 2.3 64KB 下具体丢什么（重放实测，当前仓库状态）

| 任务/角色 | 被降级成索引行的条目 | 为什么它重要 |
|---|---|---|
| per-turn-injection-slim / implement | `breadcrumb-routing.md`、`sessions-memory.md`、`workflow-templates.md` | 该任务改的正是面包屑与 native/tdd 双模板；这几条正是它声明的验收判据 |
| per-turn-injection-slim / check | `breadcrumb-routing.md`、`workflow-templates.md`、`testing-guidelines.md`、任务 PRD | check 侧要核对面包屑与双模板、测试纪律；PRD 是该任务自己的验收判据 |
| task-cmd-output-slim / implement | `task-workflow.md`、`disk-format.md` | 改 `task` 命令输出与 `task.json` 落盘，丢掉这两条等于丢掉任务定义 |
| task-cmd-output-slim / check | `task-workflow.md`、`testing-guidelines.md` | check 侧要核对生命周期语义与测试纪律（`task-decomposition` 与 PRD 仍在） |
| specs-check-quiet / check | `cli-contract.md` | 该任务改 `specs --check` 的输出与退出码，退出码表就在这条规范里 |
| cli-brief-modes / check | `storage-guidelines.md`、`testing-guidelines.md` | 4KB 落盘报告的原子性与路径契约、断言点选择 |
| skill-agent-slim / check | `testing-guidelines.md`、任务 PRD | 技能改动的验收判据与测试纪律 |

被丢的都是**该任务自己声明的 jsonl 清单里的条目**——不是无关规范，是策展过、明确标注了「为什么这条要读」的条目。
这就是 64KB 在这里不成立的原因：预算裁掉的恰好是策展的意义所在。

> #8（cli-brief-modes / implement）没有 64KB 重放快照，按 §2.2 的条目体积推断会丢 `disk-format` / `testing-guidelines`，未列入本表的实测行。

### 2.4 成功率与返工（R3）

| 指标 | 观测值 | 证据 |
|---|---|---|
| 任务成功率 | 6/6 completed | 各 `task.json` 的 `status: completed` |
| 提交数 | 每任务 1 个 feature commit（共 6 个） | `git log`：`320e345` / `28ac35d` / `bc8dfad` / `9d0b94c` / `618915c` / `6b3f2bc` |
| check 轮次 | 5 个 token-overhead 任务各 1 次 check 派发（cli-brief 2 次但 `meta.hash` 相同 = 重复投递）；rename 任务无 check 快照 | 快照 meta + hash 比对 |
| 返工轮次 | **0 次「check 后再次 implement」的派发序列** | 快照时序：每个任务都是 implement → check，check 之后无同任务 implement 快照 |
| 编译失败 | 0 次（无 `compile` 失败记录） | 快照数与派发数一致 |

限制：check 发现问题后由主会话就地修复、不再重新派发 implement 的做法，不会在快照里留下第二轮记录，
因此「返工 0」是**派发层面**的事实，不等于「check 一次就说通过」。会话记录
（`20261028T153910-cf2f.md`）给出的终态是五项全绿（`go test ./...` 1925 passed、doctor 0 errors），
但逐任务的 check 结论文本没有落盘。

---

## 3. 结论与决策（R4）

**保留 128KB，新增 `--budget` 与超预算告警。**

理由按权重：

1. **降级面正好是核心契约**：8/11 次派发在 64KB 下会丢掉正文，且丢的是该任务策展清单里的关键规范（§2.3）。
2. **没有不降质的证据**：现有样本只证明「128KB 下都过了」，没有「64KB 下也过」的对照。PRD R4 明确要求在这种情况下保留 128KB。
3. **节省的绝对值有限**：本仓最大派发 112,252 B ≈ 31.2k token；改 64KB 每次派发最多省约 13k token，而 context 是一次性
   派发成本（不是逐轮）。把省下的约 13k token 上下文换成「agent 自己去读文件」，token 账上没有净收益。
4. **可逆性**：需要收紧时用 `--budget 65536` 单次覆盖即可，不必改全局默认——这才是把决策留在使用点。

同时保留的边界：

- 默认值仍由 `context_injection.max_total_bytes` 决定（`core/internal/trellis/config.go:19`，131072）。
- `--budget` 只覆盖**本次**编译，不写配置、不影响 hooks/逐轮注入（那条路径不受 CLI flag 影响）。
- 告警只在「触顶」或「有预算导致的丢弃」时出现；预算充裕时 stderr 一行不写，避免每轮派发都带噪声。

---

## 4. 预算含义与用法（R5）

```yaml
# .specrune/config.yaml
context_injection:
  max_file_bytes: 32768       # 单条清单文件正文上限
  max_artifact_bytes: 65536   # 单个任务产物（prd/design/implement）上限
  max_total_bytes: 131072     # 整个注入块上限（默认 128KB）
```

```text
specrune context compile --role implement --task <ref> --budget 65536
```

- 预算是**整个注入块**的硬顶（`res.Bytes <= max_total_bytes`，由 `core/internal/trellis/context.go` 的
  `Budget.HasRoom` 逐块记账，含 2 字节块分隔符）。
- 放不下时按顺序降级：正文 → 索引行（仍可见文件名与原因）→ `Dropped` 记录 + `Warnings`。
  所以「被裁」永远可解释，不会静默消失。
- 只在需要收窄的单次派发里用 `--budget`；`0` / 负数 / 非数字是用法错（退出码 2），不会静默退回默认值。
- stdout 仍是单行 JSON（四键 `role` / `task` / `context` / `snapshotId`，可选 `warnings`）；预算告警只走 stderr。

---

## 5. 残余风险

| 风险 | 说明 | 处置 |
|---|---|---|
| 样本不是对照实验 | 每任务只有 128KB 一侧的派发；64KB 一侧是重放推断，不是真实子代理执行 | 若要真 A/B，需要下一批真实任务里对半开 `--budget 65536` 并记录返工；本报告不假装有统计结论 |
| 重放与历史字节数有漂移 | 重放在当前仓库状态跑，规范已增长（例：`consistency.md` 26,888 → 27,325 B） | 表里两个数并列；丢弃结论只看「哪些条目放不下」，不依赖绝对字节 |
| 「返工 0」只覆盖派发面 | check 后由主会话就地修复不会留快照 | 已在 §2.4 标明口径 |
| 接近上限的任务仍可能被裁 | 有 2 次派发占用 >93% 预算（63,692 / 61,179 B），再长一点就会开始丢 | 这正是新增告警的用途：下次踩线时 stderr 会直接说「N 条因总预算未注入，升高 `--budget` 或精简清单」 |
| token 换算是估算 | 3.6 B/token 来自 PRD 的两次换算，不是分词器实测 | 只用于横向比较，不用于绝对成本承诺 |
