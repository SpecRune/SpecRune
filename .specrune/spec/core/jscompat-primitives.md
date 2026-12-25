# JS 兼容原语（`internal/jscompat`）

> 实现细节与 API 清单以代码、注释和测试为准；本文只记录必须守住的行为契约与选择依据。

## 为什么这个包不做顺手优化 {#why-code-spec}

本仓同时与 Node 和 Python 上游共享磁盘格式、比较规则和时间格式。语言语义上的细微差异无法靠“看起来对”判断，而且同一转换只能有一份实现：两个近似实现会让同一份数据在不同投影里得到不同结果，且各自测试都可能通过。

因此 `core/internal/jscompat/` 的既有原语不做顺手优化；偏离上游的可疑行为必须在代码注释里写明依据，并由该包测试锁住。

验证：go test ./internal/jscompat（原语等价与分歧用例）。

## 范围与触发 {#scope-and-triggers}

涉及大小写折叠、UTF-16 长度/偏移、JS 空白集、ISO 毫秒时间戳或有损 UTF-8 解码时，先复用已有原语，不要就地写近似实现。新增原语必须附上游等价规则与分歧用例；发现“看起来可以简化”的先确认是否影响落盘格式或跨进程比较。

验证：go test ./internal/jscompat（范围触发与新增原语用例断言）。

## 时区分叉 {#timezone-fork}

没有时区的 ISO 时间：**仅日期形按 UTC，带时间的日期时间形按本地时区**。这是 JS 既定规则，不是可修正的缺陷；它意味着同一份无时区日期时间在 UTC+8 与 UTC 机器上会解析成不同时刻，跨机器比较结果可能不同。判断依据是输入形态，不是时间戳看起来是否正确。

验证：`core/internal/jscompat/time.go` 的行为由 `core/internal/jscompat` 与 `core/internal/mem` 的测试覆盖，两种形态都必须有用例。

## UTF-8 有损解码 {#utf8-lossy-decode}

遵循 Unicode「最大子部分」规则，与 Node 的 `Buffer` 解码一致：截断但合法的多字节头整体产生一个 U+FFFD；非法后继从合法头部之后重新扫描；非法首字节逐字节前进。Go 标准库的两个常见候选分别会多报或少报 U+FFFD，不能替代。

这条契约同时约束流式读取：会话文件按块读取时，块边界可能落在多字节字符中间；必须按与上游一致的方式逐块有损解码再拼接 leftover，不能把原始字节拼起来整体解码。验证见 `core/internal/jscompat/` 与 `core/internal/mem/jsonl_test.go`。

验证：go test ./internal/jscompat ./internal/mem（`TestReadJSONLCrossChunkMultibyte` 与有损解码用例）。

## 仓内重复实现清单 {#duplicate-implementations}

`mem` 对 jscompat 的包装只是对外 API 的一行转发，不持有第二份实现；保留转发不等于重复。非 JS 原语中 `mem.Recency` 与 `ui.PadRight`（宽度按 rune 计）也各自只允许一份实现。判断“是否还有第二份实现”时不要把注释里的提及算作调用点。

验证：go test ./internal/jscompat ./internal/mem ./internal/ui（重复实现清单断言）。

## 完整映射与简单映射的判据 {#full-vs-simple-mapping}

任意来源的值在落盘键、会话键或跨进程比较面需要完整大小写映射，不能直接用 `strings.ToLower`；只有值域被正则/字面量约束为 ASCII、且不流出进程时才允许简单映射。偏离上游的代价不是“两边都匹配不上”，而是“一边匹配、另一边不匹配”，两边各自的测试仍可能都是绿的。

三问判据：值从哪来、下游流到哪、偏离后果是什么。完整映射的等价性与分歧用例留在 `core/internal/jscompat` 的代码注释和测试里，本节不复制函数签名、错误矩阵或用例清单。

验证：go test ./internal/jscompat ./internal/mem（完整映射等价性与三问判据用例）。

## 验证方式

`验证：go test ./internal/jscompat ./internal/mem`；具体断言点见 `core/internal/jscompat/*_test.go`、`core/internal/mem/time_test.go`、`core/internal/mem/utf8lossy_test.go`、`core/internal/mem/jsonl_test.go`。
