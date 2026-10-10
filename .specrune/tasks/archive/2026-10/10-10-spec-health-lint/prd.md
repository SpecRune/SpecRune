# 规范健康度检查：孤儿检测 + 语义层 lint

> 来源：llmwiki（Karpathy《LLM Wiki》）的 **Lint** 操作——「定期让 LLM 给 wiki 做体检：页面间的矛盾、
> 被新源取代的过时断言、**没有入链的孤儿页**、提到却没有独立页面的概念、缺失的交叉引用、可联网补的数据缺口」。
> 我们的对应物是 `.specrune/spec/**`，但目前只有「引用是否指向存在的东西」这一层机械闸门。

## 目标

给规范体系补上「**健康度**」这一层：一条机械的孤儿检测进 CI 闸门，一套按需的语义体检（agent 执行，**不进门禁**）。

## 证据（现状，2026-10-10 实测）

- `specrune specs --check` 只有四类：`index-ref` / `path-ref` / `anchor-ref` / `path-example`——全是
  **引用存在性**；`rg 'orphan|孤儿' core/internal/trellis/speccheck.go` **零命中**。
- 于是「一个规范文件没有任何 `index.md` 收录、也没有任何引用指向它」这种孤儿状态**无人发现**。
- `.specrune/spec/requirements/index.md` 已有 `## 文件清单` 表——孤儿检测的现成基础。
- **语义层完全没有机制**：同一契约在多处措辞不一致、被后续决策取代却未标废弃的段落、反复出现的
  gotcha 却没有对应 thinking guide——这些都得靠人偶然撞见。

## 建议做法（待 design 定）

1. **机械部分进闸门**：新增一类问题——`requirements/` 与 `backend/` 下的 `.md` 未被本层 `index.md`
   的文件清单收录 → 报 `index-orphan`。理由：纯机械可判、零误报、与现有闸门同源，能进 CI。
2. **语义部分做成 skill**：周期性地找矛盾、过时断言、该立页而未立的概念。**不进 CI**——语义判断
   必然有假阳，进了门禁就会被人学会绕过。
3. 复用 `speccheck` 既有的输出形状与退出码约定：真错误进退出码，分类项进「逐条列出但不计退出码」。

## 验收草案

- [ ] `specs --check` 能在「有规范文件未进 index 清单」时报红（含负例 Fixture）；干净仓不误报
- [ ] 新类别的语义与退出码归属写进 `requirements/consistency.md`
- [ ] 语义体检以 skill 形式存在，且**不**参与 CI 退出码
- [ ] 对当前仓跑一次，输出逐条列出、可人工审计（「分类而不是隐藏」）

## 不在范围

- 不做 embedding / 向量检索（llmwiki 的结论：~100 来源规模下 index + agent 阅读就够）。
- 不做跨仓库聚合。
