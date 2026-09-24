package channel

import (
	"sort"

	"specrune/internal/jscompat"
)

// trimJS 等价于 JS 的 `String.prototype.trim()`。
//
// 用 JS 的空白集合而不是 Go 的 unicode.IsSpace：两者差在 U+FEFF（BOM，
// JS 算空白、Go 不算）与 U+0085（反之）。名字、描述这类字段可能带着从
// 网页或编辑器复制来的 BOM。
func trimJS(s string) string { return jscompat.Trim(s) }

// sortStrings 原地升序排序，返回同一个切片。
func sortStrings(in []string) []string {
	sort.Strings(in)
	return in
}
