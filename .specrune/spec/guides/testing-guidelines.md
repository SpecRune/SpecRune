# 测试纪律规范

> 覆盖 Go 测试的纪律与约束：环境闸门、终端 profile 锚定、负向断言的前提、TUI 渲染盲区、变异
> 验证、跨平台跳过、闸门新鲜性、夹具与落盘形态。
> 不覆盖：构建与工具链的具体规则、选型、jscompat、分支纪律（[quality-guidelines.md](./quality-guidelines.md)）；
> 测试开始前的 lint 与 `go fix` 顺序见本文件的测试前置门禁。

**通用判据：把被测的那处改坏，用例必须红在断言上。** 红在编译上不算——那种变异只证明代码互相
引用，对「这个断言能不能抓住回归」零信息。

---

## 测试前置门禁 {#test-preflight-lint}

执行测试阶段时，必须先完成静态检查：`task lint` 必须退出码为 0，且不得以只检查不改写的
`go fix -diff ./...` 代替修复。发现 `go fix` 命中时，先在 `core/` 下执行 `go fix ./...` 应用
改写，再重新跑完整 lint；只有 lint 全部通过后，才能执行测试。

最小顺序如下（`task lint` 从仓库根执行，Go 命令在 `core/` 执行）：

```bash
cd core && go fix ./...
cd .. && task lint
cd core && go test ./... -count=1
```

`task lint` 仍必须跑完整的 `go fix -diff ./...` 与 `golangci-lint run ./...` 两步；任一步非零，
测试阶段不算通过。`go fix` 改写后若编译或测试失败，先修复改写造成的问题，再重新执行该顺序，
不得把 lint 失败留到测试之后处理。具体 linter 集合、版本和错误处置遵循
`req:guides/quality-guidelines#go-fix` 与 `req:guides/quality-guidelines#golangci-lint`。

---

## 环境闸门 {#environments}

### 测试不得在真实用户数据面留残留

测试写入 `.specrune/` 的产物落在临时仓库根内，不触碰用户数据。

### `go test` 前必须剥离 `SPECRUNE_REPO`

由 `TestMain` + `TestSuiteStartsWithoutRepoEnv`（`core/internal/cli/main_test.go`）强制；
**新增会消费该变量的包必须同批补同样的闸门**（req:cli-contract#env-contract-table）。

### 递归拉起在结构上不可能

注入链只 spawn 宿主自己的子进程、父子同生共死（req:architecture#injection-bridge-process-shape）。

### 测试隔离家目录：Windows 上必须同时设 `HOME` 与 `USERPROFILE`

`os.UserHomeDir()` 按平台只认一个：Windows 读 `%USERPROFILE%`，其余平台读 `$HOME`。只设 `HOME`
时 Windows 上被测代码仍读到**开发者真实家目录**，而断言按临时目录算——两个症状：

- **显式失败**：断言比对临时目录 → 红。
- **静默污染**：写类用例把文件写进真实家目录，用例照样绿。这是「不得在真实用户数据面留残留」
  那条唯一的漏法：残留发生在被测代码里，夹具看不出来。

正解是一行：`t.Setenv("HOME", home)` 与 `t.Setenv("USERPROFILE", home)` 成对出现。先例：
`mem/api_test.go` 的 `isolateHome`、`cli` 的 `isolateMemHome`、`specrune` 的 `newDshTestEnv`。

**判据**：出现 `t.Setenv("HOME", ...)` 而相邻没有 `USERPROFILE`，就查被测代码是否经
`os.UserHomeDir`；经了就是缺陷。**反过来不要改产品代码去适配测试**——真机上 `UserHomeDir` 的
取法是对的。

### 改 cwd 是全进程级的：用了 `t.Chdir` 的包内禁 `t.Parallel`

两者同用会直接 panic。这是硬约束，不是风格偏好：任何包只要用了 `t.Chdir`，整包不得并行。

---

## 终端与渲染 {#terminal-and-render}

### 断言渲染输出：先写死码表，再谈环境

2026-12-14 前，样式由 lipgloss 在**出口处读进程环境**推导 color profile，探测输入还按平台分叉——
Windows 看 `WT_SESSION`、Linux 看 `TERM`/`COLORTERM`、CI 什么都没有。同一条真彩断言在 Windows
Terminal / 裸 Linux / GitHub Actions 三处分别落真彩 / ANSI256 / ANSI16，**本地绿而 CI 红**；当时
靠 `t.Setenv("COLORTERM", "truecolor")` 把前提钉死才算稳定。

现在样式是固定 16 色 SGR 常量（req:core/ui-guidelines#degradation-matrix），**断言直接写死字节**，
不需要钉 profile，也不需要跨平台重跑才能确认结论。

- **纪律仍在**：只要样式重新变成「按环境推导」，上面那条坑会原样回来。引入前先问：这条断言要不要
  在不同机器上给出不同结论？要，就不该写成精确序列。
- **`NO_COLOR` 不能当「关色」开关**：它影响的是 `resolve` 的 styled 判定，不是断言前提；
  想测 styled 档就用 `CLICOLOR_FORCE=1`。

### 断言「输出里没有 ANSI」之前，先证明 ANSI 会来

- 正解：`t.Setenv("CLICOLOR_FORCE", "1")` 强推 styled 档（req:core/ui-guidelines#degradation-matrix 的降级矩阵），
  **并另配一条**「同一环境下文本路径必须吐得出转义序列」的守护，证明断言的前提真的成立。范本：
  `cli/json_style_test.go` 的 `TestStyledPathIsObservable`。
- **判据**：负向断言要多问一句——**这条断言为真，是行为对，还是被测的机制压根没启动？** 变异验证
  在这里不够：它只会告诉你「它抓不住」，而不会告诉你「它根本什么都没锁」。

### 交互读行进不了单测，但它的边界能进

2026-09-27 到 12-14 之间，交互组件交给 `charm.land/huh/v2`，于是行为测试只能在库的模型层驱动
（`drive()` 展开 `tea.BatchMsg` 再断言 `View()`）：返回值、按键语义、选项装载全在 huh 内部，
**渲染结果（谁可见、框多高、几行）不在任何断言里**——真机报“候选框太矮，第二个平台看不见”，
全套测试却绿的。

现在交互是 `internal/ui` 自己的「打印一屏 + 读一行」，盲区变了但没消失：

- **能拆的纯逻辑一定要拆**：编号解析是 `parseChoice(line, n, defaultIdx)`，表驱动钉死
  空行/越界/非数字（`prompt_test.go` 的 `TestParseChoice`）。不要因为“整体要真终端”就把里面
  能纯函数化的部分也一起交给手测。
- **判定与输出可以单测**：非终端 `*os.File`、零值 `Prompt`、空选项表都必须返回 `-1` **且零输出**
  ——这三条正是 11-07 那类事故的回归钉。
- **剩下的是手测，列出手测清单**：真终端里连续回车走默认、非法输入重问、Ctrl-D 取消；三条命令
  （`init` / `workflow` / `update`）各跑一遍。WSL 里可以用 `script -qec "<cmd>" /dev/null` 造一个
  真 pty 驱动，不必人工盯屏。
- **别把「我以为测不了」写进注释当理由**。注释里的托辞会让下一个读者以为「这里测过了」，比不写
  更糟。

---

## 断言点选择 {#assertion-choice}

### 断言点选行为，不选存在性

只查「代码里有没有这个词/这个函数」的话，缺一整行调用点仍然全绿：Pi 侧曾有 `noteSuccess` 这个
函数却没有任何调用点，而 `timeout → noteFailure()` 的那一行整个缺失——两者都能通过「函数存在」
类断言。

### 被断言的判据要调生产实现，不能把条件抄进测试

组合判据（`!force && !json && !给了旗标 && 是终端`）一旦被抄进测试，它就和生产代码分家：删掉其中
一项，测试仍复刻着旧条件自证清白。本仓实测过——重初始化菜单的放行判据在测试里抄了四个条件，后来
`--json` 那一项从生产侧消失，测试绿着，交互路径反倒把非交互调用挡住了。

判据分两段：

- **前提**：测试写的条件与生产写的条件不是同一份源码。只测「参数 → 布尔」的纯逻辑时最容易这样
  作弊：参数表看得见，被测函数却根本没被调用。
- **处置**：把组合条件提成入口文件（如 `core/internal/cli/misc.go`）里的一个包级函数，终端判定、
  `--json`、`--force` 与旗标集合全部作参数传入（函数自己**不读 stdin**），测试调用它并逐项枚举
  参数。真机 TTY 边界不进单测，在用例里写明它刻意不覆盖什么。

### 跨语言/跨进程的宿主代码：起子进程真跑

本仓当前入口：`cli/bridge_parity_e2e_test.go`。

- **跨平台写法**：假桥写成**无扩展名 CommonJS 文件** `hook-serve`，再用 `SPECRUNE_BIN=<node>` 让
  `spawn(bin, ["hook-serve"])` 变成 `node hook-serve`，帧管道在 Windows / POSIX 上完全一致。前两个
  harness 把假 CLI 写成 POSIX `sh` 脚本，因此在 Windows 上 skip——那是写法限制，不是本质限制。
- **按次编排桥的成败**：让假桥读一份 plan 文件逐次消费。一次宿主钩子会连发多次桥调用，只有逐次
  消费才排得出「失败、失败、成功」这种顺序。
- **给子进程注入的开关要按场景收窄**：曾经把「真二进制路径」无条件下发给全部场景，假桥场景于是
  拿真二进制去跑，假工程没有 config.yaml、每次都失败，断言读到 `spawns=0`。**换掉被测组件本身也
  是一种失败模式**，且症状（计数为 0）与「桥没被调用」几乎同形。

### 快速测试路径与重型回归

会启动真实 Go/Node/宿主进程，或必须等待超时、孤儿进程与 `WaitDelay` 边界的测试，可以在顶层测试入口
用标准 `testing.Short()` 从快速路径隔离；跳过信息必须说明所需的进程或等待条件。当前约定的重型入口包括
`cli.TestInjectionBridgeParityE2E` 与 `specrune.TestRunGitFullWaitDelayBoundsOrphanedPipe`
（宿主侧 e2e 已随平台资产迁到 `plugins/*/test/`，由 `task plugins:test` 承担）。

- `go test ./... -short -count=1` 是日常快速反馈路径，允许跳过上述重型回归。
- 不带 `-short` 的 `go test ./... -count=1` 必须实际运行这些测试；不能通过删除断言、减少场景或改变超时预算来加速。
- 新增重型测试时，先证明它会显著增加快速路径成本，再在测试入口增加明确的 `testing.Short()` skip；完整模式仍必须保留原有行为。

### 结构性约束用测试锁死，不靠约定

单 main（`TestSingleBinaryEntrypoint`）、清单剪枝契约（`TestPruneKeepsMigrationDirKeys`）、平台
一致性（`parity_test.go`）、上游行为对照（`upstream_gaps_test.go`）。**修 bug 时先加复现测试再修。**

### 断言「产出物 X」的用例，必须有一条走完整提交路径

用 `NoCommit: true` 搭夹具**会把断言里最要紧的那一段静默清零**：它不报错，只是让「产出物是否进了
提交」这一段从未被执行。判据：夹具若关掉了某条路径的开关，而该路径正是被测行为的一部分，这个用例
就不覆盖它。要么另加一条不关开关的，要么在用例名/注释里**写明它刻意不覆盖什么**。

### 测试要能证明「改坏了会红」——变异验证 {#mutation-proof}

**「测试绿了」不等于「测试抓住了」。** 判据只有一条：把被测行为改坏，测试必须变红。

本仓实测过的四种「绿着但抓不住」：

| 形态 | 症状 | 抓法 |
|---|---|---|
| **夹具避开出问题的形状** | 新用例都让某个节点存在，恰好走不到新增的那行 | 对**真实数据**跑不变量，不只用构造的 fixture |
| **纯函数测试测不到接线** | 函数行为对，但 effect / 调用点被改回旧写法，测试仍绿 | 源码断言（`expect(source).not.toMatch(...)`）或 hook 级测试 |
| **测不到「稳定性」这类属性** | `useRef(id)` 改成 `{ current: id }` 每渲染新建，`tsc` 和测试都不报 | 源码断言锁住声明形式 |
| **变异根本没打上** | 多行文本替换没匹配，变异是空操作，「绿」是假的 | 变异后 `grep` 确认代码真被改了 |

操作纪律：

- 每个**代码**修复至少一个变异：改坏它 → 跑测试 → 必须红 → 还原（`shasum` 对比确认还原）。
  只改文字（规范/技能/文档）的修复没有行为可改坏，由 fresh round 逐句复核代替（`verified (prose)`）。
- 变异要用**独立副本**，不要在工作区改来改去。**副本必须是工作区**（含未提交的修复）：
  `rsync -a --exclude .git --exclude node_modules --exclude dist --exclude bin ./ /tmp/mut/`，
  或 `git worktree add /tmp/mut HEAD && git diff | (cd /tmp/mut && git apply)`——
  只 `git worktree add` 拿到的是 HEAD，**不含修复**，变异测的是旧代码。
- 变异后先确认「真改了」再跑测试：`grep` 或 `git diff` 看那几行。
- 有数据依赖的断言（真实投影、用户目录）要配一条**不依赖数据的确定性用例**，否则 CI 里看不见。

### 同族形态要逐个成员立用例 {#same-family-members}

改一个分支时，常有一组「同族形态」共用一条判定：`planning → in_progress` /
`canceled → in_progress` / `completed` 不该被翻；三种 `--scope`、四种 `--format`、
两条并行的校验分支。**只测其中一个成员，其余成员漏改必然全绿**——这不是运气差，是
覆盖率的结构性盲区：断言只看得见被枚举到的那一个。

判据分两段：

- **前提**：改动不完整（同一处判定还有别的入口没改到），而**测试本身没写错**——症状是
  绿着的代码在另一条入口上不生效。两类起因：改了共享函数却只给一个调用点补了用例；或
  新分支从既有分支复制时漏改分支内的常量、字段、文案。
- **处置**：**逐成员枚举，一行一个用例**。table-driven 最便宜——把成员写成表里的行
  （状态、参数组合、分支号），循环体只写一次断言；临时补一条「只测一个」的用例挡不住
  下一次。枚举时**刻意漏掉的成员要写进测试的 doc comment**，否则下一个人看不出那是
  决定还是疏忽。

反例（本仓）：`start` 的翻回分支曾经只断言 `canceled → in_progress`，`completed` 不被翻
那条反向断言缺失，直到重写时才补上。

---

## 流程表面文案的一致性 {#surface-wording}

**`canceled` 块的真值只有三份，且三份都有守卫。** `DefaultWorkflowMD()` / `tddWorkflowMD()`
两份模板 + 安装副本 `.specrune/workflow.md`，`TestInstalledCanceledBlockMatchesTemplates`
逐字比对。改措辞就同改这三处。

**曾经的第四份独立副本已经不存在**：宿主插件包里的命令模板
（`plugins/claude/commands/`、`plugins/opencode/commands/` 与 `plugins/pi/prompts/`
的 start / next / finish-work）
当初会把路由表抄一份装进用户的宿主目录，而且没有措辞断言——行为变了而指引没变，全套测试仍绿。
11-21 起三平台命令统一收成薄指针，正文只在技能里（`specrune-next` / `specrune-finish-work`），
`TestRepoInstalledCommandsMatchPluginSources` 另外钉住仓库安装副本与插件源逐字节一致。
**新的同类风险形态**是「技能正文有一份、命令指针另写一份流程」：指针只许点名技能与落位，
`TestCommandsAreThinPointers` 会把复制的步骤命令判红。

`workflow.md` 的两种占位符（`{task}` 要填、`<task>` 不能填）与各自的计数见
req:core/workflow-templates#placeholders。

**不是逐字比对、而是断言「含关键句」的守护，关键句要取该面独有的短语。** 泛词（`R7`、`verified`、`逐字节`）
在同一份文案里本就另有出现，删掉规则本体守护也不红——从没红过的检查什么都证明不了。写完守护做一次负例：
逐面移除关键句，确认它点名变红，再逐字节还原。本仓的反例：`TestReviewVerifiedNeedsProofEverywhere` 第一版用
`R7`、`逐字节` 做规范侧的 token，负例实测时删掉 R7 正文、还原纪律两处都不红，改成「R7 变异证据」「变异前逐字节一致」
才抓得住。

---

## 跨平台跳过 {#skip-discipline}

**跳过必须先自证前提可表达。** 平台可能根本表达不了场景：`filepath.EvalSymlinks` 在 Windows 上
**不解析目录联接**（junction 建得出来、原样返回），「仓库根是链接」这类用例在该平台上场景不成立，
会永远绿。造完前提后必须探测它**真的生效了**（问平台实际产出了什么，不是你假设它产出了什么），
解析不了就跳过并写明原因。

同类陷阱：用 `t.Chdir` 到临时目录前，先确认祖先链上没有真实 `.specrune/`——仓库查找从 CWD 向上，
命中就会让测试读到真实仓库。

---

## 闸门新鲜性 {#gate-freshness}

`go test` 结果缓存只看编译输入与 testlog 里**模块内**文件的 `open`/`stat`（Go 工具链
`computeTestInputsID` 对模块外条目直接 `break`）：闸门类测试（如 `specrune/speccheck_gate_test.go`
读真实 `.specrune/spec/`）改了被读文件而没改 Go 代码，缓存照样吐旧绿——本地与 CI 同样中招
（setup-go 缓存 GOCACHE，含测试结果）。

- `t.Setenv` **不是**解药：文档只有并行限制，无「结果不可缓存」机制；探针值恒为「未设置」，对缓存
  键零影响。
- **契约**：闸门测试名统一 `TestSpecCheckGate` 前缀 + `Taskfile.yml` 的 `test` 任务**首行前置**
  `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`（恒真跑，红灯早现），全量
  `go test ./...` 照旧吃缓存；同文件配守护测试 `TestSpecCheckGateNamesMatchRunnerRegex` 锁「正则与
  测试名不脱钩」，脱钩即闸门无声熄灭。
- **残余洞（接受）**：绕过 `task test` 裸跑 `go test ./...`，纯规格改动仍可能陈旧绿——根因是
  module 边界（仓库根无 go.mod），测试内无解。
- **判据**：新闸门测试若读模块外文件，同批补「Taskfile 前置行 + 名字落正则 + 守护测试」三件套；
  验证红绿必须 `-count=1`，**缓存命中不构成证据**。

---

## 夹具与落盘形态 {#fixtures}

### 断言「路径落进了文本」，先把路径按落盘形态编码再比

Windows 路径写进 YAML 双引号标量（`%q`）反斜杠变 `\\`，写进 JSON 字面量同理；直接拿
`filepath.Join` 的原始形态去 `strings.Contains` **在任何平台都匹配不上**，且症状与「代码压根没写
路径」完全同形。

- YAML：给路径加引号并把 `\` 转成 `\\`（`"` + `strings.ReplaceAll(p, `\`, `\\`) + `"`）。
- JSON：`json.Marshal` 后再拼（范本 `mem/platform_dsh_test.go` 的 `mustJSONString`）。
- 夹具手拼 JSON 行时同样要编码：未转义的 Windows 路径会让**整行** unmarshal 失败被当坏行丢掉，
  头部一丢整份会话被判成「非 v4」而整条跳过——症状是「0 条会话」。

### 夹具复刻生产侧编码规则时，逐行对照

`mem/platform_dsh_test.go` 的 `dshEscapeCwd` 曾漏掉生产侧 `dshProjectDirFromCwd` 里的
`TrimPrefix(safe, "\")`，造出代码永远不会去读的目录；只在 Windows 盘符路径下暴露，Linux 上恰好
等价而全绿。

### Windows 夹具：权限、链接与假命令 {#windows-fixture-forms}

`chmodSync` 在 Windows 上**不改 ACL**：`0o555` 的目录照样建得出 junction，`0o000` 的目录照样
`readdirSync` 成功。凡靠改权限让某一步失败的夹具，在 Windows 上都空转——用例仍 pass，只是什么
都没验。要「建不了」就换成与权限无关的机制：把父路径占成普通文件，`mkdirSync(dirname(dest))`
必抛 `EEXIST`，两级建链同时失败，两平台走同一条路径（范本：把父路径占成普通文件、
让 mkdirSync 抛 EEXIST 的「建链失败」用例；12-18 前的 install.test.mjs 曾收录它，该文件已随
自定义安装器一并删除）。要「读不了」则没有可移植等价物——只能
改 ACL，而改跑测账户的权限会污染环境、异常时不还原更难查；这类用例应重新设计判定点，或显式跳过
并写明原因。

造目录链接别指望 `symlinkSync(target, dest)` 通用：无开发者模式的 Windows 对它抛 `EPERM`，必须
`symlinkSync(<绝对目标>, dest, "junction")`。junction 的 `readlinkSync` **恒返回绝对路径**（传相对
目标也会被系统按落点所在目录归一）。两个后果：

- 「链接写成相对写法」不可能是 Windows 的契约，断 `readlink` 字面量的用例必须按平台分叉；
- 夹具里传相对目标时要自己 `resolve(dirname(dest), target)`，否则相对基准落在进程 cwd。

跨平台写法是「共同契约 + 平台追加」：共同断言链接解析后是否落在预期目录、`lstat` 是否认作链接；
POSIX 追断言相对写法（可整体搬迁），Windows 追断言绝对路径。整段 `platform === "win32" && return`
等于把该平台的行为交给运气，不算覆盖。

假外部命令（`pnpm`、`specrune` 这类被安装器 spawn 的 CLI）在 Windows 上是 `.cmd`，读第一个参数用
`%~1` 而不是 `%1`：调用方用 `cmd /d /s /c "\"x.cmd\" \"arg\""`
（`windowsVerbatimArguments`）启动，`/s` 剥掉外层引号后 `%1` 展开成空串，只有 `%~1` 拿到去引号
后的值。`%1` 的症状是「假命令的分支从不执行」，而它照样退 0——日志里参数齐全、副作用却没发生，
只看日志断言抓不住，必须断言副作用本身。

在 PATH 上放假命令、又按精确路径断言的夹具，要把交给被测代码的 env 里的 `PATHEXT` 钉死。按 PATHEXT
解析命令的代码（如安装器的 `findCommandOnPath`）把条目**原样**拼进候选文件名，NTFS 又不分大小写：机器用
默认的大写 `.CMD` 时，小写垫片照样找得到，注入并回显的却是 `specrune.CMD`。`...process.env` 把机器形态
原样带进去，Windows 本地红而 ubuntu CI 绿。钉法：env 字面量里给出与垫片同名的那一条，放在
`...process.env` 之后、用例自传的 env 之前（范本 `plugins/opencode/test/install.test.mjs` 的 `FIXTURE_PATHEXT`）。

### 对绝对路径做动态 import()：Windows 上必须经 pathToFileURL

对绝对路径做动态 `import()` 必须经 `pathToFileURL(...).href`：Windows 上 `C:\…` 被当成协议 `c:`，报
`ERR_UNSUPPORTED_ESM_URL_SCHEME`，探针非零退出、被测代码根本没执行。写在 `node -e` 代码串里时，地址要
在测试进程里算好再嵌入——探针没有测试文件的绑定（范本 `plugins/dsh/test/package.test.mjs` 的 locate 探针）。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 谁发现 |
|---|---|---|
| 用了 `t.Chdir` 又开 `t.Parallel` | panic | 测试进程 |
| 只设 `HOME` 不设 `USERPROFILE` | Windows 上读到真实家目录；写类用例静默污染 | 断言或人 |
| 断言「无 ANSI」但未强推 styled 档 | 断言恒真，等价零覆盖 | 评审（无机制） |
| 变异后是 `[build failed]` | 零信息，不算验证成功 | 人 |
| 闸门测试缓存命中 | 陈旧绿 | `-count=1` 复核 |
| 新闸门测试未进 Taskfile 前置 | 闸门无声熄灭 | `TestSpecCheckGateNamesMatchRunnerRegex` |
| 夹具 env 继承了机器的 `PATHEXT`，注入路径的大小写随之漂移 | Windows 默认 PATHEXT 下按精确路径的断言失败 | 本机 `task pr`（ubuntu CI 不受影响） |
| 对绝对路径直接 `import()` | Windows 上 `ERR_UNSUPPORTED_ESM_URL_SCHEME`，被测代码没执行 | Windows 上的该用例 |

## 验证动作本身要自检 {#verification-self-check}

「跑绿了」不等于「验到了」。两次差点记成假绿：变异替换的锚点不匹配、文件根本没改（测试当然全绿）；
异步断言漏了 `await`（Vitest 只往 stderr 打一行，测试仍报通过）。都不是产品 bug，是**验证判据本身
没被验证**。两条硬动作：

1. **变异必须落地**：改坏代码后先 `grep -c '<新片段>'` 拿到**非零**再跑；拿到 0 就是没改到，
   不许下结论。跑完还原再 `git status` 确认干净。
2. **断言必须 `await`**：`grep -rn "expect(.*)\.resolves\." tests/ | grep -v "await expect"`
   必须为空——有输出说明写了浮空 promise，测试通过但断言没执行。

落点：审查账本里每条 `fixed → verified` 都要带「变异 → 哪条用例红」的记录。
