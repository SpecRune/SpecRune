# 看板 jsonl 行分类对齐 parseManifestRow

## Goal

看板 `specrune-board.html` 的 `parseJsonl` 是 jsonl 行分类的**第三处**实现（前两处已由 11-24-manifest-bad-row-visibility 收敛到 `parseManifestRow`）。它的判据与产品分歧：没有 `file`/`path` 键的行（正是产品新显式化的静默坏行）被渲染成条目、文件列显示「—」、并计入任务概览徽标的「清单 N」；`_example` 种子行同样计为条目；坏行原因字面量为「第 N 行不是合法 JSON」/「第 N 行不是对象」，与产品「不是合法的 JSON 对象」/「没有 file/path 键」两套口径。

改为与产品同口径：合法条目 = 有 `file` 的非种子行；坏行逐行列原因（与产品同字面量）；种子行单列一类、不计入条目数。看板仍严格只读、仍是单文件、不引入构建步骤。

## Confirmed Facts

- `parseJsonl`（`.agents/skills/specrune-board/assets/specrune-board.html:942-965`）只分「JSON 坏」与「非对象」两类告警，其余一律 `items.push`（`file: String(obj.file || obj.path || '')`）——无 `file`/`path` 的行得到空串，`:1872` 渲染成 `esc(it.file || '—')`；`_example` 行也走同一支。
- 清单计数在任务概览徽标：`:1688` `const manifest = t.implementList.items.length + t.checkList.items.length;`，`:1707` 渲染为「清单 N」。
- 清单表格在 `:1866-1875` `manifestTable(title, parsed)`：空清单时只显示 warns 或「清单为空」，非空时表头只有「文件 / 原因」两列，额外键以内联小字附在原因后。
- 产品口径（权威）：`parseManifestRow`（`core/internal/specrune/task.go:551-573`）——非对象/非法 JSON → `Skipped: 不是合法的 JSON 对象…`；有 `_example` 键 → `Example: true`；`file`∨`path` 皆空 → `Skipped: 没有 file/path 键…`；否则合法条目（`reason`∨`description`、`type` 缺省 `file`）。计数只有 `countEffectiveRows`（`task.go:538-544`，排除 `Skipped`，种子行照旧计入）与 `RealEntries`（`task.go:521-533`，排除 `Example || Skipped || File==""`）两种口径。
- 规格契约 `req:backend/disk-format#artifacts-and-manifest`（`.specrune/spec/backend/disk-format.md:256` 起）已写明坏行四个可见面与 `_example` 不算坏行；未提看板，但「读取方对齐」的方向已定。
- 任务详情里已有跳过文案样式：`:1738` 用 `<div class="notice">` 报告被跳过的会话记录——坏行同样属于「该被看见的异常」，用同一处样式，不新造样式类。

## Requirements

- **R1** `parseJsonl` 返回 `{items, skipped, seeds, warns}`：`items` 只含有 `file`/`path` 的非 `_example` 行；无 `file`/`path` 与非法 JSON／非对象行进 `skipped`（每项带 `line` 与 `reason`）；`_example` 行进 `seeds`（带 `line`）。原因字面量与 `parseManifestRow` 一致：`不是合法的 JSON 对象` / `没有 file/path 键`，原文摘录沿用产品的 40 字上限。
- **R2** 任务概览徽标「清单 N」只数 `items`（`:1688`）；跳过行与种子行不进这个数。
- **R3** `manifestTable` 在条目表之后追加：坏行区（有则列「第 N 行：原因」，用 `class="notice"`）与种子行区（有则一句「另有 N 行 `_example` 种子行，不计入条目」）。空清单分支同样显示坏行与种子行——那里正是「清单看起来是空的」最容易被误读的地方。
- **R4** 不改看板的只读性、不引入外部脚本或构建；不新增样式类（复用 `notice` / `muted` / `mono`）。

## Acceptance Criteria

- [ ] AC1 `parseJsonl` 对「1 合法 + 1 坏 JSON + 1 无 file/path + 1 `_example` + 1 空行」夹具返回 `items.length === 1`、`skipped.length === 2`（行号 2、3，原因分别为「不是合法的 JSON 对象」「没有 file/path 键」）、`seeds.length === 1`（行号 4）。
- [ ] AC2 别名兼容不变：`{path, description}` 行仍是合法条目（`file === path 值`、`reason === description 值`）。
- [ ] AC3 清单徽标只数 `items`：同一夹具下任务概览的「清单 N」为 1（含 check.jsonl 为空时仍为 1）。
- [ ] AC4 `manifestTable` 在条目表后渲染坏行区与种子行区；清单只有坏行（`items` 为空）时两个区都可见，不出现「清单为空」压掉它们。
- [ ] AC5 既有行为不回归：全合法清单的表格逐字不变（表头、行序、额外键内联小字）。

## Deliverables

1. `.agents/skills/specrune-board/assets/specrune-board.html`：`parseJsonl` 分类、`:1688` 计数、`manifestTable` 渲染三处。
2. `.specrune/spec/backend/disk-format.md` 清单节的读取方一句补上看板（或在规格既有句子内点名），随实现提交。

## Out of Scope

- 看板的自动化测试/闸门（单文件静态 HTML，仓库无浏览器测试基建）；验收靠 Node 无头跑 `parseJsonl` 的行为证据 + 人工开一次看板。
- 规范正文与 `req:` 图、会话记录、任务元数据等其它读取面。
- 让看板调用产品代码（Rust fork / Go 二进制）实现单一实现——跨语言共享判据不是本任务能收的账。
