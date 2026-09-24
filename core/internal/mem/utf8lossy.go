package mem

import "specrune/internal/jscompat"

// =============================================================================
// UTF-8 有损解码
// =============================================================================
//
// 会话文件按 256 KB 分块读取。一块的边界可能正好落在一个多字节字符中间，
// 于是每一块都必须**单独**解码——这和「先把整个文件读进来再解码」的结果不同。
// 为了和上游逐字节一致，分块方式与解码算法都要对齐。
//
// 算法（Unicode 最大子部分规则）与逐字节对照语料都在 internal/jscompat。

// decodeUTF8Lossy 按最大子部分规则解码，行为与 Node 的 `toString("utf8")` 一致。
func decodeUTF8Lossy(b []byte) string { return jscompat.DecodeUTF8Lossy(b) }
