package decisions

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// requestRouteBody 把 usageText 原样嵌进一份 accepted 的 request-route 响应，保留网关
// 可能发出的空白、重复键等形态；usageText 为空时响应里没有 usage。
func requestRouteBody(usageText string) []byte {
	const head = `{"model":"jev-1.16.0","answers":{"request_route":{"type":"choice","choice":"answer","confidence":0.9,` +
		`"probabilities":{"answer":0.9,"continue_task":0.05,"new_task_or_brainstorm":0.05}}}`
	if usageText == "" {
		return []byte(head + `}`)
	}
	return []byte(head + `,"usage":` + usageText + `}`)
}

func reviewRiskBody(usageText string) []byte {
	answers := map[string]any{
		ReviewRiskQuestionID:  followupChoiceAnswer("choice", ReviewRiskLabelLow, 0.9, reviewRiskProbs(ReviewRiskLabelLow, 0.9)),
		ReviewFocusQuestionID: followupChoiceAnswer("choice", ReviewFocusLabelTests, 0.9, reviewFocusProbs(ReviewFocusLabelTests, 0.9)),
	}
	raw, err := json.Marshal(map[string]any{"model": "jev-1.16.0", "answers": answers})
	if err != nil {
		panic(err)
	}
	body := strings.TrimSuffix(string(raw), "}")
	if usageText != "" {
		body += `,"usage":` + usageText
	}
	return []byte(body + "}")
}

func numberedObject(keys int) string {
	parts := make([]string, keys)
	for i := range parts {
		parts[i] = `"k` + string(rune('a'+i/26)) + string(rune('a'+i%26)) + `":1`
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// byteCapObject 生成恰好 size 字节的单键 usage 对象。
func byteCapObject(size int) string {
	return `{"` + strings.Repeat("k", size-6) + `":1}`
}

// assertSameEvaluation 断言除 usage 外的判断结果逐字段相同。
func assertSameEvaluation(t *testing.T, got, want Evaluation) {
	t.Helper()
	got.Usage = want.Usage
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("evaluation changed besides usage:\ngot  %+v\nwant %+v", got, want)
	}
}

// TestSanitizeUsageWhitelist：AC3 的每一类各一例。丢弃 usage 不改 outcome、reason、
// 概率与模型；保留的 usage 是重编码后的平铺数字对象，且不超过上限。
func TestSanitizeUsageWhitelist(t *testing.T) {
	baseline := EvaluateResponse(requestRouteBody(""), "jev-1.16.0", 0.80, false)
	if baseline.Outcome != OutcomeAccepted || baseline.Usage != nil {
		t.Fatalf("baseline should be accepted without usage: %+v", baseline)
	}
	cases := []struct {
		name  string
		usage string
		keep  string // 期望入审计的文本；空表示丢弃
	}{
		{"kept plain counters", `{"input_tokens":12,"output_tokens":3}`, `{"input_tokens":12,"output_tokens":3}`},
		{"kept empty object", `{}`, `{}`},
		{"kept and re-encoded", ` { "input_tokens" : 12 , "cached" : 0.5 } `, `{"input_tokens":12,"cached":0.5}`},
		{"kept sixteen keys", numberedObject(maxUsageKeys), numberedObject(maxUsageKeys)},
		{"kept at byte cap", byteCapObject(maxUsageBytes), byteCapObject(maxUsageBytes)},
		{"string value", `{"input_tokens":"12"}`, ""},
		{"negative", `{"input_tokens":-1}`, ""},
		{"nested object", `{"input_tokens":{"total":1}}`, ""},
		{"nested array", `{"input_tokens":[1]}`, ""},
		{"boolean", `{"cached":true}`, ""},
		{"null", `{"cached":null}`, ""},
		{"too many keys", numberedObject(maxUsageKeys + 1), ""},
		{"too many bytes", byteCapObject(maxUsageBytes + 1), ""},
		{"non-object array", `[1,2]`, ""},
		{"non-object number", `12`, ""},
		{"non-object string", `"12"`, ""},
		{"duplicate keys", `{"a":1,"a":2}`, ""},
		{"shadowed string", `{"a":"gateway-controlled-text","a":2}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := EvaluateResponse(requestRouteBody(tc.usage), "jev-1.16.0", 0.80, false)
			assertSameEvaluation(t, ev, baseline)
			if string(ev.Usage) != tc.keep {
				t.Fatalf("usage = %q, want %q", ev.Usage, tc.keep)
			}
			if len(ev.Usage) > maxUsageBytes {
				t.Fatalf("kept usage exceeds the byte cap: %d", len(ev.Usage))
			}
			if len(ev.Usage) > 0 {
				var flat map[string]float64
				if err := json.Unmarshal(ev.Usage, &flat); err != nil || len(flat) > maxUsageKeys {
					t.Fatalf("kept usage is not a flat numeric object: %v %q", err, ev.Usage)
				}
				if strings.Contains(string(ev.Usage), "gateway-controlled-text") {
					t.Fatalf("dropped content reached the audit: %q", ev.Usage)
				}
			}
		})
	}
}

// TestSanitizeUsageRejectsMalformedFragments：残缺、带尾巴或空白的片段整体丢弃，不猜。
func TestSanitizeUsageRejectsMalformedFragments(t *testing.T) {
	for _, raw := range []string{`{"a":1`, `{"a":1} {"b":"gateway-controlled-text"}`, ``, ` `, `{`, `{"a":1}}`, `{"a":1,}`, `{"a"}`} {
		if got := sanitizeUsage(json.RawMessage(raw)); got != nil {
			t.Errorf("sanitizeUsage(%q) = %q, want nil", raw, got)
		}
	}
}

// TestSanitizeUsageCoversMultiAnswerPath：多题入口走同一条解码路径，结论与建议不受影响。
func TestSanitizeUsageCoversMultiAnswerPath(t *testing.T) {
	baseline := EvaluateReviewRiskResponse(reviewRiskBody(""), "jev-1.16.0", 0.80)
	if baseline.Outcome != OutcomeAccepted || baseline.Suggestions == nil {
		t.Fatalf("baseline should be accepted with suggestions: %+v", baseline)
	}
	cases := map[string]struct{ usage, keep string }{
		"kept":    {`{"input_tokens":7,"output_tokens":2}`, `{"input_tokens":7,"output_tokens":2}`},
		"dropped": {`{"input_tokens":7,"detail":"gateway-controlled-text"}`, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateReviewRiskResponse(reviewRiskBody(tc.usage), "jev-1.16.0", 0.80)
			assertSameEvaluation(t, ev, baseline)
			if ev.Outcome != OutcomeAccepted || len(ev.Answers) != 2 {
				t.Fatalf("multi-answer result changed: %+v", ev)
			}
			if string(ev.Usage) != tc.keep {
				t.Fatalf("usage = %q, want %q", ev.Usage, tc.keep)
			}
		})
	}
}

// TestDecisionRecordOmitsDroppedUsage：丢弃后审计 JSON 里没有 usage 键，其余字段照常落盘。
func TestDecisionRecordOmitsDroppedUsage(t *testing.T) {
	rec := DecisionRecord{SchemaVersion: 1, ID: "id", Pack: RequestRoutePack, Outcome: OutcomeAccepted, Reason: ReasonThresholdMet, LatencyMS: 1}
	ev := EvaluateResponse(requestRouteBody(`{"input_tokens":{"prompt":"gateway-controlled-text"}}`), "jev-1.16.0", 0.80, false)
	rec.Usage = ev.Usage
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "usage") || strings.Contains(string(raw), "gateway-controlled-text") {
		t.Fatalf("audit should omit the dropped usage: %s", raw)
	}
	rec.Usage = EvaluateResponse(requestRouteBody(`{"input_tokens":12}`), "jev-1.16.0", 0.80, false).Usage
	raw, err = json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"usage":{"input_tokens":12}`) {
		t.Fatalf("kept usage should reach the audit as-is: %s", raw)
	}
}
