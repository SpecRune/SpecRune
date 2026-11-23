# 本仓 spec 全量搬进附录

## Goal

按 `11-23-spec-appendix-inject` 定下的「`## 附录` 是文件末节」约定，把 `.specrune/spec/` 现有
53 份 / 708KB 逐份改造：纯说明、命令清单、字段表、示例退到文末附录，契约与验收判据留在正文。
不改任何契约语义，只改文档位置。

## Confirmed Facts

- 现状 53 份 Markdown，合计 708,277 字节；最厚 7 份卡在 `max_file_bytes=24576` 边缘
  （`backend/storage-guidelines.md` 24570、`sessions-memory.md` 24567、`injection-runtime.md` 24559、
  `injection-chain.md` 24500、`scope.md` 24435、`backend/injection-chain-impl.md` 24417、
  `task-lifecycle.md` 24257）——整文件模型已到顶。
- 全仓目前零个 `## 附录` 标题（`grep -rn "^## *附录\|^## *Appendix"` 无命中），约定从零开始。
- 注入只发生在 `context compile`；`--check` 读磁盘原文，附录改不改都不影响校验覆盖。
- 契约块的识别依据：带 `{#anchor}` 的标题及其下的断言句、跨文件 `req:` 坐标、`Wrong vs Correct` 对照。

## Requirements

- 逐份判定「哪些段是纯说明」：命令清单、字段表、示例、历史备注搬附录；契约、判据、坐标、失效条件留正文。
- 附录内允许引用契约锚点，但不得新增契约（附录是注脚，不是第三个层级）。
- 不足 12KB 且没有纯说明段的文件允许不加附录——不为了统一而给它造附录。
- 每批结束立刻验：`specs --check` 零错误、`go test ./...` 绿、该批文件 compile 后附录不出现在块内。
- 逐份记录改造前后的注入字节数，形成对账表（落 `design.md`，不新建文档）。

## Acceptance Criteria

- [ ] 53 份全部判定完毕：需要附录的已搬完，不需要的在 `design.md` 里给出判定理由
- [ ] 每批 `specs --check` 零错误、零新增警告；`go test ./...` 全绿
- [ ] 契约零丢失：正文里的契约锚点数量与改造前逐份一致（`{#...}` 标题集合是改造前的超集）
- [ ] 全部完成后，`context compile --role implement` 对同一任务清单的注入字节数相比基线下降 ≥30%
- [ ] `git diff` 里不出现语义改写：只允许段落搬家与新增 `## 附录` 标题，不改契约句本身

## Deliverables

1. `.specrune/spec/**` 53 份文件的附录改造，按层分批提交（根目录核心 → `backend/` → `guides/` 与其余）
2. 体积对账表：逐文件改造前/后注入字节数，落 `design.md`

## Out of Scope

- 切分机制本身的改动（归 `11-23-spec-appendix-inject`）
- 契约内容的删减或合并（那是 `11-23-spec-cut-slim` 的口径）
- `specs --check` 规则变更
