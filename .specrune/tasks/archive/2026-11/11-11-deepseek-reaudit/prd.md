# DeepSeek 重审 glm 产出：PR104 检查器与 feat 分支遗留

## Goal

换模型后对全部未合并改动做对抗性重审。范围：PR #104 分支的检查器实现与测试、feat/goal-skill-autotrigger 分支的技能文本与 spec 条目。上游 #101-#103 已合并、#100 已由上游修复，feat 分支的 spec 条目因此出现时效漂移。

## Confirmed Facts

- 本地 `bin/specrune` 是 2026-11-11 02:55 的旧构建（PR #104 首版，F9 修复前），直接拿它验证会得到过时行为；重审一律用 `go build` 的当前源码二进制。
- 上游 `6ce042de`（#100）已把 gate 改为 `IsActiveTask` 跳过 terminal 任务——feat 分支 `.specrune/spec/task-lifecycle.md` 的 gotcha 段仍在描述旧行为并"建议上游修复"。
- 已复现（当前源码二进制）：
  - 围栏状态机用 `strings.HasPrefix(trimmed, "```")` 判定开合，围栏内出现带信息串的关闭形态（```` ```go ````）会被当关闭，其后正文链接全部漏报；本仓 spec 无该形态实例，属潜在缺陷。
  - `proseLinkSkippable` 漏掉三种形态：`//host/x` 协议相对、`/abs/path` 绝对路径、`target?query` 查询串，均误报 path-ref。
- 已确认有效（重审中被推翻的怀疑）：index-ref 去重生效（index 分支的 Ref 已是仓库根相对完整路径，与散文分支 join 后同量纲），`specs --fix` 对散文链接跳过且不改写不 commit。
- `backtickRe` 只匹配单反引号对，双反引号代码段（`` `x` `` 的 `` 形态）内的链接不被剥离；本仓一处实例（backend/cli-command-surface.md:275）无链接，属潜在缺陷。
- Reference 式链接（`[t][r]` + `[r]: path`）完全未覆盖；本仓零实例。
- engineering.md 条目把 `specrune update` 写进"对外写操作"的排除项，但 update 是本地操作，语义错位。
- specrune-next 的 Step 4 排在 Step 3 之后，但语义上属于 `task start` 成功后立即执行（Step 2 与 Step 3 之间）；且"Present → drive the task with exactly one goal"读作义务，缺小任务可不立的判据。

## Requirements

- R1：修围栏状态机——关闭判定用 CommonMark 口径（同种定界符、长度不短于开栏、标记后仅余空白）；补带信息串关闭与长度不等两类用例。
- R2：`proseLinkSkippable` 补三类——协议相对（`//` 开头）、绝对路径（`/` 开头）、查询串（目标含 `?` 时剥 query 再查）。
- R3：`backtickRe` 覆盖双反引号代码段；补用例。
- R4：task-lifecycle 的 gate gotcha 更新为"上游已修（#100），保留为排查线索"。
- R5：engineering 条目修正 update 的定位（update 可自主，push/PR/发布需授权）。
- R6：Step 4 移到 Step 2 与 Step 3 之间并重编号；补一句"小任务（单轮可完成）可不立 goal"。
- R7：全量 `go test ./...`（除两个 /private/var 环境固有失败）、`go vet`、golangci-lint、gofmt、`specs --check` 全绿；一致性闸门不回归。
- R8：`bin/specrune` 重构建，避免后续验证再撞旧二进制。

## Acceptance Criteria

- [x] R1-R3 的形态各有红绿用例，修复前红修复后绿（PR #104，R3-R5 fresh check 验证）。
- [x] R4/R5 的 spec 与当前代码一致，无过时断言（载体 PR #99/#106 关闭未合并，master 无目标文本，不适用；见 review.md 收尾处置）。
- [x] R6 的步骤顺序与措辞落地（同上，master 无 Step 4，不适用）。
- [x] 全量检查绿（除已知环境失败），闸门不回归（R5；归档前 `specs --check` exit 0）。

## Out of Scope

- 不动已合并的 #101-#103 内容（上游已接受）。
- 不重设计散文链接检查的解析基准（上游已定口径）。

## Open Questions

- 无。
