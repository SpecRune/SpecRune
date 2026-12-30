# 写入时的契约冲突检查与 supersedes 链

> 覆盖「写规范时」的纪律：新契约与既有契约是否冲突，在**写入时**判定并留痕，而不是事后清扫。
> 执行入口（检索命令 + 判定表 + 取代形态）压在 `index.md` 的写作规范里，本文是展开的契约。
>
> 闸门只校验取代行的**目标存在**（复用 anchor-ref），语义冲突不进 CI——理由见
> req:consistency#check-non-goals 与本文「非目标」。

## 目标 {#write-time-goal}

把「新契约和既有契约是否冲突」从**事后清扫**挪到**写入时**。旧形态（§N 只追加不重排 +
墓碑靠人补）的代价是顶部一长串修订记录，而且会漏：同一契约在两个主题文件里各说各话，
没有任何机制看得见——req:consistency#spec-ref-check 只查引用存在性，不查内容。

机制只保证「**检索过 + 留了痕**」，不保证「判对了」。语义裁决是人 / agent 写入时的判断，
不进 CI。

验证：人工审阅（目标声明，不可机械判定）。

## 契约 {#write-time-contract}

**R1 写入前检索两层，命令可执行**

新增或修改 `.specrune/spec/**` 契约块前，用两层检索找同一契约的既有描述：

| 面 | 命令 | 找什么 |
|---|---|---|
| 当前契约 | `rg -n '<token>' .specrune/spec/` | 同一契约的现行描述 |
| 历史裁决 | `specrune session log --grep '<token>'` | 这个契约当初怎么定的 |

`<token>` 是待写契约的识别词：命令 / 旗标 / 环境变量 / 文件路径 / 函数名，以及打算用的
`{#slug}`。找不到就说明**在哪里找过了**，不写一句空的「已检索」。

**R2 逐条判定（判据即动作）**

| 命中形态 | 判定 | 处置 |
|---|---|---|
| 同题、同规 | 重复 | **不另起一块**：扩写既有块，或加一行 `req:` 指针 |
| 同题、异规 | **冲突** | **先裁决再写**：定哪一份权威，把败方改成 `req:` 指针或标废弃，在新块留取代行。绝不留下两条现行描述 |
| 同词、异题（两处语境互不相干） | 非冲突 | 放行 |
| 同词、同域两义（同一 seam 两侧各指一个实体） | **漂移** | **归一**：两侧各起一个名字，在各自归属的文件写 `{#term-<word>}` 块，`Avoid` 行互列对方拼法 |
| 同概念、异名（一个实体两个拼法） | **漂移** | **归一**：写成 `{#term-<word>}` 块，`Avoid` 行列出要禁用的拼法；他处改用这一个名字 |

**R3 supersedes 的显式形态**

### 术语块与词表 {#naming-drift}

一个概念有两种拼法时，写成普通 spec 块：标题加 `{#term-<word>}` 锚点，块内一行
**避用**（`Avoid`）列出要禁用的拼法；写在哪、怎么写见
`specrune-update-spec/references/code-spec-shape.md`。

触发权在 agent，不在用户：阅读、实现或评审中一遇到漂移（同概念异名，或同词跨 seam
两义）就记下来——主会话当场写块，子代理报告给主会话——不等用户点名，也不等收尾的
spec 更新检查点。`before-dev` 用 `--terms` 对齐已有拼法，`review` 的命名漂移项记
`Promote:` 候选，`update-spec` 与收尾步骤负责落块；只有一种拼法的词不建块。

词表由 `specrune specs --terms` 派生（只读投影，与 `specs --check` 共用标题/锚点解析，
围栏内的示例不计入）。它保证的是**随时可查**，不是**会被查**：机制防的是已列别名的再次
使用，不负责发现新别名；`--terms` 读 `.specrune/spec/` 整棵树（含 `guides/`），
但 commit message、代码注释、spec 树之外的文档不在其内；`term-` 是约定前缀，不是保留命名空间。

验证：go test ./internal/cli（`specs --terms` 投影与围栏排除断言）。

新块取代旧块时：

- **新块内**写一行 `取代：req:<file>#<slug>`（多个用逗号分隔；跨层写
  `req:<layer>/<file>#<slug>`）。
- **旧块**：改成指向新块的 `req:` 指针，或在其正文顶部加一行
  `> 已被 req:<file>#<slug> 取代（YYYY-MM-DD）；正文保留为历史。`。

形态取「块内一行 + 旧块墓碑」而非外挂数据结构：正文本身是权威，取代关系必须**就地**可读。

验证：go test ./internal/specrune（`TestSpecCheckGateWriteTimeConflictConventionMatchesSkill`）。

## 校验与错误矩阵 {#write-time-validation}

| 条件 | 结果 | 谁负责发现 |
|---|---|---|
| 取代行 / 墓碑的 `req:<file>#<slug>` 指向不存在的锚点 | `specs --check` 报 `anchor-ref`，退出码 1 | req:consistency#spec-ref-check（既有机制；取代行是普通 `req:` 标记） |
| 同一契约两处现行描述（语义冲突） | **不报**——无机械判据 | 写入时的 R1/R2（人 / agent 判断），不进 CI |

**闸门只校验取代链的「目标存在」，不校验「链的语义」（互指、成环、主张是否为真）。**
取代行的形态刻意复用既有 `req:` 标记：它已是机器可读的，复用它等于零新增解析代码即获得
「死指针拦截」——这落在 req:consistency#check-scope-classes 的 anchor-ref 校验面上，
不新增闸门类别。链的语义需要跨块全局分析或语义裁决，见「非目标」。

验证：go test ./internal/specrune（取代行 anchor-ref 正负例断言）。

## 非目标 {#write-time-non-goals}

- **不做矛盾的自动语义裁决**（LLM 判断，不进 CI）。机制只保证检索过、留了痕。
- 不新增取代专用的闸门类别：取代行的校验复用 `anchor-ref`
  （req:consistency#check-scope-classes）。
- 不强制取代链互指，也不做成环检测——那需要判断「这条取代边是否该存在」，属语义层；
  与「闸门只查存在性」的立场（req:consistency#check-non-goals）一致。

验证：人工审阅（边界声明，不可机械判定）。

## 守护机制 {#write-time-guard}

- **取代行负例**：`core/internal/specrune/speccheck_test.go` 的
  `TestSupersedesLineAnchorIsChecked`——夹具里 `取代：req:<file>#<slug>` 指向不存在的锚点
  必须报 `anchor-ref`，指向存在的不得报（负例 + 正例）。
- **技能 ↔ 规范一致**：`core/internal/specrune/speccheck_gate_test.go` 的
  `TestSpecCheckGateWriteTimeConflictConventionMatchesSkill` 断言 update-spec 技能源含
  写入前检索步骤（`session log --grep`）与 `取代：` 形态，且本文件真实含
  `{#write-time-contract}`、`{#write-time-non-goals}` 等锚点与检索命令。
- **技能副本一致**：同文件的 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 锁
  `.agents/skills/**` 与嵌入源逐字节一致（改技能必须同步安装副本）。

验证：go test ./internal/specrune（`TestSupersedesLineAnchorIsChecked`、`TestSpecCheckGateWriteTimeConflictConventionMatchesSkill`、`TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`）。
