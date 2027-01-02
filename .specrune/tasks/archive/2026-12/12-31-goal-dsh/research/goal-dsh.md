---
status: VERIFIED
sources:
  - path: .specrune/spec/task-workflow.md
    lines: 101-121
  - path: plugins/dsh/plugin.js
    lines: 985-1006
  - path: plugins/dsh/test/package.test.mjs
    lines: 365-371
  - path: plugins/dsh/skills/specrune-goal/SKILL.md
    lines: 194-225
  - path: plugins/dsh/test/goal-host-contract.test.mjs
    lines: 892-907
  - path: plugins/dsh/plugin.js
    lines: 772-791
  - path: plugins/dsh/plugin.js
    lines: 844-853
  - path: core/internal/cli/task.go
    lines: 524-558
  - path: core/internal/specrune/active.go
    lines: 996-1028
  - path: core/internal/specrune/workflow_binding.go
    lines: 133-177
  - path: core/internal/specrune/store.go
    lines: 552-557
  - path: .specrune/spec/core/disk-format.md
    lines: 78-83
  - path: core/internal/cli/workflow.go
    lines: 143-174
  - path: core/internal/cli/context.go
    lines: 247-258
  - path: core/internal/specrune/workflow.go
    lines: 98-186
  - path: core/internal/cli/workflow_describe_test.go
    lines: 16-70
  - path: .specrune/spec/task-decomposition.md
    lines: 43-57
  - path: .specrune/spec/task-lifecycle.md
    lines: 103-111
  - path: .specrune/spec/task-lifecycle.md
    lines: 137-144
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/goal-round-driver/src/index.ts
    lines: 172-208
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/goal-round-driver/src/prompt.ts
    lines: 12-25
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/tool-goal/src/authority.ts
    lines: 65-99
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/tool-goal/src/index.ts
    lines: 116-129
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/tool-goal/src/index.ts
    lines: 236-314
  - path: https://github.com/deepseek-ai/deepseek-harness/blob/29eacede0b60be1d4943f53ab40854d55a207ffd/packages/goal/command-goal/src/index.ts
    lines: 144-175
revision: 529a10dde220fe703cd2afe858d8699430de4c8f
---

# DSH 目标与任务绑定

宿主证据来自 DSH `0.4.0-rc.2`，上述五份源码均与官方标签 `dsh-v0.4.0-rc.2` 的 Git 对象一致。本次只核对代码和测试，未运行模型。

- **入口与轮次。** `plugin.js:985–1006` 注册一份内置 `specrune-goal`，`package.test.mjs:365–371` 验证数量和正文。R4 要求用户确认激活的同轮创建，已有同任务且已启动的目标复用。驱动在同一 agent 上调用 `followup`，未传入新模型。目标消息含目标和轮数，插件另行查询并按结果附加工作流提示（`plugin.js:772–791,844–853`）。契约测试第 898 行只检查技能措辞，无法证明续轮必无提示。
- **控制。** 创建、编辑、暂停、恢复工具要求顶层直接人类轮。会话恢复后 `active/disarmed` 可应用户要求重新启动，`paused` 即使在人类轮也拒绝模型恢复。用户的 `/goal resume` 独立于 `/goal edit`，后者编辑未完成目标，遇到已完成目标则新建。模型可在匹配目标、版本和轮次时报告完成或阻塞。自动轮报告阻塞需给出原因，轮次门槛可配置，默认 3。预算用尽由驱动阻塞。评审第 3 轮仍红触发换方案。
- **身份。** `task current --json` 读取当前项目的会话指针和任务状态。路径仍能解析到目录时，`stale` 无法区分同路径换目录。核心回执另核对真实根、目录标识和可选的 `task.json.instance_id`。普通任务可无此键，原地强制覆盖会换新值。常规保存也会替换 JSON 文件本身（`workflow_binding.go:133–177`）。
- **流程与收尾。** `specrune workflow describe --json` 按项目文档顺序返回步骤的 `id/title/guide`，不含进度。原生、TDD 和自定义编号各异。`context --mode phase` 剥离状态块，`--step` 读取指定步骤。`task next` 只列候选，已授权的父子交接仍需显式绑定。`finish` 保留指针，记录先于归档，归档或取消清指针。无远端或 PR 流程时省略推送和开 PR，合并归用户。
