# Review ledger

> 归档说明（2026-12-06）：`proof/…` 指的删除日志、评审 findings 与登记簿随任务过程产生，按用户裁定不入库；下文这些路径是过程记录，不是可打开的文件。

评审对象是删除日志（`proof/review/deletions-{A,B,C}.log`，按包分三份），不是 diff 本身：判据只有一条——被删的句子里有没有哪一条满足「删掉它，读者会做错改动」。三个评审子代理各读一份，发现写在 `proof/review/findings-{A,B,C}.md`；回修之后的第 2 轮只审回修提交，发现写在 `proof/review/findings-R2.md`。

Round 1 的口径：blocker 0 / major 2 / minor 6。两条 major 都出在行号重锚上——按偏移平移的数字里，有一批在 master 上就已经指错，平移只是把错地址跟着挪。

## Findings

### F1 · major · core/internal/specrune/injection_host_contract_test.go:189
Evidence: 重锚把 `plugin.ts:538` 改成 `plugin.ts:536`，而 `plugins/opencode/src/plugin.ts:536` 是一句 debug 模板串；注释声称的 `${cond ? \`…\` : ""}` 形状在 `injectContext` 里（HEAD `plugin.ts:915`）。master 上的 538 本来就指错，重锚后的 536 仍是一句假话。
- Fix (Round 1 后): `43b47a1d`，改成 `plugin.ts:915`，只动数字；`codecites-audit.mjs 30` 复核被引行内容相符。
- verified: Round 2 报告 §27 处逐条核对 #30——HEAD `plugin.ts:915` 是全文件唯一一处 `${cond ? \`…\` : ""}` 形状，resolved（head `0f6961e8`）。

### F2 · major · core/internal/cli/session.go:33
Evidence: 重锚写成 `task.go:44,49`——45 挪了、49 没挪，同一行两个指针自相矛盾；而且两个数在 master 上就已指错（44 是 `case "create":`，48 是 `case "current":`），收别名的分支是 `case "list", "ls":` / `case "show", "get":`。评审 A、B 都建议：其余指针别只按偏移改，逐条核「指向的那一行真的含被引内容」。
- Fix (Round 1 后): `43b47a1d`。写了 `proof/codecites-audit.mjs`（指针 + 被引行并排打出）把 35 处逐条核了一遍：27 处在 master 上就已指错（被引代码搬过家，或偏了一两行），全部按内容改正，只动数字——`cli.go` 的分发 switch、`boolFlag`、`ui()` / `uiErr()`、`silentExit` 判定，`task.go` 的别名分支 / `cmdTask` 剥子命令 / `flags.bools["note"]`，`session.go` / `misc.go` 的别名，`active.go` 的 `contextKey` 守卫，`lifecycle.go` 的提前返回 / `CreateBackup` / `devBuild` / 版本戳，`updater.go` 的 `-` 截断，`config.go` 的常量，`help_test.go` 的 ponytail。其余 8 处不动：6 处是计数不是行号（「task.go：16 处」一类，基线正则误收），1 处是 2026-10-05 当时的历史行号（`help_test.go:59` 的 `cli.go:221-224`），1 处所引段落仍在原处（`parity_test.go:163` 的 `help_test.go:59-62`）。映射表在 `proof/codecites-fix.mjs`。
- verified: `prove.mjs` 通过；`go vet ./internal/cli/ ./internal/specrune/` 通过；Round 2 把 27 处逐条打开 HEAD 被引行核对，全部相符（它的两处 nit 见 F10）。resolved（head `0f6961e8`）。

### F3 · minor · core/internal/specrune/archive_branch_wording_test.go（master :145）
Evidence（评审 A）: 删掉的「口径与归档同源：说事实，给下一步，不评判动机。」里，「不评判动机」在开工侧已没有任何断言或文字承载。
- Fix (Round 1 后): **不还原**。评审看漏了同一测试 HEAD :146-150 的禁用词循环（`for _, banned := range []string{"修好其中出错的那个字段", "从未以 PR 形式落地", "仅当"}`），它就是「不评判动机」的承载；「说事实、给下一步」在文件头 :136 与 :141 的 want 清单里。三个分句都有归宿，这行是复述。
- verified: Round 2 独立核对站得住——文件头 :11-12「不替用户判断」、归档侧 :119、禁用词循环 :146-150 三处承载（我原先写的「文件头第 136 行」其实是测试 doc 行，两处都在）。不还原，resolved。

### F4 · minor · core/internal/specrune/io_test.go:35
Evidence（评审 A）: 留下的半句「旧实现会 os.Remove 掉它再重试成功。」没有主语；删掉的「既有目标（目录）必须原样还在——」才是被断言的契约。
- Fix (Round 1 后): `7811e0b7`，整行还原为 master 原文。
- verified: Round 2「五处还原」表——与 master:35 逐字相同、位置相同；`git diff master` 里不再出现。resolved（head `7811e0b7`）。

### F5 · minor · core/internal/cli/lifecycle.go（master :464）
Evidence（评审 B）: 「与上游一致」是迁移三选一这条交互唯一的上游对齐说明，master 全文件只此一处提上游，`parity_test.go` / `upstream_gaps_test.go` 都不覆盖迁移项；删掉后读者可以放心改选项集而不自知。
- Fix (Round 1 后): `7811e0b7`，整行还原。
- verified: Round 2 同表——与 master:464 逐字相同。resolved（head `7811e0b7`）。

### F6 · minor · core/internal/cli/autoupdate.go（master :586-588）
Evidence（评审 B）: `acquireAutoUpdateLock` 的摘要句是「超过 30 分钟的锁 = 崩溃残留、接管一次」唯一能查到的地方——`autoUpdateLockTTL` 与 `autoUpdateLockExpired` 自己都没有注释；留下的段落只讲接管的竞态。
- Fix (Round 1 后): `7811e0b7`，两行摘要连同其后的空 `//` 分隔行原样还原（评审建议改挂到常量上，那是改写，不在本任务「只删不改」的范围里）。
- verified: Round 2 同表——两句加分隔行与 master:586-588 逐字相同。resolved（head `7811e0b7`）。

### F7 · minor · plugins/dsh/locate.js:1
Evidence（评审 C）: 文件头少了主题句「CLI 二进制定位。」后首行成了半句，「同一契约」没有主语。
- Fix (Round 1 后): `e6105f21`，还原成 master 原文的首行。
- verified: Round 2 同表——与 master:1 逐字相同。resolved（head `e6105f21`）。

### F8 · minor · plugins/pi/src/install.mjs（master :310）
Evidence（评审 C）: `installedAt(root)` 这个名字读起来像「安装时间」，实际返回已落盘受管文件的相对路径数组；删掉的那句是唯一的纠偏。
- Fix (Round 1 后): `e6105f21`，整行还原。
- verified: Round 2 同表——与 master:310 逐字相同，紧跟 `function installedAt(root)`。resolved（head `e6105f21`）。

### F9 · minor · core/internal/cli/parity_test.go:163（两可）
Evidence（评审 R2）: `help_test.go:59-62` 按「所引段落仍在原处」没动，但这个括号在 master 上就括歪了——真正的「为何生产代码里至今没有这份清单」在 :63-65；同一提交把 `help_test.go:39-44` 收成 `41-43` 用的是「按被引内容」，这一处该用同一标准。评审顺带指出整句「只剩 session 组是 test 侧字面量」已过时：session 组现在用的也是生产清单 `sessionSubcommandNames()`（`help_test.go:71`）。
- Fix (Round 2 后): `0f6961e8`。括号所在的从句整句删掉（已过时的话不是解释是误导），「三个」一并删掉。这是全任务唯一一处「被删从句横跨两行、剩下的半句并回上一行」的删除，逐行配对（P1）与逐注释比对（P2）都表达不了，`proof/p1-allow.txt` 逐条登记了这一行，P2 改取首尾相接的整段旧注释来比；去掉登记簿会红、给这一行加一个字也会红，两个方向都试过。
- verified: `prove.mjs` 通过；resolved（head `0f6961e8`）。

### F10 · nit · 两处括号的精度（Round 2 的 nit，已采纳）
- `core/internal/cli/help_test.go:59` 的 `cli.go:221-224` 是 2026-10-05 的快照引用（修复提交 `0cf095eb` 的父版本），重锚时不该跟着偏移平移；评审回到那个版本核过，222-225 才是「会话：」下那四行。`0f6961e8` 改回 `222-225`，与 master 相同。
- `plugins/dsh/panel/test/source.test.mjs:286` 的 `（408/576）`：576 是解释行，判定在 577（`if !devBuild {`），与 408 对仗。`0f6961e8` 改成 `577`。

### 附带 · 只记录，不在本任务修
- `plugins/dsh/src/install.mjs:354`「形状不明的条目在这里丢掉」与代码不符：`normalizeStateFiles` 遇到任一不合格条目就整份返回 `null`（评审 C 的顺带发现）。连同各波 worker 报上来的「注释与代码对不上」，都记在 `implement.md` 的「顺带发现」里，行号指 master。
- 删除日志的工具毛病：只改数字的重锚行在 `deletions*.log` 里只有 `-` 没有 `+`，三个评审都先把它当成整行删除再自己排除。任务局部的工具，不修；下次复用 `prove.mjs` 时把重锚的 `+` 行也打出来。

## 三份评审都特别核对过、无开项的类别

`req:` / `ponytail:` / TODO / `//go:` 受保护行 0 条被删；「刻意不测 / 不覆盖」的说明、空 catch / 空分支的原因、jscompat 例外的理由 0 条被删；挂在导出 Go 符号上的 doc 首句 0 条被删（删「名字翻译」首句的全是未导出符号）；非注释代码行改动 0 条（日志里仅有的几行代码只是去掉了行尾注释，词法不变，被 P1 证明覆盖）；17 条含「不再」的旧注释逐条看过，没有一处是版本相关的事实。

## Round 3（追加范围：与代码对不上的注释）

对象是追加范围的全部删除（`213d201b` 之后的 W1–W7 提交，共 68 个文件 +149/−246），按 core / 插件与 npm 分两份读删除日志，报告 `proof/review/findings-R3-A.md`、`findings-R3-B.md`。口径：A 组 blocker 0 / major 2 / minor 9；B 组 blocker 0 / major 1 / minor 5 / nit 8。三处 major 都是「把真话当成与代码对不上删了」。

### R3-A · F1 · major · core/internal/ipc/methods.go:31
- Evidence：`SessionRecordParams` doc 里的「（兼容 add_session.py）」被删，理由是上游没有这个文件；评审拉了上游 mindfold-ai/Trellis 的 main 分支核实，`add_session.py` 在，选项与结构体逐项对得上。过时的半句是「是 session.record 的入参」的反向陈述，不是括号。
- Fix（第 3 轮后）：括号原样还原。

### R3-A · F2 · major · core/internal/specrune/workflow.go:248（master）
- Evidence：`platformMatches` doc 第二行「id 与标记里的标签不一致时靠 platformMarkerLabels 映射，否则过滤会静默返回空章节」被删。它是入参契约：`platformMatches` 拿到的是调用方 `ResolveEffectivePlatform` 解析后的标签，`platformMarkerLabels` 就在同文件 ：268。
- Fix（第 3 轮后）：两行原样还原。

### R3-A · F3 · minor（两可）· 「与 Rust data.rs 同步产出」
- Evidence：fork 默认分支已无 `.rs`，删得对；但 `.specrune/spec/core/disk-format.md:3,9-10,305` 与 `.specrune/spec/scope.md:80` 还在写「Go 写盘 / fork Rust 直读」。
- Fix：不动（规范清理不在本任务范围），列入「附带」交用户。

### R3-A · F4 · minor · core/internal/cli/tracker_pr.go（master :622-623）
- Evidence：删掉 `// commentListLimit` 标签后，使用点的两行「台账语义：最新的几轮最该看 / 并在开头报出被省略的较早条数。」首行失去主语，「并」字悬空；规则本身在常量 doc :595-597（被 `.specrune/spec/external-tracker.md` 引用）。
- Fix（第 3 轮后）：两行都删；P4 对「被省略的较早条数」放行（`proof/quoted-allow.txt`），因为被引的是常量 doc 那句，它还在。

### R3-A · F5 · minor · core/internal/specrune/workflow_consistency_test.go（master :25-26）
- Evidence：`allTemplates` 之上的「遍历它而不是硬编码 native —— 加模板时 / 断言自动覆盖。」在上一轮删掉它所指的那行后，「它」没有先行词。
- Fix（第 3 轮后）：两行都删。

### R3-A · F6 · minor · core/internal/specrune/fill_tracker_test.go（master :121）
- Evidence：测试名裸行 `// TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap` 后面紧接的就是同名函数，纯复述。
- Fix（第 3 轮后）：删。

### R3-A · F7 · minor · 采纳，无动作
- `specfix_test.go` 的「22 / 7 条」实际 29 / 10：评审确认删除成立。

### R3-A · F8 · minor（两可）· core/internal/specrune/speccheck_gate_test.go（master :594）
- Evidence：「不引入 json 包依赖。」对该文件字面为真（它自己手写解析）。
- Fix（第 3 轮后）：还原。

### R3-A · F9 · minor · core/internal/specrune/ablationstore_test.go（master :371）
- Evidence：「（Run 覆盖 Start+Wait）」是真的标准库事实，解释了为什么这里不能换成 `Run`。
- Fix（第 3 轮后）：还原。

### R3-A · F10 · minor · core/internal/cli/json_style_test.go（master :51）
- Evidence：「免得「33」这个数被悄悄改小」——表里现在是 44 个 gate + 6 个 read，「33」是旧数。
- Fix（第 3 轮后）：删「「33」」，其余保留。

### R3-A · F11 · minor · 采纳，无动作
- 删除成立（见报告）。

### R3-B · F1 · major · plugins/dsh/locate.js:4-17（master）
- Evidence：文件头的「顺序」表把「状态里的 cliPath」排在 PATH 之前，还写「运行时不再重复探测」；`locateSpecruneBinary` 的实际顺序是 SPECRUNE_BIN_APP → SPECRUNE_BIN → PATH → 状态 → 同目录 bin → npm 平台包 → `$DSH_HOME` → 裸名（d9463daa，`.specrune/spec/npm/npm-distribution.md`）。
- Fix（第 3 轮后）：顺序表整段删；其中三条为真的「这一档为什么还在」说明（同目录 bin 迁移期保留、npm 平台包迁移期兜底、`$DSH_HOME` 是更早的 init 留下的）用 `proof/move-comment.mjs` 原样搬到各自函数 / 代码段之前（`proof/moves.jsonl` 三条登记）；为假的「状态里的 cliPath」一档与「PATH 兜底」一句删。

### R3-B · F2 · minor · plugins/dsh/panel/lib/index.js:175-176（master）
- Evidence：「与上面的 init 表刻意分开——」指代表已删；「不再按勾选装宿主」是历史词。
- Fix（第 3 轮后）：两个半句删，为真的「init 只建核心。」留。

### R3-B · F3 · minor · plugins/dsh/panel/lib/index.js:178-179（master）
- Evidence：`HOSTS` 表里没有 dsh，也没有 `manageable=false` 的成员，两条规则零实例，读者会去找不存在的条目。
- Fix（第 3 轮后）：两行删。

### R3-B · F4 · minor · plugins/dsh/panel/lib/index.js:983（master）
- Evidence：「两条豁免」实际是 `REPO_FREE_ROUTES` 里 15+ 条路由、四类理由。
- Fix（第 3 轮后）：只删「两条豁免：」，剩下的半句仍独占一行。

### R3-B · F5 · minor（两可）· plugins/opencode/src/plugin.ts:169-171
- Evidence：搬过来的 `req:cli-contract#env-contract-table` 两行接在顺序链后面，读起来像尾巴；内容为真，且是这个文件唯一一处该 req 标记。
- Fix：不动。

### R3-B · F6 · minor · `proof/fix/W5-report.md` 两处表述
- Evidence：报告把 client.js 那块 JSDoc 的删除理由写成 `taskRefByTitle` 不读行字段（实际读）；把 `deriveChildren` 白跑的命令写成 `git status --porcelain`（实际是 `git worktree list --porcelain`）。
- Fix（第 3 轮后）：报告两处改正。

### R3-B · nit（8 条）的处置
- 孤行「不能拿」并回下一行（登记 `proof/p1-allow.txt`）；install.mjs 搬移块补回 `//` 分隔与为真的尾句「解析结果可以作为参数传入，测试与 status 复用同一次解析。」（搬移登记新增 `extra`，守卫逐行验它是本文件被删注释的删减）；「唯一」类 5 处删（platforms.cjs 不是唯一的平台表，`launcher.js` 的 `TARGETS` 是另一张）；`WtTree` 三行折行、stage.mjs 折行、migration.test.mjs:98 残句——不动（不影响正确性）；`enableSkillCommands` 那三行的真实约束（「在擦除面之外，装进来卸不掉」）随「不照抄 Go 侧模板」的前提一起被删，代码里不再有记录——列入「附带」交用户。


- Round 1：red——major 2（F1、F2），已回修；minor 6，还原 5、不还原 1（F3）。
- Round 2（只审回修提交 `43b47a1d`、`7811e0b7`、`e6105f21`，报告 `proof/review/findings-R2.md`）：blocker 0 / major 0 / minor 1（F9，两可）；F1–F8 全部核对 resolved，F3 的不还原站得住。开项与两处 nit 已在 `0f6961e8` 关闭——**green**。
- 收口口径（第一轮范围）：两轮合计 blocker 0 / major 2 / minor 7，全部关闭；代码侧最后一次改动是 `0f6961e8`，最终门禁在它之上重跑（结果记在 `implement.md` 的「收尾」）。
- Round 3（追加范围，报告 `findings-R3-A.md`、`findings-R3-B.md`）：red——major 3（两处真话被当成对不上、一处文件头顺序表与代码相反），全部在 `f33b0467` 回修；minor 14 条里还原 4、删 7、两可不动 3；nit 采纳 3 类。
- Round 4（只审回修提交 `f33b0467` 与镜像同步 `06eaea8d`，报告 `findings-R4.md`）：blocker 0 / major 0 / minor 3 / nit 7，评审结论 green。四处还原逐字等于 master 且对照 HEAD 为真；59 行改动全是注释行；镜像两对 blob 相同。三条 minor 都是搬移的收尾与证明口径：搬来的三行带着已删列表的序号 ④⑤⑥ 与分号、`install.mjs` 补回的尾句丢了先行词、PRD / design / 守卫头注释对 JSDoc 的口径没跟上放宽。已在 `77607d21` 修（去序号与分号、补缩进、删重复句与尾句），口径三处统一成「`@` 行逐字保留，说明文字只删不加」。守卫证据按全量 `--base master`：404 个文件通过，232 个文件有改动，整行删除 955 行（搬移 36 行），P4 命中 1（已放行）——**green**。
