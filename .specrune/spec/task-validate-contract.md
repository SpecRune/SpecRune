# `task validate` 的退出码契约

## 故障形态要说准 {#failure-mode-precision}

修复前 `--json` 路径**不是「没人看得见的失败」**：载荷里带着 `"ok": false`，
`problems` 数组逐条列出，判定信息一字未吞。真实故障是**退出码与载荷互相矛盾**——
读退出码的消费者（CI 步骤、脚本的 `if`）得到「通过」，读载荷的消费者得到「不通过」。
两个通道对同一份事实给出相反答案，而矛盾的那一侧恰好是**唯一**机器可读的那个。

同理，**这不是当前正在静默失效的闸门**：仓库的 CI 工作流里没有任何步骤运行
`task validate`。把它记成「CI 闸门在漏」是夸大——真问题是**一个闸门命令的退出码语义
无人定义，且与同族命令不一致**，等有人把它接进 CI 时，缺陷就变成了真的。

## house rule：退出码与输出形态无关 {#house-rule-exit-code}

> **一条命令的退出码必须只取决于「判定结果」，与「输出形态」无关。`--json` 也不例外。**

理由：退出码是 CLI 对 agent 与脚本的**唯一机器可读契约**（req:cli-contract#cli-discovery-contract 一次报错即可自我纠错）。
`--json` 换的是**载荷的编码**，不是**判定的内容**——让 `--json` 顺带把判定结果从退出码
里抹掉，等于让同一个问题在两条通道上得到相反答案，而矛盾的那条通道没有任何报错会提醒
你。消费方不会因为「退出码是 0」去回头解析载荷，它只会认为闸门放行了。

**这条规则的形状照 `specsCheck`**（`core/internal/cli/context.go`）：先算出 `code`
（`len(problems) > 0 ? 1 : 0`），json 分支打印完载荷后判 `code != 0` 才返回
`&silentExit{code}`，否则返回 `nil`——**「有 JSON 输出」不等于「有非零退出码」**，这两件事
正交，混起来正是原缺陷的形状。

## 契约 {#task-validate-contract}

`specrune task validate <任务> [--json]`

| 条件 | 退出码 | `--json` 载荷 | 文本形态 |
|---|---|---|---|
| 无 problems | **0** | `{"ok":true,"problems":[]}` | `校验通过` |
| 有 problems | **1** | `{"ok":false,"problems":[...]}`，清单**逐字保留** | 逐条列出 + 首行计数 |
| 缺任务引用 | **2** | — | `UsageError` |

**载荷与退出码同时正确**：有 problems 时 json 侧返回 1 **且**载荷必须完整输出，
`silentExit` 的语义不变（§「结果已输出、只需退出码」，`core/internal/cli/cli.go` 的
退出码映射第 7 条）——它**零打印**，正是为了避免把清单再渲染成一遍错误噪声。
反过来，无 problems 时 json 侧返回 `nil`（退出码 0），**不得**因为「有 JSON 输出」
而误当成「有退出码」。

**用法错仍是 2**：缺任务引用在 `requireRepo` 之前判（`error-handling.md` 的顺序契约），
与本节无关，未改动。

**清单相关的 problems**（`core/internal/specrune/ops.go` 的 `ValidateProject`，req:core/disk-format#artifacts-and-manifest）：
两份清单各查两项，都是「子代理会静默拿到比清单更薄的上下文」的形态；文本进同一个 `problems` 数组，不新增载荷键。

| 检查项 | 文本 |
|---|---|
| 坏行（不是 JSON 对象、没有 `file`/`path`） | 每清单一条：`<name> 有 N 行被跳过（格式坏了，没有生效）：第 k 行：<原因>；…` |
| `file` 指向不存在的文件 | 每条引用一条：`<name> 引用了不存在的文件：<file>（第 k 行）`——只查存在性（与 `doctor` 同一判据），不读内容 |

## 测试判据：断言退出码，不是断言输出形态 {#exit-code-test-criteria}

四个格子**逐格一条断言**——「有/无 problems」两态 × 「`--json`/文本」两形态：

| 格 | 断言 |
|---|---|
| 有 problems × `--json` | 退出码 **1**，且载荷完整（`ok:false` + problems 非空） |
| 有 problems × 文本 | 退出码 **1** |
| 无 problems × `--json` | 退出码 **0** |
| 无 problems × 文本 | 退出码 **0** |
| 缺任务引用 × 两种形态 | 退出码 **2**（`error-handling.md` 的三个断言点） |

**为什么必须逐格列全**：一组同族断言漏改时，只测其中一条（或只测一种形态）的测试
**必然全绿**——漏改的正是没被断言的那条。判据是「**同一份 problem 集合下两侧退出码
一致**」，不是「`--json` 能跑通」。断言点取退出码而不是输出形态，是因为输出形态是
载荷的**表现**，退出码才是**契约**——`cli-command-surface.md` 的「必测项与断言点」
一节把这条列为硬要求，同一条命令历史上恰好就是被它抓住的。

最后一行不是凑数：house rule 对**用法错**同样成立，`--json` 不能把「缺任务引用」从
2 降级成 1。它按 `error-handling.md` 的**三个断言点**逐个断言（`*UsageError`、
`App.Run` 退出码 2、用例跑在 **Cwd 无 `.specrune`** 的 App 上），第三条才是「顺序契约」
的判据——`requireRepo` 抢答时退出码是 1，用例照样跑完，只是拿到错的码。

## 不做 {#task-validate-not-done}

- 不改 `silentExit` 的语义（`core/internal/cli` 退出码映射第 7 条不变）；
- 不给 `task validate` 加新参数、新载荷字段（`ok` / `problems` 两个键维持原样）；
- 不动其他命令的退出码；
- **不改 CI 门禁范围**——PR 门禁跑的是 `task pr`（`lint` / Go 全量 / npm / 插件 / 构建），
  `task validate` 的退出码改动不需要为它新增步骤，不在本节范围。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景 {#task-validate-background}

`task validate` 的退出码语义**在本文件里从未被定义过**（`rg "validate" 需求规格
| rg "退出码"` 零命中）。但**别把它记成「没人要求过」**——2026-10-05 的全仓代码审计
（`44bc562`）已在 `.specrune/spec/core/cli-command-surface.md` 里把这条 house rule 列为
**必测项**（「凡有 `--json` 的命令，两侧退出码必须相同」），并点名 `task validate` 是反例。
定性因此是**已定义、已点名、尚未修**，不是契约缺位。本节做的事是：给需求规格补上号，
把 house rule 连同理由写全，并兑现它。

> 当时那两处表（「疑似缺陷」/「待裁决」）里已没有这一项：审计结论修完后被收掉了，
> 而本文附录还写着它在那里——引用别的文件的表，修完就要回来核一眼。

修复前 `taskValidate` 两条路径各写各的：文本侧返回 `&silentExit{code: 1}`，json 侧直接
`return a.printJSON(...)`——后者对「有 problems」也拿退出码 **0**。

同族的 `specs --check` 早有明文（req:consistency#check-command-surface：「发现悬空引用 = 1；干净 = 0；用法错误 = 2」），
代码里 `core/internal/cli/context.go` 的 `specsCheck` 两侧都返回 `silentExit`，且该函数
上方有一段注释把**理由**写下来了。**`specs --check` 是同族先例**——两条都是
闸门命令，同一仓库里一条两侧一致、一条只有一侧，不一致的那个没有理由。
