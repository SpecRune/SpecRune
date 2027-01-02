# 主题优先 `--package` 的两本账对称（`internal/cli`）

> 覆盖 `dispatch --package` 与 `context compile --package` 的同一份语义；不覆盖 `parseArgs`、退出码表、仓库定位链（req:core/cli-command-surface#repo-location-chain）。

**范围**：任何改动主题优先解析、编排或派发底单的记录逻辑。

---

## 契约 {#package-symmetry}

派发侧与消费侧共用同一个 flag、同一份语义。两本账（dispatch 底单与子代理实际收到的编译块）靠两道机制合拢：**调用方对称传参**为主，core 做**底单兜底回填**为辅。

| 维度 | 约定 |
|---|---|
| 解析 | 逗号分隔、逐段 trim；空串 = 无声明（`nil`） |
| 生效范围 | 仅 `research` 角色生效 |
| 装配语义 | 根目录公共规范在前；主题组的导航优先包每轮取 1 个、普通包每 2 轮取 1 个；无优先时退化为纯轮转；不预加载普通规范正文 |
| 底单对账 | 落盘记有效优先集（字典序）；无信号时省键，老底单 schema 不漂移 |

验证：go test ./internal/cli ./internal/session（底单回填、加权编排与拼错告警断言）。

---

## 校验与错误矩阵 {#validation-error-matrix}

拼错的包名给 stderr 告警并从有效集剔除；裸 compile 采用最近底单（与显式同参等价），显式优先不采用底单，无底单不回填，无信号派发不继承旧主题；损坏的底单记录跳过不报错。以上各档由 `core/internal/session` 与 `core/internal/cli` 中的优先编排测试强制。

验证：go test ./internal/cli ./internal/session。

---

## 必测项与断言点 {#test-assertions}

覆盖：加权轮转逐位序与纯轮转退化、拼错告警、底单兜底回填四态（等价/显式/无底单/无信号）、slug 提升与合并去重、摘要行与按包分布形态、`--package` 接线与非 research 角色忽略、`warnings` 键省略与出现。测试清单以 `core/internal/session/compile_research_priority_test.go` 与 `core/internal/cli/context_compile_test.go` 为准。

验证：go test ./internal/cli ./internal/session。

---

## Wrong vs Correct {#wrong-correct}

错：循环里靠「本轮没取到任何条目」判定轮转结束——优先包先取尽时奇数轮天然为空（普通包只在偶数轮取），尾部普通包条目被静默截断。对：预先按输入规模算出最大轮数再循环。

**判据**：轮转的终止条件必须来自输入规模，不能来自「本轮有没有取到东西」——后者在加权轮转下根本单调。

验证：go test ./internal/session（加权轮转逐位序断言）。
