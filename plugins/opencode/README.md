# specrune-opencode

SpecRune 的 OpenCode 宿主插件与安装器。

## 选择入口

OpenCode 2.x 使用 `id: "specrune"` 和 `setup`。原生包和受管安装共用 `src/plugin.ts`。需要同时安装命令、共享技能和子代理角色时，选受管安装。两种方式都需要能运行独立的 SpecRune CLI。

### 原生包

在已有 SpecRune 项目中，可将核对过来源的插件 tgz 解包至固定目录。将解包后含 `package.json` 的目录转换为绝对文件 URL，作为一项加入 OpenCode 配置的 `plugin` 列表。请保留其他插件和设置。例如项目的 `opencode.json` 可包含以下配置。

```json
{
  "plugin": ["file:///absolute/path/to/package"]
}
```

在 OpenCode 2.6.7 上，宿主从包的 `./server` 导出加载插件。原生入口本身不初始化项目，也不复制受管文件。请让宿主从 PATH 或 `SPECRUNE_BIN` 找到 CLI。重启宿主后按下文验证实际加载。回滚时仅移除自己添加的那一项并重启。若仍有受管安装，插件可以继续运行。

### npx 受管安装

安装器会查找 CLI。需要补装时，仅交互式的非 CI 环境允许安装器执行全局安装。其他环境会显示安装命令并以非零状态退出。运行时优先使用 `SPECRUNE_BIN`，其次是 PATH。全局安装在插件里保留本机 CLI 路径，项目安装将路径保存在 `.specrune/.state/plugins/opencode.json` 的 `cliPath`。另有旧版 npm 平台包兼容查找。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包只保留 OpenCode 的落点、模板与互斥探针。
入口命令不变：`specrune-opencode install` 仍是用户入口。共享核心与平台表
（`lib/platforms.cjs`）都由 `npm/stage.mjs` 复制进本包，仓库内是源头。

默认按项目安装（`<项目>/.opencode/`）；缺 `.specrune/workflow.md` 时安装器会先
自动调用 `specrune init --dir <项目根> --developer <名字>`：

```bash
cd <项目>
npx specrune-opencode install --developer 你的名字
```

不带子命令等价 `install`，安装前会打印本次 scope 与目标目录。

global 模式用 `-g`，装一次所有项目共用（技能在 OpenCode 原生 `~/.config/opencode/skills/`）：

```bash
npx specrune-opencode install -g
```

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-opencode status`、
`npx specrune-opencode uninstall`。想把安装器常驻时，
`npm i -g specrune-opencode && specrune-opencode install` 是等价做法，之后可以直接用 `specrune-opencode`。
回滚全局安装可运行 `npx specrune-opencode uninstall -g`。卸载前可加 `--dry-run` 查看计划。避免使用 `--force`，以免删除用户修改的受管文件。

`--dir` 可显式指定项目根；不传时按最近的 `.specrune/` 祖先 → git worktree 根 →
当前目录识别。

升级时只覆盖「上次由本工具写入且没被改过」的文件；内容对不上的文件默认保留，
并在结果里列出来。确认不需要这些内容后加 `--force`，覆盖前会把原文件备份为
`<文件名>.bak`。

### 安装模式与四宿主矩阵

建议只保留一种受管范围。OpenCode 2.6.7 对相同 ID 的多份本版插件只初始化一次，重复的命令或技能文件仍可能发生名称冲突。切换受管范围时先按原范围卸载。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**。技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 插件只支持 global，但技能支持 project。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `codex` | `specrune-codex` | ✓ | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | ✓（技能） |

本适配器是 `opencode`，两种 scope 都支持：

- **project**（默认）：`.specrune/`、`.agents/skills/` 与 `.opencode/` 都在项目内。
- **global**（`-g`）：项目里只有 `.specrune/`，技能在 `~/.config/opencode/skills/`。

Windows 完整示例（PowerShell）：

```powershell
cd C:\path\to\project
npx specrune-opencode install --developer "你的名字"
```

技能由 CLI 统一安装：`specrune skills install --adapter opencode --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由用户显式调用（`disable-model-invocation`）。

安装器写入四类文件：

| 文件 | 位置（global） | 说明 |
|---|---|---|
| `skills/specrune-goal/SKILL.md` | `~/.config/opencode/skills/` | OpenCode 专属的 Goal 操作说明 |
| `plugins/specrune.ts` | `~/.config/opencode/plugins/` | 逐轮注入、工作流回执和兼容的 shell 身份传递 |
| `agents/specrune-*.md` | `~/.config/opencode/agents/` | implement / check / research 子代理 |
| `commands/specrune/*.md` | `~/.config/opencode/commands/specrune/` | `/specrune/start` 等命令；薄指针，正文在技能里 |

`commands/specrune/*.md` 是薄指针：只点名 `specrune-next` / `specrune-finish-work` 技能与它的落位
（`.agents/skills/<name>/SKILL.md`），技能缺失时给出 `specrune skills install --adapter opencode`。
流程、闸门与提交边界只在技能里，命令不再各存一份正文。`/specrune/start` 与 `/specrune/next` 是同一入口，
前者是兼容别名。

状态写在 `<配置根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/opencode.json`），记录 `{ protocol, version, cli, cliPath, files }`。
运行时插件读项目级的 `cliPath` 定位本机那份 CLI；CLI 本身不读它，它只服务安装器的卸载、重装与运行期定位。

## 在终端使用受控 Goal

[前台命令](../../docs/goal-guard/README.md)适用于 macOS 和 Linux。`preview` 和 `status` 不占用守卫。用户同意后才建立共享记录，与已有 Codex 专用守卫互斥。已核实的当前任务可用 `--current --context-key KEY` 定位。

`specrune-goal` 技能说明如何在当前主会话核实任务，由用户在终端启动。项目安装放在 `.opencode/skills/specrune-goal/`，全局安装放在 OpenCode 配置根的 `skills/`。原生包在已启用的项目通过 OpenCode 2.6.7 的 `skill.transform` 注册同一份技能。独立的 `specrune skills install` 只处理共享技能。

在主会话中先查看 `specrune task current --json`。确认工作树、分支和已激活的叶任务后，在项目根目录运行 `specrune-opencode-goal --help`。通过 npx 安装时可使用 `npx --package=specrune-opencode -- specrune-opencode-goal --help`。先用 `preview` 核对准确的 `--context-key`、`--task`、所选文件和验证命令。用 `run` 在前台确认并启动。提交、完成和归档各自需要授权。用 `specrune-opencode-goal status --current --context-key KEY` 查看进度、找回运行号。同一绑定可用 `resume --current --context-key KEY` 按 `requiredFlags` 补充原参数。在受信项目中用 `--verify @verify.json` 可复用验证配置。撤权和按任务引用接续要带原 `--run`。复审后恢复到收尾会先复验，详见[交付物与恢复说明](../../docs/goal-guard/README.md)。遇到结果未知的操作，先检查已有结果，不要重复运行或删除状态。

每次实施、检查或修复都通过 `opencode run --standalone` 开启新会话，关闭工具和分享，使用临时工作目录，覆盖子进程的 `OPENCODE_CONFIG_CONTENT`。请先确认可信的 OpenCode 全局配置、插件和默认模型。任务资料及选择的文件将交给该模型，可能产生费用并保存在本地会话历史中。只有同一消息中带正常终态的单步文本回复会进入下一层校验。退出前台进程不会在原聊天窗口继续执行，普通插件也不会因收到事件而启动 Goal。

## 命令

```bash
specrune-opencode install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-opencode uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-opencode status    [-g | --scope global|project] [--dir <路径>] [--json]
specrune-opencode --version
```

- `-g` 等价 `--scope global`，不能与 `--scope` 同时出现。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
- `--tracker*` 只在 project 安装自动初始化 `.specrune/` 时生效，原样透传给 `specrune init`；online 需同时给 `--tracker-type` / `-owner` / `-project`。
- 没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade` 在升完 CLI 后经 npx 重装本安装器；手动升级是带上版本号重跑安装命令（`npx specrune-opencode@<版本> install`）。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 验证加载与工作流

| 检查 | 可以确认的事实 |
|---|---|
| 安装成功或 `status` 显示文件已安装 | 受管文件已写入。原生包由宿主管理 |
| 会话出现稳定上下文、易变段和工作流提示 | 插件已加载并连通 CLI 的上下文桥 |
| 同一会话执行 `specrune task start <任务>` 和 `specrune task current --json` | 当前任务与该会话的绑定 |
| 读取 `workflow.read` 的窗口 | 主会话活动、工具开始和可核对的结果 |

临时设置环境变量 `SPECRUNE_PLUGIN_DEBUG=1`，重启 OpenCode 并在已启用的项目中发送一次消息，可在宿主日志中检查 `注入 STABLE` 和 `注入易变段`。排查结束后关闭调试，分享日志前请去掉路径和会话标识。

OpenCode 1.18.13 的加载器要求旧式 `server()`。测试中它在插件加载失败时仍能以 0 退出。若日志出现相关错误，请升级至支持 `setup` 的 2.x，实测版本为 2.6.7。安装结果、进程退出码和插件列表都不能单独证明已成功注入。

工作流上报要求 CLI 在成功的上下文响应中返回 `protocol=1` 和 `workflowReceipts=1`。主会话的 shell 在单次执行环境内传递身份，命令原文保持不变。旧环境保留兼容路径，票据有歧义时不推测归属。工具执行以实际结果为准，退出 7 应记录失败。后台启动、子代理派发或进程断开都不能证明任务完成。遇到缺失结果按未知处理，断开后的活动按窗口内的到期时间失效。

在临时项目、隔离用户目录和回环固定响应服务中运行 OpenCode 2.6.7。模型回复按脚本提供，shell 和 SpecRune CLI 实际执行。原生入口的[脱敏样例](../../npm/cli/test/workflow-receipts/opencode-v1.json)依次启动任务、读取绑定、查询步骤 2.2、执行 `exit 7`。标识、任务名和时钟已重映射。在源码仓库根目录可按[只读约定](../../docs/workflow-receipts/README.md)离线验证。

```bash
node npm/cli/test/workflow-receipts/replay.mjs npm/cli/test/workflow-receipts/opencode-v1.json
```

## 从项目级旧插件迁移

旧版 `specrune init --opencode` 会写 `<项目>/.opencode/`。旧版可能使用不同入口或 ID。混装前先确认旧文件归属，以免重复加载。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.opencode/plugins/specrune.ts`、`.opencode/agents/specrune-*.md`
与 `.opencode/commands/specrune/*.md`；用户自己的插件、代理与命令不要动。内容已改过
的文件先备份再删。

## 开发

```bash
npm test
```

插件本体是 `src/plugin.ts`，由 OpenCode 以 Bun 加载，无编译步骤；它是 OpenCode
适配的权威副本，CLI 不再 embed 平台资产。
