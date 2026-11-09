# 设计：Phase 2 review 闭环

## 架构与边界

- **循环由主会话驱动**：主会话派 implement → 派 fresh check → 读账本 → 派 implement 修 → 再派 fresh check。子代理不互相派发。
- **check 子代理只负责一轮复审**：验证旧 finding、发现新 finding、写账本；可以修 mechanical/local，但改过代码/规范/任务工件的一轮不能判绿（写 `review.md` 不算编辑）；只报本轮 `Candidate: green|red`，最终 `Verdict` 由主会话确认。
- **implement 子代理只负责修复**：按 `review.md` 的 open findings 逐条修，追加 fix 记录；不自行关闭 finding。`dispatch.implement=inline` 时 fix 由主会话就地执行。
- **`review.md` 是跨轮唯一交接物**：放在任务目录，纯 markdown，不新增 CLI 命令、不改 task schema。
- **不新增 Spec/Standards 双轴并行 review**：保留现有 `specrune-review` 清单，先把「一轮之后再来一轮」跑通。

## `review.md` 账本契约

位置：`.specrune/tasks/<task>/review.md`。第一轮 check 创建；角色不允许写文件时，由主会话按子代理报告落账。

结构：

```markdown
# Review ledger

## Findings

### F1 · blocker · core/internal/foo.go:42
Evidence: <可复现的事实、规范条目、验收标准>
- R1 open: ...
- Fix1 fixed: ...（待下轮验证）
- R2 verified: ...

### F2 · minor · core/internal/bar.go:17
Evidence: ...
- R1 open: ...
- R1 deferred: ...

## Rounds

### Round 1 — 2026-11-08
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1, F2
Verified: none
Notes: ...
```

规则：

- **只追加**：旧事件不删不改；finding 的当前状态 = 最后一条事件。
- **finding id 单调递增**：`F1`、`F2`… 跨轮稳定；同一问题再次出现时引用原 id，不新开。
- **状态**：`open` → `fixed`（已改，未验证）→ `verified`（fresh review 确认）；或 `rejected`（有证据；设计/判断类需用户同意）、`deferred`（记录理由；blocker/major 需用户同意）。`reopened` 视为回到 `open`。
- **轮次**：`Round N` 是一次 fresh check，不是一次 fix。fix 记录挂在 finding 下，不单独算轮。

## green 判定

一轮 check 同时满足以下条件才算 green：

1. 它是 fresh check：新的子代理派发（或 inline 模式下独立的一遍），输入是当前 diff + 任务工件 + `check.jsonl` + `review.md`，不是上一轮 check 的会话记忆。
2. 本轮没有编辑代码、规范、任务工件或模板；`review.md` 是唯一允许的写入，写账本不使该轮变红。若修了 mechanical/local，本轮 verdict 必须是 red，并标注「edits need a fresh round」。
3. 本轮没有新的 blocker/major finding。
4. 账本里所有 finding 都处于终态：`verified` / `rejected` / `deferred`。`open` / `fixed` 仍算未关闭。
5. check 子代理在 `Round N` 记 `Candidate: green`；主会话确认后记最终 `Verdict: green`。check 子代理从不写最终 verdict，也不宣布任务 green/finished。

minor/nit 可以由 reviewer 直接标 `deferred`（记录理由），不需要用户逐条批准；blocker/major 的 `rejected` / `deferred` 必须由用户确认。

## 严重级

| 级别 | 判据 | 是否阻断 green |
|---|---|---|
| blocker | 行为错误、数据丢失、安全、构建/测试失败、违反验收标准或硬性规范契约 | 是 |
| major | 需求缺失/部分实现、回归、改动逻辑无测试或测试过弱、跨层契约不一致 | 是 |
| minor | 局部质量、命名、重复、边界测试缺失但不改变需求 | 否，可 defer |
| nit | 风格/偏好 | 否，可 defer |

## 防止「每轮都有新问题」

- **固定审查面**：只审当前 diff 及其直接影响；finding 必须能追溯到 (a) `prd.md` 的验收标准/需求，(b) `check.jsonl` 里的规范/指南，(c) `specrune-review` 的固定清单。追溯不到的只能是 nit，不能阻断 green。
- **旧 finding 优先**：每轮先验证 `fixed`/`open` 的旧 finding，再看新问题；同一问题引用原 id。
- **轮次上限**：默认 3 轮 review。第 3 轮仍 red，主会话停止，把账本交给用户：继续（显式追加预算）、接受/延期、或拆 follow-up 任务。上限是熔断，不是永久禁止。
- **minor/nit 默认延期**：不因为 reviewer 能不断想出 nit 而无限循环。

## fresh context 与 inline 模式

- 默认（subagent）：每轮 check 是新派发，天然 fresh；fix 轮也是新派发。
- `dispatch.check: inline`：主会话自己跑 check，无法获得新的上下文。仍必须写账本，并在 fix 后做一遍「从账本出发」的独立复审；最终 green 最好切回 subagent 再确认一次。inline 的 green 在账本里标注 `inline: weaker freshness`。
- 任何模式下，主会话都不能用「我记得修好了」代替 fresh review。

## 模板落地

### native

- Phase 2 改为：2.1 implement、2.2 review（fresh check）、2.3 fix findings and re-review、2.4 rollback。
- 2.2 正文写清账本、green（账本写入除外）、check 报 Candidate/主会话定 Verdict；2.3 写清默认 implement 修（`dispatch.implement=inline` 时主会话修）、追加 fix 记录、再派 fresh check、3 轮上限。
- 四个 Phase 2 面包屑块（base / inline / implement-inline / check-inline）都压进 6 行上限，引用 `Steps 2.2-2.3` 保证 2.3 可达；implement-inline 块的 2.3 由主会话就地修。

### tdd

- Phase 2 改为：2.1 red、2.2 green、2.3 refactor、2.4 review（fresh check）、2.5 fix findings and re-review。
- 三个 Phase 2 面包屑块（base / inline / check-inline）都引用 `Steps 2.4-2.5`；inline 块保留 `no specrune-check sub-agent` 与 `check.jsonl` 锚点；2.5 的 fix 轮按 `dispatch.implement` 决定。
- `tdd_dispatch_test.go` 里硬编码的 `Step 2.4 dispatch specrune-check` 保留为 2.4 的前缀，测试断言只补新循环句。

### 多宿主 check agent

- 五份源：`plugins/{claude,opencode,pi,dsh}/agents/specrune-check.md` + `plugins/codex/agents/specrune-check.toml`；仓库内安装副本 `.opencode`、`.pi`、`.codex` 同批刷新。
- 共同新增段：读 `review.md` → 验旧 finding → 记新 finding → 只修 mechanical/local 并标 `fixed`（待验证）→ 不自行判绿 → 不派发。Codex 默认只报告，父代理明确要求时才写账本；否则把内容返回主会话落账。
- 不复制整份 `specrune-review` 清单到 agent 模板；模板只加角色边界，技能仍是权威。

### 兼容与迁移

- `workflow sync` 只补缺失块，不改已有块正文。存量项目通过 `specrune update` 的三向合并（文件未被用户改过时）或 `specrune workflow --template native --force` 拿到新 Phase 2；`spec` 里写明这一点，不新增迁移命令。
- 本仓库的 `.specrune/workflow.md` 是安装副本，同批更新；native 模板写入后刷新 `.template-hashes.json` 的 `workflow.md` 哈希。
- 未跑过 check 的旧任务没有 `review.md`；第一轮 check 创建。trivial 任务不受影响。
- 无 task schema / CLI / 数据迁移。

## 权衡与风险

- **只靠文案，没有硬闸门**：模型仍可能跳过循环。缓解：breadcrumb 明确「repeat until」、技能/agent 双契约、账本可审计、测试锁关键句。若实测仍失效，下一步再加 `task finish` 闸门。
- **轮次成本**：fresh check + implement 每轮两次派发；3 轮上限兜底。minor/nit 可 defer，避免 nit 绑架收尾。
- **reviewer 发明新标准**：用固定审查面 + 可追溯性 + 严重级压制；追溯不到的只能是 nit。
- **inline 新鲜度弱**：账本标注 weaker freshness，最终 green 优先切回 subagent。
- **多宿主漂移**：五份 agent 模板 + 三份技能副本由一致性测试守护。

## 回滚

单 commit 可 revert；`review.md` 是普通任务文件，回滚后残留也不影响 CLI。无 schema/数据迁移。

## 备选方案

| 方案 | 结论 | 理由 |
|---|---|---|
| A 文案 + 账本 + fresh 复审（本方案） | 选中 | 改动面最小，跨宿主一致，先把循环跑通 |
| B 加 `task finish` 硬闸门 | 暂缓 | 需要 task schema/CLI/迁移/测试；且「绿」仍是自报，先看 A 的实测效果 |
| C Spec/Standards 双轴并行 review | 暂缓 | 更接近 Matt 的 code-review，但每次 review 派发翻倍、模板面更大；A 稳定后再加 |
| D check 子代理内部自循环 | 否决 | 同一上下文复审自己的修复，盲区不变，正是当前「再 review 又有新问题」的成因 |
| E check 完全只报告，所有修复走 implement | 暂缓 | 分离更干净，但会改变现有 check 的就地修行为并增加派发；A 保留 mechanical 修复 + 待验证规则 |
| F 任务创建时强制生成 `review.md` | 否决 | trivial 任务也要维护空账本，噪声大于收益 |

## 验收映射

- AC1 → native/tdd 模板 + 面包屑 + `ValidateWorkflow` / 6 行测试
- AC2 → `specrune-review` 三份副本 + 内容守护
- AC3 → 五宿主 check agent 模板 + `agents_consistency_test`
- AC4 → review 技能/工作流的 fix 轮契约
- AC5 → `go test ./...`、`task validate`、`workflow sync --check`

## Coverage taxonomy

| 类别 | 状态 | 落点 / 理由 |
|---|---|---|
| Goal & scope | covered | Goal、Out of Scope、用户选定的「最小闭环」范围 |
| Domain & data | covered | `review.md` 的 finding 字段、状态机、轮次结构 |
| Interaction & states | covered | 每轮 review/fix 状态、green 判定、inline/子代理差异、3 轮升级 |
| Non-functional quality | partial | 无性能/安全敏感数据；成本由 3 轮上限约束；文案约束的可靠性风险已列为权衡 |
| Integration & dependencies | covered | 五宿主 agent、三份技能副本、workflow sync/update、模板哈希 |
| Edge cases & failure handling | covered | 无账本、角色不能写、inline 无 fresh context、第 3 轮仍红、fix 未生效/重开、minor/nit 延期、Codex 只报告 |
| Constraints & trade-offs | covered | 不改 CLI/schema、6 行面包屑预算、只靠文案、轮次成本 |
| Completion signals | covered | 5 条验收标准 + 模板/技能/agent 守护测试 |

## Implicit requirements sweep

| 条目 | 判定 | 理由 / 落点 |
|---|---|---|
| 崩溃不丢数据、不重复 | not-applying | `review.md` 是过程账本，不是唯一真值；代码/任务工件才是。账本可按下一轮复审重建 |
| 敏感/个人数据处理 | not-applying | 不引入用户数据，只记录代码 finding |
| 权限与谁可做什么 | applied | 明确 main / check / implement 边界；子代理不 commit、不派发、不自行关闭 finding |
| 审计轨迹 | applied | `review.md` 的轮次与 finding 事件；任务 notes/session record 仍保留 |
| 失败时用户看到什么 | applied | red verdict、账本、3 轮后升级给用户；缺上下文先报告 |
| 谁依赖当前行为、兼容保证 | applied | 存量项目经 update/`workflow --template native --force` 获得新模板；native/tdd/五宿主同步 |
| 无障碍/本地化/合规 | not-applying | 不涉及 UI、文案本地化或合规数据 |
