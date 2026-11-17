# Implement — DSH 命令在 global-only 安装下丢失技能正文

> 说明：本任务先验证了本地 master 已有的修复（`2f2e16d8`），随后把同一修复**手写重做**到
> 从 upstream 分出的 `fix/dsh-skill-body-upstream` 分支（因为 `2f2e16d8` 是混合提交、夹带
> #112 的「三档」结构，不能直接 cherry-pick 到上游）。

## 前置检查

- [x] 确认 bug 真实存在：官方 0.10.1 的 `readSkillBody` 只查 `{项目}/.agents/skills/`，
      `specrune init` 不建 `.agents/`，DSH 技能装在 `~/.agents/skills`（global）
- [x] 卸载干净 → 装官方 0.10.1 → 实测三个命令路径全落空（证据见 prd Confirmed Facts）

## 验证（对照本地 master 的既有修复）

- [x] 本地 master 的 `skillPaths()` 两档（项目→全局）行为正确：项目无 .agents 命中全局、项目优先
- [x] `package.test.mjs` 已有假 HOME 测试
- [x] 发现 `.specrune/spec/subagents.md:385` 旧断言「三路径读同一 .agents/skills」→ 已修正为「项目→全局两档」

## 手写上游修复（`fix/dsh-skill-body-upstream`，从 upstream/master 分出）

- [x] `plugins/dsh/plugin.js`：新增模块级 `export const skillPaths(root, skill)` = `[项目, 全局]`
- [x] `readSkillBody` 改成 `skillPaths(...).find(p => existsSync(p))`
- [x] 报错文案改成「两处都不存在或缺 frontmatter：{skillPaths().join("、")}」
- [x] 修两处「三条路径读同一文件」的旧注释
- [x] `plugins/dsh/test/package.test.mjs`：加 3 条回归测试（路径顺序 / 假 HOME 命中全局 / 项目优先）

## 验证命令与结果

```bash
npm --prefix plugins/dsh test                 # 191 pass / 0 fail（含 3 条新用例）
specrune specs --check                        # 通过
node --check plugins/dsh/plugin.js            # OK
go test ./internal/specrune/ -run TestSpecCheckGateIsGreen   # ok
```

**变异验证**：删掉 `skillPaths` 的全局档 → 2 条测试转红；恢复后 191 全绿。
**端到端**：假 HOME 有 `~/.agents/skills/specrune-next/SKILL.md` + 假项目无 `.agents/`
→ 命中全局档、能读出正文。

## 收尾

- [x] 四件套齐全（本文件即补的 implement.md）
- [ ] commit 修复 + 任务归档到 `fix/dsh-skill-body-upstream`
- [ ] `session record` → `task finish` → `task archive`
- [ ] （征得用户同意后）push 分支 + 开 PR 到 SpecRune/SpecRune

## 风险 / 回滚

- 两档顺序固定「项目→全局」，有测试锁。
- 测试用假 HOME，不依赖真实 `~/.agents`，干净 CI runner 可跑。
- 回滚：`git revert` 单提交。
