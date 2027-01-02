# specrune-opencode

SpecRune 的 OpenCode 宿主插件与安装器。

## 安装

插件包**不带** CLI（不再声明 `dependencies.specrune`）：整机共用一份全局 `specrune`，
安装器把它的绝对路径注入到生成的插件里，运行时不再依赖 PATH；机器上没有时安装器
当场 `npm i -g specrune@<本包版本>` 补上（非交互环境不装，打印安装命令并以非 0
退出）。global 安装直接注入该绝对路径；project 安装保留占位符（项目文件随仓库
提交，绝对路径换台机器即失效），本机路径记在
`.specrune/.state/plugins/opencode.json` 的 `cliPath`。运行时从插件目录向上找最近的
`.specrune` 读该路径，取不到再找项目 `node_modules` 里的平台包（迁移期兜底，下个
大版本删除），最后回退 PATH。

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
插件本身不带 CLI——整机共用一份全局 `specrune`，安装器把它的绝对路径注入到生成的
插件里；机器上没有时安装器当场 `npm i -g specrune@<本包版本>` 补上（非交互
环境不装，打印安装命令并非 0 退出）。所以两条安装路径都会把 CLI 一并补齐。

项目安装用 `--dir` 指定项目根。省略时优先使用最近的 `.specrune/workflow.md` 所在项目，
其次是 Git 工作树根，最后是当前目录。`-g --dir` 指定全局配置根。

全局安装前可运行 `npx specrune-opencode status -g --json`。`otherScope` 会指出从当前目录向上
找到的最近一处同名插件、代理或技能。沿用全局安装且 `--dir` 指向项目时，从指定项目开始查。
请先核实文件归属，保留用户自己的文件。

升级时只覆盖「上次由本工具写入且没被改过」的文件；内容对不上的文件默认保留，
并在结果里列出来。确认不需要这些内容后加 `--force`，覆盖前会把原文件备份为
`<文件名>.bak`。

### 安装模式与四宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**。共享技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 插件只支持 global，但技能支持 project。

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

共享技能由 CLI 统一安装：`specrune skills install --adapter opencode --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由用户显式调用（`disable-model-invocation`）。

安装器管理以下宿主文件。项目安装时将表中的 `~/.config/opencode/` 换为 `.opencode/`。

| 文件 | 位置（global） | 说明 |
|---|---|---|
| `plugins/specrune.ts` | `~/.config/opencode/plugins/` | 逐轮注入与 shell 票据桥 |
| `agents/specrune-*.md` | `~/.config/opencode/agents/` | implement / check / research 子代理 |
| `skills/specrune-goal/SKILL.md` | `~/.config/opencode/skills/specrune-goal/` | OpenCode 专用目标技能，重跑同范围的安装命令即可补装 |

安装时若提示另一范围已有同名技能，用相同的范围参数运行 `status --json`，查看 `otherScope.root` 和 `otherScope.found`。
OpenCode 会在 `skill/` 和 `skills/` 下加载顶层的 `specrune-goal.md`，也会在这两处及其分组中加载 `specrune-goal/SKILL.md`。
安装器只管理表中列出的文件。若目标技能路径含链接，安装会在自动初始化项目前停止，`--force` 也不会绕过检查。

SpecRune 不再安装工作流命令；共享技能是唯一入口，由 OpenCode 的原生技能能力或自然语言触发。
旧版状态里登记且未改动的命令会随升级由共享安装核心按哈希删除；改过的保留并告警，`--force`
才删除，没有状态登记或同目录下用户自己的文件保持原样。

状态写在 `<配置根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/opencode.json`），记录 `{ protocol, version, cli, cliPath, files }`。
运行时插件读项目级的 `cliPath` 定位本机那份 CLI；CLI 本身不读它，它只服务安装器的卸载、重装与运行期定位。

## 用原生目标继续任务

在支持原生目标的 OpenCode 中，先用 `/goal` 查询。直接输入这条命令即可，即使显示用法或报错也不要加参数。
**`/goal status`、`/goal edit changed` 和其他新正文会替换原目标，已暂停的目标也会被替换。**

1. 确认没有已有目标后，在启用 SpecRune 并已确认、绑定任务的原会话中请助手起草目标。下面的请求只授权本地收尾。

   ```text
   加载 specrune-goal，核对工作树、会话和绑定任务。只给我一行可直接复制的 /goal 草稿，写明原任务实例、写入前的检查和停写条件。目标是按项目流程完成验收、独立复审和修复复验。只做本地收尾，不推送、不开 PR、不发布。
   ```

2. 助手会从最初核实的 `task.json` 顶层读取完整的 `instance_id`，仅在该键缺失时填 `absent`。草稿会写明任务路径，并要求每次写入前核对原绑定和实例。标识从无到有、变化或消失，以及核对失败或无法确认时，都要停写。确认后由你在原会话粘贴整行。普通开发、查询和加载技能都不会启动目标。
3. 同一目标仍在运行时，无需重复发送。用 `/goal pause` 暂停续轮，在途操作仍可能完成。中断或重启后回到原会话，用 `/goal` 核对状态。复核原绑定和已执行的操作后，用 `/goal resume` 恢复暂停的目标。用 `/goal clear` 清除目标记录。

这些命令由用户操作。OpenCode 沿用当前会话的模型和权限。交付文件时，在目标里写明相对项目根目录的路径，例如“写入项目根目录下的 `./report.txt`”。宿主显示 `complete` 后仍需按约定路径核实文件并检查项目验收结果。
任务换绑、同名重建或身份不明时，应暂停并核实。客户端缺少原生目标时仍可按普通工作流推进，技能本身不提供自动续轮。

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

## 从项目级旧插件迁移

旧版 `specrune init --opencode` 会写 `<项目>/.opencode/`。全局安装后，项目级
同名插件会与全局插件重复加载。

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
