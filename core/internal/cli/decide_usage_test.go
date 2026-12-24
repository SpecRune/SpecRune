package cli

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/decisions"
)

var (
	decideResponseUsage = regexp.MustCompile(`"usage":\{[^}]*\}`)
	decideAuditIDJSON   = regexp.MustCompile(`"audit_id":\s*"[^"]*"`)
)

// TestDecideAuditUsageWhitelistKeepsOtherFields：AC3 的端到端面，五个入口各跑两遍——
// 网关在 usage 里夹带字符串时审计记录省略 usage，outcome、stdout 与其余审计字段
// 同正常 usage 的那一遍逐字段相同。
func TestDecideAuditUsageWhitelistKeepsOtherFields(t *testing.T) {
	const (
		benignUsage  = `{"input_tokens":8}`
		hostileUsage = `{"input_tokens":8,"detail":"gateway-controlled-text"}`
	)
	probs := map[string]float64{"answer": 0.9, "continue_task": 0.05, "new_task_or_brainstorm": 0.05}
	bodies := map[string][]byte{
		"request-route":            decideTestResponse("jev-1.16.0", decisions.RequestRouteLabelAnswer, probs, 0.9),
		"review-risk":              followupReviewRiskBody(t, decisions.ReviewRiskLabelLow, decisions.ReviewFocusLabelTests, 0.9, 0.9, 0.9),
		"review-finding":           dgReviewFindingBody(t, "jev-1.16.0", decisions.ReviewFindingLabelMinor, decisions.ReviewFindingLabelMechanicalFix, 0.9, 0.9, 0.1),
		"spec-conflict":            followupSpecConflictBody(t, decisions.SpecConflictLabelContradiction, 0.9, 0.9),
		"acceptance-verifiability": dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", decisions.AcceptanceVerifiabilityLabelNeedsMetric, 0.9, 0.2),
	}
	for _, entry := range decideEntries {
		t.Run(entry.name, func(t *testing.T) {
			body := bodies[entry.name]
			if len(body) == 0 || !strings.Contains(string(body), benignUsage) {
				t.Fatalf("fixture for %s lacks %s: %s", entry.name, benignUsage, body)
			}
			run := func(usage string) (string, []byte, decisions.DecisionRecord) {
				app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "excerpt")
				writeDecideSpecFiles(t, root)
				srv, _ := decideTestServer(t, 200, decideResponseUsage.ReplaceAll(body, []byte(`"usage":`+usage)))
				decideUseServer(app, srv)
				argv := append([]string{"decide", entry.name}, entry.args...)
				if code := app.Run(append(argv, "--json")); code != 0 {
					t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
				}
				out := decodeDecideJSON(t, stdout)
				if out.Outcome != decisions.OutcomeAccepted || !out.Audited || out.AuditID == "" {
					t.Fatalf("want an audited accepted decision, got %+v", out)
				}
				raw, rec := followupReadAudit(t, root, out.AuditID)
				return normalizeDecideLatency(decideAuditIDJSON.ReplaceAllString(stdout.String(), ""), "json"), raw, rec
			}
			benignOut, _, benign := run(benignUsage)
			hostileOut, hostileRaw, hostile := run(hostileUsage)

			if compactJSON(t, benign.Usage) != benignUsage {
				t.Fatalf("benign usage should be kept as-is: %q", benign.Usage)
			}
			if hostile.Usage != nil {
				t.Fatalf("usage with a string member must be dropped: %q", hostile.Usage)
			}
			if strings.Contains(string(hostileRaw), "gateway-controlled-text") || strings.Contains(string(hostileRaw), `"usage"`) {
				t.Fatalf("audit leaked response content:\n%s", hostileRaw)
			}
			if benignOut != hostileOut {
				t.Fatalf("stdout changed besides audit id and latency:\n%s\n%s", benignOut, hostileOut)
			}
			benign.ID, benign.At, benign.LatencyMS, benign.Usage = hostile.ID, hostile.At, hostile.LatencyMS, hostile.Usage
			if !reflect.DeepEqual(benign, hostile) {
				t.Fatalf("audit fields changed besides usage:\n%+v\n%+v", benign, hostile)
			}
		})
	}
}

// compactJSON 把审计文件里缩进过的 usage 压回单行再比较。
func compactJSON(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
