# 子代理主动加载角色技能

## Goal

让 implement / check 子代理在行动前主动加载各自角色技能，而不是依赖主会话上下文或模板里的浓缩副本。修正 `specrune-review` 误导性的 “main session only” 描述，明确 check 子代理能读、该读哪些约束，并写清子代理边界。主会话加载的其它技能不自动继承；需要时由主会话在派发 prompt 中点名（Pi 也可用 `specrune_subagent` 的 `skills` 参数），子代理连同角色技能一起加载。

## Decompose verdict

单任务。五平台模板、两份技能、三处副本和一条守护测试是同一契约的不同落位；拆开会造成技能名与边界文案再次漂移。

## Confirmed Facts

- 子代理不继承主会话对话历史，上下文由 curated context 显式给出（`.specrune/spec/injection-chain.md:104`）。
- implement / check 模板只内联了技能的一部分约束；“Your context has copies” 在主会话清单不完整时不成立。
- `specrune-review` 的 description 写 `Sub-agents dispatch specrune-check; main session only`（`.agents/skills/specrune-review/SKILL.md:3`），会让 check 子代理回避加载它。
- 五平台模板均未点名 `specrune-before-dev` / `specrune-review`，也没有“技能不可用就停下”的兜底。

## Scope

- `specrune-review` / `specrune-before-dev` 的嵌入源、`.agents` 安装副本、Claude 插件副本。
- Pi / OpenCode / Claude Code / Codex / DSH 的 implement / check 模板，以及仓库内安装副本（`.pi/agents`、`.opencode/agents`、`.codex/agents`）。
- `core/internal/specrune/agents_consistency_test.go` 新增跨平台断言。
- `.specrune/spec/subagents.md` 新增契约段 `{#subagent-skill-loading}`。

## Out of Scope

- 不改运输层、`context.compile`、递归闸门和逐轮注入。
- 不改 research 模板与 research 的导航协议。
- 不要求所有技能都可被子代理加载；只有 implement / check 两个角色技能。
- 不改主会话的 `start` 路由表与 workflow 步骤编号。

## 验收标准

- [ ] 五平台 implement 模板都点名 `specrune-before-dev`，check 模板都点名 `specrune-review`；同时给出宿主 skill 工具优先、直接读 `<skills-root>/<name>/SKILL.md` 兜底、两者都不可用就停止的指令。主会话加载的其它技能如需在子代理侧生效，由主会话在派发 prompt 点名（Pi 也可用 `skills` 参数），子代理加载并在不可用时停止。
- [ ] `specrune-review` description 不再含 `main session only`，正文写明 check 子代理边界：不建/不切/不结任务、不 commit、不改 spec（报 drift）、机械问题就地修、design/judgment 停下报告、上下文缺失先报告。
- [ ] `specrune-before-dev` 正文写明 implement 子代理边界：任务路径来自父代理或 curated context，不靠 `task current` 推断；不建/不切/不结任务、不 commit、上下文缺失先报告。
- [ ] 技能三处副本逐字节一致，五平台模板源与仓库内安装副本一致；新增一致性测试在任一平台漏掉技能名、兜底文案或 review 描述回退时变红。
- [ ] `go test ./core/internal/specrune/...` 通过，相关 Node 安装测试通过。

## 交付物

- [ ] 更新后的技能正文与五平台 implement / check 模板。
- [ ] `agents_consistency_test.go` 的跨平台技能加载守护。
- [ ] `.specrune/spec/subagents.md` 的新契约段。
