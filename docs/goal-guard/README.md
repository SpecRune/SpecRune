# 接入 SpecRune Goal 单步守卫

可信宿主通过 `specrune hook-serve` 的 `goal.guard` 协调一个已绑定的任务。每个工作树同一时间只能运行一个受管任务。**只有当次 `begin` 返回 `decision.allow=true` 且 `reason=reserved`，宿主才能执行对应动作一次。** CLI 不执行动作，也不调度模型。

宿主负责确认用户授权的任务、操作和目标，保管授权记录，执行前立即复核权限、绑定和撤权状态，执行后核实结果。不要把授权接口或执行许可交给模型。文件和协议均依赖本地信任，无法防止同权限进程直接操作项目。[工作流回执](../workflow-receipts/README.md)只供观察，不能据此继续执行、提交或向外发送数据。

## 在四个宿主上运行

宿主包提供 `specrune-goal` 技能和下表中的前台命令。打开已有聊天、调用技能或收到工作流事件都不会启动共享运行。请由用户本人在项目根目录运行，保持终端打开。每一步使用一个全新会话，返回修改建议或检查意见。由本地驱动调度下一步。原聊天不会自动接管进度。

| 宿主 | 终端命令 | 新会话的方式 | 原生能力边界 |
| --- | --- | --- | --- |
| [Codex](../../plugins/codex/README.md) | `specrune-codex-goal` | `codex exec` 临时只读会话 | 原生 Goal 和 Persistent 仍走专用守卫，Persistent 不新建 Goal |
| [DSH](../../plugins/dsh/README.md) | `specrune-dsh-goal` | `dsh headless` 使用空配置目录和关闭工具的补丁 | 原生目标仍由宿主调度，不与此入口并用 |
| [Pi](../../plugins/pi/README.md) | `specrune-pi-goal` | `pi --print` 关闭工具、扩展和会话记录 | 原生包和受管安装都提供技能 |
| [OpenCode](../../plugins/opencode/README.md) | `specrune-opencode-goal` | `opencode run --standalone` 临时代理，禁用工具及分享 | 宿主可能保留本地会话历史 |

**先选工作树。** 同一工作树只用一种驱动。共享 `preview` 就会写入守卫记录，之后不能在这个工作树启动 Codex 专用守卫。已有 `codex-goal` 目录也会阻止共享入口。切换方式请用另一个工作树，勿删除运行记录。不要和进行中的原生目标、自动化或其他编辑者并行操作。

需要 macOS 或 Linux、Node.js 20+、Git、支持守卫的 CLI、可运行的宿主命令和模型配置。先在对应主会话核对 `specrune task current --json`。使用本地规划、内置 native 或 tdd 模板、已经激活的叶任务和有提交历史的独立工作分支。任务引用和会话键取实际值，不能拿示例重新绑定。示例假设已安装 Pi 插件包，验收命令为项目已有的 `node check.mjs`。

```bash
key='pi_示例会话'
ref='.specrune/tasks/01-10-example'
args=(--context-key "$key" --task "$ref" --file result.txt --read check.mjs
      --verify '["node","check.mjs"]' --assertion TestResult --commit --finish --archive)
specrune-pi-goal preview "${args[@]}"
specrune-pi-goal run "${args[@]}"
```

运行或恢复需在终端核对显示的范围并输入随机确认码。输出为逐行 JSON，请保留第一条的 `run`。在用户选定的模型上可能产生费用。启动和恢复时，两种角色都要有可读清单、非空规范和完整编译快照。只有省略的附录不算正文。缺项、警告或被截断时先修复任务材料。模型会收到任务正文、清单编译的上下文、评审记录、选定的文本文件和部分验证输出。仅用于可信项目及可信宿主配置。命令会执行本地验证及其加载的代码，文件范围只约束驱动应用的修改。不要选择敏感文件或会产生外部副作用的验证命令。临时工作目录不提供系统级隔离。

- `--file` 可以重复，用于可修改的文件。`--read` 只给模型提供上下文。总量限 512 KiB，父目录须存在，拒绝隐藏路径、链接、非 UTF-8、Git 忽略和已有未提交修改的写入目标。替换文件时保留原有的普通权限位，新文件遵循当前 umask。恢复及提交还会核对文件模式。仅支持创建和替换文本。宿主和模型可能有更小的上下文限制。
- 必须用 `--verify` 指定命令和参数的 JSON 数组。驱动直接启动该进程。测试、实施或修复后会执行验证，评审前再执行。独立评审须逐项复验上轮问题，验证未通过不能裁决绿灯。请让可信的验证程序在成功时返回 0，断言失败时输出一行含预期标识的失败证据并返回 1，环境异常时使用其他退出码。首次失败与复验不一致时停止。验证须输出 UTF-8 文本。标准输出、标准错误分别提取所有匹配行，按原顺序和次数比对。失败时只把匹配行发给模型，合计超过 4096 个字符会停止。
- `--assertion TestResult` 指明可信验证输出中的失败标识。需要修复时必须实际复现该断言，检查者的证据及修复记录要与失败一致。修复时的 `Proof` 由文件行号和验证输出中的完整失败行组成，例如 `result.txt:1 TestResult expected OK, got NO`。没有可复现断言时保留现场，转人工复核。
- 使用 tdd 模板时还要显式指定 `--test-file` 和 `--assertion`。测试阶段只允许改测试文件，后续实施或修复只允许改 `--file`。验证程序必须能运行获准测试并报告失败标识。
- 默认限六轮评审，可在启动前用 `--rounds` 设为 1 到 50。第三轮后仍有问题要换策略。每个宿主或验证进程限十分钟。达到上限会保留现场，不能跳过未解决的问题。
- 默认运行到验证通过的评审。`--commit` 只提交显式文件，要求暂存区为空，发现提交钩子时停下。`--finish` 写入本地会话记录并完成任务。`--archive` 还需 `--finish`。会话记录和归档使用 `--no-commit`，不附带提交。驱动不提供推送或创建 PR 的动作。

### 暂停、撤权与恢复

在 `run` 上加 `--steps 1` 可在一次操作后离开。恢复使用原参数和运行号，`--steps` 可另设。当前台进程收到 Ctrl+C 时会请求撤权，另一个终端也可使用 `cancel`。撤权会停止调度，在途的模型或验证进程会在下一次轮询时停止。已经写入的文件和提交会保留。

```bash
id='实际运行号'
specrune-pi-goal status --task "$ref" --context-key "$key" --run "$id"
specrune-pi-goal resume "${args[@]}" --run "$id"
# 需要停止时在同一工作树执行
specrune-pi-goal cancel --task "$ref" --context-key "$key" --run "$id"
```

驱动把摘要和完成依据保存在 `.specrune/.runtime/goal-host-<run>-<revision>.json`。恢复会核对原运行和工作树。只有动作已执行并留下匹配的完成检查点时才能补交确认。没有完成依据的待确认操作一律停止，人工核实，禁止重发。恢复不会重建绑定。缺少能力或无法核对时继续使用手动流程。

### 验证范围

在 macOS arm64 用真实 Codex CLI 0.180.0-alpha.5.1、DSH headless 0.3.0-rc.2、Pi 1.6.0、OpenCode 2.6.7 连接回环脚本模型，检查连续推进和分段恢复。模型意见和终端确认由测试脚本提供。未验证付费模型、桌面 Persistent 或 DSH 桌面端。DSH 宿主包的版本要求以包清单为准。Windows 保留手动流程。

## 发起与确认

先在主会话确认目标及分项权限，按项目流程执行 `specrune task start <任务>`。用 `specrune task current --json` 核实主会话的 `contextKey`、`taskRef` 和 `in_progress` 状态。首次接入要求有非空 `prd.md`、空或不存在的 `review.md`，以及当前 CLI 内置的 native 或 tdd 模板原文。不要为接入而清空已有账本或覆盖自定义流程。

在对应工作树启动 CLI。先核对成功的 `session.context` 响应含 `protocol=1` 和 `goalGuard=1`。受控收尾还要求 `goalBoundWrites=1`，只给 `session record --no-commit`、`task finish <完整引用>` 和 `task archive <完整引用> --no-commit` 子进程设置 `SPECRUNE_GOAL_OPERATION` 为本次操作号。显式传原 `--repo` 和 `--context-key`。CLI 在会话锁内再次核对绑定、任务、权限和操作号。会话记录使用 finish 的同一操作号。每帧以 `Content-Length: <JSON 的 UTF-8 字节数>\r\n\r\n` 开头。下例只展示帧体，字段值须取自实际主会话。

```json
{"id":1,"method":"goal.guard","params":{"repoRoot":"/path/to/project","contextKey":"codex_example","taskRef":".specrune/tasks/01-10-example","command":"inspect"}}
```

每次保留绝对路径 `repoRoot`、`contextKey` 和项目相对路径 `taskRef`，在 `params` 中设置 `command` 和下表所列字段。核对响应的 `id`、`protocol`，再读 `decision`。顶层有 `error`、能力缺失、超时或响应不完整时停止，进程退出码不能证明获准。

| command | 另传字段 | 如何处理 decision |
| --- | --- | --- |
| `inspect` | 恢复时带原 `run` | `consent` 给出待确认的 `scope`。已有运行返回 `active`，先核对运行号和 `pending` |
| `authorize` | 用户确认的 `scope` 和动作数组 `grants` | `authorized` 后保存 `run` 和 `revision`，此时尚不能执行 |
| `begin` | `run`、最新 `revision`、取自 `next` 的 `action` 和对应 `step` | 获准后持久记录 `operation`、`pending` 和新版本号，再执行一次 |
| `confirm` | 同一运行、动作、步骤、最新版本号和 `operation`，按下文附 `evidence` | `confirmed` 后更新版本号和下一步。`round` 表示已核对的评审轮次，`next=done` 时结束 |
| `revoke` | 原 `run` | 宿主先停止调度并取消在途操作，再核对 `revoked` 或已结束的 `done`。撤权不会撤销已发生的副作用 |

首次 `inspect` 以原子方式把随机种子写入 `.specrune/.runtime/goal-v1.json`。须取得 `consent` 附带的 `scope`。它关联工作树、会话、任务、绑定、规划、流程和项目配置。即使只改了配置注释也需重新确认。在线追踪中已关联 Issue 的任务须走手动流程，残留的本地需求文档不能代替远端正文。

`grants` 必须包含首个动作，只列明确许可的动作，不重复。native 从 `implement` 开始，tdd 先 `test` 再 `implement`。评审 `review` 未通过时进入 `fix` 并复审。通过后按顺序选择已授权的 `commit`、`external`，再到 `finish` 和 `archive`。每项单独授权，缺少所需权限就停。不要按步骤号合并动作，也不要跨模板硬编码步骤号。本地示例为 `["implement","review","fix","finish","archive"]`，不含提交和外部操作。

## 每步证据

- `test`、`implement`、`fix`、`commit`、`external` 由宿主查证实际结果，随 `confirm` 传 32 位小写十六进制 `evidence`，不能复用上一份摘要。CLI 无法凭摘要核实结果真实性。
- `review` 要在任务的 `review.md` 中追加一轮。独立检查者给出 `Candidate`，协调会话核实后追加同色的 `Verdict`。轮次从 1 连续递增，操作号取自本次评审的 `begin`。下例为无发现的首轮，示例号不可复用。

```text
### Round 1
Reviewer: specrune-check
Operation: 6f326718475d4438b042d1efc09badcf
Candidate: green
Verdict: green
```

有问题时按[示例脚本](verify.mjs)追加问题、未通过的评审记录、修复证据和复验结果。问题编号从 `F1` 连续递增。`blocker` 和 `major` 均要求修复记录、含文件行号及失败断言的 `Proof:`，再由后续独立轮标为 `verified`。未关闭的问题不能通过。守卫只接受严格格式，不会从示例代码块、注释或旧轮次中推断结论。

`finish` 要核对原绑定任务已为 `completed`。`archive` 要核对原路径消失、会话已解绑、归档目录仍是原物理目录，且任务状态、计划和账本匹配。宿主应检查项目自定义钩子及副作用，归档用 `specrune task archive <任务> --no-commit`，避免附带未授权的提交。

## 应答丢失、撤权与回退

1. 用原身份、原 `taskRef` 和原 `run` 执行 `inspect`。即使归档移走了任务，也不要重新绑定。遇到 `busy`、`stale`、`pending` 或 `mismatch` 时先对照宿主记录，不能重发动作。
2. 有 `pending` 表示动作已经获准，结果可能未知。按 `operation` 查证真实结果。仅在同一运行仍有效且结果已核实时补交 `confirm`。例如已完成但尚未归档时核实 `completed`，确认原 `finish`，再单独申请归档。缺少证据、已撤权或结果不明时停止，交给人核实。撤权时仍有待确认动作，整个工作树都要转人工，不能切换到另一任务继续。
3. `denied`、`identity`、`binding`、`plan`、`changed`、`ledger`、`evidence` 表示权限、目标或依据不能通过检查。`legacy` 要先处理原 Codex 守卫。`storage`、`corrupt`、`unresolved` 要保留现场，不能删锁、清记录或自动换任务。
4. 回退时停用宿主自动操作，撤权并核清所有在途结果。保留 `.specrune/.runtime/goal-v1.json`、评审账本和工作流回执，再恢复手动流程。状态丢失后即使看到新 `scope`，也不能沿用旧同意或假定先前未执行。须先人工查证，再由用户重新授权。

## 离线复现

在源码根目录用 Git、Go 和 Node.js 20 以上版本运行。示例在临时项目中模拟两种宿主身份、用户许可和评审内容，每次调用都启动独立 CLI 进程，无需模型账号。

```sh
(cd core && go test -count=1 -run '^TestGoal' ./internal/specrune ./internal/cli)
(cd core && go build -o ../bin/specrune ./cmd/specrune)
SPECRUNE_BIN="$PWD/bin/specrune" node docs/goal-guard/verify.mjs
```

在 macOS 或 Linux 上另可运行 `python3 -B docs/goal-guard/hosts.py`。它以模拟宿主进程、临时 Git 项目和真实 CLI 验证四个命令，覆盖连续执行、暂停恢复、换任务、丢失响应和撤权。可用 `GOAL_BIN_DIR` 指向安装后包含四个命令的目录。

`verify.mjs` 检查并发、应答丢失、仅有候选意见、完成与归档分开确认，以及撤权后的手动流程。
