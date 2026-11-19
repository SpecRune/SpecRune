# Review ledger

## Findings

### F1 · major · core/internal/specrune/spec.go:222

Evidence: 段切分只认 `## `（`strings.HasPrefix(trimmed, "## ")`），于是完全扁平的 index（只有 `#` 标题 + 表格）与只用 `###` 分段的 index 都让 `inSection` 恒为 false，`parseIndexRefs` / `parseIndexList` 双双返回空 → `checkIndexOrphans` 跳过该层，孤儿检测**整层静默失效**（与被修的 bug 同一类失效）。

实测（临时探针，端到端 `CheckSpecRefs`）：

```
[1] flat-#-index:    index="# Backend" + 表格 + 未收录 orphan.md → problems=0 orphan=0
[2] ###-only-index:  index="# Backend" + "### 文件清单" + 表格 → problems=0 orphan=0
```

对照：同样的内容把标题换成 `## ` → 正常报 1 条 `index-orphan`。

`prd.md` 验收 1 只要求 `## 随便什么标题` 成立，所以这不算违反验收条目；但 `.specrune/spec/consistency.md:113-115` 断言「跳过只发生在结构上确实没有清单表时」、`:121-122` 断言「失败面缩到『整份 index 没有任何同层表格链接』」——这两句对上述两种写法都是假的。即 spec 对实现的描述**过度承诺**。

建议（judgment，留给 fix 轮定）：把段边界放宽成「任意 ATX 标题 `#{1,6} `」，并把 `inSection` 的首个标题也算进段内；这样 `#` 扁平 index 与 `#` + `###` 的 index 都覆盖。若决定保留 `## ` 口径，则必须把 `consistency.md:113-115` / `:121-122` 的失败面表述改准（把「标题层级不是 `## `」列进已知限制）。

- R1 open: 上列证据。
- R2 fixed: 段切分整体删除——`eachIndexTable`（spec.go:189-207）只按「围栏外连续 `|` 行」切表，`flushTable` 由非 `|` 行触发，标题层级与文字完全不参与；`inSection`/`flushSection`/`sectionHasList` 已不存在（`grep` 零命中）。实测 7 种形态（`####`、`######`、无任何标题纯表格起手、frontmatter 起手、标题与表格间无空行、Setext 标题、`## ` 正常）全部 `list=[backend/a.md]` 且 problems 含 `orphan.md`，不再静默跳过。删除测试：在 `eachIndexTable` 顶部注入 `if !strings.Contains(body, "\n## ") { return }` → `TestIndexOrphanFlatHeadingIndex`、`TestIndexOrphanDeepHeadingIndex` 双双 FAIL。

### F2 · major · core/internal/specrune/spec.go:275,279

Evidence: 「清单行」有两套互不兼容的判据——段级门 `sectionHasList` 看**任意一格**的 `listed`（spec.go:206-213），行级门 `skipTableRe = ^\|\s*\[` 只看**首格**（spec.go:279）。两者不一致制造了两个真错：

1. **新的假孤儿**（回归）：第二格才放链接的清单表，行被 `skipTableRe` 滤掉，未进 `parseIndexList`，于是指向的文件被报成孤儿。实测端到端：

```
## 文件清单  | [a](./a.md) | 甲 |
## 子表      | b | [b](./b.md) |
→ problems=1: index-orphan ref=.specrune/spec/backend/b.md
对照（同一内容 b 放首格）→ problems=0
```

2. **整段引用被丢**：段内所有链接都在第二格（或都指向子目录/上层）时 `sectionHasList` 为 false，`indexListRows` 整段丢弃，`parseIndexRefs` 返回空。与 HEAD 白名单实现对照（临时复刻 HEAD 的 `parseIndexRefs`）：

```
body = "## Guidelines Index" + "| 层 | 索引 |" + "| [backend](./backend/index.md) | 后端 |" + "| [frontend](./frontend/index.md) | 前端 |"
HEAD: [.specrune/spec/backend/index.md .specrune/spec/frontend/index.md]
现在: []
```

即「首格是层名、第二格才是索引链接」这种 `spec/index.md` 常见写法，`index-ref` 覆盖面比 HEAD 更窄（断链仍被 `path-ref` 兜住，但分类与 `missingIndex` 去重都变了，属行为回退）。

建议（judgment）：让行级判据与段级判据同源——`indexListRows` 不再要求首格是链接，改成「该行有 `listed` 即算清单行」（表头/分隔行天然没有链接）；或反过来把段级门也收紧成首格链接。二者取一，并补一条「第二格链接」的回归测试。

- R1 open: 上列证据。
- R2 fixed: 行级门 `skipTableRe` 与段级门 `sectionHasList` 一并删除——`indexListRows`（spec.go:276-282）返回每张表的**全部**行，`indexRowLinks`（spec.go:247-270）对行内**所有** markdown 链接做分类，与格位无关。与 HEAD 的 `parseIndexRefs` 做差集（临时复刻 HEAD 实现）：本仓 `.specrune/spec/index.md` old=23 / new=23 / lost=[]；`guides/index.md` old=0 / new=11（全部是修好的增益）；合成形态 second-cell / third-cell / no-whitelist 全是 lost=[] 的增益。端到端 `.specrune/spec/index.md` 现在 `refs=23 / list=22`。删除测试：在 `indexRowLinks` 入口注入 `if !strings.HasPrefix(strings.TrimSpace(line), "| [") { return nil, nil }` → `TestIndexListSecondCellLink`、`TestParseIndexRefsSubdirOnlyTable` 双双 FAIL。

### F3 · major · core/internal/specrune/spec.go:298-305

Evidence: `indexAppendAnchor` 的「表壳兜底」会插进**无关段落**的表里，`specs --fix` 会写坏 index：

1. 兜底扫的是**所有** `!sectionHasList` 段的表（spec.go:297-305），取第一个含 `---` 的行号。当清单表被同轮 `index-ref` 删空（只剩表头+分隔行）、而前面还有一段 `## 何时读` 时，`shell` 落在 `## 何时读` 的分隔行上。实测：

```
# I / ## 何时读 / | 场景 | 先读 | / |---|---| / | 改代码 | 本目录 | / ## 文件清单 / | 文件 | 说明 | / |---|---|
anchor=6  →  "|---|---|"（何时读那张表）
appendIndexRow(...) 结果：新行被插进 ## 何时读 的表里
```

HEAD 的实现在白名单段内取落点，`## 何时读` 不匹配，落点会正确地落在 `## 文件清单` 的表壳上——所以这是本改动引入的回归。

2. 同一处的 `strings.Contains(r.raw, "---")` 不是「分隔行」判据：数据行里含 `---`（如 `| x | 用 --- 分隔 |`）会被当成表壳。实测 `anchor=5` 命中该数据行，新行被插在它后面（且原表被切断）。

现有测试 `TestSpecFixAppendHonestReporting` 只覆盖「index 里只有一张表」的情形，所以没拦住。

建议（judgment）：兜底也走结构判据——优先在本轮被删空的**那张表**里落点（`eachIndexTable` 回调拿得到 `rows[0].lineNo` 与表头/分隔行），不要跨段找；并把 `---` 子串判断换成「整格都是 `-` 与 `:` 的分隔行」。

- R1 open: 上列证据。
- R2 fixed: 表壳兜底不再跨段找「第一个含 `---` 的行」：`indexAppendAnchor`（spec.go:295-322）只对 `len(data)==0` 的空表壳取 `rows[1].lineNo`，且用 `isSeparatorLine`（:213-225，整行只含 `| - :` 与空白且含 `-`）判定，`strings.Contains(r.raw, "---")` 已不存在。端到端复跑 Round 1 的 F3-1 复现体（`## 何时读` 有数据行 + `## 文件清单` 只剩表头+分隔行）：`anchor=12 ok=true`，新行落在 `## 文件清单` 的分隔行之后，`## 何时读` 未被触碰。F3-2 复现体（数据行写着 `用 --- 分隔`）：`anchor=8`，落在末条数据行，未被数据行截断。删除测试：把空壳分支换成「首个含 `---` 的行」（`for _, r := range rows { if shell == 0 && strings.Contains(r.raw, "---") { shell = r.lineNo } }`，去掉 `isSeparatorLine`）→ `TestIndexAppendAnchorFallsBackToEmptiedTable` FAIL、`TestIndexAppendAnchorSeparatorNotSubstring` 两个子例均 FAIL，测试确实钉住（已从 `$env:TEMP\spec.go.r2h.bak` 还原，`Select-String MUTATION` 零命中、`Get-FileHash` 与备份一致、`go build` exit 0）。

### F4 · minor · core/internal/specrune/spec.go:307-319

Evidence: `indexAppendAnchor` 用「`listed` 计数最多」选表，同段里导航表的同层链接条目更多时会抢走落点。实测：

```
## 何时读  | [a](./a.md) | [b](./b.md) | [c](./c.md) | [d](./d.md) |   （4 条）
## 文件清单 | [a](./a.md) |                                             （1 条）
anchor=10 → 指向 ## 何时读 的最后一行（文件清单最后一行是 19）
```

即新收录的行会被追加到导航表。HEAD 取「白名单段内最后一条 `| [` 行」，此处会落在文件清单表。影响是 `specs --fix` 把行放错表（内容仍可被 `index-ref`/孤儿检测认到，故不判 blocker）。

建议：选表时优先「既有 `skipTableRe` 行最多（行数）」，或明确按「表在段内最靠后」取，而不是 `listed` 计数。

- R1 open: 上列证据。
- R2 still open（判据换了，毛病没变）: 选表规则从「`listed` 计数最多」改成「`listed` 条数最多、并列取靠后」，Round 1 的复现体**仍然落错表**。端到端复跑原复现体（`## 何时读` 4 条同层链接 + `## 文件清单` 1 条）：

```
F4-origin anchor=10 ok=true
        # I

        ## 何时读
        | 场景 | 先读 |
        |---|---|
        | 一 | [a](./a.md) |
        | 二 | [b](./b.md) |
        | 三 | [c](./c.md) |
        | 四 | [d](./d.md) |
        | [new](./new.md) | (由 specs --fix 自动收录) | To fill |   ← 插进导航表
        ## 文件清单
        | 文件 | 说明 |
        |---|---|
        | [a](./a.md) | 甲 |
```

导航表里逐条列文件的写法（本仓 `.specrune/spec/index.md:77-86` 的 `## 何时读` 就是这种）永远比清单表链接多，所以「最多」在这类 index 上系统性选错。更糟的是新测试 `TestIndexAppendAnchorPrefersTableWithMostListed`（speccheck_test.go:1335）的第一个子例名为「导航表的同层链接更多」、`want: 8`——它把「选导航表」写成了**期望行为**，等于把 F4 固化成契约。这不是修好，是把回归钉成了规格。

建议（judgment，留给 fix 轮）：落点不能用「链接条数」排序。可用「表头列数 ≥ 3 且首列语义」这类结构信号不可靠，更稳的是「**文档里最后一张有 listed 的表**」（`count >= bestCount` → 无条件覆盖），它在本仓与三份模板上都落在清单表，且不依赖条目多少；或要求 `specs --fix` 在追加前用 `--dry-run` 报出目标表头，由人确认。

- R3 still open（原复现体已修，镜像形态仍错 → 见 F14）: 计数删干净了（`grep bestCount` 在 `core/internal/specrune/*.go` 里零命中），`TestIndexAppendAnchorPrefersTableWithMostListed` 已被 `TestIndexAppendAnchorLastCandidateTable`（speccheck_test.go:1384）取代，旧 `want=8` 的固化期望消失（现存唯一的 `want: 8` 在 `:1456`，属 `TestIndexAppendAnchorSeparatorNotSubstring`，与选表无关）。R2 复现体（导航表 4 链接在前、清单表 1 链接在后）实测 anchor=12 = 清单表末行，`TestSpecFixAppendsIntoLastCandidateTable` 端到端断言「导航表逐字未变 + 新行紧跟清单表末条数据行」通过。**但表序反过来时规则系统性选错**：本仓真实 index 实测 anchor=86（`## 何时读` 末行），比 R2 的 67（文件清单内）更差，记 F14。删除测试（见 Round 3）：把 `bestCount` 加回去 → 两条测试 FAIL。

- R4 fixed: 「挑一张表」这个判据整体删除（`indexAppendAnchor` 只在候选恰好一张时给 anchor，否则返回 0 + 候选位置），F4 的失效模式已不可达——原复现体（`## 何时读` 4 条同层链接 + `## 文件清单` 1 条）现在是 2 张候选 → anchor=0 并如实报「2 张候选表」。deletion test（Round 4）：把尾部改回「取最后一张候选」→ `TestIndexAppendAnchorRequiresUniqueCandidate` / `TestIndexAppendAnchorReportsCandidateLocations` / `TestSpecFixIndexAppendRefusesMultipleCandidateTables` 三个 FAIL，还原后哈希核对一致。

### F5 · minor · core/internal/specrune/spec.go:55,261-265

Evidence: 清单行里三种等价写法把**已收录**的文件报成孤儿（`mdLinkRe` 要求 `.md` 紧贴 `)`；`indexRowLinks` 用字面 `CutPrefix("./")` + `ContainsAny(name, `/\`)` 判同目录）：

```
| [b](./b.md#sec) |   → problems=1 index-orphan（b.md 已收录）
| [b](././b.md)   |   → problems=1 index-orphan
| [b](sub/../b.md)|   → problems=1 index-orphan
```

`path-ref` 侧的口径本来就剥 `#fragment`（consistency.md 的 `path-ref` 行），清单判据不剥是口径分裂。

- R1 fixed: `mdLinkRe` 放宽成 `\]\(([^)]+\.md)(?:[?#][^)]*)?\)`（spec.go:53-56），`indexRowLinks` 在判同目录前先 `filepath.Clean`（spec.go:256-265，`name == "."` 也排除）。新增回归测试 `TestIndexListToleratesLinkVariants`（core/internal/specrune/speccheck_test.go，覆盖带锚点/冗余 `./`/`sub/..` 三种写法，且同时断言 `parseIndexRefs` 侧）。修复后上述三种写法的 `problems=0`，`./sub/c.md`、`../d.md`、`/e.md`、外链仍不进 `parseIndexList`，断链（`./gone.md#x`）仍报 `index-ref`。(needs a fresh round)
- R2 verified（fresh round）: diff 上 `mdLinkRe` 仍是 `\]\(([^)]+\.md)(?:[?#][^)]*)?\)`（spec.go:53-56），`indexRowLinks` 先 `CutPrefix("./")` 再 `filepath.Clean`（spec.go:254-266）。`TestIndexListToleratesLinkVariants`（speccheck_test.go:1195）PASS。

### F6 · minor · core/internal/specrune/specfix.go:476,564

Evidence: 白名单删除后两处注释仍按旧判据写：`:476` `appendRef` 注释「向 Guidelines Index 表追加一行」、`:564`「插进 Guidelines Index / 文件清单 表的最后一条数据行之后」。读注释会以为判据仍是标题关键词。

- R1 fixed: 分别改成「向 index 清单表追加一行（fix-append）」与「插进 index 清单表（结构判据，标题文字不参与）的最后一条数据行之后」。(needs a fresh round)

### F7 · minor · .specrune/spec/consistency.md:44

Evidence: `{#index-orphan}` 整节已重写为结构判据（:95-101），但同文件 `:44` 的检查范围表仍写「文件清单（Guidelines Index / `文件清单` 表）」——同一个 slug 在一份 spec 里两种判据。`:113-115`「空的原因是结构上确实没有清单表」与 `:121-122`「失败面缩到『整份 index 没有任何同层表格链接』」同样被 F1/F2 的实测反驳。

- R1 open: 归 spec 同步（check 角色不改 spec，交主会话决定是否走 `specrune-update-spec`）。修 F1/F2 后这两句要么变准，要么需明确写进已知限制。
- R2 fixed（文本层面）: `:44` 已改成「围栏外连续的 `|` 行里指向同层 `.md` 的链接；结构判据，标题层级与文字都不参与」，与 `{#index-orphan}` 节同口径；R1 点名的两句过度承诺（「结构上确实没有清单表」/「失败面缩到…」）已删除，`grep 白名单|关键词` 在改后正文里只剩 `:121` 历史教训段（叙述历史，非断言当前行为）。两条承重墙都在：`:113` 只判直接子文件、`:114-116` 有清单才判（空集语义已改写为「整份 index 没有任何表行的同层链接」）。**但 spec 现在与实现同样过度承诺**：`:95-97`「表行里任何位置…就是本层收录」和 `:118` 追加落点「同层链接最多的那张表」都精确描述了本轮实现，而这两处在 F4/F9 下是错误行为（导航表被当成收录表、`--fix` 落错表）。也就是说 F7 的「文本不一致」修好了，但它变成了「文本与实现一致地错」——修法归 F4/F9，不在本项重复记。

### F8 · nit · core/internal/specrune/spec.go:251

Evidence: `refs` 用 `filepath.Join(dir, target)` 已清理，`listed` 曾用字面 `name`；两处口径不一致正是 F5 的根因。F5 修复后两条路径都清理过了，此处仅记录约定：`refs` 与 `listed` 必须同源派生。

- R1 fixed: 同 F5（`listed` 由清理后的 `name` 派生，`refs` 仍由 `Join(dir, target)` 派生，两者现在指向同一文件）。

### F9 · major · core/internal/specrune/spec.go:276-282

Evidence: 「任何围栏外连续 `|` 行都算表」这个新判据把**非清单的导航表**也纳进了 `parseIndexList`，于是导航表里的同层链接被当成「已收录」。孤儿检测从「整层静默跳过」变成「被导航表喂饱后静默通过」，同一类失效换了个入口。

面一：**漏报**（导航表收了、清单表没收到）

```
# B
## 何时读
| 场景 | 先读 |
|---|---|
| 导航 | [nav-only](./nav-only.md) |
## 文件清单
| 文件 | 说明 |
|---|---|
| [a](./a.md) | 甲 |
```

`nav-only.md` 与 `a.md` 都真实存在。实测：

```
NEW-criterion: problems=0 orphan=0
               list=[.specrune/spec/backend/a.md .specrune/spec/backend/nav-only.md]
HEAD-criterion(oldParseIndexRefs 复刻): [.specrune/spec/backend/a.md]
```

即 HEAD 会把 `nav-only.md` 判成孤儿（它在文件清单里缺席），现在不报。这正是本任务要修的那类「静默漏掉」——只是触发条件从「标题不匹配」换成「导航表里提过一嘴」。

面二：**误报**（index 只有导航表、没有文件清单表）

```
# B
## 何时读
| 场景 | 先读 |
|---|---|
| 导航 | [nav-only](./nav-only.md) |
（同层还有 a.md、b.md，都不在表里）
```

实测 `orphans=[a.md b.md]`。HEAD 因为段内无白名单标题而整份跳过，不报；现在报两条真错。`prd.md` 验收 4 只要求「没有任何表行同层链接时跳过」，这种「有导航链接但没清单」的形态落在两者的夹缝里，既不是 HEAD 行为也不是验收描述的行为。

本仓与三份模板都还没被这两面咬到（`.specrune/spec/index.md` 的 `## 何时读`（`:77-86`）确实列了同层 `.md`，但 `文件清单` 表是全的，所以 refs/list 与 HEAD 同集合；三份模板 index 只有一张表），所以 `specs --check` 仍绿——这是「测试与门禁都看不见」的典型形态，只能靠探针抓。

建议（judgment，留给 fix 轮）：需要重新定义「哪张表是清单表」，而不是「所有表都是」。候选：（a）取**文档里最后一张**含同层链接的表（本仓、三份模板、Round 1 的所有复现体都落在清单表）；（b）要求表有 ≥2 列且首列表头是文件名类词——但这又回到文字判据，不可取；（c）「所有表都是收录来源，但孤儿判定只在**至少一张表**命中某个结构信号时生效」——需要先想清楚信号。无论选哪条，都要先补一条「导航表 + 清单表」的端到端测试（当前 13 条新测试里一条都没有这种双表形态）。

- R3 fixed（改为可达性语义，判据问题被取消）: `parseIndexList` 现在取**全部**表行 `listed` 的并集（spec.go:342-362 经 `indexListRows` :276-282），`checkIndexOrphans`（speccheck.go:534-571）只保留两条承重墙——空集跳过、只判直接子 `.md`。实测三面：

```
P1 导航表列 nav.md + 清单表列 a.md + 沉默 silent.md → orphans=[silent.md]（面一漏报已消）
P2 只有导航表 + x.md y.md z.md 都没被列             → orphans=[x,y,z]（可达性的代价，见下）
P3 表行只链子目录 ./backend/、无同层 .md            → orphans=[]（空集跳过仍成立）
```

P2 是新口径的**预期行为**而非缺陷：`prd.md` 验收 3 明确「只出现在导航表里的不报」，`consistency.md:104-107` 也把代价写成了「只在导航表出现的文件不会被催进清单表」。但 spec 只写了这一半代价，没写「只有导航表时其余全报」这一半——本轮不单列 finding，随 F14 的正文订正一起补一句。

删除测试：把 `indexListRows` 改回「只取最后一张表」（`out = rows` 覆盖）→ `TestIndexOrphanReachabilityAcrossTables` FAIL（`nav.md` 被误报孤儿）、`TestSpecFixRemoveKeepsRowWithOtherLinks` 也连带 FAIL（该夹具的混合行在导航表里，找不到了）。已从 `$env:TEMP\spec.go.bak` 还原，`Get-FileHash` 与备份一致（`39D6D39F…`）。`TestIndexOrphanSkippedWithoutList` 仍绿。→ 测试真钉住，F9 闭合。

### F10 · major · core/internal/specrune/specfix.go:507-526

Evidence: `findIndexRowToRemove` 现在在**所有**表行里找目标，`fix-remove` 会把「一个活链接 + 一个断链」的导航行整行删掉。实测（`## 何时读` 里一行同时写 `[a](./a.md)` 与 `[gone](./gone.md)`）：

```
problem kind=index-ref ref=.specrune/spec/backend/gone.md
action  kind=fix-remove spec=.specrune/spec/backend/index.md ref=.specrune/spec/backend/gone.md
findIndexRowToRemove line=7 ok=true old="| 注入链 | [a](./a.md)、[gone](./gone.md) |"
--- 应用后 ---
## 何时读
| 场景 | 先读 |
|---|---|
            ← 整行消失，活链接 [a](./a.md) 与「注入链」这个导航说明一起没了
```

HEAD 的实现（`git show HEAD:core/internal/specrune/specfix.go`，`:507` 起）只在白名单段里删，`## 何时读` 不动。所以这是本轮把扫描面放宽后**新引入**的删除面：`spec_check.auto_commit` 默认开（consistency.md `:32-34`），这条删除会直接进 commit。

影响面比 F3（插错表）更大：插错表只是位置难看，删错行是丢内容，且丢的是「活链接 + 人写的说明」。收集端也没有护栏——`CollectSpecFixes` 只看 `problem.Kind == index-ref` 就给 `fix-remove`。

建议（judgment）：删行前要求「该行除目标链接外没有其它活链接」（`row.refs` 长度 == 1 或其余目标都存在），否则降级为 `skipped` 并如实报未修——宁可漏修，不可删掉还活着的导航。这条同时能兜住 F9 面二里那些被当成清单的导航行。

- R3 fixed（`.md` 链接面闭合，其余格式见 F13）: 守卫在 specfix.go:306-316，位置在**动作收集循环里、`edits` 应用之前**——被拒的 action 只是 `Applied:false`，同一报告的其它 action 照常应用，不存在「报告说未修但文件已被改」。数链接用的是同一份 `mdLinkRe`（spec.go:53-56），没有第二套正则。端到端实测（fixture：`## 何时读` 一行 `[norm](./norm.md)、[gone](./gone.md)` + `## 文件清单` 里一活一死两行）：

```
混合行   | 注入链 | [norm](./norm.md)、[gone](./gone.md) |  → 逐字保留（含「注入链」说明）
独链行   | [stale](./stale.md) | 已删 |                    → 正常删除
fixed=1 committed=true；混合行那条 action Applied=false
basis="该行还引用其它文件（共 2 个 .md 链接），删整行会丢引用，请手工处理"
```

删除测试：把守卫条件改成 `if n := 0; n > 1`（永不触发）→ `TestSpecFixRemoveKeepsRowWithOtherLinks` FAIL（混合行被删）。已从 `$env:TEMP\specfix.go.bak` 还原，`Get-FileHash` 与备份一致（`84E483E1…`）。→ 测试真钉住。**但「别的链接」只数了 `.md`**：`schema.json` / 外链 / `../proto/x.proto` 这些活链接仍会被连行删掉，见 F13。

### F11 · minor · core/internal/specrune/spec.go:198-207

Evidence: 缩进 4 空格的缩进代码块在本仓口径里**不是**围栏（consistency.md `:41` 与 `:80` 明说「缩进代码块现在不再被当围栏」），`fencedLines` 只跳 ``` / ~~~。于是缩进代码块里的示例表格被当成本层清单：

```
示例（缩进代码块）：

    | 文件 | 说明 |
    |---|---|
    | [x](./x.md) | 示例 |
```

实测 `list=[.specrune/spec/backend/x.md] refs=[...] anchor=7`。本仓实测 0 处这种形态（`^\s{4,}\|` 零命中），三份模板也没有，所以目前只是判据边界上的洞；但 spec 正文 `:95-97` 现在的写法是「表 = 围栏外连续 `|` 行」，没提缩进代码块，与 `:41` 的已知限制清单不同步。

建议：若接受这个洞，就在 `{#index-orphan}` 的「已知限制」里写一句（与 `:41` 同处口径）；若要堵，判据里加「行首缩进 ≥ 4 空格不算表行」——与 `fencedLines` 的缩进口径单独约定，别去动围栏状态机。

- R3 accept（记录现状，不修）: `TestIndexListIndentedBlockIsTable`（speccheck_test.go:1369）断言 `parseIndexList` = `[x.md]`、`anchor=7`，即把「缩进代码块里的表格按现状被当表」写成了可执行记录，与 `prd.md` 需求 4「以围栏口径为准、不新增缩进状态机」一致；`consistency.md:101-102` 也补了这句已知限制。本仓 `.specrune/spec/**` 里 `^\s{4,}\|` 仍是零命中，三份模板也没有，故仍记 minor、本轮不动。注意它与 F14 相互作用：缩进块里的示例表若带同层链接，也会成为候选表并可能抢落点——F14 若按「候选表必须唯一才自动追加」改，这条边界就不再能写坏文件。

### F12 · nit · core/internal/specrune/speccheck.go:251

Evidence: 白名单删除后这里仍写「index-ref：**指南表**是…」。判据已改成结构，注释却保留旧名词，读起来像还有「指南表」这个概念。

- R2 fixed: 改成「index-ref：index 清单表（结构判据，见 req:consistency#index-orphan）是「这个层有哪些规范」的权威清单，断链直接让清单失真」。

### F13 · major · core/internal/specrune/specfix.go:309-316

Evidence: F10 的守卫只数 `.md` 链接（`mdLinkRe`），所以「一个活链接 + 一个断链」里的**活链接只要不是 `.md`**，整行照删。实测三种形态（fixture：`## 文件清单` 里只有这一行 + 一个待收录的孤儿 `norm.md`）：

```
| 数据 | [schema](./schema.json)、[gone](./gone.md) |          → kept=false
| 外链 | [文档](https://example.com/doc)、[gone](./gone.md) | → kept=false
| 说明 | 见 [proto](../proto/x.proto)；已废弃 [gone](./gone.md) | → kept=false
应用后：整行消失，`.json` / 外链 / `../proto/x.proto` 这些活引用与人写的说明一起进 commit
```

守卫里 `n := len(mdLinkRe.FindAllString(old, -1))`（specfix.go:309）对这三种行都算出 `n=1`，于是走了删除分支并写 `Applied=true`，报告的 Basis 也不会提「其实还有别的链接」。

这违反 `prd.md` 需求 7 的第二半句（「行里还有别的链接时降级为「未修」并给出理由」）与 `consistency.md:119-120`「还有别的链接时不自动修」——两处写的都是「别的链接」，实现读成了「别的 `.md` 链接」。F10 的原始形态（活 `.md` 链接）已闭合，但同一类事故（删整行丢内容 + 默认 auto_commit，consistency.md:32-34）换了个触发面还在。

建议（judgment）：守卫的条件改成「该行除这条断链外**没有任何** `](` 链接」，而不是数 `.md`；行内链接的解析口径本来就该是全格式（`refs` 已经只收 `.md`，那是另一个用途）。判据若扩到全格式，也要顺手确认 `[x](a.md#frag)` 不会被算成两条。

- R4 verified: 端到端四种同行形态全部逐字保留并报 `[未修]`——`[s](./schema.json)`、`[e](https://example.com/x)`、`[p](../proto/x.proto)`，以及新试的「第二条断链 `[x](./gone2.md)`」（两条断链都报未修、行不动）；Basis 均为「该行还引用其它文件（不止这一个链接），删整行会丢引用，请手工处理」。对照的单链接断链行仍 `[已修] … （移除该行）` + 独立 commit，fix-remove 没有因守卫变严而全面失效。deletion test：把非 `.md` 目标改回 `continue` → `TestSpecFixRemoveKeepsRowWithNonMarkdownLinks` 两个子例 FAIL，还原后哈希一致。**唯一新差异在空格裸目标与反引号行，另记 F16。**

### F14 · major · core/internal/specrune/spec.go:300-320

Evidence: 「文档顺序上最后一张候选表」在**导航表排在清单表之后**时系统性选导航表——这正是本仓 `.specrune/spec/index.md` 的形状。实测（真实文件，只读探针）：

```
table 44..67 listed=22  首次 "| 文件 | 覆盖范围 |"      ← 文件清单
table 71..75 listed=0   首次 "| 目录 | 覆盖范围 |"
table 79..86 listed=7   首次 "| 场景 | 先读 |"          ← ## 何时读
anchor=86 → "| CLI 命令面与退出码契约 | [cli-contract.md](./cli-contract.md)、[cli-commands.md](./cli-commands.md) |"
appendIndexRow(真实 index, "zzz-probe.md") 插入在第 87 行：
  | [zzz-probe](./zzz-probe.md) | (由 specs --fix 自动收录) | To fill |
```

即新行写进两列的 `## 何时读` 表（三格落两列），而 R2 的计数规则在本仓给出的是 67（`文件清单` 内）。本轮把落点从「对的表」改成了「错的表」，只在本仓这个形态上更差。端到端复跑（夹具里铺真实 index + 一个孤儿）同样落在 `## 何时读` 之后。

两点后果：

1. `prd.md` 需求 6 的动机句（「落点不得按链接条数排序——导航表链接更多时会把新行系统性推进导航表」）在表序反过来时不成立：规则照样把行推进导航表，只是理由从「链接多」换成了「位置靠后」。`consistency.md:116-117`「导航表链接永远更多…（本仓 `.specrune/spec/index.md` 即此形态）」把这层代价写成了不存在的——本仓实测导航表 7 条、清单表 22 条，恰好相反。
2. 三份产品模板（backend/frontend/guides 各一张表，anchor=15/16/20）与 `guides/index.md`（anchor=29）不受影响；`CollectSpecFixes` 在本仓当前 actions=0，所以是潜伏缺陷——和 F9 当初一样，等来一个真孤儿就在本仓自己的 index 里写坏一行。

建议（judgment，交给 fix 轮）：既然「哪张表是权威清单」结构上不可判定（本任务自己的结论），就别在多张候选之间猜——**候选表恰好一张时才自动追加；多于一张时报未修，并在 Basis 里列出候选表的行号与表头**。这条规则纯结构（数候选个数），三份模板各一张候选所以仍自动修，本仓双候选则如实报未修、不写坏行。要改就得同时改 `TestIndexAppendAnchorLastCandidateTable` 的第一子例（它现在把「两份候选挑最后一份」写成了期望值）与 `:114-117` 的正文。

- R4 fixed（本轮实跑复核）: 建议照原样落地了，且实测闭合——本仓真实 `index.md` `anchor=0 cands=2`（L44 `| 文件 | 覆盖范围 |`、L79 `| 场景 | 先读 |`）、`runSpecFix` 全流程 `fixed=0 changedFiles=[]` 且该文件无 diff；注入孤儿的端到端报告列出两张候选并拒绝落点；三份模板各唯一候选、落在末条数据行之后且列数 3/3；deletion test 三个 FAIL。细节与退化分支分析见 Round 4 Notes。

### F15 · nit · core/internal/specrune/specfix.go:509-530

Evidence: `findIndexRowToRemove` 返回**第一条**命中行，于是同一条断链出现在两行里时，前面那行是多链接行 → 守卫拒绝 → 后面那条干净的独链接行也不会被删。实测：

```
| 注入 | [a](./a.md)、[gone](./gone.md) |   ← 第一条命中，守卫拒绝
| 孤链 | [gone](./gone.md) |                ← 可安全删，却没人删
结果：multiKept=true singleRemoved=false，报告 "该行还引用其它文件（共 2 个 .md 链接）"
```

不丢内容，且 `specs --fix` 后复检仍红会提示用户，属可接受行为；但报告里的「共 2 个」描述的是另一行的形态，容易让人以为报错行是那条独链接行。建议（可选）：找行时优先返回「目标即该行唯一 `.md` 链接」的那一行，找不到再退回首条命中。

- R4 verified: 四个优先级槽 `exactClean → exactAny → baseClean → baseAny` 实测选对行：混合在前/独链在后、独链在前/混合在后、两行都独链三种排列删掉的都是独链行；只有混合行时如实 `[未修]`。端到端四次都带 git 证据（`[已修] … （移除该行）` + 独立 commit），没有删错文件。

### F16 · major · core/internal/specrune/specfix.go:606-626 + core/internal/specrune/spec.go:247-270

Evidence: 抽取（`indexRowLinks` → `mdLinkRe`，不剥反引号，模式 `\]\(([^)]+\.md)(?:[?#][^)]*)?\)`）与删行守卫（`rowLinksBesides` → 先 `backtickRe.ReplaceAllString(old,"```")` 再 `proseLinkRe`，目标模式 `<[^)>]+>|[^)\s]+`）是两套枚举，边界上必然打架，而打架的方向会让 `--fix` 不收敛：

```
行: | 示例 | `[extra](./extra.md)`、[gone](./gone.md) |
  抽取  listed = [extra.md, gone.md]（反引号不剥，照数）
  守卫  proseLinkRe 剥掉反引号 → 只剩 gone → hasOtherLinksBesides=false → 删整行
  --fix 后复检: [index-orphan] .specrune/spec/backend/extra.md   ← 修出新错误
行: | 关联 | [带 空格](./a b.md)、[gone](./gone.md) |
  抽取  mdLinkRe 认 `](./a b.md)`  → listed = [a b.md, gone.md]
  守卫  proseLinkRe 的 [^)\s]+ 匹配不到带空格的裸目标 → 只看见 gone → 删整行
  --fix 后复检: [index-orphan] .specrune/spec/backend/a b.md
```

两条都端到端实测（`fixed=1`、目标行消失、`CheckSpecRefs` 立刻报出一个**新**孤儿），而且都是相对 HEAD 的回归——HEAD 的守卫数 `mdLinkRe` 命中数 `n>1` 才拒删，这两行在 HEAD 都是 `n=2` → 拒删 → 不产生新问题。后果正撞 spec 自己的闸门口径（`consistency.md:36`「修复后剩余真错误 > 0 退 1」）：`--fix` 把 1 个 `index-ref` 换成 1 个 `index-orphan`，commit 完仍红，再跑 `--fix` 又追加一行，来回震荡。

如实说明两处边界：按 CommonMark，`](./a b.md)`（目标含空格未用 `<>`）本身不是合法链接，删掉它不算丢活引用；反引号剥除更是 `prd.md` 需求 7 明写的口径（「行内反引号里的写法示例按同一口径剥掉不计」）。所以问题不在守卫，而在**抽取侧没有同口径**——`indexRowLinks` 既剥反引号也不排除带空格目标，于是「查得到所以不报孤儿」和「敢删所以删掉了唯一提及」永远差一格。真实 spec 树暂时没有 index.md 表行写反引号样例（只有 `.specrune/spec/consistency.md:43` 的路径行，不是 index），所以是潜伏的；下游项目的 index 只要有一行「示例：`[a](./a.md)`」就会每轮循环一次。

建议（judgment，交给 fix 轮）：一行里的链接集合只能有一份枚举——让 `indexRowLinks` 也走 `backtickRe` + `proseLinkRe`（`parseIndexList` 只从其中挑同目录 `.md`），或在 `appendIndexRow`/`checkIndexOrphans` 之后再跑一遍 `rowLinksBesides` 自校验。判据一改，`TestSpecFixRemovesSingleLinkRowDegradedByMixedTwin` 与新增的反引号/空格用例要一起补。

- R5 fixed（附两处未闭的边界，见 F20）: 枚举单点化成立。`mdLinkRe` 全仓零命中，index 路径上只剩一份 `](...)` 解析：`linkTargetRe`（`spec.go:56`，`\]\(([^)]*)\)`）+ `lineLinkTargets`（`spec.go:271-292`）。`grep '\]\('` 的其余命中都不在 index 路径上：`inlineLinkRe`（`speccheck.go:152`，仅 `speccheck.go:858` 的 line-anchor/token 检查用）、`proseLinkRe`（`speccheck.go:155`，仅 `speccheck.go:325` 的 path-ref 散文检查用）、`spectemplates_test.go:204` 的测试局部正则。消费者全部收敛：`parseIndexRefs`（`spec.go:393`）/`parseIndexList`（`:415`）/`findIndexRowToRemove`（`specfix.go:551`，经 `indexListRows` → `eachIndexTable` → `indexRowLinks`）、`rowLinksBesides`（`specfix.go:619`）、`appendIndexRow` 的候选判定（经 `indexAppendAnchor`）。F16 的两条原始证据实测都已不再复现：反引号示例行 `| 示例 | `[s](./sample.md)`、[gone](./gone.md) |` 现在逐字保留（`fixed=0`，报告 `[未修] … 该行含行内代码…`），带空格目标行 `| 关联 | [a b](./a b.md)、[gone](./gone.md) |` 也逐字保留（`fixed=0`，报告 `该行还引用其它文件`）；后者正是守卫侧口径统一生效的直接证据——旧的 `proseLinkRe` 口径只能看见 `./a`（截断）+`gone`，新枚举看见完整 `./a b.md`+`gone`，两条都判「还有别的链接」。收敛实测：文件名含空格 `b c.md` + 2 列候选表 + 含行内代码行的复合夹具，run1 `fixed=1`、run2 `fixed=0` 且文件逐字不变。

  以下是本轮实测的边界，均**与 HEAD 同形**（HEAD 的 `mdLinkRe = \]\(([^)]+\.md)\)` 对同样四行全部返回 `[]`），不构成本轮回归，另记 F20 跟踪。

### F17 · minor · core/internal/specrune/specfix.go:687-702

Evidence: `appendIndexRow` 固定写死三格 `| [name](./base) | (由 specs --fix 自动收录) | To fill |`，不读候选表的表头列数。三份产品模板恰好都是 3 列（backend `L9` / frontend `L9` / guides `L17` 实测 `cols=3`），所以模板路径上看不出问题；单候选的 2 列表会写成 3 格——本仓真实清单表正是 2 列（`.specrune/spec/index.md:44` `| 文件 | 覆盖范围 |`），探针在「2 列 + 唯一候选」的夹具上实测 `ok=true`，追加行 3 格 vs 表头 2 格。HEAD 同形，不是本轮引入，`prd.md` 也没要求列对齐；但 `consistency.md:117` 自己把「三格新行插进两列的表」当成 F14 的危害来论证，而这句话落到本该落的两列清单表上同样成立——那层自证说明形状问题没解决。

- R4 deferred: minor 且 HEAD 同形，不挡 green。建议下个任务按表头派生单元格（`strings.Count(hdr,"|")-1` 格）：2 列表写 `| [name](./base) | (由 specs --fix 自动收录) |`，并补一条 2 列候选表的测试（现有 `TestTemplateIndexHasSingleAppendCandidate` 只覆盖 3 列，抓不到）。

- R5 fixed: `tableColumns`（`spec.go:232-242`）+ `appendIndexRow`（`specfix.go:709-717`）按候选表表头派生格数，`cols<2` 归 2。实测 2/3/4 列表头分别得 2/3/4 格且行 pipe 数与表头一致；表头写法 `| 文件 | 说明 |`、` | 文件 | 说明 | `、缺收尾 `|` 的 `| 文件 | 说明` 都数对（后者 2 格）。无前导 `|` 的表头（`文件 | 说明`）不进入 `eachIndexTable`，`appendIndexRow` 返回 `ok=false` 而不写错行——与 `consistency.md:97`「表 = 围栏外连续以 `|` 开头的行」同一口径，不是新分歧。deletion test：把 `cols := tableColumns(...)` 换回 `cols := 3`，`TestAppendIndexRowCellCountFollowsHeader/两列候选表` FAIL（`实 得 "…| To fill | To fill |"`）。

### F18 · major · .specrune/spec/consistency.md:30-31

Evidence: `--fix` 段仍是旧口径「**移除清单行不丢内容**：`index-ref` 只在**该行唯一的 `.md` 链接**就是那条断链时删整行，否则降级为「未修」」。它与三处冲突：本轮实现（`hasOtherLinksBesides` 数全部 `proseLinkRe` 链接）、同一文件 `:120-122`（「该行除这条断链外没有任何别的链接」）、`prd.md` 需求 7（「口径与 path-ref 检查同一份 `proseLinkRe`」）。HEAD 时这句话是准确的（HEAD 守卫 `len(mdLinkRe…)>1` 拒删 ≈「只有一条 `.md` 链接」），本轮换了判据却没同步这句，于是 spec 在同一段描述里自相矛盾。`check.jsonl` 指定的正是这份文件，`prd.md` 需求 9 要求正文同步；照旧读，下一个会话会认为实现错了。

- R4 open: 改成「`index-ref` 只在该行除这条断链外没有任何别的 markdown 链接（`proseLinkRe` 同口径，行内反引号剥掉不计）时删整行，否则降级为「未修」（req:consistency#index-orphan）」，与 `:120-122` 互指，约 52 字，净增约 20 B。

- R5 fixed: `consistency.md:30-31` 现在是「`index-ref` 只在**该行除目标外没有其它 markdown 链接、也不含行内代码**时删整行，否则降级为「未修」」，与实现逐条对得上：`specfix.go:311` 的行内代码闸门（任意反引号即拒删）+ `specfix.go:321` 的 `hasOtherLinksBesides`。与同文件 `:119-122`（「除这条断链外没有任何别的链接、且不含行内代码」+ `lineLinkTargets` 单点权威）不再自相矛盾，也与 `prd.md` 需求 7 一致（口径差异只在守卫更保守，见 F21）。旧口径「该行唯一的 `.md` 链接」全仓零残留（`grep '唯一的 \.md' .specrune/spec` 无命中）。

### F19 · minor · .specrune/spec/consistency.md:118

Evidence: 过度承诺。原文「`--fix` 是便利不是权威（清单表删空后它是唯一候选，兜底照旧）」，但「删空后仍唯一」只在**别处没有同层链接表**时成立。本仓实测：把 `.specrune/spec/index.md` 文件清单的 22 行数据全删空（只留表头 + 分隔行）→ `anchor=0 cands=2`（空壳 `L44 | 文件 | 覆盖范围 |` + 上移后的 `## 何时读`），`appendIndexRow` 直接拒写。也就是说本节正在讨论的这个仓库，恰恰是「清单表删空也不兜底」的形态；而 `:114-117` 用同一份文件论证 F14，两段互相打脸。

- R4 open: 限定成「别处没有同层链接表时，删空的清单表就是唯一候选」，同时把这句压到 52 B（原 57 B），顺带给 F18 腾字节。不判 major：实现行为正确，只是正文把条件省了。

- R5 fixed: `:117` 现在是「清单表被删空后只是个**空表壳候选**，候选不唯一时仍报未修」，过度承诺已撤回——「空壳只是候选」+「候选不唯一仍报未修」两句正好复述 `indexAppendAnchor`（`spec.go:383-386`：`len(candidates) != 1` 返回 0）。本仓实测仍是 `cands=2`，按新文案它属于「候选不唯一 → 未修」，不再与 `:114-116` 的 F14 论证打架。`grep '兜底' .specrune/spec/consistency.md` 无命中，旧句零残留。

### F20 · minor · core/internal/specrune/spec.go:271-292（`lineLinkTargets` 归一顺序）

Evidence: 新枚举器的注释写「去首尾空白 → 剥 `<` `>` → 带标题时在第一个 `"` 之前截断」，代码也是这个顺序（`spec.go:276-285`）。于是 `<目标> "标题"` 这种 CommonMark 合法写法先剥尖括号、再 `CutSuffix(">")` 失败（串尾是 `"标题"`），标题也就不再被截断：

```
行: | [b c](<./b c.md> "标题有空格") | 说明 |
  lineLinkTargets → ["./b c.md> \"标题有空格\""]
  indexRowLinks   → 不以 .md 结尾 → refs=[], listed=[]
  实测 CheckSpecRefs → [index-orphan] .specrune/spec/backend/b c.md（其实已收录）
  实测 --fix run1 → 追加第二行 | [b c](./b c.md) | To fill |（重复条目），run2 fixed=0
```

同理 `[a](./a(1).md)`、`[a](docs(1).md)` 被 `[^)]*` 在第一个 `)` 处截断成 `./a(1` / `docs(1` → 完全不进 refs/listed。端到端实测（`a(1).md` 孤儿、已入库且文件存在）：run1 `fixed=1 lines=8`、run2 `fixed=1 lines=9`、run3 `fixed=1 lines=10`，每轮追加一条同样的 `| [a(1)](./a(1).md) | To fill |` 并各产生一个 commit——**不收敛**。

两条都**与 HEAD 同形**，不是本轮回归：HEAD 的 `mdLinkRe = \]\(([^)]+\.md)\)` 对 `](./a(1).md)`、`](docs(1).md)`、`](<./a b.md>)`、`](<./a.md> "tt")` 全部返回 `[]`（探针实跑），HEAD 的 `appendIndexRow`（HEAD `specfix.go:504-540`）只要见到 `| [` 行就追加，所以 HEAD 的循环形态一致。真实 spec 树里没有这两种写法（37 条表行 0 条），因此不挡本轮。

建议（judgment，交给后续任务）：把 `lineLinkTargets` 改成「先截标题、再剥尖括号」——例如按 CommonMark 先取 `](...)` 内容，若有「空格+`"`」则切掉标题尾巴，然后 `CutPrefix/CutSuffix("<",">")`；`[^)]*` 换成支持嵌套括号的扫描或 `(?:[^()]|\([^()]*\))*`，可以让带括号文件名不再截断。改前要注意 `TestIndexRowLinkTargetForms`、`TestSpecFixConvergesOnOrphanWithSpaceInName` 两个用例的期望值。

- R5 open: minor，HEAD 同形，不挡 green。带括号文件名的不收敛是既有缺陷，建议单开任务（验收：`a(1).md` 孤儿连跑三次 `--fix` 第二次起 `fixed=0`）。

### F21 · nit · core/internal/specrune/specfix.go:311-320（行内代码闸门的代价与文案）

Evidence: 闸门按「行内有任意反引号就拒删整行」实现。真实感场景实测：`| [Logging](./logging.md) | 用 `slog` 记录 |`，`logging.md` 入库后删除 → `fixed=0`，行逐字保留，报告 `[未修] … 依据: 该行含行内代码（链接写法示例），删整行会丢内容，请手工处理`。代价评估：**可接受**。一是它只作用于 `index-ref` 的删行分支，而删行本身罕见；二是方向正确（宁可漏修，不可丢内容），且比 HEAD 更安全——同样这行在 HEAD 会被删（HEAD 只数 `mdLinkRe` 命中数，`slog` 不算链接 → 视为独链 → 删掉「用 `slog` 记录」）。二是真实影响面有限：本仓 `.specrune/spec/index.md` 37 条表行里有 9 条含行内代码，但其中 0 条的行内代码里含 `](`，所以都是「本来也不会走到删行」的行。

两处可改进（nit，都不挡 green）：

1. **文案不匹配**：`slog` 不是「链接写法示例」。建议改成「该行含行内代码，自动删整行可能丢内容，请手工处理」，去掉「（链接写法示例）」四字，让它对两种情形都成立。
2. **闸门可以更窄**：只在「行内代码段里出现 `](`」时才算示例并拒删。探针实测窄判据能区分两种情况：

   ```
   行: | 示例 | `[s](./sample.md)`、[gone](./gone.md) |   宽=true 窄=true  → 拒删（正确）
   行: | [Logging](./logging.md) | 用 `slog` 记录 |          宽=true 窄=false → 放宽后可自动删（内容只剩说明）
   行: | [a](./a.md) | `config.yaml` 示例 |                 宽=true 窄=false → 放宽后可自动删
   ```

   取舍：窄判据会重新引入「删行带走人写说明」的窗口（第二、三行删掉就丢了「用 `slog` 记录」/「`config.yaml` 示例」），与「不可丢内容」的立场相反。所以**建议只改文案，不动判据**；若下游反馈「修不动」，再考虑窄化。

## Rounds

### Round 1 — 2026-11-18

Diff: working tree vs HEAD（`.specrune/spec/consistency.md`、`.specrune/spec/guides/index.md`、`core/internal/specrune/{spec.go,speccheck.go,speccheck_test.go,specfix.go}`）

Reviewer: specrune-check

Candidate: red

New: F1, F2, F3, F4, F5, F6, F7, F8

Verified: none（首轮，无既有 finding）

Notes:

- **测试确实钉住了 bug**（主会话疑点 5）：把 `spec.go` / `speccheck.go` / `specfix.go` checkout 回 HEAD、保留新增测试并加一个 `parseIndexList` 桩后，5 条新测试全红（`TestParseIndexRefsStructuralCriterion`、`TestParseIndexRefsNeutralHeading`、`TestIndexListOnlySameDirTargets`、`TestParseIndexRefsSkipsFencedTable`、`TestIndexOrphanGuidesStyleIndex`），原有 `TestIndexOrphanCleanWhenListed` / `TestIndexOrphanSkippedWithoutList` / `TestParseIndexRefsRecognizesFileInventory` 仍 PASS。已恢复工作树。
- **下游项目未引入新报错**（疑点 3）：把 `backendSpecDocs()` / `frontendSpecDocs()` / `GuidesSpecDocs()` / `SpecDocsForLayer` 原样铺进临时仓库后 `CheckSpecRefs` = 0 problem，三份模板 index 的 `refs` 与 `list` 均等于表行数（guides 2/2、backend 5/5、frontend 6/6）。
- **`appendIndexRow` 的 `filepath.Dir(ref)`**（疑点 4）：与传 `sf.Path` 等价——`indexAppendAnchor` 只用它推 `filepath.Dir`，且孤儿 `ref` 恒为 `<index 目录>/<file>.md`。不列为 finding。
- **`## 临时表` 段被纳入**（疑点 2 前半）：本仓 `.specrune/spec/index.md` 现 `refs=23 / list=22`，与 HEAD 白名单实现同集合（`old=23 / new=23`，无差集），未产生新报错；落点仍在 `文件清单（Guidelines Index）` 表（anchor=67）。真正的风险是 F4 的选表规则，不单是这一段。
- 项目检查：`gofmt -l internal/specrune` 空、`go build ./...` exit=0、`go vet ./internal/specrune` exit=0、`go run ./cmd/specrune specs --check` exit=0（含 R1 修复后复跑）。`go test ./internal/specrune/` 唯一 FAIL 仍是既有的 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`spec\subagents.md 32769 B`，触顶 32768 B），与本任务无关，不计入 finding。
- 本轮编辑了 `spec.go`、`specfix.go`、`speccheck_test.go`（F5/F6/F8），因此本轮不能是 green candidate；F1–F4 属判据/落点的语义选择，只报告不改。

### Round 2 — 2026-11-18

Diff: working tree vs HEAD（`.specrune/spec/consistency.md`、`.specrune/spec/guides/index.md`、`core/internal/specrune/{spec.go,speccheck.go,speccheck_test.go,specfix.go}`）

Reviewer: specrune-check

Candidate: red

New: F9, F10, F11, F12

Verified: F1 fixed, F2 fixed, F3 fixed, F4 **still open**（判据换了、落点仍错，见该条 R2 记录）, F5 verified, F6 verified, F7 fixed（文本层面）, F8 verified

Notes:

- **F1 真根治**：`inSection` / `flushSection` / `sectionHasList` / `skipTableRe` 全部删除，`grep` 在 `core/internal/specrune/*.go` 与 `.specrune/spec/*.md` 里零命中（探针文件已删）。形态探针 7 种（`####`、`######`、无标题纯表格起手、frontmatter 起手、标题与表格间无空行、Setext 标题、`## `）全部正常报孤儿，没有一种静默跳过。
- **F2 真根治**：与 HEAD 旧实现做差集，`.specrune/spec/index.md` old=23 / new=23 / lost=[]，`guides/index.md` old=0 / new=11（修好的增益），second-cell / third-cell / no-whitelist 形态全是 lost=[] 的增益。`index-ref` 覆盖面确实 ≥ HEAD。
- **F3 真根治**：端到端复跑 R1 的两个复现体，anchor 分别落在 `## 文件清单` 的分隔行（12）与末条数据行（8），`## 何时读` 未被触碰；`isSeparatorLine` 对 `|---|`、`| :--- |`、`|:-:|`、`| --- |`、`|--- | ---|`、`| - | - |`、`|\t---\t|` 全 true，对 `|`、`| -x- |` false。
- **删除测试（mutation）实测**：MUTATION-1（`eachIndexTable` 加 `## ` 门）→ F1 两条测试 FAIL；MUTATION-2（`indexRowLinks` 加 `| [` 门）→ F2 两条测试 FAIL；MUTATION-3（空壳分支换成「首个含 `---` 的行」）→ F3 两条测试 FAIL。三次 mutation 后均从备份还原，`Select-String MUTATION` 零命中、`Get-FileHash` 与备份一致、`go build` exit 0。→ F1/F2/F3 的测试是真钉住的；**F4 的测试反而固化了错误行为**（见 F4 的 R2 记录）。
- **新判据的副作用是本轮最重要的问题**：`specs --check` 与本仓真实 index 都不动（`refs=23 / list=22`，与 HEAD 同集合；`CollectSpecFixes` 干跑 actions=0 / skipped=64；anchor=67 仍在 `文件清单` 表里），但构造「导航表 + 清单表」的同层链接后，孤儿检测**漏报**（F9 面一）、`--fix` **删掉含活链接的导航行**（F10）。这两种形态在现有 13 条新测试里一条都没覆盖——`TestIndexAppendAnchorPrefersTableWithMostListed` 的第一子例甚至把「导航表抢落点」写成了期望值。门禁绿 ≠ 行为对。
- **未被咬到的原因**：本仓 `.specrune/spec/index.md` 的 `## 何时读`（`:77-86`）确实列了同层 `.md`，但 `文件清单` 表是全的，所以 list 集合更大、结论不变；三份模板 index 各自只有一张表。也就是说这两条 finding 目前是**潜伏**的，但在真实下游项目里「index 里写一张场景导航表」是极常见写法（本仓自己就这么写）。
- **缩进代码块**（F11）与 F4/F9 同源：判据只认「围栏外连续 `|` 行」，而本仓口径明确缩进 4 空格不算围栏，于是缩进代码块里的示例表格进了清单。本仓实测 0 处该形态，仅记 minor。
- 项目检查（本轮复跑）：`gofmt -l internal/specrune` 空、`go build ./...` exit=0、`go vet ./internal/specrune` exit=0、`go run ./cmd/specrune specs --check` exit=0（55 文件 / 752.2 KB / 11734 行）。`go test ./internal/specrune/` 唯一 FAIL 仍是既有的 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`spec\subagents.md 32769 B`），与本任务无关，不计入 finding。
- **本轮编辑了 `core/internal/specrune/speccheck.go:251`**（F12，纯注释），因此本轮不能是 green candidate；F9–F11 属判据与删除面的语义选择，只报告不改，留给 fix 轮决定。所有探针测试文件（`zz_probe_r2*.go`）已删除，工作树只剩本轮应有的改动。

### Round 3 — 2026-11-18

Diff: working tree vs HEAD（`.specrune/spec/consistency.md`、`.specrune/spec/guides/index.md`、`core/internal/specrune/{spec.go,speccheck.go,speccheck_test.go,specfix.go,specfix_test.go}`）

Reviewer: specrune-check

Candidate: red

New: F13, F14, F15

Verified: F1–F3 fixed（R2 已验，本轮未回归）, F4 **still open**（计数删净了，但同一规则在相反表序上换了个方向选错，见 F14）, F5–F8 verified（本轮未触碰）, F9 fixed, F10 fixed（`.md` 面；非 `.md` 面积见 F13）, F11 accept（记录现状）, F12 verified

Notes:

- **F9 真的换成可达性，不是把洞搬走**：`parseIndexList` = 全部表行 `listed` 并集，检测侧只剩两条承重墙。三面实测（P1 双表只报沉默文件 / P2 只有导航表时其余全报 / P3 无同层链接跳过）与读数一致。P2 是新口径的**代价**而不是 bug：`prd.md` 验收 3 与 `consistency.md:104-107` 都明确接受，但 spec 只写了「不会被催进清单表」，没写「只有导航表时其余全成孤儿」这一半，订正时补一句。
- **F10 的守卫位置正确**：在动作收集阶段（`edits` 应用前），报告 `Applied:false` 时文件确实没动；端到端混合行逐字保留、独链行正常删除、`fixed=1 committed=true`。数链接复用 `mdLinkRe`，无第二套正则。**但只数 `.md`**，`.json` / 外链 / `../proto/x.proto` 仍会被连行删掉（F13）。
- **F4 的替换把问题翻转了**：`bestCount` 零残留，旧测试与 `want=8` 固化期望消失（现存 `want: 8` 属分隔行用例，无关）。但「最后一张候选表」在本仓真实 index 上给出 **anchor=86 = `## 何时读` 末行**（R2 是 67 = `文件清单` 内），`appendIndexRow` 会把三格新行写进两列的导航表。`specs --fix` 当前 actions=0，所以是潜伏的；一来真孤儿就写坏本仓自己的 index。父会话「干跑落点在 `文件清单`」的说法与实测不符（F14）。
- **删除测试（3 次 mutation，均恢复并核对哈希）**：
  - `indexListRows` 改回「只取最后一张表」→ `TestIndexOrphanReachabilityAcrossTables` FAIL（`nav.md` 误报孤儿）+ `TestSpecFixRemoveKeepsRowWithOtherLinks` FAIL。
  - 把 `bestCount` 加回 `indexAppendAnchor`（取 listed 最多的表）→ `TestIndexAppendAnchorLastCandidateTable` 两个子例 FAIL + `TestSpecFixAppendsIntoLastCandidateTable` FAIL。
  - 守卫改成 `if n := 0; n > 1`（永不触发）→ `TestSpecFixRemoveKeepsRowWithOtherLinks` FAIL。
  - 还原后 `Get-FileHash`：`spec.go = 39D6D39F5DDEF20773E2E53B902A66ACEDEC37306F9306C46725E4877786D677`、`specfix.go = 84E483E1E19949633083583FD78E661ECF928410C9C8EC094E120B6F57B8221B`，与备份一致；`grep MUTATION|bestCount` 零命中。→ 本轮没有把错误行为固化成期望值（R2 的教训未重演）。
- **门禁与体积**：`gofmt -l internal/specrune` 空、`go build ./...` exit 0、`go vet ./internal/specrune` exit 0、`specs --check` exit 0（55 文件 / 752.6 KB / 11734 行，问题集与 HEAD 逐条比对 64 vs 64、双向差集为空）。`go test ./internal/specrune/` 唯一 FAIL 仍是既有的 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`subagents.md` 32769 B），不计 finding。三份产品模板铺进临时仓库后 `CheckSpecRefs` = 0 problem（backend 5/5、frontend 6/6、guides 2/2，anchor 分别 15/16/20，都落在清单表）。
- **`consistency.md` 体积建议（不代改，只报）**：现 32733 B / 上限 32768 B，只剩 35 B。可删的是 `:122-126` 的三次迭代叙述（632 B），压成一行规则+一行理由即可：

  ```
  **历史教训（三次同根事故）**：标题关键词白名单、「`## ` 切段」与「任意表格都是清单表」三次各静默失效一次——漏认 `## 文件清单` / `## Available Guides`、把 `## 何时读` 当收录表；故改为按可达性取并集、只留结构事实（细节见 git 历史）。
  ```

  该行 323 B，净省 **309 B**（余量 35 → 344 B），够容纳 F14 需要的正文订正（`:116-117` 那句「导航表链接永远更多 / 本仓即此形态」实测为反，得改成「表序决定落点；多张候选时按 F14 建议报未修」）。若要更省，`:104-107` 的「代价」段（438 B）与 `:109-112` 的抽取口径段（398 B）还能各压掉 1/3，但那两段是承重墙的唯一说明，不建议动。
- 本轮只编辑了本文件（`review.md`）；三处 mutation 全部还原、探针文件 `zz_probe_r3*` 已删除。判定 red 的原因是 F13/F14 属实现语义选择（guard 的链接口径、候选表唯一性），留给 fix 轮，不在 review 轮改代码。未 commit。

### Round 4 — 2026-11-18

Diff: working tree vs HEAD（`.specrune/spec/consistency.md`、`.specrune/spec/guides/index.md`、`core/internal/specrune/{spec.go,speccheck.go,speccheck_test.go,specfix.go,specfix_test.go}`）；`.specrune/spec/index.md` 无 diff

Reviewer: specrune-check

Candidate: red

New: F16, F17, F18, F19

Verified: F1–F3 verified（未触碰，`TestIndexListIndentedBlockIsTable` / `TestIndexAppendAnchorSeparatorNotSubstring` 全绿）, F4 fixed（判据整体删除，见下）, F5–F8 verified（未触碰）, F9 verified（`indexListRows` 仍是全表并集，`TestIndexOrphanReachabilityAcrossTables` 绿；正文缺的那半句仍在，见体积建议）, F10 verified（单 `.md` 面被 F13 的宽口径覆盖，对照行实测删除正常）, F11 accept（记录现状）, F12 verified, F13 verified, F14 verified, F15 verified

Notes:

- **F14 真闭合，且没把问题搬走**：本仓真实 `.specrune/spec/index.md`（12024 B）实测 `indexAppendAnchor(".specrune/spec", body)` → `anchor=0, cands=2`，候选为 `L44 | 文件 | 覆盖范围 |`（anchor=67，22 条）与 `L79 | 场景 | 先读 |`（anchor=86，7 条），行号与表头原文都对得上。`runSpecFix{AutoCommit:false}` 在本仓跑完整流程 → `actions=64 fixed=0 skipped=64 changedFiles=[]`，`.specrune/spec/**` 逐字节未变，`index.md` 无 diff。夹具里注入真孤儿后再跑，报告原文是「`index 里有 2 张候选表（L44 | 文件 | 覆盖范围 |；L79 | 场景 | 先读 |），无法判断该追加到哪张，未收录；请人工选表后补行`」，两处位置准确。三份产品模板各唯一候选，端到端追加的落点是末条数据行之后、列数 3/3 对齐（backend `L9`、frontend `L9`、guides `L17` 三张表恰好都是 3 列）。deletion test（把尾部改回「取最后一张候选」）→ 三个测试 FAIL，还原后哈希核对一致。
- **退化分支检查（父会话担心的「废功能」）**：0 候选只在整份 index 既没有一张带同层链接的表、也没有「表头+分隔行」空壳时出现（纯散文 index、只有异层/外链表）；多候选需要两张表都含同层 `.md` 行。三份产品模板各一张候选、本仓 `guides/index.md` 一张候选，所以自动追加在正常形态下都工作，`--fix` 没有退化成永远不动。**唯一的过度承诺**是 `consistency.md:118` 的「清单表删空后它是唯一候选，兜底照旧」——本仓实测把清单表 22 行数据全删空后仍是 2 候选（空壳 + `## 何时读`），这句话在本仓不成立，需要限定成「别处没有同层链接表时」（记 F19）。
- **F13 真闭合**：四种同行形态端到端全部逐字保留 + `[未修]` + Basis「该行还引用其它文件（不止这一个链接），删整行会丢引用，请手工处理」——`[s](./schema.json)`、`[e](https://example.com/x)`、`[p](../proto/x.proto)`，以及新试的「第二条断链 `[x](./gone2.md)`」（两条断链都报未修、行不动，方向安全）。对照的单链接行 `[已修] … （移除该行）` + 独立 commit，说明守卫没有紧到让 fix-remove 失效。deletion test（非 `.md` 目标改回 `continue`）→ `TestSpecFixRemoveKeepsRowWithNonMarkdownLinks` 两个子例 FAIL。
- **F15 真闭合**：四个优先级槽端到端四次都选对——混合在前/独链在后（`firstKept=true secondKept=false`，`[已修] L9`）、独链在前/混合在后、两行都独链、只有混合行（如实 `[未修]`）。没有删错文件，`norm.md` 这类旁引用逐字保留。
- **两套链接口径在边界上打架（F16）**：抽取用 `mdLinkRe`（不剥反引号、认带空格裸目标），守卫用 `proseLinkRe`（剥反引号、不认带空格裸目标），于是「行内反引号示例」与「`[带 空格](./a b.md)`」两种行会被删掉整行、随即复检报出新孤儿——`--fix` 一轮把 1 个 `index-ref` 换成 1 个 `index-orphan`，commit 完仍 exit 1，再跑又追加一行。两条都实测，且都是相对 HEAD 的回归（HEAD 数 `mdLinkRe` 命中数，这两行 `n=2` 会拒删）。真实 spec 树暂未踩到（`.specrune/spec/consistency.md:43` 的路径行不是 index 表），属潜伏。方向是对的（守卫按 prd 需求 7 剥反引号），缺的是抽取侧没同口径。
- **`TestSpecFixAppendsIntoLastCandidateTable` 没有固化错误期望**：夹具被改成「导航表不写任何链接」（`| 写规范 | 见文件清单 |`），断言要求导航表逐字未变、新行紧跟清单表末条数据行——这正是 `prd.md` 验收 37 的「唯一候选」合法场景，不是把「导航表当散文」当化简。唯一遗留是测试名与注释仍写「最后一张候选表」，与实现的「唯一候选」不一致，建议顺手改名（不动断言，nit 级）。
- **删除测试三次（mutation，均恢复并核对哈希）**：F14 尾部改「取最后一张候选」→ `TestIndexAppendAnchorRequiresUniqueCandidate`（两表都链接同层则不猜 `want 0 got 10`；两张同形表不猜 `want 0 got 11`）+ `TestIndexAppendAnchorReportsCandidateLocations`（「两表都是候选时不该给落点，实际 13」）+ `TestSpecFixIndexAppendRefusesMultipleCandidateTables`（「真实 index 形态应有 2 张候选且无落点，实际 anchor=48」）FAIL；F13 非 `.md` 目标改 `continue` → `.json` / `../proto/x.proto` 两个子例 FAIL（外链子例仍绿，因为 `://` 走的是更早的 `return true`，说明该子例单独不足以钉住 F13）；F15 槽位砍成 `{exactAny, baseAny}` → `TestSpecFixRemovesSingleLinkRowDegradedByMixedTwin` FAIL（「独链断链行应被删除，实际仍在」）。还原后 `spec.go=55463249…E3CA`、`specfix.go=1D385CC6…92E2`、`speccheck.go=FEDEF59D…0682`，`gofmt -l internal/specrune` 空、`go build ./...` exit 0。→ 三处新测试都真钉住实现，没有把 Round 3 的行为固化成期望值。
- **门禁**：`go test ./internal/specrune/`（87.66s，exit 1）唯一 FAIL 仍是既有的 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`.specrune/spec/subagents.md` 32769 B vs 32768 B，纯 HEAD 同样失败），不计 finding、不动该文件。`go test ./...` 其余包（`cli` / `ipc` / `jscompat` / `mem` / `ui`）全绿。`specs --check` exit 0。
- **正文准确性（逐句核对过）**：`:42` / `:46` 两行的结构判据与并集口径准确；`:97-102` 表判据 + 单一实现 + 缩进块已知限制准确；`:109-112` 两条承重墙（只判直接子文件、有表行链接才判）仍在；`:114-117` 的「7 条导航 vs 22 条清单」实测为真（`L79–L86` 恰 7 处 `](./…md)`、`L44–L67` 恰 22 条），`## 何时读` 与文件清单在本仓确实都是 2 列，所以「三格新行插进两列的表」这句在**两张表上**都成立——但也就暴露了 F17（追加行永远写死 3 格，不按表头列数派生）；`:120-122` 的删行口径与实现一致，但顺带写的「反引号按 `proseLinkRe` 同口径剥掉」在抽取侧尚未成立（F16）。残留旧口径只有 `:30-31`（F18）。
- **`consistency.md` 体积建议（不代改，只报）**：现 32553 B / 上限 32768 B，余量 215 B。F18 那句改写净增约 20 B，所以必须同时腾出空间，建议三处：

  1. `:124-125`（221 B）压成一行 168 B，**净省 53 B**：
     ```
     **历史教训**：三种猜法（标题词表 → 任意 `|` 行 → `## ` 切段）各在一个方向静默失效一次，结论是删掉问题，按可达性取并集。
     ```
  2. `:118` 的 `（清单表删空后它是唯一候选，兜底照旧）`（57 B）既要修过度承诺又能压字，换成 `（别处没有同层链接表时，删空的清单表就是唯一候选）`（52 B），**净省 5 B**。
  3. `:106-107` 的 `但它比按「哪张表权威」分类便宜，那个判据两头都错且不可结构判定。` 与 `:124-125` 的历史教训重复，压成 `（那个判据两头都错，见下）`，**约省 20 B**。

  三项合计约 −78 B，扣掉 F18 的 +20 B，余量 215 → 约 273 B。要补 F9 那半句（「整层只有导航表时，其余直接子文件全报孤儿」，约 +40 B）也放得下，落完仍有约 233 B。`:109-112` 的抽取口径段是承重墙的唯一说明，不建议动。
- 本轮未改任何实现与 spec，只编辑本文件（`review.md`）；两批探针 `zz_probe_r4*` 已全部删除（`git status --short` 只剩 7 个预期改动 + 任务目录）。判 red 的原因是 F16/F18 各有一条 major：F16 属链接枚举口径的统一（judgment，要给 `indexRowLinks` 换口径并补测试），F18 属 spec 正文一句话的同步（机械但必须改，否则 spec 与实现互指为错）。未 commit。

### Round 5 — 2026-11-18

Diff: working tree vs HEAD（`.specrune/spec/consistency.md`、`.specrune/spec/guides/index.md`、`core/internal/specrune/{spec.go,speccheck.go,speccheck_test.go,specfix.go,specfix_test.go}`）；`.specrune/spec/index.md` 无 diff

Reviewer: specrune-check

Candidate: green

New: F20 (minor), F21 (nit)

Verified: F1–F15 未见回归（`TestIndexListIndentedBlockIsTable`、`TestIndexAppendAnchorRequiresUniqueCandidate`、`TestIndexAppendAnchorReportsCandidateLocations`、`TestIndexOrphanReachabilityAcrossTables`、`TestSpecFixRemoveKeepsRowWithOtherLinks`、`TestSpecFixRemovesSingleLinkRowDegradedByMixedTwin` 全绿）, F16 **fixed**, F17 **fixed**, F18 **fixed**, F19 **fixed**, F20 open（minor，HEAD 同形）, F21 open（nit）

#### 为什么是 green

F16 是 Round 4 唯一的 major，也是红色的全部理由：抽取与守卫两套链接枚举在边界上打架 → 删掉含活引用的行 → 复检报新孤儿 → 不收敛。本轮实测确认这条已经闭合：`mdLinkRe` 全仓零命中，index 路径上只剩 `lineLinkTargets` 一份枚举，五处消费者（`parseIndexRefs` / `parseIndexList` / `indexAppendAnchor` / `findIndexRowToRemove` / `rowLinksBesides`）全部收敛到它，且 F16 的两条原始证据（反引号示例行、带空格目标行）端到端实测都变成「逐字保留 + 报未修」而不是删行。F17/F18/F19 三条也都按建议修完并经实跑核对。

剩下的是 F20（带括号文件名、「`<目标> "标题"`」写法枚举不到，导致误报孤儿/重复追加，**与 HEAD 逐字节同形**，不是本轮引入）与 F21（内容闸门的 Basis 文案把非链接的行内代码也叫「链接写法示例」）。两者都不阻塞：F20 的触发形态在真实 spec 树里不存在（37 条表行 0 条），修它要动枚举器的括号解析，属于新判据而非本轮修正；F21 只是文案。按「宁可漏修不可丢内容」的既定立场，这两条留下比仓促改判据更安全。

#### F16 单点权威的实际验证

`grep -n '\\\]\\(' core/internal/specrune/*.go` 的非测试命中只有三处：`linkTargetRe`（`spec.go:56`）、`inlineLinkRe`（`speccheck.go:152`）、`proseLinkRe`（`speccheck.go:155`）。逐条追调用点确认前者的独占性：

| 正则 | 唯一调用点 | 是否在 index 路径上 |
|---|---|---|
| `linkTargetRe` | `lineLinkTargets`（`spec.go:274`） | **是**，唯一的 index 链接枚举 |
| `inlineLinkRe` | `speccheck.go:858` | 否——line-anchor / 反引号 token 检查 |
| `proseLinkRe` | `speccheck.go:325` | 否——散文 path-ref |

消费者链：`indexListRows` → `eachIndexTable` → `indexRowLinks` → `lineLinkTargets`，`parseIndexRefs`（`spec.go:393`）、`parseIndexList`（`:415`）、`findIndexRowToRemove`（`specfix.go:568` 的 `indexListRows`）、`rowLinksBesides`（`specfix.go:620`）全部挂在上面；`indexAppendAnchor` 的候选判定经 `r.listed` 间接同源，`appendIndexRow` 又只信 `indexAppendAnchor` 的返回值。`parseIndexRefs`/`parseIndexList` 现在就是两个 `for row.listed/row.refs` 循环，不再各自解析正文——这一点是本轮最关键的结构改动，`spec.go:296-299` 的注释也把「与前两种链接仍留在 refs 里」的理由写清了。

顺带核对了 `prd.md` 需求 7 的「口径与 path-ref 同一份 `proseLinkRe`」是否被违背：守卫侧现在与 path-ref **不同源**，但方向是更保守（`lineLinkTargets` 认 `](./a b.md)`，`proseLinkRe` 的 `[^)\s]+` 认不出 → 守卫看见更多链接 → 更少删行）。需求 7 的实质是「别把活引用当垃圾删」，保守方向不违背；`consistency.md:121` 也只声明「与**抽取侧**同一份」，没有对 path-ref 做承诺。这条差异记在 F21 的取舍里。

#### 新正则的边界（6 种形态全跑）

| 形态 | `lineLinkTargets` 结果 | 收录 | 判定 |
|---|---|---|---|
| `[a](./a(1).md)` | `["./a(1"]` | 否 | **F20**，与 HEAD 同形 |
| `[a](./a.md) 与 [b](./b.md)` | `["./a.md","./b.md"]` | 两个都收 | 正确 |
| `![i](./i.png)` + `[a](./a.md)` | `["./i.png","./a.md"]` | 只收 a.md；图片算「别的链接」 | 正确（`TestSpecFixRemoveKeepsRowWithImageLink` 覆盖） |
| `[a](./a.md "t (x)")` | `["./a.md"]` | 是 | 正确（`[^)]*` 在标题里的 `)` 处截断，但标题截断逻辑把它救回） |
| `` `[a](./a.md) ``（反引号未闭合） | `["./a.md"]` | 是 | 正确：`backtickRe` 配不上未闭合段，不当示例剥；守卫仍因含反引号拒删 |
| `[a]\n(./a.md)`（跨行） | `[]` | 否 | 正确（不是链接） |
| `[a](<./a b.md>)` | `["./a b.md"]` | 是 | 正确 |
| `[a](./a.md#sec)` / `[a](./sub/../a.md)` | 归一后是 `a.md` | 是 | 正确 |
| `[a](</abs/a.md>)` | `["/abs/a.md"]` | 否 | 正确（绝对路径跳过，与 `:43` path-ref 口径一致） |
| `[a](<./a.md> "tt")` | `["./a.md> \"tt\""]` | 否 | **F20**，与 HEAD 同形 |

`!` 前缀：`linkTargetRe` 从 `](` 起匹配，`!` 天然被漏在匹配之外——但 `<a href>` 一定要先有 `](`，所以不影响枚举；「图片算不算别的链接」由 `rowLinksBesides` 判，它不看 `!`，只要目标归一后不匹配断链就 `return true`。实测 `| 关联 | ![i](./i.png)、[gone](./gone.md) |` 拒删，符合 F16-3 的期望。

#### 内容闸门的代价（dispatch 第 3 项）

实测场景：`| [Logging](./logging.md) | 用 `slog` 记录 |`，`logging.md` 入库后删除 → `fixed=0`，行逐字保留，报告 `[未修] … 依据: 该行含行内代码（链接写法示例），删整行会丢内容，请手工处理`。

结论：**代价可接受，不算大面积失效**。

1. 闸门只作用于 `index-ref` 的删行分支，而删行本身是低频事件；
2. 方向对，且比 HEAD 更安全——同一行在 HEAD 会被删（HEAD 只数 `mdLinkRe` 命中，`slog` 不算链接，等于独链）；
3. 真实影响面小：`.specrune/spec/index.md` 37 条表行里 9 条含行内代码，但 0 条的代码段里含 `](`，这些行本来也不会进删行分支。

更窄的替代判据我也实测了（只在行内代码段里出现 `](` 才拒删）：它能区分真示例与 `slog` 这种普通行内代码，但代价是「`| [a](./a.md) | `config.yaml` 示例 |` 这类行会重新被自动删、连人写的说明一起丢」。所以**不建议改成窄判据**，只建议改文案——见 F21。

#### 收敛性

| 夹具 | run1 | run2 | 结论 |
|---|---|---|---|
| 空格文件名 `b c.md` + 2 列候选表 + 含行内代码行 | `fixed=1`，追加 `\| [b c](./b c.md) \| To fill \|` | `fixed=0`，文件逐字不变 | 收敛 ✓ |
| 反引号示例行 + 独链断链行 | `fixed=0`（拒删） | `fixed=0` | 收敛 ✓ |
| 带空格目标的活链接行 + 断链行 | `fixed=0`（拒删） | — | 不产生新孤儿 ✓ |
| 文件名 `a(1).md`（孤儿） | `fixed=1`，行数 8→9 | `fixed=1`，9→10（run3 仍 `fixed=1`） | **不收敛，F20，HEAD 同形** |

最后一行是唯一的不收敛形态，也是 F20 的证据。我另外对 HEAD 做了对照：`git show HEAD:core/internal/specrune/spec.go` 的 `mdLinkRe = \]\(([^)]+\.md)\)` 对 `](./a(1).md)` 返回 `[]`，`git show HEAD:core/internal/specrune/specfix.go` 的 `appendIndexRow`（`HEAD:504-540`）只要见到 `| [` 行就追加——HEAD 的循环形态与本轮逐字一致，所以是既有缺陷而非本轮回归。

#### F17 格数

`tableColumns`（`spec.go:232-242`）+ `appendIndexRow`（`specfix.go:709-717`）：

| 表头 | cols | 追加行 | 行 pipe 数 |
|---|---|---|---|
| `\| 文件 \| 说明 \|` | 2 | `\| [new](./new.md) \| To fill \|` | 与表头一致 |
| `\| 文件 \| 覆盖 \| 备注 \|` | 3 | 3 格 | 一致 |
| `\| 文件 \| 覆盖 \| 备注 \| 负责人 \|` | 4 | 4 格 | 一致 |
| ` \| 文件 \| 说明 \| `（前后空白） | 2 | 2 格 | 一致 |
| `\| 文件 \| 说明`（缺收尾 `\|`） | 2 | 2 格 | 一致 |
| `文件 \| 说明`（无前导 `\|`） | 2 | **不追加**（`ok=false`） | 与 `:97`「表 = 以 `\|` 开头的行」同一口径，非新分歧 |

#### spec 正文准确性（逐句对照）

- `:30-31`（F18）：「该行除目标外没有其它 markdown 链接、也不含行内代码」= `specfix.go:311` 闸门 + `:321` `hasOtherLinksBesides`。准确，旧口径「该行唯一的 `.md` 链接」零残留。
- `:42` / `:46` 范围表两行：结构判据、系统性检查子目录与上层链接、并集收录、两条承重墙——逐条与 `parseIndexRefs`/`parseIndexList`/`checkIndexOrphans` 对得上。
- `:93-95` 可达性：「至少有一张表行链接了同层 `.md`」+「必须至少被任一表行链接一次」= `len(parseIndexList)==0` 跳过 + 并集判定。准确。
- `:97-102`：表定义、单一实现、围栏剔除、缩进代码块按现状当表——准确（`TestIndexListIndentedBlockIsTable` 仍绿）。
- `:104-107` 并集 + 代价：只写了「只在导航表出现的文件不会被催进清单表」这一半。另一半（**index 只有导航表链接同层 `.md` 时，其余直接子文件全被报成孤儿**）仍未写——这是 Round 4 就记下的已知缺口，本轮没改这段、也没改坏，仍属可选补全；`prd.md` 验收 3 明确接受了这个语义。
- `:108-111` 两条承重墙：准确。
- `:113-117` 候选规则：候选定义、恰好一张才落点、零/多张报未修并列候选表头——与 `indexAppendAnchor`（`spec.go:362-387`）一致；`:116` 的「7 条 vs 22 条」实测为真（`L79–L86` 恰 7 条 `](./…md)`，`L44–L67` 恰 22 条）。
- `:117`（F19）：已撤回过度承诺。
- `:119-121` 移除规则：与实现一致，`lineLinkTargets` 单点权威写明。
- `:123-124` 历史教训：压缩后仍保留「三种判法各静默失效一次」的实质，没有过度承诺。

新引入的正文里没有发现新的过度承诺。唯一可补的是把 F20 的两个边界写成「已知限制」（现 `:43` 对 path-ref 有同类写法可参照），但那会吃掉本就只剩 200 B 的预算，见下。

#### 测试删不删得掉（5 次 mutation，全部恢复并核对哈希）

| mutation | 结果 |
|---|---|
| `lineLinkTargets` 去掉反引号剥除（`stripped := line`） | `TestIndexBacktickExampleDoesNotCountAsListing` **FAIL**（`只出现在反引号示例里的文件应报 1 条 index-orphan，实际: []`）✓ |
| 关掉内容闸门（`if false && strings.Contains(old, "`")`） | `TestSpecFixBacktickExampleIsNotAnExcuseToDelete` **FAIL**（行被删）✓ |
| `appendIndexRow` 换回 `cols := 3` | `TestAppendIndexRowCellCountFollowsHeader/两列候选表` **FAIL** ✓ |
| 守卫侧朝「非焦点行永不删」方向收紧 | `TestSpecFixRemoveKeepsRowWithOtherLinks` FAIL（本轮未跑，Round 4 已证） |
| 守卫侧退回 `proseLinkRe` 口径（`rowLinksBesides` 改走 `oldRowLinks`） | **三个测试全绿——mutation 存活** ✗ |

最后一条是测试强度的真实缺口：没有任何用例在守卫退回旧口径时变红。原因是旧的 `proseLinkRe` 对 `[a b](./a b.md)` 会截成 `./a`，而截断后的目标依然「不等于断链」→ 依然 `return true` → 依然拒删，行为结果相同。换句话说**守卫侧的统一是靠代码结构保证的，不是靠测试锁住的**。不构成 blocker（行为两种口径下都安全），但建议后续补一条把「同一行里两种写法」的判定差异钉住的用例（例如让匹配函数显式期望完整 `./a b.md`）。

恢复核对：`spec.go` = `F2D7F25D8432CF72B7AAFDE2CE7D03484161576B5947AC8575770982D2ADD456`、`specfix.go` = `1191A2667C976340695DAB2EE6E65779DD4E31FE86DF84FE5941ACEDB47DF169`，与备份一致；`grep oldRowLinks` 零命中；7 个 `zz_probe_r5*` 探针文件全部删除。

新增的 6 条测试本身没有把边界固化：`TestSpecFixConvergesOnOrphanWithSpaceInName` 的期望值 `| [a b](./a b.md) | To fill |` 是「2 列表 + 带空格文件名」的正确产物；`TestIndexRowLinkTargetForms` 把「标题式、尖括号式、带空格目标都算收录」写成正向期望，与 `prd.md` 需求 7 的取舍一致（更宽松但不删内容）；`TestAppendIndexRowCellCountFollowsHeader` 只覆盖 2/3 列，4 列靠 `tableColumns` 的直接语义，没写成「恰好 2 或 3 列」的固定值。

#### 项目闸门

`gofmt -l internal/specrune` 空、`go build ./...` exit 0、`go vet ./internal/specrune` exit 0、`go run ./cmd/specrune specs --check` exit 0（64 文档示例，55 文件 / 752.5 KB / 11732 行）。`go test ./internal/specrune/`（92.5 s）唯一 FAIL 是既有 `TestSpecCheckGateSpecFilesFitMaxFileBytes`（`spec/subagents.md` 32769 B vs 32768 B，HEAD 同样失败，不计 finding）。

#### consistency.md 体积

32568 B / 32768 B，余量 **200 B**。本轮 F18/F19 的改写与 `:104-107`/`:123-124` 的压缩相互抵消后净增约 15 B（Round 4 结束 32553 B）。本轮不需要新增正文：F20 若要写成「已知限制」需约 90–110 B（「目标含 `)` 或 `<目标> "标题"` 的写法枚举不到，会误报孤儿」），塞得下但几乎不留余量；建议与 F20 的实现修复同一任务一起做，届时可顺手压 `:123-124`（现 221 B → 168 B，省 53 B）。F21 只改代码文案，不占字节。

#### 本轮没有做的事

未修改任何实现与 spec 正文（只写本文件）；未 commit；未动 `.specrune/spec/subagents.md`。F20/F21 的实现建议都写在 finding 里，交给后续任务的 fix 轮。
