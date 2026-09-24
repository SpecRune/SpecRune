package mem

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

func isWindows() bool { return runtime.GOOS == "windows" }

// =============================================================================
// URL 组件编解码（等价于 JS 的 encodeURIComponent / decodeURIComponent）
// =============================================================================
//
// 不能直接用 net/url：Go 的 QueryEscape 把空格编成 `+`、PathEscape 对子分隔
// 字符的处理也不同，而 Grok 的目录名是它自己用 encodeURIComponent 生成的——
// 猜错一个字符就找不到那个项目的会话。

// uriUnreserved 是 encodeURIComponent 不编码的字符集合。
const uriUnreserved = "-_.!~*'()"

func encodePathComponent(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteByte(c)
		case strings.IndexByte(uriUnreserved, c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// errURI 表示非法的百分号转义。
var errURI = errors.New("URI malformed")

func decodePathComponent(s string) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", errURI
		}
		hi, ok1 := hexVal(s[i+1])
		lo, ok2 := hexVal(s[i+2])
		if !ok1 || !ok2 {
			return "", errURI
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// =============================================================================
// 过滤原语
// =============================================================================

// inRange 是单点区间判断：`since ≤ t ≤ until`。
//
// iso 为空或不可解析时放行。后者容易看错：解析失败在上游会得到 NaN，而
// `Number.isNaN(+t)` 为真时直接 return true——「时间戳坏了」在这里的表达是
// 「不过滤」，不是「过滤掉」。会话列表里一个格式古怪的时间戳不该让那条会话
// 从结果里消失。
//
// 会话列表用的是 inRangeOverlap（区间相交）而不是它；它保留下来是因为它是
// 那套语义的退化形式，也是唯一能表达「只看单个时间点」的地方。
func inRange(iso string, f Filter) bool {
	if iso == "" {
		return true
	}
	ms, ok := parseISOMillis(iso)
	if !ok {
		return true
	}
	if f.Since != nil && ms < float64(f.Since.UnixMilli()) {
		return false
	}
	if f.Until != nil && ms > float64(f.Until.UnixMilli()) {
		return false
	}
	return true
}

// inRangeOverlap 判断会话的生命周期 `[start, end]` 是否与查询窗口相交。
//
// 用「相交」而不是「单点落在窗口内」：一个跨天进行的长会话，其 created 早于
// `--since` 但仍活跃于窗口内——按单点判断会被丢掉，而这恰恰是最该被找回来的
// 那种会话。
//
// 退化输入：两端都缺 → 放行（没有时间戳就不按时间过滤）；缺一端 → 退化成
// 另一端的单点判断；不可解析的时间戳 → 让可解析的那一端说了算。
func inRangeOverlap(start, end string, f Filter) bool {
	s, e := start, end
	if s == "" {
		s = end
	}
	if e == "" {
		e = start
	}
	if s == "" && e == "" {
		return true
	}
	if f.Since != nil && e != "" {
		if ms, ok := parseISOMillis(e); ok && ms < float64(f.Since.UnixMilli()) {
			return false
		}
	}
	if f.Until != nil && s != "" {
		if ms, ok := parseISOMillis(s); ok && ms > float64(f.Until.UnixMilli()) {
			return false
		}
	}
	return true
}

// sameProject 判断 sessionCwd 是否位于 target 之内（相等或为后代目录）。
//
// target 为空表示不做项目限定，全部命中；反过来，做了限定时 cwd 未知的会话
// 会被丢掉——「不知道它属于哪个项目」不等于「它属于这个项目」。
func sameProject(sessionCwd, target string) bool {
	if target == "" {
		return true
	}
	if sessionCwd == "" {
		return false
	}
	a := absClean(sessionCwd)
	b := absClean(target)
	return a == b || strings.HasPrefix(a, b+string(filepath.Separator))
}
