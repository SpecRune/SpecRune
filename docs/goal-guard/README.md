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

### 选择入口

要留在当前聊天、沿用宿主工具和暂停按钮，请继续用 **Codex 原生 Goal、Persistent 或 DSH 原生目标**。已有匹配目标时沿用原目标。Persistent 在本轮继续，不新建 Goal。只想查询时无需发起新运行。

**可以先试预览。** 新版 `preview`、`status` 和未获同意的启动都不占用共享守卫。编译预览可保存上下文快照。用户在终端同意后才建立共享记录。同一工作树的共享记录与 Codex 专用守卫仍然互斥，包括旧版预览留下的记录。需要切换时另用一个工作树，保留原现场。请勿与其他驱动或编辑者同时写入。

首次原生 `pin` 通过身份、任务和互斥检查后才发布原生目录与回执。若读取任务期间工作流或项目配置变了，先确认变化，再重新绑定。若首次绑定未成功且尚未登记，可以重新预览。不要删除或忽略旧目录，即使看起来是空的。切到另一任务再切回也会使原授权失效。使用旧插件的项目请先按[升级步骤](../../plugins/codex/README.md#从旧插件升级)核实旧回执。

### 用当前任务开始

需要 macOS 或 Linux、Node.js 20+、Git、支持守卫的 CLI、可运行的宿主命令和模型配置。先在对应主会话核对 `specrune task current --json`。使用本地规划、内置 native 或 tdd 模板、已经激活的叶任务和有提交历史的独立工作分支。任务引用和会话键取实际值，不能拿示例重新绑定。示例假设已安装 Pi 插件包，验收命令为项目已有的 `node check.mjs`。

```bash
key='pi_example'
args=(--current --context-key "$key" --file result.txt --read check.mjs
      --verify '["node","check.mjs"]' --assertion TestResult)
specrune-pi-goal preview "${args[@]}"
specrune-pi-goal run "${args[@]}"
```

使用主会话提供的实际键名。能明确识别原会话的环境可单用 `--current`，例如已设真实 `SPECRUNE_CONTEXT_ID` 的终端。无法推断绑定时传 `--current --context-key KEY` 或 `--task REF --context-key KEY`。

**连续做多个子任务时，每一项都要单独启动并确认。** 前一项归档后，用 `specrune task next <父任务> --json` 查看下一项。已完成且归属明确的同父归档任务会满足依赖。检查目标是否在 `ready` 中，有 `warnings` 或目标仍有 `waitingOn` 时先核对任务记录。用 `specrune task validate <子任务>` 检查派发材料和依赖。前台只推进已批准的当前叶任务，不会替你启动其他子任务或收尾父任务。

默认在独立复审通过时结束，任务仍为 `in_progress`。希望同时本地提交、完成和归档时，在预览和运行之前给 `args` 加上 `--commit --finish --archive`。预览中的 `endpoint` 显示终点，`criteria` 显示验收项数。启动和恢复各确认一次，核对终端列出的工作树、文件、命令、轮数与权限后手动输入随机码。`step` 对应模板步骤，`completed` 表示已确认的动作，`verdict` 表示评审结论。`next=done` 表示已达许可终点，`revoked` 表示撤权。可用工作流窗口观察进度。

输出为逐行 JSON，请保留第一条的 `run`。在用户选定的模型上可能产生费用。启动和恢复时，两种角色都要有可读清单、非空规范和完整编译快照。只有省略的附录不算正文。缺项、警告或被截断时先修复任务材料。模型会收到任务正文、清单编译的上下文、评审记录、选定的文本文件、改前对照和部分验证输出。仅用于可信项目及可信宿主配置。命令会执行本地验证及其加载的代码，文件范围只约束驱动应用的修改。不要选择敏感文件或会产生外部副作用的验证命令。临时工作目录不提供系统级隔离。

### 文件、验证和验收

- `--file` 可以重复，用于可修改的文件。`--read` 只给模型提供上下文。总量限 512 KiB，父目录须存在，拒绝隐藏路径、链接、非 UTF-8、Git 忽略和已有未提交修改的写入目标。替换文件时保留原有的普通权限位，新文件遵循当前 umask。恢复及提交还会核对文件模式。仅支持创建和替换文本。宿主和模型可能有更小的上下文限制。
- 用 `--verify` 指定命令和参数的 JSON 数组，或引用下文的验证配置。驱动直接启动该进程。测试、实施或修复后会执行验证，评审前再执行。独立评审须逐项复验上轮问题，验证未通过不能裁决绿灯。请让可信的验证程序在成功时返回 0，断言失败时输出一行含预期标识的失败证据并返回 1，环境异常时使用其他退出码。首次失败与复验不一致时停止。验证须输出 UTF-8 文本。标准输出、标准错误分别提取所有匹配行，按原顺序和次数比对。失败时只把匹配行发给模型，合计超过 4096 个字符会停止。
- `--assertion TestResult` 指明可信验证输出中的失败标识。需要修复时必须实际复现该断言，检查者的证据及修复记录要与失败一致。修复时的 `Proof` 由文件行号和验证输出中的完整失败行组成，例如 `result.txt:1 TestResult expected OK, got NO`。未复现断言时保留红灯，转人工复核。修复提议中的证明不匹配时不写入文件，可重新确认后重试。仅允许与未满足的验收要求无关的 minor 或 nit 附理由延期。重大和阻断问题必须修复并复验。
- 使用 tdd 模板时还要显式指定 `--test-file` 和 `--assertion`。测试阶段只允许改测试文件，后续实施或修复只允许改 `--file`。验证程序必须能运行获准测试并报告失败标识。
- 默认限六轮评审，可在启动前用 `--rounds` 设为 1 到 50。第三轮后仍有问题要换策略。每个宿主或验证进程限十分钟。达到上限会保留现场，不能跳过未解决的问题。
- 默认运行到验证通过的评审。`--commit` 只提交显式文件，要求暂存区为空，发现提交钩子时停下。`--finish` 写入本地会话记录并完成任务。`--archive` 还需 `--finish`。会话记录和归档使用 `--no-commit`，不附带提交。驱动不提供推送或创建 PR 的动作。
- 在 `## 验收标准` 或 `## Acceptance Criteria` 下面写任务清单，例如 `- [ ] 输出符合要求` 或 `1. [x] 原接口仍可用`。前台也识别标题编号和一对简短括注。建议在正文和清单之间留空行，续行对齐所属列表项。每个复选框后直接写要求。若提示复选框后又开启了一个块，请把不同要求拆成各自一行，例如把“输出结果”和“补使用说明”写成两个独立的清单项。含标题或清单的示例建议放在代码围栏中。结束围栏后请勿留全角空格。若预览提示 HTML 边界不明，请在示例前后各加一个空行。若属性值里有 `</pre>` 等结束标记，且提示无法确认清单范围，请用比内部围栏更长的代码围栏包住整个 HTML 示例，把真正的验收清单放在围栏外，再运行 `preview`。启动前核对 `criteria` 项数。数量为零时会提示只能按正文复审。若和预期不符，请先检查 PRD，别急着授权。
- 独立评审用工作树起点和当前文件对照，绿灯要给每个条目提供独立、能定位到所选文件非空行的证据。结论与验收映射写入 `review.md`，不修改锁定的 PRD。检查位置不能证明描述的语义，重要结论仍应核对原文和测试。
- 如果验收包含“测试先失败、再实现”，让验证命令在成功时报告先前观察到的失败和对应的阶段。只看到最后的文件和成功结果，复审无法证明二者的先后顺序。
- 已符合要求时，实施建议可给出空 `writes` 和 `unchanged`，说明哪个可写文件的哪一行已实现要求。仍需验证及独立复审。若已授权提交且没有差异，`skipped=unchanged` 表示未创建空提交。

### 把验收要求和真实文件对应起来

例如你要求“输出结果，再补一份说明”。可以用行内代码标出路径，也可使用指向项目文件的简单 Markdown 链接。链接按目标路径核对。建议把要交的路径分别写进清单，保留文件名里的空格、方括号或圆括号。含空格的终端参数要加引号。驱动会按字面处理 `src/app/[id]/page.tsx`、`app/(tabs)/index.tsx`、`docs/user guide.md`，不会展开通配符。

```md
## 验收标准
- [ ] `result.txt` 的内容是 OK
- [ ] 新增 `docs/user guide.md`，告诉用户在哪里查看结果
```

对齐清单项的普通续行也会用于识别交付文件。例如“新增 `guide.md`（无需修改 `notes.md`）”仍须交付 `guide.md`。把代码示例放进围栏，将可选条件写在对应文件附近。

先核对预览中的 `criteria` 和 `deliverables`。验收项点名的可写交付文件须有自己的真实行号。每处使用单个行号，例如 `order notes.txt:2 第二行是 shipped`。不要写 `:1-2` 或 `:2:4`。只用结果文件的第一行无法证明交了使用说明。一项需要引用多处时，评审须返回多条依据组成的数组。允许多个要求引用同一个位置并指出各自的事实。可写范围里其余文件不会自动变成必交文件。对未选文件的明确创建要求，先核实范围，驱动不会自行扩大权限。自由文本、别名和可选条件可能产生歧义，请改写清单后再批准。行号只能证明所指内容存在，内容质量仍要靠检查程序和独立评审。

简单任务用上面的命令和清单即可，不必维护第二份配置。例如「交付 `result.txt`，可选 `notes.md`，`guide.md` 必须存在」的预览应显示 `{"AC1":["result.txt","guide.md"]}`。如果预览有遗漏，先明确要求。对于多个输出共用一项、验收项只写功能效果或路径容易混淆的情况，也可以用下面的配置指定必交文件。

自动识别适合明确点名路径、动作和要求的中英文清单，例如 “Create `guide.md`” 或 “`notes.md` 可选”。代词、别名、隐含路径或多个否定共用一句时，请拆成独立要求。若文件只能从上下文推知，请用 `--verify @verify.json` 的 `deliverables` 明确列出，再核对预览。配置不能越过禁令或用来掩盖歧义。

- 标出文件和代码中的名称。例如「交付文件 `README`」明确要求一份文件。「交付 `guide.md`（说明字段 `user.id` 的值不得修改）」只要求指南，无需给 `user.id` 同名文件写权限。
- 文件名本身以“文件”开头时，用反引号标明完整名称。例如「交付文件 `文件说明.md`」。
- 把多组可选、禁止和必交要求分开写。例如「交付 `result.txt`」「`notes.md` 可选」「`guide.md` 和 `extra.md` 都必须存在」。
- 写清楚限制针对什么。「`guide.md` 不得存在」约束文件本身。「`guide.md` 中不得存在错误」要求交付一份内容正确的指南。

### 复用验证命令和声明交付文件

在可信项目中可以选用已有的本地 JSON 文件，例如 `verify.json`。仅当你显式指定 `--verify @verify.json` 时读取。不要把它放进可写或只读文件清单。确认前检查文件来源、加载的代码和终端显示的命令。配置不能含密钥，命令必须能安全地重复运行。

```json
{
  "command": ["node", "check.mjs"],
  "assertion": "TestResult",
  "deliverables": {
    "AC1": ["result.txt"],
    "AC2": ["docs/user guide.md"]
  },
  "checks": {
    "AC1": "output passed",
    "AC2": "guide passed"
  }
}
```

仅 `command` 必填。可选的 `deliverables` 按 PRD 中复选项的出现顺序使用 `AC1`、`AC2` 等编号。每项列出一份或多份不重复的项目相对路径。同一个文件可以支持多项要求。未声明的项继续自动识别。声明只能引用本次 `--file` 或 `--test-file` 选定的路径。`--read` 不提供写权限。未知编号、空声明、遗漏已经识别的必交文件、把明确排除或可选的文件列为必交都会阻止启动。清单重新排序后请重新核对编号和预览。

「本项可选」只影响当前验收项，其他验收项仍可要求同一文件。若清单明确要求某个文件不得存在或禁止创建，其他项也不能把它列为必交。请把禁止创建的文件移出可写清单，核对原意后重新预览。需要确认某个文件确实不存在时，让项目验证程序直接检查这个条件。

失败标识 `assertion` 可从文件或命令行提供，选一处即可。可选的 `checks` 按清单顺序编号。让验证程序实际核对每一项，通过后将对应的成功行单独写入标准输出。各项配置的成功行应互不相同。实施或修复后、派发复审前都须完整匹配。即使程序退出码为 0，错误流、部分匹配和评审者的口头保证都不能补足缺少的成功行。未配置的项仍需独立评审。首次使用前，刻意少交一份文件，确认检查程序确实会失败。

```bash
args=(--current --context-key "$key" --file result.txt --file 'docs/user guide.md'
      --read check.mjs --verify @verify.json)
specrune-pi-goal preview "${args[@]}"
specrune-pi-goal run "${args[@]}" --steps 1
specrune-pi-goal status --current --context-key "$key"
specrune-pi-goal resume --current --context-key "$key"
```

最后一条命令从原绑定恢复已确认的文件和权限，在终端再次展示并等待确认。环境能识别原会话时可省略 `--context-key`。验证配置发生变化会停止。直接传 JSON 命令的用户可以省略文件清单和权限，仍需按 `status` 返回的 `requiredFlags` 提供原 `--verify` 和适用的 `--assertion`。检查点不保存这两项的明文。也可继续使用完整的原参数和运行号。

### 暂停、撤权与恢复

在 `run` 上加 `--steps 1` 可在一次操作后离开。恢复可用上面的简写或原参数和运行号，`--steps` 可另设。当前台进程收到 Ctrl+C 时会请求撤权，另一个终端也可使用 `cancel`。撤权会停止调度，在途的模型或验证进程会在下一次轮询时停止。已经写入的文件和提交会保留。

```bash
specrune-pi-goal status --current --context-key "$key"
# 从上一步取回 run，复用原文件、命令与权限
id='实际运行号'
specrune-pi-goal resume "${args[@]}" --run "$id"
# 需要停止时在同一工作树执行
specrune-pi-goal cancel --current --context-key "$key" --run "$id"
```

`status` 的 `completed` 是最后一个能核实已完成的任务步骤。复验不算新一轮评审。未应用的提议暂停后，`next` 仍指向需要重新确认的步骤。复验不通过或现有证据不足时，不显示先前的绿灯。即使 `completed=review`，也要看 `recovery` 才知道能否接续。旧记录缺少交付行号、配置或所需映射已变时，`inspect` 提醒保留现场并核实。若出现 `compatibilityIssue`，先按提示核对 CLI。查询不会运行验证命令或派发模型。

**遇到守卫超时，先看进度提示。** 守卫可能已经保存了进度，前台却没有收到回复。前台会停止执行，能定位原运行时会尝试只读核对一次。即使核对成功，原命令仍以非零状态退出。

- 若已完成授权范围，请核对结果，不要重复提交或归档。
- 若提示可以接续，请核对原范围后再确认。
- 若进度已跨到新步骤，原许可无法核实新编号。此时和未拿到运行号、查询也超时等情况一样，请保留现场，用 `status` 对照工作树、Git 和任务记录，不要重新启动。

运行号遗失时可以省略 `status` 的 `--run`，查询只匹配指定会话与任务。归档清除了绑定，改用原 `--task REF --context-key KEY` 查询。如果归档已经移动、确认还未送达，请按终端显示的 `resume --task REF --context-key KEY --run ID` 补上所需的原参数，核对归档结果。不要重新执行归档。前次运行已结束且没有待核实操作时，新绑定的任务显示 `idle`。新运行会替换守卫中的上一条记录，请保留旧任务账本。

| `recovery` | 用户操作 |
| --- | --- |
| `resume` | 核对后用 `resume --current` 或完整参数接续。显式传 `--task` 仍需要原 `--run` |
| `add-assertion` | 初次实施后验证返回 1，有可用的失败行，未设失败标识。文件已保留，确认真实失败行后用 `resume` 补充 `--assertion`。仅在完整输出与首次一致、标识匹配时进入复审，不重做实施 |
| `retry-checks` | 复审前缺少成功行或验证由成功变为失败。文件已保留，还没有派发复审。先核对环境和 `missingChecks` 中的编号，再确认接续。驱动须连续两次验证通过才派发复审 |
| `recheck` | 收尾前复验失败。先核实验证环境、必交文件和成功行。原条件恢复后可以再次确认复验，未执行新的收尾动作 |
| `extend-rounds` | 保留上轮问题。确需提高已达的上限时，显式加更大的 `--rounds N` 并重新确认。省略沿用原上限 |
| `reconcile` | 待确认操作有匹配检查点。核实结果后 `resume` 先补交原操作的确认或暂停，不重做原操作 |
| `inspect` | 原范围不明、文件已改变、证据缺失、问题没有可复现的失败断言，或第 50 轮仍为红灯。查看文件、Git 和 `review.md`，先人工核实。验证失败时若输出为空、过长或无法确认可用的失败行，请检查验证程序，反复补断言标识无效 |

复审通过后，若恢复时还有新的提交、完成或归档动作，驱动会先用原命令做一次独占复验。下游配置、环境变量和外部依赖可能已经改变。复验不占用本次步数，不会重复已完成的提交。失败时 `rechecked` 为 `false`。超时、中断或未知结果必须核实，不能直接重发。仅获准到复审或提交的运行到达终点后，其余步骤按项目流程手动处理。

部分旧检查点没有保存原文件范围。若有验收清单且下一步要核对先前的通过结论，`status` 会先提示 `inspect`，即使清单只写了文字要求。请对照原参数、文件和 `review.md`。原本无需指定交付文件且评审依据充分时，仍可用完整原参数与 `--run` 接续。旧记录缺少必交文件依据时，不能确认通过或开始新的收尾动作。已经提交或完成的操作可以单独核实。不要向原运行追加权限。

升级后请用新版驱动接续。旧检查点没有轮数时，若最初设置了非默认 `--rounds`，请显式传入原值。无法给已经触顶的旧检查点加轮。新版写出的检查点不能交给旧驱动恢复，以免把未应用的提议当成已完成。若从备份恢复的检查点与当前运行或进度不符，`status` 只显示守卫能核实的信息，不能据此推断最后一个已完成步骤。

提示不授予执行权限。更改参数、派发规范、绑定或工作树后原检查点可能无法使用。`.specrune/.runtime/goal-host-<run>-<revision>.json` 保存文件范围、权限、验证配置路径、指纹和复验进度，不保存原始验证命令、断言、模型回复和日志。遇到未知结果，不删记录、不重发动作。撤权后仍显示 `pending` 时必须先人工核实。

## 让核心读取任务文档

四个前台和 Codex 原生守卫需要与插件配套的 SpecRune CLI。四端前台通过 `task goal-input` 提交文档，Codex 原生守卫通过主 CLI 的 `specrune goal` 直接使用同一套判定规则。在项目根目录可先对照一份 PRD 看看核心识别了什么。

```sh
specrune task goal-input criteria --stdin --json < ".specrune/tasks/<任务目录>/prd.md"
```

把 `<任务目录>` 替换为实际目录。此命令只解析标准输入。它不会定位项目、改变任务、生成回执或请求模型。输入须为不超过 4 MiB 的非空 UTF-8 文档，不能含 NUL。用法错误退出 2，文档无效或有歧义退出 1，诊断写到标准错误。文档可判定时退出 0，调用者还要读取结果。

| 类别 | 结果和用途 |
| --- | --- |
| `criteria` | `criteria` 按顺序返回验收正文，保留续行并忽略示例。没有标准清单时返回空数组，预览会提示无法逐项核对 |
| `scope` | `scope` 是 Codex 原生守卫使用的 PRD 摘要，沿用旧版计算方式。原有无序清单的勾选状态可变，其他正文仍参与比较 |
| `workflow` | `valid: true` 表示文档里的状态块和步骤引用通过检查。旧项目可以没有状态块 |
| `review` | 只有 `approved: true` 表示有最终通过的裁决。仅有候选意见、遗留未决问题或过期裁决都会返回 `false` |

每个 JSON 结果都含 `version: 1`、原请求的 `kind` 和标准输入原始字节的 SHA-256 小写十六进制 `digest`。调用者须核对三者及对应字段的类型。读取结果不能授权任何操作。自动复审还要校验当前操作号、账本连续性和修复证据。旧 CLI 缺少接口时，先升级或按手动流程处理。

复查旧任务时，原生守卫仍可读取没有 `Operation` 的简写。发现有明确编号时，修复和复验要能对应到同一问题。重大问题不能在报告的同一轮直接关闭。带 `Operation` 的记录必须符合完整的自动评审格式。若旧记录只用一段文字描述如何解决，工具可能无法核实，请保留原记录并人工复核。

## 发起与确认

先在主会话确认目标及分项权限，按项目流程执行 `specrune task start <任务>`。用 `specrune task current --json` 核实主会话的 `contextKey`、`taskRef` 和 `in_progress` 状态。首次接入要求有非空 `prd.md`、空或不存在的 `review.md`，以及当前 CLI 内置的 native 或 tdd 模板原文。不要为接入而清空已有账本或覆盖自定义流程。

在对应工作树启动 CLI。先核对成功的 `session.context` 响应含 `protocol=1` 和 `goalGuard=1`。前台申请新操作前还要核对 `goalWorkflow=1` 和 `goalInput=1`。受控收尾还要求 `goalBoundWrites=1`，只给 `session record --no-commit`、`task finish <完整引用>` 和 `task archive <完整引用> --no-commit` 子进程设置 `SPECRUNE_GOAL_OPERATION` 为本次操作号。显式传原 `--repo` 和 `--context-key`。CLI 在会话锁内再次核对绑定、任务、权限和操作号。会话记录使用 finish 的同一操作号。每帧以 `Content-Length: <JSON 的 UTF-8 字节数>\r\n\r\n` 开头。下例只展示帧体，字段值须取自实际主会话。

```json
{"id":1,"method":"goal.guard","params":{"repoRoot":"/path/to/project","contextKey":"codex_example","taskRef":".specrune/tasks/01-10-example","command":"preview"}}
```

每次保留绝对路径 `repoRoot`、`contextKey` 和项目相对路径 `taskRef`，在 `params` 中设置 `command` 和下表所列字段。核对响应的 `id`、`protocol`，再读 `decision`。顶层有 `error`、能力缺失、超时或响应不完整时停止，进程退出码不能证明获准。

| command | 另传字段 | 如何处理 decision |
| --- | --- | --- |
| `preview` | 无 | 未占用时返回 `consent` 及预览用 `scope`。不能用它直接授权 |
| `status` | 可选原 `run` | 无运行时返回 `idle`。有运行时核对返回的原号、状态和 `pending` |
| `inspect` | 用户确认后带预览的 `scope` | 锁内复核预览，收到 `consent` 后改用新返回的授权 `scope`。旧客户端直接 `inspect` 仍会占位 |
| `authorize` | 用户确认的 `scope` 和动作数组 `grants` | `authorized` 后保存 `run` 和 `revision`，此时尚不能执行 |
| `begin` | `run`、最新 `revision`、取自 `next` 的 `action` 或下述 `recheck`，以及对应 `step` | 获准后持久记录 `operation`、`pending` 和新版本号，再执行一次 |
| `confirm` | 同一运行、动作、步骤、最新版本号和 `operation`，按下文附 `evidence` | `confirmed` 后更新版本号和下一步。`round` 表示已核对的评审轮次，`next=done` 时结束 |
| `pause` | 同一待确认的提议操作、步骤、修订号和 32 位小写十六进制 `evidence` | 仅用于确认现场未改变、未应用的无效提议或派发复审前已经核实的材料不符。`paused` 清除该操作，保留原步骤。不得用于超时、撤权或结果未知 |
| `revoke` | 原 `run` | 宿主先停止调度并取消在途操作，再核对 `revoked` 或已结束的 `done`。撤权不会撤销已发生的副作用 |

`session.context` 声明 `goalRecheck=1` 时，复审通过后恢复到已授权的 `commit`、`finish` 或 `archive` 可以申请 `action=recheck`。使用当前收尾步骤的 `step`，只运行已批准的验证。完整返回后附本次操作和结果生成的 `evidence` 确认。无论验证是否通过，确认仅结束复验，不改变 `next`，不能授权写入。只有本次验证通过才继续另取下一动作的许可。申请自动提交、完成或归档时，预览和启动就会检查 `goalRecheck=1`。缺少该能力仍可选择只到复审，再手动收尾。

所选文件（含只读与测试文件）的路径包含空格时，评审可能引用这些路径。前台在授权前另行检查 `session.context` 的 `goalReviewPaths=1`。未声明此能力时请升级配套 CLI。仅有复验能力不能证明能读取新版评审记录。已发生的动作可按原范围单独补确认，新的动作仍须满足能力要求。

在 `confirm` 上显式传 `stopAtLimit: true` 时，绿灯后已到授权边界就返回 `next=done`。旧协议保持原有的下一步判定。支持 `workflowReceipts=1` 时，前台对归档和独立复验以外的步骤投递可选的 [begin 和 end](../workflow-receipts/README.md)。观察失败不改变执行或授权。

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

发现问题时，依次追加发现、未通过的裁决、修复证据和复验结果，参见[核心账本用例](../../core/internal/specrune/goal_review_test.go)。问题编号从 `F1` 连续递增。`blocker` 和 `major` 均要求修复记录、含文件行号及失败断言的 `Proof:`，再由后续独立轮标为 `verified`。未关闭的问题不能通过。守卫只接受严格格式，不会从示例代码块、注释或旧轮次中推断结论。

`finish` 要核对原绑定任务已为 `completed`。`archive` 要核对原路径消失、会话已解绑、归档目录仍是原物理目录，且任务状态、计划和账本匹配。宿主应检查项目自定义钩子及副作用，归档用 `specrune task archive <任务> --no-commit`，避免附带未授权的提交。

## 应答丢失、撤权与回退

1. 用原身份、原 `taskRef` 和原 `run` 执行 `status`。即使归档移走了任务，也不要重新绑定。遇到 `busy`、`stale`、`pending` 或 `mismatch` 时先对照宿主记录，不能重发动作。
2. 有 `pending` 表示动作已经获准，结果可能未知。按 `operation` 查证真实结果。仅在同一运行仍有效且结果已核实时补交 `confirm`。例如已完成但尚未归档时核实 `completed`，确认原 `finish`，再单独申请归档。缺少证据、已撤权或结果不明时停止，交给人核实。撤权时仍有待确认动作，整个工作树都要转人工，不能切换到另一任务继续。
3. `denied`、`identity`、`binding`、`plan`、`changed`、`ledger`、`evidence` 表示权限、目标或依据不能通过检查。`legacy` 要先处理原 Codex 守卫。`storage`、`corrupt`、`unresolved` 要保留现场，不能删锁、清记录或自动换任务。
4. 回退时停用宿主自动操作，撤权并核清所有在途结果。保留 `.specrune/.runtime/goal-v1.json`、评审账本和工作流回执，再恢复手动流程。状态丢失后即使看到新 `scope`，也不能沿用旧同意或假定先前未执行。须先人工查证，再由用户重新授权。

## 离线复现

在源码根目录运行 `task pr` 即可执行下列检查，无需付费模型。只验证单个模块时可分别运行。

```sh
go -C core test -count=1 -run '^TestGoal' ./internal/specrune ./internal/cli
task npm:test
go -C core test -count=1 ./internal/goalguard
```

- Go 核心验证清单、步骤、裁决、单步授权与回执。普通任务的拆分提示不依赖 Node。
- Node 用隔离的临时项目、真实 CLI 与 Git 运行 Pi 前台，仅模拟模型回复。在 macOS 和 Linux 上用 `script` 的伪终端检查拒绝、同意、暂停后续跑、提交及归档。Windows 不运行需要 POSIX 进程组的前台。
- Codex 原生守卫的 Go 测试在 macOS 和 Linux 上启动主 CLI，覆盖首次和重复绑定、会话锁争用、切换任务、文档变化、强制中断及恢复。
