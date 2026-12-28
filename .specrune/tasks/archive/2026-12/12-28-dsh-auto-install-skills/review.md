# Review ledger

## Findings

（无）

## Rounds

### Round 1 — 2026-12-28

Diff: working tree vs HEAD（`plugins/dsh/plugin.js`、`plugins/dsh/test/auto-install-skills.test.mjs`、`plugins/dsh/test/package.test.mjs`、`plugins/dsh/test/bridge-timeout-count.test.mjs`、`plugins/dsh/test/volatile-context.test.mjs`、`plugins/dsh/README.md`、`README.md`、`.specrune/spec/skills-commands.md`）
Reviewer: inline fresh check（本会话无子代理派发工具；`inline: weaker freshness`）
Candidate: green
Verdict: green
New: none
Verified: none

核对结果：

- 验收标准 1：`installSharedSkills` 默认参数为 `skills install --adapter dsh --scope global --json --skills-dir <DSH_HOME>/skills`；`apply` 调用后把 CLI warnings 与安装计数写入日志。单测断言参数与选项，接线测试用假 CLI 断言实际调用。
- 验收标准 2：spawn 抛错 / `res.error` / 非零退出 / 非 JSON 输出四条路径都返回 `ok=false` 并告警、不抛异常；接线测试断言 `apply` 在失败时只记 logger.warn 且正常完成其他注册，`autoInstallSkills: false` 时不调用 CLI。
- 验收标准 3：`node --test`（`plugins/dsh`）59 tests，54 pass，5 skip，0 fail；`node --test npm/stage.test.mjs npm/publish.test.mjs` 31 tests，30 pass，1 skip，0 fail；`specrune specs --check` 通过。
- 验收标准 4：README 与 spec 均说明 CLI 随依赖安装、激活自动安装共享技能、失败降级与 `autoInstallSkills: false` 开关；根 README 同步修正 DSH 斜杠命令矛盾文案。
- 规范/上下文核对：`.specrune/spec/skills-commands.md` 的自动安装条款与实现一致，`--skills-dir` 由安装器传入符合既有约定。
- 范围核对：未改 Go CLI、技能语义、npm 发布与市场条目；测试文件未进入 `files` 白名单。
