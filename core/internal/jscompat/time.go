package jscompat

import (
	"fmt"
	"math"
	"time"
)

// ISOMillisFormat 是 JS `Date.prototype.toISOString()` 的输出格式。
//
// 不能用 time.RFC3339Nano：它对整数秒省略小数部分、对非整毫秒输出 6/9 位，
// 于是同一份日志在两个实现下会得到不同字符串，而排序与去重都建立在这些
// 字符串上。
const ISOMillisFormat = "2006-01-02T15:04:05.000Z"

// MaxTimeMillis 是 JS Date 能表示的最大毫秒数（±8.64e15）。
const MaxTimeMillis = 8.64e15

// ToISOString 等价于 JS 的 `Date.prototype.toISOString()`。
//
// ok=false 表示毫秒数超出 JS Date 的可表示范围，此时 JS 会抛 RangeError。
//
// 年份落在 0..9999 之外时 JS 用**扩展年份**形（`+275760-09-13T…` / 负号同理，
// 至少 6 位数字）。Go 的 time.Format 不会自动这么写，所以那一段手工拼。
func ToISOString(ms float64) (string, bool) {
	if math.IsNaN(ms) || ms < -MaxTimeMillis || ms > MaxTimeMillis {
		return "", false
	}
	// JS 的 TimeClip 语义是**向零截断**（math.Trunc），不是「sec 向下、nsec 就近」
	// 的混合取整——后者在负的非整数毫秒上会差 1ms（ms=-1500.7 时 Floor+Round 得
	// -1501ms，JS 得 -1500ms）。先把毫秒整体截断，再用同一个值拆两半。
	//
	// sec 仍用 Floor：这保证 nsec 恒落在 [0, 1000ms)，对负数也不会出现
	// 「-0s 加 999ms」那种把负纳秒交给 time.Unix 的绕远路。
	msT := math.Trunc(ms)
	sec := int64(math.Floor(msT / 1000))
	nsec := int64(msT-float64(sec)*1000) * int64(time.Millisecond)
	t := time.Unix(sec, nsec).UTC()

	year := t.Year()
	if year >= 0 && year <= 9999 {
		return t.Format(ISOMillisFormat), true
	}
	sign := "+"
	if year < 0 {
		sign = "-"
		year = -year
	}
	return fmt.Sprintf("%s%06d-%02d-%02dT%02d:%02d:%02d.%03dZ",
		sign, year,
		int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(),
		t.Nanosecond()/int(time.Millisecond)), true
}

// 无时区时间戳的解析布局，顺序即优先级。
//
// 分成两组是因为 JS 对它们的**时区假设不同**，这点很容易踩：
//   - 仅日期形（`2026-09-24` / `2026-09` / `2026`）→ 按 **UTC** 解释
//   - 带时间的无时区形（`2026-09-24T01:00:00`）→ 按 **本地**时间解释
//
// 也就是说同一份日志在一台 UTC+8 机器和一台 UTC 机器上会被解析成不同的时刻。
// 这不是缺陷而是 JS 的既定规则，上游继承了它，所以这里也照做。
var localISOLayouts = []string{
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02T15",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
}

var utcISOLayouts = []string{
	"2006-01-02",
	"2006-01",
	"2006",
}

// ParseISOMillis 把时间戳字符串解析成 Unix 毫秒；不可解析返回 ok=false。
//
// 语义对齐 JS 的 `Date.parse`（对 ISO 形状及 V8 的少数扩展）：不可解析时
// 上游会拿到 NaN。调用方据此区分「用户给的时间串写错了」（应当报错退出）与
// 「数据里的时间戳坏了」（应当放行）——同一套解析、两种处置，所以这里不做
// 任何兜底。
func ParseISOMillis(s string) (float64, bool) {
	t := Trim(s)
	if t == "" {
		return 0, false
	}
	// 带时区（`Z` 或 `±HH:MM`）的标准形。
	if v, err := time.Parse(time.RFC3339Nano, t); err == nil {
		return float64(v.UnixMilli()), true
	}
	for _, layout := range localISOLayouts {
		if v, err := time.ParseInLocation(layout, t, time.Local); err == nil {
			return float64(v.UnixMilli()), true
		}
	}
	for _, layout := range utcISOLayouts {
		if v, err := time.ParseInLocation(layout, t, time.UTC); err == nil {
			return float64(v.UnixMilli()), true
		}
	}
	return 0, false
}

// ParseDate 解析 JS 的 `new Date(s)` 能接受的时间串。
//
// ok=false 表示会得到 NaN。
func ParseDate(s string) (time.Time, bool) {
	ms, ok := ParseISOMillis(s)
	if !ok {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(ms)).UTC(), true
}

// ISOFromTime 按 JS 的格式输出时间。
func ISOFromTime(t time.Time) string { return t.UTC().Format(ISOMillisFormat) }

// ISODatePrefix 返回 ISO 串的日期部分，等价于 `toISOString().slice(0, 10)`。
func ISODatePrefix(t time.Time) string {
	s := ISOFromTime(t)
	if len(s) < 10 {
		return s
	}
	return s[:10]
}
