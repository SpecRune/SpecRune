# Review ledger

## Findings

### F1 · major · plugins/claude/commands/specrune-finish-work.md:15

Evidence: 薄指针让用户在技能缺失时执行 `specrune skills install --adapter claude`，但该命令的 `--scope` 默认是 **global**（`core/internal/cli/skills.go` 帮助文本：「--scope global|project 安装范围，默认 global」）。插件若以 project 模式安装（`.claude/` 在项目内），用户照着指针执行会把技能装到 `~/.agents/skills` + `~/.claude/skills`，与项目内的命令入口错位；宿主同时看到全局与项目两份技能，安装器自己就会告警「两处并存会重复加载」。

对照 prd.md 验收标准第 1 条：命令须「改为指向 specrune-finish-work 技能」，指向的方式若会把用户带到错误的 scope，该指引不可执行。

- R1 open: dry-run 输出确认 `技能: project <dir>/.agents/skills` 与 `技能: global ~/.agents/skills` 是两个不同落点；指针未带 scope。
- Fix1 fixed: 指针改为同时给出两种 scope 的形态，并说明按插件安装的 scope 选择。
- R2 verified: 正文现给出 `--scope project` 与 `--scope global` 两条形态并说明何时用哪条；`specrune skills install --adapter claude --scope <scope>` 与 `core/internal/cli/skills.go` 的帮助文本一致，参数名与取值均真实存在。

## Rounds

### Round 1 — 2026-11-20

Diff: working tree vs HEAD（`plugins/claude/commands/specrune-finish-work.md`，-63/+11）
Reviewer: 主会话内联审查
Candidate: red
Verdict: red
New: F1
Verified: none
Notes: 守护测试 `TestFinishWorkRecordsBeforeArchive`（模板 / `.pi` / `.opencode` 副本）、`TestSkillDescriptionsFitHostBudget`、`TestRecapOrderAcrossSurfaces` 全绿；`plugins/claude` 42 个测试 41 过 1 败，失败项 `不带 scope 默认 project：自动 init 并落项目文件` 属既有的 macOS `/var` 符号链接问题（stash 掉本次改动后同样 41/1，与本次无关）。改动只涉及一个文件，未越界。

### Round 2 — 2026-11-20

Diff: working tree vs HEAD（`plugins/claude/commands/specrune-finish-work.md`，18 行 → 25 行）
Reviewer: 主会话内联审查（inline: weaker freshness）
Candidate: green
Verdict: pending
New: none
Verified: F1
Notes: F1 的修复已核对：指针里的两条 scope 形态与 `specrune skills install` 的实际接口一致。重新核对六条验收：命令不含步骤命令序列（`session record` / `task archive` 计数 0）；frontmatter 正则 `^---\ndescription: .+\n---\n\n` 通过；两份 description 分工明确（命令述「做什么」，技能述「何时用 + 边界」）；技能正文未改（`git diff --stat` 单文件）；插件测试 41/1，失败项为既有 macOS 符号链接问题；守护测试全绿。范围纪律：只改一个文件，无多余抽象、无不可能状态的兜底。规范 `skill-docs-package.md:15` 明确不覆盖 `plugins/claude/commands/` 斜杠命令正文，K1-K10 不适用于本文件；`TestFinishWorkRecordsBeforeArchive` 的三个受管副本未受影响。
