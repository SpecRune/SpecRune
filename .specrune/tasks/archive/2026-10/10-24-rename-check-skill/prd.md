# check 技能更名 specrune-review

## Goal

`specrune-check` 同时是**技能**名（`.agents/skills/specrune-check/`）与**子代理**名
（4 平台 agents），同名不同实体，宿主按名解析时无法消歧。技能改名为
`specrune-review`，子代理名字不动。改名面仅技能侧；4 平台 agents、
`AGENT_ROLES` 映射、workflow dispatch 指令全部保留原名。

## Confirmed Facts

- 技能侧引用面（5 处正文）：`assets/skills/specrune-check/SKILL.md`（自身 name + 标题）、
  `assets/skills/specrune-continue/SKILL.md:34` 路由表、`assets/skills/specrune-start/SKILL.md:55`
  路由表、`assets/commands/start.md:57` 路由表、（`commands/continue.md` 无引用）。
- workflow 模板的 `dispatch the specrune-check agent`（scaffold.go:316、
  workflowtemplates.go:166）指**子代理**，不改。
- agent 模板 frontmatter name（4 平台 × specrune-check.md）不改；`extension.ts:1009`
  的 `AGENT_ROLES` 键不改。
- 测试锚点：`workflow_consistency_test.go:493-494`（skillAsset "specrune-check"）、
  `validate_workflow_test.go:137,514`（dispatch 句子串，不改）、
  `assets_install_test.go` / `dshplatform_install_test.go` / `lifecycle_test.go` /
  `manifestownership_test.go` / `undistributed_test.go`（agent 路径，不改）、
  `ccplatform/embed_test.go`（agent 名单，不改）。
- 既有改名迁移范式：`manifestprune.go` `MigrationRename`（0.1.1 的
  trellis-check → specrune-check 就是同型操作，From/To/Version/Description 四元组）。
- 本仓 spec 一处引用：`.specrune/spec/task-workflow.md:67`（引用的是 dispatch 句，
  不改）；`.agents/skills/` 安装副本逐字节闸门要求同批改名。
- 上游 0.1.1 迁移把 trellis-check 更名为 specrune-check（agent）；本次是技能同名
  分离，语义是「技能让名给代理」。

## Requirements

- R1 `assets/skills/specrune-check/` 目录更名为 `specrune-review/`；frontmatter
  `name: specrune-review`，标题与正文自我指涉同步；description 增补消歧句
  （「sub-agent platforms dispatch the specrune-check agent; this skill serves
  the main session」）。
- R2 三处路由表引用（continue 技能、start 技能、start 命令）改为 `specrune-review`。
- R3 `.agents/skills/` 安装副本同批：删旧目录、落新目录（逐字节闸门自动验证）。
- R4 迁移：`MigrationRename` 两条（.agents 与 .pi 双根），From
  `.agents/skills/specrune-check/SKILL.md` → `.agents/skills/specrune-review/SKILL.md`
  等，Version `0.6.7`。
- R5 测试更新：`workflow_consistency_test.go:493-494` 改读 `specrune-review`；
  其余测试锚点核对后按需更新。
- R6 本仓 spec / workflow.md 若有技能名指涉则同步（已核实仅 task-workflow.md:67
  引 dispatch 句，不改；`.specrune/workflow.md` 由模板生成，随 R7 走 update）。

## Acceptance Criteria

- [ ] `go test ./...` 全绿；`specs --check` 真错误 0。
- [ ] `assets/skills/` 与 `.agents/skills/` 均无 specrune-check 目录、有 specrune-review。
- [ ] 4 平台 agents 仍为 specrune-check.md，`go test` 中 agent 名单断言不变。
- [ ] 存量项目 update 后旧技能目录更名，旧内容被用户改过时保留并提示。

## Out of Scope

- 子代理改名（`specrune-implement` / `specrune-research` 与技能无同名冲突，不动）。
- workflow 模板 dispatch 措辞、`AGENT_ROLES` 映射、platform agents 文件名。
