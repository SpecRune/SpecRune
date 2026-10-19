# prd: 归档报错说清事实与出路 —— 不再假定字段写错

## Goal

`specrune task archive` 在 `branch == base_branch` 时拒绝，报错文案却写成
「修好其中出错的那个字段」。这两个字段都是 SpecRune 自己填的：`create` 写
`base_branch`，`start` 写 `branch`。用户没有任何「写错」的动作可供修复。

文案改成陈述事实（这个任务是在目标分支上建的）并给出两条出路，判定与豁免行为
一概不动。

## Confirmed Facts

- `store.go:1116-1124`：`branch == base_branch` 且非空 → 拒绝。文案含
  「PR 无法以自身分支为目标」与 `# 仅当这个任务从未以 PR 形式落地`。
- `store.go:1126-1133`：`branch` 空 + `base_branch` 非空 + 有远端 → 拒绝。
  末尾同样带 `# 仅当这份工作没有自己的分支`。
- `store.go:837-841`（`start` 期预警）：同样用「PR 无法以自身分支为目标」。
- `disk-format.md:181-188`：`base_branch` 是「PR 目标，非工作分支」。
- `--skip-branch-validation` 放行归档且不改元数据（`store.go:1112-1114`）。
- 该校验目前零测试覆盖，所有归档测试都传 `SkipBranchValidation: true`。

## Requirements

- R1 `branch == base_branch` 的报错第一句陈述事实：两字段相同意味着任务是在
  目标分支上建的，元数据描述不了被合并的工作。删掉「修好其中出错的那个字段」。
- R2 两条出路并列给出：切分支后 `set-branch`；或 `archive --skip-branch-validation`
  并说明它「不记录 PR，只归档」。
- R3 `branch` 空那条的豁免注释同样改成描述效果，不再用「仅当……」评判动机。
- R4 `start` 期预警文案与 R1 同源：说事实，并补一句「现在切分支仍来得及」。
- R5 判定条件、退出码、`--skip-branch-validation` 行为一概不变。
- R6 文案不出现任何特定项目的纪律名词（不写「分支纪律」「禁止直推 master」）。

## Acceptance Criteria

- [ ] `specrune task archive` 在两字段相同时的 stderr 不含「修好其中出错的那个字段」，
      不含「从未以 PR 形式落地」。
- [ ] 报错里同时出现 `set-branch` 与 `--skip-branch-validation` 两条出路。
- [ ] `task start` 在两字段相同时的警告说事实并给出「现在切分支」的下一步。
- [ ] `go build ./...`、`go vet ./...`、`go test ./...` 通过（`TestDsh*` 既有失败除外）。
- [ ] `git diff` 不含 `--skip-branch-validation` 判定逻辑的改动。

## Out of Scope

- 不改判定条件，不加 `task create` 闸门。
- 不改 `--skip-branch-validation` 的帮助文案（上一任务的方向性错误已回退）。
- 不修 `TestDsh*` 既有失败。

## Open Questions

无。

## Anti-goals

- 把报错改成「主干开发也合法，请放心跳过」——那是在替用户做关于其项目纪律的判断。
- 为了文案顺手改判定。
