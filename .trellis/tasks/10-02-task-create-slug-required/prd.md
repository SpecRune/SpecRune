# 任务创建必须显式传 slug

## Goal

task create 的 slug 改为必须显式传入：删除 Slugify 从标题推导的内部兜底（非 ASCII 标题会得到空串），并在所有引导面（CLI 帮助、workflow-state、workflow 模板、skills/commands 资产）加上 --slug 示例，先改规格再动代码

## Requirements

- R1 `CreateTask` 废除缺省推导：删除 `store.go` 的 `Slugify(title)` 兜底；`--slug` 为空时报错，文案按 error-handling 约定给出「传 ASCII slug」的示例。`Slugify`（io.go）唯一调用点消失，函数与 `TestSlugify` / `TestSlugifyHasNoPathSeparators` 一并删除。
- R2 显式路径校验不变：拒绝路径分隔符 / `..`、拒绝 MM-DD 日期前缀（上游 #377），校验仍全部发生在任何写入之前。
- R3 所有引导面的 create 示例补 `--slug`：task 帮助（用法行、示例、usagef）、根帮助两处、init 下一步提示、native 与 tdd 模板的 no_task 面包屑及 1.0 步骤、`assets/commands/start.md`、`specrune-brainstorm/SKILL.md`。
- R4 本仓安装副本 `.trellis/workflow.md` 与模板同提交更新（先例 dd7a5b7）。
- R5 规格先行：追加 §31，声明取代 §28.3 中「空串守卫保持现状」的裁决；§28 原文不动。

## Acceptance Criteria

- [x] `core/` 下 `go build ./... && go test ./...` 全绿（另过 task lint / go fix 评估 / gofmt / go vet）
- [x] 缺 `--slug` 的 create 报错并引导传 slug，且不留下半成品目录（`TestTaskCreateSlugRequired`）
- [x] 全仓 `rg 'task create'` 的引导文本均含 `--slug`；`rg 'Slugify\('` 仅剩 `SlugifyDeveloperName` 家族
- [x] §31 已追加、§28 未动

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
