# Implement — PR#111 修评审意见

> 回填说明：实现与 Round 1 评审后补（四件套齐全检查发现）。勾选依据是实际执行记录与可复现命令。

## 前置检查

- [x] 分支 `fix/panel-wizard-clone-create-v2`，与远程同步（HEAD=b606cd67，落后 0）
- [x] 基线：`npm --prefix plugins/dsh test` → 123/123
- [x] 确认改动面：`index.js` + `dsh-panel-state.md` + 新测试 + `11-14/prd.md` 措辞

## 实施清单

- [x] **R1（阻断1）** clone 失败分支补 `ok:false` + `error`（含 git 退出码与 stderr 摘要）；
      `client.js` 未动（判定 `r.ok === false || r.error` 本就正确）
- [x] **R2（阻断2）** `dsh-panel-state.md` 68 → 145 行，从主线搬入三节
      （`#wizard-chain` / `#panel-deploy-to-runtime` / `#panel-git-timeout`）；
      搬完逐条核对与本分支代码一致
- [x] **R3（建议3）** 新增 `plugins/dsh/panel/test/clone-route.test.mjs`（4 条）：
      唯一新增 / 多新增报错 / clone 失败锁 R1 / 零新增文案锁 R4
- [x] **R4（建议4）** 零新增 500 文案补「目录可能已 clone」
- [x] **R5** `11-14/prd.md` 两处「真 git E2E 见 Round 1/2」措辞改成与事实一致
- [x] **inline 修复 1**：deploy 节两处主线私有引用（`deploy-drift.test.mjs` 路径、
      `quality-guidelines#deploy-verify-not-just-green` 锚点）改成通用说法——本分支没有那两样
- [x] **inline 修复 2（F1）**：deploy 节的 `req:injection-chain#subagent-skill-guard` 引用
      改成自足表述——本分支 injection-chain 没有「永远走安装器」那句

## 验证命令与结果

```bash
npm --prefix plugins/dsh test                    # tests 127 / pass 127 / fail 0（基线 123 + 4 新）
specrune specs --check                           # 通过，无悬空引用
node --check plugins/dsh/panel/lib/index.js      # OK
cd core && go test ./internal/specrune/ -run TestSpecCheckGateIsGreen -count=1   # ok
```

**变异验证**：把 clone 失败分支改回 `{ exitCode, out, err }` → `clone-route.test.mjs` 第 3 条转红
（`ok` 期望 `false` 得 `undefined`）；恢复后 sha256 一致。

## 收尾

- [x] 四件套齐全（本文件即补的 implement.md）
- [ ] commit + push `fix/panel-wizard-clone-create-v2`
- [ ] `session record` → `task finish` → `task archive`

## 风险 / 回滚

- 补 `ok:false` 改变失败时前端行为（原来静默继续，现在抛错）——这正是要修的。
- 规范从主线搬，已去掉两处主线私有引用（deploy-drift 路径、quality-guidelines 锚点）。
- 回滚：`git revert` 单提交。
