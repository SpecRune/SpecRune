# 修复 mem 读取一致性与解析健壮性

## 目标

修复会话读取路径上的健壮性缺陷。原始审计描述列 7 条，**逐条读代码核实后：3 条坐实、3 条证伪、1 条部分成立**。坐实项进入需求；证伪项不实现；歧义项只记录。

## 核实结果（2026-10-11 读代码，非引用审计描述）

| # | 原始描述 | 核实结论 |
|---|---|---|
| 1 | sqlite readStable 不校验 -wal 指纹 | **证伪**。全 core 搜不到 `readStable`；唯一 WAL 命中是 `platform_devin.go` 描述 Devin CLI 自己数据库的模式。指向不存在的代码。 |
| 2 | BuildChildIndex 环导致死循环 | **坐实，且比描述更严重**。见下。 |
| 3 | Claude `--cwd` 过滤与其它适配器相反 | **证伪**。7 个适配器统一赋值 `Cwd`，过滤共用同一个 `sameProject`（`filter.go:159`），不存在「Claude 与其它相反」的分支。`context.go:205` 的 `wide.Cwd = ""` 是故意放宽以免漏，不是反向过滤。 |
| 4 | JSONL leftover 无上限 | **坐实，且违反该函数自己声明的不变量**。见下。 |
| 5 | decodePathComponent 非 UTF-8 不拒绝 | **事实成立但无害**。`filter.go:44-64` 确实不拒绝非法 UTF-8，但消费点 `mem.go:729` 的后果是该目录匹配失败→跳过，即 **fail-closed**，不崩溃也不误匹配。方向正确，记为观察项。 |
| 6 | 搜索偏移小写折叠错位 | **证伪**。mem 包内 `offset`/`Offset` 零命中；全 core 唯一命中是 `cli/codex_hook.go:137` 的输入长度上限。`splitTokens`（`search.go:274-285`）只做折叠 + 空白切分，无偏移概念。 |
| 7 | jscompat 毫秒取整与 JS 截断不符 | **坐实**。见下。 |

## 坐实项详情

**#2 BuildChildIndex 环**：`sessions.go:159-170` 的传递展开用显式栈且**无 visited 集合**，弹栈后无条件 `stack = append(stack, direct[cur.ID]...)`。数据中 A.parent=B、B.parent=A 时无限循环，且 `flat` 无界增长——不只是死循环，是死循环叠内存爆炸。`parent_id` 来自被解析的会话文件，属外部可写数据。

**#4 JSONL leftover**：`jsonl.go:15` 的文档注释明确承诺「**有界内存**：按 256 KB 窗口推进」。但实现 `:61-68` 在无换行时 `from` 恒为 0，每轮 `leftover = chunk` 即 +256 KB 无界增长，同时 `chunk := leftover + …` 每轮再复制一遍。一个无换行（或单行超长）的文件即可吃穿内存，正是该注释承诺要防的情况。

**#7 jscompat 取整**：`time.go:31-32` 中 `sec` 用 `math.Floor`（向下）、`nsec` 用 `math.Round`（就近）。JS `Date` 的 TimeClip 语义是**向零截断**，两者混用会在非整数毫秒上偏差。例：JS `new Date(-1500.5)` 截断为 -1500ms；当前实现得 `sec=-2, nsec=500ms` = -1500ms……该例恰好对上，但 `ms=-1500.7` 等负小数会偏 1ms。属真错，影响面窄。

## 需求

1. **BuildChildIndex 环防护**：传递展开必须记录已访问会话，使含环输入在有限步内终止。语义要求：环上其余后代仍应收敛到首个祖先，且结果内无重复会话。补回归测试（至少 A↔B 互指）。
2. **JSONL leftover 上界**：`ReadJSONL` 的内存占用必须真正有界，与 `jsonl.go:15` 的声明一致。单行超长时按既有「坏行静默跳过」风格处理（丢弃至下一个换行后重新同步），不得改变正常文件的解析结果，也不得破坏「访问器返回 true 即提前停止」的语义。
3. **jscompat 时间取整改成截断语义**：`ToISOString` 的取整与 JS `Date` 一致（向零截断）。注意保留 `time.go:29-30` 注释所述的负数时间点处理（规避 `-0s`+999ms 的绕远路），改动不得破坏它。

## 观察项（不修，仅记录）

- `decodePathComponent` 不拒绝非法 UTF-8：消费点是路径匹配，失败方向 fail-closed，无需修复。
- `sameProject`（`filter.go:169-170`）用 `strings.ToLower` 而非 `jsLowerCase`。初看像违反 `casefold.go` 的「单一折叠实现」规矩，但那条规矩针对检索/去重/工具名比对，而此处是文件系统路径比较——JS `toLowerCase` 带特殊映射（Kelvin 符号→k、İ→i̇），用于路径比较未必更合适。**歧义未决，不动**。

## 验收标准（可复核）

- [ ] `BuildChildIndex`：含环输入（A↔B 互指）下函数终止；结果内无重复会话；环外后代仍正确收敛到祖先。
- [ ] `ReadJSONL`：单行远超 256 KB 的文件在有界内存下读完并正常解析其后的行；正常文件解析结果与改动前逐字节一致；访问器提前停止的语义不变。
- [ ] `ToISOString`：非整数毫秒（含负小数）输出与 JS `Date` 一致；既有 `time_test.go` 全绿。
- [ ] `go test ./internal/mem/ ./internal/jscompat/ -count=1` 全绿；`cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。

## 不在范围

- #1 / #3 / #6 —— 核实后证伪，指向不存在或已正确实现的代码
- 会话读取的整体重构
- 上述两条观察项

## 开放问题

无。