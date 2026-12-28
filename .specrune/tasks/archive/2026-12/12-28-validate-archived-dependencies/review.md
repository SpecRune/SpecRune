# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/ops.go:569–576

Evidence: 第一版按已解析的目录判断归档身份。独立复审用实际构建的 CLI 验证了以下情况，文本与 JSON 得到相同判定。

- 同父的三个活跃任务原先校验通过。把 archive 链接到 tasks 自身后，第一版误报前项不存在，基线仍通过。
- 在不区分大小写的卷上，把 archive 改写为 ARCHIVE 后，完整归档被误拒。若父任务仍活跃且前项已取消，改写后的引用反而通过。
- 归档月份或待验目录链接到活跃树，或待验目录链接到另一个归档任务时，校验可能借用链接目标的关系通过。

- R1 open: 违反验收第 2、3 项。校验时要同时核对用户给出的引用和实际目录，避免活跃树被误分类或通过别名借用其他任务的记录。
- Fix1 fixed: `core/internal/specrune/paths.go:300` 提取原有路径拼接。校验器在 `core/internal/specrune/ops.go:543–580` 核对原始引用的归档根、月份和任务目录，拒绝链接，并用目录身份核实大小写别名。活跃树不再受归档根反向链接影响。
  Proof: red first — 修复前 `TestDependencyProblemsArchivedChild/归档根大小写别名` 在 `core/internal/specrune/decompose_test.go:644` 误报完整依赖不存在，`大小写别名不能绕过取消` 在同文件第 647 行意外得到空问题列表。`TestDependencyProblemsArchiveLinks` 的四例也均断言失败。修复后均通过，180 次活跃任务 CLI 对照无差异。

### F2 · blocker · core/internal/specrune/decompose.go:281–295、core/internal/specrune/ops.go:556–557、619–627

Evidence: 校验归档后继时，第一版对活跃父任务和前项使用宽松解码，并丢弃部分错误的数组成员。以下情况在文本和 JSON 下均错误返回 0。

- 活跃父有两份互相冲突的 children，活跃前项先写取消再写完成，或先后指向不同父任务。同样的冲突记录移入归档后返回 1。
- 父清单同时包含布尔值和两个合法任务名，或待验项的依赖表同时包含布尔值和前项名。
- 待验项的 depends_on 重复出现，后一个空数组覆盖前一个未满足的依赖，绕过核验。

- R1 open: 违反验收第 2 项。核对归档依赖时拒绝含重复字段或无效列表成员的证据，保持普通活跃任务和 task next 的原行为。
- Fix1 fixed: `core/internal/specrune/decompose.go:282–318` 对归档依赖的所有证据使用相同的严格 JSON 读取规则。`core/internal/specrune/ops.go:591–636` 在依赖表读成空值时复核原记录，拒绝空白成员，归档关系存疑时列出双方名称。无依赖的任务无需建立归档索引。
  Proof: red first — 修复前 `TestDependencyProblemsArchivedChild/活跃父清单歧义`、`依赖表含非字符串` 均在 `core/internal/specrune/decompose_test.go:647` 得到空问题列表。`TestDependencyProblemsArchivedEmptyList/重复键不能覆盖依赖` 在修复前第 670 行、`空白成员` 在第 674 行均错误通过校验，当前断言位于 `core/internal/specrune/decompose_test.go:674`。修复后均通过，临时项目 83 组文本与 JSON 校验符合预期。

## Rounds

### Round 1 — 2026-12-28

Diff: 工作树相对 ba561956 的四个文件，差异摘要 8a9bd340
Reviewer: specrune-check
Candidate: red
New: F1, F2
Verified: none
Checks: 独立复审核对任务和四份规范，检查差异、格式、Go vet 及两包聚焦测试，并用临时项目复现两项问题。主会话以两个 CLI 对照 180 次活跃任务调用，其中 48 次受归档链接干扰。另 74 组归档用例中 8 组不符合预期。
Verdict: red

### Round 2 — 2026-12-28

Diff: 工作树相对 ba561956 的五个文件，差异摘要 daa8630f
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F1
Verified: F2
Checks: 独立复审核对任务、设计、四份规范和两项失败证据。差异检查、格式、两个包的 Go vet 和 42 项聚焦测试通过。使用当前构建复现 F1 的路径变体，未修改其他文件。

- R2 reopened: F1。绝对路径保留了末尾的斜杠或点，导致 `core/internal/specrune/ops.go:554–576` 对原始路径的归档层级判断有误。待验目录链接到活跃任务或另一个归档任务时，不带尾缀退出 1，附加 `/` 或 `/.` 后文本和 JSON 均误报通过。违反验收第 2 项。
- R2 verified: F2。复核 `core/internal/specrune/decompose_test.go:644–674` 和修复证据。重复键、非字符串、空白成员及后一个空数组覆盖依赖均被拒绝，活跃辅助记录和归档记录使用一致的判据。

Verdict: red

- Fix2 fixed: F1。在 `core/internal/specrune/ops.go:571` 仅对校验使用的原始候选路径做词法清理，去掉末尾分隔符和点后逐层用 Lstat 核对链接。公共 ResolveTaskRef 保持不变。
  Proof: red first — 修复前 `TestDependencyProblemsArchiveLinks` 的月份指向活跃树、待验项指向活跃任务及待验项指向另一归档三例，在 `core/internal/specrune/decompose_test.go:716` 对 `/`、`/.`、`///` 均错误得到空问题列表。修复后 9 个反例均拒绝，真实归档的相同尾缀均通过。83 组归档场景通过，180 次活跃任务 CLI 对照无差异。

### Round 3 — 2026-12-28

Diff: 工作树相对 ba561956 的五个文件，差异摘要 68709a9b
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F1
Verified: F2
Checks: 独立复审核对任务、设计、四份规范和修复证据。差异检查、格式、两包 Go vet、43 项聚焦测试及 115 个子测试均通过，无跳过。以当前构建对照跨月、旧状态、取消、链接尾缀与两种链接后接上级目录的绝对路径。

- R3 reopened: F1。Fix2 的 9 个尾缀反例和真实目录对照都通过。但 `core/internal/specrune/ops.go:569–581` 先清理路径，`core/internal/specrune/paths.go:322–328` 先跟随链接再处理上级目录。两处可能检查不同的任务，违反验收第 2 项。
  Evidence: 前项已取消，活跃子任务与归档子任务都依赖它。把归档任务下的 research 目录换成指向活跃子任务同名目录的链接后，直达归档退出 1，附加 `/research/..` 的绝对引用却退出 0。月份下链接后接 `../` 和同名任务也可复现。
- R3 verified: F2。复核重复字段、非字符串、空白成员、空数组覆盖等断言。无依赖或空表仍可通过。

Verdict: red

### 策略调整

最初只检查解析后的路径，无法区分原始链接与目标。接着只清理引用的尾缀，仍然默认清理前后指向同一目录。第三轮证明这个假设不成立。改为核对两个目录的真实身份，并在集成测试中保留原始路径写法。常规目录与指向别处的链接都要测试，不因修复增加新的公共路径规则。

- Fix3 fixed: F1。`core/internal/specrune/ops.go:477` 在读取清单和任务前核对目录。`core/internal/specrune/ops.go:569–583` 对整理后的引用和实际解析结果统一判定，任一侧属于归档时，必须由 os.SameFile 确认两者身份一致，并保留原有逐层链接检查。
  Proof: red first — 修复前 `TestDependencyProblemsArchiveIdentity` 在 `core/internal/specrune/decompose_test.go:758` 错误接受转向归档的活跃引用，在 `core/internal/specrune/decompose_test.go:769` 对任务下的 `jump/..` 和月份下的 `jump/../同名任务` 均错误得到空问题列表。修复后三例均拒绝，真实目录和项目别名经 `research/..` 返回原任务时均通过。两包聚焦测试通过。

### Round 4 — 2026-12-28

Diff: 工作树相对 ba561956 的五个文件，差异摘要 f4e6c31f
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2
Checks: 独立复审核对 PRD、设计与四份规范。差异检查、格式、两包 Go vet、44 项聚焦测试及 115 个子测试均通过，无跳过。分别使用临时目录别名和真实路径复验，结果一致。复审前后差异摘要相同。

- R4 verified: F1。Fix3 先红后绿的证据与 `core/internal/specrune/ops.go:477,569–583`、`core/internal/specrune/decompose_test.go:749–770` 一致。三个目录错配均被拒绝，普通目录和项目别名仍通过，已核对链接、大小写和活跃树。
- R4 verified: F2。复核 `core/internal/specrune/decompose.go:282–318`、`core/internal/specrune/ops.go:593–639` 与 `core/internal/specrune/decompose_test.go:572–578,644–674`。冲突字段、非字符串、空白成员和重复空数组覆盖都被拒绝，无依赖和空表仍能通过。

Promote: 归档引用与实际读取对象一致，核对同一父任务的完成依据 → .specrune/spec/task-decomposition.md#task-depends-on-contract
Verdict: green
