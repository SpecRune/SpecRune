# 修复注入链：UTF-8 截断、面包屑 panic、预算顶穿

## 目标

修复注入链三处缺陷：

1. `TruncateUTF8` 在截断点恰逢完整多字节字符末尾时丢掉续字节，产出非法 UTF-8——注入到 prompt 里的规范变成乱码；
2. `ShouldSkipBreadcrumb` 用大小写折叠后的字节偏移去切原串，折叠改变字节长度的字符会让它越界 panic 或边界误判；
3. 预算耗尽后，二进制 notice、索引行 notice、目录超限 notice 绕过 `HasRoom` 追加进注入块，`max_total_bytes` 被逐条顶穿。

## 确认事实（2026-10-10 审计 + 2026-10-11 复核）

- `core/internal/trellis/context.go:44-76` `TruncateUTF8`：回退循环定位到最后一段首字节后，`return truncated[:i]` 在「首字节的完整序列恰好放下」时只保留到首字节为止，丢掉其后已存在的续字节。复现：`TruncateUTF8([]byte("中文测试"), 3)` 期望 `"中"`、实际 `"\xe4"`；`("a中b𝄞c", 4)` 期望 `"a中"`、实际 `"a\xe4"`。
- `core/internal/trellis/workflow.go:542-573` `ShouldSkipBreadcrumb`：`lowerPrompt := strings.ToLower(prompt)` 后以 lowerPrompt 的字节偏移 `start/end` 去切 `prompt[:start]` / `prompt[end:]`。匹配位置之前存在「小写化后字节变长」的字符（如 Ⱥ U+023A 2 字节 → ⱥ U+2C65 3 字节）时 `start` 可越过 `len(prompt)` → panic；变短时（如 İ U+0130 → i）边界 rune 取错。复现：`strings.Repeat("Ⱥ", 11) + "no-trellis"` panic。词字符规则（含连字符、Unicode 字母数字）与既有用例语义必须保持。
- `context.go:855-866`（二进制 notice）、`881-893`（总预算耗尽后的索引行）、`912-932`（目录超限 notice）三处 `budget.Add(...)` 前不检查 `HasRoom`，且这些块都会进入 `parts`；`res.Block = strings.Join(parts, "\n\n")`、`res.Bytes = len(res.Block)`（`context.go:442-443`）。审计实测：候选多、`max_total_bytes=900` 时 `res.Bytes=6106`。
- 同类护栏先例在同文件 `392-406`（research 过期 notice）：`HasRoom` 不足时降级为 `res.Warnings`，「fail-visible 但不破顶」。
- 规范锚点：`backend/injection-chain.md` 的 `max_total_bytes` 契约与 stale-notice 护栏记录（:184、:247）、词字符/面包屑定义（:349）；`requirements/injection-runtime.md` 的「目录上限截断必须留裁决」。

## 需求

1. `TruncateUTF8`：输出必须是输入的前缀、合法 UTF-8（输入合法时）、长度 ≤ cap（cap>0 时）；「完整序列恰好放下」保留整个序列（含续字节），「序列没放下」连首字节一起丢弃。`cap<=0` 或 `len(data)<=cap` 原样返回的语义不变。
2. `ShouldSkipBreadcrumb`：不再用折叠后的字节偏移切原串；任意输入（含折叠改变字节长度的字符）不得 panic，结果与「大小写不敏感 + 词字符边界（含连字符、Unicode 字母数字）」语义一致。
3. 预算硬顶：所有由候选物化产生的追加（三类 notice + 块间分隔符）必须先过 `HasRoom`；记账必须覆盖块间分隔符（`res.Bytes` 是 `len(strings.Join(parts, "\n\n"))` 的直接度量）。放不下时按 `392-406` 先例降级——notice 内容不进块、事实进 `res.Warnings`（二进制/索引场景的候选裁决仍落 `res.Dropped`）。不变式（验收场景、无清单告警 prepend）：`max_total_bytes > 0` ⇒ `res.Bytes <= max_total_bytes`。
4. 测试：三条各有回归测试；现有套件不回归。

## 验收标准（可复核）

- [ ] `TruncateUTF8` 表驱动：`("中文测试",3)=="中"`、`("a中b𝄞c",4)=="a中"`、`("中文测试",2)==""`、`("café",4)=="caf"`、`("abc",10)=="abc"`、`cap<=0` 原样；性质测试：对合法 UTF-8 输入，输出总是输入前缀、合法 UTF-8、长度 ≤ cap。
- [ ] `ShouldSkipBreadcrumb`：`strings.Repeat("Ⱥ",11)+"no-trellis"` 不 panic 且为 false；`"  no-trellis  "`、`"No-Trellis"`、`"no-trellis。"`、`"İ no-trellis"` 为 true；`"xno-trellis"`、`"no-trellisx"`、`"中no-trellis"`、`"İno-trellis"` 为 false。
- [ ] 预算：构造候选多、`max_total_bytes` 小的编译场景（参照审计复现：候选 38、预算 900），断言 `res.Bytes <= max_total_bytes`，且被放弃 notice 的事实出现在 `res.Warnings`。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue。

## 不在范围

- 候选排序/选择算法（research 优先包等）
- 清单读不到 / 空清单两条 prepend 说明的预算豁免（单次、故障路径；验收场景不含）
- 上游 Python 实现的逐行对齐

## 开放问题

（无）
