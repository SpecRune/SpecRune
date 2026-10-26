# 退役技能清理机制化

## Goal

把「删掉一个技能之后，存量项目里的残留在下次 update 被清掉」从一件靠人手抄哈希的事，
变成一件靠删除目录就自动完成的事。

价值：`specrune update` 之后项目里的技能面永远等于当前版本分发的技能面。此前
（v0.6.7 删 specrune-start / specrune-session-insight）的清理条目是一张手写的
冻结哈希表，抄错或漏写不会报错，只会让残留悄悄活下来——正是本次用户报的问题。

## Confirmed Facts

- `AllMigrations()`（`core/internal/trellis/manifestprune.go:169`）手工拼三类条目：
  文件/目录更名、`channelSkillDeletes()`（12 条，0.1.2）、`retiredSkillDeletes()`
  （6 条，0.6.7）。后者依赖两张手写表 `retiredSkillFiles` / `retiredSkillHashes`
  （`manifestprune.go:249-269`）。
- 手写哈希是 `ComputeHash` 的产物（CRLF→LF 后 SHA256）。这两个技能的哈希
  本次已用电算复核，与历史提交 `9a1fd48` 中的记录一致，条目本身没错。
- safe-file-delete 不经过 `--migrate`：`cmdUpdate` 在 `core/internal/cli/lifecycle.go:277`
  直接用 `AllMigrations()` 全量分类，无需版本区间，也不需要开关。
  版本号只影响 `MigrationsForVersion`（`updater.go:1058`）的区间判定，而该函数
  明确跳过 safe-file-delete（`updater.go:1071`）。
- **更名条目会与删除条目互相打架**：`.agents/skills/specrune-check` →
  `.agents/skills/specrune-review` 是 0.6.7 的 `MigrationRename`。若同批版本里某技能
  「既更名又删除」，改名会把它搬到新名，而删除条目只认新名，用户手改过的旧目录
  因此漏删。今天不冲突（check 是更名，start/session-insight 是删除），但机制化之后
  这个耦合会被放大。
- 迁移源缺失时分类器静默 Skip（`updater.go:493`），这是 `update` 对本地仓库
  显示「已经是最新的」却仍可能残留旧路径的常见原因；不是删除条目本身的缺陷。
- `ClassifySafeFileDeletes`（`updater.go:631`）的执行顺序是：当前模板仍拥有 →
  不删；文件缺失 → `skip-missing`；受保护路径 → `skip-protected`；`update.skip`
  命中 → `skip-update-skip`；哈希不命中 → `skip-modified`（保留并逐条报）。
  **哈希白名单是唯一的安全边界**，它不依赖版本区间。
- 两个技能根都要覆盖：`.agents/skills`（当前）与 `.pi/skills`（0.1.1 之前的历史根），
  由 `channelSkillRoots`（`manifestprune.go:312`）统一给出。
- 嵌入资产的唯一事实来源是 `assets.Skills()`（`core/internal/trellis/assets/embed.go:73`），
  它遍历 `//go:embed skills/**`，因此「当前分发了哪些技能」在运行时可直接判定。

## Requirements

- R1 退役登记：一个技能是否有资格被清理，由「当前嵌入资产里没有同名技能」自动
  判定；不得再依赖一张手抄的哈希表。
- R2 哈希来源：删除白名单的哈希来自**删除那一刻**的嵌入源内容，而不是运行时读取
  磁盘或人工抄写；登记簿本身保存退役版本的文件正文。
- R3 双根覆盖：每个退役技能在 `.agents/skills` 与 `.pi/skills` 两个根下都生成条目。
- R4 用户改动保护不变：内容与退役源不一致的副本必须保留，并在 update 输出里
  逐条报告「已改动，跳过」。
- R5 版本区间正确：退役条目的 `Version` 必须填「第一个不再分发它的版本」，
  绝不能取构建时的 `git describe`——后者在两次 tag 之间会输出 `v0.6.6-26-g…`
  这类串，落进登记簿就成了永久污染。
- R6 不与更名打架：同一批退役的技能，其历史 `MigrationRename` 条目必须被剔除，
  否则改名会把旧目录搬走、新名下的删除条目落空。
- R7 可逆：把技能目录加回资产，该技能的删除条目自动失效（不出现在
  `AllMigrations()` 里），不需要额外回滚动作。
- R8 守护测试：登记簿与嵌入资产名单必须双向一致——资产里多出的技能、登记簿里
  漏写的退役技能，任一方向不一致都要让测试失败。

## Acceptance Criteria

- [ ] 新增的退役登记簿（含技能名、退役版本、原因、文件正文）能自动产出与今天
      等价或更强的 safe-file-delete 条目；`specrune update` 在包含旧副本的项目里
      列出并删除这些文件。
- [ ] 未改动的旧副本被删除；改过一个字节的副本保留，并在输出里以
      `? …（已改动，跳过）` 形式逐条出现。
- [ ] `.agents/skills` 与 `.pi/skills` 两个根都有条目，且删完最后一个文件后
      空技能目录被 `CleanupEmptyDirs` 收掉。
- [ ] 任一登记簿技能被重新加入嵌入资产后，`AllMigrations()` 不再为它产出删除条目。
- [ ] 登记簿里出现一个仍在内嵌资产中的技能、或内嵌资产里新增技能却没进登记簿
      （若判定为退役）时，守护测试失败并指出具体技能名。
- [ ] `go test ./...` 与 `task lint` 全绿。

## Out of Scope

- 不改 `.opencode/skills`、`.claude/skills` 等其它历史副本根：当前只登记过
  `channelSkillRoots` 这两个根，扩根需要独立的判据。
- 不处理「技能内容更新而非删除」——那是模板更新的活。
- 不做退役技能的目录级递归删除：`ExecuteSafeFileDeletes` 只认单个文件，逐文件
  列是为了让 `CleanupEmptyDirs` 收尾的前提成立。
- 不修改 `specrune import` 的行为。
- 不把登记簿做成用户可编辑的东西：它是版本内资产，随二进制发布。

## Coverage taxonomy

- **Goal & scope** — covered：`Goal` 与 `Out of Scope` 各列了明确的反面（不改其它
  历史副本根、不做目录级递归、不动 import）。
- **Domain & data** — covered：登记簿字段（技能名 / 退役版本 / 原因 / 文件正文），
  生命周期 = 随二进制发布、只增不减、撤回靠把目录加回资产。
- **Interaction & states** — covered：用户在 `specrune update` 看到的三种状态
  `× / ? / ○` 不变；新增的只是条目来源。
- **Non-functional quality** — covered：哈希在编译期资产的正文上现算，运行时不读
  网络、不读用户目录；成本与今天同量级（每退役文件两条条目）。
- **Integration & dependencies** — covered：与 `MigrationsForVersion`（跳过
  safe-file-delete）、`ClassifySafeFileDeletes`（全量、无需 `--migrate`）、
  `MigrationRename`（同批退役时剔除）三处契约在 R5/R6 里写死。
- **Edge cases & failure handling** — covered：缺失 / 改过 / 受保护 / update.skip
  四个分支由既有分类器处理，本任务只在 R4 与验收标准里锁定「改过必须保留」；
  资产里重新出现的技能由 R7 + 守护测试兜住。
- **Constraints & trade-offs** — covered：唯一实质取舍是「登记簿里存正文」还是
  「存冻结哈希」。存正文的代价是二进制里多几百字节、收益是删技能时不需要抄串；
  已写入 design.md 的备选方案。
- **Completion signals** — covered：六条验收标准全部可观察（文件是否消失、输出里
  是否出现 `? …（已改动，跳过）`、`AllMigrations()` 是否还含该技能、测试是否红）。

## Implicit requirements sweep

- 崩溃不丢数据 —— **applied**：删除前 update 已建备份（`CreateBackup`），
  且哈希白名单意味着只删与退役源逐字一致的文件。
- 敏感/个人数据处理 —— **not-applying**：登记簿只含技能文档正文，无用户数据。
- 权限 —— **not-applying**：复用既有受保护路径判定（`IsProtectedPath`），不新增
  权限面。
- 审计 —— **applied**：每次删除都在 update 输出里逐条列出，改过的条目单独标记；
  条目自带 `Reason`（既有 `MigrationItem.Reason` 契约）。
- 失败时用户看到什么 —— **applied**：改过的副本以 `skip-modified` 出现并保留；
  缺失的条目静默 `skip-missing`（既有语义，避免噪声）。
- 依赖当前行为的一方与兼容承诺 —— **applied**：R5 明确禁止把 `git describe`
  形如 `v0.6.6-26-g…` 的字符串写进登记簿；已发布条目的 `Version` 值不得变化。
- 无障碍/本地化/合规 —— **not-applying**：CLI 内的迁移条目文案，中文与既有
  条目的风格一致即可。

## Open Questions

- 无。
