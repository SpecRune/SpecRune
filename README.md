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

```mermaid
flowchart TD
    A[开始安装] --> B{安装渠道}
    B -- npm 推荐 --> C["npm i -g specrune<br/>Node >= 18；宿主插件 Node >= 20"]
    B -- 独立二进制 --> D["GitHub Releases 下载平台文件<br/>校验 checksums.txt 后放入 PATH"]
    C --> E{安装范围}
    D --> E
    E -- project --> F["进入项目根目录<br/>npx specrune-adapter install --developer 名字<br/>自动初始化 .specrune/"]
    E -- global --> G["npx specrune-adapter install -g<br/>进入项目后由 agent 初始化 .specrune/"]
    F --> H[打开宿主]
    G --> H
    H --> I["升级：specrune upgrade"]
```

### 安装命令

```bash
# npm（推荐）
npm i -g specrune
specrune version

# 独立二进制（Linux amd64 示例）
VERSION=v0.20.0
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/checksums.txt
sha256sum -c --ignore-missing checksums.txt
chmod +x specrune_${VERSION}_linux_amd64 && mv specrune_${VERSION}_linux_amd64 /usr/local/bin/specrune
```

### 四宿主矩阵

| 适配器 | npm 包 | 插件安装 | 技能 `--scope` | 说明 |
|---|---|---|---|---|
| `opencode` | `specrune-opencode` | global / project | global / project | |
| `pi` | `specrune-pi` | global / project | global / project | |
| `codex` | `specrune-codex` | global / project | global / project | 默认经原生插件管理三个 Hooks；安装后在 Codex 的 `/hooks` 审阅并信任 |
| `dsh` | `specrune-dsh-host` | 仅 global | global / project | 在 DSH 的 Plugins 页安装/更新/卸载，或 `dsh plugin --profile <profile> add specrune-dsh-host`；组合包自带 CLI 依赖并自动安装共享技能 |

### 范围对照

| 模式 | 适用场景 | 技能落点 | 项目里有什么 |
|---|---|---|---|
| **global**（`-g`，Codex 默认） | 一台机器多个项目共用，只给该宿主 | 各宿主原生目录：Codex `~/.agents/skills/`、Pi `~/.pi/agent/skills/`、OpenCode `~/.config/opencode/skills/`、DSH `<DSH_HOME>/skills/` | 只有 `.specrune/` |
| **project**（OpenCode、Pi 默认） | 项目锁版本 / 跨宿主共享 | `<项目>/.agents/skills/` | `.specrune/`、`.agents/skills/`、宿主目录（如 `.opencode/`） |

```bash
# project（以 OpenCode 为例）
cd <项目>
npx specrune-opencode install --developer 你的名字

# global
npx specrune-opencode install -g

# 状态 / 卸载
npx specrune-opencode status
npx specrune-opencode uninstall
```

Codex 切换安装方式前先[卸载原有安装](plugins/codex/README.md#切换安装方式)。

## 2. 使用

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

```mermaid
flowchart TD
    S1["打开仓库<br/>确认已有 git 提交"] --> S2["安装宿主插件<br/>project 模式或 global 模式"]
    S2 --> S3["对 agent 说：初始化 SpecRune"]
    S3 --> S4["agent 建立 .specrune/<br/>询问任务位置"]
    S4 --> S5{任务位置}
    S5 -- 本地 --> S6[".specrune/tasks/"]
    S5 -- 在线 --> S7[GitHub / GitLab / Azure DevOps]
    S6 --> S8["对 agent 说：生成项目 spec"]
    S7 --> S8
    S8 --> S9["agent 分析架构<br/>生成或刷新 .specrune/spec/"]
    S9 --> S10["agent 校验规范引用与安装状态<br/>重开会话确认注入"]
    S10 --> S11["agent 提交初始化产物<br/>.specrune/ + 技能 + 宿主目录"]
    S11 --> S12[开始第一个任务]
```

### spec

#### 1. 生成项目 spec

```mermaid
flowchart TD
    A["对 agent 说：<br/>初始化 SpecRune / 刷新项目 spec"] --> B[检查 .specrune/ 与现有规范]
    B --> C{已有规范?}
    C -- 有 --> D[只补充或修正<br/>不整篇重写]
    C -- 无 --> E[分析仓库架构]
    D --> E
    E --> F{有清晰分层?}
    F -- 有 --> G["按真实目录生成<br/>spec/package/layer/index.md"]
    F -- 无 --> H["根目录生成 spec/*.md<br/>index.md 链接表格列出"]
    G --> I[需要时询问任务位置]
    H --> I
    I --> J[agent 校验规范引用]
    J --> K[向用户汇报结果]
```

#### 2. 维护项目 spec

```mermaid
flowchart TD
    A{你告诉 agent 什么?} --> B[任务收尾 / 把这条规则记进 spec]
    A --> C[检查规范有没有矛盾或过期内容]
    A --> D[把某个分层改名 / 拆分 / 合并]
    A --> E[修改了 spec 内容或索引]
    B --> B1["agent 用 specrune-update-spec<br/>沉淀跨任务、长期、可验证规则"]
    C --> C1["agent 用 specrune-spec-health<br/>汇报问题，不改代码"]
    D --> D1["agent 迁移目录、改写 req: 与 spec 路径<br/>更新 index.md"]
    E --> E1[agent 同步索引并校验]
    B1 --> F[agent 校验规范引用]
    C1 --> F
    D1 --> F
    E1 --> F
    F --> G[汇报结果]
```

### workflow

#### 1. 使用流程

```mermaid
flowchart LR
    P1[描述需求] --> P2["Plan：agent 写 prd / design / implement"]
    P2 --> P3["你确认后 agent 启动任务"]
    P3 --> E1["Execute：agent 加载规范并实现"]
    E1 --> E2["独立检查并写 review.md"]
    E2 --> E3{无新 blocker/major?}
    E3 -- 否 --> E4[修复] --> E2
    E3 -- 是 --> F1["Finish：agent 更新规范"]
    F1 --> F2["提交、推送并开 PR"]
    F2 --> F3[记录会话并归档]
```

### 宿主入口

```mermaid
flowchart LR
    U1["「接着做」/ 直接描述新需求"] --> A1["specrune-next"]
    U2["「先帮我理清这个需求」"] --> A2["specrune-brainstorm"]
    U3["「继续推进当前任务」"] --> A3["before-dev → 实现 → 独立检查 → finish-work"]
    U4["「初始化 SpecRune」/「生成项目 spec」"] --> A4["specrune-setup<br/>仅用户显式发起"]
    U5["「检查规范」/「把这条记进 spec」"] --> A5["specrune-spec-health / specrune-update-spec"]
    U6["「打开看板」/「复盘这个问题」"] --> A6["specrune-board / specrune-break-loop / specrune-meta"]
    U7["Pi / OpenCode / DSH 斜杠命令；Codex 直接说需求"] --> A7[同名入口]
    U8["项目根放 .specrune-disabled"] --> A8[关闭自动注入；删除即恢复]
```

## 3. 可定制功能

### 1. 修改 workflow

```mermaid
flowchart TD
    A{你想改什么?} --> B[阶段 / 步骤顺序 / 分诊规则 / 面包屑]
    A --> C[切换模板 native / tdd]
    A --> D[补齐旧文件缺失状态块]
    B --> B1["agent 修改 .specrune/workflow.md"]
    B1 --> B2["保持解析契约<br/>Phase Index / workflow-state 块 / N.M 步骤标题"]
    B2 --> B3[agent 验证工作流可解析]
    C --> C1["agent 切换模板<br/>保留本地改动，必要时生成新文件对比"]
    D --> D1[agent 只补缺失状态块]
    C1 --> B3
    D1 --> B3
```

```mermaid
flowchart LR
    U[版本更新] --> V{.specrune/workflow.md 被手动改过?}
    V -- 否 --> W[按模板更新]
    V -- 是 --> X[询问用户，不静默覆盖]
```

### 常见定制入口

```mermaid
flowchart LR
    O1[改编码约定 / 契约 / 检查清单] --> T1[".specrune/spec/pkg/layer/*.md<br/>或 spec/guides/"]
    O2[改子代理行为] --> T2[".pi/agents/<br/>.opencode/agents/<br/>.codex/agents/"]
    O3[改每轮注入上下文] --> T3["任务级 implement.jsonl / check.jsonl<br/>config.yaml 注入关键字"]
    O4[加自定义技能] --> T4["项目本地技能目录<br/>自带 specrune-* 技能升级会重写"]
    O5[改斜杠命令] --> T5[".pi/prompts/*.md<br/>.opencode/commands/**/*.md"]
    O6[改会话记录 / 提交行为] --> T6["config.yaml<br/>session_commit_message / session_auto_commit"]
```

### 2. 修改 spec

```mermaid
flowchart TD
    A{你想改什么?} --> B[改内容]
    A --> C[改布局：分层改名 / 拆分 / 合并]
    A --> D[增删索引]
    B --> B1["告诉 agent 或自行编辑"]
    B1 --> B2["优先引用真实文件 / 命令 / 检查器"]
    C --> C1["agent 迁移目录<br/>改写 req: 引用与 spec 路径<br/>更新 index.md"]
    D --> D1["agent 更新 index.md<br/>链接表格指向真实文件"]
    B2 --> E[agent 校验规范引用并修正]
    C1 --> E
    D1 --> E
    E --> F{行为是否改变?}
    F -- 是 --> G[先更新 spec 再改代码]
    F -- 否 --> H[完成]
```

```mermaid
flowchart LR
    U[版本更新] --> S[".specrune/spec/、tasks、workspace 属于用户数据"]
    S --> K[永不覆盖]
```

## 参与开发

开发环境、仓库布局、PR 门禁与发版流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[![License: MITNC-1.1](https://img.shields.io/badge/License-MITNC--1.1-red.svg)](https://github.com/the-shop/mitnc/blob/v1.1/LICENSE)

[MIT + No Capture License (MITNC-1.1)](LICENSE)，SPDX：`LicenseRef-MITNC-1.1`。这是 source-available 许可，不是 OSI 开源许可（`NC` 指 No Capture）；许可正文与适用条件见 [LICENSE](LICENSE)，上游模板见 <https://github.com/the-shop/mitnc>。
