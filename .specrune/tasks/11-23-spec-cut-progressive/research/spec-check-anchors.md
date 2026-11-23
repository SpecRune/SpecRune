---
status: VERIFIED
sources:
  - path: core/internal/cli/context.go
    lines: 433-530, 748-766
  - path: core/internal/specrune/speccheck.go
    lines: 38-421, 423-545, 578-697, 752-944, 946-1084
  - path: core/internal/specrune/spec.go
    lines: 92-124, 395-432
  - path: core/internal/specrune/packages.go
    lines: 246-271
  - path: core/internal/specrune/paths.go
    lines: 195-203
  - path: core/internal/specrune/specassert.go
    lines: 46-68, 121-175, 240-301
  - path: core/internal/specrune/speccheck_test.go
    lines: 13-70, 111-400, 429-960, 967-1336, 1503-1815, 1990-2084
  - path: core/internal/specrune/speccheck_gate_test.go
    lines: 1-140, 187-236, 496-551, 644-666
  - path: core/internal/cli/spec_check_test.go
    lines: 1-300
revision: 3d1df20
---

# `specrune specs --check` 引用校验：判据、输入文本与覆盖面

## 结论

1. 入口链：`specrune specs --check` → `cmdSpecs`（`core/internal/cli/context.go:749`，`--check` 分支 `:759-761`）→ `App.specsCheck`（`core/internal/cli/context.go:435`）→ `specrune.CheckSpecRefs`（`core/internal/specrune/speccheck.go:237`）。退出码只由「非 `IsExampleRef`」的问题决定（`core/internal/cli/context.go:444-471`；`core/internal/specrune/speccheck.go:104-106`）。
2. 校验的对象是**磁盘上的原始 markdown**：`ListSpecs` 用 `filepath.WalkDir` 遍历 `.specrune/spec/` 下全部 `.md`（`core/internal/specrune/packages.go:246-271`），`LoadSpecFile` 直接 `os.ReadFile(absPath)`（`core/internal/specrune/spec.go:92`）。**不经过**注入 / compile / 预算裁剪。
3. 输入只做一处删减：YAML frontmatter 被 `ParseFrontmatter` 切掉，后续检查只看 `sf.Content`=正文（`core/internal/specrune/spec.go:99-115`）。
4. 唯一「跳过区段」的机制是围栏代码块：`fencedLines` + `fenceState`（`core/internal/specrune/speccheck.go:775-826`）。围栏行与围栏内行整行跳过（不做 token、链接、`req:`、断言锚点检查）。没有按标题、表格、HTML 注释跳过的逻辑。
5. 另有一处**按文件形态**的豁免（不是按区段）：`spec/` 根目录下的散文文件（`spec/<file>.md`，`isRootProse` `core/internal/specrune/speccheck.go:428-436`）不做反引号 token 的 path-ref 检查（`:282,287`），markdown 链接与 `req:` 仍全查。
6. 共 11 类判据：7 类真错误（index-ref、path-ref、anchor-ref 两种、assertion、index-orphan、anchor-duplicate），3 类警告级（path-example、retired-budget、line-anchor），见下表。`IsExampleRef` 把后 3 类从退出码里摘出去（`core/internal/specrune/speccheck.go:104-106`）。
7. 不存在「`file.go:12` 行号越界」校验：`checkLineAnchors` 只报「这里用了行号」这一事实（警告级，`core/internal/specrune/speccheck.go:858-886`），从不判断行号是否在文件行数内（全仓 grep `越界` 无相关实现）。`pathExampleReason` 的判据④也只是「基路径可解析」即放过（`:977-983`）。
8. 题目提到的 `reqMarkerRe`（`:148`）在产品扫描面上**已不再使用**：真正的扫描正则是有可选锚点段的 `reqAnyRe`（`:152`），`reqMarkerRe` 只在测试与模板测试里出现（`core/internal/specrune/speccheck_test.go:1933`、`core/internal/specrune/spectemplates_test.go:506`）。
9. 覆盖面缺口：`specs --check` 只扫 `.specrune/spec/**/*.md`，仓库根的 README/docs、`.specrune/tasks/*/prd.md` 等不在产品校验面内（另有闸门测试 `TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles` `core/internal/specrune/speccheck_gate_test.go:644` 单独兜底）。`--package` 对 `--check` 无效（`core/internal/cli/context.go:759-765`，pkg 在 `--check` 分支之后才解析）。
10. 无预算 / 优先级参与：`ListSpecs` 的 `cfg` 参数在函数体内未被使用（`core/internal/specrune/packages.go:247-271`），`priority` 只被读进结构体字段（`core/internal/specrune/spec.go:108-110`）；预算裁剪只发生在另一条路径 `CompileContext`（`core/internal/specrune/context.go:251` 起，`maxTotal` 于 `:281-284`）。

## 校验判据

| 判据 | 实现位置 | 触发文案 / 错误码 | 严重级别 |
|---|---|---|---|
| index-ref：index 清单表链接断链 | `speccheck.go:258-271`；表行解析 `parseIndexRefs` `spec.go:399-414` / `parseIndexList` `:421-434` | `index 指向的文件不存在` | 真错误（退出码 1） |
| path-ref：非散文文件反引号 token / 行内链接目标解析不出 | `speccheck.go:287-310`；token 抽取 `pathTokensInLine:890-908`、形态判据 `pathLikeToken:911-944` | `引用的路径不存在` | 真错误 |
| path-ref：markdown 链接目标不存在（含散文） | `speccheck.go:327-363`（`proseLinkRe:160`，跳过规则 `proseLinkSkippable:445-465`） | `markdown 链接目标不存在`（带 `Prose:true`） | 真错误 |
| path-example：无法解析但结构上不该解析 | `speccheck.go:946-1000`（`pathExampleReason`）、`:1004-1029`（`runtimeArtifactReason`） | `文档示例：含 <> 占位标记` / `文档示例：机器本地路径` / `文档示例：Go 包路径` / `行号锚点：基路径可解析` / `运行期产物：路径在 gitignore 内（…）且当前不存在` | 警告级（只报计数，`--verbose` 逐条） |
| anchor-ref：`req:<file>#<slug>` 锚点不存在 | `speccheck.go:364-392`（`reqAnyRe:152`），解析 `anchorTargetExists:467-488` + `fileHasAnchor:521-543` | `req: 标记指向的锚点不存在` | 真错误 |
| anchor-ref：裸 `req:<file>`（无 `#`）文件不存在 | `speccheck.go:370-384`，解析 `specFileExists:510-518` + `specRefCandidates:490-508` | `req: 标记指向的规范文件不存在` | 真错误 |
| index-orphan：本层 index 未收录的本层 `.md` | `speccheck.go:578-620` | `规范文件未被本层 index.md 的文件清单收录` | 真错误 |
| anchor-duplicate：同文件重复 `{#slug}` | `speccheck.go:628-663`（`headingAnchorRe:177`） | `锚点重复声明：本文件第 N 行已声明过同一个 slug` | 真错误 |
| assertion：`assert` 围栏对代码事实的判定 | `specassert.go:46-68`（`collectAssertions`）、`:121-175`（`parseAssertFences`）、`:240-301`（`evaluateAssertion`），由 `speccheck.go:406-409` 调用 | `断言判假：…实得 N，断言 M` / `断言的目标文件不存在或不是普通文件` / `未知围栏标签：断言围栏必须精确写成 `+"```assert`"+`…` / `` `+"```assert`"+` 围栏未闭合`` / 断言行语法错误（`parseAssertionLine`） | 真错误 |
| retired-budget：退役块行数占比 > 10% | `speccheck.go:665-697`（`retiredBudgetPercent:92`，块识别 `retiredBlockLines:700-722`、`isRetiredBlock:735-758`） | `退役块占 N%（a/b 行，c 个块）超过 10%：历史沉积该清了` | 警告级 |
| line-anchor：反引号里的裸 `file:行号` | `speccheck.go:858-886`（`bareLineAnchorRe:182`，`isLineAnchorPath:195-200`） | `裸行号引用：行号不是稳定的定位手段…请改为「文件 + 符号」…has-symbol` | 警告级 |

补充口径：

- 三个检查面（token / 链接 / `req:`）共用同一个 `fencedLines` 状态机（`speccheck.go:283-286`），断言解析另走自己的行扫描 `parseAssertFences`（`specassert.go:121`），同样只认围栏。
- 去重：index 表已报过的断链在正文扫描中不再重复报（`speccheck.go:289-292`、`:344-347`）。
- markdown 链接先剥 `?query` 再剥 `#fragment`，剥空才跳过（`speccheck.go:333-340`）；`req:` 前缀、外链、`mailto:`、绝对路径、纯锚点、`<>` 占位均跳过（`proseLinkSkippable:445-465`）。
- 子目录文件只检查含 `..` 的链接，不含 `..` 的目标由 token 检查覆盖（`speccheck.go:341-343`）。

## 输入来源与区段跳过

**输入来源（读的是磁盘原文，不是注入产物）**

- `CheckSpecRefs` 第一步 `ListSpecs(repoRoot, cfg, "")`（`speccheck.go:242`）。
- `ListSpecs` 的遍历根是 `SpecDir(repoRoot, "")` = `.specrune/spec`（`packages.go:249`；`paths.go:195-203`），`filepath.WalkDir` 逐个收 `.md`（`packages.go:254-263`）。
- `LoadSpecFile` 用 `os.ReadFile` 直接读盘（`spec.go:92`），`sf.Content` 来自文件字节（`spec.go:96,115`）；仅在 `ParseFrontmatter` 命中时把正文切到 `rest`（`spec.go:99-114`）。
- 全链路没有读取注入哨兵、compile 的 `CompileResult` 或任何缓存文件：`CheckSpecRefs` 只额外构造 gitignore 判定器（`speccheck.go:246`），断言求值再读被断言的代码文件（`specassert.go:246-252`）。

**区段跳过（只有围栏 + frontmatter）**

- `fencedLines(sf.Content, …)`（`speccheck.go:286`）实现：围栏标记行整行跳过，围栏内部行整行跳过，只回调围栏外行（`speccheck.go:814-826`）。
- 围栏判定：``` / ~~~，前导缩进 ≤ 3 空格，开栏可带信息串，关闭必须同字符且不短于开栏、其后仅空白（`speccheck.go:782-812`）。
- 已知缺口（代码内明示）：缩进 4 空格起的缩进代码块不在跳过范围，会被当正文（`speccheck.go:769-771`）。
- frontmatter 被剥离，不参与任何检查（`spec.go:99-115`）。
- 散文豁免（`isRootProse`，`speccheck.go:428-436`）：`spec/` 根下无更深 `/` 的 `.md` 不做反引号 token 的 path-ref 检查（`speccheck.go:282,287`）；markdown 链接与 `req:` 不受该豁免影响（`speccheck.go:312-363`、`:364`）。
- **未找到**按标题、按表格、按 HTML 注释、按「附录」等区段跳过的逻辑；`specDensity` 虽然有「表格行不算正文」的口径（`spec.go:136-165`），但那只用于 `specs` 列表的厚度提示，不参与 `--check`。

## 附录章节是否被覆盖

覆盖。依据：

- 检查回调作用于 `sf.Content` 的**每一行围栏外文本**（`speccheck.go:286`），行号由 `fencedLines` 的 `i+1` 给出（`speccheck.go:824`），与章节位置无关；`speccheck.go:286` 的 `fencedLines` 内部没有任何标题判断（`:815-826`）。
- 唯一能「漏掉」附录的情况是附录整段落在未闭合/合法的代码围栏里，或附录内容属于散文文件里的反引号 token（继承散文豁免）。
- 测试侧旁证：向 `spec/architecture.md` **文件末尾追加**内容后，坏链接按精确行号（第 6 行）被报出（`core/internal/specrune/speccheck_test.go:117-153`，追加 `:125-132`），说明「追加到文件尾部的新区段」在同一扫描面内。
- `## 附录` / `## Appendix` 字样的显式测试：**未找到**（`speccheck_test.go`、`speccheck_gate_test.go` 内无该用例）。结论由实现面（`:286`、`:815-826`）给出，不是由专门测试锁定。

## 测试锁定点

| 测试 | 位置 | 锁定的行为 |
|---|---|---|
| `TestCheckSpecRefsFindsDangling` | `speccheck_test.go:70-110` | 三类真实悬空（index/path/anchor）的命中与不误报 |
| `TestProseMarkdownLinkChecked` | `speccheck_test.go:117-173` | 散文只豁免反引号 token，markdown 链接照查；**文件末尾追加内容被扫描且行号准确**（`:130,151`） |
| `TestProseLinkSkipsCodeFencesAndInlineCode` | `speccheck_test.go:178-212` | 围栏与行内反引号里的链接不报，围栏外照报 |
| `TestProseLinkStripsFragment` | `speccheck_test.go:213-237` | 先剥 `#fragment` 再判存在性 |
| `TestProseLinkDedupesIndexRef` | `speccheck_test.go:238-263` | index-ref 与正文链接不双报 |
| `TestSubdirProseDottedLinkChecked` | `speccheck_test.go:264-300` | 子目录文件只查含 `..` 的链接 |
| `TestTaskArtifactsResolveWithNoActiveTask` | `speccheck_test.go:301-320` | 任务工件按「任意任务存在」解析（含归档） |
| `TestBareFilenamesAreChecked` / `TestBareDomainStillFiltered` | `speccheck_test.go:321-380` | 裸文件名进检查、裸域名被过滤 |
| `TestIndexRefDedupesBodyScan` | `speccheck_test.go:381-399` | 正文扫描跳过已报过的 index 断链 |
| `TestPathExampleRuleIsNarrow` | `speccheck_test.go:429-486` | 五条示例判据不吞真错误 |
| `TestCheckSpecRefsSeparatesExamplesFromRealErrors` | `speccheck_test.go:487-552` | `IsExampleRef` 分桶与退出码判据同源 |
| `TestRuntimeArtifactRefIsExample` … `TestGitIgnoreRuleIsReadNotHardcoded` | `speccheck_test.go:553-766` | 运行期产物豁免的五条窄判据 |
| `TestBackendLayerAnchorResolves` | `speccheck_test.go:767-811` | 带层前缀 `req:backend/<file>#<slug>` 的回退解析 |
| `TestDuplicateAnchorsReported` | `speccheck_test.go:812-856` | 重复 `{#slug}` 报真错误 |
| `TestLineAnchorDetection` | `speccheck_test.go:857-898` | 裸行号只在反引号、围栏内不算、警告级 |
| `TestRetiredBudgetDetection` / `TestRetiredBudgetSilentBelowThreshold` | `speccheck_test.go:905-960` | 退役块预算阈值与警告级性质 |
| `TestParallelAnchorsOnHeading` | `speccheck_test.go:967-993` | 一行多锚点可解析、散文提及不算 |
| `TestCheckSpecRefsDoesNotScanGoComments` / `TestGoCommentScanningCoversBlockAndTrailing` | `speccheck_test.go:994-1057` | 产品扫描面只含 markdown，不含 Go 注释里的 `req:` |
| `TestIndexOrphanDetection` / `…CleanWhenListed` / `…SkippedWithoutList` | `speccheck_test.go:1058-1127` | 孤儿判定与「无清单不判」 |
| `TestParseIndexRefsRecognizesFileInventory` … `TestIndexOrphanReachabilityAcrossTables` | `speccheck_test.go:1128-1368` | 表结构判据、标题词无关、多表并集 |
| `TestParseIndexRefsSkipsFencedTable` | `speccheck_test.go:1215-1224` | 围栏内伪表格不参与清单解析 |
| `TestSupersedesLineAnchorIsChecked` / `TestColonTokenIsNotPathUnlessLineAnchor` / `TestLineAnchorLanguageAgnostic` / `TestLineAnchorPortTokensNotReported` | `speccheck_test.go:1503-1635` | 行号锚点与端口号/冒号 token 的区分 |
| `TestFenceContentCloseFormDoesNotClose` … `TestFileHasAnchorSharesFenceState` | `speccheck_test.go:1636-1815` | 共享围栏状态机的全部边界（含 `~~~`、短标记、缩进围栏、围栏内 `req:`、围栏内伪标题） |
| `TestProseLinkSkipsNonRepoTargets` / `TestProseLinkAngleBracketTarget` / `TestSubdirIndexDottedLinkChecked` / `TestProseLinkFallsBackToBaseChain` | `speccheck_test.go:1816-1989` | 链接跳过形态与基准链回退 |
| `TestCheckIndexOrphansEmptyShell` | `speccheck_test.go:1990-2041` | 空表壳仍判孤儿（自愈入口不死） |
| `TestBareReqMarkerMustResolve` | `speccheck_test.go:2042-2084` | 裸 `req:<file>` 必须解析；占位写法与 `..` 被拒 |
| `TestSpecCheckGateIsGreen` | `speccheck_gate_test.go:53-121` | 真实仓库树跑 `CheckSpecRefs` 并只认真错误 |
| `TestSpecCheckGateExcludesHistoryTrees` | `speccheck_gate_test.go:496-551` | `tasks/ sessions/ .state/ .git` 排除 |
| `TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles` | `speccheck_gate_test.go:644-666` | 仓库根文档引用活规格文件（测试侧兜底，不是 `--check`） |
| `TestSpecsCheckReportsDanglingWithExitOne` / `TestSpecsCheck…SameExitCodeInBothModes` / `TestSpecsCheckExamplesStayVisibleViaVerbose` / `TestSpecsCheckDefaultOutputIsCompact` | `core/internal/cli/spec_check_test.go:19,97,173,260` | CLI 退出码、JSON/文本同判据、示例只在 `--verbose` 列出 |

## 失败模式（「文件未被注入 → 因此不被校验」是否存在）

不存在注入依赖，但存在若干**静默不校验**的路径，均在代码里可定位：

1. `filepath.WalkDir` 的遍历错误被吞掉：`if err != nil { return nil }`（`packages.go:254-257`），不可读目录会被静默跳过。
2. 文件读取失败返回零内容：`LoadSpecFile` 里 `os.ReadFile` 出错直接 `return sf`（`spec.go:92-95`），该文件以空正文进入检查，等于不校验且不报错。
3. 只收 `.md`：`packages.go:261-263`。非 markdown 的规格载体不在扫描面。
4. 只从 `.specrune/spec` 起走：`packages.go:249`。`.specrune/tasks/**`、`.specrune/sessions/**` 等即使含 `req:`/路径引用也不被产品校验（`isGateExcluded` `speccheck.go:38-56` 另作显式排除，`spec/` 遍历下本就不可达，见 `:251-255`）。
5. `--package` 与 `--check` 同用时被忽略：`cmdSpecs` 在解析 `pkg` 之前就分流到 `specsCheck`（`context.go:759-765`），`CheckSpecRefs` 也固定传 `pkg=""`（`speccheck.go:242`）。
6. 预算 / priority / always 不参与筛选：`ListSpecs` 未使用 `cfg`（`packages.go:247-271`），`Priority` 仅解析入字段（`spec.go:108-110`）；预算裁剪只属于 `CompileContext`（`context.go:251-284,358,402`）。因此不存在「未进注入 → 未被校验」的链路；反向也不存在「进了注入才被校验」。
