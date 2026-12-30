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

`-g` 只装全局插件与全局技能，不创建项目 `.specrune/`；进入项目后让 agent 初始化即可。其他宿主同理：`npx specrune-pi install -g`、`npx specrune-codex install -g`。

Codex 首次安装默认使用原生插件管理 Hooks，需要支持本地插件市场的 Codex CLI；已有安装沿用原方式。需要直接写入 `hooks.json` 时用 `install -g --hooks file`（全局）或 `install --scope project`（项目），切换前先[卸载原有安装](plugins/codex/README.md#切换安装方式)。

## 2. 使用

在宿主里打开项目后，直接用自然语言告诉 agent 要做什么即可。插件/钩子会在每轮会话注入开发者身份、git 状态、活跃任务和工作流阶段；任务、规范、检查、提交与归档都由 agent 按工作流完成，不需要你手动调用 CLI。

```mermaid
flowchart TD
    A[安装 CLI 与宿主插件] --> B[初始化 .specrune/]
    B --> C[生成项目 spec]
    C --> D{本次改动值得建任务?}
    D -- 否 --> E[直接修改或回答]
    D -- 是 --> F[创建任务]
    F --> G["Plan：收敛需求与设计"]
    G --> H[启动任务]
    H --> I["Execute：实现 → 检查 → 修复"]
    I --> J{检查通过?}
    J -- 否 --> I
    J -- 是 --> K["Finish：更新 spec、提交并开 PR"]
    K --> L[记录会话并归档]
    L --> C
```

### 新仓库初始化

新仓库（或尚未接入 SpecRune 的存量仓库）按下面顺序与 agent 配合即可：

```mermaid
flowchart TD
    S1["打开仓库，确认已有 git 提交"] --> S2["安装宿主插件（project 模式，或已 global 安装）"]
    S2 --> S3["对 agent 说：初始化 SpecRune"]
    S3 --> S4["选择任务位置：本地或在线 tracker"]
    S4 --> S5["对 agent 说：生成项目 spec"]
    S5 --> S6["agent 校验规范并确认上下文注入"]
    S6 --> S7["开始第一个任务"]
```

1. **打开仓库**。仓库最好先有 git 初始化和至少一次提交；没有的话直接让 agent 帮你初始化并提交。
2. **安装宿主插件**。新项目推荐 project 模式，安装方式见上节；若机器上已用 global 模式装过插件，打开项目后让 agent 初始化 `.specrune/` 即可。
3. **让 agent 初始化**。对 agent 说「初始化 SpecRune」。它会建立 `.specrune/`（project 安装器通常已自动完成），并询问任务存放位置：本地 `.specrune/tasks/`，或 GitHub / GitLab / Azure DevOps；你按偏好选择即可。
4. **让 agent 生成规范**。对 agent 说「生成项目 spec」或「刷新项目 spec」。agent 会分析仓库架构并写入 `.specrune/spec/`。这一步只能由你显式发起，agent 不会自动启动。
5. **确认校验结果**。agent 会检查规范引用和安装健康状态，并重启宿主会话验证每轮注入正常；你也可以直接问「检查一下 SpecRune 状态」。确认无误后开始第一个任务。
6. **让 agent 提交初始化产物**。project 模式下，agent 会把 `.specrune/`、`.agents/skills/` 和项目宿主目录（如 `.pi/`、`.opencode/`、`.codex/`）提交进仓库；`.specrune/.developer`、`.specrune/.runtime/` 等本机身份与运行状态不提交。

### spec

#### 1. 生成项目 spec

对 agent 说「初始化 SpecRune」或「刷新项目 spec」即可，agent 会按以下规则完成：

- 先检查 `.specrune/` 与现有规范，已有内容只补充或修正，不整篇重写；
- 分析仓库架构，按代码实际目录分层生成或刷新 `.specrune/spec/`，不会套用固定分层模板；
- 没有清晰分层时，允许直接把规范文件放在 `.specrune/spec/` 根目录，并在 `index.md` 用链接表格列出；
- 需要你确认时（例如任务放本地还是在线 tracker），agent 会停下来询问；
- 完成后 agent 会自行跑规范校验，确保引用有效，再向你汇报结果。

你只需要在 agent 分析后补充它无法从代码推断的业务规则或约定。

规范树结构：

```
.specrune/spec/<package>/<layer>/index.md   # 某层的入口（单仓库可省略 package）
.specrune/spec/<layer>/index.md             # 或直接按代码目录分层
.specrune/spec/*.md                         # 无分层时直接放根目录
```

#### 2. 维护项目 spec

- **任务收尾时自动沉淀**：每个任务收尾阶段，agent 会通过 `specrune-update-spec` 把跨任务、长期有效、可验证的规则写进对应规范；你也可以随时对 agent 说「把这条规则记进 spec」。
- **按需体检**：对 agent 说「检查一下项目规范有没有矛盾或过期内容」，它会调用 `specrune-spec-health` 做语义体检并汇报问题，不会擅自改代码。
- **规范引用校验**：agent 在修改规范或提交前会自行校验规范引用；你也可以要求它在提交前再次确认。
- **架构或目录调整**：直接告诉 agent「把某个分层改名/拆开/合并」，它会迁移目录、改写所有 `req:` 引用与 `spec/<layer>/` 路径、更新 `index.md`，再校验一遍。
- **手工修改**：你当然也可以直接编辑 `.specrune/spec/`；改内容后记得让 agent 同步 `index.md` 并校验。子代理读取哪些规范由每个任务的 `implement.jsonl` / `check.jsonl` 决定，spec frontmatter 仅作展示，不控制注入。

### workflow

#### 1. 使用流程

工作以任务为单位，每个会话最多有一个活跃任务；agent 根据当前任务状态自动推进 Plan → Execute → Finish 三个阶段。小改动（错别字、简单问答）可以直接做，agent 判断是否值得建任务。

```mermaid
flowchart LR
    P1[描述需求] --> P2["Plan：agent 写 prd / design / implement"]
    P2 --> P3["你确认后 agent 启动任务"]
    P3 --> E1["Execute：加载规范并实现"]
    E1 --> E2["独立检查并写 review.md"]
    E2 --> E3{无新 blocker/major?}
    E3 -- 否 --> E4[修复] --> E2
    E3 -- 是 --> F1["Finish：更新规范"]
    F1 --> F2["提交、推送并开 PR"]
    F2 --> F3[记录会话并归档]
```

| 阶段 | 你怎么做 | Agent 做什么 |
| --- | --- | --- |
| 0. 建任务 | 描述需求；小改动可直接让 agent 做 | 判断是否需要建任务；需要时创建任务并绑定当前会话 |
| 1. Plan | 回答澄清问题，确认边界与验收标准 | `specrune-brainstorm` 写 `prd.md`（必要时补 `design.md` / `implement.md`）、整理上下文清单，然后启动任务 |
| 2. Execute | 观察，必要时打断或补充方向 | `specrune-before-dev` 加载约束 → 实现 → 派发独立检查写 `review.md` → 修复并循环，直到无新的 blocker/major |
| 3. Finish | 决定是否合并 PR | `specrune-update-spec` 更新规范 → 提交、推送、开 PR → 记录会话并归档任务 |

你在宿主里通常只需要这几句话：

| 你想做什么 | 对 agent 说 | 对应能力 |
| --- | --- | --- |
| 开始或续接工作 | 「接着做」/ 直接描述新需求 | `specrune-next` 加载上下文、看活跃任务、路由到下一步 |
| 收敛模糊需求 | 「先帮我理清这个需求」 | `specrune-brainstorm` 收敛成 PRD 或任务拆分 |
| 实现、检查、收尾 | 「继续推进当前任务」 | `specrune-before-dev` / 独立检查 / `specrune-finish-work` |
| 初始化或建立规范 | 「初始化 SpecRune」/「生成项目 spec」 | `specrune-setup`（只能由你显式发起） |
| 规范体检或沉淀经验 | 「检查规范」/「把这条记进 spec」 | `specrune-spec-health` / `specrune-update-spec` |
| 看整体状态或复盘 | 「打开看板」/「复盘这个问题」 | `specrune-board` / `specrune-break-loop` / `specrune-meta` |

Pi、OpenCode、DSH 也提供同名斜杠命令（如 `/specrune-start`、`/specrune-next`、`/specrune-finish-work`；OpenCode 落位为 `/specrune/start` 等）；Codex 直接对 agent 说话即可。所有任务状态、规范校验、快照与归档都由 agent 内部完成，你不需要手敲 CLI。

项目根放一个空文件 `.specrune-disabled` 可临时关闭该项目的自动注入与宿主插件，删除即恢复。

## 3. 可定制功能

### 1. 修改 workflow

`.specrune/workflow.md` 是本地工作流的唯一来源。想调整阶段、步骤顺序、分诊规则或每轮注入的面包屑文案时，直接告诉 agent 你的要求，它会修改文件并保证解析契约完整：

- `## Phase Index` 标题；
- 每个 `[workflow-state:*]` 状态块（含对应的 `[/workflow-state:*]` 收尾，块名与 `{task}` 占位符不要随意改）；
- 每个 `#### N.M` 步骤标题（必做步不可缺失）。

改完后 agent 会自行验证工作流仍可解析。

也可以让 agent 切换自带模板或补齐旧文件缺失的状态块：

- **切换模板**：对 agent 说「把工作流切换成 tdd 模板」。可选 `native`（默认：PRD → 设计 → 实现 → 验收 → 归档）或 `tdd`（先写失败测试再实现）。agent 会保留你的本地改动，必要时先生成一份新文件供你对比，不会静默覆盖。
- **补齐状态块**：旧版 `workflow.md` 缺少状态块时，让 agent「同步工作流状态块」即可，它只补缺失部分。
- **升级保护**：手动改过的模板文件会被视为「用户已修改」，后续版本更新前会询问，不会静默覆盖；不要手改 `.specrune/.template-hashes.json`。

其他常见定制入口：

| 想改什么 | 位置 / 做法 |
|---|---|
| 编码约定、契约、检查清单 | 让 agent 更新 `.specrune/spec/<pkg>/<layer>/*.md` 或 `spec/guides/` |
| 子代理做什么 | `.pi/agents/`、`.opencode/agents/`、`.codex/agents/` |
| 每轮注入什么上下文 | 任务级 `implement.jsonl` / `check.jsonl`；`.specrune/config.yaml` 中的注入关键字等配置 |
| 技能 | 自带 `specrune-*` 技能会被升级重写；自定义请新增项目本地技能目录 |
| 斜杠命令 | Pi：`.pi/prompts/*.md`；OpenCode：`.opencode/commands/**/*.md` |
| 会话记录与提交行为 | `.specrune/config.yaml`（如 `session_commit_message`、`session_auto_commit`） |

### 2. 修改 spec

- **布局**：`.specrune/spec/` 下按包/层组织，`index.md` 是入口；monorepo 在 `.specrune/config.yaml` 用 `packages:` 声明包边界。项目没有清晰分层时可全部放根目录，并在 `spec/index.md` 用链接表格列出。
- **改内容**：直接告诉 agent 要新增、修正或废弃哪条规则，也可以自己编辑对应文件；每条规则尽量指向真实文件/命令与原因，能由测试/检查器决定的规则优先落成检查并引用它。改完让 agent 校验引用即可。
- **改布局**：对 agent 说「把某个分层改名/拆分/合并」，它会迁移目录、改写所有 `req:<old>/` 与 `spec/<old>/` 引用（规范、代码注释、工作流模板）、更新 `index.md`，再校验并修正报告。
- **增删索引**：`index.md` 的 `## Guidelines Index` 表格行必须是指向真实文件的 Markdown 链接；指向不存在的文件或根目录未收录文件都会被校验报告，让 agent 处理即可。
- **规范内容归属**：`.specrune/spec/`、tasks 与 workspace 属于用户数据，版本更新永不覆盖；升级只会更新模板与自带技能。行为真正改变时先更新 spec，再让代码跟上。

## 参与开发

开发环境、仓库布局、PR 门禁与发版流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

[MIT + No Capture License (MITNC-1.1)](LICENSE)，SPDX：`LicenseRef-MITNC-1.1`。这是 source-available 许可，不是 OSI 开源许可（`NC` 指 No Capture）；许可正文与适用条件见 [LICENSE](LICENSE)，上游模板见 <https://github.com/the-shop/mitnc>。
