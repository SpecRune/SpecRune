# 读取 SpecRune 工作流回执

一个只读消费者只需要用户已选定的工作树和该机的 SpecRune CLI。以工作树为 cwd 启动 `specrune hook-serve`，用 stdin 发一帧并关闭，读 stdout 的一帧。头为 `Content-Length: <JSON 的 UTF-8 字节数>\r\n\r\n`，紧跟 JSON。不要启动模型、读取对话、扫描主目录或连接后台服务。现有任务仍由 `task.json` 和会话指针管理。

## 在下游项目试读

在下游项目根目录运行以下命令，将 `/path/to/SpecRune` 换成 SpecRune 源码根目录的绝对路径。

```sh
node "/path/to/SpecRune/npm/cli/test/workflow-receipts/read.mjs" .
```

示例仅请求 `workflow.read`。项目目录由参数显式给出，可通过 `SPECRUNE_BIN` 选择可信的 CLI 绝对路径。应用可监听用户选择的项目中 `.specrune/.runtime/` 的变动，按 `workflow-v1.json` 文件名合并重复通知，重新请求窗口。丢通知时重读，进程恢复时先取完整窗口。不要直接解释临时文件、锁或磁盘私有字段。无需写指针或调用 `session.context`。在同一工作树按请求顺序应用响应，拒绝错配的 id，切换项目需清空游标。

```json
{"id":1,"method":"workflow.read","params":{"repoRoot":"/absolute/project"}}
```

每个响应都有 `id` 和 `protocol`。遇到非 1 协议、帧内 `error`、非零退出、空响应、损坏或不认识的窗口，标记为**未知**并回退到只读任务快照。重试读取不能重试被观察的工具。协议 1 的旧 CLI 会在帧内返回未知方法，旧插件继续使用原上下文。新增能力与产品版本独立。

工作流请求只使用 `id`、`method` 和 `params`。请求和参数的字段名区分大小写，不能重复，也不能用转义拼写重复同一个键。例如同一结果同时给出 `outcome` 和 `OUTCOME` 会被拒绝。损坏或版本不兼容的窗口保留原文件，业务命令可以照常执行。

## 快照和增量

`window` 的 `schema` 为 1。`repo` 标识本地仓库，`worktree` 标识当前目录树。二者均为本机物理目录的不透明 ID。关联的 Git 工作树共享仓库 ID，各有工作树 ID。即使只差大小写，只要是不同物理目录就不能合并。在其他机器重新检出后应重新选择项目并建立游标。`epoch` 隔离窗口重建前后的序列。`first` 是当前仍可见的最小序号，空窗为 `seq + 1`。`seq` 是水位，同一时间戳也按序号排序。`events` 是按序排列的事实，最多 256 条，最长可见 24 小时。此短期窗口不能代替审计账本。观察文件上限 512 KiB，按同目录原子替换，不保证意外断电后的持久性。文件按写入机会清理，读取按当前时间裁剪。

下次读取附上上次的 `epoch` 和 `after`（上次的 `seq`）。`reset: true` 时验证并替换为完整窗口。同一代内拒绝水位倒退、已裁剪记录重现或重叠序号内容冲突。增量只用于同一仓库、工作树和 epoch，先丢弃 `first` 之前的记录，再合并新事件。以 `(repo, worktree, epoch, seq)` 去重。缺口、乱序或跨代时取消旧请求并重取快照。空增量也要按 `first` 裁剪。运行时目录被移走、身份消失、进程崩溃或记录过期，都不能补造成功。

## 如何判断进展

| 事件 | 能证明的事实 | 不能推断的事实 |
| --- | --- | --- |
| `active` / `stop` | 主会话发出活动或停止信号 | 安装成功、永久在线或任务完成 |
| `bind` | CLI 确认这条会话已绑定任务 | 已有工具在执行 |
| `guide` | CLI 找到了并渲染了指定步骤指南 | 步骤已执行、评审已通过 |
| `begin` / `end` | 宿主发起操作，或报告这次操作的结果 | 工具成功不能替代整步完成、评审批复或授权 |
| `review` | 核心在本次评审内核对了新增的账本结论 | 发起检查、收到候选意见或读到旧的绿色结论都不足够 |
| `finish` / `cancel` / `archive` | 核心确认相应的任务状态变化 | 不得把归档或取消当成评审通过 |

事件含 `seq`、`at`（UTC RFC 3339）、`kind`、`source`。来源为 `cli`、`host` 或 `ledger`。涉及会话的事件带 `host`、脱敏的 `session` 和 `run`。任务由 `taskRef`（项目内相对路径）与 `generation` 一起标识，归档或取消可跨会话关闭同一代任务，不能影响同名新任务。没有可信身份时保留未知，绝不根据最近修改时间、目录名或唯一一条旧记录补齐。`active` 的 `expiresAt` 是活动有效期（90 秒），`begin` 的 `expiresAt` 是最长配对时间（30 分钟）。读者也要在没有新事件时按时钟使活动失效。工具中止、撤权、丢失结果或过期保留失败或未知状态。读取不会授权执行、解锁后续步骤或让模型续轮。

同一目录的大小写别名按物理身份核对。改名后目录身份不变时保留任务代次，使用新运行号。切换任务、停止或撤权后再收到活动，也要按新的 `run` 处理。遇到会话指针的写入者或任务目录不匹配，核心放弃回执归属。不要只凭显示名称合并任务，或把旧运行的在途请求移到新运行。若工具开始时没有绑定，随后执行了 `task start`，该工具的结果仍属于开始时的无绑定操作，新绑定由单独的 `bind` 表达。普通终态只补齐原请求。即使任务后来又被取消或归档，该结果也不能重新激活先前的运行、改变当前尝试计数或使重复请求失效。读者应按 `beginSeq` 找到原尝试，不能将最新收到的 `end.run` 直接当作会话的当前运行。`revoked` 终止整个会话的当前运行，即使这个结果来自绑定前的请求，后续活动也要使用新运行号并重新计数。

### 记录缺失时的连续性

会话从 A 切换到 B 再回到 A，或先取消 A 再重新启动时，任务目录可能没变。核心会重新核对实际绑定，即使切换时窗口繁忙，也不能把早先绑定中的工具结果或评审结论算到新运行。重复启动同一有效绑定时保持原来的运行。消费者按 `run` 区分这两种情形，不能根据相同的任务名和会话号把两段进度拼起来。没有收到过渡事件时保留缺口，不从后续活动倒推此前是否成功。

例如，会话先发起一次评审，在请求写入前收到停止信号，之后又重新活动。旧请求不能成为新运行的评审。即使稍后有匹配的账本回合，新运行也不能据此显示评审通过。遇到缺失的回执，消费者应保留未知状态。

请让参与运行的宿主用同一套支持回执的 CLI 完成任务切换。旧 CLI 不会上报自己的变化，无法重建仅由旧工具或手工编辑引起的中间过程。只存在 DSH 旧版兼容指针时，上下文、当前任务和指南仍可读。此时不为已绑定任务配对工具或评审结果，显式 `specrune task start <任务>` 生成现代指针后恢复。若另一会话的评审仍在配对期限内而无法确认是否已结束，新评审的观察可能暂时不可用。该限制只影响记录，不阻止实际评审。

## 宿主上报

宿主原有的 `session.context` 成功返回 `protocol: 1` 和 `workflowReceipts: 1` 后才投递。没有此能力时只保留原有功能。用当前主会话的真实 `contextKey`，项目与宿主 cwd 必须相符。传递经过哈希的操作 ID（32 位小写十六进制），不发送原始命令、文件内容、提示、工具输出或密钥。

```jsonl
{"id":2,"method":"workflow.record","params":{"repoRoot":"/absolute/project","contextKey":"pi_example","kind":"active"}}
{"id":3,"method":"workflow.record","params":{"repoRoot":"/absolute/project","contextKey":"pi_example","kind":"begin","action":"tool","operation":"fa142d4120f45a423e3814389d919e7f"}}
{"id":4,"method":"workflow.record","params":{"repoRoot":"/absolute/project","contextKey":"pi_example","kind":"end","operation":"fa142d4120f45a423e3814389d919e7f","outcome":"failed"}}
{"id":5,"method":"workflow.record","params":{"repoRoot":"/absolute/project","contextKey":"pi_example","kind":"stop"}}
```

以上是四个独立帧。`end` 只能匹配本会话的 `begin`，重试使用新操作 ID，`attempt` 由核心给出。返回窗口中的 `end`、`review` 都带有 `beginSeq`，指向同一 `epoch` 内原始 `begin` 的序号。此字段由核心生成，宿主无需上报。若开头已被裁剪，保留原序号，不得拼到另一次尝试上。结果限定为 `succeeded`、`failed`、`canceled`、`revoked` 和 `unknown`。无完成通知时不能合成成功。只有知道阶段的适配器才给 `begin` 带 `step`，核心按项目实际工作流校验。要跟踪显式评审，使用 `action: "review"` 和项目定义的评审步骤，在最终结论追加到该任务 `review.md` 后结束这次操作。同一代任务只能同时有一个可核验的评审。每次评审生成全新的 128 位操作 ID，禁止复用，并把它交给本轮检查者。核心只在保留窗口和现存账本内检查重复。新回合需包含当前 `begin.operation` 对应的 `Operation` 行。例如以下是一次独立检查和协调会话确认后的结果（红灯时两项均为 `red`）。

```text
### Round 2
Reviewer: specrune-check
Operation: 675c0a80fd32196b46bd9d12a4073709
Candidate: green
Verdict: green
```

没有匹配操作号的旧账本仍可读，不能用来给新尝试记功。不接受旧回合、围栏中的示例、仅有候选意见或覆盖历史正文的改写。`round`、`verdict` 来自匹配的新账本，宿主不能直接上报。使用普通工具调用的宿主只证明工具结果。所有数据都是本地可修改的观察记录，不能用作可信授权或替代人工批准。

### 受控 Goal 的步骤

[四端前台](../goal-guard/README.md)在 `session.context` 同时支持 `goalWorkflow=1` 和 `workflowReceipts=1` 时才使用扩展。`begin` 附上 `goalRun`、`operation`、`step` 和 `action`。前三项来自同一工作树当前获准的步骤。独立评审传 `review`，其余传 `tool`。工作流窗口不保存 `goalRun`。普通宿主继续使用已有帧。

确认结果后用普通 `end` 配对。评审操作成功可以得到红灯，结论由账本给出。已核实的未应用提议暂停时记录失败。未知结果不补写成功。归档沿用 CLI 自己的 `archive`。回执可缺失或被裁剪，不据此恢复运行或授予权限。

若守卫已推进但确认应答丢失，用户同意接续后，前台可根据已核实的新检查点和相邻修订号重新投递原操作的 `end`。重复的同结论回执不会增加事件。已到授权终点时没有下一次接续，前台仅在出错后查证同一运行的下一修订确为 `done` 时补发。用户单独执行 `status` 不补写观察记录。

## 离线联调

两端的入口、兼容版本、实际加载与回滚见 [Pi 与 OpenCode 工作流联调](hosts.md)。在 SpecRune 源码根目录重放 [Pi](../../npm/cli/test/workflow-receipts/pi-v1.json) 和 [OpenCode](../../npm/cli/test/workflow-receipts/opencode-v1.json) 的脱敏样例，核对工具结果与每个增量分界点。

```sh
node npm/cli/test/workflow-receipts/replay.mjs npm/cli/test/workflow-receipts/pi-v1.json npm/cli/test/workflow-receipts/opencode-v1.json
```

[v1.json](../../core/internal/cli/testdata/e2e/workflow-receipts/v1.json) 包含合成的首次响应 `snapshot`、下一次响应 `delta` 和应被拒绝的上报参数 `rejected`。不包含设备、用户或真实项目标识。时间戳刻意重复，重放以序号为准。在 SpecRune 源码根目录运行以下示例，无需宿主或账号。

```sh
node --input-type=module - <<'JS'
import { readFileSync } from "node:fs";
import { mergeWindow } from "./npm/cli/test/workflow-receipts/read.mjs";
const { snapshot, delta } = JSON.parse(readFileSync("core/internal/cli/testdata/e2e/workflow-receipts/v1.json"));
const window = mergeWindow(snapshot, delta);
console.table(window.events.map(({ seq, host, kind, step, outcome, verdict }) =>
  ({ seq, host, kind, step, outcome, verdict })));
JS
```

从源码根目录运行 `go -C core test -count=1 ./internal/cli -run TestWorkflowReceiptConsumer` 可检查真实 CLI 并发上报、拒绝异常请求和重复结果去重。`task npm:test` 验证只读示例合并窗口的规则，并在 macOS 和 Linux 用前台的实际运行记录核对增量与快照。宿主原生加载需要分别实测。
