# specrune-codex

默认的 `install` 在项目内安装 Hooks、子代理和技能。已经管理好共享技能和子代理的用户，可以用 `plugin install` 单独安装三个 Hooks，在 Codex 插件页统一启停。两个入口只能选一个。

## 只安装原生 Hooks 插件

需要支持本地插件市场的 Codex CLI 和可执行的共享 `specrune`。先在目标项目中预览。

```bash
npx specrune-codex plugin install --dry-run
npx specrune-codex plugin install
npx specrune-codex plugin status --json
npx specrune-codex plugin uninstall --dry-run
npx specrune-codex plugin uninstall
```

1. 确认预览中的 CLI 路径。若当前项目或用户配置已有 SpecRune Hooks，请先核对并移除重复来源。安装器不会扫描其他项目，其他项目中的旧注册也可能重复触发。
2. 安装后，在 Codex 的 `/hooks` 中审阅并信任 `SessionStart`、`UserPromptSubmit` 和 `SubagentStart`。再新开会话。插件列表未刷新时重启客户端。
3. 在 Codex 中停用 `specrune@specrune-local` 可暂停注入。重新执行 `plugin install` 会启用插件并修复缺失的受管文件。状态中的 `installed` 和 `incomplete` 反映安装和配置完整性，信任状态以 Codex 为准。

插件通过 Codex CLI 注册个人市场。源文件位于 `$CODEX_HOME/specrune-marketplace`，用户根目录默认为 `~/.codex`。插件不初始化项目，不安装或卸载 Skills、子代理。项目缺少 `.specrune/` 或有 `.specrune-disabled` 时跳过注入。

## 安装项目宿主

```bash
cd <项目>
npx specrune-codex install --developer 你的名字
```

不带子命令等价 `install`，安装前会打印本次 scope 与目标目录。

项目安装时，缺 `.specrune/workflow.md` 时安装器会先自动调用
`specrune init --dir <项目根> --developer <名字>`，不需要手动初始化。

插件不带 CLI：整台机器共用**一份**全局 `specrune`，安装器把 `hooks.json` 里的
本工具命令改写成它的绝对路径（带引号）。机器上没有时安装器会当场
`npm i -g specrune@<本包版本>` 补上（非交互环境直接报错给手打命令），
也可以先自己装：`npm i -g specrune`。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包只保留 Codex 的落点、模板与 `hooks.json`
键级合并。用户入口是 `npx specrune-codex install`（安装器常驻后是 `specrune-codex install`）。

安装器不进 npm 全局，事后的状态与卸载同样经 npx 取用：`npx specrune-codex status`、
`npx specrune-codex uninstall`。想把安装器常驻时，
`npm i -g specrune-codex && specrune-codex install` 是等价做法，之后可以直接用 `specrune-codex`。整机一个 specrune 都找不到、又不在交互终端里时，安装器打印
`npm i -g specrune` 后以非 0 退出，**不落盘** agents、`hooks.json` 与状态文件——
半装状态比没装更难查。

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，默认宿主安装使用 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

上表适用于宿主安装命令 `install`。对 Codex 传 `--scope global` 会被纠正为 project 并打印提示。独立的 `plugin` 子命令不接受 scope 参数。

Windows 完整示例（PowerShell）：

```powershell
cd C:\path\to\project
npx specrune-codex install --developer "你的名字"   # 只能 project；缺 .specrune/ 会自动 init
```

技能由 CLI 统一安装：`specrune skills install --adapter codex --scope project`；
`specrune skills migrate --scope project` 可把全局技能收拢到当前项目。技能本身可用 `--scope global` 共享。
项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由
用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

安装器写入：

| 内容 | 位置 | 说明 |
|---|---|---|
| `agents/specrune-*.toml` | `<项目>/.codex/agents/` | implement / check / research 子代理 |
| `hooks.json` | `<项目>/.codex/hooks.json` | 只合并本工具的 hook 组 |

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
命令。结构不可控或非法 JSON 时不动文件并告警。卸载只摘本工具的条目，组里只剩
我们的条目时删分组，事件数组空了删事件键，`hooks` 空了删 `hooks` 键，并删除
旧版留下的 `.codex/specrune/` 副本目录；顶层 `description` 只在仍是模板原文时删除。

状态写在 `<项目>/.specrune/.state/plugins/codex.json`，记录
`{ protocol, version, files: [{ path, sha256 }] }`。`hooks.json` 不进
`files`：它走键级擦除，不能按整文件哈希删除。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--dir <项目根>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <项目根>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <项目根>] [--json]
specrune-codex --version
```

- `--scope` 默认 `project`；`-g` / `--scope global` 会纠正为 `project` 并打印提示（适用于项目宿主安装）。
- `--dir` 指定项目根；缺省按最近的 `.specrune/` 祖先 → git worktree 根 → 当前目录识别。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的 agents。
- `--tracker*` 只在 project 安装自动初始化 `.specrune/` 时生效，原样透传给 `specrune init`；online 需同时给 `--tracker-type` / `-owner` / `-project`。
- 没有 `upgrade` 子命令：npm 渠道下 `specrune upgrade` 在升完 CLI 后经 npx 重装本安装器；手动升级是带上版本号重跑安装命令（`npx specrune-codex@<版本> install`）。`--version` 打印本包版本。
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
