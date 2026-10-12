# 修复杂项：原子写、doctor、归档与显示

## 目标

修复存储与杂项层的健壮性缺陷。原始描述列 12 条，**逐条读代码核实后：3 条坐实、1 条半对、1 条牵出新问题、7 条未核实**（见下）。已坐实的进入需求；未核实的**不预设结论**，核实后再定。

## 核实结果（2026-10-11 读代码）

编号与 Goal 行**逐条对应**，可与原始描述交叉核对。

| # | 原始描述 | 核实结论 |
|---|---|---|
| 1 | WriteFileAtomic Windows 回退双删致数据丢失 | **坐实**。见「坐实项详情」。 |
| 2 | doctor 证据卡 CRLF/BOM 失配 | **未核实**（首轮 grep 模式写错，未触达 doctor 本体） |
| 3 | legacyjournal 坏块文件仍被删 | **未核实**（grep 命中的 `Block` 全是 `context.go` 的注入块，噪音） |
| 4 | spec.go Layer/Package 推导错位 | **坐实，且比描述更严重：不是错位，是恒空**。见「坐实项详情」。 |
| 5 | speccheck 去重键失配 | **未核实**（已定位 `speccheck.go:421-428` 用 `seen[tok]` 去重，判据未查） |
| 6 | managedremoval 非严格分支缺校验 | **未核实**（已定位 `managedremoval.go:315-364` 的 `StrictPaths` 分支，判据未查） |
| 7 | ipc 头部无上限 | **半对**。负载**有**上限（`frame.go:69-71`，`MaxMessageSize = 64 << 20`，超出返 `ErrMessageTooLarge`）；头部循环 `:41-65` 确实无行数/长度上限 |
| 8 | ui padRight 宽度 | **牵出新问题**：`padRight` 在 `cli.go:568` 与 `feedback.go:96` 有**两份实现**；而 `jscompat-primitives.md` §5 声明「仓内重复实现清单（**已清空**）」——清单已与事实脱节 |
| 9 | templatehash .gitignore 排除 | **未核实**（已定位 `templatehash.go:195/204` 提及 `.gitignore`，判据未查） |
| 10 | store 空警告 | **未核实**（已定位 `store.go:388-479` 的 warnings 机制，判据未查） |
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

首次 rename 失败的常见原因**不是**"目标不存在"，而是文件被占用（杀毒/索引器/编辑器）、权限不足、跨卷——此时目标文件本来是好的，却被无条件 `Remove`；二次 rename 再失败则新内容也没写进去。失败窗口不是注释 `:91` 说的"极短"，而是**持久的**：用户文件永久丢失。这与该函数 `:58-59` 自己声明的「一次截断的写入就是用户数据丢失」直接矛盾。

**#4 spec.go 推导恒空**（`spec.go:56-65`）：守卫是 `len(parts) >= 5`，但真实路径
`.specrune/spec/backend/cli-command-surface.md` 按 `/` 切分只有 **4 段**（`paths.go:38/42` 确认
`DirWorkflow=".specrune"`、`DirSpec="spec"`）。**整个推导块永不执行**，`Package` 与 `Layer` 恒为空。

`else` 分支的 `sf.Layer = parts[2]` 本身是对的，只是够不着；代码与内层 `>= 6` 分支都假设
`<pkg>/<layer>/<file>` 五段布局，本仓实际是 `<layer>/<file>` 四段。消费点在 `context.go:599`
（`Package: s.Package, Layer: s.Layer`），故 `specs` 列表里这两列永远为空。

**#12 snapshot 索引竞态**（`snapshot.go`）：`snapshotMu`（`:136`，用于 `:176`）只在**进程内**互斥；索引走 read-modify-write（`readSnapshotIndex:237` → `pruneLatestKeys` → `WriteFileAtomic:234`），跨进程无任何保护。两个 specrune 进程并发编译同一仓库时，后写者覆盖前写者的整份索引，丢失前者写入的 `Items`/`Latest` 条目——而 `:223-226` 注释已说明 `Latest` 残留键的后果是「静默误判：稳定性比较悄悄从头开始」。

## 需求（仅限已坐实项）

1. **（#1）原子写不得在可恢复失败里删除目标**：只有确认 rename 失败的原因是「目标不存在」才可直接 rename；否则不得对可能完好的目标做无条件 `Remove`。需给出既保住原子性、又不在失败路径上销毁既有内容的写法（跨平台均成立）。补回归测试：模拟首次 rename 失败且二次失败的路径，断言原文件仍在。

2. **（#4）spec 路径推导修正**：按本仓真实四段布局（`.specrune/spec/<layer>/<file>.md`）推导 `Layer`，并让 `Package` 的赋值路径可达或明确置空——不留「永不执行的分支」。消费点 `context.go:599` 需能看到正确的 `Layer`。补测试锁定真实布局下的推导结果。

3. **（#12）snapshot 索引跨进程保护**：索引的 read-modify-write 必须在跨进程层面互斥（进程内 `snapshotMu` 不够）。测试须真正并发两个实例，断言不丢条目。

4. **（#8）`padRight` 双实现收敛**：与 `jscompat-primitives.md` §5「重复实现清单已清空」的声明对齐——要么合并为单一实现，要么把清单改回如实状态。宽度语义（字节 vs rune）随收敛一并核实。

## 待核实项（核实后可能追加需求，不预设结论）

doctor 证据卡 CRLF/BOM（#2）、legacyjournal 坏块删除（#3）、speccheck 去重键（#5）、managedremoval 非严格分支（#6）、templatehash .gitignore（#9）、store 空警告（#10）、YAML 转义（#11）。

这 7 条在核实前不得当作可信缺陷实现。

## 验收标准（可复核）

- [ ] `WriteFileAtomic`：模拟两次 rename 均失败的路径，原文件内容不变（当前实现会丢）。
- [ ] spec 推导：真实四段布局下 `Layer` 推导正确，`Package` 行为明确；`specs` 列表不再显示空层。
- [ ] snapshot 索引：两实例并发写入不丢条目。
- [ ] `padRight`：仓内只剩一处实现；宽度语义有测试锁定。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue；三 GOOS `go build ./...` 通过。

## 不在范围

- 未核实的 7 条（核实后再定）
- 存储层整体重构

## 开放问题

- 7 条待核实项（见上）。