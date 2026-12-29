# 子代理派发与角色技能加载

> 从 req:injection-chain 拆出：触达注入预算上限后的按主题拆分，判据与语义一字未改。
> 派发归宿主模型工具，扩展只做「解析项目根 + 转发 + 摆结果」；技能加载兜底在 agent 定义正文。

## 子代理派发 {#subagent-dispatch}

**派发归宿主模型工具（2026-11-21 裁决，req:subagents#subagent-host-dispatch）**：SpecRune 扩展不注册模型工具、
不自带运输层，派发就是模型对宿主工具的一次普通调用。
扩展只做三件事——解析项目根、按 Pi 事件契约转发、把结果摆到 Pi 能消费的位置；派发面只剩两件小事：
识别本会话的派发工具（`acp_delegate` → `subagent` → `Agent`，
req:subagents#host-dispatch-detection），把派发纪律注入 prompt 稳定段
（req:subagents#host-dispatch-brief）。此前「编译—派发两步由扩展编排」的模型（运输层可插拔、双适配器）到此收束。现流程三步：

1. 主会话用宿主工具派发（角色映射见 req:subagents#host-dispatch-detection），任务文本只带任务号与要求。
2. 子代理按自己的角色定义先编译上下文：`specrune context compile --role <r> --task <ref> --json`，
   得到单行 JSON（`role` / `task` / `context` / `snapshotId`，快照已在编译成功处落盘）。
3. 子代理干活并交付；终态、超时、取消、并发归宿主工具。

- **`context compile` 契约不变**：stdout 恒为单行 JSON（消费方从扩展改成子代理自己，仍不做人读排版）；
  `--task` 省略时 research 走规范目录树概览（req:injection-chain#spec-layering-and-injection），其余角色报错
  提示绑定任务。走 CLI 异步直调进程内实现（非逐轮，故不经 stdio 桥），耗时毫秒级；编译失败或
  `context` 为空时子代理先报缺口，不靠猜补。字段面见 req:guides/agent-plugin-contract#context-fields，
  候选构造与裁剪见 req:core/injection-chain-impl#candidate-selection——本篇只定「谁派、怎么派、失败算什么」。
- **快照记录时机不变**（编译成功处落盘）：`snapshotId` 由子代理在报告里回指，「子代理实际收到的上下文」
  仍可反查；扩展不再经工具结果 `details` 透传。
- **递归闸门（parentSession）**：子会话经宿主 `newSession({parentSession})` 创建（与 `/fork` / `/clone`
  同一机制），会话头首行含 `parentSession` 字段。扩展初始化时读自己会话的该字段判定：是子会话就不做
  工作流上下文注入、也不注入派发指引。判定**宁漏关不误关**：读失败按非子会话处理并告警——误关会让主会话
  失去工作流上下文，漏关的后果（子会话多一段用不上的注入）轻得多。旧环境变量闸门随进程内化失效
  （子父共享环境），不保留。
- **失败与超时语义归宿主**：扩展不再把 `details.state !== "completed"` 映射成 `isError`，也不再自管超时与
  中止（`timeout` 参数随之删除）——成败由宿主工具自己的结果承载；派发指引要求主会话如实转述宿主给出的
  失败，不得宣称「检查过了」。
- **research 触发契约**：research 角色满足任一量化触发线即应派发——① 调查预计要读 ≥5 个文件，或需要重建
  一个大子系统/历史模块的脉络；② 答案在仓库外（依赖行为、外部 API、协议文档）且结论会影响需求；③ 调查的
  阅读量本身会挤占主会话上下文，即结论写下来之后细节不再需要的那类阅读。三处消费文案的权威依据：workflow
  模板 `DefaultWorkflowMD()`（req:scope#why-rewrite-not-fork）、brainstorm skill 的 planning flow、扩展注入的
  `specrune-dispatch` 稳定段——措辞可因载体不同，语义必须一致。research 只描述现状、不做建议；产物是**平铺
  的报告 `.md`**（每个主题一个 `<slug>.md`）落任务 `research/` 目录，不建子目录、不把引用到的源码复制进任务
  目录——参考一律用证据卡 `sources[].path`（`file:line`）+ `revision` 经 `git show <rev>:<path>` 重放，报告
  再经 manifest 引用进入后续阶段。
- **并行派发边界**：派发与并发归宿主工具；同任务多 implement、可写多 check 并发仍禁止，不加调度器、队列或文件锁。
  仅 fan-out 只读 check 在非 inline、宿主能真正同时启动、改动足够大且跨需求/规范与工程质量维度时，由主会话在
  同一轮并发派发两个 check（`requirements` / `engineering` lens），共享同一任务路径、轮次与冻结 diff 基线。
  两个 lens 严格只读并只返回报告与 `LensCandidate: green|red`；主会话唯一写 `review.md` 与最终 `Verdict`，
  负责完整性、冻结校验、合并与裁决（req:phase2-review#phase2-review-contract R8）。不能并发、小改动或 inline
  直接回落单 check，不顺序跑两个 lens 冒充并行。
- **不做派发参数校验**：参数面归宿主（两家 schema 不同：`task` 对 `prompt`、角色集合不同），扩展不复制一份；
  角色定义仍由 `.pi/agents/specrune-*.md` frontmatter 声明并收敛为三家交集的扁平标量
  （req:subagents#host-dispatch-agent-definition）。
- **不用 `inheritContext`**：子代理的上下文由 curated context 显式给定（现在由子代理自己编译），继承父对话会
  引入噪音且绕过清单机制；也不用 GG 原先服务独占席位性质的 `registerWorkspaceProvider`（全局唯一席位，
  不应被工作流占用）。
- **技能加载兜底**：子代理不继承父上下文，模板可能落后于工具版本；兜底载体在 agent 定义正文（子代理开工先
  读角色定义并加载角色技能，req:subagents#subagent-skill-loading），派发侧不再注入技能名。
- **派发指引必须无条件注入**：桥不可用也要注入（req:subagents#host-dispatch-brief）——派发不依赖 SpecRune
  二进制在场；探不到任何一家工具时明说「就地做」，并禁止声称派发过子代理。

验证：go test ./internal/cli ./internal/specrune（派发指引、递归闸门与派发步骤断言）。

## 子代理技能加载 {#subagent-skill-loading}

验证：go test ./internal/specrune（四平台模板与技能兜底断言）。

### 契约 {#subagent-skill-load-contract}

- implement 模板必须点名 `specrune-before-dev`，check 模板必须点名 `specrune-review`，加载发生在
  读代码/审查之前。
- 宿主有 skill 工具时优先使用；没有时直接读 `<skills-root>/<name>/SKILL.md`。两者都不可用 →
  报告 `<name> skill unavailable` 并停止，不得凭记忆继续。
- 主会话加载的其它技能若要传给子代理，由主会话在派发 prompt 里点名；子代理加载角色技能后
  继续加载它们，任一不可用即报告并停止。宿主不暴露「主会话已加载技能列表」是已知边界，
  父代理必须显式交接。
- `specrune-review` 的 description 不得排除 check 子代理。正文必须有 check
  子代理边界：任务路径来自父代理或 curated context；不建/不切/不结任务、
  不 commit、不改 spec（报 drift）；机械/局部问题在角色允许编辑时就地修，
  design/judgment 停下报告；上下文缺失先报告。
- `specrune-before-dev` 正文必须有 implement 子代理边界：任务路径来自父代理
  或 curated context，不靠 `task current` 推断；不建/不切/不结任务、
  不 commit；上下文缺失先报告。
- 四平台（Pi / OpenCode / Codex / DSH）同义；文案可因载体不同，
  角色名与技能名必须一致。
- 派发路径另有兜底：Pi 侧落在 agent 定义正文（子代理开工先读 `.pi/agents/specrune-*.md`
  并按它加载角色技能）、Codex `SubagentStart`、DSH 角色 prompt / system prelude、OpenCode
  子代理 system 段在派发或首轮注入同一技能名与不可用停止指令。旧模板或用户自定义模板不会

验证：go test ./internal/specrune（`TestSubagentDispatchInjectsRoleSkill` 与四平台模板断言）。

### 守护机制 {#subagent-skill-guard}

- `agents_consistency_test.go` 锁四平台 implement / check 模板都含技能名、
  `.agents/skills/` 文件兜底与 `skill unavailable` 停止指令；任一平台漏掉即红。
- `agents_consistency_test.go` 与 `codex_hook_test.go` 锁派发路径的兜底注入
  （Pi agent 定义正文 / OpenCode / DSH 源码、Codex 渲染结果），并锁点名技能的
  交接文案。
- 技能两处副本（embedded / `.agents`）逐字节一致；
  `specrune-review` description 不含 `main session only`。
- 现有 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 与
  `TestSkillCopiesMatchEmbeddedSourceEverywhere` 锁嵌入源与安装副本一致；
  `agents_consistency_test.go` 覆盖 agent 模板源/安装副本。

验证：go test ./internal/specrune（`agents_consistency_test.go`、`TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`）。

---

## 附录

> 本节是来历与裁决记录；判据在正文，锚点位置未变。

### 背景与裁决 {#subagent-skill-background}

子代理不继承主会话对话历史，任务上下文由 curated context 显式给定
（req:subagent-dispatch#subagent-dispatch）。模板里的 "Your context has copies"
只在清单完整时成立；`specrune-before-dev` / `specrune-review` 含模板没有完整
复制的约束。`specrune-review` 旧 description 的 "main session only" 会让
check 子代理回避加载。裁决：implement / check 子代理在行动前主动加载各自角色
技能；技能正文同时服务主会话与子代理，子代理边界写进技能。

验证：人工审阅（背景与裁决记录）。
