package mem

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestParseISOMillisMatchesNode 锁定 JS 的 `Date.parse` 时区规则。
//
// 容易踩的是这一条：**无时区的日期时间按本地时间解释**，而**仅日期按 UTC**。
// 同一份日志在一台 UTC+8 的机器与一台 UTC 机器上会被解析成不同的时刻——这是
// JS 的既定规则，上游继承了它。语料由 `TZ=Asia/Shanghai` 下的 Node 产出，
// 本测试同样要求该时区，否则两种实现在「本地」这一点上不可比。
func TestParseISOMillisMatchesNode(t *testing.T) {
	if _, offset := time.Now().Zone(); offset != 8*3600 {
		if os.Getenv("MEM_ALLOW_ANY_TZ") == "" {
			t.Skipf("corpus was generated with TZ=Asia/Shanghai (+08:00); current offset is %+d s. "+
				"Set MEM_ALLOW_ANY_TZ=1 to compare against a different zone.", offset)
		}
	}

	path := os.Getenv("MEM_TIME_CORPUS")
	if path == "" {
		t.Skip("set MEM_TIME_CORPUS to run the Node-generated time sweep")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var corpus struct {
		Inputs []string  `json:"inputs"`
		Out    []*string `json:"out"`
		Millis []float64 `json:"millis"`
		ISO    []*string `json:"iso"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}

	for i, in := range corpus.Inputs {
		want := corpus.Out[i]
		ms, ok := parseISOMillis(in)
		if want == nil {
			if ok {
				t.Errorf("parseISOMillis(%q) = %v, ok; want unparseable", in, ms)
			}
			continue
		}
		if !ok {
			t.Errorf("parseISOMillis(%q) failed; want %s", in, *want)
			continue
		}
		got, valid := jsToISOString(ms)
		if !valid {
			t.Errorf("jsToISOString(%v) invalid for input %q", ms, in)
			continue
		}
		if got != *want {
			t.Errorf("parseISOMillis(%q) → %s, want %s", in, got, *want)
		}
	}

	for i, ms := range corpus.Millis {
		want := corpus.ISO[i]
		got, ok := jsToISOString(ms)
		if want == nil {
			if ok {
				t.Errorf("jsToISOString(%v) = %q, ok; want a RangeError", ms, got)
			}
			continue
		}
		if !ok {
			t.Errorf("jsToISOString(%v) reported out-of-range; want %s", ms, *want)
			continue
		}
		if got != *want {
			t.Errorf("jsToISOString(%v) = %q, want %q", ms, got, *want)
		}
	}
}

// TestJSISOStringLocalRules 用固定期望值写明两条时区规则，不依赖外部语料。
func TestJSISOStringLocalRules(t *testing.T) {
	loc := time.Local
	t.Cleanup(func() { time.Local = loc })
	// 固定成 +08:00，让「本地」有确定含义。
	time.Local = time.FixedZone("CST", 8*3600)

	cases := []struct {
		in   string
		want string
		note string
	}{
		{
			"2026-09-24T01:02:03",
			"2026-09-23T17:02:03.000Z",
			"无时区的日期时间 → 按本地（+08:00）解释",
		},
		{
			"2026-09-24",
			"2026-09-24T00:00:00.000Z",
			"仅日期 → 按 UTC 解释，与上面那条不同",
		},
		{
			"2026-09",
			"2026-09-01T00:00:00.000Z",
			"仅年月 → UTC",
		},
		{
			"2026",
			"2026-01-01T00:00:00.000Z",
			"仅年份 → UTC",
		},
		{
			"2026-09-24T01:02:03+08:00",
			"2026-09-23T17:02:03.000Z",
			"带偏移 → 用偏移，与本地时区无关",
		},
		{
			"2026-09-24T01:02:03Z",
			"2026-09-24T01:02:03.000Z",
			"Z 即 UTC",
		},
		{
			"2026-09-24 01:02:03",
			"2026-09-23T17:02:03.000Z",
			"空格分隔是 V8 的扩展，同样按本地",
		},
	}
	for _, tc := range cases {
		ms, ok := parseISOMillis(tc.in)
		if !ok {
			t.Errorf("parseISOMillis(%q) failed (%s)", tc.in, tc.note)
			continue
		}
		got, _ := jsToISOString(ms)
		if got != tc.want {
			t.Errorf("parseISOMillis(%q) → %s, want %s  (%s)", tc.in, got, tc.want, tc.note)
		}
	}
}

func TestParseISOMillisUnparseable(t *testing.T) {
	for _, in := range []string{"", "   ", "not a date", "2026-13-45", "hello world"} {
		if _, ok := parseISOMillis(in); ok {
			t.Errorf("parseISOMillis(%q) reported parseable", in)
		}
	}
}

// TestToISOFromEpoch 锁定适配器层 `toIso` 的值域裁剪。
//
// 与 jsToISOString 的区别就是那两条：类型必须是数字、值必须落在 (0, 8.64e15]。
// epoch 0 被判为「没有时间戳」而不是 1970——上游就是这么写的，而且这个裁剪
// 恰好把「列里是 0」这种占位值挡在了外面。
func TestToISOFromEpoch(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{float64(1758675723456), "2025-09-24T01:02:03.456Z"},
		{float64(0), ""},
		{float64(-1), ""},
		// 年份超出 0..9999 时 JS 用扩展年份形，带 `+` 与至少 6 位数字。
		{float64(8.64e15), "+275760-09-13T00:00:00.000Z"},
		{float64(8.64e15 + 1), ""},
		{"1758675723456", ""}, // 字符串不是 number
		{nil, ""},
		{true, ""},
	}
	for _, tc := range cases {
		if got := toISOFromEpoch(tc.in); got != tc.want {
			t.Errorf("toISOFromEpoch(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestISOFromMillisRejectsNonPositive 记录 isoFromMillis 与 jsToISOString 的
// 分工：前者带裁剪，后者是纯粹的 toISOString。
func TestISOFromMillisRejectsNonPositive(t *testing.T) {
	if got := isoFromMillis(0); got != "" {
		t.Errorf("isoFromMillis(0) = %q, want empty", got)
	}
	if s, ok := jsToISOString(0); !ok || s != "1970-01-01T00:00:00.000Z" {
		t.Errorf("jsToISOString(0) = %q,%v; want the epoch", s, ok)
	}
	if got, _ := jsToISOString(-1); got != "1969-12-31T23:59:59.999Z" {
		t.Errorf("jsToISOString(-1) = %q, want the millisecond before the epoch", got)
	}
}

// TestToISOStringTruncatesMillis 锁定 JS TimeClip 的**向零截断**语义。
//
// 旧实现 sec 用 math.Floor、nsec 用 math.Round，是混合取整：正的小数毫秒会
// 就近进位、负的小数毫秒会差 1ms（ms=-1500.7 得 -1501ms，JS 得 -1500ms）。
// 期望值取自 `new Date(ms).toISOString()`（Node 实测）。
func TestToISOStringTruncatesMillis(t *testing.T) {
	cases := []struct {
		ms   float64
		want string
	}{
		{1500.7, "1970-01-01T00:00:01.500Z"}, // 截断到 1500，不是就近的 1501
		{1500.5, "1970-01-01T00:00:01.500Z"}, // 半值向零，不是 Round 的 1501
		{1500.4, "1970-01-01T00:00:01.500Z"},
		{1500.999, "1970-01-01T00:00:01.500Z"},
		{-1500.7, "1969-12-31T23:59:58.500Z"}, // 截断到 -1500，旧实现差 1ms
		{-1500.5, "1969-12-31T23:59:58.500Z"},
		{-1500.2, "1969-12-31T23:59:58.500Z"},
		{-1.2, "1969-12-31T23:59:59.999Z"},
		{0.9, "1970-01-01T00:00:00.000Z"}, // 向零截断回 epoch
		{0.5, "1970-01-01T00:00:00.000Z"},
		{-0.9, "1970-01-01T00:00:00.000Z"}, // 负零也落到 epoch
		{-0.5, "1970-01-01T00:00:00.000Z"},
		{1000.999, "1970-01-01T00:00:01.000Z"},
		{-1000.999, "1969-12-31T23:59:59.000Z"},
		{8.64e15, "+275760-09-13T00:00:00.000Z"}, // 上界仍走扩展年份
	}
	for _, tc := range cases {
		got, ok := jsToISOString(tc.ms)
		if !ok {
			t.Errorf("jsToISOString(%v) 越界；want %s", tc.ms, tc.want)
			continue
		}
		if got != tc.want {
			t.Errorf("jsToISOString(%v) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}

// TestInRangeOverlap 覆盖四种退化输入：两端都缺、缺一端、不可解析、正常区间。
// 后三组（只给 since、只给 until、两端都给）逐条对译自上游 helpers.test.ts。
func TestInRangeOverlap(t *testing.T) {
	since := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	both := Filter{Since: &since, Until: &until}
	onlySince := Filter{Since: &since}
	onlyUntil := Filter{Until: &until}

	cases := []struct {
		name       string
		start, end string
		f          Filter
		want       bool
	}{
		{"both missing", "", "", both, true},
		{"fully inside", "2026-09-22T00:00:00.000Z", "2026-09-23T00:00:00.000Z", both, true},
		{"cross-day, started before since", "2026-09-18T00:00:00.000Z", "2026-09-22T00:00:00.000Z", both, true},
		{"entirely before", "2026-09-10T00:00:00.000Z", "2026-09-11T00:00:00.000Z", both, false},
		{"entirely after", "2026-09-28T00:00:00.000Z", "2026-09-29T00:00:00.000Z", both, false},
		{"only start, inside", "2026-09-22T00:00:00.000Z", "", both, true},
		{"only start, before", "2026-09-10T00:00:00.000Z", "", both, false},
		{"unparseable both", "garbage", "garbage", both, true},

		// 只给 since：end 缺省时退化成对 start 的单点判断。
		{"only since, end missing and start inside", "2026-09-22T00:00:00.000Z", "", onlySince, true},
		{"only until is set, end before window", "", "2026-09-01T00:00:00.000Z", onlySince, false},
		{"only until is set, end inside window", "", "2026-09-22T00:00:00.000Z", onlySince, true},
		// 只给 until：start 缺省时退化成对 end 的单点判断。
		{"only until, start after window", "2026-09-28T00:00:00.000Z", "", onlyUntil, false},
		{"only until, start inside window", "2026-09-22T00:00:00.000Z", "", onlyUntil, true},
		{"crosses the left bound", "2026-09-18T00:00:00.000Z", "2026-09-21T00:00:00.000Z", onlySince, true},
		{"crosses the right bound", "2026-09-24T00:00:00.000Z", "2026-09-28T00:00:00.000Z", onlyUntil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := inRangeOverlap(tc.start, tc.end, tc.f); got != tc.want {
				t.Errorf("inRangeOverlap(%q, %q) = %v, want %v", tc.start, tc.end, got, tc.want)
			}
		})
	}
}

func TestSameProject(t *testing.T) {
	cases := []struct {
		name    string
		session string
		target  string
		want    bool
	}{
		{"no scoping", "/a/b", "", true},
		{"unknown cwd under scoping", "", "/a/b", false},
		{"exact", "/a/b", "/a/b", true},
		{"descendant", "/a/b/c", "/a/b", true},
		{"sibling with shared prefix", "/a/bc", "/a/b", false},
		{"ancestor", "/a", "/a/b", false},
		{"trailing separator on session", "/a/b/c/", "/a/b", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameProject(tc.session, tc.target); got != tc.want {
				t.Errorf("sameProject(%q, %q) = %v, want %v", tc.session, tc.target, got, tc.want)
			}
		})
	}
}

// TestSameProjectCaseNormalization 验证大小写不敏感文件系统上的路径形态归一：
// 同一物理目录的不同大小写形态应命中同一批会话；大小写敏感卷保持逐字节敏感。
//
// 用卷探测自证前提。契约按 GOOS 判定（darwin / windows 归一），但 macOS 上
// 存在大小写敏感的 APFS 卷，Linux 上也有大小写折叠的挂载——先问文件系统实际
// 行为（同一个临时目录的大小写变形能否 Stat 成功），与契约假设不符时跳过并
// 写明原因；否则用例会在「场景本来不成立」的机器上永远绿（testing-guidelines
// 的跳过纪律）。
//
// 跳过判定刻意用**独立于 caseInsensitiveFS() 的契约表达式**：若拿被测函数
// 自己当前提，它一旦回归成「恒 false」，在大小写不敏感卷上会走成 skip 而不是
// 红——用例恰好把要防的那个 bug 藏起来。
func TestSameProjectCaseNormalization(t *testing.T) {
	dir := t.TempDir()
	upper := filepath.Join(dir, "CaseDir")
	if err := os.Mkdir(upper, 0o755); err != nil {
		t.Fatal(err)
	}
	// 用全小写路径探测：能 Stat 成功即卷大小写不敏感。
	_, err := os.Stat(filepath.Join(dir, "casedir"))
	volumeInsensitive := err == nil

	contractInsensitive := runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	if contractInsensitive != volumeInsensitive {
		t.Skipf("GOOS=%s 契约假设不敏感=%v，但卷探测得到不敏感=%v——前提不成立，跳过",
			runtime.GOOS, contractInsensitive, volumeInsensitive)
	}

	if volumeInsensitive {
		if !sameProject(upper, filepath.Join(dir, "casedir")) {
			t.Fatalf("大小写不敏感卷上 %q 应命中 %q",
				upper, filepath.Join(dir, "casedir"))
		}
		if !sameProject(filepath.Join(upper, "sub"), filepath.Join(dir, "casedir")) {
			t.Fatal("后代目录的异形态大小写也应命中")
		}
		return
	}

	// 大小写敏感卷（linux 等）：两个真实不同的目录不能并成一个。
	if sameProject(upper, filepath.Join(dir, "casedir")) {
		t.Fatalf("大小写敏感卷上 %q 不应命中 %q",
			upper, filepath.Join(dir, "casedir"))
	}
}

func TestTurnKeySeparatorIsNUL(t *testing.T) {
	// 上游 turnKey 的分隔符是一个真实的 NUL 字节（git 历史确认）。锁住它，
	// 免得日后有人「顺手」改成空格。
	got := TurnKey(Turn{Role: RoleUser, Text: "hello"})
	want := "user\x00hello"
	if got != want {
		t.Fatalf("TurnKey = %q, want %q", got, want)
	}
}
