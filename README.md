<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/SpecRune/logo/refs/heads/main/v2/golden-ratio/SpecRune-E2-Dark-Lockup.svg">
    <img src="https://raw.githubusercontent.com/SpecRune/logo/refs/heads/main/v2/golden-ratio/SpecRune-E2-Lockup.svg" alt="SpecRune">
  </picture>
</p>

<p align="center">面向 AI 编码代理的规格驱动工作流引擎</p>

# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），支持 Pi、OpenCode、Codex、DSH 四种宿主接入（DSH 的集成装在机器级 `~/.dsh/`，不写进项目目录）。技能与宿主插件分 **global / project** 两种安装模式，同一宿主在同一台机器上二选一。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），勾选进度即真实进度 |
| 自动上下文注入 | 宿主钩子/插件拉起注入桥（Pi / OpenCode / DSH 共用 `hook-serve`，Codex 走专用事件适配），每轮注入开发者身份、git 状态、活跃任务、工作流阶段 |
| 注入可观测 | 每份注入落快照（含命中原因与裁剪原因），`snapshot list / show / diff` 可回放任意两轮 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译，四个宿主各自接线 |
| 技能与命令 | 11 个 `specrune-*` 技能（会话续接、需求收敛、实现、检查、收尾、规范维护、离线看板…），Pi / OpenCode / DSH 另有斜杠命令，四个宿主包均提供 `specrune-goal` |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索四家宿主（Codex / DSH / OpenCode / Pi）的历史对话 |
| 健康检查 | `doctor` 校验技能 frontmatter、manifest 引用与安装物；`specs --check` 校验规格内引用 |
| 生命周期管理 | `update`（模板三向合并）、`upgrade`（自更新：独立二进制走 GitHub Release，npm 安装走 npm，再经 npx 把已装的宿主插件升到同一版本）、`uninstall`、`ablate` / `restore` |

## 安装

### 方式一：npm（推荐）

```bash
npm i -g specrune
specrune version
```

- `specrune` 启动器需要 **Node.js >= 18**；四个宿主插件包（`specrune-opencode` 等）需要 **>= 20**。
- 推荐全局安装（`-g`）。`npx specrune <命令>` 也可以：首次经 npx 运行时启动器会自动补装同版本的 `specrune`。项目内安装（`npm i specrune`）仍不支持。
- 四个宿主插件包不带 CLI，整台机器共用上面这一份。装插件时若机器上还没有 `specrune`，安装器会当场 `npm i -g <插件同版本>` 补上；在 CI、`--dry-run` 或没有终端的环境里不自动装，这时先手动 `npm i -g specrune`（或 npm 包里的 `specrune-<os>-<arch>` 平台包）再重跑安装。
- npm 下升级也用 `specrune upgrade`（`--check` 只报告）。宿主安装器自己没有 `upgrade`：只想重装一个宿主，就带上版本号重跑安装命令（`npx <npm 包>@<版本> install`；`<npm 包>` 见下文四宿主能力矩阵的「npm 包」列）。

### 方式二：独立二进制（GitHub Releases）

从 [Releases](https://github.com/SpecRune/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。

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

技能与宿主插件支持两种安装范围：两处同时启用会让宿主每轮注入两次，技能也会在两处同名出现。

| 模式 | 适用场景 | 技能落点 | 项目里有什么 |
|---|---|---|---|
| **global**（`-g`，Codex 默认） | 一台机器多个项目共用，但只给该宿主 | 各宿主原生目录：Codex `~/.agents/skills/`、Pi `~/.pi/agent/skills/`、OpenCode `~/.config/opencode/skills/`、DSH `<DSH_HOME>/skills/` | 只有 `.specrune/` |
| **project**（OpenCode、Pi 默认） | 项目锁版本 / 跨宿主共享 | `<项目>/.agents/skills/` | `.specrune/`、`.agents/skills/`、宿主目录（如 `.opencode/`） |

四宿主能力矩阵（`<adapter>` 是**宿主适配器**标识，不是操作系统，也不是机器名）：

| 适配器 | npm 包 | 插件安装 | 技能 `--scope` | 说明 |
|---|---|---|---|---|
| `opencode` | `specrune-opencode` | global / project | global / project | |
| `pi` | `specrune-pi` | global / project | global / project | |
| `codex` | `specrune-codex` | global / project | global / project | [原生插件](plugins/codex/README.md) 默认管理三个会话 Hook，技能和子代理全局安装。macOS、Linux 的 arm64 和 x64 另带 [Goal 技能](plugins/codex/README.md#使用-codex-goal-或-persistent) 与 Bash 前置检查。安装后在 Codex 的 `/hooks` 审阅并信任 |
| `dsh` | `specrune-dsh-host` | 仅 global | global / project | 插件只自动装 global；技能可用 `--scope project` 写项目共享根 |

首选的安装命令是 `npx <npm 包> install`（可带 `@<版本>`），安装器不进 npm 全局；事后的状态与卸载同样经 npx 取用（`npx <npm 包> status`、`npx <npm 包> uninstall`）。想把安装器常驻时，`npm i -g <npm 包> && <安装器> install` 是等价做法。DSH 是例外：它是标准组合包，在 DSH 的 Plugins 页安装/更新/卸载（或 `dsh plugin --profile <profile> add specrune-dsh-host`），不走 npx 安装器；组合包自带 SpecRune CLI 依赖，并在激活时自动安装共享技能。

`specrune-windows` / `specrune-windows-amd64` 之类是 npm 按平台装的**二进制包**，不是安装器；安装器永远是 `specrune-<adapter>`。

`specrune-dsh-host` 在 DSH 中提供逐轮上下文注入的宿主桥，以及 implement、check、research 三个委派工具。自 0.4.0 起，任务看板、任务详情、项目接入和工作树管理移至独立的 SpecRune App。

### project 模式

```bash
cd <项目>
npx specrune-opencode install --developer 你的名字
```

OpenCode 安装器默认按 project 安装并自动完成初始化。安装后项目里会有 `.specrune/`、`.agents/skills/` 与宿主目录。

升级时安装器只覆盖「上次由本工具写入且没被改过」的文件；内容对不上的文件默认
保留，并在结果里列出来。确认不需要这些内容后加 `--force`，覆盖前会把原文件
备份为 `<文件名>.bak`。

### global 模式（`-g`）

```bash
npm i -g specrune
specrune init --developer 你的名字   # global 安装不创建项目核心，按项目手动 init
npx specrune-opencode install -g   # -g 等价 --scope global
```

第一行的 `specrune` 是**整机唯一一份**，四个宿主共用它；`specrune-opencode`
之类的插件包只放宿主 glue 与安装器。

`-g` 只装全局插件与全局技能，不创建 `.specrune/`。其他宿主同理：
`npx specrune-pi install -g`、`npx specrune-codex install -g`。DSH 是标准组合包，在 DSH 的 Plugins 页安装（或 `dsh plugin --profile <profile> add specrune-dsh-host`，只有 global）。

首次运行 `npx specrune-codex install` 时，Codex 默认使用原生插件管理 Hooks，需要支持本地插件市场的 Codex CLI。
已有安装沿用原方式。需要直接写入 `hooks.json` 时，全局安装用 `install -g --hooks file`，项目安装用 `install --scope project`。
切换前先[卸载原有安装](plugins/codex/README.md#切换安装方式)，避免重复注入。

## 快速开始

```bash
# 建任务并绑定到当前会话
specrune task create "做某件事" --slug do-something --description "背景与目标"
specrune task start do-something
```

只想建核心、不装宿主插件（CI / core-only）时，单独运行
`specrune init --developer 你的名字`。自动注入还需要安装并启用相应宿主的 Hooks 或插件。

## 宿主内入口

11 个共享技能由 `specrune skills install` 或宿主安装器安装。DSH 组合包激活时默认调用随包 CLI 自动安装共享技能，设置 `autoInstallSkills: false` 可关闭。

Codex、DSH、Pi 和 OpenCode 分别随宿主包提供 `specrune-goal`。在 macOS 和 Linux 上，用户可从终端明确授权[四端受控运行](docs/goal-guard/README.md)，逐步实施、独立评审、修复、复验和收尾。现有的 [Codex 原生 Goal 或 Persistent](plugins/codex/README.md#使用-codex-goal-或-persistent) 与 DSH 原生目标仍可单独使用。已有原生目标时继续沿用。使用 Goal 前请同步升级插件和 CLI，以便[按同一份清单核对验收](docs/goal-guard/README.md#让核心读取任务文档)。终端模式可先用 `preview` 查看范围，未同意时不占用工作树。用 `status --current --context-key KEY` 找回运行号和下一步。默认通过独立复审就停止，完成、提交和归档按需授权。

下表列出常用的共享技能。

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 prd / 任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-setup` / `specrune-spec-health` / `specrune-update-spec` | 项目初始化与规范建立 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、DSH 的斜杠命令由各插件包注册：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 的落位是 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`；DSH 的正文取自共享技能）。Codex 没有斜杠命令。命令只是用户手势，路由判据在技能里；模型也会按 description 自动加载技能，但 `specrune-setup` 只能由用户显式调用。

## 技能、禁用与模式切换

CLI 通过 `specrune skills` 统一分发共享技能。宿主专属的 Goal 技能随各自的插件安装。

```bash
specrune skills install --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <项目>] [--json]
specrune skills migrate --scope global|project [--dir <项目>] [--dry-run] [--force] [--json]
```

- 项目与全局两处同时存在时，`init` / `update` 只提示迁移，不自动搬。

global ↔ project 切换流程（以 OpenCode 为例）：

```bash
specrune-opencode uninstall --scope global
specrune skills remove --adapter opencode --scope global
cd <项目>
specrune-opencode install --scope project   # 缺 .specrune/ 会自动 init
```

### 按项目禁用

项目根放一个空文件 `.specrune-disabled` 即可关闭该项目的自动注入与宿主插件，删除即恢复。

### 旧技能副本清理

旧版 init 可能在项目里留下 `.pi/skills/specrune-spec-bootstrap`（现名 `specrune-setup`）。被改过的副本会保留，确认不再需要后手工删除。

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

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

[MIT + No Capture License (MITNC-1.1)](LICENSE)，SPDX：`LicenseRef-MITNC-1.1`。这是 source-available 许可，不是 OSI 开源许可（`NC` 指 No Capture）；许可正文与适用条件见 [LICENSE](LICENSE)，上游模板见 <https://github.com/the-shop/mitnc>。
