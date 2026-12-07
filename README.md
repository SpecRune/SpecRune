<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/specrune-lockup-dark.svg">
    <img src="docs/brand/specrune-lockup.svg" alt="SpecRune" width="520">
  </picture>
</p>

# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），支持 Pi、OpenCode、Claude Code、Codex、DSH 五种宿主接入（DSH 的集成装在机器级 `~/.dsh/`，不写进项目目录）。技能与宿主插件分 **global / project** 两种安装模式，同一宿主在同一台机器上二选一。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），勾选进度即真实进度 |
| 自动上下文注入 | 宿主钩子/插件拉起注入桥（Pi / OpenCode / DSH 共用 `hook-serve`，Claude Code / Codex 走专用事件适配），每轮注入开发者身份、git 状态、活跃任务、工作流阶段 |
| 注入可观测 | 每份注入落快照（含命中原因与裁剪原因），`snapshot list / show / diff` 可回放任意两轮 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译，五个宿主各自接线 |
| 技能与命令 | 11 个 `specrune-*` 技能（会话续接、需求收敛、实现、检查、收尾、规范维护、离线看板…），Pi / OpenCode / Claude Code 另有斜杠命令，DSH 另有无人值守驱动 |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索八家宿主（Claude Code / Codex / Devin / DSH / Grok / OpenCode / Pi / ZCode）的历史对话 |
| 健康检查 | `doctor` 校验技能 frontmatter、manifest 引用与安装物；`specs --check` 校验规格内引用 |
| 生命周期管理 | `update`（模板三向合并）、`upgrade`（自更新：独立二进制走 GitHub Release，npm 安装走 npm，再经 npx 把已装的宿主插件升到同一版本）、`uninstall`、`ablate` / `restore` |

## 安装

### 方式一：npm（推荐）

```bash
npm i -g specrune
specrune version
```

- `specrune` 启动器需要 **Node.js >= 18**；五个宿主插件包（`specrune-opencode` 等）需要 **>= 20**。
- 推荐全局安装（`-g`）。`npx specrune <命令>` 也可以：经 npx 运行时，启动器先找一份稳定的 `specrune`——`SPECRUNE_BIN` 指了就用那份（哪怕更旧）；否则按 PATH → `npm root -g` 找，没有或更旧时在交互终端里当场 `npm i -g specrune@<同版本>`，再执行命令；CI、`--dry-run` 或没有终端时只打印该命令，不自动装。项目内安装（`npm i specrune`）仍不支持。
- 五个宿主插件包**不带 CLI**（不再依赖 `specrune` 包），整台机器共用上面这一份。装插件时若机器上还没有 `specrune`，安装器会当场 `npm i -g <插件同版本>` 补上；在 CI、`--dry-run` 或没有终端的环境里不自动装，直接打印该命令并以非 0 退出。这种情况下先手动 `npm i -g specrune`（或 npm 包里的 `specrune-<os>-<arch>` 平台包）再重跑安装。
- npm 下升级也用 `specrune upgrade`：二进制归 npm 管理，它不替换二进制，而是走 npm（`npm i -g specrune@latest`），再对当前项目里版本落后的每个已装宿主经 npx 取用同版本的安装器（如 `npx --yes specrune-opencode@<版本> install --scope project --dir <项目根>`）重装宿主插件；`--check` 只报告。宿主安装器自己没有 `upgrade`：只想重装一个宿主，就带上版本号重跑安装命令（`npx <npm 包>@<版本> install`；`<npm 包>` 见下文五宿主能力矩阵的「npm 包」列）。

### 方式二：独立二进制（GitHub Releases）

从 [Releases](https://github.com/SpecRune/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。产物名带版本号，格式为 `specrune_<版本>_<os>_<arch>`：

```bash
# Linux amd64 示例（版本号换成要下的那个）
VERSION=v0.10.0
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/checksums.txt
sha256sum -c --ignore-missing checksums.txt   # 可选：核对产物完整性
chmod +x specrune_${VERSION}_linux_amd64 && mv specrune_${VERSION}_linux_amd64 /usr/local/bin/specrune
```

这条路不分发 Node 启动器；这类安装可用 `specrune upgrade` 自更新（`--check` 只查不装）。

### 方式三：从源码构建

```bash
task build   # 产物在 bin/specrune；工具链与构建任务见 CONTRIBUTING.md
```

## 安装模式：global 与 project

技能与宿主插件支持两种安装范围。**同一宿主在同一台机器上只能选一种**：两处同时启用会让宿主每轮注入两次，技能也会在两处同名出现。

| 模式 | 适用场景 | 技能落点 | 项目里有什么 |
|---|---|---|---|
| **global**（`-g`；dsh 默认） | 一台机器多个项目共用 | `~/.agents/skills/`；Claude 另链 `~/.claude/skills/`，DSH 另链 `<DSH_HOME>/skills/` | 只有 `.specrune/` |
| **project**（安装器默认） | 项目锁版本 / 全局目录不可写 | `<项目>/.agents/skills/`；Claude 另链 `<项目>/.claude/skills/` | `.specrune/`、`.agents/skills/`、宿主目录（如 `.opencode/`） |

五宿主能力矩阵（`<adapter>` 是**宿主适配器**标识，不是操作系统，也不是机器名）：

| 适配器 | npm 包 | 插件安装 | 技能 `--scope` | 说明 |
|---|---|---|---|---|
| `opencode` | `specrune-opencode` | global / project | global / project | |
| `pi` | `specrune-pi` | global / project | global / project | |
| `claude` | `specrune-claude` | global / project | global / project | 通过 `.claude/skills` 链接/副本发现技能 |
| `codex` | `specrune-codex` | 仅 project | global / project | 插件传 global 会纠正为 project；技能本身可全局共享 |
| `dsh` | `specrune-dsh-host` | 仅 global | 仅 global | 插件与技能传 project 都会纠正为 global 并提示 |

首选的安装命令是 `npx <npm 包> install`（可带 `@<版本>`），安装器不进 npm 全局；事后的状态与卸载同样经 npx 取用（`npx <npm 包> status`、`npx <npm 包> uninstall`）。想把安装器常驻时，`npm i -g <npm 包> && <安装器> install` 是等价做法：安装器名与适配器同名（`specrune-opencode`、`specrune-pi` …），只有 DSH 是 `specrune-dsh-host` / `specrune-dsh`。不带子命令时安装器按 install 执行（等于显式写 `<安装器> install`），并在动手前打印本次 scope 与目标目录。

`specrune-windows` / `specrune-windows-amd64` 之类是 npm 按平台装的**二进制包**，不是安装器；安装器永远是 `specrune-<adapter>`。

`specrune-dsh-host` 还带一个 DSH 工作区面板 `specrune-panel`：任务看板、任务详情（产物/上下文/调研）、项目接入（初始化/导入/克隆/新建/登记）与 worktree 管理。面板随 `specrune-dsh install` 一起装配到 `<DSH_HOME>/specrune/`，不写进项目目录，也不需要单独安装。

### project 模式（默认）

```bash
cd <项目>
npx specrune-opencode install --developer 你的名字
```

安装器默认按 project 安装；缺 `.specrune/workflow.md` 时会先自动调用
`specrune init --dir <项目根> --developer <名字>`，不需要手动初始化。安装后项目里
会有 `.specrune/`、`.agents/skills/` 与宿主目录（OpenCode 为 `.opencode/`，
Claude 为 `.claude/`，Pi 为 `.pi/`，Codex 为 `.codex/`）。不带 `--dir` 时项目根按
最近的 `.specrune/` 祖先 → git worktree 根 → 当前目录识别。

升级时安装器只覆盖「上次由本工具写入且没被改过」的文件；内容对不上的文件默认
保留，并在结果里列出来。确认不需要这些内容后加 `--force`，覆盖前会把原文件
备份为 `<文件名>.bak`。

### global 模式（`-g`）

```bash
npm i -g specrune
specrune init --developer 你的名字   # global 安装不创建项目核心，按项目手动 init
npx specrune-opencode install -g   # -g 等价 --scope global
```

第一行的 `specrune` 是**整机唯一一份**，五个宿主共用它；`specrune-opencode`
之类的插件包只放宿主 glue 与安装器。忘了第一行也不会卡住——安装器发现没有
CLI 会替你装同版本（非交互环境除外，那时它打印命令并失败）。

`-g` 只装全局插件与全局技能，不创建 `.specrune/`。其他宿主同理：
`npx specrune-pi install -g`、`npx specrune-claude install -g`；DSH 装好后直接跑 `npx specrune-dsh-host install`（只有 global）。
已有 global 安装时，在项目里不带 scope 裸跑安装器（`npx specrune-opencode install`）会自动沿用 global 并只补当前项目的
`.specrune/`，不重复装全局插件。

## 快速开始

```bash
# 建任务并绑定到当前会话
specrune task create "做某件事" --slug do-something --description "背景与目标"
specrune task start do-something
```

只想建核心、不装宿主插件（CI / core-only）时，单独运行
`specrune init --developer 你的名字`。之后在 Pi / OpenCode / Claude Code / Codex / DSH
里正常对话，注入自动发生。

## 宿主内入口

11 个 `specrune-*` 技能由 `specrune skills install` 或宿主安装器装到共享根：global 模式为 `~/.agents/skills/`，project 模式为 `<项目>/.agents/skills/`。`init` 只建 `.specrune/`，不装技能。DSH 安装器在此基础上多装一个 `specrune-goal`（仅 DSH 可用，无人值守跑任务）。常用的几个：

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 prd / 任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-setup` / `specrune-spec-health` / `specrune-update-spec` | 项目初始化与规范建立 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、Claude Code 的斜杠命令由各插件包安装：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 的落位是 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`）。Codex 与 DSH 没有斜杠命令。命令只是用户手势，路由判据在技能里；模型也会按 description 自动加载技能，但 `specrune-setup` 只能由用户显式调用（`disable-model-invocation` / Codex `agents/openai.yaml`）。

## 技能、禁用与模式切换

技能由 CLI 统一分发，宿主安装器只调用 `specrune skills`：

```bash
specrune skills install --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <项目>] [--json]
specrune skills migrate --scope global|project [--dir <项目>] [--dry-run] [--force] [--json]
```

- `--adapter` 取 `opencode` / `pi` / `claude` / `codex` / `dsh`，是宿主适配器，不是 OS。
- `migrate` 搬整份清单：用户改过的文件留在源并告警（`--force` 才删）；DSH 只有 global，源清单含 DSH 时迁到 project 会被拒绝。
- 项目与全局两处同时存在时，`init` / `update` 只提示迁移，不自动搬。

global ↔ project 切换流程（以 OpenCode 为例）：

```bash
specrune-opencode uninstall --scope global
specrune skills remove --adapter opencode --scope global
cd <项目>
specrune-opencode install --scope project   # 缺 .specrune/ 会自动 init
```

### 按项目禁用

项目根放一个空文件 `.specrune-disabled` 即可关闭该项目的自动注入与宿主插件，删除即恢复；缺少 `.specrune/` 也视为禁用。禁用只影响自动注入与宿主插件，`specrune task` / `context` / `session` 等显式命令照常可用。`doctor` 会报告 `disabled` 状态与原因。

### 旧技能副本清理

旧版 init 可能在项目里留下 `.claude/skills/specrune-spec-bootstrap` 与 `.pi/skills/specrune-spec-bootstrap`（现名 `specrune-setup`）。`specrune update` 会自动清理未改动的副本，被改过的副本会保留并在 update / doctor 里报告，确认不再需要后手工删除。

## 常用命令

`specrune help` 是完整入口（含「我想做 X → 用哪条命令」速查表）。常用的几条：

| 命令 | 作用 |
| --- | --- |
| `specrune init` | 只建立 `.specrune/`（宿主插件与技能由 `skills` / 插件安装器管理） |
| `specrune skills <install\|remove\|status\|migrate>` | 安装 / 移除 / 检查 / 切换技能 scope |
| `specrune task <create\|start\|current\|finish\|archive>` | 任务全生命周期（另有 `list` / `show` / `next`） |
| `specrune context [--mode]` | 输出会话上下文（default / stable / volatile / phase …） |
| `specrune context compile --role <implement\|check\|research>` | 编译子代理上下文 |
| `specrune specs --check` | 校验规格内引用（可接 CI） |
| `specrune workflow [--template <native\|tdd>]` / `workflow sync` | 查看 / 切换工作流模板；补齐旧 workflow.md 的缺失状态块 |
| `specrune snapshot <list\|show\|diff>` | 注入快照回放 |
| `specrune session record` / `session log` / `mem search` | 记录、回看与检索会话 |
| `specrune import [--restore]` | 迁移存量项目（先备份，可回退） |
| `specrune doctor` | 研究与技能健康检查 |
| `specrune update` / `upgrade` / `uninstall` | 模板更新 / 自更新 / 卸载 |

## 参与开发

开发环境、仓库布局、PR 门禁与发版流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[MIT](LICENSE)。
