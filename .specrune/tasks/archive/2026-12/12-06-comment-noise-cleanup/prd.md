# 清理代码注释里的废话，只留必须内容

> 归档说明（2026-12-06）：文中 `proof/…` 指的证明脚本、单元清单、登记簿、删除日志与评审 findings 随任务过程产生，按用户裁定不入库；本目录只留 prd / design / implement / review 与两份 manifest。这些路径是过程记录，不是可打开的文件。

## Goal

第二轮注释清理。PR #140（2026-11-26）清掉了装饰 banner 和紧贴代码的复述行；此后十天的新代码又长出同类噪声，还有一类 PR #140 刻意没碰的——藏在长注释里的历史叙述、自证清白和过程复述。本任务按 `quality-guidelines.md#comment-doc-conventions` 的判据把这两类清干净，并用机械证明保证「只动了注释、只做了删除」。

- 服务对象：读 SpecRune 源码（core、npm、plugins）的下游开发者与 Agent。
- 成功 = 留下的每条注释都在回答「为什么」，删掉的每条都通不过「删掉它，读者会做错改动」；代码去掉注释后与 master 完全相同；门禁全绿；规范里的行号引用仍然指得准。
- 反目标（做了也算失败）：删掉约束、实测依据、权衡、`req:` 追踪、被规范引用的原文；改写或新增注释；顺手改代码。

## Confirmed Facts

- 判据权威：`.specrune/spec/guides/quality-guidelines.md:240-247`——「删掉这行注释，读者会不会做出错误改动」；只写三类「为什么」（复杂业务逻辑、模块限制、设计权衡）；「为什么」也不兜底放行：复述过程、自证清白、弥合不了的抱怨同样不写。`ponytail:` 段（`:259` 起）必须保留。
- 测试注释有规范点名的必写项：刻意不覆盖什么（`testing-guidelines.md:178`）、同族刻意漏掉的成员（`:190-192`）；「我以为测不了」的托辞必删（`:116`）。
- 规范把代码注释当证据引用，原话必须逐字留：`cli-command-surface.md:117`（`parseArgs` 不用 flag 的理由）、`ipc-protocol.md:235-236`（两个 64 / 16 上限）、`memory-guidelines.md:232`（`api_test.go` 的 `isolateHome`）、`manifest-diff.md:142`（`workflowtemplates.go` 顶部「必须移除哈希条目」）、`injection-runtime.md:214,335`（OpenCode 插件两处显式声明）、`quality-guidelines.md:227`（jscompat 例外的现场理由必须写）。开工后核对，前两处引文本来就与代码对不上：parseArgs 那段不是注释原文；`ipc-protocol.md` 把 `LAST_PROMPT_LIMIT` 处的「上限 64 条只为防长会话无界增长」安到了没有注释的 `SUBAGENT_CACHE_LIMIT` 头上。处置见 R6。
- 上一轮：PR #140（merge `94257752`，分支 `feature/trim-noise-comments`，提交 `452a95c2 refactor(comments): 清掉装饰性分节 banner 与复述式注释`）79 个文件 +107/−787，范围含测试；其 PRD 把「重写措辞」列为不做，所以只删了整行和整条。
- 体量（本轮范围，不含 testdata / dist）：398 个文件，约 20.8K 行整行注释——非测试 175 个文件 12.7K 行，测试 223 个文件 8.0K 行。最大三块：`core/internal/specrune` 9.4K、`core/internal/cli` 4.6K、`plugins/dsh` 2.5K。
- 抽样（`specrune/io.go`、`plugins/dsh/locate.js`、`cli/task.go`、`cli/autoupdate_test.go`）：整条是废话的少，废话多是长注释里的从句——「之前 / 原来 / 不再 / 改成」的历史叙述（非测试 256+268 处命中，测试 168+195 处）、向评审者自证的说理、把函数体复述一遍的 doc 行（如 master `cli/task.go:26` 的 `// cmdTask 分发 task 子命令。`）。估计可删 5–15%，主要是从句级删除。
- 必须保留的硬标记：`req:` 1,044 行（`TestSpecCheckGateRepoGoCommentsAreGreen` 守护，`core/internal/specrune/speccheck_gate_test.go:535`）、`ponytail:` 2 处、TODO / FIXME 20 处、`//go:` 指令 17 处、eslint / ts 指令 2 处。
- 风险：规范里有 29 处 `文件:行号` 引用（`cli-command-surface.md`、`injection-chain-impl.md`、`jscompat-primitives.md`、`ipc-protocol.md`、`package-symmetry.md`、`ui-guidelines.md` 等），删行会让它们静默偏移。仓库自己的规则是「行号是最脆的一类事实」（`spec-assertion.md:127-129`），`specs --check` 对它只报警不阻断。
- 镜像副本：`.pi/extensions/specrune/index.ts` 与 `plugins/pi/src/extension.ts`、`.opencode/plugins/specrune.ts` 与 `plugins/opencode/src/plugin.ts` 当前逐字节相同，是安装产物。
- 环境：go1.27.4、node v26.14.0；仓库没有 node_modules，没有现成的 JS 解析器；`core/.golangci.yml` 不强制导出符号写 doc 注释。
- 门禁：`task pr` = lint → Go 全量 → `task npm:test` → `task plugins:test` → 本机构建。

## Requirements

1. **保留清单（碰都不碰）**
   - 机器可读：`//go:` 指令、`//go:build`、`nolint`、eslint / `@ts-` / istanbul 指令；带任一 `@` 标签的 JSDoc 块：`@` 行逐字保留（类型参与 TS 推断），块内说明文字按第 8 条只删不加（2026-12-06 随追加范围放宽）。
   - 追踪与决策：`req:` 行及其折行续行、`ponytail:` 段、TODO / FIXME。
   - 被引用的原文：上面七处，以及任何被 `.specrune/spec`、`docs/`、各 README、`.agents/skills` 引用的句子——删句前拿特征片段 grep 这些位置。
   - 规范点名要写的：jscompat 例外理由、空 catch / 空分支的原因、测试刻意不覆盖什么、同族刻意漏掉的成员。
   - 真正的「为什么」：约束与不能那样改的理由、实测依据、设计权衡、上游 / 库的坑、魔数与阈值的来源、平台差异、顺序与竞态契约、看似多余的代码的理由。
   - 交叉引用：指向守护测试、决策记录、评审轮次编号（`R1-05` 这类）的指针——存疑保留。
   - Go 导出符号 doc 注释的首句（godoc 的 API 文档）；只删它后面的废话从句。
2. **删除清单（废话类别）**：复述下一行代码或签名的句子；历史叙述（之前 / 原来 / 不再 / 改成 / 现在——仍然成立的当前契约留下）；向评审者自证清白或防御性说理；把函数体、测试流程一步步复述的过程叙述；PR #140 之后新长出来的装饰 banner 与标签；「我以为测不了」类托辞；**与代码对不上的注释**（追加，2026-12-06 用户指示：「和代码对不上的注释还不如废话，一定要删掉」）——说了代码里没有的行为、挂错位置的 doc、引用不存在的文件 / 符号 / 目录、与实际数量或行号对不上的细节、「修复前如何如何」的残留。同样只删不改；代码侧要不要改另行决定，不在本任务。
3. **只删不改**：只做删除（整行、整句、从句、词），不改写、不新增、不挪动；删后剩余的话必须仍然为真且通顺；拿不准就保留。未导出符号上只把名字翻译一遍的 doc 行可删，导出符号的不可。
4. **机械证明**（脚本随任务目录入库，结果记进 implement.md）
   - P0：`git diff --name-status master` 只有范围内文件的 `M`。
   - P1：每个被改文件去掉注释后与 master 版本完全相同——Go 比 `go/scanner` 的 token 流（不开 `ScanComments`）并过 `gofmt -l`；JS / MJS / CJS / TS 用自写剥离器比对，并过 `node --check`（TS 先 `stripTypeScriptTypes`）；YAML 去注释后逐行比对。另逐行核对 diff：被删行都是注释行，新增行都是从同一处旧行删减而来。
   - P2：每条保留的注释是原注释的子序列（忽略空白），注释只会消失、不会出现。
   - P3：`req:`、`ponytail:`、TODO / FIXME、`//go:`、`@` 指令的每一行在新文件里逐字存在、行数不变；被引原文（`proof/quoted.txt`）逐字存在。
   - P4：被删的注释片段不得被 `.specrune/spec`、`docs`、README、skills、agents 文档引用（8 字 gram 查重）。
   - P5：两版本 `req:<file>#<slug>` 的多重集相同（抓被拆断的折行）；两份镜像副本与源文件字节相同。
   - 守卫先证明会红：十个变异（删整行注释、删一句 → 通过；改代码 token、改字符串字面量、改模板字面量、代码区多空行 → P1；注释加字、换词 → P2；删 `req:` → P3；删被引原文 → P3），结果记 `proof/mutation-report.md`。
5. **镜像同步**：两份镜像副本清理前与源逐字节相同，清理后直接拷贝源文件覆盖；若清理前已漂移则不动并上报。
6. **行号重锚**：规范里 29 处引用、代码注释里 35 处引用（`proof/codecites-master.txt`）按「被引行内容不变」重算，偏了的只改数字，不改引用风格；只变数字的注释行算重锚、不算「改注释」。顺带修正两处与代码对不上的引文（`cli-command-surface.md` parseArgs、`ipc-protocol.md` 的 64 条上限）：改引文去迁就代码，不改代码去迁就引文。
7. **分支与提交**：从 master 开 `feat/comment-noise-cleanup`；每个工作单元一个提交 `refactor(comments): <包>`；规范重锚单独 `docs(spec):`；经 PR 合入。
8. **顺带发现的处置**（追加）：`implement.md`「顺带发现」里属于注释问题的条目逐条处置——先对代码核实，确属与代码对不上的删掉；核实后注释其实成立、或只是不够精确的保留并写明理由。不是注释问题的（死代码、缺断言、重复用例名、规范正文）不动，单列给用户。规范引用了被删句子时，规范那一句同步处理（假话不能只剩规范在说）。

## Acceptance Criteria

- [x] P0–P5 对全部改动文件通过；`git diff --stat master` 只有范围内文件、两份镜像副本与 `.specrune/spec` 的重锚。
- [x] 必须内容零丢失：`req:` 等标记行数与 master 相同且逐字存在；七处被引原文逐字未动；测试 doc 注释里的「刻意不覆盖 / 刻意漏掉」说明都在。
- [x] 门禁全绿：`cd core && gofmt -l .` 无输出；`task pr` 通过（lint、`go test ./...` 非 `-short`、`task npm:test`、`task plugins:test`、构建）。
- [x] 规范里 29 处、代码注释里 35 处行号引用逐条核对并改正偏移，两处失真引文已修正；`specrune specs --check` 的错误数与警告数不多于 master。
- [x] 评审只看删除日志：没有一条被删句子满足「删掉它，读者会做错改动」；开项全部关闭并记入 review.md。
- [x] 顺带发现里属于注释问题的条目逐条有处置记录（删 / 留及理由）；删掉的部分经独立评审核实确与代码对不上。

### 验收记录（2026-12-06）

- AC1：`node proof/prove.mjs` 对 404 个文件通过（P0 范围、P1 逐行、P1 代码等价、P2 只删不加、P3 硬标记、P4 引文体检 1 命中已登记放行、P5 标记集合与镜像）。两轮范围做完后的终态：改动 232 个范围内文件 + 两份镜像 + 11 个规范文件（含追加范围新增的 `quality-guidelines.md` 两条约定），任务目录外没有别的改动。对 master 的总 diff：代码侧（含镜像）234 个文件 +321 / −1311，规范 11 个文件 +36 / −34。整行删除 955 行，其中挂错位置的真话搬回所属函数 36 行；另有行内删减、只变数字的重锚 28 行。
- AC2：标记行（`req:` / `ponytail:` / TODO / FIXME / `//go:` / nolint）master 与 HEAD 都是 1221 行，P3 逐字核对，标记里带 `req:` 的行只允许登记过的删减（`proof/p3-allow.txt` 1 条，标记集合未变）；`quoted.txt` 的被引片段逐字存在（P3）；「刻意不覆盖 / 刻意不测 / 空分支理由 / jscompat 例外」四轮评审逐类核对，被错删的 7 句全部逐字还原。
- AC3：`gofmt -l .` 无输出；`task pr` 在代码侧最后一次改动（`77607d21`）之上重跑通过（`v0.12.1-150-g77607d21`）：golangci-lint 0 issues，`go test ./...` 全部 ok（非 `-short`），npm 185 通过 / 0 失败，五个插件 39 / 47 / 93 / 67 / 45 / 50 通过 / 0 失败，构建成功且产物能跑。
- AC4：规范 29 处 + 17 处裸行号，两轮范围各重锚一次（工具 `reanchor.mjs` / `reanchor-bare.mjs` 带 `--base`，逐条对照被引行原文）；代码注释 35 处里 27 处在 master 上就已指错，按被引内容改正，追加范围后的偏移重算 4 处；两处失真引文已改，另改三处规范里跟着假话走的句子；`specrune specs --check` 两侧都是 0 错误 0 警告。
- AC5：四轮评审（两轮范围各一轮 + 各一轮只审回修）合计 blocker 0 / major 5 / minor 23，全部关闭，台账 `review.md`，结论 green。
- AC6（追加范围）：七份清单的处置逐条记在 `implement.md`「追加范围」一节与各 `proof/fix/Wx-report.md`——核实后与代码对不上的删（追加范围落地 68 个文件 +149 / −246），核实为真或只是不够精确的保留并写了理由（`cli.go` 的 `repoRoot` doc、`task.go` 的「上游 task.py」、`platforms.go` 的「七个适配器」、`sessions.go` 的 JS slice 等价等），不是注释问题的一律不动、单列成「疑似代码缺陷」交用户；规范引用了被删假话的三处（`ipc-protocol.md:347`、`testing-guidelines.md:262`、`task-decomposition.md:99`）同批改掉。挂错位置但为真的 doc 原文搬回所属函数（`proof/moves.jsonl` 10 条登记，36 行），没有丢掉承载约束的话。独立评审两轮（`findings-R3-A.md`、`findings-R3-B.md`：major 3 / minor 14；`findings-R4.md`：major 0 / minor 3）——三处 major 都是 worker 把真话当成对不上删了，已逐字还原；其余 minor 按台账处置。

## Deliverables

- 清理后的源码：`core/**/*.go`、`npm/**`、`plugins/**` 的源文件与测试，以及 `Taskfile.yml`、`core/.golangci.yml`、`.github/workflows/*.yml`、`.github/actions/setup/action.yml`；两份镜像副本同步；按包分提交。
- 运行记录 `implement.md`；证明脚本、删除日志与评审 findings 随任务过程产生，不入库（2026-12-06 用户裁定归档不带 `proof/`）。
- `.specrune/spec/**` 行号引用重锚；若本轮沉淀出新判据，补进 `quality-guidelines.md#comment-doc-conventions`。

## Out of Scope

- testdata、dist、bin、embed 资产与 skills（`core/internal/specrune/assets/`、`plugins/*/skills|agents`、`.agents/`、`.codex/`）、HTML / SVG / TOML、`.specrune/config.yaml`、`plugins/dsh/cordis.patch.yml`。
- Markdown 文档、`.specrune/` 任务与会话归档。
- 重写措辞、新增注释、改代码、行号引用以外的规范改写；把行号指针改成符号引用（那是规范体检的事，这里只校准数字）。

## Open Questions

- 无。范围已由用户裁定为 A：全部受版本管理的源码注释，含测试与 YAML（2026-12-06）。
