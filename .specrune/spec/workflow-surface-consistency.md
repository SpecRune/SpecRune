# 流程表面一致性：跨模板路由与失实描述

## 背景 {#background}

各流程模板的 breadcrumb 与共享命令曾出现互相矛盾：共享命令硬编码 native 模板的 step 编号，在 tdd 模板下指向错误或不存在的 step，导致必做步骤被静默跳过；tdd 的 breadcrumb 未按 breadcrumb-routing 标准补齐；native Phase 3 有编号空洞；少数 workflow 描述把有条件的自动绑定、归档状态变更和取消例外写成了无条件事实。背景细节和错误样本留在 git 历史与任务记录，本文保留现行约束。

验证：人工审阅（背景说明）。

## 契约 {#contract}

- R1：所有模板（含 tdd）的 breadcrumb 块都按 breadcrumb-routing 标准提供本模板自己的 step id、角色/技能与完成入口；`delegated` 豁免。模板数量与权威块数见 req:core/workflow-templates#workflow-block-counts。
- R2：各模板 Phase 3 编号连续无洞；改号必须同步所有引用。
- R3：共享命令（如 continue）不写死某个模板的 step 编号，按职责描述步骤；编号只从当前模板 breadcrumb 获取。说明段需解释 per-template/shared 分工和实际模板差异，避免被误认为遗漏。
- R4：`start` 等入口引用的章节必须真实存在；`--mode phase` 输出不含 `####` 时应如实描述，不把文档错误当实现错误。
- R5：所有合法状态（包括 `done`/`canceled` 的读侧兼容）都有路由分支，不落入零信息兜底。
- R6：「激活任务前先问用户确认」写在 `workflow.md` 的 step 1.4 真值层，入口文档只引用。
- R7：`task create` 的自动激活是尽力而为：仅有会话身份且未传 `--no-start` 时生效，裸 shell 无会话身份会静默降级；可靠入口仍是 `task start`。归档会把非 `canceled` 任务翻成 `completed`，`canceled` 保持原状态；`completedAt` 仅缺失时补当天，已有值不覆盖；随后清会话指针并移目录。
- R8：源码模板与仓库安装副本（`.specrune/workflow.md`）逐字一致；tdd 是另一个模板，只要求满足上述标准，不要求与 native 逐字相同。

验证：go test ./internal/specrune ./internal/cli（R1–R8 逐条断言）。

## 已知边界 {#known-limits}

模板改动仍需测试在提交/检查阶段暴露不一致，当前没有提交前拦截；共享命令按职责描述后仍依赖当前 breadcrumb 的编号与状态同步。真正的块共享数据源是独立重构。

验证：人工审阅（已知边界）。

## 非目标 {#non-goals}

不改 `PhaseIndex()` 输出结构、不改 breadcrumb/状态推导契约、不改成共享数据源、不删除 `done` 的只读路由兼容。

验证：人工审阅（边界声明，不可机械判定）。

## 守护机制 {#guard}

- breadcrumb 断言按模板参数化，至少覆盖 native 与 tdd，不能只测一份；
- 共享命令禁止粗体式 step 绑定（说明性例子允许），说明段必须点明编号来自 per-turn breadcrumb；
- 每个 breadcrumb 中的 step 引用必须在当前模板存在对应标题；
- 每个模板 Phase 3 编号连续无洞；
- 源码模板与安装副本块正文逐字一致；
- 技能/入口中不再引用已删除或失实的 `anti-rationalization` 等内容。
实现与断言见 `core/internal/specrune/workflow_consistency_test.go` 等工作流测试。

验证：go test ./internal/specrune ./internal/cli（工作流模板与流程表面一致性测试）。

## 验证方式

`验证：go test ./internal/specrune ./internal/cli`（工作流模板与流程表面一致性测试）。
