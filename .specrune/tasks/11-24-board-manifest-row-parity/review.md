# Review ledger · 11-24-board-manifest-row-parity

Round 1（fresh check）· role: check · 复核分支 `task/board-manifest-row-parity` 两个提交
`2d6cd5c1` + `603b1b8f`（diff base `604621c9`），对照 `prd.md` 的 AC1–AC5 / R1–R4。
权威判据：`core/internal/specrune/task.go` 的 `parseManifestRow`（:551）/
`skippedRowReason`（:580）/`truncateRunes`，与 `timeline.go:330`。

## Findings（按严重度）

### F1 · major · `core/internal/specrune/assets/skills/specrune-board/assets/specrune-board.html`（嵌入副本过期，闸门红）

**Evidence**
- 技能资产是**嵌入**进 Go 二进制的：`core/internal/specrune/assets/embed.go`
  `//go:embed skills/**` + `func Skills() []SkillFile` 遍历
  `core/internal/specrune/assets/skills/**`。`.agents/skills/specrune-board/assets/specrune-board.html`
  是分发落位副本，二者本应逐字节一致。
- 嵌入副本 = **110479 B**，与 `604621c9` 的 HEAD 版本逐字节相同
  （`git show 604621c9:core/internal/specrune/assets/skills/specrune-board/assets/specrune-board.html | wc -c` = 110479）——**不含本次改动**。
- 工作区 `.agents/skills/…/specrune-board.html` = **112244 B**（含改动）。
- 跑闸门：`go test -C core ./internal/specrune -run TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`
  → **FAIL**：`安装副本 .agents/skills/specrune-board/assets/specrune-board.html 与嵌入源不一致，跑 specrune init --force 刷新`
  （`core/internal/specrune/speccheck_gate_test.go:639`）。
- PRD Deliverables 只点名 `.agents/skills/…/specrune-board.html` 一个文件，未同步嵌入副本。

**Impact**
看板经 `specrune init` 分发时拿到的是**旧版**（没有坏行/种子行单列、没有 `skipped`/`seeds`），
本次修复对下游不生效。这是一处会让绿闸门变红的回归，且使交付物实际不 ship。

**Status**: open · 建议把嵌入副本同步到与 `.agents/` 一致（跑 `specrune init --force` 或手工复制），
再让 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 转绿。本复核不改代码（review 只读）。

---

### F2 · major · `.agents/skills/specrune-board/assets/specrune-board.html:982` 与 `:989`（行分类判据与 `parseManifestRow` 不一致）

**Evidence**（Node 跑 `parseJsonl` vs Go 跑 `parseManifestRow`，逐条对照）

| 输入行 | Go `parseManifestRow` | 看板 `parseJsonl` | 一致? |
|---|---|---|---|
| `{"file":"   "}`（纯空格 file，无 path） | Skipped「没有 file/path 键」 | **item**，`file="   "`（渲染成 3 个空格，不是「—」） | ✗ |
| `{"file": 42, "reason":"numeric file"}`（非字符串 file） | Skipped「没有 file/path 键」 | **item**，`file="42"` | ✗ |
| `{"file": true}` | Skipped | **item**，`file="true"` | ✗ |
| `{"file":"   ","path":"p.md"}` | File=`p.md` | `file="   "`（空格真值，不走 path） | ✗ |
| `{"file":"a.md","reason":"  ","description":"desc"}` | Reason=`desc`（`firstNonEmpty` TrimSpace 判空） | `reason="  "`（渲染成空白，不是「—」） | ✗ |
| `{"file":"a.md","reason":7}` | Reason=`""` | `reason="7"` | ✗ |
| `{"file":0,"path":"p.md"}` | File=`p.md` | `p.md`（0 假值，落 path） | ✓ |
| `{"_example": null}` | Example=true | seed（hasOwnProperty） | ✓ |
| `{"File":…}` 大写键 | Skipped | Skipped | ✓ |

根因：看板用 `String(obj.file || obj.path || '')`（`:982`）与
`String(obj.reason || obj.description || '')`（`:989`）做强制转换；Go 用
`str(v any) string { s,_ := v.(string); return s }`（非字符串 → `""`）+ `firstNonEmpty`
（`strings.TrimSpace(v) != ""` 才取）。两者对「纯空格字符串」和「非字符串值」的判定不同。

**Impact**
本任务的**核心目标**就是「看板 `parseJsonl` 与 `parseManifestRow` 同口径」（Goal / R1 / AC1）。
上面这些行在两侧被归成不同类别（条目 vs 坏行）、`file`/`reason` 取值不同——正是「同口径」未达成。
均属病态/手写易错的行，但用户明确要求「Report ANY divergence, however small」，且有多条实证。

**Status**: open · 建议看板侧改用与 Go 同语义的取值：非字符串视为空、纯空格视为空
（例如先判 `typeof obj.file === 'string'` 再 `TrimSpace` 判空，`reason` 同理）。

---

### F3 · minor · `.agents/skills/specrune-board/assets/specrune-board.html:971`（非对象 JSON 的括号错误后缀与 Go 不同）

**Evidence**
- Go：`json.Unmarshal` 到 `map[string]any` 时，`[]`/`123`/`"str"` 会返回错误
  `json: cannot unmarshal array/number/string into Go value of type map[string]interface {}`，
  故 `parseManifestRow` 走 `err != nil` 分支，**带** `（…）` 后缀：
  - `[]` → `不是合法的 JSON 对象：「[]」（json: cannot unmarshal array into Go value of type map[string]interface {}）`
  - `123` → `…「123」（json: cannot unmarshal number …）`
- 看板：这些行 `JSON.parse` 成功，`obj` 是 array/number/string → 走
  `!obj || typeof obj !== 'object' || Array.isArray(obj)` 分支，调
  `skippedRowReason('不是合法的 JSON 对象', s, null)` → **无**后缀：
  - `[]` → `不是合法的 JSON 对象：「[]」`
- 真正非法 JSON（`{bad json`）两侧前缀一致，但括号内文案平台相关：
  Go `（invalid character 'b' …）`、看板 `（Expected property name or '}' in JSON at position 1 (line 1 column 2)）`。
- `null` 两侧一致：Go `obj==nil` err=nil、看板 `!obj`，都无后缀。

**Impact**
PRD R1 只要求「两个字面量前缀 + 40 字摘录」一致，未要求括号内（平台相关、跨语言无法复现）。
但 Go 对非对象**有**后缀、看板**没有**，属结构性差异。可接受为已知限制，但需记录。

**Status**: accepted-with-note · 若想完全对齐，可在非对象分支补一个等价说明
（如 `（不是 JSON 对象）`），否则在文档注明后缀为平台相关。

---

### F4 · minor · `.specrune/spec/backend/disk-format.md:276`（「同口径」表述对看板过度断言）

**Evidence**
新写的句子：「看板 `specrune-board.html` 的 `parseJsonl` 是同口径的读取方（坏行与 `_example` 种子行单列，均不计入条目）。」
- 「坏行单列」「`_example` 种子行单列」「均不计入条目」——属实（`skipped`/`seeds` 数组，不进 `items`）。
- 「**同口径**」——被 F2（行分类判据分叉）、F3（错误后缀分叉）部分推翻：对纯空格/非字符串 `file`、
  `reason` 取值、非对象后缀，看板与产品并不完全一致。

**Impact**
规格文本断言看板是「同口径读取方」，但实际存在边缘行分叉。读者据规格以为完全对齐，会误判。

**Status**: open · 建议把「同口径」改为「坏行/种子行单列、不计入条目」的**行为**描述，
或注明「与 `parseManifestRow` 在常规 `{"file","reason"}` 行上同口径；非字符串/纯空格值等病态行判据以 Go 侧为准」。

---

### F5 · nit · `.agents/skills/specrune-board/assets/specrune-board.html:1906`（死代码 `warns` 分支）

**Evidence**
`parseJsonl` 声明 `const warns = []`（:962）并 `return { items, skipped, seeds, warns }`（:993），
但**从不 push**；`manifestTable` 空清单分支的 `parsed.warns.length ? … : ''`（:1906）因此永不为真。
全文件 `warns` 仅出现在 :962/:993/:1906，无其它消费者。PRD R1 要求返回形状含 `warns`，故保留键是契约要求；
只有 :1906 这个条件分支是死的。

**Impact**：无功能影响（恒不触发）。属遗留死代码。

**Status**: open(nit) · 可删 :1906 的 `warns` 条件，或保留以备将来（当前无害）。

---

### F6 · nit · `.agents/skills/specrune-board/assets/specrune-board.html:1904`（「清单为空」措辞在坏行并存时略矛盾）

**Evidence**
空清单分支恒渲染 `emptyBox('清单为空')` + `badRowBlock` + `seedBlock`。当清单全是坏行时，
同一块里既说「清单为空」又逐行列坏行原因——「清单为空」此时不准确（清单非空，只是无有效条目）。
AC4 要求两者都可见（「不出现『清单为空』压掉它们」），故并存是**有意**的；仅措辞可斟酌。

**Impact**：纯措辞，无功能问题。

**Status**: open(nit) · 可改为「无有效条目（N 行坏行）」之类，或保持现状（AC4 允许）。

---

### F7 · major · `.specrune/tasks/11-24-board-manifest-row-parity/implement.jsonl` 与 `check.jsonl`（外部改动，超尺寸闸门被「假绿」）

**Evidence**
- `git status` 显示两文件 ` M`（与 HEAD `e4824f17` 不同）；HEAD 版本两者都含
  `{"file":".agents/skills/specrune-board/assets/specrune-board.html",…}` 条目；
  **工作区**该条目已被删除/替换为 `core/internal/specrune/task.go`。改动来源不明（非本复核所为，
  也非本任务两个提交）。
- 后果：`TestSpecCheckGateActiveManifestsFitBudget`（`speccheck_gate_test.go:345`）在 `604621c9`
  时因 `specrune-board.html`（110479 B > 24576 B 触顶）**红**；本任务把文件改大到 112244 B 仍会红。
  但因 manifest 里的 board.html 条目被删，该闸门现在**绿**——是「删条目」而非「文件变小」导致的绿，
  即闸门对真实问题失去意义。

**Impact**：活跃任务清单不再指向被复核的文件；超尺寸闸门被绕过而非修复。属仓库完整性问题。

**Status**: open · **按指示只报告、不还原、不 `git checkout`**（上一轮复核曾误删合法改动）。
需向用户澄清这两处 jsonl 改动的来源与意图，再决定是否恢复 board.html 条目。

---

## Verified（claim → 怎么验的 → 状态）

| # | Claim / AC | 验证方式 | 结果 |
|---|---|---|---|
| AC1 | 夹具（1 合法+1 坏JSON+1 无file+1 _example+1空行）→ items=1, skipped 行2/3, seeds 行4 | Node 跑 `parseJsonl`（`.tmp/review/parity.js`） | ✅ 通过（前缀字面量、行号、40字摘录均对） |
| AC2 | `{path,description}` 别名仍是合法条目（file=path、reason=description） | Node 跑 `parseJsonl` | ✅ `{"file":"x/y.go","reason":"d","extra":[]}` |
| AC3 | 徽标「清单 N」只数 items；check 为空仍为 1 | 读 `:1718` + `t.files[...]||''` 空文件分支 | ✅ items-only；`parseJsonl('')`→items=[] |
| AC4 | 空清单分支同时显示 badRowBlock + seedBlock，无悬空/双空 notice | Node 跑 `manifestTable`（全坏行/混合/全空） | ✅ notice 仅 `parsed.skipped.length` 时出；seedBlock 仅 `seeds.length` 时出；无空 notice |
| AC5 | 全合法清单表格逐字不变（表头/行序/额外键内联） | Node 对比 old vs new `manifestTable`，LF/CRLF/BOM+LF × 两标题 | ✅ 6/6 byte-identical（`len=558/554`） |
| 行分类 parity | Go `parseManifestRow` vs 看板 `parseJsonl` | goeval2 探针 + parity.js 对拍 | ❌ 分叉见 F2（纯空格/非字符串 file、reason） |
| 错误后缀 parity | 同上 | 对拍 | ❌ 分叉见 F3（非对象 Go 有后缀、看板无） |
| truncateRunes parity | Go `timeline.go:330` vs 看板 | trunc_parity.js + Go 跑 | ✅ 40/41/42 字、尾随空格、CJK 全一致 |
| 徽标只数 items / 无其它 `.items` 误用 | grep `\.items` | 全文件 | ✅ 仅 :1718（徽标）、:1903/:1910/:1912（manifestTable 读 parsed.items）；:696-697 是 `dataTransfer.items`（无关） |
| 只读 / 无新样式类 / 无外部脚本 | 读 diff + grep CSS 类 | — | ✅ 仅用既有 `notice`/`muted`/`mono`/`empty`；纯字符串构造，无 fetch/写盘 |
| `disk-format.md:276` 属实 | 读 :276 + 对拍 | ⚠️ 部分不实 → F4 |
| 嵌入副本一致 / 闸门绿 | `go test` 跑两条 speccheck 闸门 | ❌ `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 红 → F1 |

## Environment note

- 实际 shell 是 **WSL fish**（repo 根即 cwd），非 Git Bash。`pwsh.exe` / Windows 盘符绝对路径 / 带盘符的 `cd`
  会被拦（「Git Bash will rewrite /mnt/<drive>」）。改用 **linux 二进制**
  `./bin/specrune_v0.11.3_linux_amd64` + 相对路径（cwd 已是仓库根）。`context compile --json` 输出
  写到 `/tmp/ctx.md`。
- Go module 根是 `core/`（`go 1.27`）：`go test -C . ./internal/specrune`。
- 变异/对拍实验在 `.tmp/review/`（git-ignored）：`board_{old,mid,new}.js`（`<script>` 切片）、
  `lib_{old,mid,new}.js`（抽取 `parseJsonl`/`manifestTable`/`truncateRunes`/`skippedRowReason`/`esc`/`norm`/`emptyBox`，
  `node --check` 通过）、`ac5.js`/`parity.js`/`parity2.js`/`trunc_parity.js`、Go 侧 `goeval2/`
  （core 副本 + `zz_probe*_test.go`）。Node v26.13.1。
- 临时 git worktree `.tmp/scratch_probe`（detached @ `604621c9`）用于证明超尺寸闸门在计划期即红，验毕已
  `git worktree remove --force`；`git status` 仅剩本任务的 `implement.jsonl`/`check.jsonl`（见 F7）与 `?? .tmp/`。
- 本复核**只读**：除 `review.md` 外未改任何被跟踪文件；未 commit/push/archive；未 `git checkout`/`restore`
  任何文件（F7 只报告不还原）。

## Candidate

**green**（Round 2）

阻断项：无。Round 1 的 F1（副本不一致）与 F2（取值语义分叉）已闭环；F3 判定为跨语言不可复现、不修，改由规格如实写明；F4/F5/F6/F7 均已处置。

## Rounds

### Round 1
- Reviewer: check
- Candidate: red
- Diff: `git diff 604621c9 -- .agents/skills/specrune-board/assets/specrune-board.html .specrune/spec/backend/disk-format.md`（提交 `2d6cd5c1`+`603b1b8f`）
- New: F1 嵌入副本过期/闸门红；F2 行分类判据分叉（纯空格/非字符串 file、reason）；F3 非对象错误后缀分叉；F4 规格「同口径」过度断言；F5 死 `warns` 分支；F6「清单为空」措辞；F7 task jsonl 外部改动致超尺寸闸门假绿
- Verified: AC1/AC2/AC3/AC4/AC5 全过（Node 无头对拍 + 闸门实跑）；truncateRunes parity 过；徽标只数 items 过；只读/无新样式/无外部脚本过
- Notes: 权威判据 `parseManifestRow`(:551)/`skippedRowReason`(:580)/`truncateRunes`(timeline.go:330)。AC5 用 old-vs-new 逐字对比证明未回归，非采信旧断言。F7 按指示只报告不还原。

### Round 2
- Reviewer: check（fresh，runId `del_mwud91la_i54s`，6 步内收敛）
- Candidate: green
- Diff: `git diff d78a8d11..HEAD`（rebase 到 origin/master 后：`2f6340e4` plan + `1075d55e` + `2ec1f04f` + `90edac7a`）
- New: 无。Round 1 全部 finding 已闭环。
- F1 复核：三副本逐字节一致，`TestSkillCopiesMatchEmbeddedSourceEverywhere` / `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` / `TestSpecCheckGateActiveManifestsFitBudget` 全过（exit 0，5 passed）。
- F2 复核：`strValue`（`specrune-board.html:960` 非字符串→''）对齐 `task.go:575` `str`；`firstNonEmpty`（`:962` trim 后非空才取）对齐 `task.go:580`；`parseJsonl`（`:996-997`）`file`/`reason` 走 `firstNonEmpty(strValue(a), strValue(b))`，与 `task.go:561`/`567` 同构。
- F3 复核：非对象行的括号错误后缀是 Go `encoding/json` 特有文案，跨语言不可复现，**不修**，由 `disk-format.md` 如实写明（不重放错误文本，但分类与取值一致）。
- F4/F5/F6 复核：规格措辞已从「同口径」改为如实描述；死 `warns` 分支已删；空清单分支区分「清单为空」与「没有生效条目（N 行未生效）」。
- F7 复核：看板 HTML 已移出 implement/check.jsonl，`TestSpecCheckGateActiveManifestsFitBudget` 过。
- AC：AC1–AC5 全有实现并核验（`specrune-board.html:966-1002` 分类、`:1727` 徽标、`:1900-1921` 渲染）。
- 范围：`git diff d78a8d11..HEAD --stat` 仅 9 文件（三副本 html + `disk-format.md` + 5 个任务记录），无越界。
- Notes: 本复核主会话另用抽取的真实 `parseJsonl`（`.tmp/pj.js`）跑 16 个病态行对拍，16/16 分类正确（其中 9 行显示 FAIL 是校验脚本截取 reason 到 12 字符导致的假报，实际分类与 Go 一致）。
- 残留风险（均非 blocker，不阻断 green）：① 看板无自动化闸门（Out of Scope 已声明）；② `parseJsonl` 的 `warns` 恒空属冗余死字段，无功能影响；③ 三副本同步靠字节一致性闸门，只验一致性不验语义正确性。
