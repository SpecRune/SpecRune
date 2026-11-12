# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/speccheck.go:289
围栏状态机用 `strings.HasPrefix(trimmed, "```")` 判定开合，围栏内出现**带信息串的关闭形态**（围栏里贴 ```` ```go ```` 示例）被当作关闭，围栏状态提前翻转，其后正文的 markdown 链接**全部漏报**（静默，check 仍退 0）。
Evidence: 夹具散文 ```` ```md / 示例 / ```go / x / ``` / 正文 [真](ghost-real.md) ````，当前源码二进制 `specs --check` 对 `ghost-real.md` 零输出；去掉 ```go 行后正常报出。CommonMark 规定关闭围栏标记后只能有空白，```go 在围栏内是内容行。本仓 spec 当前无该形态实例，属潜在缺陷。

**同族第二形态（长度不等）**：四反引号 ```` ```` ```` 开栏、内部 ``` 是内容，实现按 HasPrefix 判定当关闭——围栏内链接误报、其后正文链接漏报，两头都错。
Evidence: 夹具 ```` ````md / 示例 / ``` / 围栏内 [内](ghost-in.md) / ```` / 正文 [真](ghost-out.md) ````，实测报 ghost-in.md（应不报）、不报 ghost-out.md（应报）。CommonMark 要求关闭标记长度不短于开栏。
**修法**：开栏记录定界符字符与长度，仅同字符且长度不短于开栏、标记后仅余空白的行才关闭。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F2 · major · core/internal/specrune/speccheck.go:443
`proseLinkSkippable` 漏掉三种非仓库路径形态，各误报一条 path-ref：协议相对 `//host/a.md`、绝对路径 `/etc/hosts`、带查询串 `missing.md?raw=1`。
Evidence: 三条链接同放一个散文文件，`specs --check` 各报一条「markdown 链接目标不存在」。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F3 · major · .specrune/spec/task-lifecycle.md:120
gate gotcha 段已过时：上游 `6ce042de`（#100）已把 `TestSpecCheckGateActiveManifestsFitBudget` 改为 `IsActiveTask` 跳过 terminal 任务，条目仍写旧行为并"上游修复建议见 #100"。
Evidence: `git show 6ce042de` 为上游合并的修复；feat 分支该段文本未跟进。
- R1 open

### F4 · minor · .specrune/spec/engineering.md:23
`specrune update` 被塞进"对外写操作"的排除项（"`specrune update` 之外的对外写操作"），但 update 是本地操作、本就不属于对外写操作；真正要区分的是 update 可自主、push/PR/发布需授权。
Evidence: 句面逻辑：排除项与主语同类才成立。
- R1 open

### F5 · minor · .agents/skills/specrune-next/SKILL.md:59
Step 4 排在 Step 3 之后，但语义属 `task start` 成功后立即执行（Step 2 路由与 Step 3 加载步骤之间）；"Present → drive the task with exactly one goal" 读作义务，缺「单轮小任务可不立」的判据。
Evidence: 步骤编号顺序与实际触发时点不符；实测中 README 类小任务立 goal 是纯仪式开销。
- R1 open

### F6 · minor · bin/specrune（工作区未跟踪）
本地二进制停在 2026-11-11 02:55 的 PR #104 首版（F9 修复前），任何用 `bin/specrune` 做的验证都得到过时行为；重审首轮即因此误判「去重失效」为 blocker。
Evidence: 同一夹具用 `bin/specrune` 双报 index-ref+path-ref，用当前源码构建只报 index-ref。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F7 · nit · .agents/skills/specrune-finish-work/SKILL.md:16
与 specrune-next 的同类护栏措辞不一致（"unless the user asked in this conversation" vs "current conversation"）。
Evidence: 两份技能同一条规则两种说法。
- R1 open

## 推翻的怀疑（记录以免下轮重复）

- index-ref 去重**有效**：index 分支的 Ref 是仓库根相对完整路径，与散文分支 join 后同量纲，`missingIndex` 命中。（首轮误判是 F6 的旧二进制所致。）
- 双反引号代码段与嵌套反引号**未误报**：`backtickRe` 的 `[^`\n]+` 在 `` `[x](y)` `` 上恰好从第 2 个反引号配到第 3 个，内容不含反引号即整段被替换。
- Reference 式链接（`[t][r]`）未覆盖，但本仓零实例，暂不计入。

## Rounds

### Round 1 — 2026-11-11
Diff: 工作区干净；审 `upstream/master...HEAD`（PR #104）与 `upstream/master...feat/goal-skill-autotrigger`
Reviewer: main session（DeepSeek 重审）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6, F7
Verified: none
Notes: 上游 #101-#103 已合并、#100 已由上游修复，feat 分支 spec 出现时效漂移（F3）。所有复现均用 `go build` 的当前源码二进制（F6 修正了首轮误判）。

### F8 · major · core/internal/specrune/speccheck.go:352
散文链接只按链接所在文件目录解析，但同一张 path-ref 契约给反引号 token 配了五段基准链与任务工件名豁免；散文里按惯例写的裸文件名链接（`[start.md](start.md)`，目标概念上在别处）会误报。
Evidence: 散文写 `[技能名](specrune-before-dev.md)`，`specs --check` 报 path-ref；同内容的 `` `specrune-before-dev.md` `` 反引号形态不报。
- R1 open

### F9 · minor · core/internal/specrune/speccheck.go:352
HTML 注释 `<!-- [x](y.md) -->` 内的链接被当活引用报出，但注释不渲染、链接不是活的。
Evidence: 夹具注释内 `[注释里](ghost-c.md)` 报 path-ref。本仓 spec 零实例。
- R1 open

### F10 · nit · core/internal/specrune/speccheck.go:352
含空格的链接目标匹配不到：`proseLinkRe` 的 `([^)\s]+)` 不含空格，`[a](my file.md)` 与 `[a](<my file.md>)`（后者又被 `<>` 跳过规则吃掉）都漏。本仓零实例。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F11 · nit · core/internal/specrune/speccheck.go:289
缩进四格的 ``` 被当围栏开合（CommonMark 里是缩进代码块）；成对出现时行为碰巧正确，单个出现会误开。本仓零实例。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F12 · major · core/internal/specrune/speccheck.go:303
围栏跳过只加在新散文分支；层目录（子目录非 index）文件走 `pathTokensInLine` 的 inlineLinkRe，那里没有围栏判定——同一份文档，围栏内的示例链接在散文层不报、在层目录报，行为分叉。
Evidence: 层目录夹具围栏内 `[围栏内](ghost-f.md)` 报 path-ref，同样内容放散文文件不报。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F13 · minor · core/internal/specrune/speccheck.go:350
子目录 index 文件被 `!sf.IsIndex` 排除在新检查外，其 `..` 链接无任何守护（token 检查的 pathLikeToken 显式排除 `..`，`..` 也不含于「不含 .. 就跳过」的豁免逻辑）。上游审查已把「index 文件 .. 无守护面」列为 F10 已知缺口，本任务 R 未覆盖。
Evidence: guides/index.md 指向 assets 的 `..` 链接不在任何检查面内。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F14 · nit · core/internal/specrune/speccheck.go:377（既有，非本 PR 引入）
围栏内的 `req:<file>#<slug>` 锚点仍被报 anchor-ref，与「围栏内是原文示例」的口径不一致（`fileHasAnchor` 已跳围栏伪标题）。修 F1 时顺手把围栏判定提到 reqMarkerRe 循环外一并生效。
Evidence: 围栏内写 `req:engineering#no-such-anchor` 报 anchor-ref。
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F15 · blocker · 范围缺口 · 当前分支与 feat/goal-skill-autotrigger 无合并关系
F3/F4/F5/F7 的**载体不在当前工作区**：本分支 `7b4b0469` 的 merge-base 是 `c7fdeaa5`，feat 分支的 spec/技能改动一条都不在这里（`git diff feat -- .specrune/spec .agents/skills` 是**纯删除** 196 行）。照当前分支修 F3-F5/F7 会新建平行实现，而不是收敛 feat 分支的漂移。
Evidence: `git merge-base HEAD feat/goal-skill-autotrigger` → `c7fdeaa5`；`grep -c external-ops-explicit-consent .specrune/spec/engineering.md` → 0；`.agents/skills/specrune-next/SKILL.md` 只有 Step 1-3。
- R2 open

### F16 · major · 分支不一致 · core/internal/specrune/projectdisabled_skills_test.go（feat 分支侧）
R1 判定「护栏没有守护」只对当前分支成立，**不完整**：feat 分支已经有一条同名测试 `TestWrapUpSkillsCarryExternalOpsConsent`（projectdisabled_skills_test.go:64），并引用了 feat 分支 engineering.md 里的 `req:engineering#external-ops-explicit-consent`。当前分支 HEAD 的同一文件**没有**这条测试，本分支的 engineering.md 也没有 external-ops 段。
- R2 open。判据：两条分支合流时该测试必须存在且绿；若只在 feat 分支存在，合流前 PR #104 上没有守护。

### F17 · major · core/internal/specrune/speccheck.go:286-303（F1 的具体机制，补齐复现）
F1 的准确形态是**翻转不对称**，不是「带信息串就必然提前翻转」：`HasPrefix` 的判定把「开/关」交给了「当前是否在围栏内」。
- 开栏带信息串（```go）时，围栏内一行裸 ``` 被**正确**当内容；
- 但闭合用的是裸 ``` 时，它**先关掉围栏**，紧跟的正文链接被当活引用——报的是**误报**，不是 F1 描述的漏报；
- 四反引号开 + 三反引号内容（````md / ``` / ````，最短嵌套 markdown 形态）则**提前关掉**围栏，其后正文链接**静默漏报**（exit 0），这才是 F1 的漏报形态。
共同根因：长度不参与判定。R1 的「长度不短于开栏」同时修掉误报与漏报。
Evidence（当前源码二进制，夹具均在 /tmp）：
- `/tmp/gB`：```go / ``` / x / ``` / `[真](ghost.md)` → exit 0，ghost.md 不报；
- `/tmp/fx25`：````md / ``` / x / ```` / `[真](ghost.md)` → exit 0；去掉内容里的 ``` 后正常报；
- `/tmp/fx27`：~~~~ / ~~~ / ~~~~ / `[真](ghost.md)` → exit 0，同样漏报。
- R2 open（F1 沿用，本条只补机制与用例，不另开修复面）
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F18 · minor · core/internal/specrune/speccheck.go:500（F1 同根因的第二份实现）
`fileHasAnchor` 用「``` 或 ~~~ 就翻转」的布尔：`~~~` 围栏内出现 ``` 行（Go 源码围栏很常见）就假关闭，围栏内的伪标题被当契约节。与 F1 同根因，修 F1 时应一并换掉，否则同一个 bug 留两份。
Evidence: 代码即证；`checkDuplicateAnchors` / `checkLineAnchors` / `retiredBlockLines` 是同一段逻辑的另三份复制。
- R2 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F19 · minor · core/internal/specrune/speccheck.go:442（F2 的补充形态）
R2 只列了三种，实测还有三种同族漏网，都会误报 path-ref：`[a](?raw=1)`（纯查询串）、`[b](a.md?raw=1#frag)`（query 在 fragment 前，`strings.IndexByte(target,'#')` 只剥 #，剩下的 `a.md?raw=1` 仍带 query）、`[c](x.md#a?b)`。
Evidence: `/tmp/fx12` 三条各报一条 path-ref。修 R2 时若只在 `proseLinkSkippable` 加 `?` 判据，`?raw=1` 剥完 query 成空串仍需跳过（现有 `target == ""` 判断在剥 `#` 之后，顺序也要理顺）。
- R2 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F20 · minor · core/internal/specrune/speccheck.go:341（R3 的真实缺口）
双反引号（R3）不是重点：真正的缺陷是**剥反引号在围栏判定之后**。围栏行里先做 `backtickRe` 剥除，围栏内的代码行 `` `x` `` 被剥成 ` `` `，两侧文本粘连（`` ```md `` → ` `` md`），行首不再是 ```。
更狠的是**单行围栏**：`` ``` `` 单独成行时，行内 `[^`\n]+` 从第 2 个反引号配到第 3 个，整行被替换成 `` ` `` 两个字符，不再命中任何前缀判据。
Evidence: 夹具围栏行内容 ` ```md ` + 下一行 `` `x` `` → 该围栏闭合时状态不翻转，其后正文链接漏报。
- R2 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

### F21 · nit · .specrune/spec/consistency.md:41
契约写的是「跳过围栏代码块内的链接」，但 F1 修好之前，任何含代码内容的围栏都会让围栏**提前关闭**，围栏内的链接反过来被当活引用报出。修好后无需改文，只需保证用例覆盖 F17/F20 两种形态。
- R2 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）

## 推翻的怀疑（记录以免下轮重复）

- index-ref 去重**有效**：index 分支的 Ref 是仓库根相对完整路径，与散文分支 join 后同量纲，`missingIndex` 命中。（首轮误判是 F6 的旧二进制所致。）
- 双反引号代码段与嵌套反引号**未误报**：`backtickRe` 的 `[^`\n]+` 在 `` `[x](y)` `` 上恰好从第 2 个反引号配到第 3 个，内容不含反引号即整段被替换。
- Reference 式链接（`[t][r]`）未覆盖，但本仓零实例，暂不计入。
- （R2）缩进三空格的围栏正常（`/tmp/fx21`）；更长闭合（四开五闭，`/tmp/fx34`）正常；`~~~` 开栏里放 ``` 行正常（`/tmp/fx23`）；双反引号代码段内的链接**不会**被当活引用（`/tmp/fx14`）——都只报一条空 Ref `` `` ``（见 F19 同族，属 nit）。

## Rounds

### Round 1 — 2026-11-11
Diff: 工作区干净；审 `upstream/master...HEAD`（PR #104）与 `upstream/master...feat/goal-skill-autotrigger`
Reviewer: main session（DeepSeek 重审）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6, F7
Verified: none
Notes: 上游 #101-#103 已合并、#100 已由上游修复，feat 分支 spec 出现时效漂移（F3）。所有复现均用 `go build` 的当前源码二进制（F6 修正了首轮误判）。

### Round 2 — 2026-11-11
Diff: 工作区干净（只有本任务目录未跟踪）vs `upstream/master...HEAD` 与 `upstream/master...feat/goal-skill-autotrigger`；全部复现用 `cd core && go build -o /tmp/sr-bin ./cmd/specrune` 的当前源码二进制，夹具在 /tmp
Reviewer: specrune-check（子代理，独立复核，不采信 R1 结论）
Candidate: red
New: F15, F16, F17, F18, F19, F20, F21, F22
Verified: none（R1 七条全部 open，无修复可验）
复现判定：
- F1 **成立**，但描述要改：真实形态是翻转不对称，四反引号嵌套会**漏报**（F17），带信息串开栏 + 裸闭栏是**误报**；CommonMark 口径当前不满足。
- F2 **成立**：`//host/a.md`、`/etc/hosts`、`missing.md?raw=1` 各误报一条，另有三种同族形态（F19）。
- F3 **成立**：`git show 6ce042de` 确认 gate 已改 `IsActiveTask`；feat 分支 task-lifecycle.md:120 的 gotcha 段与 :127 的「上游修复建议见 #100」仍写旧行为。
- F4 **成立**：feat 分支 engineering.md:23 把 `specrune update` 写进「对外写操作」排除项。
- F5 **成立**：feat 分支 specrune-next 的 Step 4 排在 Step 3 之后，workflow.md 的 `task start` 在 1.4；无小任务豁免判据。
- F6 **成立**：`bin/specrune` 停在 02:55（`bin/` 被 .gitignore 忽略），同一 index 夹具双报 index-ref+path-ref，当前源码构建只报 index-ref。
- F7 **成立**：finish-work 写 "in this conversation"、next 写 "in the current conversation"。
新增 F15 是范围级发现：F3-F5/F7 的对象全在 feat 分支，当前分支一条都不在；F22 是 F15 的直接后果（合流编译冲突）。
检查结果：`gofmt -l` 干净、`go vet ./internal/specrune/` 干净、`golangci-lint run ./...` 0 issues、`specs --check` exit 0；`go test ./...` 只有 `TestInstallSkillsUpdatesUnmodifiedOutdatedFile` / `TestInstallSkillsKeepsUserModifiedFile` 红，在干净 `upstream/master` worktree 上同样红（环境固有，与 diff 无关）；本轮一度新增的 `TestWrapUpSkillsCarryExternalOpsConsent` 在当前分支按预期红（护栏文本不在）。
本轮写入：无（起先往 `skillsinstall_test.go` 加了一份与 feat 分支同名的测试，发现 F22 后已 `git checkout` 撤回，净改动 0 行）。F22 是后续建议而非本轮残留，故本轮为「除 F15 外的 green 候选」，按 F15 记 red。
Notes: R1 的「推翻的怀疑」第 2 条（双反引号）只对了一半——不误报成立，但代码段里**写**的链接仍会被报，且报成空 Ref（F19）。

### F22 · blocker · core/internal/specrune/skillsinstall_test.go:580（本轮一度新增，已撤回）
同名测试 `TestWrapUpSkillsCarryExternalOpsConsent` 在两条分支上各自定义、同在 `package specrune`：feat/goal-skill-autotrigger 的 projectdisabled_skills_test.go:64 与本轮先加的 skillsinstall_test.go:580。合流时后到的一侧 `redeclared in this block`，编译失败。辅助函数 `skillBody` 两侧已存在且逐字相同，取值口径也一致。
Evidence（模拟合流）：在 HEAD 的临时 worktree 里 checkout feat 分支的 projectdisabled_skills_test.go 再 apply 本轮的 skillsinstall_test.go 补丁，`go vet ./internal/specrune/` → `vet: skillsinstall_test.go:583:6: TestWrapUpSkillsCarryExternalOpsConsent redeclared in this block`。
**处置**：PR #104 侧不要自带这条测试；等 feat 分支并入后再统一一份（或合流时直接删掉 PR 侧那份）。另：本分支内嵌源里 `external-ops-explicit-consent` 命中数为 0，即便加了测试在当前分支也直接 FAIL——PR #104 混进了依赖 feat 分支内容的测试。
- R2 open

## 范围裁定（主会话，R2 后）

F16 成立：F3/F4/F5/F7 与 F15/F22 的载体在 feat 分支，本分支修会造平行实现。**分侧处置**：

- **PR #104 侧（检查器）**：F1（含 F17/F18/F20 机制）、F2（含 F19 形态）、F10、F11、F12、F13、F14。
- **feat 分支侧（待合流统一）**：F3、F4、F5、F7、F15/F22。
- **F6**：PR #104 侧重建 `bin/specrune` 供后续验证。
- **F21**：修好后无需改文，用例覆盖即可。

F1/F17 的修法以 F17 为准（关闭需同字符、长度不短于开栏、标记后仅余空白）；F18 的 `fileHasAnchor` 与另三份复制同批换掉。F20 的剥离顺序（先判围栏再剥反引号）必须一并修，否则围栏行被剥坏。

### F23 · major · .specrune/spec/guides/index.md:145（跨分支同行冲突）
同一行在两条分支被改成不同内容：feat 分支改 `../index.md` + 「sole index since the 2026-10-24 single-layer merge deleted the old backend layer index」；PR #104 分支按上游 F5 改指 `core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md`。合流必冲突，且上游 F5 的诉求（指向真正承载 code-spec 形态的文件）只有 PR #104 的改法满足。
Evidence: `git diff feat/goal-skill-autotrigger -- .specrune/spec/guides/index.md` 显示两侧不同文本。
**处置**：合流时取 PR #104 版本（上游已裁决），feat 侧的历史背景说明可并入保留。
- R2 open

### F24 · minor · core/internal/specrune/speccheck.go（修复轮引入/暴露）
四空格缩进的代码块（缩进代码块）内容被当正文检查：里面的 `[x](y.md)` 报 path-ref。修复前缩进 ``` 会误当围栏、行为碰巧正确；现在 F11 改成「4 空格不算围栏」后，缩进代码块整块裸奔。
Evidence: 夹具 `    ``` /     [缩进代码](ghost-ind.md)` + 正文，修复后 ghost-ind.md 被报。
**修法**：缩进 ≥4 空格的行若处于「由缩进开启的代码块」中也应跳过；至少与围栏同口径（缩进代码块内不查）。
- R2 deferred：代价是状态机要再加一层缩进代码块判定，本仓零实例，先写进 consistency.md 的已知限制（已写入）。

### F13 · minor
子目录 index 的 `..` 链接仍未守护：夹具 `guides/index.md` 写 `[幽灵](../ghost.md)`，`specs --check` 零输出。
- R1 open
- Fix1 fixed（主会话，覆盖面条件去掉 `!IsIndex` 排除）

### F25 · major · core/internal/specrune/spec.go:52（既有，F13 修复时暴露）
`mdLinkRe = \]\(\.?/?([^)]+\.md)\)` 的 `\.?/?` 前缀剥离只吃一个点，`../ghost.md` 的捕获组变成 `./ghost.md`——`parseIndexRefs` 与 `specfix` 都按这个错值 join，`../` 相对目标被解析成同层文件。本仓 index 表当前无 `..` 链接所以从未暴露；F13 把子目录 index 的 `..` 链接纳入检查后，index-ref 与散文 path-ref 对同一目标算出不同路径，去重也失效（实测同一行报 index-ref + path-ref 两条）。
Evidence: `guides/index.md` 清单表写 `| [幽灵](../ghost.md) |`，报 index-ref `.specrune/spec/guides/ghost.md`（应为 `.specrune/spec/ghost.md`）与 path-ref 各一条。
**修法**：捕获组改为 `(\.{0,2}/?[^)]+\.md)` 或直接 `([^)]+\.md)` 交给 `filepath.Join` 清理；同步 `specfix.go:524` 的同一正则用法。
- Fix1 fixed（主会话，需 fresh check 验证）

## Round 3 — 2026-11-11

Diff: 工作区 vs HEAD（4 文件：consistency.md、spec.go、speccheck.go、speccheck_test.go）。全部复现用 `cd core && go build -o /tmp/sr-v ./cmd/specrune` 的当前源码二进制，夹具在 `/tmp/r3/`（每形态一个独立仓根）。
Reviewer: specrune-check（子代理，修复验证轮）
Candidate: red
New: F26, F27, F28
Verified: F1, F2, F10, F11, F12, F13, F14, F17, F18, F19, F20, F21, F25（13 条）；F6 **reopened**
Scope: 只验 PR #104 侧 15 条；feat 分支侧 F3/F4/F5/F7/F15/F16/F22/F23 未验未改，F24 维持 deferred。

逐条复现（`/tmp/sr-v specs --check`，exit 0 = 全部不报）：
- F1/F17（`/tmp/r3/f1a` 信息串开栏 + 围栏内 ```go、`/tmp/r3/f1b` 四反引号、`/tmp/r3/f17` 波浪嵌套）：都只报围栏外那一条，围栏内的示例链接一条不报。
- F18（`/tmp/r3/f18`）：`~~~` 围栏里的 ``` 行不再假关闭；`/tmp/r3/f18s` 围栏内伪标题 `{#twin}` 不算重复声明，重复报在 L10 并指 L3；`/tmp/r3/f18h` 围栏内伪锚点不可被 `req:` 解析。`fencedLines` 五处调用（speccheck.go:285/482/670/738/895）行号口径：两个 1 基直传（285、895 传 `i`）、三个内部换算（482 丢弃、670 `seen[slug]=i`、738 `idx: i-1`），实测均无偏移。
- F20（`/tmp/r3/f20`）：围栏内 `x`、单行围栏 ``` 都正常，只报两条围栏外。
- F11（`/tmp/r3/f11`、`/tmp/r3/f11b`）：四空格不算围栏（报 2 条，含缩进块内），三空格仍是围栏（只报 1 条）。
- F2/F19（`/tmp/r3/f2`）：五种形态全静，只报 `ghost-q.md`；`/tmp/r3/f2b`、`/tmp/r3/n5`、`/tmp/r3/n9` 剥净后照查：存在的过、不存在的报。
- F10（`/tmp/r3/f10`）：`<my file.md>` 存在不报，`<ghost file.md>` 报且 `ref` 为 `ghost file.md`（已剥尖括号）。
- F12（`/tmp/r3/f12`）：层目录围栏内的链接与 token 都不报，正文两条照报。
- F13（`/tmp/r3/f13`）：子目录 index 的 `../ghost.md` 报 index-ref，同文件散文的 `../ghost.md` 报 path-ref，清单表那行只有一条（去重生效）。
- F14（`/tmp/r3/f14`）：围栏内 `req:engineering#no-such-anchor` 不报，正文那条照报。
- F25（`/tmp/r3/f13` 加 git）：index-ref 的 `ref` 是 `.specrune/spec/ghost.md`（`guides/` 前缀已消），`specs --fix` 精确删掉 `| [幽灵](../ghost.md) |` 那一行。
- F21（`/tmp/r3/f21`）：含 `x := \`a\`` 的围栏不再让围栏内链接反报，只报围栏外。

检查结果：`gofmt -l` 干净、`go vet ./...` 干净、`golangci-lint run ./...` 0 issues、`/tmp/sr-v specs --check` 本仓 exit 0（文档示例 53 条、真错误 0）。`go test ./...` 仍只有 `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`（两个子用例）/ `TestInstallSkillsKeepsUserModifiedFile` 红——与 R2 在干净 `upstream/master` 上见到的同一组，`/private/var` 环境固有，与 diff 无关；`internal/specrune` 其余全绿，新增 12 个用例全绿。
本轮写入：只有本文件。

Notes: 三条新发现均为 minor 级、**不阻塞 green 判据**，但 F6 reopened（R2 开、Fix1 标 fixed，现在不成立）使本轮按「未终态」记 red。F26/F27/F28 都是「实现正确、文档/注释与实现不符」，机械改，建议直接进下一次 fix 轮后开 fresh 轮验证。

### F6 · minor · bin/specrune
- R1 open
- Fix1 fixed（R2 修复轮，需下一轮 fresh check 验证）
- R3 **reopened**：`bin/specrune` 现在**晚于**源码——`stat` 是 `Nov 11 16:05:10`，`core/internal/specrune/speccheck.go` 是 `Nov 11 16:08:23`，而 bin 里已经能找到 `fenceState`/`fencedLines` 符号（说明 16:05 构建时状态机已在）。用 `bin/specrune` 跑 `/tmp/r3/f1b` 结果与源码二进制一致（只报 `ghost-out.md`）。但 16:05 之后源码又动过（16:08），下一次用 bin 验证照样可能撞到过时行为。
  修法：提交前用当前源码重跑一次 `cd core && go build -o ../../bin/specrune ./cmd/specrune`，并让 bin 的 mtime 晚于全部被改源码。

### F26 · minor · core/internal/specrune/speccheck.go:316-317（注释与实现不符）
注释写「目标先剥 `?query` 再剥 `#fragment`，剥完为空才跳过——`a.md?raw=1#frag` 剥完是 `a.md`；**`?` 在前时 `#` 是 query 的一部分，一并剥掉**」。实现是先 `Cut(target,"?")` 再 `Cut(...,"#")`：`?` 在前时 `#` 已被第一个 Cut 当尾巴丢掉，「再剥 `#`」对这条分支根本不起作用，写进注释的理由是假的。
Evidence: `a.md?raw=1#frag` 在 `/tmp/r3/f2` 里静默，但剥的是第一个 Cut 的结果；把第二个 Cut 删掉跑一遍用例同样全绿，说明注释描述的不是实际在跑的机制。
修法：注释改成「先截 `?` 之前、再截 `#` 之前，两刀各自覆盖自己那一种顺序」，或者只留一句「按 `?`、`#` 先后各截一刀」。

### F27 · minor · core/internal/specrune/speccheck.go:830-831（注释与实现不符）
注释写「关闭……**标记后仅余空白**（CommonMark）」，实现在 `830-831` 判的是 `strings.TrimSpace(rest[n:]) != ""` 就**不关**。CommonMark 允许关闭围栏后面跟尾随内容（```` ``` 尾注释 ```` 合法关闭，HTML 块结束标记同理），实现比自己写的口径更严。
Evidence: `/tmp/r3/n10` 的 ` ``` 尾注释 ` 一行不关闭围栏，其后 `[正文](ghost-out.md)` 被吞，`specs --check` exit 0；`/tmp/r3/n10b` 只把关闭行改回裸 ``` 就报出 `ghost-out.md`。同一份内容、只差行尾几个字，结果从报变成不报。
修法二选一（需要拍板）：
  1. 实现放松成「后随仅空白**或**任意内容」（去掉 `!= ""` 判据）——与注释和 CommonMark 一致；
  2. 注释改「标记后仅余空白才算关闭（本仓口径，比 CommonMark 严）」，并补一条用例钉住。
建议 1：放松只增加关闭、不会让真悬空更早被吞；且能覆盖从 issue 里粘贴过来、带「# 后面的内容」的围栏。

### F28 · nit · core/internal/specrune/speccheck.go:795-797
`fenceState` 的文档注释声称「四个同根 bug 随之各留一份……缩进 4 格的代码块被当围栏」，但 F11 修的正是「4 格算围栏」，与 `fenceLine` 的 `indent > 3` 恰好相反；同时注释没提 F24 留下的真实缺口——缩进 4 格现在不是围栏，缩进代码块里的链接会被报（`/tmp/r3/f11` 的 `ghost-indented.md` 确实被报）。
Evidence: 注释原文「缩进 4 格的代码块被当围栏」vs 实现 `if indent > 3 || … { return false }`。
修法：改成「缩进 4 格的缩进代码块**不**当围栏」，并把 F24 的已知限制一句带进注释或指向 consistency.md 的已知限制段。

### F24 · minor · core/internal/specrune/speccheck.go（修复轮引入/暴露）
- R2 deferred：代价是状态机要再加一层缩进代码块判定，本仓零实例，先写进 consistency.md 的已知限制（已写入）。
- R3 维持 deferred（不在本轮范围），consistency.md 的已知限制段已在，`/tmp/r3/f11` 复现不变。

### F8 · 处置补充（主会话）
已加基准链回退（链接所在目录未命中时走 `resolveSpecRef` 五段基准），仓库内目标不再误报；spec 树外的裸文件名（如 `start.md` 指技能）仍报，写入 consistency.md 已知限制。
- Fix1 fixed（部分，需 fresh check 验证回退不误伤）

## Round 4 — 2026-11-11

Diff: 工作区 vs HEAD（本轮开始 4 文件；本轮结束时 3 文件——consistency.md、spec.go、speccheck.go、speccheck_test.go 中 speccheck.go/speccheck_test.go 有新增改动）。全部复现用 `cd core && go build -o /tmp/sr-r4 ./cmd/specrune` 的当前源码二进制，夹具在 `/tmp/r4/`（每形态一个独立仓根）。
Reviewer: specrune-check（子代理，定向验证轮）
Candidate: red
New: 无新增阻塞项（记 F29 一条 nit）
Verified: F6, F26, F27, F28, F8
Scope: 只验指定的 5 条；feat 分支侧 F3/F4/F5/F7/F15/F16/F22/F23 仍 open、F24 仍 deferred，均未验未改。

逐条验证：
- **F6 verified**：`bin/specrune` 在本轮开始前已重建（16:47:34），晚于全部 `core/internal/specrune/*.go` 的最新 mtime（speccheck.go 16:45:44），`strings` 命中 `fenceState`/`resolveSpecRef`。本轮改过源码后又重建一次，现为 16:52:29，仍晚于最新源码 16:52:15（`ls -lT` 逐文件比对，全量 `*.go` 最新即这一条）。
- **F26 verified**：speccheck.go:315-317 已改成「`?` 在前时整个 query（含其中的 `#`）由第一个 Cut("?") 一并丢弃，第二个 Cut 在这条分支不起作用」，与实现（335-336 两个 `Cut`，第一个已把 `#` 当尾巴丢弃）一致；`a.md?raw=1#frag` 由 `TestProseLinkSkipsNonRepoTargets` 钉住。
- **F27 verified（保留实现、注释已写明依据）**：speccheck.go:839-840 写的是「只有同字符且不短于开栏、后随仅空白的标记才是关闭。后者是 CommonMark 口径——关闭标记后不得有内容，所以 ```` ``` 尾注释 ```` 在围栏里仍是内容，不是关闭」。真实形态 `/tmp/r4/f27`（围栏内 ```` ``` 尾注释 ````，紧跟真关闭 ```，其后 `[正文](ghost-f27.md)`）报出 `ghost-f27.md`（L7），exit 1——尾注释行被正确当内容、未提前关闭。
- **F28 verified**：speccheck.go:807 已改为「缩进 4 格的缩进代码块被当成围栏」（与 `fenceLine` 的 `indent > 3` 判据方向一致），812-813 的已知缺口段写了「缩进 4 空格起的缩进代码块不在跳过范围，其中的链接会被当正文报」并指向 consistency.md 的已知限制。实测 `/tmp/r4/f28` 缩进块内 `ghost-ind.md` 仍报（F24 原样）、块后正文 `ghost-f28.md` 照报，行为与注释一致。
- **F8 verified（三点全部成立，并补了回归用例）**：
  - 仓库内目标不再误报：`/tmp/r4/f8a` 散文 `[x](core/internal/specrune/spec.go)` exit 0；
  - 真悬空仍报：`/tmp/r4/f8b` 报 `ghost-f8b.md`、`/tmp/r4/f8d` 两条悬空各报、`/tmp/r4/m2`（仓库根有同名兄弟目录）仍报两条、`/tmp/r4/m3` 报 `ghost-dir`；
  - spec 树外裸文件名仍报：`/tmp/r4/f8c` 报 `start.md`，consistency.md:41 已知限制段已写明「目标若在 spec 树之外（如技能名 `start.md` 指 `.agents/skills/` 下的文件）仍报——散文里的裸文件名链接请写清相对路径」。
  - **缺口（本轮补）**：回退分支 `resolveSpecRef` 没有任何用例覆盖，删掉回退全套测试照样绿。已补 `TestProseLinkFallsBackToBaseChain`（core/internal/specrune/speccheck_test.go:1602 起），同一条用例钉三向：仓库内目标静、真悬空报、树外裸名报。变异验证：把回退改成 `if false &&` 后该用例红（多报 `core/internal/specrune/spec.go`），还原后绿。
  - 顺带发现回退让「相对本文件的错基准」静默：`/tmp/r4/m1` 散文写 `[a](./README.md) [b](../README.md)` 而 `README.md` 在仓库根，两条都 exit 0——`./README.md` 由 `filepath.Join` 归一成 `README.md` 后被基准链的仓库根一环命中。属基准链的设计本意，非缺陷。
  - 一致性一致性检查：speccheck.go:319-320 原写「不走反引号 token 的五段基准链」，加了回退后与实现不符，本轮改成「先按链接所在文件目录解析……未命中才回退反引号 token 的五段基准链（见下方 F8）」。

检查结果：`go test ./internal/specrune/ -run "Prose|Fence|Anchor|Index" -count=1` 绿（含新用例）；`gofmt -l ./internal/specrune/` 干净；`go vet ./internal/specrune/` 干净；`./bin/specrune specs --check` 本仓 exit 0（文档示例 53 条）。`go test ./internal/specrune/` 整包仍只有 `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`（两个子用例）与 `TestInstallSkillsKeepsUserModifiedFile` 红，与 R2/R3 同一组 `/private/var` 环境固有失败，与 diff 无关。
本轮写入：speccheck.go（一处注释措辞，两处）、speccheck_test.go（一条用例）、`bin/specrune`（重建）、本文件。**改过代码，故本轮必为 red**，需 fresh 轮验证 F8 的用例与两处注释。

### F29 · nit · .specrune/spec/consistency.md:41（与 F26 同族，本轮未改）
该行同一张表里对反引号 token 的解析基准写的是「全部未命中**且不满足分类判据**才记悬空」，对 markdown 链接写的是「**只按链接所在文件目录解析**（不走上述基准链）」——加了 F8 回退后，后半句也与实现不符。
Evidence: speccheck.go:353 现在确实走 `resolveSpecRef`；consistency.md:41 后半句仍说「不走上述基准链」，同行的已知限制段又说「未命中时会回退上述五段基准链」，一行之内自相矛盾。
**处置建议**：把「（不走上述基准链）」改成「（未命中才回退上述基准链）」。本轮未改是因为 consistency.md 已在 diff 内、改它不影响本轮 red 结论，但它是 `check.jsonl` 点名的契约文件，留给下一次 fix 轮或主会话一次改净更省一次往返。
- R4 open

### 附：本轮其他观察（不立项）
- `/tmp/r4/m2` 形态（`[a](ghost-m2.md)` 与 `[b](./ghost-m2.md)` 写在同一行）报两条 path-ref，是既有行为、非回退引入，本仓无同名兄弟文件，不计。

### F29 · nit · .specrune/spec/consistency.md:41
- R4 open
- Fix1 fixed（主会话，需 fresh check 验证）

## Round 5 — 2026-11-11

Diff: 工作区 vs HEAD（4 文件：consistency.md、spec.go、speccheck.go、speccheck_test.go）。全部复现用 `cd core && go build -o /tmp/sr-r5 ./cmd/specrune` 的当前源码二进制，夹具在 `/tmp/r5/`（每形态一个独立仓根，需要 index 解析的另加 `git init`）。
Reviewer: specrune-check（子代理，终轮 fresh check）
Candidate: green
New: 无
Verified: F29（本轮唯一 open 项）；抽查面 F1（两形态）、F2（五形态）、F12、F13、F25、F8 全部复现通过。
Scope: F24 维持 deferred；feat 分支侧 F3/F4/F5/F7/F15/F16/F22/F23 不在本轮范围（未验未改）。本轮全部既有 finding 均为 `verified`，无 `open`/`fixed` 残留。

逐条验证：
- **F29 verified**：consistency.md:41 前半已改成「**先按链接所在文件目录解析，未命中才回退上述基准链**」，与实现 speccheck.go:343（先 join 所在目录）→ :353（`resolveSpecRef` 回退）的先后顺序逐字对应；已知限制段「未命中时的回退见上句」也随之有了指代对象，同行不再自相矛盾。另核 `resolveSpecRef` 全貌：`refBases` 就是「规格所在目录 → 仓库根 → `core/` → `core/internal/` → `.specrune/`」五段（:1079-1086），契约与代码无第二处偏差。
- **F1 两形态**：`/tmp/r5/f1a`（```md 开栏 + 围栏内 ```go 内容）只报围栏外 `ghost-real.md`；`/tmp/r5/f1b`（四反引号开栏 + 围栏内三反引号）只报围栏外 `ghost-out.md`，围栏内链接一条不报。
- **F2 五形态**：`/tmp/r5/f2` 五条里 `//host/a.md`、`/etc/hosts`、`?raw=1` 静默，`missing.md?raw=1` 与 `x.md?raw=1#frag` 剥净后按 `missing.md`/`x.md` 报，真悬空 `ghost-q.md` 照报（exit 1）。
- **F12 层目录**：`/tmp/r5/f12` 层目录文件围栏内的 `ghost-f.md` 不报，围栏外 `../ghost-live.md` 照报。
- **F13 子目录 index**：`/tmp/r5/f13` 子目录 index 清单的 `../ghost-idx.md` 报 path-ref（无 index-ref 重复），同目录散文的 `../ghost-prose.md` 也报。
- **F25 index-ref 归一**：`/tmp/r5/f25`（`## Guidelines Index` 清单表写 `../ghost-idx.md`）报出的 ref 是 `.specrune/spec/ghost-idx.md`（`guides/` 前缀已消），同文件散文链接不重复报；`specs --fix` 精确删掉清单那一行并提交独立 commit，与上游「散文链接需手工修」口径一致。
- **F8 三向**：`/tmp/r5/f8e` 仓库内目标 `core/internal/specrune/spec.go` 静默、同文件 `ghost-real.md` 照报；`/tmp/r5/f8b` 真悬空报；`/tmp/r5/f8c` spec 树外裸名 `start.md` 仍报；`/tmp/r5/f8d` 同目录已存在目标静默（回退不掩盖就近命中）。
- **F24 维持 deferred**：`/tmp/r5/f24` 缩进 4 空格块内 `ghost-ind.md` 仍被报、块后正文照报，与 consistency.md:41 已知限制段「缩进 4 空格的缩进代码块内容不在跳过范围」一致。

检查结果：`go test ./internal/specrune/ -count=1` 只有 `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`（两个子用例）与 `TestInstallSkillsKeepsUserModifiedFile` 红，与允许清单一致；在干净 `upstream/master`（`6ce042de`）临时 worktree 上跑同一组 `-run TestInstallSkills` 同样只有这两条红，确认 `/private/var` 环境固有、与 diff 无关（worktree 用完已 `git worktree remove`）。`go vet ./...` exit 0、`golangci-lint run ./...` 0 issues、`gofmt -l .` 干净、`./bin/specrune specs --check` exit 0（文档示例 53 条）。`bin/specrune` mtime 16:58:01 晚于全部改动文件（最新 speccheck.go 16:52:15、consistency.md 16:58:00），`find core -name '*.go' -newer bin/specrune` 为空。定向用例 `-run 'Prose|Fence|Anchor|Index|BaseChain|SkipsNonRepo|IndexRef'` 全绿（含 `TestProseLinkFallsBackToBaseChain`）。

本轮写入：只有本文件（未改代码/spec/模板）。`git status` 与 R4 结束时一致，净代码改动 0 行，满足「fresh check 且未编辑」的 green 条件。

Notes: 观察（不立项）——回退链同时接受任务工件名，`[x](prd.md)` 会按「任意任务里存在」解析（`/tmp/r5/f8h` exit 0），`[x](ghost-task.md)` 仍报；这是反引号 token 的既有口径，散文链接现在与之对齐，属 F8 设计本意，契约未逐字写「任务工件名豁免同样适用于链接」，字面可读作只对 token 成立，不影响行为、记作 nit 级备选。另 `/tmp/r5/f8g` 确认 `.specrune/` 一环生效。

### Verdict — 2026-11-11 (main session)
Verdict: green
R3 验 13 条、R4 验 F6/F8/F26/F27/F28 并补 F8 回退用例、R5 验 F29 并全量回归——本分支 findings 全部 `verified`，F24 维持 deferred（已写入 consistency.md 已知限制）。R5 备选的契约字面 nit 由主会话补入同段。
feat 侧 F3/F4/F5/F7/F15/F16/F22/F23 仍 open，不在本 PR 范围，合流前另处置。

## 收尾处置 — 2026-11-13（归档前）

载体核查：feat 侧 finding 的两条载体 PR #99（`feat/goal-skill-autotrigger`）与 #106（`feat/goal-step-upstream`）均已 CLOSED 未合并，作者批注均为「误开」；远端分支已删除（`git ls-remote --heads origin` 只剩 `master`，本地与远端均无 feat 分支）。master 上不含 `external-ops-explicit-consent`、engineering.md 的 update 段、specrune-next 的 Step 4，R4-R6 的目标文本不存在。

- F3 rejected：对象文本随 #99 关闭未进入 master；当前 task-lifecycle.md 已按 `IsActiveTask` 口径描述，无过时断言。
- F4 rejected：engineering.md 无「对外写操作」段，错位句不存在。
- F5 rejected：specrune-next 只有 Step 1-3，无 Step 4 可移动或重编号。
- F7 rejected：同上，无两份护栏措辞可统一。
- F15 rejected：分支已关闭删除，不存在待收敛的平行实现。
- F16 rejected：feat 侧测试载体消失，合流守护问题不再发生。
- F22 rejected：重复测试随两条分支消失而消失。
- F23 rejected：同行冲突的两侧之一已不存在，冲突不再发生。
- F24 deferred：维持，consistency.md 已知限制段已记录（缩进代码块不在跳过范围）。
- F6 verified：PR #104 已合并，后续验证直接使用仓库源码/CI 构建，不再依赖旧的本地 bin。

feat 侧的 goal 驱动与 spec 修订若日后重启，应另立新任务，不复用本任务结论。

Verdict: green（final）
