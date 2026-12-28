# 接入 SpecRune Goal 单步守卫

可信宿主通过 `specrune hook-serve` 的 `goal.guard` 协调一个已绑定的任务。每个工作树同一时间只能运行一个受管任务。**只有当次 `begin` 返回 `decision.allow=true` 且 `reason=reserved`，宿主才能执行对应动作一次。** CLI 不执行动作，也不调度模型。

宿主负责确认用户授权的任务、操作和目标，保管授权记录，执行前立即复核权限、绑定和撤权状态，执行后核实结果。不要把授权接口或执行许可交给模型。文件和协议均依赖本地信任，无法防止同权限进程直接操作项目。[工作流回执](../workflow-receipts/README.md)只供观察，不能据此继续执行、提交或向外发送数据。

## 宿主能力边界

双宿主测试用真实 CLI 和模拟会话验证单步协议。尚未验证任一宿主经此接口无人值守续轮或重启自动恢复。

| 宿主 | 可观察信息 | 共享单步 | 续轮来源 | 中断恢复 | 工具拦截 |
| --- | --- | --- | --- | --- | --- |
| Codex | 会话 Hook、任务绑定 | 使用模拟会话 | 原生 Goal 与 Persistent 分别由宿主驱动 | 可跨进程重读 CLI 状态，两个模式需分别实测 | [#212](https://github.com/SpecRune/SpecRune/pull/212) 的 Bash `PreToolUse` 属专用插件 |
| DSH | 宿主桥、任务绑定 | 使用模拟会话 | [内置技能](../../plugins/dsh/skills/specrune-goal/SKILL.md)依赖 DSH 的 Goal 驱动 | 可跨进程重读 CLI 状态，宿主恢复未验证 | 宿主控制权限，未验证等价拦截 |
| Pi | [活动与工具结果](../workflow-receipts/hosts.md) | 未接入 | 回执插件不续轮 | 未验证 | 未验证 |
| OpenCode | [活动与工具结果](../workflow-receipts/hosts.md) | 未接入 | 回执插件不续轮 | 未验证 | 未验证 |
| Claude Code | 上游已移除适配器 | 无 | 无 | 无 | 无 |

基线 `upstream/main` 的 `24d7ef0d` 尚未合入 #212。单独同步的 Codex 插件保留自己的锁和恢复流程，不要在同一工作树并用两套守卫。缺少可信身份、拦截或取消能力时，保留观察或手动流程。

## 发起与确认

先在主会话确认目标及分项权限，按项目流程执行 `specrune task start <任务>`。用 `specrune task current --json` 核实主会话的 `contextKey`、`taskRef` 和 `in_progress` 状态。首次接入要求有非空 `prd.md`、空或不存在的 `review.md`，以及当前 CLI 内置的 native 或 tdd 模板原文。不要为接入而清空已有账本或覆盖自定义流程。

在对应工作树启动 CLI。先核对成功的 `session.context` 响应含 `protocol=1` 和 `goalGuard=1`。每帧以 `Content-Length: <JSON 的 UTF-8 字节数>\r\n\r\n` 开头。下例只展示帧体，字段值须取自实际主会话。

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

脚本检查并发、应答丢失、仅有候选意见、完成与归档分开确认，以及撤权后的手动流程。
