# 上游 Trellis 注入机制调研

调研日期 2026-10-02。来源为公开 issue / PR / docs 正文，**未克隆、未读取上游源码**（clean-room）。

对标项目：mindfold-ai/Trellis（TypeScript，非 Python；14.8k stars，最后推送 2026-09-29）。

## 值得学的机制

### 1. 清单即索引，不是载荷 ← 最重要

我们 `materializeFile`（`context.go:581-637`）做的正是上游已废弃的事：内联文件正文。

上游代价（跨 4 个版本、6 个 PR 才在全部适配器收敛）：

| Issue | 症状 | 状态 |
|---|---|---|
| #441 / #464 | 2MiB、1.5MB 文件完整进每个 SessionStart prompt | 已修（v0.6.9） |
| #532 | 同路径在两份 jsonl 中各出现一次 → 正文内联两次，**1,015,618 字节 ≈ 253,905 tokens** | 已修（PR #540） |
| #535 | OMP 适配器绕过 #441 的修复，1MB 全量内联 | 已修（PR #543） |

**关键教训**：同一概念错误在 3 个独立适配器里各犯一次。这是重实现者的标准坑。

最终形态：只渲染 `path (size) — reason` + 显式读取指令；按 canonical real path 去重，内容 hash 作第二级；二进制与非法 UTF-8 永不内联；读取做仓库围栏（拒绝绝对路径与 `../`，见 #580 → PR #584）。

### 2. 路径作用域的按需投递（价值最高）

spec frontmatter 声明 `paths:` glob；agent 触碰文件时才投递管辖该文件的 spec（PR #468 / #481 Codex / #492 OpenCode）。

投递阶梯：
- 首次触碰 → 全文
- 窗口内未变 → 静默
- 超窗口 → 短票据（路径 + 读取提示）
- 内容变更 → 重投全文
- 会话被 compact/clear → 下次触碰重投全文

妙处：三态让规则**永不撒谎**——票据永远声明「去读原文」，既省 token 又不假装规则还在上下文里。

### 3. 握手式「拦一次」

对不要求先读文件就能改的平台（Codex `apply_patch`、OpenCode `write/edit/apply_patch`），首次匹配到 spec 时把规则作为模型可见内容返回并**拒绝该次变更**，模型读到后自动重试即放行（PR #481 / #492）。

要点：**只有「新投递全文」才拦，票据刷新绝不拦**；严格 fail-open，其余一律不阻断宿主工具调用。

### 4. append-only 增量更新取代原地刷新（注意未合并）

新鲜度的正解不是重写历史，而是：首次全量投递进稳定槽；此后每用户 turn 最多一条 append-only 更新消息，逐文件降级 `unified diff → 全文 → [omitted]`；按内容哈希比对而非只看 mtime。

即 PR #604，**至今未合并**（最后活动 2026-09-04），#595 仍 open。我们有先手机会。

### 5. 低成本高回报

- **注入体量自检**：维护者要求 PR 带一条断言「vanilla 安装下 session-start 输出 < 15KB」（#154）。
- **前缀稳定断言**：跑 N 轮断言第 i 轮是第 i+1 轮的字节前缀（上游等价物：`second.systemPrompt === first.systemPrompt`，PR #392）。
- **有界 git 扫描**：polyrepo 兜底加仓库数上限与超时（#491：596 子仓库 → 1788 次串行 git → >60s 无输出；PR #497 修复）。
- **per-turn 逃生口**：`prompt_injection.skip_keyword` 默认 `no-trellis`，词边界匹配、大小写不敏感、仅当轮生效（#427 / PR #586）。

## 必须避开的坑

### 别在原地重写已注入的历史 ← 两次回归换来的教训

`#533`（上下文不随文件刷新）→ `#541`（修好了）→ `#595`（prompt-cache 前缀被打断，命中下降）。
修 freshness 却赔上 cache 命中。增量状态只能 append，不能原地重写。

### 静默失败是头号敌人

- #573：78 个任务中 41 个（**53%**）在零规范下开工；`validate` 把 0 条真实条目显示为绿色且 exit 0。
- #567：hook `exit 0` 静默退出，无任务上下文且 transcript 无任何线索。
- #154：宿主截断注入到 ~2KB 却不报错，ACTIVE TASKS / CURRENT TASK 全部不可见。

**我们在这点上明显更好**：`plugin.ts:468-483` 把 dead / timeout / empty / error 四种情况分别说清。这块不用改。

### 上下文拼进 argv 会炸

Windows `CreateProcess` 命令行上限 32,767 字符；244KB 上下文 → `spawn ENAMETOOLONG`，且因 stdio 被丢弃而完全静默（#554 → PR #555 改走文件传入）。

### 正在退役共享 tracked 上下文索引

#617 + PR #618 要求彻底移除 developer identity 与 workspace 机制，理由是并发任务 / worktree 争抢同一批 tracked 文件（#415、#284）。

**我们的 `.trellis/workspace/` 仍是 tracked 且被 git 管着**——同一个雷，只是还没踩。方向：canonical 事实按 session/task 独立存，索引降级为可重建投影（最好 gitignored）。

### 不要解析宿主 transcript

格式是宿主内部实现，不进契约。上游明确划出契约之外，并为此扫描过 136 份真实 transcript。

## 行业实践（已读一手来源）

- **Anthropic prompt caching**：按 `tools` → `system` → `messages` 顺序建前缀，某层变更使该层及之后全部失效。**关键陷阱**：把 breakpoint 打在每轮都变的内容上 → 每轮既写又读不到（回溯只找历史请求写过的条目）。
- **OpenAI prompt caching**：要求整个渲染后前缀精确匹配。明确点名「给已有消息追加内容会让旧端点落在消息内部」→ 应保留原消息、追加新消息。时间戳 / session id 这类每轮变字段应排在前缀**末尾**而非开头。
- **context rot**（Chroma 技术报告）：性能随长度一致退化；**单个干扰项就显著掉分**。「关键不只是信息在不在上下文里，而是怎么呈现」。注意：该报告评测 Claude 4 / GPT-4.1 一代，外推到 2026 年模型需谨慎。
- **子代理隔离两派对立**：Anthropic 主张 orchestrator-worker（子代理是智能过滤器），Cognition 反对并行子代理做实现（各自做出冲突决策）。综合读法：搜索/调研/只读审查用隔离新鲜上下文；并行写代码须带显式决策契约。

## 建议的裁决顺序

1. 清单改索引（收益最大、影响面 = `materializeFile` 契约）
2. 两条自检断言（体量 + 前缀稳定）—— 极低成本，且为后续改动兜底
3. 按需投递 + 握手拦截（新增能力，需先定状态存储与 compact 边界语义）
4. append-only diff 更新（等上游 #604 结论或自行实现）

## 不建议做

- 不解析宿主 transcript 推导状态。
- 不维护跨会话共享的 tracked 上下文索引。
- 不让并行子代理各自做实现决策。
- 不把注入策略锁死在生成文件里（用户会手改，然后撞模板哈希，#638 / #620）——策略走配置，生成文件只做渲染。