# Review ledger — 12-03-setup-tracker-choice（父任务）

子任务的逐条台账在各自任务目录的 `review.md`：`12-03-init-tracker-flags`（R1/R2/R4）、
`12-03-installer-tracker-passthrough`（R3/R5/R6/R7/R8）。本文件只记跨任务的结论与轮次。

## Round 1 (fresh, 2026-12-03, runId del_mx70sv9b_j2s8)

Candidate: red

- R1 blocker：`task tracker init` 写出的段缺 `mode:`，`TrackerMode` 按 local 读 → setup 的落盘动作零效果。
- R2 major：`init` 有段时的一致性校验被 `mode == ""` 早退绕过。
- R3/R4/R5/R6 minor、R7/R8 nit：安装器已初始化仓库丢旗标、`--tracker=` 被推断吞掉、
  大小写不一致、init 失败提示丢旗标、用法行漏两个旗标、测试枚举不足。
- 通过项：父任务六条验收与三子任务除 R2 外的条目 met；`go test ./internal/cli/ -run 'Tracker|ShouldPromptReinit'`
  70 passed、`installer-core.test.mjs` 49/49、`plugins/pi/test/install.test.mjs` 43/43、
  三份 setup 技能副本 sha256 一致、`TestSetupSkill*` 7 passed。

## 修复回合（主会话执行，非 review 轮次）

R1–R8 全部落盘，逐条证据见子任务台账与 prd 验收行；规格同步更新
`.specrune/spec/external-tracker.md`（首写段带 `mode: online`、平台字段总是校验、`--tracker=`
用法错）与 `.specrune/spec/npm/npm-distribution.md`（已初始化仓库告警、大小写归一、提示带旗标）。

## Round 2（runId `del_mx72v107_8o6a`）

Candidate: green（未完成收尾——delegate 撞 30 分钟硬限被 SIGTERM，报告文件只有启动日志；
结论取自它超时前自己写的压缩摘要：R1–R8 全部真修好、有回归锁与实跑证据、无 blocker/major 新发现，
新发现全是 minor/nit）

它独立复核的结果（与主会话一致）：`go build ./...`、`go vet ./...`、`go test ./internal/cli/`
983 passed、`node --test npm/cli/test/` 84/84、五个插件（45/43/48/37/103）全绿、`specs --check`
通过、三份 setup SKILL sha256 一致 `ca5d365f…cfe744cb`。`specrune context compile --role check`
不可用（全局包缺 `specrune-linux-x64`），它改为直接读任务文件。

新发现与处置：

| id | severity | 归属 | finding | status |
|---|---|---|---|---|
| N1 | minor | `12-03-init-tracker-flags` | 平台字段写成空值（`--tracker-owner=`）退出 0 且段不变 | fixed |
| N2 | minor | `12-03-init-tracker-flags` | `--tracker local` + 平台字段静默丢弃三件套 | fixed |
| N3 | minor | `12-03-installer-tracker-passthrough` | 单给 `--tracker-token-env` 时安装器退出 1 而非 2 | fixed |
| N4 | nit | `12-03-installer-tracker-passthrough` | `status`/`uninstall` 带追踪旗标静默无效果 | fixed |
| N5 | nit | — | `dist/` 内 SKILL 副本过期 | 不处理（gitignored stage 产物） |

处置细节见两个子任务台账的「第 2 轮派生修复」段。主会话在本轮之后又跑了全量验证：
`go test ./... -count=1` 全 ok、`node --test npm/cli/test/` 86/86、五个插件全绿、
`specs --check` EXIT=0（54 文件 / 726.7 KB / 10772 行）。

## Round 3（runId `del_mx74livk_l80r`，exit 0）

Candidate: green

R1–R8 全部 `fixed-confirmed`（逐条带 `file:line` 的静态复核，见子任务台账）；第 2 轮派生修复
N1–N4 全部 `fixed-confirmed`，且它额外实跑确认两个边界：「`--tracker_base_url=` 别名同样被拦」、
「有段 + `--tracker local` + 一致平台字段 → 退出 0 报『追踪模式已切换为 local』」（回滚路径没被
N2 误伤）。定向命令：`go test ./internal/cli/ -run 'Tracker|ShouldPromptReinit|SetupSkill'` ok、
`node --test npm/cli/test/installer-core.test.mjs` 54/54。规格↔实现同步核对通过，只报一处笔误
（`external-tracker.md:61` 「用例错」），已改。

它新报两条：

| id | severity | file | finding | status |
|---|---|---|---|---|
| D1 | major | `core/internal/specrune/scaffold.go:936,1000` | `init --force` 整份重写 `.specrune/config.yaml`（模板 `DefaultConfigYAML()` 不含 `external_tracker`），追踪段与任何用户自定义（如 `session_auto_commit: false`）一起被抹掉；HEAD `582f2a3f` 上同样复现，属**既有缺陷** | 另立任务 `.specrune/tasks/12-03-force-keeps-config/`（不塞回本任务） |
| D2 | minor | `core/internal/cli/tracker_mode.go` | 平台字段裸用（`--tracker-owner` 末尾无取值，被解析成布尔）在段已存在时静默退出 0、config 不变 | fixed：空值循环加 `flags.bools[n]` 分支，`TestInitTrackerRejectsBarePlatformFlag` 锁住；规格同步 |

`12-03-setup-tracker-choice` 的六条验收与三个子任务在 Round 3 均判 met（其中第 6 条的全量验证部分是它
沿用主会话记录的，它已声明未复跑；主会话随后跑了 `task lint` / `task test` / `task npm:test` /
`task plugins:test` / `task build` 全绿）。
