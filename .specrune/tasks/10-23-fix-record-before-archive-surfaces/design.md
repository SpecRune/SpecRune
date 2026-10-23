# 设计：收尾顺序的全表面补齐

## 架构与边界

一个「顺序」散布在四层表面里，本任务只统一**文本层**，不动实现层：

| 层 | 文件 | 性质 | 本任务动作 |
|---|---|---|---|
| 命令模板 | `core/internal/trellis/assets/commands/finish-work.md` | 单一真相（新建仓库走它） | 不动（`14b02ad` 已正确） |
| 宿主安装副本 | `.pi/prompts/specrune-finish-work.md`、`.opencode/commands/specrune/finish-work.md` | 存量仓库走它 | 不动 |
| 技能 | `core/internal/trellis/assets/skills/specrune-{continue,check}/SKILL.md` | 路由与收尾入口 | 改 |
| 技能安装副本 | `.agents/skills/specrune-{continue,check}/SKILL.md` | 存量走它 | 同批改 |
| 项目规格 | `.specrune/spec/backend/quality-guidelines.md` | PR 前自查依据 | 改 |
| 生成物 | `core/internal/trellis/initbootstrap_prd.go` 的 joiner PRD | `specrune init` 写给用户的任务 | 改 |

## 数据流与契约

不改任何数据结构。契约只有一条，本任务把它显式化：

> **收尾顺序不变量**：在描述「一次会话如何收尾」的受管文本中，
> `session record` 必须出现在 `task archive` 之前；文本若同时给出这两条命令
> 而缺少 record，视为违规。

成因（`14b02ad` 已查清，这里只引用）：记录头 `task:` 靠活跃任务指针解析
（`trellis.ResolveActiveTaskFull`），`task archive` 的语义包含清掉指向该任务的
会话指针；归档在前 → 指针没了 → 记录写出 `task:` 为空，**归档提交照常成功、
退出码 0**，无任何报错。

## 守护的设计

现有 `TestFinishWorkRecordsBeforeArchive` 用三个字符串下标比较，形态是对的，
问题是**样本集是硬编码的三份 finish-work 文本**。扩展方式：

1. 抽出统一的断言函数（`assertRecordsBeforeArchive(t, label, body)`）。
2. 样本集按**表面类别**枚举而非逐个文件列举：finish-work 三份（回归）、
   assets 与 `.agents` 下各两份技能、`quality-guidelines.md`、joiner PRD。
3. 判据二选一，按文本形态区分：
   - **有序列表型**（quality-guidelines、continue 路由表、joiner PRD）：
     record 下标 < archive 下标；
   - **收尾入口型**（check 技能）：只要求指向 `specrune-finish-work`，
     因为它不列顺序，不该被逼着抄一遍。

这一层刻意的取舍：守护只覆盖**已知会漂移的文本**，不做全仓 grep 式扫描。
原因是全仓扫描会把 spec 里「归档会清指针」这类**讨论**误判为顺序声明，
产出大量假阳性，而假阳性会让人把守护整个关掉——比没有守护更坏。

## 兼容与迁移

- 纯文本改动，无格式/协议变更，无迁移。
- `.agents/skills/` 与 assets 逐字节一致：现有 `TestTemplateHashParity` 类
  守护（模板哈希）会因 assets 变更而需要刷新哈希基线，`specrune update` 路径
  自带这一机制，按既有流程走。
- 用户仓库里**已安装**的旧技能副本不会自动变；`specrune update` 才会覆盖。
  本任务不强制用户重装。

## 权衡与回滚

- **不合并四层为一份**：技能是按平台装配的独立产物，强制复用会产生跨平台
  路径耦合；当前重复是浅重复（一行顺序），接受。
- **不在 spec 里新增一层「收尾顺序」契约**：现有
  req:task-lifecycle#terminal-contract 已声明两阶段收尾，本任务只补一句指针
  与守护，避免同一事实写三遍。
- 回滚 = revert 单个提交，无数据影响。

## 备选方案

| 方案 | 否决理由 |
|---|---|
| 只改文本，不加守护 | 这正是本次的成因：`14b02ad` 改了文本却没扩样本集，同样的漏法下次还会发生 |
| 全仓 grep 扫描所有出现 `task archive` 的文本 | 会把「归档清指针」「归档翻 completed」这类**解释性讨论**判为顺序声明，假阳性淹没真信号；守护一旦被视为噪声就会被关掉 |
| 把顺序抽成一个宏/包含片段注入各文件 | 技能、命令、spec、Go 生成物分属四种产物形态（markdown / 代码字符串），没有共享的包含机制；为此新增一层构建期拼接，复杂度远超收益 |
| 在 `workflow.md` 的 Phase 3 步骤里也加 `session record` | Phase 3 是 task 级（`task finish` → 3.4 归档），`session record` 是 session 级；塞进 3.4 会让任务级步骤混入会话级动作，与 req:task-lifecycle#terminal-decision-record 判据 1 已裁决的层级分离相反 |
