# 设计：清理 journal 机制残留

对应 `prd.md`（R1/R2/R3）。轻量清理，无新数据契约。

## 做法

- **R1** 删除 `JOURNAL FILE` 注入段：`sessionctx.go` 的 `appendJournalSection`、`ContextJournal` 类型、`ctx.Journal` 字段及填充与两处调用；随之成为孤儿的 `paths.go` 的 `ActiveJournalFile`/`CountLines` 一并删除。**保留** journal 文件与 `.gitattributes` 的 union 合并规则（legacy 历史仍需）。
- **R2** 全仓清理失效 journal 措辞（session 帮助/注释、config 模板与实例、assets 文案、7 个平台生成副本、spec 散文），保留「legacy 只读历史 / union 合并 / 上游 `max_journal_lines` 兼容」等仍成立表述；`SessionRecordResult.Journal` → `Record`（JSON 键 `record`）；`timeline.go` 文件头改为「逐会话记录 + 旧 journal 双代合并」。
- **R3** 评估旧 journal 回填：结论=**不回填**，留档于 `.trellis/spec/backend/disk-format.md`。

## 备选方案

| 备选 | 否决理由 |
|---|---|
| R1 保留 `JOURNAL FILE` 段（改指向 sessions） | 该段语义是「日志文件在哪、写到第几行」；轮转已废、写入改由工具完成，段无消费者，保留只增每轮注入字节。 |
| R1 连 `max_journal_lines` 键与 union 规则一起删 | `max_journal_lines` 是上游共享键（键值集合须与上游一致）；union 规则服务既有仓库的旧 journal 合并——都仍需要。 |
| R2 只改 prd 点名的文件 | 验收②要求「全仓检索只剩成立表述」；资产文案与平台生成副本（`.pi/.opencode/.agents`）随模板同步，不同步就会分叉并复现失效描述。 |
| R2 保留字段/JSON 键 `journal` | 该键值实为记录文件名，名实不符；改名 `Record` 消除最后一个用户可见的 journal 标识。 |
| R3 回填旧 journal 为逐会话记录 | 读侧已双代合并，无功能收益；journal 是自由文本、解析有损，回填等于在 git 历史里做一次大规模不可逆重写。 |

## 回滚

- R1（注入段）与 R2（措辞/改名）互不依赖，可各自 revert；R3 仅文档。
- 回滚 R1 后注入段恢复显示冻结 journal；旧 journal 全程只读未动，无数据影响。
