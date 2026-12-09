# 主题优先 `--package` 的两本账对称（`internal/cli`）

> 覆盖 `dispatch --package` 与 `context compile --package` 的同一份语义：解析、生效范围、
> slug 提升、底单兜底回填、装配权重、拼错告警、落盘对账。
> 不覆盖：`parseArgs`、退出码表、仓库定位链（req:core/cli-command-surface#repo-location-chain）。

**范围**：任何改动 `splitPackageFlag` / `latestDispatchPriority` / `interleaveGroups` /
`DispatchRecord.PriorityPkgs` 的工作。

---

## 契约 {#package-symmetry}

派发侧与消费侧共用**同一个 flag、同一份语义**。两本账（dispatch 底单与调查员实际收到的编译块）
靠两道机制合拢：**调用方对称传参**为主，core 做**底单兜底回填**（见「必测项与断言点」）。

**签名**：

```
specrune dispatch <slug> [--codex] [--task <ref>] [--package <pkg,...>]
specrune context compile --role <role> [--package <pkg,...>]
```

```go
func Dispatch(repoRoot, taskRef, slug string, explicitPriority []string) (DispatchRecord, error) // specrune/dispatch.go
func latestDispatchPriority(repoRoot, taskDir string) ([]string, string)  // specrune/dispatch.go
func interleaveGroups(groups []pkgGroup) []candidate                      // specrune/context.go
```

| 维度 | 约定 | 锚点 |
|---|---|---|
| 解析 | 逗号分隔、逐段 trim；空串 = 无声明（`nil`） | `splitPackageFlag` |
| 生效范围 | 仅 `research` 角色生效 | `core/internal/specrune/context.go` |
| 装配语义 | 根目录公共规范在前；主题组的导航优先包每轮取 1 个、普通包每 2 轮取 1 个（吞吐×2）；无优先时组间退化为纯轮转；不预加载普通规范正文 | `interleaveGroups` |
| 落盘对账 | 底单 JSON 记 `priorityPkgs`（验证后的有效集，字典序）；无信号时**省键**（`omitempty`，老底单 schema 不漂移） | `core/internal/specrune/dispatch.go` 的 `DispatchRecord` / `Dispatch` |

---

## 校验与错误矩阵 {#validation-error-matrix}

由 `TestCompileResearchPriorityTypoWarns`、`TestCompileAdoptsLatestDispatchPriority`、`TestDispatchBlankDoesNotInheritStalePriority`、`TestCompileSkipsCorruptLatestDispatchRecord`（`core/internal/specrune/compile_research_priority_test.go`、`core/internal/specrune/dispatch_priority_test.go`）与 `TestContextCompilePackageIgnoredForOtherRoles`（`core/internal/cli/context_compile_test.go`）强制。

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

// 对：预先算 maxRound（普通组上限 = 文件数×2）再循环（specrune/context.go）
maxRound := 0
for _, g := range groups { limit := len(g.files); if !g.priority { limit *= 2 }; maxRound = max(maxRound, limit) }
```

**判据**：轮转的终止条件必须来自**输入规模**，不能来自「本轮有没有取到东西」——后者在加权轮转下
根本不是单调的。
