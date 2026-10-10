# 决策记录：10-10-research-lane-hygiene

- 来源任务：`.specrune/tasks/archive/2026-10/10-10-research-lane-hygiene`
- 归档日期：2026-10-10
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`requirements`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 备选方案

（"否决了哪些做法 + 为什么"）

| 备选 | 否决理由 |
|---|---|
| **B：快照落 `.specrune/.state/research-refs/`**（运行期缓存） | 本仓来源靠 `revision` + `git show` 就能重放，快照是冗余；且要新造缓存目录与物化逻辑，违"简洁阶梯"。只在"仓库外 URL 来源要离线复现"时才值得，本轮不做。 |
| **闸门只查子目录，不禁顶层非 `.md`** | `research/foo.js`、`research/xx_ref.md` 会漏网；顶层 `.txt` 与子目录同属"车道越界"，分开禁需要两套判据。 |
| **闸门降为 warning（不拦退出码）** | 不拦脚本 / CI，等于只提醒；与"不进仓库"的目标不匹配。 |
| **把闸门接进 `specs --check`（借 CI）** | `req:consistency` 的扫描面按 R8 明确排除 `.specrune/tasks/**`（历史冻结）；扩面是另一处契约变更，且 `doctor` 已是 research 校验的既定出口。 |
| **收调研代理的 `write` / `bash`** | "硬写路径执法"是另一轴，改动面大（各家平台 frontmatter 工具集不同）；本轮先用"模板禁令 + 事后闸门"达成。 |
| **改 codex 变体模板** | codex 代理指令是 `Do not edit files`，本就不落文件，无 `_refs/` 风险。 |
| **`.gitignore` 兜底 `research/_refs/`** | 治标：只挡固定名字，且 `research/` 是任务工件面、要随归档提交，gitignore 会误伤报告本身；且不解决"代理乱建目录"的根因。 |
