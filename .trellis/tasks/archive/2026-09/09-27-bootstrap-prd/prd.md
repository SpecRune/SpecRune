# bootstrap prd 增加按项目实际去模板的指令

## Goal

引导任务 prd.md 只讲填不讲删：无数据库的项目也会被指导填满 database-guidelines.md。给 prd 增加「模板是起点非清单：删掉不适用模板、同步 index.md」的显式指令与清单项，并同步规格与测试。

## Requirements

按需求规格 §19.2 的契约：

- 引导任务 prd.md 含显式去模板指令：模板是候选起点而非契约（starting point, not a contract），仓库里没有对应物的模板一律删除（例：无数据库删 backend/database-guidelines.md），并说明理由——描述项目不做之事的规范文件会被子代理当成项目事实。
- 删除或改名文件后更新所在层 index.md 的 Guidelines Index 表，只列真实存在的文件。
- guides 差异化措辞：`spec/guides/` 已预填、默认保留，明显不适配才改或删。
- 清单项：各项目类型与 monorepo 逐包路径的清单均含一条 Remove templates 项，位置在 Fill 与 Add code examples 之间（即建议的执行顺序）。
- 规格：docs/需求规格.md 追加 §19，遵守 §N 只追加规则。
- 测试同步：既有清单断言延续，新增 prd 去模板指令专项测试（§19.4 守护机制）。

## Acceptance Criteria

- [x] `bootstrapChecklistItems` 各分支（backend / frontend / fullstack / monorepo 逐包）清单含 `Remove templates that don't apply to this project`，且 prd 复选框一一对应（TestBootstrapTaskScopesToProjectType）。
- [x] 生成的 prd.md 含「starting point, not a contract」指令段、具体模板文件名示例与 index.md 同步要求（TestBootstrapPRDInstructsTemplateRemoval）。
- [x] docs/需求规格.md 追加 §19，编号只追加，契约描述与实现一致。
- [x] `go test ./...` 全过、`go vet` 干净；实际 init 生成物 prd.md 含清单项与指令段。

## Notes

- Keep `prd.md` focused on requirements, constraints, and acceptance criteria.
- Lightweight tasks can remain PRD-only.
- For complex tasks, add `design.md` for technical design and `implement.md` for execution planning before `specrune task start`.
