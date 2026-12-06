# W1 处置报告（core/internal/specrune）

结论：22 条里 19 条删了与代码对不上的句子，2 条核实成立保留，1 条所指注释已不存在；其中第 1 条删后被 prove 的 P4 查出规范引文，已还原。实际改动 15 个文件（`legacycleanup_test.go`、`host_runtime_matrix_test.go` 未动），全部是只删不改；prove 通过。

行号按内容定位，下面写的是当前工作区的位置。

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|---|---|---|---|
| 1 | ops.go（`dependencyProblems`） | 同一条边父子两侧各看到一次，两个任务都带着依赖时只报一次 | 分支里没有去重，每个（任务, 依赖）对各 `append` 一条；从 a82c608e 引入起就没有去重逻辑 | 已删整行，但 P4 命中 `task-decomposition.md` 引文，按规则还原，见「被规范 / 文档引用」 |
| 2 | decompose.go（`orderedItemRe` 的 doc） | 变量 `listItemRe` 认 `- `、`* `、`+ ` 与有序 `1. ` 四种列表行 | 全包没有 `listItemRe`；下一行 `orderedItemRe` 只认有序行，无序三种由 `isListItem` 用 `strings.HasPrefix` 认 | 整行删 |
| 3 | ops.go 文件头 | 供守护进程方法处理器与 CLI 直调兜底共用；两条路径必须调用同一份实现 | 守护进程已删除（`core/internal/ipc/methods.go`、`core/internal/cli/cli.go` 文件头都写明只走进程内直调）；ops.go 的调用点全在 `core/internal/cli`，只有一条路径 | 第 1 行删「，供守护进程方法处理器与 CLI 直调兜底共用；」，留「本文件承载「单个任务上的原子操作」」；第 2 行整行删 |
| 4 | workflow.go（`platformMatches` 的 doc） | id 与标签不一致时靠 `platformMarkerLabels` 映射，否则过滤静默返回空章节 | 函数体只用 `normalizePlatform` 比较，不引用 `platformMarkerLabels`；该表只被 `ResolveEffectivePlatform` 使用 | 「大小写与分隔符不敏感的匹配」为真，保留；删「；id 与标记里的标签不一致时靠」，第 2 行整行删 |
| 5 | store.go（`CreateTask` 的 `else if` 分支） | 依赖表的落键语句在上面那段分支里，这里补一次写入 | `taskData["depends_on"]` 在第一次 `WriteTaskJSON` 之前已无条件写入，该分支是同样内容的重复写盘 | 三行注释整块删，代码不动 |
| 6 | initbootstrap_test.go（`TestBootstrapPRDMatchesScaffoldedSpecFiles`） | 锁定 PRD 指向的规范文件真实存在（PRD→磁盘） | 遍历磁盘 `.md`，断言 PRD 列出了它（磁盘→PRD）；PRD 缺该层标题时整层 `continue` | doc 首行删述语、留函数名；同函数内联注释「表格里列出的每个文件都要在磁盘上。」同样方向反了，整行删（清单未点名，此处注明）；动机段是普遍成立的陈述，保留 |
| 7 | lifecycle_test.go（`PruneOrphanManifestKeys` 的用例） | 剪掉的每一条都必须出现在报告里 | 循环断言的是 `got.Pruned` 不含模板集合的键（相反方向），前面只有 `len(got.Pruned) != 3` | 整行删 |
| 8 | lifecycle_test.go（`buildEntriesForTest` 的 doc） | 规则含「擦除项 → 期望擦除后的文件指纹」 | 只有 `plan.Deletions` 与 workflow 目录两个分支，都期望 absent；CLI 层 `buildAblationEntries`（`core/internal/cli/lifecycle.go`）同样没有擦除项，`ManagedRemovalPlan` 也没有擦除字段 | 删「；擦除项 → 期望擦除后的文件指纹」，留「删除项 → 期望 absent。」 |
| 9 | lifecycle_test.go（`buildEntriesForTest` 的 doc 首句） | 「复用 CLI 层的建条目逻辑的等价实现」，与下文「重新实现一遍」并置 | 是包内重新实现，没有调用 cli 包 | 保留：「复用」的宾语是「等价实现」，句意是「它是 CLI 层逻辑的等价实现」，为真，只是措辞别扭。同时列入「拿不准」 |
| 10 | lifecycle_test.go（`TestPreserveExistingConfigSections`） | 模板自身的注释示例不应被当成用户段落重复追加 | 断言数的是 `session_commit_message` 的出现次数，不是注释示例 | 整行删 |
| 11 | lifecycle_test.go（`TestMergeConfigForForceAddsMissingTemplateKeys`） | 重复跑同一个模板不能把注释堆成两堆 | 用例只调用一次 `MergeConfigForForce`；断言的是单次结果里注释块只出现一次 | 删「重复跑同一个模板」，留「只搬一次：不能把注释堆成两堆。」 |
| 12 | ablationstore_test.go | 「Run 覆盖 Start+Wait」；引「:974-978 那条注释」 | 代码是 `cmd.Start()` + `cmd.Wait()`，没有 `Run`；:974 处现在是代码，所述场景的注释在 `ablationstore.go:948-950` | 删「（Run 覆盖 Start+Wait）」；行号改成 `:948-950`（已核对该三行内容）。另见同文件一处清单未点名的处置，列在「拿不准」 |
| 13 | decompose_test.go（`seedGraph`） | 返回父名 | 函数签名无返回值，父名是入参 | 删「，返回父名」 |
| 14 | speccheck_gate_test.go | 引 `config.go:18`；「不引入 json 包依赖」 | 现文已是 `config.go:19`，`core/internal/specrune/config.go:19` 就是 `DefaultContextInjectionMaxFileBytes`，成立；本包 `ablationstore.go`、`active.go`、`dispatch.go` 等早已 import `encoding/json` | 行号引用保留（核实成立）；删「不引入 json 包依赖。」 |
| 15 | specfix_test.go（F14 用例） | 文件清单 22 条同层链接、`## 何时读` 导航表 7 条 | `.specrune/spec/index.md` 文件清单表 34 个数据行、`## 何时读` 表 10 个数据行，数字早已失效 | 删「22 条」「7 条」两处数量，其余保留 |
| 16 | workflow_consistency_test.go（`allTemplates` 的 doc） | `templateNames` 是全部内置模板 | 全仓没有 `templateNames`，函数是 `allTemplates` | 删「templateNames 是全部内置模板，」，留「遍历它而不是硬编码 native —— 加模板时断言自动覆盖。」 |
| 17 | archive_branch_wording_test.go 文件头 | 判定本身不在这里钉：这条用例只断言字符串 | 同文件用 `SkipBranchValidation: true` 断言归档放行，判定了行为 | 删该行，连同它上方只起分隔作用的空注释行 `//` |
| 18 | assets_install_test.go（`TestAssetsAreNonEmpty`） | 每个技能必须有 SKILL.md | 循环只对已存在的 SKILL.md 查非空，不检查是否每个技能都有 | 整行删 |
| 19 | doctor_skills_test.go | 12 技能 | `core/internal/specrune/assets/skills/` 下 11 个目录 | 删「12 」 |
| 20 | fill_tracker_test.go | doc 写 `owner: ”`（右弯引号）与 `owner:` 一样是空位 | 夹具是 `owner: ''` 与 `project: ""`，没有弯引号 | 首行删「：`owner: ”` 与 `owner:` 一样」，次行删「是空位。」；后两句「为什么」保留 |
| 21 | legacycleanup_test.go | 文件头写「一份非上游文件」 | 当前文件里已没有任何含「一份」「非上游」的注释；夹具保留 `user-own.md` 与 `specrune-meta/SKILL.md` 两份 | 无需处置：清单所指注释在前几轮已不存在 |
| 22 | host_runtime_matrix_test.go | 写的 `piplatform` / `ocplatform` 目录已不存在 | 这些路径在表驱动用例的字符串字面量（`Evidence` 字段）里，不是注释；两个目录实测都不存在 | 不动，见「不是注释问题」 |

## 疑似代码缺陷

注释描述的是合理意图而代码没做到的，按用户决定删了注释、没动代码：

1. **ops.go `dependencyProblems`（#1）**。注释声称同一条边只报一次；代码不去重，同一任务的 `depends_on` 里重复列同一个依赖会报两条相同文本。不同父的 A、B 互相依赖会报 A→B 与 B→A 两条，那是有向的两条边，各报一次合理。判断：代码侧大体正确；要让「只报一次」成立就得加去重。规范 `task-decomposition.md` 也写着「父子两侧各看到一次，文本相同」，需同步处理。
2. **store.go `CreateTask`（#5）**。`else if len(dependsOn) > 0 { WriteTaskJSON(...) }` 是幂等的重复写盘，第一次写入已带 `depends_on`。判断：代码侧多余，该分支可删。
3. **initbootstrap_test.go（#6）**。测试名和动机是「PRD 表格指向的文件真实存在」，实际只断言磁盘文件都列进了 PRD，且 PRD 缺该层标题时整层跳过。判断：注释侧的意图合理，应补 PRD→磁盘方向的断言。
4. **lifecycle_test.go 剪枝用例（#7）**。应断言「被剪键的集合等于 `got.Pruned`」；现在只断言数量为 3 且报告不含模板键，漏掉「一条被剪键没进报告、报告里多一条错误键」的情形。判断：注释侧对。
5. **lifecycle_test.go `buildEntriesForTest`（#8）**。它和 CLI 层 `buildAblationEntries` 都没有擦除项分支，与「平台擦除已随安装层下线」一致。判断：注释是残留，代码侧对。
6. **lifecycle_test.go `TestPreserveExistingConfigSections`（#10）**。意图是防模板的注释示例被重复追加，断言数的却是 `session_commit_message`；`# packages:` 若被追加一遍，用例照样绿。判断：注释侧对，断言应改数注释示例（磁盘段里有一行含 "packages" 的注释，要精确匹配 `# packages:`）。
7. **assets_install_test.go `TestAssetsAreNonEmpty`（#18）**。意图是每个技能都有 SKILL.md，代码只查已有文件非空，少了 SKILL.md 的技能抓不住。判断：注释侧对，应按技能名补「每个技能都有一份 `Rel == "SKILL.md"`」的断言。

## 不是注释问题

- **host_runtime_matrix_test.go（#22）**：`Evidence` 字符串里的 `internal/specrune/piplatform/…`、`internal/specrune/ocplatform/…` 指向已不存在的目录（`Test-Path` 均为 False）。是测试数据陈旧，不是注释。
- **initbootstrap_test.go（#6）**：`t.Fatalf("PRD 指向的规范目录不存在: %v", err)` 是错误消息字符串，方向同样反了（查的是磁盘目录），按规则不动。
- **specfix_test.go（#15）**：数量失真的根因是注释手抄了会变的数字。规范已有「引用别处代码写符号名、不写行号」的约定，没有对应的「别写会变的数量」条款，供参考。

## 被规范 / 文档引用

- **ops.go**：`// 同一条边会被父子两侧各看到一次：两个任务都带着依赖时，只报一次。`
  删后 prove 的 P4 命中 `.specrune/spec/task-decomposition.md`：「…指向的任务**不是同一父的兄弟** → problem（父子两侧各看到一次，文本相同）」。按规则原样还原。这条注释与代码对不上（见疑似代码缺陷 1），规范那一句说的是同一件不存在的行为，需主会话同步处理规范那一句。

## 拿不准

- **#9 `// buildEntriesForTest 复用 CLI 层的建条目逻辑的等价实现。`** 我保留了。读法一：「复用」指直接用 cli 包的函数，为假；读法二：「复用…的等价实现」即采用与 CLI 层等价的实现，为真。按读法二保留。若裁定按读法一，整行删即可，下一行已说明「不能直接用 cli 包的私有函数，所以重新实现一遍」，不丢信息。
- **#16 `allTemplates` 的 doc** 删掉主语后以「遍历它…」开头，「它」只能指函数名或 `WorkflowTemplates()`。保留它是为了留住「为什么遍历全部模板」的理由，读起来略有悬空；嫌不通顺可把两行 doc 一起删。
- **ablationstore_test.go 的 `TestExpectedFileFingerprintMatchesFileOnDisk`（清单未点名）**：doc 写「锁死 lifecycle_test 依赖的契约」「lifecycle_test.go 的 buildEntriesForTest 用 ExpectedFileFingerprint 推出期望指纹」。全仓 `ExpectedFileFingerprint` 只出现在 `ablationstore.go`（定义）和这个测试里，`lifecycle_test.go` 不用它，与 #8 是同一批残留。我按「同文件、同类假陈述」删了首行述语和整个第二段（连同分隔的空注释行），只留函数名。超出清单点名范围，请评审确认。

## 自检结果

- gofmt：`gofmt -l` 对分支相对 master 有改动的 29 个 .go 文件无输出（退出码 0）；本轮 15 个文件逐个核对，均无输出。
- node --check：本轮无 JS / MJS / TS 改动，不适用。
- `go vet ./internal/specrune/`：退出码 0。
- 聚焦测试：`go test ./internal/specrune/ -count=1 -run 'TestBootstrapPRDMatchesScaffoldedSpecFiles|TestPreserveExistingConfigSections|TestMergeConfigForForceAddsMissingTemplateKeys|TestPidAliveTreatsStillActiveExitCodeAsDead|TestRollbackRestoresMidAblationState|TestExpectedFileFingerprintMatchesFileOnDisk|TestAssetsAreNonEmpty|TestDoctorInstalledSkillsAuthorityIsClean|TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap'` → `ok specrune/internal/specrune 1.255s`。
- prove 最后一行：`通过（3.9s）→ deletions.log`（范围 17 个文件；已改动 16 个；整行删除 75 行；P4 片段命中 0；只变数字的注释行 2（重锚）——其中 1 处是本轮的 `:948-950`，另 1 处来自分支早先的提交）。
- 未跑全量测试；未 commit / push。
