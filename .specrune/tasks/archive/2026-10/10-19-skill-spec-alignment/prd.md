# skill 文档按 Agent Skills 规范整改

## Goal

让 `specrune-*` 技能包符合 Agent Skills 官方规范（progressive disclosure、单技能单职责、
frontmatter 契约），并把「规范」里原本只能靠自觉的部分变成 CI 闸门。用户拿到的是：
每个技能 body 只留触发即要用的内容，细节外置一层 references；重复的路由表与重复职责
合并成单一权威；description 长度与 references 链接完整性有测试兜底。

## Confirmed Facts

- 权威来源：Anthropic 官方 Agent Skills overview 与 authoring best-practices。
  硬要求：body < 500 行；`description` ≤ 1024 字符、无 XML 标签、第三人称；
  references 只深一层；超 100 行的 reference 顶部给目录。
  证据：https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
- 现状规模：13 个技能共 970 行 / 约 38 KB。最长 `specrune-brainstorm` 176 行，
  其余 44–99 行，**没有技能触发 500 行硬线**；全部低于 5k token 建议线。
- `description` 实测长度（字符）：before-dev 1441、board 4290、brainstorm 8866、
  break-loop 2471、check 2468、continue 2769、finish-work 2874、meta 2907、
  session-insight 3520、spec-bootstrap 2060、spec-health 2416、start 3120、
  update-spec 4194。**全部超 1024**，其中 board / brainstorm / update-spec 超出数倍。
- 现有闸门只校验 frontmatter 的 `name` 非空、`description` 非空、未加引号的 `": "`
  陷阱（`core/internal/trellis/doctor_skills.go:111-121`），**不校验长度**。
- 嵌入源（`core/internal/trellis/assets/skills/`）与安装副本（`.agents/skills/`）
  必须逐字节一致，由 `brainstormcoverage_test.go:136`、
  `speccheck_gate_test.go` 的 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`
  与 `workflow_consistency_test.go` 三处守护；`.claude/skills/` 副本仅在其目录存在时校验。
- 资产落盘走 `fs.WalkDir`（`core/internal/trellis/assets/embed.go:73-97`），新增
  `references/*.md` 子目录会被自动装上，无需改安装代码。
- 字面量锚点（改一行即红）：
  - `brainstormcoverage_test.go`：`## Coverage taxonomy`、`## Implicit requirements sweep`、
    八个类目标记词、`## Convergence gates` 的 5 个标记、`## Question rules` 的 `open-ended`。
  - `prdskeleton_test.go`：`## Artifact rules` 六章节、`design.md` 条目里的 `## 备选方案`。
  - `speccheck_gate_test.go:574`：`specrune-update-spec/SKILL.md` 必须含
    `session log --grep` 与 `取代：`。
  - `workflow_consistency_test.go`：`finish-work` 命令资产（`assets/commands/finish-work.md`，
    不是技能）必须含 `Record before archiving` 与 `session pointers`。
- `specrune-start` 的 Step 3 路由表与 `specrune-continue` 的 Step 2 路由表逐行同构，
  仅 `canceled` 一行措辞不同（`start:36-56` vs `continue:20-41`）。
- `finish-work` 的 description 自称 "capture spec updates"，但正文没有任何写 spec 的
  步骤（`finish-work` 正文 70 行只做记录与归档）。
- `check` 的 description 写 "Phase 2 step 2.2"，而 `continue` 的路由表把 check 之后的
  下一步写成「spec update → commit → archive」——工作流的编号由模板决定，技能里写死
  编号违反 `req:consistency#workflow-surface-consistency` 已确立的「不硬编码 step 编号」纪律。

## Requirements

- R1 **description 收敛到 1024 字符以内**，保留「做什么 + 何时用」两要素与原有触发词
  （`/` 手势词、中文触发词、`NOT for ...` 边界句）。不改变技能的触发面。
- R2 **progressive disclosure 拆分**：把「只在特定分支才需要」的内容移入技能内
  `references/` 一层目录，SKILL.md 留一句指向 + 触发条件。候选：
  - `specrune-update-spec` → `references/code-spec-shape.md`（Mandatory shape 代码块与
    深挖用例）
  - `specrune-board` → `references/limits.md`
  - `specrune-brainstorm` → `references/coverage-checklists.md`（taxonomy + sweep）
  - `specrune-session-insight` → 已有 `references/cli-quick-reference.md`，补索引即可
- R3 **合并重复职责**：
  - `specrune-start` 的 Step 3 路由表改为指向 `specrune-continue` 的唯一路由表，
    `start` 只保留「无绑定任务时做什么」。
  - `specrune-finish-work` 删除 description 中不属于它的 "capture spec updates"，
    正文补一句指路 `specrune-update-spec`。
- R4 **新增闸门（Go 测试）**：
  - G1 每个 `SKILL.md` 的 `description` ≤ 1024 字符、非空、无 XML 标签。
  - G2 每个 `SKILL.md` 正文里出现的 `references/<name>.md` 链接，对应文件必须在
    嵌入源中存在（断链即红）。
  - G3 `references/` 深度只允许一层（`references/x.md`，不允许 `references/a/b.md`）。
- R5 **不动**：技能 `name`、frontmatter 的其他键、三处逐字节一致机制、任何被
  字面量测试钉住的段落（移走时必须原文搬运）。
- R6 所有改动同时落到嵌入源与 `.agents/skills/` 安装副本。

## Acceptance Criteria

- [ ] 12 个 `SKILL.md`（含 `specrune-meta`）的 `description` 全部 ≤ 1024 字符，
      且每条仍含「做什么 + 何时用」与原有触发词；由新增测试 G1 证明。
- [ ] `grep -rn "references/" core/internal/trellis/assets/skills/*/SKILL.md` 的每一处
      都在对应目录下存在该文件；由 G2 证明。
- [ ] `find core/internal/trellis/assets/skills -path "*references/*/*"` 为空；由 G3 证明。
- [ ] `specrune-brainstorm`、`specrune-update-spec`、`specrune-board`、`specrune-start`
      四个技能的 SKILL.md 行数分别相比现状下降（176→≤150、99→≤80、77→≤60、70→≤50），
      且原文中 `## Artifact rules` 六章节、`## Coverage taxonomy` 八类、
      `## Question rules` 的 `open-ended`、`取代：`、`session log --grep` 全部仍在嵌入源中。
- [ ] `specrune-start` 不再包含独立的路由表；`specrune-continue` 的路由表仍完整。
- [ ] `go test ./internal/trellis/ -count=1` 全绿（含新增的 3 条闸门测试）。
- [ ] `.agents/skills/**/*.md` 与 `core/internal/trellis/assets/skills/**` 的哈希一致。
- [ ] 新增 references 文件均为原文搬运：拆分前用 git diff 确认内容一字未改。

## Out of Scope

- 不改技能 `name`（`before-dev` 等非 gerund 命名维持现状；改名会牵动面包屑、
  命令资产与多个测试，收益低于风险）。
- 不改 `assets/commands/*.md`（`start.md` / `continue.md` / `finish-work.md` 是命令，
  不是技能）。
- 不引入真模型评测（Anthropic 建议的 e2e evals 需要独立 harness，本节只做结构断言）。
- 不改 `specrune-board/assets/specrune-board.html`。
- 不改任何 `.specrune/spec/` 规范正文（除按 R4 判据必须新增的守护条目）。

## Open Questions

无。

## Anti-goals

- 为了缩短行数而删掉契约、闸门或顺序要求。
- 把「拆成 references」变成「把内容藏起来」：SKILL.md 必须保留触发条件与一句话指向，
  模型不需要无谓地读 references。
- 拆分时改写原文导致字面量测试红，或只改嵌入源不改安装副本。
