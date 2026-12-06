# specrune-pi

SpecRune 的 Pi Agent 宿主扩展与安装器。

## 安装

插件包**不带** CLI（不再声明 `dependencies.specrune`）：整机共用一份全局 `specrune`，
安装器把它的绝对路径注入到生成的扩展里，运行时不再依赖 PATH；机器上没有时
安装器当场 `npm i -g specrune@<本包版本>` 补上（非交互环境不装，打印安装命令并
以非 0 退出）。global 安装直接注入该绝对路径；project 安装保留占位符（项目文件随
仓库提交，绝对路径换台机器即失效），本机路径记在
`.specrune/.state/plugins/pi.json` 的 `cliPath`。运行时从扩展目录向上找最近的
`.specrune` 读该路径，取不到再找项目 `node_modules` 里的平台包（迁移期兜底，
下个大版本删除），最后回退 PATH。

安装器的通用编排是随本包发布的 `lib/installer-core.mjs`（共享核心的副本，源在仓库
`npm/cli/lib/installer-core.mjs`）；本包只保留 Pi 的落点、模板与 `settings.json` 挂载合并。入口命令不变：
`specrune-pi install` 仍是用户入口。共享核心与平台表（`lib/platforms.cjs`）都由
`npm/stage.mjs` 复制进本包，仓库内是源头。

默认按项目安装（`<项目>/.pi/`）；缺 `.specrune/workflow.md` 时安装器会先自动
调用 `specrune init --dir <项目根> --developer <名字>`，不需要手动初始化：

```bash
cd <项目>
npm i -g specrune-pi && specrune-pi --developer 你的名字
```

不带子命令等价 `specrune-pi install`，安装前会打印本次 scope 与目标目录。

global 模式用 `-g`，装一次所有项目共用（技能在 `~/.agents/skills/`）：

```bash
npm i -g specrune-pi && specrune-pi -g
```

`npx specrune-pi install` 也可以：装完后安装器会在交互终端里把自己落成 npm 全局
（`npm i -g specrune-pi@<本包版本>`），之后 `status`、卸载、升级直接用 `specrune-pi`；
非交互环境（CI、`--dry-run`、没有终端）只打印这条命令。
插件本身不带 CLI——整机共用一份全局 `specrune`，安装器把它的绝对路径注入到生成的
插件里；机器上没有时安装器当场 `npm i -g specrune@<本包版本>` 补上（非交互
环境不装，打印安装命令并非 0 退出）。所以上面这条全局安装同时解决了 CLI 与插件。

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

本适配器是 `pi`，两种 scope 都支持：

- **project**（默认）：`.specrune/`、`.agents/skills/` 与 `.pi/` 都在项目内。
- **global**（`-g`）：项目里只有 `.specrune/`，技能在 `~/.agents/skills/`。

Windows 完整示例（PowerShell）：

```powershell
npm i -g specrune-pi
cd C:\path\to\project
specrune-pi --developer "你的名字"   # 不带子命令等价 install
```

技能由 CLI 统一安装：`specrune skills install --adapter pi --scope global|project`；切换用 `specrune skills migrate --scope global|project`（整机切换，先写目标再删源，用户改过的文件保留）。项目根放 `.specrune-disabled` 可禁用该项目的自动注入；`specrune-setup` 只能由用户显式调用（`disable-model-invocation`）。

安装器写入四类内容：

| 内容 | 位置（global） | 说明 |
|---|---|---|
| `extensions/specrune/index.ts` | `~/.pi/agent/extensions/specrune/` | 逐轮注入与子代理派发 |
| `agents/specrune-*.md` | `~/.pi/agent/agents/` | implement / check / research 子代理 |
| `prompts/specrune-*.md` | `~/.pi/agent/prompts/` | `/specrune-start` 等命令；薄指针，正文在技能里 |
| `settings.json` | `~/.pi/agent/settings.json` | 只合并两条挂载 |

`settings.json` 是混合所有权文件，安装器只增删本工具的条目：

```json
{
  "extensions": ["./extensions/specrune/index.ts"],
  "prompts": ["./prompts"]
}
```

用户的其它键与其它挂载原样保留；非法 JSON 不改并告警；卸载后空数组对应的键
会被删除（擦除语义沿自旧 CLI 的 `ScrubPiSettings`；Go 侧实现已随平台安装层删除）。

`prompts/specrune-*.md` 是薄指针：只点名 `specrune-next` / `specrune-finish-work` 技能与它的落位
（`.agents/skills/<name>/SKILL.md`），技能缺失时给出 `specrune skills install --adapter pi`。Pi 开了
`enableSkillCommands`，技能另以 `/skill:<name>` 进 `/` 列表；正文只留一份，避免 prompt 与技能两个
入口各自升级。`/specrune-start` 与 `/specrune-next` 是同一入口，前者是兼容别名。

状态写在 `<宿主根>/specrune-install.json`（项目级为
`.specrune/.state/plugins/pi.json`），记录 `{ protocol, version, cli, cliPath, files }`。
运行时扩展读项目级的 `cliPath` 定位本机那份 CLI；CLI 本身不读它，它只服务安装器的
升级、卸载与运行期定位。`settings.json` 不进 `files`：它走
键级擦除，不能按整文件哈希删除。

## 命令

```bash
specrune-pi install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
specrune-pi uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
specrune-pi status    [-g | --scope global|project] [--dir <路径>] [--json]
specrune-pi upgrade   [--check] [--to <版本>] [--dir <路径>] [--json]
specrune-pi --version
```

- `-g` 等价 `--scope global`，不能与 `--scope` 同时出现。
- `--dry-run` 只打印计划，不写盘、不自动 init。
- `--force` 覆盖（install）或删除（uninstall）已被用户改过的文件。
- `--tracker*` 只在 project 安装自动初始化 `.specrune/` 时生效，原样透传给 `specrune init`；online 需同时给 `--tracker-type` / `-owner` / `-project`。
- `upgrade` 把本包升到 `--to`（缺省 npm 上的最新版）并刷新已装的 scope；只升 npm 全局安装的自己，不新装、不降级。`--version` 打印本包版本。
- 退出码：`0` 成功，`1` 运行失败，`2` 用法错误。

## 从项目级旧装配迁移

旧版 `specrune init --pi` 会写 `<项目>/.pi/`。Pi 同时加载全局与项目级扩展，
两处都在会重复挂 hook、每轮注入两次。

CLI 已不再提供平台旧文件检测（`specrune doctor` 只校验研究与技能）。请在项目里
手工删除旧版写入的 `.pi/extensions/specrune/index.ts`、`.pi/agents/specrune-*.md`
与 `.pi/prompts/specrune-*.md`；`.pi/settings.json` 只移除本工具的扩展与 prompts
挂载，其余用户配置保留。内容已改过的文件先备份再删。

## 开发

```bash
npm test
```

扩展本体是 `src/extension.ts`，由 Pi 直接加载，无编译步骤；它是 Pi 适配的权威
副本，CLI 不再 embed 平台资产。
