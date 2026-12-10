---
status: VERIFIED
sources:
  - path: core/internal/specrune/skillslink.go
    lines: 14-389
  - path: core/internal/specrune/skillsinstall.go
    lines: 37-1315
  - path: core/internal/specrune/managedpaths.go
    lines: 24-72
  - path: core/internal/specrune/updater.go
    lines: 103-131
  - path: core/internal/specrune/updater.go
    lines: 317-357
  - path: core/internal/specrune/templatehash.go
    lines: 47-50
  - path: core/internal/specrune/templatehash.go
    lines: 233-246
  - path: core/internal/specrune/io.go
    lines: 60-107
  - path: core/internal/specrune/assets/embed.go
    lines: 17
  - path: core/internal/specrune/doctor_skills.go
    lines: 86-272
  - path: core/internal/specrune/doctor.go
    lines: 48-90
  - path: core/internal/cli/lifecycle.go
    lines: 187-639
  - path: core/internal/cli/skills.go
    lines: 100-101
  - path: core/internal/cli/doctor.go
    lines: 23-52
  - path: .specrune/spec/cli-commands.md
    lines: 74-141
  - path: .specrune/spec/core/directory-structure.md
    lines: 110-127
  - path: .specrune/spec/cli-contract.md
    lines: 183-187
  - path: .specrune/spec/sessions-memory.md
    lines: 86-91
  - path: .specrune/spec/core/storage-guidelines.md
    lines: 234-262
  - path: .specrune/spec/upgrade-contract.md
    lines: 105-132
  - path: .specrune/spec/guides/skill-docs-package.md
    lines: 44
  - path: .specrune/.gitignore
    lines: 34
  - path: .specrune/tasks/12-10-agent-text-budget-generic/prd.md
    lines: 72-84
  - path: core/internal/specrune/skillsinstall_test.go
    lines: 17-499
  - path: core/internal/specrune/doctor_skills_test.go
    lines: 246-274
  - path: core/internal/cli/skills_test.go
    lines: 127-403
  - path: core/internal/specrune/skillsmigrate_test.go
    lines: 185-190
revision: f81de22c
---

# 技能额外落点的复制回退：为什么不随升级刷新，以及两个修法怎么选

调研方式：只读代码、规范与测试，外加一次只读的 `specrune doctor --json`。没有运行 `specrune update` 或 `specrune skills install`，没有改任何其它文件。行号对应 `revision`（被引用的文件在工作区均无未提交改动）。

## 结论

1. **根因是「副本没有安装基线」。** 清单对额外落点只记一个粗粒度的 `mode`（`core/internal/specrune/skillsinstall.go:48-52`），不记内容哈希、版本或时间。于是 `InstallSkillExtra` 只能把副本和**当前**共享根比，只要有差异就一律判成「已改动的副本」并保留（`core/internal/specrune/skillslink.go:92-100`）——版本落后和用户手改被混成同一种状态。`specrune update` 这边只刷共享根，全程不读清单的 `extras`、不碰额外落点（`core/internal/cli/lifecycle.go:187-619`）。两边叠加：副本一旦以复制形态落下，之后只能靠 `skills install --force` 更新。
2. **推荐 (a) 为主。** 清单为复制形态的落点**逐文件**记录写入时的内容哈希；刷新时逐文件按「当前 == 记录值 → 刷新」「当前 == 目标值 → 只补记录」「其它 → 保留并提示 `--force`」判定。它与共享根已有的判定同构（`skillsinstall.go:575-610`），可重复执行、中断可续，也正好落在契约原文「删除/覆盖只认清单内且哈希匹配的文件」上（`.specrune/spec/cli-commands.md:115-117`）。
3. **(a) 单独不够，要用 (b) 补一次性引导。** 验收 #3 的升级路径（`.specrune/tasks/12-10-agent-text-budget-generic/prd.md:72-74`）从发行版 v0.13.0 写的清单出发，里面没有副本基线，纯 (a) 下第一次 `update` 仍然证明不了副本没被改过。所以把 (b)「覆盖共享根之前的旧共享根快照」降级成**仅在清单没有基线时用一次**的证据，刷新的同时写入基线。(b) 不能当长期机制：证据只活在一次进程的内存里，进程中断或跑过一次就没了；共享根被用户改过时还会误判（附录 A2）。
4. **对本任务的含义。** 只要下游建不了目录链接（`skillslink.go:16-18` 的注释写明 Windows 普通用户默认如此），验收 #3「升级后 `references/prose-audit.md` 落盘、`doctor` 不报技能问题」按现状必然不过。PRD 把「`specrune update` 对用户改过的技能副本的覆盖行为」列为 Out of Scope（`prd.md:84`）；本修复只动**没被用户改过**的副本，不碰那半句，但 PRD 需要补一条需求或拆子任务。

## 1. 额外落点的清单

**文件与 schema**

- 项目清单：`<项目>/.specrune/.state/skills.json`（`ProjectSkillsManifestRel`，`skillsinstall.go:39`）；全局清单：`~/.agents/skills/.specrune-managed.json`（`GlobalSkillsManifestName`，`skillsinstall.go:41`）。
- schema 版本 `SkillsManifestVersion = 1`（`skillsinstall.go:37`）。结构（去掉取值）：

```json
{
  "version": 1,
  "scope": "project",
  "adapters": ["..."],
  "files":  [{"path": ".agents/skills/<skill>/<rel>", "sha256": "<64 hex>"}],
  "extras": [{"adapter": "claude", "root": "<绝对路径>\\.claude\\skills", "mode": "copy"}]
}
```

- `SkillsManifest`（`skillsinstall.go:61-67`）：`version` / `scope` / `adapters` / `files` / `extras`。`files` 是 `SkillsManifestFile{Path, SHA256}`（`:55-58`），**只描述共享根文件**。`SkillsExtra{Adapter, Root, Mode}`（`:48-52`）。
- 本机清单实况（`.specrune/.state/skills.json:136-142`）：`version=1`、`scope=project`、4 个 adapter、`files` 33 条、`extras` 1 条——claude，`root` 是绝对路径（反斜杠），`mode` 为 `copy`。

**安装时记了什么**

- 形态：有，但很粗。一个「adapter + 根」一条，`Mode` 由该根下所有技能的形态汇总（symlink / copy / mixed，`dominantSkillsMode`，`skillsinstall.go:669`；赋值在 `:644`），不落到单个技能。
- 内容哈希：没有。版本：没有。时间：没有。
- 读入时 `normalizeSkillsExtras`（`skillsinstall.go:332`）按 `Adapter` / `Root` / `Mode` 三字段重建结构体（`:340`）——给 `SkillsExtra` 加任何新字段，这里不带上的话读写一轮就丢。

**谁读谁写**

| 命令 | 入口 | 读清单 | 写清单 | 对 `extras` |
|---|---|---|---|---|
| `skills install` | `core/internal/cli/skills.go:100-101` → `InstallSkills`（`skillsinstall.go:477`） | `:492` | `:658-664`（空清单则删文件） | 逐落点逐技能调 `InstallSkillExtra`（`:627`），只写汇总后的 `Mode`（`:644`），整段重建（`:652`） |
| `skills remove` | `RemoveSkills`（`skillsinstall.go:685`） | `:700` | `:801-806` | 删完后随清单改写 |
| `skills status` | `StatusSkills`（`skillsinstall.go:880`） | `:889` | 不写 | 只读；`inspectSkillsExtra`（`:985`）实时探测形态与漂移 |
| `skills migrate` | `MigrateSkills`（`core/internal/specrune/skillsmigrate.go:43`） | 源 `:75`、目标 `:87` | 目标经 `InstallSkills`（`:202`）；源 `:348-352` | 源侧经 `RemoveSkillExtra`（`:281`）删除 |
| `specrune update` | `cmdUpdate`（`core/internal/cli/lifecycle.go:187`） | `:249`、`:253`、`managedpaths.go:65` | `:400`、`:588` → `SyncProjectSkillManifestHashes`（`skillsinstall.go:1250`），只改 `Files[].SHA256` | **不读不写** |
| `specrune doctor` | `Doctor`（`core/internal/specrune/doctor.go:52`）→ `doctorInstalledSkills`（`doctor_skills.go:86`） | `doctor_skills.go:91` | 不写 | 只读；`:257` 逐技能探测 |
| `uninstall` / `ablate` | `core/internal/cli/lifecycle.go:844`、`:1041` → `BuildProjectSkillsRemoval`（`skillsinstall.go:1089`） | `:1091` | 不写 | 只读；`:1136`、`:1154`、`:1175` |
| `init` 预览、双 scope 提示 | `core/internal/specrune/skills_probe.go:25`、`scaffold.go:1150`、`skillsmigrate.go:26`、`:31` | 是 | 不写 | 不看 |

## 2. `specrune update` 的技能刷新路径

入口 `cmdUpdate`（`core/internal/cli/lifecycle.go:187`），与技能相关的步骤依次是：

1. 读模板哈希清单（`:245`）；项目技能清单读不懂就直接中止（`:249`）；把技能清单的 `Files[].SHA256` 并成三向合并的 base（`:253` → `MergeProjectSkillHashes`，`skillsinstall.go:1300`，只取 `Files`，不看 `Extras`）。
2. 组装模板集合（`:288` → `UpdateTemplateSet`，`core/internal/specrune/managedpaths.go:47`）。技能**只在项目清单存在且 `scope=project` 时**才纳入（`:65-68`）；注释明写全局技能「update 永远不碰」（`:64`）。
3. 分类（`:319` / `:321` → `analyzeChanges`，`core/internal/specrune/updater.go:84`）：磁盘与模板逐字节相等 → Unchanged（`:119`）；清单哈希等于当前 → AutoUpdate（`:125-131`）；否则 Conflict。
4. 没有改动时走「已经是最新的」出口（`lifecycle.go:383-415`）：仍会修补模板哈希（`:394`）并同步技能清单的 `Files[].SHA256`（`:400`）。
5. 有改动：先备份（`:437` → `CreateBackup`，`updater.go:344`，只收 `AllManagedDirs()` 即 `.specrune/` 与 `.agents/`，`:349-352`——**不含 `.claude/skills/`**），再写新增（`:488`）、自动更新（`:500`）、按用户选择处理冲突（`:516` 起）；写盘统一走 `writeTemplateFile`（`lifecycle.go:633`）→ `WriteFileAtomic`（`core/internal/specrune/io.go:60`）。
6. 收尾：写版本戳（`:578`）、更新模板哈希（`:583`）、把本次写出的技能文件哈希同步进技能清单（`:588` → `SyncProjectSkillManifestHashes`，`skillsinstall.go:1250`）。

**额外落点：没有任何处理。** `cmdUpdate` 全函数里没有一处引用 `Extras`、`InstallSkillExtra` 或 `InspectSkillInstall`；`update` 的 `--force` 只影响第 5 步的模板冲突（覆盖 / 跳过 / 生成 `.new`），与副本无关。共享根刷完之后，复制形态的副本与共享根必然不一致，`doctor` 随即报「副本漂移」。

## 3. 比较与复制的语义

**`compareSkillCopy(sharedDir, targetDir)`（`skillslink.go:329`）**

- 第一遍走共享根，只看普通文件，目录跳过（`:340`）。副本里缺文件 → 「缺」（`:351`）；副本对应路径是目录或链接 → 「不是普通文件」（`:355`）；内容哈希不同 → 「改」（`:366-367`）。
- 第二遍走副本：共享根没有的文件 → 「多」（`:382-383`）。
- 内容比较用 `ComputeHash`（`core/internal/specrune/templatehash.go:47-50`）：先把 `\r\n` 归一成 `\n` 再 SHA-256。所以**对 CRLF 不敏感**（测试 `TestComputeHashNormalizesCRLF`，`core/internal/specrune/lifecycle_test.go:47`）。
- **敏感的**：BOM（不剥离）、单独的 `\r`、行尾空白、末尾换行、文件集合的增减。**忽略的**：文件权限、时间戳、空目录。
- 它比的是「副本 vs 当前共享根」，没有任何「安装时是什么」的概念。

**`createSkillLinkOrCopy(sharedDir, targetDir)`（`skillslink.go:248`）**

- 先建父目录（`:249`），算相对链接目标（`:252-255`），调用 `skillSymlink`（`:256`）。
- 「建不了链接」的判定只有一条：`os.Symlink` 返回了非空错误（`skillSymlink` 是 `os.Symlink` 的测试接缝，`:30-32`）。不区分错误类型、不预先探测权限、不尝试目录联接。
- 失败即 `copySkillTree`（`:260`）；复制也失败则清掉刚建的目录并报错（`:264-265`）；成功则返回 `copy` 与告警「创建目录链接失败，已回退复制」（`:267-268`）。
- 顺带一个不准的地方：目标是「不存在」且 `--dry-run` 时，直接回报 `symlink`（`skillslink.go:43-46`），而 Windows 上真跑会是 `copy`。

**复制落盘（`copySkillTree`，`skillslink.go:301`）**

- 遍历**磁盘上的共享根**（不是内置资产），逐文件 `WriteFileAtomic`（`:324`）。`WriteFileAtomic`（`io.go:60-107`）是「同目录临时文件 + fsync + `os.Rename` 替换」，**单文件原子**。
- 整棵树不是原子的：中途失败会留下半份副本。首次创建那条路会用 `RemoveAll` 清理（`:264`）；`--force` 重建那条路是先 `os.RemoveAll(targetDir)` 再复制（`:104-107`），复制失败时额外落点整个消失。

## 4. 规范

**先纠正一个前提**：K11 不是技能安装副本的契约。`guides/skill-docs-package.md:44` 的 K11 是「claude / opencode / pi 的每条命令都是薄指针」，讲命令文件形态。相关契约在下面几处（锚点均为 `req:` 引用里用的 id）。

| 页面与行 | 锚点 | 原文要点 |
|---|---|---|
| `.specrune/spec/cli-commands.md:115-117` | `#skills-command-contract`（`:100`） | 「清单是所有权记录：项目 `.specrune/.state/skills.json`，全局 `~/.agents/skills/.specrune-managed.json`。删除/覆盖只认清单内且哈希匹配的文件；用户改过的保留并告警，`--force` 才删/覆盖。清单外文件永不碰。」 |
| `cli-commands.md:118-119` | 同上 | 「额外落点优先目录链接，失败回退真实副本并记录 `mode=symlink\|copy`；DSH 路径由安装器传入，CLI 不猜。」 |
| `cli-commands.md:127-128` | `#skills-migrate-contract`（`:121`） | 「先写目标共享根与额外落点，更新目标清单。」「再删源清单内哈希匹配的文件与额外落点；用户改过的文件保留并告警。」 |
| `cli-commands.md:138-141` | `#skills-disabled-legacy-setup`（`:134`） | 旧 `specrune-spec-bootstrap` 副本：源未改动才删；「用户改过的副本保留并报告（Conflict），直到用户处理」 |
| `cli-commands.md:204-206` | `#delete-known-limits`（`:198`） | 「新安装模型把该根作为 Claude 额外落点，链接优先、复制回退」 |
| `.specrune/spec/core/directory-structure.md:113-118` | `#skills-landing`（`:110`） | scope × sharedRoot × 额外落点 × 清单的落点表 |
| `directory-structure.md:120-121` | 同上 | `.agents/` 是受管根但永不由清理流程删除；「删除面只认清单登记且哈希匹配的具体文件」「两份清单都是所有权记录，清单外文件永不碰」 |
| `directory-structure.md:122` | 同上 | 「`update` 只在项目技能清单存在且 `scope=project` 时把 `.agents/skills` 纳入模板集合；全局技能由 `skills install` 或插件升级更新，`update` 不动。」 |
| `.specrune/spec/cli-contract.md:183-187` | — | 同 `cli-commands.md:115-117`，另加：旧项目没有技能清单时 `.template-hashes.json` 的同名条目是兼容基线；覆盖用户改动前备份为 `<文件名>.bak` |
| `.specrune/spec/core/storage-guidelines.md:234-238` | `#template-manifest-format` | 模板内容有 hash 登记，update 靠它做三向合并；新增落盘文件必须登记进清单 |
| `storage-guidelines.md:240-262` | `#manifest-read-states` | 清单读取三态；update 在清单不可用时不得产生 `ChangeUserDeleted` |
| `.specrune/spec/upgrade-contract.md:105-108`、`:131-132` | `#auto-update-contract`、`#auto-update-actions` | 自动跟随只覆盖项目骨架与宿主插件，「不新增 CLI 命令，不改 `update` / `doctor` 主流程」；项目骨架以 `update --yes` 运行，「非交互下冲突跳过……保持『安全自动』」 |

规范里**没有**任何一句规定「update 要不要刷新额外落点的副本」：`cli-commands.md:118` 只要求记录形态；「用户改过的保留」是对**删除/覆盖**的约束，对「没改过的副本要不要跟进」没有表态。也就是说修这个缺口不违反现有条文，但补完之后应当把新规则写进 `#skills-command-contract` 与 `#skills-landing`。

**`sessions-memory.md:90` 的上下文**

`### 磁盘格式未变 {#journal-read-disk-format}`（`.specrune/spec/sessions-memory.md:86-91`）原文：

> `Next Steps` 的渲染代码早已存在，本节只让命令开始传值，落盘形态不变；`index.md` 的摘要表**不改**——改它是磁盘格式变更（fork 直读），且对注入零帮助（摘要从记录正文解析）。模板哈希**有意不刷新**：同批手改安装副本会让哈希记录陈旧，而 `update --yes` 会连带重写本节不涉及的文档，代价不对等。

- 「哈希记录」指 `.specrune/.template-hashes.json` 里的模板哈希条目（`templatehash.go:15-27`、`:30`）——它是 update 三向合并的 base。那一节讲的是会话记录 / `Next Steps` 的模板，与技能副本无关；具体哪个模板文件本段没点名，这里不猜。
- 「安装副本」指已经落到 `.specrune/` 下的那份模板文件。手改它而不改模板源，清单里的哈希就与磁盘对不上，update 会把它判成冲突。
- 这句话恰好说明了同一件事的两面：**没有基线就分不清「模板升级」和「用户改过」**。技能副本现在是连「陈旧的哈希记录」都没有。
- 可复用的哈希机制已经齐备：`ComputeHash`（`templatehash.go:47-50`）、清单里的 `SkillsManifestFile.SHA256`（`skillsinstall.go:55-58`）、共享根的三向判定（`skillsinstall.go:575-610`）、update 写完后同步清单的入口（`SyncProjectSkillManifestHashes`，`:1250`）。额外落点是唯一没有接上这套机制的受管落点。

## 5. `specrune doctor`

- 调用链：`Doctor`（`core/internal/specrune/doctor.go:52`）→ `:90` `doctorInstalledSkills`（`core/internal/specrune/doctor_skills.go:86`）→ `:91` 读项目清单 → `:98` `doctorSkillsManifest(repoRoot, projectManifest, SharedSkillDir, res)`（全局清单在 `:113`）→ `:257` `InspectSkillInstall(shared, target)`。
- 输出分三档（`doctor_skills.go:261-269`，文案前缀 `"%s: 额外落点 %s（adapter %s）不可用: %s"`）：
  - 副本与共享根不一致（mode 为 copy）→ **Warning**，细节为 `副本漂移: 缺 …; 改 …`（`skillslink.go:157`）；
  - 链接指向别处 → **Warning**；
  - 目标不存在（`skillslink.go:139-140`）、链接失效（`:147-148`）、不是目录或链接（`:159`）→ **Error**。
- 共享根文件哈希与清单不符 → Warning「副本哈希漂移（用户改动或版本不一致）」（`doctor_skills.go:247-248`）；清单里的文件缺失 → Error（`:234-235`）。
- 退出码（`core/internal/cli/doctor.go:47-50`）：有 Error 为 1，只有 Warning 为 0（`DoctorResult.OK`，`doctor.go:48`）。
- 现场实测（2026-12-10 12:08，本地构建 v0.13.0-15-gc9980ae2，只读）：`specrune doctor --json` 退出 1，`ok=false`，11 条 Error，全是 `<项目>\.claude\skills\<skill>: 额外落点 …（adapter claude）不可用: 不存在`；另有 5 条 Warning，其中 4 条与技能有关（1 条 frontmatter 漂移、3 条共享根哈希漂移，对应本任务工作区里改过的三个技能文件）。也就是说调研时 `.claude/` 目录并不存在，而清单仍记着 copy 落点——成因未核实（第 6 节）。

## 6. 现场观察与未核实项

- **`.claude/` 不存在而清单仍记 copy 落点**（12:05–12:06 两次确认，12:08 doctor 报 11 条「不存在」Error）。成因未核实；本会话没有执行任何删除或安装命令。
- **卸载 / `skills remove` 对落后副本的残留**：由 `skillslink.go:215-216` 与 `skillsinstall.go:1194-1196` 的代码推出（都拿当前内置资产比对），未实测。
- **用 Windows 目录联接代替符号链接**可以绕开权限问题，但本报告没有做实验，不作为结论。
- `skillslink.go:14-21` 的注释写「Windows 普通用户默认无创建符号链接权限」，与用户实测的 11 条回退告警一致；本报告没有单独验证权限本身。

## 附录

### A1. 现有测试（实现前的代码地图）

| 关注点 | 测试 | 位置 |
|---|---|---|
| 建不了链接 → 复制回退（数据层） | `TestInstallSkillExtraFallsBackToCopy` | `core/internal/specrune/skillsinstall_test.go:367` |
| 悬空链接重建（无权限时 Skip） | `TestInstallSkillExtraRebuildsDanglingLink` | `skillsinstall_test.go:407` |
| `InspectSkillInstall` 识别悬空链接 | `TestInspectSkillInstallDetectsDanglingLinkToShared` | `skillsinstall_test.go:486` |
| 回退副本 + doctor 的漂移 / 失效链接分档 | `TestDoctorInstalledSkillsCopyDriftAndDanglingLink` | `core/internal/specrune/doctor_skills_test.go:246` |
| CLI 形态：symlink 或 copy 二选一，`status` 回显 | `TestSkillsClaudeExtraModeIsSymlinkOrCopy` | `core/internal/cli/skills_test.go:127` |
| update 写出技能后同步清单哈希 | `TestUpdateRefreshesProjectSkillManifest` | `core/internal/cli/skills_test.go:344` |
| 无项目清单时 update 不建 `.agents` | `TestUpdateSkipsSkillsWithoutProjectManifest` | `core/internal/cli/skills_test.go:326` |
| 模板集合只在项目清单存在时纳入技能 | `TestUpdateTemplateSetSkipsSkillsWithoutProjectManifest` | `core/internal/specrune/assets_install_test.go:144` |
| 清单哈希作为 update 的合并基线 | `TestMergeProjectSkillHashesFeedsUpdateBaseline` | `skillsinstall_test.go:469` |
| 共享根：没改则升级 / 改过则保留 | `TestInstallSkillsUpdatesUnmodifiedOutdatedFile` / `TestInstallSkillsKeepsUserModifiedFile` | `skillsinstall_test.go:168` / `:233` |
| 迁移时的复制回退 | `TestMigrateSkillsClaudeFallbackCopy` | `core/internal/specrune/skillsmigrate_test.go:185` |
| 哈希对 CRLF 不敏感 | `TestComputeHashNormalizesCRLF` | `core/internal/specrune/lifecycle_test.go:47` |

**怎么模拟「建不了链接」**：替换测试接缝 `skillSymlink`（`skillslink.go:30-32`）——`skillsinstall_test.go:384-386`、`doctor_skills_test.go:250-252`、`skillsmigrate_test.go:188-190` 都是 `skillSymlink = func(...) error { return errors.New("no symlink privilege") }` 配 `t.Cleanup` 还原。不注入时测试两种形态都接受（`skills_test.go:127`）。doctor 那条用例（`doctor_skills_test.go:258` 往 `.claude/skills/specrune-next/SKILL.md` 写入 `custom`，`:269` 断言 Warning 含「副本漂移」）就是用「用户手改」制造漂移的，没有「版本落后」的用例。

**清单读写的夹具**：`skillsinstall_test.go:17`（`skillsTestHome`）、`:25`（`skillsTestProject`）；`core/internal/cli/skills_test.go:17`（`isolateSkillsHome`）、`:25`（`newSkillsApp`）、`:37`（`seedProjectSkills`，用 opencode 装项目技能）、`:48`（`runSkillsJSON`）。直接改清单再落盘的写法见 `skills_test.go:344` 起（`LoadSkillsManifest` → 改 `SHA256` → `SaveSkillsManifest`）。

**缺口**：没有任何测试同时跑 `cmdUpdate` 并布置复制形态的 claude 额外落点。按函数体扫描 `core/internal/**/*_test.go`，唯一同时出现 `cmdUpdate` 与 `.claude` 的是 `TestUpdateCleansBootstrapAfterRename`（`core/internal/cli/lifecycle_test.go:636`），测的是旧 `specrune-spec-bootstrap` 副本的迁移清理。也没有测试断言「`update` 之后副本与共享根一致」。

### A2. 两个候选修法的评估

| 对比项 | (a) 清单记录副本哈希 | (b) 覆盖前取旧共享根快照 |
|---|---|---|
| 证据来源 | 清单里的逐文件哈希，持久 | 本次进程内存里的旧共享根，一次性 |
| 清单 schema 变更 | `SkillsExtra` 加可选字段（建议 `files: [{path, sha256}]`，`path` 相对于 `root`），`omitempty`；**不升 `version`** | 无 |
| 旧清单迁移 | 没有字段 = 没有基线 = 维持现状（保留并提示），不会误覆盖；可叠加 (b) 做一次性引导来补基线 | 不涉及 |
| CRLF / autocrlf | 用 `ComputeHash` 计算 → 与换行形态无关 | 比较也必须走 `ComputeHash`（`compareSkillCopy` 已如此，`skillslink.go:366`），不能用 `updater.go:119` 那种逐字节相等 |
| 用户手改的保护 | 成立，逐文件：哈希不等即保留并告警；副本里多出来的文件永不删 | 成立，但会**误判**：共享根某文件被用户改过（update 判冲突不覆盖）时，快照里是改过的内容，与没动过的旧副本不等 → 该副本永远落后 |
| 写到一半中断 | 逐文件原子写，清单最后原子保存。重跑时「已是新内容」的文件走「当前 == 目标值 → 补记录」，「还是旧内容」的走「当前 == 记录值 → 刷新」，自然收敛 | 共享根已覆盖、副本未刷新时中断 → 旧快照消失，重跑无证据，副本永久停留在「已改动」 |
| 能否复用到删除面 | 能：`RemoveSkillExtra`（`skillslink.go:188-216`）与 `BuildProjectSkillsRemoval`（`skillsinstall.go:1175` 起、`:1194-1196`）现在拿**当前内置资产**比对，落后版本的副本会被当成用户改动保留（代码推导，未实测）；改成「等于记录值即可删」即可解决 | 不能 |
| 适用范围 | `skills install` 两个 scope 都覆盖；`update` 只对 `scope=project`（规范约束） | 同左 |

补充两点 CRLF 的事实：内置技能是 `//go:embed skills/**` 的原始字节（`core/internal/specrune/assets/embed.go:17`），仓库根没有 `.gitattributes`；本机 WSL git 与 Windows git 的 `core.autocrlf` 都是 `false`，抽查的技能文件索引与工作区都是 LF、0 个 CR。下游若用 `autocrlf=true` 提交了 `.claude/skills`，检出后是 CRLF，只要两边都走 `ComputeHash` 就不影响判定。BOM、单独 `\r`、行尾空白会让哈希变化，方向是「当成用户改过 → 保留」，安全。

**推荐：(a) 为主，(b) 只当没有基线时的一次性引导。** 理由按重要程度：

1. PRD 的覆盖行要求「`skills install` 与 `specrune update` 可重复执行」。(b) 的证据只能用一次，中断即失效，不满足这条；(a) 天然可续。
2. (b) 对「共享根被用户改过」的场景会误判，把没动过的副本永久落下。
3. (a) 让副本和共享根遵守同一句契约（「覆盖只认清单内且哈希匹配的文件」），`doctor` / `status` / 删除面都能复用这份记录；(b) 的证据不在清单里，当长期机制与契约措辞不一致。
4. 纯 (a) 修不了验收 #3 的升级路径，所以需要 (b) 补一刀：**清单对该副本没有基线时**，用「本次覆盖共享根之前读到的旧内容」作证据，副本逐文件等于旧内容且没有多余文件才视为未改，刷新后立即写入基线。快照要在 `InstallSkills` 写共享根之前（`skillsinstall.go:530` 之前）和 `cmdUpdate` 写模板之前（`core/internal/cli/lifecycle.go:486` 之前）各取一次。

**这个机会只有一次。** 如果带新逻辑的 CLI 第一次运行之前，共享根已经被别的方式刷新（本机现在就是：共享根已是新内容、`.claude/` 不存在），旧快照已不存在，两个候选都无法自愈，只能重跑 `skills install --adapter claude --scope project`（目标不存在时走新建，`skillslink.go:43-52`；本次调研未执行）。

**实现时必须守住的规则**

- 刷新内容取**磁盘上的共享根**（链接形态下宿主看到的也是它），不取内置资产；共享根某文件被用户改过且被 update 保留时，副本跟着它。
- 逐文件，不做 `RemoveAll` + 重拷（`skillslink.go:104-107` 那条路失败会让落点整个消失）。
- 副本里用户删掉的文件不复活（与 update 对共享根的 `ChangeUserDeleted` 一致，`updater.go:103-106`）；用户加的文件不动。
- 只在 `scope=project` 时由 `update` 触发；写 `.claude/skills` 之前做 `withinPath` / `AssertSafeManagedPath` 校验（`BuildProjectSkillsRemoval` 在 `skillsinstall.go:1136` 已有同款）。
- `--dry-run` 只报计划；`--yes` / 自动升级路径下只在有基线证据时自动刷新。

**大概要改的文件**

- `core/internal/specrune/skillsinstall.go`：`SkillsExtra` 加字段（`:48-52`）；`normalizeSkillsExtras` 带上新字段（`:340`）；`InstallSkills` 在写共享根前取快照、额外落点循环传入并收回基线（`:620-655`）；新增供 update 调用的刷新入口（可仿 `SyncProjectSkillManifestHashes`，`:1250`）。
- `core/internal/specrune/skillslink.go`：`InstallSkillExtra` 增加基线参数（`:38`），复制分支改成三向判定（`:92-112`），`createSkillLinkOrCopy` 返回逐文件哈希（`:248-268`）；`InspectSkillInstall`（`:134`）可区分「落后」与「被改」；删除面改用记录值（`:188-216`）为可选。
- `core/internal/cli/lifecycle.go`：`cmdUpdate` 写共享根前取快照（`:486` 之前），收尾处（`:583-588` 之后）刷新副本；「已经是最新的」出口（`:383-415`）也要跑一次以便续跑；汇总加一行。
- `core/internal/specrune/skillsinstall.go:1175-1210`（`BuildProjectSkillsRemoval`）与 `skillsmigrate.go:281` 的删除授权，可选。
- 规范：`.specrune/spec/cli-commands.md:115-119`、`.specrune/spec/core/directory-structure.md:110-127`；PRD 补需求。
- 不要升 `SkillsManifestVersion`：`LoadSkillsManifest` 对不认识的版本直接报错（`skillsinstall.go:286-288`），而 `update` 遇到读不懂的技能清单会中止（`core/internal/cli/lifecycle.go:249`）。旧 CLI 读新清单会忽略未知字段、重存时丢弃（`:340` 重建结构体），退化为现在的保守行为，不丢数据。

**新增测试点**

1. 复制回退 + 共享根升级 + 基线未变 → `update` 后副本与共享根一致，基线更新（project scope）。
2. 复制回退 + 用户改了副本里一个文件 → 该文件保留并告警，其余文件照刷。
3. 用户删了副本里一个文件 → 不复活，告警；用户加的文件 → 不动。
4. 无基线的旧清单（v0.13.0 形态）+ 覆盖前快照一致 → 引导刷新并写入基线（验收 #3 的升级路径）。
5. 无基线 + 快照不可得 → 保留并提示 `skills install --force`，不误覆盖。
6. 写到一半中断后重跑 → 收敛。
7. `scope=global` → `update` 不碰额外落点。
8. `--dry-run` 不写盘，计划里列出将刷新的副本文件。
9. 副本被 git 改成 CRLF → 仍判未改。
10. 清单往返：新字段经 Load / Save 不丢；无字段的旧清单可读。
11. `skills install`（不带 `--force`）对未改的副本同样刷新。
12. `doctor`：刷新后不再报副本问题；「落后」与「被改」文案可区分。

**让两者都绕不开的既有约束**

- `update` 永远不碰全局 scope（`managedpaths.go:64`、`directory-structure.md:122`）→ `~/.claude/skills` 的副本只能靠 `skills install` 路径修。
- 清单是机器本地文件：`.state/` 在 `.specrune/.gitignore:34`，也不进模板清单（`templatehash.go:244`）→ 基线不随仓库走；新 clone 没有清单，`update` 根本不纳入技能（`managedpaths.go:65-66`），下游升级必须经过 `skills install`（宿主安装器会调，`cli-commands.md:78`）。
- `.claude/skills` 不在受管目录（`AllManagedDirs`，`managedpaths.go:24`）→ 不在 `CreateBackup` 的范围（`updater.go:349-352`），刷新它没有备份兜底，只能靠逐文件原子写。
- PRD Out of Scope（`prd.md:84`）不含「未改过的副本」，但也没有需求覆盖它；验收 #3 依赖它。
- `--json` 稳定字段只能加不能改（`cli-commands.md:112-114`）。
- `upgrade-contract.md:107-108` 的「不改 `update` / `doctor` 主流程」是自动跟随那一节的边界声明，不是禁止本修复；但自动升级用 `update --yes` 运行（`:131-132`），新逻辑必须在那条路径上安全。

**需要主会话定的两处策略**（我的建议附后）

1. 一个技能里只有部分文件被改时，逐文件刷新其余文件，还是整个技能保留？建议逐文件：与共享根一致，且可续跑。
2. 是否接受「无基线时用旧共享根快照引导」？建议接受，但在规范里写成一次性引导并写明证据来源，避免它变成长期机制。
