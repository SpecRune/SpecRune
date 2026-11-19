# 孤儿检测按结构识别文件清单

## Goal

`index-orphan` 检测改用结构判据识别 index.md 的文件清单表：不再依赖标题关键词白名单，`## Available Guides` 这类标题下的表也能被识别，恢复孤儿检测。

## Confirmed Facts

- **失效实证**：`.specrune/spec/guides/index.md` 用的是 `## Available Guides` 标题，不含 `index` / `指南` / `guidelines` / `文件清单` 任何关键词。`core/internal/specrune/spec.go:188-189` 的白名单认不出它 → `IndexRefs` 为空 → `checkIndexOrphans`（`core/internal/specrune/speccheck.go:535` 的 `if !sf.IsIndex || len(sf.IndexRefs) == 0 { continue }`）整层跳过。
- **后果可复现**：往 `.specrune/spec/backend/` 加未收录 md → 报 `[index-orphan]` 退出 1；往 `.specrune/spec/guides/` 加未收录 md → 「规格引用校验通过」退出 0。把 guides/index.md 的表格链接改成断链 → 只报 `[path-ref]`，不报 `[index-ref]`，证明该表根本没被当清单表。
- **已漏 6 个孤儿**：`.specrune/spec/guides/` 下 12 个 md，index 只收 5 个；缺 cli-command-inventory.md、codex-dispatch-consistency.md、logging-guidelines.md、quality-guidelines.md、skill-docs-package.md、subagent-dispatch-thinking-guide.md。
- **判据被复制了三份**：`grep -n "文件清单" core/internal/specrune/*.go` 显示同一份标题关键词白名单出现在 `spec.go:188-189`（parseIndexRefs）、`specfix.go:517-518`（findIndexRowToRemove）、`specfix.go:604-605`（appendIndexRow）。改一处不改其余，会让「查得出、修不动」。
- **同类事故有前科**：中文层 `## 文件清单 {#file-inventory}` 曾因漏认导致 `IndexRefs` 恒空、index-ref 与孤儿检测双双静默失效（`.specrune/spec/consistency.md` 的 `{#index-orphan}` 一节）。这次是第二次，说明「关键词白名单」这个判据本身就是 bug 源。
- **spec 正文替 bug 背书**：`.specrune/spec/consistency.md:98` 把「`guides/index.md` 的标题不在识别表 → 跳过」写成了预期行为，行 100-103 又把「补关键词」写成了修复路径。修代码必须同步改这两处。
- **产品模板也受影响**：`guidesIndexDoc()`（`core/internal/specrune/spectemplates.go:996`）用 `## Available Guides` 生成索引；`backendIndexDoc()`(:461) / `frontendIndexDoc()`(:725) 用 `## Guidelines Index`。模板自己就生成了认不出的清单，下游项目一出生就没有孤儿检测。

## Requirements

1. **判据改为结构识别，不区分「清单表」与「导航表」**：围栏外连续的 `|` 行构成一张表；表行里任意位置（不限首格）的链接只要指向**与本 index.md 同目录**的 `.md` 文件，该行就算收录。标题层级与标题文字都不参与判定。
2. **孤儿语义是可达性**：某层 index.md 只要有**任一**表行链接了同层 `.md`，该目录下所有直接子 `.md`（不含 index.md）必须**至少被任一表行链接一次**，一次都没有才报孤儿。收录取全部表行链接的**并集**——场景导航表与文件清单表一起算，因为两者都是「读者能从 index 找到这个文件」的证据。
3. **单点实现**：识别逻辑只留一份，`parseIndexRefs` / `parseIndexList` / `indexAppendAnchor` / `findIndexRowToRemove` 共用，禁止第二份白名单或第二套表识别。
4. **围栏段落不参与**：围栏代码块里的伪表格不识别（复用 `fencedLines` 口径，`core/internal/specrune/speccheck.go`）；缩进 4 空格的缩进代码块不在围栏口径内，其表格按现状被当表，以围栏口径为准、不新增缩进状态机。
5. **「没表行链接才跳过」的语义保留**：整份 index 没有任何表行同层 `.md` 链接时跳过——不得把纯散文 index 判成「全孤儿」。
6. **追加落点不猜表**：候选表 = 有数据行且至少一行链接同层 `.md` 的表，或只有表头 + 分隔行的空表壳。候选**恰好一张**时才落点 = 该表最后一条数据行（空表壳取分隔行），自动追加；候选零张或多张都返回 0、如实报未修，多张时报告列出每张候选的表头行号与原文。落点**不得**按链接条数、文档顺序或任何「哪张表是清单表」的判据排序——判不出来就不猜。
7. **`--fix` 移除清单行不得丢内容**：`index-ref` 的移除只在**该行除这条断链外没有任何别的 markdown 链接**时执行；行里还有别的链接（另一个 `.md`、`[s](./schema.json)`、外链、`../x.proto`）时降级为「未修」并给出理由（自愈默认 `auto_commit: true`，删整行会连活引用与说明一起 commit）。链接口径与 path-ref 检查同一份 `proseLinkRe`，行内反引号里的写法示例按同一口径剥掉不计。
8. **本仓库门禁保持绿**：修复后 `.specrune/spec/guides/index.md` 必须补上缺的行，`specs --check` 干净。
9. **spec 正文同步**：`.specrune/spec/consistency.md` 的 `{#index-orphan}` 一节改为可达性口径，讲明为什么不再区分清单表与导航表（三次迭代的教训）及可达性的代价，删掉「guides/index.md 不在识别表故跳过」的免责声明与「补关键词」的修复叙事；范围表 `:44` 与本条口径一致。

## Acceptance Criteria

- [ ] `parseIndexRefs` 能解析 `## Available Guides`、`## 随便什么标题`、扁平 `#` 标题与 `###` 分段下的同层 `.md` 链接表；`## Guidelines Index` / `## 文件清单` 仍照常解析
- [ ] 链接不在首格（如 `| 层 | 索引 |` 表里的第二格）同样算收录，不报假孤儿
- [ ] 导航表（`## 何时读`）与清单表并存时，只出现在导航表里的同层文件**不报**孤儿；两张表都没提到的同层文件才报（可达性语义）
- [ ] 整份 index 没有任何表行同层 `.md` 链接时 `checkIndexOrphans` 跳过（`TestIndexOrphanSkippedWithoutList` 仍绿）
- [ ] 指向**子目录**或**上层**的链接不进清单（`./backend/`、`../index.md` 不算本层收录）
- [ ] 围栏代码块里的伪表格不被解析；4 空格缩进代码块里的表格按现状被当表（有测试记录该边界）
- [ ] 追加落点：候选表唯一（如清单表存在、导航表不链接同层 md）时新行落在该表末条数据行之后，导航表逐字未变；候选表 ≥2 张（如本仓 `index.md` 的清单表 + `## 何时读`）时报未修、列出候选表位置、文件逐字未变；清单表被同轮删空时它是唯一候选，落在该空表壳的分隔行
- [ ] 三份产品模板 index（backend/frontend/guides）各自只有一张候选表，`indexAppendAnchor` 给出落点、`appendIndexRow` 能自动追加
- [ ] 表行含「活链接 + 断链」时该行**原样保留**、报告标未修并说明理由；「别的链接」覆盖非 `.md` 目标、外链、`../x.proto` 与另一条 `.md`；单链接断链行仍被正常删除；同一条断链同时在混合行与独链行时删独链行
- [ ] `specs --check` 在本仓库干净，problem 数不因并集语义新增；`specs --check` 对 `.specrune/spec/guides/` 新增未收录 md 会报 `[index-orphan]`
- [ ] `go test ./...`（core 模块）除既有 `TestSpecCheckGateSpecFilesFitMaxFileBytes` 全绿
