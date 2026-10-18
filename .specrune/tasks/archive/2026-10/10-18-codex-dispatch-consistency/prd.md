# Codex 派发任务一致性

## Goal
采用用户确认的方案二：Codex 协调会话只能为自己当前绑定的任务落 research 派发底单。A/B 不一致时停止并提示显式切换；子代理启动后再核对预期任务与 Hook 任务，避免派发后切换造成串任务。

## Confirmed Facts
- 修复前（基线 5f0f505）显式 `dispatch --task` 跳过会话解析（core/internal/cli/dispatch.go:38-56）；Codex SubagentStart 则只按父 session_id 编译（core/internal/cli/codex_hook.go:109-118），已在临时 CLI 中复现底单 B / Hook A。
- `ResolveTaskDir` 是 tasks 树内的解析入口，支持唯一后缀与符号链接边界；任务必须另查存在性与 task.json。会话身份优先级及冲突沿用 `ResolveSession`。详见 research/codex-strict-dispatch-inputs.md。
- 用户先要求暂停比较，再明确选择“方案2，继续推进”。2026-10-18 上游已同步；本任务基线为 5f0f505 / upstream 976dfb3。
- `task start` 绑定并激活任务，可把 planning/canceled 推进为 in_progress；本次不能自动调用它来消除错配。

## Requirements
1. 遵循 req:subagents#codex-dispatch-consistency。`dispatch --codex` 明确启用 Codex 严格检查；会话解析结果为 Codex 时，即使省略该 flag 也检查，不能靠 `--task B` 绕过。
2. Codex 派发必须有可确认的 Codex 会话身份与有效绑定任务；缺身份、身份冲突、无绑定、失效/损坏绑定、目标错配明确失败。任务记录须可解析且原始 status 为非空字符串，沿用读侧自定义/legacy 状态兼容。错误发生在上下文编译、快照或底单写入之前。
3. 目标缺省使用绑定任务；显式目标经 tasks 范围解析，以真实目录身份比较，等价绝对/相对/后缀/符号链接表示不得误判。成功保持原单行摘要及底单 schema，不新增交接 JSON。
4. 失败及成功均不修改父会话绑定、task.json 或自动切换任务。错误说明当前任务和目标任务，提示由协调会话显式切换；说明 task start 会激活任务，不能把规划研究默默推进到实现。
5. Codex 协调技能须用严格派发、检查成功才启动 research，并交付预期任务路径。research 先恢复完整 Hook 输出，再比较 Hook Active task 与预期任务的真实目录；不一致、无有效任务或启动上下文不可核实时，停止任务相关读写并报告，不得让显式路径覆盖另一 Hook 任务，不借父身份、不自动改绑定。
6. 非 Codex 显式任务派发与无宿主 shell 的既有用法保持兼容；普通无派发的 research overview 及已有缺上下文恢复规则继续保留。严格模式通过显式 flag 表达，避免在无法识别宿主时猜测。

## Acceptance Criteria
- [x] 父绑定 A + 显式 B（带/不带 --codex）返回 1，无 B/A 底单、快照或任务状态变更；session 文件逐字节不变。
- [x] 父绑定 A + 缺省/显式等价 A 成功，底单只归 A、摘要仍单行；同一调用缺身份/冲突/无绑定/失效或损坏任务失败。
- [x] 覆盖 context-key、TRELLIS_CONTEXT_ID、CODEX_THREAD_ID 三身份通道，优先级沿用原契约；无身份的 --codex 必失败，合法非 Codex 显式派发保持兼容。
- [x] 等价路径、唯一后缀、重复后缀、目录不存在、tasks 本身、越界与 symlink 逃逸测试；help/flag 解析完整，flag 放在 slug 前不吞位置参数。
- [x] 协调 skill 与 research 模板源/安装副本一致；不保留方案一 CLI 或优先覆盖规则。
- [x] 实际 CLI 验证拒绝 A→B、显式切换到 B 后成功；真实 Codex 验证正常 B 报告及预期 A/Hook B 的启动错配停止。记录证据层级和父绑定。
- [x] 独立审查、聚焦/全量 Go、非缓存规格门禁、lint、go fix -diff；保留可复现命令与脱敏结果。

## Out of Scope
跨任务显式交接、context compile --dispatch、底单精确优先级锁定、旧快照重放、新 task bind 命令、全局 pending 队列、宿主级禁止任意 agent 启动、工作区隔离、其它平台模板与本机既有版本/插件更新。子代理核对是角色协议，不能声称为宿主强制拦截。相同任务并发底单的最新优先级问题留待单独任务。

## Open Questions
无。采用用户选择的方案二，按既定节奏独立提交验收，不推送/PR。

## Coverage taxonomy
目标/范围 covered；数据 covered（既有会话、任务、底单，不改 schema）；交互 covered（成功/拒绝/显式切换/启动核对）；质量 covered（先校验、无新增编译开销）；集成 covered（CLI/模板/宿主）；边界 covered（错误矩阵、切换竞态）；约束 covered（兼容与不自动推进状态）；完成信号 covered（运行证据与独立检查）。

## Implicit requirements sweep
持久性 applied（拒绝零写入、成功沿既有原子底单）；隐私 applied（不扫其他会话、不记录敏感日志）；权限 applied（只用调用者身份，不借父身份）；审计 applied（既有底单及验收记录）；失败展示 applied（中文错误与明确操作）；兼容 applied（Codex 自动/显式检查，其他平台显式路径保留）；本地化 applied（沿中文 CLI 与英文角色模板）。

## Acceptance evidence

全部验收项对应 docs/codex-dispatch-consistency/README.md 与 evidence.json。真实 CLI 六案、实际 Codex switch/race、子代理工具记录及父绑定已核对；门禁在排除五份预存安装更新改动的独立工作树运行。既有并发测试偶发失败及 go fix 的 25 份基线建议均保留在验收记录，不作为本项新增回归。
