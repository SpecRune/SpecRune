# specrune-claude

SpecRune 的 Claude Code 宿主适配与安装器。

## 安装

包自带 `specrune` CLI：安装器把平台二进制复制到宿主根下，并把 `settings.json`
的 hook 命令改写为该绝对路径，不需要另装 CLI。默认装到宿主全局目录
（`~/.claude/`），装一次所有项目共用：

```bash
npm i -g specrune-claude
specrune-claude install
```

`npx specrune-claude install` 只适合一次性试装：包本身住在 npx 的临时缓存里，
缓存随时会被清理，后续 `status` / 升级都得重新下载。常驻安装请用
`npm i -g specrune-claude`。

项目级安装只作为例外与回退路径（例如全局目录不可写，或想随仓库锁版本）：

```bash
specrune-claude install --scope project --dir <项目根>
```

安装器写入五类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `specrune/bin/specrune[.exe]` | `~/.claude/specrune/bin/` | 依赖里的平台二进制，供 hook 直接调用 |
| `agents/specrune-*.md` | `~/.claude/agents/` | implement / check / research 子代理 |
| `commands/specrune-*.md` | `~/.claude/commands/` | `/specrune-start` 等斜杠命令 |
| `skills/<name>/**` | `~/.claude/skills/` | 技能树（Claude 只扫 `.claude/skills/`） |
| `settings.json` | `~/.claude/settings.json` | 只合并事件 hook 与 env 键 |

`hook` 命令写成 `"<宿主根>/specrune/bin/specrune" hook-claude`（路径带引号，
宿主根含空格时也能执行）。找不到依赖里的二进制时不写该目录，命令保留裸
`specrune hook-claude` 并回退 PATH。升级时旧裸命令与旧路径会原地替换，不会
重复追加。

`settings.json` 是混合所有权文件，安装器只增删本工具的条目：

```json
{
  "env": {
    "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR": "1"
  },
  "hooks": {
    "SessionStart": [
      { "matcher": "startup", "hooks": [{ "type": "command", "command": "\"/home/you/.claude/specrune/bin/specrune\" hook-claude", "timeout": 30 }] },
      { "matcher": "clear", "hooks": [{ "type": "command", "command": "\"/home/you/.claude/specrune/bin/specrune\" hook-claude", "timeout": 30 }] },
      { "matcher": "compact", "hooks": [{ "type": "command", "command": "\"/home/you/.claude/specrune/bin/specrune\" hook-claude", "timeout": 30 }] }
    ],
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "\"/home/you/.claude/specrune/bin/specrune\" hook-claude", "timeout": 15 }] }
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
specrune-claude install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-claude uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-claude status    [--scope global|project] [--dir <路径>] [--json]
```

- `--dry-run` 只打印计划，不写盘。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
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

包内 agents、commands、skills、settings 是 Claude Code 适配的权威副本；CLI 不再
embed 平台资产。
