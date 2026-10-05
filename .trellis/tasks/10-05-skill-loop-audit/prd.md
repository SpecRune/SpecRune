# 调研 skill 与流程闭环漏洞

## Goal

审计 SpecRune 自身（不是业务项目）的 skill / command / agent / workflow / 注入链，
产出一份**可排序的漏洞清单**，回答一个问题：这套机制自己教出来的闭环，在自己身上断在哪几环。

背景：`specrune-update-spec` 被观察到「不主动」。已定位到 workflow 层引线断裂
（面包屑不点名 skill、3.3 正文不点名、Phase 3 缺 3.1、start.md 指向不存在的
anti-rationalization 小节）。本次要把这个个案扩成全局审计——同类断裂很可能不止一处。

## Requirements

### R1 审计对象与真值来源

- 对象：`.agents/skills/` 下 9 个 skill、`.opencode/commands/` 下 3 个 command、
  `.opencode/agents/` 下 3 个 agent、`.trellis/workflow.md`、
  `core/internal/trellis/assets/` 下的生成侧资产、注入链
  （`ocplatform/plugin.ts`、`piplatform/extension.ts`、Go 侧 `BuildBreadcrumb` 等）
- 真值来源是 **core 侧资产**（`core/internal/trellis/assets/`），安装副本（`.agents/`、`.opencode/`、`.pi/`）
  是它的派生物。两者漂移要单列一类漏洞
- **禁止 import / 复制上游 Trellis 代码**（clean-room）。审计只读本仓库

### R2 必查的五类漏洞

| 类 | 问题 |
|---|---|
| **可达性** | 每个 skill 是否至少被一处「每轮注入」或「用户可直接触发」的表面点名？还是只被别的 skill 顺口提及 |
| **引用完整性** | skill / command / workflow 里指向的文件、小节、skill 名是否真实存在（含跨副本死链） |
| **编号与序列** | `#### N.M` 步骤序列是否连续、是否与面包屑/正文互相引用一致、有无孤立编号 |
| **闭环断点** | 「学到 → 捕获 → 落 spec → 回灌到下一次 before-dev」这条链每一环的输入输出与断点 |
| **指令矛盾** | 同一件事在 workflow / command / skill 里说了不同的话，或互相矛盾 |

### R3 覆盖硬性下限

- 9 个 skill **每一个**都要有一行结论：可达性（谁点名它）+ 是否有死链 + 闭环角色
- 3 个 command、3 个 agent 逐一核对
- 「双份资产」逐文件 hash/内容比对，列出漂移清单

### R4 输出形态

- 每条漏洞必须可定位：文件路径 + 行号 + 原文摘录
- 每条漏洞必须可判断严重度，并给**根因分类**（缺路由 / 死链 / 措辞无触发词 / 资产漂移 / 结构空洞）
- 明确区分「已确认的漏洞」与「存疑待查」
- 只调研不修。不改任何 skill / workflow / 资产文件

## Acceptance Criteria

- [x] 9 个 skill 全覆盖，每个都有可达性判定与闭环角色定位
      → `research/skill-reachability.md` 总表 9 行 + 展开 9 节
- [x] 每条漏洞带 `文件:行号` 与原文摘录，无「大概在某处」
      → check 派发抽验 31 条断言，订正 4 处锚点/数字偏差
- [x] 产出闭环断点分析：明确指出断在哪一环、该环的输入是什么、为什么没接上
      → `research/closed-loop-report.md` 第七节，定位三处独立断点
- [x] 双份资产漂移清单（core 资产 vs 安装副本）已产出
      → `research/asset-drift-and-orphans.md`，全量 21/21 正向 + 6 孤儿反向
- [x] 漏洞按根因分类 + 严重度排序，给出修复优先级建议
      → `research/closed-loop-report.md` 第八节 P0–P3
- [x] 未修改任何 skill / workflow / 资产文件（本任务只写 `research/`）
      → `git status --porcelain` 仅 `?? .trellis/tasks/10-05-skill-loop-audit/`

## Notes

- 已确认的第一批漏洞（`specrune-update-spec` 那条链）作为已知结论输入，不必重复论证，
  但**要验证它是不是孤例**——同类断裂有几处是本次的核心产出
- 本任务是调研任务，产出物是 `research/*.md`，不是代码