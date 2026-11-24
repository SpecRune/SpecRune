# Implement — SpecRune 面板任务时间显示与排序口径统一

> 依据 `prd.md` 与 `design.md`。每步完成且验证通过后才勾选 `[x]`；验证失败保持未勾。

## 预启动检查

- [x] 任务已 `specrune task start`（planning → in_progress），当前绑定本任务。
- [x] `git status` 确认工作树只有本任务目录；改动完成后 `node --test plugins/dsh/panel/test/*.test.mjs` 全绿。
- [x] 记录运行时副本改造前 hash，并在部署后比对（见步骤 4）。

## 步骤 1：纯函数与排序

- [x] 在 `client.js` 加 `#region task-time-pure` 区间：`taskTimeDay`、`taskTimeDate`、`taskTimeLabel`、`taskTimeTip`、`taskTimeValue`、`compareTaskTime`。
- [x] 替换 `ProjectExpand` 的 `stampOf` / `timeOf` / `byTime` / `byTimeForArchive`：活跃用 `createdAt`，归档用 `completedAt || createdAt`；同日期按 `dir` 升序固定；无时间 `NaN` 恒排最后。
- [x] 归档组仍按 `archiveMonth` 分组/排序，组内用 `compareTaskTime(..., true, ...)`。

验证：

```bash
node --check plugins/dsh/panel/lib/client.js
```

## 步骤 2：行渲染与文案

- [x] `taskRow` 的 `sp-stamp`：活跃显示 `创建 YYYY-MM-DD`；归档显示 `创建 YYYY-MM-DD · 完成 YYYY-MM-DD`（完成缺失显示 `完成 —`）。
- [x] tooltip：活跃 `创建于 …`；归档 `创建于 …；完成于 …`；任务行不再出现 `建立` / `归档/最后写入` / 目录时间。
- [x] 排序按钮 tooltip 补充"活跃按创建日期、归档按完成日期"；归档组头 tooltip 补充"按归档月份分组，组内按完成日期排序"。

验证：

```bash
node --check plugins/dsh/panel/lib/client.js
```

## 步骤 3：测试用例

- [x] 在 `plugins/dsh/panel/test/source.test.mjs` 末尾追加 `#region task-time-pure` 提取与用例：活跃/归档取值、completedAt 缺失与非法值回退、无时间排最后、升降序、同日稳定序、归档双日期标签、born/at 不参与任务时间。

验证：

```bash
node --test plugins/dsh/panel/test/source.test.mjs
node --test plugins/dsh/panel/test/package.test.mjs plugins/dsh/panel/test/source.test.mjs
```

## 步骤 4：部署与 GUI 验收

- [x] 同步开发源到全局包：`cp plugins/dsh/panel/lib/client.js "$(npm root -g)/specrune-dsh-host/panel/lib/client.js"`。
- [x] 运行 `specrune-dsh install --force`（更新 1 项，`panel/lib/client.js: 正常`）。
- [x] `diff -q plugins/dsh/panel/lib/client.js ~/.dsh/specrune/panel/lib/client.js` 无差异（逐字节；三层 SHA-256 均为 `c37279f99e4d53c77909c3795967f0f20074d91268a72950cc3ff563f9ca8162`）。
- [ ] 重启/刷新 DSH 后人工验收：活跃任务行只有创建日期、归档行创建 + 完成两个日期；排序与显示一致；详情页与列表同源；归档组内无跨月/同秒乱序。

验证：

```bash
shasum -a 256 plugins/dsh/panel/lib/client.js "$(npm root -g)/specrune-dsh-host/panel/lib/client.js" ~/.dsh/specrune/panel/lib/client.js
```

## 验证汇总

- [x] `node --test plugins/dsh/panel/test/*.test.mjs` 全绿（98 pass / 0 fail）。
- [ ] `task plugins:test`（如本机 task 可用）绿——唯一失败为 `plugins/opencode/test/install.test.mjs` 的 `/private/var` 前缀差异，与本 diff 无关（评审已单独复现）。
- [x] `git diff --stat` 只含预期文件（`plugins/dsh/panel/lib/client.js` / `plugins/dsh/panel/test/source.test.mjs` + 任务目录）。

## 风险文件 / 回滚点

- `plugins/dsh/panel/lib/client.js`：单文件产品改动，回滚 `git checkout -- plugins/dsh/panel/lib/client.js`，随后重跑部署链。
- `plugins/dsh/panel/test/source.test.mjs`：只在末尾追加用例，回滚 `git checkout -- plugins/dsh/panel/test/source.test.mjs`。
- 运行时副本：回退时把旧版全局包同步回去并 `specrune-dsh install --force`，不要手工 cp 到中立目录（绕过 manifest）。
