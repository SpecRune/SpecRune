# specrune-opencode

SpecRune 的 OpenCode 宿主插件与安装器。

## 安装

默认装到宿主全局目录（`~/.config/opencode/`），装一次所有项目共用：

```bash
npx specrune-opencode install
```

项目级安装只作为例外与回退路径（例如全局目录不可写）：

```bash
npx specrune-opencode install --scope project --dir <项目根>
```

安装器写入三类文件：

| 文件 | 位置（global） | 说明 |
|---|---|---|
| `plugins/specrune.ts` | `~/.config/opencode/plugins/` | 逐轮注入与 shell 票据桥 |
| `agents/specrune-*.md` | `~/.config/opencode/agents/` | implement / check / research 子代理 |
| `commands/specrune/*.md` | `~/.config/opencode/commands/specrune/` | `/specrune/start` 等命令 |

状态写在 `<配置根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/opencode.json`），记录 `{ protocol, version, files }`。
CLI 不读它；它只服务安装器的升级与卸载。

## 命令

```bash
specrune-opencode install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-opencode uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-opencode status    [--scope global|project] [--dir <路径>] [--json]
```

- `--dry-run` 只打印计划，不写盘。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从项目级旧插件迁移

旧版 `specrune init --opencode` 会写 `<项目>/.opencode/`。全局安装后，项目级
同名插件会与全局插件重复加载。在项目里运行：

```bash
specrune doctor --json   # 报告项目级旧文件
specrune doctor --fix    # 删除与旧模板哈希一致的文件；改过的保留并告警
```

迁移期 `doctor` 的哈希基准是 CLI 的 Go embed 模板；P5 删除 embed 后改为
插件包自带的 legacy 清单，判据不变。

## 开发

```bash
npm test
```

插件本体是 `src/plugin.ts`，由 OpenCode 以 Bun 加载，无编译步骤。迁移期它与
`core/internal/specrune/ocplatform/plugin.ts` 逐字节一致，由 Go 测试守住。
