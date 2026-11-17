# SpecRune

面向 AI 编码代理的**规格驱动工作流引擎**（spec-driven workflow for AI coding agents）。

AI 写代码很快，但没人管它「该做什么、做到了哪、是不是真的做对了」。SpecRune 把这件事变成一条轨道：需求先落成规格，实现对照清单，每轮会话自动注入该注入的上下文，注入过程全程可回放。

单静态二进制（Go，`CGO_ENABLED=0`），二进制本身不依赖 Node / Python；npm 安装渠道需要 Node.js >= 18 运行启动器。支持 Pi、OpenCode、Claude Code、Codex、DSH 五种宿主接入（DSH 的集成装在机器级 `~/.dsh/`，不写进项目目录）。技能与宿主插件分 **global / project** 两种安装模式，同一宿主在同一台机器上二选一。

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

从 [Releases](https://github.com/SpecRune/SpecRune/releases) 下载对应平台的单文件二进制（windows / linux / darwin × amd64 / arm64，附 `checksums.txt`）。产物名带版本号，格式为 `specrune_<版本>_<os>_<arch>`：

```bash
# Linux amd64 示例（版本号换成要下的那个）
VERSION=v0.9.0
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/specrune_${VERSION}_linux_amd64
curl -fsSLO https://github.com/SpecRune/SpecRune/releases/download/${VERSION}/checksums.txt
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

`specrune-windows` / `specrune-windows-amd64` 之类是 npm 按平台装的**二进制包**，不是安装器；安装器永远是 `specrune-<adapter>`（例如 `specrune-opencode`）。

### project 模式（默认）

```bash
cd <项目>
npm i -g specrune-opencode
specrune-opencode install --developer 你的名字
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
npm i -g specrune-opencode
specrune-opencode install -g         # 等价 --scope global
```

`-g` 只装全局插件与全局技能，不创建 `.specrune/`。其他宿主同理：
`specrune-pi install -g`、`specrune-claude install -g`、`specrune-dsh-host` 安装后跑
`specrune-dsh install`（DSH 只有 global）。已有 global 安装时，在项目里裸跑
`specrune-opencode install` 会自动沿用 global 并只补当前项目的 `.specrune/`，不会
重复装项目宿主文件。

### Windows 完整示例（PowerShell）

```powershell
npm i -g specrune-opencode
cd C:\path\to\project
specrune-opencode install --developer "你的名字"
```

不要写成 `npm i -g specrune-windows` 或 `specrune-windows install`：`specrune-windows-*` 是平台二进制包，安装器是 `specrune-<adapter>`。

## 快速开始

```bash
# 1. 一条命令安装宿主插件（默认 project；缺 .specrune/ 会自动 init）
npm i -g specrune-opencode
specrune-opencode install --developer 你的名字

# 2. 建任务并绑定到当前会话
specrune task create "做某件事" --slug do-something --description "背景与目标"
specrune task start do-something
```

只想建核心、不装宿主插件（CI / core-only）时，单独运行
`specrune init --developer 你的名字`。

之后在 Pi / OpenCode / Claude Code / Codex / DSH 里正常对话，注入自动发生。五个插件包都自带 CLI 与平台二进制：

- `npm i -g specrune-opencode && specrune-opencode install`
- `npm i -g specrune-pi && specrune-pi install`
- `npm i -g specrune-claude && specrune-claude install`
- `npm i -g specrune-codex && specrune-codex install`
- `npm i -g specrune-dsh-host && specrune-dsh install`

五个安装器共用 `specrune` 父包里的 `specrune/lib/installer-core.mjs`：参数解析、CLI 定位、状态/哈希/原子写、scope 纠正、互斥检测与 `specrune skills` 调用只维护一份；插件包只带各自宿主的落点、模板与 settings/hooks 合并差异。`specrune-<adapter> install` 仍是唯一用户入口，安装布局与状态格式不变。共享核心随 `specrune` 发布；旧版 `specrune` 缺少它时，安装器会提示先升级 `specrune`。

`npx` 的临时目录会被清理，不要用它常驻。

看一眼注入与上下文：

```bash
specrune context              # 当前会话上下文
specrune snapshot list        # 注入快照
specrune platforms            # 运行时探测到的宿主
specrune doctor               # 研究与技能健康检查
```

## 宿主内入口

11 个 `specrune-*` 技能由 `specrune skills install` 或宿主安装器装到共享根：global 模式为 `~/.agents/skills/`，project 模式为 `<项目>/.agents/skills/`。`init` 只建 `.specrune/`，不装技能。常用的几个：

| 技能 | 作用 |
| --- | --- |
| `specrune-next` | 开始/续接会话：加载上下文、看活跃任务、路由到工作流下一步 |
| `specrune-brainstorm` | 把模糊需求收敛成 prd / 任务拆分 |
| `specrune-before-dev` / `specrune-review` / `specrune-finish-work` | 实现前加载约束 / 质量检查 / 收尾归档 |
| `specrune-setup` / `specrune-spec-health` / `specrune-update-spec` | 项目初始化与规范建立 / 规范体检 / 经验沉淀 |
| `specrune-board` / `specrune-break-loop` / `specrune-meta` | 离线看板 / 复发复盘 / 机制说明 |

Pi、OpenCode、Claude Code 的斜杠命令由各插件包安装：`/specrune-start`、`/specrune-next`、`/specrune-finish-work`（OpenCode 的落位是 `/specrune/start`、`/specrune/next`、`/specrune/finish-work`）。命令只是用户手势，路由判据在技能里；模型也会按 description 自动加载技能，但 `specrune-setup` 只能由用户显式调用（`disable-model-invocation` / Codex `agents/openai.yaml`）。

## 技能、禁用与模式切换

技能由 CLI 统一分发，宿主安装器只调用 `specrune skills`：

```bash
specrune skills install --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills remove  --adapter <adapter> [--scope global|project] [--dir <项目>]
specrune skills status  --adapter <adapter> [--scope global|project] [--dir <项目>] [--json]
specrune skills migrate --scope global|project [--dir <项目>] [--dry-run] [--force] [--json]
```

- `--adapter` 取 `opencode` / `pi` / `claude` / `codex` / `dsh`，是宿主适配器，不是 OS。
- `migrate` 搬的是整份清单：先写目标 scope，再删源清单里哈希匹配的文件。用户改过的文件留在源并告警，`--force` 才删；源 scope 没有清单且目标也未受管时明确报「没有可迁移的受管技能」，不写盘（同方向重跑时目标已受管，按成功报告无需迁移）。源清单含 DSH 时不能迁到 project（DSH 只有 global），会直接拒绝；先用 `skills remove --adapter dsh --scope global` 摘掉它。
- 项目与全局两处同时存在时，`init` / `update` 只提示迁移，不自动搬。用 `specrune skills migrate --scope global` 或 `--scope project` 统一切换。

global ↔ project 切换流程（以 OpenCode 为例）：

```bash
specrune-opencode uninstall --scope global
specrune skills remove --adapter opencode --scope global
cd <项目>
specrune-opencode install --scope project   # 缺 .specrune/ 会自动 init
```

只在新项目里开始用 global 模式：`cd <项目> && specrune init`（已装 global 的机器上也可以直接裸跑 `specrune-opencode install`，它会自动补当前项目 `.specrune/`，不重复装全局插件）。

### 按项目禁用

项目根放一个空文件 `.specrune-disabled` 即可关闭该项目的自动注入与宿主插件，删除即恢复；缺少 `.specrune/` 也视为禁用。禁用只影响自动注入与宿主插件，`specrune task` / `context` / `session` 等显式命令照常可用。`doctor` 会报告 `disabled` 状态与原因。

### 旧技能副本清理

旧版 init 可能在项目里留下 `.claude/skills/specrune-spec-bootstrap` 与 `.pi/skills/specrune-spec-bootstrap`（现名 `specrune-setup`）。运行 `specrune update` 会自动清理未改动的旧副本（目标已存在时只删源、不改新目录）；被改动过的副本会保留并在 update / doctor 里报告，确认不再需要后手工清理：

```bash
rm -rf .claude/skills/specrune-spec-bootstrap .pi/skills/specrune-spec-bootstrap
```

```powershell
Remove-Item -Recurse -Force .claude\skills\specrune-spec-bootstrap, .pi\skills\specrune-spec-bootstrap
```

`specrune doctor` 会对同名旧副本告警；改过的文件先备份再删。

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
.agents/ .pi/ .opencode/ .claude/ .codex/   project 模式的宿主资产；global 模式只有 ~/.agents/skills（DSH 装在 ~/.dsh/）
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
task pr        # 建 PR 前的完整预检：lint / Go / npm / 插件 / 构建（与 CI 同命令）
task release   # 交叉编译 6 平台产物
```

日常开发可使用短测试路径；发布或提交前使用不带 `-short` 的完整命令，确保
跨进程 E2E、Git 孤儿管道和超时回归仍然执行。

GitHub Actions 跑两条流水线：PR（含直推 `master`）触发 `.github/workflows/ci.yml` 跑 `task pr`；推 `v*` tag 触发 `.github/workflows/release.yml`，跑同一条门禁后再构建、创建 GitHub Release 并发布 npm。**建 PR 前在本机跑 `task pr`**——它与 CI 同命令同配置，结论可以互相对照。fork 的 PR 需要维护者点一次 approve 才会执行，本机预检仍是唯一必做项。

## 本地发布

Actions 额度耗尽或不可用时，可在本机按同一套步骤发版。**tag 仍由人手工创建并推送**，Taskfile 只消费它：

```bash
task release:check                                # = task pr：lint → Go 全量 → npm 单测 → 插件测试 → 构建
task release:build                                # 干净构建 6 平台产物 + bin/LICENSE + bin/checksums.txt
task release:github TAG=v0.9.0 CONFIRM=yes        # 创建 GitHub Release 并上传 bin/
task release:npm:stage TAG=v0.9.0                 # 生成 dist/npm/ 并打印发布计划
task release:npm:publish TAG=v0.9.0 CONFIRM=yes   # 发布到 npm
```

也可以 `task release:local TAG=v0.9.0 CONFIRM=yes` 一次串联全部步骤。预发布同时传 `PRERELEASE=1`（GitHub 预发布）和 `DIST_TAG=next`（npm 走 next，不移动 latest）；`DRAFT=1` 只建草稿 Release。

推 tag 会触发 `.github/workflows/release.yml`；要完全走本地发布，先 `gh workflow disable release`，发完再 `gh workflow enable release`。

## 许可证

[MIT](LICENSE)。