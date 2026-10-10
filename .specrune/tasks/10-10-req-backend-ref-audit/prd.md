# backend 引用归属审计与锚点形态

> 父任务 `10-10-spec-doc-split-stable-anchors` 的子任务④。
> 基线 = `feat/req-backend-pointers`（子③，叠在已合入的 #19 之上）。

## Goal

修正子② 引入的**误映射**：backend 规范里「无限定裸 `§N`」有相当一部分指**本文件或其它
backend 规范的编号节**，却被机械映射成了行为规格锚点。逐条重判归属并修正；同时定下
backend 内部引用的锚点形态，让这类引用也**可机械校验**（否则本次修好的漂移还会再长回来）。

## 已确证事实（证据）

| 事实 | 证据 |
|---|---|
| 被改写的「无限定裸 `§N`」规模 | backend 规范里 **35 处**（`git diff db769b4 84fd3f8 -U0 -- .specrune/spec/backend`） |
| 已确证的自引用误映射 | `cli-command-surface §3 退出码全表`×4、`ui-guidelines §3 降级矩阵`、`memory-guidelines §3 必需列`、`jscompat-primitives §3 时区分叉`×2、`decision-writeback §3 不变式`、`cli-command-surface §2 降级矩阵`、`core/internal/cli/context.go:228` |
| 闸门为何抓不到 | 锚点都能解析，错的只是语义——§12.5「分类而非隐藏」策略的盲区 |
| backend 有无锚点 | **没有任何 `{#slug}`**（只有 `index.md` 一处）→ 设计承诺的 `req:backend/<file>#<slug>` 目前无目标 |
| backend 节标题带编号 | 如 `## 3. 退出码映射全表`，所以「本文件 §3」在散文里可读 |

## Requirements

- **R1 逐条重判**：35 处无限定裸 `§N` 全部定性——本文件 / 其它 backend 规范 / 行为规格 / 其它文档。
- **R2 判定留痕**：每处记录判定与依据（上下文名词 ↔ 目标节标题），逐条可复核。
- **R3 只修引用**：不动行为契约内容。
- **R4 冻结**：`.specrune/spec/**/decisions/**`、`.specrune/sessions/**` 零改动。
- **R5 锚点形态**：定下 backend 内部引用的形态（见 design.md），并让闸门能校验它。

## Acceptance Criteria

- [ ] 35 处逐条有判定记录；误映射**全部**修正
- [ ] 修正后的引用指向**内容相符**的目标（抽验可复核）
- [ ] backend 内部引用形态统一，且**纳入闸门校验**（不再有不可校验的裸 `§N` 引用）
- [ ] `task test` 全绿、`specs --check` 退出码 0；backend 文件 ≤ 32768 B
- [ ] 冻结面 `git diff` 零改动

## 待决

- **Q1 backend 内部引用的锚点形态**：见 design.md §备选方案。

## 执行裁决（2026-10-10，实现后）

| # | 事项 | 裁决 |
|---|---|---|
| 1 | 集合规模：`implement.md` §0 的枚举命令得 35，实现者按 UTF-8 全量判定得 57–59 | **接受实现者的全量口径**。我的命令对编码敏感、少算约 22 行；验收改用「总删除行 / 含 `§数字` / 含『需求规格』」三个 `rg -c` 计数对账（实测 139 / 134 / 77） |
| 2 | 第 6 项（`cli-command-surface:59`「§2 的降级矩阵」）归属 | **接受 (c)** → `req:backend/ui-guidelines#degradation-matrix`（内容唯一匹配）。号不符（`§2` vs 目标 §3）已在判定表标注，属原文松散写法 |
| 3 | 第 16/17 项（`decision-writeback` 的「§8 豁免」「§7 extraPaths」）归属 | **接受 (a) 改锚** → requirements 的 `#writeback-decisions-exempt` / `#writeback-autocommit-files`（标题逐字匹配） |
| 4 | 锚点覆盖：全部顶层节（134）vs 仅被引者（9） | **接受全量**：统一规则胜过逐例判断（"为什么这节没锚点"会成为下一个漂移源）；体积余量充足（最大 `injection-chain.md` 32191 B ≤ 32768） |
| 5 | 三处号不符（`§6→§4`、`§2→§3`、`§1.1→§1`） | **接受按内容判据改**——判定表给出了「上下文名词 ↔ 目标节标题」的证据；号本身不是权威 |
| 6 | Go 侧其它**文档限定**的裸 `§N`（`cli.go §6`、`ui-guidelines §3`、`dispatch.go` 的 `cli-command-surface.md §13` 等） | **本任务不动**：属独立变更面（不进 `req:` 扫描面）。记为后续，不在本 PR 内扩大改动 |

## 主会话补充修复：锚点判定的假绿

check 代理提示：`anchorTargetExists` 用 `strings.Contains(raw, "{#slug}")` **子串匹配**，
于是目标文件正文里只要出现过 `{#slug}` 字面量（示例、说明），指向它的引用就**假绿**。
`index.md` 的占位说明正是这个载体。

**已修**（本任务标题即含「锚点形态」，属范围内）：判定改为**只认标题行上的标记**
（`## `/`### `/`#### ` 且行尾为 `{#slug}`），并跳过代码围栏内的伪标题；新增反例测试
（散文 `{#slug}` 不算锚点 ⇒ 指向它的引用必须报红）。

**修完立刻暴露一条真红**：`speccheck.go` 自身注释里为解释这个洞而写的举例
`req:backend/index#slug` **是一条活引用**，此前正是靠 `index.md` 的散文占位"解析成功"。
注释已改为不含活标记的写法。这条红同时**证明了旧判定的假绿确实存在**，不是理论风险。
