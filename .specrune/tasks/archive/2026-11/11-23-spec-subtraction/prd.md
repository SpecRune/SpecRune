# spec 减法：止血产品默认值并清理本仓

## Goal

按实测（55 份 778KB、14 份纯搬运拆分、4.3% 符号漂移、init 即 16 份占位）把 spec 从「知识库」退回「输入」：下游默认值止血 + 本仓减重。禁止在 spec 中写具体符号名/字段清单，只指路径。

## Confirmed Facts

见 PR #128 正文（`gh pr view 128`）与各子任务 prd；本文件不再复述。

## Requirements

由六个子任务承载，见「子任务」与 PR #128 / #130。

## Acceptance Criteria

- [x] Goal 四个数字对账完成（下表）
- [x] 六个子任务全部 completed 并合入 master（PR #128、#130）

## Out of Scope

- 遗留表中的各项（另立任务）

## Open Questions

- 无


## 收尾记录（2026-11-23）

六个子任务全部完成：五个（writing / scaffold / guides / slim / gate）随 PR #128 合入（`3d1df20`，任务由 `fb2ffbd` 标记完成，分支 `task/spec-subtraction` 已删），
`spec-cut-progressive` 的两个孙任务随 PR #130 合入（`306c9b0`）后归档（`9a95da5`）。本任务只作结。

### 目标对账（Goal 的四个数字）

| Goal 所指 | 改造前 | 现在 | 怎么做到的 |
| --- | --- | --- | --- |
| 55 份 778 KB | 55 份 / 778,723 B（`ce3c808^`，guides 砍除前） | 53 份 / 711,684 B；注入正文 696,617 B | guides 12→3 份、签名树与清单退场、10 份说明搬进文末附录 |
| 14 份纯搬运拆分 | 14 份 | 14 份，**按决定不合并** | 合并会把父文件顶回 24 KB 预算之上（PR #128「已知未做」） |
| 4.3% 符号漂移 | 57 处指向已不存在的符号 | 写入侧禁止抄源码事实，只指路径 | update-spec 文案与 code-spec-shape 收敛；`specs --check` 补裸 `req:` 校验 |
| init 即 16 份占位 | 16 份 / 24 KB | 每层 1 份 index.md（空仓库 1 份 / 2.6 KB） | scaffold 瘦身；`DefaultContextInjectionMaxFileBytes` 32768 → 24576 |

### 遗留（不在本任务范围，留给后续立项）

| 项 | 出处 | 说明 |
| --- | --- | --- |
| slim 第二批：`cli-command-surface.md` 的表格型清单 | `archive/2026-11/…/11-23-spec-cut-slim/prd.md` AC 第二批未勾 | 文件现有 126 行表格（退出码全表、输出体积表等）；`injection-chain-impl.md` 已从 31,986 降到 24,675 B，这一半成立。`cli-command-surface.md` 那一半要么补做、要么改判为契约留正文 |
| slim 第三批：quality / npm 4 处重复 | 同上，AC 第三批未勾 | PR #128 正文写「已删」，但 prd 没勾、仓里找不到复核记录；下次动这两份文件时顺手确认 |
| slim 第四批：14 份拆分文件 | 同上，AC 第四批未勾 | 已有明确决定不合并；建议把这条 AC 改成「已裁决不做」而不是留着未勾 |
| writing / scaffold 的 prd 仍是 TBD 模板 | `11-23-spec-cut-writing/prd.md`、`…-scaffold/prd.md` | 工作已交付并合并，但两份 prd 的 Confirmed Facts / Requirements / AC 全是 TBD；归档前补一句「验收以 PR #128 正文为准」即可 |
| 快照 `entries[].bytes` 不是纯正文口径 | `11-23-spec-cut-progressive` 收尾记录 | 带附录文件记整文件字节，账本看不出附录省了多少 |
| `doctor_cli_test.go` 在 Windows 红 | `core/internal/specrune/doctor_cli_test.go:59-138` | 路径直接拼进 JSON 字面量，反斜杠未转义 |
| 归档闸门对纯规划父任务不适用 | 本任务与 `spec-cut-progressive` 的归档过程 | 清单零条目不能 `start`、branch 与 base_branch 同为 master 被拒，只能 `--skip-branch-validation` |

### 五个已完成的子任务为何尚未归档

它们在 `fb2ffbd` 只被标记 completed，没有执行 `task archive`（目录仍在 `tasks/` 下）。本任务归档时一并归档这五个。
