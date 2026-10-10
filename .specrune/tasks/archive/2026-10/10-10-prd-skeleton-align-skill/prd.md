# 任务 prd.md 骨架与 brainstorm skill 对齐

来源：在新 worktree 里检查「创建 task 时模板是否有一致性冲突」时发现，
`task create` 写出的 prd.md 骨架与 Phase 1 实际遵循的章节集不一致，导致每份
新 prd.md 都被重排格式。

## Goal

让 `task create` 的 prd.md 骨架、workflow §1.1 的写作指引、brainstorm skill 的
Artifact rules 三处对 prd.md 章节的描述一致，消除「新任务 prd.md 在 Phase 1 被
纠正格式」的返工。

## Confirmed Facts

- 骨架 `DefaultPRDContent`（`core/internal/trellis/io.go`）产出 `## Goal` /
  `## Requirements` / `## Acceptance Criteria` / `## Notes`，其中 Notes 三条是给
  作者的写作说明（实测：新建任务 prd.md 即长这样）。
- native workflow §1.1（`core/internal/trellis/scaffold.go`，安装副本
  `.specrune/workflow.md`）只列 Goal / Requirements / Acceptance Criteria。
- tdd workflow §1.1（`core/internal/trellis/workflowtemplates.go`）只讲测试、不列章节。
- brainstorm skill 的 Artifact rules（`.agents/skills/specrune-brainstorm/SKILL.md`
  与嵌入副本 `core/internal/trellis/assets/skills/specrune-brainstorm/SKILL.md`）声明
  prd.md 含 goal and value / confirmed facts / requirements / checkable acceptance
  criteria / out of scope / blocking open questions。
- 全仓 grep 无测试引用 `DefaultPRDContent` 正文；需求规格此前没有一节定义普通任务的
  prd 骨架。
- 骨架注释自称「与上游逐字一致」，与 §1.2 clean-room「不复制上游模板内容」相抵。

## Requirements

- R1：骨架章节 = Goal / Confirmed Facts / Requirements / Acceptance Criteria /
  Out of Scope / Open Questions，顺序固定；不再输出 `## Notes` 写作说明。
- R2：native 与 tdd 两份模板的 §1.1 点名同一章节集。
- R3：安装副本 `.specrune/workflow.md` 与 native 模板一致；`.template-hashes.json`
  的 workflow 哈希同步。
- R4：规格先行——`docs/需求规格.md` 追加 §57；`disk-format.md` §4 记同一骨架；
  弃用「与上游逐字一致」声明。
- R5：加测试钉住三处（骨架 / 模板 §1.1 / skill Artifact rules）一致。

## Acceptance Criteria

- [ ] `DefaultPRDContent` 的二级标题集合与顺序等于六章节，且不含 `## Notes` 与旧写作说明。
- [ ] native 与 tdd 模板 §1.1 均含六章节名。
- [ ] `.specrune/workflow.md` §1.1 与 native 模板一致，哈希与磁盘一致。
- [ ] `docs/需求规格.md` 有 §57（只追加，§1–§56 不动），`disk-format.md` §4 记同一骨架。
- [ ] `cd core && go build ./... && go vet ./... && go test ./...` 全绿（含 `TestSpecCheckGate`）。

## Out of Scope

- 不改 brainstorm skill 的正文（它是权威）。
- 不改 bootstrap / joiner 任务的 prd（`WriteInitTaskSkeleton` 另一物种）。
- 不回填已归档任务的 prd.md。

## Open Questions

（无）
