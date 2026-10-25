# 更新与上游 Trellis 的功能对比清单

## 背景

`docs/功能对比-与上游Trellis.md` 上一次校准停在 2026-10-13（SpecRune v0.5.3+）。此后
SpecRune 发到 v0.6.6，命令面与规格层都变了；上游 Trellis 自 2026-09-29 起零提交。
清单本身的 §6.3 已预言过这种单向漂移：**过期的几乎必然是 SpecRune 侧那几列**。

## 目标

把清单校准到 v0.6.6 实测事实，并把已经过时的自述改掉。

## 验收标准

- [ ] 头部基线与宿主补记改到 v0.6.6 实测：宿主 4 → **5**（新增 DSH），`--dsh` 旗标与 `~/.dsh/specrune/` 中立目录写进补记
- [ ] `specs --check` 的类别数改到当前实现（**六类真错误 + 两类不计退出码**）：补 `anchor-duplicate`，补 `retired-budget` 与 spec 体积统计
- [ ] 补 `task-decomposition` 的四条新面：`task start` 拆分闸门、`depends_on` + `task next`、父任务 `finish` 闸门、`task validate` 三条依赖条款
- [ ] 修掉已退役的事实：`specrune-session-insight` 已被退役、技能总数 9 → 11、`upgrade` 已补 `--dry-run`/`--yes`、§7 与 §8 里指向 `console-detail-contract` 的死引用
- [ ] §6.3 上游复核表追加 2026-10-25 一列（star/fork/open issues 实查）
- [ ] §6.2 第 1 项改判：`specrune import` 已落地，迁移不再是「未验证项」
- [ ] 全文的 `.specrune/spec/requirements/` 旧路径改为单层 `.specrune/spec/`

## 交付物

- [ ] 改写后的 `docs/功能对比-与上游Trellis.md`
