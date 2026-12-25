package mem

import (
	"path/filepath"
	"runtime"
	"strings"
)

func isWindows() bool { return runtime.GOOS == "windows" }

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

// caseInsensitiveFS 报告宿主文件系统是否大小写不敏感。
//
// 只服务 sameProject 的路径形态归一。darwin / windows 常见卷（APFS/HFS+ 默认、
// NTFS）大小写不敏感：同一物理目录的异形态大小写应命中同一批会话。linux 常见
// 的大小写敏感卷上归一会把两个真实不同的目录并成一个，是行为回归，故不归一。
//
// 这是**宿主文件系统**的形态归一，不是 JS 的 toLowerCase 语义，所以用
// strings.ToLower 而非 jscompat；也不能用 EvalSymlinks 代替（后者不纠正大小写）。
func caseInsensitiveFS() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}

// sameProject 判断 sessionCwd 是否位于 target 之内（相等或为后代目录）。
//
// target 为空表示不做项目限定，全部命中；反过来，做了限定时 cwd 未知的会话
// 会被丢掉——「不知道它属于哪个项目」不等于「它属于这个项目」。
//
// 大小写不敏感的文件系统上先对两侧取小写再比较（见 caseInsensitiveFS）：
// 路径的用户输入形态与实际落盘形态可能不同大小写，但指向同一目录。
func sameProject(sessionCwd, target string) bool {
	if target == "" {
		return true
	}
	if sessionCwd == "" {
		return false
	}
	a := absClean(sessionCwd)
	b := absClean(target)
	if caseInsensitiveFS() {
		a = strings.ToLower(a)
		b = strings.ToLower(b)
	}
	return a == b || strings.HasPrefix(a, b+string(filepath.Separator))
}
