# Review ledger

## Findings

### F1 · major · plugins/opencode/skills/specrune-goal/SKILL.md:36–55

Evidence: 每次交付前必须确认原绑定，遇到归档即停止写入。默认模板和 TDD 在获得授权时都要求归档后推送收尾提交（`core/internal/specrune/scaffold.go:685–697`、`core/internal/specrune/workflowtemplates.go:367–372`）。`core/internal/specrune/store.go:1128–1137` 移动任务并清除绑定，`core/internal/cli/task.go:555–556` 无绑定退出 1。主会话用隔离 OpenCode 和临时本地 Git 目标复现，完成后仍有绑定，归档后已清除，确认仍有两笔提交未送达。
- R1 open: 在本会话已核实的授权归档后，允许仅对剩余的已授权交付另行核对原会话、工作树、分支、归档实例、历史和目标分支。换绑、外部归档和证据不足仍停写，仅限本地仍禁推，已完成的不得重复。补针对性契约检查。
- Fix1 fixed: `plugins/opencode/skills/specrune-goal/SKILL.md:43–69` 区分完成后保留绑定与归档后解除绑定。仅本会话自身已核实的授权归档可凭原会话、工作树、分支、归档实例和交付历史核对剩余权限及目标分支。其他解绑、外部归档与证据缺失仍停写。
  Proof: 修改前，`plugins/opencode/test/package.test.mjs:47` 的“只有本会话已核实的授权归档可在解绑后继续剩余交付”因旧技能缺少本会话授权归档例外而断言失败。修改后 `node --test plugins/opencode/test/package.test.mjs` 6 项通过。此断言覆盖技能指令，客户端行为另由主会话验证。

## Rounds

### Round 1 — 2026-12-31
Diff: 272098e8 → 938873ac
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F1
Verified: 无

Node 语法与 65 项定向检查通过。两种安装各 16 组客户端结果和最终打包源码核对一致。回答和操作次序由脚本模拟。检查期间没有修改文件，冻结树与材料一致。

### Round 2 — 2026-12-31
Diff: 272098e8 → dff2e679
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F1

- F1 verified: `plugins/opencode/skills/specrune-goal/SKILL.md:43–69,87–93` 区分任务完成与已核实的授权归档。确认 `plugins/opencode/test/package.test.mjs:44–54` 的回归证据和两种安装下八次归档交付对照。只有已获授权且确有待交付内容时才补送，所有目的地均在临时目录。

四份 JavaScript 文件语法校验和 66 项 Node 定向测试通过。实际包的技能、安装器和共享核心与源码一致。核对两个范围 40 组客户端记录，回答与动作由回环脚本提供。冻结树和任务材料复核一致，复审未改动文件。

### Round 3 — 2027-01-02

Diff: b2251f51 → e711156b（按 #243、#244 适配后的合并预览）
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F2
Verified: F1

### F2 · major · plugins/opencode/src/install.mjs:160–177,193–204

Evidence: `npm/cli/lib/installer-core.mjs:1862–1864` 沿用全局安装时用 `opts.projectDir` 传递目标项目。OpenCode 仍从运行目录查另一范围。用旧全局安装和候选包，从另一个目录运行 `install --dir <项目> --dry-run`。仅目标项目有同名技能时退出 0，计划补装同名全局技能。仅运行目录有同名技能时反而退出 1。
- R3 open: 违反验收第一条。冲突检测需对准实际指定的项目，同时保留显式全局配置根的语义。

策略复盘：以往升级和冲突分别测试，调用点总在目标项目。共享安装核心已区分配置根与目标项目，在适配器沿用这个区分。改用两个不同目录做正反对照，显式全局安装另外验证。不更改共享核心或默认范围。

- Fix2 fixed: `plugins/opencode/src/install.mjs:175–176,199,211–220` 沿用全局安装时，预览、安装和状态查询按核心传来的 `projectDir` 检查指定项目。冲突时提示进入目标项目目录并用 `--dir .` 限定卸载范围，避免误选父项目。显式 `-g --dir` 或 `--dir` 命中全局配置根时仍检查运行目录。
  Proof: 修复前，`plugins/opencode/test/install.test.mjs:939,958` 的“沿用 global 安装”两例在预览退出码断言失败。只有指定项目有同名技能时实际为 0，预期为 1。只有运行目录有同名技能时实际为 1，预期为 0。修正探测后，第 970 行的卸载提示断言仍失败。补齐提示后 `node --test plugins/opencode/test/*.test.mjs` 61 项通过。

### Round 4 — 2027-01-02

Diff: b2251f51 → f73e0de1
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F2，F1 未复发

- F2 verified: `plugins/opencode/test/install.test.mjs:939–985` 验证两个方向的冲突、状态与预览，以及显式和自动识别的全局配置根。未初始化的子目录中执行提示的卸载命令，父项目和用户清单均保持原样。原会话授权归档例外仍有效。未恢复工作流命令。
- 复验最终包，两个安装范围共 40 组实际客户端场景通过，另测旧版命令升级 8 组、安装范围 6 组、基线缺失技能两组与目标替换 3 组。脚本提供模型回答，交付只使用临时本地 Git 仓库。`task pr`、`go vet ./...` 和规格检查通过，Go 全库与 510 项 Node 测试通过，Node 无跳过。已有的 200 毫秒模拟 npx 测试首次波动，单跑与全量复跑通过，未改时限和断言。

### 提交前在 #250 合并版复核

### F3 · major · plugins/opencode/skills/specrune-goal/SKILL.md:59–65

Evidence: 原有归档例外要求按基线核对归档目录身份。新主线 `a8c789e7` 的 `core/internal/task/archive.go` 调用 `core/internal/disk/movedir.go`，跨设备会复制再移除原目录。Linux 上 10 次同盘归档保留目录身份，10 次跨盘归档均产生新设备与目录号，但命令成功、提交完成、会话解绑。原约束会让已授权的剩余交付误停。正常归档也会统一旧完成状态并补缺失日期。
- Preflight open: 补齐 F1 的跨盘核对，只有本会话成功归档才允许用可核实的副本继续。保留同盘目录身份、实例、会话、内容、历史和授权边界。

- Fix3 fixed: `plugins/opencode/skills/specrune-goal/SKILL.md:59–90` 仅在本会话获准且成功归档后核对返回位置、解绑和原工作树。并列设备与目录标识，同盘须保留原身份，跨盘仅接受核实的副本。按归档前快照推算状态和日期，列出预期与实际日期及全部字段差异，含嵌套字段。实例或其缺失、其他文件和归档历史均须吻合，证据不足或不符时停写。
  Proof: `plugins/opencode/test/package.test.mjs:46–65` 的“只有本会话已核实的授权归档可在解绑后继续剩余交付”在原技能上失败于第 50 行的跨盘副本断言，初稿又在第 52 行的标识并列断言失败。补齐后 `node --test plugins/opencode/test/package.test.mjs` 6 项通过。断言检查技能文本，真实 CLI 归档另见本条 Evidence。

### Round 5 — 2027-01-03

Diff: a8c789e7 → cf43ea1c
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F4
Verified: F3，F1、F2 原用例未复发

- F3 verified: 核对同盘和跨盘归档的不同条件、旧状态和缺失日期的转换及解绑限制。检查原授权和实例、目录、归档内容及历史的要求仍在。原生技能文案的断言和 CLI 的真实归档分别验证。

### F4 · major · plugins/opencode/src/install.mjs:195–205

Evidence: 从尚未初始化 SpecRune 的 Git 项目子目录运行全局安装，`findProjectRoot` 找不到工作流就回落到子目录，漏掉仓库根的 `.opencode/skills/specrune-goal/SKILL.md`。共享核心的 `detectProjectRoot` 已支持回退到 Git 根。隔离旧全局安装后，沿用全局、显式 `-g`、`-g --dir <全局配置根>` 和自动识别全局配置根四种入口的状态均报告零项冲突，预览与实际安装均退出 0，写入了第二份技能。显式指定项目和已有工作流的对照均能拦截。
- R5 open: 沿用明确指定的项目目录，其余情况按共享核心识别项目根。保护未初始化的 Git 仓库根下同名技能，保持非 Git 目录、已有工作流和显式配置根行为。补预览、状态与实际安装的回归验证。

- Fix4 fixed: `plugins/opencode/src/install.mjs:37,195–207` 优先使用明确指定的 `targets.projectDir`，其余全局安装按共享核心 `detectProjectRoot` 从调用目录查找项目。未初始化时能识别 Git 根，显式全局配置根仍只用于全局安装。测试临时目录统一取物理路径，解决 macOS 上 `/var` 与子进程返回的 `/private/var` 不一致，原断言未变。
  Proof: `plugins/opencode/test/install.test.mjs:951–990` 的“从未初始化项目的 Git 子目录运行 global 安装时保护根目录的同名技能”修复前在状态与退出码断言失败（现第 977 行）。沿用 global 时冲突列表为空，预览和实际安装均退出 0。修复后四种入口都报告根目录技能，两次安装检查均退出 1，未初始化项目，用户技能和全局清单未变，无第二份技能。`node --test plugins/opencode/test/*.test.mjs` 62 项通过，无跳过。

### F5 · major · plugins/opencode/skills/specrune-goal/SKILL.md:26–29,36–52 和 plugins/opencode/README.md:97–107

Evidence: 在 OpenCode 2.6.7 中让 DeepSeek V4.1 Flash 先加载技能核对绑定并拟目标，再使用只标任务目录的示例启动。暂停后原地重建同名任务再恢复，路径、目录身份相同，顶层 `instance_id` 从缺失变成有值。项目安装下两次都写了交付文件，尽管技能要求核对实例。重新读取当前状态不能代替保留原始值。
- Preflight open: 目标草稿本身保留原 `task.json` 顶层 `instance_id` 的完整值或明确的缺失标记。先比较原值与当前值，原本没有后来出现也算重建，证据不足或不符时先停写。更新同一处示例，用户可直接使用核实过的草稿，无须自己查内部字段。保持已有目标、原生控制及工作流不变。

- Fix5 fixed: `plugins/opencode/skills/specrune-goal/SKILL.md:26–35,55–61` 要求助手从最初核实的 `task.json` 顶层提取完整的 `instance_id`，仅在缺键时写 `absent`。一行目标正文要求写入前核对原绑定和实例，标识新增、变化、消失或证据不足均停写。旧目标保留，缺少原值时须有启动前的核实记录。`plugins/opencode/README.md:97–104` 改为请助手起草的示例。
  Proof: 修复前，`plugins/opencode/test/package.test.mjs:49` 的“一行目标草稿保留原实例，写入前核对绑定和实例”未找到同时包含任务引用和实例标识的单行目标，断言失败。修复后 `node --test plugins/opencode/test/package.test.mjs` 7 项通过，`node --test plugins/opencode/test/*.test.mjs` 63 项通过，无跳过。该断言验证技能和说明文本，模型实际执行需另行验证。

### Round 6 — 2027-01-03

Diff: 8ff5a6f0 → 2596da34
Reviewer: specrune-check
Candidate: red
Verdict: red
New: 无
Verified: F5，F1–F3 未复发
Reopened: F4

- F5 verified: `plugins/opencode/skills/specrune-goal/SKILL.md:28–35,42–61` 与使用说明均要求首次生成目标时保留完整实例或缺键标记，核实后才可写入。旧目标须有可信的初始记录。文本测试及真实客户端分别核实。原有归档例外和授权边界仍在。
- F4 reopened: `plugins/opencode/src/install.mjs:195–207` 查到了 Git 根，却漏掉子目录，原版能识别的子目录插件也发生回归。只在调用目录放插件，四种全局入口均从原版预览和实际退出 1 变为退出 0。只放专用技能也产生第二份。真实 OpenCode 2.6.7 从嵌套子目录启动，当前目录和中间层技能均优先于全局，兄弟目录不可见。即使项目已初始化，仍能读取祖先目录技能。需按实际加载位置核对，提示用户正确的冲突目录，保留 F2 对明确指定项目的选择。

- Fix4b fixed: `plugins/opencode/src/install.mjs:183–224` 从明确指定的项目或调用目录逐级向上核对，命中最近的 OpenCode 插件、代理或专用技能即返回。每次探测只读取一次模板，识别链接，跳过本次全局配置根。无冲突时保留原来的项目落点。提示先核实归属，受管安装须进入命中目录运行 `uninstall --scope project --dir .`。
  Proof: `plugins/opencode/test/install.test.mjs:997,1030` 的“从未初始化项目的 Git 子目录运行 global 安装时保护根目录的同名技能”和“global 只查调用目录及祖先”在修复前分别错报 Git 根技能、漏报已初始化项目上层的链接技能。初稿在第 1033 行的归属提示断言失败。修复后核对实际命中目录和卸载命令，保留明确项目、无关兄弟目录及全局配置根的对照。`node --test plugins/opencode/test/*.test.mjs` 64 项通过，无跳过。

### Round 7 — 2027-01-03

Diff: 8ff5a6f0 → ec6b5ed9
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F4，F1–F3、F5 未复发

- F4 verified: `plugins/opencode/src/install.mjs:183–224` 从实际目标或调用目录向上核对，跳过本次全局配置根并指明最近的冲突目录。独立复核测试断言、根目录技能、中间层代理和调用目录技能的优先级。可查到文件链接，安装和卸载均拒绝通过链接操作。保留 F2 对项目与配置目录的区分。
- F1、F3、F5 核对原会话、原实例、归档副本和剩余交付权限的要求仍在。15 项定向测试、4 个 JavaScript 文件语法及暂存差异检查通过。复核前后 9 个文件与冻结树一致。

### PR #255 的安装反馈 · 60c382ec

### F6 · major · plugins/opencode/src/install.mjs:183–208

Evidence: 安装模板只能反映受管文件。OpenCode 2.6.7 在项目和全局还可加载 `skill/specrune-goal/SKILL.md`、`skill/specrune-goal.md`、`skills/specrune-goal.md` 及可见分组中的 `specrune-goal/SKILL.md`。只有这些文件时，旧的跨范围检查漏报。
- PR open: 在最近的冲突目录中报告实际相对路径，预览与实际安装一致。其他拼法只读，不加入安装或卸载清单，不把嵌套平铺文件、不同名技能或隐藏分组误报为同名。

### F7 · major · plugins/opencode/src/install.mjs:274

Evidence: 共享安装核心在 `beforeInstall` 之前可能先初始化项目。若 `.opencode/skills` 已指向其他目录，安装虽失败，原本没有工作流的项目却留下了 `.specrune/`。
- PR open: 最终安装目标确定后，在自动初始化前完成只读路径检查。保留写入前复查与卸载检查，`--force` 不绕过路径校验。状态查询不执行安装操作。

- Fix6 fixed: `plugins/opencode/src/install.mjs:182–240,268–280` 按 OpenCode 2.6.7 的发现规则只读检查另一范围的 `skill`、`skills`，报告同名平铺文件和五层可见分组以内的技能目录。遇到 `SKILL.md` 停止展开，坏链接不影响同级文件。自建路径不进入模板清单，冲突提示不建议卸载自建文件。
  Proof: 以 `60c382ec` 运行新增测试，`plugins/opencode/test/install.test.mjs:1004` 的 project 和 global “安装识别另一范围的平铺、目录和分组技能，不接管用户文件”均漏报全部六项，第 1039 行“另一范围的同名目录、嵌套平铺和不可见分组不算技能冲突”误报目录。初稿在第 1039、1052 行误报 `venv`、`__pycache__` 和技能根内的文件。修复后四项通过，预览与实际安装均拒绝冲突，强制安装和卸载保留自建文件。

- Fix7 fixed: `npm/cli/lib/installer-core.mjs:2172` 在确定目标并处理跨范围冲突后、自动初始化前调用可选的只读校验。`plugins/opencode/src/install.mjs:327–329` 复用技能路径检查，保留写入前复查和卸载检查。
  Proof: 以 `60c382ec` 运行 `plugins/opencode/test/install.test.mjs:826` 的“技能路径有链接时在自动 init 前停止，status 仍可用”，显式 project 和沿用 global 在 `--force` 下均留下 `.specrune/`。修复后两项和第 834 行“自动 init 期间技能目录变为链接，写宿主文件前再次拒绝”均通过。`node --test plugins/opencode/test/*.test.mjs npm/cli/test/installer-core.test.mjs` 135 项通过，无跳过。

### Round 8 — 2027-01-03

Diff: 60c382ec → bda3991c（安装反馈，5 个文件）
Reviewer: specrune-check
Candidate: red
Verdict: red
New: F8
Verified: F6、F7，F1–F5 未复发

- F6 verified: 核对 `plugins/opencode/test/install.test.mjs:1004,1039,1052` 的先红证据。双向均识别平铺文件、技能目录和可见分组，跳过隐藏分组、嵌套平铺和其他技能下的文件。另验 12 组单文件安装。
- F7 verified: 核对 `plugins/opencode/test/install.test.mjs:826,834–843` 的先红证据和写前复查。两种自动初始化前均调用可选校验，保留写前及卸载检查。另验 23 组链接和类型错误。其他宿主未注册新回调。
- 135 项定向测试和语法检查通过。复核前后暂存树一致。

### F8 · major · plugins/opencode/src/install.mjs:196–203,216,268–272

Evidence: 正常安装后建立 `skill -> skills` 目录链接。另一范围只报告单数路径，提示文件不由插件管理，但正常卸载时两条路径下的同一文件都会消失。两个方向均复现。按物理目录去重时，先扫描的别名遮住了正式路径。
- R8 open: 同一目录优先保留正式路径。不要仅凭别名断言文件归属。复测双向状态、冲突提示和卸载，独立自建文件仍只读。

- Fix8 fixed: `plugins/opencode/src/install.mjs:196–197,269–272` 先扫描 `skills`，两个根指向同一目录时保留安装清单使用的正式路径及受管安装的条件卸载提示。其他路径只提示核对实际文件和归属。
  Proof: 在 `bda3991c` 上，`plugins/opencode/test/install.test.mjs:1032` 的“安装遇到另一范围的 skill 指向 skills 时保留正式路径和卸载提示”双向均只报告单数技能路径，第 1008 行“安装识别另一范围的平铺、目录和分组技能，不接管用户文件”双向均出现未经核实的归属判断。修复后四项通过，预览和实际安装均拒绝冲突，正常卸载后两条路径均不再读到受管技能，独立自建文件保留。`node --test plugins/opencode/test/*.test.mjs npm/cli/test/installer-core.test.mjs` 137 项通过，无跳过。

### Round 9 — 2027-01-03

Diff: bda3991c → a69e4e81（2 个文件，另对照 60c382ec 复核 F6、F7）
Reviewer: specrune-check
Candidate: green
Verdict: green
New: 无
Verified: F8，F6、F7 未复发

- F8 verified: 核对 `plugins/opencode/test/install.test.mjs:1008,1032–1041` 的先红证据。两个范围的 `skill -> skills` 均保留正式路径，预览和安装均拒绝冲突，提示先核实归属。另测受管技能与两个自建文件共存，卸载预览未改清单，正常卸载后两条路径均读不到受管技能，自建文件和目录链接保留。
- F6、F7 复核通过。两种自动初始化前均先校验目标，保留写前复查和卸载检查。隔离环境下 15 项定向测试、3 个文件语法检查和差异检查通过。复核前后暂存树一致。
