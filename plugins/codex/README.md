# specrune-codex

SpecRune 的 Codex 宿主适配与项目级安装器。

Codex 的 hooks 与 agents 都从项目内 `.codex/` 发现，所以本包**只支持项目级
安装**，也不写全局 `~/.codex/config.toml`。安装器不判断 hooks 的信任状态：
首次运行仍需在 Codex 的 `/hooks` 中审阅并信任。

## 安装

```bash
npm i -g specrune-codex
specrune-codex install
```

插件自带平台二进制（`dependencies.specrune`），安装器会把它复制到
`<项目>/.codex/specrune/bin/specrune[.exe]` 并把 `hooks.json` 里的本工具命令
改写为该绝对路径（带引号）。用户不需要另外安装 CLI。

不要用 `npx specrune-codex install` 常驻：npx 把包解到临时的 `_npx` 目录，
退出即清；已落盘的 agents 与二进制不受影响，但 `status`、升级与再次安装都得
重新下载。依赖缺失（例如全局安装时用了 `--omit=optional`）时安装器仍会落盘
agents，但不复制二进制，hook 保留裸 `specrune codex-hook` 并回退 PATH，同时在
stderr 告警。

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
specrune-codex install   [--scope project] [--dir <项目根>] [--dry-run] [--force]
specrune-codex uninstall [--scope project] [--dir <项目根>] [--dry-run] [--force]
specrune-codex status    [--scope project] [--dir <项目根>] [--json]
```

- `--scope` 只接受 `project`（默认即项目级）；传 `global` 是用法错误。
- `--dir` 指定项目根，缺省当前目录。
- `--dry-run` 只打印计划，不写盘。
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
