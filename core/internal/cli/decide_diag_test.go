package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/decisions"
	"specrune/internal/specrune"
)

// decideEntries 是五个入口各自的合法输入；spec-conflict 的两侧都走文件（stdin 只能给一侧）。
var decideEntries = []struct {
	name string
	args []string
}{
	{"request-route", []string{"--text-file", "-"}},
	{"review-risk", []string{"--text-file", "-"}},
	{"review-finding", []string{"--text-file", "-"}},
	{"spec-conflict", []string{"--left-file", "left.txt", "--right-file", "right.txt"}},
	{"acceptance-verifiability", []string{"--text-file", "-"}},
}

const decideLatencyToken = "<latency>"

var (
	decideLatencyJSON = regexp.MustCompile(`"latency_ms":\s*\d+`)
	decideLatencyText = regexp.MustCompile(`(?m)^latency_ms: \d+`)
)

// decideFallbackGolden 是配置非法时 stdout 的既定形状：与补诊断之前逐字节相同
// （只有 latency_ms 逐次不同）。模型与阈值是默认值，pack 是入口自己的。
func decideFallbackGolden(entry, mode string) string {
	pack := entry + "@1"
	review := entry == "review-risk" || entry == "review-finding"
	switch {
	case mode == "json" && review:
		return fmt.Sprintf(`{
  "schema_version": 1,
  "outcome": "fallback",
  "reason": "invalid_config",
  "suggestions": null,
  "answers": null,
  "threshold": 0.8,
  "model": "jev-1.16.0",
  "pack": %q,
  "latency_ms": `+decideLatencyToken+`,
  "audit_id": "",
  "audited": false
}
`, pack)
	case mode == "json":
		return fmt.Sprintf(`{
  "schema_version": 1,
  "outcome": "fallback",
  "reason": "invalid_config",
  "suggestion": null,
  "probabilities": null,
  "confidence": null,
  "threshold": 0.8,
  "model": "jev-1.16.0",
  "pack": %q,
  "latency_ms": `+decideLatencyToken+`,
  "audit_id": "",
  "audited": false
}
`, pack)
	case review:
		return fmt.Sprintf(`schema_version: 1
outcome: fallback
reason: invalid_config
suggestions: null
answers: null
threshold: 0.8
model: jev-1.16.0
pack: %s
latency_ms: `+decideLatencyToken+"\naudit_id: \n"+`audited: false
`, pack)
	default:
		return fmt.Sprintf(`schema_version: 1
outcome: fallback
reason: invalid_config
suggestion: null
probabilities: null
confidence: null
threshold: 0.8
model: jev-1.16.0
pack: %s
latency_ms: `+decideLatencyToken+"\naudit_id: \n"+`audited: false
`, pack)
	}
}

// TestDecideFallbackGoldenMatchesDefaults：golden 里写死的模型、阈值与 pack 就是配置默认值。
func TestDecideFallbackGoldenMatchesDefaults(t *testing.T) {
	threshold := formatDecideNumber(specrune.DefaultDecisionsRequestRouteThreshold)
	for _, entry := range decideEntries {
		for _, mode := range []string{"json", "text"} {
			golden := decideFallbackGolden(entry.name, mode)
			wantThreshold := "threshold: " + threshold + "\n"
			if mode == "json" {
				wantThreshold = `"threshold": ` + threshold + ","
			}
			for _, want := range []string{specrune.DefaultDecisionsModel, entry.name + "@1", wantThreshold} {
				if !strings.Contains(golden, want) {
					t.Fatalf("golden for %s/%s lost %q:\n%s", entry.name, mode, want, golden)
				}
			}
		}
	}
}

func normalizeDecideLatency(out, mode string) string {
	if mode == "json" {
		return decideLatencyJSON.ReplaceAllString(out, `"latency_ms": `+decideLatencyToken)
	}
	return decideLatencyText.ReplaceAllString(out, "latency_ms: "+decideLatencyToken)
}

// TestDecideInvalidConfigDiagnosesOnStderrOnly：五种配置错误 × 五个入口 × JSON/文本。
// 退出 0、stdout 与补诊断之前同形、stderr 恰好一行且点名键路径（YAML 语法错点行号），
// 任何配置值都不出现在输出里；不联网、不落审计。
func TestDecideInvalidConfigDiagnosesOnStderrOnly(t *testing.T) {
	const (
		typeSecret    = "not-a-bool-SECRET"
		syntaxSecret  = "sk-live-syntax-SECRET"
		unknownSecret = "sk-live-unknown-SECRET"
	)
	cases := []struct {
		name  string
		cfg   string
		want  string
		leaks []string
	}{
		{"wrong field type", "decisions:\n  enabled: true\n  api_key_required: \"" + typeSecret + "\"\n",
			"decisions.api_key_required", []string{typeSecret}},
		{"out of range value", "decisions:\n  enabled: true\n  timeout_ms: 5\n",
			"decisions.timeout_ms", nil},
		{"yaml syntax error", "decisions:\n  enabled: true\n  api_key: !!str " + syntaxSecret + "\n",
			"第 3 行", []string{syntaxSecret}},
		{"unknown top-level key", "decisions:\n  enabled: true\n  api_keys: " + unknownSecret + "\n",
			"decisions.api_keys", []string{unknownSecret}},
		{"unknown threshold key", "decisions:\n  enabled: true\n  thresholds:\n    review_risks: 0.5\n",
			"decisions.thresholds.review_risks", []string{"0.5"}},
	}
	for _, tc := range cases {
		for _, entry := range decideEntries {
			for _, mode := range []string{"json", "text"} {
				t.Run(tc.name+"/"+entry.name+"/"+mode, func(t *testing.T) {
					app, stdout, stderr, root := newDecideTestApp(t, tc.cfg, "excerpt")
					writeDecideSpecFiles(t, root)
					srv, calls := decideTestServer(t, 200, nil)
					decideUseServer(app, srv)

					argv := append([]string{"decide", entry.name}, entry.args...)
					if mode == "json" {
						argv = append(argv, "--json")
					}
					code := app.Run(argv)
					if code != 0 {
						t.Fatalf("exit=%d want 0, stderr=%s", code, stderr.String())
					}
					if got := normalizeDecideLatency(stdout.String(), mode); got != decideFallbackGolden(entry.name, mode) {
						t.Fatalf("stdout changed shape:\n%s\nwant:\n%s", got, decideFallbackGolden(entry.name, mode))
					}
					diag := stripANSI(stderr.String())
					if n := strings.Count(diag, "\n"); n != 1 {
						t.Fatalf("stderr must be exactly one line, got %d:\n%q", n, diag)
					}
					if !strings.HasPrefix(diag, "! ") || !strings.Contains(diag, tc.want) || !strings.Contains(diag, "invalid_config") {
						t.Fatalf("diagnostic should start with \"! \" and name %q:\n%q", tc.want, diag)
					}
					for _, leak := range append([]string{typeSecret, syntaxSecret, unknownSecret}, tc.leaks...) {
						if strings.Contains(diag, leak) || strings.Contains(stdout.String(), leak) {
							t.Fatalf("config value %q leaked to output:\n%q", leak, diag)
						}
					}
					if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
						t.Fatalf("invalid config touched network/audit: calls=%d audits=%v", calls.Load(), decideAuditFiles(t, root))
					}
				})
			}
		}
	}
}

// TestDecideValidOrDisabledConfigIsSilent：配置合法或未启用时 stderr 没有任何东西。
func TestDecideValidOrDisabledConfigIsSilent(t *testing.T) {
	configs := []struct {
		name string
		cfg  string
	}{
		{"absent", ""},
		{"disabled with garbage", "decisions:\n  enabled: false\n  timeout_ms: five\n  api_keys: whatever\n  thresholds:\n    review_risks: bad\n"},
		{"enabled", decideEnabledWithKeyConfig},
	}
	body := decideTestResponse("jev-1.16.0", decisions.RequestRouteLabelAnswer,
		map[string]float64{"answer": 0.95, "continue_task": 0.03, "new_task_or_brainstorm": 0.02}, 0.9)
	for _, cfg := range configs {
		for _, entry := range decideEntries {
			t.Run(cfg.name+"/"+entry.name, func(t *testing.T) {
				app, _, stderr, root := newDecideTestApp(t, cfg.cfg, "excerpt")
				writeDecideSpecFiles(t, root)
				srv, _ := decideTestServer(t, 200, body)
				decideUseServer(app, srv)

				argv := append([]string{"decide", entry.name}, entry.args...)
				if code := app.Run(append(argv, "--json")); code != 0 {
					t.Fatalf("exit=%d want 0, stderr=%s", code, stderr.String())
				}
				if stderr.Len() != 0 {
					t.Fatalf("valid or disabled config must stay silent, stderr=%q", stderr.String())
				}
			})
		}
	}
}

func writeDecideSpecFiles(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"left.txt", "right.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("excerpt"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDecideInvalidConfigTextIsMachineReadonly：文本模式下诊断同样只走 stderr，
// stdout 仍是不含「!」反馈行的纯字段行。
func TestDecideInvalidConfigTextIsMachineReadonly(t *testing.T) {
	app, stdout, stderr, _ := newDecideTestApp(t, "decisions:\n  enabled: true\n  timeout_ms: 5\n", "excerpt")
	writeDecideSpecFiles(t, app.Cwd)
	srv, _ := decideTestServer(t, 200, nil)
	decideUseServer(app, srv)
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	for line := range strings.SplitSeq(strings.TrimSpace(stdout.String()), "\n") {
		if !strings.Contains(line, ": ") {
			t.Fatalf("stdout line is not a field line: %q", line)
		}
	}
	if stripANSI(stderr.String()) != "! 语义判断配置无效，本次按 fallback/invalid_config 处理：decisions.timeout_ms 无效：必须是 100–30000 的整数\n" {
		t.Fatalf("unexpected diagnostic: %q", stderr.String())
	}
}
