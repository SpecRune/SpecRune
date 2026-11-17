# Design — DSH 命令在 global-only 安装下丢失技能正文

## 架构与边界

改动集中在一个纯函数 + 它的报错文案 + 测试：

| 位置 | 改动 |
|---|---|
| `plugins/dsh/plugin.js` | `readSkillBody` 从「单路径」改成「有序路径列表」，逐个试 |
| `plugins/dsh/plugin.js` 命令 handler | 报错文案点名两个位置 |
| `plugins/dsh/test/package.test.mjs`（或新建） | 回归测试：假 HOME + 项目无 `.agents` |
| `.specrune/spec/dsh-host.md` 等 | 同步受影响的句子 |

**不动**：DSH 宿主侧、安装器落点策略、`/specrune-goal` 的发现链接链路。

## 数据流

```
用户敲 /specrune-next
  → 命令 handler（plugin.js）
  → root = repoRootFor(session)              // 向上找 .specrune/workflow.md
  → readSkillBody(root, "specrune-next")
       ① {root}/.agents/skills/specrune-next/SKILL.md      ← 项目（优先）
       ② {homedir()}/.agents/skills/specrune-next/SKILL.md  ← 全局（本次新增）
     → 命中第一个存在的，读正文并剥 frontmatter
  → 无命中 → 报错，文案点名 ①② 两个位置
```

## 契约

- **顺序固定**：项目 → 全局。项目里刻意放一份同名技能必须能覆盖全局（用户可定制）。
- **函数签名不变**：`readSkillBody(root, skill)` 仍是内部函数；新增 `skillPaths(root, skill)`
  导出给测试直接断言顺序（避免测试去 mock 文件系统）。
- **`root === undefined` 语义不变**：没找到 `.specrune/` 时仍报「需要 SpecRune 项目」，
  不去查全局（没有项目上下文时命令本来就不该跑）。
- **测试必须假 HOME**：`homedir()` 在测试里被替换，否则干净 CI runner 上必然红。

## 备选方案

| 方案 | 做法 | 为什么选/不选 |
|---|---|---|
| **A. 有序路径列表（采用）** | `skillPaths()` 返回 `[项目, 全局]`，`readSkillBody` 逐个 `existsSync` | 顺序显式、可单测、零副作用；与 CLI 实际写入位置一致 |
| B. 只查全局 | 直接 `~/.agents/skills/` | 会丢掉「项目内可覆盖」的能力，且与其它宿主（有项目级安装）不一致 |
| C. 用 `specrune skills` CLI 解析 | 调 CLI 问路径 | 每条命令都起子进程，慢且要处理 CLI 缺失；纯路径拼接就够 |
| D. 把技能复制进项目 `.agents/` | 安装时同时落项目 | 改动面大（安装器 + 卸载清理 + 漂移），且 DSH 只支持 global scope 是宿主的既定行为 |
| E. 改 DSH 发现根 | 让宿主扫插件目录 | 宿主侧改动，不在本仓库控制范围 |

采用 A。B 会退化能力，C 过重，D/E 超出本任务边界。

## 风险与回滚

| 风险 | 处置 |
|---|---|
| 全局优先会盖掉项目定制 | 顺序固定为项目优先，并有测试锁 |
| 测试依赖真实 HOME → CI 红 | 用假 HOME（`t.Setenv`/临时目录），不读真实 `~/.agents` |
| `homedir()` 在某些环境返回空 | 拼路径前判空，空则只查项目档 |
| 报错文案变化影响既有断言 | 先 grep 现有断言，一起更新 |
| 回滚 | `git revert` 单提交 |
