# 实施清单：安装器一条命令

## 前置检查

- [ ] `git status` 确认只有本任务目录未跟踪；不覆盖用户已有改动。
- [ ] 确认 `npm/cli/lib/installer-core.mjs` 是五个安装器的唯一编排层，适配器不复制逻辑。
- [ ] 确认 DSH 面板不在本次改动范围；只验证其调用参数不被破坏。

## 1. 共享核心：参数与默认值

- [ ] `parseArgs`：`defaultScope` 回落到 `project`（dsh 仍显式 global）；新增 `opts.scopeExplicit`、`opts.dirExplicit`、`opts.developer`。
- [ ] 支持 `-g`，等价 `--scope global`；`-g` 与 `--scope` 同时出现抛 `UsageError`（退出 2）。
- [ ] `--developer <名字>` 进入 `opts.developer`，只用于自动 init。
- [ ] `commandUsage` 更新：默认 scope、`-g`、`--developer`、auto-init 说明。
- [ ] `--dry-run` 不触发 init、不写盘、不提问。

## 2. 项目根与自动 init

- [ ] 新增 `detectProjectRoot(start, opts)`：显式 `--dir` → 最近 `.specrune/` 祖先 → `git rev-parse --show-toplevel` → cwd。
- [ ] project scope 且未显式 `--dir` 时，把检测结果写入 `opts.dir` 后再调 adapter 的 `resolveTargets`。
- [ ] 新增 `ensureProjectCore(targets, opts, ctx)`：
  - [ ] `.specrune/workflow.md` 存在则跳过。
  - [ ] dry-run 只记录计划。
  - [ ] 二进制顺序：`ctx.locateBinary()` → `SPECRUNE_BIN` → PATH `specrune`。
  - [ ] 参数：`init --dir <root>`，可选 `--developer <name>`；`stdio: "inherit"`，不拼 shell。
  - [ ] 失败返回错误，install 退出 1 且不写宿主文件。
- [ ] 已有 `.specrune/` 但缺核心文件时走同一 init 补齐；已有内容不覆盖。

## 3. 模式识别与安装编排

- [ ] `install` 无显式 scope：project 已装 → project；否则 global 已装 → global；否则 project。
- [ ] global 分支：补当前项目 core，但不写 project 宿主文件、不重复装技能；输出“沿用 global”与切换命令。
- [ ] project 分支：先 ensure core，再走原 reconcileFiles / mergeOwnedConfig / skills / state 流程。
- [ ] `status` / `uninstall` 无显式 scope：project 已装 → project；否则 global 已装 → global；双装 → 报冲突并给两条清理命令。
- [ ] 显式 `-g` / `--scope` 跳过自动识别，保留现有互斥检测。
- [ ] `runSkills` 返回 `ok`；install 在技能失败时写状态、输出“安装未完成 + 重跑命令”、返回 1。
- [ ] 更新 install / uninstall / status 的 help 文本与 summary 用语。

## 4. 适配器默认值

- [ ] `plugins/opencode/src/install.mjs`：`defaultScope: "project"`，usage 同步。
- [ ] `plugins/pi/src/install.mjs`：同上。
- [ ] `plugins/claude/src/install.mjs`：同上。
- [ ] `plugins/codex/src/install.mjs`：保持 project，usage 同步 `-g`（global 仍纠正为 project）。
- [ ] `plugins/dsh/src/install.mjs`：保持 global，usage 同步 `-g`（project 仍纠正为 global）。

## 5. 测试

- [ ] `npm/cli/test/installer-core.test.mjs`：
  - [ ] 默认 scope 为 project。
  - [ ] `-g` 解析、与 `--scope` 冲突退出 2。
  - [ ] 项目根识别（子目录 / git 根 / 显式 --dir）。
  - [ ] 自动 init 成功、失败、dry-run 不调用。
  - [ ] 模式识别（project / global / 双装）。
  - [ ] 技能失败返回非 0 且状态仍写。
- [ ] 五个适配器测试：
  - [ ] 全新不带 scope 的安装落到 project。
  - [ ] `-g` 落到 global。
  - [ ] 原 `--scope project/global` 用例保持通过。
  - [ ] 自动 init 的 stub 二进制能收到 `init --dir` 与 `--developer`。
- [ ] `core/internal/cli/install_modes_e2e_test.go` 如受默认值影响，同步断言。
- [ ] 新增/更新测试不依赖真实 HOME：继续用临时目录与 fake binary。

## 6. 文档与规格

- [ ] 根 `README.md`：安装章节改为“默认 project + 自动 init”，global 用 `-g`；快速开始、Windows 示例、模式矩阵同步。
- [ ] 五个 `plugins/*/README.md`：安装示例、默认 scope、`-g`、自动 init、切换命令。
- [ ] `core/internal/cli/misc.go` 的 `initHelp`：说明宿主安装器会自动 init；单独 init 用于 core-only/CI。
- [ ] `.specrune/spec/backend/platform-registry.md`：project scope 前置条件改为“安装器自动 init；skills 子命令仍要求已初始化”。
- [ ] `.specrune/spec/backend/npm-distribution.md`：adapter 契约补 defaultScope / -g / auto-init。
- [ ] `.specrune/spec/cli-commands.md`：skills scope 说明与安装器自动 init 的边界。

## 7. 验证命令

```bash
node --test npm/cli/test/installer-core.test.mjs
node --test plugins/opencode/test/*.mjs
node --test plugins/pi/test/*.mjs
node --test plugins/claude/test/*.mjs
node --test plugins/codex/test/*.mjs
node --test plugins/dsh/test/*.mjs
(cd core && go test ./... -short -count=1)
task lint
task test
```

## 风险文件与回滚点

- `npm/cli/lib/installer-core.mjs`：核心编排；改动前先提交/保留可回滚 diff。
- `plugins/*/test/install.test.mjs`：默认值断言多，逐适配器跑，避免一次性全红。
- `core/internal/cli/misc.go`：只改帮助文本，不改 init 行为；如触及逻辑，先跑 `go test ./internal/cli`。
- 回滚：恢复 `defaultScope`、移除 auto-init/模式识别即可；无数据迁移、无状态格式变更。

## 提交前

- [ ] `git diff --check`
- [ ] 目标测试 + `task test` + `task lint` 全通过。
- [ ] 输出/退出码与 README 示例逐条核对。
