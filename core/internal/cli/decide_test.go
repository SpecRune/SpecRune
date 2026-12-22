package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"specrune/internal/jev"
	"specrune/internal/specrune"
)

const decideEnabledConfig = "decisions:\n  jev:\n    enabled: true\n"

func newDecideTestApp(t *testing.T, config, stdin string) (*App, *bytes.Buffer, *bytes.Buffer, string) {
	t.Helper()
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if config != "" {
		userDir := filepath.Join(home, ".specrune")
		if err := os.MkdirAll(userDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(userDir, "config.yaml"), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{
		Version: "test",
		Stdout:  stdout,
		Stderr:  stderr,
		Stdin:   strings.NewReader(stdin),
		Cwd:     root,
		decideDeps: &decideTestDeps{
			getenv: func(string) string { return "" },
			now:    func() time.Time { return time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) },
		},
	}
	return app, stdout, stderr, root
}

func decideTestResponse(model, choice string, probabilities map[string]float64, confidence float64) []byte {
	body, err := json.Marshal(map[string]any{
		"model": model,
		"answers": map[string]any{
			"request_route": map[string]any{
				"type":          "choice",
				"choice":        choice,
				"confidence":    confidence,
				"probabilities": probabilities,
			},
		},
		"usage": map[string]any{"input_tokens": 8},
	})
	if err != nil {
		panic(err)
	}
	return body
}

func decideTestServer(t *testing.T, status int, body []byte) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func decideUseServer(app *App, srv *httptest.Server) {
	app.decideDeps.client = &jev.Client{HTTPClient: srv.Client(), Endpoint: srv.URL + "/v1/systemone"}
}

func decodeDecideJSON(t *testing.T, out *bytes.Buffer) decideOutput {
	t.Helper()
	var got decideOutput
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v\n%s", err, out.String())
	}
	return got
}

func decideAuditFiles(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".specrune", ".state", "decisions"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestDecideDisabledByDefaultHasNoSideEffects(t *testing.T) {
	app, stdout, _, root := newDecideTestApp(t, "", "hello")
	var envCalls atomic.Int32
	app.decideDeps.getenv = func(string) string { envCalls.Add(1); return "should-not-be-read" }
	srv, calls := decideTestServer(t, 200, nil)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d want 0, stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonDisabled {
		t.Fatalf("got outcome/reason = %q/%q, want fallback/disabled", got.Outcome, got.Reason)
	}
	if got.Suggestion != nil || got.Probabilities != nil || got.Confidence != nil || got.Audited || got.AuditID != "" {
		t.Fatalf("disabled output should have no answer/audit fields: %+v", got)
	}
	if got.Model != "jev-1.16.0" || got.Threshold != 0.80 || got.Pack != jev.RequestRoutePack || got.SchemaVersion != 1 {
		t.Fatalf("disabled output defaults wrong: %+v", got)
	}
	if envCalls.Load() != 0 || calls.Load() != 0 {
		t.Fatalf("disabled path read env %d times / made %d requests, want 0/0", envCalls.Load(), calls.Load())
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", ".state")); !os.IsNotExist(err) {
		t.Fatalf("disabled path created .state: err=%v", err)
	}
}

func TestDecideIgnoresProjectJevSettings(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"request-route", []string{"decide", "request-route", "--text-file", "-", "--json"}},
		{"review-risk", []string{"decide", "review-risk", "--text-file", "-", "--json"}},
		{"review-finding", []string{"decide", "review-finding", "--text-file", "-", "--json"}},
		{"spec-conflict", []string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}},
		{"acceptance-verifiability", []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app, stdout, _, root := newDecideTestApp(t, "", "excerpt")
			srv, calls := decideTestServer(t, 200, nil)
			decideUseServer(app, srv)
			projectCfg := "decisions:\n  jev:\n    enabled: true\n    model: typesafe/jev-latest\n    base_url: " + srv.URL + "/v1\n    api_key_required: false\n    timeout_ms: 500\n"
			if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"), []byte(projectCfg), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"left.txt", "right.txt"} {
				if err := os.WriteFile(filepath.Join(root, name), []byte("excerpt"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var envCalls atomic.Int32
			app.decideDeps.getenv = func(string) string { envCalls.Add(1); return "must-not-be-read" }

			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			var got decideOutput
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonDisabled {
				t.Fatalf("got %q/%q, want fallback/disabled", got.Outcome, got.Reason)
			}
			if got.Model != specrune.DefaultJevModel || got.Threshold != specrune.DefaultJevRequestRouteThreshold {
				t.Fatalf("project settings leaked into output: %+v", got)
			}
			if envCalls.Load() != 0 || calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
				t.Fatalf("project settings caused env/network/audit: env=%d calls=%d audits=%d", envCalls.Load(), calls.Load(), len(decideAuditFiles(t, root)))
			}
		})
	}
}

func TestDecideUsesGlobalJevSettingsOverProjectConfig(t *testing.T) {
	body := decideTestResponse("jev-1.14.0", jev.RequestRouteLabelAnswer,
		map[string]float64{"answer": 0.60, "continue_task": 0.25, "new_task_or_brainstorm": 0.15}, 0.8)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/gateway/v1/systemone" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request path=%q auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	globalCfg := "decisions:\n  jev:\n    enabled: true\n    model: typesafe/jev-latest\n    base_url: " + srv.URL + "/gateway/v1\n    api_key_required: false\n    thresholds:\n      request_route: 0.55\n"
	app, stdout, _, root := newDecideTestApp(t, globalCfg, "hello")
	projectCfg := "decisions:\n  jev:\n    enabled: false\n    model: jev-latest\n    thresholds:\n      request_route: 0.99\n"
	if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"), []byte(projectCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	app.decideDeps.getenv = func(string) string { return "" }

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeAccepted || got.Reason != jev.ReasonThresholdMet {
		t.Fatalf("got %q/%q, want accepted/threshold_met", got.Outcome, got.Reason)
	}
	if got.Model != "typesafe/jev-latest" || got.Threshold != 0.55 || !got.Audited {
		t.Fatalf("global settings not used: %+v", got)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, want 1", calls.Load())
	}
}

func TestDecideEnabledFalseIgnoresOtherInvalidFields(t *testing.T) {
	cfg := "decisions:\n  jev:\n    enabled: false\n    model: jev-latest\n    timeout_ms: 1\n"
	app, stdout, _, _ := newDecideTestApp(t, cfg, "hello")
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonDisabled {
		t.Fatalf("got %q/%q, want fallback/disabled", got.Outcome, got.Reason)
	}
}

func TestDecideInvalidConfigDoesNotReadCredentialOrNetwork(t *testing.T) {
	cfg := "decisions:\n  jev:\n    enabled: true\n    model: jev-latest\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, "hello")
	var envCalls atomic.Int32
	app.decideDeps.getenv = func(string) string { envCalls.Add(1); return "key" }
	srv, calls := decideTestServer(t, 200, nil)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonInvalidConfig {
		t.Fatalf("got %q/%q, want fallback/invalid_config", got.Outcome, got.Reason)
	}
	if envCalls.Load() != 0 || calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
		t.Fatalf("invalid config touched credential/network/audit")
	}
}

func TestDecideMissingCredentials(t *testing.T) {
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "hello")
	var envCalls atomic.Int32
	app.decideDeps.getenv = func(name string) string {
		envCalls.Add(1)
		if name != "TYPESAFE_API_KEY" {
			t.Errorf("unexpected env %q", name)
		}
		return "  "
	}
	srv, calls := decideTestServer(t, 200, nil)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonMissingCredentials {
		t.Fatalf("got %q/%q, want fallback/missing_credentials", got.Outcome, got.Reason)
	}
	if envCalls.Load() != 1 || calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
		t.Fatalf("missing credentials: env=%d calls=%d audits=%d", envCalls.Load(), calls.Load(), len(decideAuditFiles(t, root)))
	}
}

func TestDecideInvalidInputDoesNotNetwork(t *testing.T) {
	cases := map[string][]byte{
		"empty":        {},
		"whitespace":   []byte(" \t\r\n"),
		"invalid utf8": []byte{0xff, 0xfe, 0xfd},
		"over limit":   bytes.Repeat([]byte("a"), decideMaxInputBytes+1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "")
			app.Stdin = bytes.NewReader(raw)
			app.decideDeps.getenv = func(string) string { return "key" }
			srv, calls := decideTestServer(t, 200, nil)
			decideUseServer(app, srv)

			if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d", code)
			}
			got := decodeDecideJSON(t, stdout)
			if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonInvalidInput {
				t.Fatalf("got %q/%q, want fallback/invalid_input", got.Outcome, got.Reason)
			}
			if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
				t.Fatalf("invalid input made request or audit")
			}
		})
	}
}

func TestDecideAcceptedWithAudit(t *testing.T) {
	input := "请继续当前任务"
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, input)
	app.decideDeps.getenv = func(string) string { return "test-api-key" }
	app.decideDeps.now = func() time.Time { return time.Date(2026, 12, 21, 1, 2, 3, 4, time.UTC) }

	var requests atomic.Int32
	var gotMethod, gotPath, gotAuth, gotContentType string
	var gotBody map[string]any
	body := decideTestResponse("jev-1.16.0", jev.RequestRouteLabelContinueTask,
		map[string]float64{"answer": 0.05, "continue_task": 0.90, "new_task_or_brainstorm": 0.05}, 0.10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		gotMethod, gotPath = r.Method, r.URL.Path
		gotAuth, gotContentType = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	decideUseServer(app, srv)

	app.decideDeps.writeRecord = func(repoRoot string, rec jev.DecisionRecord) error {
		if stdout.Len() != 0 {
			t.Error("stdout was written before the audit record")
		}
		return jev.WriteDecisionRecord(repoRoot, rec)
	}

	code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--has-active-task", "--json"})
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeAccepted || got.Reason != jev.ReasonThresholdMet {
		t.Fatalf("got %q/%q want accepted/threshold_met", got.Outcome, got.Reason)
	}
	if got.Suggestion == nil || *got.Suggestion != jev.RequestRouteLabelContinueTask {
		t.Fatalf("suggestion = %v", got.Suggestion)
	}
	if got.Confidence == nil || *got.Confidence != 0.10 || got.Probabilities["continue_task"] != 0.90 {
		t.Fatalf("confidence/probabilities wrong: %+v", got)
	}
	if !got.Audited || got.AuditID == "" || len(decideAuditFiles(t, root)) != 1 {
		t.Fatalf("accepted must be audited: audited=%v id=%q files=%v", got.Audited, got.AuditID, decideAuditFiles(t, root))
	}
	if requests.Load() != 1 || gotMethod != http.MethodPost || gotPath != "/v1/systemone" {
		t.Fatalf("request method/path/count = %s %s %d", gotMethod, gotPath, requests.Load())
	}
	if gotAuth != "Bearer test-api-key" || gotContentType != "application/json" {
		t.Fatalf("auth/content-type = %q / %q", gotAuth, gotContentType)
	}
	if len(gotBody) != 3 {
		t.Fatalf("request body should have exactly state/model/questions: %v", gotBody)
	}
	state, ok := gotBody["state"].(map[string]any)
	if !ok || state["user_message"] != input || state["has_active_task"] != true {
		t.Fatalf("state = %#v", gotBody["state"])
	}
	if gotBody["model"] != "jev-1.16.0" {
		t.Fatalf("model = %v", gotBody["model"])
	}
	questions, ok := gotBody["questions"].(map[string]any)
	if !ok || len(questions) != 1 {
		t.Fatalf("questions = %#v", gotBody["questions"])
	}
	question, ok := questions["request_route"].(map[string]any)
	if !ok || question["type"] != "choice" {
		t.Fatalf("question = %#v", questions["request_route"])
	}

	auditPath := filepath.Join(root, ".specrune", ".state", "decisions", got.AuditID+".json")
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	var rec jev.DecisionRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("audit JSON: %v", err)
	}
	if rec.ID != got.AuditID || rec.Outcome != got.Outcome || rec.Reason != got.Reason ||
		rec.ModelRequested != "jev-1.16.0" || rec.ModelReturned != "jev-1.16.0" ||
		rec.Pack != jev.RequestRoutePack || rec.Threshold != 0.80 ||
		rec.Input.Bytes != len(input) || rec.Input.SHA256 != jev.InputDigest([]byte(input)).SHA256 {
		t.Fatalf("audit fields wrong: %+v", rec)
	}
	if bytes.Contains(raw, []byte(input)) || bytes.Contains(raw, []byte("test-api-key")) ||
		bytes.Contains(raw, []byte("Authorization")) {
		t.Fatalf("audit leaked input/credential:\n%s", raw)
	}
	if bytes.Contains(stdout.Bytes(), []byte("test-api-key")) {
		t.Fatal("stdout leaked key")
	}
}

func TestDecideInputBoundary16KiBIsSent(t *testing.T) {
	input := strings.Repeat("a", decideMaxInputBytes)
	app, stdout, _, _ := newDecideTestApp(t, decideEnabledConfig, input)
	app.decideDeps.getenv = func(string) string { return "k" }
	body := decideTestResponse("jev-1.16.0", jev.RequestRouteLabelAnswer,
		map[string]float64{"answer": 0.95, "continue_task": 0.03, "new_task_or_brainstorm": 0.02}, 0.9)
	var gotLen int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			State struct {
				UserMessage string `json:"user_message"`
			} `json:"state"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotLen = len(req.State.UserMessage)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if got := decodeDecideJSON(t, stdout); got.Outcome != jev.OutcomeAccepted {
		t.Fatalf("outcome=%q", got.Outcome)
	}
	if gotLen != decideMaxInputBytes {
		t.Fatalf("server got %d bytes, want %d", gotLen, decideMaxInputBytes)
	}
}

func TestDecideEvaluationOutcomes(t *testing.T) {
	probs := func(answer, cont, new float64) map[string]float64 {
		return map[string]float64{"answer": answer, "continue_task": cont, "new_task_or_brainstorm": new}
	}
	cases := []struct {
		name       string
		body       []byte
		active     bool
		wantOut    string
		wantReason string
		wantSugg   string
	}{
		{"boundary accepted", decideTestResponse("jev-1.16.0", "answer", probs(0.80, 0.15, 0.05), 0.1), false, jev.OutcomeAccepted, jev.ReasonThresholdMet, "answer"},
		{"low confidence still accepted", decideTestResponse("jev-1.16.0", "answer", probs(0.95, 0.03, 0.02), 0.01), false, jev.OutcomeAccepted, jev.ReasonThresholdMet, "answer"},
		{"below threshold", decideTestResponse("jev-1.16.0", "answer", probs(0.79, 0.16, 0.05), 0.9), false, jev.OutcomeEscalated, jev.ReasonBelowThreshold, ""},
		{"context conflict", decideTestResponse("jev-1.16.0", "continue_task", probs(0.03, 0.95, 0.02), 0.9), false, jev.OutcomeEscalated, jev.ReasonContextConflict, ""},
		{"continue with active task", decideTestResponse("jev-1.16.0", "continue_task", probs(0.03, 0.95, 0.02), 0.9), true, jev.OutcomeAccepted, jev.ReasonThresholdMet, "continue_task"},
		{"choice not max", decideTestResponse("jev-1.16.0", "answer", probs(0.30, 0.50, 0.20), 0.9), false, jev.OutcomeFallback, jev.ReasonInvalidResponse, ""},
		{"model mismatch", decideTestResponse("jev-1.17.0", "answer", probs(0.95, 0.03, 0.02), 0.9), false, jev.OutcomeFallback, jev.ReasonInvalidResponse, ""},
		{"bad json", []byte("{not json"), false, jev.OutcomeFallback, jev.ReasonInvalidResponse, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "hello")
			app.decideDeps.getenv = func(string) string { return "k" }
			srv, calls := decideTestServer(t, 200, tc.body)
			decideUseServer(app, srv)
			args := []string{"decide", "request-route", "--text-file", "-", "--json"}
			if tc.active {
				args = append(args, "--has-active-task")
			}
			if code := app.Run(args); code != 0 {
				t.Fatalf("exit=%d", code)
			}
			got := decodeDecideJSON(t, stdout)
			if got.Outcome != tc.wantOut || got.Reason != tc.wantReason {
				t.Fatalf("got %q/%q, want %q/%q", got.Outcome, got.Reason, tc.wantOut, tc.wantReason)
			}
			if tc.wantSugg == "" {
				if got.Suggestion != nil {
					t.Fatalf("suggestion should be null, got %q", *got.Suggestion)
				}
			} else if got.Suggestion == nil || *got.Suggestion != tc.wantSugg {
				t.Fatalf("suggestion = %v, want %q", got.Suggestion, tc.wantSugg)
			}
			if !got.Audited || got.AuditID == "" || len(decideAuditFiles(t, root)) != 1 || calls.Load() != 1 {
				t.Fatalf("audit/calls wrong: audited=%v id=%q files=%d calls=%d",
					got.Audited, got.AuditID, len(decideAuditFiles(t, root)), calls.Load())
			}
		})
	}
}

func TestDecideHTTPErrorIsFallbackAndAudited(t *testing.T) {
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "hello")
	app.decideDeps.getenv = func(string) string { return "k" }
	srv, calls := decideTestServer(t, http.StatusInternalServerError, []byte("boom"))
	decideUseServer(app, srv)
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonHTTPError || got.Suggestion != nil || !got.Audited {
		t.Fatalf("got %+v", got)
	}
	if calls.Load() != 1 || len(decideAuditFiles(t, root)) != 1 {
		t.Fatalf("calls=%d audits=%d", calls.Load(), len(decideAuditFiles(t, root)))
	}
}

type decideBlockingTransport struct{}

func (decideBlockingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestDecideTimeoutIsFallbackAndAudited(t *testing.T) {
	cfg := decideEnabledConfig + "    timeout_ms: 100\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, "hello")
	app.decideDeps.getenv = func(string) string { return "k" }
	app.decideDeps.client = &jev.Client{
		HTTPClient: &http.Client{Transport: decideBlockingTransport{}},
		Endpoint:   "http://example.invalid/v1/systemone",
	}
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonTimeout || !got.Audited {
		t.Fatalf("got %+v", got)
	}
	if len(decideAuditFiles(t, root)) != 1 {
		t.Fatalf("timeout must be audited")
	}
}

func TestDecideNetworkErrorIsFallbackAndAudited(t *testing.T) {
	app, stdout, _, _ := newDecideTestApp(t, decideEnabledConfig, "hello")
	app.decideDeps.getenv = func(string) string { return "k" }
	app.decideDeps.client = &jev.Client{
		HTTPClient: &http.Client{Transport: decideErrorTransport{}},
		Endpoint:   "http://example.invalid/v1/systemone",
	}
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonNetworkError || !got.Audited {
		t.Fatalf("got %+v", got)
	}
}

type decideErrorTransport struct{}

func (decideErrorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}

func TestDecideAuditErrorForcesFallback(t *testing.T) {
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "hello")
	app.decideDeps.getenv = func(string) string { return "k" }
	body := decideTestResponse("jev-1.16.0", "answer",
		map[string]float64{"answer": 0.95, "continue_task": 0.03, "new_task_or_brainstorm": 0.02}, 0.9)
	srv, _ := decideTestServer(t, 200, body)
	decideUseServer(app, srv)
	app.decideDeps.writeRecord = func(string, jev.DecisionRecord) error { return errors.New("disk full") }

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonAuditError || got.Suggestion != nil || got.Audited {
		t.Fatalf("got %+v", got)
	}
	if got.AuditID == "" || got.Probabilities == nil || got.Confidence == nil {
		t.Fatalf("audit_error should retain generated id/probabilities: %+v", got)
	}
	if len(decideAuditFiles(t, root)) != 0 {
		t.Fatalf("writeRecord was injected to fail, no real file expected")
	}
}

func TestDecideTextOutputMatchesJSON(t *testing.T) {
	body := decideTestResponse("jev-1.16.0", "answer",
		map[string]float64{"answer": 0.90, "continue_task": 0.07, "new_task_or_brainstorm": 0.03}, 0.8)
	app, stdout, _, _ := newDecideTestApp(t, decideEnabledConfig, "hello")
	app.decideDeps.getenv = func(string) string { return "k" }
	srv, _ := decideTestServer(t, 200, body)
	decideUseServer(app, srv)
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	text := stdout.String()
	for _, want := range []string{
		"schema_version: 1", "outcome: accepted", "reason: threshold_met", "suggestion: answer",
		"probabilities.answer: 0.9", "confidence: 0.8", "threshold: 0.8", "model: jev-1.16.0",
		"pack: request-route@1", "audited: true",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "{") {
		t.Errorf("text output should not be JSON: %s", text)
	}
}

func TestDecideUsageErrorsExit2(t *testing.T) {
	cases := [][]string{
		{"decide"},
		{"decide", "request-route"},
		{"decide", "bogus", "--text-file", "-"},
		{"decide", "request-route", "--text-file", "-", "--nope"},
		{"decide", "review-risk"},
		{"decide", "review-risk", "--text-file", "-", "--has-active-task"},
		{"decide", "review-finding"},
		{"decide", "review-finding", "--text-file", "-", "--has-active-task"},
		{"decide", "spec-conflict", "--left-file", "-"},
		{"decide", "spec-conflict", "--left-file", "-", "--right-file", "-"},
		{"decide", "spec-conflict", "--left-file", "-", "--right-file", "-", "--nope"},
		{"decide", "acceptance-verifiability"},
		{"decide", "acceptance-verifiability", "--text-file", "-", "--has-active-task"},
	}
	for _, args := range cases {
		app := newHelpApp(t)
		if code := app.Run(args); code != 2 {
			t.Errorf("specrune %v exit=%d want 2", args, code)
		}
	}
}

func TestDecideNonRepoAndMissingTextFileExit1(t *testing.T) {
	app := newHelpApp(t)
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-"}); code != 1 {
		t.Fatalf("non-repo exit=%d want 1", code)
	}

	app2, _, _, _ := newDecideTestApp(t, decideEnabledConfig, "")
	app2.decideDeps.getenv = func(string) string { return "k" }
	app2.decideDeps.client = &jev.Client{HTTPClient: &http.Client{Transport: decideErrorTransport{}}, Endpoint: "http://example.invalid"}
	if code := app2.Run([]string{"decide", "request-route", "--text-file", "does-not-exist.txt"}); code != 1 {
		t.Fatalf("missing text file exit=%d want 1", code)
	}
}

func TestDecideUsesConfiguredBaseURL(t *testing.T) {
	body := decideTestResponse("jev-1.16.0", "answer",
		map[string]float64{"answer": 0.90, "continue_task": 0.07, "new_task_or_brainstorm": 0.03}, 0.8)
	var requests atomic.Int32
	var gotPath, gotQuery, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		gotPath, gotQuery, gotAuth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	cfg := "decisions:\n  jev:\n    enabled: true\n    base_url: " + srv.URL + "/gateway/jev/\n    timeout_ms: 500\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, "hello")
	app.decideDeps.getenv = func(name string) string {
		if name != "TYPESAFE_API_KEY" {
			t.Errorf("unexpected env %q", name)
		}
		return "third-party-key"
	}
	app.decideDeps.now = func() time.Time { return time.Date(2026, 12, 21, 1, 2, 3, 4, time.UTC) }
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeAccepted || got.Reason != jev.ReasonThresholdMet || !got.Audited {
		t.Fatalf("got %+v", got)
	}
	if requests.Load() != 1 || gotPath != "/gateway/jev/v1/systemone" || gotQuery != "" || gotAuth != "Bearer third-party-key" {
		t.Fatalf("request = calls %d path %q query %q auth %q", requests.Load(), gotPath, gotQuery, gotAuth)
	}
	if len(decideAuditFiles(t, root)) != 1 {
		t.Fatal("configured endpoint call should be audited")
	}
}

func TestDecideInvalidBaseURLHasNoSideEffects(t *testing.T) {
	cfg := "decisions:\n  jev:\n    enabled: true\n    base_url: ftp://gateway.example.com\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, "hello")
	var envCalls atomic.Int32
	app.decideDeps.getenv = func(string) string { envCalls.Add(1); return "key" }
	srv, calls := decideTestServer(t, 200, nil)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonInvalidConfig {
		t.Fatalf("got %q/%q, want fallback/invalid_config", got.Outcome, got.Reason)
	}
	if envCalls.Load() != 0 || calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
		t.Fatal("invalid base_url touched credential/network/audit")
	}
}
