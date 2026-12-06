# findings-R4 —— 第 4 轮评审（只审回修提交 `f33b0467` 与镜像同步 `06eaea8d`）

评审会话是只读的，写不了文件；下面是它的回复原文，由主会话原样落盘（`del_mxbk6z96_3fez`）。

对象：`f33b0467`（父 `e8745b60`，单独 18 文件 +22/−37）、`06eaea8d`（2 文件 +2/−2），合计 20 文件 +24/−39。这 20 个文件在工作区无未提交改动，按 HEAD 审。
Candidate: green（blocker 0 / major 0 / minor 3 / nit 7）

## 逐项核对

| 项 | 结论 | 证据 |
|---|---|---|
| 1 四处还原 | 逐字 = master，所说为真 | `core/internal/ipc/methods.go:31`（master :31）：上游 `.trellis/scripts/add_session.py`（main，HTTP 200）argparse `--title/--commit/--summary/--content-file/--package/--branch/--change/--test/--next-step/--no-commit/--stdin` 与 `SessionRecordParams` :32-54 的基础字段一一对应，`core/internal/specrune/git.go:21` 同样引用它。`core/internal/specrune/workflow.go:248-249`（master 同号）：`platformMarkerLabels` :270，查表在 `ResolveEffectivePlatform` :291，唯一调用链 :479 `FilterPlatform(body, effective)` → :208 `platformMatches(…)`，作为入参契约为真。`core/internal/specrune/speccheck_gate_test.go:593`（master :594）：import 只有 fmt / io/fs / os / path/filepath / regexp / strings / testing / assets，全文件无 `encoding/json`。`core/internal/specrune/ablationstore_test.go:361`（master :371）：`cmd.Start()` :357 → `_ = cmd.Wait()` :362。 |
| 2 各处删除 | 成立，无新悬空 | `core/internal/cli/tracker_pr.go:614-618` 删后直接进 `if len(comments) == 0`，规则原句留在常量 doc :595-597，`.specrune/spec/external-tracker.md:45` 引的是行为。`core/internal/specrune/workflow_consistency_test.go:24-25` 文件级说明块后空一行接 `func allTemplates`。`core/internal/cli/json_style_test.go:51` 读得通。`plugins/dsh/panel/lib/index.js:979-981`：`REPO_FREE_ROUTES` :800-821 共 15 条，句子不再声称穷举。五处「唯一」：`npm/cli/lib/launcher.js:11` 的 `TARGETS` 是另一张平台表，`npm/cli/lib/platforms.cjs:7-8` 自己写着「那是另一处声明」，删得对，全仓库已无「唯一出处」。`plugins/claude/test/install.test.mjs:201-202` 与 `plugins/codex/test/install.test.mjs:165-166` 逐字一致。`fill_tracker_test.go:121-123` 读得通（见 F7）。 |
| 3 搬移 | 位置对、内容真，收尾有毛病（F1、F2） | ④ → `plugins/dsh/locate.js:57-58`（`install.mjs:1002` `rmSync(targets.neutralDir, { recursive: true, force: true })`；`install.mjs:335-336` 同义）。⑤ → :71-72。⑥ → :102（历史 `npm/cli/lib/installer-core.mjs` 在 d5e8221f 的 :366 `join(dshHome({ env }), "specrune", "bin", …)`）。`install.mjs:327` 是 master :329 的子串，先行词丢了。`client.js:2466-2467` 并句读得通。 |
| 4 非注释代码 | 零改动 | 59 行 +/- 全是注释行；`git diff --raw` 模式 100644 → 100644；`gofmt -l` 无输出；`go vet ./internal/ipc/ ./internal/specrune/ ./internal/cli/` exit 0；`node --check` 10 个 JS / MJS 与两份 .ts 源通过。镜像：`plugins/pi/src/extension.ts` blob `c24c3043…` = `.pi/extensions/specrune/index.ts@06eaea8d`，`plugins/opencode/src/plugin.ts` blob `23400725…` = `.opencode/plugins/specrune.ts@06eaea8d`。守卫见 F3。未跑 `go test`（只改注释，vet 已编译含测试文件）。 |
| 5 新悬空抽查 | 3 处，见 F1、F2、F4 | locate.js、install.mjs、index.js 各处逐行读过。 |

## blocker

无。

## major

无。

## minor

### F1 · minor · plugins/dsh/locate.js:57-58、:71-72、:102
- 证据：三条搬移行取自 master :12-16 原文，带着列表序号「④ ⑤ ⑥」和列表分号「；」。列表本身已删（① ② ③ ⑦ 不存在），序号成了悬空指代，正是追加范围要清的那类。W6（`03f8ed5c`）当初已把序号删过一次，这次搬移又带回来。:102 在 `locateSpecruneBinary` 函数体内顶格（列 0），上下文 :101、:103 缩进 2 空格。:70 与 :72 重复「迁移期…下个大版本删」。
- 修法（仍只删）：删「④ 」「⑤ 」「⑥ 」和前两行末尾的「；」；:102 补 2 空格缩进，并把 `proof/moves.jsonl` 该条 `lines[0]` 同步成带缩进的行（守卫按 trimEnd 逐字比对）。:72 的重复句可一并删（仍是 master :15 的子序列）。

### F2 · minor（两可）· plugins/dsh/src/install.mjs:327
- 证据：「解析结果可以作为参数传入，测试与 status 复用同一次解析。」在 master :327-329 里，先行词是上一句「bin/specrune[.exe] 是插件自带的 CLI：解析不到…」。W6 删了那句（它说的「就不产出这一项」现在为假，:335-336 二进制不进落盘清单），本次按 R3-B nit 2 把尾句补回，读者已无从知道「解析结果」指什么。句子本身为真：:328 默认参数；`statusFiles` :1087-1088 传入；`plugins/dsh/test/install.test.mjs:1313` 传 `""`。
- 修法：删 :327 与 :326 的 `//`，回到父提交形态，默认参数表达式已说明契约。推荐删；留也站得住。

### F3 · minor · 证明口径
- (a) `node proof/prove.mjs --base e8745b60 --files …` 不可能「通过」：四处还原在父提交之上是加字（P1 ×6、P2 ×6），`moves.jsonl` 的 `old` 锚在 master 行号（`搬移登记与 master 对不上` ×7），共 30 ✘。我复算的是全量 `--base master`：通过（18.2 s，404 文件，232 改动，整行删 953，搬移 37，P4 命中 1 已放行，0 ✘）。Round 4 的证据写这一条。
- (b) 本提交改了带 `@param` 的 JSDoc（`plugins/dsh/panel/lib/client.js:2466-2467` 并句）。PRD R1（`prd.md:27-28`「碰都不碰」）、`design.md:7` 与 `:43`、`prove.mjs:10` 头注释都还写「带 @ 标签 / /** 的注释整条逐字不变」；放宽（只保 @ 行）只在未提交的 `prove.mjs`（工作区 +94/−12）和未提交的 `implement.md:231` 里。已提交的守卫（HEAD `a3715a3c`）对整条分支报 3 块：`client.js` master:981、master:2478，`plugin.js:347`。`moves.jsonl`、`p1/p3/quoted-allow.txt` 也都未提交，HEAD 无法自证。
- 修法：把 PRD R1 / design :7、:43 / prove.mjs:10 统一成「带 @ 标签的 JSDoc：@ 行逐字保留，说明文字只删不加」（这改了保留清单，要用户点头）；把 `prove.mjs`、三份登记簿、`moves.jsonl`、`implement.md` 一起提交。

## nit

- F4 · `plugins/dsh/panel/lib/index.js:176`：行尾「，」是第二个例子（dsh）删掉后留下的列表逗号，删掉它。
- F5 · `plugins/dsh/panel/lib/index.js:175`：「init 只建核心。」为真（:1276-1278），但动机句「与上面的 init 表刻意分开」删了以后它没头没尾。两可：留（R3-B F2 的建议）或整句删。
- F6 · `plugins/dsh/locate.js:3`：孤立的 `//` 分隔行，后面是空行和 import，删 :3。
- F7 · `core/internal/specrune/fill_tracker_test.go:121-122`：doc 不再以函数名开头（Go doc 约定，无门禁，R3-A F6 自己给的选项）。不动也行。
- F8 · `review.md` Round 3 · R3-B · F4 的 Fix 写「句子并回上一行的冒号后」，实际 `index.js:980` 仍独占一行；台账改成「只删『两条豁免：』」。
- F9 · 提交信息「locate.js 定位顺序表按代码重排」与实际（整段删 + 三条搬移）不符；不改历史，在 `implement.md` 记一笔。派单里的「20 个文件 +24/−39」是两提交合计，`f33b0467` 单独是 18 文件 +22/−37。
- F10 · `core/internal/specrune/workflow.go:248-249`：还原句的主语是调用链（`ResolveEffectivePlatform` :291 查表），不是 `platformMatches` 函数体；master 原有歧义，不动。

## 附带（非本轮引入，不计数）

- `index.js:175`「（11-08）」、`locate.js:69`「10-30 探针实录」是日期括注，`quality-guidelines.md#comment-doc-conventions` 列为变更历史，本轮范围外。
- 全量守卫 P0 报 89 条「清单外的改动」：`.specrune/spec/core/*.md` 等规范文件在工作区有未提交改动，与本提交无关。
- `.opencode/plugins/specrune.ts`、`.pi/extensions/specrune/index.ts` 直接 `node --check` 会报 TS 语法（类型未剥离）；与源文件逐字节相同，源文件通过。

## 主会话处置（2026-12-06，提交 `77607d21`）

- F1：照修。三个搬移块去掉序号与分号，`$DSH_HOME` 那行补 2 空格缩进（`moves.jsonl` 三条登记同步）；`locateViaNpmPackage` 上方重复的「迁移期兜底，下个大版本删」删掉。
- F2：照推荐删——`install.mjs` 搬移块末尾的 `//` 与尾句删掉，登记里的 `extra` 撤掉；默认参数 `bundledBinary = locateBundledBinary()` 就是契约。
- F3(a)：Round 4 的证据按全量 `--base master` 记（`review.md`）；(b) `prd.md` R1、`design.md` §1 第 0 步与 P2 行、`prove.mjs` 头注释统一成「`@` 行逐字保留，说明文字只删不加」，守卫与登记簿随任务文档一起提交。放宽是否成立，在最终汇报里向用户点明（依据是追加范围那条指令：与代码对不上的句子一定要删，JSDoc 说明文字不豁免）。
- F4、F6：照修。F5：留（R3-B F2 的口径）。F7、F10：不动。F8：台账措辞已改。F9：`implement.md` 记一笔，提交信息不改。
