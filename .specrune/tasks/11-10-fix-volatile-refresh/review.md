# Review ledger

## Findings

### F1 · minor · plugins/dsh/plugin.js:400,432（HEAD 既有，非本 diff 引入）
Evidence: 注释两次引用 `context_key.test.mjs`（"导出供 context_key.test.mjs 回归"、"context_key.test.mjs 覆盖"），但全仓不存在该文件；`normalizeDshSessionId` 的实际测试消费方是本次新增的 volatile-context.test.mjs。
- R1 deferred: 既有陈旧引用，不在本任务 diff 内；建议后续顺手改为指向 volatile-context.test.mjs。不阻塞。

### F2 · minor · plugins/dsh/plugin.js:473-483（contextKeyFor）
Evidence: `contextKeyFor`（显式 id / env / pid 三分支 + 前缀归一）无直接单元测试；volatile-context.test.mjs 的 keyFor 只覆盖显式 id 分支。若未来改动 env/pid 降级分支，无测试变红。
- R1 deferred: contextKeyFor 为既有未改代码，本任务键一致性由「两侧调用同一函数同一入参形态」结构性保证（见 Round 1 核查记录）；建议后续任务导出并直测三分支。不阻塞。

### F3 · minor · .specrune/tasks/archive/2026-11/11-10-readme-proofread/（缺 review.md）
Evidence: 6d37f835（README 校对）对应任务目录无 review.md——check.jsonl/implement.jsonl/prd.md/task.json 齐备，但该轮未走正式 specrune-check（工具清单里无调用记录）。本轮已代验：git show 6d37f835 中 README.md 仅两处改动（L7「单→单一」、L185 补顿号分隔），均为措辞修正，无误改技术内容。
- R2 open: 流程缺口本身；任务已归档（5645c69c）无法补轮。代码风险已由本轮代验消除。处置建议：主会话接受代验并 close，或留痕说明。不阻塞 green。

### F4 · major · .specrune/tasks/11-10-fix-volatile-refresh/{implement,check}.jsonl（gate 红）
Evidence: HEAD 上 `go test ./core/internal/specrune/ -count=1` 中 TestSpecCheckGateActiveManifestsFitBudget 失败：本任务（status=completed 未归档）的 jsonl 指向 plugins/dsh/plugin.js（43712 B）与 plugins/dsh/test/install.test.mjs（40287 B），均触顶 32768 B 注入预算。speccheck_gate_test.go:297 只按目录扫活跃任务（跳过 archive/），不看任务状态，故 completed-but-unarchived 仍触发。非本分支 4 个审计提交引入（jsonl 内容随 c1af6157 提交，plugin.js 体积同 commit 已定型）。
- R2 open: 处置属主会话：走 specrune-finish-work 归档本任务（目录移入 archive 后 gate 不再扫），或裁剪 jsonl 超限条目。check 角色不动任务工件，留待主会话。阻塞 green。

## Rounds

### Round 1 — 2026-11-10
Diff: working tree vs HEAD，限 plugins/dsh/plugin.js + 新增 plugins/dsh/test/volatile-context.test.mjs（.specrune/tasks/11-10-audit-spec-dangling-refs/task.json 与 11-10-goal-step-hardening/task.json 的状态翻转为其他任务内容，父指令明示排除）
Reviewer: specrune-check
Candidate: green

核查记录（对照父指令 6 点）：

1. **diff 范围** ✓：仅 plugin.js（头注释、createVolatileCache、回调注册、waterfall 写缓存）+ 新测试文件。稳定段 sections 注册块除注释措辞外零改动，路径未动（R3）。
2. **回调正确性** ✓：
   - 回调 `contextKeyFor(c?.agent?.session?.id)` 与 waterfall 侧 `contextKeyFor(sessionId)`（`sessionId = context?.agent?.session?.id`，plugin.js:554-563）入参形态逐字一致——同一函数、同一 `agent.session.id` 字符串；refresh 与 assemble 收到的是同一 `assembleContextFor(agent)` 产物（prd Confirmed Facts）。
   - `??`：`map.get` 未命中返回 undefined → 回调回退空串；`set` 对空串删键（plugin.js createVolatileCache），保证 undefined 是唯一未命中形态，无双义。
   - 空串删键双向一致：桥无内容 → `volatileText=""` → `set` 删键 → refresh 渲染空串，不复用旧面包屑（volatile-context.test.mjs:120-122 覆盖）。
3. **waterfall 侧键一致性（重点）** ✓：两处 contextKeyFor 入参同形（显式 id 字符串）。降级路径：两侧同在 session.id 缺失时进 env 分支（同进程 env 不变）或 pid 分支（同进程 pid 不变），键恒一致，不存在回调侧拿 pid、waterfall 侧拿 env 的分叉。多会话隔离由键本身保证（测试 125-136 例覆盖不串台 + 空会话返回空串）。既有「进程级键多会话错绑」降级是原路径，且 waterfall 侧有一次性告警，非本次引入。
4. **测试质量** ✓（符合 R5「最小 spy」许可）：防回归的关键锚点是 83-95 例——对真实 apply 注册出的 provider 断言 `typeof text === "function"`，改回静态串必红；58-75 例演示静态串在 refresh 重读语义下丢失（模拟的 resolveContext `typeof text === "function"` 分支与 DSH 真实实现一致）。97-123/125-136 例用 probe（同款缓存实例 + 同款键推导）等价驱动，因真实闭包缓存只能由 waterfall 监听器写入（需真桥）——probe 的回调表达式与 plugin.js:542 逐字同构，可接受。测试弱点（真实 provider 回调未与真实缓存端到端联动）记入 F2 关联背景，不单列。
5. **复跑** ✓：`node --check plugins/dsh/plugin.js` 通过；`node --test plugins/dsh/test/` 46/46 全绿（含新 5 例）。全仓 plugins:test / npm:test 由主会话已完成（31/3、61/2 环境固有，HEAD 基线同数）。
6. **头注释** ✓：两种姿势（section 覆写存活 / context 必须回调+缓存）与实现及 prd 源码事实一致。

New: F1, F2（均 minor，deferred）
Verified: none（首轮无旧账）
Notes: 本轮未编辑任何代码/spec/任务工件，唯一写入为本 review.md。R6/R7/R8 的全仓与安装链验证依赖主会话记录，本轮未重复执行。

### Verdict — 2026-11-10 (main session)
Verdict: green
Round 1 fresh check green，无 blocker/major；F1（HEAD 既有注释失真）与 F2（contextKeyFor 分支直测）deferred 合理——键一致性由「两侧同函数同入参」结构性保证。R1-R8 全满足（R8 桥回归主会话已验；真实新会话验证留作用户手动项，需先重启 DSH 加载新 plugin.js）。

### Round 2 — 2026-11-11
Diff: 分支收尾审计——非任务 diff。对象为分支上 4 个实质提交：56247d64（spec 悬空引用修复）、4b1aeca2（归档引用重指向）、6d37f835（README 校对）、ef5043db（对外操作护栏）。
Reviewer: specrune-check
Candidate: red

核查记录（对照父指令 A-E）：

1. **A（spec 修复提交）** ✓：两提交改动文件零重叠（breadcrumb-task-placeholder.md + guides/index.md vs sessions-memory.md）。目标文件均存在：`.specrune/spec/backend/workflow-templates.md`、`.specrune/spec/index.md`、`.specrune/tasks/archive/2026-10/10-10-session-log-timeline/design.md`。HEAD 上 `specrune specs --check` 通过（无悬空、无孤儿）；spec 内 `.specrune/tasks/` 引用复扫零悬空。
2. **B（README 校对）** ✓（改动本身）：仅两处措辞（L7「单→单一」、L185 补顿号），无误改技术内容。但该任务缺 review.md → F3。
3. **C（护栏提交）** ✓：四副本 SKILL.md（.agents、core/internal/specrune/assets、plugins/claude/skills、~/.agents 绝对路径）SHA-256 逐字一致（de88a6da…）。engineering.md:21 锚点 `{#external-ops-explicit-consent}` 存在且 specs --check 解析无悬空；SKILL.md 引用块位于路由表声明段之后、`## Step 1` 之前，frontmatter（name/description）未动。#102 记录修正与事实相符：`gh pr view 99` state=CLOSED（2026-11-10T15:37:49Z），`git ls-remote origin feat/goal-skill-autotrigger` 空输出（远程分支已删）。
4. **D（全量测试）**：`node --test plugins/dsh/test/` 46/46 全绿 ✓；`specrune specs --check` 通过 ✓；`go test`（core/internal/specrune，需在 core/ 下跑——父指令路径 ./internal/specrune/ 不存在）3 组失败：2 组为已知 /private/var 环境固有（TestInstallSkillsUpdatesUnmodifiedOutdatedFile、TestInstallSkillsKeepsUserModifiedFile），另 1 组 TestSpecCheckGateActiveManifestsFitBudget 为新暴露 → F4。
5. **E（语义冲突）** ✓ 未发现：README 两处校对与护栏措辞无交集（README 中 push/PR 均为 CI/发布流水线文档，非 agent 行为规范）；spec 修复与 engineering.md 新条目无引用交叉（新条目只被 SKILL.md 四副本引用，specs --check 通过）。

New: F3, F4
Verified: none（F1/F2 维持 deferred，非本轮范围）
Notes: 本轮范围是"分支未审提交集"收尾审计，无活跃任务；唯一写入为本 review.md。F4 是 completed-but-unarchived 状态与 jsonl 大文件条目的组合暴露，处置（归档本任务或裁剪 jsonl）属主会话，check 角色不动任务工件。Candidate red 仅因 F4 major open；4 个审计提交本身全部通过核查。

### Round 2 disposition — 2026-11-10 (main session)
- F3 deferred: readme-proofread 无 review.md（该会话未派正式 check）；其 diff 已由 Round 2 代验无误改，任务已归档，补台账价值低于成本。
- F4 fixed→verified: 处置取路径①——归档 fix-volatile-refresh（连同其余 11-10 完成任务）；归档后 TestSpecCheckGateActiveManifestsFitBudget 复跑 ok（0.309s）。todo-breadcrumb 因 branch==base_branch 走 --skip-branch-validation 归档（该任务改动已在后续任务中继续演进，无独立 PR 需要记录）。
Verdict: green
Round 2 为分支收尾审计（对象：56247d64 / 4b1aeca2 / 6d37f835 / ef5043db 四个未审提交），全部通过核查；F4 处置后分支达到可合并状态。
