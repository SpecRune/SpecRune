# Review ledger

## Findings

### F1 · major · plugins/dsh/panel/test/hosts.test.mjs:291
Evidence: 新增的真装配测试只把假 CLI 放进 `PATH`，没有像同文件既有用例
（`hosts.test.mjs:255`）那样把 `SPECRUNE_BIN` 指向 `bin/specrune`。`specruneExe()`
（`plugins/dsh/panel/lib/index.js:111-130`）优先取 `SPECRUNE_BIN_APP` / `SPECRUNE_BIN` /
`specrune-install.json` / 自带或 npm 二进制，PATH 只是最后一档，因此这个「假 CLI」会被绕过。
复跑 `SPECRUNE_BIN=/nonexistent-specrune node --test plugins/dsh/panel/test/hosts.test.mjs`：
新增用例红（`GET /specrune/task` 返回 `500 !== 200`，走真实 CLI 失败）；不设该变量时
11/11 绿。`SPECRUNE_BIN_APP=/nonexistent-specrune-app` 同样能让该用例红。该文件既有的
「升级只跑 update」用例也受 `SPECRUNE_BIN` 影响，但本次新增用例缺少同文件 255 行已有的
`SPECRUNE_BIN` 显式覆盖，问题独立存在。
验收标准第 2 条要求「假 `specrune` CLI + 临时任务目录」的真装配测试；在开发机或 CI 若继承
了这类变量（DSH Harness 壳正是用 `SPECRUNE_BIN_APP`），这条验收证据不可靠。
- R1 open: 建议照既有 `hosts.test.mjs:255` 的写法，在 `boot` 的 env 中显式设置
  `SPECRUNE_BIN: join(bin, "specrune")`（并最好显式清掉 `SPECRUNE_BIN_APP`），
  再复跑该测试。
- R2 fixed: 已在 `plugins/dsh/panel/test/hosts.test.mjs` 补齐 CLI 定位隔离：测试文件
  顶部统一 `delete process.env.SPECRUNE_BIN_APP` / `delete process.env.SPECRUNE_BIN`
  （`specruneExe()` 读测试进程的 `process.env`，`boot` 的 env 只传给子进程），新增
  「任务详情 researchFiles ...（真装配）」用例的 `boot` env 再显式设置
  `SPECRUNE_BIN: join(bin, "specrune")` 并 `delete env.SPECRUNE_BIN_APP`；同文件既有
  「升级只跑 update」用例随文件级清理一并解除同一旁路。生产代码未改。复跑
  `hosts.test.mjs` 三种环境均 11/11：干净环境、
  `SPECRUNE_BIN=/nonexistent-specrune`、`SPECRUNE_BIN_APP=/nonexistent-specrune-app`；
  `node --test plugins/dsh/panel/test/` 75/75 通过。
- R2 verified: 本轮独立复跑 `node --test plugins/dsh/panel/test/hosts.test.mjs`：干净环境 11/11、
  `SPECRUNE_BIN=/nonexistent-specrune` 11/11、`SPECRUNE_BIN_APP=/nonexistent-specrune-app` 11/11。
  三种环境下新增「任务详情 researchFiles ...（真装配）」用例都执行到假 CLI 并通过，坏变量不再旁路；
  F1 修复有效，无需 reopen。

### F2 · minor · core/internal/specrune/doctor.go:142
Evidence: `doctor` 的 research/ 车道检查仍用大小写敏感的
`strings.HasSuffix(f.Name(), ".md")`；同一改动新增的 `.specrune/spec/backend/dsh-panel-state.md:22`
写明 research/ 第一层 `.md` 的「扩展名大小写不敏感」，而 `research-files.test.mjs:33`
也明确断言 `research/UPPER.MD` 进入面板清单。实际效果是活跃任务里的 `research/UPPER.MD`
会被面板展示，却被 `doctor` 记为「车道越界」error（`DoctorResult.OK()` 为 false）。
这是既有 doctor 行为，R4 没有要求改它，故不阻塞本轮，但规范声明与校验面存在残留不一致。
- R1 deferred: 建议后续统一为 `strings.EqualFold(filepath.Ext(f.Name()), ".md")` 或
  `strings.HasSuffix(strings.ToLower(f.Name()), ".md")`，并补一条 doctor 用例。
- R2 deferred: 复核 `doctor.go:142` 仍用大小写敏感的 `strings.HasSuffix(..., ".md")`；
  按 R4 不属本任务范围，维持 R1 的 minor 判断。

### F3 · nit · plugins/dsh/panel/lib/client.js:1155
Evidence: 注释仍写「research.md 单文件或 research/ 目录（多份报告）任一存在即出现」，
没有提任务根 `research-<slug>.md` 这第三类来源；第 1157 行 `docKeys` 的条件和第
1278-1280 行 `researchItems` 的优先逻辑本身已能覆盖 `researchFiles`，行为无问题，只是
注释口径滞后于本次后端读取面的扩展。
- R1 deferred: 建议把注释补成三类来源；不影响验收。
- R2 deferred: 复核 `client.js:1155` 注释仍只写「research.md 单文件或 research/ 目录」两类来源；
  `docKeys` 与 `researchItems` 行为已覆盖 `researchFiles`，维持 R1 的 nit 判断。

## Rounds

### Round 1 — 2026-11-22
Diff: working tree vs HEAD —— 已跟踪修改 7 个文件（`.specrune/spec/backend/disk-format.md`、
`.specrune/spec/backend/dsh-panel-state.md`、`.specrune/spec/subagents.md`、
`core/internal/specrune/doctor.go`、`core/internal/specrune/doctor_test.go`、
`plugins/dsh/panel/lib/index.js`、`plugins/dsh/panel/test/hosts.test.mjs`）；未跟踪
`plugins/dsh/panel/test/research-files.test.mjs` 与任务目录
`.specrune/tasks/11-22-research-file-display/`。未发现越界改动。
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none（首轮）

Notes:
- AC1（面板全量测试 + research-files 单测）：`node --test plugins/dsh/panel/test/`
  tests 75 / pass 75 / fail 0；`research-files.test.mjs` 4/4 通过，测试名分别为
  「聚合任务根 research.md、research-<slug>.md 与 research/ 第一层 .md」
  「research.md 与 research/ 并存时两者都返回，根文件不被遮蔽」
  「同名去重：research/ 内版本优先于任务根文件」
  「缺 research/ 时仍读任务根文件；超过 1 MiB 按 1 MiB 截断」。用例覆盖三类来源合并、
  `research.md` 与 `research/` 并存、同名去重（research/ 优先）、1 MiB 截断、
  `research/UPPER.MD` 大小写、`research/nested/deep.md` 与 `research/notes.txt` 排除、
  根 `unrelated.md` 排除。
- AC2（真装配）：`hosts.test.mjs` 的用例
  「任务详情 researchFiles 聚合任务根 research.md、旧命名与 research/ 报告（真装配）」
  在干净环境 11/11 通过，且 `researchFiles` 同时含 `research.md`、`research-legacy.md`、
  `topic.md`；但存在 F1 的 env 旁路，验收证据在带 `SPECRUNE_BIN`/`SPECRUNE_BIN_APP`
  的环境不可靠，需修复。
- AC3（doctor）：`cd core && go test ./internal/specrune -run TestDoctor -count=1`
  PASS（1.4s），新增 `TestDoctorWarnsLegacyRootResearch`、
  `TestDoctorRootResearchCompatibleNoWarn`、`TestDoctorArchiveIgnoresLegacyRootResearch`
  全部 PASS。`doctor.go:113-130` 对任务根 `research-<slug>.md` 追加 warning；
  `DoctorResult.OK()` 只看 Errors；`Doctor` 只遍历 `TasksDir` 且排除 `DirArchive`。
- AC4（规范）：`specrune specs --check` 通过（无悬空引用/孤儿规范）；`disk-format.md:40-50`
  写明三种落点、`research/<slug>.md` 为唯一标准落点、`research.md` 单报告兼容、
  `research-<slug>.md` 历史兼容、任务目录外不读；`dsh-panel-state.md:16-24` 写明三类来源、
  前端标签条件、并存不遮蔽、同名去重与 1 MiB 口径。
- AC5（回归）：`node --test plugins/dsh/panel/test/package.test.mjs
  plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/research-files.test.mjs`
  tests 60 / pass 60 / fail 0；`go test ... -run TestDoctor` PASS。`source.test.mjs`
  的 review 维度顺序断言仍通过，未回退既有审查/调研/文档维度。
- 代码复核：`readResearchFiles`（`index.js:272-311`）根目录先按
  `^research(?:-[^/]+)?\.md$`（`i`）收集，再收 `research/` 第一层 `.md`（`i`）；
  `Map` 同名后写覆盖保证 research/ 优先；`sort(b.mtime-a.mtime)`；`mtime` 被剥离，返回
  `{name, at, bytes, truncated, content}`。`readTaskDocs`/`DOC_FILES` 未改，根 `research.md`
  仍进 `docs.research`；前端 `docKeys`（`client.js:1157`）在 `researchFiles.length > 0`
  时显示「调研」，`researchItems`（`client.js:1278-1280`）优先文件清单，因此不改
  `client.js` 足以让三类调研文件出现。
- 附加检查：`task lint` 通过（`go fix -diff ./...` 无输出、golangci-lint 0 issues）；
  `gofmt -l` 无输出；`git diff --check` 通过；`specrune task validate 11-22-research-file-display`
  通过；`specrune doctor` 实跑仅既有版本告警，无新增 error。
- 未覆盖风险：`readResearchFiles` 用 `statSync` 跟随符号链接，任务根 `research-*.md`
  若是指向任务目录外的符号链接会读到外部内容（既有 `research/` 路径同样如此，非本次引入）。
  全量 `go test ./internal/specrune -count=1` 有两个既有 skills 安装测试失败
  （`skillsinstall_test.go:220`、`:261`），与本次 diff 文件无关，验收指定的
  `-run TestDoctor` 全绿。

Candidate: red

### Round 2 — 2026-11-22
Diff: working tree vs HEAD —— 7 个已跟踪文件（`.specrune/spec/backend/disk-format.md`、
`.specrune/spec/backend/dsh-panel-state.md`、`.specrune/spec/subagents.md`、
`core/internal/specrune/doctor.go`、`core/internal/specrune/doctor_test.go`、
`plugins/dsh/panel/lib/index.js`、`plugins/dsh/panel/test/hosts.test.mjs`）；未跟踪
`plugins/dsh/panel/test/research-files.test.mjs` 与任务目录
`.specrune/tasks/11-22-research-file-display/`。未发现越界改动。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1

Notes:
- AC1：`node --test plugins/dsh/panel/test/` tests 75 / pass 75 / fail 0；
  `research-files.test.mjs` 4/4 通过（三类来源聚合、research.md 与 research/ 并存不遮蔽、
  同名去重 research/ 优先、缺 research/ 仍读根文件、1 MiB 截断；含 `research/UPPER.MD`
  大小写、`research/nested/deep.md` 与 `research/notes.txt` 排除、根 `unrelated.md` 排除）。
- AC2：`hosts.test.mjs` 新增「任务详情 researchFiles 聚合任务根 research.md、旧命名与
  research/ 报告（真装配）」在三种 CLI 隔离环境均通过；返回的 `researchFiles` 同时含
  `research.md`、`research-legacy.md`、`topic.md`，`files.research === true`。
- AC3：`cd core && go test ./internal/specrune -run TestDoctor -count=1` ok（1.341s）；
  `TestDoctorWarnsLegacyRootResearch` / `TestDoctorRootResearchCompatibleNoWarn` /
  `TestDoctorArchiveIgnoresLegacyRootResearch` 均 PASS；`doctor.go:113-130` 对活跃任务根
  `research-<slug>.md` 追加 warning，`DoctorResult.OK()` 只看 Errors，`Doctor` 只遍历
  TasksDir 且排除 `DirArchive`。
- AC4：`specrune specs --check` 退出码 0（无悬空引用/孤儿规范）；`disk-format.md:40-50`
  与 `dsh-panel-state.md:16-24` 已写明三类落点/来源、并存不遮蔽、同名去重、1 MiB 与
  任务目录外不读的边界。
- AC5：`node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs
  plugins/dsh/panel/test/research-files.test.mjs` tests 60 / pass 60 / fail 0；
  `go test ./internal/specrune -run TestDoctor` 通过。
- 代码复核：`readResearchFiles`（`plugins/dsh/panel/lib/index.js:293-311`）根目录
  `^research(?:-[^/]+)?\.md$`（i）与 `research/` 第一层 `/\.md$/i` 聚合；根先入 Map、
  目录后写覆盖实现 research/ 优先去重；`sort((a,b)=>b.mtime-a.mtime)`；mtime 剥离后返回
  `{name, at, bytes, truncated, content}`。前端 `docKeys`（`client.js:1157`）在
  `researchFiles.length > 0` 时显示「调研」，`researchItems`（`client.js:1278-1280`）优先用
  文件清单，足以覆盖只有任务根 `research-<slug>.md` 的任务。
- 附加检查：`task lint` 0 issues（`go fix -diff ./...` 无输出、golangci-lint 0 issues）；
  `gofmt -l` 无输出；`go vet ./internal/specrune` 通过；`git diff --check` 通过；
  `specrune task validate 11-22-research-file-display` 通过。
- 环境说明（不阻塞）：额外跑 `node --test plugins/dsh/test/` 出现 2 个非验收失败——
  `deploy-drift.test.mjs` 的 index.js 三层副本不一致（本任务 Out of Scope 的运行时部署尚未执行；
  `task plugins:test` 未包含该文件），以及 `locate.js 的状态档` 的 macOS `/private/var` vs
  `/var` 路径归一化既有失败（与本次 diff 无关）。
- F2/F3 保持 R1 `deferred`（terminal）；本轮无新 blocker/major。

Candidate: green
Verdict: green（主会话确认，2026-11-22）

### Round 3 — 2026-11-22（PR 前检查）
Diff: `git diff master...HEAD`（3 个提交 a7c67ea5 / f1d8cba8 / 7d6efc81，18 个文件，773 insertions / 24 deletions）+ 暂存 rename `R100 .specrune/workspace/52mzd/research-review-doc-display.md → .specrune/tasks/archive/2026-11/11-22-panel-review-doc-kind/research/review-doc-display.md`（合并后最终 PR 共 19 个文件、773 insertions / 24 deletions）。未发现任务范围外的改动。
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1（复核保持 R2 verified）；F2/F3 保持 deferred（terminal）

Notes:
- AC1（面板全量 + research-files 单测）：`node --test plugins/dsh/panel/test/` tests 75 / pass 75 / fail 0；`research-files.test.mjs` 单独 4/4 通过，覆盖任务根 `research.md`、`research-<slug>.md`、`research/UPPER.MD`（大小写不敏感）、`research/topic.md`，排除 `research/nested/deep.md`、`research/notes.txt`、根 `unrelated.md`；另有并存不遮蔽、同名去重（`research/` 优先）、缺目录仍读根文件、1 MiB 截断用例。实现 `index.js:277-311` 的 `ROOT_RESEARCH_RE = /^research(?:-[^/]+)?\.md$/i` 与 `research/` 的 `/\.md$/i` 过滤与测试一致。
- AC2（真装配）：`hosts.test.mjs:285-312` 用假 `specrune` CLI + 临时任务目录走 `GET /specrune/task`，断言 `researchFiles` 同名集合为 `research.md`、`research-legacy.md`、`topic.md` 且 `files.research === true`；干净环境、`SPECRUNE_BIN=/nonexistent-specrune`、`SPECRUNE_BIN_APP=/nonexistent-specrune-app` 三种环境均 11/11 通过（F1 隔离仍有效）。前端 `client.js:1156-1157` 的 `docKeys` 在 `researchFiles.length > 0` 时挂出「调研」，`client.js:1278-1280` 优先使用文件清单，标签路径成立。
- AC3（doctor）：`cd core && go test ./internal/specrune -run TestDoctor -count=1` ok（1.161s）；`-run 'TestDoctor(WarnsLegacyRootResearch|RootResearchCompatibleNoWarn|ArchiveIgnoresLegacyRootResearch)' -v` 三条 PASS。`doctor.go:113-130` 仅对活跃任务根 `research-<slug>.md` 追加 `Warnings`（`legacyRootResearchRe`，`:18-20`），`DoctorResult.OK()` 只看 Errors，`Doctor` 遍历 `TasksDir` 且跳过 `DirArchive`（`:73-88`）；`specrune doctor --json` 实跑 `ok: true`，仅既有版本不一致 warning，无新增 error。
- AC4（规范）：`specrune specs --check` 退出码 0（无悬空引用/孤儿规范）；`disk-format.md:40-50` 写明三种落点与任务目录外不读，`dsh-panel-state.md:16-24` 写明三类来源、标签条件、并存不遮蔽、同名去重与 1 MiB 口径；`subagents.md:307-308` 补历史兼容说明；`req:backend/dsh-panel-state#task-research-read` 与 `{#research-file-visibility}` 锚点均被 `specs --check` 解析。
- AC5（回归）：`node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs plugins/dsh/panel/test/research-files.test.mjs` tests 60 / pass 60 / fail 0；`go test ./internal/specrune -run TestDoctor` ok。`source.test.mjs` 的 review 维度同构守卫仍通过，未回退既有审查/调研/文档维度。
- 静态检查：`task lint` 0 issues（`go fix -diff ./...` 无输出、golangci-lint 0 issues）；`gofmt -l core/internal/specrune` 无输出；`go vet ./internal/specrune` 通过；`git diff --check`、`git diff --cached --check`、`git diff master...HEAD --check` 均通过。
- deploy-drift：`node --test plugins/dsh/test/deploy-drift.test.mjs` tests 2 / pass 2 / fail 0；本机存在运行时副本 `~/.dsh/specrune/panel/lib/{client.js,index.js}`，与开发源逐字节一致（diff -q 两项均 0），本轮不是跳过；Round 2 记录的 deploy-drift 失败已不再复现，部署链状态良好。
- Staged rename：`git status --short` 为 `R  .specrune/workspace/52mzd/research-review-doc-display.md -> .specrune/tasks/archive/2026-11/11-22-panel-review-doc-kind/research/review-doc-display.md`；`git diff --cached --summary` 为 `rename ... (100%)`，无内容增删；旧路径在工作区不存在（`ls` 失败），新路径存在且内容确为 `panel-review-doc-kind` 任务的调研报告；目标 `research/` 目录此前为空，归档任务其余文件在 master 已存在。未发现非归档文件/规范引用旧 workspace 路径；仅归档历史 `11-22-research-file-display/prd.md:14` 与其 `research/research-file-read-surface.md:86` 保留旧路径作为历史证据，符合「归档历史文档可保留」的边界。
- 非阻塞观察：`Taskfile.yml` 的 `plugins:test` 显式清单只列 `panel/test/package.test.mjs` 与 `source.test.mjs`，新增 `research-files.test.mjs`（以及既有 `hosts.test.mjs`/`clone-route.test.mjs`）不在 `task pr` 的插件测试步骤中；本任务 AC 的验证命令是目录全量 `node --test plugins/dsh/panel/test/`，本轮已按 AC 执行，CI 门禁覆盖是既有清单策略，建议作为后续测试纪律改进，不影响本任务验收。
- 未覆盖风险（既有、非本次引入）：`readResearchFiles` 的 `statSync` 会跟随符号链接，任务根 `research-*.md` 若为指向任务目录外的符号链接会读到外部内容；既有 `research/` 路径同口径，R3 的「任务目录外不读」按正常文件路径成立。

Candidate: green
Verdict: green（主会话确认，2026-11-22 PR 前检查）
