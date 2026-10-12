# 设计：截断保真、折叠安全匹配、预算硬顶

## D1 TruncateUTF8 收尾语义

保留现有结构（回退找首字节 → 判断序列是否放下），只修正返回：

- `end := (i-1) + seqLen`；`end > len(truncated)` → `end = i-1`（连首字节一起丢）；否则 `truncated[:end]`（完整序列含续字节）。
- ASCII 末字节路径（回退循环未启动）保持 `truncated[:i]`（即整体）。
- 不换用 `utf8.DecodeLastRune` 类重写：回退循环对「非法 UTF-8 尾部散续字节」的宽容（丢尾部散续字节）要保持；只修「完整序列被切」的返回。

## D2 ShouldSkipBreadcrumb 匹配方式

改为 rune 粒度匹配，消除跨串字节偏移：

- `promptRunes := []rune(prompt)`；`kwRunes := []rune(strings.ToLower(keyword))`。
- 对每个 `start ∈ [0, len(promptRunes)-len(kwRunes)]` 逐 rune 比较 `unicode.ToLower(promptRunes[start+j]) == kwRunes[j]`（与 `strings.ToLower` 同为 simple case mapping、rune 数不变，比较等价）。
- 命中后取边界 rune：`promptRunes[start-1]`（若有）与 `promptRunes[start+len(kwRunes)]`（若有），复用 `isWordCharStr`；两侧都非词字符 → true，否则 `start++` 继续。
- 复杂度 O(n·m)，prompt 量级下无问题；不引入新依赖。

## D3 预算硬顶

- 三类 notice 统一：`HasRoom(len(notice))` 通过才 `Add` 并进入 `parts`；否则内容不进块，事实进 `res.Warnings`（二进制/索引场景的候选裁决仍落 `res.Dropped`，原因含「预算耗尽」）。
  - 二进制 notice（`:855-866`）
  - 索引行（`:881-893`）
  - 目录超限 notice（`:912-932`；文件本身继续按截断后的列表逐个走预算）
- 块记账覆盖块间分隔符：追加一个 part 记账 `len(block)+2`（`\n\n`；首块多记 2 字节是允许的保守余量），使 `res.Bytes <= MaxTotal` 严格成立。
- `res.Block = strings.Join(parts, "\n\n")`、`res.Bytes = len(res.Block)`（`:442-443`）不变——预算必须对齐这个真实度量。
- prepend 说明（清单读不到、空清单，`:424-440`）是单次故障路径，保留豁免（prd 已注明不在验收场景）。

## 测试落点

- `context_budget_test.go`（或相邻）：TruncateUTF8 表驱动 + 性质测试；预算复现场景（候选多、900 字节）断言不破顶 + Warnings 可见。
- `ShouldSkipBreadcrumb` 现有测试所在文件（或相邻）：折叠字符用例与边界用例。
- 全量：`cd core && go test ./...`；`golangci-lint run ./...`。

## 备选方案

（否决了哪些做法 + 为什么）

1. **只加 `HasRoom` 守卫、不把分隔符计入预算** —— 否决：`res.Bytes` 是 `len(Join(parts, "\n\n"))`，分隔符真实占字节；测试场景里 2×N 的分隔符仍会顶穿，验收不变式立不住。
2. **三类 notice 改为「永远不写块、只记 Dropped」** —— 否决：notice 的裁决可见性写进 prompt 是既定契约（`requirements/injection-runtime.md`「必须留裁决」）；降级到 Warnings 保留 fail-visible，全部丢弃会把「预算不足」本身也藏起来。
3. **给 notice 豁免预算（正文受限、notice 不限）** —— 否决：审计实测的 6.8 倍超限正是这条思路的实际效果；`max_total_bytes` 契约是 whole block，没有豁免条款。
4. **面包屑改为「把 lowerPrompt 的字节偏移映射回原串 rune 索引」** —— 否决：同样可行但要维护两套索引换算；rune 直配是单一直觉实现，且天然不 panic。
5. **TruncateUTF8 重写为按 rune 解码再回填** —— 否决：现有实现对非法输入有明确的宽容行为（丢尾部散续字节），重写会改变非法输入下的输出，超出本任务范围。
