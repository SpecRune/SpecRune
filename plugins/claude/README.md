# specrune-claude

SpecRune 的 Claude Code 宿主适配与安装器。

## 安装

不随包带 CLI：整台机器共用**一份**全局 `specrune`，安装器把它写进 `settings.json`
的 hook 命令（绝对路径），不再往宿主根复制二进制。机器上没有时会当场
`npm i -g specrune@<本包版本>` 补上（非交互环境不装，直接报错给手打命令），
也可以先自己装：`npm i -g specrune`。安装器的通用编排是随本包发布的
`lib/installer-core.mjs`（共享核心的副本，源在仓库 `npm/cli/lib/installer-core.mjs`）；
本包只保留 Claude Code 的落点、模板与 hooks/env 键级合并。入口命令不变：
`specrune-claude install` 仍是用户入口；不带子命令时等价 install，并先打印本次
scope 与目标目录。
默认按项目安装（`<项目>/.claude/`）；缺 `.specrune/workflow.md` 时安装器会先
自动调用 `specrune init --dir <项目根> --developer <名字>`：

```bash
cd <项目>
npm i -g specrune-claude && specrune-claude --developer 你的名字
```

global 模式用 `-g`，装一次所有项目共用：

```bash
npm i -g specrune-claude && specrune-claude -g
```

`npx specrune-claude install` 也可以：装完后安装器会在交互终端里把自己落成 npm 全局
（`npm i -g specrune-claude@<本包版本>`），之后 `status`、卸载、升级直接用
`specrune-claude`；非交互环境（CI、`--dry-run`、没有终端）只打印这条命令。

`--dir` 可显式指定项目根；不传时按最近的 `.specrune/` 祖先 → git worktree 根 →
当前目录识别。

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，只有插件必须 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器是 `claude`，两种 scope 都支持：

- **project**（默认）：`.specrune/`、`.agents/skills/`、`.claude/` 都在项目内。
- **global**（`-g`）：项目里只有 `.specrune/`，技能在 `~/.agents/skills/`，并链接到 `~/.claude/skills/`（无权限时回退真实副本）。

Windows 完整示例（PowerShell）：

```powershell
npm i -g specrune-claude
cd C:\path\to\project
specrune-claude --developer "你的名字"   # 不带子命令等价 install
```

技能由 CLI 统一安装：`specrune skills install --adapter claude --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由用户显式调用（`disable-model-invocation`）。

安装器写入五类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `agents/specrune-*.md` | `~/.claude/agents/` | implement / check / research 子代理 |
| `commands/specrune-*.md` | `~/.claude/commands/` | `/specrune-start` 等斜杠命令 |
| `skills/<name>/**` | `~/.claude/skills/` | 由 `specrune skills install --adapter claude` 创建（链接优先，复制回退；Claude 只扫 `.claude/skills/`） |
| `settings.json` | `~/.claude/settings.json` | 只合并事件 hook 与 env 键 |

`hook` 命令写成 `"<机器上那份 specrune>" hook-claude`（路径带引号，含空格也能
执行）。一个 CLI 都找不到时不写宿主文件、直接失败并打印安装命令；升级时旧的裸命令
与旧 `<宿主根>/specrune/bin/` 路径会原地替换，不会重复追加。卸载时会清掉
`<宿主根>/specrune/`（旧版安装器留下的二进制副本），现在的安装不再创建该目录。

`settings.json` 是混合所有权文件，安装器只增删本工具的条目：

```json
{
  "env": {
    "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "1"
  },
  "hooks": {
    "SessionStart": [
      { "matcher": "startup", "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" hook-claude", "timeout": 30 }] },
      { "matcher": "clear", "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" hook-claude", "timeout": 30 }] },
      { "matcher": "compact", "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" hook-claude", "timeout": 30 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "\"/usr/local/bin/specrune\" hook-claude", "timeout": 15 }] }
    ]
  }
}
```

用户的其它键、其它 hook 分组与 env 键原样保留；`env` 键只在用户未设时补，
用户改过的值不会被覆盖。非法 JSON 不改并告警；卸载只擦本工具的 hook 条目与
env 键、删除 `<宿主根>/specrune/` 二进制目录，擦完为空才删 settings 文件（与
Go 的 `mergeClaudeSettings` / `ScrubClaudeSettings` 同语义）。

状态写在 `<宿主根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/claude.json`），记录 `{ protocol, version, files }`。
CLI 不读它；它只服务安装器的升级与卸载。`settings.json` 不进 `files`：它走
键级擦除，不能按整文件哈希删除。

## 命令

```bash
specrune-claude install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-claude uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-claude status    [-g | --scope global|project] [--dir <路径>] [--json]
specrune-claude upgrade   [--check] [--to <版本>] [--dir <路径>] [--json]
specrune-claude --version
```

- `-g` 等价 `--scope global`，不能与 `--scope` 同时出现。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
- `--tracker*` 只在 project 安装自动初始化 `.specrune/` 时生效，原样透传给 `specrune init`；online 需同时给 `--tracker-type` / `-owner` / `-project`。
- `upgrade` 把本包升到 `--to`（缺省 npm 上的最新版）并刷新已装的 scope；只升 npm 全局安装的自己，不新装、不降级。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从项目级旧装配迁移

旧版 `specrune init --claude` 会写 `<项目>/.claude/`。Claude Code 同时加载
全局与项目级配置，两处都在会重复挂 hook、每轮注入两次。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.claude/agents/specrune-*.md`、`.claude/commands/specrune-*.md`
与 `.claude/skills/specrune-*`；`.claude/settings.json` 只移除 `specrune hook-claude`
条目与 `CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR`，其余用户配置保留。内容已改过的
文件先备份再删。

## 开发

```bash
npm test
```

包内 agents、settings 是 Claude Code 适配的权威副本；`commands/` 三份（start / next /
finish-work）都是入口，不是正文——`start` 与 `next` 的正文在 `specrune-next` 技能里，
`finish-work` 的在 `specrune-finish-work` 技能里。包内 `skills/` 是旧版安装器的兼容副本，
新版技能正文由 CLI 的 `specrune skills install` 链接/复制。

Claude Code 把 `commands/` 平铺进 `/` 命令列表，而技能也按同名注册，于是
`/specrune-finish-work` 会同时来自命令与技能。三条命令因此都只做薄指针：正文、闸门与
提交边界都归技能，命令只负责加载它并在技能缺失时给出安装提示（每条命令的 description
与目标技能逐字一致，避免被读成两个动作）。守护测试 `TestCommandsAreThinPointers`、
`TestClaudeFinishWorkCommandIsThinPointer` 与 `TestRepoInstalledCommandsMatchPluginSources`
盯着这条边界。`/specrune-start` 与 `/specrune-next` 是同一入口，前者是兼容别名。
