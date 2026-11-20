# Review ledger

## Findings

### F1 · nit · npm/cli/lib/installer-core.mjs:323
Evidence: `const sep = platform === "win32" ? ";" : delimiter;` 位于 `if (platform !== "win32") return command;` 之后，`delimiter` 分支不可达。`delimiter` 仍被 `findCommandOnPath` 使用，import 不能删；硬编码 `";"` 还保证了在 POSIX 上注入 `platform:"win32"` 的测试仍按 Windows 语义切分 PATH。
- R1 deferred: 无行为影响的一行死分支，不为它再开修复轮；留待下次触碰该函数时收敛。

### F2 · nit · npm/cli/lib/installer-core.mjs:400
Evidence: `resolveGlobalCli` 头注释把第③档写成只有 `<npm root -g>/specrune-<os>-<arch>/bin/specrune[.exe]`，没有反映本次新增的嵌套布局；嵌套只写在 line 430 的内联注释与 spec 里。只读头注释的人会以为 `npm i -g` 的默认布局不被支持。
- R1 deferred: 纯注释漂移，行为正确且 spec 已更新；不阻塞。

## Rounds

### Round 1 — 2026-11-21
Diff: working tree vs HEAD（`npm/cli/lib/installer-core.mjs`、`npm/cli/test/global-cli.test.mjs`、`.specrune/spec/backend/npm-distribution.md`、`.specrune/.version`；任务目录未跟踪）
Reviewer: specrune-check
Candidate: green
New: F1, F2
Verified: none

Notes:
- 需求核对：① win32 上 `windowsCmdTarget` 只解析裸 `.cmd/.bat`，绝对路径/带分隔符原样返回，PATH 解析不到时原样返回；② 三处 cmd 拼装点（`spawnCapture`、`runInitCli`、`runSkillsCli`）都已接入；③ `platformBinaryUnderRoot` 以 `<root>/specrune/package.json` 为锚做 `require.resolve`，提升布局先查、嵌套兜底，两者都报 `source: "npm-root"`；④ 两条回归测试、无新依赖。prd 的三条验收与实测一致。
- 变异验证（临时改坏后已按字节还原，`Get-FileHash` 前后一致）：把 `spawnCapture` 里的 `windowsCmdTarget(...)` 换回 `command` → 新用例红（fail 1）；把 `platformBinaryUnderRoot` 直接 `return ""` → 嵌套用例红（fail 1）。两条测试确实锁住回归，不是只跑过。
- 测试：`node --test npm/cli/test/global-cli.test.mjs npm/cli/test/installer-core.test.mjs` → 68/68 pass；`task npm:test` → 101 pass / 1 skip / 0 fail；`git diff --check` 无告警。
- 实机布局核对：`npm root -g` = `C:\Users\jiasui\scoop\persist\nodejs\bin\node_modules`，`specrune-windows-x64` 的提升布局不存在、嵌套布局 `...\specrune\node_modules\specrune-windows-x64\bin\specrune.exe` 存在，与 prd 的 Confirmed Facts 一致（未重跑会联网下载的 `npm i -g` e2e）。
- 真实 cmd 探针：临时目录里放 `%~dp0` 探针 `.cmd`，`cmd /d /s /c "\"fakecli\" ..."` 的 `%~dp0` 退化为 cwd，绝对路径与不加引号的裸名都保持脚本目录——与 prd 根因描述一致，修复方向正确。
- 边界：非 win32 在 `windowsCmdTarget` 首行早退，行为不变；PATH 找不到命令时原样返回（原有用例 `cleanEnv` 空 PATH 仍断言字面 `"npm.cmd"`，正好覆盖该退化口）；未知 platform/arch 在 `if (root && pkg)` 处跳过，原有诱饵路径用例仍绿；`platformBinaryUnderRoot` 的 `createRequire`/`resolve` 失败被 try/catch 吞掉，"全空返回 null" 用例会覆盖该路径。
- `runSkillsCli` 的 `!bundledBinary` 分支里，`windowsCmdTarget` 对无扩展名的 `"specrune"` 是空操作；但该分支只在 PATH 没有 specrune 时可达（`resolveGlobalCli` 会先把 PATH 上的 `specrune.cmd` 解析成绝对路径返回），此时 cmd 本来也找不到命令，不会产生新的 `%~dp0` 退化，未单开 finding。`runInitCli`/`runSkillsCli` 走模块级 `spawnSync`，现有测试经 `spawnSkills` 注入，未覆盖这两个站点的 cmd 拼装；因同样不可达，记录为观察项。
- spec 对照：`npm-distribution.md` 新增的两种布局与 `.cmd` 解析约定与实现一致；`platform-registry.md` 的安装期解析顺序仍准确（布局细节归 npm 分发文档）；`testing-guidelines.md` 的「把被测处改坏必须在断言上红」已用上面的变异验证满足。未发现需要补进 spec 的遗漏。
- `.specrune/.version` 由 hook 自动升级（v0.10.1→v0.11.0），与本任务无关，本轮未改动；提交时是否纳入由主会话单独决定。
