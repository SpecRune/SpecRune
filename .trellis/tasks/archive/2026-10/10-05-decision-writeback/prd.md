# PRD：归档时把决策回写进 `decisions/` 分区（兑现 #597）

## Goal 与价值

上游缺陷 **#597「任务归档后知识丢失」**：`task archive` 把任务连同 `design.md` 一起搬进
`archive/YYYY-MM/`，决策的「为什么」与「否决了什么」从此不在任何被检索的规范树里——
`specrune specs` 看不见它，子代理的 check 上下文也不会带上它。归档这个动作本身在销毁知识。

本任务让归档**顺带留痕**：从 `design.md` 提取决策段与备选段，回写进
`.trellis/spec/<pkg>/<layer>/decisions/`，使取舍进入规范树、被 `specrune specs` 发现、
被后续任务的 `add-context` 引用。

对应已登记待办：`docs/需求规格.md:356`（属 **§7 上游缺陷的正面修复清单**，`:343`）；
`docs/功能对比-与上游Trellis.md:256` 标「#597 未真正闭环」。**两处现在都以为功能存在，
实际已随 2026-10-03 的 re-clone 丢失。**

## 背景：这是重做，不是新建

原实现于 2026-10-02/03 作为任务 `10-03-spec-hygiene-enhancement` 的子任务 C 落地，
commit `02722b4 feat(spec): 归档时把决策提取回写进 decisions/ 分区（兑现 #597）`。
该分支共 8 个提交（含子任务 A/B/D/E），**从未 push**；2026-10-03 21:49 仓库目录被删并
重新 clone（reflog 最早一条即该 clone），分支连同任务工件一并消失。

已核实不可恢复：

| 项 | 状态 |
|---|---|
| 8 个 commit 对象 | `git cat-file -t 02722b4` → `Not a valid object name` |
| 远端 | `git ls-remote --heads origin` 仅 `master` |
| `core/internal/trellis/decisionrecord.go` | 全盘 0 命中 |
| `.trellis/spec/*/decisions/` | 不存在 |
| `prd.md` / `design.md` / `retrospective.md` | 在已删目录内 |

**可恢复的是契约**：完整实现指令存于 host 会话日志（`specrune mem`，会话
`ses_f00f3436`「Implement sub-task C archive decision writeback」的调度 prompt 含 C1–C5
逐项要求），规划与 6 条 Key Decisions 存于 `ses_f015bca0`。本 PRD 即据其重建。

## Requirements

### R1 决策提取器

新建 `core/internal/trellis/decisionrecord.go`：

- `extractDecision(taskDir)` 读该任务的 `design.md`，抽取**决策段**与**备选段**。
- 备选段章节名识别规则见 **R5 阻塞项**（原实现复用子任务 B 导出的
  `trellis.AlternativesHeadings`，该符号已随 B 一起丢失）。
- 无备选段时返回明确的「无备选段」信号，调用方跳过回写并记 `Warnings`，
  **不阻断归档**（原裁决 D4：归档是更重要的动作，摘要写不进去不该把任务卡在活跃态）。

### R2 层推断

同文件内 `inferLayer(taskDir)`：

- 读 `implement.jsonl` + `check.jsonl`，用既有 `ReadContextFile`（`task.go:396`）与
  `RealEntries`（`ops.go:63`）。
- **只筛 `.trellis/spec/` 前缀的条目**。实测 `file` 字段有四类异质取值：spec 文件、
  `docs/需求规格.md`、任务内 `research/*.md`、任务自身 `prd.md`。不筛会把
  `docs/需求规格.md` 算成 spec 引用。
- 归一化必须与 `ContainsContextEntry`（`ops.go:58`）同款：
  `filepath.ToSlash(strings.TrimSpace(file))`，否则漏配。
- 取计数最多的层；**并列时取字典序首**（保证两次运行可 diff）。
- 零命中 → 降级落点 + 记 `Warnings`。**不依赖 `task.json` 的 `package` 键**——实测
  46 个 task.json 无一有该键（原裁决 D6：层路由按 manifest 推断 + 诚实降级）。

### R3 接入 archive，插入点零副作用

`ArchiveTask`（`core/internal/trellis/store.go:902`）内插在
`validateBranchMetadata` 通过之后（`:941`）、`data["status"] = ...` 之前（`:951`）：

- 该处代码注释已标明是「在任何变更之前」的关口，其前的拒绝都是零副作用的。回写是
  **有副作用的写盘动作**，必须排在所有硬校验之后，否则一次被拒绝的归档会留下孤儿文件。
- 回写失败只进 `res.Warnings`，归档继续。

### R4 自动提交必须带上新文件

`autoCommitArchive`（`store.go:1107`）用显式 pathspec 提交，新文件不在列表里就只留在
工作区，与「代码和笔记一起落盘」相悖。须把生成的 decisions 文件追加进提交范围。

> 注：原指令提到的 `addPaths` 符号在当前代码中不存在，需按 `autoCommitArchive` 现有
> 写法落地。

### R5 决策留痕的**输入保证**（子任务 B，与 C 成对）

无 B 则 C 恒为零产出（见下方「已裁决」）。B 有三件事：

**B1 定别名。** 备选章节名定为**恰好两个别名**：`## 备选方案` 与
`## Alternatives considered`。

> 原实测依据：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却各写各的
> （`2. 权衡记录`、`取舍`、`权威约束 / 取舍`、`关键决策与权衡`、`权衡与回滚`、
> `已知风险 / 取舍`）——所以必须立一个共同锚点，而不是放宽匹配。

登记进 `docs/需求规格.md` 新节（§N 只追加不重排；本节含 36.1 两个别名 /
只查活跃任务 / 执法点三小节）。

**B2 检查与执法点。**

1. `core/internal/trellis/ops.go` 的 `ValidateProject` 加一条：**design.md 存在但没有
   备选章节 → append problem**。
2. **只查活跃任务**——`.trellis/tasks/archive/` 下的 design.md 一律豁免。理由：为一个月前
   的决策补写「当时否掉了什么」就是编造，违反本仓已有的诚实降级纪律。
3. `specrune task start` 加**前置拒绝**，与现有「清单为空拒绝激活」并列，
   **不提供旁路 flag**（已裁决）：workflow.md 的纪律是「Add `design.md` when there is a
   real technical decision to make」——没有技术决策的任务根本不该有 design.md，
   所以「有 design.md 就必须有备选章节」不存在需要旁路的合法状态。
   拒绝点须插在上下文清单闸门之后、`if contextKey == ""` 降级分支之前，即
   `StartTask` 首个写操作（`SetActiveTask`）之前——此前全是只读，保证零副作用。

**章节判据。** ATX 标题 `##` 起（2 级）；剥掉开头章节编号（`## 6. 备选方案` 也认）；
标题正文与别名相等；英文别名大小写不敏感。**放宽只在这两处**——本仓 design.md 一律
带章节编号，硬要求 `## 备选方案` 会把自家写法判红，那是会让人立刻学会绕过的误报。

**problem 文案**（`ValidateProject` 与 `StartTask` 共用同一句，由
`designAlternativesProblem` 返回）：

```
design.md 缺少备选方案章节（## 备选方案 / ## Alternatives considered）——只写结论等于把决策成本推给下一个会读
```

`task start` 在其后接三行修复指引：解释「有 design.md 说明有真实技术决策；只写结论，
下一个会话只能看到做了什么，看不到为什么不是别的做法」，并给出 `修复:` 加章节 +
`校验: specrune task validate <ref>`。

**「活跃任务」判定**复用 `IsWithinTasksDir`——它已是 `ArchiveTask` 判定「这是活跃任务
不是归档」的同一落点。已知与 `IterActiveTasks` 有一处细微分歧：后者额外要求
`task.json` 存在，前者不要求，即一个躺在 `.trellis/tasks/` 下、有 design.md 但没有
task.json 的畸形目录会被检查。**裁决：不另造第二套定义，接受该分歧**——收紧到
「必须有 task.json」虽是一行，但会让这道门在畸形目录上静默失效。

### R6 顺带修一个削弱本门报告面的既有缺陷

`specrune task validate <裸 slug>` **静默通过**：`ValidateProject` 走 `ResolveTaskRef`，
裸名只是 `.trellis/tasks/<name>` 字面拼接，不走 `ResolveTaskDir`/`FindTaskByName`
的后缀匹配；传 `my-task` 会去校验一个不存在的路径，`LoadTask` 返回 `(nil, nil)` 被当成
「没问题」。

**纳入范围的理由**：R5-B 的 `task start` 拒绝文案明确把用户导向
`specrune task validate <ref>`。一个对拼错名字恒绿的校验器不是校验器——留着这个洞，
新门的报错指给用户一条死路。**一个对拼错任务名恒绿的校验器不是校验器。**

### R7 文档

- `docs/需求规格.md` **§7** 表的 #597 行：在「本方案对策」单元格内**追加行内标记**
  `**已兑现（2026-10-05，§42）**`，沿用 §8:374 的既有形态（`~~x~~ **已消解（日期，§N）**`）。
  **不加状态列、不改表结构**——§7 全表 14 行无状态列，这是该表的既有形态；§8 与 §9 的
  完成标记也一律写进单元格而非新开列。
  > **已否决**：给 §7 加「状态」列并回填全部 14 行。理由：那要逐条审计每行的真实实现状态
  > （#511 静默覆盖、#573 零条目门控、#503 探活、#595 幂等等多处需逐条取证），工作量与
  > 争议远超「重做 C+B」，且本身该开独立任务。**残留代价已知并接受**：§7 其余 13 行仍无
  > 状态区分，「已实现」与「仅登记」读起来一样。
- `docs/需求规格.md` 追加 **§41**（B：两个别名 / 只查活跃任务 / 执法点）与 **§42**
  （C：归档回写契约）。§N 只追加不重排——实测最大节号为 40（`:3026`），1–40 连续无空洞。
- `docs/功能对比-与上游Trellis.md:256` 的「#597 未真正闭环」同步改口。
- `.trellis/spec/backend/disk-format.md` §1 目录布局：把 `decisions/` 分区列进去。
  > 原指令还要求「同批改口 §6.1 的『尚未落地』声明」——**该声明已不存在**。disk-format.md
  > 在 v0.4.0 / v0.4.3 两轮重写中已整体换血，现文既无 `decisions/` 提及也无「尚未落地」。
  > 本任务按当前文本改写，不套用旧指令。
- `.trellis/workflow.md` Phase 3，以及**两份生成模板**（`scaffold.go` native /
  `workflowtemplates.go` tdd）里对应的 Phase 3 段落——三处都要同步，否则新项目行为不一致。

## 已确认的事实（当前代码状态，2026-10-05 实测）

| 事实 | 位置 | 影响 |
|---|---|---|
| `AlternativesHeadings` 不存在 | 全 `internal/trellis/*.go` 0 命中 | 子任务 B 也丢了，R1 的复用前提不成立 → 由 R5-B1 重建 |
| **全仓无任何写 design.md 的代码** | `FileDesign` 全仓仅 3 处引用：`context.go:630`、`task.go:175`、`task.go:348`，全是读 | `scaffold.go:188-200` 是**生成 workflow.md 的模板正文**（说明文字），不是模板文件。**无模板可改**——B1 缩为「规格登记 + `task start` 设门」 |
| 归档任务的 design.md 章节名任意 | 抽样 3 篇：`## 架构前后对比`、`## 兼容性契约`、`## 权衡`、`## 2. 前端（web/src）`… | 原契约的严格标题匹配**命中率为 0** |
| `ArchiveTask` 插入点仍有效 | `store.go:941` → `:951` | R3 可原样落地 |
| `task start` 零副作用拒绝关口 | `store.go:707-722`（`if !allowEmptyContext`）；`:733` `recordStartState` / `:736` `RunTaskHooks` / `:743` `SetActiveTask` 全部在其后 | R5-B2.3 的新门插在此处即继承零副作用。CLI 层 `task.go:237-290` 只做 flag/仓库根/会话身份/渲染，无判定 |
| `archive/` 豁免**已内建** | `IsWithinTasksDir`（`store.go:255-268`） | R5-B2.2 **零代码**——不需新增判断 |
| `autoCommitArchive` 的 pathspec 可承载 spec 路径 | `paths` 初值 `store.go:1120-1127` 是普通 `[]string`；`addPaths`（`:1133`）只是存在性过滤 | R4 可行：在 `:1127` 后 append。`.trellis/tasks/` 前缀只存在于 `modifiedChildren` 循环（`:1125`）内 |
| `decisions/<name>.md` 层推导**不失真** | `spec.go:58-65`：5 段走 else 分支 → `Layer="backend"`、`Package=""`，与同层兄弟文件一致 | 已实测，非假设。off-by-one 对本功能无害（但 4 段的既有文件 Package 仍全空，属遗留项） |
| `disk-format.md` 无 `decisions/` 提及、无「尚未落地」 | 全文 0 命中 | R7 按当前文本改写 |
| `speccheck.go` 只有三类检查 | `:23-25` `index-ref` / `path-ref` / `section-ref`；`path-ref` 判定 `:116-118` | 子任务 A（叙事检查 + 接 CI）**也丢了**；若日后重做 A，`decisions/` 需目录级豁免（其内容按定义就是历史叙事） |
| 需求规格最大节号 = 40，1–40 无空洞 | `:3026` | 新节为 §41（B）与 §42（C） |

## 已裁决：范围为 C+B 恢复成对（Jia Sui，2026-10-05）

**原样照搬 C 的严格标题匹配，本仓将产出零个文件。** 因为：

1. 抽取器的输入是「有可识别备选段的 design.md」；
2. 无任何模板或门禁要求 design.md 有该章节（B 已丢）；
3. 现有归档任务的 design.md 无一使用两个约定别名。

即：交付一个永不生效的静默功能。这不是实现细节，是「做出来有没有用」的范围问题。

**裁决：把 B 一并重做，恢复原设计里的成对关系。** B 的输入保证使 C 的产出成为常态而非
侥幸。代价是 `task start` 多一条拒绝理由（UX 变更），工作量从一个子任务变两个——
用户已知并接受。

被否决的三个替代方案：

| 方案 | 否决理由 |
|---|---|
| 只做 C，模板写明该章节 | 无牙齿。本仓自己的 design.md 也没照做，历史上零遵守率。约定靠提示词约束，正是 `docs/功能对比-与上游Trellis.md:300` 批评上游 #597「不是机制约束」的同一形态 |
| 只做 C，多标题模糊匹配 | 启发式会腐烂、静默漏配；「决策段」边界同样变模糊，规范树里混入质量不齐的文件 |
| 只做 C，严格照搬原契约 | 交付静默失效的功能，而 #597 会在规格里被标成已兑现——等于把一条假账销掉 |

## Out of Scope

- 子任务 A（spec 正文禁历史叙事检查 + 接进 CI）——独立子任务，本次不做。
  但需在 design.md 记录：若 A 日后落地，`decisions/` 必须目录级豁免。
- 子任务 D（取代指针纪律 + triage 清单）、E（规范引用权重视图）——与本任务无关。
- 修 `LoadSpecFile` 的 off-by-one——原任务已判定「修它等于改所有用户可见的 `SpecEntry`
  语义」，超出范围。作为遗留项记录。
- 回溯历史：不给已归档任务补写决策。原裁决 D3——为一个月前的决策补写「当时否掉了什么」
  是编造。
- 交互式决策录入（`/note` 式命令）——原任务 Out of Scope 的核心一条：任务目录 +
  spec 树已覆盖「决定留痕」，再加一套并行结构等于制造第二真相源。

## Acceptance Criteria

### B 侧（输入保证）

1. `ValidateProject` 对「有 design.md 但无备选段」产出 1 条 problem，文案与 R5-B2 逐字一致。
2. 反例三则缺一不可：① `## 备选方案` → 零 problem；②
   `## Alternatives considered`（含大小写变体、带章节编号如 `## 6. 备选方案`）→ 零 problem；
   ③ **根本没有 design.md** → 零 problem（PRD-only 轻量任务完全合法）。
3. `archive/` 下的 design.md 两侧（`validate` 与 `start`）均豁免。
4. `task start` 被新门拒绝时**零副作用**：`status` 仍是 `planning`、`branch` 仍为 `null`、
   `SessionsDir` 为空——CLI 层测试直接断言这三项。
5. `specrune task validate <裸 slug>` 不再对不存在的任务静默通过（R6）。

### C 侧（留痕）

6. 提取器：有备选段 → 抽出决策段与备选段内容；无备选段 → 返回明确信号。
7. 层推断：正常命中 / 零命中降级 + `Warnings` / 并列取字典序 / **四类异质 `file`
   取值不被误判**（spec 文件、`docs/需求规格.md`、任务内 `research/*.md`、任务自身 `prd.md`）。
8. `ArchiveTask` 级：归档一个符合条件（有 design.md + 备选段）的任务 → 生成 decisions
   文件、内容来自任务工件、且**进了 commit pathspec**。
9. 反例：归档一个无备选段的任务 → **零文件** + 一条 `Warnings` + **归档仍然成功**、
   任务确实移入 `archive/`。

### 全局

10. `cd core && go test ./... -count=1` 全绿；`gofmt -l .` 空；`go vet ./...` 干净；
    根 `task lint` 零告警。
11. `go run ./cmd/specrune specs --check` **本任务新增悬空数 = 0**。
    > 基线实测：**25 条**（本 worktree HEAD `087ea8f`，退出码 1，2026-10-05 用
    > `git stash -u` 前后对比测得）。计数只随两件事变：`.trellis/spec/` 下 `.md` 的
    > 数量（未提交的 decisions 文件就会改它），以及 `docs/需求规格.md` 在不在
    > （它 gate 掉全部 `section-ref` 检查）。**别拿「数字变了」当环境噪声放过真实回归
    > ——要看的是新增项。** 绝大多数条目是形态占位符
    > （`archive/<YYYY-MM>/`、`<id>.json`、`internal/daemon/`）与守护进程/console 删除后的
    > 遗留（`platform/dirs.go`、`ipc/jsonrpc.go`）。**退出码 0 在本任务范围外不可达**——
    > 归零那些要逐条辨「占位符 / 误写 / 真缺失」，是独立工作。
    > 这些悬空不进 CI：`gate` job 只跑 `task test` / `task lint` / `task build`，
    > `specs --check` 从未被接进去（子任务 A 曾发现此事，A 亦已丢失）。故基线红不阻塞交付。
12. 文档：`docs/需求规格.md` 追加 §41（B）与 §42（C）；§7 的 #597 行带行内标记
    `**已兑现（2026-10-05，§42）**`；`功能对比-与上游Trellis.md:256` 同步改口；
    `disk-format.md` §1 含 `decisions/` 分区；`workflow.md` 与两份生成模板
    （native / tdd）的 Phase 3 均说明留痕已自动化。

## Key Decisions

| # | 决定 | 理由 |
|---|---|---|
| D1 | 需求规格不扩 R 范围 | 兑现已登记待办不是新范围；§N 只追加 |
| D2 | 落点新建 `decisions/` 分区，**不**复活 `.agents/notes/` | `.agents/notes/` 2026-09-26 已随目录删除消失且从未入库；notes 是第三载体，会制造第二真相源 |
| D3 | 不回溯历史 | 补写「当时否掉了什么」是编造 |
| D4 | 回写自动执行、失败进 `Warnings` 不阻断归档 | 归档是更重要的动作 |
| D5 | 层路由按 manifest 推断 + 诚实降级，不用 `task.json.package` | 该字段 46/46 全空 |
| D6 | 插入点排在所有硬校验之后 | 有副作用的写盘不得早于零副作用的拒绝关口 |
| **D7** | **范围含 B，恢复 C+B 成对** | C 单独重做恒为零产出（见「已裁决」）；B 是 C 的输入保证 |
| **D8** | 备选章节**只认两个别名**，判据仅放宽章节编号前缀与英文大小写 | 立共同锚点而非放宽匹配；再多认一种写法就回到「标题各写各的」原点 |
| **D9** | `task start` 的新门**不提供旁路 flag** | 没有技术决策的任务不该有 design.md，故「有 design.md 缺备选段」不存在需旁路的合法状态 |
| **D10** | 「活跃任务」复用 `IsWithinTasksDir`，接受与 `IterActiveTasks` 的 task.json 分歧 | 不另造第二套定义；收紧会让这道门在畸形目录上静默失效 |
| **D11** | 纳入 `task validate` 裸 slug 恒绿缺陷 | 新门的报错把用户导向 `task validate`，留着这个洞等于指给用户一条死路 |
| **D12** | §7 兑现用**单元格内行内标记**，不加状态列、不回填其余 13 行 | §7 全表 14 行无状态列，这是该表的既有形态；§8:374 / §9:392 的完成标记同样写进单元格。回填 14 行需逐条审计真实实现状态，是独立任务 |

## Risks

| 风险 | 缓解 |
|---|---|
| **功能静默失效**——若只做 C，抽取器无输入 | **已由 D7 消除**：范围含 B，`task start` 设门保证新任务的 design.md 必有备选段。剩余风险收窄为「存量 design.md 标题不合规不会被回溯」（D3 裁决，不回溯） |
| `ArchiveTask` 分支测试覆盖薄——这是本任务改动最重的语义 | 本次核心交付物就是这批单测（原分支从零单测到 13 个用例） |
| 自动提交范围扩大，可能把无关文件卷进归档提交 | R4 须精确追加单个新文件，不放宽既有 pathspec |
| decisions 文件可能触发 `specs --check` 的 `path-ref` 误报 | 原任务已踩过：正文把概念名写成反引号代码跨度，检查器合理判红。生成器须避免在正文里产生不存在的反引号路径 |
| 若日后重做子任务 A，`decisions/` 内容按定义即历史叙事 | 记入 design.md：A 落地时须加目录级豁免 |

## 开放问题

无。R5 已由 D7 裁决（原「阻塞问题」转为「已裁决」），其余条款均可照搬原契约。

## 已知局限（不在本次范围）

- **围栏内的 `## 备选方案` 会被算作合规**。R5-B2 的章节扫描不做代码围栏状态机。
  `speccheck.go` 里已有一份（那是子任务 A 的产物），复制一份等于制造「两份实现都
  没有明显错误」的那类分歧。方向上安全——它只会让门放过一节，而不是拦下一次合法启动。
- **`decisions/` 与未来的叙事检查冲突**：子任务 A 若日后重做，其「spec 正文禁历史
  叙事」检查必须给 `decisions/` 加**目录级**豁免（该分区按定义存的就是「原来用 X、
  现在用 Y」这类变更叙事）。本次不做 A，但此约束须留在 `design.md` 里。
