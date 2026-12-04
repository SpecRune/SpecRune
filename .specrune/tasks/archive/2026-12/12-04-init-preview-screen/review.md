# Review ledger — 12-04-init-preview-screen

Diff 基线：工作区 vs HEAD（未提交）。本轮只读，未改任何代码/规格（除本文件）。

## 第 1 轮

| id | severity | 位置 | 问题 | 依据 |
|---|---|---|---|---|
| F1 | major | `core/internal/cli/init_preview.go:332-393`（`editInitFact` 的 `tracker-owner` / `tracker-project` / `tracker-platform` 分支）+ `core/internal/cli/tracker_mode.go:125-185`（`resolveTrackerInitFrom`）→ `core/internal/cli/tracker_mode.go:428-472`（`trackerGapFill`） | 已有 `external_tracker` 段时，屏上改 owner / project / 平台**静默不落盘**：`editInitFact` 把新值写进 `facts.Tracker`，屏重绘也显示新值，但 `resolveTrackerInitFrom` 只经 `trackerGapFill` 回填，而它的 `pick` 守卫是 `if *dst == "" && flagValue != ""`（`tracker_mode.go:435`）——非空字段一律不动；`trackerHasGap(current)` 为 false 时直接返回 `nil, ""`（`tracker_mode.go:429-431`），`applyTrackerInit(root, nil, false)` 什么都不做也不打印。用户看到新值、回车、退出码 0，`config.yaml` 还是旧值。与「等效旗标」契约（prd 需求 11）也不一致：同值走旗标时 `trackerFlagsMatchSection`（`tracker_mode.go:511-531`）会**报错**而不是静默忽略。 | prd 需求 11「屏上确认的推导值以等效旗标传给 `trackerInitPlan`」；`core/internal/cli/init_preview_test.go:391` `TestResolveTrackerInitFromExistingSectionIsNoop` 把「段完整 → 不改」写成期望，恰好锁定了这条静默路径；无任何测试覆盖「段已存在且用户在屏上改非空字段」。建议：要么把已有非空值在屏上标为只读并注明「init 不改已有值，请手改 config.yaml」，要么让预览路径对用户显式改过的字段走 `SetExternalTracker` / `Switch`（并在 `deriveInitRewrites` 里如实列出）。 |
| F2 | minor | `core/internal/cli/init_preview.go:204-243`（`deriveInitRewrites` 的 `switch`，`case hasSection && facts.Tracker.IsOnline()`，`:217-219`） | 重初始化屏上把追踪从 online 改成 local 时，改写清单**漏报**：`hasSection && !IsOnline()` 不落任何 `case`，于是「模式」行仍是「将重初始化（补齐缺失文件，已有内容不动）」，而 `resolveTrackerInitFrom` 会给出 `plan.Switch = local`，`applyTrackerInit` 用 `SetTrackerMode` 真的改写 `config.yaml` 的 mode 行（`core/internal/cli/tracker_mode.go:539-543`）。屏上说「不动」，实际动。 | prd 需求 8「列出将被覆盖的项」；`core/internal/cli/init_preview_test.go:254` `TestDeriveInitRewrites` 无「online→local」用例。 |
| F3 | minor | `core/internal/cli/init_preview.go:350-393`（`case "tracker-mode"` → `completeTrackerCoords`） | 切到 online 后，在平台选择里取消（`chooseOption` 返回 `""`，`ui.Select` 对 Ctrl-C/表单错误返回 -1，`core/internal/ui/prompt.go:98-113`）时，`facts.Tracker.Mode` 已被置为 `tracker.ModeOnline`（`init_preview.go:359`）而坐标全空，`completeTrackerCoords` 在第一个 `choice == ""` 处直接 `return nil`（`init_preview.go:397-403`）。重绘时 `renderInitFacts` 走 online 分支，打印 `online —— :/`（`init_preview.go:164`），三项空坐标也照样列出来；此时回车会在 `cfg.Validate()` 处报错退出。屏上出现无意义的 `:/` 与空值行。 | prd 需求 5/6（每项带来源、屏上不得出现编造值）；建议 `completeTrackerCoords` 取消时回滚 `Mode` 到改前的值，或 `renderInitFacts` 对空坐标显示「需填写」。 |
| F4 | major | `core/internal/cli/prompt_test.go:156-158` | 放行判据的测试**复刻了条件本身**而不是调用被测代码：`got := tc.interactive && !flags.boolFlag("force") && !flags.boolFlag("json") && !hasAnyExplicitInitIntent(...)`，而真实判据在 `core/internal/cli/misc.go:127-128`。`hasAnyExplicitInitIntent` 的成员枚举是真的，但组合层（四个 `!` 项）一旦漂移——比如有人删掉 `!jsonOut` 或把 `stdinInteractive()` 挪出条件——`TestInitPreviewGate` 依然全绿。prd 的 AC「非交互三种情形都不弹屏」实际上没有任何测试守护。 | skill checklist 第 3 条「logic changes with no test, or a test too weak to catch the bug」；prd AC 第 5 条。建议把四段条件提成一个 `func initPreviewGate(interactive, force, jsonOut bool, flags *argSet, developer, typeFlag string, packages map[string]string) bool`，`cmdInit` 与测试同时调它。 |
| F5 | minor | `core/internal/cli/init_preview.go:472-484`（`initNextHint`，`:481`） | 提示命令 `specrune workflow --template tdd`，注释的理由是「它是 init 给每份新骨架编的默认模板」——事实相反：init 的默认模板是 `native`（`core/internal/specrune/workflowtemplates.go:36-40`：「native 永远在第一位，因为它是 init 的默认选择」；`NativeWorkflowID` 即 `DefaultWorkflowMD()`）。技能已装、引导任务已处理过的重初始化项目会收到一条把它从 native 换成 tdd 的建议。`TestInitNextHint`（`init_preview_test.go:514`）把 `tdd` 写成期望值，锁住了这条错误建议。 | prd 需求 13 只要求「指向 `specrune workflow --template`」，但代码注释的事实陈述与用户可见命令均错。建议改 `--template native`，或去掉 `--template`（让 `workflow` 自己列模板）。 |
| F6 | minor | `.specrune/spec/core/cli-command-surface.md:41` | 「6 处非出口读法」里 `tracker_mode.go:231` 的行号锚点已失效：该文件现在 `boolFlag("json")` 只在 `:267`（`if !a.stdinInteractive() || flags.boolFlag("json")`，正是「关掉 owner/project 的弹问」那处）与 `:307`；`:231` 落在 `given := tracker.Config{...}` 里。同一段的 `misc.go:116` 是对的（`jsonOut := flags.boolFlag("json")`）。总数 50 / 44+6 与生产代码实测一致（`grep -rn 'boolFlag("json")' core/internal/cli --include='*.go' \| grep -v _test` = 50），只有这一处行号错。 | 规格文本自述「按 `jsonCheckpoints` 的 `jsonRead` 行」点名，行号即证据；`json_style_test.go:375-382` 用的是 `tracker_mode.go:resolveTrackerInit#1/#2` 函数锚点，所以测试不会替规格抓到这个漂移。 |
| F7 | nit | `core/internal/cli/misc.go:334-336` + `core/internal/cli/tracker_mode.go:566-580` | 默认输出并非严格「一行结果 + 至多一条下一步」：`printInitResult` 先打「下一步: …」，随后 `applyTrackerInit` 还会打一条「追踪模式已切换 / 追踪段补了空位」。追踪确认排在下一步之后，屏上最后一行不是提示。 | prd 需求 12（「一行结果 + 最多一条下一步」）。可接受，但要么把追踪确认并入 `res.Notes`（走 stderr），要么在 `opts` 里指定顺序。 |
| F8 | nit | `.specrune/tasks/12-04-init-preview-screen/design.md` 落点表 | 设计与实现漂移两处：①说删除 `askDeveloperNameSuggested`，实际保留并被 `askDeveloperName`（`core/internal/cli/init_flow.go:47-61`）与 `prompt_test.go:76-92` 使用；②全局清单名写成 `.specrune-skills.json`，常量实为 `.specrune-managed.json`（`core/internal/specrune/skillsinstall.go:41`），代码用的是常量，所以只有文档错。 | 任务产物与实现不一致，后续按 design.md 复现会踩空。 |
| F9 | nit | `core/internal/cli/init_preview.go:64-79`、`core/internal/specrune/skills_probe.go:28-30` | 清单**坏 JSON** 与**清单不存在**被折叠成同一种「未安装」：`LoadSkillsManifest` 的 `err != nil` 直接 `return`（`skills_probe.go:29`），屏上仍显示「技能未安装」并给出安装命令。prd 只要求「读失败忽略、不因坏清单退出非零」，所以不违反；但用户会看到一条基于坏状态的命令建议。 | 设计文档「任一 `LoadSkillsManifest` 报错时忽略该 scope」已明确取舍，仅记录可见后果。 |

### 已核对无问题（本轮确认）

- 取消路径真的零写入：`core/internal/cli/misc.go:127-140` 的 `errors.Is(ferr, ui.ErrCanceled)` 分支只打印并 `return nil`；`resolveInitFacts`（`init_preview.go:268-320`）全程只读，`InitProject` 尚未被调用，EOF 与 `q` 都归一到 `ui.ErrCanceled`。
- `--dir` 与屏的 root 一致：`root` 在 `misc.go:68-99` 解析完 `--dir` 后才进屏（`:127`），`deriveInitFacts`、`resolveInitFacts`、`runInit` 收到的是同一个 `root`。
- 读入器不打架：`resolveInitFacts` 的 `a.lineReader()`（`init_preview.go:270`）与 `askValue` / `askDeveloperName` 用的是同一个 `App.inputReader`（`core/internal/cli/prompt.go:28-35`）；`chooseOption` 走 huh 的 `WithInput`（`core/internal/ui/prompt.go:98-104`），真 TTY 是规范模式逐行返回，不会吞掉后续输入。
- 追踪段已存在时确实走 `Fill` / `Switch` 而不是 `SetExternalTracker`：`tracker_mode.go:158-182`；`Switch` 与 `Fill` 并存时 `applyTrackerInit` 两步都做（`:539-559`）。
- `InstalledSkillsAdapters` 的 project+global 并集、排序去重、`skillsGlobalRoot()` 失败即跳过（`skills_probe.go:31-44`）正确；清单常量与设计描述一致（`.specrune-managed.json`）。
- 规格无「重初始化菜单 / `shouldPromptReinit` / 重设本机开发者身份」残留（`grep` `.specrune/spec/`、`docs/` 均空）；`scope.md` 新增 `{#cli-init-interaction}` 与实现逐条对得上（含 monorepo 只读、屏上宿主行只读、`--verbose` 兜底、`--json` 键序不变）。
- 删除 `shouldPromptReinit` / `reinitAddDeveloper` 无覆盖净损失：`init_test.go` 改为直接调 `runInit(..., OverwriteDeveloper: true)`，`prompt_test.go` 的 `TestInitPreviewGate` 覆盖了 `hasAnyExplicitInitIntent` 的全部成员。

Candidate: red

## 第 1 轮处理（主会话，2026-12-04）

| # | 处置 | 落点 | 说明 |
|---|---|---|---|
| F1 | 修复（选「屏上不可编辑」而非「改成报错」） | `core/internal/cli/init_preview.go` 新增 `frozenTrackerFields` / `trackerFieldSource`，`initFacts` 增 `TrackerFrozen`，`renderInitFacts` 的 online 四行改 `Editable: !frozen[...]` + 来源后辍「init 不改已有值」；`.specrune/spec/scope.md` 同步 | 报错会把「只想改开发者」的重初始化也拦下来；做成可编辑则是静默假成功。段里已有非空值 = 配置权威，屏上只读并说明为什么；空位仍可补（走 `Fill`）。 |
| F2 | 修复 | `deriveInitRewrites` 增 `case hasSection && !facts.Tracker.IsOnline()`：段内 mode 不是 local 时 append「mode 改 local」 | 新增 `TestDeriveInitRewritesOnlineToLocal`（online→local 报改写；local→local 不报）。 |
| F3 | 修复 | `editInitFact` 的 `case "tracker-mode"` 先存 `prev, prevSrc`，`completeTrackerCoords` 后 `Validate()` 失败即回滚；local 分支只改 `Mode`，坐标留在 facts 里 | 屏上不再出现 `online —— :/`；反悔切回 online 也不用重问三个坐标。 |
| F4 | 修复 | `core/internal/cli/misc.go` 新增包级 `initPreviewGate(interactive, jsonOut, force bool, flags *argSet, developer, typeFlag string, packages map[string]string) bool`；`cmdInit` 与 `TestInitPreviewGate` 都调它 | 判据只有一处实现，删 `!jsonOut` 或挪走 `stdinInteractive()` 会让 `TestInitPreviewGate` 直接红。 |
| F5 | 修复 | `initNextHint` 改给 `specrune workflow --list` | 只列模板不替用户选：init 默认铺的就是 native，`--template tdd` 是改配置不是复查。`TestInitNextHint` 期望值同步。 |
| F6 | 修复 | `.specrune/spec/core/cli-command-surface.md` 的 `tracker_mode.go:231` → `:267` | 实测 `grep -n 'boolFlag("json")' tracker_mode.go` = `:267` / `:307`。 |
| F7 | 不改（记录理由） | — | 追踪确认行排在「下一步」之后，是因为它由 `applyTrackerInit` 在真正落盘后打；要挪顺序得让 `printInitResult` 预知落盘结果，等于把输出协议劈成两段。默认输出仍是「一行结果 + 一条下一步 + 落盘若有改动才有的确认行」，`--verbose` 给全量。 |
| F8 | 修复 | `design.md` 落点表：`askDeveloperNameSuggested` → `reinitAddDeveloper` 的表述；全局清单名 → `.specrune-managed.json` | 文档与实现对齐。 |
| F9 | 不改（设计已取舍） | — | 坏 JSON 清单与「未安装」同归一类是有意的：init 不能因为一个坏清单退出非零，也不该为它多问一句。屏上仍是「未安装 + 安装命令」，用户跑一次就会看到真错误。已在 `design.md` 记录。 |

回归用例（全部在 `core/internal/cli/init_preview_test.go`）：`TestRenderInitFactsFreezesExistingTrackerFields`、`TestFrozenTrackerFields`、`TestDeriveInitRewritesOnlineToLocal`；`TestInitPreviewGate` 改为调用生产函数。

门禁：`gofmt -l ./internal` 空、`go vet ./...` exit 0、`go test ./... -count=1` 全绿、`bin\specrune.exe spec check` exit 0、`bin\specrune.exe task validate 12-04-init-preview-screen` 通过。

Candidate: green（第 1 轮 9 条：7 条修复 + 2 条 nit 记录理由；新增 3 个回归用例）

## 第 2 轮核对（fresh check）

本轮只读：未改代码 / 规格 / 任务产物（git status 里 code 侧与第 1 轮相同的未提交状态）。跑过 `gofmt -l ./internal`（空）、`go vet ./...`（exit 0）、定向 `go test ./internal/cli -run 'TestInitPreviewGate|TestRenderInitFacts|TestFrozenTrackerFields|TestDeriveInitRewrites|TestInitNextHint|TestResolveTrackerInitFrom|TestDeveloperNeedsOverwrite|TestPrintInitFacts' -count=1`（40 passed）。

| finding | 状态 | 证据 `file:line` |
|---|---|---|
| F1 | closed | `core/internal/cli/init_preview.go:36`（`TrackerFrozen`）、`:154-183`（online 四行按 `!TrackerFrozen[...]` 置 `Editable`）、`:214-237`（`frozenTrackerFields` 只冻非空值）、`:240-246`（`trackerFieldSource` 追加「init 不改已有值」）、`:125-152`（`resolveTrackerInitFrom` 对已有段只 `Switch`/`GapFill`，不再静默「改了屏却不落盘」）；规格 `.specrune/spec/scope.md` 的 `#cli-init-interaction` 已写「已有非空值是配置权威，屏上只读，空位仍由屏补（Fill）」——与实现同义。守护：`init_preview_test.go:230`、`:260`。 |
| F2 | closed | `core/internal/cli/init_preview.go:265-270`（`case hasSection && !facts.Tracker.IsOnline()`，mode 非 local 时点名「mode 改 local」）、`core/internal/cli/tracker_mode.go:160-170`（`plan.Switch = cfg.Mode` 真会落盘）；守护 `init_preview_test.go:347-372`。 |
| F3 | closed | `core/internal/cli/init_preview.go:404-431`：`prev, prevSrc` 先存；online 分支 `completeTrackerCoords` 后 `Validate()` 失败即整体回滚。平台菜单取消走 `:462-466` 的 `choice == "" → return nil`，随后 `Validate()` 因 type/owner/project 缺失必红（`core/internal/tracker/tracker.go:184-208`），回滚生效；askValue 侧 EOF → 错误上抛 → `core/internal/cli/misc.go:129-136` 归到取消出口（不重绘、不落盘）。屏上不再可能停在 `online —— :/` 且回车才炸。 |
| F4 | closed | `core/internal/cli/misc.go:228-232` 是唯一判据实现（`interactive && !jsonOut && !force && !hasAnyExplicitInitIntent`），`cmdInit` 在 `:127` 传入 `a.stdinInteractive(), jsonOut, forceFlag`；`core/internal/cli/prompt_test.go:158-159` 直接调生产函数（不再复刻条件），`:148` 的 `--json` 用例守护取反项。删 `!jsonOut` / 挪 `stdinInteractive()` 会红。 |
| F5 | closed | `core/internal/cli/init_preview.go:548` 给 `specrune workflow --list`；该旗标真实存在（`core/internal/cli/workflow.go:34`），注释 `:543-546` 已把「init 默认铺 native」写对；`init_preview_test.go:610` 期望同步。 |
| F6 | closed | `.specrune/spec/core/cli-command-surface.md:41` 现写 `tracker_mode.go:267`，实测该文件 `boolFlag("json")` 只在 `:267`（`!stdinInteractive() || json`）与 `:307`；总数实测 `grep -rn 'boolFlag("json")' core/internal/cli --include='*.go' \| grep -v _test \| wc -l` = 50，与「50 = 44+6」一致。 |
| F7 | closed（按记录接受，理由成立） | 默认输出仍是「一行结果 + 一条下一步 + 落盘有改动才有的确认行」；追踪确认必须等 `applyTrackerInit` 真正写完才知道成没成（`core/internal/cli/misc.go:413-420` → `core/internal/cli/tracker_mode.go:556-580`），预知等于把落盘结果前移成猜测。 |
| F8 | partially | 落点表两处已改（`design.md` 的 `reinitAddDeveloper` 表述、清单名 `.specrune-managed.json`），但同文件仍有死引用：`design.md:92`「判据复用 `shouldPromptReinit` 的思想」、`design.md:117`「`printInitResult` 的签名改动要同步 `init_flow.go` 的 `reinitAddDeveloper` 调用点」——两者在 `core/`、`.specrune/spec/`、`docs/` 里 grep 均为空；`design.md:86` 的下一步行仍写 `specrune workflow --template <id>`，实现已改 `--list`。文档级，不影响代码。 |
| F9 | closed（设计已取舍，记录可查） | `core/internal/specrune/skills_probe.go:28-31` 坏清单/不存在同归「忽略该 scope」，`design.md` 明示这条取舍；不违反 prd「读失败不退出非零」。 |

### 新发现

- **N1 · nit · `core/internal/cli/init_preview.go:460-489`**：进了「切 online 后补坐标」这段就退不出来——`askValue(..., required=true)` 空输入只会「不能为空」重问（`core/internal/cli/init_flow.go:66-91`），没有 q/空输入回屏的出口；Ctrl-D 得到 `拿不到输入`（退出码非 0），Ctrl-C 直接杀进程。屏级 `q` 的「退出码 0、零写入」契约（prd 需求 6）只在屏提示符那层成立。建议在 `resolveInitFacts` 里把子提示的 EOF 归一到 `ui.ErrCanceled`（或让 owner/project 接受空串 = 取消），别让取消变成报错。
- **N2 · nit · `core/internal/cli/init_preview.go:167-169`**：已有 online 段但坐标有空位时，「任务追踪」行照旧拼 `fmt.Sprintf("%s:%s/%s")`，显示 `online —— github:/`；空位在下面三行可见，所以不是编造值，只是同一屏自相矛盾。建议坐标缺失时显示「需填写」而非空串拼接。
- **N3 · minor · `core/internal/cli/init_preview.go:360`**：屏上身份全空时回落到 `a.askDeveloperName()`，它用 `gitUserName(a.Cwd)`（`core/internal/cli/init_flow.go:47-49`）取回车建议，而推导用的是 `root`（`init_preview.go:74-83`）。带 `--dir` 时两者不同：建议值可能来自「当前执行目录所属仓库」的 git 配置，而不是目标目录——prd 需求 1 的「缺省取 `git config user.name`」指的是目标。老路径同病（历史行为），但一屏把 root 与 cwd 的分工显式化了，建议顺手把建议名也按 root 取。
- **N4 · minor · `.specrune/spec/cli-commands.md:289-292` vs `core/internal/cli/misc.go:404-418`**：规格说命中跳过条件时「行为与 v0.12.1 一致」，但 `printInitResult` 的紧凑输出（只一行 + 一条下一步，`+ / ~ / =` 清单收进 `--verbose`）对所有非 `--json` 路径生效，包括 `--force` / 显式旗标 / 非交互。于是 `specrune init --force` 在 CI 里的 stdout 从「逐项清单」变成「一行 + 下一步」，与那句「一致」字面冲突（prd 需求 12 又要求全局紧凑，AC 第 5 条却写「输出形状与今日一致」——prd 自身两处打架）。不是代码 bug，是规格措辞与 prd 内部矛盾，需在收尾前定一个说法：要么把那句改成「是否进屏与 v0.12.1 一致，输出形状见需求 12」，要么明确紧凑输出只属于屏路径。

### 本轮已核对无问题

- 预览路径落盘不绕校验：`resolveTrackerInitFrom` 只产出 `Switch` / `Fill` / `Config`，写入仍是 `SetTrackerMode` / `FillExternalTrackerFields` / `SetExternalTracker`（`core/internal/cli/tracker_mode.go:543-560`）。
- remote 推导出的 online 配置能过校验：`remoteTrackerConfig` 已带 `token_env`（`core/internal/cli/tracker_remote.go:126-133`），`Config.Validate` 的五个必填项（`core/internal/tracker/tracker.go:184-208`）在 AC1 路径上齐全。
- monorepo 重跑不会被预览路径改写 config：`facts.Packages` 虽以非空传入，`EnsureMonorepoConfig` 在已有 `packages:` 行时直接返回（`core/internal/specrune/packages.go:349-352`），与原 `packagesFromConfig` 分支等价。
- 删除重初始化菜单没有留下死代码：`shouldPromptReinit` / `reinitAddDeveloper` 在 `core/`、`.specrune/spec/`、`docs/` 的 grep 均为空；`json_style_test.go` 的 checkpoint 表已从 2 处读法并为 1 处（`misc.go:116`），AST 双向比对仍成立。
- `--verbose` 在帮助、规格、测试三处对齐：`misc.go:266-285` 的帮助条目、`help_test.go:612-616` 的条目行断言、`cli-commands.md:285-291` 的登记表。

Candidate: green

## 第 2 轮处理（主会话，2026-12-04）

本轮 Candidate 为 green，四条新发现全部落地（三条改代码、一条改规格措辞），F8 的残留死引用一并清掉。

| # | 处置 | 落点 |
|---|---|---|
| F8（残） | 修复 | `design.md`：「判据复用 `shouldPromptReinit` 的思想」→ 直接写 `initPreviewGate(...)` 与「判据只此一处」；实现要点 6 的 `reinitAddDeveloper` 调用点 → 两处 `runInit` 传 `initOutputOptions`；下一步表 `workflow --template <id>` → `workflow --list`。另补一节记「段内非空值是配置权威」「切 online 放弃时回滚」 |
| N1 | 修复（两条路径都堵上） | `core/internal/cli/init_flow.go` 新增哨兵 `var errNoInput = errors.New("拿不到输入")`，`askValue` 的 EOF 返回它；`init_preview.go` 的 `resolveInitFacts` 在子提示返回 `errNoInput` 时归一为 `ui.ErrCanceled`（退出码 0、零写入，与屏级 `q` 同义）；`completeTrackerCoords` 的 owner / project 改 `required=false`，提示语加「（回车放弃切 online）」，空值走 `Validate()` 失败回滚 |
| N2 | 修复 | `renderInitFacts`：三项坐标不齐时「任务追踪」行写 `online —— 需填写（平台 / owner / project）`，不再拼出 `github:/` |
| N3 | 修复 | `init_preview.go` 屏上身份全空时改调 `a.askDeveloperNameSuggested(gitUserName(root))`——建议名按目标目录取，不再用执行目录（`--dir` 场景）。老路径 `askDeveloperName` 不动（历史行为，不在本任务范围） |
| N4 | 修复（定说法：只有「是否进屏」与今日一致） | `.specrune/spec/cli-commands.md` 明确「**是否进屏**与 v0.12.1 一致，默认输出形状统一按需求 12 收成一行，逐项清单只在 `--verbose` 下出现」；`prd.md` 验收 5 同步（原文「输出形状与今日一致」与需求 12 自相矛盾，已改成「是否进屏与今日一致 + `--json` 键序不变」） |

新增回归用例（`core/internal/cli/init_preview_test.go`）：`TestRenderInitFactsIncompleteCoordsSayFillIn`（坐标缺项不得出现 `:/`、必须提示需填写）、`TestAskValueNoInputIsSentinel`（空输入返回 `errNoInput`）。

门禁：`gofmt -l ./internal` 空、`go vet ./...` exit 0、`go test ./... -count=1` 全绿、`bin\specrune.exe spec check` exit 0、`bin\specrune.exe task validate 12-04-init-preview-screen` 通过。

Candidate: green（第 2 轮 4 条新发现全部修复，F8 残留清零）
