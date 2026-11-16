# Implement — PR#110 修评审意见

> 回填说明：实现与两轮评审后补（新技能的四件套齐全检查发现的）。勾选依据是实际执行记录与可复现命令。

## 前置检查

- [x] 分支 `fix/dsh-plugin-bundle-spec`，已同步远程（`8f418e04`，含上游删 evidence 的提交）
- [x] 基线：`npm --prefix plugins/dsh test` → 118/118
- [x] 确认改动面：`subagents.md` + `install.mjs` + `11-13/{check,implement}.jsonl`

## 实施清单

- [x] **R1（F1 major）规范漂移**：`subagents.md` 接线方式改成组合包登记；受管块降为迁移职责；
      去掉 README 手工删除指引的引用；冒烟核对项改成核对 `dsh.profile.bundles`
- [x] **R2（F2 minor）dry-run 文案**：`deselectBundle` 返回 `planned-removal`；
      `BUNDLE_ACTIONS` 补「将取消登记」；`selectBundle` 的 `planned` 保持不变
- [x] **R3（F3 minor）摘要路径**：uninstall 侧改用 `profileManifestPath(targets)`，与 install 一致
- [x] **R4（F4 minor）悬空引用**：`11-13/check.jsonl` 的 `dsh-host.md` → `subagents.md`
- [x] **fix 轮 F1 major**：补 `uninstall --dry-run` 回归测试（`install.test.mjs:835`），
      断言含「将取消登记」/ 不含「将登记」/ 不写盘（manifest 逐字、bundles、状态文件、中立目录、pnpm log）
- [x] **fix 轮 F2 minor**：`11-13/implement.jsonl` 同样改指 `subagents.md`
- [x] **fix 轮 F3 minor**：`check.jsonl` 的 reason 去掉失据的「技能发现链接」
- [x] **fix 轮 F5 nit**：本任务 `task.json` 的 branch 改为 `fix/dsh-plugin-bundle-spec`

## 验证命令与结果

```bash
npm --prefix plugins/dsh test     # tests 119 / pass 119 / fail 0（基线 118 → 119）
specrune specs --check            # 通过，无悬空引用
node --check plugins/dsh/src/install.mjs   # OK
```

**变异验证**（证明新测试有牙齿）：
- 变异 A：`deselectBundle` 改回 `"planned"` → 新用例变红，输出「组合包: 将登记」
- 变异 B：删掉 `"planned-removal": "将取消登记"` 映射键 → 新用例变红，输出「组合包: 未登记」
- 变异 C（check 补做）：把 install 侧 `planned` 也改成「将取消登记」→ 119 全绿，暴露 install 摘要无断言（记 F7 minor，deferred）

## 收尾

- [x] 四件套齐全（本文件即补的 implement.md）
- [ ] commit + push `fix/dsh-plugin-bundle-spec`
- [ ] `session record` → `task finish` → `task archive`

## 风险 / 回滚

- 规范改动不影响行为；`BUNDLE_ACTIONS` 加键无其它调用点依赖 `planned` 字面值（check 已核）。
- 回滚：`git revert` 单提交。
