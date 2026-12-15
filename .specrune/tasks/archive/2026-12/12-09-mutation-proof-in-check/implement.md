# 实施：变异验证进 check 清单

- [x] `specrune-review` SKILL.md 新增「Mutation proof」一节（`specrune-check` 不是独立 skill，是它的角色）。
- [x] `verified` 判据加「有变异证据」：没变异证据只能 `fixed`，不能 `verified`。
- [x] 四种「假绿」形态与抓法写进该节（夹具避形 / 纯函数测不到接线 / 稳定性属性 / 变异没打上）。
- [ ] 用下一次真实核查验证报告里出现「变异 → 红」表格（本轮之后的第一个任务）。

## 回滚

- 删那一节。
