# 主题优先 `--package` 的两本账对称（`internal/cli`）

> 覆盖 `dispatch --package` 与 `context compile --package` 的同一份语义：解析、生效范围、
> slug 提升、底单兜底回填、装配权重、拼错告警、落盘对账。
> 不覆盖：`parseArgs`、退出码表、仓库定位链（req:backend/cli-command-surface#repo-location-chain）。

**范围**：任何改动 `splitPackageFlag` / `latestDispatchPriority` / `interleaveGroups` /
`DispatchRecord.PriorityPkgs` 的工作。

---

## 契约 {#package-symmetry}

派发侧与消费侧共用**同一个 flag、同一份语义**。两本账（dispatch 底单与调查员实际收到的编译块）
靠两道机制合拢：**调用方对称传参**为主，core 做**底单兜底回填**——`context compile --role research`
未显式声明 `--package` 时，自动采用本任务 `.dispatch` 目录下最近一张底单（按 `created_at`）的
`priorityPkgs`，采用来源进 `warnings` 出声。显式 `--package` 优先，底单不覆盖人的决定；无底单 /
最近底单无信号（无信号是明确的「无主题」，不回溯更早的信号）都退化为纯轮转。

**签名**：

```
specrune dispatch <slug> [--codex] [--task <ref>] [--package <pkg,...>]
specrune context compile --role <role> [--package <pkg,...>]
```

```go
func splitPackageFlag(v string) []string                                  // cli/dispatch.go:141
func Dispatch(repoRoot, taskRef, slug string, explicitPriority []string) (DispatchRecord, error) // specrune/dispatch.go:71
func latestDispatchPriority(repoRoot, taskDir string) ([]string, string)  // specrune/dispatch.go:162
func interleaveGroups(groups []pkgGroup) []candidate                      // specrune/context.go:727
```

| 维度 | 约定 | 锚点 |
|---|---|---|
| 解析 | 逗号分隔、逐段 trim；空串 = 无声明（`nil`） | `splitPackageFlag` |
| 生效范围 | 仅 `research` 角色生效；其他角色静默忽略（不报错） | `core/internal/specrune/context.go` |
| slug 自动提升 | 仅 dispatch：slug 按 `-_.` 切段（`dispatchSegRe`），段名恰为规范包名即提升（`api-remote-terminal` → `api`），与显式声明合并去重 | `slugPriorityPkgs` / `mergePriorityPkgs` |
| 兜底回填 | 仅 compile：`--package` 未声明（nil）且任务有**带信号**的最近底单时采用之；坏底单 JSON 跳过不报错 | `core/internal/specrune/context.go` / `latestDispatchPriority` |
| dispatch 内部编译 | 传**空切片**而非 nil——派发语境的「无信号」是显式结论，不许继承上一张底单的主题（加权了却不落账 = 反向断裂） | `Dispatch` 的 `priority` 初始化 |
| 装配语义 | 根目录公共规范在前；主题组的导航优先包每轮取 1 个、普通包每 2 轮取 1 个（吞吐×2）；无优先时组间退化为纯轮转；不预加载普通规范正文 | `interleaveGroups` |
| 拼错包名 | **不静默**：与 `.specrune/spec/` 实际包目录取交集，未知名进告警——dispatch 打 stderr，compile 进 stdout 单行 JSON 的 `warnings` 键（`omitempty`） | `specPackageNames` / `core/internal/specrune/context.go` 的 `CompileContext` |
| dispatch stdout | 单行摘要 `底单已落: <path>（导航 N 条 \| 导航未交付 M 条: backend 9/…）`；M=0 时尾段为「无裁剪」。**不是裸路径行** | `core/internal/cli/dispatch.go` 的 `App.cmdDispatch` / `dropSummary` |
| 落盘对账 | 底单 JSON 记 `priorityPkgs`（验证后的有效集，字典序）；无信号时**省键**（`omitempty`，老底单 schema 不漂移） | `core/internal/specrune/dispatch.go` 的 `DispatchRecord` / `Dispatch` |

---

## 校验与错误矩阵 {#validation-error-matrix}

| 条件 | 结果 | 谁发现 |
|---|---|---|
| `--package` 含未知包名 | dispatch → stderr 告警，继续；compile → `warnings` 键，继续 | CLI / compile |
| 底单 JSON 损坏 | 跳过该底单，回退到更早的；不报错 | `latestDispatchPriority` |
| 最近底单 `priorityPkgs` 为空 | 回填为 nil（**不回看更早的底单**） | `latestDispatchPriority` |
| compile 未给 `--package` 且无底单 | 纯轮转 | `interleaveGroups` |
| 非 research 角色 | `--package` 被解析但不消费 | `context.go` 的 research 分支 |

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 |
|---|---|
| `compile_research_priority_test.go` | 加权序逐位断言；纯轮转逐位退化（`TestInterleaveGroupsPureRoundRobin`）；拼错告警；**兜底回填**（裸 compile 采用底单 = 显式同参等价、显式优先不采用、无底单不回填、无信号派发不继承旧主题） |
| `dispatch_priority_test.go`（specrune 层） | slug 提升 / 合并去重 / 拼错剔除 / 无信号省键 |
| `dispatch_test.go`（cli 层） | 摘要行单行、进账数与按包分布的正则形态、stderr 告警、「无裁剪」分支 |
| `context_compile_test.go` | `--package` 接线 + `warnings` 键省略/出现 |

---

## Wrong vs Correct {#wrong-correct}

```go
// 错：循环里靠「本轮没取到任何条目」判定轮转结束 —— 优先包先取尽时
//     奇数轮天然为空（普通包只在偶数轮取），会把尾部普通包条目静默截断
for { if len(picked) == 0 { break } }

// 对：预先算 maxRound（普通组上限 = 文件数×2）再循环（specrune/context.go:784）
maxRound := 0
for _, g := range groups { limit := len(g.files); if !g.priority { limit *= 2 }; maxRound = max(maxRound, limit) }
```

**判据**：轮转的终止条件必须来自**输入规模**，不能来自「本轮有没有取到东西」——后者在加权轮转下
根本不是单调的。
