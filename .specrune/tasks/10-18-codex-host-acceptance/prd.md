# Codex 真实宿主验收

## Goal

在独立测试项目中验证 Codex hooks 信任、父子任务身份、长输出恢复与研究报告交付，保留可复现证据并修复确认的接入故障

## Confirmed Facts

- 基线分支 feat/codex-research-parity，代码提交 a7a1cea；本机 codex-cli 0.163.0。
- 原生事件由 specrune codex-hook 处理；现有单元测试不构成真实宿主验收。
- 用户已批准执行计划，选择逐项验收；本任务只处理第一项。

## Requirements

- 从当前工作树构建二进制，在独立 Git 测试项目中安装原样 Codex 资产。
- 使用正常 Hook 信任流程与当前模型配置，保留版本、命令和脱敏运行证据。
- 每个案例记 PASS / FAIL / BLOCKED；信任或宿主能力阻塞不得算通过。
- 如发现 SpecRune 接入故障，先更新契约，再做最小修复与回归验证。
- 已复现：无父任务的 SubagentStart 返回仅含 systemMessage 的 JSON，真实子代理未收到具体错误。修复限定为 Codex 失败输出附带模型可见的 unavailable 摘要；不改共享编译器、Hook 注册或其它平台。
- 已复现：失效任务指针的 implement/check 输出误用 research overview 标签；仅修正 Codex 的角色化提示，保留共享编译器警告。

## Acceptance Criteria

- [x] 启动与逐轮注入：模型实际收到 SessionStart / UserPromptSubmit 内容，无任务正常降级。
- [x] 父子身份：三个自有角色收到父任务，子代理 CLI 不冒用父身份。
- [x] 会话隔离：任务 A/B 的上下文和产物不串用。
- [x] 长输出恢复：真实溢出发生，代理读取完整输出并找到预览外验证内容。
- [x] research：有任务先写有效证据卡报告再回复路径；无任务不猜目录。
- [x] 异常降级：缺资料/编译失败可见，不虚报资料完整或报告已写入。
- [x] 复现材料和结果可审阅；通过质量检查后本地提交，交用户验收。

## Out of Scope

- 安装预检和 dispatch 目标一致性：属于后续两项，各自验收。
- 其他平台、公共工作流重构、全局 Codex 配置或信任状态改写、推送与 PR。

## Open Questions

- 无。用户已通过 /hooks 信任测试项目的三个 Hook；全部计划场景已完成，详见 docs/codex-host-acceptance.md。

## Coverage taxonomy

- Goal/scope、domain/data、interaction/states、quality、integration、failure、constraints、completion：均由上述要求及 design.md 的验收矩阵覆盖。

## Implicit requirements sweep

- 持久化与审计：applied，保留可复现命令和脱敏结果，临时项目保留直到验收。
- 隐私：applied，不提交凭证、完整用户配置或无关会话内容。
- 权限：applied，正常信任流程，测试写入只发生在隔离项目和本任务材料。
- 失败反馈：applied，PASS/FAIL/BLOCKED 区分执行结果。
- 兼容：applied，只修确认的 Codex 故障；不改变其他宿主行为。
- 无障碍/合规：not-applying，本任务不新增用户交互界面。

## Anti-goals

- 不以模拟事件代替宿主通过，不绕过信任门禁，不将模型自述当作报告文件存在的唯一证据。
