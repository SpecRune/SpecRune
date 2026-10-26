# 修正 CLI 帮助行为与文案

## Goal

修复本轮 help review 确认的五项问题，使用户和 agent 能从帮助中找到真实、准确的调用方式。所有工作仅在独立工作树的 `fix/cli-help` 分支进行；主工作区的 research-progressive-disclosure 任务及其变更不属于本任务。

## Confirmed Facts

- 基线提交：`aef8089876a3b0fea67d772e6144ba4fed233507`；review 时安装版 v0.7.2 与基线源码的 55 条帮助调用输出一致。
- `core/internal/cli/lifecycle.go:105-106` 的卸载帮助同时承诺整树删除和“用户数据（保留）”；实际整树删除见 `core/internal/trellis/managedremoval.go:429-435`。
- `task current/list/show/list-context/validate --help` 及 `snapshot list/show/diff --help` 共 8 条调用未返回帮助；解析入口示例为 `core/internal/cli/task.go:400-402`、`:705-707`、`core/internal/cli/misc.go:374-388`。
- `core/internal/cli/task.go:96` 把 task create 的包选择写成 NAME=PATH；`core/internal/trellis/store.go:394-413` 实际按配置包名校验。临时双包夹具中 NAME=PATH 报未知包，api 成功。
- `core/internal/cli/context.go:93-95` 未说明活跃任务回退，并漏列 research --package；实际回退见 `core/internal/trellis/context.go:266-274`，CLI 参数传递见 `core/internal/cli/context.go:282-285`。夹具中 implement 省略 --task、已有绑定时编译成功。
- `core/internal/cli/misc.go:287-298` 的 init 帮助缺少 DSH；动态旗标注册见同文件 `platformInitFlagNames`，DSH 注册见 `core/internal/trellis/dshplatform_install.go`。
- 同类检查补充发现 session log --help 同样缺少帮助短路，归入第二条验收；mem search help 仍是合法查询，不改其含义。
- 用户在 review 后要求修改，随后明确指出与其他任务混在一起。当前已只迁走本任务目录和本会话指针，保留原工作区其他改动。

## Requirements

- 修改实际帮助入口和帮助文本，不改变查询、任务状态和卸载操作本身的业务语义。
- 原 8 条缺失路径及同类检查发现的 session log --help 均复用组帮助并成功返回；--help/-h/help 的支持范围清楚，短路在取数、必填参数校验和可能的副作用之前。不另建逐子命令帮助副本。
- 保留 -- 终止符和正常位置参数的语义，避免把参数值里的 help 当作帮助请求。
- 文案反映已验证的当前行为：卸载会删除整个 .specrune/ 且不自动备份；task create 选择包名；context compile 先回退活跃任务，无任务时 research 可概览、其他角色报错；--package 仅 research 使用。
- init 帮助列全 registry 中的平台，至少包括 --dsh 和 --platform dsh；避免动态注册新增平台后文案再次漏项。
- 补能复现实际失败的回归检查，保持根帮助命令/别名/意图路由覆盖及现有样式约束。只在必要位置补准确的详细帮助入口提示。

## Acceptance Criteria

- [x] uninstall 帮助明确整树删除和无自动备份，不再出现“用户数据（保留）”承诺；业务删除逻辑不变。
- [x] 原 8 条缺失的子命令及 session log 的 --help/-h 调用返回组帮助、退出 0；task/snapshot 相应的裸 help 形式也返回组帮助；无项目/缺必填参数时也可读帮助，正常查询和 -- 语义有回归覆盖。
- [x] task create 帮助使用 --package <包名>；双包夹具验证包名成功、NAME=PATH 被拒绝，文案与实际校验一致。
- [x] context compile 帮助说明显式任务和活跃任务回退顺序、无任务行为，并列明 --package 的 research 作用域；已有绑定时 implement 省略 --task 的行为受回归覆盖。
- [x] init 帮助覆盖 registry 平台（含 DSH）及单选取值；帮助测试、适用 lint/全量 Go 检查和独立二进制帮助矩阵通过，全部差异仅出现在独立 worktree。

## Deliverables

- CLI 帮助入口与文案修复，以及必要的规格同步。
- 对应的行为与语义回归检查和验证结果。

## Key Decisions

- 单任务：同一 CLI 帮助契约下的局部修复，统一验收；已记录 decompose_reason。
- PRD-only：没有新架构或有顺序依赖的复杂实施方案；沿用既有帮助函数、参数解析器和平台注册。
- 隔离：所有实现、测试、任务状态变更必须显式指定独立 worktree，协调会话和任何子代理都不得在原目录写入。
- 用户确认规划后完成实现与检查；2026-10-27 用户要求“提交并收尾”，已授权提交、会话记录与归档；不替换用户已安装二进制。

## Out of Scope

- 其他任务的 research 渐进式披露、context compiler 或 snapshot 业务实现。
- 删除/初始化业务行为更改、未知选项拒绝、参数解析器整体重构。
- 根帮助的信息架构大改、命令删减或新增独立子命令帮助页。
- 发布、推送、合并、安装覆盖，以及平台真实宿主运行验收。提交、会话记录与归档已于 2026-10-27 获用户授权。

## Open Questions

无未决产品问题。用户已确认本规划。

## Coverage taxonomy

1. Goal & scope：covered，五项已复现问题；原工作区隔离。
2. Domain & data：covered，仅帮助文本和路由；不迁移业务数据。
3. Interaction & states：covered，help 退出 0；不执行命令本体。
4. Non-functional quality：covered，帮助无副作用且不依赖项目有效性。
5. Integration & dependencies：covered，复用组帮助与 registry；无新增依赖。
6. Edge cases & failure handling：covered，缺参数、无项目、-- 终止符、已有/缺失任务绑定。
7. Constraints & trade-offs：covered，维持根帮助覆盖和组级帮助，无大规模信息架构变更。
8. Completion signals：covered，五条验收及回归、lint、Go 检查、独立二进制矩阵。

## Implicit requirements sweep

- crash persistence：not-applying，help 不写业务数据。
- sensitive data：applied，测试只用临时夹具，不触碰真实宿主数据。
- permissions：applied，独立 worktree 实施；卸载仅检查帮助或临时夹具。
- audit trail：applied，保留任务规划、验证记录和 Git 差异；经用户明确授权后提交。
- failures：applied，帮助缺参数/无项目仍退出 0，业务报错保持原契约。
- compatibility：applied，保持业务参数、别名、查询结果和 -- 终止符语义。
- localization/accessibility：applied，延续中文帮助和现有 stdout/样式约束；无新增合规义务。
