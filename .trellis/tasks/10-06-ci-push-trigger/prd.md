# ci.yml 补 push 触发，让 master 直推也过门禁

## Goal

让机制侧与约定侧对齐。分支纪律明确禁直推 master，但 `ci.yml` 只在
`pull_request` 触发——**绕过 PR 直推 master 可以合入任意红测试**。

## 已核实的事实

`.github/workflows/ci.yml:13-14` 的 `on:` 只有 `pull_request:`，
无 `push`、无 `schedule`。对照 `quality-guidelines.md` 的「分支纪律」
（禁直推）与 `index.md` 疑似缺陷表已记的这条：**约定侧禁直推，机制侧恰好不设防**。

本会话的 7 个任务全程在 master 上做特性分支开发、经 Merge 合回，
说明实际纪律靠人守；一旦有人直推，机制不拦。

## Requirements

- **R1**：`ci.yml` 增加 master 直推的触发（`push: branches: [master]`），
  使直推也跑全部门禁步骤。
- **R2**：触发范围须显式限定（只 master，不所有分支 push）——
  否则每次开分支的 push 都排队跑同一批步骤，白烧 CI 配额。
- **R3**：门禁步骤本身不动。test / lint / build 三步与 PR 路径**逐字一致**，
  不得出现「push 路径少跑一步」。

## Acceptance Criteria

- [ ] `ci.yml` 的 `on:` 含 master 的 push 触发，且**不含**其他分支
- [ ] push 路径与 PR 路径跑**同一组**步骤（逐字一致，无差异）
- [ ] `concurrency` 组在 push 事件下不冲突（现有表达式用
      `github.event.pull_request.number || github.ref`，push 时退化为 `github.ref`，
      **须核实**这仍能正确分组取消）
- [ ] 改动后 YAML 语法有效（本地能解析）
- [ ] `specrune spec check` 过、`gofmt -l .` 空（本任务不改 Go，lint 应无变化）

## 明确不做

- 不加 `branch protection` / `required checks`（那是 GitHub 仓库设置，
  不是本仓代码能改的——**若要真正设防，这是与本任务互补的另一件事**）
- 不改 `release.yml`（它有独立的 push/tag 触发，与门禁职责分离）
- 不改门禁步骤的内容（测试集、lint 配置都不动）
- 不引入新 action 或新依赖

## Notes

- 本条已记入 `index.md` 的「本仓记录在案的疑似缺陷」表，修复后应更新该表指向。
- **判据要说清**：加 `push` 触发只是让机制**看得见**红测试，
  拦不拦得住取决于 branch protection。所以本任务的价值是
  「直推至少会红」而非「直推进不来」——后者需要仓库设置。
- 证据行号以任务创建时为准，动手前重新 `rg` 核一遍。
- 相关 spec：`quality-guidelines.md`「CI 与工具链版本来源」。