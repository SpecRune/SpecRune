package mem

import "specrune/internal/jscompat"

// =============================================================================
// 大小写折叠
// =============================================================================
//
// 检索、去重、工具名比对都建立在「把两边都转小写再比对」之上，所以这个转换
// 必须是**同一个**函数，否则会出现「同一段文本在两处折叠成不同结果」的诡异
// 不命中。
//
// 实现放在 internal/jscompat：那里的规则是「与 Node 运行时逐位等价」，本包
// 只是把它接到自己的命名习惯上，不再另存一份。

// Lower 是 jsLowerCase 的对外形式。
//
// 暴露出来是为了让「大小写不敏感」在本项目里只有一个实现。调用方（CLI）
// 只是要渲染标题里的关键词，看上去用 strings.ToLower 也一样——但那样打印
// 出来的过滤词与真正生效的过滤词会在带条件映射的字符上分叉。
func Lower(s string) string { return jsLowerCase(s) }

// jsLowerCase 等价于 JS 的 `String.prototype.toLowerCase()`。
func jsLowerCase(s string) string { return jscompat.LowerCase(s) }
