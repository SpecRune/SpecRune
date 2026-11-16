# PR#111 修评审意见：clone 失败误判成功 + 补面板规范

## Goal

按 jsfaint 对 PR #111 的评审（CHANGES_REQUESTED，2 阻断 + 2 建议）修改分支
`fix/panel-wizard-clone-create-v2`。

## Confirmed Facts

评审原文（2026-11-16）：

- **阻断1 · clone 失败仍被前端当作成功** — `plugins/dsh/panel/lib/index.js:1234`：
  `git clone` 非零退出时路由返回 `{ exitCode, out, err }`，**既无 `ok:false` 也无 `error`**；
  前端判定是 `client.js:2075` 的 `if (r.ok === false || r.error) throw`，`api.post`
  （`client.js:69`）也不看 HTTP 状态。后果：失败被记为 `✓ Clone 仓库`；`advanceDir`
  拿不到 `r.dir`，落点保持猜测值 `cloneDirOf()`；猜测目录已存在时 init 会把 `.specrune/`
  铺进已有目录并登记——正是本任务 R3 要消灭的「静默 init 到错目录」。
  本 PR 已给「多/零新增」两个分支补了 `ok:false`，**这里漏了**。
- **阻断2 · 台账声称的规范改动不在 PR 里** — `dsh-panel-state.md` 仍是 **68 行旧内容**
  （已确认），缺 `#wizard-chain`、`#panel-git-timeout`、`#panel-deploy-to-runtime` 三节；
  评审 grep 三节关键词无命中，且台账引用的提交 hash 在本分支不存在。
  同一问题见 `prd.md:35,38`：验收写「真 git E2E 见 review Round 1/2」，而 Round 1/2 无 E2E 记录。
- **建议3 · 落点判定无自动化测试** — `index.js:1230-1265` 的 readdir 差集、唯一新增、
  多新增报错、`rev-parse` 修正全无覆盖，这也是阻断1 能溜过去的原因。
  `plugins/dsh/panel/test/hosts.test.mjs` 已有「假 ctx + 假 subprocess + 真 HTTP 路由」模式可复用。
- **建议4 · clone 进已存在空目录报 500 的文案** 应补一句「目录可能已 clone，请手动选择」。

## Requirements

- R1（阻断1）：clone 失败分支返回 `ok:false` + 可读 `error`（含 git 退出码与错误摘要），
  保留 `exitCode`/`out`/`err` 字段。
- R2（阻断2）：把三节规范补回 `.specrune/spec/backend/dsh-panel-state.md`——
  向导步骤链装配与落点契约、面板部署到运行时副本、git 长命令超时。
- R3（建议3）：给落点判定补自动化测试（readdir 差集唯一新增 / 多新增报错 / clone 失败）。
- R4（建议4）：clone 进已存在空目录（`added.length === 0`）的 500 文案补「目录可能已 clone」。
- R5：台账与验收对齐——`prd.md` 里「真 git E2E 见 Round 1/2」的说法改成与事实一致。

## Acceptance Criteria

- [x] clone 非零退出时路由返回 `ok:false` 与可读 `error`（含退出码）。
- [x] 前端拿到 `ok:false` 会抛错，不再把失败记成成功（有测试或代码路径证据）。
- [x] `dsh-panel-state.md` 含三节：向导链契约、部署到运行时副本、git 长命令超时。
- [x] 三节规范内容与实际代码一致（落点优先级、300s、部署链路）。
- [x] 落点判定有自动化测试覆盖：唯一新增、多新增报错、clone 失败。
- [x] 已存在空目录的 500 文案含「目录可能已 clone」。
- [x] `npm --prefix plugins/dsh test` 全绿；`specs --check` 通过。

## Out of Scope

- 不改向导 UI 与其它 tab 行为。
- 不重做 panel 测试体系（只补落点判定这一处）。
