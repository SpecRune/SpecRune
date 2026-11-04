# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），二进制本身不依赖 Node / Python；npm 安装渠道需要 Node.js >= 18 运行启动器。支持 Pi、OpenCode、Claude Code、Codex、DSH 五种宿主接入（DSH 的集成装在机器级 `~/.dsh/`，不写进项目目录）。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），勾选进度即真实进度 |
| 自动上下文注入 | 宿主钩子/插件拉起注入桥（Pi / OpenCode / DSH 共用 `hook-serve`，Claude Code / Codex 走专用事件适配），每轮注入开发者身份、git 状态、活跃任务、工作流阶段 |
| 注入可观测 | 每份注入落快照（含命中原因与裁剪原因），`snapshot list / show / diff` 可回放任意两轮 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译，五个宿主各自接线 |
| 技能与命令 | 11 个 `specrune-*` 技能（会话续接、需求收敛、实现、检查、收尾、规范维护、离线看板…），Pi / OpenCode / Claude Code 另有斜杠命令入口 |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索八家宿主（Claude Code / Codex / Devin / DSH / Grok / OpenCode / Pi / ZCode）的历史对话 |
| 健康检查 | `doctor` 校验技能 frontmatter、manifest 引用与安装物；`specs --check` 校验规格内引用 |
| 生命周期管理 | `update`（模板三向合并）、`upgrade`（独立二进制自更新）、`uninstall`、`ablate` / `restore` |

## 安装

### 方式一：npm（推荐）

```bash
npm i -g specrune
specrune version
```

- 需要 **Node.js >= 18**。
- **只支持全局安装**（`-g`）。`npm i specrune` 这类项目内安装与 `npx specrune init` 都不受支持：npx 把包装进临时目录，退出即清，装配好的宿主钩子会指向不存在的路径。
- npm 下升级用 `npm i -g specrune@latest`。`specrune upgrade` 识别到 npm 渠道会直接拒绝——二进制归 npm 管理，自更新会破坏下一次 npm 操作。

### 方式二：独立二进制（GitHub Releases）

从 [Releases](https://github.com/jsfaint/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。产物名带版本号，格式为 `specrune_<版本>_<os>_<arch>`：

```bash
# Linux amd64 示例（版本号换成要下的那个）
VERSION=v0.7.4
curl -fsSLO https://github.com/jsfaint/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/jsfaint/SpecRune/releases/download/${VERSION}/checksums.txt
sha256sum -c --ignore-missing checksums.txt   # 可选：核对产物完整性
chmod +x specrune_${VERSION}_linux_amd64 && mv specrune_${VERSION}_linux_amd64 /usr/local/bin/specrune
```

这条路不分发 Node 启动器；这类安装可用 `specrune upgrade` 自更新（`--check` 只查不装）。

### 方式三：从源码构建

```bash
task build            # 产物在 bin/specrune
# 或
cd core && CGO_ENABLED=0 go build -trimpath -o ../bin/specrune ./cmd/specrune
```

## 快速开始

```bash
# 1. 在项目根初始化（可同时指定多个宿主平台）
specrune init --developer 你的名字 --pi --opencode

# 2. 建任务并绑定到当前会话
specrune task create "做某件事" --slug do-something --description "背景与目标"
specrune task start do-something

# 3. 之后在 Pi / OpenCode / Claude Code / Codex / DSH 里正常对话，注入自动发生
```

宿主适配不再由 CLI 安装：`specrune init` 只建 `.specrune/` 与 `.agents/skills`。五个插件包都自带 CLI 与平台二进制，用全局安装：

- `npm i -g specrune-opencode && specrune-opencode install`
- `npm i -g specrune-pi && specrune-pi install`
- `npm i -g specrune-claude && specrune-claude install`
- `npm i -g specrune-codex && specrune-codex install`
- `npm i -g specrune-dsh-host && specrune-dsh install`

`npx` 的临时目录会被清理，不要用它常驻。

看一眼注入与上下文：

```bash
specrune context              # 当前会话上下文
specrune snapshot list        # 注入快照
specrune platforms            # 运行时探测到的宿主
specrune doctor               # 研究与技能健康检查
```

## 宿主内入口

`init` 会把 11 个 `specrune-*` 技能装到共享根 `.agents/skills/`。常用的几个：

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 prd / 任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-spec-bootstrap` / `specrune-spec-health` / `specrune-update-spec` | 规范建立 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、Claude Code 的斜杠命令由各插件包安装：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 的落位是 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`）。命令只是用户手势，路由判据在技能里；模型也会按 description 自动加载技能。

## 常用命令

`specrune help` 是完整入口（含「我想做 X → 用哪条命令」速查表）。常用的几条：

| 命令 | 作用 |
| --- | --- |
| `specrune init` | 建立 `.specrune/` 与 `.agents/skills`（宿主适配由插件包安装） |
| `specrune task <create\|start\|current\|finish\|archive>` | 任务全生命周期（另有 `list` / `show` / `next`） |
| `specrune context [--mode]` | 输出会话上下文（default / stable / volatile / phase …） |
| `specrune context compile --role <implement\|check\|research>` | 编译子代理上下文 |
| `specrune specs --check` | 校验规格内引用（可接 CI） |
| `specrune workflow [--template <native\|tdd>]` | 查看 / 切换工作流模板 |
| `specrune snapshot <list\|show\|diff>` | 注入快照回放 |
| `specrune session record` / `session log` / `mem search` | 记录、回看与检索会话 |
| `specrune doctor` | 研究与技能健康检查 |
| `specrune update` / `upgrade` / `uninstall` | 模板更新 / 自更新 / 卸载 |

## 目录结构

```text
core/                      Go CLI（独立 module，所有 go 命令在此执行）
npm/                       npm 启动器、平台包打包与发布脚本
docs/                      对外文档
.specrune/spec/            规格层：requirements/（行为契约）+ backend/（Go 实现约定）
.specrune/tasks/           任务目录
.specrune/sessions/        逐会话记录
.agents/ .pi/ .opencode/ .claude/ .codex/   init 装配的宿主资产（DSH 装在 ~/.dsh/）
```

## 与上游的关系

对标上游项目（AGPL-3.0）。因 fork 会带来传染性开源义务，本项目采用 **clean-room 重写**：只借鉴公开理念与目录约定，不复制其代码与模板。

存量旧项目用 `specrune import` 迁移（先备份，`--restore` 可回退）。

## 开发

```bash
(cd core && go test ./... -short -count=1)  # 日常快速反馈，跳过重型进程级回归
(cd core && go test ./... -count=1)        # 完整验证，包含 E2E、进程级与超时回归
task test      # core/ 全量测试（含规格引用闸门）
task lint      # go fix + golangci-lint
task release   # 交叉编译 6 平台产物
```

日常开发可使用短测试路径；发布或提交前使用不带 `-short` 的完整命令，确保
跨进程 E2E、Git 孤儿管道和超时回归仍然执行。

CI（`task test` + npm 打包/发布单测 + `task lint` + `task build`）跑在每个 PR 上；推 `v*` tag 触发发布流水线。

## 许可证

[MIT](LICENSE)。