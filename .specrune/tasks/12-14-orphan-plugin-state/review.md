# Review ledger

## Findings

### F1 · minor · core/internal/cli/plugin_packages.go:70
Evidence: `files[].path` 来自项目目录（不可信）。反斜杠写成的越界路径（`..\escape.txt`）经 `path.Clean` 不归一，`filepath.Join` 后仍能指向宿主根之外的真实文件，被当成「安装还在」的证据——孤儿判定失效，并把不可信路径当项目内路径用。
- R1 open: 实现只做了 `path.Clean`。
- Fix1 fixed: 先把 `\` 归一成 `/` 再 Clean，越界与绝对路径一律不作证据。
  Proof: mutation — 去掉 `strings.ReplaceAll(..., "\\", "/")`，`TestPluginInstalledInProjectBoundaries` 在「越界或绝对路径不能当安装证据」上红；恢复后绿。
- R2 verified: 当前 diff 里归一仍在，测试与 mutation 记录一致。

### F2 · minor · plugins/pi/src/extension.ts:91 · plugins/opencode/src/plugin.ts:57
Evidence: 易变段只渲染 `skipped[].command` 里匹配 `AUTO_UPDATE_COMMAND` 的行，而该正则只放行 `install`。孤儿状态的等价命令是 `uninstall`，会被过滤——用户在宿主里看不到清理方式，只能翻 `.specrune/.state/auto-update.log`（req:upgrade-contract#auto-update-visibility）。
- R1 open: 两处正则同形，都只认 install。
- Fix1 fixed: 两处正则改为 `(?:install|uninstall)`，注释与 `.pi` / `.opencode` 安装副本同步（`TestAgentInstallCopiesMatchPluginSources` 锁住副本一致）。
  Proof: mutation — 把正则改回只 install，新增的「AUTO_UPDATE_COMMAND 放行孤儿清理命令的 uninstall 形状」在两个插件包里都红；恢复后绿。
- R2 verified: 当前 diff 两处一致，测试通过。

### F3 · nit · .specrune/tasks/12-14-orphan-plugin-state/task.json
Evidence: 任务描述写「登记的文件全不在项目里时视为孤儿」，实现先看宿主根目录（目录不在也判孤儿）。现场（整目录被删）由后者覆盖，属加强。
- R1 deferred: spec 的触发判据按实现写明（目录 + 登记文件），任务描述保持建任务时的原文。

### F4 · minor · core/internal/cli/plugin_packages.go:31
Evidence: `pluginHostRoots` 与插件真实落点（各 installer 的 `resolveTargets`）只靠 `TestPluginHostRootsCoverEveryProjectCapableAdapter` 锁「key 集合 + 相对路径」，没校验目录名与 install.mjs 一致。
- R1 deferred: Go 侧读 JS 源码的闸门脆；目录名由 adapter 名推导，漏配时集合断言先红。要更强就在 JS 测试里加断言。

### F5 · nit · core/internal/cli/npm.go:190
Evidence: `specrune upgrade --check` 也打印孤儿的 uninstall 提示，而 --check 的语义是「不装任何东西」。
- R1 deferred: 提示不是动作，spec 已写明 --check 报告孤儿记录。

## Rounds

### Round 1 — 2026-12-14
Diff: working tree vs HEAD
Reviewer: inline（实现者自审，同轮修了 F1/F2）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5
Verified: none
Notes: 本轮改了代码，按规则不能绿。

### Round 2 — 2026-12-14
Diff: working tree vs HEAD（F1/F2 修复后）
Reviewer: inline（重新从台账读起，重读 diff、spec 与相关测试）
Candidate: green
Verdict: green
New: none
Verified: F1, F2
Notes: inline: weaker freshness。门禁：`task lint` 0 issues；`task test` 全绿（含 spec check gate）；`task npm:test` 通过；pi/opencode 插件测试通过。`task pr` 的 `plugins:test` 在 dsh panel 两例上红，属本机既有环境问题（master stash 后同样红），与本任务无关。
