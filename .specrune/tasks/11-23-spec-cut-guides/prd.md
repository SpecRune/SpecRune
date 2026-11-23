# spec 树减重：拆掉 guides 层的通用方法论

## Goal

`.specrune/spec/guides/` 里的 12 份 97.5 KB 文档，绝大多数是「模型无需被告知如何思考」的通用
方法论（测试、故障模式、复用、跨层、克制、派发）。按 2026-11-23 的实测判据——只留源码答不了的
东西——把其中的**本仓知识**内联到真正生效的位置，其余删除；留下来的两份写作约定继续住在
`guides/`，另两份既然讲的都是实现约定，并进 `backend/` 层。

## Confirmed Facts

- 12 份合计 97,546 B：判 delete 7 份 38,105 B，merge 到 `backend/` 2 份 26,177 B（质量 21,560、
  日志 4,617），keep 2 份事实清单 11,853 + 10,347 留给 `11-23-spec-cut-slim`，`index.md` 11,064
  重写。
- 四处引用早已写作 `req:backend/quality-guidelines` / `req:backend/logging-guidelines`
  （`backend/ui-guidelines.md`、`backend/testing-guidelines.md`、`architecture.md`、
  `backend/ipc-protocol.md`），而这两个文件当时不在 `backend/`——门禁对无锚点的 `req:` 不校验，
  断址一直静默（见 `11-23-spec-cut-gate`）。
- 删文件会当场红两处：`guides/index.md` 的表行断链（`index-ref` 真错误）；
  `core/internal/specrune/workflow_consistency_test.go` 的 `requireSample` 读真实文件。
- 会永久丢失的本仓知识只有 4 处 + 1 处未证实：分支纪律/无平台强制门禁/fork PR 需 approve
  （只在质量文档里）、early return 丢输出不丢副作用（`printReviveHint` 共享 helper 的由来）、
  熔断告警不走 `debug()` 而直写 stderr 且措辞要同时覆盖两种失败、`ponytail:` 约定定义；
  `subagent-artifacts/<runId>_<agent>_output.md` 在 session #115 之后是否还存在，无法证实。

## Requirements

- 只有「源码答不了、且本仓特有」的条目才允许内联进 `spec/`；通用思考方式一律不搬。
- 内联落点必须是它真正生效的位置（纪律进 `backend/quality-guidelines.md`，观测口径进
  `backend/logging-guidelines.md`，翻回语义进 `task-workflow.md`）。
- `guides/index.md` 重写成「还剩什么 + 原来要查的东西去哪了」，迁移说明写清日期与去向。
- 一处不留 `guides/<deleted>.md` 形式的死引用：改引用时按新路径逐条核对，不动锚点。

## Acceptance Criteria

- [x] `guides/` 只剩 `cli-command-inventory.md` / `index.md` / `skill-docs-package.md`；
      质量与日志两份在 `backend/`。
- [x] `specs --check` 通过（48 文件 / 717.1 KB / 10741 行，此前 55 文件 / 760.5 KB）。
- [x] `go test ./internal/specrune/` 全绿（含 `workflow_consistency_test.go` 的真样本断言，
      路径改指 `spec/backend/quality-guidelines.md`）。
- [x] 四处内联落位：`#ponytail-marker`（质量）、`#start-revives-guard` 的丢指令段（工作流）、
      熔断告警措辞（日志）、`#same-family-members` 的逐成员枚举判据（测试规范）。
- [x] 仓库外部引用同批修正：`CONTRIBUTING.md` 的规范路径、`.github/actions/setup/action.yml`
      与 `.github/workflows/ci.yml` 的 `req:` 前缀。

## Out of Scope

- `cli-command-inventory.md` / `skill-docs-package.md` 两份事实清单（抽掉或改写留给
  `11-23-spec-cut-slim`）。
- `backend/quality-guidelines.md` 与 `backend/npm-distribution.md` 之间的 4 处重复删减——同属
  第二刀。
- `codex-dispatch-consistency.md` 里的签名表与必测项表：按「L3 事实只指路径不抄」的新写法，
  不搬是对的，但要在 slim 里记一条理由。

## Open Questions

- `subagent-artifacts/` 目录在 session #115 砍掉运输层后是否还会产生？若会，相关取证约定要
  另找一处安置；若不会，`subagents.md` 里残留的描述也该删。
