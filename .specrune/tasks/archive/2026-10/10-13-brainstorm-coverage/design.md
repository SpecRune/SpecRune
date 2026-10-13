# design.md — 增强 brainstorm skill 的边界条件覆盖

## 1. 目标与判据

让 `specrune-brainstorm` 在 Phase 1 系统性地扫过**边界条件与隐式需求**，并把未覆盖项显式记账，减少长尾。判据见 prd 的 Acceptance Criteria。

## 2. 落点（文件清单）

| 动作 | 文件 | 说明 |
|---|---|---|
| 改 | `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` | 权威源；正文改动全在这里 |
| 同步 | `.agents/skills/specrune-brainstorm/SKILL.md` | 安装副本，**逐字节一致**（`write-time-conflict.md:81`、`speccheck_gate_test.go:493` 强制） |
| 加 | `core/internal/trellis/brainstormcoverage_test.go` | 新增守卫测试，把新行为钉住 |

`go` 命令在 `core/` 下执行（仓库约定）。

## 3. Skill 的具体改动

在 `assets/.../specrune-brainstorm/SKILL.md` 内做五处**增量**改动。新节一律插在 `## Artifact rules` **之前**，保证 `brainstormArtifactRules`（`prdskeleton_test.go:108`，取 `## Artifact rules` 到下一个 `## ` 之间）抽取的区域不变。

### 3.1 新增 `## Coverage taxonomy`（插在 `## Preconditions` 与 `## Planning flow` 之间）

八类，逐类标 covered / partial / missing；明确"仓库已能答的是证据不是问题（沿用 Evidence rule）"、"partial/missing 是提问素材，按 impact × uncertainty 排序，未决的持续记账"。八类：

1. Goal & scope
2. Domain & data
3. Interaction & states
4. Non-functional quality
5. Integration & dependencies
6. **Edge cases & failure handling**（长尾的主场）
7. Constraints & trade-offs
8. Completion signals

### 3.2 新增 `## Implicit requirements sweep`（紧随 taxonomy）

一张固定的"谁都不会主动说"的清单，**逐行判定是否适用**：适用→确认需求；不适用→一行记录；未决→记 Open Question + 安全默认值。行：崩溃后不可丢/重复的数据、敏感/个人数据规则、权限/角色、审计痕迹、失败时的用户可见行为、现有行为的依赖者/兼容、无障碍/本地化/合规。

### 3.3 `## Question rules` 追加一句（窄版 R4）

意图类问题（"你到底想达成什么""就算能跑，什么会让它算失败"）**开放式**问，不给选项菜单锚死用户；"推荐 + 权衡"只用于**存在真实互斥选项**的决策。

### 3.4 `## Planning flow` 步骤 3 细化

在"Separate what you found into …"处点明：在此走 **Coverage taxonomy** 与 **Implicit requirements sweep**，逐类/逐行标记。其余步骤不动。

### 3.5 `## Convergence gates` 增三条

- 每个 taxonomy 类目已 covered，或**显式 deferred**（deferred 项记入 `## Open Questions` / `## Out of Scope`）；
- 隐式需求清单已逐行走过，每行 applied / not-applying / deferred，**无静默留空**；
- anti-goals 显式（就算能跑，什么会让这次交付算失败）。

## 4. 同步与守卫

- **六章节契约不破**：不改 `## Artifact rules` 里的章节名 → `TestBrainstormSkillDeclaresSkeletonSections`（`prdskeleton_test.go`）保持绿。这是"不碰 prd 骨架"的机制保证。
- **逐字节一致**：改完源后整文件拷到 `.agents/skills/specrune-brainstorm/SKILL.md`（保持 LF）→ `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 绿。
- **新守卫测试** `brainstormcoverage_test.go`：读嵌入源，断言 ① 含 `## Coverage taxonomy` 与 `## Implicit requirements sweep`；② taxonomy 区含全部八个类目标记（含 `Edge cases & failure handling`）；③ `## Convergence gates` 区含 anti-goals 与 deferred 记账两条标记；④ `## Question rules` 区含"开放式/open-ended"一条。措辞级断言只取**稳定标记词**，不钉整句。

## 5. 为什么不改规格、不碰骨架

- 仓库内**没有**约束 brainstorm 提问/收敛/gates 行为的规格契约——该领域 skill 自身即"唯一权威"（与 prd 章节领域的先例一致）。本次改的是 skill 的内部指引，**无跨文件消费者**，因此不动 `.specrune/spec/`，避免造一条需要长期维护的空契约。
- 现有两处把 skill 当权威的引用（`req:task-workflow#prd-skeleton-alignment`、`req:requirements/injection-chain` 的 research 触发线）**语义均未被本次改动触及**：章节名不变、research 触发线不变。
- 因此 `## Out of Scope` 里"不改骨架/不改 workflow 模板/不改 prdskeleton_test.go"成立。

## 6. 权衡与回滚

- 取舍：分类学是"软"约束（靠 skill 指令 + 收敛门执行），不是 CLI 强校验。这是有意的——强行 CLI 校验会把长尾判断变成形式合规（Fowler 警告）。代价是依赖模型遵守 skill。
- 风险：新增两节让 skill 变长，可能稀释注意力。对策：两节都写成短清单、可执行；不引入第二份文档。
- 回滚：单文件恢复 + 重跑同步即可；守卫测试同步删除。

## 7. 备选方案

| 备选 | 否决理由 |
|---|---|
| 覆盖记账落点**方案 2**：在 prd.md 新增 `## Coverage` 章节 | 分类学里"已覆盖"类目本无需留痕，独立表 90% 是 `Clear/Clear` 冗余；且把该节写进 `DefaultPRDContent` 会让**每个**任务的 prd 永久多一节死重量，收益只在 Planning 兑现。无合规/审计约束时得不偿失。 |
| R4 **完整版**：默认开放式、去掉「推荐 + 选项」 | 牺牲提问效率，与 SpecRune 作为工程工具的既有手感张力；且"取消全局上限"是空动作（现无上限）。深度问题更该由覆盖清单解决，而非推翻提问格式。 |
| RequireCEG 式**形式化条件枚举**（编码因果图，找"取反条件无对应效果"） | 对可枚举的状态机型需求有效，但作为任务级 planning 的通用层过重，会把轻量任务也拖进形式化建模。本次先不做。 |
| Elicitron 式**多 persona 模拟挖掘潜需求** | 面向产品探索，产出是"潜需求报告"；SpecRune 的 brainstorm 任务是工程收敛，不是需求采矿。 |
| **独立 coverage 文档 / 表格** | 引入第二份文档稀释注意力、抬高维护面；违反仓库"lean、skill 为单点权威"的取向。 |
| 用 **CLI 强校验**覆盖情况 | 把长尾判断变成形式合规（Fowler 警告），模型会走过场填满而非真扫。保持"软"约束。 |

## 8. 已知边界

- 分类学不覆盖"纯技术可行性"类问题（那是 research 触发线管的）；`Misc / Placeholders`（模糊形容词量化）暂不单列，先并入 Completion signals 与 Out of Scope。
