# Review ledger

## Findings

### F1 · blocker · .github/actions/setup/action.yml:25-29
Evidence: 旧 `release.yml` 的 `setup-node` 带 `registry-url: https://registry.npmjs.org`，setup-node 据此写出
`//registry.npmjs.org/:_authToken=${NODE_AUTH_TOKEN}` 的 `.npmrc` 并设置 `NPM_CONFIG_USERCONFIG`。这是
`NODE_AUTH_TOKEN` 进入 npm 认证的**唯一**通道：仓库里没有任何 `.npmrc`（全仓搜索无命中），
`npm/publish.mjs` 也不写 npmrc，它只是 `spawnSync(node, npmCli, args)`。抽成复合 action 时这一行被丢掉，
`release.yml` 的「发布到 npm」步骤会以 `ENEEDAUTH`（`need auth This command requires you to be logged in`）失败，
gate 与 GitHub Release 却是绿的——发布流水线的最后一公里被这段重构打断了。
- Fix1 fixed: 在复合 action 的 `setup-node` 加回 `registry-url: https://registry.npmjs.org`，并用注释写清「这是 npm 发布唯一的鉴权来源」；`ci.yml` 不发布，多出这份 `.npmrc` 无副作用。（needs a fresh round）
- R2 verified: `rg -n "registry-url" .github` 只命中 `.github/actions/setup/action.yml:28,32` 两行（注释 + 值），别处零命中；
  `ci.yml` 里没有 `setup-node`，只有 `./.github/actions/setup`，无重复。pyyaml 解析确认
  `setup-node.with = {node-version: 24, registry-url: 'https://registry.npmjs.org', package-manager-cache: False}`。

### F2 · blocker · plugins/pi/test/install.test.mjs:48 · plugins/claude/test/install.test.mjs:92 · plugins/codex/test/install.test.mjs:90 · plugins/dsh/test/install.test.mjs:148
Evidence: `npm/cli/lib/installer-core.mjs:843` `const command = bundledBinary || "specrune";`——测试用隔离副本跑安装器，
副本里只有 `installer-core.mjs`、没有平台包，`bundledBinary` 恒为空，于是 skills 子命令回退到 PATH 上的 `specrune`。
本机 PATH 含仓库 `bin/specrune.exe`，用例全绿；干净的 CI runner 上没有 specrune。实测（把 PATH 中含
specrune.exe/.cmd 的目录全部剔除后重跑）：pi 23 pass / 17 fail、dsh 20 / 20、claude 25 / 15、codex 28 / 16，
失败信息是 `未找到本机平台的 specrune 二进制（缺少 specrune 依赖）…运行时回退 PATH 上的 specrune` 与
`技能安装失败（退出码 1）: "specrune" 不是内部或外部命令`；放一个假 `specrune.cmd` 到 PATH 后四者分别
40/40、40/40、40/40、44/44。`ci.yml` 跑 `task pr` → `plugins:test`，所以门禁第一天就是红的，
只在 opencode（5a1ec07）上做的修复不足以兑现任务验收项「task pr 全绿」。
- Fix1 fixed: 四个文件照 opencode 的写法加 `DEFAULT_CLI_DIR`（模块级 `fakeSkillsCli` 产物目录）+ `pathKey()` +
  `withDefaultPath()`；`run()` / `installFrom()` 默认注入，`opts.env` 里显式给了 PATH 时不覆盖。
  dsh 的 PATH 由 `opts.pathEnv` 单独传入，改为 `setup()` 返回 `withDefaultPath(binDir + delimiter + PATH)`
  且 `run()` 在 `opts.pathEnv === undefined` 时注入。（needs a fresh round）
- 复测（剔除 specrune 的干净 PATH）：pi 40/0、claude 40/0、codex 44/0、dsh 40/0、opencode 33/0；
  `task plugins:test` 退出 0（六组 35/42/49/55/42/47 全 pass）。
- R2 verified: 四个文件已独立提交为 `a66e0d9`（`git diff a66e0d9 --stat -- plugins` 为空，工作区与提交一致）。
  干净 PATH 复跑：pi 40/0、dsh 40/0、claude 40/0、codex 44/0、opencode 33/0；`task plugins:test` 退出 0
  （六组 35/42/49/55/42/47 全 pass）。显式 PATH 的用例（`plugins/dsh/test/install.test.mjs:795` 的
  `env.PATH`）仍走 `pathKey(opts.env)` 命中分支，`withDefaultPath` 不覆盖它，行为与改前一致。

### F3 · major · .github/workflows/release.yml:3-5
Evidence: 文件头仍写着「这是仓库唯一的 GitHub Actions 工作流：PR 与 master 直推不再触发自动检查
（2026-11 GitHub Actions 额度耗尽，ci.yml 已删除）」。本任务恢复的正是 `ci.yml`，注释与同目录的实现直接矛盾，
下一个读文件的人会据此以为什么都没恢复。
- Fix1 fixed: 改成「仓库有两条工作流：ci.yml 是 PR/直推 master 门禁，本文件是 tag 发布流水线，两者共用
  `task pr` 与 `.github/actions/setup`」。（needs a fresh round）
- R2 verified: `.github/workflows/release.yml:1-13` 现行注释为「仓库有两条工作流：`.github/workflows/ci.yml`
  是 PR（含直推 master）门禁，本文件是 tag 发布流水线。两者共用同一条门禁命令 `task pr`…」；
  `rg "唯一的 GitHub Actions 工作流|ci.yml 已删除"` 零命中。

### F4 · major · .specrune/spec/backend/npm-distribution.md:121-132
Evidence: #ci-coverage 段写「GitHub Actions 只保留发布流水线：PR 与 master 直推不再触发自动检查」，
并称 npm 单测只在 `release.yml` 里跑、「原 `npm-smoke` 三平台安装冒烟随 PR 门禁工作流一并移除」。
该文件不在 implement.jsonl / check.jsonl 里，被同步遗漏，与新 `ci.yml` 相反。spec 是下游会话的事实来源，
残留这类句子会直接把后来者引到错误结论。
- Fix1 fixed: 改写为两条流水线共用 `task pr` 的 npm:test，`npm-smoke` 表述改为「不再恢复」而非「随 PR 门禁移除」。
  改后 `TestSpecCheckGate` 仍绿。（needs a fresh round）
- R2 verified: `.specrune/spec/backend/npm-distribution.md:119-133` 现文为「npm 相关测试跑在两条流水线上，
  命令都来自 `task pr`：`.github/workflows/ci.yml`（PR 与直推 `master`）与 `.github/workflows/release.yml`
  （推 `v*` tag，构建前）」，`npm-smoke` 一行是「不再恢复」。`TestSpecCheckGate` 退出 0（0.519s）。

### F5 · minor · .specrune/spec/guides/quality-guidelines.md:270
Evidence: 「**发布流水线的「静态检查」step 只跑 `task lint`**，`gofmt` / `go vet` 不在其中」——
`release.yml` 的「静态检查」step 已不存在，现在跑的是 `task pr`（静态检查仍只有 `task lint`）。
句子结构暗示流水线里有一个独立的静态检查 step，读者照它去找会扑空。
- Fix1 fixed: 改为「**CI 门禁跑的是 `task pr`，其中静态检查只有 `task lint`**」。（needs a fresh round）
- R2 verified: `.specrune/spec/guides/quality-guidelines.md:270` 现文为「**CI 门禁跑的是 `task pr`，其中静态检查只有
  `task lint`**」，不再暗示发布流水线里存在独立的「静态检查」step。

### F6 · minor · README.md:274
Evidence: 本地发布示例里 `task release:check # 门禁：Go / npm / 插件测试 + lint` 是旧的成员表与旧顺序，
现实现是 `lint → test → npm:test → plugins:test → build`（多一步构建、lint 在最前）。
- Fix1 fixed: 注释改成 `= task pr：lint → Go 全量 → npm 单测 → 插件测试 → 构建`。（needs a fresh round）
- R2 verified: `README.md:274` 现文为 `task release:check  # = task pr：lint → Go 全量 → npm 单测 → 插件测试 → 构建`，
  成员与顺序和 `Taskfile.yml` 的 `pr` 任务（`lint` → `test` → `npm:test` → `plugins:test` → `build`）逐项一致。

### F7 · minor · Taskfile.yml:70-73
Evidence: `plugins:test` 列出的 dsh 文件里没有 `plugins/dsh/test/volatile-context.test.mjs`，
panel 只跑 `package.test.mjs` / `source.test.mjs`，没有 `plugins/dsh/panel/test/hosts.test.mjs`。
两个文件都有内容（`f7a88a3` / `e75747b` 引入），却不在任何 task 里，等于从未被门禁覆盖。
- R1 deferred: 与本次 PR 门禁改动无关的存量缺口；补进去会扩大本任务范围并可能立刻引红。建议单开任务
  「补跑 dsh 遗漏测试并确认绿灯」。

### F8 · minor · .github/workflows/ci.yml:27-32
Evidence: `concurrency.group: ci-${{ github.event.pull_request.number || github.ref }}` 在 push 事件下
`github.event.pull_request` 为空，退化成 `ci-refs/heads/master`，与 PR 的 `ci-<number>` 不撞名——表述正确；
但 `permissions: contents: read` 与 `setup-task` 的 `repo-token: ${{ github.token }}` 只在读公开 release 时用到，
读权限足够。实测（pyyaml 解析）三份 YAML 结构合法，复合 action 的每个 run step 都带 `shell`，
`uses: ./.github/actions/setup` 前有 checkout。
- R1 verified: 无需改动；记录判断依据，避免下一轮重复推演。
- R2 verified: 仍无需改动；本轮再次 pyyaml 解析三份 YAML 均合法，`ci.yml` 仅有 checkout + `./.github/actions/setup`
  + `task pr`，复合 action 里唯一的 run step（安装 golangci-lint）带 `shell: bash`。

## Rounds

### Round 1 — 2026-11-16
Diff: working tree vs HEAD 5a1ec07（+ 未跟踪 .github/actions/、.github/workflows/ci.yml、本任务目录）
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5, F6, F7, F8
Verified: none
Fixed by this round: F1, F2, F3, F4, F5, F6（均需下一轮复核）
Notes:
- 本轮编辑了 YAML、spec、README 与四个插件测试，因此不能是绿候选；F1/F2 的修法需在下一轮对着 diff 复核，
  尤其是 F2 要故意剔除 PATH 上的 specrune 再跑一遍。
- 已验证的部分：`task lint` 0 issues；`go test -run '^TestSpecCheckGate'` ok（含 F4/F5 的 spec 改动）；
  `task npm:test` 63 pass / 0 fail；`task plugins:test` 六组全 pass（干净 PATH）；`task build` 退出 0；
  `cd core && gofmt -l .` 输出为空、`go vet ./...` 退出 0（此前实测）；`task pr` 的 lint/test/npm/plugins/build
  各段分别绿（整条链在本机跑满 15 分钟未结束，逐段验证替代全链单次运行）。
- 单源核查：`rg -n "golangci-lint|task test|plugins:test|npm:test" .github Taskfile.yml` 只剩
  `.github/actions/setup/action.yml:34` 一处版本号与 `Taskfile.yml` 的 `pr` 任务清单；`release.yml` 与 `ci.yml`
  都只有 `task pr`，没有第二份步骤副本。
- 旧表述核查：`rg -n "PR 不再有自动 CI|PR 上没有自动检查|不再触发自动门禁|不再触发自动检查|唯一的 GitHub Actions 工作流"` 在
  README / .specrune/spec / .github 下已无命中（剩余两处「额度耗尽」是本地发布章节的前提说明，与新实现不冲突）。
- 范围纪律：`plugins/opencode/test/install.test.mjs` 的修复已在 5a1ec07 单独提交，没有混进功能提交；
  F2 的四个文件建议同样落成一个独立 `test:` 提交，不要 squash 进门禁恢复那笔。

### Round 2 — 2026-11-16
Diff: working tree vs HEAD a66e0d9（含未提交的 ci.yml / .github/actions/ / Taskfile.yml / release.yml / README /
spec 改动 + 未跟踪的本任务目录）；`plugins/` 与 a66e0d9 完全一致（`git diff a66e0d9 --stat -- plugins` 为空）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3, F4, F5, F6, F8
Closed: F1, F2, F3, F4, F5, F6, F8
Open: F7（minor，存量缺口，已明确建议单开任务，不阻塞本任务）
Fixed by this round: 无代码改动；本轮只写本文件的 R2 记录（review.md 记录不算改动工作区代码）
Notes:
- F1 单源：`rg -n "registry-url" .github` 只剩 `.github/actions/setup/action.yml:28`（注释）与 `:32`（值）；
  `ci.yml` 无 `setup-node`，只有 `- uses: ./.github/actions/setup`，没有第二份。
- F2 抽检两组 + 全量复核（剔除 PATH 上含 specrune.exe/.cmd 的目录，模拟干净 runner）：
  pi 40 pass / 0 fail、dsh 40 / 0、claude 40 / 0、codex 44 / 0、opencode 33 / 0。
- 隐藏耦合：五个插件测试对仓库路径的引用只在注释里提到 `bin/specrune[.exe]`，实际用 `writePlatformBin` /
  `fakeBinary` 自造假产物，不依赖 `task build` 的输出；`DEFAULT_CLI_DIR` 在模块加载时由（函数声明提升的）
  `fakeSkillsCli` 生成到独立的 `specrune-<x>-path-` 临时目录，与 `copyPackage` 的临时目录无交集，无冲突。
- 显式 PATH 语义：四个文件里只有 `plugins/dsh/test/install.test.mjs:795` 传了 `PATH`（
  `setupBin(root) + delimiter + (process.env.PATH || "")`），它命中 `pathKey(opts.env)` 分支，
  `withDefaultPath` 不覆盖，行为与改前一致。
- 回归核查：`go test ./...` 在 `core/` 下退出 0（439s，替代 R1 的超时）；`go test -run '^TestSpecCheckGate'`
  退出 0（0.519s）；spec 闸门绿。
- 单源核查：`rg -n "golangci-lint|task test|plugins:test|npm:test|task lint" .github Taskfile.yml` —— 版本号只在
  `.github/actions/setup/action.yml:39`（`GOLANGCI_LINT_VERSION: v2.14.0`）+ `:44` 的 URL 里出现；`ci.yml` 与
  `release.yml` 都只有 `task pr`，没有步骤清单副本。
- 反向表述核查：`rg -n "PR 不再有自动 CI|PR 上没有自动检查|不再触发自动门禁|不再触发自动检查|唯一的 GitHub Actions 工作流|ci.yml 已删除|PR 与 master 直推不再触发" README.md .specrune/spec .github`
  → 零命中（exit 1）。
- 分段实测（干净 PATH）：`task lint` 退出 0「0 issues」；`task npm:test` 63 pass / 0 fail；`task plugins:test`
  退出 0（六组 35 / 42 / 49 / 55 / 42 / 47 全 pass）；`task build` 退出 0
  （`-ldflags "-w -s -X main.version=v0.10.0-4-ga66e0d9"`）。
- 范围纪律：F2 已按建议落成独立的 `a66e0d9`，与门禁功能改动（仍未提交）分离；opencode 那笔是更早的 5a1ec07。
  本任务的功能改动建议单独成 commit，不要与测试修复 squash 到一起。
