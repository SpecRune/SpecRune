# 合并五个宿主插件包

## Goal

把 specrune-opencode / specrune-pi / specrune-claude / specrune-codex / specrune-dsh-host 五个 npm 包合并为一个 specrune-hosts，通过子路径入口区分适配器，npm 发布包从 12 个降到 8 个；同步修改宿主加载路径、stage/publish、安装器 import 与 CI 测试。

## Confirmed Facts

（2026-11-25 规划调研，均已核对原文）

- 规范把「5 个插件包、共十二个包」写成既定事实：`.specrune/spec/backend/npm-distribution.md:13-17`、`:25`（「stage 不新增包、不改包数量与发布顺序」）、`:117`、`:126-127`（`.specrune-npm-stage` 记录 packages 清单，publish 只认它）、`:139`（发布顺序）。合并属于有意改规范。反模式 `:215-227` 七条都不涉及包的数量，合并不踩红线。
- `.specrune/spec/backend/package-symmetry.md` 讲的是 SpecRune 自己的 `--package` 主题包，与 npm 插件包无关，对本任务没有约束。
- 五个包名或命令名在 62 个文件里出现 495 次（不含 `.specrune/tasks`）。测试占大头：`plugins/pi/test/install.test.mjs` 57、`plugins/claude/test/install.test.mjs` 53、`plugins/codex/test/install.test.mjs` 51、`plugins/dsh/test/install.test.mjs` 26、`npm/stage.test.mjs` 20、`npm/publish.test.mjs` 16、`core/internal/cli/help_contract_test.go` 9。规范里也有：`.specrune/spec/backend/npm-distribution.md` 6、`.specrune/spec/subagents.md` 3、`.specrune/spec/codex-host.md` 3、`.specrune/spec/backend/dsh-panel-state.md` 2。其中混着命令名 `specrune-<adapter>`，命令名合并后可以不变，真实改动面要逐项区分（未做）。
- `specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex` 四个包只有 `bin`，没有 `main` 与 `exports`（`plugins/opencode/package.json:2-16` 等四份同构）。`plugins/` 下的 `*.mjs` / `*.js` / `*.cjs` 源码里，没有任何按包名 `import` / `require` 这五个包的地方。
- `specrune-dsh-host` 是唯一带 `main`（`plugin.js`）和 `dsh.bundle.patch` 的包（`plugins/dsh/package.json:2-27`），面板是它嵌套的子包 `specrune-panel`（`plugins/dsh/panel/package.json:2-16`）。
- DSH 的包名在整条加载链上都是标识：安装器把插件装进中立目录 `~/.dsh/specrune/`、登记为 profile 的组合包（`dsh.profile.bundles`）、用 pnpm link 接入 profile 的 `node_modules`（`plugins/dsh/src/install.mjs:1-15`、`:264-268`、`:389-470`、`:514-570`）；面板按裸包名挂载、pnpm link 指向 `panel/`（`:76-77`）；`plugins/dsh/cordis.patch.yml:1-11` 按包名挂载 `name: "specrune-dsh-host"`，其注释写明「间接包含在真实桌面宿主里静默失效」这类问题只在真实宿主上暴露；`.specrune/spec/backend/dsh-panel-state.md:132` 把 `$(npm root -g)/specrune-dsh-host/panel/lib/` 记为安装输入源。本地测试用假 pnpm（`SPECRUNE_FAKE_PNPM_LOG`），不跑真实 DSH。
- 已发布的 npm 包名拿不掉：停止发布后，旧名字仍停在最后一个版本可被安装。要让数量真的从 12 降到 8，就得停发旧包；带弃用窗口的做法是旧包先发几版「已迁移」的空壳。
- 父任务验收标准第三条要求「旧路径（`npm i -g <插件>` + `<插件> install`）继续可用，不出现破坏性变更」（`.specrune/tasks/11-25-simplify-install/prd.md`），与 R3 的「12 降到 8」有张力。
- 任务一（`11-25-plugin-default-install`）落地后，单宿主安装已经是 `npm i -g <插件包> && <安装器>`，四个宿主的包名与命令名相同。合并后要么写成 `npm i -g specrune-hosts && specrune-hosts <宿主>`（多一个要记对的宿主参数），要么保留五个命令（要记包名和命令名两个名字）。四个宿主上合并不比现在更短；剩下的实际差别只有 DSH 的包名（`specrune-dsh-host`）与命令名（`specrune-dsh`）不一致。

## Requirements

- TBD（等「合并的形态」定了再写）

## Acceptance Criteria

- [ ] TBD

## Out of Scope

- TBD

## Open Questions

- **阻塞，待用户决定：合并的形态。** 已向用户提问，四个选项：
  - A 关闭本任务，不合并（调研后的推荐）。
  - B 只合并四个简单宿主，`specrune-dsh-host` 保持独立（12 降到 9）。
  - C 五个全合并（12 降到 8）。
  - D 不合并，另发一个入口包 `specrune-hosts`（依赖现有五个包，一个命令带宿主参数；包数 12 变 13）。
- 与任务四 `11-25-embed-adapters-eval` 重叠：适配器嵌入可行的话，插件包的问题就不存在了。另外 `.specrune/spec/backend/platform-registry.md:3-5`、`:18-19`、`:76-78` 写明平台安装层已从 CLI 移除、不得恢复，任务四的前提很可能与它冲突（未深入查）。
- 拆解判定（建子任务还是写不拆理由）等形态定了再做。
- 形态定为 B / C / D 之后才需要研究，现在不派发：包名与命令名的逐项区分；已安装用户的旧包处置与迁移；`core/internal/cli/autoupdate.go` 的 `findAutoUpdateInstaller` 以及 `specrune update` / `uninstall` / `doctor` 对包名、命令名的依赖；入口包在各包管理器全局安装下的解析路径。
