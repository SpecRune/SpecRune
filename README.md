<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/SpecRune/logo/refs/heads/main/v2/golden-ratio/SpecRune-E2-Dark-Lockup.svg">
    <img src="https://raw.githubusercontent.com/SpecRune/logo/refs/heads/main/v2/golden-ratio/SpecRune-E2-Lockup.svg" alt="SpecRune">
  </picture>
</p>

<p align="center">面向 AI 编码代理的规格驱动工作流引擎</p>

# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**。AI 写代码很快，但「该做什么、做到哪、是不是真的做对了」需要一条可执行的轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），支持 Pi、OpenCode、Codex、DSH 四种宿主。技能与宿主插件支持 **global / project** 两种安装范围，同一宿主在同一台机器上二选一。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），进度即真实状态 |
| 自动上下文注入 | 宿主钩子/插件拉起注入桥，每轮注入开发者身份、git 状态、活跃任务与工作流阶段；快照可回放 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译 |
| 技能与命令 | 11 个 `specrune-*` 技能、Pi / OpenCode / DSH 斜杠命令、DSH 无人值守驱动 |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索四家宿主的历史对话 |
| 生命周期管理 | `update` 三向合并、`upgrade` 自更新、`uninstall`、`ablate` / `restore` |

## 1. 安装

### 前置要求

- `specrune` 启动器需要 **Node.js >= 18**。
- 四个宿主插件包（`specrune-opencode` 等）需要 **Node.js >= 20**。

### 方式一：npm（推荐）

```bash
npm i -g specrune
specrune version
```

- `npx specrune <命令>` 也能用：首次经 npx 运行时会自动补装同版本的 `specrune`。项目内安装（`npm i specrune`）不支持。
- 四个宿主插件包不带 CLI，整台机器共用上面这一份。装插件时若机器上还没有 `specrune`，安装器会自动补装；CI、`--dry-run` 或无终端环境下不会自动装，需先手动安装 CLI。
- 升级请用 `specrune upgrade`（`--check` 只检查不安装）。

### 方式二：独立二进制（GitHub Releases）

从 [Releases](https://github.com/SpecRune/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。

```bash
VERSION=v0.10.0
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/checksums.txt
sha256sum -c --ignore-missing checksums.txt
chmod +x specrune_${VERSION}_linux_amd64 && mv specrune_${VERSION}_linux_amd64 /usr/local/bin/specrune
```

独立二进制不包含 Node 启动器，同样通过 `specrune upgrade` 自更新。

### 方式三：从源码构建

```bash
task build   # 产物在 bin/specrune；工具链与构建任务见 CONTRIBUTING.md
```

### 选择安装范围：global 与 project

两处同时启用会让宿主每轮注入两次，技能也会在两处同名出现，只选一种。

| 模式 | 适用场景 | 技能落点 | 项目里有什么 |
|---|---|---|---|
| **global**（`-g`，Codex 默认） | 一台机器多个项目共用，只给该宿主 | 各宿主原生目录：Codex `~/.agents/skills/`、Pi `~/.pi/agent/skills/`、OpenCode `~/.config/opencode/skills/`、DSH `<DSH_HOME>/skills/` | 只有 `.specrune/` |
| **project**（OpenCode、Pi 默认） | 项目锁版本 / 跨宿主共享 | `<项目>/.agents/skills/` | `.specrune/`、`.agents/skills/`、宿主目录（如 `.opencode/`） |

四宿主能力矩阵（`<adapter>` 是宿主适配器标识）：

| 适配器 | npm 包 | 插件安装 | 技能 `--scope` | 说明 |
|---|---|---|---|---|
| `opencode` | `specrune-opencode` | global / project | global / project | |
| `pi` | `specrune-pi` | global / project | global / project | |
| `codex` | `specrune-codex` | global / project | global / project | 默认经原生插件管理三个 Hooks；安装后在 Codex 的 `/hooks` 审阅并信任 |
| `dsh` | `specrune-dsh-host` | 仅 global | global / project | 在 DSH 的 Plugins 页安装/更新/卸载，或 `dsh plugin --profile <profile> add specrune-dsh-host`；组合包自带 CLI 依赖并自动安装共享技能 |

安装器首选 `npx <npm 包> install`，可带 `@<版本>`；状态与卸载用 `npx <npm 包> status` / `npx <npm 包> uninstall`。也可常驻：`npm i -g <npm 包> && <安装器> install`。

**project 模式**（以 OpenCode 为例，安装器会自动初始化 `.specrune/`）：

```bash
cd <项目>
npx specrune-opencode install --developer 你的名字
```

升级时只覆盖「上次由本工具写入且没被改过」的文件；内容不一致的文件默认保留并列出来，确认后可加 `--force`（原文件备份为 `<文件名>.bak`）。

**global 模式**：

```bash
npm i -g specrune
npx specrune-opencode install -g   # -g 等价 --scope global
```

`-g` 只装全局插件与全局技能，不创建项目 `.specrune/`；进入项目后按需执行 `specrune init --developer 你的名字`。其他宿主同理：`npx specrune-pi install -g`、`npx specrune-codex install -g`。

Codex 首次安装默认使用原生插件管理 Hooks，需要支持本地插件市场的 Codex CLI；已有安装沿用原方式。需要直接写入 `hooks.json` 时用 `install -g --hooks file`（全局）或 `install --scope project`（项目），切换前先[卸载原有安装](plugins/codex/README.md#切换安装方式)。

## 2. 使用

在宿主里打开项目即可。插件/钩子会在每轮会话注入开发者身份、git 状态、活跃任务和工作流阶段；你也可以用斜杠命令或直接描述需求。

```mermaid
flowchart TD
    A[安装 CLI 与宿主插件] --> B[初始化 .specrune/]
    B --> C[生成项目 spec]
    C --> D{本次改动值得建任务?}
    D -- 否 --> E[直接修改或回答]
    D -- 是 --> F[task create 建任务]
    F --> G[Plan: brainstorm 写 prd/design]
    G --> H[task start]
    H --> I[Execute: implement → check → 修复]
    I --> J{检查通过?}
    J -- 否 --> I
    J -- 是 --> K[Finish: 更新 spec + 提交/开 PR]
    K --> L[finish → session record → archive]
    L --> C
```

### spec

#### 1. 生成项目 spec

1. 建立 `.specrune/`。宿主安装器（project 模式）会自动初始化；只建核心或 global 安装时运行：

   ```bash
   specrune init --developer 你的名字
   ```

2. 让 AI 建立/刷新项目规范。该入口只能由用户显式调用（`specrune-setup` 不会自动启动），在宿主里明确要求「初始化 SpecRune / 刷新项目 spec」即可。它会：
   - 检查 `.specrune/` 状态与现有规范；
   - 分析仓库架构，按代码实际分层生成或刷新 `.specrune/spec/`；
   - 确认任务存放位置：本地 `.specrune/tasks/`，或 GitHub / GitLab / Azure DevOps（写入 `config.yaml` 的 `external_tracker`，只经 `specrune task tracker init` 持久化）。
3. 生成后可查看与校验：

   ```bash
   specrune packages      # 列出识别的包
   specrune specs         # 列出规范文件
   specrune specs --check # 校验规范内引用，必须通过
   ```

规范树默认结构：

```
.specrune/spec/<package>/<layer>/index.md   # 某层的入口（单仓库可省略 package）
.specrune/spec/<layer>/index.md             # 或直接按代码目录分层
.specrune/spec/*.md                         # 无分层时直接放根目录
```

分层取自仓库真实目录，而不是固定菜单；没有合适分层时直接放根目录文件，并在 `.specrune/spec/index.md` 的表格里用 Markdown 链接列出。

#### 2. 维护项目 spec

- **随任务沉淀**：任务收尾阶段的 `specrune-update-spec` 会把本次学到的跨任务、长期有效、可验证的规则写进对应 spec；只写「代码本身说不出来」的约束、边界与原因。
- **定期体检**：调用 `specrune-spec-health` 检查矛盾、过期断言、未收录概念、术语漂移、缺失引用等语义问题（按需执行，不作为 CI 门禁）。
- **CI / 提交前校验**：

  ```bash
  specrune specs --check
  specrune doctor
  ```

- **手工修改**：直接改 `.specrune/spec/` 下的文件，内容变了就同步 `index.md` 的索引表；新增/重命名分层时同步更新所有 `req:` 引用与 `spec/<layer>/` 路径，再跑 `specs --check`。
- **注入范围**：子代理看哪些规范由每个任务的 `implement.jsonl` / `check.jsonl` 决定，spec frontmatter 仅作展示，不控制注入。

### workflow

#### 1. 使用流程

工作以任务为单位，每个会话最多绑定一个活跃任务；工作流分为 Plan → Execute → Finish 三个阶段，状态决定下一步。

| 阶段 | 你做什么 | AI / 命令做什么 |
|---|---|---|
| 0. 建任务 | 描述需求；小改动（错别字、简单问答）可直接做 | `specrune task create "<标题>" --slug <ascii-slug> --description "<交付物>"` |
| 1. Plan | 确认边界与验收标准 | `specrune-brainstorm` 写 `prd.md`（必要时 `design.md` / `implement.md`）、整理 `implement.jsonl` / `check.jsonl`，然后 `specrune task start` |
| 2. Execute | 观察或随时打断 | `specrune-before-dev` 加载约束 → 派发 `specrune-implement` → 新的 `specrune-check` 写 `review.md` → 修复并循环，直到无新的 blocker/major |
| 3. Finish | 决定是否合并 PR | `specrune-update-spec` 更新规范 → 提交、推送、开 PR → `specrune task finish` → `specrune session record` → `specrune task archive <task>` |

```mermaid
flowchart LR
    P1[task create] --> P2["Plan: prd.md / design.md / implement.md"]
    P2 --> P3[task start]
    P3 --> E1["Execute: before-dev → implement"]
    E1 --> E2["check 写 review.md"]
    E2 --> E3{无新 blocker/major?}
    E3 -- 否 --> E4[修复] --> E2
    E3 -- 是 --> F1["Finish: update-spec"]
    F1 --> F2[提交 / 推送 / 开 PR]
    F2 --> F3[task finish]
    F3 --> F4[session record]
    F4 --> F5[task archive]
```

宿主内常用入口：

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 PRD 或任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-setup` / `specrune-spec-health` / `specrune-update-spec` | 初始化与建立规范 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、DSH 的斜杠命令由各插件注册：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 为 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`）；Codex 没有斜杠命令。技能也会按描述自动加载，只有 `specrune-setup` 必须由用户显式调用。

常用 CLI：

| 命令 | 作用 |
| --- | --- |
| `specrune task <create\|start\|current\|finish\|archive>` | 任务全生命周期（另有 `list` / `show` / `next`） |
| `specrune context [--mode]` | 输出会话上下文（stable / volatile / phase 等） |
| `specrune context compile --role <implement\|check\|research>` | 编译子代理上下文 |
| `specrune snapshot <list\|show\|diff>` | 回放任意两轮注入快照 |
| `specrune session record` / `session log` / `mem search` | 记录、回看与检索历史会话 |
| `specrune workflow` / `specrune workflow sync` | 查看/切换工作流模板，补齐缺失状态块 |
| `specrune skills <install\|remove\|status\|migrate>` | 安装 / 移除 / 检查 / 切换技能范围 |
| `specrune doctor` / `specrune update` / `specrune upgrade` | 健康检查 / 模板更新 / 自更新 |

项目根放一个空文件 `.specrune-disabled` 可临时关闭该项目的自动注入与宿主插件，删除即恢复。

## 3. 可定制功能

### 1. 修改 workflow

`.specrune/workflow.md` 是本地工作流的唯一来源，可以改阶段、步骤顺序、分诊规则和每轮面包屑文案。但以下结构是解析契约，必须保持完整：

- `## Phase Index` 标题；
- 每个 `[workflow-state:*]` 状态块（含对应的 `[/workflow-state:*]` 收尾，块名与 `{task}` 占位符不要随意改）；
- 每个 `#### N.M` 步骤标题（必做步不可缺失）。

改动后用命令验证仍可解析：

```bash
specrune context --mode phase
specrune context --mode record
```

切换自带模板或补齐旧文件的状态块：

```bash
specrune workflow --list                 # 查看模板（native / tdd）
specrune workflow --template tdd         # 切换模板
specrune workflow --template tdd --force # 覆盖本地改动
specrune workflow --template tdd --create-new # 写入 workflow.md.new 先比对
specrune workflow sync                   # 补齐缺失的状态块
specrune workflow sync --check           # 只报告缺失块
```

手动改过的模板文件会被 `specrune update` 视为「用户已修改」，更新前会询问，不会静默覆盖。不要手改 `.specrune/.template-hashes.json`。

其他常见定制入口：

| 想改什么 | 位置 |
|---|---|
| 编码约定、契约、检查清单 | `.specrune/spec/<pkg>/<layer>/*.md` 或 `spec/guides/` |
| 子代理做什么 | `.pi/agents/`、`.opencode/agents/`、`.codex/agents/` |
| 每轮注入什么上下文 | 任务级 `implement.jsonl` / `check.jsonl`；`.specrune/config.yaml` 中的注入关键字等配置 |
| 技能 | 自带 `specrune-*` 技能会被 `specrune update` 重写；自定义请新增项目本地技能目录 |
| 斜杠命令 | Pi：`.pi/prompts/*.md`；OpenCode：`.opencode/commands/**/*.md` |
| 会话记录与提交行为 | `.specrune/config.yaml`（如 `session_commit_message`、`session_auto_commit`） |

### 2. 修改 spec

- **布局**：`.specrune/spec/` 下按包/层组织，`index.md` 是入口；monorepo 在 `.specrune/config.yaml` 用 `packages:` 声明包边界。项目没有清晰分层时可全部放根目录，并在 `spec/index.md` 用链接表格列出。
- **改内容**：直接编辑对应文件或在宿主里让 AI 更新；每条规则尽量指向真实文件/命令与原因，能由测试/检查器决定的规则优先落成检查并引用它。写完跑 `specrune specs --check`。
- **改布局**：

  ```bash
  git mv .specrune/spec/<old> .specrune/spec/<new>
  ```

  随后改写所有 `req:<old>/` 与 `spec/<old>/` 引用（规范、代码注释、工作流模板），更新 `index.md`，运行 `specrune specs --check` 并修正报告。
- **增删索引**：`index.md` 的 `## Guidelines Index` 表格行必须是指向真实文件的 Markdown 链接；指向不存在的文件或根目录未收录文件都会被 `specs --check` 报告。
- **规范内容归属**：`.specrune/spec/`、tasks 与 workspace 属于用户数据，`specrune update` 永不覆盖；版本升级只会更新模板与自带技能。行为真正改变时先更新 spec，再让代码跟上。

## 参与开发

开发环境、仓库布局、PR 门禁与发版流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

[MIT + No Capture License (MITNC-1.1)](LICENSE)，SPDX：`LicenseRef-MITNC-1.1`。这是 source-available 许可，不是 OSI 开源许可（`NC` 指 No Capture）；许可正文与适用条件见 [LICENSE](LICENSE)，上游模板见 <https://github.com/the-shop/mitnc>。
