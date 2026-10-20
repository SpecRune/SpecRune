# 测试纪律规范

> 覆盖 Go 测试的纪律与约束：缓存契约、渲染锚定、TUI 渲染盲区、
> 变异验证纪律、跨平台跳过纪律、闸门新鲜性契约与 Taskfile 前置行。
> 不覆盖：构建与工具链、静态检查（go fix / golangci-lint）、库选型、
> jscompat、分支纪律（见 [quality-guidelines.md](./quality-guidelines.md)）。

---

- **测试不得在真实用户数据面留残留**：测试写入 `.specrune/` 的产物落在临时仓库根内，不触碰用户数据。
- **递归拉起在结构上不可能**：注入链只 spawn 宿主自己的子进程、父子同生共死，早先的 `SPECRUNE_NO_DAEMON_SPAWN` 闸门随之退休（req:architecture#injection-bridge-process-shape）。
- **`go test` 前必须剥离 `SPECRUNE_REPO`**：**继续有效，与守护进程无关**。仓库定位解析
  顺序是 `--repo` → `SPECRUNE_REPO` → 从 Cwd 向上找，而扩展拉起 CLI 时会把
  `SPECRUNE_REPO` 注入进程环境并经 `childEnv()` 全量透传——在子代理会话里跑
  `go test` 时，`t.TempDir()` 隔离全部失效，生命周期测试会对**真实仓库**
  执行 `uninstall --yes`（2026-09-26 事故，整个 dogfood `.specrune/` 被删）。
  防线是 `internal/cli/main_test.go` 的 TestMain 剥离 + 哨兵测试
  （`TestSuiteStartsWithoutRepoEnv`）；新增会消费该变量的包必须同批补同样的闸门。
- 全量套件基线约 25 秒、退出码 0、零残留进程；明显变慢先查是否有人绕过了闸门。
- **断言渲染输出的测试必须钉死终端 profile 变量**：styled 档的降级档位由
  lipgloss 在**出口处读进程环境**推导（`colorprofile.Detect`），而探测输入按平台
  分叉——Windows 看 `WT_SESSION`（无 `TERM` 时回落 Win32 版本号）、Linux 看
  `TERM`/`COLORTERM`、CI 什么都没有。同一条真彩断言在 Windows Terminal / 裸 Linux
  / GitHub Actions 三处分别落真彩 / ANSI256 / ANSI16，**本地绿而 CI 红**（2026-09-28
  `TestFeedbackLines` 的 styled 锚点子用例在 release 门禁炸出 `\x1b[91m`，
  release 卡在 `task test`）。
  - 修法：测试内 `t.Setenv("COLORTERM", "truecolor")` 把断言前提钉死，是一行，不是产品改动。
  - **不能用 `NO_COLOR` 代替**：colorprofile 处理 `NO_COLOR` 的分支带 `isatty` 前置条件，
    非 TTY 出口根本不读它——加了是空操作，**真生效时反而剥掉序列让断言变红**。
    不要为图省事换成它。
  - 验证手段：Windows 上 `go test` 过**不构成**证据。跨平台差异用 WSL 复现——
    `wsl -e bash -c "cd core && env -u COLORTERM -u WT_SESSION go test ./... -count=1"`，
    与 CI 的 Linux 环境等价。
- **断言「输出里没有 ANSI」之前，先证明 ANSI 会来**——上一条的反向坑，且**更隐蔽**：
  测试注入的 Stdout 是 `strings.Builder`（非 TTY），`ui.resolve` 因此给 `styled=false`，
  样式层在降级档**压根不渲染**，「输出不含 `\x1b`」的断言于是**恒真**：把被测代码里
  该 `return` 的那一行删掉、让它继续走样式路径，用例照样全绿。
  - 实测（2026-10-06）：`--json` 路径当时唯一那条用例 `TestJSONPathNeverTouchesStyle`
    就死在这里，**等价于零覆盖**——它锁的是「输出里没有本来就不会有的东西」。
  - 正解：`t.Setenv("CLICOLOR_FORCE", "1")` 强推 styled 档
    （`ui-guidelines.md` §3：`styled = (tty || force) && !noColor && !dumb`），
    再 `t.Setenv("COLORTERM", "truecolor")` 钉死 profile，**并另配一条**「同一环境
    下文本路径必须吐得出转义序列」的守护，证明断言的前提真的成立。
    范本：`internal/cli/json_style_test.go`，守护用例 `TestStyledPathIsObservable`。
  - 判据：负向断言要多问一句——**这条断言为真，是行为对，还是被测的机制压根没启动？**
    这与本节「把被测的那处改坏，用例必须红在断言上」同源，但**负向断言光靠变异验证
    不够**：上面那个例子里做完变异仍然全绿，变异验证只会告诉你「它抓不住」，
    而不会告诉你「它根本什么都没锁」。
- **组件交给 TUI 库后，行为测试不覆盖布局，渲染必须单独钉**：**功能全绿但画面说谎**
  是本仓 TUI 层唯一系统性存在的测试盲区，2026-09-29 已实际发生一次。
  `internal/ui` 把交互组件交给 `charm.land/huh/v2` 后，**返回值、按键语义、选项装载
  全在 huh 内部**，我们的测试只能观测它们；**渲染结果（谁可见、框多高、几行）不在任何
  既有断言里**。真机报「候选框太矮，第二个平台看不见」，而全套测试绿的——选项确实都在
  `filteredOptions` 里、按键也确实对，只是被视口裁掉了。
  - **后果**：这类 bug 靠用户看见。测试全绿不构成「交互层没问题」的证据。
  - **断言**：`prompt_test.go` 的 `drive()` 展开 `tea.BatchMsg` 后，`View()` 里
    **选项文本确实可断言**——不需要引 pty，只有「真终端接管」才需要。凡是用户能用眼睛
    发现的属性（选项是否全露、框是否过高、标题是否缺失），就要有一条 `View()` 断言。
    范本 `TestCheckboxShowsEveryOption`。
  - **交出去之前先读库源码，别读文档**：`huh v2.0.3` 的 `MultiSelect` 不显式设 `Height`
    时走自动分支（`field_multiselect.go` `updateViewportSize`），先按选项数取满高、
    再从 `yoffset` 里减一次标题行——**标题被算两遍**，2 个选项的视口只剩 1 行。
    修法是显式 `Height(len(items) + 1)`。`Select` 无此问题（自动分支不减 yoffset），
    **别拿单选正常去推断多选正常**。
  - **别把「我以为测不了」写进注释当理由**：修复前的
    `TestFormsRenderTitleAndOptions` 写着「多选选项列表不在断言范围，异步链展不开，
    硬断言只会得到假失败」——这是**没试就下的结论**。跑一遍就知道选项装载没问题，
    真问题是视口裁剪。注释里的托辞会让下一个读者以为「这里测过了」，比不写更糟。
- **断言点选行为，不选存在性**——「两侧行为要一致」的测试尤其如此。
  - 判据：**把被测的那处改坏，用例必须红在断言上**。只查「代码里有没有这个词/这个
    函数」的话，缺一整行调用点仍然全绿：Pi 侧曾有 `noteSuccess` 这个函数却没有
    任何调用点，而 `timeout → noteFailure()` 的那一行整个缺失——两者都能通过
    「函数存在」类断言。
  - **跨语言/跨进程的宿主代码，Go 测试进程加载不了它，就起子进程真跑**。
    本仓已有先例：`trellis/piplatform/extension_e2e_test.go` 与
    `trellis/ocplatform/plugin_e2e_test.go` 用 node 的 type stripping 加载真 `.ts` 资产
    装进假宿主跑；本次新增 `cli/bridge_parity_e2e_test.go` 对**两侧跑同一批场景、
    同一套断言**，这正是「一侧有、一侧无时红」的达成方式。
  - **那两个既有 harness 在 Windows 上 skip 不是本质限制**，原因是它们把假 CLI
    写成 POSIX `sh` 脚本，而 Node 的 `spawn` 在 Windows 上不能直接执行它。改成
    「假桥写成**无扩展名 CommonJS 文件** `hook-serve`，再用 `SPECRUNE_BIN=<node>`
    让 `spawn(bin, ["hook-serve"])` 变成 `node hook-serve`」即可跨平台，帧管道在
    Windows / POSIX 上完全一致（实测）。需要「按次编排桥的成败」的场景还要让假桥
    读一份 plan 文件逐次消费——一次宿主钩子会连发多次桥调用，只有逐次消费才排得出
    「失败、失败、成功」这种顺序。
  - **给子进程注入的开关要按场景收窄**：曾经把「真二进制路径」无条件下发给全部场景，
    假桥场景于是拿真二进制去跑，假工程没有 config.yaml、每次都失败，spawn 日志一条
    不写，断言读到 `spawns=0`。**换掉被测组件本身也是一种失败模式**，且症状
    （计数为 0）与「桥没被调用」几乎同形。
  - 结构性约束用测试锁死，不靠约定：单 main（`TestSingleBinaryEntrypoint`）、
  清单剪枝契约（`TestPruneKeepsMigrationDirKeys`）、
  平台一致性（`parity_test.go`）、
  上游行为对照（`upstream_gaps_test.go`）。**修 bug 时先加复现测试再修。**
- **改流程表面的措辞要同改 4 处，其中 1 处没有措辞守卫。** `canceled` 块的真值分三份
  （`DefaultWorkflowMD()` / `tddWorkflowMD()` + 安装副本 `.specrune/workflow.md`，
  `TestInstalledCanceledBlockMatchesTemplates` 逐字比对），但**共享命令的路由表是第四
  处独立副本**——`core/internal/trellis/assets/commands/` 下的**三个**文件
  （`core/internal/trellis/assets/commands/start.md` /
  `core/internal/trellis/assets/commands/continue.md` /
  `core/internal/trellis/assets/commands/finish-work.md`），它会被装进
  用户的仓库（`commandAsset` 读真文件而非 `assets.Commands()` 的编译期副本）。
  > **2026-10-05 修正**：上一版写「`{start,continue}.md` 两个」，漏了
  > `core/internal/trellis/assets/commands/finish-work.md`。
   > 验证：`Get-ChildItem core/internal/trellis/assets/commands`。
  **这四处只有前三处有措辞断言**：`TestTerminalStatusesHaveRoutingBranches`
  （`workflow_consistency_test.go:309`）只查 `canceled`/`done`/`completed` 三个词**是否
  出现**，不查它周围说了什么。2026-10-05 改 `task start` 捡回语义时（req:task-workflow#task-start-revives-canceled），两份共享
  命令因此原样留着「`set-status` followed by `task start`」的两步指引而无人拦下——
  行为已变、指引没变，是**静默失配**。改这类文案前先 `rg` 第四处，改完若断言只查子串，
  得补一条查措辞的断言，否则下一次照样漏。
- **`workflow.md` 里有两种占位符，形态相近而语义相反：`{task}` 要填，`<task>` 不能填。**
  - `{task}`（花括号）是**待填的模板槽位**，逐轮渲染时必须填成
    `active.BreadcrumbID(root)`（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。三处副本共 16 处：native 6
    （`trellis/scaffold.go:283/296/312/325/341/351`）、tdd 4（`trellis/workflowtemplates.go:145/162/178/189`）、
    安装副本 6（`.specrune/workflow.md:139/152/168/181/197/207`），**6 个含槽位的块各 1 处**
    （`no_task` 与 `delegated` 两块**不含**槽位，见 `workflow.go:510-511`）。
  - `<task>`（尖括号）是**命令示例里的读法**——`specrune task show <task>` 这类，是上游
    写给人看的说明文字，**不填**：填了就是改写交付给模型的命令原文，与「输出格式与
    上游逐字一致」冲突；模型能从首行 `Task: <id> (<status>)` 推出该代入什么。
    安装副本实测**命中 6 行、共 7 处**（`:209` 一行 2 个）：`:202`（completed）、
    `:209`（canceled，**2 个**）、`:210`（canceled）、`:212`（canceled）、
    `:322`、`:392`。
    **其中 5 处在含槽位的块内**（202 / 209×2 / 210 / 212 = completed 1 + canceled 4），
    **另 2 处在步骤体里**（`:322` / `:392`）。
    模板侧另有 `scaffold.go:346,353,354,356,466,536` 与
    `workflowtemplates.go:184,191,192,194,230,271`。
    > **2026-10-05 修正**：上一版写「共 5 处」，那**只数了 `{task}` 块内的那 5 处**，
    > 漏掉步骤体里的 2 处。完整口径见
    > [workflow-templates.md](./workflow-templates.md) §8 的表（2026-10-11 从 injection-chain.md 拆出）。
  - **代价已经付过一次**：2026-10-05 我给检查子代理的前提是「`canceled` 块含 3 处
    `{task}`」——实为 1 处 `{task}` + 4 处 `<task>`。假前提本身无害，但它让检查去核
    「计数是否自洽」，才顺藤摸出测试注释把两种形态混为一谈。`grep -c '\-task'` 之类的
    计数会把两者算在一起，**数 `{task}` 必须带花括号**。
- **跳过必须先自证前提可表达**。平台可能根本表达不了场景：`filepath.EvalSymlinks`
  在 Windows 上**不解析目录联接**（junction 建得出来、原样返回），「仓库根是
  链接 + 解析后基准」这类用例在该平台上两侧同样未被解析——场景不成立，用例
  会永远绿。造完前提后必须探测它**真的生效了**（问平台实际产出了什么，不是你
  假设它产出了什么），解析不了就跳过并写明原因。同类陷阱：测试要用 `t.Chdir`
  到临时目录前，先确认祖先链上没有真实 `.specrune/`——仓库查找从 CWD 向上，
  命中就会让测试读到真实仓库。（源自 console 包契约测试的实战，2026-09-29。）
- **改 cwd 是全进程级的，用了 `t.Chdir` 的包内禁 `t.Parallel`**。两者同用会
  直接 panic——这是硬约束，不是风格偏好。`t.Chdir` 是标准库 API，该约束随之
  通用化：任何包只要用了它，整包不得并行。
- **断言「产出物 X」的用例，必须有一条走完整提交路径的**。用 `NoCommit: true`
  搭夹具**会把断言里最要紧的那一段静默清零**：它不报错，只是让「产出物是否进了
  提交」这一段从未被执行。判据：夹具若关掉了某条路径的开关，而该路径正是被测行为的
  一部分，这个用例就不覆盖它。要么另加一条不关开关的，要么在用例名/注释里**写明它
  刻意不覆盖什么**。
- **变异验证只认「红在断言上」，不认「红在编译上」**。改坏代码看用例红不红，是判断
  一个用例**有没有价值**的唯一手段（永真断言照样绿）。但变异本身必须编译通过：
  2026-10-05 第一次变异删掉了一处声明，结果是 `build failed`——那对「这个断言
  能不能抓住回归」**零信息**，等于没验。第二轮把抽取包回 `if fileExists(...)`
  （保留声明）才拿到有意义的信号：目标子用例转红，而它的兄弟子用例仍绿
  ——正是要防的那个行为差异。
  - 判据：拿到 `[build failed]` 不算验证成功，改变异直到它是**用例断言**失败。
- **闸门测试读模块外文件，新鲜性只能住在调用层**。`go test` 结果缓存只看编译输入与
  testlog 里**模块内**文件的 `open`/`stat`（Go 工具链源码 computeTestInputsID 对模块外
  条目直接 `break`）：闸门类测试（如 `trellis/speccheck_gate_test.go` 读真实
  `.specrune/spec/`）改了被读文件而没改 Go 代码，缓存照样吐旧绿——本地与 CI 同样中招
  （setup-go 缓存 GOCACHE，含测试结果）。2026-10-06 实测：往规格树写一条悬空
  `§` 引用，缓存命中输出 `(cached)` 假绿，`-count=1` 新鲜跑才红。
  - `t.Setenv` **不是**解药（go 1.27.1 源码+实验双重证伪：文档只有并行限制，无
    「结果不可缓存」机制；探针值恒为「未设置」，对缓存键零影响）。
  - 契约：闸门测试测试名统一 `TestSpecCheckGate` 前缀 + `Taskfile.yml` 的 `test` 任务
    **首行前置** `go test -run '^TestSpecCheckGate' -count=1`（恒真跑，红灯早现），
    全量 `go test ./...` 照旧吃缓存；同文件配守护测试锁「正则与测试名不脱钩」
    （`TestSpecCheckGateNamesMatchRunnerRegex`），脱钩即闸门无声熄灭。
  - 残余洞（接受）：绕过 `task test` 裸跑 `go test ./...`，纯规格改动仍可能陈旧绿——
    根因是 module 边界（仓库根无 go.mod），测试内无解。
  - 判据：新闸门测试若读模块外文件，同批补「Taskfile 前置行 + 名字落正则 + 守护测试」
    三件套；验证红绿必须 `-count=1`，缓存命中不构成证据。

- **测试隔离家目录，Windows 上必须同时设 `HOME` 与 `USERPROFILE`**。`os.UserHomeDir()`
  按平台只认一个：Windows 读 `%USERPROFILE%`，其余平台读 `$HOME`。只设 `HOME` 时
  Windows 上被测代码仍读到**开发者真实家目录**，而测试断言却按临时目录算——两个症状：
  - **显式失败**：断言比对临时目录 → 红。
  - **静默污染**：写类用例（DSH 中立目录、profile patch、备份导出）把文件写进真实
    `~/.dsh`、`~/AGENTS.md`，用例照样绿。这是「测试不得在真实用户数据面留残留」那条
    唯一的漏法：残留发生在被测代码里，夹具看不出来。
  - 正解是一行：`t.Setenv("HOME", home)` 与 `t.Setenv("USERPROFILE", home)` 成对出现。
    先例：`mem/helpers_test.go` 的 `isolateHome`、`cli/mem_test.go` 的 `isolateMemHome`、
    `trellis/legacycleanup_test.go`、`trellis/dshplatform_install_test.go` 的 `newDshTestEnv`。
  - 判据：出现 `t.Setenv("HOME", ...)` 而相邻没有 `USERPROFILE`，就查被测代码是否经
    `os.UserHomeDir`；经了就是缺陷。**反过来不要改产品代码去适配测试**——真机上
    `UserHomeDir` 的取法是对的，改它等于为测试扭曲产品行为。
- **断言「路径落进了文本」，先把路径按落盘形态编码再比**。Windows 路径写进 YAML
  双引号标量（`DshManagedBlock` 用 `%q`）反斜杠变 `\\`，写进 JSON 字面量同理；
  直接拿 `filepath.Join` 的原始形态去 `strings.Contains` **在任何平台都匹配不上**，
  且症状与「代码压根没写路径」完全同形（2026-10-19：四条 DSH 断言因此恒红）。
  - YAML：给路径加引号并把 `\` 转成 `\\`（范本 `trellis/dshplatform_install_test.go`
    的 `yamlQuotedPath`）。
  - JSON：`json.Marshal` 后再拼（范本 `mem/platform_dsh_test.go` 的 `mustJSONString`）。
  - 夹具手拼 JSON 行时同样要编码：未转义的 Windows 路径会让**整行** unmarshal 失败
    被当坏行丢掉，头部一丢整份会话被判成「非 v4」而整条跳过——症状是「0 条会话」，
    与路径没对上、解析器坏了同形。
- **测试夹具复刻生产侧路径编码规则时，逐行对照，别凭印象**。`mem/platform_dsh_test.go`
  的 `dshEscapeCwd` 曾漏掉生产侧 `dshProjectDirFromCwd` 里的 `TrimPrefix(safe, "\")`，
  造出代码永远不会去读的目录；只在 Windows 盘符路径下暴露，Linux 上恰好等价而全绿。
