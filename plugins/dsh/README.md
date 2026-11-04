# specrune-dsh-host

SpecRune 的 DSH 宿主桥与任务面板安装器。安装器负责：

- 机器级中立目录 `<DSH_HOME>/specrune/`（默认 `~/.dsh/specrune/`）：宿主桥、定位链、面板跟随、locale、agents 与面板；
- profile 受管块 `<DSH_HOME>/profiles/<DSH_PROFILE 或 desktop>/cordis.patch.yml`；
- 依赖里的平台二进制复制到 `<中立目录>/bin/specrune[.exe]`，`locate.js` 与面板优先命中它；
- pnpm 把 `specrune-dsh-host` 与 `specrune-panel` 链进 profile 的 `node_modules`。

## 安装

```bash
npm i -g specrune-dsh-host
specrune-dsh install
```

`npx specrune-dsh-host install` 只适合一次性试装：npx 的临时目录会被清理，依赖里的 CLI 不会持久化。

`DSH_HOME` / `DSH_PROFILE` 可覆盖落位；`--home` / `--profile` / `--dry-run` / `--force` 见 `specrune-dsh install --help`。

## 卸载

```bash
specrune-dsh uninstall
```

擦除 profile 受管块并删除中立目录。旧版 CLI 装的 profile 块/中立目录按 `cordis.patch.yml` 里的
`specrune managed` 标记行手工删除；CLI 已不再提供平台 legacy 检测。

## 面板

面板是 `specrune-panel` 子包，随本包的 `panel/` 目录落盘，并由 profile 块挂载；不单独安装。
