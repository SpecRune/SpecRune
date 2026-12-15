# 归档任务的步骤信号按目录名兜底 — Review

## 主会话自查（Round 1）

**根因已证实**：`fileStepOf(path, taskDir)` 精确比较 `full === resolve(taskDir, 'review.md')`。
归档后 `taskDir` 是 `…/tasks/archive/2026-12/x`，而会话里记录的写入路径是 `…/tasks/x/review.md` → 不相等 → null。
实测：`fileStepOf('…/tasks/12-06-remove-own-server/review.md', '…/tasks/archive/2026-12/12-06-remove-own-server')` = **null**。

**修法**：精确优先，失败后按 `<任务目录名>/<文件>` 兜底（要求路径同时含 `.specrune` 与 `tasks` 两段）。

**真实数据验证**（会话 `46d3e422` + 归档任务 `12-06-remove-own-server`）：

```
修复前: 1.0,1.4,2.1
修复后: 1.0,1.4,2.1,2.2,2.3
```

→ `2.2` 审查被认出，`review.md` 卡不再是孤立节点（`2.2` 写、`2.3` 读）。

**变异验证**：把 `underTasks` 改成恒 `false` → 「归档任务」用例**红** ✓。

**门禁**：全量 1155/3（基线 watchKit 1 + listView 2）、biome 0 error、tsc 0、build 0。

**已知残余**：`1.1`（prd.md）仍未识别 —— 该任务的 prd.md 是 `specrune task create` 脚手架生成的
（不是 `write` 工具的写入），本就不产生文件信号；`1.0 创建任务` 已覆盖这一步的语义。

---

## 独立核查 Round 1 — 2026-12-07

Diff: fork `dsh-workflow-lite` 工作树 vs 上一提交（`git show c1d27d3`；工作树干净，HEAD=c1d27d3）
Reviewer: specrune-check（archfiles-check-1，独立复验，不采信主会话自述）
Candidate: green

### Findings
无 blocker / major / minor。4 条验收全部满足，真实数据、不误伤、变异、回归均通过。

### 证据（全部亲自复跑）

1. **验收 4 条（prd）**：
   - AC1（归档 taskDir + 活跃路径写入 → prd 1.1 / review 2.2 / implement|check 1.3）：`fileStepOf` 逐条直测全 PASS；新增用例「归档任务：会话里记的还是活跃路径…」覆盖。
   - AC2（非任务目录同名文件不误判）：`/tmp/other/x/prd.md`、`/tmp/other/<name>/prd.md`、`/repo/.specrune/notes/<name>/prd.md`、别任务 `/repo/.specrune/tasks/12-01-other/prd.md` → **全部 null**（直测 + 用例）。
   - AC3（活跃 taskDir 精确匹配不变）：`/repo/.specrune/tasks/<name>/{prd,review}` 仍 1.1/2.2；`spec`→3.2 不变；`<name>-x` 前缀不误配（endsWith 整段匹配）。
   - AC4（既有测试）：全量 **1155 passed / 3 failed**；3 个失败 = 基线（`watchKit.spec.ts` 1 + `listView.spec.ts` 2，单跑 3 failed/5 passed，parent 代码同结果），与本改动无关。

2. **真实数据（关键，自己解压复跑）**：`zstd -d` 解压 `session-46d3e422-…/session.v4.jsonl.zstd`（12235 事件），`readTriggeredSteps(query, s, 归档 taskDir …/archive/2026-12/12-06-remove-own-server)`：
   - 修复后（HEAD）：`1.0,1.4,2.1,2.2,2.3`（**含 2.2**，与主会话自述一致）
   - 修复前（parent `c1d27d3^` 真实源码，非臆测）：`1.0,1.4,2.1`（**缺 2.2**）
   - 溯源：`review.md` 由 seq 5983 的 `cat > .specrune/tasks/12-06-remove-own-server/review.md <<EOF`（相对路径，cwd=解锁deepseek）写入；`fileStepOf` 该相对路径 + 归档 taskDir → 2.2。2.3 来自 review 之后 python 脚本写 `.swift`（2.1→2.3），合法。无 1.1 与主会话「已知残余」说明一致（该任务 prd 由脚手架生成）。

3. **不误伤 / 他处调用不变**：见 AC2/AC3；`fileStepOf` 另两处调用（`stepSignals.ts:511/548`、`workflowSteps.ts:501` 的 reviewed 判定）共享同一实现——active 精确匹配优先，归档任务一致识别，语义无回退。

4. **变异**：`underTasks` 改为恒 `false`（/tmp 副本）→ `vitest run tests/host/stepSignals.spec.ts` 中「归档任务…」用例**红**（expected null to be '1.1'），真实数据退回 `1.0,1.4,2.1`。

5. **回归**：全量 1155/3（基线）；biome 全仓 exit 0、**0 error**（170 warnings 为既有），改动两文件 biome 干净；`tsc --noEmit` exit 0；`tsdown` build exit 0（仅依赖 module-directive 警告）；`specrune specs --check` **真错误 5**（= 基线，均为 dsh-plugin-conventions.md / workflow-lite-bridge.md 既有路径引用，非本次改动）。

### 已核查、不阻塞的潜在点
- **跨月同名任务**：基线归档仅 `2026-12`、无同名重复；会话记录的是归档前活跃路径，实际误认场景不存在。理论上「不同月/不同仓库同名任务 + 会话引用对方 `.specrune/tasks/<name>/…`」会串——design.md 已将其列为方案 A 的**已知取舍**（双段 `.specrune`+`tasks` 约束已收窄），风险极低，非新增缺陷。
- **Windows 分隔符**：`normalizePath` 走 `node:path resolve`，`sep` 取平台值，`split(sep)`/`endsWith(sep…)` 与既有 `specRootOf`/`isTaskDoc` 同法，Windows 下自洽。

### 结论
修复正确、聚焦、有回归测试且变异可红；未发现新增 blocker/major。**Candidate: green**（建议主会话复核后记最终 Verdict）。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-07）。

- 根因：`fileStepOf` 精确比较，归档后 `taskDir` 与「会话记录的活跃写入路径」不等 → 1.1/1.3/2.2/3.2 文件信号全丢；
- 修法：精确优先 + 按 `<任务目录名>/<文件>` 兜底（要求 `.specrune` + `tasks` 双段）；变异（兜底恒 false）→ 红；
- 真实数据（核查代理独立解压会话复跑）：步骤从 `1.0,1.4,2.1` → **`1.0,1.4,2.1,2.2,2.3`**；
  溯源确认 `review.md` 由 `cat > …/review.md <<EOF` 写入、`fileStepOf` 现能认成 2.2；
- 不误伤：别任务同名 / 非 `.specrune/tasks` 路径 / `.specrune/notes` → null；活跃精确匹配与 spec→3.2 不变；
- 全量 1155/3（基线）、biome 0 error、tsc 0、build 0、`specs --check` 真错误 5；
- fork `c1d27d3`；spec 已补这段（归档任务文件信号要按目录名认）。
