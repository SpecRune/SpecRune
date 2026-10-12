# design.md 备选章节接受双语双锚标题

## 目标

`design.md` 备选章节闸门只认「标题正文与别名完全相等」，于是双语标题
`## 备选方案 (Alternatives considered)` 被判成缺段，`task start` 前置拒绝，
会话里的 agent 为了过闸只能把标题改写成裸标题——用户在 msime-legacy 任务
`10-12-octagram-single-injection` 上撞到的就是这件事（截图即那次改写）。本任务把
匹配放宽一档：**别名 + 括号内是另一个别名**（双语双锚）通过，其余判据不变。

## 核实结果（2026-10-12 读代码）

| 事实 | 证据 |
|---|---|
| 别名表只有两项 | `core/internal/trellis/ops.go:286` `AlternativesHeadings = []string{"备选方案", "Alternatives considered"}` |
| 判据是完全相等 | `ops.go:362-369` `headingMatchesAny` 用 `strings.EqualFold`，无前后缀容忍 |
| 标题先归一再比 | `ops.go:301-311` `sectionHeading` 剥 `## ` 与章节编号（`ops.go:292` 的正则） |
| 推论：双语标题必判红 | `## 备选方案 (Alternatives considered)` 与两个别名都不相等 → `hasAlternativesSection` 返 false → `designMissingAlternatives` 返 true |
| 两个执法点 | `ValidateProject`（`ops.go:485-493`）、`StartTask`（`store.go:735-740`），共用文案 `ops.go:412`/`ops.go:419` |
| 契约成文处 | `.specrune/spec/requirements/task-workflow.md:254-272`；第 3 条写「标题正文与别名**相等**（非包含）」，末句写「**放宽只有编号前缀与大小写两处**」 |
| 现状见证 | msime-legacy `.specrune/tasks/10-12-octagram-single-injection/design.md:80` 现为裸 `## 备选方案`；用户截图显示该行由 `## 备选方案 (Alternatives considered)` 改写而来 |
| 既有反例必须保住 | `ops_alternatives_test.go:88-96`（`## 备选方案与风险` / `## 备选方案 / 权衡` / `## 关于备选方案的说明` / `### 备选方案`） |

第二份别名表在 `core/internal/cli/task_start_alternatives_test.go:26`（只作文案常量用），
规则本体只有一处实现，改 `headingIsAlternatives` 即可覆盖两个执法点。

## 需求

1. `headingIsAlternatives` 除完全相等外，再认一种形态：**基础部分命中别名 ∧ 尾部括号注记命中另一别名**。半角 `(...)` 与全角 `（...）` 皆可，大小写不敏感，括号内外允许空白。
2. 不放宽到「剥掉任意尾部括号注记」：`## 备选方案（补充）` 仍判红。
3. 既有反例一条不删：`## 备选方案与风险`、`## 备选方案 / 权衡`、`## 关于备选方案的说明`、`### 备选方案` 仍判红。
4. 与既有两处放宽叠加成立：`## 6. 备选方案 (Alternatives Considered)` 认。
5. 判据仍只有一份实现，`ValidateProject` 与 `StartTask` 共用，不新增第二套匹配。
6. 规格契约同步：`task-workflow.md` 的 `{#design-two-aliases}` 第 3 条按新规则重写，末句「放宽只有两处」改为三处；`{#design-alias-convention}` 其余条款（围栏、豁免、执法点）不动。
7. 文档同步：`docs/功能对比-与上游Trellis.md:103` 对别名集合的表述补上双语形态。

## 验收标准

- [ ] `## 备选方案 (Alternatives considered)` 过闸——trellis 层单测与 CLI 层 `task start` 两处都验。
- [ ] `## Alternatives considered（备选方案）` 过闸（全角括号 + 反向顺序）。
- [ ] `## 6. 备选方案 (Alternatives Considered)` 过闸（章节编号 + 大小写 + 双语叠加）。
- [ ] `## 备选方案（补充）`、`## 备选方案 (Alternatives considered) 与风险`、`## 备选方案 (X) (Alternatives considered)` 判红（新增反例）。
- [ ] 既有四条反例（需求 3）仍判红，测试用例一行未删。
- [ ] 本任务 `design.md` 改用双语标题后 `specrune task validate` 零该问题（端到端自证，旧二进制上会红）。
- [ ] `cd core && go test ./...` 全绿。
- [ ] 规格与 `docs/功能对比-与上游Trellis.md` 的表述与新判据一致。

## 不在范围

- 放宽到「剥任意尾部括号注记」（已否决，见 design）。
- 代码围栏状态机（沿用 2026-10-05 的既有裁决：围栏内标题只会让门放过，方向上安全）。
- 回写 `archive/` 下历史 design.md 的标题。
- 别家仓库（含 msime-legacy）的 design.md 内容改动；那边只需重装新版二进制即生效。
- 别名表本身的增删（仍只有这两个锚点）。

## 开放问题

无。匹配档位已在 2026-10-12 与用户对齐：**双语双锚**。
