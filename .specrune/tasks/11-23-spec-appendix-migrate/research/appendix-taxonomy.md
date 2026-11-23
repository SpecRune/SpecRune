---
status: VERIFIED
sources:
  - path: .specrune/spec/injection-chain.md
    lines: 1-257
  - path: .specrune/spec/sessions-memory.md
    lines: 1-398
  - path: .specrune/spec/backend/storage-guidelines.md
    lines: 1-316
  - path: .specrune/spec/backend/disk-format.md
    lines: 1-340
  - path: .specrune/spec/guides/cli-command-inventory.md
    lines: 1-139
  - path: .specrune/spec/spec-assertion.md
    lines: 1-160
  - path: core/internal/specrune/appendix.go
    lines: 1-135
  - path: core/internal/specrune/context.go
    lines: 800-990
  - path: core/internal/specrune/speccheck.go
    lines: 55-100
revision: 1caf5541291432629b160ca47c3f187e90dc289b
---

# 附录改造的分类规则

面向：把 `.specrune/spec/` 53 份 / 708,348 B 逐份改造的执行者。本文只回答"哪一段能搬、哪一段不能搬、为什么"。

## 0. 结论先行

| # | 结论 | 支撑数字 |
|---|---|---|
| 1 | **"最接近 24576 上限" ≠ "最该切"**。7 份最厚文件的可搬量从 544 B 到 4,637 B 不等，占比 1%–19% | §2、§6.2 |
| 2 | 全仓"纯说明"（说明类标题 + 无入边锚点）只有 **46,699 B / 27 份**，占 6.6%；**26 份可搬 0 B** | §6.2 |
| 3 | 本任务自己的 5 份清单（70,006 B）按规则只减 1,222 B ≈ **1.7%**。**验收标准里的"注入字节下降 ≥30%"靠搬附录到不了**（全仓天花板约 18%） | §6.3 |
| 4 | `cli-command-inventory.md` **不是命令清单**：全文 8,290 B 里没有任何命令/参数表，四节全是判据（"别在这里抄一遍"是它自己的第一句）。"整份都是表的文件"在本仓不存在 | §2.5 |
| 5 | 锚点搬进附录后 `specs --check` **照样通过**（`fileHasAnchor` 扫全文标题行），但注入块里只剩指针 —— 这是本次改造唯一的"合法且静默失效"通道 | `speccheck.go:520-545`、`appendix.go:31-60` |

## 1. 机制事实（规则的地基，已读代码确认）

| 事实 | 证据 |
|---|---|
| 只认**二级**标题 `## 附录` / `## Appendix`，大小写不敏感，可带 `{#anchor}`、可带 `：子标题`；`## 附录怎么用` 不认 | `appendix.go:21` `appendixName = (?i)^(附录|appendix)(\s*[:：].*)?$`；`headingOf` 先 `stripHeadingAnchors` |
| 附录必须是**文件最后一个一级/二级标题**；其后还有 `#`/`##`（围栏外）→ 整份不切，只给 `appendix-not-trailing` 告警 | `appendix.go:44-52` |
| 切出的正文 = 附录标题行之前的**字节前缀**（逐字节相等，重排/改字都不允许） | `appendix.go:54-60` |
| 先切附录、后截断：`max_file_bytes`(24576) 只作用于正文；附录不算进 cap | `context.go:850-862` |
| 块尾指针：`[SpecRune: appendix omitted (lines a-b, N bytes) — read <rel>:a-b when needed]`；指针排在截断提示**之后**；指针放不下 → 附录事实降级为 warning 并清空 appendix | `appendix.go:129-133`、`context.go:866-890` |
| 只对**非 artifact** 文件切；`prd.md`/`design.md`/`implement.md` 不切 | `context.go:855-858` |
| 目录型候选（`materializeDirectory`）逐个文件走同一个 `materializeFile`，附录同样生效 | `context.go:978-986` |
| `specs --check` **完全不感知附录**：锚点、路径、断言、退役块预算都读全文；`fileHasAnchor` 只要求"标题行挂 slug"，不区分层级也不看位置 | `speccheck.go` 无 appendix 分支；`speccheck.go:520-545` |
| 退役块比例 = 退役行 / **全文件非空行**，阈值 10%（当前全仓 0.6%） | `speccheck.go:88-92`、`speccheck.go:670-690` |
| 根目录散文（`spec/*.md`）免 path-ref；子目录文件全查，**附录里的行一样查** | `speccheck.go:283-320` |

推论：**附录不是"校验豁免区"**。搬进附录只让内容不进注入块，`specs --check` 的覆盖一点不减 —— 所以"契约零丢失"无法靠 check 兜底，只能靠规则与人工核。

## 2. 抽样分析（6 份逐段）

字节口径：该段各行 `length($0)+1` 之和（与 `wc -c` 对得上）。"入边"＝别处 `req:<file>#<slug>` 指向本节内锚点的次数/文件数。

### 2.1 `.specrune/spec/injection-chain.md`（24,571 B / 256 行 / 17 锚点）

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| `# 注入链与上下文编译` | 1-2 | 13 | — | 留 | 标题 |
| `## 核心机制设计` | 3-129 | 14,135 | 6 (50 次 / 19 文件) | **契约** | 六个子节全是硬约束：清单注入、状态机绑定、六条管线铁律、快照账本、派发三步。"为什么"与条款混写，删掉一句就改变行为 |
| `## 子代理技能加载` | 130-178 | 3,228 | 4 (3 / 2) | **契约** | "模板必须点名技能 / 不可用即停 / 五平台同义" 是模板作者的判据；`### 背景与裁决`(594 B) 是唯一说明段，但 `#subagent-skill-loading` 有 3 次入边 |
| `## 逐轮注入的预算分档` | 179-226 | 3,992 | 6 (6 / 3) | **契约** | 分档表(800ms/200ms)=契约；`### 性能账本`=契约（"观测失败不得阻塞"）；`### 非目标`=决策边界。`### 背景`(185 B) 是说明，但 `#budget-tier-background` 被 `architecture.md` 引 3 次 |
| `## 面包屑 {task} 槽位的填值契约` | 227-232 | 220 | 0 | 留 | 只有一行"已拆到 req:…"，是导航指针；删了读者断线，搬进附录更没意义 |
| `## 主题优先装配` | 233-248 | 2,429 | 1 (3 / 3) | **契约** | 加权轮转、优先包校验"告警不静默"、两本账闭环 —— 都是 `dispatch`/`compile` 的实现判据 |
| `## 实现约定` | 249-257 | 537 | 0 | 留（其中 268 B 历史注可搬） | "拆回子目录"那段是文件沿革；但整节 537 B，搬走收益小于读者断链成本 |

**本节小结**：按规则可搬 **594 B**（`### 背景与裁决`）。这份文件"最接近上限"却几乎全是契约 —— 它是"厚 ≠ 可切"的第一号证据。

### 2.2 `.specrune/spec/sessions-memory.md`（24,567 B / 397 行 / 36 锚点）

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| `## 归档路径自发现` | 3-38 | 2,225 | 5 (2 / 2) | 混合 | `### 背景`(649 B，2026-09-26 实录)=**说明，可搬**；`### 契约`/`### 非目标`/`### 守护机制`=契约 |
| `## workspace journal 读侧` | 39-148 | 7,594 | 9 (3 / 3) | 混合 | `### 背景`(1,139 B)=**可搬**；`### 角色定位与机制`（注入面只取 stable、段名禁用词）=契约；`### 字段取舍与体积` 的表格=说明，但"两条实测教训"（去重必须比原文）=**判据**；`### 与 mem 的分工`=路由契约；`### 写侧已废弃`(464 B)=状态事实，`#journal-write-side-retired` 有 1 入边；`### JOURNAL FILE 注入段已删`=历史+一条通用判据 |
| `## 任务记录 worktree 路径` | 149-199 | 3,244 | 5 (2 / 2) | 混合 | `### 行为`/`### 判据与锚点`=契约；`### 明确不做`=决策；开头 issue #12 缘起(≈400 B)与 `### 风险与留痕`(≈700 B)=**可搬的说明**，但两者都没挂锚点，按正文段落留也可 |
| `## mem search 评分与作用域契约` | 200-203 | 194 | 0 | 留 | 纯指针 |
| `## 逐会话权威记录与派生读取投影` | 204-316 | 5,831 | 8 (6 / 2) | 混合 | `### 背景与定位`(1,174 B)=**可搬**；`### 记录契约`(ID 格式/畸形跳过)=契约；`### 无索引文件`(gitignore 规则)=契约；`### 写侧流程与重试收敛`=契约；`### 读侧双代聚合`(已废弃 ≈200 B)=**可搬**；`### init 与迁移`/`### 身份元数据化`=契约 |
| `## 旧 journal → 逐会话记录的一次性转换` | 317-348 | 2,209 | 4 (8 / 5) | **契约** | 虽名"一次性"，但 `import` 每次仍在跑（幂等），逐字保留/保序/坏块不删源都是行为 |
| `## 读侧收敛为单代` | 349-380 | 1,934 | 4 (7 / 4) | **契约** | 读路径只认记录、`sessions/` 进 `ProtectedPaths` —— 都是可验证的机制约束 |
| `## session log --timeline` | 381-398 | 1,306 | 1 (1 / 1) | **契约** | 行格式、`-n` 语义、退出码 0/1/2、"不引入首行前缀契约" |

**本节小结**：可搬 **2,962 B**（649+1,139+1,174 三个背景小节）。是 6 份里唯一"厚且真该切"的。

### 2.3 `.specrune/spec/backend/storage-guidelines.md`（24,570 B / 315 行 / 16 锚点）

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| `## 核心契约：读兼容，写隔离` | 6-24 | 1,607 | 1 (0) | **契约** | 三个命名空间 + "自写不进 spec 有例外"的判据 |
| `## 原子写` | 25-41 | 1,267 | 1 (2) | **契约** | 四条"不得"（不得删目标、不得加 lstat、不得裸 MoveFileEx）+ 测试锚点 |
| `## 快照索引的跨进程互斥` | 42-58 | 1,485 | 1 (0) | **契约** | 锁协议、3s/2min 阈值 |
| `## 消融项目锁` | 59-91 | 3,133 | 1 (2) | **契约** | 全是"必须/不得"，且每条附失败方向论证 |
| `## SQLite：只读读取器` | 92-102 | 736 | 1 (0) | **契约** | 两条禁令 + 驱动选择 |
| `## 清单剪枝与迁移` | 103-132 | 2,948 | 1 (0) | **契约** | "归属判据只有一个来源"等六条 |
| `## 差集：清单有、模板集没有` | 133-193 | 4,568 | 2 (0) | **契约** | 三个四级子节分别是"递归扫描保留的理由""对外措辞三条硬约束""守护测试读真实清单" —— 中间的"错的说法 vs 对的理由"是说明，但结论句是判据，不能整节搬 |
| `## update 目标内容与认领门禁` | 194-260 | 4,787 | 4 (1) | 混合 | `### 已退役：混合所有权路径`(941 B)=**说明（历史+留下的教训）可搬**；`### 认领门禁`/`### rename-dir 第二道闸`/`### 路径重写`/`### 测试锚点`=契约 |
| `## YAML：自写子集解析器` | 261-273 | 935 | 1 (1) | **契约** | 支持/不支持清单 + 例外提醒 |
| `## 模板与清单的落盘格式` | 274-279 | 360 | 1 (0) | **契约** | schema 版本与登记义务 |
| `## 清单读取的三态` | 280-303 | 1,701 | 1 (0) | **契约** | 四条编号条款 |
| `## 已退役：平台装配判定的双依据` | 304-316 | 849 | 1 (0) | **说明，可搬** | 纯历史 + 通用教训；无入边 |

**本节小结**：可搬 **1,790 B**（941+849）。这份"看起来像实现笔记"的文件，几乎每条都带"必须/不得/判据"，是"详述 ≠ 说明"的典型。

### 2.4 `.specrune/spec/backend/disk-format.md`（21,874 B / 339 行 / 13 锚点）

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| 前言（header） | 1-14 | 882 | 0 | **契约** | "这是 code-spec""Go 改键名必须先改本文件"是纪律 |
| `## 目录布局` | 15-165 | 9,131 | 5 (6 / 6) | **契约** | 目录树=布局本体；四个子节（模板护栏/版本戳/记录文件/workflow 占位符）各带表格与判据 |
| `## task.json 键集` | 166-232 | 5,210 | 2 (1 / 1) | **契约** | 24 行键表 = Rust 直读的唯一依据；三个谓词表 = 改状态词表的判据 |
| `## 任务目录命名与 slug` | 233-246 | 832 | 1 (0) | **契约** | 命名形态、大小写映射纪律 |
| `## 产物文件与清单` | 247-264 | 1,310 | 1 (1) | **契约** | prd 骨架、jsonl 行格式、别名容错 |
| `## 快照` | 265-293 | 2,392 | 1 (3 / 3) | **契约** | 键集与两种 `stable` 语义 |
| `## spec frontmatter 键` | 294-309 | 390 | 1 (0) | **契约** | 5 行字段表本身就是契约 |
| `## 读取方登记` | 310-329 | 1,283 | 1 (0) | **契约** | 三个读取方清单 + "改本文件时把看板过一遍" |
| `## 反例` | 330-340 | 445 | 1 (0) | **说明，可搬** | 两段 `错：…` 文字，正文规则已完整表述 |

**本节小结**：可搬 **445 B**。字段表全部留 —— 它们是跨语言契约，不是投影。

### 2.5 `.specrune/spec/guides/cli-command-inventory.md`（8,290 B / 138 行 / 4 锚点）

先说事实纠正：这份文件**没有命令清单**。它有 1,552 B 的表格，但表格内容是"哪些路径支持 help / 裸调用补全什么 / 根帮助必须覆盖什么"。

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| `## 命令面只有四张清单，别在这里抄一遍` | 10-23 | 903 | 1 (0) | **契约** | 定义唯一来源与双向测试；同时这就是"清单类文档该不该抄"的裁决原文 |
| `## 子命令分发的三条纪律` | 24-50 | 1,374 | 1 (1) | **契约** | 生产侧清单唯一来源、别名不入清单、报错附全清单 |
| `## --help 覆盖面` | 51-97 | 3,202 | 1 (0) | **契约** | 覆盖路径表 + "短路必须早于副作用/repoRoot/必填参数"三条硬约束 |
| `## 根帮助` | 98-138 | 2,434 | 1 (0) | **契约** | 三条结构性要求 + `context --mode` 取值表 + `snapshot --full` 已知边界 |

**本节小结**：0 B 可搬。8,290 B < 12 KB，按 prd 的"不足 12KB 且没有纯说明段可不加附录"，**不加附录**。

### 2.6 `.specrune/spec/spec-assertion.md`（10,236 B / 159 行 / 11 锚点）

整份只有一个二级标题 `## 规格断言（has-count）`，判定只能落到三级节。

| 段 | 行 | 字节 | 锚点(入边) | 判定 | 依据 |
|---|---|---|---|---|---|
| `### 背景` | 9-18 | 628 | 1 (0) | **说明，可搬** | 只讲"为什么要第六类检查" |
| `### 语法与词法` | 19-40 | ≈1,300 | 1 (1) | **契约** | 字段分隔、CRLF 归一化、"演示语法不得用 assert 围栏" |
| `### 符号断言` | 41-62 | ≈1,400 | 1 (0) | **契约** | 计入/不计入表 + "解析失败报错而非跳过" |
| `### 求值` | 63-73 | ≈600 | 1 (0) | **契约** | 计数口径、判假退出 1 |
| `### 写法错误与判不出的处置` | 74-93 | ≈1,200 | 1 (0) | **契约** | 9 种情形一律退出 1 |
| `### 作者规矩` | 94-103 | ≈700 | 1 (0) | **契约** | "断言写在契约块内、紧邻散文" —— 本条直接约束本次改造 |
| `### 汇总与统计` | 104-118 | ≈900 | 1 (0) | **契约** | 退出码一致、三分类判据 |
| `### 已知边界` | 119-134 | ≈1,000 | 1 (0) | **契约** | 边界 + 叫回条件（决定何时允许扩功能） |
| `### 裸行号引用` | 135-154 | ≈1,200 | 1 (1) | **契约** | 判据、豁免、警告级 |
| `### 守护机制` | 155-159 | ≈250 | 1 (1) | **契约** | 被 `index.md` 引用；测试接线 |

**本节小结**：这份是"怎么写"的口径，但"怎么写"就是作者契约（尤其 `### 作者规矩` 直接管本次改造）。可搬只有 `### 背景` **628 B**；10 KB < 12 KB → **不加附录**。

## 3. 可执行规则

**判定单位是"整节"（`##` 或 `###` 连到下一个同级/更高级标题），不是句子、不是段落。** 理由：附录必须是文件最后一个 `##`，混排搬运会同时改动阅读顺序与标题层级，违反"只允许段落搬家"的 diff 约束。

按顺序执行，任一步命中就停：

```
R0  这是 index.md（根或任何层）?                    → 是：不加附录，结束
R1  本节（含其所有子节）里有锚点被 req: 引用?          → 是：整节留正文，结束
R2  本节含以下任一"不可分离物"?                      → 是：整节留正文，结束
      a) ```assert 围栏
      b) 权威表（命令/参数/字段/键名/退出码；改了代码它不会过期）
      c) 规则句：必须 / 不得 / 禁止 / 一律 / 只有…才 / 当…时 / 判据
      d) 唯一表述的示例（正文没有同义规则句）
R3  本节只是解释、来历、实测数字、权衡、投影表、示例演示? → 是：搬附录
R4  说不清                                          → 留正文
```

R4 的不对称是有意的：多注入只花字节，切错契约不可恢复（与 `appendix.go:25-27` 同一条判据）。

搬动的机械要求（缺一条就不合格）：

1. 只有一个 `## 附录`，位置在文件最末；其后不得再有 `#`/`##`（围栏内除外）。
2. 被搬的 `## X` 降为 `### X`，`### Y` 降为 `#### Y`；锚点字符串原样保留、**不得复制**（重复锚点是 `anchor-duplicate` 真错误）。
3. 附录正文逐字保留，只在附录开头加一行指针（如 `> 本节为史实与实测记录；判据见正文 §X`）。
4. 搬完立刻跑 `specs --check` + `go test ./...` + `context compile` 看字节，并验块内出现 `appendix omitted`。

## 4. 边界逐条裁决

| 边界 | 结论 | 判据一句话 |
|---|---|---|
| 命令清单 / 参数表 | **投影搬，权威留** | 问"改了代码这张表会不会过期"：会过期 → 投影（附录）；不会、因为它就是实现依据 → 权威（正文）。`cli-command-inventory.md:20-21` 自己写了这个判据："文档里的清单只在被人忘记更新的那段时间准确" |
| 字段表 / JSON schema 表格 | **默认留正文** | 本仓唯一对外读者是 fork（Rust 直读），没有第二份生成器，所以表 = 契约（`disk-format.md:6-8`）。例外只在"表由代码生成且无人按表实现"，本仓 0 例 |
| 代码示例 / `Wrong vs Correct` | **默认留；只有"正文已完整表述规则"时才搬** | 全仓 14 段这类小节（≈14 KB），其中只有 `#full-vs-simple-mapping`(3 次) 与 `#examples`(1 次) 有入边 —— 所以 R1 救不了它们，必须靠 R2d 人工判。示例里常藏着正文没写的边界（`storage-guidelines.md:162-176` 的"错的说法 vs 对的理由"、`consistency.md:160-177`）。本期禁止改写，抽不出规则句 → 留 |
| 断言围栏 / `spec:req` 标记块 | **含 `assert` 围栏的整节绝不搬**；`req:` 标记本身不构成保护 | 断言必须"紧邻它断言的散文"（`spec-assertion.md:94-103`）；搬进附录后注入面只剩指针，是"合法且静默失效"的样板。`req:` 的保护来自被指向的**目标锚点**（R1），不来自标记本身 |
| 带 `{#anchor}` 的标题 | **锚点在附录里仍可解析**（`fileHasAnchor` 扫全文标题行），所以 `specs --check` **不会**替你兜底。有入边的整节留正文；无入边的可随内容一起搬 | 有入边 = 别处真的需要读这段文字；只剩坐标没有内容，等于把契约降级成 TODO。降级标题不影响锚点解析，但**不能复制锚点** |
| 退役块 `~~…~~ **已改写**` | **可搬，但先拆混合形态** | 纯历史（`### 已退役：…`）→ 附录；"~~旧~~ 已改写：现在是 X" → X 是现役判据，整段留。附带事实：`retired-budget` 分子分母都在同一文件，搬动**不改变**该比例（`speccheck.go:670-690`） |
| 历史叙述 / 版本沿革 / "为什么这样设计" | **可搬，但先跑入边检查** | 本仓大量"背景"被别的文件当判据引用：`#budget-tier-background` 3 次、`#why-rewrite-not-fork` 1 次、`#protocol-version-policy` 1 次、`#host-dispatch-background` 1 次、`#disk-key-background` 2 次 |
| `非目标` / `Out of Scope` / `明确不做` | **留正文** | 不是说明，是"别顺手做"的决策边界，也是 issue 被判"已在别处裁决"的依据（29 节 / 14,823 B） |
| `守护机制` / `守护测试` | **留正文** | 测试名是"改代码不许弄红什么"的契约（31 节 / 32,204 B，其中 4 节有入边） |
| `index.md` / `guides/index.md` | **不加附录** | `specs --fix` 会往 index 的文件表追加行（`specfix.go:375,704-706`）；表搬进附录后修复行会写进附录，且违反"附录不得新增契约" |
| 被引用锚点所在小节但内容多为说明（如 `sessions-memory.md:133 ### 写侧已废弃`） | **留**，不要"留空标题 + 正文搬走" | 那样正文里只剩一个没有内容的契约节，读者与模型都无从判断；这不是"搬家"，是拆表 |

## 5. 风险清单：看着像说明、其实被依赖

查法（可直接复用）：

```bash
# 某节的入边（次数 + 来源文件）
grep -rn "req:" --include=*.md .specrune/spec/ | grep "#<slug>"

# 全仓一次算完：每节字节、锚点、入边（本次用的逻辑见 §7）
python3 /tmp/sect.py 2 <file>
```

实测（"说明味标题却有入边"的锚点，按入边降序）：

| 锚点 | 入边 | 来源 | 为什么危险 |
|---|---|---|---|
| `consistency.md:160 #example-classification-exit-code` | 7 次 / 3 文件 | `spec-assertion.md`、`runtime-artifact-example.md`、本文件 | 标题叫"示例的分类与退出码"，实际是退出码契约（决定 `path-example` 算不算红） |
| `architecture.md #daemon-process-retired` / `#daemon-rpc-retired` | 6 + 5 次 | 5 个文件 | "已退役"标题下写着"墓碑全部指向本节"，搬走后全套墓碑失去落点 |
| `engineering.md #runtime-directory-retired` / `#transport-af-unix-retired` | 5 + 5 次 | 4 文件 | 同上；`storage-guidelines`/`disk-format` 都靠它解释"没有 .runtime"的历史 |
| `spec-health.md:8 #retired-budget` | 4 次 | `index.md`、`consistency.md` | "历史沉积预算"是**机制**，不是历史 |
| `cli-commands.md #console-detail-view` 等 | 3 次 / 3 文件 | `architecture.md`、`cli-contract.md`、`index.md` | 退役块被当"为什么没有控制台"的权威落点 |
| `injection-chain.md:181 #budget-tier-background` | 3 次 / 1 文件 | `architecture.md` | 只有 185 B 的"背景"，却是预算分档的出处 |
| `architecture.md:172 #disk-key-guard` | 1 次 | `task-lifecycle.md` | 守护机制被当判据引用 |
| `scope.md:12 #why-rewrite-not-fork` | 1 次 | `injection-chain.md` | "为什么重写"是 `DefaultWorkflowMD()` 三处文案的权威依据 |
| `agent-plugin-contract.md:12 #protocol-version-policy` | 1 次 | `ipc-protocol.md` | 标题问"为什么"，内容是版本策略契约 |
| `sqlite-reader.md #examples` | 1 次 | `memory-guidelines.md` | "反例"节被当规范引用了 |

另有整类风险不属于"被引用"，而是"搬了也白搬"：

| 风险 | 证据 | 处置 |
|---|---|---|
| 附录不减轻 `spec 体积` 报告 | `specs --check` 输出 `53 文件 / 691.7 KB`，口径是磁盘全文 | 别用体积报告证明改造效果，要用快照 `appendix.bytes` |
| 附录里的 `path:line` 仍报 `line-anchor` | `checkLineAnchors` 扫全文反引号 | 搬示例解决不了这类警告 |
| 附录里的路径/链接仍被 `path-ref` 查（子目录文件） | `speccheck.go:283-320` 无附录分支 | 同上 |
| `## 附录` 写在中段 → 整份不切，只有告警 | `appendix.go:44-52` | 改造后必须验"块内出现 `appendix omitted`" |
| 指针行被预算挤掉 → 附录事实丢失 | `context.go:878-890` | 大预算任务里也要验指针存在 |
| 搬运时复制锚点 → `anchor-duplicate` 真错误 | `speccheck.go:69-74`、`:644` | 只降级标题，不粘贴锚点 |

## 6. 规模预估

### 6.1 按"标题类别"分类（`/tmp/cat.py`，131 节 / 108,622 B）

| 类别 | 节数 | 字节 | 默认处置 |
|---|---|---|---|
| 背景 / 沿革 / 历史 / 教训 / 为什么 | 43 | 38,295 | 可搬（先查入边） |
| 守护机制 / 守护测试 | 31 | 32,204 | 留 |
| 反例 / 正例 / 基例 / 示例 / 对照 | 22 | 19,503 | 多数留（藏判据） |
| 非目标 / Out of Scope / 明确不做 | 29 | 14,823 | 留 |
| 已退役 / 已废弃 / 墓碑 | 6 | 3,797 | 可搬（先拆混合） |

### 6.2 按规则算出的"保守可搬"（说明类标题 + 无入边锚点）

- **27 份文件有可搬段，合计 46,699 B（全仓 6.6%）**；**26 份可搬 0 B**。
- 可搬占比最高：`backend/ui-guidelines.md` 27%、`task-decomposition.md` 22%、`task-validate-contract.md` 22%、`backend/memory-guidelines.md` 20%、`breadcrumb-routing.md` 20%、`task-lifecycle.md` 19%。
- 7 份最厚文件（+ disk-format）逐份：

  | 文件 | 现状 B | 可搬 B | 搬后 B |
  |---|---|---|---|
  | `task-lifecycle.md` | 24,258 | 4,637 | 19,621 |
  | `backend/injection-chain-impl.md` | 24,418 | 3,794 | 20,624 |
  | `sessions-memory.md` | 24,568 | 2,962 | 21,606 |
  | `cli-contract.md` | 24,018 | 2,398 | 21,620 |
  | `backend/storage-guidelines.md` | 24,571 | 1,790 | 22,781 |
  | `scope.md` | 24,436 | 1,385 | 23,051 |
  | `injection-chain.md` | 24,572 | 594 | 23,978 |
  | `injection-runtime.md` | 24,560 | 544 | 24,016 |
  | （对照）`backend/disk-format.md` | 21,875 | 445 | 21,430 |

- 理论天花板：把 108,622 B 的"说明味标题"全搬 = 15.3%；再把"投影表"算进去（表格总量 138,314 B，其中可搬的投影表估计 <20 KB，未逐表核）大约 18%。**没有一条路到 30%。**

### 6.3 与验收标准"≥30%"的冲突（重要）

| 口径 | 字节 | 占比 |
|---|---|---|
| 本任务自己的 implement 清单（5 份：`injection-chain` / `spec-assertion` / `index` / `consistency` / `spec-health`） | 70,006 | — |
| 这 5 份的保守可搬量 | 1,222 | **1.7%** |
| 全仓保守可搬 | 46,699 | 6.6% |
| 全仓天花板（说明味标题全搬） | 108,622 | 15.3% |

结论：**任一口径都到不了 30%**。要么改验收口径（"被改造文件正文平均下降 X%"或"全仓可搬字节 ≥N KB"），要么把投影表/字段表也搬出正文并接受下游对齐风险。这是产品裁决，不该由执行者各自发挥（§8）。

### 6.4 最像"整份都是契约、不该加附录"的（保守口径 0 B，共 26 份）

`architecture.md`、`backend/quality-guidelines.md`、`backend/npm-distribution.md`、`subagents.md`、`codex-host.md`、`engineering.md`、`consistency.md`、`index.md`、`workflow-surface-consistency.md`、`backend/directory-structure.md`、`backend/agent-plugin-contract.md`、`backend/dsh-panel-state.md`、`backend/error-handling.md`、`backend/memory-hosts-jsonl.md`、`guides/cli-command-inventory.md`、`backend/workflow-templates.md`、`phase2-review.md`、`runtime-artifact-example.md`、`backend/logging-guidelines.md`、`write-time-conflict.md`、`backend/memory-hosts-sqlite.md`、`mem-search-scoring.md`、`spec-health.md`、`backend/sqlite-reader.md`、`naming-review.md`、`guides/index.md`

其中 **18 份 < 12 KB**，按 prd 直接"不加附录"；**8 份 ≥ 12 KB**（`architecture.md` 21,174 / `backend/quality-guidelines.md` 21,363 / `consistency.md` 19,416 / `backend/npm-distribution.md` 17,538 / `subagents.md` 15,547 / `codex-host.md` 14,611 / `engineering.md` 14,581 / `index.md` 13,172）必须在 `design.md` 里逐份写"判定理由"，否则验收项"53 份全部判定完毕"说不清。

另有两类容易误判的：
- `spec-assertion.md`（10,236 B，可搬 628 B）与 `guides/cli-command-inventory.md`（8,290 B，可搬 0 B）：都 < 12 KB，按"不为了统一而造附录"处理。
- `cli-contract.md`（2,398 B 可搬）、`injection-runtime.md`（544 B）、`scope.md`（1,385 B）、`task-workflow.md`（323 B）：≥ 12 KB 且有可搬段，但搬完仍 ≥ 21 KB，切了只为 1–2 KB，建议与其它批次一起做、不做单独提交。

## 7. 跑过的命令与真实输出

```bash
# 1) 体量核对
$ find .specrune/spec -name '*.md' | wc -l
53
$ find .specrune/spec -name '*.md' -print0 | xargs -0 cat | wc -c
708348

# 2) 现状检查（改造前基线）
$ ./bin/specrune_v0.11.2_linux_amd64 specs --check
规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。
文档示例 73 条（--verbose 逐条查看）。
spec 体积：53 文件 / 691.7 KB / 10392 行（退役块 77 行，最大 .specrune/spec/injection-chain.md 24.0 KB）

# 3) 零个附录（约定从零开始）
$ grep -rn "^## *附录\|^## *Appendix" --include=*.md .specrune/spec/
（无输出）

# 4) 锚点 / 入边统计（逐文件）
#    总 req 边 720 条；入边最多的文件：architecture 93、injection-chain 62、
#    task-lifecycle 50、consistency 49、cli-contract 46
#    入边最多的锚点：task-lifecycle#terminal-state-done-merge 26、
#    architecture#injection-bridge-process-shape 17、consistency#breadcrumb-routing 17、
#    injection-chain#injection-pipeline-hard-constraints 16
#    唯一解析不到的 5 条 req:backend/injection-chain#modes-and-blocks 由
#    specRefCandidates 的 <stem>-*.md 回退命中 backend/injection-chain-impl.md:20，
#    specs --check 不报（脚本未实现该回退，属脚本误差，不是仓库问题）

# 5) 二级节统计
$ python3 /tmp/prot.py
TOTAL level2 sections=296 with-inbound-anchor=149 anchorless=16

# 6) 附录机制单元测试（未运行，只读代码）
#    core/internal/specrune/compile_appendix_test.go 锁三条不变式：
#    附录正文不进块、指针含 path:start-end、无附录文件逐字节不变
```

正文所有数字来自第 4–5 步与 `/tmp/sect.py`、`/tmp/cat.py`、`/tmp/movable2.py` 的输出；脚本未入库（只读任务，不建文件）。

## 8. 未验证 / 需要裁决

1. **未验证**：附录里放 `| 键 | 说明 |` 表格后，`specs --check` 是否仍逐行校验表内路径 —— 代码上无附录分支（`speccheck.go`），但本仓零个附录，没有实测样本。
2. **未验证**：`specs --fix` 在"文件表被搬进附录"的 index 上会写到哪里（只读到 `indexAppendAnchor` 的落点逻辑，未构造样本跑）。因此 §4 直接给"index 不加附录"的硬结论。
3. **需要裁决**：验收标准"注入字节下降 ≥30%"与本仓天花板（15.3%）不相容（§6.3）。建议改口径，或把 `11-23-spec-cut-slim` 的删减纳入本次。
4. **需要裁决**：`### 非目标` / `### 守护机制` 我按"契约"留正文（合计 47 KB）。若产品认为属于"懂了更好"，可搬量能从 46.7 KB 抬到 ~79 KB（仍未到 30%），但 issue 裁决与门禁解释会失去注入面落点。
5. **未验证**：`backend/injection-chain-impl.md` 的 `## 正例 / 基例 / 反例`(1,735 B) 与 `## Wrong vs Correct：Dropped 的两个 reason`(738 B) 是最值得搬的两节，但我只读了标题与行数，未逐例核对"例子是否含正文未表述的边界" —— 这正是 R2d 要求人工判的地方。
