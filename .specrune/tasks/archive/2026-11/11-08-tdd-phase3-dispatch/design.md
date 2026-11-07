# 设计：补齐 tdd 与 Phase 3 的派发配置

## 架构与边界

- tdd 模板层：只补 check 侧的两个块，不改 Phase 1 / 2.1-2.3 的既有正文。
- 配置校验层：`Config.UnknownDispatchPhases()` 负责判定，`Doctor` 负责输出警告。
- 配置模板层：`scaffold.go` 的 Dispatch 段加 Phase 3 边界注释。
- 不新增 `dispatch.finish`，不新增 finish 子代理。

## tdd 路由矩阵

| 配置 | tdd 命中块 | 2.4 行为 |
|---|---|---|
| 默认 / check subagent | `in_progress` | 派 `specrune-check` |
| check inline + implement subagent | `in_progress-check-inline` | 主会话自己跑完整 check |
| 全 inline | `in_progress-inline` | 主会话自己跑完整 check |
| implement inline + check subagent | 回退 `in_progress` | 派 `specrune-check`（tdd 的 implement 本来 inline） |
| research inline | 回退 `planning` | tdd 的 Phase 1 没有 research 步骤 |

两个新块的正文只在开头说明「TDD loop 由本会话执行」，2.4 明确写 `no specrune-check sub-agent`。

## Phase 3 边界

- 允许的 `dispatch` 键：`mode` / `research` / `implement` / `check`。
- 其他键（`finish`、拼写错误）由 `UnknownDispatchPhases()` 返回，`Doctor` 加入 `Warnings`。
- `DoctorResult.OK()` 只看 `Errors`，所以警告不拦退出码。
- 配置模板写明：Phase 3 没有派发行为；未知键被忽略并报警。

## 权衡

- 不给 tdd 加 `planning-inline`：tdd 的 Phase 1 没有 research 派发，加了是空块。
- 不给 tdd 加 `in_progress-implement-inline`：tdd 的 2.1-2.3 本来就是主会话执行，该块没有可改变的行为。
- 不做 `dispatch.finish` 占位：没有行为差异的开关会让用户误以为 Phase 3 可配置。
- 不做 finish 子代理：需要重新定义收尾子代理的职责与上下文，超出本次边界。

## 回滚

- 单 commit 可 revert。tdd 新增块只影响缺口回退；doctor 警告是纯附加输出。

## 备选方案

| 方案 | 结论 | 理由 |
|---|---|---|
| A 只补 check 侧 + 明确不支持 Phase 3 | 选中 | 与 tdd 的实际执行方式一致，改动最小 |
| B tdd 与 native 对齐四个块 | 否决 | 两个块在 tdd 里没有可改变的行为 |
| C 加 `dispatch.finish` 占位 | 否决 | 无效开关，误导用户 |
| D 新增 `specrune-finish` 子代理 | 否决 | 需要新的职责与注入设计，超出本次 |

## 验收映射

- AC1 / AC2 / AC3 / AC4 → tdd 模板块
- AC5 → `UnknownDispatchPhases` + `Doctor`
- AC6 → 测试命令
