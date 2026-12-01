# 评审台账 — 12-01-tracker-mode-setup

追加式：每轮只追加，不改旧条目。`status` 取值 open / fixed / verified / rejected / deferred。
本轮评审者：check 子代理（本会话无派发工具，inline 执行，非独立进程）。

---

## Round 1 — 2026-12-01（全新评审，未提交工作树）

### 本轮实际执行的命令与结果

| 命令 | 结果 |
|---|---|
| `./dist/specrune.exe context compile --role check --task 12-01-tracker-mode-setup --json` | 成功，snapshotId `20261201T041325Z-8beeb0`，context 29911 字节 |
| `cd core; go vet ./internal/...` | 无输出（通过） |
| `cd core; go test ./internal/specrune/ ./internal/tracker/` | 1164 passed，2 个包 |
| `cd core; go test ./internal/cli/` | 本轮被看门狗打断，未取到结果；主会话已跑过 `go test ./internal/cli/ ./internal/specrune/ ./internal/tracker/ -count=1` 全绿 |
| `dist/specrune.exe specs --check` | 主会话执行，通过 |

### 验收标准逐条（prd.md「验收标准」）

| # | 标准 | 可执行证据 | 判定 |
|---|---|---|---|
| 1 | 非交互 init 旗标选定后配置可读，重跑不覆盖 | `core/internal/cli/tracker_mode_test.go:108-172`（`TrackerMode` + `LoadConfig` 双读；重跑保留已有段） | 成立。注：prd 写的 `specrune config` 命令不存在，测试改读 `LoadConfig`，等价 |
| 2 | 本地模式 `task create` 目录逐文件一致（回归测试锁定） | `core/internal/specrune/taskdoc_test.go:171-186` 只断言 `res.Online==false` 且 `prd.md` 存在，没有逐文件/逐字节锁 | 不成立（R1-10） |
| 3 | 在线不生成三份 md、缓存落 `.runtime` 不进 git | `taskdoc_test.go:147-169` 断言三份 md 不存在 + task.json 存在；`.runtime/` 由 `core/internal/specrune/scaffold.go:673` 既有 gitignore 规则覆盖 | 成立（未断言两个 jsonl 存在，轻微） |
| 4 | 在线任务 `task show` 显示 issue 正文与远端状态；断网读缓存不报错 | `core/internal/cli/task.go:1218-1233` 只打印引用、缓存路径与三份"存在性"，不打印正文；`tracker_mode_test.go:352-372` 只断言两行字样 | 不成立（R1-03） |
| 5 | 连续两次 `task show`（远端被改）报漂移 | `task show` 不联网、无漂移判定；漂移只在 `task doc --refresh`，且只报固定一句话 | 不成立（R1-04） |

### 发现

| id | severity | file:line | 证据与影响 | status |
|---|---|---|---|---|
| R1-01 | major | `.specrune/spec/external-tracker.md:34`；`core/internal/cli/tracker.go:97-109`；`core/internal/cli/tracker_mode.go:70-73`；`core/internal/specrune/config.go:413-415` | spec 把 `--mode` 写进 `task tracker init` 的旗标清单，`trackerInit` 的 `parseArgs` 只登记 `json/help/h`、只读 `--type/--owner/--project/--token-env/--base-url`，`--mode` 被 `parseArgs` 静默吞掉（`core/internal/cli/misc.go:36-37` 注释确认未知旗标静默吞）。叠加 `hasSection` 提前返回与 `SetExternalTracker` 拒绝覆盖，已配 `external_tracker` 的 11-30 老仓库没有任何受支持的路径切到 online：`init --tracker online` 静默 no-op（退出 0、无提示），只能手改 config.yaml。违反 prd 要求 1「答案写入配置」 | open |
| R1-02 | major | `core/internal/specrune/context.go:731-741`；`core/internal/specrune/decompose.go:99-112` | 缓存回退不看模式：`if len(out) == 0 { … }`（注释写「在线模式」但无 `IsOnlineTracker` 判定；`grep IsOnlineTracker` 全仓只命中 `core/internal/cli/task.go:1137`、`core/internal/cli/taskdoc.go:82`）。反向也坏：在线任务若残留 `prd.md`，`len(out)!=0` 使残留 md 压过权威缓存。可复现路径 = design.md:65 的回滚（mode 改回 local，`.runtime` 缓存还在）→ 本地模式注入多出 `… (Remote Body Cache)` 块，闸门按远端文本数验收。违反 prd 要求 2「本地模式零变化」 | open |
| R1-03 | major | `core/internal/cli/task.go:1218-1233`；`core/internal/cli/tracker.go:189-222`；`core/internal/cli/taskdoc.go:205-221` | prd 要求 4 说 `task show` 能直接看到远端正文与状态。实现只显示 `追踪:` 与 `正文缓存: <路径>（抓取于 …）`，不打印任何正文；远端状态读 `meta.tracker_remote_state`，而 `createRemoteIssue` 与 `taskDocRefresh`（手里就有 `remote.State`）都不写这个键，只有 11-30 的 push/pull 写 → 新建的在线任务在 `task show` 里永远没有远端状态。测试 `tracker_mode_test.go:352-372` 未断言正文与状态 | open |
| R1-04 | major | `core/internal/cli/task.go:1228-1233`；`core/internal/cli/taskdoc.go:206-209` | 验收⑤要求「连续两次 `task show`（远端被人工改过）报出漂移」。`task show` 不联网、没有漂移判定，漂移只出现在 `task doc --refresh`；且 `drift` 是固定字符串「缓存与远端不一致，已按远端更新」，不报 spec:71 要求的「哪些节变了」。测试 `tracker_mode_test.go:256-279` 只断言 stderr 含「不一致」 | open |
| R1-05 | major | `core/internal/cli/init_flow.go:63-84`；`core/internal/cli/tracker_mode.go:100-113`、`:32` | `askValue` 每次调用新建 `bufio.NewReader(a.Stdin)`；`resolveTrackerInit` 连续调两次（owner、project）。管道输入 `printf 'o\nr\n' \| specrune init --tracker online --tracker-type github` 时第一次 `ReadString` 把两行都读进 4KB 缓冲，第二次拿到 EOF → `拿不到输入`（退出 1，非 UsageError）。违反 spec:41-42「非交互且选了 online 却缺字段 → usage 错」。另外 `--tracker` 帮助（`tracker_mode.go:32`）承诺「`--json` 给出时不弹交互询问」，代码只在 type 缺失时跳过菜单，owner/project 仍走 `askValue`（TTY 下会真的提问） | open |
| R1-06 | major | `core/internal/cli/taskdoc.go:228-230`；`core/internal/cli/tracker_mode_test.go:207-214` | spec:39 明确「`--set` 空输入是 UsageError」。实现 `return fmt.Errorf("正文为空（从 stdin 读到 0 字节）…")` → 普通错误、退出 1。对应测试只断言 `err == nil` 失败，不断言类型/退出码，属形同虚设的断言 | open |
| R1-07 | major | `core/internal/cli/taskdoc.go:270-277`；`core/internal/cli/taskdoc.go:246-253` | 在线 `--set` 以缓存为基底整份 `Update` body，`currentIssueBody` 只看缓存「有没有」，不比对 `cached.Hash`/`cached.Source`。后果一：远端在缓存之后被人工改过（另一节），`--set prd` 静默把那些改动覆写回去——正是 prd Goal 要消除的「无人对账」。后果二：`task tracker link` 改了 `meta.tracker` 后缓存仍是旧 issue 的，`--set` 会把旧 issue 的正文推进新 issue，覆盖新 issue 内容 | open |
| R1-08 | major | `core/internal/specrune/taskdoc.go:176-198` | `SplitDocSections` 与 spec:67-68 / design.md 实施偏离表第 5 行相反：preamble 总在最前，`out[DocPRD]` 那时必为空，于是 preamble 被登记成 prd，随后真正的 `<!-- specrune:prd -->` 走 dup 分支合并 → `DocSection(body,"prd")` 返回「描述 + prd」。后果：`task doc prd` 输出含描述，按 skill 的读-改-写流程 pipe 回 `--set` 后描述被固化进 prd 分节（重复）。无测试覆盖「preamble + prd marker」组合 | open |
| R1-09 | major | `core/internal/cli/task.go:297-303`；`core/internal/cli/tracker.go:206-222` | `createRemoteIssue` 在 `Create` 成功、写 `meta.tracker`/缓存失败时返回 `(rel.String(), err)`；调用方丢弃 ref，只警告「稍后用 `task tracker push <slug>` 补建」。push 会再建一个 issue → 远端孤儿，正是 prd Confirmed Facts 点名的洞。design.md:79-80 的缓解写的是「输出 issue 号码并提示 `tracker link` 认领」，未实现 | open |
| R1-10 | major | `core/internal/specrune/taskdoc_test.go:171-186` | 验收②要求「逐文件一致（回归测试锁定）」。测试只断言 `prd.md` 存在与 `Online==false`；文件集合、`task.json` 内容、两个 jsonl 都没锁。本地模式是本任务最高风险的回归面，却只有最弱的一条断言 | open |
| R1-11 | minor | `.specrune/tasks/12-01-tracker-mode-setup/design.md:38`；`core/internal/specrune/context.go:731-741` | design 表格承诺「缓存缺失时在注入里留一行『未缓存，运行 `specrune task doc show`』」，全仓无「未缓存」字样，且未记入实施偏离表 | open |
| R1-12 | minor | `.specrune/tasks/12-01-tracker-mode-setup/design.md:64`；`core/internal/cli/taskdoc.go:146-194` | design 承诺「在线模式遇到残留 `prd.md` 视为过期快照，`task doc show` 报 drift」；`taskDocStatus` 完全不看本地 md，`task show` 也不看。残留 md 既不报 drift 又（R1-02）压过缓存 | open |
| R1-13 | minor | `.specrune/tasks/12-01-tracker-mode-setup/design.md:65-66` | design 的回滚路径 `task doc materialize <task>` 不存在（全仓仅 `materializeFile` 内部函数）；design:66 的「`task archive` 在在线模式若远端仍 open 打印提示」也未实现（`IsOnlineTracker` 在 archive 路径无调用） | open |
| R1-14 | minor | `core/internal/specrune/taskdoc.go:96-98` | `ReadCachedBody` 在 `Body == ""` 时返回 `ok=false`：远端 body 被清空后 `--refresh` 成功、`task show`/`task doc` 仍报「缓存缺失——运行 --refresh」，形成指路死循环 | open |
| R1-15 | minor | `core/internal/cli/taskdoc.go:356-393` | `adopt --remove` 在远端没有对应分节时直接删本地 md（`body == ""` 时只 `Get` 不 `Upsert`），内容只剩 git 历史，无任何「将丢失 X」提示 | open |
| R1-16 | minor | `core/internal/cli/task.go:336` | 在线模式建 issue 失败时走 `else` 分支，提示「用需求与验收标准填充 prd.md」，而在线模式根本没有 prd.md；应提示 `task doc prd --set --stdin` 或 push 补建 | open |
| R1-17 | minor | `core/internal/specrune/mode.go:11-26`；`.specrune/tasks/12-01-tracker-mode-setup/implement.md` step 1 | implement.md 计划「校验未知 mode 报错，不静默降级」，实际 `TrackerMode` 对非法 mode 静默按 local（`Config.Validate` 会报错，但注入/建任务走的是 `TrackerMode`）。与 spec 一致但与计划不一致，且未记偏离 | open |
| R1-18 | minor | `.specrune/spec/cli-commands.md:1-356` | 语义改动只有 2 行（删除登记四、改为指向 `req:external-tracker#tracker-command-surface`），但整文件行尾 LF→CRLF，`git diff` 356+/372-，把真正的改动埋在噪音里；仓库无 `.gitattributes`，其他 spec 文件是 LF | open |
| R1-19 | minor | `core/internal/cli/tracker.go:217` | 新建 issue 仍写 `pr_url` = issue URL（`SetTaskField(taskDir,"pr_url",remote.URL)`），prd Confirmed Facts 点名的五个洞之一。spec 未要求本轮修，但新代码复制了该洞 | open |
| R1-20 | nit | `core/internal/cli/taskdoc.go:78-88`、`:33` | `task doc <任务> <doc> --refresh` 静默忽略 doc 名；`--show` 与 `--set` 同时给时 `--set` 静默胜出 | open |
| R1-21 | nit | `core/internal/cli/task.go:1220-1222` | 在线模式下仍用「产物: prd.md / design.md / implement.md」标签，实际是分节（`task doc` 的状态页已正确写成「prd 分节」，两处不一致） | open |
| R1-22 | nit | `core/internal/specrune/taskdoc.go:224-249`；`taskdoc_test.go:27-66` | `UpsertDocSection` 把未知 marker 归入前一分节（文本保留、结构被吞）；spec:69 说「未知分节原样保留」，测试注释承认这是有意，规格措辞可更精确 | open |

### 本轮结论

存在 10 条 major（R1-01…R1-10）且全部 open。

Candidate: red

---

## Round 2 — 2026-12-01（复审 R1 修复 + 新发现）

### 本轮评审者与它的局限

本轮仍是 **inline 执行**（`acp_delegate` 派出的 reviewer `del_mx4a9kdq_gb71` 跑满 30 分钟硬限被 SIGTERM，`.out` 为空，未产出任何结论；Round 1 的 `del_mx47k7nm_t01x` 同样被看门狗杀过一次）。
因此本轮不是独立进程复审：修代码的人自己复审，只能靠「每条都落到可执行证据」来补，不能替代第三方视角。

### 本轮实际执行的命令与结果

| 命令 | 结果 |
|---|---|
| `cd core; gofmt -l internal/` | 无输出 |
| `cd core; go build ./...` | 通过 |
| `cd core; go vet ./internal/cli ./internal/specrune ./internal/tracker` | 无输出 |
| `cd core; go test ./internal/cli/ -count=1` | ok，223.931s |
| `cd core; go test ./internal/specrune/ ./internal/tracker/ -count=1` | ok，99.967s / 0.053s |
| `go build -o ..\dist\specrune.exe .\cmd\specrune` + `dist/specrune.exe specs --check` | 通过：54 文件 / 715.9 KB / 10689 行，无悬空引用、无孤儿 |
| `dist/specrune.exe context compile --role check --task 12-01-tracker-mode-setup --json` | 成功，32882 字节 |
| 冒烟（临时 git 仓库 + dist 二进制） | `init --tracker online` 写段并可读；`init --tracker local` 只改 mode 行、其余逐字保留；在线 `task create` 只生成 `task.json`；`task show` 打印分节正文与「远端状态」；本地 `task doc prd --set --stdin` 写 md；本地 `--refresh` 报错退出 1 |

### 验收标准逐条（prd.md「验收标准」）

| # | 标准 | 本轮证据 | 判定 |
|---|---|---|---|
| 1 | init 能问到、也能用旗标指定「本地 / 在线」，答案写进配置且重跑不覆盖 | `TestInitTrackerWritesMode`、`TestInitTrackerLocalWritesNothing`、`TestInitTrackerRerunKeepsExistingSection`、`TestInitTrackerSwitchModeRewritesOnlyModeLine`、`TestInitTrackerPlatformFlagMismatch`、`TestInitTrackerJSONNeverPrompts`；冒烟实测切换只改一行 | 成立 |
| 2 | 本地模式 `task create` 产物逐文件一致 | `core/internal/specrune/taskdoc_test.go:TestCreateTaskLocalModeKeepsMarkdown` 锁 `{prd.md, task.json}`（有 subagent 平台时加两个 jsonl）；`core/internal/specrune/store.go:CreateTask` 只在 `online` 时跳过 `prd.md`，本地分支代码未改 | 成立（锁的是文件集合与生成路径；`prd.md` 内容生成函数未改） |
| 3 | 在线模式不生成三份 md；正文缓存落 `.runtime` 且不进 git | `TestCreateTaskOnlineSkipsMarkdown`、`TestTaskDocCacheIsGitignored`（用仓库自己的 `newGitIgnoreChecker` 对拍 `.specrune/.gitignore` 的 `.runtime/` 规则） | 成立 |
| 4 | 在线任务 `task show` 能看到远端正文与状态；断网读缓存不报错 | `core/internal/cli/taskdoc.go:showOnlineTaskBody`（正文分节 + `远端状态:` + `正文缓存:`）；`TestTaskShowOnlineShowsCacheAndTracker`、`TestTaskShowOnlineSurvivesOffline`（`fx.srv.Close()` 后仍成功、含「抓不到远端」） | 成立 |
| 5 | 远端被改后报漂移 | `TestTaskShowOnlineReportsDriftWithoutRewriting`（报分节名、不改缓存）、`taskDocRefresh` 的「（<分节> 分节已变）」、`TestDriftSectionsReportsOnlyChangedDocs` | 成立 |

### R1 逐条状态

| id | 处置 | 证据 | status |
|---|---|---|---|
| R1-01 | `SetTrackerMode` 只改 mode 行 + `init --tracker local\|online` 走切换分支；spec 去掉 `--mode` | `core/internal/specrune/config.go:SetTrackerMode`；`core/internal/cli/tracker_mode.go:resolveTrackerInit`（`trackerInitPlan.Switch`）；`.specrune/spec/external-tracker.md:47` | verified |
| R1-02 | 注入与闸门都按 mode 分岔 | `core/internal/specrune/context.go:artifactCandidates`（在线只返回缓存块）；`core/internal/specrune/decompose.go:TaskComplexityFor`（在线读缓存 prd 分节）；`TestArtifactCandidatesRespectMode`、`TestTaskComplexityForUsesCachedPRD` | verified |
| R1-03 | `task show` 打印正文；`tracker_remote_state` 由 create/set/refresh/adopt 写 | `core/internal/cli/taskdoc.go:showOnlineTaskBody`；`core/internal/cli/tracker.go:222`（create）、`taskdoc.go` 的 set/refresh/adopt | verified |
| R1-04 | `task show` 联网判漂移（只报不改）；`--refresh` 报哪几节变了 | `showOnlineTaskBody` 的 `漂移:` 行；`taskDocRefresh` 的 `driftSections` 文案 | verified |
| R1-05 | 复用同一个 reader；`--json` 不问 | `core/internal/cli/prompt.go:lineReader`、`core/internal/cli/init_flow.go:askValue`；`tracker_mode.go` 的 `interactive := a.stdinInteractive() && !flags.boolFlag("json")`；`TestAskValueKeepsPipedLines`、`TestInitTrackerJSONNeverPrompts` | verified |
| R1-06 | 空 stdin 报 UsageError | `core/internal/cli/taskdoc.go:taskDocSet` 的 `usagef`；`TestTaskDocRejectsEmptyStdin` 用 `errors.As(&ue)` 断言类型 | verified |
| R1-07 | `--set` 以远端 body 为基底；缓存来源不符视为无缓存 | `taskDocSet` 先 `p.Get` 再 `UpsertDocSection`；`core/internal/specrune/taskdoc.go:TaskCachedBody` | verified |
| R1-08 | 两趟解析：有 prd 标记时前言不并入 prd | `core/internal/specrune/taskdoc.go:SplitDocSections`；`TestSplitDocSectionsKeepsPreambleOutOfPRDWhenMarked` | verified |
| R1-09 | 失败告警带已建 issue 的号码与 link 命令 | `core/internal/cli/task.go:298-306`（`ref != ""` 时改提示「已建好: <ref>，用 link 认领，不要再 push」） | verified |
| R1-10 | 本地模式锁产物集 | `core/internal/specrune/taskdoc_test.go:TestCreateTaskLocalModeKeepsMarkdown`（排序后逐个比对） | verified |
| R1-11 | 缓存缺失在注入块首行说明并进 Warnings | `core/internal/specrune/context.go:onlineBodyNotice` | verified |
| R1-12 | 在线残留 md 单列「本地残留」 | `core/internal/cli/taskdoc.go:showOnlineTaskBody` 的 `本地残留:` 行 | verified |
| R1-13 | design 的 `task doc materialize` 改掉；archive 提醒远端仍 open | `design.md` 数据流/兼容段；`core/internal/cli/task.go:remoteStateHint` + `TestRemoteStateHintOnlyForOpenRemote` | verified |
| R1-14 | 空 body 算有效缓存 | `ReadCachedBody`；`TestReadCachedBodyAcceptsEmptyBody` | verified |
| R1-15 | `adopt --remove` 只删远端确有内容的分节 | `trackerAdopt` 的 `remoteSections[n]` 守卫；`TestTrackerAdoptRemoveKeepsLocalWhenRemoteEmpty` | verified |
| R1-16 | 在线失败提示按 mode 分岔 | `core/internal/cli/task.go:taskCreate` 的 `switch`（verbose 与非 verbose 两处） | verified |
| R1-17 | 非法 mode 显式报错（注入路径仍 fail-open） | `core/internal/specrune/mode.go:TrackerModeChecked`；`TestTrackerModeCheckedRejectsBadValue` | verified |
| R1-18 | CRLF 复原 | `git diff --stat .specrune/spec/cli-commands.md` = 2 insertions / 18 deletions | verified |
| R1-19 | `pr_url` = issue URL 写进规格 | `.specrune/spec/external-tracker.md:57-58`；`core/internal/cli/tracker.go:217-219` 注释 | verified |
| R1-20 | 互斥旗标报用法错 | `taskDoc` 的三条互斥校验；`TestTaskDocRejectsConflictingFlags` | verified |
| R1-21 | 在线模式标签写「分节」 | `core/internal/cli/task.go:1238-1240` | verified |
| R1-22 | 规格措辞对齐实现 | `.specrune/spec/external-tracker.md:77`（「未知 marker 的文本留在原位不动」） | verified |

### 本轮新发现

| id | severity | file:line | 证据与影响 | status |
|---|---|---|---|---|
| R2-01 | major | `core/internal/specrune/sessionctx.go:230`、`:430` | 注入的 SESSION CONTEXT 用 `HasPRD: fileExists(t.PRDPath())` 判定，并在 `[!] This task has prd.md - read it for task details` 里点名 `prd.md`。在线任务的 prd.md 本来就不存在 → hook 对 agent 说「这个任务没有 PRD」，而正文其实在 issue 里。这是「尽量不建本地文件」最容易踩的回退：读不到就以为没有 | fixed（新增 `taskHasPRD` 看缓存 prd 分节、`CurrentTask.Online`、在线分支改指 `specrune task doc <task> prd`，缓存缺失指 `--refresh`；`TestTaskHasPRDLooksAtRemoteBody`、`TestCurrentTaskSectionPointsAtRemotePRD`） |
| R2-02 | major | `plugins/*/agents/specrune-{check,implement,research}.md`/`.toml`、`.pi/agents/`、`.opencode/agents/`、`.codex/agents/` | 派发出去的 implement/check/research 子代理角色文件写「Read the task's `prd.md`, `design.md` / `implement.md`」——在线模式下这句指向不存在的文件，子代理 `cat` 失败后可能直接判定「无 PRD」。技能资产上一轮已改，角色文件漏了 | fixed（13 个文件各加一句「online tracker tasks keep the body in the issue — read it with `specrune task doc <task> <doc>`」；`TestAgentInstallCopiesMatchPluginSources` 通过） |
| R2-03 | minor | `core/internal/cli/task.go:1151-1157` | `summaryFrom` 直接 `ReadCachedBody`，没做「缓存来源 == meta.tracker」校验（`taskDoc`/`task show` 做了）。re-link 之后 `task show` 的产物存在性仍按旧 issue 的缓存报 | fixed（抽出 `specrune.TaskCachedBody`，`summaryFrom`、`cachedBodyForTask`、`taskHasPRD` 共用一份判定） |
| R2-04 | minor | `core/internal/cli/taskdoc.go:taskDocSet` | `--set` 写缓存用的是本地拼出来的 body，而远端可能规范化（补尾换行等）→ 缓存指纹与远端永久不等，每次 `task show` 都报假漂移 | fixed（`cacheBody(local, remote)` 优先用 `updated.Body`；`TestCacheBodyPrefersRemote`） |
| R2-05 | nit | `core/internal/cli/taskdoc.go:driftSections` | 原实现遍历 `map` 收集「其它分节」→ 顺序随机；但 `SplitDocSections` 的键集本来就只有三个文档名，那段是死代码 | fixed（删掉死代码并改测试为「只报变了的文档」：`TestDriftSectionsReportsOnlyChangedDocs`） |
| R2-06 | minor | `core/internal/cli/misc.go:276-289` | `init --json --tracker online` 的 JSON 是 `specrune.InitResult`，不含追踪段信息：脚本拿不到「这次 init 到底把模式设成了什么」，只能回头读 `config.yaml` | deferred（要改 `runInit` 的 JSON 出口结构；`jsonCheckpoints` 要求单值输出，重构面比收益大。消费者可读 `config.yaml` 的 `external_tracker.mode`） |

### 本轮结论

R1-01…R1-22 全部 verified；新增 R2-01…R2-05 已修并带测试，R2-06 有理由 deferred。
验收标准 5 条全部成立，`go test`/`vet`/`gofmt`/`specs --check` 全绿。
仍未提交工作树；第三方独立复审（独立进程）在本环境不可得，见「本轮评审者与它的局限」。

Candidate: green
