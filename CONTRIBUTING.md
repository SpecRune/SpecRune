# 参与开发

面向想改 SpecRune 本身的人。只想用它的话，看 [README.md](README.md) 就够。

## 环境

| 工具 | 版本来源 | 说明 |
|---|---|---|
| Go | `core/go.mod`（`go 1.27`，`toolchain go1.27.3`） | 唯一的工具链来源；`toolchain` 被 `go fix` 门禁钉住，降版本会让 `task lint` 恒红 |
| [go-task](https://taskfile.dev) | `3.x` | 仓库根 `Taskfile.yml` 是所有构建/测试/发布任务的唯一入口 |
| Node.js | `24` | 只跑 npm 包的构建与单测 |
| golangci-lint | `v2.14.0` | 版本只钉在 `.github/actions/setup/action.yml`；本地装到别的版本时先比对 `golangci-lint version` |

```bash
# Windows
scoop install go-task golangci-lint
# ArchLinux
paru -S go-task golangci-lint
```

## 仓库布局

```text
core/                      Go CLI（独立 module，所有 go 命令在此执行）
npm/                       npm 启动器、平台包打包与发布脚本
plugins/                   五个宿主的适配器包（opencode / pi / claude / codex / dsh）
docs/                      对外文档与品牌资源
.specrune/spec/            规格层：根目录散文写行为契约，core/ npm/ plugins/ 按代码刀口放实现约定，guides/ 放跨刀口约定
.specrune/tasks/           任务目录
.specrune/sessions/        逐会话记录
.agents/ .pi/ .opencode/ .claude/ .codex/   project 模式的宿主资产
```

`.specrune/spec/` 是本仓约定的权威，改行为前先改规格。

## 常用命令

```bash
task build     # 单平台构建 → bin/specrune
task test      # core/ 全量测试（含规格引用闸门）
task lint      # go fix -diff ./... + golangci-lint run ./...
task pr        # 建 PR 前的完整预检：lint / Go / npm / 插件 / 构建（与 CI 同命令）
task release   # 交叉编译 6 平台产物
```

日常开发可以用短测试路径换速度，提交前一定跑完整版——跨进程 E2E、Git 孤儿管道和超时回归只在完整版里跑：

```bash
cd core && go test ./... -short -count=1   # 日常快速反馈
cd core && go test ./... -count=1          # 完整验证
```

`task lint` 只跑 `go fix` 与 `golangci-lint`，格式与 vet 要单独看（`gofmt -l` 有输出就是红）：

```bash
cd core && gofmt -l . && go vet ./...
```

`bin/` 是发版产物，不随工作区更新。验 CLI 行为一律 `cd core && go run ./cmd/specrune ...`，拿 `bin/specrune.exe` 的结论不构成证据。

## 提交与 PR

**不在 `master` 上直接提交**：从 `master` 开 `feature/<主题>` / `fix/<主题>` / `research/<主题>` 分支，成果经 PR 合入。改完才发现站在 `master` 上时，`git switch -c <branch>` 会把未提交的改动一并带走——先切再提交。

**建 PR 前在本机跑 `task pr`**。它和 CI 是同一条命令、同一份配置，结论可以互相对照；fork 的 PR 需要维护者点一次 approve 才会执行 CI，本机预检是唯一必做项。

CI 上的红叉不一定是代码问题。账户欠费或 spending limit 用完时，job 会在几秒内失败、steps 为空，红叉只说明它没跑起来。去 Billing & plans 处理，判断代码质量仍以本机 `task pr` 为准。

完整的分支纪律、静态检查细则与各条流水线的锚点见：

- `.specrune/spec/guides/quality-guidelines.md`
- `.github/workflows/ci.yml`（PR 与 `master` 直推）
- `.github/workflows/release.yml`（`v*` tag）

## 代码来源

本仓对标上游项目（AGPL-3.0），采用 **clean-room 重写**：只借鉴公开理念与目录约定，**不复制其代码与模板**——fork 或搬运会把 AGPL 的传染性义务带进来。移植上游行为时写清依据（上游的行为、缺陷编号或测试语料），不要凭印象补齐。

## 本地发布

Actions 额度耗尽或不可用时，可在本机按同一套步骤发版。**tag 仍由人手工创建并推送**，Taskfile 只消费它；每一步都要求 tag 正好指向 HEAD 且已推到远端。

```bash
task release:check                                # = task pr：lint → Go 全量 → npm 单测 → 插件测试 → 构建
task release:build                                # 干净构建 6 平台产物 + bin/LICENSE + bin/checksums.txt
task release:github TAG=v0.10.0 CONFIRM=yes       # 创建 GitHub Release 并上传 bin/
task release:npm:stage TAG=v0.10.0                # 生成 dist/npm/ 并打印发布计划
task release:npm:publish TAG=v0.10.0 CONFIRM=yes  # 发布到 npm
```

也可以 `task release:local TAG=v0.10.0 CONFIRM=yes` 一次串联全部步骤。预发布同时传 `PRERELEASE=1`（GitHub 预发布）和 `DIST_TAG=next`（npm 走 next，不移动 latest）；`DRAFT=1` 只建草稿 Release。

推 tag 会触发 `.github/workflows/release.yml`；要完全走本地发布，先 `gh workflow disable release`，发完再 `gh workflow enable release`。
