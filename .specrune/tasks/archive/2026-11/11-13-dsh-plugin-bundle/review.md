# 评审台账

> 每轮一个 fresh 的 `specrune_check`；`Candidate` 由 check 子代理记录，`Verdict` 只由主会话写。

## Findings

### F1 · minor · .specrune/spec/subagents.md:345

Evidence: 规范仍把 DSH 的「宿主侧接线」写成 `~/.dsh/profiles/<...>/cordis.patch.yml` 的标记包围受管块（345 行），卸载冒烟还要求「跑完核对真 profile 的受管块仍在」（392-395 行）。本 diff 之后安装器只维护 `dsh.profile.bundles`，profile patch 不再有任何 specrune 条目（实测 desktop：manifest bundles 含 `specrune-dsh-host`，patch `grep -n specrune` 无命中），块只剩迁移职责。PRD:13 把 `subagents.md#dsh-host-integration` 列为相关规范。另 `.specrune/spec/dsh-host.md:44` 的「profile 受管块给 skill-filesystem 加 customSkillDirs」读起来仍像块存在，可顺带改成组合包层。

- R1 deferred: 规范文本归主会话；建议 `specrune-update-spec` 把 345 行改成「profile 的 `dsh.profile.bundles` 选中本包，5 条行由包内 `cordis.patch.yml` 提供；受管块仅用于旧装配迁移」，392-395 行的冒烟核对项改成「真 profile 的 `dsh.profile.bundles` 仍含 `specrune-dsh-host`」。不影响 5 条验收的运行时行为。
- R2 verified: 343-349 行已改成组合包层（profile 的 `dsh.profile.bundles` 选中本包，5 条行由包内 `cordis.patch.yml` 提供，包名经 `node_modules` 链接解析到中立目录），390-395 行冒烟核对项已改成「真 profile 的 `dsh.profile.bundles` 仍含 `specrune-dsh-host`」。逐句对过当前安装器行为，无「受管块仍是现役机制」的残留；仅收尾一处交叉引用悬空，另开 F8。

### F2 · minor · plugins/dsh/panel/README.md:26

Evidence: 面板 README 仍写「在 profile 的 `cordis.patch.yml` 受管块里写入 `- id: specrune-panel`」（26 行）、「profile 受管块的 `name` 是裸包名」（44 行）、「uninstall 清掉中立目录与 profile 受管块」（51 行）。该 README 随 tarball 发布（`npm pack --dry-run` 列出 `panel/README.md`），用户可见；现在由包内 patch 的 `specrune-panel` 行挂载（`plugins/dsh/cordis.patch.yml:35-37`）。

- R1 deferred: 与 F1 同一轮文档同步，改 3 处措辞为「组合包 patch」。
- R2 verified: 26 行改成「面板行住在组合包自带的 `cordis.patch.yml`，由 `dsh.profile.bundles` 选中后随组合包层加载」，44 行改成「组合包 patch 里的 `name` 是裸包名」，51 行改成「取消组合包选择、清掉中立目录（旧装配遗留块一并摘除）」；与 `plugins/dsh/cordis.patch.yml:35-37` 及安装器行为一致。

### F3 · minor · plugins/dsh/src/install.mjs:474

Evidence: uninstall 先 `deselectBundle`（474 行）→ `readProfileManifest`（420 行）在 profile `package.json` 坏 JSON 时抛错；`npm/cli/lib/installer-core.mjs:1699` 不捕获，`uninstallExtra`（1730 行，pnpm remove + 删中立目录）不会执行。实测：临时 home 安装后把 manifest 改成 `{ "name": "dsh-profile-work", `，`uninstall` 退 1，`<home>/specrune` 与 `specrune-install.json` 仍在，错误文案「不是合法 JSON … 修好后再重跑」。旧实现卸载不读 profile manifest，不会因此失败。

- R1 deferred: 边缘态；错误可操作且不丢数据。若要修，卸载路径把 manifest 读取失败降级为告警（跳过 bundle 取消，其余照常），并补一条用例。
- R2 verified: `install.mjs:766-772` 已在 `deselectBundle` 外捕获并降级为告警；新增用例 `install.test.mjs:1013` 断言退 0、stderr 告警、stdout `组合包: 未取消（manifest 不可读）`、坏 manifest 原样保留、旧块摘除、中立目录删除。`installer-core.mjs:1699` 对该调用无 try/catch、`1730` 的 `uninstallExtra` 在其后，去掉 try/catch 用例会退 1 且中立目录残留——用例确实覆盖该路径。临时 HOME 手工复跑同结果（退 0、摘要一行、块已摘、中立目录已删）。

### F4 · minor · plugins/dsh/src/install.mjs:408

Evidence: `freshProfileManifest` 给不存在的 profile 造 `bundles: []`，随后只追加 `specrune-dsh-host`（实测临时 home：bundles 只有 `["specrune-dsh-host"]`）。DSH 的 `loadProfile` 只要 `package.json` 存在就不再按模板 `initProfile`（dsh-app-boot：`if (!existsSync(join(dir,"package.json"))) initProfile(dir, template.bundles)`），所以对一个尚未初始化、名字又在 PROFILE_TEMPLATES 里的 profile（如 `web`）先跑 install，会把它的基础 bundles 挡掉。验收只覆盖 `desktop`（已初始化），design.md:39 也只要求不建 patch，未要求基础 bundles。

- R1 deferred: 设计取舍；要么 fresh manifest 带上 DSH 默认基础层（需主会话确认取哪个模板），要么在 README/design 写明「新 profile 请先让 DSH 初始化再装」。不影响 `desktop` 验收。
- R2 verified: `design.md:43` 已记录该取舍（只写 `["specrune-dsh-host"]`、`loadProfile` 只在 manifest 不存在时套模板、已初始化的 `desktop` 不受影响、本任务不改基础层行为），与 `freshProfileManifest` 实现一致。

### F5 · nit · plugins/dsh/test/install.test.mjs:195

Evidence: 迁移用例的 `legacyBlock()` 用 `readFileSync(join(PKG_ROOT,"cordis.patch.yml"))` 拼旧块，夹具来自被测文件本身，无法证明 R2 的「与旧受管块逐字一致」；该一致性由 `plugins/dsh/test/package.test.mjs:104` 的字面量断言锁住（另核对了 HEAD 里被删的 `managedBlock()`，5 条 id/name/config 与 patch 一致）。

- R1 deferred: 可选；把旧块作为字面量夹具或从 git 历史取一份快照，能让用例独立于新文件。
- R2 deferred（维持）: `legacyBlock()` 仍从包内 `cordis.patch.yml` 拼夹具（`install.test.mjs:195-197`），独立性不足；5 条 id/config 的逐字一致性仍由 `package.test.mjs:104` 的字面量断言锁住。nit，可选。
- R3 deferred（维持）: 同上，`install.test.mjs:196` 仍 `readFileSync(join(PKG_ROOT,"cordis.patch.yml"))` 拼旧块；本轮无新增证据需求，保持可选。

### F6 · nit · plugins/dsh/src/install.mjs:441

Evidence: `bundleSelected` 只在本文件 `:1121` 用；测试没有 import 它（`install.test.mjs:24-29` 只取 5 个符号），仓库里也无其它引用——导出没有外部消费方。

- R1 deferred: 去掉 `export` 或补一条直接单测。
- R2 verified: `install.mjs:441` 已是普通函数；`grep bundleSelected` 只命中定义与 `:1130` 的内部调用，测试与仓库无 import。

### F7 · nit · .gitignore:16

Evidence: 验收 5 要「安装命令输出 + 面板截图/loader 入口为证」。任务目录里没有安装命令输出；tarball 被 `/plugins/dsh/*.tgz` 忽略，不会进提交。静态 loader 证据我已补齐（见 Notes），面板截图仍待主会话。

- R1 deferred: 主会话收尾时把 `specrune-dsh install --profile desktop --force` 的输出与面板截图放进会话/任务记录；tarball 用 `npm pack` 可重建，忽略合理。
- R2 verified: `evidence/install-output.txt` 记录 install 输出（`组合包: 已登记`、`旧受管块: absent`、`link: linked`），`evidence/panel-5-components.png` 显示「包含的组件 共 5 个 · 5 运行中」、代码来源 `link:/Users/Dae/.dsh/specrune`；真 desktop 现状 `bundle.selected=true` / `staleBlock=false` / links linked，`cordis.patch.yml` 无 specrune 行。tarball 时效另见 F9。

### F8 · minor · .specrune/spec/subagents.md:350

Evidence: 段落主体已改成组合包层，但收尾仍写「旧安装的 profile 块与中立目录需按 `plugins/dsh/README.md` 的手工删除指引清理（CLI 不再提供平台 legacy 检测）」。F1/F2 之后 README 已无「手工删除」段，改成「旧装配在**重装时自动迁移**」（`plugins/dsh/README.md:70-72`）；交叉引用悬空，且与「重装即迁移」的新叙事冲突。

- R2 deferred: 规范文本归主会话；建议改成「旧装配重装即自动迁移；不重装则按 README 的 uninstall 清理」或补回手工删除段。仅文档，不影响运行时与 5 条验收。
- R3 verified: `subagents.md:344-352` 收尾已改成「旧装配在 `specrune-dsh install` 重装时自动迁移，`specrune-dsh uninstall` 取消组合包选择并摘除遗留块」，悬空的 README 手工删除指引已删。逐句核对：`init --dsh` 仍被拒（`core/internal/cli/init_test.go:141` 断言退 2），Go 侧 grep 无 `cordis.patch`/平台 legacy 检测，README 也无「手工删除」段；`specrune specs --check` 通过。

### F9 · minor · plugins/dsh/specrune-dsh-host-0.1.0.tgz（被 `.gitignore` 忽略的本地产物）

Evidence: tarball 建于 16:31；F2/F3/F6 之后 `src/install.mjs` 为 17:54、`panel/README.md` 为 17:57。解包比对：tarball 内 `install.mjs` 仍是 `export function bundleSelected` 且没有 F3 的 try/catch；`panel/README.md` 仍写「在 profile 的 `cordis.patch.yml` 受管块里写入 `- id: specrune-panel`」（26/44/51 行）。安装路径行为未变，面板证据也来自这次安装，但「可本地安装的完整包」不是最终树。

- R2 deferred: 收尾前重跑 `npm pack` 覆盖 tarball；产物被忽略、可重建，不影响已截取的面板证据与 5 条验收结论。
- R3 verified: 重建后 sha256 `a39ef70bdbacc6807187a9c479fc1b51200dda7d5124537a94f3df1aa5c66583`，mtime 18:31:14 晚于全部改动源文件（最新 `src/install.mjs`/`install.test.mjs`/`subagents.md` 均 18:27:59）。解包逐字比对 `src/install.mjs`、`panel/README.md`、`cordis.patch.yml`、`package.json`、`README.md`、`plugin.js`、`locate.js`、`panel_follow.js` 全部相同；包内 patch sha `798ddc27…` 与工作树一致、5 个 id；`npm pack --dry-run` 的 23 个文件与 tarball 文件清单一致。

### F10 · nit · plugins/dsh/src/install.mjs:1072

Evidence: install 摘要仍打印 `profile: <p>（<profile>/cordis.patch.yml）`；本 diff 后全新安装不再创建该文件（临时 HOME 实测 `profiles/work/` 只有 `package.json`），下一行才给出真实 manifest 路径。卸载摘要同格式（`:1088`），但那里 patch 路径仍有意义（摘块）。无测试锁这行。

- R2 deferred: 输出文案 nit；install 摘要可改用 `manifestPath` 或去掉括注。
- R3 verified: `install.mjs:1072` 的 `profile:` 行改用 `profileManifestPath(targets)`，`:1076` 的 `组合包:` 行带 `merge.manifestPath`；`evidence/install-output.txt:5,10` 实测 `profile: desktop（/Users/Dae/.dsh/profiles/desktop/package.json）`、`组合包: 已登记（…/package.json）`；临时 HOME 全新安装同样打印 manifest 路径。

### F11 · nit · plugins/dsh/src/install.mjs:766-772

Evidence: F3 的 try/catch 同时覆盖读/解析失败与写失败（`atomicWriteFile` 的 EACCES/ENOSPC），但摘要标签固定为「未取消（manifest 不可读）」（`:1057`）。写失败会被报成不可读，诊断略偏；没有写失败用例。

- R2 deferred: 边缘态 nit；可把标签改成「未取消（manifest 读写失败）」或只捕获读/解析错误。降级行为本身符合 F3 意图。
- R3 verified: `install.mjs:1057` 的 `unreadable` 标签已改为「未取消（manifest 读写失败）」，`install.test.mjs:1029` 断言同一文案；坏 manifest 用例覆盖读/写失败共用的 catch。

## Round 1

- Diff: working tree vs HEAD（6 个修改 + 2 个未跟踪：`plugins/dsh/cordis.patch.yml`、任务目录）
- Reviewer: specrune-check（子代理，fresh round 1）
- Candidate: green
- Findings: F1, F2, F3, F4, F5, F6, F7（详见上方 `## Findings`）
- New: F1, F2, F3, F4, F5, F6, F7
- Verified: none（首轮）
- Notes:

  没有 blocker/major；5 条验收的运行时证据齐全（验收 5 的面板截图待主会话）。

  - **检查结果**：`node --test plugins/dsh/test/` → 100 pass / 0 fail；implement.md 两条 `node -e` 校验通过（patch 恰好 5 个 id：`specrune`、`specrune-subagent-implement`、`specrune-subagent-check`、`specrune-subagent-research`、`specrune-panel`）；`npm pack --dry-run` 含 `cordis.patch.yml`。
  - **tarball**：`plugins/dsh/specrune-dsh-host-0.1.0.tgz` 建于最后一次 `src/install.mjs` 修改之后（16:31 vs 16:30）；包内 `package.json` 有 `dsh.bundle.patch`，patch sha 与工作树一致，`src/install.mjs` 与工作树逐字一致。
  - **desktop 状态**：`~/.dsh/profiles/desktop/package.json` 的 `dsh.profile.bundles` 含 `specrune-dsh-host` 一次；`cordis.patch.yml` 无 specrune 行；`node_modules/specrune-dsh-host`、`specrune-panel` 链接指向 `~/.dsh/specrune`；中立 `package.json` 有 `dsh.bundle`，中立 patch 与仓库逐字一致；旧装配备份 `*.bak-pre-bundle-20261113` 仍在。用仓库安装器跑 `status --json`：`installed true`，`bundle {selected:true, staleBlock:false}`，`links linked`。
  - **loader 级**：模拟 dsh-app-boot 的 `resolveBundleDir`（安装锚优先、profile 锚兜底）：app 安装锚（`/Applications/DSH NEXT.app/Contents/Resources/app/package.json`）下没有 specrune-dsh-host，解析落到 profile 锚 → `node_modules/specrune-dsh-host` → 中立目录，`dsh.bundle.patch` 指向的文件存在且 5 行；app.asar 里含同一套 bundle 代码字符串（`dsh.bundle.patch must be a file path or a list of file paths`、`cannot resolve profile bundle`）。
  - **环境注意**：全局 `/opt/homebrew/lib/node_modules/specrune-dsh-host@0.9.4` 没有 `dsh.bundle`，会被 `dsh` CLI 的安装锚优先命中，`dsh --profile <p> --dump-config` 打印 `skipping profile bundle "specrune-dsh-host": … declares no dsh.bundle`。Electron app 的锚里没有 specrune，所以 desktop 面板路径不受影响；`web`/`desktop1`/`desktop2` 在 PRD 里本就 out of scope。别把 CLI dump 当验收 5 的证据。
  - **5 条行只有一个来源**：仓库内除 `plugins/dsh/cordis.patch.yml` 与 `package.test.mjs` 的字面量外，没有第二处声明（`grep specrune-subagent-implement` 只命中这两处）。
  - **额外改动**：`.gitignore` 忽略 tarball、README 重写，都在本任务语义内，无越界。
  - **回归面**：中立目录布局只多一个 `cordis.patch.yml`；技能发现链接用例全绿；`managedBlock()`/`spliceManagedBlock()`/`panelMountLines` 删除后无代码引用（`grep` 只剩 `status` 字段名 `managedBlock`、`managedBlockState` 变量与注释）。
- Verdict: **green**（主会话）。本轮 check 只写 `review.md`，未改代码/规范，属有效 fresh round；无 blocker/major，7 条 finding 全为 minor/nit 且已记为 deferred。
- Next: 收尾前把 F1（规范）、F2（面板 README）、F3（卸载对坏 manifest 的降级）、F6（多余 export）一并修掉，F4 的取舍写进 design.md，F7 的安装输出与面板截图归档；修完再跑一轮 fresh check（Round 2）确认。

## Round 2

- Diff: working tree vs HEAD（9 个修改 + 2 个未跟踪：`plugins/dsh/cordis.patch.yml`、任务目录）
- Reviewer: specrune-check（子代理，fresh round 2）
- Candidate: green
- Findings: F8、F9、F10、F11（新）；F5 维持 deferred
- Verified: F1、F2、F3、F4、F6、F7
- Round 1 结论: F1–F4、F6、F7 已 closed（本轮 verified）；F5 仍 deferred（nit，按设计保留）；无 Round 1 finding 仍 open/fixed。
- Notes:

  本轮只写 `review.md`，未改代码、规范、任务工件或模板。

  - **测试**：`node --test plugins/dsh/test/` → **101 pass / 0 fail**（Round 1 为 100，新增 F3 用例 1 条）；`node --check plugins/dsh/src/install.mjs` 通过。
  - **规范校验**：`specrune specs --check` → 通过（无悬空引用、无孤儿规范文件，56 文件 / 56 条文档示例）。
  - **验收 1**：`package.json` 的 `dsh.bundle.patch` 指向同目录 patch；patch 恰好 1 条 `insert`、5 个 id（`specrune`、`specrune-subagent-{implement,check,research}`、`specrune-panel`），provider/toolName/maxDepth 与旧块一致；`package.test.mjs:104` 锁住。tarball 内也含该文件且 sha 与工作树一致。
  - **验收 2**：临时 HOME 手工 `install --home <tmp> --profile work` → `profiles/work/package.json` 的 `dsh.profile.bundles` 为 `["specrune-dsh-host"]`，目录里没有 `cordis.patch.yml`；连跑第二次仍只有一个条目（幂等）。摘要打印 `组合包: 已登记`。
  - **验收 3**：迁移用例（`install.test.mjs:391` 起）断言块首尾标记与块内 specrune 行全部消失、块外用户内容逐字保留、bundle 追加在既有 `@deepseek-ai/dsh-base` 之后、再跑不改写 patch。实现顺序为 `mergeOwnedConfig` 先 `scrubProfileBlock` 再 `selectBundle`；「登记失败时块也已摘掉」用例（`:447`）锁住该顺序。
  - **验收 4**：uninstall 用例覆盖 bundle 取消、块摘除、两条 node_modules 链接移除、中立目录删除、用户条目保留；坏 manifest 场景临时 HOME 手工复跑：退 0、stderr 告警、stdout `组合包: 未取消（manifest 不可读） / 旧受管块: removed`（单行可解析）、manifest 原样保留、块已摘、中立目录已删。install 路径遇坏 manifest 仍退 1 并保留原文件（`install.test.mjs:467`），只有 uninstall 降级。
  - **验收 5**：`evidence/panel-5-components.png` 显示 `specrune-dsh-host v0.1.0`「包含的组件 共 5 个 · 5 运行中」、代码来源 `link:/Users/Dae/.dsh/specrune`；`evidence/install-output.txt` 记录 install 输出；真 desktop 只读 `status --json` → `installed=true`、`bundle.selected=true`、`staleBlock=false`、`links {host:linked,panel:linked}`，profile patch 无 specrune 行，中立目录 `package.json` 带 `dsh.bundle` 且 patch 与仓库逐字一致。tarball 自身时效见 F9（install 路径行为未变）。
  - **F3 覆盖强度**：`installer-core.mjs:1699` 直接调用 `scrubOwnedConfig`、无外层 try/catch，`uninstallExtra`（`:1730`）在其后；去掉 `install.mjs:768-772` 的 try/catch，坏 manifest 会抛到 bin 的顶层 catch（`plugins/dsh/bin/specrune-dsh.mjs:10`）→ 退 1、无摘要、`uninstallExtra` 不执行。新用例断言退 0 + 摘要 + 中立目录已删，因此确实会因缺少 try/catch 而失败。
  - **文档准确性**：`subagents.md` 的宿主接线段、`dsh-host.md:44`、`plugins/dsh/README.md`、`panel/README.md` 均已按组合包层描述，没有「受管块仍是现役机制」或虚构行为；残留的交叉引用悬空记为 F8。`dsh-host.md:44-45` 的括注「旧装配写进 profile 受管块，现为组合包 patch」读起来像在说 `customSkillDirs` 曾落过块（实际从未采用），措辞略有歧义但不算错误断言，仅记录。
  - **无回归**：`bundleSelected` 已非 export 且无外部引用；`managedBlock()`/`spliceManagedBlock()`/`panelMountLines` 删除后无代码引用；`status` 对坏 manifest 仍降级出 JSON（`bundle.selected=false` + 告警）。
- Verdict: **green**（主会话）。本轮 check 只写台账；Round 1 的 F1–F4、F6、F7 已确认闭合，F5 按设计保留。
- Next: 收尾前清掉 F8（悬空交叉引用）、F9（重建 tarball 并用它装一次 desktop）、F10/F11（摘要与标签文案），再跑 fresh Round 3 复核，然后进 Phase 3。

## Round 3

- Diff: working tree vs HEAD（9 个修改 + 2 个未跟踪：`plugins/dsh/cordis.patch.yml`、任务目录）；R2 之后新增的改动只有 F8 的规范段、F10/F11 的摘要与标签，以及重建的 tarball 与证据
- Reviewer: specrune-check（子代理，fresh round 3）
- Candidate: green
- Findings: 无新增 blocker/major/minor/nit
- Verified: F8、F9、F10、F11（本轮）；F1–F4、F6、F7 已于 R2 verified；F5 维持 deferred（nit）
- Round 1/2 结论: 所有 finding 均 terminal（verified/deferred），无 open/fixed
- Notes:

  本轮只写 `review.md`，未改代码、规范、任务工件或模板。临时 HOME 手工验证会经安装器写全局 `~/.agents/skills/.specrune-managed.json` 的 dsh extras 根（安装器既有行为），已还原为 `/Users/Dae/.dsh/skills`；属机器状态，不是任务工件。

  - **测试**：`node --test plugins/dsh/test/` → **101 pass / 0 fail**；`node --check plugins/dsh/src/install.mjs` 通过。
  - **规范**：`specrune specs --check` → 通过（56 文件 / 56 条文档示例，无悬空引用）。
  - **验收 1**：`package.json:22-26` 的 `dsh.bundle.patch` 指向同目录 `cordis.patch.yml`；patch 恰好 1 条 `insert`、5 个 id（`specrune`、`specrune-subagent-{implement,check,research}`、`specrune-panel`），provider/toolName/maxDepth 与旧块一致；`package.test.mjs:101` 与 `:104-134` 锁住；`npm pack --dry-run` 的 23 个文件含该 patch。
  - **验收 2**：临时 HOME 手工 `install --home <tmp> --profile work` → `profiles/work/package.json` 的 `dsh.profile.bundles` 为 `["specrune-dsh-host"]`，目录里只有 `package.json`/`node_modules`/`pnpm-lock.yaml`，没有 `cordis.patch.yml`；连跑第二次仍是单条、`未变 17`。用例 `install.test.mjs:284`（新建）与 `:365`（幂等）覆盖。
  - **验收 3**：临时 HOME 预置旧受管块（块外有用户条目）后重装 → 块首尾标记与块内 specrune 行全消失、用户条目逐字保留、bundles 追加在 `@deepseek-ai/dsh-base` 之后；再跑不改写 patch。用例 `install.test.mjs:391`（迁移）与 `:447`（先摘块后登记的顺序）覆盖。
  - **验收 4**：临时 HOME `uninstall` → bundles 移除本包、块不存在、两条 `node_modules` 链接移除、中立目录删除、状态文件删除，用户 patch 与 manifest 其余字段保留；坏 manifest 场景退 0 + 告警 + 「未取消（manifest 读写失败）」。用例 `install.test.mjs:522` 与 `:1013` 覆盖，整套 101 条全绿。
  - **验收 5**：tarball 见 F9；`evidence/install-output.txt:5,10,11` 有 `profile: desktop（…/package.json）`、`组合包: 已登记`、`旧受管块: absent`；`evidence/panel-5-components.png` 显示 `specrune-dsh-host v0.1.0`「包含的组件 共 5 个 · 5 运行中」、代码来源 `link:/Users/Dae/.dsh/specrune`。真 desktop 只读核对：bundles 含 `specrune-dsh-host` 恰好一次、profile patch `grep specrune` 无命中、两条链接均 `linked`、`status --json` 为 `bundle {selected:true,staleBlock:false}`；loader 入口按 profile `node_modules` → 中立目录解析到 `dsh.bundle.patch`，5 个 id 可读。
  - **tarball 那次运行的 provenance**：`evidence/install-output.txt` 本身不记录安装来源路径。时间线自洽——tarball 18:31:14，状态文件与 pnpm 工作区状态 18:31:48（安装器在 pnpm link 之前写状态），输出文件 18:32:21（pnpm link 之后收尾）；即那次安装紧接 tarball 生成之后，且产出了当前 desktop 状态。我另把解包后的 tarball 装进临时 HOME，得到同形摘要（`新增 17`、`组合包: 已登记`、`旧受管块: absent`），确认「可本地安装的完整包」成立。实现者关于中立目录只有 17 个运行时文件、没有 `src/install.mjs`/`panel/README.md` 的 caveat 属实且无碍：中立目录本就不是整包镜像，tarball↔工作树已逐字比对。
  - **无回归**：R2 之后只动了三处文案/规范与产物；`managedBlock()`/`spliceManagedBlock()`/`panelMountLines` 删除后无引用，`status` 对坏 manifest 仍降级出 JSON，旧块迁移顺序仍由用例锁住。
- Verdict: **green**（主会话）。三轮 fresh check 均为绿；F1–F4、F6–F11 已闭合，F5 按设计保留为 deferred nit。5 条验收在 Round 3 逐条复核有证据，进入收尾。
