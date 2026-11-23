---
status: VERIFIED
sources:
  - path: .specrune/spec/guides/ (12 files, 97546 B, wc -c)
  - path: core/internal/specrune/speccheck.go
    lines: 103-105, 167-175, 250-372, 397-405, 420-470, 529-570
  - path: core/internal/specrune/spec.go
    lines: 399-435
  - path: core/internal/specrune/workflow_consistency_test.go
    lines: 430-437, 485-501
  - path: core/internal/specrune/speccheck_gate_test.go
    lines: 1-40
  - path: .specrune/spec/backend/ipc-protocol.md
    lines: 108-124, 117, 238-247
  - path: .specrune/spec/backend/error-handling.md
    lines: 116, 120-135
  - path: .specrune/spec/backend/testing-guidelines.md
    lines: 5, 12-31
  - path: .specrune/spec/backend/ui-guidelines.md
    lines: 6
  - path: .specrune/spec/engineering.md
    lines: 42, 48-68
  - path: .specrune/spec/architecture.md
    lines: 153, 213-224
  - path: .specrune/spec/subagents.md
    lines: 251-268
  - path: .specrune/spec/cli-commands.md
    lines: 454
  - path: .specrune/spec/scope.md
    lines: 79
  - path: .specrune/tasks/archive/2026-10/10-05-closed-loop-fixes/prd.md
    lines: 73
  - path: .github/actions/setup/action.yml
    lines: 5
  - path: .github/workflows/ci.yml
    lines: 6
revision: 9dee8a9
---

# guides/ 逐份判读（12 份 / 97,546 B）

判据（既定，不重议）：一份规范只写源码答不了的东西——为什么、禁止什么、越过规则的代价；不写签名/字段表/env key 清单/错误码表/计数/散文符号名；不写模型本来就会的通用方法论。

## 表

| 文件 | 字节 | 判定 | 类别 | 证据 |
|---|---|---|---|---|
| `index.md` | 11064 | **keep + 重写**（链接集见 ②） | a 少量 + c 多数 | 三个事故故事已有出处：`.specrune/tasks/archive/2026-09/09-29-slug/prd.md`（Slugify 手抄 + Final_Sigma，3 处）、`.specrune/tasks/archive/2026-09/09-30-09-29/prd.md`、`.specrune/sessions/20260930T000000-66a2.md`；`git cat-file -e` 那条在 `.specrune/tasks/archive/2026-11/11-16-pr110-fixes/review.md`；大小写映射契约在 `.specrune/spec/architecture.md:213-224`；"Writing or Updating Specs" 的人工检查已被机械守护取代 `core/internal/specrune/speccheck.go:250-372`。必须保留：它是三处技能的必读入口 `core/internal/specrune/assets/skills/specrune-before-dev/SKILL.md:55`、`specrune-next/SKILL.md:25`、`specrune-review/SKILL.md:173`，并被 `core/internal/specrune/packages.go:238-243` 与 `.specrune/spec/index.md:75` 指向 |
| `quality-guidelines.md` | 21560 | **merge → `.specrune/spec/backend/quality-guidelines.md`**（现存引用早已这么写，见下） | d 为主 + a 若干 | 三处引用已指向该路径而文件不存在，且**门禁看不见**：`.specrune/spec/backend/ui-guidelines.md:6`、`.specrune/spec/backend/testing-guidelines.md:5` 的 `req:guides/quality-guidelines`（无锚点）+ `.specrune/spec/backend/ui-guidelines.md:6`；无锚点的 `req:` 不匹配 `reqMarkerRe`（`core/internal/specrune/speccheck.go:167`，要求 `#`），所以断址静默。重复（c）：依赖选型/版本 `{.specrune/spec/engineering.md:48-68}`＝`#dependency-discipline`；jscompat 铁律 `architecture.md:213-224` + `.specrune/spec/backend/jscompat-primitives.md:34-47`；`go fix` 应用后全量测试 `.specrune/spec/backend/testing-guidelines.md:12-31`。`#merge-via-pr` 里的「**顺序**」段正文权威本就在 `specrune-finish-work` 技能（`core/internal/specrune/assets/skills/specrune-finish-work/SKILL.md:52-73`）。**独有（a，必须活下来）**：分支纪律/PR-only/本仓无 required checks 与平台强制门禁/fork PR 需 approve/计费红 X（`.specrune/spec/backend/quality-guidelines.md` 目标文件内保留）；"`bin/specrune.exe` 不随工作区改动更新，验 CLI 一律走 `go run`"；`gofmt -l` 有输出即红（`gofmt` 退出码仍为 0）。**阻塞项**：`core/internal/specrune/workflow_consistency_test.go:485-501` 用 `requireSample` 读真实 `guides/quality-guidelines.md` 并要求含 `**顺序**` 段，删/移该文件必须同批改这条断言（该文件 :392-410 的注释明确要求"同批删掉这里的断言，而不是让它静默跳过"） |
| `cli-command-inventory.md` | 11853 | **keep**（标 `事实清单`，留给 11-23-spec-cut-slim） | d | 与 `.specrune/spec/backend/cli-command-surface.md:5` 是**互补**划分（该文件自述"不覆盖 `App` 签名与命令表"），不是双写；`.specrune/spec/cli-commands.md:454` 以 `req:guides/cli-command-inventory#subcommand-dispatch`（`cli-command-inventory.md:120`）为"21 个子命令"的权威。签名表、根命令表、7 条 help 短路路径、裸调默认表全是源码事实 |
| `skill-docs-package.md` | 10347 | **keep**（§2/§6 的表格标 `事实清单`） | a 为主 + d | K1–K11 是本仓特有禁令＋判据来源，且被 `.specrune/spec/scope.md:79` 当"模板按任意项目写"的实例引用；无第二处承载（`.specrune/spec/` 内 `薄指针`/`1024`/`Agent Skills` 仅 `backend/testing-guidelines.md:178`、`consistency.md:362`、`task-workflow.md:148` 提命令收成薄指针，不含 K1–K11） |
| `test-thinking-guide.md` | 8702 | **delete**（§3b 先内联，见 ①-7） | b 为主 + a 一点 | §1/§2/§4/§5/Checklist 是通用测试方法论；本仓特有部分已在 `.specrune/spec/backend/testing-guidelines.md`（断言点选行为 `:121-167`、闸门新鲜性 `:200`、跨平台跳过 `:188`）。§3b 是唯一被外部引用的段落（见 ①-7） |
| `subagent-dispatch-thinking-guide.md` | 6466 | **delete**（一处 INCONCLUSIVE，见 ③） | b + c + 历史残渣 | "先读宿主落盘的完整输出"已被 `.specrune/spec/subagents.md:270` 收编；`subagent-artifacts/`、`<runDir>/events.jsonl` 全仓只在本文件出现（`subagent-dispatch-thinking-guide.md:36,44,139`），与 session #115「pi 扩展砍掉自带子代理运输层，派发归宿主工具」冲突 |
| `failure-mode-thinking-guide.md` | 5856 | **delete**（§4b 一段 merge → `.specrune/spec/task-workflow.md` `#start-revives-guard`） | b + c | §2 降级契约整段已在 `.specrune/spec/backend/error-handling.md:120-135` `#degradation-contract`（Timeout=挂死降级/EOF=进程死重启那条也在）；§1/§3/§5/`loadConfig` 例为通用方法论。§4b（早期 return 丢输出不丢副作用 → `printReviveHint` 共享helper）是本仓独有事故，代码在 `core/internal/cli/task.go:382,406,427`（定义 `:434-443`），规格侧只有需求 R3（`task-workflow.md:124-131`）没有这条机制与教训 |
| `cross-layer-thinking-guide.md` | 3895 | **delete** | b | 五步法、传播清单、三个反模式全是通用方法论；唯一本仓案例是 JSON-RPC 到 daemon 丢字段，而 daemon 已退役（`.specrune/spec/architecture.md` `#daemon-process-retired`、`#daemon-lifecycle-retired`） |
| `codex-dispatch-consistency.md` | 5301 | **delete** | c + d | 契约正文已被 `.specrune/spec/subagents.md:251-268` `#codex-dispatch-consistency` 完整承载（身份优先级、严格校验先于编译/快照/底单、等价路径比真实目录不比 hash、启动核对是角色协议）；本文件剩下的签名表、错误矩阵、6 个测试名、Wrong/Correct 片段是 d 类事实清单 |
| `karpathy-ponytail-thinking-guide.md` | 4784 | **delete**（`ponytail:` 约定需一句话内联，见 ①-9） | b + a 一点 | §1–§6 全是通用方法论（阶梯、外科手术式改动、根因修复）。本仓特有只有 `ponytail:` 注释约定，实际使用见 `core/internal/cli/help_test.go:46`、`core/internal/specrune/monorepo.go:19`，定义只在本文 |
| `code-reuse-thinking-guide.md` | 3101 | **delete** | b | 三次法则、`grep -rn` 前置、共享层归属表、命名小节全是通用方法论；唯一本仓数字"已完成任务保留 30 天"是代码事实（`archiveDeadline`），属 d 且源码即答案 |
| `logging-guidelines.md` | 4617 | **merge → `.specrune/spec/backend/logging-guidelines.md`**（同 quality-guidelines，引用已在指向这个不存在的位置） | a + c | `#two-output-streams` 已被 `.specrune/spec/backend/ipc-protocol.md:108-124` `#stream-ownership` 完整覆盖（stderr 必空、业务错误带内 `hookResponse.Error`）；`#must-log` 的"降级也要留日志"＝`error-handling.md:130`。**独有（a）**：TS 侧 `DEBUG` 常量是唯一观测口（`plugins/pi/src/extension.ts`、`plugins/opencode/src/plugin.ts`）；熔断冷却告警**不走 `debug()`**，而是 `HookBridge.noteFailure` 里直写 `process.stderr.write`，且措辞必须同时覆盖"启动失败"与"超时未回"（`req:backend/ipc-protocol#breaker-contracts`） |

## ① 被引用段落的最小内联句（≤300 字符，可直接粘）

1. **`cli-command-inventory.md#subcommand-dispatch`** ← `.specrune/spec/cli-commands.md:454`、`.specrune/spec/backend/cli-command-surface.md:5`
   > 子命令分发三条纪律：生产侧清单（`taskSubcommands`）是唯一来源，分发与未知子命令报错读同一份；别名住在清单外的 `sessionAliasSubcommands`，不进清单；未知子命令返回 `*UsageError` 并列出全部合法名。`mem`/`snapshot`/`session` 裸调补 `list` 或打组帮助，`task` 裸调保持 UsageError。

2. **`quality-guidelines.md#go-fix`** ← `.specrune/spec/backend/error-handling.md:116`、`.specrune/spec/backend/testing-guidelines.md:30`、`.specrune/spec/engineering.md:42`
   > `task lint` 第一步是 `cd core && go fix -diff ./...`（必带 `./...`）；有命中必须应用，随后全量编译+测试，无逐行抑制手段，改写单独成 `chore:` 提交。工具链钉 1.27.3：更低版本的 errorsastype 会对非 error 的 `errors.As` 目标给出编译不过的建议，门禁恒红。

3. **`quality-guidelines.md#golangci-lint`** ← `.specrune/spec/backend/testing-guidelines.md:30`、`.github/actions/setup/action.yml:5`
   > `task lint` 最后一跳是 `core/` 下的 `golangci-lint run ./...`，退出码即门禁；linter 集合为 v2 默认 `standard`，`.golangci.yml` 只豁免打印调用且把 `max-same-issues`/`max-issues-per-linter` 都置 0（否则告警被截断成"快修完了"的错觉）；工具缺失按失败处理，禁止整包豁免。

4. **`quality-guidelines.md#ci-version-source`** ← `.github/workflows/ci.yml:6`、`.specrune/spec/backend/npm-distribution.md:153`
   > 门禁只有一条命令 `task pr`（lint→test→npm:test→plugins:test→build），清单只在 `Taskfile.yml` 的 `pr` 任务里出现一次；`ci.yml` 在 PR 与直推 master 都调它，release 走同一入口；Go 工具链唯一来源是 `core/go.mod`（`go-version-file`）。

5. **`quality-guidelines.md` 文件级（分支纪律/PR）** ← `.specrune/spec/backend/testing-guidelines.md:5`、`.specrune/spec/backend/ui-guidelines.md:6`（两处 `req:guides/quality-guidelines` 无锚点，门禁看不见，删前必改）
   > 禁止在 master 上提交：一律开 `feature/`/`fix/`/`research/` 分支，经 `gh pr create --base master` 合入；建 PR 前本机必须绿（`task lint` + `gofmt -l .` 输出为空 + `go vet ./...`），且要对着"将推的那份提交"，因为本仓是 Free 私有库，没有 required checks，平台侧不拦直推。

6. **`skill-docs-package.md` K8** ← `.specrune/spec/scope.md:79`
   > 模板与技能正文按"任意项目"写：项目状态路由的唯一权威是被注入项目的 `.specrune/workflow.md`，`specrune-next` 技能与命令只给通用加载指引，不复制状态表、步骤编号或项目流程正文。

7. **`test-thinking-guide.md` §3b** ← `core/internal/specrune/breadcrumb_taskslot_test.go:8`、`.specrune/spec/breadcrumb-task-placeholder.md:70`、`.specrune/spec/task-workflow.md:173`
   > 同族形态只测其中一个成员，漏改的其余成员必然全绿（台账 N15 就是这么漏的：`steps 2.1 and 2.2` 的并列写法）。绿了要先按 1) 变更没生效 2) 平台表达不了 3) 与旧实现等价 4) 断言太弱 依次排查，再逐成员枚举，一行一个用例。

8. **`quality-guidelines.md` "**顺序**" 段** ← `core/internal/specrune/workflow_consistency_test.go:485-501`（这是**代码**引用，不是文档；删文件必须同批把该子测试改指 `specrune-finish-work` 技能）
   > 记录必须早于归档：工作提交 → `chore: record session` → `chore(task): archive …`。记录头的 `task:` 靠活跃任务指针解析，归档会清掉该指针，归档在前则 `task:` 恒为空而命令退出码仍为 0。

9. **`karpathy-ponytail-thinking-guide.md` 的 `ponytail:` 约定** ← 无外部引用，但约定本身被代码使用（`core/internal/cli/help_test.go:46`、`core/internal/specrune/monorepo.go:19`）
   > `// ponytail:` 标记刻意简化：写清省掉了什么、代价上限在哪、将来什么条件下升级（如"单文件够用，多文件并行时再上锁"）。它不是待办，是给下一位读者的决策记录。

## ② 重写 `guides/index.md` 的建议链接集

删后 guides/ 只剩两份，index 应缩成一张表 + 两行去向，别再复述"为什么需要思考指南"或复制 backend 的触发条件：

- 表行（`index-ref` 必须存在，否则 `RefKindIndex` 直接红）：`./cli-command-inventory.md`、`./skill-docs-package.md`
- 去向行（指向 guides 之外，用 `../`）：`../backend/quality-guidelines.md`（构建、检查、选型、分支与 PR）、`../backend/logging-guidelines.md`（观测口与静默边界）、`../backend/testing-guidelines.md`（测试纪律）、`../subagents.md#codex-dispatch-consistency`（派发与恢复）、`../index.md`（唯一总索引）
- 保留一句定位语：本层只放"跨模块的写作与判断约定"，行为契约在 `spec/` 根、实现约定在 `spec/backend/`。
- 不要保留：`Why Thinking Guides`、`Quick Reference: Thinking Triggers` 八个小节、"Pre-Modification Rule"、三个事故故事（出处见上表）、`How to Use This Directory`。

## ③ 一句话结论

**删/移后 guides/ 从 97,546 B 降到约 25.2 KB（−72.3 KB，−74%），整棵规格树从 760.2 KB 降到约 714 KB（−46 KB）——但只有 4 处本仓知识会随文件永久消失，全部是同批不内联就丢：(1) 分支纪律与"本仓没有平台侧强制门禁/fork PR 需 approve/计费红 X"（`quality-guidelines.md` 独有）；(2) 早期 return 丢输出不丢副作用、输出必须走 `printReviveHint` 共享 helper（`failure-mode-thinking-guide.md` §4b）；(3) 熔断告警不走 `debug()` 而直写 stderr、措辞须同时覆盖"启动失败"与"超时未回"，以及 TS 侧 `DEBUG` 是唯一观测口（`logging-guidelines.md`）；(4) `ponytail:` 约定的定义（`karpathy-ponytail-thinking-guide.md`）。**其余全部有替代出处或本就该由源码回答**；另有 1 处无法证实：`subagent-artifacts/<runId>_<agent>_output.md` 这条宿主产物路径在 session #115 之后是否仍存在——若答案是"是"，它是第 5 处会丢的东西，须在下游宿主文档里补一句。删除时同批必须做两件事：改写 `guides/index.md` 的表行与全部内联链接（表行断链＝`RefKindIndex` 真错误，见 `core/internal/specrune/speccheck.go:250-272`）；改指 `core/internal/specrune/workflow_consistency_test.go:485-501` 的样本，否则 `go test ./internal/specrune/` 立刻红。此外，`.specrune/spec/backend/ui-guidelines.md:6`、`.specrune/spec/backend/testing-guidelines.md:5` 的 `req:backend/quality-guidelines` 与 `.specrune/spec/architecture.md:153`、`.specrune/spec/backend/ipc-protocol.md:117` 的 `req:backend/logging-guidelines` 是**无锚点引用**，`reqMarkerRe`（`speccheck.go:167`）不匹配、门禁永远看不见——本次若按 merge 目标就地建立这两个文件，这四条断址顺手就修好了；若不建，它们会变成永久的静默死链。
