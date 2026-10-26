# 实现清单：退役技能清理机制化

## 改前必读

- `core/internal/trellis/manifestprune.go:169` `AllMigrations()`：三类条目的拼装点
- `core/internal/trellis/manifestprune.go:249` 现有手写表 `retiredSkillFiles` / `retiredSkillHashes`
- `core/internal/trellis/updater.go:631` `ClassifySafeFileDeletes`（本任务不改）
- `core/internal/trellis/assets/embed.go:73` `assets.Skills()`
- `core/internal/trellis/manifestprune_safedelete_test.go` A 层：条目形状断言
- `core/internal/trellis/workflow_consistency_test.go`：safe-delete 条目数断言

## 顺序

1. **取退役正文**：从 `git show 9a1fd48^:core/internal/trellis/assets/skills/<名>/...`
   取出 `specrune-start`（1 个文件）与 `specrune-session-insight`（2 个文件）的正文。
   → 验证：正文放进登记簿后，`ComputeHash` 与现有手写哈希逐条相等
   （`37ae5e38…` / `b9c99d9d…` / `9d25b581…`）。这一步是硬门禁——
   不相等说明取错了版本或换行被改动。

2. **新建登记簿** `core/internal/trellis/retiredskills.go`：
   `retiredSkills []retiredSkillSource`，两条记录，`Version` 均为 `0.6.7`，
   `Reason` 沿用现有条目文案（已发布条目的文案不重写）。
   → 验证：`go build ./...` 通过。

3. **改 `AllMigrations()`**：
   - 新增 `retiredSkillSweeps()`：`assets.Skills()` 建 live 集合，登记簿里不在其中的
     即为退役。
   - 新增 `retiredSkillDeletes(sweeps)`：`channelSkillRoots` × 每个退役技能的文件，
     `AllowedHashes` 用 `ComputeHash(正文)` 现算。
   - 在 `base` 组装后剔除 `From` 精确等于 `<技能根>/<退役技能名>` 的条目。
   - 产出顺序：`renames` → `channelSkillDeletes()` → `retiredSkillDeletes()`，
     与今天一致，避免无意义的 diff 噪声。
   - 删除 `retiredSkillFiles` / `retiredSkillHashes` 两张手写表。
   → 验证：`go test ./internal/trellis/ -run 'SafeDelete|Prune'`

4. **对齐既有断言**：`manifestprune_safedelete_test.go` 与
   `workflow_consistency_test.go` 里写死的条目数（6 / 18）与 `Version` 白名单
   要跟着生成逻辑改；断言点从「数表」改成「查 `AllMigrations()` 的结果」。
   → 验证：`go test ./internal/trellis/`

5. **新增守护测试**（`manifestprune_safedelete_test.go` 内）：
   - 登记簿与资产双向一致：登记簿里出现的技能不得同时存在于 `assets.Skills()`；
     已知退役名单必须都在 `AllMigrations()` 的 safe-file-delete 里。
   - 撤回语义：临时把某退役技能名塞进 live 集合（用测试内构造的 sweeps 而非改全局），
     断言不产出条目。
   - 更名剔除：给一个 `From = ".agents/skills/<退役名>"` 的 `MigrationRename` 用例，
     断言 `AllMigrations()` 不含它。
   → 验证：`go test ./internal/trellis/ -run RetiredSkill -v`

6. **端到端演练**（本仓库）：手工在临时目录里造一个装了 `specrune-start/SKILL.md`
   的项目，跑 `specrune update -y`，确认文件消失、目录被收掉；
   把内容改一个字节再跑，确认保留且输出 `? …（已改动，跳过）`。
   → 验证：两次运行的 stdout 各截一段作为记录。

7. **全量**：`task test`、`task lint`。
   → 验证：全绿。

8. **本仓 self-update**：`task build` 后用新二进制跑 `specrune update -y`，
   确认 `.specrune/.template-hashes.json` 变动只来自预期路径。

## 风险点与回滚

| 位置 | 风险 | 回滚 |
|---|---|---|
| 登记簿正文换行 | 仓库检出为 CRLF 时 `ComputeHash` 已归一，不会错；但若正文里混入 BOM 会算错 | 第 1 步的哈希门禁直接拦住 |
| 剔除逻辑用前缀匹配 | 会误删 `.pi/agents/specrune-check.md` 这类不相关条目 | 必须精确相等，代码 review 盯这一点 |
| 条目数断言 | 改断言时容易顺手放宽到「>=」 | 断言必须精确等值 |
| `Version` 填构建版本 | 污染历史条目且无法回改 | review 时确认是字面量 |

## 启动前检查

- 当前分支 `master`，`git status` 只有本任务目录未跟踪。
- 本地仓库没有 `.pi/skills`（已确认），因此 `.pi/skills` 根的条目在本仓演练中
  只会走 `skip-missing`——演练只看 `.agents/skills` 根。
