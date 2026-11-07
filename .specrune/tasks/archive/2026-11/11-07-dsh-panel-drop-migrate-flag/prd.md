# DSH 面板移除 --migrate 兼容旗标

## Goal

彻底放弃旧代 CLI 兼容：面板的 update-check / update 调用不再传 `--migrate`，依赖新版 CLI「update 默认执行迁移」；同步回显命令、注释与 source 测试断言。

## Confirmed Facts

- 新版 CLI `update` 默认执行迁移；`--migrate` 不在 `boolFlags` 名单，按未知长选项落成 no-op。
- 面板的 CLI 定位链可能落到旧代 CLI；旧版缺 `--migrate` 在破坏性升级时会 exit 1。本次明确放弃该兼容面。
- 需要改动的调用点：`plugins/dsh/panel/lib/index.js` 的 `DRY_RUN_ARGS` 与执行 args、`lib/client.js:3153` 的回显、`test/source.test.mjs` 的两条断言与理由。

## Requirements

- 两处调用参数去掉 `--migrate`，其余旗标（`-y` / `-n` / `--allow-downgrade` / `--dry-run`）不变。
- 注释改为「迁移默认执行」，不再保留兼容旧 CLI 的说法。
- 测试断言同步；新增负向断言，防止 `--migrate` 被重新引入（`SRC` / `CLIENT` 均不含）。
- 不改 CLI、不改其他平台。

## Acceptance Criteria

- [ ] `plugins/dsh/panel/lib/index.js` 的两个参数数组不再含 `--migrate`，注释不再声称需要兼容旧版。
- [ ] `lib/client.js` 的回显命令与注释同步。
- [ ] `node --test test/*.test.mjs` 通过，且负向断言覆盖 `--migrate`。
- [ ] 面板内除测试负向断言外无 `--migrate` 残留。

## Out of Scope

- CLI 侧不改；其他平台安装器/文档不动。
- 不检测 CLI 版本、不做运行时降级提示（放弃兼容即接受旧代 CLI 报错）。

## Open Questions

- 无。
