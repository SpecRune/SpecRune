# DSH 面板 --migrate 兼容旗标注释清理

## Goal

面板 update / update-check 调用里的 `--migrate` 保留为旧版 CLI 兼容旗标；清掉把它当成新版硬闸门前提的过时注释与测试理由，明确新版 `update` 默认执行迁移。

## Confirmed Facts

- 本分支的 CLI 已让 `update` 默认执行迁移；`--migrate` 不在 `boolFlags` 名单，按未知长选项落成 no-op。
- 面板的 CLI 定位链可落到 `$DSH_HOME/specrune/bin` 或 PATH 上的旧代 CLI（`lib/index.js` 的 `specruneExe` 注释已说明 PATH 跨代风险）；旧 CLI 执行破坏性 update 时缺 `--migrate` 会 exit 1（硬闸门）。
- 因此 `--migrate` 是兼容旧 CLI 的必要旗标，不是新 CLI 的前提；保留它不影响新 CLI 行为。
- 现有注释 / 测试仍把 `--migrate` 说成 `hasPendingMigrations` 的必要条件、lifecycle 硬闸门前提（`plugins/dsh/panel/lib/index.js:781-787,866-888`、`lib/client.js:88-89`、`test/source.test.mjs:148-159`）。

## Requirements

- 不改面板的调用参数（`--migrate` 保留），不改行为。
- 更新注释：说明新版默认执行迁移、旧版需要旗标、面板保留它是为了兼容旧 CLI。
- 更新测试名 / 注释，保留参数断言；说明断言锁的是兼容旗标与预览 / 执行同构。

## Acceptance Criteria

- [x] `plugins/dsh/panel` 内不再有「不带 --migrate 时 hasPendingMigrations 恒 false / 新版缺 --migrate 退出 1」这类过时断言；注释明确区分新旧 CLI。
- [x] `node --test test/source.test.mjs` 通过，`--migrate` 参数断言仍在。

## Out of Scope

- 不删除 `--migrate`（会破坏旧代 CLI）。
- 不改面板路由、参数、UI 行为。
- 不处理 52mzd 的 panel review follow-up 任务。

## Open Questions

- 无。
