# 恢复 PR 门禁并新增 task pr 预检

## Goal

恢复 `.github/workflows/ci.yml` 作为 PR 与 master 直推的最小门禁；新增 `task pr` 作为唯一对外预检命令，`release:check` 与两条工作流复用同一条任务链；同步 README、`.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/cli-contract.md` 的「PR 没有自动检查」表述。

## Confirmed Facts

- `66e308c`（2026-11-09）删除了 `ci.yml`，原因写在 `.github/workflows/release.yml:3-5`：Actions 额度耗尽；现只剩 `release.yml`，只在 `push` 到 `v*` tag 触发。
- 社区 PR 该被拦住的失败都发生在「合并后才发现」：`#76`（`go fix` modernize 未过）、`#101`（27 行 CRLF 脏 diff）、`#6`（编译失败）。`#76` PR 正文原文：「fork PR 的 Actions 未经 approve 不会运行……PR 描述里的本地验证链（build / vet / gofmt）不含 modernize，也没挡住」。
- `Taskfile.yml` 现有门禁任务：`lint`（`go fix -diff ./...` + `golangci-lint run ./...`）、`test`（Go 全量）、`npm:test`、`plugins:test`、`build`；`release:check` 把前四项手工串联，没有 `build`，且与 `release.yml` 的 step 顺序各写一份。
- `release.yml` 的 `golangci-lint` 版本钉死 `v2.14.0`，注释说明「不走 golangci-lint-action，要额外 `checks: write`」。
- 本仓是 GitHub Free 私有库，rulesets / branch protection 不可用（`quality-guidelines.md#merge-via-pr` 已记录），因此平台侧无法强制 required checks；CI 只能做到「PR 上留红绿痕迹」。
- 旧 `ci.yml`（`66e308c^`）含 npm-smoke 三平台矩阵作业（3 OS × 六平台交叉编译 + npm pack + 全局安装冒烟），是整个流水线最贵的部分。

## Requirements

1. `.github/workflows/ci.yml`：`pull_request` + `push: branches: [master]` 触发，单作业跑 `task pr`；`concurrency` 按 PR 号取消上一轮；`permissions: contents: read`。
2. `Taskfile.yml` 新增 `pr` 任务，顺序固定为 `lint` → `test` → `npm:test` → `plugins:test` → `build`；`release:check` 改为只调 `task pr`，不再各自抄一份命令。
3. `release.yml` 的四个门禁 step（`task test`、npm 单测、`task plugins:test`、`task lint`）合并为 `task pr`，与 PR 门禁同命令；`task release` 保留在门禁之后。
4. golangci-lint 的版本与安装步骤收敛到一个复合 action `.github/actions/setup/action.yml`（Go 版本取 `core/go.mod`、task、Node 24、golangci-lint `v2.14.0`），两条工作流都 `uses:` 它，版本只钉一处。
5. 文档与规格同步：`README.md` 开发段、`quality-guidelines.md#ci-version-source`、`#merge-via-pr`、`#pre-commit-checklist`、`cli-contract.md` 的 `#task-validate-not-done` 里「PR 无自动 CI」的表述全部改为「PR 门禁恢复 + `task pr` 是唯一入口」。
6. 不恢复 npm-smoke 三平台矩阵：它的目标是「装得上」，与 `plugins:test` 的包测试重叠度高，代价是 3 台 runner 全量交叉编译；额度紧张时优先保住单作业门禁。

## Acceptance Criteria

- [x] `task pr` 从仓库根一条命令跑完 lint / Go 全量 / npm 单测 / 插件测试 / 本机构建，任一步失败即非零退出
- [x] `release:check` 与 `.github/workflows/ci.yml` 都只调 `task pr`，不再各自复制命令清单
- [x] `golangci-lint v2.14.0` 的安装步骤只出现在 `.github/actions/setup/action.yml` 一处
- [x] `rg -n "PR 不再有自动 CI|PR 上没有自动检查|不再触发自动门禁"` 在 README 与 `.specrune/spec/` 下无命中
- [x] `task pr` 在本机全绿（含 `specs --check` 规格引用闸门）

## Out of Scope

- npm-smoke 三平台矩阵与 Windows/macOS runner（额度成本，未验证前不恢复）。
- 平台的 required checks / branch protection（GitHub Free 私有库不可用）。
- review skill rubric 的「接线清单」与台账校验（另两条优化，单独立任务）。
- `.specrune/tasks/` 与 `.specrune/sessions/` 的入库策略。

## Open Questions

- 无。额度风险已知：门禁会消耗 Actions 分钟数，但单作业 + 无矩阵是本仓当前能做到的最低成本形态。
