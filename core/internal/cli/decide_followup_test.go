package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"specrune/internal/decisions"
)

type followupCapturedRequest struct {
	Method string
	Path   string
	Auth   string
	Body   []byte
}

type followupRequestLog struct {
	mu   sync.Mutex
	reqs []followupCapturedRequest
}

func (l *followupRequestLog) add(req followupCapturedRequest) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reqs = append(l.reqs, req)
}

func (l *followupRequestLog) all() []followupCapturedRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]followupCapturedRequest(nil), l.reqs...)
}

func newFollowupCaptureServer(t *testing.T, status int, body []byte) (*httptest.Server, *followupRequestLog) {
	t.Helper()
	log := &followupRequestLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		log.add(followupCapturedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Auth:   r.Header.Get("Authorization"),
			Body:   raw,
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, log
}

func followupMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func followupChoice(choice string, probs map[string]float64, confidence float64) map[string]any {
	return map[string]any{
		"type":          "choice",
		"choice":        choice,
		"confidence":    confidence,
		"probabilities": probs,
	}
}

func followupProbs(labels []string, choice string, top float64) map[string]float64 {
	p := make(map[string]float64, len(labels))
	rest := (1 - top) / float64(len(labels)-1)
	for _, label := range labels {
		if label == choice {
			p[label] = top
		} else {
			p[label] = rest
		}
	}
	return p
}

func followupResponseBody(t *testing.T, answers map[string]any) []byte {
	t.Helper()
	return followupMarshal(t, map[string]any{
		"model":   "jev-1.16.0",
		"answers": answers,
		"usage":   map[string]any{"input_tokens": 8},
	})
}

func followupReviewRiskBody(t *testing.T, risk, focus string, riskTop, focusTop, confidence float64) []byte {
	t.Helper()
	return followupResponseBody(t, map[string]any{
		decisions.ReviewRiskQuestionID:  followupChoice(risk, followupProbs(decisions.ReviewRiskLabels(), risk, riskTop), confidence),
		decisions.ReviewFocusQuestionID: followupChoice(focus, followupProbs(decisions.ReviewFocusLabels(), focus, focusTop), confidence),
	})
}

func followupSpecConflictBody(t *testing.T, choice string, top, confidence float64) []byte {
	t.Helper()
	return followupResponseBody(t, map[string]any{
		decisions.SpecConflictQuestionID: followupChoice(choice, followupProbs(decisions.SpecConflictLabels(), choice, top), confidence),
	})
}

func decodeFollowupReviewRiskJSON(t *testing.T, out *bytes.Buffer) decideReviewRiskOutput {
	t.Helper()
	var got decideReviewRiskOutput
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout 不是合法 JSON: %v\n%s", err, out.String())
	}
	return got
}

func followupReadAudit(t *testing.T, root, id string) ([]byte, decisions.DecisionRecord) {
	t.Helper()
	path := filepath.Join(root, ".specrune", ".state", "decisions", id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec decisions.DecisionRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	return raw, rec
}

func TestDecideReviewRiskAcceptedWithAuditAndRequestShape(t *testing.T) {
	text := "PRIVATE_DIFF_MARKER_42\n+ changed error handling"
	body := followupReviewRiskBody(t, decisions.ReviewRiskLabelHigh, decisions.ReviewFocusLabelSecurity, 0.86, 0.84, 0.05)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	cfg := decideEnabledConfig + "  api_key: followup-test-key\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, text)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "review-risk", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeFollowupReviewRiskJSON(t, stdout)
	if got.Outcome != decisions.OutcomeAccepted || got.Reason != decisions.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != decisions.ReviewRiskPack || got.Model != "jev-1.16.0" || got.Threshold != 0.80 {
		t.Fatalf("metadata = %+v", got)
	}
	if len(got.Suggestions) != 2 || got.Suggestions[decisions.ReviewRiskQuestionID] != decisions.ReviewRiskLabelHigh || got.Suggestions[decisions.ReviewFocusQuestionID] != decisions.ReviewFocusLabelSecurity {
		t.Fatalf("suggestions = %v", got.Suggestions)
	}
	if len(got.Answers) != 2 || got.Answers[decisions.ReviewRiskQuestionID].Outcome != decisions.OutcomeAccepted || got.Answers[decisions.ReviewRiskQuestionID].Confidence == nil || *got.Answers[decisions.ReviewRiskQuestionID].Confidence != 0.05 {
		t.Fatalf("answers = %+v", got.Answers)
	}
	if got.Answers[decisions.ReviewRiskQuestionID].Probabilities[decisions.ReviewRiskLabelHigh] != 0.86 {
		t.Fatalf("risk probabilities = %v", got.Answers[decisions.ReviewRiskQuestionID].Probabilities)
	}

	calls := requests.all()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != http.MethodPost || call.Path != "/v1/systemone" || call.Auth != "Bearer followup-test-key" {
		t.Fatalf("request = %+v", call)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(call.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 3 {
		t.Fatalf("request fields = %v", payload)
	}
	var state map[string]string
	if err := json.Unmarshal(payload["state"], &state); err != nil {
		t.Fatal(err)
	}
	if len(state) != 1 || state["change_excerpt"] != text {
		t.Fatalf("state = %v", state)
	}
	var questions map[string]struct {
		Type     string            `json:"type"`
		Criteria map[string]string `json:"criteria"`
	}
	if err := json.Unmarshal(payload["questions"], &questions); err != nil {
		t.Fatal(err)
	}
	if len(questions) != 2 || questions[decisions.ReviewRiskQuestionID].Type != "choice" || len(questions[decisions.ReviewRiskQuestionID].Criteria) != 4 || len(questions[decisions.ReviewFocusQuestionID].Criteria) != 6 {
		t.Fatalf("questions = %+v", questions)
	}
	var model string
	if err := json.Unmarshal(payload["model"], &model); err != nil || model != "jev-1.16.0" {
		t.Fatalf("model = %q err=%v", model, err)
	}
	if bytes.Contains(call.Body, []byte("has_active_task")) || bytes.Contains(call.Body, []byte("user_message")) {
		t.Fatalf("review-risk request carried unrelated state: %s", call.Body)
	}

	files := decideAuditFiles(t, root)
	if len(files) != 1 || files[0] != got.AuditID+".json" {
		t.Fatalf("audit files = %v, id=%q", files, got.AuditID)
	}
	rawAudit, rec := followupReadAudit(t, root, got.AuditID)
	for _, forbidden := range []string{text, "PRIVATE_DIFF_MARKER_42", "followup-test-key", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(string(rawAudit), forbidden) {
			t.Fatalf("audit leaked %q: %s", forbidden, rawAudit)
		}
	}
	if rec.Pack != decisions.ReviewRiskPack || rec.Outcome != decisions.OutcomeAccepted || rec.Reason != decisions.ReasonThresholdMet {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Suggestion != nil || len(rec.Suggestions) != 2 || rec.Suggestions[decisions.ReviewRiskQuestionID] != decisions.ReviewRiskLabelHigh || len(rec.Answers) != 2 {
		t.Fatalf("audit decision fields = %+v", rec)
	}
	if rec.Input != decisions.InputDigest([]byte(text)) || rec.Inputs != nil {
		t.Fatalf("audit input digest = %+v inputs=%+v", rec.Input, rec.Inputs)
	}
	if !strings.Contains(string(rawAudit), `"suggestions"`) || !strings.Contains(string(rawAudit), `"answers"`) || strings.Contains(string(rawAudit), `"inputs"`) {
		t.Fatalf("audit shape unexpected: %s", rawAudit)
	}
}

func TestDecideReviewRiskEscalatedOutcomesAreAuditedWithoutSuggestions(t *testing.T) {
	cases := []struct {
		name       string
		risk       string
		focus      string
		riskTop    float64
		focusTop   float64
		wantReason string
	}{
		{"below threshold", decisions.ReviewRiskLabelHigh, decisions.ReviewFocusLabelTests, 0.90, 0.79, decisions.ReasonBelowThreshold},
		{"insufficient evidence despite high probability", decisions.ReviewRiskLabelInsufficientEvidence, decisions.ReviewFocusLabelSecurity, 0.95, 0.95, decisions.ReasonInsufficientEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := followupReviewRiskBody(t, tc.risk, tc.focus, tc.riskTop, tc.focusTop, 0.99)
			srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "diff excerpt")
			decideUseServer(app, srv)
			if code := app.Run([]string{"decide", "review-risk", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			got := decodeFollowupReviewRiskJSON(t, stdout)
			if got.Outcome != decisions.OutcomeEscalated || got.Reason != tc.wantReason || got.Suggestions != nil || !got.Audited {
				t.Fatalf("output = %+v", got)
			}
			if len(got.Answers) != 2 || len(requests.all()) != 1 {
				t.Fatalf("answers=%v calls=%d", got.Answers, len(requests.all()))
			}
			if strings.Contains(stdout.String(), "suggestions.risk_level") {
				t.Fatalf("escalated text-like suggestion leaked into JSON: %s", stdout.String())
			}
			rawAudit, rec := followupReadAudit(t, root, got.AuditID)
			if rec.Outcome != decisions.OutcomeEscalated || rec.Reason != tc.wantReason || rec.Suggestions != nil || len(rec.Answers) != 2 {
				t.Fatalf("audit record = %+v", rec)
			}
			if strings.Contains(string(rawAudit), `"suggestions"`) || !strings.Contains(string(rawAudit), `"answers"`) {
				t.Fatalf("audit shape unexpected: %s", rawAudit)
			}
		})
	}
}

func TestDecideReviewRiskInvalidResponseAndAuditError(t *testing.T) {
	t.Run("invalid response", func(t *testing.T) {
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, []byte(`{"model":"jev-1.16.0","answers":{}}`))
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "diff excerpt")
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "review-risk", "--text-file", "-", "--json"}); code != 0 {
			t.Fatalf("exit=%d", code)
		}
		got := decodeFollowupReviewRiskJSON(t, stdout)
		if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonInvalidResponse || got.Suggestions != nil || got.Answers != nil || !got.Audited {
			t.Fatalf("output = %+v", got)
		}
		_, rec := followupReadAudit(t, root, got.AuditID)
		if rec.Outcome != decisions.OutcomeFallback || rec.Reason != decisions.ReasonInvalidResponse || rec.Suggestions != nil || rec.Answers != nil {
			t.Fatalf("audit record = %+v", rec)
		}
	})

	t.Run("audit error clears suggestions but keeps diagnostics", func(t *testing.T) {
		body := followupReviewRiskBody(t, decisions.ReviewRiskLabelMedium, decisions.ReviewFocusLabelTests, 0.90, 0.90, 0.9)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "diff excerpt")
		app.decideDeps.writeRecord = func(string, decisions.DecisionRecord) error { return errors.New("disk full") }
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "review-risk", "--text-file", "-", "--json"}); code != 0 {
			t.Fatalf("exit=%d", code)
		}
		got := decodeFollowupReviewRiskJSON(t, stdout)
		if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonAuditError || got.Suggestions != nil || got.Audited || len(got.Answers) != 2 || got.AuditID == "" {
			t.Fatalf("output = %+v", got)
		}
		if len(decideAuditFiles(t, root)) != 0 {
			t.Fatal("failed write should not leave audit file")
		}
	})
}

func TestDecideReviewRiskInvalidInputsDoNotNetworkOrAudit(t *testing.T) {
	cases := []struct {
		name  string
		stdin string
	}{
		{"blank", " \n\t"},
		{"invalid utf8", string([]byte{0xff, 0xfe, 'a'})},
		{"over 16KiB", strings.Repeat("a", 16*1024+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := decideTestServer(t, http.StatusOK, nil)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, tc.stdin)
			decideUseServer(app, srv)
			if code := app.Run([]string{"decide", "review-risk", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d", code)
			}
			got := decodeFollowupReviewRiskJSON(t, stdout)
			if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonInvalidInput || got.Suggestions != nil || got.Answers != nil || got.Audited {
				t.Fatalf("output = %+v", got)
			}
			if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
				t.Fatal("invalid review-risk input reached network or audit")
			}
		})
	}
}

func TestDecideReviewRiskTextOutput(t *testing.T) {
	body := followupReviewRiskBody(t, decisions.ReviewRiskLabelHigh, decisions.ReviewFocusLabelSecurity, 0.90, 0.90, 0.12)
	srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
	app, stdout, _, _ := newDecideTestApp(t, decideEnabledWithKeyConfig, "diff excerpt")
	decideUseServer(app, srv)
	if code := app.Run([]string{"decide", "review-risk", "--text-file", "-"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	text := stdout.String()
	for _, want := range []string{
		"outcome: accepted", "reason: threshold_met",
		"suggestions.risk_level: high", "suggestions.review_focus: security",
		"answers.risk_level.outcome: accepted", "answers.risk_level.probabilities.high: 0.9",
		"answers.review_focus.confidence: 0.12", "pack: review-risk@1", "audited: true",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "{") {
		t.Errorf("text output should not be JSON: %s", text)
	}
}

func TestDecideFollowupDisabledAndMissingCredentials(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"review-risk", []string{"decide", "review-risk", "--text-file", "-", "--json"}},
		{"spec-conflict", []string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}},
	}
	for _, tc := range cases {
		for _, mode := range []string{"disabled", "missing credentials"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				config := ""
				wantReason := decisions.ReasonDisabled
				if mode == "missing credentials" {
					config = decideEnabledConfig
					wantReason = decisions.ReasonMissingCredentials
				}
				app, stdout, _, root := newDecideTestApp(t, config, "hello")
				t.Setenv("TYPESAFE_API_KEY", "legacy-env-key")
				srv, calls := decideTestServer(t, http.StatusOK, nil)
				decideUseServer(app, srv)
				if code := app.Run(tc.args); code != 0 {
					t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
				}
				if tc.name == "review-risk" {
					got := decodeFollowupReviewRiskJSON(t, stdout)
					if got.Outcome != decisions.OutcomeFallback || got.Reason != wantReason || got.Suggestions != nil || got.Answers != nil || got.Audited {
						t.Fatalf("output = %+v", got)
					}
				} else {
					got := decodeDecideJSON(t, stdout)
					if got.Outcome != decisions.OutcomeFallback || got.Reason != wantReason || got.Suggestion != nil || got.Audited {
						t.Fatalf("output = %+v", got)
					}
				}
				if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
					t.Fatal("disabled/missing-key follow-up decision reached network or audit")
				}
			})
		}
	}
}

func TestDecideSpecConflictAcceptedUsesConfiguredThresholdAndPairedAudit(t *testing.T) {
	left := "LEFT_SPEC_MARKER_alpha"
	right := "RIGHT_SPEC_MARKER_beta"
	body := followupSpecConflictBody(t, decisions.SpecConflictLabelContradiction, 0.90, 0.17)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	cfg := "decisions:\n  enabled: true\n  api_key: paired-test-key\n  thresholds:\n    spec_conflict: 0.85\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, "")
	if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte(left), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte(right), 0o644); err != nil {
		t.Fatal(err)
	}
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != decisions.OutcomeAccepted || got.Reason != decisions.ReasonThresholdMet || got.Suggestion == nil || *got.Suggestion != decisions.SpecConflictLabelContradiction || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != decisions.SpecConflictPack || got.Model != "jev-1.16.0" || got.Threshold != 0.85 {
		t.Fatalf("metadata = %+v", got)
	}
	if got.Confidence == nil || *got.Confidence != 0.17 || got.Probabilities[decisions.SpecConflictLabelContradiction] != 0.90 {
		t.Fatalf("diagnostics = %+v", got)
	}

	calls := requests.all()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != http.MethodPost || call.Path != "/v1/systemone" || call.Auth != "Bearer paired-test-key" {
		t.Fatalf("request = %+v", call)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(call.Body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 3 {
		t.Fatalf("request fields = %v", payload)
	}
	var state map[string]string
	if err := json.Unmarshal(payload["state"], &state); err != nil {
		t.Fatal(err)
	}
	if len(state) != 2 || state["left_excerpt"] != left || state["right_excerpt"] != right {
		t.Fatalf("state = %v", state)
	}
	var questions map[string]struct {
		Type     string            `json:"type"`
		Criteria map[string]string `json:"criteria"`
	}
	if err := json.Unmarshal(payload["questions"], &questions); err != nil {
		t.Fatal(err)
	}
	if len(questions) != 1 || questions[decisions.SpecConflictQuestionID].Type != "choice" || len(questions[decisions.SpecConflictQuestionID].Criteria) != 5 {
		t.Fatalf("questions = %+v", questions)
	}
	if bytes.Contains(call.Body, []byte("has_active_task")) || bytes.Contains(call.Body, []byte("change_excerpt")) {
		t.Fatalf("spec-conflict request carried unrelated state: %s", call.Body)
	}

	files := decideAuditFiles(t, root)
	if len(files) != 1 || files[0] != got.AuditID+".json" {
		t.Fatalf("audit files = %v, id=%q", files, got.AuditID)
	}
	rawAudit, rec := followupReadAudit(t, root, got.AuditID)
	for _, forbidden := range []string{left, right, "LEFT_SPEC_MARKER_alpha", "RIGHT_SPEC_MARKER_beta", "paired-test-key", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(string(rawAudit), forbidden) {
			t.Fatalf("audit leaked %q: %s", forbidden, rawAudit)
		}
	}
	if rec.Pack != decisions.SpecConflictPack || rec.Outcome != decisions.OutcomeAccepted || rec.Threshold != 0.85 || rec.Suggestion == nil || *rec.Suggestion != decisions.SpecConflictLabelContradiction {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Inputs == nil || rec.Inputs.Left != decisions.InputDigest([]byte(left)) || rec.Inputs.Right != decisions.InputDigest([]byte(right)) || rec.Input != (decisions.DecisionInput{}) {
		t.Fatalf("audit inputs = %+v input=%+v", rec.Inputs, rec.Input)
	}
	if strings.Contains(string(rawAudit), `"input":`) || !strings.Contains(string(rawAudit), `"inputs"`) {
		t.Fatalf("audit shape unexpected: %s", rawAudit)
	}
}

func TestDecideSpecConflictStdinAndBoundaries(t *testing.T) {
	t.Run("one stdin side allowed", func(t *testing.T) {
		body := followupSpecConflictBody(t, decisions.SpecConflictLabelNoIssue, 0.91, 0.2)
		srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "stdin left spec")
		if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("file right spec"), 0o644); err != nil {
			t.Fatal(err)
		}
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "-", "--right-file", "right.txt", "--json"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
		}
		got := decodeDecideJSON(t, stdout)
		if got.Outcome != decisions.OutcomeAccepted || got.Suggestion == nil || *got.Suggestion != decisions.SpecConflictLabelNoIssue || !got.Audited {
			t.Fatalf("output = %+v", got)
		}
		calls := requests.all()
		if len(calls) != 1 {
			t.Fatalf("requests = %d", len(calls))
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(calls[0].Body, &payload); err != nil {
			t.Fatal(err)
		}
		var state map[string]string
		if err := json.Unmarshal(payload["state"], &state); err != nil {
			t.Fatal(err)
		}
		if state["left_excerpt"] != "stdin left spec" || state["right_excerpt"] != "file right spec" {
			t.Fatalf("state = %v", state)
		}
	})

	t.Run("exactly 8192 bytes each accepted", func(t *testing.T) {
		left := strings.Repeat("a", 8*1024)
		right := strings.Repeat("b", 8*1024)
		body := followupSpecConflictBody(t, decisions.SpecConflictLabelNoIssue, 0.91, 0.2)
		srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
		if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte(left), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte(right), 0o644); err != nil {
			t.Fatal(err)
		}
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
		}
		got := decodeDecideJSON(t, stdout)
		if got.Outcome != decisions.OutcomeAccepted || !got.Audited {
			t.Fatalf("output = %+v", got)
		}
		calls := requests.all()
		if len(calls) != 1 {
			t.Fatalf("requests = %d", len(calls))
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(calls[0].Body, &payload); err != nil {
			t.Fatal(err)
		}
		var state map[string]string
		if err := json.Unmarshal(payload["state"], &state); err != nil {
			t.Fatal(err)
		}
		if len(state["left_excerpt"]) != 8*1024 || len(state["right_excerpt"]) != 8*1024 {
			t.Fatalf("state lengths = %d/%d", len(state["left_excerpt"]), len(state["right_excerpt"]))
		}
	})

	invalid := []struct {
		name  string
		left  []byte
		right []byte
	}{
		{"left over 8192", []byte(strings.Repeat("a", 8*1024+1)), []byte("right")},
		{"right over 8192", []byte("left"), []byte(strings.Repeat("b", 8*1024+1))},
		{"left blank", []byte(" \n\t"), []byte("right")},
		{"right blank", []byte("left"), []byte("\r\n")},
		{"left invalid utf8", []byte{0xff, 0xfe}, []byte("right")},
		{"right invalid utf8", []byte("left"), []byte{0xff, 0xfe}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := decideTestServer(t, http.StatusOK, nil)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
			if err := os.WriteFile(filepath.Join(root, "left.txt"), tc.left, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "right.txt"), tc.right, 0o644); err != nil {
				t.Fatal(err)
			}
			decideUseServer(app, srv)
			if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			got := decodeDecideJSON(t, stdout)
			if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonInvalidInput || got.Suggestion != nil || got.Audited {
				t.Fatalf("output = %+v", got)
			}
			if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
				t.Fatal("invalid spec-conflict input reached network or audit")
			}
		})
	}
}

func TestDecideSpecConflictMissingFileExit1(t *testing.T) {
	app, _, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
	if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("right"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TYPESAFE_API_KEY", "legacy-env-key")
	srv, calls := decideTestServer(t, http.StatusOK, nil)
	decideUseServer(app, srv)
	if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "missing.txt", "--right-file", "right.txt", "--json"}); code != 1 {
		t.Fatalf("exit=%d want 1", code)
	}
	if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
		t.Fatal("missing input file reached network or audit")
	}
}

func TestDecideSpecConflictOutcomesTextAndAuditError(t *testing.T) {
	cases := []struct {
		name       string
		choice     string
		top        float64
		wantReason string
	}{
		{"below threshold", decisions.SpecConflictLabelStaleStatement, 0.79, decisions.ReasonBelowThreshold},
		{"high probability insufficient evidence", decisions.SpecConflictLabelInsufficientEvidence, 0.95, decisions.ReasonInsufficientEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := followupSpecConflictBody(t, tc.choice, tc.top, 0.99)
			srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
			if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte("left"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("right"), 0o644); err != nil {
				t.Fatal(err)
			}
			decideUseServer(app, srv)
			if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}); code != 0 {
				t.Fatalf("exit=%d", code)
			}
			got := decodeDecideJSON(t, stdout)
			if got.Outcome != decisions.OutcomeEscalated || got.Reason != tc.wantReason || got.Suggestion != nil || !got.Audited {
				t.Fatalf("output = %+v", got)
			}
			_, rec := followupReadAudit(t, root, got.AuditID)
			if rec.Outcome != decisions.OutcomeEscalated || rec.Reason != tc.wantReason || rec.Suggestion != nil || rec.Inputs == nil {
				t.Fatalf("audit record = %+v", rec)
			}
		})
	}

	t.Run("text output", func(t *testing.T) {
		body := followupSpecConflictBody(t, decisions.SpecConflictLabelContradiction, 0.90, 0.2)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
		if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte("left"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("right"), 0o644); err != nil {
			t.Fatal(err)
		}
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
		}
		text := stdout.String()
		for _, want := range []string{
			"outcome: accepted", "reason: threshold_met", "suggestion: contradiction",
			"probabilities.contradiction: 0.9", "pack: spec-conflict@1", "audited: true",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("text output missing %q:\n%s", want, text)
			}
		}
		if strings.Contains(text, "{") {
			t.Errorf("text output should not be JSON: %s", text)
		}
	})

	t.Run("audit error clears suggestion", func(t *testing.T) {
		body := followupSpecConflictBody(t, decisions.SpecConflictLabelContradiction, 0.90, 0.2)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
		if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte("left"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("right"), 0o644); err != nil {
			t.Fatal(err)
		}
		app.decideDeps.writeRecord = func(string, decisions.DecisionRecord) error { return errors.New("disk full") }
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"}); code != 0 {
			t.Fatalf("exit=%d", code)
		}
		got := decodeDecideJSON(t, stdout)
		if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonAuditError || got.Suggestion != nil || got.Audited || got.AuditID == "" {
			t.Fatalf("output = %+v", got)
		}
		if len(decideAuditFiles(t, root)) != 0 {
			t.Fatal("failed write should not leave audit file")
		}
	})
}
