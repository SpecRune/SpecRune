# Review ledger

## Findings

### F1 · major · plugins/dsh/src/install.mjs:454,814 + plugins/dsh/test/install.test.mjs

Evidence: F2 的 bug fix 改了逻辑分支——`deselectBundle` 的 dry-run 返回值由 `"planned"` 改成
`"planned-removal"`（`install.mjs:454`），并新增映射键 `"planned-removal": "将取消登记"`
（`:814`）——但 `uninstall --dry-run` 路径**零测试覆盖**：`plugins/dsh/test/` 里 `uninstall`
共 7 处调用（`install.test.mjs:537,569,987,994,1016,1187,1210`）全部不带 `--dry-run`；
`grep -rn "dry-run" plugins/dsh/test/ | grep -i uninstall` 无命中；`grep -rn "planned\|将取消"
plugins/dsh/test/` 无命中。仅有的两条 dry-run 用例（`install.test.mjs:804,817`）都覆盖
install 侧，`:826` 断言的是 `[dry-run] 组合包: 登记到`。因此把 `:454` 改回 `"planned"` 或
删掉 `:814` 的映射键，118 条测试仍全绿，F2 会静默复发——这正是「bug fix 无回归测试 /
测试弱到抓不住该 bug」（specrune-review Step 4 测试覆盖；severity 定义 major 的
「logic without a test」）。prd AC3 只要求输出正确、AC6 只要求不回归，故 AC 本身达成，
缺的是锁住它的用例。

- R1 open: 建议补一条 `uninstall --dry-run` 用例（沙箱 HOME 预置 `dsh.profile.bundles` 含
  `specrune-dsh-host`，断言 stdout 含 `组合包: 将取消登记`、不含 `将登记`，且不写盘）。
- R2 verified: 用例已加在 `install.test.mjs:835-866`（`uninstall --dry-run 只打印取消登记计划，不写盘`）：
  先 `install` 真登记，再 `uninstall --dry-run`；断言 `match(/组合包: 将取消登记/)`、
  `doesNotMatch(/组合包: 将登记/)`、`match(/\[dry-run\] pnpm remove specrune-dsh-host specrune-panel/)`，
  并逐字比对 manifest / 状态文件 / pnpm log 未变、`bundlesOf === ["specrune-dsh-host"]`。独立重做变异：
  返回值改回 `"planned"` → 用例红（实际输出「组合包: 将登记」）；删 `"planned-removal": "将取消登记"`
  映射键 → 用例红（实际「组合包: 未登记」，落到 `?? "未登记"` 兜底）。三条断言均被证明有效。
  断言逻辑核验：`"将取消登记".includes("将登记") === false`（字符序列 将|取|消|登|记，「将」后是「取」），
  故 `doesNotMatch(/组合包: 将登记/)` 不会被正确输出误伤——反向断言成立。残留盲区另记 F7。

### F2 · minor · .specrune/tasks/archive/2026-11/11-13-dsh-plugin-bundle/implement.jsonl:1

Evidence: F4 的根因是「引用 `.specrune/spec/dsh-host.md`，该文件在本仓库不存在」，但本轮只修了
`check.jsonl`，同目录 `implement.jsonl:1` 仍引用同一文件。该文件在当前分支与 master 均不存在
（`git cat-file -e master:.specrune/spec/dsh-host.md` 失败；`git cat-file -e HEAD:.specrune/spec/dsh-host.md`
失败），只存在于 `fix/panel-wizard-step-fn` 分支（`82e5461f`）。同一任务目录里一半修好、一半仍悬空，
后续按 implement.jsonl 溯源会再次踩空。R4 字面只要求 check.jsonl，故 AC 达成；属 partial requirement。
（`11-13/prd.md:13` 也引用该文件，但那是归档任务的历史记录，可保留。）

- R1 open: 与 check.jsonl 同样改成 `.specrune/spec/subagents.md`（或注明该文件已并入
  `subagents.md#dsh-host-integration`）。
- R2 verified: `implement.jsonl:1` 已改指 `.specrune/spec/subagents.md`（文件存在，`:336` 有
  `{#dsh-host-integration}` 锚点；逐行 `JSON.parse` 通过）。reason 与目标文件相符：`:341` 三类代理定义、
  `:344-350` 组合包登记 + 受管块迁移语义。全仓 `grep dsh-host.md` 的 jsonl 命中已归零（仅剩
  `11-13/prd.md:13`、`11-13/review.md` 等历史记录，Round 1 已认定可保留）。

### F3 · minor · .specrune/tasks/archive/2026-11/11-13-dsh-plugin-bundle/check.jsonl:1

Evidence: `file` 已改指 `.specrune/spec/subagents.md`（文件真实存在 ✓），但 `reason` 仍声称
「受管块语义、**技能发现链接**、以及新增组合包登记后是否破坏既有断言」。`grep -n "链接"
.specrune/spec/subagents.md` 无命中——「插件自带技能的发现链接」原在
`dsh-host.md:11`（`## 插件自带技能的发现链接 {#dsh-plugin-skill-discovery}`，内容为
`<home>/skills/<name>` → `../specrune/skills/<name>` 的符号链接契约），`subagents.md` 的 DSH 段
只有「技能只落共享根 `.agents/skills/`」（`:343`），没有该链接契约。改指后 reason 的这一项在
目标文件里找不到依据（原引用有依据，故属本 diff 引入的新不一致）。AC 只要求「引用的文件真实存在」，
已达成。

- R1 open: reason 去掉「技能发现链接」或改为「技能落点」；若要保留该契约的规范承载，
  需主会话判断是否补进 `subagents.md`（规范改动归主会话，check 不编辑 spec）。
- R2 verified: reason 已改为「受管块只剩迁移职责、宿主侧接线是组合包登记（先摘旧块再登记）、三类子代理定义」，
  三项在 `subagents.md` 均有依据：`:349`「受管块只剩**迁移职责**」、`:344-350` 组合包登记与先摘后登记、
  `:341` `specrune-{implement,check,research}.md` 三份代理定义。「技能发现链接」已删除，不再有失据项。

### F4 · nit · plugins/dsh/src/install.mjs:851,838

Evidence: 摘要同一行中英混排。沙箱实测（临时 HOME、bundles 含本包、patch 有旧受管块）：
`组合包: 将取消登记 / 旧受管块: planned`。`scrub.action` 直接原文输出、未过 `BUNDLE_ACTIONS`
映射，install 摘要（`:838`）同样打印 `旧受管块: planned`。本 diff 让新的中文「将取消登记」
与紧邻的英文 `planned` 对比更突兀，但属既有行为、非本 diff 引入，且 install/uninstall 两侧
一致（不是新矛盾）。

- R1 open: 可顺手给 `scrub.action` 也加标签映射（如「将摘除 / 已摘除」）。
- R2 deferred: 主会话按 Round 1 建议 defer（prd Out of Scope 只列评审原文的 F5/F6，未要求本项）；
  既有行为、非本 diff 引入，install/uninstall 两侧一致。留作后续顺手项。

### F5 · nit · .specrune/tasks/11-16-pr110-fixes/task.json

Evidence: `"branch": "feat/dsh-specrune-goal"`，而实际分支是 `fix/dsh-plugin-bundle-spec`
（`git rev-parse --abbrev-ref HEAD` 与 `prd.md:6` 都写明）。任务元数据与实际不符。

- R1 open: 改 `branch` 字段。
- R2 verified: `task.json` 的 `branch` 已改为 `fix/dsh-plugin-bundle-spec`，与
  `git rev-parse --abbrev-ref HEAD`、`prd.md:6` 一致；文件 `JSON.parse` 通过。

### F6 · nit · .specrune/tasks/archive/2026-11/11-13-dsh-plugin-bundle/evidence/

Evidence: `11-13/review.md` 的 F7 verified 与 Round 3 Notes 以 `evidence/panel-5-components.png`
为面板证据，但该文件已被本分支 HEAD 提交 `8f418e04`（`Delete …/panel-5-components.png`）删除，
目录只剩 `install-output.txt`，归档证据悬空。既有问题、非本 diff 引入，不阻塞本任务。

- R1 open: 可补回截图或改 review.md 的证据引用。
- R2 deferred: 归档证据悬空是既有问题（截图由 `8f418e04` 删除），非本 diff 引入；本轮无新增证据文件。

### F7 · minor · plugins/dsh/src/install.mjs:813 + plugins/dsh/test/install.test.mjs:853-854

Evidence: `BUNDLE_ACTIONS.planned = "将登记"`（install 摘要用的那一半映射）在测试里没有任何断言。
变异实测（把 `planned` 映射改成「将取消登记」，即 install 侧方向反了）：
`npm --prefix plugins/dsh test` 仍 **119 pass / 0 fail**，`--dry-run` 三条用例也全绿。原因有两层——
(a) install 摘要「组合包: 将登记」无断言；(b) 新增用例的反向断言 `doesNotMatch(/组合包: 将登记/)`
在两条映射同值时失效（输出「组合包: 将取消登记」不含「组合包: 将登记」）。属「测试弱到抓不住该 bug」
的 minor；`planned` 键是既有行为、本 diff 未改，prd AC 未要求，故不阻塞本轮。

- R2 deferred: 建议后续在 `--dry-run 只打印计划，不写盘`（`:817`）里补
  `assert.match(res.stdout, /组合包: 将登记/)`，锁住 install 侧；这样 uninstall 的正反断言才真正独立。

### F8 · nit · plugins/dsh/test/install.test.mjs:851-852

Evidence: 注释称「两条断言一正一反，把 `deselectBundle` 的 dry-run 返回值锁在 `"planned-removal"` 上」；
实际锁住的是**输出文案**，不是返回值字面——把键名改成 `"plannedRemoval"` 并同步改映射仍绿。
不影响断言有效性，仅注释比实际强。

- R2 deferred: 措辞可收紧为「锁住 uninstall 摘要的取消登记文案」。

## Rounds

### Round 1 — 2026-11-16

Diff: working tree vs HEAD（3 个修改：`.specrune/spec/subagents.md`、`plugins/dsh/src/install.mjs`、
`.specrune/tasks/archive/2026-11/11-13-dsh-plugin-bundle/check.jsonl`；+18/−15）
Reviewer: specrune-check（子代理，fresh round 1）
Candidate: red
Verdict: （待主会话记录）
New: F1、F2、F3、F4、F5、F6
Verified: none（首轮）
Notes:

本轮只写 `review.md`，未改代码、规范、任务工件或模板。

**逐条验收（prd.md:36-43）**

| AC | 结果 | 证据 |
|---|---|---|
| 1. 不再声称受管块是现役接线、不再引用 README 手工删除指引 | 达成 | `subagents.md:344-351` 改成「宿主侧接线是**组合包登记**」+「受管块只剩**迁移职责**」+「不再需要手工删除」；DSH 段无「按 README 手工删除」句（`:350` 的「不再需要手工删除」是否定式声明）；`grep -n "手工删除" plugins/dsh/README.md` 无命中，README 已无该段 |
| 2. 冒烟核对项改成核对组合包登记 | 达成 | `subagents.md:393-398`：「跑完核对真 profile 的 `dsh.profile.bundles` 仍含 `specrune-dsh-host`」 |
| 3. `uninstall --dry-run` 输出「组合包: 将取消登记」 | 达成 | 沙箱实测：`组合包: 将取消登记 / 旧受管块: absent`（见下）；`install.mjs:454,814` |
| 4. uninstall 摘要 profile 路径与 install 一致（manifest） | 达成 | `installSummary:832` 与 `uninstallSummary:848` 都用 `profileManifestPath(targets)`；实测两命令均打印 `profile: desktop（…/package.json）` |
| 5. `11-13/check.jsonl` 引用的文件真实存在 | 达成 | `.specrune/spec/subagents.md` 存在，锚点 `{#dsh-host-integration}` 在 `:336`（reason 里的「技能发现链接」无依据另见 F3） |
| 6. `npm --prefix plugins/dsh test` 不回归；`specs --check` 通过 | 达成 | 118 pass / 0 fail；`specrune specs --check` 退出 0（「没有悬空引用…56 条文档示例」）；`node --check plugins/dsh/src/install.mjs` 通过 |

**事实核对（规范 ↔ 实现）**

- 组合包登记进 `dsh.profile.bundles`：`profileManifestPath = join(profileDir,"package.json")`
  （`:378-380`）、`withBundles` 只改 `dsh.profile.bundles`（`:423-427`）、`selectBundle`
  幂等追加到末尾（`:439-446`）。✓
- 5 条 loader 条目住包自带 `cordis.patch.yml`：`plugins/dsh/package.json:22-26` 有
  `dsh.bundle.patch: "./cordis.patch.yml"`；该文件恰好 1 条 `insert`、5 个 id
  （`specrune`、`specrune-subagent-{implement,check,research}`、`specrune-panel`），
  测试 `package.test.mjs` 锁住（118 条全绿）。✓
- 安装器不再往 profile patch 写条目：全文件只有 `scrubProfileBlock:721` 写
  `targets.profilePath`（摘块），无插入路径；全新 profile 无 patch 时不创建（`:718`）。✓
- 旧受管块只剩迁移职责（先摘后登记）：`mergeOwnedConfig:697-698` 先
  `scrubProfileBlock` 再 `selectBundle`；`:692-694` 注释与「反序会让同 id 插两次」一致。✓
- README 已无「手工删除指引」：`grep -n "手工删除\|manual" plugins/dsh/README.md` 无命中；
  README:68-71 明写「重装时自动迁移：先摘块、再登记组合包」。✓
- `CLI 已不再识别 init --dsh`：`core/internal/cli/init_test.go` 的
  `TestInitRejectsRemovedPlatformFlags` 含 `{"--dsh"}` 并断言退 2；`core/` 内无平台 legacy
  检测（grep 无相关命中）。✓

**dry-run 方向实测**（`mktemp -d` 沙箱 HOME/DSH_HOME，`node plugins/dsh/bin/specrune-dsh.mjs`）

- 已登记 → `uninstall --dry-run`：
  `组合包: 将取消登记 / 旧受管块: absent`，`profile: desktop（…/package.json）`。✓
- 已登记 + 旧受管块 → `uninstall --dry-run`：
  `组合包: 将取消登记 / 旧受管块: planned`（F4 的英文原文泄漏）。✓
- 未登记 → `uninstall --dry-run`：`组合包: 未登记`。✓
- 旧块存在、未登记 → `install --dry-run`：
  `[dry-run] 组合包: 登记到 …/package.json；旧受管块将摘除`，摘要 `组合包: 将登记`，
  盘上 patch/manifest 均未写（dry-run 不写盘）。✓ `selectBundle` 未被误改（`:443` 仍是
  `"planned"`）。

**`planned` 字面值的其它调用点**：只有 `install.mjs:701`（`bundle.action === "planned"`，
来自 selectBundle）与 `:702`（`block.action === "planned"`，来自 `scrubProfileBlock:722`），
两者都不经过 `deselectBundle`，不受本次改值影响；`deselectBundle` 唯一调用点是
`scrubOwnedConfig:744`。✓

**其它**：`specrune specs --check` 通过；`tauri-revive/` 未被 git 跟踪（本地残留），
不影响「CLI 不再识别 init --dsh」的结论。

### Round 2 — 2026-11-16

Diff: working tree vs HEAD（5 个修改：`.specrune/spec/subagents.md`、`plugins/dsh/src/install.mjs`、
`plugins/dsh/test/install.test.mjs`、`11-13/{check,implement}.jsonl`；+52/−16；`11-16/task.json`
在 untracked 任务目录内）
Reviewer: specrune-check（子代理，fresh round 2）
Candidate: green
Verdict: green（主会话裁定。Round 2 fresh 复核：F1 verified（新增用例三断言有效，独立重做两变异均转红）、F2/F3/F5 verified，F4/F6/F7/F8 均 deferred（既有问题或 nit）。119 tests 全绿、specs --check 通过。F1 的反向断言经独立验证不会被「将取消登记」误伤。）
Verdict: （待主会话记录）
New: F7、F8
Verified: F1、F2、F3、F5
Deferred: F4、F6
Notes:

本轮只写 `review.md`，未改代码、规范、任务工件或模板。为验证 F1，临时改过
`plugins/dsh/src/install.mjs` 做变异实验，每次都从备份恢复并核对
`shasum -a 256 = f27a1667ae70467235d15ec701c78093cfae0e021f0954e34302b953eab32bdb` 与
`git diff` 三处预期改动一致。

**F1 复核（最关键）：新增用例能否抓住「方向反了」**

用例 `install.test.mjs:835-866`，三条核心断言：

1. `assert.match(res.stdout, /组合包: 将取消登记/)` —— 正向锁。
2. `assert.doesNotMatch(res.stdout, /组合包: 将登记/)` —— 反向锁。
3. `assert.match(res.stdout, /\[dry-run\] pnpm remove specrune-dsh-host specrune-panel/)`。

**反向断言是否会被正确输出误伤？不会。** `"将取消登记".includes("将登记") === false`：
字符序列是 将|取|消|登|记，「将」后面紧接的是「取」不是「登」；而 `doesNotMatch` 找的是
连续串「组合包: 将登记」，实际输出是「组合包: 将取消登记 / 旧受管块: absent」，中间隔了「取消」。
node 实测确认 `/组合包: 将登记/.test("  组合包: 将取消登记 / 旧受管块: absent")` 为 `false`。

**独立重做的变异实验**（只跑 `--test-name-pattern="uninstall --dry-run"`）：

| 变异 | 结果 | 实际输出 |
|---|---|---|
| A. `deselectBundle` dry-run 返回值改回 `"planned"` | ✖ 红 | `组合包: 将登记 / 旧受管块: absent`，正向断言报 `did not match /组合包: 将取消登记/` |
| B. 删掉 `"planned-removal": "将取消登记"` 映射键 | ✖ 红 | `组合包: 未登记`（落到 `bundleActionLabel` 的 `?? "未登记"` 兜底） |
| C. `planned: "将登记"` → `"将取消登记"`（install 侧反向） | ✔ 全绿（119 pass） | 盲区 → F7 |

A、B 正是 Round 1 指出的两种回归，均被抓住；F1 可标 verified。C 暴露的对称盲区记 F7（minor，不阻塞）。

**逐条验收（prd.md:38-43，确认 fix 轮未破坏）**

| AC | 结果 | 证据 |
|---|---|---|
| 1. 不再声称受管块是现役接线、不再引用 README 手工删除指引 | 达成 | `subagents.md:344-350`：接线=组合包登记、受管块「只剩**迁移职责**」、「不再需要手工删除」；DSH 段（`:336-350`）无 README 手工删除指引（`:171` 的「手工删除」在 codex 平台段，非 DSH） |
| 2. 冒烟核对项改成核对组合包登记 | 达成 | `subagents.md:393-398`：「跑完核对真 profile 的 `dsh.profile.bundles` 仍含 `specrune-dsh-host`」（`:397`） |
| 3. `uninstall --dry-run` 输出「组合包: 将取消登记」 | 达成 | 沙箱实测：已登记 → `组合包: 将取消登记 / 旧受管块: absent`；未登记 → `组合包: 未登记`；`install.mjs:454,814` |
| 4. uninstall 摘要 profile 路径与 install 一致（manifest） | 达成 | `installSummary:832`、`uninstallSummary:848` 都用 `profileManifestPath(targets)`；实测两命令均打印 `profile: work（…/profiles/work/package.json）` |
| 5. `11-13/check.jsonl` 引用的文件真实存在 | 达成 | `.specrune/spec/subagents.md` 存在；`:336` 有 `{#dsh-host-integration}`；reason 三项均有依据（F3 R2 verified） |
| 6. `npm --prefix plugins/dsh test` 不回归；`specs --check` 通过 | 达成 | **119 pass / 0 fail**（Round 1 118 + 新增 1）；`specrune specs --check` 退出 0 |

**必跑命令输出**

- `npm --prefix plugins/dsh test`：`tests 119 / pass 119 / fail 0 / duration_ms 26772`
- `specrune specs --check`：`规格引用校验通过：没有悬空引用…文档示例 56 条…`，`[exit=0]`
- 沙箱实测（`mktemp -d` + 假 pnpm/specrune，`node plugins/dsh/bin/specrune-dsh.mjs`）：
  - 已登记 → `uninstall --dry-run`：`组合包: 将取消登记 / 旧受管块: absent`，manifest 逐字未变
  - 未登记 → `uninstall --dry-run`：`组合包: 未登记`
  - 未登记 → `install --dry-run`：`[dry-run] 组合包: 登记到 …/package.json`，摘要 `组合包: 将登记`，不写盘

**新测试的 flaky / 沙箱风险**

- 沙箱 HOME：`run()` 固定 `HOME=USERPROFILE=DEFAULT_HOME`（模块级 `tempDir`），用例再用
  `--home s.home` 指定 home；`fakeBinary()` 的假 CLI 不写真实 `~/.agents/skills`。不碰真 HOME ✓
- 同步性：`spawnSync` + 假 pnpm 同步退出，`readFileSync(s.log)` 与盘上比对无竞态 ✓
- 重复单跑 3 次：每次 `pass 1 / fail 0`，耗时 1.1–1.5s，无抖动 ✓
- 跨平台：断言只做字符串/JSON 比较，无 shell 引用、无平台特定路径；假 pnpm 的 Windows 分支与既有用例一致 ✓
- 未新增 import，`readFileSync/existsSync/join` 等均为既有导入 ✓

**规范 ↔ 实现 ↔ README 三方一致（复核，无新矛盾）**

- `subagents.md` 新文本「5 条插件行住包自带 `cordis.patch.yml`」↔ `plugins/dsh/package.json`
  的 `dsh.bundle.patch: "./cordis.patch.yml"`、`cordis.patch.yml` 恰 5 个 `id` ✓
- 「重装时先摘旧块、再登记组合包」↔ `mergeOwnedConfig:697-698` 顺序 ✓
- 「卸载会取消组合包登记、摘遗留受管块并清中立目录」↔ `scrubOwnedConfig` + `uninstallExtra` ✓
- README:6-7、68-70 与 `subagents.md` 新文本同义，无矛盾 ✓

**遗留提示（非 finding）**：`11-16-pr112-fixes` 的 prd/task 描述里也提到「台账引用不存在的
`dsh-plugin-skill-discovery` 与 `dsh-host.md`」，与本任务改的是同一处 11-13 台账；两条线若都动
会冲突，主会话可留意先后顺序。
