# 主题优先 `--package` 的两本账对称（`internal/cli`）

> 从 [cli-command-surface.md](./cli-command-surface.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；`parseArgs`、退出码表、仓库定位链见 req:backend/cli-command-surface#parse-args。

## 13. 契约：主题优先 `--package` 的两本账对称 {#package-symmetry}

派发侧与消费侧共用**同一个 flag、同一份语义**。两本账（dispatch 底单
与调查员实际收到的编译块）靠两道机制合拢：**调用方对称传参**为主，
core 做**底单兜底回填**——`context compile --role research` 未显式声明
`--package` 时，自动采用本任务 `.dispatch` 目录下最近一张底单（按
`created_at`）的 `priorityPkgs`，采用来源进 `warnings` 出声。显式
`--package` 优先，底单不覆盖人的决定；无底单/最近底单无信号（无信号
是明确的「无主题」，不回溯更早的信号）都退化为纯轮转。

**签名**：

```
specrune dispatch <slug> [--task <ref>] [--package <pkg,...>]
specrune context compile --role <role> [--package <pkg,...>]
```

**契约**：

| 维度 | 约定 |
|---|---|
| 解析 | 逗号分隔、逐段 trim（`splitPackageFlag`）；空串=无声明 |
| 生效范围 | 仅 `research` 角色生效；其他角色静默忽略（不报错） |
| slug 自动提升 | 仅 dispatch：slug 按 `-_.` 切段，段名恰为规范包名即提升（`desktop-remote-terminal` → `desktop`），与显式声明合并去重 |
| 兜底回填 | 仅 compile：`--package` 未声明（nil）且任务有带信号的最近底单时采用之（`latestDispatchPriority`）；坏底单 JSON 跳过不报错。dispatch 内部编译传**空切片**而非 nil——派发语境的「无信号」是显式结论，不许继承上一张底单的主题（加权了却不落账=反向断裂） |
| 装配语义 | 优先包每轮取 1 个、普通包每 2 轮取 1 个（吞吐×2）；无优先时逐位退化为纯轮转 |
| 拼错包名 | **不静默**：与 `.specrune/spec/` 实际包目录取交集，未知名进告警——dispatch 打 stderr，compile 进 stdout 单行 JSON 的 `warnings` 键（`omitempty`，四键恒在的老契约不破坏） |
| dispatch stdout | 单行摘要 `底单已落: <path>（进 N 条 \| 仅索引行 M 条: backend 9/…）`；M=0 时尾段为「无裁剪」。**不再是裸路径行**（旧断言按此更新） |
| 落盘对账 | 底单 JSON 记 `priorityPkgs`（验证后的有效集，字典序）；无信号时省键（老底单 schema 不漂移） |

**必测**（断言点已固化）：

- `compile_research_priority_test.go`：加权序 16 位逐位断言；纯轮转逐位
  退化（`interleaveGroups` 单元级）；拼错告警；**兜底回填**（裸 compile
  采用底单=显式同参等价、显式优先不采用、无底单不回填、无信号派发不
  继承旧主题）
- `dispatch_priority_test.go`（trellis 层）：slug 提升 / 合并去重 / 拼错
  剔除 / 无信号省键
- `dispatch_test.go`（cli 层）：摘要行单行、进账数与按包分布的正则形态、
  stderr 告警、「无裁剪」分支
- `context_compile_test.go`：--package 接线 + `warnings` 键省略/出现

**Wrong**：循环里靠「本轮没取到任何条目」判定轮转结束——优先包先取尽
时奇数轮天然为空（普通包只在偶数轮取），会把尾部普通包条目静默截断。
**Correct**：预先算 `maxRound`（普通组上限=文件数×2）再循环。
