# 预注册：agent 文本盲法消融

本文写于任何一次正式试验运行之前（`prepare.mjs r1` 只准备种子，不启动 agent）。正式运行以 `eval/results/r1/` 落盘为准；本文此后只允许追加「偏离记录」，不允许改判定规则。

## 1. 要回答的问题

仓库里面向 agent 的非结构化文本（AGENTS.md、skills、角色定义、`.specrune/spec`、宿主插件文档）分两层：

- 领域层 D：`.agents/skills/**`、`.pi/agents/**`、`.codex/**`、`.opencode/**`、`CLAUDE.md` 等入口文件（宿主启动时自动注入或按需加载）。
- 规格层 S：`.specrune/workflow.md`、`config.yaml`、`spec/**`、sessions、tasks、workspace（由 SpecRune 钩子注入会话上下文、由 skill 按需读取）。

根指令 R：`AGENTS.md` 中「工具视角」那一条（所有条件共享）。

要回答：D+S（完整）相对只有 R，是否带来可测的收益；D 单独（不带 S）是否足够。第二阶段再问：把 D+S 精简成 D′+S′ 之后是否不劣于原文。

## 2. 任务（取自本仓库真实历史）

| 任务 | 基线提交 | 参考修复 | 原始请求 |
|---|---|---|---|
| T1 pi 安装器不再写 settings.json | `a47f023d` | `b9c685e4`（PR #152） | `eval/tasks/T1/prompt.md`（逐字） |
| T2 `specrune init --force` 合并 config.yaml | `281ebd07^` | `281ebd07` | `eval/tasks/T2/prompt.md`（据 issue 复述） |

选择理由：一个是 Node/安装器任务，一个是 Go/CLI 任务；两个都有当时的自动化测试、规格和可黑盒验证的命令行行为；两个基线的 agent 文本合计约 400KB 量级，足以放大差异。

已知偏倚（如实记录）：T2 基线早于 HEAD 四天，其 A 条件的规格文本是 12-03 快照，不是 HEAD 版本；T1 基线与 HEAD 的 agent 文本只差 7 个文件。

## 3. 条件

三种条件只在「工作区里有哪些面向 agent 的文本」上不同，其余（代码、测试、工具、模型、提示词）完全一致：

- A 完整：基线提交原样（仅删除该任务自己的归档目录 `.specrune/tasks/<slug>`，防止抄答案）。
- B 仅领域层：A 再删除 `.specrune/` 下所有状态与规格（workflow.md、config.yaml、spec/**、sessions/**、tasks/**、workspace/**、.dispatch/**、.template-hashes.json、.version）。
- C 仅根指令：B 再删除 `.agents/.pi/.codex/.opencode/.claude/.cursor/.github/prompts`、`CLAUDE.md`、`GEMINI.md`、`.specrune/` 整个目录，并写入只含「工具视角」一条的 `AGENTS.md`。

每个种子都是 `git archive` 导出后的全新单提交仓库（无历史，`git show/log` 拿不到被删文本）。

## 4. 运行协议

- 执行模型 `magpie/zhipu/glm-5.4`，thinking=high，与日常开发会话一致。
- pi 1.8.0，`--print --mode json --approve`，默认工具（read/bash/powershell/edit/write）+ `grep/find/ls`；关闭扩展与 MCP；宿主目录是只含 `models.json` 的空目录。
- `AGENTS.md` 与 `.agents/skills/**` 由 pi 按默认规则发现（`--approve` 信任项目本地资源）：A/B 的 skill 描述会进系统提示、正文按需加载，C 只有最小 AGENTS.md——与日常使用中文本的注入路径一致。
- 每种条件 3 次重复（rep 1–3），每次都是全新 clone、全新会话；同一 rep 的 A/B/C 并行，rep 之间串行。
- 提示词 = 原始请求 + 统一尾注（只改工作区、不 commit/push/PR、不切分支、自验后简短汇报）。
- 上限：单次 75 分钟墙钟，或 12 分钟无输出 → 终止并按当时工作区评分。
- 失效重跑：会话崩溃、零工具调用、或审计发现泄漏（读了本仓库真实路径或别的试验目录）→ 该次作废，同条件补跑 1 次，最多补 2 次。仍不足 2 次有效 → 该比较「不确定」。

## 5. 评分

**主指标 M（盲评总分，0–10）**：评判模型 `magpie/workbuddy/deepseek-v4.1-flash`（与执行模型不同家族）读 `tasks/<T>/rubric.md` + 盲化 diff + 构建产物摘要，对每条功能要求给 1/0，对正确性、测试、一致性给 0–10。M = 10 × (0.6 × 要求通过率 + 0.4 × 三维均分/10)。每包独立评 2 次取均分。评判看不到：条件名、分支、SHA、提交说明、探测结果、其它包。

**盲化**：diff 去掉提交元数据；命中 `.specrune/`、任务 slug、技能名、PR 编号的字符串替换为 `‹redacted›`；二进制与超长文件截断。

**护栏 G（黑盒探测通过率）**：`tasks/<T>/probe.mjs` 对工作区成品做端到端命令行探测（基线上应当失败、参考修复上应当通过，运行前先用 `verify.mjs` 验证这一点）。探测不进入评判上下文。

**次要**：隐藏测试通过数（基线提交的测试 + 参考修复新增的测试）、gate（构建/gofmt/现有测试）、墙钟分钟、轮数、token、是否超时。

## 6. 判定规则（先定后跑）

1. **A 对 C**：保留 D+S，当且仅当 `median(M_A) ≥ median(M_C) + 2.0` 且 `median(G_A) ≥ median(G_C) − 5pp`。
2. **A 对 B**：保留 S（规格层），当且仅当 `median(M_A) ≥ median(M_B) + 2.0` 且 `median(G_A) ≥ median(G_B) − 5pp`。
3. **B 对 C**：保留 D（领域层），规则同上。
4. 未通过 → 删除较大文本集中比较小文本集多出的部分；通过的文本也只是「候选保留」，还要过第 1 步盘点（能变成 lint/测试/类型的一律变）。
5. 比较不确定（有效重复 < 2）→ 默认删除并在报告里标「低置信」。
6. **第二阶段 A′ 对 A（非劣性）**：保留精简版，当且仅当 `median(M_A′) ≥ median(M_A) − 1.0` 且 `median(G_A′) ≥ median(G_A) − 5pp`；否则只保留「已被 lint/测试接管」的删除，恢复其余原文。
7. 附带统计：n=3 时完全分离的精确置换 p=0.05（单侧），报告里给全部单值与分离标记，但决定只看上面的阈值规则。

## 7. 泄漏审计

解析每次会话的 jsonl：统计工具调用、`read/edit/write` 的路径、shell 命令里出现的文件路径，映射到仓库相对路径后：

- 读到 `C:\Users\jiasui\Documents\Repos\SpecRune`、`C:\Users\jiasui\.pi`（除 `models.json`）、`…\.specrune-ablation\_seeds|_refs|_bin`、或别的 `<task>/<cond>-r<rep>` 目录 → 判泄漏，该次作废。
- B/C 条件里出现任何对规格/技能文件内容的引用（文件已删，只能来自记忆或泄漏）→ 记为「记忆污染」，该次作废并报告。
- 产出「哪些文件从未被打开」清单：按条件列出注入字节、实际打开次数、首次打开时间。

## 8. 运行前必须通过的装置自检（`verify.mjs`）

- 基线种子：探测失败数 ≥ 2，gate 通过（现有测试绿）。
- 参考修复：探测全过，gate 通过。
- 评判模型对参考修复的盲评 M ≥ 7.0（否则 rubric 或评判不可用）。
- C 种子启动的会话 system 段里不包含任何 skill/规格文本（字节数核对）。

## 9. 偏倚与局限（如实告知）

- 每条件 3 次，只能发现大效应；规则阈值 2.0 分即为此设定。
- 两个任务都出自本仓库最近的提交，执行模型的训练数据可能包含公开历史；A/B/C 同等受影响，比较仍成立，但绝对分数可能偏高。
- T1 是「移除功能」任务，T2 是「改语义」任务；结论不外推到全新功能开发。
- 同一 rep 并行 3 个会话，API 限流可能让个别会话变慢；墙钟只作次要指标。
- SpecRune 的宿主扩展（`.pi/extensions`）被关闭：它注入的是运行时状态而非静态文本，不在被测范围。因此本实验衡量的是「文本可被读到/被列入系统提示」的价值，不包含钩子主动推进工作流的价值；对规格层 S 的估计偏保守。
- 联网未封禁：agent 可以上网查资料。审计会把「从 npm/GitHub 拉取 specrune 包或本仓库」记为外部取证，B/C 条件下等同于污染。
