# 阶段 2 文档退场：附录不默认注入（父任务）

## Goal

spec 里「源码答不了」的契约留在正文，其余——背景说明、命令清单、字段表、示例——退到文末
`## 附录`；`context compile` 只注入正文，附录降为一行指针，由子代理按需 `read`。

用户裁决（本轮会话）：机制与本仓全量搬运一起做，故本任务拆成两个子任务，机制先落地，搬运在其
之后（`depends_on` 已声明）。

## Decision

| 选项 | 结论 |
| --- | --- |
| A 只做机制 | 被否：机制生效后本仓仍有 708KB 全量注入，收益要等下一次 |
| B 机制 + 2-3 份示范 | 被否：示范文件量与全量相差不大，却留下「改了一半」的账 |
| **C 机制 + 本仓全量搬运** | **采纳**：拆两个子任务，机制任务单独评审合并，搬运任务分批推进 |

## 子任务

| 任务 | 范围 | 依赖 |
| --- | --- | --- |
| `11-23-spec-appendix-inject` | `## 附录` 约定 + `materializeFile` 切分与指针 + 快照段级账本 + `specs --check` 回归测试 + `update-spec`/骨架文案 | 无 |
| `11-23-spec-appendix-migrate` | `.specrune/spec/` 53 份 / 708KB 按层分批搬进附录，契约留正文 | `spec-appendix-inject` |

## 共享事实（两份调研，已核实行号）

- 唯一注入入口 `context compile`（`core/internal/specrune/context.go:251`）；装配粒度整文件
  `materializeFile`（`core/internal/specrune/context.go:804-887`）；`scanMarkdownSections`
  （`core/internal/specrune/ops.go:303-326`）只认 `## ` 且不在注入路径上。
- 账本三分：快照 `SnapshotEntry`（`core/internal/specrune/snapshot.go:54-66`）、派发底单
  `DispatchDrop`（`core/internal/specrune/dispatch.go:53-57`）、stderr 汇总；stdout 仅四键
  （`core/internal/ipc/methods.go:171-179`）。
- `specs --check` 读磁盘原文，只跳围栏代码块与 frontmatter（`core/internal/specrune/speccheck.go:286`、
  `core/internal/specrune/spec.go:99-115`）⇒ 附录天然在校验面内，缺的是锁定测试。
- 现状已到整文件模型上限：7 份文件卡在 24.2–24.6KB（`max_file_bytes=24576`），无一份使用 `## 附录`。

## Out of Scope

- research 导航的段级口径（导航仍一行一文件，只交定位不交正文）
- `max_file_bytes` 语义变更（仍按注入后的正文计）
- manifest 新增 selector / 显式「点名」键（本轮点名 = 指针 + 子代理自行 `read`）

## 收尾判定

两个子任务均 completed 后，本任务只作结：不再写验收标准与交付物。

## 收尾记录（2026-11-23）

两个子任务均已合并归档（`11-23-spec-appendix-inject` → PR #128 后；`11-23-spec-appendix-migrate` → PR #130，
`306c9b0`）。本任务按上文「只作结」结案。实施期间发现、不在本范围修的两条，留给后续会话立项：

| 待办 | 位置 | 说明 |
| --- | --- | --- |
| 快照 `entries[].bytes` 不是纯正文口径 | `core/internal/specrune/snapshot.go`、`context.go` 的附录切分处 | 对带附录文件记的是整文件字节（`injection-chain.md` 24,719），不是实际注入的正文（23,978）；账本看不出来「附录省了多少」 |
| `doctor_cli_test.go` 在 Windows 红 | `core/internal/specrune/doctor_cli_test.go:59-138` | `filepath.Join` 结果直接拼进 JSON 字面量，反斜杠未转义 → `json.Unmarshal` 失败 → 记录被跳过 → 断言失败；Linux 全绿，属既有跨平台缺陷 |
