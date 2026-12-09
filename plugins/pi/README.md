# specrune-pi

SpecRune 的 Pi Agent 宿主扩展与安装器。

## 安装

插件包**不带** CLI：整机共用一份全局 `specrune`，
安装器把它的绝对路径注入到生成的扩展里，运行时不再依赖 PATH；机器上没有时
安装器当场 `npm i -g specrune@<本包版本>` 补上（非交互环境不装，打印安装命令并
以非 0 退出）。运行时从扩展目录向上找最近的 `.specrune` 读本机 CLI 路径，取不到再找
项目 `node_modules` 里的平台包（迁移期兜底，下个大版本删除），最后回退 PATH。

默认按项目安装（`<项目>/.pi/`）：

```bash
cd <项目>
npx specrune-pi install --developer 你的名字
```

global 模式用 `-g`，装一次所有项目共用（技能在 `~/.agents/skills/`）：

```bash
npx specrune-pi install -g
```

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-pi status`、
`npx specrune-pi uninstall`。想把安装器常驻时，
`npm i -g specrune-pi && specrune-pi install` 是等价做法，之后可以直接用 `specrune-pi`。

### 安装模式与五宿主矩阵

`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，只有插件必须 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器是 `pi`，两种 scope 都支持：

- **project**（默认）：`.specrune/`、`.agents/skills/` 与 `.pi/` 都在项目内。
- **global**（`-g`）：项目里只有 `.specrune/`，技能在 `~/.agents/skills/`。

Windows 完整示例（PowerShell）：

```powershell
cd C:\path\to\project
npx specrune-pi install --developer "你的名字"
```

技能由 CLI 统一安装：`specrune skills install --adapter pi --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入。

安装器写入三类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `extensions/specrune/index.ts` | `~/.pi/agent/extensions/specrune/` | 逐轮注入与子代理派发 |
| `agents/specrune-*.md` | `~/.pi/agent/agents/` | implement / check / research 子代理的角色定义；由子代理扩展读取，Pi 本体不内置子代理 |
| `prompts/specrune-*.md` | `~/.pi/agent/prompts/` | `/specrune-start` 等命令；薄指针，正文在技能里 |

Pi 自动发现宿主目录下的 `extensions/` 与 `prompts/`（项目级 `.pi/` 同理），不需要在
配置里登记。`agents/` 不由 Pi 本体读取——Pi 不内置子代理，角色
文件由用户另装的子代理扩展按其规则读取——同样不需要登记。

旧版安装器曾往 `settings.json` 登记两条挂载，与自动发现指向同一路径，Pi 去重后只加载
一次，留着无害；清理由新版 `uninstall` 负责。

Pi 开了 `enableSkillCommands`，技能另以 `/skill:<name>` 进 `/` 列表；正文只留一份在技能里，
避免 prompt 与技能两个入口各自升级。

## 命令

用法以 `specrune-pi --help` 为准。没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade`
在升完 CLI 后经 npx 重装本安装器；手动升级是带上版本号重跑安装命令
（`npx specrune-pi@<版本> install`）。

## 从项目级旧装配迁移

旧版 `specrune init --pi` 会写 `<项目>/.pi/`。Pi 同时加载全局与项目级扩展，
两处都在会重复挂 hook、每轮注入两次。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.pi/extensions/specrune/index.ts`、`.pi/agents/specrune-*.md`
与 `.pi/prompts/specrune-*.md`；`.pi/settings.json` 里本工具的扩展与 prompts
挂载由新版安装器的 `uninstall` 摘掉，其余用户配置保留。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

扩展本体是 `src/extension.ts`，由 Pi 直接加载，无编译步骤；它是 Pi 适配的权威
副本，CLI 不再 embed 平台资产。
