# specrune-codex

SpecRune 的 Codex 宿主适配与项目级安装器。

Codex 的 hooks 与 agents 都从项目内 `.codex/` 发现，所以本包**只支持项目级
安装**，也不写全局 `~/.codex/config.toml`。安装器不判断 hooks 的信任状态：
首次运行仍需在 Codex 的 `/hooks` 中审阅并信任。

## 安装

```bash
cd <项目>
npm i -g specrune-codex
specrune-codex install --developer 你的名字
```

Codex 只支持项目级；缺 `.specrune/workflow.md` 时安装器会先自动调用
`specrune init --dir <项目根> --developer <名字>`，不需要手动初始化。

插件自带平台二进制（`dependencies.specrune`），安装器会把它复制到
`<项目>/.codex/specrune/bin/specrune[.exe]` 并把 `hooks.json` 里的本工具命令
改写为该绝对路径（带引号）。用户不需要另外安装 CLI。

安装器的通用编排在 `specrune` 包内的 `specrune/lib/installer-core.mjs`（共享核心）；
本包只保留 Codex 的落点、模板与 `hooks.json` 键级合并。入口命令不变：
`specrune-codex install` 仍是用户入口。共享核心随 `specrune` 发布，旧版
`specrune` 缺少它时安装器会提示升级。

不要用 `npx specrune-codex install` 常驻：npx 把包解到临时的 `_npx` 目录，
退出即清；已落盘的 agents 与二进制不受影响，但 `status`、升级与再次安装都得
重新下载。依赖缺失（例如全局安装时用了 `--omit=optional`）时安装器仍会落盘
agents，但不复制二进制，hook 保留裸 `specrune codex-hook` 并回退 PATH，同时在
stderr 告警。

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，只有插件必须 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器的**插件安装**只支持 project：Codex 的 hooks 与 agents 都从项目内
`.codex/` 发现，传 `--scope global` 会被纠正为 project 并打印提示。技能与插件
都在项目内：`.specrune/`、`.agents/skills/`、`.codex/`。

Windows 完整示例（PowerShell）：

```powershell
npm i -g specrune-codex
cd C:\path\to\project
specrune-codex install --developer "你的名字"   # 只能 project；缺 .specrune/ 会自动 init
```

技能由 CLI 统一安装：`specrune skills install --adapter codex --scope project`；
`specrune skills migrate --scope project` 可把全局技能收拢到当前项目。Codex
插件只有 project 安装，但技能本身仍可用 `--scope global` 共享（插件留在项目内）。
项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由
用户显式调用（`agents/openai.yaml` 的 `policy.allow_implicit_invocation: false`）。

安装器写入：

| 内容 | 位置 | 说明 |
|---|---|---|
| `agents/specrune-*.toml` | `<项目>/.codex/agents/` | implement / check / research 子代理 |
| `hooks.json` | `<项目>/.codex/hooks.json` | 只合并本工具的 hook 组 |
| `specrune/bin/specrune[.exe]` | `<项目>/.codex/specrune/bin/` | 插件自带的平台二进制（有依赖时） |

`hooks.json` 是混合所有权文件，安装器只增删本工具的条目（裸命令，或
`.codex/specrune/bin/` 下的绝对路径 + `codex-hook`）：

```json
{
  "hooks": {
    "SessionStart": [
      { "hooks": [{ "type": "command", "command": "specrune codex-hook", "timeout": 3 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "specrune codex-hook", "timeout": 3 }] }
    ],
    "SubagentStart": [
      {
        "matcher": "^specrune_(implement|check|research)$",
        "hooks": [{ "type": "command", "command": "specrune codex-hook", "timeout": 30 }]
      }
    ]
  }
}
```

用户自己的其它事件、分组与顶层键原样保留。同一事件里已经有本工具组且
matcher 与模板一致时只更新命令，不重复追加；升级（路径变化）也只会替换旧
命令。结构不可控或非法 JSON 时不动文件并告警。卸载只摘本工具的条目，组里只剩
我们的条目时删分组，事件数组空了删事件键，`hooks` 空了删 `hooks` 键，并删除
`.codex/specrune/`；顶层 `description` 只在仍是模板原文时删除。

状态写在 `<项目>/.specrune/.state/plugins/codex.json`，记录
`{ protocol, version, files: [{ path, sha256 }] }`。`hooks.json` 不进
`files`：它走键级擦除，不能按整文件哈希删除。

## 命令

```bash
specrune-codex install   [-g | --scope project|global] [--dir <项目根>] [--developer <名字>] [--dry-run] [--force]
specrune-codex uninstall [-g | --scope project|global] [--dir <项目根>] [--dry-run] [--force]
specrune-codex status    [-g | --scope project|global] [--dir <项目根>] [--json]
```

- `--scope` 默认 `project`；`-g` / `--scope global` 会纠正为 `project` 并打印提示（Codex 只有项目级 hooks / agents）。
- `--dir` 指定项目根；缺省按最近的 `.specrune/` 祖先 → git worktree 根 → 当前目录识别。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的 agents。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从旧版 `init --codex` 迁移

旧版 `specrune init --codex` 会写 `<项目>/.codex/`，文件名为下划线形态
（`agents/specrune_implement.toml`）。新版安装器写连字符形态
（`agents/specrune-implement.toml`），两者靠 TOML 内的 `name` 字段区分身份，
两套同时存在会让 Codex 看到重复的子代理定义。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.codex/agents/specrune_*.toml`（下划线形态），并从
`.codex/hooks.json` 移除 `command` 为 `specrune codex-hook` 的分组；用户自己的
hooks 与其它事件保留。已装新插件的项目（连字符 agents 或状态文件）不要动 hooks
里的新分组。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

包内 agents 与 `hooks.json` 是 Codex 适配的权威副本；CLI 不再 embed 平台资产。
