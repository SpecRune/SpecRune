# specrune-opencode

SpecRune 的 OpenCode 宿主插件与安装器。

## 安装

插件包依赖 `specrune`，npm 会按平台装上对应的 `specrune-<os>-<arch>` 平台包；
安装器把解析到的二进制绝对路径写进插件，运行时不再依赖手动安装的 CLI。

安装器的通用编排在 `specrune` 包内的 `specrune/lib/installer-core.mjs`（共享核心）；
本包只保留 OpenCode 的落点、模板与互斥探针。入口命令不变：`specrune-opencode install`
仍是用户入口。共享核心随 `specrune` 发布，旧版 `specrune` 缺少它时安装器会提示升级。

安装一次、所有项目共用：

```bash
npm i -g specrune-opencode
specrune-opencode install
```

`npx specrune-opencode install` 只适合临时试装：npx 的临时目录会被清理，运行期
找不到随包安装的 CLI，仍需另外全局安装 `specrune` 并依赖 PATH。要让插件自带 CLI，
请用上面的全局安装。

project scope 用于需要随仓库锁版本或全局目录不可写的场景（同样是一等安装模式）：

```bash
specrune-opencode install --scope project --dir <项目根>
```

### 安装模式与五宿主矩阵

同一宿主在同一台机器上只能选一种模式：两处同时启用会每轮重复注入，技能也会在两处同名出现。`<adapter>` 是宿主适配器标识，不是 OS / 机器名；`specrune-windows-*` 是平台二进制包，不是安装器。下表 global / project 指**插件安装范围**；技能 `--scope` 由 `specrune skills` 单独决定（Codex 的技能可用 global，只有插件必须 project；DSH 技能与插件都只有 global）。

| 适配器 | npm 包 | global | project |
|---|---|---|---|
| `opencode` | `specrune-opencode` | ✓ | ✓ |
| `pi` | `specrune-pi` | ✓ | ✓ |
| `claude` | `specrune-claude` | ✓ | ✓ |
| `codex` | `specrune-codex` | —（自动纠正为 project） | ✓ |
| `dsh` | `specrune-dsh-host` | ✓ | —（自动纠正为 global） |

本适配器是 `opencode`，两种 scope 都支持：

- **global**（默认）：项目里只有 `.specrune/`，技能在 `~/.agents/skills/`。
- **project**：`.specrune/`、`.agents/skills/` 与 `.opencode/` 都在项目内。

Windows 完整示例（PowerShell）：

```powershell
npm i -g specrune-opencode
cd C:\path\to\project
specrune init --developer "你的名字"
specrune-opencode install --scope project
```

技能由 CLI 统一安装：`specrune skills install --adapter opencode --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由用户显式调用（`disable-model-invocation`）。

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
