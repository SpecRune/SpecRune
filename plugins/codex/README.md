# specrune-codex

SpecRune 的 Codex 宿主适配与项目级安装器。

Codex 的 hooks 与 agents 都从项目内 `.codex/` 发现，所以本包**只支持项目级
安装**，也不写全局 `~/.codex/config.toml`。安装器不判断 hooks 的信任状态：
首次运行仍需在 Codex 的 `/hooks` 中审阅并信任。

## 安装

在项目根执行：

```bash
npx specrune-codex install
```

安装器写入：

| 内容 | 位置 | 说明 |
|---|---|---|
| `agents/specrune-*.toml` | `<项目>/.codex/agents/` | implement / check / research 子代理 |
| `hooks.json` | `<项目>/.codex/hooks.json` | 只合并本工具的 hook 组 |

`hooks.json` 是混合所有权文件，安装器只增删 `command` 为
`specrune codex-hook` 的条目：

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
matcher 与模板一致时不重复追加；结构不可控或非法 JSON 时不动文件并告警。
卸载只摘本工具的组，组里只剩我们的条目时删分组，事件数组空了删事件键，
`hooks` 空了删 `hooks` 键；顶层 `description` 只在仍是模板原文时删除
（与 Go 的 `mergeCodexHooks` / `CodexHooksUpdateTemplate` /
`ScrubCodexHooks` 同语义）。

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

在项目里先清理旧文件：

```bash
specrune doctor --json   # 报告项目级旧 agents 与 hooks
specrune doctor --fix    # 只删与旧模板哈希一致的 agents；只擦本工具 hook 组
```

`doctor --fix` 对 `.codex/hooks.json` 只摘 `specrune codex-hook` 条目，保留
用户其它配置；非法 JSON 不动文件，改过的 agents 保留并告警。已经装了新插件
的项目（存在状态文件或连字符 agents）不会被 hooks 擦除误伤——但如果还残留
旧的同名下划线 agents，`doctor --fix` 仍会按哈希清理它们。

迁移期哈希基准是 CLI 的 Go embed 模板；P5 删除 embed 后改为插件包自带的
legacy 清单，判据不变。

## 开发

```bash
npm test
```

迁移期包内 agents 与 `hooks.json` 与 Go embed 逐字节一致，由
`core/internal/specrune/codexplatform` 的同步测试守住。
