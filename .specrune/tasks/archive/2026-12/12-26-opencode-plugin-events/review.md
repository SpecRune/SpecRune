# Review ledger

## Findings

### F1 · blocker · plugins/opencode/src/plugin.ts:847–848

Evidence: `.specrune/spec/injection-runtime.md:97–98` 要求在岗子代理得到委派说明，不能收到建任务指引。原有实现会记住已确认的子会话。当前版本每轮仅看当次查询，`session.get` 异常后 `isSub` 为假，第 881 行跳过子代理说明，第 895 行向 `workflow.state` 省略角色。受管副本 `.opencode/plugins/specrune.ts` 相同。

- R1 open: 隔离下游项目放入现行 workflow 和已绑定任务的父会话指针，用候选 CLI 的真实 `hook-serve` 配合插件 `setup`。同一 `ses_child` 连续触发两次 `context`，首次 `session.get` 返回匹配的 id、location 和 `parentID: "ses_main"`，得到两段 system 与 `Status: delegated`。第二次查询抛出 `offline`，只余一段 system，正文出现 `Status: no_task` 和 `specrune task create`。建议为注入保留已确认的子会话角色并补跨轮测试。主会话回执仍须当轮核验身份和目录。

## Rounds

本轮审查 HEAD `5f811c40` 对比暂存区的 13 个文件。无旧发现，新增 F1，未验证关闭任何发现。按显式任务路径核对三份任务文档、验证记录和六项清单原文，补读了快照省略的注入规范附录。

`git diff --cached --check` 通过，两份插件逐字节一致。Node 24.24.0 隔离运行包入口、安装诊断、卸载重装和工作流等聚焦测试，16 项通过，零跳过。脱敏样例的 12 条事件全量和增量重放一致。复核主会话提供的宿主日志，三种来源、共存、旧版提示、同号并发、取消、后台、跨工作树和断连均有对应实测。现有用例没有覆盖 F1 的连续两轮查询。

### Round 1
Reviewer: specrune-check
Operation: 1c847ed257c0064b7c7af1243863f26f
Candidate: red
Verdict: red

- F1 Fix1 fixed: 在 plugins/opencode/src/plugin.ts:848–864、:945–946 按插件实例、物理项目根和会话 ID 保留最近 64 个已确认的子会话。进入空闲后仍保留委派角色，插件清理时释放。主会话身份、目录和回执能力仍逐轮核实。待独立复审。
  Proof: red first — 修复 plugins/opencode/src/plugin.ts:847–848 前，Node 24.24.0 在隔离副本以 R1 源码 0456ba98 运行新增的 plugins/opencode/test/workflow.test.mjs:308 用例，第二轮查询抛出 offline，第 317 行断言失败，正文含 `no_task, specrune task create`。修复后 `node --test plugins/opencode/test/workflow.test.mjs` 通过，另一个工作树的同名主会话仍可上报。使用候选 CLI 的真实 `hook-serve` 独立复测，先确认子会话，随后依次模拟异常、未返回信息、空对象和缺失 parentID，五轮均收到 `Status: delegated` 与角色技能说明。同项目另一个插件实例的同名主会话收到 `Status: no_task`。

- F1 R2 verified: 核对 Fix1 的修前、修后日志。修前在 plugins/opencode/test/workflow.test.mjs:317 因第二轮出现 `no_task, specrune task create` 触发断言。修后独立重跑同一用例，确认子会话先由 parentID 识别，在空闲后查询抛错或无返回时仍获委派说明和角色技能，三轮均无主任务回执。切换项目后，同名主会话仍收到自己的无任务提示并上报活动。plugins/opencode/src/plugin.ts:848–864、945–946 的缓存仅保留子会话判定，未复用主会话身份。

本轮从 HEAD `5f811c40` 复核暂存区 13 个文件，按显式路径读完任务文档和六项清单原文。验证 F1，无新增发现。`git diff --cached --check` 通过。受管副本、原生包及修后候选包的插件源码逐字节一致，候选包安装器也与暂存版一致。Node 24.24.0 在隔离环境执行包入口、安装提示、卸载重装和工作流聚焦测试，18 项通过，零跳过。脱敏样例的 12 条事件全量和增量重放一致。

核对主会话的真实宿主日志。修后候选包的三个来源、卸载重装、共存、旧版提示、禁用、并发和取消均通过。同号调用重叠 563 ms，两个会话的绑定及最后一次退出结果各自对应。子代理派发和后台启动均记录为未知。其余实机矩阵以主会话收尾核验为准。

### Round 2
Reviewer: specrune-check
Operation: f9fa686b7597b5b98e219688fe535cdd
Candidate: green
Verdict: green
