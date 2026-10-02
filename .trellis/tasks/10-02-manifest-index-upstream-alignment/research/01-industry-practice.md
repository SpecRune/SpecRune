# D1 裁决依据：业界怎么处理「清单引用的规范内联 vs 索引行」

调研日期 2026-10-03。来源为一手原文全文抓取（非二手转述）。

## 证据质量说明

**本次调研的检索工具不可用**：`websearch` 对任何查询（含 "prompt caching" 这类必然有结果的
热门词）一律返回「No search results found」——是工具故障，不是主题无结果。因此**没有做广泛
的检索式调研**，只拿到两份最权威的一手来源直接抓取：

1. Anthropic《Effective context engineering for AI agents》（2025-09-29，全文已读）
   https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents
2. Chroma《Context Rot: How Increasing Input Tokens Impacts LLM Performance》技术报告
   （18 个模型，全文已读）https://research.trychroma.com/context-rot

这两份足以回答「业界怎么做」，但**不能声称覆盖了业界全貌**——没有横向对比 Cursor / Aider /
Cline 等工具的实际实现。

---

## 一、业界的答案是明确的「混合」，不是二选一

Anthropic 原文点名 Claude Code 采用混合模型：

> "In certain settings, the most effective agents might employ a hybrid strategy, retrieving
> some data up front for speed, and pursuing further autonomous exploration at its discretion."
>
> "Claude Code is an agent that employs this hybrid model: **CLAUDE.md files are naively
> dropped into context up front**, while primitives like glob and grep allow it to navigate its
> environment and retrieve files just-in-time"

拆开就是两层：

| 层 | 内容 | 投递方式 |
|---|---|---|
| **策展层** | CLAUDE.md —— 人工撰写、小、普适 | **直接内联进上下文** |
| **探索层** | 源码、文档等大而任务相关的内容 | glob/grep 按需拉取 |

其余部分同向：

- **just-in-time 策略**：「maintain lightweight identifiers (file paths, stored queries, web
  links) and use these references to dynamically load data into context at runtime using tools」
- **渐进披露**：「allows agents to incrementally discover relevant context through exploration…
  file sizes suggest complexity; naming conventions hint at purpose」
- 指导原则是「**the smallest possible set of high-signal tokens**」——注意不是「smallest
  tokens」，而是「smallest set of **high-signal** tokens」。信号才是判据，字节不是。

**代价被明确承认**：运行时探索比预取慢，且「Without proper guidance, an agent can waste context
by misusing tools, chasing dead-ends, or failing to identify key information」。

## 二、关键的反转：索引行对 `read` 工具是**负优化**

这是本次调研推翻了直觉的地方，也是 D1 真正的决定性因素。

宿主的 `read` 工具**返回整个文件**。于是对一个「清单列了、子代理最后也读了」的文件：

| 方案 | 子代理实际消耗 |
|---|---|
| 内联 | 文件正文一次 |
| 索引行 → 子代理再 `read` | **索引行 + 文件正文 = 比内联更多** |

即**索引行只在子代理压根不读该文件时才省**。而清单是人工/AI 策展出来的，条目大概率会被读。

这与 Chroma 的实测一致——退化来自**不相关内容**，而不是长度本身：

> "Even a single distractor reduces performance relative to the baseline (needle only), and
> adding four distractors compounds this degradation further."

Distractor 的定义是「topically related to the needle, but do not quite answer the question」
（**相关但不回答问题**）。而 LongMemEval 对比显示，聚焦输入（~300 tok）远优于全量输入
（~113k tok）：

> "Adding irrelevant context adds the additional step of identifying what is relevant, forcing
> the model to perform two tasks simultaneously."

关键推论：**清单里「相关」的条目不是 distractor**。退化风险来自清单被灌水（塞入勉强相关的
规范），而不是来自「该读的规范内联了」。所以判据不是字节数，是**策展质量**。

## 三、我们的场景与 Claude Code 的两个实质差异

### 差异 1：注入次数与生命周期完全不同

| | Claude Code 的 CLAUDE.md | SpecRune 的清单注入 |
|---|---|---|
| 注入次数 | 每轮、每会话、贯穿长对话 | **每次子代理派发一次** |
| 目标窗口 | 会持续增长的主循环 | **全新的、一次性的子代理窗口** |
| 缓存 | 需考虑 prefix 失效 | 不涉及 |

### 差异 2：Anthropic 明确认可子代理烧掉大量 token

> "Each subagent might explore extensively, using **tens of thousands of tokens or more**, but
> returns only a condensed, distilled summary of its work (often 1,000-2,000 tokens)."

子代理上下文被隔离在子代理内部、只有蒸馏结论回主循环——这正是子代理模式的价值所在。
**一次性 30–75KB 落在新鲜子代理窗口内，与 Anthropic 描述的「tens of thousands of tokens」
量级一致**，不违背其建议。

## 四、为什么上游 Trellis 走到「只索引」——那是过度矫正

上游的动机是**无界**：

- #441 / #464：2MiB、1.5MB 文件完整进每个 SessionStart
- #532：同路径两份清单各内联一次 → 1,015,618 字节 ≈ 253,905 tokens

那是**没有预算封顶**的问题。我们已经在 `10-02-injection-confirmed-defects` 里用
`max_total_bytes=131072` + 候选去重堵掉了（该任务 AC6/AC11 已落地并有断言）。

**上限之内的内联，与「无上限」是两个不同的问题。** 把上游针对无界的终态照抄过来解决不了
「策展质量」这个真正的风险。

## 五、实测基线（本机 2026-10-03）

| 任务 | 子代理派发 JSON 大小 |
|---|---|
| 09-26-web-console | 86.8 KB |
| 09-26-task-cli-finish-done | 82.3 KB |
| 09-26-pi-subagents | 56.3 KB |
| 09-26-specs-check | 38.1 KB |
| 09-26-env-contract | 32.7 KB |

对照：Claude Code 的 CLAUDE.md 实践规模通常在 1–5 KB 量级。**我们比它高一个数量级**——
这是「清单被灌水」的可观测信号，而不是「内联」本身的错。

## 六、结论与推荐

**推荐 (c) 维持内联 + 保留预算封顶**，但把重心从「压体量」移到「守策展质量」：

1. 业界（Anthropic）把**策展层内联**、把**大而任务相关的内容**按需拉取。清单是策展层，
   它指向的 spec 正是「本任务要读的内容」——不是「探索层」。
2. 索引行在本项目的工具语义下**是负优化**（read 返回整文件 → 重复付费）。
3. 一次性新鲜子代理窗口 + Anthropic 明确认可子代理烧大量 token → 30–75KB 在可接受区间。
4. 上游的索引终态是为解决「无界」，我们已有预算封顶，照抄是过度矫正。

**真正该监控的信号**：单个清单派发体积是否持续增长。86.8KB 是观测到的最高值，逼近但未超
128KB 预算；若出现接近或超预算的派发，说明策展在退化（正是 context rot 的输入）。

**会改变这个判断的条件**（任一成立则重估）：
- 出现实证：子代理在有内联正文的情况下**仍不遵守**规范 → 那说明内联无效，索引行也无济于事
  （该找的是清单质量或提示位置，而非投递方式）
- 单次派发反复逼近或突破 128KB 预算 → 该考虑拆分清单或分层，而非全局改索引
- 清单条目数与规范实际相关性显著脱节 → 治理点在策展流程（`specrune-brainstorm` 的清单填写
  环节），不是投递机制
