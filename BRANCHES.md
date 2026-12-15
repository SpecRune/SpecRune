# 分支说明（本 fork 特有，上游没有）

`52mzd/SpecRune` 是 SpecRune 的 fork。两条工作分支，分工不同。

## `feat/workflow-interface` — 主分支，在这里干活

12-01 起累积的 121 个提交：DSH 宿主适配（`specrune-task` 服务、画布技能）、
规范沉淀、24 个任务的四件套与账本。

**所有新提交都往这里放。**

## `pr/dsh-and-canvas` — 只读快照，用来开 PR

从 `upstream/master` 新建、一次性 checkout 文件、squash 成一两个提交。

**它不会自动跟着 `feat/workflow-interface` 更新。** 主分支改了之后要手动重建：

```bash
git checkout pr/dsh-and-canvas
git reset --hard upstream/master
git checkout feat/workflow-interface -- \
  plugins/dsh/ .specrune/spec/ .specrune/tasks/ .specrune/sessions/ \
  core/internal/specrune/specenforcement_test.go
git add -A && git commit -m "feat(dsh): …（rebase 到 $(git rev-parse --short upstream/master)）"
git push --force-with-lease origin pr/dsh-and-canvas
```

**为什么要两个**：主分支 121 个提交，PR 里看得晕；快照只有一个 diff，review 时能一眼看完。

**忘了重建的后果**：两边慢慢分叉，PR 里显示的不是最新代码。2026-12-11 就发生过一次——
PR 里缺了「`specrune_task.js` 没进 `templateFiles`」那个修复，CI 红了一轮才发现。

## 其他分支

| 分支 | 状态 |
|---|---|
`main` | 等于 `upstream/master`，PR 的 base，跟着上游更新 |
`master` | 停在 `ae83607`，与上游分叉 179/173，**不要用** |
`pr/review-mutation-evidence` | 提上游 #157 用的，已被上游 #161 取代，可删 |

## 改动流向

```
upstream/master ──merge──→ feat/workflow-interface ──重建──→ pr/dsh-and-canvas ──PR──→ main
                                   ↑                                                    │
                                   └──────────────── 干活在这里 ─────────────────────────┘
```
