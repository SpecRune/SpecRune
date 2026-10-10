# 修复 OpenCode 插件逐轮注入接错 RPC 方法

## Goal

让 OpenCode 宿主真正拿到逐轮上下文：修掉三个叠在同一条注入链上的缺陷，使「无活跃任务 → 零注入 → 无 phase 引导」不再成立。

## 背景

2026-09-27 一次跨 12 个官方文档页的对比调研中，agent 在 OpenCode 宿主里全程未建任务、未加载任何 `specrune-*` 技能就直接交付。顺着「为什么没建任务」反查，发现不是一个问题而是**三个缺陷叠在同一条链上**，且三者症状同表（都是「OpenCode 绑不上 session / 注不进上下文」），任何单个修好都只让症状减轻：

| # | 缺陷 | 位置 | 状态 |
|---|---|---|---|
| 1 | 逐轮 `context` 钩子调 `context.compile`（子代理派发专用，要求已绑定任务）→ 无任务时业务错误被静默跳过，零注入 | `ocplatform/plugin.ts` | 已修（§23） |
| 2 | 票据正则只认裸 `specrune`，不认 `bin\specrune.exe` → Windows 上票据桥从未生效，指针绑不上 | `ocplatform/plugin.ts` | 已修（§24） |
| 3 | 逐轮预算 200ms，而 `session.context` 实测净成本 **372ms** → 稳定段/易变段每轮静默超时 | 预算 vs `BuildSessionContext` | **未修，需决策** |

缺陷 1、2 由本任务修（规格 §23 / §24）。缺陷 3 不在本任务范围内——它不是接线错误，是预算与实现成本不匹配，且修法有多种（见「待决」）。

## Requirements

- 改行为先改规格：§23（注入接线）、§24（票据形态）已按 §N 只追加规则落地。
- 逐轮注入与 Pi 侧同构：`session.context` stable 进 `system`、volatile + `workflow.state` 进 `messages`（§4.3-1 的二分在两个宿主上必须一致）。
- 易变内容禁入 `system`；`messages` 的改动只影响当次模型调用。
- 任何降级都要说话：dead / timeout / error 三态各有日志（§3.4「降级可以，静默不行」）。
- 不改 Pi 侧行为（实测正确，本次是照它对齐）。
- 不引入新的宿主侧契约；`Message` 形状按实测 `{id, role, content, metadata}`（`content` 不是 `parts`）。

## 实现要点

- `session.context` 新增 `mode="split"`：一次 `BuildSessionContext`、两段渲染。分两次调会把 git 成本翻倍，直接顶穿 200ms 预算——实测分两次时首次 stable 段 timeout、紧接着的 volatile 段却能过，冷热差异就是证据。
- 删除 `context.compile` 调用与随之失效的 `mapAgent`。
- `prompt` 钩子暂存用户 prompt（`context` 钩子不携带 prompt，而 `workflow.state` 要它做跳过关键字判定）。

## Acceptance Criteria

- [x] 插件不再调用 `context.compile`，改走 `session.context` + `workflow.state`
- [x] `mode="split"` 在守护进程与 `localSessionContext` 两侧同构实现
- [x] `Message` 用 `content` 字段（有守护测试挡住 `parts`）
- [x] stable/volatile/面包屑三种降级路径各有日志
- [x] 票据正则认路径前缀与 `.exe`，且不放宽到误匹配
- [x] `go build ./...` / `go vet ./...` / `go test ./...` 全绿
- [x] e2e：`opencode run --standalone` 打印注入字节数
- [x] e2e：`.trellis/.runtime/shell-tickets/` 落下本会话票据，`task current` 读回任务
- [x] 面包屑实测注入进 agent 上下文，`task start` 绑定成功

## 待决（不在本任务范围）

1. **200ms 预算 vs 372ms 实测**——需要决策。选项见下。
2. **`{task}` 占位符从未被替换**——`workflow.md` 五个 workflow-state 块与两个内置模板都含字面量 `Active task: {task}`，渲染侧无替换逻辑，两个宿主都受影响。已记入 §24.3。

## 待决 1 的选项

| 方案 | 做法 | 代价 |
|---|---|---|
| A 提预算 | `session.context` 单独给 1500–2000ms | 与 §4.3-3「单次取上下文 200ms」直接冲突，需改规格；且每轮可能拖 2s |
| B 守护进程缓存 | 按 `(repo, contextKey)` 缓存 `BuildSessionContext`，用已有的文件监听 + `state.changed` 失效 | 稳态接近 0ms，但冷启动首轮仍超 200ms，仍需 A 兜底 |
| C 只调一次 | 逐轮只取 volatile，stable 在握手时取一次缓存住 | 改动最小；但 stable 段的身份/路径在会话中基本不变，语义上成立——需确认没有会话中途变的情况 |

我的推荐：**C + B**。C 是语义上正确的切分（stable 本来就是「会话内不变」），B 解决 volatile 每轮跑 git 的成本。A 单独用会把「不阻塞推理循环」这条硬约束打开一个洞。

## Notes

- **教训一：`init --force` 会静默覆盖用户改过的 `.trellis/workflow.md`**（删掉 12 行本地 karpathy-ponytail 规则），且会按 `--developer` 覆写 `.developer`、多建一个 `workspace/<name>/`。`update` 的三向判定不会（它把 workflow.md 判为「被你改过，需要决定」）。**重铺资产只能用 `update --skip-all`，不能用 `init --force`。** 本次已用 `git checkout` 还原 workflow.md；`.developer` 原值是 gitignored 的，`initialized_at` 已被刷新，不可恢复。
- **教训二：开发构建下 `specrune update` 必然被版本闸门挡住**（工具版本 `0.0.0-dev` < 项目 `0.1.0`）。本仓库的 `VERSION` 来自 `git describe --tags`，无 tag 即为 `0.0.0-dev`。走 `--allow-downgrade` 后必须 `git checkout -- .trellis/.version` 还原，否则项目版本被写低。
- **教训三：症状同表会掩盖缺陷。** 本任务三个缺陷加上 `f80458b` 修的第四个（worktree `.developer` 继承断裂），全都表现为「OpenCode 绑不上 session」。逐个修、单看症状都「没全好」。真正解开的方式是把四个缺陷并排列出来——这也是本次唯一有效的排查动作。
