# specrune-opencode

SpecRune 的 OpenCode 宿主插件与安装器。

## 安装

插件包依赖 `specrune`，npm 会按平台装上对应的 `specrune-<os>-<arch>` 平台包；
安装器把解析到的二进制绝对路径写进插件，运行时不再依赖手动安装的 CLI。

安装一次、所有项目共用：

```bash
npm i -g specrune-opencode
specrune-opencode install
```

`npx specrune-opencode install` 只适合临时试装：npx 的临时目录会被清理，运行期
找不到随包安装的 CLI，仍需另外全局安装 `specrune` 并依赖 PATH。要让插件自带 CLI，
请用上面的全局安装。

项目级安装只作为例外与回退路径（例如全局目录不可写）：

```bash
specrune-opencode install --scope project --dir <项目根>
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
同名插件会与全局插件重复加载。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.opencode/plugins/specrune.ts`、`.opencode/agents/specrune-*.md`
与 `.opencode/commands/specrune/*.md`；用户自己的插件、代理与命令不要动。内容已改过
的文件先备份再删。

## 开发

```bash
npm test
```

插件本体是 `src/plugin.ts`，由 OpenCode 以 Bun 加载，无编译步骤；它是 OpenCode
适配的权威副本，CLI 不再 embed 平台资产。
