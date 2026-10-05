# 双份资产漂移与孤儿资产

PRD R3 的产出。同时记录一个 PRD 未预期到的高危发现：**已删除特性的 skill 仍暴露给模型**。

真值来源 = `core/internal/trellis/assets/`（embed 进二进制，平台无关）。
派生物 = `.agents/skills/`、`.opencode/commands/`、`.pi/prompts/`、`core/internal/trellis/scaffold.go`、
`core/internal/trellis/workflowtemplates.go`。

---

## 1. 逐文件 hash 比对：**21/21 全部一致，零漂移**

全量比对（不是抽样）：core 资产树 `skills/**` 全部 15 个文件 → `.agents/skills/` 同名路径；
`commands/*.md` 3 个 → `.opencode/commands/specrune/` + `.pi/prompts/`（按 start / continue /
finish-work 三个名字映射）。

```
总对数=21   一致=21   漂移=0   副本缺失=0
```

覆盖明细：

| core 资产 | 安装副本 | 结果 |
|---|---|---|
| `skills/*/SKILL.md` × 8 | `.agents/skills/<name>/SKILL.md` | 一致 |
| `skills/specrune-meta/references/*.md` × 4 | `.agents/skills/specrune-meta/references/` | 一致 |
| `skills/specrune-session-insight/references/cli-quick-reference.md` | 同名 | 一致 |
| `skills/specrune-spec-bootstrap/references/*.md` × 2 | 同名 | 一致 |
| `commands/{start,continue,finish-work}.md` | `.opencode/commands/specrune/` × 3 | 一致 |
| 同上 3 个 | `.pi/prompts/specrune-{start,continue,finish-work}.md` × 3 | 一致 |

**结论：PRD R3 的「资产漂移」这一类在本仓库不成立。** core 单份嵌入的设计（`embed.go:1-9`
注释明确论证过「按平台各存一份必然漂移」）目前是有效的。

### 1.1 反方向比对：6 个孤儿，精确锁定

同一套脚本反向跑（`.agents/skills/**` 每个文件 → core 是否有源）：

```
ORPHAN  specrune-channel/SKILL.md
ORPHAN  specrune-channel/references/command-reference.md
ORPHAN  specrune-channel/references/forum.md
ORPHAN  specrune-channel/references/progress-debugging.md
ORPHAN  specrune-channel/references/workers.md
ORPHAN  specrune-channel/references/workflows.md
```

**6 个孤儿全部属于 `specrune-channel`，无第二个案例。**

两个方向合起来说明一件事：**生成侧（core → 安装副本）完全同步，
但「删除」这个方向没有同步机制** —— 详见第 2.5 节。

---

## 2. 【高危】孤儿 skill：specrune-channel 仍暴露给模型，但命令组已删除

### 2.1 现状

| 检查项 | 结果 |
|---|---|
| `.agents/skills/specrune-channel/` | **存在**，6 个文件（SKILL.md + 5 references） |
| `.trellis/.template-hashes.json` | **收录 6 条** channel 哈希条目 |
| `core/internal/trellis/assets/skills/specrune-channel/` | **不存在** |
| `grep -r "specrune-channel" core/` | **0 命中** |
| `specrune channel --help` | **「未知命令: channel」**，退出码非 0 |
| 模型 `<available_skills>` | **在列**——本轮注入里可加载 |

### 2.2 残留 skill 的正文在推荐不存在的命令

`.agents/skills/specrune-channel/SKILL.md`：

```
L3 : description: Use SpecRune channel for live multi-agent collaboration,
      spawned worker agents, cross-agent review, progress inspection,
      forum channels, and channel log debugging.
L8 : `specrune channel` is the local multi-agent collaboration runtime.
L25: specrune channel --help
L26: specrune channel list --all
L34: specrune channel forum <board> --scope global
L35: specrune channel thread <board> <thread> --scope global
```

**实际后果**：模型按 description 匹配到「多 agent 协作 / 跨 agent 评审」类需求时会加载这个
skill，然后逐条执行 `specrune channel list --all` 之类**全部失败**的命令。
更糟的是它的 description 精准命中了真实场景（跨 agent 评审、进度检查），
所以它会**抢占**本该由 `specrune-check` / 子代理派发处理的意图，把会话带进死路。

### 2.3 时间线：怎么漏的

```
082dec4  feat: 平台资产全量对齐——commands + 9 skills 双平台落位
f128ae9  2026-09-26  refactor: 彻底移除 channel 多 Agent 运行时
         ├─ core/internal/channel/                        24 文件 ─┤ 删除
         ├─ core/internal/cli/channel*.go                 12 文件 ─┤ 删除
         └─ core/.../assets/skills/specrune-channel/        4 文件 ─┤ 删除
                     ↑ 注意：.agents/ 下的安装副本没动

fde9055  2026-10-03  docs(workflow): 移除 karpathy-ponytail 指引并同步生成产物
         └─ .agents/skills/specrune-channel/SKILL.md                +98  ← 重新出现
            .agents/skills/specrune-channel/references/*.md        +5 文件
```

`f128ae9` 删了源资产，**没清本仓库自己的安装副本**；`.agents/` 直到 `fde9055` 才首次被 git 跟踪，
于是一个从 09-26 起就存在的孤儿在 10-03 被提交进仓库。

### 2.4 规格漏掉了这一条存量交代

`docs/需求规格.md:12`（v0.1.2 修订记录）确实写了存量交代，但只提了一个目录：

> 存量交代：历史版本 init 过的仓库可能残留 `.trellis/workflow/agents/` 孤儿文件
> （agent 定义基建随本次一并移除，uninstall 不再清理该目录），可手动删除。

**`.agents/skills/specrune-channel/` 不在这条交代里。** 规格以为孤儿只有
`.trellis/workflow/agents/` 一处，实际 skills 目录也漏了。这是规格层面的缺口，
不是实现层面的疏忽。

### 2.5 机制缺陷：为什么 `specrune update` 永远看不见它

`core/internal/trellis/updater.go:79-83`：

```go
paths := make([]string, 0, len(templates))
for p := range templates {          // ← 只遍历「本次模板集合」
    paths = append(paths, p)
}
```

`AnalyzeChanges` 的分类循环**只遍历当前模板集合的 key**。一个记在
`.template-hashes.json` 里、但已不在模板集合中的路径，**永远不会被分类**：

- 不会被判成 `ChangeUserDeleted`（那条分支要求路径先在 `templates` 里）
- 不会被清理
- 不会被报告

清单说「我们管这个文件」，代码却永远不来看它 —— **清单与代码的覆盖范围不一致**，
孤儿因此对 update 完全隐形。

对照 `core/internal/trellis/workflowtemplates.go:13` 的既有注释，说明这个坑团队踩过一次：

> 必须**移除**哈希条目——否则 update 会静默地把用户选定的变体覆盖回 native。

那次的后果是「错误覆盖」，这次的后果是「彻底隐形」。同一个根因（清单与模板集不同步），
两种不同的症状。

---

## 3. 待查

| # | 问题 | 为什么没定论 |
|---|---|---|
| Q1 | `references/command-reference.md` 与 `references/progress-debugging.md` 从哪来 | `f128ae9` 在 core 侧只删了 4 个文件（SKILL.md / forum / workers / workflows），不含这 2 个。但 `.agents/` 里现在有 6 个。来源不明——可能是更早版本的安装残留，也可能是手写 |
| Q2 | `.agents/` 下的 channel 副本具体是哪次 `init`/`update` 落的 | git 无法回答：`fde9055` 之前 `.agents/` 未被跟踪，磁盘历史无记录 |
| Q3 | 其它已安装过旧版本的用户仓库是否有同类孤儿 | 需要在别的项目上跑一次「清单条目 vs 模板集合」的差集才能确认，本仓库只有一个样本 |

---

## 4. 给修复的建议（本任务不执行）

| 优先级 | 动作 | 理由 |
|---|---|---|
| P0 | 删 `.agents/skills/specrune-channel/` + 清 `.trellis/.template-hashes.json` 里 6 条 channel 条目 | 模型当前可加载它并执行不存在的命令 |
| P0 | 让 `AnalyzeChanges` 覆盖「清单有、模板集没有」这个差集，至少**报告** | 否则任何未来删除的资产都会留同样的隐形孤儿 |
| P1 | 需求规格 §6.1-10 的存量交代补上 `.agents/skills/` | 规格只提了 `.trellis/workflow/agents/` |
| P2 | 加一条守护测试：模板集合与清单条目的差集必须为空 | 把 Q3 那类问题挡在 CI |