# Implement — PR#112 修评审意见

> 回填说明：实现与 Round 1 评审后补（四件套齐全检查发现）。勾选依据是实际执行记录与可复现命令。

## 前置检查

- [x] 分支 `feat/dsh-specrune-goal`，与远程同步（HEAD=33205e9c，落后 0）
- [x] 基线：`npm --prefix plugins/dsh test` → 149/149
- [x] 确认改动面：package.json + install.mjs + 2 个测试 + Taskfile + 工件对齐 + docs

## 实施清单

- [x] **R1（阻断1a）** `package.json` 的 `files` 加 `skills`（不带 `cordis.patch.yml`，那是 PR#110）
- [x] **R2（阻断1b）** `install.mjs` 933 → 1174 行，从主线搬入 9 个 skills 函数
      （`skillTemplateFiles` / `pluginSkillLinks` / `hasMarkdown` / `normalizeLinkPath` /
      `linkTargetsOurSkills` / `linkSkillOrWarn` / `linkPluginSkills` / `pruneStaleSkillLinks` /
      `unlinkPluginSkills`）及 install/uninstall/status 三路径调用点；
      `uninstallExtra` 先摘链接再删中立目录
- [x] **R3（阻断2）** `11-12/prd.md` 的 Goal/R1a/R7/R8/D1/D2 全对齐「无命令 + 发现链接」，5 条验收勾选
- [x] **R4（重要3）** `Taskfile.yml` 的 `plugins:test` 加 goal-host-contract（另补 volatile-context）
- [x] **R5（重要4）** `11-12/review.md` 末尾追加「后续修正」——F15 命令面作废、
      `11-12-dsh-plugin-skill-discovery` 与 `dsh-host.md` 不在本 PR 范围
- [x] **R6（重要5）** `11-15` 三处：AC7 行数 429→440、implement 两条勾选、task.json branch
- [x] **R7（次要）** e2e 报告 Round 1 green→red；3 份 docs 加「本机路径不可复现」说明
- [x] **inline F1** `11-12/design.md` 去命令时代：组件表、数据流、人类确认轮段、`:33` 措辞
- [x] **新增测试** `install.test.mjs` +14 条（建链/幂等/用户同名保留/junction 回退/
      悬空清理/dry-run/卸载摘链/EACCES 等）；`package.test.mjs` +files 断言 +技能正文闸门

## 验证命令与结果

```bash
npm --prefix plugins/dsh test                  # tests 164 / pass 164 / fail 0（基线 149 + 15 新）
npm pack --dry-run（plugins/dsh）              # 22 files，含 skills/specrune-goal/SKILL.md（26.1kB）
specrune specs --check                         # 通过，无悬空引用
node --check plugins/dsh/src/install.mjs       # OK
cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1   # ok
```

**端到端 install 实测**（check 做的）：临时 HOME 跑 install → 技能落盘、相对链接建立、
经链接可读正文、`status --json` 报 ok、uninstall 后链接摘净无悬空。

**变异验证**（check 做的 4 个）：`files` 去 skills / 删建链调用 / 删 `skillTemplateFiles` /
删卸载摘链——全部被抓。

## 收尾

- [x] 四件套齐全（本文件即补的 implement.md）
- [ ] commit + push `feat/dsh-specrune-goal`
- [ ] `session record` → `task finish` → `task archive`
- [ ] 归档父任务 `11-16-dsh-pr-review-fixes`

## 风险 / 回滚

- 搬入的 9 个函数与主线逐字一致（check 已核），未引入组合包登记。
- Windows junction 分支未在真机跑（CI 只有 ubuntu，主线同样）。
- 回滚：`git revert` 单提交。
