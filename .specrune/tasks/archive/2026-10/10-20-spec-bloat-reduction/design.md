# 设计：收敛 spec 生成的废话源

## 架构与边界

改动分三层，彼此可以独立回滚：

| 层 | 文件 | 性质 |
|---|---|---|
| 规则（分发侧） | `core/internal/trellis/assets/skills/specrune-update-spec/{SKILL.md,references/code-spec-shape.md}`、`specrune-spec-bootstrap/references/spec-writing.md` | 纯文本，改后经 `init --force` 同步到 `.agents/skills/` |
| 仓库自用规则 | `.specrune/spec/backend/index.md`、`.specrune/spec/backend/disk-format.md`（只改形态条款） | 本仓库的 spec 树，属用户数据，只能手改 |
| 运行时 | `core/internal/trellis/spec.go`（新增厚度计算）、`core/internal/ipc/methods.go`（`SpecEntry` 加字段）、`core/internal/cli/context.go`（输出） | Go 代码 + 测试 |

模板 `spectemplates.go` 与运行时同层但无依赖：它只产出文本。

## 数据流与契约

### R4 厚度指标

`SpecFile` 增加两个派生量，在 `LoadSpecFile` 里从已读到的 `body` 一次算出：

```go
// 口径：去掉 frontmatter、围栏代码与空行后，非标题、非表格行的正文行数。
BodyLines int
// 口径：正文里 `## ` 与 `### ` 开头的行数。
Headings  int
```

厚度 = `BodyLines / max(Headings,1)`，只在展示层算，不落盘、进 JSON。

CLI 文本侧在每个文件行尾追加一列厚度，并对 `Headings >= 3 && 厚度 < 阈值` 的文件打一行
提示。JSON 侧 `SpecEntry` 加 `bodyLines` / `headings` 两个字段。

**契约要点**：

1. 信号**不进** `specs --check`，不参与退出码——与 `spec-health` 同属「只读体检」。
2. 阈值是**展示用常量**，不是配置项；给一个数，不提供调参面。
3. `index.md` 也参与计算——它同样每轮注入，同样会胖。

### 规则层

`code-spec-shape.md` 从「七节必填」改为两层：

- **必填四件**：范围/触发（一句话）、签名（`文件:行号`）、契约（逐条带锚点）、校验与错误矩阵。
- **按需三件**：Good/Base/Bad、Tests Required、Wrong vs Correct——只在「错了代价高且不易自查」时出现，并在节标题旁写明触发条件。

`specrune-update-spec/SKILL.md` 的 Out of scope 增补三类落点：

| 类别 | 落点 |
|---|---|
| 决策过程、备选方案、否决过的做法 | 会话记录 / 任务 `design.md`；spec 只留一句指针 |
| 未修清单、顺带发现 | 独立任务或 `task.json` 的 `notes` |
| 自述缺勤（「本文尚未复核」「此处待补」） | 不写；要么写事实，要么不写这一段 |

### index.md 职责

只放三样：文件清单、每个文件一句话职责、跨文件指针。禁止三样：转述正文约束、复述块模板规则、聚合式「硬约束速览」。

本仓库的 `backend/index.md` 是反例，要就地收掉那两段。

## 兼容性与迁移

- `SpecEntry` 加字段是**加法**，`--json` 消费方不受影响（`omitempty` 不用于这两个数，0 是合法值）。
- 技能正文改动会触发 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 变红，必须跑
  `specrune init --force`（或等价路径）同步 `.agents/skills/`，否则提交即红。这是设计里最好的一个
  闸门：它逼着分发副本和源一起改。
- `.specrune/spec/` 是本仓用户数据，`update` 不覆盖，改 `backend/index.md` 不会影响别的项目。

## 权衡

- 选「厚度指标」而不是「字节上限」：字节上限已经存在（`max_file_bytes` 32768 B，触顶静默截断），
  它管的是注入面，不管内容密度。两个指标互补，重复实现字节阈值没有增量。
- 选「只提示」而不是「进闸门」：现有 45 份 spec 里必有一批会被判红，一上来就红的闸门会被学会忽略
  （`workflow.go:671-677` 的豁免逻辑正是承认这条经验）。
- 选「必填四件 + 按需三件」而不是「一律不强求」：`disk-format.md` 这类契约文件确实需要举证，
  一刀切放松会让真正的契约失去可验性。

## 备选方案

- **A. 只改技能文档，不动 CLI**：最小改动，但用户没有自我发现的手段，下次照样写胖。否决——反馈的
  问题会复发。
- **B. 在 `specs --check` 里加一条 `spec-thin` 问题项**：机械发现力最强。否决——会把现有 spec 大量
  变红，与「不做 CI 闸门」的既有约定冲突，且厚度是启发式判断，不该有否决权。
- **C. 直接批量重写现有 spec**：见效最快，但会触发大量 `req:` 锚点漂移，且与本任务「改生成规则」的
  目标不同。否决——留作后续独立任务。
- **D. 删掉七节里的全部举证节**：最省字。否决——契约的「Wrong vs Correct」是读者最先查的一节
  （`code-spec-shape.md:17` 原文），删了会把可审性一起删掉。

## 回滚

三层可独立回滚：规则层回滚只需还原两个 markdown 文件并重跑分发；运行时回滚删掉两个字段与展示列，
`--json` 多出的字段是纯加法，旧消费方无论如何不受影响。没有磁盘格式变化，不需要迁移。
