# Design — PR#112 修评审意见

## 架构与边界

改动集中在「让技能可达」这条链路上：

| 层 | 文件 | 改动 |
|---|---|---|
| 打包 | `plugins/dsh/package.json` | `files` 加 `skills` |
| 安装 | `plugins/dsh/src/install.mjs` | 搬入 skills 落盘 + 发现链接（9 个函数及其调用点） |
| 闸门 | `Taskfile.yml` | `plugins:test` 加 goal-host-contract |
| 工件 | `11-12`、`11-15` 的 prd/review/task.json | 对齐决定与事实 |

**不动** `SKILL.md` 正文（已评审通过）、不动 `plugin.js`（无命令是设计）。

## 数据流（改造后）

```
npm pack（plugins/dsh）
  → files 含 skills → 包内带 skills/specrune-goal/SKILL.md
specrune-dsh install
  → skillTemplateFiles() 把包内 skills/ 复制到 <中立目录>/skills/
  → linkPluginSkills() 在 <DSH_HOME>/skills/<name> 建相对 symlink
       → 指向 ../specrune/skills/<name>（中立目录）
  → DSH 的 skill-filesystem.roots() 扫 <DSH_HOME>/skills → 发现技能
  → 模型可通过自然语言触发（description 里有触发词）
specrune-dsh uninstall
  → unlinkPluginSkills() 先摘链接
  → 再删中立目录（反序会留悬空链接）
```

## 契约

- **链接用相对路径**：`<home>/skills/<name>` → `../specrune/skills/<name>`。
  真源仍是中立目录；用副本会在升级时留第二份 drift 的内容。
- **只摘/只清指向本中立目录的链接**：用户自建的同名链接、CLI 技能链接不动。
- **卸载顺序：先摘链接再删中立目录**（反序留悬空）。

## 备选方案

| 方案 | 为什么选/不选 |
|---|---|
| **A. 发现链接（采用）** | 主线已实现且经评审；保持 `SKILL.md` 的「无命令」设计；自然语言触发是设计意图。 |
| B. 加回 `/specrune-goal` 命令 | 评审列为备选。但命令注入是 `skill-invocation`，`create_goal` 需要人类轮——SKILL.md 正文专门解释了为什么不要命令。加回来要与正文改口，改动更大。 |
| C. 只删 description 的自然语言触发承诺 | 评审说「在接通前删掉」。但接通（方案 A）已可用，删承诺等于降低能力，不选。 |

## 风险与回滚

| 风险 | 处置 |
|---|---|
| 搬主线代码带进不属于本 PR 的东西（组合包登记等） | 只搬 skills 相关函数与其调用点，搬完 `git diff` 核对 |
| symlink 在 Windows 上建不了 | 主线已有 junction 回退；照搬 |
| 卸载漏摘链接留悬空 | 搬入 `unlinkPluginSkills` 并在测试里覆盖 |
| 回滚 | `git revert` 单提交 |
