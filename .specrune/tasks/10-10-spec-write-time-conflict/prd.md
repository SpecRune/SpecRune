# 写入规范时的矛盾检查与 supersedes 链

> 来源：llmwiki 的 **Ingest** 纪律——「新源进来时，LLM 不只是索引它，而是把它**整合**进既有 wiki：
> 更新实体页、修订主题摘要、**标出新数据与旧断言冲突的地方**」。
> 以及 gist 评论区（crajah）的关键论证：**写时解决矛盾比 lint 扫描发现便宜一个数量级**——
> lint 找矛盾是 pages² 的（两两比对 + 每个 comparison 一次 LLM 裁决），写时比较是局部的。
>
> 我们历史上恰好反着做：旧需求规格用「§N 只追加不重排 + 墓碑标注」，矛盾靠人**事后**补——
> 顶部那 24 行修订记录就是代价的证据，而且会漏。

## 目标

把「新契约与既有契约是否冲突」这道检查放到**写入时**，并让被取代的旧契约留下**显式的 supersedes 链**，
而不是靠事后清扫。

## 证据（现状，2026-10-10 实测）

- `.agents/skills/specrune-update-spec/SKILL.md` 已有纪律：「Read the target file first — understand its
  structure, avoid duplicates, find the right section」。**是纪律，不是机制**，且只覆盖「同一文件内的重复」。
- **跨文件冲突没有任何检查**：同一契约在两个主题文件里各说各话，闸门看不见。
- 本轮重构的实证：**`§57` 被两个不同特性占用**（`dispatch` 主题优先装配 vs prd 骨架对齐）——
  同一编号两个含义，长期无人发现。这正是「写入时不做冲突检查」的代价。
- 已有的相邻机制（可作为设计基础）：归档时从 `design.md` 自动抽 decision 进 `decisions/`（§44）、
  `requirements/` 层「正文只写当前契约」的规矩、`session log` / `mem` 的检索能力。

## 建议做法（待 design 定）

1. `update-spec` skill 里加一步**写入前检索**：用 `session log --grep` / specs 检索同一契约的既有描述；
   冲突则显式处理（把旧块改成指针，或标废弃）。
2. 约定 **supersedes 的显式形态**（例如块内一行「取代：`req:<file>#<slug>`」，或 `decisions/` 里的链），
   并明确闸门**是否需要**校验它。
3. 明确**不做**「自动检测语义冲突」：那仍是 LLM 判断，机制只保证「检索过 + 留了痕」。

## 验收草案

- [ ] `update-spec` skill 含写入前的冲突检索步骤，判据**可操作**（不是「注意不要冲突」）
- [ ] supersedes 形态落进 `requirements/index.md` 或 `backend/index.md` 的写作规范
- [ ] 闸门若校验该链，必须有负例测试；若不校验，须写明为何（避免「声明了但没人查」）
- [ ] 用一件真实的小改动试跑一次，检查它是否真的会拦住冲突

## 不在范围

- 不做矛盾的**自动**语义裁决（LLM 判断，不进 CI）。
