# 修复杂项：原子写、doctor、归档与显示

## 目标

修复存储与杂项层的健壮性缺陷。原始描述列 12 条，**逐条读代码核实后：5 条坐实、2 条半对、1 条牵出新问题、2 条证伪、2 条未核实**（见下）。已坐实的进入需求；证伪的不实现；未核实的**不预设结论**，核实后再定。

## 核实结果（2026-10-11 读代码）

编号与 Goal 行**逐条对应**，可与原始描述交叉核对。

| # | 原始描述 | 核实结论 |
|---|---|---|
| 1 | WriteFileAtomic Windows 回退双删致数据丢失 | **坐实**。见「坐实项详情」。 |
| 2 | doctor 证据卡 CRLF/BOM 失配 | **半对：CRLF 无碍，BOM 有缺陷**。行比较用 `TrimSpace`（`doctor.go:176/188`）已吃掉 `\r`，CRLF 不是问题；但 `:170` 是精确前缀 `HasPrefix(content, "---\n")`，文件开头带 U+FEFF 即判成「无卡」，随后 `prependEvidenceCard` 会**再补一张** → 重复卡 |
| 3 | legacyjournal 坏块文件仍被删 | **坐实，且是本任务最严重的一条（净数据丢失）**。见「坐实项详情」。 |
| 4 | spec.go Layer/Package 推导错位 | **坐实，且比描述更严重：不是错位，是恒空**。见「坐实项详情」。 |
| 5 | speccheck 去重键失配 | **坐实（轻）**：去重键写在两个不同的根上，`:198` 的去重意图从不生效。见「坐实项详情」。 |
| 6 | managedremoval 非严格分支缺校验 | **未核实**（已定位 `managedremoval.go:315-364` 的 `StrictPaths` 分支，判据未查） |
| 7 | ipc 头部无上限 | **半对**。负载**有**上限（`frame.go:69-71`，`MaxMessageSize = 64 << 20`，超出返 `ErrMessageTooLarge`）；头部循环 `:41-65` 确实无行数/长度上限 |
| 8 | ui padRight 宽度 | **牵出新问题**：`padRight` 在 `cli.go:568` 与 `feedback.go:96` 有**两份实现**；而 `jscompat-primitives.md` §5 声明「仓内重复实现清单（**已清空**）」——清单已与事实脱节 |
| 9 | templatehash .gitignore 排除 | **证伪：排除早已实现**。`.gitignore` 已在 `templatehash.go:200-211` 的 `hashExcludePatterns` 内，注释标了规范锚点 `req:sessions-memory#sessions-protection-manifest-exclusion` |
| 10 | store 空警告 | **证伪：已过时，Task 3 已修**。`store.go:1021-1022` 已是 `warns, vbErr := validateBranchMetadata(...)` 紧跟 `res.Warnings = append(res.Warnings, warns...)`；`:1018-1020` 注释明写「**它此前被丢弃**」 |
| 11 | YAML 转义 | **未核实** |
| 12 | snapshot 索引跨进程竞态 | **坐实**。见「坐实项详情」。 |

> **更正一条误判**：核实过程中曾把 `engineering.md:66` 的「约 80 **行**」误读为「80 KB」并据此报出"规范漂移"。`frame.go` 实为 71 行，「约 80 行」是合理近似，**不存在该漂移**。

## 坐实项详情

**#1 WriteFileAtomic 双删**（`io.go:92-98`）：

```
if err := os.Rename(tmpName, path); err != nil {
    _ = os.Remove(path)                    // 目标可能完好，被无条件删除
    if err2 := os.Rename(...); err2 != nil {
        cleanup()                          // 只清临时文件，原文件已不可恢复
```

原注释 `:91` 说「Windows 上 rename 到已存在的文件会失败，所以先删目标」——**这个前提是错的**：Go 的 `os.Rename` 在 Windows 上就是 `MoveFileEx(..., MOVEFILE_REPLACE_EXISTING)`，覆盖已存在目标会成功（本任务实测确认）。所以兜底既多余、又自造风险窗口。

**风险窗口的实际大小要说准（实测修正了本 prd 初稿的估计）**：目标被占用时 `os.Rename` 返 `Access is denied`，而该场景下 `os.Remove` **同样失败**（Windows 不允许删打开中的文件），故兜底在最常见的失败场景里既没帮上忙、也不会造成丢失。真正会丢的是「`Remove` 成功而重试 `Rename` 失败」的**窄窗口**（如两次调用之间目标被别的进程重建为目录）——属**窄窗口**，不是初稿说的「持久窗口」。

**结论不变**：兜底是错的（前提错、无用、留窗口），应整段删除、直接用 `os.Rename`。

**#3 legacyjournal 坏块被删（净数据丢失）**（`legacyjournal.go`）：

```
:204-205   cands, bad := scanLegacyJournals(root, workspaceDir)
           report.BadBlocks = bad            // 坏块被收集并报给用户
...
:253       removed, rerr := removeLegacyJournalFiles(root, workspaceDir)   // ← 无条件
```

`:253` 的删除**不看 `bad` 是否非空**。`removeLegacyJournalFiles`（`:397-414`）删除 workspaceDir 下**所有** `journal-*.md`。于是：坏块被"报告"了，源文件却被删了，用户拿不回内容。**报告 ≠ 保护**——把坏块计入 `BadBlocks` 让人以为它被妥善处理，实际是"先告诉你我要删，删完你就没了"。

**#4 spec.go 推导恒空**（`spec.go:56-65`）：守卫是 `len(parts) >= 5`，但真实路径
`.specrune/spec/backend/cli-command-surface.md` 按 `/` 切分只有 **4 段**（`paths.go:38/42` 确认
`DirWorkflow=".specrune"`、`DirSpec="spec"`）。**整个推导块永不执行**，`Package` 与 `Layer` 恒为空。

`else` 分支的 `sf.Layer = parts[2]` 本身是对的，只是够不着；代码与内层 `>= 6` 分支都假设
`<pkg>/<layer>/<file>` 五段布局，本仓实际是 `<layer>/<file>` 四段。消费点在 `context.go:599`
（`Package: s.Package, Layer: s.Layer`），故 `specs` 列表里这两列永远为空。

**#12 snapshot 索引竞态**（`snapshot.go`）：`snapshotMu`（`:136`，用于 `:176`）只在**进程内**互斥；索引走 read-modify-write（`readSnapshotIndex:237` → `pruneLatestKeys` → `WriteFileAtomic:234`），跨进程无任何保护。两个 specrune 进程并发编译同一仓库时，后写者覆盖前写者的整份索引，丢失前者写入的 `Items`/`Latest` 条目——而 `:223-226` 注释已说明 `Latest` 残留键的后果是「静默误判：稳定性比较悄悄从头开始」。

## 需求（仅限已坐实项）

1. **（#3）坏块存在时不得删除源 journal**：`removeLegacyJournalFiles` 的调用须以「本次扫描无坏块」为前提；有坏块则保留源文件，并在报告里明确说明「因存在坏块，源文件已保留未删除」。这是本任务优先级最高的一条——它现在是**净丢失**。

2. **（#1）原子写不得在可恢复失败里删除目标**：只有确认 rename 失败的原因是「目标不存在」才可直接 rename；否则不得对可能完好的目标做无条件 `Remove`。需给出既保住原子性、又不在失败路径上销毁既有内容的写法（跨平台均成立）。补回归测试：模拟两次 rename 均失败，断言原文件仍在。

3. **（#4）spec 路径推导修正**：按本仓真实四段布局（`.specrune/spec/<layer>/<file>.md`）推导 `Layer`，并让 `Package` 的赋值路径可达或明确置空——不留「永不执行的分支」。消费点 `context.go:599` 需能看到正确的 `Layer`。补测试锁定真实布局下的推导结果。

4. **（#12）snapshot 索引跨进程保护**：索引的 read-modify-write 必须在跨进程层面互斥（进程内 `snapshotMu` 不够）。测试须真正并发两个实例，断言不丢条目。

5. **（#8）`padRight` 双实现收敛**：与 `jscompat-primitives.md` §5「重复实现清单已清空」的声明对齐——要么合并为单一实现，要么把清单改回如实状态。宽度语义（字节 vs rune）随收敛一并核实。

6. **（#2）BOM 前缀处理**：`parseEvidenceCard` 的前缀判定须容忍文件开头的 U+FEFF，避免 `prependEvidenceCard` 补出重复卡。CRLF 无需处理（`TrimSpace` 已覆盖），不得为此引入多余改动。

7. **（#5）speccheck 去重键统一到同一根**：`speccheck.go:182` 以**仓库根**校验 `ref` 后写入 `missingIndex`，而 `:199` 查表时用 `filepath.Join(specDir, tok)`（spec 文件所在目录）。两套根不同、键永不相等，`:198`「index 表里已报告过的断链，正文扫描不重复报」的意图**从不生效**。统一到同一根使去重真正生效。后果是**重复报告**（同一条断链在 index 表与正文各报一次），非数据丢失，故优先级低于 #1/#3。

## 待核实项（核实后可能追加需求，不预设结论）

managedremoval 非严格分支（#6）、YAML 转义（#11）。这 2 条在核实前不得当作可信缺陷实现。

## 验收标准（可复核）

- [ ] `ConvertLegacyJournals`：扫描出坏块时，源 `journal-*.md` 文件仍在磁盘上；无坏块时才删除。
- [ ] `WriteFileAtomic`：目标为**已存在目录**时替换失败，断言返回错误且目标未被销毁（新实现不含任何对目标的删除动作；注入式失败不可移植，故用真实可移植的失败构造）。
- [ ] spec 推导：真实四段布局下 `Layer` 推导正确，`Package` 行为明确；`specs` 列表不再显示空层。
- [ ] snapshot 索引：两实例并发写入不丢条目。
- [ ] `padRight`：仓内只剩一处实现；宽度语义有测试锁定。
- [ ] doctor 证据卡：带 BOM 的报告不被补出第二张卡。
- [ ] speccheck：同一条断链在 index 表与正文各报一次的现象消失（去重键已统一到同一根）。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue；三 GOOS `go build ./...` 通过。

## 不在范围

- 证伪的 2 条（#9 / #10）——实现它们会改坏已正确的代码
- 未核实的 2 条（核实后再定）
- 存储层整体重构

## 开放问题

- 2 条待核实项（见上）。