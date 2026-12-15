# bash 的 cd 前缀 — Review

## 主会话自查（Round 1）

**你的质疑是对的**：`prd.md` 确实在会话里被写了，只是**路径解析丢了**。

实际命令（`12-05-console-bind-host` 的 owner 会话）：
```
cd .../.specrune/tasks/12-05-console-bind-host
cat > prd.md <<'EOF'
```
`writtenPaths` 取到相对路径 `prd.md`，但调用处用**会话 cwd**（`解锁deepseek/`）归一
→ `解锁deepseek/prd.md` ≠ `taskDir/prd.md` → 1.1 丢失。

**修法**：`effectiveCwd(command, base)` 跟踪命令开头连续的 `cd`（`&&`/`;`/换行），
`collectStepSignals` 用它归一 bash 重定向路径。

**真实数据**：
```
修复前：1.0,1.4,2.1,2.2
修复后：1.0,1.4,1.1,2.1,2.2     ← 1.1 回来了
```

**变异**（`cmdCwd = log.cwd`）→ 新用例红 ✓。

**门禁**：全量 1159/3（基线）、tsc 0、biome 0 error、build 0。

**边界（写进 Out of Scope）**：只认命令**开头**连续的 `cd`；中段 `cd`（`echo x && cd y && cat > f`）不处理。

---

## 独立核查（check agent · 2026-12-07）

Diff: fork `/Users/dae/Downloads/codes/dsh-workflow-lite` 的 `9b155eb`（HEAD，工作区干净）vs 父提交 `e27c204`
Reviewer: cdsig-check-1（独立 specrune-check，全部自验）

### Findings

#### F1 · minor · src/host/stepSignals.ts:124-131
Evidence: 实测 `effectiveCwd('cd - && cat > f', '/repo')` 返回 `/repo/-`。shell 的 `cd -` 回 `$OLDPWD`，
此处把 `-` 当子目录名 → 路径算歪。仅当会话 cwd **恰为任务目录**、且用 `cd - && cat > prd.md` 时才可能把原本
`1.1` 丢（解析成 `<taskDir>/-/prd.md` 不匹配）。真实会话 cwd 是仓库根（`/解锁deepseek`），此时 `cd -` 下
`prd.md` 新旧都落到会话根、都不算任务文件 → 无行为差。
- R1 deferred: 极罕见边界、非验收场景、单条命令无法得知 `$OLDPWD`（与设计「不做完整 shell 状态机」同源）。建议后续把 `cd -` 视为无操作。

#### F2 · nit · src/host/workflowSteps.ts:500-505
Evidence: `mainStepsFrom` 判 `review.md`→2.2 的 `reviewed` 仍用 `log.cwd`，未走 `effectiveCwd`；而 `collectStepSignals`
已用 `cmdCwd`。`cd <任务目录> && cat > review.md` 形态下 mainStepsFrom 漏判 reviewed（2.2 本身由 collectStepSignals
补，只影响后续 2.3 标记）。design 明确只改 collectStepSignals，此项不在范围。
- R1 deferred: 不影响验收与真实数据（真实 review.md 用会话根相对路径，log.cwd 可识别）；建议同层统一时一并处理。

### Round 1 — 2026-12-07

Diff: `9b155eb`（HEAD）vs `e27c204`
Reviewer: cdsig-check-1
Candidate: green
New: F1, F2
Verified: 无（首轮）

**验收逐条（亲验）**
1. `cd /abs/task && cat > prd.md`、`cd /abs/task\n cat > prd.md`、`cd rel; cat > prd.md` → 均解析到 `<task>/prd.md`：effectiveCwd 单测 + 边界实测通过。
2. 无 `cd` → 会话 cwd：单测 + 边界实测通过（`effectiveCwd('cat > a.md','/repo')='/repo'`）。
3. `collectStepSignals` 对 `cd <任务目录>\n cat > prd.md` → `1.1`：新用例通过（修复版 ids=`1.1`，隔离变异版 ids=空）。
4. 真实数据 `12-05-console-bind-host`：亲解压 `session-46d3e422` 跑 `readTriggeredSteps`（源码 strip-types）= `1.0,1.4,1.1,2.1,2.2`（**含 1.1**）；隔离变异体（`cmdCwd`→`log.cwd`）= `1.0,1.4,2.1,2.2`（丢 1.1），与「修复前」完全一致。写 prd 那条命令实为 `cd <taskDir>\n cat > prd.md <<'EOF' … EOF\n cd <会话根>\n specrune task …`，`effectiveCwd`=<taskDir>，`fileStepOf('prd.md',…)`=1.1（旧=null）。
5. 既有测试：**1159 passed / 3 failed**，失败= `listView.spec.ts`×2 + `watchKit.spec.ts`×1（父任务声明的基线 watchKit 1 + listView 2，与本改无关；本改新增 `stepSignals.spec.ts` 用例全绿，34/34）。

**不回归**
- 无 `cd` → 会话 cwd ✓；`write`/`edit` 绝对 `file_path` 不受影响 ✓（`commandText` 对 write/edit 返回 null → `log.cwd`，且绝对路径 `normalizePath` 忽略 cwd）。
- 中段 `cd`（`echo x && cd y && cat > f`）→ `effectiveCwd` 返回 base（与旧一致），**不误判成错误步骤**（已声明 Out of Scope）。
- `cd ..`→父目录（合理）、`cd "带 空格 的 目录"`/`'单 引 号'`→正确解析；`cd -` 见 F1（minor）。
- `tool/result.meta.path` 兜底仍用 `log.cwd`，但那是规范绝对路径，与 cwd 无关。

**门禁**：`tsc --noEmit`=0；`biome check src/ tests/`=0 error（168 warn / 1 info，exit 0）；`build`=0；`go run ./cmd/specrune specs --check`=真错误 5（既有 path-ref：dsh-plugin-conventions L15、workflow-lite-bridge L94/L156/L158×2，与本改无关）；全量测试见上。

**Notes**：F1（minor）与 F2（nit）均 deferred，无新增 blocker/major，finding 全部终态；本轮未改动任何代码 / spec / 任务工件（仅追加本 review.md）。

## Round 1 收尾（F1 / F2 + 版本）

- **F1**：`effectiveCwd` 对 `cd -` 保持当前目录（不再拼成 `<base>/-`），加了单测。
- **F2**：`mainStepsFrom` 的 `review.md → 2.2` 判定改用 `effectiveCwd`（与 `collectStepSignals` 同一层）。
- **版本**：信号逻辑又变了（cd 解析），v3 投影还含缺失的 1.1 → `PROJECTION_VERSION` 3 → **4**，
  让 v3 投影作废重算，用户重启后才能看到 1.1。

## Verdict

**Round 1 — Verdict: green**（主会话确认，2026-12-07）。

- 验收 5 条通过；真实数据（`session-46d3e422`）`readTriggeredSteps` 从 `1.0,1.4,2.1,2.2` → **`1.0,1.4,1.1,2.1,2.2`**；
- 变异（`cmdCwd=log.cwd`）→ 新用例红；
- 不回归：无 cd 用会话 cwd、write/edit 绝对路径不受影响、中段 cd 与旧行为一致；
- F1（`cd -`）/F2（`mainStepsFrom` 的 2.2 判定）已修；
- 全量 1159/3（基线）、tsc 0、biome 0 error、build 0、`specs --check` 真错误 5；
- fork：`9b155eb`（cd 解析）→ `ba7dd43`（F1/F2）→ `fda3e57`（版本 4）。
