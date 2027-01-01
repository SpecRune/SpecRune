# Review ledger

## Findings

### F1 · minor · .specrune/.template-hashes.json:7
Evidence: 本任务修改了三个受管安装副本 `.agents/skills/specrune-next/SKILL.md`、`.agents/skills/specrune-finish-work/SKILL.md`、`.agents/skills/specrune-meta/references/platform-files.md`，但仓库的 `.specrune/.template-hashes.json` 仍记录旧哈希（例如 specrune-next 记录 `9652040a…`，当前文件 SHA-256 为 `ada6cd8f…`；finish-work `90a0a4f6…` vs `b33fd9d4…`；platform-files `289e06c8…` vs `75916c3d…`）。仓库既有做法是改技能时同步刷新该清单（见 5aa3081c、3118fd5e 同时改动技能与 `.template-hashes.json`）。后果仅限本仓库 dogfood 状态：下一次 `specrune update` 会把这三个文件当成用户改动而询问/保留，不把新内容当作内置模板。
- R1 deferred: 本地管理清单同步，不影响发布产物或运行时行为；建议主会话在收尾前刷新 `.specrune/.template-hashes.json` 中这三条哈希（不阻塞本轮候选绿）。
- R2 verified: 当前 `.specrune/.template-hashes.json` 已把 next、finish-work、platform-files 三条更新为当前文件 SHA-256（`ada6cd8f…` / `b33fd9d4…` / `75916c3d…`，逐条与 `Get-FileHash` 比对一致）。Round 2 新增修改的 `.agents/skills/specrune-meta/SKILL.md` 本来就不在该清单登记项中，未引入新的清单漂移。

### F2 · minor · plugins/pi/src/install.mjs:342-346
Evidence: 旧版 `settings.json` 里的 `prompts: ["./prompts"]` 挂载在「旧状态升级后」丢失清理证据。升级时共享核心按旧状态哈希删除 `prompts/specrune-*.md` 并把它们从新状态 `files` 移除（`npm/cli/lib/installer-core.mjs:1777-1788, 2286, 2298`），升级不改 `settings.json`；之后卸载时 `state.files` 已无 `prompts/` 条目，磁盘上的旧文件也已被升级删除，`promptEvidence` 两个分支都为 false，于是 `./prompts` 挂载保留。旧版实现会因状态仍登记 prompts 条目而在卸载时摘除该挂载。设计已声明残留挂载无害且升级不编辑 settings，因此属于已接受的残余限制，但 PRD「保留 Pi 既有卸载清理规则」在这条升级→卸载链路上弱化，且没有对应测试。
- R1 deferred: 设计明确接受残留挂载且无自动入口，按残余限制记录；建议后续在升级时保留一个旧 prompts 证据（或补一条升级后再卸载的测试）以显式固定该行为。
- R2 deferred: 主会话确认按设计保留为已接受残余限制，不改安装核心或 settings；本轮复核 `plugins/pi/src/install.mjs` 与核心卸载路径未变，维持 deferred，不阻塞绿。

### F3 · nit · plugins/pi/bin/specrune-pi.mjs:2
Evidence: 注释仍写「安装器负责把扩展与 prompts 落到宿主目录」，与已删除 prompts 模板不符；`plugins/pi/README.md:68-69` 段落仍保留「避免 prompt 与技能两个入口各自升级」的旧双入口表述；`.agents/skills/specrune-meta/SKILL.md:36`（及 assets 副本）仍写「Bundled `specrune-*` skills and commands are rewritten by `specrune update`」。均未宣传已移除的斜杠命令名，但属于删除后的残留措辞。
- R1 deferred: 纯文档/注释卫生，不影响行为或验收；建议顺手收敛措辞。
- R2 verified: `plugins/pi/bin/specrune-pi.mjs:2` 已改为「把扩展落到宿主目录」；`plugins/pi/README.md` 已删除双入口旧表述并改为「技能以 `/skill:<name>` 进 `/` 列表……共享技能是唯一入口」；`.agents/skills/specrune-meta/SKILL.md` 与 `core/internal/specrune/assets/skills/specrune-meta/SKILL.md` 已改为「Bundled `specrune-*` skills are rewritten」并去掉 `.pi/prompts/` 自动发现措辞，两份副本哈希一致。

## Rounds

### Round 1 — 2027-01-01
Diff: working tree vs HEAD（42 个已跟踪文件改动 + 2 个未跟踪项：`core/internal/specrune/host_command_guard_test.go` 与任务目录）
Reviewer: specrune-check
Candidate: green
New: F1, F2, F3
Verified: none

#### Coverage & checks
- 新装路径：OpenCode `plugins/opencode/src/install.mjs` 的 `templateFiles` 只含插件与 agents，`installedAt` 用同一模板清单探测；`package.json files` 与 `commands/` 目录已移除，仓库安装副本 `.opencode/commands/specrune/*` 已删除。Pi 同样移除 `prompts` 模板、目录、包登记与仓库副本；`installedAt` 只探测模板文件与旧 settings 扩展挂载，不把 `./prompts` 单独当痕迹。DSH `plugin.js` 删除命令注册与 handler，保留 `skills.register("specrune-goal")`、桥与子代理 provider。Codex 无改动。
- 升级清理：共享安装核心未改；`npm/cli/test/installer-core.test.mjs` 走 `createInstaller(...).main` 完整安装入口，覆盖未改删除+空目录、dry-run 只读、二次安装无副作用、改过保留并只告警一次、`--force` 删除、无状态与用户同目录文件不动。OpenCode/Pi 测试通过真实 `bin/*.mjs` 子进程入口在 global 与 project 两个 scope 覆盖同一组场景，并断言 `--dry-run` 不改状态、升级后状态不再登记旧命令、二次安装不重建目录。测试夹具用 `seedLegacyCommands`/`seedLegacyPrompts` 把旧命令路径与哈希补进旧状态，清理逻辑本身全部走生产核心。
- Pi 混合配置：`scrubOwnedConfig` 仍只在状态登记 `prompts/specrune-` 或磁盘存在三个旧 prompt 文件名之一时传 `removePrompts: true`，不会仅凭 `./prompts` 目录名摘用户挂载；对应「不摘用户自己的 ./prompts 挂载」「无状态时凭旧文件证据」「有证据时摘旧挂载」测试均通过。残余限制见 F2。
- OpenCode 探测：新增测试证明项目级用户自建 `.opencode/commands/specrune/next.md` 不再阻止全局安装且文件不被改动。
- 文档与规范：`.agents/skills` 三处修改与 `core/internal/specrune/assets/skills` 源文件逐文件哈希一致；活跃技能、README、`.specrune/spec` 未再出现 `/specrune/start|next|finish-work` 或 `/specrune-start|next|finish-work` 入口宣传；K11、platform-registry、architecture、task-workflow 已同步为「共享技能唯一入口，宿主不产出/注册工作流命令」；Pi 混合配置说明与代码一致。
- 防回归：新增 `host_command_guard_test.go` 检查包目录与 `files` 清单、仓库安装副本、OpenCode/Pi 安装器源码禁止串、DSH 禁止注册串与必须保留的桥/技能串，以及活跃文档扫描（含 `checked == 0` 空转保护）；DSH JS 测试用假 ctx 断言 `commands` 注册列表为空且技能/子代理仍注册。未见空转或明显过宽误报。
- 无关改动：42 个改动均围绕本任务（源码、包元数据、测试、技能源与安装副本、规范、README、删除的命令资产），未发现无关修改。

#### Commands run
- `node --test npm/cli/test/installer-core.test.mjs` → exit 0，64 pass / 0 fail
- `node --test plugins/opencode/test/install.test.mjs` → exit 0，49 pass / 0 fail
- `node --test plugins/pi/test/install.test.mjs` → exit 0，79 pass / 0 fail
- `node --test plugins/opencode/test/package.test.mjs plugins/pi/test/package.test.mjs plugins/dsh/test/package.test.mjs npm/stage.test.mjs` → exit 0，49 pass / 0 fail / 2 skipped（Windows 跳过项）
- `node --test npm/stage.test.mjs` → exit 0，16 pass / 0 fail / 1 skipped（Windows 信号语义）
- `go test ./internal/specrune -run 'TestHostPackagesDoNotShipWorkflowCommands|TestDSHDoesNotRegisterWorkflowCommands|TestActiveDocsDoNotAdvertiseRemovedWorkflowCommands|TestAgentTextBudgets' -count=1`（workdir core）→ ok
- `go test ./internal/cli -run '^$' -count=1`（workdir core）→ 编译通过
- `bin/specrune.exe specs --check` → exit 0，规格引用校验通过
- `bin/specrune.exe task validate 01-01-remove-host-command-entry` → exit 0，校验通过
- `git diff --check HEAD` → exit 0

#### Residual verification limits
- 本轮未跑完整 `go test ./internal/specrune ./internal/cli` 全量（Windows 原生耗时且已有既有偶发 rename 假红）；已跑聚焦守护测试与 cli 测试编译。主会话如需全量证据可在 Linux 原生副本或 WSL 仓库副本按 implement.md 补跑 `go test ./internal/specrune ./internal/cli`。
- 未执行真实宿主（OpenCode/Pi/DSH）进程内加载验证；由包级与契约级测试覆盖。
- F2 的升级→卸载链路为代码推导结论，未新增复现实验（本轮只读审查）。

#### Acceptance conclusions
1. 新装不产出/注册工作流命令（OpenCode、Pi、DSH，含包产物与探测）— 通过。
2. 旧状态未改命令随升级删除、独占空目录消失、dry-run 只读、二次升级无变化（global/project）— 通过。
3. 改过默认保留告警、`--force` 才删除、无状态与用户同目录文件不动 — 通过。
4. 技能/README/规范无旧入口宣传；存在会捕获重新引入的防回归检查 — 通过。
5. 安装核心、三个受影响插件与仓库一致性测试通过；规范同步 — 通过（本机已跑聚焦与插件/核心测试；F1 清单同步建议处理，F2 残余限制已知）。

### Round 2 — 2027-01-01
Diff: working tree vs HEAD（47 个已跟踪文件改动 + 2 个未跟踪项；相对 Round 1 新增 README.md、.specrune/.template-hashes.json、.agents/skills/specrune-meta/SKILL.md、core/internal/specrune/assets/skills/specrune-meta/SKILL.md、plugins/pi/bin/specrune-pi.mjs、plugins/pi/README.md 的修正，以及 host_command_guard_test.go 把 README.md 纳入文档扫描）
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F3（F2 维持 deferred）

#### Round 2 checks
- F1 复核：`.specrune/.template-hashes.json` 中 next / finish-work / platform-files 三条已更新为当前文件 SHA-256，逐条 `Get-FileHash` 比对 match=True。
- F3 复核：Pi bin 注释、Pi README 双入口旧表述、specrune-meta 源与 `.agents` 副本的 “skills and commands” / `.pi/prompts` 措辞均已修正；两份 meta SKILL.md 哈希一致；全量技能源与安装副本逐文件比对 `bad=0`。
- README 复核：`README.md` 特性表改为「技能」与宿主原生技能入口，旧入口流程图改为 `specrune-*` 技能，已删除 prompts/commands 定制路径；全文不再出现旧斜杠入口宣传。`host_command_guard_test.go:97` 已把 `README.md` 加入 `TestActiveDocsDoNotAdvertiseRemovedWorkflowCommands` 的扫描清单。
- 旧命令名残留扫描（非测试源码/文档）：仅剩 `plugins/pi/src/install.mjs:78-80` 的旧 prompts 证据白名单与 `plugins/pi/README.md:88` 的手工迁移清理说明，均为有意保留。
- 未发现 Round 2 引入的新 blocker/major/minor；F2 按主会话确认保留为已接受残余限制。
- 说明：被 gitignore 的本地 `.specrune/.state/skills.json` 中 `specrune-meta/SKILL.md` 仍记录改前哈希（a42c2e78… vs 当前 b8246d09…），属于未跟踪本地状态，不影响提交与验收；如需要可运行技能安装刷新。

#### Round 2 commands run
- `node --test npm/cli/test/installer-core.test.mjs` → exit 0，64 pass / 0 fail
- `node --test plugins/opencode/test/install.test.mjs` → exit 0，49 pass / 0 fail
- `node --test plugins/pi/test/install.test.mjs` → exit 0，79 pass / 0 fail
- `node --test plugins/opencode/test/package.test.mjs` → exit 0，4 pass / 0 fail
- `node --test plugins/pi/test/package.test.mjs` → exit 0，4 pass / 0 fail
- `node --test plugins/dsh/test/package.test.mjs` → exit 0，25 pass / 0 fail
- `node --test npm/stage.test.mjs` → exit 0，16 pass / 0 fail
- `go test ./internal/specrune -run 'TestHostPackagesDoNotShipWorkflowCommands|TestDSHDoesNotRegisterWorkflowCommands|TestActiveDocsDoNotAdvertiseRemovedWorkflowCommands|TestAgentTextBudgets|TestFinishWork|TestSharedCommands|TestNextSkill' -count=1`（workdir core）→ ok
- 主会话正在后台运行完整 `go test ./internal/specrune ./internal/cli`；本子代理未重复运行。

#### Round 2 acceptance conclusions
1. 新装不产出/注册工作流命令 — 通过。
2. 旧状态未改命令随升级删除、空目录清理、dry-run、二次升级无变化 — 通过。
3. 改过保留告警、`--force` 删除、无状态与用户同目录文件不动 — 通过。
4. 技能/README/规范无旧入口宣传，防回归扫描已覆盖 README.md 且无空转 — 通过。
5. 安装核心、三个受影响插件与仓库一致性测试通过，规范同步 — 通过（F1 已修复验证，F2 已接受残余限制，无新增阻塞项）。
