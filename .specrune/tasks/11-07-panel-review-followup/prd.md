# 面板 PR #86/#87 审查意见收口

## Goal

上游对 #86 与 #87 各留一批 inline 意见（合计 12 条，2 条中 / 4 条低-中及低 /
6 条提示与小问题）。逐条核实后**全部属实**，本任务把它们修完：让预览与执行同构、
失败态可观测、状态判定不再漏判或死循环、旧客户端不炸、写路由校验注册表。

## Decompose verdict

单任务。同一批意见、同一组文件，且多条修法共享同一处代码（dry-run 旗标与
解析态判定），拆开会互相踩。

## Confirmed Facts

（2026-11-07 逐条读码核实，行号取各自 head）

| # | 位置 | 核实结论 |
|---|---|---|
| 1 | index.js:698 | 真检不带 `--migrate`，`hasPendingMigrations` 恒 false（lifecycle.go:353），模板全一致时提前返回「无需改动任何文件」→ 面板归 `stampOnly` → 执行却带 `--migrate` 真改名。属实 |
| 2 | index.js:703 | 真检不带 `--allow-downgrade`，CLI 在扫描文件**前** return（lifecycle.go:230-236），`detail` 只剩一行，降级预览无清单。属实 |
| 3 | client.js:3034 | `out \|\| err` 永停在 stdout，而错误走 stderr（cli.go `uiErr().ERR`）。属实 |
| 4 | index.js:737 | `cmp==0` 且有改动：CLI 既不打印「已经是最新的」（356-366 要求全空桶）也不打印「这将升级」（377 要求 `cmp>0`）→ 落 unknown，而 `-n` 正是为这类项目设计的。属实 |
| 5 | index.js:404 | `Promise.race` 拒绝后不终止 handle。已确认 `dsh-subprocess-local` 的 handle 暴露 `terminate()`（SIGTERM→graceMs→SIGKILL）与 `waitForExit()`。属实 |
| 6 | index.js:685 | 守卫只查 `workflow.md`；`registry.resolveByPath` 现成（index.js:1027 在用）。属实 |
| 7 | client.js:3028 | `stampOnly` 走提前返回，没到 `CreateBackup`（lifecycle.go:397），「备份已建立」是谎报。属实 |
| 8 | index.js:739 | `CompareVersions` 遇 `-` 截断（updater.go:922），同 tag 不同 commit 比较相等 → 变化全落在 `将自动更新`/`将新增` 区块 → 三个已知文案都不匹配 → unknown，入口静默消失。属实 |
| 9 | index.js:723 | `devBuild` 时 CLI 跳过降级判定且不推进版本戳（lifecycle.go:228、368），确认后重查仍 upgradable，徽标永不消失。属实 |
| 10 | index.js:797 | `PROJECT_HOST_INSTALLERS` 不含 `dsh`，旧客户端恒传 `platforms=dsh` → 400。属实 |
| 11 | client.js:2805 | 400 `{error}` 未被读取，弹层显示「退出码 -1 / (无输出)」。属实 |
| 12 | — | `runExe` 的 `out \|\| err` 同一问题（本轮已修，见提交） |

## 决策（用户 2026-11-07 裁决）

- 预览与执行**用同一组旗标**，不只修文案。
- `stampOnly` 只在「工具与项目版本相等」时成立；版本不同一律按方向走，不再特判。
- 面板显示**完整版本串**（`v0.9.1-42-gabc` 照显），同 tag 不同 commit 肉眼可分。
- 守卫**只认已注册项目**。

## Scope

面板三个文件（`plugins/dsh/panel/lib/index.js`、`lib/client.js`、`test/source.test.mjs`），
外加 #87 因上游撤回 init 版本戳而失效的两条测试。

## Out of Scope

- CLI 侧不改（`devBuild` 不推进版本戳是 CLI 的既定语义，面板适配即可）。
- 不引入新依赖、不抽公共层。
