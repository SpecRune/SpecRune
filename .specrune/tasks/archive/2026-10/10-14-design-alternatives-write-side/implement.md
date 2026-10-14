# 实施计划：design.md 备选标题的写入侧契约

顺序有依赖：先落规格（权威），再改 skill 两份（引用它），再改提示（第二现场），最后用测试
把三者钉在一起——反过来先改测试会写成对现状的快照。

## 0. 开工前检查

- [ ] `cd core && go test ./internal/trellis ./internal/cli` 基线为绿（4eec1f2 之后应无失败）。
- [ ] 确认两份 skill 当前同哈希：
      `Get-FileHash core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` 与
      `.agents/skills/specrune-brainstorm/SKILL.md` 相等
      （期望 `e4c788b8efd4ee39f5c3ba34f8cc3a0faf47e812f61a65eb54b32508aff352cc`）。
- [ ] `rg -n "备选" .agents/skills/specrune-brainstorm/SKILL.md` 零命中（确认缺口仍在）。

## 1. 规格：新增写入侧契约 `{#design-alternatives-write-side}`

- [ ] 在 `.specrune/spec/requirements/task-workflow.md` 的备选章节契约之后追加新块，内容按
      design.md §2：唯一权威是 skill 的 `## Artifact rules`、禁止第二套说法、标题带括号注记
      判红、修复提示只是第二现场。
- [ ] 块内引用只用既有锚点（`req:task-workflow#design-two-aliases`、
      `req:task-workflow#prd-skeleton-alignment`、`req:task-workflow#design-active-tasks-only`）。
- [ ] 校验：`specrune specs --check` 无新增悬空引用。

## 2. skill（写入侧权威）

- [ ] 改 `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md` 的
      `## Artifact rules` 的 `design.md` 条目（文本见 design.md §2）。
- [ ] 把同一段逐字节复制到 `.agents/skills/specrune-brainstorm/SKILL.md`（安装副本）。
- [ ] 校验两份哈希相等；不一致就是漏改一份。

## 3. 刷新技能指纹

- [ ] 用新哈希更新 `.specrune/.template-hashes.json` 的
      `.agents/skills/specrune-brainstorm/SKILL.md` 条目。
- [ ] 校验：该条目值与磁盘文件哈希一致（否则 `specrune update` 会走三向合并，`f4c8033` 的坑）。

## 4. 修复提示（第二现场）

- [ ] 改 `core/internal/trellis/ops.go` 的 `designAlternativesGuidance()`：
      标题行「标题逐字写 `## 备选方案`」，说明行去掉括号形态，改成「标题不加括号注记」的陈述句。
- [ ] 同步该函数的注释（`ops.go:462-469`）：把「说明留在正文行」补成「标题行只说标题、
      说明行不构成标题成分」，并记下 2026-10-14 第三次撞见的事实。
- [ ] 校验：`rg -n "备选方案（" core/internal/trellis/ops.go` 在运行时常量里零命中
      （注释中的历史引用可留）。

## 5. 测试（三条断言，缺一不可）

- [ ] `ops_alternatives_test.go`：在既有「提示里每个 `##` 字面量必须过闸」之外，加一条
      **提示承载标题的那一行不含括号注记** 的断言（从 `## ` 起取到行尾后，断言不含
      `（`/`(`）——这条断言在改回旧措辞时变红。
- [ ] `brainstormcoverage_test.go`：加一条 **skill 声明的标题字面量能过
      `hasAlternativesSection`** 的断言（从 skill 的 `design.md` 条目里取 `## ...` 字面量喂给
      闸门）——skill 与闸门分家时变红。
- [ ] 加一条 **嵌入源与安装副本内容一致** 的断言（读两份文件比对字节）——漏改一份时变红。
- [ ] 反例证伪：临时把 skill 的标题改成 `## 备选方案（否决记录）`、把提示改回括号形态，
      确认两条断言分别变红，然后还原。

## 6. 端到端

- [ ] `cd core && go test ./...` 全过。
- [ ] 造一个只有结论、无备选段的 design.md 任务 → `specrune task validate <任务>` 报该问题
      （闸门没被放宽）；把标题改成 `## 备选方案` 后零该问题。
- [ ] 用一份 `## 备选方案（否决记录）` 的 design.md 验证仍判红（闸门没被放宽）。

## 7. 收尾

- [ ] 规格、skill 两份、指纹、ops.go、测试一次提交（同批改动，回滚点唯一）。
- [ ] 回滚：`git revert <本次提交>`；无数据迁移，无中间态。

## 风险文件

| 文件 | 风险 | 处置 |
|---|---|---|
| `.specrune/.template-hashes.json` | 漏刷 → `update` 走三向合并 | 第 3 步单独校验哈希 |
| 两份 SKILL.md | 只改一份 → 明暗两套指引 | 第 5 步的字节一致断言兜底 |
| `ops.go` 的 guidance | 改出闸门不认的标题形态 | 既有「`##` 字面量必须过闸」断言 + 新增括号断言 |
