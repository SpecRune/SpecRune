# Review ledger

任务：`11-09-local-release-taskfile`

审查范围：工作区相对 HEAD 的改动。发布链路的上下文改动（删除 `ci.yml`、把 npm/插件测试并入
`release.yml`、spec 与 README 更新）一并核对；这些不是本任务新增的越界改动。

## Findings

### F1 · major · Taskfile.yml:177
Evidence: `release:npm:publish` 原先只检查 `dist/npm/.specrune-npm-stage` 是否存在（`test -f`），
前置消息却声称「发布版本必须与 stage 使用的 tag 一致」。`node npm/publish.mjs` 只从 stage 清单
取版本（`npm/publish.mjs:174-246`），不接收 TAG。复现：先在 v0.8.0 上 stage，切到 v0.9.0 后执行
`task release:npm:publish TAG=v0.9.0 CONFIRM=yes`，前置全部通过，publish 按 0.8.0 的清单发布；
若 0.8.0 已发布则全部跳过并返回成功，v0.9.0 实际未发布。
- R1 open: 缺少 stage 版本与 TAG 的一致性校验。
- Fix1 fixed: `npm/release-local.mjs` 新增 `verify-stage --tag` 子命令（读
  `dist/npm/.specrune-npm-stage`，把去掉 `v` 的版本与 tag 比对；标记缺失、坏 JSON、版本不一致
  均退出 1），`release:npm:publish` 用该子命令替换 `test -f`。已用现有 0.0.0-test stage（匹配）、
  v0.9.0（不匹配）、缺失标记、坏 JSON 四种情况验证；`release:local` dry-run 仍正常。 (needs a fresh round)
- R2 verified: 当前 diff 的 `release:npm:publish` 第 4 条前置条件是
  `node npm/release-local.mjs verify-stage --tag {{.TAG}}`（Taskfile.yml:177-178）。实测现有
  stage 标记（version `0.0.0-test`）：`--tag v0.0.0-test` 与 `--tag 0.0.0-test` 均 exit 0；
  `--tag v0.9.0` 报版本不一致、缺标记、坏 JSON、缺 `--tag`、`--tag` 无取值均 exit 1 且文案可操作。
  用同结构临时 Taskfile 走 go-task precondition：不匹配 exit 201 并打印「dist/npm 没有与 TAG
  匹配的 stage 产物…」，匹配才放行。F1 关闭。

### F2 · minor · core/internal/specrune/host_runtime_matrix_test.go:35-38
Evidence: DSH 证据清单仍引用已删除的 `internal/specrune/dshplatform/plugin.js` 与
`internal/specrune/dshplatform_install_test.go`（该目录已随 c491347 删除）。该文件在 master 上即
如此，不是本次 diff 引入；`specs --check` 只扫规格与 Go 注释，不校验测试里的字符串，所以门禁不红。
`plugins/dsh/panel/README.md:48` 的同名路径是「原先内嵌」的历史说明，不是悬空引用。
- R1 open: 残留已删除路径。
- R1 deferred: 修正需要重新定义 DSH 证据来源（指向 `plugins/dsh/test/...` 或删除对应行），
  超出本任务 diff；建议单独跟进。
- R2 carried forward: 该测试文件未随本轮修复变动，仍是 master 上原有内容；维持 deferred。

### F3 · minor · npm/release-local.mjs:219
Evidence: Windows 下 `spawnSync("gh", args, { shell: true })` 在 Node 26 触发 `DEP0190`
（args 不转义、只拼接）警告。实测退出码透传正确：伪 `gh.cmd` 返回 7，脚本以 7 退出。警告只是
噪声，不影响发布结果。
- R1 open: 每次 Windows 发布都会打印弃用警告。
- R1 deferred: 改成自拼命令字符串或显式解析 `gh.cmd` 会引入 Windows 引号语义，风险高于收益；
  记录待后续处理。
- R2 carried forward: 新增 `verify-stage` 后 `spawnSync` 行号后移到 npm/release-local.mjs:220，
  DEP0190 行为未变；维持 deferred。

### F4 · nit · npm/release-local.mjs:171-173
Evidence: `github` 的文件存在性检查用绝对 `binDir`，传给 gh 的参数却是相对 `bin/...`，脚本因此
隐含要求 cwd = 仓库根。发布任务没有 `dir:`，默认就在仓库根执行，当前链路不受影响；但
`cd core && node ../npm/release-local.mjs github ...` 会失败。
- R1 open: 相对路径依赖调用目录。
- R1 deferred: 当前 Taskfile 已保证 cwd；改绝对路径会改变 dry-run 输出，留作后续硬化。
- R2 carried forward: 行号后移到 npm/release-local.mjs:172-174，相对路径依赖未变；维持 deferred。

### F5 · minor · npm/release-local.mjs（整文件）
Evidence: 新增脚本没有自动化测试；`task npm:test` 只覆盖 `npm/stage.test.mjs`、
`npm/publish.test.mjs`、`npm/cli/test/installer-core.test.mjs`。本次靠手工用例验证（6 产物、
checksums 格式、tag 匹配、缺失/坏清单、用法、退出码）。
- R1 open: 新逻辑无测试。
- R1 deferred: 任务验收未要求测试，且脚本在导入时直接执行 `main`，补测试需要先导出函数或改成
  spawn 测试；建议后续与 npm 测试一起补，不在本轮扩围。
- R2 carried forward: `task npm:test` 仍只覆盖 3 个既有测试文件；`verify-stage` 各分支由本轮
  手工用例覆盖，仍无自动化测试；维持 deferred。

## Rounds

### Round 1 — 2026-11-09
Diff: working tree vs HEAD（Taskfile.yml、npm/release-local.mjs；release.yml / ci.yml 删除、
spec、README 为同批发布链路上下文）
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4, F5
Verified: none（F1 的修复需要下一轮确认）
Notes:
- 已验证 `task --list`：`release:check` / `release:build` / `release:github` /
  `release:npm:stage` / `release:npm:publish` / `release:local` 六个任务齐全。
- 已验证 `task --force -n release:local TAG=v0.9.0 CONFIRM=yes`，以及带
  `PRERELEASE=1 DRAFT=1 DIST_TAG=next` 的渲染：顺序为 check → build → github → npm:stage →
  npm:publish；github 行出现 `--prerelease --draft`，stage 的 dry-run 与 publish 均为 `--tag next`；
  子任务变量传递（TAG / PRERELEASE / DRAFT / DIST_TAG）确实生效。
- 已验证 `release:build` 在 HEAD 非 tag 时前置失败，且 `bin/` 未被清空（验收 #2）；
  `release:github` / `release:npm:publish` 缺 TAG 时前置失败。
- 已验证 `task npm:test`（46 pass / 1 skip）与 `task plugins:test`（44 pass）；`plugins:test`
  确实包含 `plugins/dsh/test/disable.test.mjs`。
- 已验证 `task lint` 0 issues；`node --check npm/release-local.mjs`、无参用法、
  `git diff --check`、`cd core && go run ./cmd/specrune specs --check` 均通过。
- 已验证 checksums 格式：小写 hex + 两空格 + 文件名 + 末尾 `\n`（与 `sha256sum` 一致）；
  6 产物计数、tag 匹配、LICENSE / checksums 缺失、产物不足、坏 stage 清单均给出可操作错误。
  gh 参数含 6 产物 + LICENSE + checksums + `--verify-tag --generate-notes`；
  伪 `gh.cmd` 退出码 7 被原样透传。
- 已验证 `release:check` 的步骤与 release.yml 一致（`task test` → npm 单测 →
  `task plugins:test` → `task lint`）；旧 ci.yml 的独立 DSH 步骤已随 `dshplatform` 删除，
  DSH 用例由 `plugins:test` 的 `disable.test.mjs` 覆盖。
- 未完成：`task release:check` 在 `go test ./...` 阶段超过 15 分钟未结束（gate test 已通过，
  npm / plugins / lint 单独均通过）；按超时记录，未视作通过。
- 注意：go-task 的 `--dry-run` 不执行前置条件，因此 dry-run 不能作为 CONFIRM 门禁的证据；
  已用同样结构的临时 Taskfile 验证缺 `CONFIRM` → `precondition not met`（exit 201），
  且非 TTY 下 `prompt` 会拒绝执行（exit 205）。
- 注意：`release:local` 的 `PRERELEASE=1` 与 `DIST_TAG=next` 不会自动配对，文档要求同时传；
  本次按 PRD 保留显式参数，记为使用注意而非缺陷。

### Round 2 — 2026-11-09
Diff: working tree vs HEAD（与 Round 1 同一份发布链路改动；本轮重点核对 F1 修复：
Taskfile.yml:177-178 与 npm/release-local.mjs:82-128）
Reviewer: specrune-check
Candidate: green
Verdict: 未记录（由主会话裁决）
New: 无
Verified: F1
Notes:
- `task --list` 六个 release 任务齐全；`task --force -n release:local TAG=v0.9.0 CONFIRM=yes`
  顺序仍为 check（test → npm 测试 → plugins:test → lint）→ clean → release → checksums →
  release:github → npm:stage（stage + publish --dry-run）→ npm:publish；github 行仍为
  `--tag v0.9.0`，未传 `DIST_TAG` 时 stage/publish 仍为 `--tag latest`，变量传递无回归。
- `task npm:test` 46 pass / 1 skip；`task plugins:test` 44 pass；`node --check
  npm/release-local.mjs` exit 0；`cd core && go run ./cmd/specrune specs --check` 通过；
  `git diff --check` 干净。
- `task release:npm:publish TAG=v9.9.9 CONFIRM=yes` 在「TAG 必须指向 HEAD」前置失败（exit 201），
  未进入 verify-stage / publish，说明前置链仍能挡住真实发布；`task npm:stage` 在 HEAD 非 tag 时
  仍按预期拒绝（exit 201）。
- verify-stage 分支用现有 `dist/npm/.specrune-npm-stage`（version 0.0.0-test）实测：匹配
  （带/不带 `v`）exit 0；版本不匹配、标记缺失、坏 JSON、缺 `--tag`、`--tag` 无取值均 exit 1，
  文案指出下一步动作。另用同结构临时 Taskfile 走 go-task precondition：不匹配 exit 201 并打印
  「dist/npm 没有与 TAG 匹配的 stage 产物…」，匹配则放行。
- 缺失/坏 JSON 用例临时改写 stage 标记后已从备份恢复，SHA-256 与测试前一致；临时 Taskfile 建在
  系统 TEMP 并已删除，仓库文件未被改动。
- F2-F5 复核仍成立，维持 deferred；F3/F4 的行号因新增 verify-stage 各后移 1 行，行为不变。
- 未运行：完整 `task release:check`（Round 1 已知 `go test ./...` 超 15 分钟，本轮无 Go 改动）、
  真实 `task lint`（同上，diff 无 Go 改动）、`gh release create` / `npm publish`。
