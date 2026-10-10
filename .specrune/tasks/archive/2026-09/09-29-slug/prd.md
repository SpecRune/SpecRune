# 校准 slug 生成的大小写映射并补测试

## Goal

`.trellis/tasks/<MM-DD-slug>/` 里的 slug 由 `trellis.Slugify` 推导，它用
`strings.ToLower`（Unicode **简单**大小写映射）；**上游是 Python 实现**（代码注释
多处引 `paths.py` / `paths.get_repo_root`），`str.lower()` 走**完整**映射。
两者在 U+0130 这类字符上分叉，而本仓库**同族的 `SlugifyDeveloperName` 已经认定
这个分叉不可接受**并做了相反选择。`Slugify` 是唯一还没跟上的那条路径，且**零测试**。

## 实测证据（2026-09-29，调用真实 `trellis.Slugify`）

改动前后用**真实函数**跑 `TestSlugify`（15 个子用例）对比：

| 标题 | 改前 | 改后 | 变化 |
|------|------|------|------|
| `İstanbul 功能` | `istanbul` | **`i-stanbul`** | 唯一变化点 |
| `ẞeta Release` | `eta-release` | `eta-release` | 无 |
| `ΣΟΦΊΑ 模块` | `""` | `""` | 无 |
| `Kelvin 度` | `kelvin` | `kelvin` | 无 |
| `add 功能 优化` | `add` | `add` | 无 |

**15 个用例里只有 U+0130 一条的行为改变**，其余全部不变——这印证了 R2 的
「分叉面窄但确定」：只有「完整映射展开成多码点」的字符会分叉。

> 上一版这里是一张四行表，值来自**手抄探针**（见下方撤回节），其中
> `istanbul-` / `-` / `kelvin-` 三个值**都是错的**——真实实现有
> `Trim(out, "-")`。上表是调真实函数重跑的。

`initbootstrap.go:47-54` 早已把该分叉写成不可接受的论据：
> 差异会一路传到目录名上：`İstanbul` 一边得到 `istanbul`、另一边得到 `i-stanbul`。

**同一份论据对 `Slugify` 同样成立，但它没照做。**

## ~~附带发现：退化 slug 绕过了空串守卫~~ —— 撤回，这是取证方法的假象

> **2026-09-29 复核撤回。** 本节原先声称 `Slugify` 不裁首尾连字符、
> `"ΣΟΦΊΑ 模块"` 退化成 `"-"` 从而绕过 `store.go` 的空串守卫。**该结论错误。**

错误来源是取证方法：我当时的探针**把 `Slugify` 手抄进临时 main 包**运行，
手抄时漏掉了 `io.go:155` 的 `strings.Trim(out, "-")`（改动前该行是 `:146`，
本任务给 `Slugify` 加了 9 行注释与 import，行号已下移）。真实实现**是裁首尾连字符的**。

按真实代码重算：

| 标题 | 手抄探针（错） | 真实 `Slugify` |
|---|---|---|
| `İstanbul 功能` | `istanbul-` | `istanbul` |
| `ẞeta Release` | `-eta-release` | `eta-release` |
| `ΣΟΦΊΑ 模块` | `-` | `""`（**空串守卫生效**） |
| `Kelvin 度` | `kelvin-` | `kelvin` |

因此三件事同时被推翻：

- `store.go:463` 的 `slug == ""` 守卫（`store.go:461` 是它的上游 `Slugify` 调用）
  **本来就拦得住**全非 ASCII 标题，无需改动；
- `io.go:130-133` 的注释「中文标题会得到空串——这与上游一致」是**准确的**，
  不存在「与实际行为不符」；
- 改用 `jscompat.LowerCase` **不会**产生 `-`、`istanbul-` 这类退化输出，
  也不会需要额外的合法性校验。

**方法论教训（比结论本身重要）**：我用**手抄的复现**去论证**被论证对象的性质**。
这与「spec 行号写错」是同一类病——看起来验证过了，其实验证的是自己的记忆。
取证纪律：凡要断言「被测对象是什么行为」，**必须调被测对象本身**，
不复制实现到临时程序里跑。

## 范围与不动的地方

- `Slugify` 唯一调用点是 `store.go:461`（`--slug` 缺省时），影响面是**新建任务目录名**。
- 已核实**不是**问题、不要动：`SanitizeKey` 的 `out[:160]` 字节截断
  （`active.go:254-256`）。`keySanitizer` 是 `[^A-Za-z0-9._-]+`，非 ASCII 在截断前
  已被全部替换成 `_`，**不可能切断多字节 rune**。上一轮我怀疑过，核实后撤回。
- ~~`platform.go:45,48` 的 `SanitizeKey(strings.ToLower(p))` 是理论问题：
  平台值全是 ASCII 字面量，大小写映射不可能分叉，不必改动~~
  —— **这条判断是错的，本任务已改**。它犯的错是**看错了分支**：
  `platformProjectEnv` 那张 ASCII 字面量表只管 `*_PROJECT_DIR` 的**回退探测**路径，
  而 `platform.go:45,48` 读的是 `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM`
  两个**任意用户输入**的环境变量。实测 `SPECRUNE_PLATFORM=İstanbul`
  简单映射给 `istanbul`、完整映射给 `i_stanbul`，而 `SanitizeKey` 的正则
  `[^A-Za-z0-9._-]+` 只把 U+0307 换成 `_`，**掩不住这个差异**。
  结果进平台键与**会话键**（`.trellis/.runtime/sessions/<key>.json`），
  明确落盘——与 `Slugify` 同根同源、同一条 jscompat 铁律、同一个一行修法。
  已改，见下方「范围扩展」。

## Requirements

### R1 先补测试 —— 实际执行：直接钉「改后」行为，未先钉现状

原写法是「先写现状断言，让后面的改动有一个可比对的基线」，**实际没这么做**，
且**不该这么做**：R2 已经拍板要改行为，先写现状断言等于把已知错误的
`istanbul` 钉成期望，再花一次改动去改它。

实际做法：用「实测证据」那张**改前/改后对照表**充当基线（改前列就是现状），
测试一次写成、钉 R2 拍板后的行为。`io_test.go` 的 15 个用例全是断言改后结果。

「实测证据」表 5 行标题即是现成用例。`Slugify` / `SlugifyDeveloperName`
在本任务开始前都**没有**直接测试（`rg "Slugify" core/internal/**/*_test.go`
零命中），基线无处可抄——这也是先跑对照表、而不是先写现状断言的原因。

### R2 决定 `Slugify` 用哪种大小写映射 —— 已定：改用 `jscompat.LowerCase`

**2026-09-29 查证后拍板。** 原 prd 列的三个选项里 A/B 结果相同，证据把选择收敛了：

| 字符 / 场景 | Python `str.lower()`（上游） | Go `strings.ToLower`（现状） | |
|---|---|---|---|
| **U+0130 (İ)** | `i` + U+0307，**8→9 码点**（1→N） | `i`（1→1） | ✗ |
| **U+03A3 (Σ) 词尾** | `ς` U+03C2（Final_Sigma 上下文规则） | `σ` U+03C3 | ✗ |
| U+03A3 (Σ) 非词尾 | `σ` U+03C3 | `σ` U+03C3 | ✓ |
| U+212A (K) | `k` | `k` | ✓ |
| U+1E9E (ẞ) | `ß` | `ß` | ✓ |
| U+00C5 (Å) | `å` | `å` | ✓ |

三条支撑：

1. **上游是 Python**（`trellis/paths.go` 注释多处引 `paths.py` / `paths.get_repo_root`），
   而 Python 的 `str.lower()` 是完整映射——1→N 只有完整映射做得到。
2. **`jscompat.LowerCase` 正是完整映射**（`cases.Lower` + ASCII 快路径），
   它的包注释**点名 İstanbul 分叉作为存在理由**。
3. **同族 `SlugifyDeveloperName` 已用完整映射**（`initbootstrap.go:54`），
   并在 47-53 行写了「这个差异不可接受」的论证。`strings.ToLower` 是这一族唯一的例外。

**修正本 prd 早先的过宽表述**：原写「两者在特定字符上分叉」容易被读成普遍分叉。
实测**在 `Slugify` 上只有 U+0130 这类「完整映射会展开成多码点」的字符产生可观测
分叉**——影响面窄，但确定。U+212A/U+1E9E/U+00C5 两边完全一致。

> **2026-09-29 复核补正**：本 prd 上一版把 U+03A3 也列为「两边完全一致」，**这是错的**。
> Python `str.lower()` 对**词尾** `Σ` 应用 Final_Sigma 上下文规则，给 `ς` U+03C2；
> Go 的 `strings.ToLower` 没有上下文概念，恒给 `σ` U+03C3。实测
> `'ΟΔΟΣ'.lower()` → `οδος`（末位 U+03C2），Go simple → `οδοσ`（末位 U+03C3）。
> 这是**第二类分叉**（上下文相关的条件映射，1→1 而非 1→N）。
>
> **但它不改变本任务的任何结论**：`Slugify` 把所有非 ASCII 压成 `-`，`σ` 与 `ς`
> 同样落成 `-`，故在 slug 输出上不可观测——15 个用例的对比结论、方案选型、
> U+0130 作为唯一可观测分叉点的判断均不受影响。已写入需求规格 §28.2。
> **教训同 §28.2 记录的「只测孤立字符」**：逐字符表里查一个字符，得说清它在
> 什么上下文里查；`Σ` 孤立时两边都是 `σ`，放进词尾才分叉。

**为何选 `jscompat.LowerCase` 而非 `cases.Lower` 直调**：结果完全相同，但
`jscompat` 走上「JS 语义唯一出处」纪律（quality-guidelines 的 jscompat 铁律），
且带 ASCII 快路径（绝大多数标题是 ASCII，不该为它走一遍 Unicode 表查找）。
`initbootstrap.go:54` 的直调写法在 spec 里属「走别的等价实现，理由在案」一类，
新代码不作为范本。

**影响面**：含 İ 的**新**标题 slug 变为 `i-stanbul`。**已存在目录不会被重命名**
——slug 只在 `task create` 时用于建目录（`store.go:461` 是唯一调用点），
不参与查找。已核实 `Slugify` 无其他调用点、**无任何测试**。

### R3 ~~处理退化 slug~~ —— 撤回：不存在此问题

原要求「首尾连字符与全 `-` 的情形要么修、要么明确拒绝」**整个基于假象**。
真实实现 `io.go:155` 有 `strings.Trim(out, "-")`，`store.go:463` 的空串守卫
本就拦得住全非 ASCII 标题。**不改任何代码**，改为在 §28.3 里把
「裁剪与空串语义保持现状、与上游一致」写成明文契约，并用测试钉住
（`TestSlugify` 的「首尾空格被裁」「开头/结尾非 ASCII」「纯中文得空串」等用例）。

### R4 改行为先改规格

按仓库约定（`AGENTS.md`）：**改行为先改 `docs/需求规格.md`**。
slug 生成规则是磁盘格式的一部分，改动前先在规格里定下 §N。

## Acceptance Criteria

- [x] `Slugify` 有直接测试（`core/internal/trellis/io_test.go`，15 个子用例），
      含 U+0130 分叉点与 4 个「两侧一致的非 ASCII 字符」对照
- [x] 大小写映射方案已拍板（`jscompat.LowerCase`）且写进 `docs/需求规格.md` **§28**
- [x] ~~退化 slug 行为已定义并被测试覆盖~~ —— 该问题不存在（R3 撤回），
      改为把「裁剪 + 空串语义与上游一致」写进 §28.3 并由测试钉住
- [x] `jscompat` 与 `slug` 的关系有结论：走 `jscompat.LowerCase`，
      理由写在 §28.3（含为什么不以 `initbootstrap.go:54` 的 `cases.Lower` 直调为范本）
- [x] 旧任务目录名的兼容性有结论：**存量目录不迁移**（slug 只在建目录时使用，
      不参与查找；已核实 `store.go:461` 是唯一调用点）
- [x] 变异验证：退回 `strings.ToLower` 时 `TestSlugify` 变红
      （实测 `= "istanbul"` / 期望 `"i-stanbul"`）——证明该测试能区分两种映射
- [x] **范围扩展**：`platform.go:45,48` 同根同源，一并改为 `jscompat.LowerCase`
      （见「范围扩展」表）
- [x] **范围扩展**：新增 `core/internal/trellis/platform_test.go`，
      并做变异验证（退回 `strings.ToLower` → `İstanbul → "istanbul"`，
      期望 `"i_stanbul"`，变红）
- [x] 范围边界未被顺手扩大：`platformProjectEnv` 表内容、探测顺序、两个 env 变量
      的优先级均未改动（§28.5 已写明为非目标）
- [x] `task lint` 0 issues；`gofmt`/`go vet` 干净；`go test ./... -count=1` 全绿

## 开放问题（已消解）

1. ~~**上游 Node 侧的 slugify 怎么处理首尾连字符？**~~ —— **问题本身不存在**。
   它是我基于手抄探针的错误推论；真实代码有 `Trim`，且这属于**本仓自有行为**，
   无需对齐（clean-room 下也不该猜上游）。已在 §28.3 写成明文契约。
2. `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` 的值域是否严格 ASCII？—— **已回答：不是。**
   上一版这里写的「已核实平台值全是 ASCII 字面量，分叉不可能发生」**是错的**：
   那只对 `platformProjectEnv` 那张**字面量表**成立，而 `platform.go:45,48` 读的是
   **环境变量**，值域是任意用户输入，不受那张表约束。实测
   （`SPECRUNE_PLATFORM=İstanbul`）：`SanitizeKey(strings.ToLower(p))` → `istanbul`，
   完整映射 → `i_stanbul`——**分叉确实会发生**，且 `SanitizeKey` 的
   `[^A-Za-z0-9._-]+` 只把组合点 U+0307 换成 `_`，**掩不住它**。

## 范围扩展：check 环节发现同一根因的第二处，本任务一并修了

check 环节证伪了我上面那条判断后，我把 `platform.go:45,48` 一并改了。**这是超出
原 R1–R4 的范围扩展**，明写理由以便日后复核：

| 项 | `io.go` `Slugify` | `platform.go:45,48` |
|----|------------------|-------------------|
| 根因 | `strings.ToLower` 简单映射 | 同一处，同一个写法 |
| 落盘去向 | `.trellis/tasks/<MM-DD-slug>/` | 平台键 + `.trellis/.runtime/sessions/<key>.json` |
| 修法 | `jscompat.LowerCase` | 同一行改法 |
| 契约 | 需求规格 §28.3 | 同一节 |

**为什么扩展而不是留给后续任务**：同根同源、同一条 jscompat 铁律、同一个一行修法，
且证据已在手。明知分叉却因「不在本任务范围」留着，正是本任务一路在纠正的失败模式
（把已知缺陷用「范围」标签挂起）。**代价是任务标题没覆盖到它**——所以在这张表里
显式记一笔，而不是让读者从 diff 里自己发现。

新增测试 `core/internal/trellis/platform_test.go`，含变异验证
（退回 `strings.ToLower` → `SPECRUNE_PLATFORM="İstanbul" → "istanbul"`，
期望 `"i_stanbul"`，变红）。

**范围边界的诚实说明**：`platformProjectEnv` 的表内容、探测顺序、两个 env 变量的
优先级**均未改动**——本次只改映射，不改探测策略。

## Notes

- 起因：09-29-backend-spec 的 jscompat 审计。当时标成「附带发现」，本任务核实后
  确认是**实锤分叉**并已修复。
- **本任务最贵的教训不是技术结论，是取证方法**：我用**手抄的复现**去论证
  `Slugify` 的行为，因为手抄时漏了 `Slugify` 里的 `strings.Trim(out, "-")`
  （现 `io.go:155`，改动前 `:146`），得出了「退化 slug 绕过空串守卫」的**假 bug**
  ——还基于它派生了 R3 整条要求。
  写 `TestSlugify` 时它立刻抓出我残留的错误预期（`add-`，真实是 `add`）。
  **取证纪律：断言「被测对象是什么行为」必须调被测对象本身。**
- 同批纠正两处过度表述：
  - `SanitizeKey` 的字节截断**不可能**切断 rune（`keySanitizer` 已先把非 ASCII
    替换成 `_`），上一轮怀疑过，核实后撤回。
  - `platform.go:45,48` 我曾说「直接决定磁盘内容，措辞过重，分叉是理论上的」——
    **这次是我自己把结论纠过头了**：分叉不是理论的，是实测存在的
    （`SPECRUNE_PLATFORM=İstanbul`）。错在**看错了分支**（把 env 路径的
    值域当成了回退探测表的字面量表）。已修，见「范围扩展」。
- **三次「取证不足就下结论」的同型失误**，都发生在同一条链上，值得记：
  1. 手抄 `Slugify` 当探针 → 报出假 bug「退化 slug 绕过守卫」；
  2. 只查孤立字符就断言 U+03A3 两边一致 → 漏掉 Final_Sigma 的上下文分叉；
  3. 看一眼相邻的 ASCII 字面量表就断言平台值域安全 → 漏掉 env 路径。
  **共同形态**：拿一个「看起来相关」的东西当依据，没有回到被测对象本身。
  处置写进了 `.trellis/spec/guides/index.md` 的
  「Writing or Updating Specs」清单。
