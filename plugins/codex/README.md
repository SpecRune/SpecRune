# specrune-codex

为 Codex 安装 SpecRune 的三个 Hooks、implement / check / research 子代理和共享技能。
新装默认只在当前项目生效。多个项目共用一份配置时选全局安装。

**安装后在 Codex 的 `/hooks` 中审阅并信任三个 Hooks**。两个范围都由用户确认信任，
安装器不改写 `config.toml`。

## 安装

### 项目安装

```bash
cd <项目>
npx specrune-codex install --developer 你的名字
```

缺少 `.specrune/workflow.md` 时，安装器会先运行 `specrune init` 初始化项目。
Windows 上也可用 PowerShell 显式指定项目安装。

```powershell
cd C:\path\to\project
npx specrune-codex install --scope project --developer "你的名字"
```

### 全局安装

```bash
npx specrune-codex install -g
npx specrune-codex status -g --json
```

`-g` 等价于 `--scope global`，只安装当前用户的 Codex 配置和技能。需要启用 SpecRune 的项目，
在项目根运行一次 `specrune init --developer 你的名字`。未初始化或根目录有 `.specrune-disabled`
的项目会跳过自动注入。

### 切换范围

先在每个已安装项目级插件的仓库运行 `npx specrune-codex uninstall --scope project`，
再运行一次 `npx specrune-codex install -g`。反向切换时先运行 `npx specrune-codex uninstall -g`。
安装器只检查当前项目和用户目录。其他项目若仍保留相同的 Hooks，可能重复注入。

旧版会把 `-g` 纠正为项目安装。升级后如需继续操作项目文件，请显式传 `--scope project`，
尤其是带有 `--dir <项目根>` 的脚本。

### CLI 和安装器

两种安装范围共用全局 `specrune` CLI，安装器会把它的绝对路径写入 `hooks.json`。
机器上找不到 CLI 时，交互终端会尝试运行 `npm i -g specrune@<本包版本>` 补上。
非交互环境请先运行 `npm i -g specrune`，否则安装器报错退出，不写入宿主文件。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包只保留 Codex 的落点、模板与 `hooks.json`
键级合并。用户入口是 `npx specrune-codex install`（安装器常驻后是 `specrune-codex install`）。

通过 npx 可直接运行 `npx specrune-codex status`、`npx specrune-codex uninstall` 等命令。
`npm i -g specrune-codex` 只把安装器加入 PATH。选择用户级配置仍需运行 `specrune-codex install -g`。

### 安装模式与五宿主矩阵

同一宿主应选一种安装范围，避免重复注入和同名技能。下表 global / project 指**插件安装范围**。技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 的插件和技能都只支持 global。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | ✓ | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

## 文件位置

| 范围 | Codex 根目录 | 技能目录 | 安装清单 |
|---|---|---|---|
| project | `<项目>/.codex/` | `<项目>/.agents/skills/` | `<项目>/.specrune/.state/plugins/codex.json` |
| global | `CODEX_HOME`，默认 `~/.codex/` | `~/.agents/skills/` | `<Codex 根>/specrune-install.json` |

两个范围都在 Codex 根目录下写入 `agents/specrune-{implement,check,research}.toml`
并合并 `hooks.json`。修改 Codex 根目录不会改变共享技能目录。
`specrune-setup` 只能由用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

`hooks.json` 是混合所有权文件，安装器只增删本工具的条目（机器上那份 specrune 的
绝对路径 + `codex-hook`）：

```json
{
  "hooks": {
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 3 }] }
    ],
    "SubagentStart": [
      {
        "matcher": "^specrune_(implement|check|research)$",
        "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" codex-hook", "timeout": 30 }]
      }
    ]
  }
}
```

用户自己的其它事件、分组与顶层键原样保留。同一事件里已经有本工具组且
matcher 与模板一致时只更新命令，不重复追加；升级（路径变化）也只会替换旧
命令。结构不可控或非法 JSON 时不动文件并告警。卸载时只摘除本工具的条目，依次清理
空分组、事件和 `hooks` 键。顶层 `description` 只在仍是模板原文时删除。
项目级卸载只清理旧版留下的 `.codex/specrune/bin/specrune`（Windows 为 `specrune.exe`）和空目录，保留同目录内的其他文件。

安装清单记录版本、CLI 路径和受管文件的哈希。`hooks.json` 按条目管理，不会按整文件哈希删除。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <路径>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <路径>] [--json]
specrune-codex --version
```

- `-g` 和 `--scope` 不能同时使用。不带子命令等价于 `install`。
- 省略范围时，`install` 优先沿用项目安装，其次沿用全局安装。沿用全局安装时会为当前项目补齐缺失的 `.specrune/`。两处都有安装清单时，`status` 和 `uninstall` 需要显式指定范围，即使其中一份清单损坏也不会自动切换到另一处。
- 项目级 `--dir` 指定项目根。省略时依次查找最近的 `.specrune/` 祖先、Git 工作树根、当前目录。
- 全局 `--dir` 直接指定 Codex 根目录，可用相对路径，优先于 `CODEX_HOME`。环境变量须使用绝对路径。两者都不能指向文件系统根。自定义目录须与 Codex 实际使用的目录一致。
- Codex 根目录可以是目录链接。为避免跨范围操作，安装器遇到链接形式的 `agents/`、`hooks.json` 或安装清单时会停止并提示检查。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 安装时可覆盖改过的子代理，也允许两个范围并存。两者必须使用不同的 Codex 目录。卸载时加 `--force` 会删除已修改的受管子代理。
- 自动初始化项目时，安装器将 `--tracker*` 传给 `specrune init`。online 需同时给出 `--tracker-type`、`--tracker-owner` 和 `--tracker-project`。
- 手动升级时带版本号重跑安装命令，如 `npx specrune-codex@<版本> install -g`。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从旧版 `init --codex` 迁移

旧版 `specrune init --codex` 会写 `<项目>/.codex/`，文件名为下划线形态
（`agents/specrune_implement.toml`）。新版安装器写连字符形态
（`agents/specrune-implement.toml`），两者靠 TOML 内的 `name` 字段区分身份，
两套同时存在会让 Codex 看到重复的子代理定义。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.codex/agents/specrune_*.toml`（下划线形态），并从
`.codex/hooks.json` 移除 `command` 为裸 `specrune codex-hook` 的旧分组（新版写的是
绝对路径 + `codex-hook`，不受影响）；用户自己的
hooks 与其它事件保留。已装新插件的项目（连字符 agents 或状态文件）不要动 hooks
里的新分组。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

包内 agents 与 `hooks.json` 是 Codex 适配的权威副本；CLI 不再 embed 平台资产。
