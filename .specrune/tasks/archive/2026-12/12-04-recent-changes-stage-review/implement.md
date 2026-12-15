# 实施：近期改动整体 review 与规范收口

> 定案见 design.md：方案 A。

## 第 1 步：整体 review（派 check）

- [ ] 核查 `ce85681..HEAD` 每个提交（含 `9aaf295`/`f3a7d60` 净效果零、`5a999af` 被 `99ca861` 覆盖）。
- [ ] 变异验证：`open` 改回 `lineLit(line)` → 展示视图回环测试/真机行为；CSS 终值 0.22。
- [ ] 回归：全量测试（基线 watchKit 1 + listView 2）、biome、tsc。

## 第 2 步：教训入 spec

- [ ] `workflow-lite-bridge.md` 的 consumer 段补「缓存 TTL 分层 + 测试 keepCache」「真机四种视图模式」。
- [ ] 确认与已有「投影 owner-only」「回环不折叠」不重复。

## 第 3 步：归档

- [ ] review green 后 `specrune task finish` + `archive`。

## 回滚

- 只动文档；revert spec 提交即可。
