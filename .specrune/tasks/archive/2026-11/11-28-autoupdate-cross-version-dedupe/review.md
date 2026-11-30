# 质量检查：11-28-autoupdate-cross-version-dedupe

- 审查方式：inline（本会话无子代理派发工具，全部由主会话完成）。本轮**未修改任何代码/规范**，只重写本文件。
- 审查对象：`git diff HEAD` 的 `core/internal/cli/autoupdate.go`（md5 `48a51b7ce2a3d8e510633a52e2dbd358`）、`core/internal/cli/autoupdate_test.go`（md5 `4728cac72d402cdc54980244969dd849`）、`.specrune/spec/upgrade-contract.md`（+23/-3）。
- **Verdict: green**（主会话确认，2026-11-28；终轮无 blocker/major，F1–F13 全部 terminal，门禁全绿）
- **Candidate: green** —— 第 3 轮唯一开放项 F13 已补用例并用变异验证钉住；F1–F13 全部 terminal（verified / deferred）；本轮无新增 blocker/major；门禁全绿。`inline: weaker freshness`，最终 `Verdict` 由主会话记录。

## Findings

| id | severity | file:line | 摘要 | status |
|----|----------|-----------|------|--------|
| F1 | blocker | `core/internal/cli/autoupdate.go` | 调试残留 `dbg`/`SPECRUNE_AU_DEBUG` 污染 `.state/` 并打破 env 契约测试 | verified |
| F2 | major | `core/internal/cli/autoupdate.go:196-203` | 抢锁后二次检查被 `Result != disabled` 短路，较旧 CLI 可覆写较新记录 | verified |
| F3 | minor | `core/internal/cli/autoupdate.go:189-215` | `disabled` 状态在锁外写，两个写者可乱序覆盖 | verified |
| F4 | minor | `core/internal/cli/autoupdate.go:428-441` | 「安装器未推进版本」提示可能对没跑过安装器的轮次误报 | verified |
| F5 | minor | `core/internal/cli/autoupdate_test.go` | 测试覆盖缺口（不扫插件、disabled+较新、抢锁重读、空 `from`） | verified |
| F6 | nit | `.specrune/spec/upgrade-contract.md:71-73` | 「字符串相等按终态早退」表述绝对化 | verified |
| F7 | nit | `core/internal/cli/autoupdate.go:350-353` | 提示固定推荐 `npm i -g` | deferred（用户已确认接受「可能需要」兜底） |
| F8 | nit | 工作区 | 提交范围混入自动升级噪音与仓库根垃圾文件 | verified |
| F9 | major | `core/internal/cli/autoupdate_test.go:452-483` | `TestAutoUpdateLockRecheckSeesNewerRecord` 在抢锁前就早退，锁内重读守卫被删也全绿 | verified |
| F10 | minor | `core/internal/cli/autoupdate_test.go:409-447` | `TestAutoUpdateDisabledRecordNotOverwrittenByOlderCLI` 缺「不重扫」断言 | verified |
| F11 | minor | `core/internal/cli/autoupdate.go:189-192` | `disabled` 写入依赖抢锁，锁被占用时不写状态 | verified |
| F12 | nit | `core/internal/cli/autoupdate.go:158-160` | 早退注释称「不再扫 `.version`」，与 `started` 分支不符 | verified |
| F13 | major | `core/internal/cli/autoupdate.go:201-203` | 锁内「同版本非 `disabled` 让位」守卫无任何用例覆盖，删除后全绿 | verified |

### F1（blocker）调试残留 —— verified（R3 复核，R4 复核）

`grep -c "dbg\|AU_DEBUG"` 在 `autoupdate.go` / `autoupdate_test.go` 均为 `0`；`core/internal/cli/zz_debug_test.go` 不存在；`go test ./internal/cli -count=1` 876 passed（含 `TestEnvReadsAreContracted`）。

### F2（major）抢锁后二次检查 —— verified（R2 起，R4 复核）

现状 `autoupdate.go:197-203`：

```go
state = loadAutoUpdateState(repoRoot)
if autoUpdateRecordedNewer(state, cliVersion) {
	return
}
if state.Result != autoUpdateResultDisabled && state.LastCheckedVersion == cliVersion {
	return
}
```

`recordedNewer` 无条件早退，短路已拆开。变异 1/4 证明两条守卫都真的被执行（见 F9、F13）。

### F3（minor）`disabled` 在锁内写 —— verified（R2 起，R4 复核）

`acquireAutoUpdateLock`（`:189`）在 `autoUpdateEnabled` 判定（`:205`）之前，`defer lock.release()`（`:193`）；`disabled` 写入在 `:205-214`。锁无嵌套，`release` 按 token 校验后删文件，不堆积锁文件。副作用见 F11（已在规范里写明并接受）。

### F4（minor）提示不再误报 —— verified（R2 起，R4 复核）

`autoUpdateSpawnedPluginVersions`（`autoupdate.go:428-441`）只收 `Status` 为 `started`/`failed` 的条目。变异 3（去掉该 status 过滤）后 `TestAutoUpdateLogsInstallerVersionStuck` 的「上轮未跑安装器」子用例立刻红（`autoupdate_test.go:628`）——用例有效。

### F5（minor）覆盖缺口 —— verified（R4 复核）

新增用例逐条对上了 prd 的 4 条自动化 AC，多为行为级断言（`bytes.Equal` 逐字节、spawn 参数、日志文本）。R2 指出的两处偏弱已由 F9/F10 修好并验证。

### F6（nit）规范表述 —— verified（R4 复核）

`upgrade-contract.md:69-73` 已写明：字符串相等时「除 `disabled` 需再读一次开关外按终态早退」，`started` 分支的补 `completed` 由 `#auto-update-actions`「完成判定只看项目骨架」另行覆盖，与 `autoupdate.go:160-180` 一致。

### F7（nit）固定推荐 npm —— deferred

用户已确认接受：文案带「可能需要」兜底，安装器路径也可能是 exe 同级二进制。

### F8（nit）提交范围 —— verified（R4 复核）

`git status --porcelain -uall` 只剩 3 个改动文件 + 本任务目录（prd/design/implement/check/review/task.json），无自动升级噪音、无仓库根垃圾文件。

### F9（major）锁内二次检查的用例 —— verified（R3，R4 复核）

`autoupdate_test.go:452` 项目版本 `0.9.3`，CLI `0.9.4`，`autoUpdateNeeded("0.9.4","0.9.3")` 为 true ⇒ `projectOutdated` 为真，`:185` 的「都不落后就 return」不命中，必然走到 `:189` 抢锁。

变异 1（/tmp 副本，删 `autoupdate.go:198-200` 整段 `if autoUpdateRecordedNewer(state, cliVersion) { return }`）：

```
--- FAIL: TestAutoUpdateLockRecheckSeesNewerRecord
    autoupdate_test.go:477: 锁内重读到更新记录后不得 spawn: [{adapter: path:... args:[update --yes] ...}]
```

红在预期断言上，且是**唯一**失败项 —— 守卫被真正钉住。

### F10（minor）`disabled` 用例的「不重扫」断言 —— verified（R3，R4 复核）

`autoupdate_test.go:425-439` 有 scan 替身 + `scanned` 断言（文案「记录版本更新时不得重扫插件目录」）。变异 2（把 `autoupdate.go:168` 的 `if recordedNewer || !autoUpdateEnabled(repoRoot)` 退化成 `if !autoUpdateEnabled(repoRoot)`）：

```
--- FAIL: TestAutoUpdateDisabledRecordNotOverwrittenByOlderCLI
    autoupdate_test.go:438: 记录版本更新时不得重扫插件目录
```

### F11（minor）`disabled` 写入依赖抢锁 —— verified（R3，按接受处理）

实现不变（`autoupdate.go:189-192` 抢锁失败即 return），规范已补口径：`upgrade-contract.md:74-75`「配置 `auto_update.enabled: false` 时只写 `disabled` 状态、不 spawn（抢锁失败时本轮直接跳过、不写状态）」。用户已确认接受，规范与实现一致，闭环。

### F12（nit）早退注释 —— verified（R3，R4 复核）

`autoupdate.go:158-160` 为「先读状态做早退：记录不旧于当前 CLI 时不再扫插件目录与配置；`started` 分支只重读 `.version` 判断能否补 `completed`。」与 `:170-175` 的 `started` 分支行为一致。

### F13（major）锁内「同版本让位」守卫的用例 —— **verified（R4）**

守卫本身（`autoupdate.go:201-203`）：

```go
if state.Result != autoUpdateResultDisabled && state.LastCheckedVersion == cliVersion {
	return
}
```

这是**同版本并发去重**的最后一道闸：预检（`:161-180`）看到的是抢锁前的旧状态，两个同版本 hook 同时跑时，先赢的一方写盘并释放锁，后赢的一方只有在锁内重读才能发现「这一版本已经处理过」。规范明确要求它存在——`upgrade-contract.md:86-87`「同版本只在非 `disabled` 时放弃」。

R4 修法核实：新增 `TestAutoUpdateLockRecheckSeesSameVersionRecord`（`autoupdate_test.go:487-520`，紧跟 `TestAutoUpdateLockRecheckSeesNewerRecord` 之后）。项目版本 `0.9.3`（保证 `projectOutdated` 为真、必然抢锁），预检状态 `{LastCheckedVersion:"0.9.3", Result:completed}`，scan 替身写入 `{LastCheckedVersion:"0.9.4", Result:started}`（模拟同版本并发方已写盘），断言 0 spawn 且状态仍为 `{0.9.4, started}`。

变异 5（/tmp 副本，删掉 `:201-203` 三行）：

```
--- FAIL: TestAutoUpdateLockRecheckSeesSameVersionRecord
    autoupdate_test.go:512: 同版本已被另一个进程处理时不得 spawn: [{adapter: path:... args:[update --yes] ...}]
```

红在预期断言上，且是**唯一**失败项 —— F13 闭环。

## Rounds

### Round 1 — 2026-11-28

Diff: working tree vs HEAD。Reviewer: specrune-check（inline）。Candidate: red。
New: F1–F8。Verified: none。Notes: F1 为调试残留，F2/F3 为去重竞态，F4–F8 为质量项。

### Round 2 — 2026-11-28

Diff: working tree vs HEAD（`autoupdate.go` +80/-30、`autoupdate_test.go` +227、`upgrade-contract.md` +17/-1）。Reviewer: specrune-check（inline，只读，未改代码）。
Candidate: **red**。
Verified: F1、F2、F3、F4、F5、F6、F8。Deferred: F7（用户确认）。
New: F9（major）、F10（minor）、F11（minor）、F12（nit）。
Notes: 红线只来自新增 major F9。

### Round 3 — 2026-11-28

Diff: working tree vs HEAD（`autoupdate.go` md5 `48a51b7ce2a3d8e510633a52e2dbd358`、`autoupdate_test.go` md5 `8c3ca023ec7626a31ef629f14ccf02ed`、`upgrade-contract.md` +20/-3）。Reviewer: specrune-check（inline，只读，只写本文件）。
Candidate: **red**。
Verified: F9、F10、F11、F12（F1/F2/F3/F4/F5/F6/F8 同时复核，仍为 verified）。Deferred: F7（既有用户确认）。
New: F13（major）。
Notes: 第 2 轮 4 条遗留全部闭环，且 F9/F10 已用变异验证证明确实钉住行为；红线只来自本轮新发现的 F13（锁内同版本让位守卫无用例）。按默认 3 轮上限本轮原为最后一轮，由用户显式追加第 4 轮。

### Round 4 — 2026-11-28（终轮，用户显式追加）

Diff: working tree vs HEAD（`autoupdate.go` md5 `48a51b7ce2a3d8e510633a52e2dbd358` 不变、`autoupdate_test.go` md5 `4728cac72d402cdc54980244969dd849`（+1 用例）、`upgrade-contract.md` +23/-3）。Reviewer: specrune-check（inline，只读，只写本文件）。
Candidate: **green**。
Verified: F13（新增 `TestAutoUpdateLockRecheckSeesSameVersionRecord` + 变异 5 钉住）；F1–F12 全部复核仍为 verified / deferred。Deferred: F7（既有用户确认）。
New: 无。
Notes: F13 是本轮唯一开放项，已补用例并证明删守卫后该用例单独变红。四条既有变异（1/2/3 + 同版本守卫）复跑全部仍有效。门禁全绿（见下表）。`inline: weaker freshness`——本轮为一次从 ledger 出发的全新 pass，未改代码/规范，满足 green 条件 1–4。

## 验收标准（prd.md）对照

| # | AC 摘要 | 证据 | 自动化 |
|---|---------|------|--------|
| 1 | 记录 `0.9.5`/项目 `0.9.5`/CLI `0.9.4` → 0 spawn 且状态逐字节不变 | `TestAutoUpdateOlderCLIDoesNotRescanOrRewrite`（`autoupdate_test.go:366`，`bytes.Equal` + 不重扫） | ✅ |
| 2 | 记录 `0.9.5`/`started`、项目已到 `0.9.5`、插件 `pi` 仍 `0.9.2` → 补 `completed`（`lastRunVersion=0.9.5`），插件落后不阻塞、不扫插件 | `TestAutoUpdateCompletesWhenProjectAdvancedIgnoringPlugin`（`:522`） | ✅ |
| 3 | 记录 `0.12.0-9-g39b08130`/项目 `0.11.4`/CLI `0.12.0` → 仍全量检测并 spawn `update --yes` | `TestAutoUpdateEqualVersionOrderStillTriggers`（`:558`） | ✅ |
| 4 | 同一适配器连续两轮 `from` 相同 → 日志出现 `npm i -g specrune-<adapter>@latest`；`from` 变化时不出现 | `TestAutoUpdateLogsInstallerVersionStuck`（`:589`，5 个子用例） | ✅ |
| 5 | `go test -run AutoUpdate` 全过、`go vet` 无输出、`gofmt -l` 空、`specs --check` 通过、规范与实现一致；**本仓库连续两次 `session.context` 只 spawn 一次** | 前四项本轮命令实测通过（见下表）；规范一致性人工核对；**最后一句真机 E2E 未自动化** | ⚠️ 部分：E2E 未自动化 |

> AC5 的「本仓库连续两次 `session.context` 只 spawn 一次」**未自动化**：hook 拉起的是 npm 全局 `specrune.CMD` = `v0.11.4`，不含本次 diff；仓库当前 `.specrune/.state/auto-update.json` 仍是旧行为留下的 `lastCheckedVersion:"v0.11.4"` / `result:"started"`，而 `bin/specrune.exe` 已是 `v0.12.0-13-gf70b40b3`。真机验证需用 `bin/specrune.exe` 跑两次真 hook。这是 prd 明写的「验证」项，不是单测项，故不阻塞 green。

## 规范一致性（`.specrune/spec/upgrade-contract.md`）

| 规范条款 | 位置 | 实现 | 一致 |
|----------|------|------|------|
| 去重记录单调：严格更新则不重扫/不覆写/不 spawn，只允许 `started→completed` | `:69-73` | `autoupdate.go:161-180`、`autoUpdateRecordedNewer:225-230` | ✅ |
| 字符串相等按终态早退（`disabled` 再读开关；`started` 补 completed） | `:71-73` | `:163-180` | ✅ |
| 版本序相等但字符串不同（dev vs 发布版）仍全量检测 | `:72-73` | `autoUpdateRecordedNewer` 用 `>0` 而非 `>=0`；`:558` 用例 | ✅ |
| `disabled` 在锁内写；抢锁失败本轮跳过不写状态 | `:74-75` | `:189-214` | ✅ |
| 抢到锁后重读：严格更新无条件让位（含 `disabled`），同版本只在非 `disabled` 放弃 | `:85-87` | `:197-203` | ✅ |
| 完成判定只看项目骨架，`started` 分支不扫插件 | `:89-93` | `reconcileAutoUpdateState:411-421` | ✅ |
| 安装器未推进版本时日志提示（仅 `started`/`failed`、`from` 相同非空） | `:94-99` | `autoUpdateSpawnedPluginVersions:428-441`、`:346-357` | ✅ |
| 子进程 env 固定 `SPECRUNE_AUTO_UPDATE=0`（cli-contract 约束） | cli-contract | `autoUpdateChildEnv:790-799` | ✅ |

## 变异验证（/tmp/au-mut 副本，未动仓库）

| # | 变异 | 期望/实际 | 结果 |
|---|------|-----------|------|
| 1 | 删锁内 `if autoUpdateRecordedNewer(...) { return }`（`:198-200`） | `TestAutoUpdateLockRecheckSeesNewerRecord` 红（`:477`），唯一失败 | ✅ 钉住 |
| 2 | `if recordedNewer \|\| !autoUpdateEnabled(...)` 退化为 `if !autoUpdateEnabled(...)`（`:168`） | `TestAutoUpdateDisabledRecordNotOverwrittenByOlderCLI` 红（`:438`） | ✅ 钉住 |
| 3 | 去掉 `autoUpdateSpawnedPluginVersions` 的 status 过滤（`:434-436`） | `TestAutoUpdateLogsInstallerVersionStuck/上轮未跑安装器` 红（`:628`） | ✅ 钉住 |
| 4 | 删锁内同版本守卫（`:201-203`，= 本轮 F13 变异） | `TestAutoUpdateLockRecheckSeesSameVersionRecord` 红（`:512`），唯一失败 | ✅ 钉住 |
| — | 基线（未变异） | `go test -run AutoUpdate` 36 passed | ✅ |

## 执行的命令与结果（Round 4）

| 命令 | 结果 |
|------|------|
| `cd core && go test ./internal/cli -count=1` | 876 passed |
| `cd core && go test ./internal/cli -run AutoUpdate -count=1`（/tmp 副本基线） | 36 passed |
| `cd core && go vet ./...` | exit 0，无输出 |
| `gofmt -l core/internal/cli` | 空 |
| `./bin/specrune.exe specs --check` | 「规格引用校验通过…」，exit 0 |
| `grep -c "dbg\|AU_DEBUG"`（两个 cli 文件） | `0` / `0` |

## E2E 补验（2026-11-29）

用发布版二进制 `specrune-windows-x64/bin/specrune.exe`（`v0.12.1`，含 `51b74607`）真机跑 `hook-serve`，每帧一个进程，连续三帧 `session.context`。

准备：备份 `.specrune/.state/auto-update.json`，删除状态文件并把 `.specrune/.version` 回退为 `v0.11.4`，模拟项目落后。

| 轮次 | 结果 |
|------|------|
| 第 1 帧 | 日志新增 `[..] specrune auto-update v0.12.1` + `$ ... update --yes`，`.version` 推进到 `v0.12.1`，state 写 `started` / `lastCheckedVersion=v0.12.1` |
| 第 2 帧 | 日志增量 0 字节，0 spawn；state 由 `started` 补成 `completed`（`lastRunVersion=v0.12.1`），插件版本不参与判定 |
| 第 3 帧 | 日志增量 0 字节，0 spawn，state 不变 |

三次帧响应均为 706 字节、stderr 为空；测试窗口内 `grep -c "specrune auto-update v"` = **1**。AC5 通过。

## E2E 补验（2026-11-30）：recordedNewer 早退

场景：npm 全局 `specrune.CMD` = `v0.12.1` 留下 `.state/auto-update.json` 记录 `{lastCheckedVersion: v0.12.1, result: completed}`；再用 `go build` 造一个版本序严格更旧的 dev 二进制真机跑 `hook-serve`，验证较旧 CLI 早退（`core/internal/cli/autoupdate.go:161-166` 与 `autoUpdateRecordedNewer` 的 `>0` 判据）：不 spawn、不重扫、不覆写记录。

环境：Windows 11，仓库 `C:\Users\jiasui\Documents\Repos\SpecRune` @ `e0a8645e`（`git describe` = `v0.12.1-2-ge0a8645e`）。两个二进制都由 HEAD 构建，只经 `-ldflags -X main.version=...` 注入版本串：

- `bin/specrune-au-old.exe` = `v0.12.0-9-g39b08130`（版本序严格更旧）
- `bin/specrune-au-dev.exe` = `v0.12.1-2-ge0a8645e`（版本序与 `v0.12.1` 相等）

帧：LSP 分帧 `{"id":N,"method":"session.context","params":{"repoRoot":"C:/...","mode":"split","contextKey":"au-e2e-old"}}`，每帧一个新 `hook-serve` 进程。

| 阶段 | 预置 state | 运行二进制 | 结果 |
|------|-----------|-----------|------|
| 对照 | `{lastCheckedVersion: v0.12.1-2-ge0a8645e, result: started}` | `v0.12.1-2-ge0a8645e`（与记录同串） | state 由 `started` 补成 `completed`（md5 `84d20d0f…` → `c4c7323a…`），日志 5661887 字节不变，0 spawn —— 证明帧确实进了 `maybeTriggerAutoUpdate`，写盘可观测 |
| 目标 | 上一步留下的 `{v0.12.1-2-ge0a8645e, completed}` | `v0.12.0-9-g39b08130`（严格更旧）× 3 帧 | 三帧 state md5 均 `c4c7323a8062…` 不变，日志 5661887 字节不变，响应各 1022 字节、stderr 空，0 spawn |

对照帧响应为 0 字节（冷启动超过 `session.context` 的 800ms 预算，`served=false` 不写响应）；自动升级在派发之前跑，state 翻转仍是这条路径跑过的证据。测试后 state 已还原为原文件（md5 `58437b44e3ac86bff88c92cdc061f51e`）。

结论：`autoUpdateRecordedNewer` 早退在真机成立——较旧 CLI 既不 spawn 也不覆写较新记录；与记录同串时仍走 `started` 补 `completed`。**局限**：旧版二进制是 HEAD 代码 + 旧版本串，验的是守卫本身，不是修复前的二进制（那版没有守卫）。

## 决策沉淀（promotion check）

D1（单调去重）、D2（完成判定只看项目骨架）、D3（安装器未推进时写日志提示）三条均已落在 `.specrune/spec/upgrade-contract.md#auto-update-trigger` / `#auto-update-actions`，无需再提 `Promote:`。

## 未验证项

- ~~AC5 的真机 E2E「本仓库连续两次 `session.context` 只 spawn 一次」未自动化、本轮未跑~~ → 2026-11-29 已补验，见上节。
- ~~recordedNewer 早退（较旧 CLI 不覆写较新记录）只有单测~~ → 2026-11-30 已补验，见「E2E 补验（2026-11-30）：recordedNewer 早退」。
- 未跑 `task lint`（`go fix` + `golangci-lint`）；本轮按要求只跑了 go test / vet / gofmt / `specs --check`。
