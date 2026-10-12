package mem

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeJSONLFixture 落一个临时 JSONL 文件，返回路径。
func writeJSONLFixture(t *testing.T, data string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// collectJSONLNumbers 收集访问到的对象里 "n" 字段，用来核对解析了哪些行。
func collectJSONLNumbers(t *testing.T, file string) []string {
	t.Helper()
	var got []string
	ReadJSONL(file, func(obj map[string]any) bool {
		got = append(got, fmt.Sprint(obj["n"]))
		return false
	})
	return got
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("解析到 %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("解析到 %v, want %v", got, want)
		}
	}
}

// TestReadJSONLNormalFile 锁住正常文件的解析结果：空行、首字节非 `{` 的行、
// 畸形 JSON 都静默跳过，末尾无换行的残行仍被解析。
func TestReadJSONLNormalFile(t *testing.T) {
	data := strings.Join([]string{
		`{"n":1}`,
		``,         // 空行
		`not json`, // 首字节非 `{`
		`{"n":2}`,  // 正常
		`{"n":}`,   // 畸形 JSON
		`{"n":3}`,  // 末尾无换行
	}, "\n")
	file := writeJSONLFixture(t, data)
	assertStrings(t, collectJSONLNumbers(t, file), []string{"1", "2", "3"})
}

// TestReadJSONLMultiChunkLine 覆盖跨多个 256KB 窗口、但远未触上界的长行：
// leftover 必须把各块拼回来，解析结果与整行读入一致。
func TestReadJSONLMultiChunkLine(t *testing.T) {
	body := strings.Repeat("a", 3*jsonlChunkSize)
	data := `{"n":1}` + "\n" +
		`{"n":"` + body + `"}` + "\n" +
		`{"n":2}` + "\n"
	file := writeJSONLFixture(t, data)

	var lengths []int
	ReadJSONL(file, func(obj map[string]any) bool {
		if s, ok := obj["n"].(string); ok {
			lengths = append(lengths, len(s))
		}
		return false
	})
	if len(lengths) != 1 || lengths[0] != len(body) {
		t.Fatalf("长行字符串长度 = %v, want [%d]", lengths, len(body))
	}
}

// TestReadJSONLOverlongLineResyncs 覆盖超过上界的超长行：该行被静默丢弃
// （不返回错误），跳到下一个换行重新同步，其后的正常行照常解析。
func TestReadJSONLOverlongLineResyncs(t *testing.T) {
	overlong := strings.Repeat("x", jsonlMaxLeftover+jsonlChunkSize+1)
	data := `{"n":"` + overlong + `"}` + "\n" +
		`{"n":1}` + "\n" +
		`{"n":2}` + "\n"
	file := writeJSONLFixture(t, data)
	assertStrings(t, collectJSONLNumbers(t, file), []string{"1", "2"})
}

// TestReadJSONLOverlongLineWithoutTrailingNewline 覆盖超长行一直读到 EOF：
// 残行同样被丢弃，不 panic 也不返回错误。
func TestReadJSONLOverlongLineWithoutTrailingNewline(t *testing.T) {
	overlong := strings.Repeat("x", jsonlMaxLeftover+jsonlChunkSize+1)
	file := writeJSONLFixture(t, `{"n":"`+overlong+`"}`)
	if got := collectJSONLNumbers(t, file); len(got) != 0 {
		t.Fatalf("超长残行应被丢弃，得到 %v", got)
	}
}

// TestReadJSONLEarlyStop 锁住「访问器返 true 即收手」：文件里还有后续行，
// 但第一条被访问后就不再解析。
func TestReadJSONLEarlyStop(t *testing.T) {
	file := writeJSONLFixture(t, `{"n":1}`+"\n"+`{"n":2}`+"\n"+`{"n":3}`+"\n")
	count := 0
	ReadJSONL(file, func(obj map[string]any) bool {
		count++
		return true
	})
	if count != 1 {
		t.Fatalf("访问次数 = %d, want 1", count)
	}
}

// TestReadJSONLEarlyStopAfterResync 证明重新同步的状态不吞掉提前收手机会：
// 先丢弃一条超长行，第一条正常行返回 true 后即停，后续行不再访问。
func TestReadJSONLEarlyStopAfterResync(t *testing.T) {
	overlong := strings.Repeat("x", jsonlMaxLeftover+jsonlChunkSize+1)
	data := `{"n":"` + overlong + `"}` + "\n" +
		`{"n":1}` + "\n" +
		`{"n":2}` + "\n"
	file := writeJSONLFixture(t, data)
	count := 0
	ReadJSONL(file, func(obj map[string]any) bool {
		count++
		return true
	})
	if count != 1 {
		t.Fatalf("访问次数 = %d, want 1", count)
	}
}

// TestReadJSONLFindStopsAtMaxLines 核对 FindInJSONL 的既有语义没被上界改动碰到。
func TestReadJSONLFindStopsAtMaxLines(t *testing.T) {
	file := writeJSONLFixture(t, `{"n":1}`+"\n"+`{"n":2}`+"\n"+`{"n":3}`+"\n")
	hit, ok := FindInJSONL(file, func(obj map[string]any) bool { return false }, 2)
	if ok || hit != nil {
		t.Fatalf("无命中时 = %v,%v; want nil,false", hit, ok)
	}
	hit, ok = FindInJSONL(file, func(obj map[string]any) bool {
		return fmt.Sprint(obj["n"]) == "2"
	}, 5)
	if !ok || fmt.Sprint(hit["n"]) != "2" {
		t.Fatalf("命中 = %v,%v; want n=2", hit, ok)
	}
}

// TestReadJSONLFirstKeepsByteOrder 核对 ReadJSONLFirst 取到的是文件里的第一条。
func TestReadJSONLFirstKeepsByteOrder(t *testing.T) {
	file := writeJSONLFixture(t, `{"n":1}`+"\n"+`{"n":2}`+"\n")
	obj, ok := ReadJSONLFirst(file)
	if !ok {
		t.Fatal("ReadJSONLFirst 未取到对象")
	}
	raw, _ := json.Marshal(obj)
	if string(raw) != `{"n":1}` {
		t.Fatalf("= %s, want {\"n\":1}", raw)
	}
}

// TestReadJSONLCrossChunkMultibyte 钉住跨块多字节字符的解码行为。
//
// jsonl.go 的分块读取对每块**单独**做一次有损解码再与 leftover 拼接——若某个
// 多字节字符正好被切在 256KB 块边界上，会产出**两个** U+FFFD（每块各一个），
// 而不是整体解码时的零个。这不是实现细节而是与上游对齐的语义（见 jsonl.go 的
// ReadJSONL 注释与 mem/utf8lossy.go 的包头注释）。此前该行为只写在注释里、
// 没有任何用例钉住；补上它，使「改成按原始字节拼接」成为一个必须显式改断言的
// 决策，而不是静默的行为漂移。
func TestReadJSONLCrossChunkMultibyte(t *testing.T) {
	prefix := `{"n":"`
	// 让 3 字节字符 `中`（E4 B8 AD）的前两字节正好落在第一块末尾。
	pad := strings.Repeat("a", jsonlChunkSize-len(prefix)-2)
	data := prefix + pad + "中" + `"}` + "\n" + `{"n":2}` + "\n"
	file := writeJSONLFixture(t, data)

	var got string
	var following []string
	ReadJSONL(file, func(obj map[string]any) bool {
		if s, ok := obj["n"].(string); ok {
			got = s
		} else {
			following = append(following, fmt.Sprint(obj["n"]))
		}
		return false
	})
	if n := strings.Count(got, "\uFFFD"); n != 2 {
		t.Fatalf("跨块多字节字符应产出 2 个 U+FFFD（逐块解码），得到 %d：%q", n, got)
	}
	// 边界后的下一行必须照常解析——拼接不能吞掉后续内容。
	assertStrings(t, following, []string{"2"})
}
