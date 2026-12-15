# 实施：graph/load 用 owner 会话重算

- [x] `const source = projection.session ?? session`，stale 重算用它。
- [x] 测试：viewer 认不出 + 投影记 owner → 补回 1.1/2.1；变异（只用打开会话）→ 红。
- [x] 全量 1160/3（基线）、tsc 0、biome 0 error、build 0。

## 补充：restoreDerived 同样的问题

- [x] `run/list` 恢复实例时也用 `projection.session ?? session`（原先用打开列表的会话，同理会得空）。
- [x] 测试：viewer 认不出 + owner 能认出 → 补回 1.1/2.1；变异（只用打开会话）→ 红。
