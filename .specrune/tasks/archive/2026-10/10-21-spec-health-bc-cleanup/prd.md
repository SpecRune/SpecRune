# 规格体检收尾：B 级锚点校准与 C 级结构整理

## Goal

修掉 spec-health 全量体检报出的 B 级 7 条事实性失准与 C 级 4 条结构/编码问题。全部只动 `.specrune/spec/`，不动代码。

## Confirmed Facts

体检时逐条读过，结论如下（本轮开工前会再次复核每条的事实来源）：

### B 级

| # | 问题 | 现状 |
|---|---|---|
| B1 | `platforms --json` 的外层结构 | `cli-command-surface.md:241` 只写内层键 `id/displayName/configDir`；实读 `platforms.go:27-34` 是 `{"platforms":[...]}` 包装 |
| B2 | `killHookTree` 的锚点 | `cli-command-surface.md:226` 记 `hookproc_unix.go:34`，实测该符号在 `hookproc_windows.go:35`，`hookproc_unix.go` 只有测试引用 |
| B3 | `sqlite-reader` 签名两处定义 | `memory-guidelines.md` 的 `#sqlite-reader` 与 `sqlite-reader.md#signatures` 各有一份 |
| B4 | `hook-claude` 是否在根命令表 | `cli-command-inventory.md` 的根命令表漏了它，但 help 覆盖面提到 |
| B5 | `TestSetMetaUsageBeatsEnvironmentError` 住在哪 | `test-thinking-guide.md`、`task-lifecycle.md`、`error-handling.md` 三处说法不一 |
| B6 | 「13 个 SKILL.md」的出处 | `skill-docs-package.md:75` 给了数字不给命令 |
| B7 | `boolFlag("json")` 的处数 | `backend/index.md` 写 33，`cli-command-surface.md` 写 34（31 出口 + 3 非出口） |

### C 级

| # | 问题 |
|---|---|
| C1 | `guides/karpathy-ponytail-thinking-guide.md` 等有 GBK 乱码（`鈥?` 应为 `—`） |
| C2 | `guides/index.md:145` 与 `backend/index.md` 的「何时读」存在同一条指引的双维护 |
| C3 | `requirements/index.md` 的清单表把文件内全部锚点塞进一格，表格膨胀 |
| C4 | `requirements/cli-contract.md:262-263` 是过程自述，结论已在 :265-267 |

## Requirements

1. 每一条 B 级都必须**先跑命令复核**再改，不许照体检报告的二手结论改。
2. C1 的乱码修复必须确认是编码事故而非语义改动，修完跑一次 `specs --check`。
3. 所有改动保持「只写现状」；没有把握的先记为数据缺口，不猜。

## Acceptance Criteria

- B1–B7 每条都有对应的复核命令与结果，写进 research 或在提交信息里点名。
- `specs --check` 真错误 0。
- `go test ./... -count=1` 全绿。
- C1 修完后 `rg '鈥'` 在 `.specrune/spec/` 下零命中。

## Out of Scope

- 不改任何 Go 代码。
- 不给 `spec-assertion` 加新 kind（那是独立的一小步）。
- 不重排 spec 文件的章节结构。
