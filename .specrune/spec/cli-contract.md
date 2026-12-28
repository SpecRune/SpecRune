# CLI 契约

## 环境变量继承契约 {#env-inheritance-contract}

### 背景与不变式 {#env-inheritance-background}

扩展注入的环境变量会沿「主会话 → 子代理 / bash / go test」全量透传，任一未约束的读取都可能被上游会话状态劫持（097f3ef 事故：`SPECRUNE_REPO` 透传进 `go test` 子进程，对真实仓库执行了卸载）。不变式：**core 内每一个环境变量读取点必须登记在本节**，未登记视同缺陷；由 `core/internal/cli/env_contract_test.go` 守护。

验证：go test ./internal/cli（`TestEnvReadsAreContracted`）。

### 分类语义 {#env-classification-semantics}

| 分类 | 语义 |
|---|---|
| `strip-in-test` | 进入测试进程必须剥离——不剥就会劫持定位或解锁危险旁路 |
| `propagate` | 跨进程语义依赖，必须透传 |
| `test-only` | 仅测试代码注入使用，生产代码不得读取 |
| `host-native` | 宿主 OS / 第三方工具的原生变量，按需读取、不剥离 |
| `ts-side` | 仅 TS 扩展/插件读取；靠本表文档化 |

验证：go test ./internal/cli（`TestEnvReadsAreContracted` 分类断言）。

### 契约表 {#env-contract-table}

#### 本工具自有（权威） {#env-contract-authoritative}

写侧与注入侧只用 `SPECRUNE_*` 权威名，新增读取一律用它。

| 变量 | 读取点 | 分类 | 语义与备注 |
|---|---|---|---|
| `SPECRUNE_GOAL_OPERATION` | `core/internal/cli/task.go` | strip-in-test | 仅由宿主为 session record、task finish 或 task archive 设置本次操作号，模型和验证进程不继承 |
| `SPECRUNE_REPO` | `core/internal/cli/cli.go`、`plugins/opencode/src/plugin.ts` | strip-in-test | 仓库根覆盖，优先于向上查找；事故源，测试入口剥离 |
| `SPECRUNE_ALLOW_HOMEDIR` | `core/internal/cli/lifecycle.go` | strip-in-test | 解锁家目录写入的旁路开关 |
| `SPECRUNE_ALLOW_DIRTY_UNINSTALL` | `core/internal/cli/lifecycle.go` | strip-in-test | 解锁 `--yes` 脏卸载的旁路开关 |
| `SPECRUNE_DEVELOPER` | `core/internal/specrune/paths.go` 常量、`core/internal/cli/misc.go` 读取 | propagate | 开发者身份覆盖，优先于 `.developer` 文件 |
| `SPECRUNE_CONTEXT_ID` | 同上 | propagate | 显式会话覆盖；扩展逐命令注入（req:cli-contract#env-extension-side-notes），优先于宿主原生变量 |
| `SPECRUNE_PLATFORM` | `core/internal/specrune/platform.go` | propagate | 平台检测覆盖，优先于项目目录探测；会话身份一致性依赖透传 |
| `SPECRUNE_AUTO_UPDATE` | `core/internal/cli/autoupdate.go`、`plugins/opencode/src/plugin.ts`、`plugins/pi/src/extension.ts` | propagate | `=0` 关闭项目安装自动跟随升级；升级子进程固定写入 `0` 防递归（req:upgrade-contract#auto-update-contract） |
| `SPECRUNE_LAUNCHER` | `core/internal/specrune/installchannel.go` | propagate | npm 启动器注入的安装渠道信号（req:npm/npm-distribution#launcher-contract）；显式信号优先，路径兜底 |
| `SPECRUNE_NPX_BOOTSTRAP` | `npm/cli/lib/launcher.js` 写、`core/internal/cli/misc.go` 读取 | propagate | npx 引导结果，`init` 据此决定是否再提示全局安装 |
| `SPECRUNE_BIN` | `plugins/pi/src/extension.ts`、`plugins/opencode/src/plugin.ts` | ts-side | 两个宿主定位 CLI 二进制；每次调用现开 `hook-serve` 子进程（req:architecture#bridge-no-cache）的唯一入口 |
| `SPECRUNE_PLUGIN_DEBUG` | `plugins/opencode/src/plugin.ts` | ts-side | `=1` 时把桥的启动/注入节点打到宿主 stderr |

验证：go test ./internal/cli（`TestEnvReadsAreContracted`、`TestDynamicEnvReadsStayContracted`、`TestTsEnvReadsAreContracted`）。

#### 宿主原生与测试专用

| 变量 | 读取点 | 分类 | 语义与备注 |
|---|---|---|---|
| `CODEX_THREAD_ID` | `core/internal/specrune/active.go`、`core/internal/cli/dispatch.go` | host-native | Codex shell 原生会话身份；只作当前调用信号，不借给子代理推断父任务（req:codex-host#codex-dispatch-consistency） |
| `MEM_CASE_CORPUS` / `MEM_TIME_CORPUS` / `MEM_ALLOW_ANY_TZ` / `MEM_UTF8_CORPUS` | `core/internal/mem` 测试 | test-only | 语料路径与严格断言开关 |
| `GITHUB_TOKEN` / `GH_TOKEN` | `core/internal/cli/upgrade.go` | propagate | `upgrade` 的可选 GitHub 令牌，`GITHUB_TOKEN` 优先（req:upgrade-contract#upgrade-behavior-contract）；测试直接注入 deps 不读真环境 |
| `*_PROJECT_DIR`（各宿主） | `core/internal/specrune/platform.go` | host-native | 宿主声明项目根的原生变量；表序敏感：优先检查厂商专属变量，共享兼容别名不登记 |
| `HOME` / `APPDATA` / `XDG_DATA_HOME` | `core/internal/mem` | host-native | 平台数据目录定位 |
| `OPENCODE_DB` / `PI_CODING_AGENT_DIR` / `PI_CODING_AGENT_SESSION_DIR` | `core/internal/mem` | host-native | 第三方会话库定位 |
| `DSH_HOME` | `core/internal/specrune/skillsinstall.go` | host-native | DSH 数据根；`skills` 未传 `--skills-dir` 时的额外落点定位 |

读取点随功能删除时登记行一并删除，不留「曾存在」记录。

验证：go test ./internal/cli（`TestEnvReadsAreContracted`、`TestDynamicEnvReadsStayContracted`）。

### 扩展侧备注（ts-side） {#env-extension-side-notes}

- 子代理路径全量透传 `process.env` 拉起 CLI：新增 strip-in-test 变量时剥离必须发生在 Go 测试侧，扩展无法逐项过滤。
- 两个宿主共用同一座 stdio 桥，每次调用现开新 `specrune hook-serve` 子进程并按 `SPECRUNE_BIN` 定位。OpenCode 插件读取的项目自有变量只有 `SPECRUNE_BIN`、`SPECRUNE_REPO`、`SPECRUNE_PLUGIN_DEBUG`；TS 无类型检查，错名静默失效（曾写错成别的拼写使覆盖入口形同不存在），由 req:cli-contract#env-guard-mechanism 第 3 条守护。
- 会话身份经 shell 命令前缀注入权威名 `SPECRUNE_CONTEXT_ID`，POSIX 与 Windows（PowerShell）两种 shell 工具都要拦；子会话继承它，扩展按「宁漏关不误关」的启发式判定子会话并跳过工作流注入与派发指引（req:subagents#host-dispatch-detection）。
- 宿主身份只从 `ctx.sessionManager.getSessionId()` 取（扩展上下文没有 `sessionId` 字段），注入值带 `pi_` 前缀且优先于事件载荷与 `process.env`；失守即退化为 `pi_process_<pid>`，绑定重启即丢。守护：`TestPiExtensionSessionBridge`（`core/internal/cli/pi_extension_bridge_test.go`）。

验证：go test ./internal/cli（`TestPiExtensionSessionBridge`、`TestTsEnvReadsAreContracted`）。

### 守护机制 {#env-guard-mechanism}

`core/internal/cli/env_contract_test.go` 三条：扫描 `core/` 全部 `.go` 源码的字面量环境变量读取，出现契约表之外的变量名即失败；定向内容检查常量间接读取点；扫描两份插件 TS 资产的 `process.env` 读取，项目自有前缀必须登记在 req:cli-contract#env-contract-table（宿主 OS 变量不在此列）。

验证：go test ./internal/cli（`TestEnvReadsAreContracted`、`TestDynamicEnvReadsStayContracted`、`TestTsEnvReadsAreContracted`）。

## CLI 用法自发现契约 {#cli-self-discovery-contract}

调用者是 agent，靠「试一下 + 读报错」自我纠错；帮助路径本身就是契约的一部分，且**帮助路径不能是死胡同**。来历见 req:cli-contract#cli-discovery-background。

### 契约 {#cli-discovery-contract}

- 每个多子命令组必须支持 `help` / `-h` / `--help` 位于子命令位：打印该组用法到 stdout，退出码 0；help 是隐式子命令，不计入子命令清单。
- 帮助路径不得触发执行：帮助位令牌只打印用法，绝不执行命令本体。`task` / `snapshot` / `session` / `decide` 的全部已知子命令也支持 `-h` / `--help` 与子命令后的裸 `help`，复用组帮助、退出码 0，且短路早于仓库定位、取数与必填参数校验。`--` 之后的 token 和选项的值仍是数据，不因恰为帮助词而变成帮助请求。`mem` / `context` 也在选项位识别帮助令牌。
- 未知子命令报错（用法错 2）必须附该组完整子命令清单，使一次报错即可自我纠正。
- 裸调用组名保持 usagef 报错并列出清单（退出码 2）；`mem` / `snapshot` 裸调用等价于 list 的既有捷径不变。
- 单子命令族的帮助路径与组帮助对齐；`session` 是双子命令族，帮助退出码 0 且覆盖全部子命令（`TestSessionHelpPathAlignedWithGroups` 钉住）。
- 帮助文本与子命令清单的一致性由测试锁死；已实现（有读点）的选项必须登记进所在命令的帮助（裁决见 req:cli-commands#option-registration-cleanup）。

验证：go test ./internal/cli（`TestGroupHelpCoversSubcommandList`、`TestUnknownSubcommandErrorListsAll`、`TestEveryCommandShortCircuitsHelp`、`TestHelpTokensHaveNoSideEffects`）。

### 非目标 {#cli-discovery-non-goals}

不做近似建议（编辑距离/前缀匹配）；不维护逐子命令独立帮助文案（子命令 `--help` 返回组级帮助）；不改顶层 `help`，帮助详细文本与顶层汇总段并存不抽公共。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#cli-discovery-guard}

帮助一致性测试：全部多子命令组的三种帮助令牌退出码 0 且覆盖清单全部子命令；四组的子命令帮助用生产清单逐条验证，并覆盖无项目、缺必填参数、`--` 与参数值为帮助词的边界；未知子命令错误文本包含该组全部子命令名；根帮助测试覆盖全部根命令名、根级别名与意图路由段（req:cli-contract#root-help-contract）。

验证：go test ./internal/cli（`TestGroupHelpCoversSubcommandList`、`TestRootHelpCoversCommands`、`TestRootHelpIntentRouting`）。

### 根帮助契约 {#root-help-contract}

根帮助是 agent 从零起步的唯一入口，必须自洽、防漂移：覆盖全部根命令，与分发 switch 一一对应，清单与帮助两侧必须同步（唯一来源是分发 switch 与 `core/internal/cli/help_test.go` 的 `rootCommands`，本节不抄名单）；任务组段落覆盖 task 全部子命令；文档化根级别名（`tasks` → `task list`、`spec` → `specs`、`snapshots` → `snapshot`）；含意图路由段（常见「我想做 X → 用哪条命令」），每条映射指向真实存在的命令形态。以上由清单驱动的根帮助测试锁死。

验证：go test ./internal/cli（`TestDispatchCoversEveryRootCommand`、`TestRootHelpCoversCommands`、`TestRootHelpIntentRouting`）。

---

## 技能安装、scope 与禁用契约 {#skills-contract}

> 正文已并入 req:skills-commands#skills-install-modes（唯一权威）；`:skills-contract` 锚点与本节名保留供既有引用解析。

本节只保留一条跨技能与 CLI 两面的边界：**CLI 二进制全局唯一**——`project` 安装不把 CLI 复制进项目，插件 hook 指向全局 CLI；`doctor` 报告当前 CLI 与项目版本戳的版本差，插件注入二进制的版本由各安装器 `status` 报告（`doctor` 不执行外部二进制）。见 req:core/directory-structure#skills-landing。

验证：go test ./internal/cli（`doctor` 版本差与技能安装断言）。

## 自动提交的如实报告 {#ipc-payload-autocommit-reporting}

自动提交曾对「禁用自动提交」静默返回成功、CLI 却打印「已自动提交」而实际未提交。这是报告层缺陷（谎报）；代价是「工具说的」与「盘上的」不一致，后续决策建立在假报告上。

### 契约 {#ipc-payload-contract}

- `Committed` 只有在 `git commit` 真实成功时才可为 true：配置禁用、用户显式 `--no-commit`、无暂存变更、提交失败且源目录从未被跟踪，都按「未提交」报告。
- add / commit 的 pathspec 按存在性与跟踪态过滤（可选工件未生成、源目录未跟踪都不致命），不因单个 pathspec 不匹配整体失败。
- 未提交且非用户显式选择时，CLI 输出如实说明，文案不预设原因；「已自动提交」文案保留给真实提交。

验证：go test ./internal/cli ./internal/specrune（自动提交报告与 pathspec 过滤断言）。

### 守护机制 {#ipc-payload-guard}

端到端测试直接断言 `task create --no-start` 不产生任何会话指针、`--force` / `--meta` 落到 task.json；set-status 端到端测试公共入口清空 `SPECRUNE_CONTEXT_ID` 隔离宿主注入身份，使 `go test` 在任何 shell 下稳定。

验证：go test ./internal/cli（任务创建与 set-status 端到端断言）。

---

## CLI 交互样式体系 {#cli-interaction-style}

### 契约 {#cli-style-contract}

- **样式基建**：`core/internal/ui` 包是唯一样式出口，不引入第三方样式库（req:engineering#dependency-selection）；业务代码不得手写 ANSI 转义。
- **色彩语义绑定（一色一义，绝不复用）**：正文、强调（bold）、活动（进行中/命令/光标）、成功、注意、错误、弱化；每语义域至多一个色相，弱化用 dim/bright-black。固定 16 色，不探测终端 profile，最终呈现交终端主题。
- **输出语法**：结构靠字重、缩进、空行，不引入框线；颜色只落在数据语义（状态/结果/优先级），不落在结构；进度译成符号阵列，不用放大字号或变色表达数量。
- **反馈行语法**：成功 = 绿 ✓ + 默认色文本 + 关键实体名 bold；错误 = 红 ✗ + 整行红，半角「错误: 」作前缀锚点；全部输出点走该语法，禁止自造格式。
- **符号系统**：unicode 终端安全集，关键符号携带 ASCII 回退映射；目标终端不支持 unicode 时退化为 ASCII 前缀。
- **降级矩阵（硬要求）**：stdout 非 TTY 输出零 ANSI；`NO_COLOR` 置位时零 ANSI，层级由字重/缩进/符号承载；`--json` 输出逐字节不变，样式层禁止接触。
- **帮助页**：文本内容不变，样式只作视觉叠加；帮助一致性测试剥离 ANSI 后比对。
- **交互组件**：单选列表为编号逐行问答（回车 = 默认项，`1..n` = 对应项，越界/非数字重问，连续 3 次无效放弃，EOF 返回 `-1` 由调用方兜底），实现全在 `core/internal/ui`，不接管终端（不进 raw mode、不进备用屏、不查询终端状态）。撤销 09-27 用第三方表单库裁决的理由：接管终端带来一整类失败面（DSH 面板以空设备作 stdin 时查询终端挂起）；选项最多 6 个，编号逐行足够。非交互 stdin 的降级判定发生在打印任何东西之前，直接返回 `-1` 绝不挂住；多选勾选框无调用点已删除。

验证：go test ./internal/ui ./internal/cli（样式映射、降级矩阵与交互组件断言）。

### 非目标 {#cli-style-non-goals}

不改命令语法、命令名与参数形态；不做全屏 TUI；不做方向键 / 鼠标选择；不追求 TrueColor 品牌色。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#cli-style-guard}

非 TTY 与 `NO_COLOR` 回归测试要求关键子命令输出无 `ESC[` 序列；`--json` 输出快照不变；帮助一致性测试剥离 ANSI 后比对；ui 包单测覆盖语义域→ANSI 码映射、符号 ASCII 回退表、子任务阵列渲染边界（0/部分/满/越界/无子任务）。

验证：go test ./internal/cli ./internal/ui（`TestPipedOutputHasNoANSI`、`TestNoColorDisablesANSI`、`TestRootHelpStylingKeepsContent`）。

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 帮助路径曾经是死胡同 {#cli-discovery-background}

2026-09-26 实录：agent 凭记忆调用不存在的命令后用 `--help` 求证，得到「未知子命令: --help」——自我纠错的唯一通道是死胡同；同日实测根帮助缺条目、组段落漏子命令、帮助令牌被当参数吞掉等一批盲区，全部转为契约（req:cli-contract#cli-discovery-contract、req:cli-contract#root-help-contract）。

验证：人工审阅（历史记录）。

### 样式体系的起点 {#cli-style-background}

2026-09-27 基线：全 CLI 零 ANSI、根帮助同权重纯文字、交互组件两套各自为政；三方向视觉稿评审后选定有限套色、一色一义、符号阵列表数量的方向。

验证：人工审阅（历史记录）。

### 会话身份退化的来历 {#env-identity-degradation-history}

Windows 上曾只拦 bash 且变量名写错，使 `task start/finish` 全部降级；扩展上下文无 `sessionId` 字段，早期三处找 id 都失败时退化为 `pi_process_<pid>`，导致绑定跨进程失联、任务走到完成也不归档（归档本是收尾技能的显式步骤，不是归档逻辑缺陷）。宿主 shell 工具注入的会话标记在实测中不存在，因此 Go 侧会话键表刻意没有该宿主条目。

验证：人工审阅（历史记录）。
