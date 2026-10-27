# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），不依赖 Node / Python。支持 Pi、OpenCode、Claude Code、Codex 四种宿主接入。

## 核心特性

| 能力 | 说明 |
| --- | --- |
| 规格驱动工作流 | `.specrune/spec/` 项目规范 + `.specrune/tasks/` 任务四件套（prd → design → implement → record），勾选进度即真实进度 |
| 自动上下文注入 | 宿主插件拉起 `specrune hook-serve` 桥，每轮注入开发者身份、git 状态、活跃任务、工作流阶段 |
| 注入可观测 | 每份注入落快照（含命中原因与裁剪原因），`snapshot list / show / diff` 可回放任意两轮 |
| 任务状态机 | create / start / current / finish / archive，会话绑定显式，worktree 天然隔离 |
| 子代理派发 | `specrune-implement` / `specrune-check` / `specrune-research`，上下文按清单编译 |
| 记忆与检索 | `session record` 记录会话，`mem search` 检索七家宿主的历史对话 |
| 生命周期管理 | `update`（模板三向合并）、`upgrade`（自更新）、`uninstall`、`ablate` / `restore` |

## 安装

从 [Releases](https://github.com/jsfaint/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64）。仓库当前为私有，需要先安装 [GitHub CLI](https://cli.github.com/)，并用有仓库读取权限的账号登录。

Linux amd64 示例，在空目录执行，自动安装最新稳定版：

```bash
gh auth login --hostname github.com  # 已登录可跳过
VERSION=$(gh release view --repo jsfaint/SpecRune --json tagName --jq .tagName)

# 下载二进制和校验清单，校验通过后安装到用户目录（无需 sudo）
gh release download "$VERSION" --repo jsfaint/SpecRune \
  --pattern "specrune_${VERSION}_linux_amd64" --pattern checksums.txt &&
sha256sum --check --ignore-missing checksums.txt &&
mkdir -p "$HOME/bin" &&
install -m 0755 "specrune_${VERSION}_linux_amd64" "$HOME/bin/specrune"

export PATH="$HOME/bin:$PATH"
specrune --version
```

将上面的 `export PATH=...` 一行加入 shell 启动配置（如 `~/.bashrc`），使新终端也能使用。

已安装后自更新（加 `--check` 只查不装）：

```bash
GITHUB_TOKEN=$(gh auth token) specrune upgrade
```

从源码构建：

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

# 3. 之后在 Pi / OpenCode / Claude Code / Codex 里正常对话，注入自动发生
```

看一眼注入与上下文：

```bash
specrune context              # 当前会话上下文
specrune snapshot list        # 注入快照
specrune platforms            # 已装配的平台
```

## 常用命令

`specrune help` 是完整入口（含「我想做 X → 用哪条命令」速查表）。常用的几条：

| 命令 | 作用 |
| --- | --- |
| `specrune init` | 建立 `.specrune/` 结构并装配宿主平台 |
| `specrune task <create\|start\|current\|finish\|archive>` | 任务全生命周期 |
| `specrune context [--mode]` | 输出会话上下文（default / stable / volatile / phase …） |
| `specrune context compile --role <implement\|check\|research>` | 编译子代理上下文 |
| `specrune specs --check` | 校验规格内引用（可接 CI） |
| `specrune snapshot <list\|show\|diff>` | 注入快照回放 |
| `specrune session record` / `specrune mem search` | 记录与检索会话 |
| `specrune update` / `upgrade` / `uninstall` | 模板更新 / 自更新 / 卸载 |

## 目录结构

```text
core/                      Go CLI（独立 module，所有 go 命令在此执行）
docs/                      对外文档
.specrune/spec/            规格层：requirements/（行为契约）+ backend/（Go 实现约定）
.specrune/tasks/           任务目录
.agents/ .pi/ .opencode/ .codex/   init 装配的宿主资产
```

## 与上游 Trellis 的关系

对标 [mindfold-ai/Trellis](https://github.com/mindfold-ai/Trellis)（AGPL-3.0）。因 fork 会带来传染性开源义务，本项目采用 **clean-room 重写**：只借鉴公开理念与目录约定，不复制其代码与模板。逐项对比见 [docs/功能对比-与上游Trellis.md](docs/功能对比-与上游Trellis.md)。

存量 Trellis 项目用 `specrune import` 迁移（先备份，`--restore` 可回退）。

## 开发

```bash
task test      # core/ 全量测试（含规格引用闸门）
task lint      # golangci-lint
task release   # 交叉编译 6 平台产物
```

CI（`task test` + `task lint` + `task build`）跑在每个 PR 上；推 `v*` tag 触发发布流水线。
