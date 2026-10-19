# prd: 任务分支闸门 —— 默认分支上禁止建任务，归档校验有契约锚点

## Goal

`specrune task create` 在仓库默认分支（通常是 `master`）上直接建任务，会把
`base_branch` 与随后 `start` 写入的 `branch` 都记成默认分支。归档时
`validateBranchMetadata` 判 `branch == base_branch` 并拒绝，用户只能加
`--skip-branch-validation` 绕过——于是本仓明确裁决的分支纪律
（`quality-guidelines.md#branch-discipline`：禁止在 master 上直接提交、成果走 PR）
唯一的机械牙齿被绕过掉。

本任务把闸门提前到**建任务那一刻**：默认分支上拒绝 `create`，并提示先切分支。
归档校验保持拒绝，但它的判定与豁免语义必须在契约里写清楚，不再是从上游带过来的
无锚点代码。

## Confirmed Facts

- `store.go:1103-1135` `validateBranchMetadata`：
  - `branch == base_branch` 且非空 → 拒绝（`:1116-1124`），不区分默认分支、不看
    `pr_url`；
  - `branch` 空 + `base_branch` 非空 + 有远端 → 拒绝（`:1126-1133`）；
  - `skip` 为真直接放行（`:1112-1114`）。
- 写入链：`create` 用 `DefaultBranch()`、解析不到退回 `CurrentBranchName()`
  （`store.go:503-517`）；`start` 在 `branch` 为空时填当前分支，相等时提前告警
  「归档会拒绝」（`store.go:780-793`, `:816-821`）。
- **该校验没有任何测试覆盖**：所有归档测试一律传 `SkipBranchValidation: true`。
- 规范里没有该判定的契约行；`disk-format.md:181-188` 只写了 `base_branch` 是
  「PR 目标，非工作分支」。
- 用户裁决（2026-10-19）：不改判定为「放行主干开发」，而是把闸门提前；既有脏数据
  仍可用 `--skip-branch-validation` 作为**显式纪律豁免**收尾。
- `specrune dispatch` 的底单只记录一次 `agent=research` 的 `CompileContext` 产物
  （`trellis/dispatch.go:92-97`），契约（`injection-chain.md#research-package-priority`）
  也只定义 `priorityPkgs` 与 `context`。不含调用方提示词。

## Requirements

- R1 `task create` 在仓库默认分支上运行时报错退出（非零），文案给出
  `git switch -c feature/<主题>` 的下一步，并指向分支纪律契约。
- R2 默认分支判定沿用 `DefaultBranch()`，解析不到时退回 `CurrentBranchName()`；
  非 git 仓库、分离头指针等无法判定的情形不得因此拒绝创建。
- R3 归档校验判定不变：`branch == base_branch` 仍拒绝；`--skip-branch-validation`
  仍放行。
- R4 `--skip-branch-validation` 的帮助文案改成「显式纪律豁免」语义，不再说
  「仅当从未以 PR 形式落地」——那个条件恰恰最需要被拦。
- R5 `store.go:816-821` 的 start 期预警文案随之更新：它现在描述的是一条即将发生的
  拒绝，应继续如此，但要点名根因（站在默认分支上建的任务）而不是让人去猜。
- R6 `branch-discipline` 契约块补写判定：三条拒绝条件、豁免语义、闸门位置。
- R7 `dispatch` 的文档修正：`specrune-brainstorm/SKILL.md` 与
  `injection-chain.md#research-package-priority` 说明底单是编译上下文清单，
  不含调用方提示词。

## Acceptance Criteria

- [ ] 在默认分支上 `specrune task create` 退出非零，stderr 含 `git switch -c`
      与分支纪律契约的指引。
- [ ] 在特性分支上 `specrune task create` 行为与今天一致（成功）。
- [ ] 非 git 目录里 `task create` 仍成功。
- [ ] 新增测试覆盖：默认分支拒绝、特性分支放行、非 git 放行、
      `branch == base_branch && pr_url 空` 归档拒绝、skip 放行。
- [ ] `--skip-branch-validation` 帮助文案不再出现「从未以 PR 形式落地」。
- [ ] `quality-guidelines.md#branch-discipline` 含三条拒绝条件与豁免语义。
- [ ] `go build ./...`、`go vet ./...`、`go test ./...` 通过（`TestDsh*` 既有失败除外）。

## Out of Scope

- 不放宽归档校验（不引入「默认分支相等就放行」）。
- 不改 `task start` 的 `branch` 写入逻辑。
- 不给 `dispatch` 增加 prompt 字段（用户裁决只修文档）。
- 不修 `TestDsh*` 的既有失败。

## Open Questions

无。

## Anti-goals

- 把 EXIT 变成删掉校验。分支纪律唯一的机械牙齿就是这条校验。
- 在非 git 环境或分离头指针下误拒——那会让所有在 tarball / CI 里跑 `create`
  的场景失效。
