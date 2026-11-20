# 全局 CLI 定位与缺失时自动安装

## Goal

`installer-core.mjs` 提供 `resolveGlobalCli()` 与 `ensureGlobalCli()`：找到机器上唯一那份
`specrune` CLI；找不到或版本落后时**直接装**（不询问），装不了就给可复制的命令并失败。

## Confirmed Facts

- 现有 `locateBundledBinary()` 四档都指向"插件依赖里的平台包"，本次新增与之并列的
  "机器上的全局 CLI"解析；**改接线在下一个切片**（见 Req 7）。
- `findCommandOnPath()` 已按 PATHEXT 展开、跳过目录，可直接复用（本次顺手让它接受注入的
  `exists`/`stat`，四个档位才能纯内存模拟）。
- 平台包名表 `NPM_PLATFORM_PACKAGES` 是 `npm/cli/lib/launcher.js` `TARGETS` 的镜像。
  把它换成一个函数，同源关系交给 `npm/stage.test.mjs` 对账（理由见 Req 2）。
- Windows 上 npm 是 `.cmd`，`spawnCapture()` 与既有的 `runInitCli()` 已有 `cmd /d /s /c` 包装先例。
（行号不承诺：本文件引用的行号会随改动漂移，按函数名 grep。）
- 自动升级是 detached spawn，stdout/stderr 写日志文件（`core/internal/cli/autoupdate.go:669-695`），
  命令为 `<安装器> install --scope project --dir <repo>` —— **必然非 TTY**。所以"CLI 过旧"
  在非 TTY 下不得失败，否则 hook 链会把项目安装搞挂。
- 版本占位符语义在 Go：`core/internal/specrune/manifestprune.go:509-517`
  `IsPlaceholderVersion`（空串 / `unknown` / `-dev` 后缀）。

## Requirements

1. `resolveGlobalCli(options)` 返回 `{ path, viaCmd, source }` 或 `null`；顺序
   `SPECRUNE_BIN` → `findCommandOnPath("specrune")` → `npm root -g` 给的
   `<root>/specrune-<os>-<arch>/bin/specrune[.exe]` → `<DSH_HOME>/specrune/bin/…`。
   `npm root -g` 用 `spawnSync` + 5s 超时，失败静默跳过。`source` 取值
   `env` / `path` / `npm-root` / `legacy`。
   （`npm prefix -g` 换成 `npm root -g` 的理由见 design.md:40-44：前者直接给全局
   `node_modules` 绝对路径，不必再拼、也不会踩 prefix 的 local/global/builtin 语义。）
2. 平台包名删掉 `NPM_PLATFORM_PACKAGES` 镜像，改为按 `TARGETS` 的命名规则现算
   （`platformPackageName(platform, arch)`，`win32` → `windows`）。**不 import
   `launcher.js`**：它是 CommonJS，而 `installer-core.mjs` 会被复制进插件包，插件包
   不该带启动器。同源由 `npm/stage.test.mjs` 的「平台映射不漂移」用例逐项对账
   `TARGETS` 兜住——漂移在测试期失败，而不是运行时探不到。
3. `ensureGlobalCli(adapterVersion, ctx)` 按 design.md 的矩阵实现四象限（"交互"的判据是
   `ctx.stdout.isTTY` 且**没有** `env.CI`——带伪终端的 CI 也算非交互；dry-run 另算）：
   找到且 ≥ 版本 → 用；找到但 < 版本 → TTY 下 `npm i -g specrune@<version>` 并重探，
   非 TTY / dry-run 下警告继续；找不到 → TTY 下同上，非 TTY / dry-run 下非 0 退出并打印
   `npm i -g specrune@<version>`。
4. 版本比较：`compareVersions()` + `isPlaceholderVersion()` 的 JS 等价实现，语义与 Go 一致
   （含 `-dev`、`unknown`、空串视为占位符 → 不比较、不补装）。
5. `EACCES` / `EPERM` 不重试，直接失败并提示用有权限的终端重跑。
5a. 重探之后**必须验版本**再宣布成功：装完仍解析到旧二进制（PATH / `SPECRUNE_BIN` 没变）时
   只能告警，不能打"已安装"。`SPECRUNE_BIN` 指向不存在的路径时告警并继续找下一档。
5b. 拼 npm spec 前校验版本形态（`x.y.z` 及带后缀），畸形串在 npm 之前就抛错。
6. 补装前先输出一行 `正在安装共享 CLI <version>（npm i -g …）…`（首次下载几十 MB，
   捕获的 stdio 期间安装器一声不响会被当成挂死）；补装成功后输出
   `已安装共享 CLI <version> → <path>`，通过 `ctx.stdout` 写出，`--dry-run` 下改为
   `[dry-run] 将执行 npm i -g specrune@<version>` **且只做只读探测**
   （`npm root -g` 允许，`npm install` 不允许）。
7. **本切片不接线**：`ctx.locateBinary()` 仍是 `locateBundledBinary()`，`install` 的行为
   一字不变，`resolveGlobalCli` / `ensureGlobalCli` 只作为导出的原语存在。原因：接线会立刻改变
   五个 adapter 的落点（解析到全局 CLI 后 global 安装仍会把它复制进宿主目录），落点不一起改，
   仓库测试就是红的。所以 Req 7 的"`locateBinary` 先探全局、install 用 `ensureSharedCli`、
   uninstall/status 不装包、`overrides.locateBinary` 是接缝、ensure 抛错转 stderr + 退出 1"
   整体**移交下一个切片**（`11-20-npm-cli-host-placement`），与本切片的落点改动同一批提交。

## Acceptance Criteria

- [ ] `npm/cli/test/global-cli.test.mjs` 覆盖 `resolveGlobalCli()` 的四个档位（`SPECRUNE_BIN`
      / PATH / `npm root -g` / legacy），含 Windows `.cmd` 的 `viaCmd` 判定与全空返回 `null`。
- [ ] `ensureGlobalCli()` 的四象限各有用例：够新直接用、过旧 + TTY 装完重探、过旧 + 非 TTY
      告警继续、缺失 + 非 TTY 抛错并给手打命令；`--dry-run` 不执行 npm 且打待执行命令。
- [ ] 占位版本（空串 / `unknown` / `-dev` / `--version` 输出读不出）一律不比较、不补装、不告警。
- [ ] `EACCES` / `EPERM` 只装一次就放弃，报"全局 npm 目录不可写"。
- [ ] `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/`
      全绿（`npm/` 93 个用例，整体 430 tests / 427 pass / 3 skipped）。

端到端的行为验收（干净环境自动装上、旧版本不降级、非 TTY 继续）随接线一起移交
`11-20-npm-cli-host-placement`，在那里的验收清单里验证。

## Out of Scope

- 不改五个 adapter 的落点与 hook 命令（下一个切片）。
- 不接线（Req 7 移交下一个切片），`install` / `uninstall` / `status` 行为本切片零变化。
- 不改宿主运行时（extension.ts / plugin.ts / locate.js）。
- 不改 dsh 运行时 `locate.js` 的 `DSH_HOME` 口径（安装期的缺省 `~/.dsh` 回退在 design 里写明，
  两者统一留到切片 4）。
- 不处理 pnpm / yarn / bun 的全局目录差异。

## Open Questions

（无）
