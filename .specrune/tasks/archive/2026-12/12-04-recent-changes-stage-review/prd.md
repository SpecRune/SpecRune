# 近期改动整体 review 与规范收口

## Goal

对任务 J 之后**没被独立 review 过**的改动做一次整体核查（投影缓存/时间分组/资源卡 view/展示视图回环/缓存 TTL），把这一轮的教训写进 `.specrune/spec/`，然后归档。

## Confirmed Facts

- 已 review 并归档：任务 J（`d3ac60d`，2 轮 check + 主会话补强）、任务 12-04（`ce85681`，2 轮 check）。
- **未 review 的提交**（`ce85681..HEAD`）：
  - `9aaf295` 未走线透明度 0.22→0.45（后 `f3a7d60` 回滚）——净效果为零，但两次提交都进了历史；
  - `5a999af` 实例展示视图 cut 线展开（`run !== undefined`）；
  - `99ca861` 展示视图 cut 线**始终**展开（模板视图也展开，覆盖 `5a999af`）；
  - SpecRune `e2cd90a0`：桥规范记录「回环不折叠」的偏离。
- 这些改动都来自真机反馈（用户截图指出「1.4 与 1.5 之间断开」「资源卡没连线」），**没有经过 check 代理**。

## Requirements

1. **整体 review**：对 `ce85681..HEAD` 的 5 个提交做独立核查（改动是否正确、有无回归、测试是否覆盖、有没有多余提交）。
2. **教训入 spec**：把这一轮的教训写进 `.specrune/spec/`（候选见下）。
3. **归档**：review green 后归档本任务。

## 教训候选（review 后决定写哪些）

- **展示视图 cut 线折叠**：原版「平时只画两头」在步数多（SpecRune 14 步换排）时会被读成断线——已写 bridge 规范，确认无重复。
- **缓存 TTL 分层**：`ensure` 3 秒 / 打开图 5 分钟；测试要用 `keepCache` 才能锁住 TTL（`fire` 默认清缓存会让任何 TTL 变异绿）。
- **投影缓存 owner-only**：viewer 写投影会覆盖历史（R1-1）。
- **真机反馈优先于构造测试**：本轮多次「测试绿但真机坏」（layout view 未持久化、cut 折叠、graph/load 慢），教训是**真机验证必须覆盖用户实际视图模式**（模板/实例/展示/编辑四种）。
- **无关提交**：`9aaf295` + `f3a7d60` 一改一回滚，净效果零——教训：先定位再改，别猜。

## Acceptance Criteria

- [ ] `ce85681..HEAD` 的每个提交都被核查（结论写 review.md）。
- [ ] 没有未关闭的 blocker/major。
- [ ] 教训写进 spec（至少「缓存 TTL 分层 + 测试 keepCache」「真机四种视图模式」两条）。
- [ ] 全量测试 + biome + tsc 通过（基线 watchKit 1 + listView 2）。

## 交付物

- review.md（整体 review 结论）
- spec 更新（1-2 处）
- 归档

## Out of Scope

- 新增功能
- 上游合并

## Open Questions

- `9aaf295`/`f3a7d60` 是否 squash（净效果零）——design 定。
