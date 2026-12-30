# specrune-codex

首次安装默认通过 Codex 原生插件管理三个 Hooks，同时为当前用户安装 `specrune-goal`、共享技能和
implement / check / research 三个子代理。已有安装沿用原来的范围和 Hooks 来源。

## 全局安装

需要支持本地插件市场的 Codex CLI 和共享的 `specrune` 命令。在项目目录中预览，确认范围、
CLI 路径和 Hooks 来源后再安装。

```bash
npx specrune-codex install --dry-run
npx specrune-codex install
npx specrune-codex status --json
```

1. 对尚未初始化的项目，在项目根运行一次 `specrune init --developer 你的名字`。
   没有 `.specrune/` 或根目录有 `.specrune-disabled` 时跳过自动注入。
2. 在 Codex 的 `/hooks` 中审阅并信任 `SessionStart`、`UserPromptSubmit` 和 `SubagentStart`。
   安装器不授予信任。插件列表未刷新时重启客户端，再新开会话。
3. 需要暂停注入时，在 Codex 插件页停用 `specrune@specrune-local`。重跑 `install` 可重新启用插件、
   修复缺失的受管文件。`status --json` 的 `hookMode` 显示 `plugin` 或 `file`，
   `hooks.hook` 和插件模式下的 `hooks.incomplete` 反映配置情况，信任状态以 Codex 为准。

### 选择安装方式

| 需求 | 新装命令 | Hooks 来源 |
|---|---|---|
| 多个项目共用，随 Codex 插件启停 | `npx specrune-codex install -g` | 原生插件，可显式指定 `--hooks plugin` |
| 全局安装，沿用文件配置 | `npx specrune-codex install -g --hooks file` | 用户目录的 `hooks.json` |
| 只在当前项目安装 | `npx specrune-codex install --scope project` | 项目的 `.codex/hooks.json` |

`-g` 等价于 `--scope global`。显式全局安装不初始化项目。项目安装缺少
`.specrune/workflow.md` 时会先运行 `specrune init`。在 Windows PowerShell 中可用以下命令。

```powershell
cd C:\path\to\project
npx specrune-codex install --scope project --developer "你的名字"
```

### 切换安装方式

安装器检查用户配置及工作目录到 Git 根之间的项目配置。显式指定项目路径时从目标目录开始检查。检测到其他来源的 SpecRune 插件、文件或内联 Hooks
时会停止，`--force` 也不会绕过重复注入检查。安装器不会扫描其他仓库。

1. 运行 `npx specrune-codex status --json` 确认当前安装。旧清单没有 `hookMode` 时沿用文件模式。
2. 卸载时可先加 `--dry-run` 预览。已有项目安装时，在每个相关仓库执行
   `npx specrune-codex uninstall --scope project`。已有全局宿主时执行
   `npx specrune-codex uninstall -g`。其他市场的插件请通过原安装入口卸载。
3. 选择上表中的一种方式重新安装，随后在 `/hooks` 中核对三个事件。

旧版会把 `-g` 纠正为项目安装。升级后如需继续操作项目文件，请显式传 `--scope project`，
尤其是带有 `--dir <项目根>` 的脚本。

## 在当前对话继续任务

三种完整安装都提供 `$specrune-goal`。旧版用户可按原范围重跑 `install` 补装。
在已启用 SpecRune 的项目里，先确认任务已在当前对话激活。保留你选好的模型和权限，按需告诉 Codex 想做到哪一步。

> $specrune-goal 为当前任务创建原生 Goal，修复并复验到检查通过。只做本地修改，不提交或推送。

> $specrune-goal 用已经开启的 Persistent 继续当前任务，按项目流程完成本地归档。

只有明确要求创建原生 Goal 才会创建。已有相同目标时继续使用，其他未完成目标会保留。
只用 Persistent 时请先在客户端开启。若客户端缺少相应能力，Codex 会说明本轮能做到哪一步。

要暂停原生 Goal，可直接说“暂停当前 Goal”，再确认返回的状态。只打断一轮时，目标可能仍在运行。
准备好后，在 Codex 中恢复原目标。每次续办都会核对工作树、绑定和任务目录。
如果对话已切换任务或原目录被重建，先核实原任务再继续。技能不会自动换绑，也不会扩大交付权限。

## 只安装原生 Hooks 插件

已有共享 CLI、技能和子代理并自行管理时，可单独管理当前用户的 `specrune@specrune-local`。
`plugin` 子命令不接受范围参数，不初始化项目，也不安装或卸载技能和子代理。
默认全局安装已包含这个插件，无需重复执行。

```bash
npx specrune-codex plugin install --dry-run
npx specrune-codex plugin install
npx specrune-codex plugin status --json
npx specrune-codex plugin uninstall --dry-run
npx specrune-codex plugin uninstall
```

`plugin status --json` 的 `installed` 和 `incomplete` 显示插件是否安装及是否需要修复。
安装后同样需要在 Codex 的 `/hooks` 中审阅并信任三个事件。

## CLI 和安装器

两种安装范围共用全局 `specrune` CLI，三个 Hooks 都通过其绝对路径调用 `codex-hook`。
机器上找不到 CLI 时，交互终端会尝试运行 `npm i -g specrune@<本包版本>` 补上。
非交互环境请先运行 `npm i -g specrune`，否则安装器报错退出，不写入宿主文件。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包负责 Codex 的落点、模板、原生插件管理与
`hooks.json` 键级合并。用户入口是 `npx specrune-codex install`（安装器常驻后是 `specrune-codex install`）。

通过 npx 可直接运行 `npx specrune-codex status`、`npx specrune-codex uninstall` 等命令。
`npm i -g specrune-codex` 只把安装器加入 PATH。随后运行 `specrune-codex install` 才会安装宿主。

### 安装模式与四宿主矩阵

同一宿主应选一种安装范围，避免重复注入和同名技能。下表 global / project 指**插件安装范围**。共享技能随插件安装到相同范围，也可用 `specrune skills` 单独管理。DSH 的插件和技能都只支持 global。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `codex` | `specrune-codex` | ✓ | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

## 文件位置

| 范围 | Codex 根目录 | 共享技能目录 | 安装清单 |
|---|---|---|---|
| project | `<项目>/.codex/` | `<项目>/.agents/skills/` | `<项目>/.specrune/.state/plugins/codex.json` |
| global | `CODEX_HOME`，默认 `~/.codex/` | `~/.agents/skills/` | `<Codex 根>/specrune-install.json` |

两个范围都在 Codex 根目录下写入 `agents/specrune-{implement,check,research}.toml`
和 `skills/specrune-goal/SKILL.md`。用 `status --json` 的 `files` 核对专用技能。
同名文件有改动时，默认保留。另一范围仍有同名技能时，先核对来源再切换安装范围。
修改 Codex 根目录不会改变共享技能目录。原生插件通过 Codex CLI 注册个人市场，源文件位于
`<Codex 根>/specrune-marketplace`，不会再往根目录的 `hooks.json` 添加事件。
`specrune-setup` 只能由用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

文件模式只增删 `hooks.json` 中属于 SpecRune 的条目。两种模式共用以下事件定义。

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

安装清单记录版本、Hooks 来源、CLI 路径和受管文件的哈希。`hooks.json` 按条目管理，不会按整文件哈希删除。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--hooks plugin|file] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <路径>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <路径>] [--json]
specrune-codex --version
```

- `-g` 和 `--scope` 不能同时使用。不带子命令等价于 `install`。
- 首次安装未指定范围时，`--dir`、`--developer` 或追踪参数会选择项目安装。其他情况下默认全局安装。
- 已有安装且省略范围时，`install` 优先沿用项目安装，其次沿用全局安装。沿用全局文件模式时仍会为当前项目补齐缺失的 `.specrune/`。全局插件模式默认不初始化项目。
- `status` 和 `uninstall` 按已有安装清单选择范围和 Hooks 来源。两处都有清单时需要显式指定范围，即使其中一份清单损坏也不会自动切换到另一处。
- 项目级 `--dir` 指定项目根。省略时依次查找最近的 `.specrune/` 祖先、Git 工作树根、当前目录。
- 全局 `--dir` 直接指定 Codex 根目录，可用相对路径，优先于 `CODEX_HOME`。环境变量须使用绝对路径。两者都不能指向文件系统根。自定义目录须与 Codex 实际使用的目录一致。
- 文件模式允许 Codex 根目录是目录链接。原生插件要求使用真实目录。为避免跨范围操作，安装器遇到链接形式的 `agents/`、`hooks.json`、安装清单或专用技能路径中的链接时会停止并提示检查。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 允许安装时备份并覆盖、卸载时删除已修改的受管子代理或专用技能。
- 自动初始化项目时，安装器将 `--tracker*` 传给 `specrune init`。online 需同时给出 `--tracker-type`、`--tracker-owner` 和 `--tracker-project`。
- 手动升级时带版本号重跑安装命令，如 `npx specrune-codex@<版本> install -g`。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从旧版 `init --codex` 迁移

旧版 `specrune init --codex` 会写 `<项目>/.codex/`，文件名为下划线形态
（`agents/specrune_implement.toml`）。新版安装器写连字符形态
（`agents/specrune-implement.toml`），两者靠 TOML 内的 `name` 字段区分身份，
两套同时存在会让 Codex 看到重复的子代理定义。

请在项目里
手工删除旧版写入的 `.codex/agents/specrune_*.toml`（下划线形态），并从
`.codex/hooks.json` 移除 `command` 为裸 `specrune codex-hook` 的旧分组（新版写的是
绝对路径 + `codex-hook`，不受影响）；用户自己的
hooks 与其它事件保留。已装新插件的项目（连字符 agents 或状态文件）不要动 hooks
里的新分组。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

包内 `agents/`、`skills/` 与 `hooks.json` 是 Codex 适配的权威副本。
