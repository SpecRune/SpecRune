# 统一 Codex research 交付

## Goal

让 Codex 的 `specrune_research` 与其他宿主的 research 代理遵循同一任务产物契约：有明确任务时先写可溯源的 `research/<slug>.md`，再向父代理报告路径；无任务的独立调查保留只返回结论的能力。

## Confirmed Facts

- 四个平台的 research 正文要求平铺 `.md`、YAML 证据卡和先写后报告（`core/internal/trellis/piplatform/agents/specrune-research.md:10-58`；其余三份正文逐字相同）。
- Codex 模板要求 `Do not edit files`，只返回结论（`core/internal/trellis/codexplatform/agents/specrune_research.toml:4`）；Codex `SubagentStart` 已调用共享 `CompileContext`（`core/internal/cli/codex_hook.go:109-118`）。
- 当前行为规格同时规定 research 可以无任务运行（`.specrune/spec/requirements/subagents.md:211-214`），又写着 `research 不编辑`（同文件 :230-237），而研究车道契约要求任务 `research/` 下的平铺报告（同文件 :244-248）。
- `agents_consistency_test.go:39-118` 只锁住 Pi/OpenCode/Claude Code 的证据卡；Codex 和 DSH 未纳入同构校验。Codex 源模板有安装副本 `.codex/agents/specrune_research.toml`，后者受 `.specrune/.template-hashes.json` 管理。

## Requirements

- 有明确的任务目录时，Codex research 每个主题只写一份 `<task-dir>/research/<slug>.md`，报告开头采用与其他宿主一致的 YAML 证据卡，先落报告再回复路径与简要结论。
- 证据卡状态、来源和版本规则与现有四平台一致；外部仓库可用含 revision 的 permalink，不把参考源码或外部文档复制进任务目录。
- Codex research 不编辑代码、规格、平台配置及任务既有工件；不建 `research/` 子目录或非 `.md` 条目，不递归派发同角色。
- Codex 子会话从 Hook 交付的 Active task 或父代理明确给出的任务路径确定目标；不得把子会话自己的 `task current` 或继承的环境身份当成父任务。缺少可核实任务时，独立问题只返回有来源的结论，不猜路径或写入别的任务。
- 模板源、项目安装副本与管理哈希同步；自动化检查锁住五平台证据卡契约和 Codex 的任务报告行为。

## Acceptance Criteria

- [x] Codex 模板的有任务路径要求落到 `research/<slug>.md`，无任务路径要求只返回结论，且不再有全局 `Do not edit files` 与之冲突。
- [x] Codex 模板的 `## Evidence card` 节与 Pi/OpenCode/Claude Code/DSH 同构，含 `status`、`sources`、`revision`、URL permalink 与 `file:line` 指引。
- [x] Codex 角色仍保留 Hook 交付恢复、任务身份隔离与禁止递归派发的指令。
- [x] 安装副本与内嵌模板逐字一致，受管哈希匹配；新建干净项目执行 `init --codex` 可得到同一模板。
- [x] 相关 Go 测试、规格检查和差异检查通过；不改动原检出目录。

## Out of Scope

- 修改其它四宿主的 research 产出方式；下载或归档外部引用；修改 `CompileContext`、Codex Hook 协议、research 文件运行时生成器；回填旧报告。

## Anti-goals

- 仅让父代理事后代写报告、无任务时猜测任务、让 research 写参考源码副本，均不算统一。

## Coverage taxonomy

1. Goal & scope：covered，任务报告一致性与无任务独立调查。
2. Domain & data：covered，任务目录、平铺报告、证据卡、安装模板。
3. Interaction & states：covered，有任务写报告；无任务返回结论；缺失上下文先核对。
4. Non-functional quality：covered，证据可重放、身份隔离、受管模板一致。
5. Integration & dependencies：covered，沿用 Codex Hook 和共享编译器，不新增依赖。
6. Edge cases & failure handling：covered，任务不明或资料缺失时不猜测写入目标。
7. Constraints & trade-offs：covered，不归档外部来源，不扩展其它宿主行为。
8. Completion signals：covered，模板/安装副本/测试/规格检查验收。

## Implicit requirements sweep

- crash survival：applied，先落报告再回复；沿用现有文件写入方式。
- sensitive data：applied，不复制宿主日志、会话原文或参考源码进研究车道。
- permissions：applied，不放宽 Codex 宿主权限，沿用父代理权限。
- audit trail：applied，证据卡记录 sources 与 revision，底单仍由父代理先创建。
- failure visibility：applied，缺少可核实任务时向父代理报告，不静默选择别的任务。
- compatibility：applied，无任务的独立调查继续可用；既有报告不回填。
- accessibility/localization/compliance：not-applying，没有新增用户界面；沿用现有代理模板语言。

## Open Questions

无阻塞问题。
