# 清理 journal 机制残留：注入段、措辞与旧日志回填

## Goal

上一任务（`10-08-session-record-store`，提交 `d113f8c`，已归档）已把会话存储切到逐会话记录 `.trellis/sessions/<id>.md`，旧 journal/index 冻结只读。但 journal 机制的**用户可见残留**仍在，工具对外表述与行为不一致。本任务清理这些残留，并评估旧日志回填。

## 背景（已确认事实）

- 存储层已改：会话收尾写记录、不再追加 journal、不再生成 index（`docs/需求规格.md` §49；§33.7 标废弃）。
- 残留三处：
  1. **`JOURNAL FILE` 注入段**：`core/internal/trellis/sessionctx.go` 的 `appendJournalSection`（定义 :468-481，调用 :279 与 :317），显示冻结 journal 的路径与行数 `1792 / 2000`——轮转预算已无意义。
  2. **journal 措辞**：`core/internal/cli/session.go` 的 `sessionHelp` 与 `cmdSessionRecord`/`cmdSessionLog` 注释；`scaffold.go` 的 config 模板注释（:42/:45/:52）；spec 散文（`.trellis/spec/backend/quality-guidelines.md`、`backend/index.md`、`decision-writeback.md`）。
  3. **旧 journal 未回填**：`journal-N.md` 仍是最早历史（约 #1-#60），未转成逐会话记录。

## Requirements

- R1 移除 `JOURNAL FILE` 注入段：删 `appendJournalSection` 及两处调用、`ContextJournal` 类型与 `ctx.Journal` 字段及填充；连带清理 `ActiveJournalFile`/`CountLines`（若仅剩测试引用则一并处理）；同步更新注入契约（`.trellis/spec/backend/injection-chain.md`）与相关测试（`sessionctx_render_test.go`、`injection_invariants_test.go`、`session_add_test.go`）。
- R2 清理 journal 措辞：`session` 帮助文案与注释、config 模板注释、spec 散文；**保留**描述「legacy journal 只读历史 / union 合并规则」的必要表述（它们仍然成立）。
- R3（评估项）旧 journal 回填：给出明确结论——做（保守回填为逐会话记录，可重复、可逆、不丢信息）或不做（永久只读兼容），并把结论写入 spec 或任务记录。

## Acceptance Criteria

- [ ] 注入输出不再出现 `JOURNAL FILE` 段；`RECENT SESSIONS` 仍同时含新记录与旧 journal 条目。
- [ ] 全仓检索 `journal`：只剩「legacy 只读历史 / union 合并」等仍成立的表述，无「会写 journal/index」「轮转」「写入第几行」类失效描述。
- [ ] `session` 帮助与注释同实现一致（不再称写入 journal / 轮转）。
- [ ] `cd core && go test ./... -count=1` 全绿；`specrune specs --check` 绿。
- [ ] R3 有明确结论并留档。

## Out of Scope

- 存储层改造本身（`d113f8c` 已完成）。
- 上游 Trellis #618 的记录 schema 对齐。
- `session record` 的行为变更（本任务只清理措辞/注入，不改写入逻辑）。

## Key Decisions

- D1（我）: R3 为评估项，结论留档，不预设必须回填。
- D2（我）: 保留 `journal-N.md` 文件与 `.gitattributes` 的 union 合并规则（既有仓库与历史仍需要）。

## Open Questions

（无阻塞项。R3 的取舍在实现阶段给出并记录。）
