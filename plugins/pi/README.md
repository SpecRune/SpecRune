# specrune-pi

SpecRune 的 Pi Agent 宿主扩展与安装器。

## 选择安装入口

Pi 原生包提供扩展、三个命令模板和 Pi 专用的 `specrune-goal` 技能。需要同时部署共享技能和子代理角色时，使用下方的 npx 安装器。两种入口共用 `src/extension.ts`，都需要能找到独立的 SpecRune CLI。运行时依次检查 `SPECRUNE_BIN`、PATH、安装器记录的路径和兼容的平台包。原生包不会安装 CLI 或初始化项目。

### Pi 原生包

在 Pi 1.6.0 上，可以把已核对来源的 npm 制品解包后交给 Pi。下面以解包目录 `./package` 为例。只选择所需的范围。

```bash
pi install ./package -l
pi remove ./package -l
```

以上分别是项目安装和回滚。个人全局安装与卸载省略 `-l`。请使用安装时的同一来源，变更后重新启动 Pi 或执行 `/reload`。Pi 自己管理包声明，未信任的项目可能拒绝安装或只保存声明。扩展不会替用户授予信任。在 Pi 能明确报告项目未受信任时，全局扩展也会停止注入和工作流记录。

在已有 SpecRune 项目中，原生入口可使用已装的共享技能。缺少技能时，可按所选范围单独执行 `specrune skills install --adapter pi --scope project` 或 `--scope global`。角色文件位于包内的 `agents/`，需由相应的子代理扩展读取。用 Pi 移除原生包不会卸载另行安装的技能或 npx 受管副本。

### npx 安装器

安装器会定位 CLI，并把可用路径写入受管安装。需要补装 CLI 时，只有交互式安装可以执行全局安装。非交互环境会显示安装命令并以非零状态退出。

默认按项目安装（`<项目>/.pi/`）：

```bash
cd <项目>
npx specrune-pi install --developer 你的名字
```

global 模式用 `-g`，装一次所有项目共用（技能在 Pi 原生 `~/.pi/agent/skills/`）：

```bash
npx specrune-pi install -g
```

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-pi status`、
`npx specrune-pi uninstall`。想把安装器常驻时，
`npm i -g specrune-pi && specrune-pi install` 是等价做法，之后可以直接用 `specrune-pi`。

### 安装模式与四宿主矩阵

`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**。技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 插件只支持 global，但技能支持 project。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `codex` | `specrune-codex` | ✓ | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | ✓（技能） |

本适配器是 `pi`，两种 scope 都支持：

- **project**（默认）：`.specrune/`、`.agents/skills/` 与 `.pi/` 都在项目内。
- **global**（`-g`）：项目里只有 `.specrune/`，技能在 `~/.pi/agent/skills/`。

Windows 完整示例（PowerShell）：

```powershell
cd C:\path\to\project
npx specrune-pi install --developer "你的名字"
```

共享技能由 CLI 统一安装：`specrune skills install --adapter pi --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入。

安装器写入四类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `extensions/specrune/index.ts` | `~/.pi/agent/extensions/specrune/` | 逐轮注入与子代理派发 |
| `agents/specrune-*.md` | `~/.pi/agent/agents/` | implement / check / research 子代理的角色定义；由子代理扩展读取，Pi 本体不内置子代理 |
| `prompts/specrune-*.md` | `~/.pi/agent/prompts/` | `/specrune-start` 等命令；薄指针，正文在技能里 |
| `skills/specrune-goal/SKILL.md` | `~/.pi/agent/skills/specrune-goal/` | Pi 专用 Goal 操作说明，由本插件管理 |

Pi 自动发现宿主目录下的 `extensions/`、`prompts/` 和 `skills/`（项目级 `.pi/` 同理），不需要在
配置里登记。`agents/` 不由 Pi 本体读取——Pi 不内置子代理，角色
文件由用户另装的子代理扩展按其规则读取——同样不需要登记。

旧版安装器曾往 `settings.json` 登记两条挂载，与自动发现指向同一路径，Pi 去重后只加载
一次，留着无害；清理由新版 `uninstall` 负责。

Pi 开了 `enableSkillCommands`，技能另以 `/skill:<name>` 进 `/` 列表；正文只留一份在技能里，
避免 prompt 与技能两个入口各自升级。

## 受控 Goal

[前台命令](../../docs/goal-guard/README.md)适用于 macOS 和 Linux。`preview` 和 `status` 不占用守卫。用户同意后才建立共享记录，与已有 Codex 专用守卫互斥。已核实的当前任务可用 `--current --context-key KEY` 定位。

在 Pi 主会话中运行 `specrune task current --json`，取得当前已激活任务的 `contextKey` 和完整的 `taskRef`。可用 `/skill:specrune-goal` 查看操作说明。技能只提供指导，普通对话和工作流回执都不会启动续轮。

由用户在同一可信工作树的终端运行 `specrune-pi-goal --help`。如果未全局安装，用 `node /path/to/package/bin/specrune-pi-goal.mjs` 调用已核实来源的解包文件，或以 `npx --package=specrune-pi -- specrune-pi-goal` 为命令前缀。仅安装 Pi 扩展不会把终端命令加入 PATH。

以下示例用 `result.txt` 和项目已有的 `check.mjs` 预览。请替换为实际绑定、允许修改的文件和已经检查过的验证命令。

```sh
specrune-pi-goal preview --context-key pi_EXAMPLE --task .specrune/tasks/01-01-example \
  --file result.txt --verify '["node","check.mjs"]'
```

核对任务、文件、验证命令和模型后，将 `preview` 换成 `run` 并在终端确认。只按需添加 `--commit`、`--finish` 和 `--archive`，归档需要同时授权完成。前台驱动会按许可推进，保留运行号。用 `specrune-pi-goal status --current --context-key KEY` 查看进度、找回运行号。同一绑定可用 `resume --current --context-key KEY` 按 `requiredFlags` 补充原参数。在受信项目中用 `--verify @verify.json` 可复用验证配置。撤权和按任务引用接续要带原 `--run`。复审后恢复到收尾会先复验，详见[交付物与恢复说明](../../docs/goal-guard/README.md)。结果不明时先核实，避免重复执行。

每步调用独立的 Pi 非交互会话。Pi 1.6.0 在该路径不保存会话、不加载扩展、项目上下文或 MCP，也不启用工具。`--offline` 仅禁用启动时联网。任务材料与指定文件仍会交给用户配置的默认模型，可能产生费用。需要扩展提供的模型在此路径不可用。验证命令由本地驱动执行，请只选自己信任的命令。

## 命令

用法以 `specrune-pi --help` 为准。没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade`
在升完 CLI 后经 npx 重装本安装器；手动升级是带上版本号重跑安装命令
（`npx specrune-pi@<版本> install`）。

## 从项目级旧装配迁移

旧版 `specrune init --pi` 会写 `<项目>/.pi/`。新版扩展通过 Pi 的共享事件总线识别同一轮加载中的副本。旧版没有这项约定，混装时仍可能重复注入。迁移前请先确认每份文件的来源。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.pi/extensions/specrune/index.ts`、`.pi/agents/specrune-*.md`
与 `.pi/prompts/specrune-*.md`；`.pi/settings.json` 里本工具的扩展与 prompts
挂载由新版安装器的 `uninstall` 摘掉，其余用户配置保留。内容已改过的文件先备份再删。

## 工作流与实际加载

Pi 1.6.0 的原生包和受管副本同时存在时，扩展通过共享事件总线只注册一次。Pi 对重名模板可能提示冲突，命令列表中每个名称只保留一个。建议只保留一种入口。回滚受管安装可运行 `npx specrune-pi uninstall`，全局安装加 `-g`。切换来源后重启宿主并核对命令和上下文。

只有受信任项目中的主会话提供身份、目录和成功的 CLI 能力响应（`protocol=1`、`workflowReceipts=1`）时，扩展才报告活动和工具结果。工具开始不代表执行成功，缺少对应结果时保留未知。中止与失败分开记录。代理稳定结束或会话关闭时停止本次活动。旧 CLI 仍可注入上下文。项目禁用或 CLI 不可用时不能据安装状态判定活动。

在临时下游项目中用 Pi 1.6.0 的 `--offline --mode rpc` 验证原生和受管两种来源，分别覆盖项目和全局范围。模型响应由本机回环服务固定提供，Bash 和 CLI 实际执行。一次样例依次启动任务、查询当前任务、读取阶段 2.2、请求不存在的 9.9、执行 `exit 7`。前四次工具返回成功，只有 2.2 产生指南，最后一次失败。五次工具调用和一条最终回复共六帧模型响应，扩展未追加回合。

在源码仓库根目录可用以下命令离线重放[脱敏样例](../../npm/cli/test/workflow-receipts/pi-v1.json)。样例重映射了标识、任务名和时钟，不能据此判断当前是否活跃。读取约定见[工作流记录](../../docs/workflow-receipts/README.md)。

```bash
node npm/cli/test/workflow-receipts/replay.mjs npm/cli/test/workflow-receipts/pi-v1.json
```

## 开发

```bash
npm test
```

扩展本体是 `src/extension.ts`，由 Pi 直接加载，无编译步骤；它是 Pi 适配的权威
副本，CLI 不再 embed 平台资产。
