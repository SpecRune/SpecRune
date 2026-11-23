# CLI 契约

## 环境变量继承契约 {#env-inheritance-contract}

### 背景与不变式 {#env-inheritance-background}

`097f3ef` 事故：扩展注入的 `SPECRUNE_REPO` 经环境透传进入 `go test` 子进程，测试内
repoRoot 被劫持、对真实仓库执行了 uninstall。这是**一类**风险：环境变量沿
「pi 主会话 → 子代理 / bash 命令 / go test」链路全量透传，任何一个未约束的读取
都可能被上游会话的状态劫持。

不变式：**core 内每一个环境变量读取点必须在本节登记**；未登记的读取视同缺陷。
由 `core/internal/cli/env_contract_test.go` 守护：字面量读取全部扫描比对，
常量间接读取（`os.Getenv(某常量)`）由定向内容检查覆盖。

### 分类语义 {#env-classification-semantics}

| 分类 | 语义 |
|---|---|
| `strip-in-test` | 进入测试进程必须剥离——不剥就会劫持定位或解锁危险旁路 |
| `propagate` | 跨进程语义依赖，必须透传 |
| `test-only` | 仅测试代码注入使用，生产代码不得读取 |
| `host-native` | 宿主 OS / 第三方工具的原生变量，按需读取、不剥离 |
| `ts-side` | 仅 pi 扩展（TypeScript）读取；TS 侧无测试设施，靠本表文档化 |

### 契约表 {#env-contract-table}

#### 本工具自有（权威） {#env-contract-authoritative}

写侧 / 注入侧只用这一组名字。`SPECRUNE_*` 是本工具的权威名，新增读取一律用它。

| 变量 | 读取点 | 分类 | 继承语义与备注 |
|---|---|---|---|
| `SPECRUNE_REPO` | `internal/cli/cli.go`、`plugins/opencode/src/plugin.ts` | strip-in-test | 仓库根覆盖，优先级高于向上查找。097f3ef 事故源；`main_test.go` TestMain 剥离 + 哨兵测试 |
| `SPECRUNE_ALLOW_HOMEDIR` | `internal/cli/lifecycle.go` | strip-in-test | 解锁家目录写入的旁路开关，泄漏进测试会放大破坏半径 |
| `SPECRUNE_ALLOW_DIRTY_UNINSTALL` | `internal/cli/lifecycle.go` | strip-in-test | 解锁 `--yes` 脏卸载的旁路开关 |
| `SPECRUNE_DEVELOPER` | `internal/specrune/paths.go` 常量，`internal/cli/misc.go` 读取 | propagate | 开发者身份覆盖（优先于 `.developer` 文件；常量间接读取，定向守护） |
| `SPECRUNE_CONTEXT_ID` | `internal/specrune/paths.go` 常量，`internal/cli/session.go` 读取 | propagate | 显式会话覆盖；扩展逐命令注入（req:cli-contract#env-extension-side-notes），Claude 事件桥经 CLAUDE_ENV_FILE 导出；优先于原生变量（req:codex-host#codex-session-injection），子代理继承后供 parentSession 检测 |
| `SPECRUNE_PLATFORM` | `internal/specrune/platform.go` | propagate | 平台检测覆盖（优先于 `*_PROJECT_DIR` 探测）；会话身份一致性依赖它跨进程透传 |
| `SPECRUNE_AUTO_UPDATE` | `internal/cli/autoupdate.go`、`plugins/opencode/src/plugin.ts`、`plugins/pi/src/extension.ts` | propagate | `=0` 关闭项目安装自动跟随升级；Go 触发点与宿主提示都读。升级子进程由触发点固定写入 `0`，安装器再调 CLI 时不会递归（req:cli-commands#auto-update-contract） |
| `SPECRUNE_LAUNCHER` | `internal/specrune/installchannel.go` | propagate | npm 启动器注入的安装渠道信号（`npm/cli/lib/launcher.js`，req:backend/npm-distribution#launcher-contract）：`upgrade` / `init` / `doctor` 据此识别 npm 安装；显式信号优先，`/node_modules/` 路径兜底 |
| `SPECRUNE_BIN` | `plugins/pi/src/extension.ts`、`plugins/opencode/src/plugin.ts` | ts-side | 两个平台的扩展/插件定位 CLI 二进制（开发期覆盖）；两个宿主都用它拉起 `hook-serve` 子进程（每次调用现开进程，req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache）——唯一的二进制定位入口 |
| `SPECRUNE_PLUGIN_DEBUG` | `plugins/opencode/src/plugin.ts` | ts-side | `=1` 时把桥的启动/注入关键节点打到宿主 stderr——插件唯一的观测口 |

#### 宿主原生与测试专用

| 变量 | 读取点 | 分类 | 继承语义与备注 |
|---|---|---|---|
| `CODEX_THREAD_ID` | `internal/specrune/active.go` 原生身份表、`internal/cli/dispatch.go` 冲突防绕过 | host-native | Codex shell 原生会话身份；只作为当前调用身份信号，不借给子代理推断父任务。严格派发在身份解析冲突时仍须拒绝，见 req:codex-host#codex-dispatch-consistency；测试主动隔离宿主值 |
| `MEM_CASE_CORPUS` | `internal/mem` 测试 | test-only | 大小写折叠语料路径 |
| `MEM_TIME_CORPUS` | `internal/mem` 测试 | test-only | 时间戳语料路径 |
| `MEM_ALLOW_ANY_TZ` | `internal/mem` 测试 | test-only | 放开时区严格断言 |
| `MEM_UTF8_CORPUS` | `internal/mem/utf8lossy_test.go` | test-only | UTF-8 对拍语料路径，未设置则跳过 |
| `GITHUB_TOKEN` / `GH_TOKEN` | `internal/cli/upgrade.go` | propagate | `upgrade` 的可选 GitHub 令牌（req:cli-commands#upgrade-behavior-contract）：`GITHUB_TOKEN` 优先，`GH_TOKEN` 兼容 gh CLI 约定；私有仓阶段必需（req:cli-commands#upgrade-known-limits），泄漏进测试无副作用（upgrade 测试直接注入 deps，不读真环境） |
| `*_PROJECT_DIR`（`PI_`/`ZCODE_`/`CURSOR_`/`CODEBUDDY_`/`FACTORY_`/`GEMINI_`/`QODER_`/`KIRO_`/`COPILOT_`/`TRAE_`/`OPENCODE_`/`GROK_`/`KIMI_CODE_`/`CLAUDE_`） | `internal/specrune/platform.go` `platformProjectEnv` | host-native | 各宿主声明项目根的原生变量，常量间接读取（定向守护钉住 `PI_PROJECT_DIR` / `CLAUDE_PROJECT_DIR`）；表序敏感：`CLAUDE_PROJECT_DIR` 被多家宿主当兼容别名，必须最后检查 |
| `HOME` / `APPDATA` / `XDG_DATA_HOME` | `internal/mem` | host-native | 平台数据目录定位 |
| `OPENCODE_DB` / `DEVIN_DB_PATH` / `PI_CODING_AGENT_DIR` / `PI_CODING_AGENT_SESSION_DIR` | `internal/mem` | host-native | 第三方会话库定位 |
| `DSH_HOME` | `internal/specrune/skillsinstall.go`（DSH 额外技能目录缺省 `$DSH_HOME/skills`） | host-native | DSH 桌面宿主的数据根；`skills install/remove/status --adapter dsh` 在未传 `--skills-dir` 时用它定位额外落点，不猜路径 |

已移除变量的登记行不再在此留档：读取点随功能删除时，登记行一并删除（不留「曾存在」
记录），删除记录在 git 历史与对应任务里。

### 扩展侧备注（ts-side） {#env-extension-side-notes}

- `index.ts` 在子代理 `context.compile` 路径上以 `{...process.env, SPECRUNE_REPO: root}`
  全量透传拉起 CLI——这意味着**新增任何 strip-in-test 变量时，剥离必须发生在 Go 测试侧**，
  扩展无法逐项过滤。
- **两个宿主共用同一座 stdio 桥**：扩展 / 插件**每次调用都 spawn 一个新 `specrune hook-serve` 子进程**（req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache），
  按 `SPECRUNE_BIN` 定位（与 req:cli-contract#env-contract-table 同一条目）。
- OpenCode 插件（`.opencode/plugins/specrune.ts`）读取的项目自有变量：
  `SPECRUNE_BIN`、`SPECRUNE_REPO`、`SPECRUNE_PLUGIN_DEBUG`。
  TS 侧没有类型检查，错名会静默失效（插件曾把前两者写成 `SPEC_RUNE_BIN` /
  `SPECRUNE_REPO_ROOT`，两个覆盖入口形同不存在），因此由 req:cli-contract#env-guard-mechanism 的第 3 条守护。
- 会话身份通过 shell 命令前缀注入（变量名必须是 Go 侧权威名
  `SPECRUNE_CONTEXT_ID`），且**两个 shell 工具都要拦**：
  POSIX 上 `bash` 用 `export SPECRUNE_CONTEXT_ID=...`，Windows 上 pi 的
  shell 工具叫 `powershell`，用 `$env:SPECRUNE_CONTEXT_ID = '...'`。
  读取端与宿主侧都只用权威名。
  曾只拦 bash 且把变量名写成与权威名不符的名字（CLI 从不读取），
  两条断裂叠加，Windows 上 task start/finish 全部降级——由
  `TestPiExtensionSessionBridge` 钉住。子会话继承它，扩展用
  「宁漏关不误关」的启发式判定子会话，是子会话就跳过工作流注入与派发指引
  （req:subagents#host-dispatch-detection）。

### 守护机制 {#env-guard-mechanism}

`env_contract_test.go`（`internal/cli` 包）：

1. 扫描 `core/` 全部 `.go` 源码的 `os.Getenv("…")` / `os.LookupEnv("…")` 字面量，
   出现契约表之外的变量名即失败，报错指引先补表再新增读取；
2. 定向内容检查常量间接读取点（`SPECRUNE_DEVELOPER` / `SPECRUNE_CONTEXT_ID` 等），
   防止常量改名后静默逃出契约；
3. 扫描两份插件 TS 资产（`plugins/pi/src/extension.ts` / `plugins/opencode/src/plugin.ts`）的
   `process.env` 读取，项目自有前缀（`SPECRUNE_` / `SPEC_RUNE_`，后者是防错名写法）
   必须登记在 req:cli-contract#env-contract-table；宿主 OS 变量不在此列。

## CLI 用法自发现契约 {#cli-self-discovery-contract}

### 背景 {#cli-discovery-background}

本工具的主要调用者是 agent，靠「试一下 + 读报错」自我纠错。2026-09-26 实录：agent
凭记忆调用不存在的 `specrune task record`（`session record` / `task finish` /
`task set-meta` 的记忆混合体），随后用 `specrune task --help` 求证，得到
「未知的 task 子命令: --help」——自我纠错的唯一通道是死胡同。彼时 task 与 daemon
是仅有的两个没有帮助路径的命令组（channel / mem 均已支持）。

同日第二批实测：盲区不止组级一处——根帮助缺失 `platforms` 与 `workflow` 条目、
task 组段落漏 `set-base-branch`、`snapshot` / `repo` / `subagent` 的 `--help`
落进「未知的 X 子命令」死胡同、`context --help` 把 `--help` 当参数吞掉直接执行、
根帮助没有「意图 → 命令」路由、根级别名（`tasks` / `spec` / `snapshots`）未
文档化。本批全部转为契约（req:cli-contract#cli-discovery-contract、req:cli-contract#root-help-contract）。

### 契约 {#cli-discovery-contract}

- 每个多子命令组（现存的 `task` / `mem` / `snapshot`；channel 已随
  req:scope#what-is-in-scope 移除，**`daemon` 与 `repo` 已于 2026-09-27 随守护进程与仓库注册表删除**，
  见 req:architecture#daemon-rpc-retired / req:cli-commands#stale-repo-prune 墓碑；**`subagent` 已于 2026-09-28 随看板子代理表一并删除**
  ——`subagent.list` 恒空集、无生产者，裸调用等价 list 这条捷径没有内容可列，
  见 req:architecture#bridge-degradation-contract 看板侧）必须支持 `help`、`-h`、`--help` 位于子命令位：打印该组用法到
  stdout，退出码 0。help 是隐式子命令，不计入各组子命令清单（与 parity_test 既有
  约定一致）。
- 帮助路径不得触发执行：位于帮助位的帮助令牌（`help` / `-h` / `--help`）只打印
  用法，绝不执行命令本体。`task` / `snapshot` / `session` 的全部已知子命令也支持
  `-h` / `--help`，以及子命令之后单独一个裸 `help`，均复用组帮助、退出码 0，且
  短路早于仓库定位、取数与必填参数校验。`--` 之后的 token 和选项的值仍是
  数据，不因恰为 `help` / `--help` 而变成帮助请求。`mem` / `context` 也在选项
  位识别帮助令牌。
- 未知子命令报错（UsageError，退出码 2）必须附该组完整子命令清单，使一次报错
  即可完成自我纠正，无需再敲一次裸命令。
- 裸调用组名（如 `specrune task`）保持既有行为：usagef 报错并列出清单（退出码 2）。
  `mem` / `snapshot` 裸调用等价于 list，是既有高频捷径，不属于帮助路径，维持不变。
- 单子命令族的帮助路径与组帮助对齐：`context` 的 `help` / `-h` / `--help` 打印用法、
  退出码 0。`session` 已是双子命令族（`record` + `log`，req:sessions-memory#workspace-session-journal-read）：
  其帮助路径按上文多子命令组条款兑现——退出码 0 且输出覆盖全部子命令，`TestSessionHelpListsBothSubcommands` 钉住。
- 帮助文本与子命令清单的一致性由测试锁死：清单加项而帮助漏改必须变红。
- 已实现（有读点）的选项必须登记进所在命令的帮助（2026-10-06 补登记与别名
  清除的裁决记录见 req:cli-commands#option-registration-cleanup）：帮助查不到的选项等于不存在，而读点让它真生效——
  两侧不一致是 req:cli-contract#cli-self-discovery-contract 契约的盲区。

### 非目标 {#cli-discovery-non-goals}

- 不做「你是不是想要」近似建议（编辑距离 / 前缀匹配）——清单本身已是最短纠错路径。
- 不维护逐子命令的独立帮助文案；`task create --help` 等入口返回组级帮助，
  由同一份文案列出全部子命令与参数形态。
- 不改顶层 `specrune help`；帮助详细文本与顶层汇总段并存不抽公共
  （mem 帮助同此先例）。

### 守护机制 {#cli-discovery-guard}

`internal/cli` 帮助一致性测试（help_test.go）：全部多子命令组的 `help` / `-h` /
`--help` 退出码为 0 且输出覆盖各自清单全部子命令；`task` / `snapshot` / `session` 的子命令
帮助用生产清单逐条验证，并覆盖无项目、缺必填参数、`--` 和参数值为帮助词的边界。
任一组用清单外的名字调用时，
报错文本必须包含该组全部子命令名；根帮助测试覆盖全部根命令名、根级别名与意图
路由段（req:cli-contract#root-help-contract）。

### 根帮助契约 {#root-help-contract}

根帮助（`specrune` 裸调用 / `help` / `-h` / `--help`）是 agent 从零起步的唯一
入口，必须自洽、防漂移：

- 覆盖全部根命令：`init` / `context` / `inject` / `packages` / `specs` / `task` /
  `session` / `mem` / `snapshot` / `skills` /
  `update` / `uninstall` / `ablate` / `restore` / `platforms` / `workflow` /
  `version` / `help`，与 cli.go 的分发 switch 一一对应；**清单与帮助两侧必须同步**。
  实录：`platforms` 与 `workflow` 在 switch 有分支、根帮助却无条目，agent 从根帮助
  出发看不到它们。
- 任务组段落覆盖 task 全部子命令（实录：漏 `set-base-branch`）。
- 文档化根级别名：`tasks` → `task list`、`spec` → `specs`、`snapshots` →
  `snapshot`。
- 含意图路由段：常见「我想做 X → 用哪条命令」速查，放在用法之后、分组清单
  之前；每条映射必须指向真实存在的命令形态。
- 一致性由清单驱动的根帮助测试锁死（根命令名 + 任务组段落 + 别名 + 意图路由
  条目）。

---

## 技能安装、scope 与禁用契约 {#skills-contract}

- `specrune skills` 的四个子命令是 `install` / `remove` / `status` / `migrate`；
  `--adapter` 只接受宿主适配器标识 `opencode` / `pi` / `claude` / `codex` / `dsh`，
  不是 OS / 机器名；OS 二进制包（`specrune-windows-*`）不是安装器。
- `--scope` 默认 `global`；`project` 要求目标目录已有 `.specrune/`。`migrate` 的
  `--scope` 是目标 scope，源是另一侧，且不接受 `--adapter`。
- `--json` 稳定字段：`adapter` `scope` `sharedRoot` `extraRoots[]` `created[]`
  `updated[]` `skipped[]` `removed[]` `warnings[]`；migrate 另有 `moved[]` `kept[]`。
  数组字段即使为空也必须是 `[]`，不能是 `null`。
- 退出码沿用全局契约：`0` 成功、`1` 执行/环境错误、`2` 用法错误。
- 清单是所有权记录：项目 `.specrune/.state/skills.json`，全局
  `~/.agents/skills/.specrune-managed.json`；只删/覆盖清单内且哈希匹配的文件，
  用户改过的保留并告警，`--force` 才删/覆盖。旧项目没有技能清单时，项目
  `.specrune/.template-hashes.json` 里的同名条目是兼容基线；覆盖用户改动前
  把原文件备份为 `<文件名>.bak`。
- `migrate` 先写目标 scope、后删源清单内哈希匹配的文件；源清单与目标都为空时明确报
  「没有可迁移的受管技能」，不写盘；同方向重跑时目标已受管，按成功报告无需迁移。
  反向迁移与重跑收敛。
- 同一宿主 global / project 互斥；`init` / `update` 检测到两处都有受管技能时只
  提示迁移，不自动搬。
- 禁用判据：`not isDir(root/.specrune) or exists(root/.specrune-disabled)`；只影响
  自动注入与宿主插件，显式 CLI 命令照常可用；`doctor` 报告 `disabled` 与原因。
- `update` 的 rename-dir 迁移自动清理 `.agents/skills` / `.claude/skills` / `.pi/skills`
  下未改动的 `specrune-spec-bootstrap` 旧副本（目标已存在时只删源、不改目标）；
  用户改过的副本保留并报告，`doctor` 对 `.claude/skills` / `.pi/skills` 的残留副本告警。
- `specrune-setup` 仅显式调用：Claude / Pi / OpenCode 用
  `disable-model-invocation`，Codex 用 `agents/openai.yaml` 的
  `policy.allow_implicit_invocation: false`，DSH 以正文首行规则兜底。
- CLI 二进制全局唯一：`project` 安装不把 CLI 复制进项目；插件 hook 指向全局 CLI
  （npm 解析路径或 PATH 回退）。`doctor` 报告当前 CLI 与项目 `.specrune/.version`
  的版本差；插件注入二进制的版本由各安装器 `status` 报告（`doctor` 不执行外部二进制）。
- `doctor` 检测宿主私有全局技能目录（`~/.codex/skills` / `~/.pi/agent/skills` /
  `~/.config/opencode/skills` / `$DSH_HOME/skills`）中的同名 `specrune-*` 副本；
  只告警，不自动删除用户文件。

## 自动提交的如实报告 {#ipc-payload-autocommit-reporting}

`autoCommitArchive` 曾对 `session_auto_commit: false` 静默返回成功、CLI 打印「✓ 已自动提交」
而实际什么都没提交。**这是报告层缺陷（谎报），与传了多少层无关——进程内一样会谎报**，
故必须原样保留并改写为进程内契约。代价不是崩溃，而是「工具说的」与「盘上的」不一致，
后续决策建立在假报告上。

### 契约 {#ipc-payload-contract}

- `Committed` 只有在 `git commit` 真实成功时才可为 true。以下情形都按
  「未提交」报告：配置禁用自动提交、用户显式 `--no-commit`、无需提交
  （无暂存变更）、提交失败且源目录从未被跟踪。
- add / commit 的 pathspec 按存在性与跟踪态过滤（可选工件如
  `tasks/index.md` 未生成、源目录从未被跟踪都不致命），不因单个
  pathspec 不匹配而整体失败。
- 未提交且非用户显式选择（`--no-commit`）时，CLI 输出如实说明，
  文案不预设原因；「✓ 已自动提交」文案保留给真实提交。

### 守护机制 {#ipc-payload-guard}

- `internal/cli` 侧端到端测试直接断言「`task create --no-start` 不产生任何会话指针、
  `--force` / `--meta` 落到 task.json」——覆盖同一条语义的唯一真实路径（旧的两跳断言
  只证明「传过去了」，它直接证明「落对了」）。
- `internal/cli` 的 set-status 端到端测试公共入口设置
  `t.Setenv("SPECRUNE_CONTEXT_ID", "")`，
  隔离 pi 等宿主注入的会话身份，`go test` 在任何 shell 里稳定全绿。

---

## CLI 交互样式体系 {#cli-interaction-style}

### 背景 {#cli-style-background}

2026-09-27 基线实测：全 CLI 零 ANSI 颜色，根帮助是约 90 行同权重纯文字；反馈仅靠
零散 `✓`；交互组件两套各自为政（init 的 raw 模式勾选框与 prompt.go 的逐行读单选，
按键约定、重绘与降级语义互不一致）。specrune 的输出是人与 AI 代理共用的界面，人
每天数十次扫读每一条输出，视觉层次直接决定扫读成本。经三方向真实视觉稿评审
（ISOTYPE 版画 / gh 工作日志 / Geist 仪器，稿件存于任务 09-27-cli），选定 ISOTYPE
方向：有限套色、一色一义、符号阵列表数量、平涂无装饰。

### 契约 {#cli-style-contract}

- **样式基建**：新建 `internal/ui` 包作为唯一样式出口，`charm.land/lipgloss/v2`
  为唯一样式依赖（req:engineering#dependency-selection）。业务代码不得手写 ANSI 转义（原 `misc.go` 的
  原地重绘已随交互组件迁入该包）。
- **色彩语义绑定（一色一义，绝不复用）**：正文（默认）、强调（bold，不加色）、
  活动/accent（进行中、命令、光标）、成功（✓、completed）、注意（警告、高优先级）、
  错误（✗、错误标签）、弱化（元数据、占位符、注记）。每个语义域至多一个色相；
  弱化用 dim/bright-black，不算新色相。深浅终端背景用自适应色值对，对比度 ≥4.5:1。
- **输出语法**：结构靠字重、缩进、空行表达，不引入框线；颜色只落在数据语义上
  （状态、结果、优先级），不落在结构上；进度译成符号阵列（1 ■ = 1 项子任务；
  任务级完成度由子任务派生），不用放大字号/变色表达数量。
- **反馈行语法**：成功 = 绿色 ✓ + 默认色文本 + 关键实体名 bold；错误 = 红 ✗ +
  整行红，半角「错误: 」作前缀锚点（与既有文案一致——统一的是符号与色彩，
  不改既有标点）。全部输出点统一走该语法，禁止自造格式。
- **符号系统**：unicode 终端安全集（✓ ✗ > ● ■ □ 等），关键符号必须携带
  ASCII 回退映射（具体映射表见任务 09-27-cli 的 design.md），目标终端不支持
  unicode 时符号退化为对应 ASCII 前缀。
- **降级矩阵（硬要求）**：stdout 非 TTY（管道/重定向/钩子注入，req:cli-contract#env-inheritance-contract 场景）输出
  零 ANSI 转义，纯文本可读；`NO_COLOR` 环境变量（no-color.org 惯例）置位时零
  ANSI，层级由字重、缩进、符号形状完整承载；`--json` 机器输出逐字节不变，样式
  层禁止接触。
- **帮助页**：req:cli-contract#cli-self-discovery-contract 的全部文本内容（命令名、别名、意图路由、参数形态）不变；
  样式只作视觉叠加（bold 节标题、弱化次要 token、双列对齐）。帮助一致性测试
  断言前剥离 ANSI 转义后比对。
- **交互组件（2026-09-27 修订）**：多选勾选框与单选列表统一收进 `internal/ui`，
  用 Bubble Tea 生态的 `charm.land/huh/v2` 表单实现（`MultiSelect` / `Select`），
  主题用本仓色板定制（`huh.ThemeFunc`，见任务 09-27-cli 的 design.md §5）——
  **不自研输入循环**。细则：2026-09-27 实测自研 raw 重绘与逐行读单选手感
  明显劣于成熟 TUI 组件，而自研输入循环还要自己承下光标/宽度/终端状态的长尾。
  非交互 stdin 的降级语义不变，但**判定必须发生在构造表单之前**：勾选框由
  调用方报错取消、单选返回 -1 由调用方兜底，**绝不把 Bubble Tea 程序交给
  管道运行**（它会接管终端）。不进入备用屏（inline 渲染）。交互样式与输出
  样式共用同一套色板。

### 非目标 {#cli-style-non-goals}

- 不改命令语法、命令名与参数形态（req:cli-contract#cli-self-discovery-contract 契约原样）。
- 不做全屏 TUI：交互组件 inline 渲染，不进入备用屏、不做常驻界面或进度条动画。
  （Bubble Tea 运行时本身随 req:cli-contract#cli-style-contract 修订引入，仅用于一次性问答。）
- 不追求 TrueColor 精确品牌色——ANSI 语义码为主，颜色由终端主题最终呈现。

### 守护机制 {#cli-style-guard}

- 非 TTY 与 NO_COLOR 回归测试：关键子命令输出在重定向下逐字节无 `ESC[` 序列。
- `--json` 输出快照不变测试（既有契约测试延续）。
- 帮助一致性测试（req:cli-contract#cli-discovery-guard）增加「剥离 ANSI 后比对」口径，继续锁死内容。
- ui 包单测：语义域→ANSI 码映射、符号 ASCII 回退表、子任务阵列渲染
  （含 0、部分、满、越界、无子任务边界）。


---

## `task validate` 的退出码契约 {#task-validate-exit-code}

### 背景：house rule 早就有，缺的是需求规格的号与一次兑现 {#task-validate-background}

`task validate` 的退出码语义**在本文件里从未被定义过**（`rg "validate" 需求规格
| rg "退出码"` 零命中）。但**别把它记成「没人要求过」**——2026-10-05 的全仓代码审计
（`44bc562`）已在 `.specrune/spec/backend/cli-command-surface.md` 里把这条 house rule 列为
**必测项**（「凡有 `--json` 的命令，两侧退出码必须相同」），**点名 `task validate` 是反例**，
并记进了该文件的「疑似缺陷」与「待裁决」两处表。定性因此是**已定义、已点名、尚未修**，
不是契约缺位。本节做的事是：给需求规格补上号，把 house rule 连同理由写全，并兑现它。

修复前 `taskValidate` 两条路径各写各的：文本侧返回 `&silentExit{code: 1}`，json 侧直接
`return a.printJSON(...)`——后者对「有 problems」也拿退出码 **0**。

同族的 `specs --check` 早有明文（req:consistency#check-command-surface：「发现悬空引用 = 1；干净 = 0；用法错误 = 2」），
代码里 `core/internal/cli/context.go` 的 `specsCheck` 两侧都返回 `silentExit`，且该函数
上方有一段注释把**理由**写下来了（见 45.3）。**`specs --check` 是同族先例**——两条都是
闸门命令，同一仓库里一条两侧一致、一条只有一侧，不一致的那个没有理由。

### 故障形态要说准 {#failure-mode-precision}

修复前 `--json` 路径**不是「没人看得见的失败」**：载荷里带着 `"ok": false`，
`problems` 数组逐条列出，判定信息一字未吞。真实故障是**退出码与载荷互相矛盾**——
读退出码的消费者（CI 步骤、脚本的 `if`）得到「通过」，读载荷的消费者得到「不通过」。
两个通道对同一份事实给出相反答案，而矛盾的那一侧恰好是**唯一**机器可读的那个。

同理，**这不是当前正在静默失效的闸门**：仓库的 CI 工作流里没有任何步骤运行
`task validate`。把它记成「CI 闸门在漏」是夸大——真问题是**一个闸门命令的退出码语义
无人定义，且与同族命令不一致**，等有人把它接进 CI 时，缺陷就变成了真的。

### house rule：退出码与输出形态无关 {#house-rule-exit-code}

> **一条命令的退出码必须只取决于「判定结果」，与「输出形态」无关。`--json` 也不例外。**

理由：退出码是 CLI 对 agent 与脚本的**唯一机器可读契约**（req:cli-contract#cli-discovery-contract 一次报错即可自我纠错）。
`--json` 换的是**载荷的编码**，不是**判定的内容**——让 `--json` 顺带把判定结果从退出码
里抹掉，等于让同一个问题在两条通道上得到相反答案，而矛盾的那条通道没有任何报错会提醒
你。消费方不会因为「退出码是 0」去回头解析载荷，它只会认为闸门放行了。

**这条规则的形状照 `specsCheck`**（`core/internal/cli/context.go`）：先算出 `code`
（`len(problems) > 0 ? 1 : 0`），json 分支打印完载荷后判 `code != 0` 才返回
`&silentExit{code}`，否则返回 `nil`——**「有 JSON 输出」不等于「有非零退出码」**，这两件事
正交，混起来正是原缺陷的形状。

### 契约 {#task-validate-contract}

`specrune task validate <任务> [--json]`

| 条件 | 退出码 | `--json` 载荷 | 文本形态 |
|---|---|---|---|
| 无 problems | **0** | `{"ok":true,"problems":[]}` | `校验通过` |
| 有 problems | **1** | `{"ok":false,"problems":[...]}`，清单**逐字保留** | 逐条列出 + 首行计数 |
| 缺任务引用 | **2** | — | `UsageError` |

**载荷与退出码同时正确**：有 problems 时 json 侧返回 1 **且**载荷必须完整输出，
`silentExit` 的语义不变（§「结果已输出、只需退出码」，`core/internal/cli/cli.go` 的
退出码映射第 7 条）——它**零打印**，正是为了避免把清单再渲染成一遍错误噪声。
反过来，无 problems 时 json 侧返回 `nil`（退出码 0），**不得**因为「有 JSON 输出」
而误当成「有退出码」。

**用法错仍是 2**：缺任务引用在 `requireRepo` 之前判（`error-handling.md` 的顺序契约），
与本节无关，未改动。

### 测试判据：断言退出码，不是断言输出形态 {#exit-code-test-criteria}

四个格子**逐格一条断言**——「有/无 problems」两态 × 「`--json`/文本」两形态：

| 格 | 断言 |
|---|---|
| 有 problems × `--json` | 退出码 **1**，且载荷完整（`ok:false` + problems 非空） |
| 有 problems × 文本 | 退出码 **1** |
| 无 problems × `--json` | 退出码 **0** |
| 无 problems × 文本 | 退出码 **0** |
| 缺任务引用 × 两种形态 | 退出码 **2**（`error-handling.md` 的三个断言点） |

**为什么必须逐格列全**：一组同族断言漏改时，只测其中一条（或只测一种形态）的测试
**必然全绿**——漏改的正是没被断言的那条。判据是「**同一份 problem 集合下两侧退出码
一致**」，不是「`--json` 能跑通」。断言点取退出码而不是输出形态，是因为输出形态是
载荷的**表现**，退出码才是**契约**——`cli-command-surface.md` 的「必测项与断言点」
一节把这条列为硬要求，同一条命令历史上恰好就是被它抓住的（见 45.1）。

最后一行不是凑数：house rule 对**用法错**同样成立，`--json` 不能把「缺任务引用」从
2 降级成 1。它按 `error-handling.md` 的**三个断言点**逐个断言（`*UsageError`、
`App.Run` 退出码 2、用例跑在 **Cwd 无 `.specrune`** 的 App 上），第三条才是「顺序契约」
的判据——`requireRepo` 抢答时退出码是 1，用例照样跑完，只是拿到错的码。

### 不做 {#task-validate-not-done}

- 不改 `silentExit` 的语义（`core/internal/cli` 退出码映射第 7 条不变）；
- 不给 `task validate` 加新参数、新载荷字段（`ok` / `problems` 两个键维持原样）；
- 不动其他命令的退出码；
- **不改 CI 门禁范围**——PR 门禁跑的是 `task pr`（`lint` / Go 全量 / npm / 插件 / 构建），
  `task validate` 的退出码改动不需要为它新增步骤，不在本节范围。
