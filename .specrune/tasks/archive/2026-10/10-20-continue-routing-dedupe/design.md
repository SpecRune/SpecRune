# design: 合并 continue 命令与技能的两份路由文本

## 架构与边界

路由权威从命令层挪到技能层，命令退化为手势入口：

| 落点 | 改前 | 改后 |
|---|---|---|
| `assets/skills/specrune-continue/SKILL.md` | 九行状态表 + Phase rules | **整张表 + 去编号说明 + Phase rules**（权威） |
| `assets/commands/continue.md` | 同一张表（措辞略异） | 加载技能的一句话 + 取号指引 |

选择技能侧的理由是一条已验证事实：`/specrune-continue` 是用户手势，模型不能执行命令；
只有技能能被 description 自动触发、被模型读取。命令侧持有权威等于让模型在「任务已绑定
但用户没敲命令」时无路可走。

## 数据流与契约

```
用户敲 /specrune-continue ──> commands/continue.md ──> 指向 skill（一句话）
模型自动匹配 description   ──> skills/specrune-continue/SKILL.md ──> 判据（唯一一份）
```

两条入口都收敛到同一份判据。命令正文不再复述状态分支，因此不会与技能漂移。

**去编号说明的落点**：`--step` 对不存在编号返回空且退出 0、`native`/`tdd` 分歧——
这段是这条路由的回归护栏，随权威一起进技能正文。命令侧保留取号命令本身
（`specrune context --mode phase`），因为它是**动作**而非判据。

## 兼容性 / 迁移

- 用户敲 `/specrune-continue` 的体验变化：从「直接看到路由表」变成「一句话 + 加载技能」。
  可接受：命令的实际受益者是模型，用户不需要读表。
- 安装副本：`.pi/prompts/specrune-continue.md`、`.opencode/commands/specrune/continue.md`、
  `.claude/commands/specrune-continue.md`（若存在）都由 CLI 生成，本任务不手写。
- 闸门迁移：三条读命令正文的断言改读技能正文。

## 取舍与风险

| 风险 | 处置 |
|---|---|
| 改测试读取面被当成「放松断言」 | 断言字面量一条不减，只换数据源；diff 里可逐条对照 |
| 技能正文本已带 Phase rules，命令侧也有——移入后重复 | 只保留技能侧一份，命令侧删除 |
| 命令侧删表后，用户看不到分支 | 命令正文明确写「表在技能里」，并提供加载指引 |

## 回滚

两个文件的正文互转 + 三条测试的读取面。`git revert` 单个 commit 即可，
无磁盘格式、无 CLI 参数变化。

## 备选方案

- **命令持有权威**：现有闸门一条不用改，但模型无法主动执行命令，与
  `commands/start.md` 刚确立的「权威在 skill」直接矛盾，等于把同一条错误复制到第二处。
  否决。
- **构建期从一份源生成两份正文**：彻底消灭漂移，但引入新的生成步骤、嵌入源与生成物
  的同步闸门、以及 `specrune update` 的模板哈希语义变化。对一个 57 行文档而言，代价
  远大于收益。否决。
- **交叉引用相对路径**（技能里写 `../commands/continue.md`）：技能目录是独立分发单元，
  与命令目录在 Pi / OpenCode / Claude 下相对位置各不相同，路径必不可移植。否决。
