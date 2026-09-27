# worktree 身份继承 + OpenCode 插件契约漂移

## Goal

在 linked git worktree 里，SpecRune 必须像主检出一样解析出开发者身份——否则整个
工作流退化为「未初始化」：`task start` 直接报错，逐轮注入只剩一段 ERROR，用户看到
的表象是「OpenCode 绑不上 session、注不进上下文」。同时把 OpenCode 插件里两处与
仓库契约不一致的读取名（角色映射、环境变量名）修齐，并让 TS 侧环境变量读取纳入
既有的契约守护。

## Requirements

- **R1** `MainWorktreeRoot(repoRoot)` 对标准 `<main>/.git/worktrees/<name>` 布局返回
  主检出根；`.git` 是目录（普通仓库）或 gitdir 布局不符时返回空串。
- **R2** `Developer(repoRoot)` 在 worktree 里、本 checkout 无 `.trellis/.developer`
  时，从主检出读取身份；`TRELLIS_DEVELOPER` 与本 checkout 文件仍优先。
- **R3** OpenCode 插件 `mapAgent` 覆盖 SpecRune 三个子代理名
  （`specrune-implement`→implement、`specrune-check`→check、
  `specrune-research`→research），与 pi 扩展的角色表一致；`build`→implement、
  `plan`→research 保留，未收录的自定义 agent 仍回落默认 implement。
- **R4** OpenCode 插件读取的 SpecRune 自有环境变量名与 §13.3 契约一致：二进制覆盖
  用 `SPECRUNE_BIN`（不是 `SPEC_RUNE_BIN`），仓库根覆盖用 `SPECRUNE_REPO`
  （不是 `SPECRUNE_REPO_ROOT`）。
- **R5** 环境变量契约守护覆盖 TS 资产（pi 扩展 + OpenCode 插件）：凡是
  `SPECRUNE_*` / `SPEC_RUNE_*` / `TRELLIS_*` 前缀的 `process.env` 读取，必须在
  §13.3 契约表登记，否则测试失败。
- **R6** 需求规格 §13.3 契约表补登 OpenCode 插件的读取点与新变量，§13.4 记录 TS 侧
  守护；§N 编号只追加不重排。

## Acceptance Criteria

- [x] `core/` 下 `go test ./...` 全绿。
- [x] `task lint`（golangci-lint）通过。
- [x] 新增 `MainWorktreeRoot` 测试：worktree 布局返回主检出根、普通仓库返回空、
      畸形 gitdir 返回空。
- [x] 新增 `Developer` 测试：worktree 无本 checkout `.developer` 时继承主检出身份。
- [x] 新增 TS 侧 env 契约测试：内嵌 TS 资产里每个 SpecRune 自有 env 读取都在契约表。
- [x] 实测（真实 worktree）：`specrune context` 不再输出 `Not initialized`，
      `specrune task start` 能把指针写到 `opencode_<sessionID>`。
- [x] 实测（OpenCode v2.0.18）：握手成功、`task start` 绑定成功、注入非空且模型能
      复述 `CURRENT TASK`。

## Constraints

- 只动 `core/`（Go 代码与内嵌 TS 资产）与 `docs/需求规格.md`；不 import / 复制上游
  Trellis 代码。
- 保持最小改动：不顺手重构 `MainWorktreeRoot` 之外的路径解析，不给插件加新功能。

## Notes

- 根因（实测）：`MainWorktreeRoot` 比正确布局多算了一层 `filepath.Dir`，
  `Base(mainGit)` 恒为仓库目录名而非 `.git`，函数恒返回空串——worktree 场景下
  `Developer()` 的第三条兜底路径从未生效。该函数此前没有任何测试。
- OpenCode 整合的钩子/协议本身实测是通的（v2.0.18：`session.prompt` /
  `session.context` / `tool.execute.before` 均触发，shell 票据与注入均生效），
  所以本次不重构插件协议层。
