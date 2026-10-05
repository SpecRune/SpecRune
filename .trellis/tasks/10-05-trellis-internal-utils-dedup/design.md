# R1 逐调用点语义裁决：路径包含判定收敛

> 本文是 prd AC「路径包含判定的调用点全部确认过语义依赖，**没有调用点行为变化**
> （须逐点说明）」与「若 R1 合并了多个实现，说清每个原调用点归到了哪个语义」
> 的书面交付物。R2/R3/R4 的结论见 `updater.go` 内注释，不重复。

---

## 结论：合并两处，保留两处

prd 背景表列了 5 套实现。逐点核实调用点依赖后，**能合并的是 2 套，必须保留的
是 2 套，`IsManagedPath` 按 prd「明确不做」不动**：

| 原实现 | 处置 | 依据 |
|---|---|---|
| `pathWithin`（`active.go`） | **合并**进 `within` + `resolveForContainment` | 与 `relWithin` 逐字同构，只是返回形态不同 |
| `relWithin`（`active.go`） | **合并**同上 | 同上 |
| `within`（`paths.go`） | **保留**为唯一词法判定 | 是另外两者的公共底座 |
| `withinPath`（`managedremoval.go`） | **保留，禁止与 `within` 合并** | 语义**方向相反**，见下 |
| `IsManagedPath`（`managedpaths.go`） | 不动 | prd 明确不做 |

---

## 一、`withinPath` 必须保留：分歧方向相反，且是删除授权闸门

这是本任务最容易「顺手统一掉」的一处，也是唯一一处**统一会造成安全后果**的。

`filepath.Rel(root, cand)` 的结果只要以 `..` 开头就判越界，于是**任何以 `..`
开头但不是 `..` 的段名**（如 `..foo`）被判越界；而 `within` 的纯前缀判定把它
当合法段名，判在根之内。2026-10-06 实测（`/repo` 为根）：

| 路径 | `within` | `withinPath` |
|---|---|---|
| `/repo/..foo` | **true** | **false** |
| `/repo/..foo/x` | **true** | **false** |
| `/repo/.trellis/..foo` | true | true（无分歧） |
| `/repo/../elsewhere` | false | false |

**为什么这是实打实的后果，不是写法洁癖**：清单键会先过
`ValidateManagedRelativePath`（`managedremoval.go:43`），而它**只拒绝 `.` 与 `..`
两个段名**，`..foo` 合法通过。若把闸门换成 `within` 的语义，一条外来清单里的
顶层 `..foo/x` 就会获得删除授权。

注意分歧**只在 `..foo` 位于首段时咬人**——`Rel` 的结果以 `..` 开头才会被判越界，
嵌在 `.trellis/..foo` 这种位置时不咬。所以 `withinPath` 偏严（`/repo/..foo` 并没
真逃出仓库），**保留它是「行为不随归并而变」，不是认可它更正确**；改动闸门严格度
是另一次有后果的裁决。

锁定测试：`TestWithinAndWithinPathDifferOnDotDotPrefixedSegment`、
`TestAssertSafeManagedPathRejectsDotDotPrefixedSegment`。

---

## 二、合并的两处：调用点逐点确认

`pathWithin` / `relWithin` 归并到 `resolveForContainment`（Abs → Eval）+ `within`。

| 调用点 | 传入形态 | 依赖的语义 | 归并后是否变化 |
|---|---|---|---|
| `active.go:616` `pathWithin(cwd, repoRoot)` | `cwd` 来自票据 JSON 的 `cwd` 字段（**外部数据**）；`repoRoot` 来自 `FindRepoRoot`，绝对且已 `EvalSymlinks` | 解析符号链接 | 否（见下方差分） |
| `active.go:731` `relWithin(full, repoRoot)` | `full` 来自 `ResolveTaskRef`（`paths.go:311-318`），返回值必为 `EvalSymlinks` 结果或 `Abs` 结果，**恒绝对** | 解析符号链接 + 越界报错 | 否 |
| `active.go:752` `relWithin(norm, repoRoot)` | `norm` 前一行 `active.go:749` 刚用 `filepath.IsAbs` 挡过非绝对形态，**恒绝对** | 同上 | 否 |

### 「恒绝对」这个前提是查出来的，不是假设的

`relWithin` 的两处调用点都传绝对路径，因此把退路从裸 `path` 改成 `Abs(path)`
在调用点上不可观测——这一点已按 AC 要求逐点核实（见上表第三列）。

---

## 三、检查期间发现并修掉的一处真实行为变化（重要）

首轮实现把 `resolveForContainment` 写成 **Eval → Abs**（先解析符号链接，失败再取
绝对路径）。**这是回归，已修。**

根因：`filepath.EvalSymlinks` 对**相对路径会返回相对结果**（实测
`EvalSymlinks("root/sub")` == `"root\sub"`）。于是「先解析后取绝对」会把相对形态
原样递给 `within`，与绝对形态的 root 一比必然 false——**把一个真实在仓库内的路径
判成越界**。原 `pathWithin` 是 **Abs → Eval**，归并时把顺序调换了。

差分实测（把改前的两个实现原样抄进测试与新实现对跑，11 组形态 × 2 函数）：

| 形态 | `pathWithin` 旧 | `pathWithin` 首轮实现（错） | 修后 |
|---|---|---|---|
| 绝对·在内 | true | true | true |
| 相对·存在且在内 | **true** | **false ← 回归** | true |
| 相对·根自身 | **true** | **false ← 回归** | true |
| 相对·不存在但在内 | true | true | true |

`relWithin` 侧同样受影响：首轮实现对相对·存在形态从「报错」变成「成功」，
修后与旧实现一致。

**修复**：`resolveForContainment` 改为 **Abs → Eval**，并在函数注释里把「Abs 先于
Eval」写成契约，注明调换即回归。锁死测试：
`TestPathWithinResolvesBeforeComparing`（用相对路径让「解析过 / 没解析」在结论上
分岔）、`TestResolveForContainmentFallsBackToAbsolute`。

---

## 四、关于「符号链接」这条语义为什么不用真链接测

`.trellis` 指向仓库外的符号链接（上游 #567）是 `pathWithin` 解析语义的真实场景，
但**在本机构造不出来**，三条路子都实测堵死：

| 路子 | 实测结果 |
|---|---|
| `os.Symlink` | 失败：`A required privilege is not held by the client`（未开开发者模式，且当前非管理员） |
| 目录联接 `mklink /J` | **建得出来，但 `filepath.EvalSymlinks` 不解析**——`EvalSymlinks(junction)` 原样返回 junction 自身，`EvalSymlinks(junc/sub)` 直接报错 |
| WSL / Docker | WSL 挂掉（`Wsl/Service/E_UNEXPECTED`）；无 docker / podman |

所以**没有**保留一条 `t.Skip` 的「符号链接根」用例：它在每个平台都只会跳过，
断言一次都没执行过，给出「已覆盖」的错觉——这正是
`.trellis/spec/backend/quality-guidelines.md:356-360`「跳过必须先自证前提可表达」
要防的事。

改用**相对路径**表达同一条语义：它同样让「解析过」与「没解析」在结论上分岔，
且任何平台都不需要特权，于是**每个平台都真跑**。CI 是 ubuntu，真符号链接场景在
那里可构造，但当前没有一条用例去构造它——这一点如实记录，不假装覆盖。

---

## 五、R4：`paths.go` 内联正则

`paths.go:243` 的 `regexp.MustCompile("(\\d+)$")` 改为复用 `session.go:94` 的
`journalTrailingRe`，消除「函数体内每次调用重新编译」。`regexp` import 随之成为
孤儿（`paths.go` 内零引用，已 grep 确认）故一并删除。
