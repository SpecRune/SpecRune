# 设计：退役技能清理机制化

## 架构与边界

三块，边界清楚：

1. **退役登记簿**（新文件 `core/internal/trellis/retiredskills.go`）
   唯一职责：记录「哪些技能曾经分发过、从哪个版本起不再分发、它当时的文件正文」。
   不含任何逻辑，不读盘。

2. **条目生成器**（`manifestprune.go` 内 `retiredSkillSweeps` / `retiredSkillDeletes`）
   唯一职责：把登记簿 + 当前 `assets.Skills()` 换算成 `MigrationItem`。
   判定「是否退役」只看一处事实：资产里有没有同名技能。

3. **既有分类与执行**（`ClassifySafeFileDeletes` / `ExecuteSafeFileDeletes`）
   一行不改。白名单、受保护路径、`update.skip`、空目录收尾全部复用。

## 数据流与契约

```
assets.Skills()  ──┐
                   ├─→ retiredSkillSweeps()  ─→ retiredSkillDeletes()  ─→ AllMigrations()
retiredSkills    ──┘         (退役判定)              (双根 × 逐文件)              │
                                                                                ↓
                                                        ClassifySafeFileDeletes（全量，无需 --migrate）
                                                                                ↓
                                                        ExecuteSafeFileDeletes  ─→ RemoveHash ─→ CleanupEmptyDirs
```

登记簿条目结构：

```go
type retiredSkillSource struct {
    Skill   string            // 技能目录名
    Version string            // 第一个不再分发它的版本
    Reason  string            // 给用户看的删除理由
    Files   map[string]string // 相对技能目录的 POSIX 路径 → 退役时的正文
}
```

哈希在生成条目时就地 `ComputeHash(Files[rel])` 算出，不落盘、不缓存。
`Files` 的另一用途是回答「这个技能当时有几个文件」——逐文件条目才能让
`CleanupEmptyDirs` 在删完后把空技能目录收掉。

## 关键决定

### 1. 登记簿存正文，不存哈希

删除时点的正文是退役技能**唯一**的历史形态——它不会再随工具演进。存正文意味着
删技能时只需要把旧目录的内容搬进登记簿一次，不需要抄十六进制串。抄串的错误不会
在编译期暴露，只会在用户机器上表现为「清理静默失效」——正是本次问题的成因。

### 2. 退役判定读资产，不读盘

盘上一个 `.agents/skills/specrune-start/SKILL.md` 是「工具留下的退役残留」还是
「用户自己写的同名技能」，内容上无法区分。唯一可靠的事实是：
**当前版本的资产表里没有它**。再叠加哈希白名单，删掉的只能是逐字等于退役源的副本，
用户自己写的同名技能哈希必然不同，会落到 `skip-modified`。

### 3. 同批退役的技能，剔除其更名条目

`MigrationRename` 与 safe-file-delete 对同一路径的语义相反：
- 更名：把旧路径搬到新路径；
- 删除：旧路径和新路径都必须消失。

6.7 的更名条目（`specrune-check` → `specrune-review`）与退役条目今天不重叠。
但如果将来一个技能「改名后又被删除」，改名会先把旧目录搬到新名，删除条目只认
新名——用户手改过的旧目录（`dirSafeToReplace` 判冲突后整体保留）就永远漏删。

处理：生成 `AllMigrations()` 时，凡 `From` 恰好等于 `<技能根>/<退役技能名>` 的
更名条目直接剔除。判据是精确相等，不做前缀匹配——更名条目可能指向 `.pi/agents/`
下的子代理文件，前缀匹配会误伤。

### 4. 版本取登记簿值，不取构建版本

`task build` 的 `VERSION` 来自 `git describe --tags`，两次 tag 之间是
`v0.6.6-26-g98948c1` 这种串。这个串进不得登记簿：
- safe-file-delete 本就不进版本区间（`MigrationsForVersion` 显式跳过），
  所以它不影响删除是否发生；
- 但它会以 `MigrationItem.Version` 的形式出现在诊断与未来源区间判定里，
  一旦写错无法回改（条目是历史的）。

因此 `Version` 只能是人工写定、且等于某个真实 tag 的字符串。删技能的当次发布
若还没打 tag，就填「下一个要发的版本号」——它表达的语义是「从这一版起不再分发」。

## 兼容与迁移

- 已发布的 12 条 channel 条目与 6 条 0.6.7 条目：`From`、`Version`、`Reason`
  全部保持不变。登记簿接管后，`specrune-start` / `specrune-session-insight`
  的文件集与哈希必须与手写表逐字节等价——这是守护测试的断言之一。
- `AllMigrations()` 的条目**顺序**会变（退役条目从表尾移到改名条目之后、channel
  条目之前）。顺序不参与任何判据：分类是全量的，执行只对 rename 排序。
  但为降低 review 噪声，实现时把退役条目仍排在 channel 之后。

## 回滚

- 撤回单个技能：把技能目录加回 `assets/skills/`，条目自动失效，R7 的守护测试
  同时保证登记簿里那条不再产出条目。已删的文件靠 update 的备份目录恢复。
- 撤回整个机制：删掉 `retiredskills.go` 与两个生成函数，`AllMigrations()` 回到
  手写表形态——但已发布条目的清理语义会丢失，不推荐。

## 备选方案

- **只在 manifestprune.go 里补这一次的删除条目**：最小改动，但下一次删技能
  同样的遗漏会再发生一次，机制问题原样保留。用户已明确否决。
- **登记簿只存哈希、文件清单另立一表**（今天的两表结构）：表现形态就是现有代码，
  每删一个技能要新增 1 行文件清单 + N 行哈希，且两表必须手工对齐。放弃。
- **运行时扫描 `.agents/skills` 下所有不在资产里的目录，逐字节对所有历史发布做过
  比对**：需要内置全部历史版本的资产快照，二进制体积与维护成本都不可接受，
  且「用户自己写的技能」与「退役残留」在内容上仍可能重名。放弃。
- **把退化条目交给 `collectUndistributed` 的 orphan 报告自动清理**：那个通道只
  报告不删除（`updater.go:159` 明确写了原因），让它自动删会立刻越过「用户改动
  保护」这条边界。放弃。
