# 设计：写入规范时的矛盾检查与 supersedes 链

## 目标

把「新契约与既有契约是否冲突」这道检查放到**写入时**（`update-spec` 技能里一步可操作的检索 + 判定），
并约定被取代契约的**显式 supersedes 形态**，落进 requirements 层的写作规范。不做自动语义裁决。

## 现状证据（2026-10-10）

- `update-spec` 技能只有「Read the target file first — understand its structure, avoid duplicates」——
  是纪律、且只覆盖**同一文件内**的重复；**跨文件冲突无任何检查**。
- `specs --check`（req:consistency#spec-ref-check）只查**引用存在性**，不查内容；req:consistency#check-non-goals 明写
  「不校验引用的内容正确性（路径存在 ≠ 语义未过时）」。
- 取代关系已**自发**出现在正文里（`sessions-memory.md:157/302`、`task-lifecycle.md:434`），
  措辞各不相同（「已由本节取代」「已被 … 取代」），没有统一形态，也没有任何机器可读标记。

## 契约面

| 面 | 文件 | 判据 / 锚点 |
|---|---|---|
| 写入纪律 | `core/internal/trellis/assets/skills/specrune-update-spec/SKILL.md`（源）+ `.agents/skills/specrune-update-spec/SKILL.md`（安装副本，逐字节相同） | 新增「Search before you write」步，含可执行判定表 |
| 写作规范 | `.specrune/spec/requirements/index.md` 顶部 blockquote（锚点/引用约定所在处） | 检索命令 + supersedes 形态 |
| 契约块 | `.specrune/spec/requirements/write-time-conflict.md` `{#write-time-contract}` | R1/R2/R3、校验矩阵、非目标、守护 |
| 跨层指针 | `.specrune/spec/backend/index.md` `{#codespec-shape}` | 一行指向契约文件（backend 变体） |
| 闸门 | `core/internal/trellis/speccheck.go`（复用，不改代码） | 取代行是普通 `req:` 标记，由既有 anchor-ref 校验 |
| 守护 | `speccheck_test.go` 负例 + 技能↔规范一致性用例 | 见下 |

## 关键决策

### D1 写入前检索放在哪 —— `update-spec` 技能内，作为一个 Process 步骤

写入规范的动作本来就由该技能承载（Phase 3 步骤 3.2 点名它），把闸门加在同一个入口，用户/agent
不需要记第二条命令。检索用两层且都**可执行**：

- `rg -n '<token>' .specrune/spec/` —— 现行契约。
- `specrune session log --grep '<token>'` —— 历史裁决。

判定表把命中分三类，每类给**动作**而非提醒：同题同规=改指针/扩写（不另起块）、同题异规=**冲突，先裁决再写**、
同词异题=放行。

### D2 supersedes 显式形态 —— 复用 `req:` 标记，在块内写一行

- **新块内**：`取代：req:<file>#<slug>`（多个逗号分隔；跨层 `req:backend/<file>#<slug>`）。
- **旧块**：改成指向新块的 `req:` 指针，或顶部加墓碑行
  `> 已被 req:<file>#<slug> 取代（YYYY-MM-DD）；正文保留为历史。`。

复用既有 `req:` 锚点形态的理由：它已经是机器可读标记，`specs --check` 的 anchor-ref 校验**免费**
给出「死指针拦截」——取代行指向不存在的锚点即退 1，零新增解析代码。

### D3 闸门校验范围 —— 只校验「目标存在」，不校验「链的语义」

| 校验 | 做不做 | 谁 |
|---|---|---|
| 取代行 / 墓碑的 `req:<file>#<slug>` 指向的锚点存在 | **做** | 既有 anchor-ref 校验（req:consistency#spec-ref-check） |
| 两份现行描述语义冲突 | 不做 | 写入时 R1/R2（人/agent），不进 CI |
| 链互指 / 成环 / 主张为真 | 不做 | 见「非目标」：需跨块全局或语义裁决，正是本机制刻意不做 |

「不做的部分」在契约块的非目标节写明**为什么**，避免「声明了但没人查」。

### D4 文档落点 —— requirements/index.md（写作规范）+ consistency.md（契约块）

prd 要求落进 `requirements/index.md` 或 `backend/index.md` 的写作规范。选前者：`{-#slug}` / `req:` 的
写作约定本就在 `requirements/index.md` 顶部 blockquote，supersedes 形态是同一族约定，归此处。
细节契约单列成 consistency.md 的 `{#write-time-conflict-check}` 块（可被 `req:` 引用）。
backend 层加一行指针，因为 code-spec 主要写在 backend 层。

### D5 守护 —— 技能副本守卫（既有）+ 取代行负例（新增）+ 技能↔规范一致性（新增）

- `speccheck_gate_test.go` 的 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 自动锁
  `.agents/skills/**` 与嵌入源逐字节一致（改技能必须同步副本）。
- 负例：夹具里 `取代：req:<file>#<slug>` 指向不存在的锚点必须报 anchor-ref。
- 技能↔规范一致性：断言技能源含检索步骤 + 取代形态 + 契约锚点，且 requirements 层含该锚点。

## 备选方案

**A. supersedes 记在 `decisions/`（归档时自动抽取的链）**
否决。`decisions/` 是**归档时从 design.md 投影**的历史文档，与「当前正文里这条契约被谁取代」不是一回事：
读者在正文里遇到旧块时，需要就地知道它被谁取代，而不是去翻任务记录。且 decisions/ 对 path-ref/anchor-ref
豁免（历史文档），无法承担「死指针拦截」。代价：正文多一行，但换来可就地审计。

**B. 新增取代专用闸门类别（解析 `取代：` 前缀，校验互指/成环）**
否决。这是本机制**刻意不做**的语义裁决的前置——一旦闸门认「取代」这个语义，就会要求它判断「边是否该存在」，
滑向 LLM 判断，与 prd「不做自动语义裁决」冲突。而且互指/成环是全局图分析，误报代价高。
代价：接受「取代主张本身不为真时无人机械检查」——由写入时的检索与人工评审兜底（见契约非目标）。

**C. 只改技能、不落规范**
否决。技能是纪律（模型可能不加载、措辞会漂移），规范是权威。prd 验收明确要求形态落进写作规范。

**D. 新增独立 slash 命令 / 新的 `spec check` 子命令做检索**
否决。检索是 `rg` + `session log` 的组合，包一层命令不增加能力，只增加一个要长期维护的面；
且写入入口已是 `update-spec` 技能，包命令会让「先检索」与「写入」两个动作分家，正是写时闸门要避免的。

**E. 把 supersedes 做成 `supersedes.json` 之类的独立数据结构**
否决。引入第二份真值，必然与正文漂移；正文本身才是权威，形态应内嵌于正文。

## 待 design 定项的裁决（最保守、最贴合规范）

- prd「例如块内一行…或 decisions/ 里的链」→ 选**块内一行**（备选 A 的理由）。
- prd「明确闸门是否需要校验」→ **只校验目标存在**（复用既有机制），语义不校验并写明理由。
- prd「用一件真实的小改动试跑」→ 试跑见 `research/00-trial-run.md`：以「给 `specs --check`
  加语义过期检测」这一真实候选改动为输入，检索命中 req:consistency#check-non-goals，闸门**拦下**。

## 试跑结果（摘要，详见 research/00-trial-run.md）

| 输入 | 检索 | 命中 | 结论 |
|---|---|---|---|
| 「给 `specs --check` 加语义过期检测」 | `rg '语义\|过时' requirements/consistency.md` | `{#check-non-goals}`：「不校验引用的内容正确性」 | **冲突，拦下**：必须显式取代该非目标，否则不得写 |
| 本次改动本身（supersedes 形态） | `rg '取代：\|supersedes' spec/` | 无既有契约；只有零散自发措辞 | 无冲突，放行 |

## 不在范围

- 不做矛盾的**自动**语义裁决（LLM 判断，不进 CI）——prd 明示。
- 不改 `speccheck.go` 的检查逻辑（只复用既有 anchor-ref）。
