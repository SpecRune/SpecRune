# 收敛 spec 生成：压缩块模板、钉住 index 职责、给体量信号

## Goal

用户反馈 SpecRune 生成出来的 spec 里「大量的废话」。本任务把生成规则里**结构性**的废话来源收敛掉，让 spec 的主体是契约本身，而不是包围契约的过程叙述。

判据是「新生成的 spec 长得不一样」，不是「本仓库现有 spec 被瘦身」。本仓库自己的 spec 不做批量重写。

## Confirmed Facts

### 废话的五个结构来源

| 来源 | 位置 | 证据 |
|---|---|---|
| A. 块模板过度 | `assets/skills/specrune-update-spec/references/code-spec-shape.md:17`「Fill every list item；an empty one means the update is not ready to land」 | 七节里 `Scope/Trigger`、`Good/Base/Bad cases`、`Tests Required`、`Wrong vs Correct` 四节与契约正文无关，却每块必填 |
| B. 七节被二次加码 | `.specrune/spec/backend/index.md:43`「七节，缺一节不算 code-spec」，`第 5 节`要求正例/基例/反例**三者都要有** | 规则在仓库层被复核并加强，模型没有减配空间 |
| C. 排除清单漏三类 | `assets/skills/specrune-update-spec/SKILL.md:86-90`（Out of scope）只排除「一次性实现细节与拼写错误」「单任务历史里的项目级规则」 | 「决策过程 / 备选方案」「未修清单」「自述缺勤」都不在排除面里 |
| D. index.md 转述正文 | `.specrune/spec/backend/index.md` 的 `## 每份 code-spec 的强制形态`（约 1366 tok）与 `## 最容易咬人的硬约束（速览）`（约 1907 tok）| 前者转述 A 的规则，后者重述各文件已写过的约束；index 每轮注入，等于把约束注入两遍。全量 spec 合计 **249,619 tokens**，单 `backend/index.md` 4,931 |
| E. 无体量信号 | `core/internal/trellis/spec.go:17` 的 `SpecFile` 只有 `Bytes`；`core/internal/cli/context.go:618-633` 只打印路径、字节数、标题 | 写超了没人发现；没有一个可读的口径提示「这份文件该拆了/该删了」 |

### 模板管线自身的证据

- `core/internal/trellis/spectemplates.go` 15 个模板：**103 个标题、5 个代码块**，全文 4759 tokens，**平均每个标题承载约 45 tokens**，约 80% 是空壳。
- 单个模板 `databaseDoc` / `errorHandlingDoc` / `loggingDoc` / `backendQualityDoc` 各 190–202 tokens，拆掉 HTML 注释与 `(To be filled by the team)` 后**只剩 79–81 tokens**——六个标题里没有一个承载一行代码。
- 用户看到的是填空后的产物：15 个标题的空骨架被原样填内容后，形状仍然是空的。

### 现有约束（不能破坏）

- `disk-format.md` 的 `## 每份 code-spec 的强制形态` 要求七节齐备，并指出 `disk-format.md` 与 `ui-guidelines.md` 是范本。
- `core/internal/trellis/speccheck.go` 与 `specassert.go` 提供 `specs --check` 闸门（`req:` 锚点、`index-orphan`、断言）。
- `assets/skills/specrune-update-spec` 与 `specrune-spec-bootstrap` 的 SKILL.md 由 `specrune update` 分发到用户项目，改动后要同步 `.agents/skills/` 下的安装副本。
- `skilldocs_gate_test.go` 锁住 description 预算（1024 B）、references 链接可解析、references 只一层。

## Requirements

**R1（块模板）** — `code-spec-shape.md` 从「七节必填」改为分层必填：契约四件（范围/触发一行、签名、契约、校验与错误矩阵）必填，举证三件（Good/Base/Bad、Tests Required、Wrong vs Correct）**按需要**——只在「错了代价高且不易自查」的块出现。

**R2（排除面）** — `specrune-update-spec` 的 Out of scope 增加三类：决策过程与备选方案（指向会话记录/`design.md`）、未修清单与顺带发现（指向独立任务或 `notes`）、自述缺勤与「本文尚未复核」（不留墓碑式自述）。

**R3（index 职责）** — `index.md` 只放：文件清单、一句话职责、指针。禁止：转述正文约束、复述块模板规则、`硬约束速览` 式的聚合段。

**R4（体量信号）** — `specs` 输出增加一个**可读**的体量信号，口径是「每条实质内容承载的词数」，用来发现「标题多、内容薄」的文件；**不是字节阈值闸门**，不改变退出码。

**R5（模板瘦身）** — `spectemplates.go` 的层模板从「六节空壳」收敛为「少量带真实示例的节」。

**R6（同步）** — 改动落到 `core/internal/trellis/assets/skills/` 的嵌入源，并同步仓库内的安装副本；`disk-format.md` 与 `backend/index.md` 的对应条款跟着改。

## Acceptance Criteria

- [ ] AC1：`code-spec-shape.md` 不再出现「每节都必须填」的表述；契约四件为必填，举证三件写明触发条件。
- [ ] AC2：`specrune-update-spec/SKILL.md` 的 Out of scope 覆盖 R2 的三类，并给出各自的落点。
- [ ] AC3：`backend/index.md` 的 `## 每份 code-spec 的强制形态` 与 `## 最容易咬人的硬约束（速览）` 不再复述正文；约束只保留在各自文件的权威块里，index 留 `req:` 指针。
- [ ] AC4：`specrune specs` 在同一份仓库上输出每个文件的体量信号，且 `--json` 里同名字段可用；退出码不变。
- [ ] AC5：`spectemplates.go` 的层模板删掉「无示例的空节」，每个保留的节至少带一个可填的真实示例位；进度/待填标记不跨文件散落。
- [ ] AC6：`go test ./...`（在 `core/` 下）全绿；`specrune specs --check` 无新增问题。
- [ ] AC7：`.agents/skills/` 下的安装副本与嵌入源一致。

## Out of Scope

- 不批量重写本仓库现有的 45 份 spec 文件（不做一次性的体量瘦身）。
- 不新增硬闸门、不新增退出码分支、不改 `specs --check` 的判定。
- 不改 `spectemplates.go` 的项目类型探测逻辑。
- 不动 workflow 模板与外置命令。

## Open Questions

（空）
