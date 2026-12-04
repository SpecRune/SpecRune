# 实现：setup 阶段的追踪选择

父任务只装目标与顺序；动手改的是三个子任务，顺序由 `depends_on` 表达。

## 前置检查

```bash
git status --short                 # 期望：干净或只有本任务的 .specrune 改动
go build ./... && go test ./core/...   # 基线必须绿，否则先别动手
npm --prefix npm/cli test          # 基线（installer-core 用例）
```

- 分支：`feature/external-task-tracker`。
- 全局安装的 `specrune` 是 v0.12.1，**没有** `task tracker` 子命令：所有 CLI 验证必须
  `go run ./core/cmd/specrune …` 或 `go build -o /tmp/specrune ./core/cmd/specrune`。
- 三份 `specrune-setup/SKILL.md` 必须逐字节一致（有测试锁），改一份就改三份。

## 顺序

1. **子任务 `12-03-init-tracker-flags`**（先做：另两个任务依赖它的 `--no-probe`）
   - `core/internal/cli/tracker.go`：`trackerInit` 解析 `--no-probe`，跳过 `p.Probe`；
     成功输出必须明说「未探测连通性」。`--no-probe` 与「无旗标只读探测」形态互斥时的
     行为要定：无旗标时本来就不写段，`--no-probe` 无意义但不该报错（宽容语义）。
   - `core/internal/cli/trackerHelp` / `trackerModeHelp` 登记旗标（`help_flags_test.go`
     按文件对账，旗标与帮助必须同文件）。
   - `core/internal/cli/misc.go`：重初始化菜单条件加上「没给任何 `--tracker*`」，抽个
     `hasTrackerInitFlags(flags)` 之类的判据，与 `resolveTrackerInit` 共用旗标名清单。
   - 测试：`core/internal/cli/tracker_test.go`（`--no-probe` 写段且不联网）+
     重初始化菜单用例（带旗标不弹菜单）。
2. **子任务 `12-03-installer-tracker-passthrough`**（可与 1 并行开工，测试需要 1 落地）
   - `npm/cli/lib/installer-core.mjs`：共享旗标解析（`--tracker` 值域校验、online 三件套
     齐全校验）、`ensureProjectCore` 参数拼接、`rerunCommand` 回显、`commandUsage` 兜底文案。
   - 五个适配器的 `USAGE` + `README`：claude `install.mjs:86`、codex `:78`、dsh `:94`、
     opencode `:85`、pi `:87`；DSH 的旗标只登记、不参与（它没有 project 自动 init）。
   - 测试：`npm/cli/test/installer-core.test.mjs`（透传、非法值退出 2、不传旗标时参数逐字不变）、
     `plugins/pi/test/install.test.mjs`（真实链路：`--tracker online …` 后 config.yaml 里有段）。
3. **子任务 `12-03-setup-skill-tracker-stage`**（依赖 1）
   - 三份 `specrune-setup/SKILL.md` 增加 `## Task tracking` 段，位置在 state check 之后、
     spec workflow 之前；含四条：有段只读、缺段问一次、非交互不猜、落盘只走
     `specrune task tracker init --no-probe`。
   - `core/internal/specrune/setupskill_test.go:TestSetupSkillStateMachineAndIdempotency`
     增加契约 token（命令名、`--no-probe`、`external_tracker`）。
   - `.specrune/spec/external-tracker.md` + `.specrune/spec/npm/npm-distribution.md` 同步。

## 验证命令

```bash
go build ./... && go test ./...
npm --prefix npm/cli test
npm --prefix plugins/pi test && npm --prefix plugins/claude test
specrune specs --check          # 用本地构建的二进制：go run ./core/cmd/specrune specs --check
```

端到端（临时目录，别在仓库里跑 install）：

```powershell
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP "sr-tracker-e2e")
git init $tmp.FullName | Out-Null
go run ./core/cmd/specrune init --dir $tmp.FullName --developer e2e --tracker online `
  --tracker-type github --tracker-owner o --tracker-project r
Get-Content (Join-Path $tmp.FullName ".specrune\config.yaml")   # 应有 external_tracker 段
```

## 风险文件与回滚点

| 文件 | 风险 |
|---|---|
| `core/internal/cli/misc.go` | 菜单条件写松会让「重设开发者」入口在给了无关旗标时消失；写紧则本次修复失效 |
| `npm/cli/lib/installer-core.mjs` | 现有用例锁死 init 参数数组逐字形态；拼接顺序一变全红 |
| `skills/specrune-setup/SKILL.md` ×3 | 三份必须一致，缺一份 `TestSkillCopiesMatchEmbeddedSourceEverywhere` 立刻红 |
| `plugins/*/src/install.mjs` 的 USAGE | 适配器 USAGE 是手写常量，新增旗标必须五处都改 |

回滚：三个子任务各自独立可回滚（见 design.md 的回滚段），config.yaml 里已写入的段不需清理。
