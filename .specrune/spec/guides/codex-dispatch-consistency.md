# Codex research 派发任务一致性

## 范围与触发 {#scope}

| 何时阅读 | 典型动作 |
|---|---|
| 修改 research 派发入口 | 身份解析、任务比较、`--codex` 帮助 |
| 修改 Codex research / 协调模板 | 派发成功门控、启动任务核对 |

行为权威：req:subagents#codex-dispatch-consistency。

## 签名 {#signatures}

| 入口 | 源码 |
|---|---|
| `(*App).cmdDispatch(args []string) error` | `core/internal/cli/dispatch.go` |
| `codexDispatchTask(root, platform, contextKey, target string) (string, error)` | `core/internal/cli/dispatch.go` |
| `dispatchTaskDirectory(root, ref string) (string, os.FileInfo, error)` | `core/internal/cli/dispatch.go` |
| `specrune.Dispatch(repoRoot, taskRef, slug string, explicitPriority []string) (DispatchRecord, error)` | `core/internal/specrune/dispatch.go` |

命令：`dispatch <slug> [--codex] [--task <ref>] [--package <pkg,...>]`。

## 契约 {#contracts}

- 沿 `ResolveSession` 的显式 `--context-key`、`SPECRUNE_CONTEXT_ID`、原生身份的优先级；**成功识别
  Codex 或显式 `--codex`** 时（`strict`）要求有效 Codex key。冲突返回空 platform/key，不能因此
  放行涉及 `CODEX_THREAD_ID` 的冲突。
- 非 Codex 显式任务及无宿主 shell 的显式任务保留旧行为；显式非 Codex 身份覆盖外层 Codex 环境沿
  既有优先级，`--codex` 则不接受其他平台 key。
- 活跃任务和显式目标各走 `ResolveTaskDir` 的 tasks 边界，再查目录及 `task.json`；原始 `status`
  必须是非空字符串，保留自定义 / legacy 读态。以 `os.SameFile` 比较真实目录，**不比较字面路径、
  标题或 hash**。
- **所有严格校验在共享 `Dispatch` 之前完成**；拒绝时不编译、不写快照/底单、不改绑定或任务状态。
  成功时使用已确认的当前目录，保留单行摘要与同任务底单；导航字段遵循
  req:injection-chain#research-package-priority，不另加跨任务交接协议。
- 协调模板在派发成功后才启动，交付预期任务路径并保持绑定直至子代理启动核对。research 恢复完整
  Hook 后比较；有预期但无有效 Hook 任务、上下文不可用或不一致时停止任务相关读写并报告，**不以显式
  路径覆盖 Hook**。
- 启动核对是**角色协议**，不能宣称宿主强制拦截；无严格预期的既有恢复规则保留。`task start` 会
  绑定并激活、可能推进状态，提示不能称其为纯绑定。

## 校验与错误矩阵 {#validation}

| 输入 | 结果 | 发现层 |
|---|---|---|
| 缺 slug / 非法 slug | 用法 2，**先于仓库解析** | CLI |
| Codex 无身份 / 无绑定 / 失效或损坏任务 | 执行失败 1，零任务 / 底单 / 快照写入 | CLI |
| 父 A、显式 B | 失败 1，提示显式切换；父绑定与状态不变 | CLI |
| 父 A、缺省或等价 A | 成功，底单 A、单行摘要 | CLI |
| `--codex` + 其他平台身份 | 失败 1，不借用身份 | CLI |
| 预期 A、Hook B / 无任务 / 不可用 | 停止任务相关读写并报告 | research 模板 |

## 正例、基例与反例 {#examples}

**正例**：当前 A、目标 B 被拒绝；协调会话决定激活 B 并显式切换后，为 B 成功派发。

**基例**：非 Codex 的显式任务调用、无严格预期的普通缺上下文恢复、无任务的独立 overview 不强加
Codex 绑定规则；自定义状态仍可读取。

**反例**：校验失败后自动 `task start B`；或派发后父切换到 B，却把子代理预期 A 当成覆盖 Hook B
的指令。前者改变状态，后者串任务。

## 必测项与断言点 {#tests}

| 测试 | 断言 |
|---|---|
| `TestCodexDispatchRejectsOtherTaskWithoutWrites` | 身份通道 × 带/不带 flag；退出 1、诊断双方任务、**文件指纹不变** |
| `TestCodexDispatchEquivalentTask` | 缺省 / 绝对 / 相对 / 完整裸名 / 唯一后缀 / 合法 symlink、自定义与 legacy 状态；只写 A、单行摘要、绑定与状态不变 |
| `TestCodexDispatchInvalidBindingAndIdentity` | 缺身份 / 无绑定 / stale / 坏 JSON / 缺或空或非字符串状态 / 冲突 / 异平台 / 后缀歧义 / tasks 根 / 不存在 / 越界 / symlink 逃逸；**零写入** |
| `TestDispatchNonCodexCompatibility` | shell、pi、非 Codex 冲突、显式与环境覆盖；非 Codex 兼容，且不绕过 Codex 的自动检查 |
| `TestCodexResearchStrictDispatchContract` | 模板含停止规则与协调门控、拒绝「方案一覆盖」、源与安装副本一致 |
| 实际 CLI 与真实 Codex | CLI 矩阵记录退出与副作用；宿主正常 B 报告与 A/B 启动错配分别验收，**不用静态字符串替代** |

## Wrong vs Correct {#wrong-correct}

```go
// 错：显式 --task 绕过当前 Codex 绑定，直接编译并写记录
rec, err := specrune.Dispatch(root, target, slug, priority)

// 对：先完成身份和目录一致性检查，再进入共享写入入口
confirmed, err := codexDispatchTask(root, platform, contextKey, target)
if err != nil { return err }
rec, err := specrune.Dispatch(root, confirmed, slug, splitPackageFlag(flags.flag("package")))
```

**判据**：严格路径的全部失败分支都在首次编译/写入之前；显式任务路径不能覆盖不同的 Hook 任务。
