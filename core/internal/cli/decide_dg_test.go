package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"specrune/internal/jev"
)

func dgReviewFindingBody(t *testing.T, model, severity, fixKind string, severityTop, fixTop, confidence float64) []byte {
	t.Helper()
	return followupMarshal(t, map[string]any{
		"model": model,
		"answers": map[string]any{
			jev.ReviewFindingSeverityQuestionID: followupChoice(severity, followupProbs(jev.ReviewFindingSeverityLabels(), severity, severityTop), confidence),
			jev.ReviewFindingFixKindQuestionID:  followupChoice(fixKind, followupProbs(jev.ReviewFindingFixKindLabels(), fixKind, fixTop), confidence),
		},
		"usage": map[string]any{"input_tokens": 8},
	})
}

func dgAcceptanceVerifiabilityBody(t *testing.T, model, choice string, top, confidence float64) []byte {
	t.Helper()
	return followupMarshal(t, map[string]any{
		"model": model,
		"answers": map[string]any{
			jev.AcceptanceVerifiabilityQuestionID: followupChoice(choice, followupProbs(jev.AcceptanceVerifiabilityLabels(), choice, top), confidence),
		},
		"usage": map[string]any{"input_tokens": 8},
	})
}

func TestDecideReviewFindingAcceptedWithAuditAndRequestShape(t *testing.T) {
	text := "PRIVATE_FINDING_MARKER_73\nabort() called unconditionally on nil config"
	body := dgReviewFindingBody(t, "jev-1.16.0",
		jev.ReviewFindingLabelMajor, jev.ReviewFindingLabelMechanicalFix, 0.86, 0.84, 0.05)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, text)
	app.decideDeps.getenv = func(name string) string {
		if name != "TYPESAFE_API_KEY" {
			t.Errorf("unexpected env %q", name)
		}
		return "dg-test-key"
	}
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "review-finding", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeFollowupReviewRiskJSON(t, stdout)
	if got.Outcome != jev.OutcomeAccepted || got.Reason != jev.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != jev.ReviewFindingPack || got.Model != "jev-1.16.0" || got.Threshold != 0.80 {
		t.Fatalf("metadata = %+v", got)
	}
	if len(got.Suggestions) != 2 ||
		got.Suggestions[jev.ReviewFindingSeverityQuestionID] != jev.ReviewFindingLabelMajor ||
		got.Suggestions[jev.ReviewFindingFixKindQuestionID] != jev.ReviewFindingLabelMechanicalFix {
		t.Fatalf("suggestions = %v", got.Suggestions)
	}
	if len(got.Answers) != 2 ||
		got.Answers[jev.ReviewFindingSeverityQuestionID].Outcome != jev.OutcomeAccepted ||
		got.Answers[jev.ReviewFindingFixKindQuestionID].Outcome != jev.OutcomeAccepted {
		t.Fatalf("answers = %+v", got.Answers)
	}
	if got.Answers[jev.ReviewFindingSeverityQuestionID].Confidence == nil ||
		*got.Answers[jev.ReviewFindingSeverityQuestionID].Confidence != 0.05 {
		t.Fatalf("severity confidence = %+v", got.Answers[jev.ReviewFindingSeverityQuestionID])
	}

	calls := requests.all()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != http.MethodPost || call.Path != "/v1/systemone" || call.Auth != "Bearer dg-test-key" {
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
	if len(state) != 1 || state["finding_excerpt"] != text {
		t.Fatalf("state = %v", state)
	}
	var questions map[string]struct {
		Type     string            `json:"type"`
		Criteria map[string]string `json:"criteria"`
	}
	if err := json.Unmarshal(payload["questions"], &questions); err != nil {
		t.Fatal(err)
	}
	if len(questions) != 2 ||
		questions[jev.ReviewFindingSeverityQuestionID].Type != "choice" ||
		len(questions[jev.ReviewFindingSeverityQuestionID].Criteria) != 5 ||
		questions[jev.ReviewFindingFixKindQuestionID].Type != "choice" ||
		len(questions[jev.ReviewFindingFixKindQuestionID].Criteria) != 3 {
		t.Fatalf("questions = %+v", questions)
	}
	var model string
	if err := json.Unmarshal(payload["model"], &model); err != nil || model != "jev-1.16.0" {
		t.Fatalf("model = %q err=%v", model, err)
	}
	for _, unrelated := range []string{"change_excerpt", "user_message", "has_active_task", "criterion_excerpt"} {
		if bytes.Contains(call.Body, []byte(unrelated)) {
			t.Fatalf("review-finding request carried unrelated field %q: %s", unrelated, call.Body)
		}
	}

	files := decideAuditFiles(t, root)
	if len(files) != 1 || files[0] != got.AuditID+".json" {
		t.Fatalf("audit files = %v, id=%q", files, got.AuditID)
	}
	rawAudit, rec := followupReadAudit(t, root, got.AuditID)
	for _, forbidden := range []string{text, "PRIVATE_FINDING_MARKER_73", "dg-test-key", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(string(rawAudit), forbidden) {
			t.Fatalf("audit leaked %q: %s", forbidden, rawAudit)
		}
	}
	if rec.Pack != jev.ReviewFindingPack || rec.Outcome != jev.OutcomeAccepted || rec.Reason != jev.ReasonThresholdMet {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Suggestion != nil || len(rec.Suggestions) != 2 || len(rec.Answers) != 2 {
		t.Fatalf("audit decision fields = %+v", rec)
	}
	if rec.Input != jev.InputDigest([]byte(text)) || rec.Inputs != nil {
		t.Fatalf("audit input digest = %+v inputs=%+v", rec.Input, rec.Inputs)
	}
	if !strings.Contains(string(rawAudit), `"suggestions"`) || !strings.Contains(string(rawAudit), `"answers"`) || strings.Contains(string(rawAudit), `"inputs"`) {
		t.Fatalf("audit shape unexpected: %s", rawAudit)
	}
}

func TestDecideReviewFindingEscalatedAndInvalidResponsesAreAudited(t *testing.T) {
	cases := []struct {
		name         string
		body         []byte
		wantOutcome  string
		wantReason   string
		wantSeverity string
		wantFix      string
	}{
		{
			name:         "below threshold",
			body:         dgReviewFindingBody(t, "jev-1.16.0", jev.ReviewFindingLabelBlocker, jev.ReviewFindingLabelDesignDecision, 0.90, 0.79, 0.99),
			wantOutcome:  jev.OutcomeEscalated,
			wantReason:   jev.ReasonBelowThreshold,
			wantSeverity: jev.OutcomeAccepted,
			wantFix:      jev.OutcomeEscalated,
		},
		{
			name:         "severity insufficient evidence",
			body:         dgReviewFindingBody(t, "jev-1.16.0", jev.ReviewFindingLabelInsufficientEvidence, jev.ReviewFindingLabelMechanicalFix, 0.95, 0.90, 0.99),
			wantOutcome:  jev.OutcomeEscalated,
			wantReason:   jev.ReasonInsufficientEvidence,
			wantSeverity: jev.OutcomeEscalated,
			wantFix:      jev.OutcomeAccepted,
		},
		{
			name:         "fix kind insufficient evidence",
			body:         dgReviewFindingBody(t, "jev-1.16.0", jev.ReviewFindingLabelMajor, jev.ReviewFindingLabelInsufficientEvidence, 0.92, 0.93, 0.99),
			wantOutcome:  jev.OutcomeEscalated,
			wantReason:   jev.ReasonInsufficientEvidence,
			wantSeverity: jev.OutcomeAccepted,
			wantFix:      jev.OutcomeEscalated,
		},
		{
			name:        "invalid response",
			body:        []byte(`{"model":"jev-1.16.0","answers":{"severity":{"type":"score"}}}`),
			wantOutcome: jev.OutcomeFallback,
			wantReason:  jev.ReasonInvalidResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := newFollowupCaptureServer(t, http.StatusOK, tc.body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "finding excerpt")
			app.decideDeps.getenv = func(string) string { return "dg-test-key" }
			decideUseServer(app, srv)

			if code := app.Run([]string{"decide", "review-finding", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			got := decodeFollowupReviewRiskJSON(t, stdout)
			if got.Outcome != tc.wantOutcome || got.Reason != tc.wantReason || len(calls.all()) != 1 {
				t.Fatalf("output = %+v, calls=%d", got, len(calls.all()))
			}
			if got.Outcome != jev.OutcomeAccepted && got.Suggestions != nil {
				t.Fatalf("non-accepted output exposed suggestions: %v", got.Suggestions)
			}
			if tc.wantSeverity != "" {
				if got.Answers[jev.ReviewFindingSeverityQuestionID].Outcome != tc.wantSeverity ||
					got.Answers[jev.ReviewFindingFixKindQuestionID].Outcome != tc.wantFix {
					t.Fatalf("answers = %+v", got.Answers)
				}
			}
			if !got.Audited || got.AuditID == "" || len(decideAuditFiles(t, root)) != 1 {
				t.Fatalf("request must be audited: %+v", got)
			}
			_, rec := followupReadAudit(t, root, got.AuditID)
			if rec.Pack != jev.ReviewFindingPack || rec.Outcome != got.Outcome || rec.Reason != got.Reason || rec.Suggestions != nil {
				t.Fatalf("audit record = %+v", rec)
			}
		})
	}
}

func TestDecideAcceptanceVerifiabilityAcceptedWithAuditAndRequestShape(t *testing.T) {
	text := "PRIVATE_CRITERION_MARKER_17\nUpload completes without errors."
	body := dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", jev.AcceptanceVerifiabilityLabelNeedsMetric, 0.86, 0.42)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, text)
	app.decideDeps.getenv = func(name string) string {
		if name != "TYPESAFE_API_KEY" {
			t.Errorf("unexpected env %q", name)
		}
		return "dg-test-key"
	}
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != jev.OutcomeAccepted || got.Reason != jev.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != jev.AcceptanceVerifiabilityPack || got.Model != "jev-1.16.0" || got.Threshold != 0.80 {
		t.Fatalf("metadata = %+v", got)
	}
	if got.Suggestion == nil || *got.Suggestion != jev.AcceptanceVerifiabilityLabelNeedsMetric {
		t.Fatalf("suggestion = %v", got.Suggestion)
	}
	if got.Probabilities[jev.AcceptanceVerifiabilityLabelNeedsMetric] != 0.86 ||
		got.Confidence == nil || *got.Confidence != 0.42 {
		t.Fatalf("diagnostics = %+v", got)
	}

	calls := requests.all()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != http.MethodPost || call.Path != "/v1/systemone" || call.Auth != "Bearer dg-test-key" {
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
	if len(state) != 1 || state["criterion_excerpt"] != text {
		t.Fatalf("state = %v", state)
	}
	var questions map[string]struct {
		Type     string            `json:"type"`
		Criteria map[string]string `json:"criteria"`
	}
	if err := json.Unmarshal(payload["questions"], &questions); err != nil {
		t.Fatal(err)
	}
	if len(questions) != 1 ||
		questions[jev.AcceptanceVerifiabilityQuestionID].Type != "choice" ||
		len(questions[jev.AcceptanceVerifiabilityQuestionID].Criteria) != 6 {
		t.Fatalf("questions = %+v", questions)
	}
	for _, unrelated := range []string{"finding_excerpt", "change_excerpt", "user_message", "has_active_task"} {
		if bytes.Contains(call.Body, []byte(unrelated)) {
			t.Fatalf("acceptance request carried unrelated field %q: %s", unrelated, call.Body)
		}
	}

	files := decideAuditFiles(t, root)
	if len(files) != 1 || files[0] != got.AuditID+".json" {
		t.Fatalf("audit files = %v, id=%q", files, got.AuditID)
	}
	rawAudit, rec := followupReadAudit(t, root, got.AuditID)
	for _, forbidden := range []string{text, "PRIVATE_CRITERION_MARKER_17", "dg-test-key", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(string(rawAudit), forbidden) {
			t.Fatalf("audit leaked %q: %s", forbidden, rawAudit)
		}
	}
	if rec.Pack != jev.AcceptanceVerifiabilityPack || rec.Outcome != jev.OutcomeAccepted || rec.Reason != jev.ReasonThresholdMet {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Suggestion == nil || *rec.Suggestion != jev.AcceptanceVerifiabilityLabelNeedsMetric || rec.Probabilities == nil || rec.Confidence == nil {
		t.Fatalf("audit decision fields = %+v", rec)
	}
	if rec.Input != jev.InputDigest([]byte(text)) || rec.Inputs != nil {
		t.Fatalf("audit input digest = %+v inputs=%+v", rec.Input, rec.Inputs)
	}
}

func TestDecideAcceptanceVerifiabilityOutcomesAndInvalidResponse(t *testing.T) {
	cases := []struct {
		name        string
		choice      string
		top         float64
		body        []byte
		wantOutcome string
		wantReason  string
		wantSugg    string
	}{
		{"boundary accepted", jev.AcceptanceVerifiabilityLabelVerifiable, 0.80, nil, jev.OutcomeAccepted, jev.ReasonThresholdMet, jev.AcceptanceVerifiabilityLabelVerifiable},
		{"needs method accepted", jev.AcceptanceVerifiabilityLabelNeedsMethod, 0.85, nil, jev.OutcomeAccepted, jev.ReasonThresholdMet, jev.AcceptanceVerifiabilityLabelNeedsMethod},
		{"needs both accepted", jev.AcceptanceVerifiabilityLabelNeedsMetricAndMethod, 0.90, nil, jev.OutcomeAccepted, jev.ReasonThresholdMet, jev.AcceptanceVerifiabilityLabelNeedsMetricAndMethod},
		{"not verifiable accepted as hint", jev.AcceptanceVerifiabilityLabelNotVerifiable, 0.91, nil, jev.OutcomeAccepted, jev.ReasonThresholdMet, jev.AcceptanceVerifiabilityLabelNotVerifiable},
		{"below threshold", jev.AcceptanceVerifiabilityLabelNeedsMetric, 0.79, nil, jev.OutcomeEscalated, jev.ReasonBelowThreshold, ""},
		{"insufficient evidence high probability", jev.AcceptanceVerifiabilityLabelInsufficientEvidence, 0.95, nil, jev.OutcomeEscalated, jev.ReasonInsufficientEvidence, ""},
		{"invalid response", "", 0, []byte(`{"model":"jev-1.16.0","answers":{"verifiability":{"type":"score"}}}`), jev.OutcomeFallback, jev.ReasonInvalidResponse, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == nil {
				body = dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", tc.choice, tc.top, 0.99)
			}
			srv, calls := newFollowupCaptureServer(t, http.StatusOK, body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "criterion excerpt")
			app.decideDeps.getenv = func(string) string { return "dg-test-key" }
			decideUseServer(app, srv)

			if code := app.Run([]string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			got := decodeDecideJSON(t, stdout)
			if got.Outcome != tc.wantOutcome || got.Reason != tc.wantReason || len(calls.all()) != 1 {
				t.Fatalf("output = %+v, calls=%d", got, len(calls.all()))
			}
			if tc.wantSugg == "" {
				if got.Suggestion != nil {
					t.Fatalf("suggestion should be nil: %v", got.Suggestion)
				}
			} else if got.Suggestion == nil || *got.Suggestion != tc.wantSugg {
				t.Fatalf("suggestion = %v, want %q", got.Suggestion, tc.wantSugg)
			}
			if !got.Audited || got.AuditID == "" || len(decideAuditFiles(t, root)) != 1 {
				t.Fatalf("request must be audited: %+v", got)
			}
			_, rec := followupReadAudit(t, root, got.AuditID)
			if rec.Pack != jev.AcceptanceVerifiabilityPack || rec.Outcome != got.Outcome || rec.Reason != got.Reason {
				t.Fatalf("audit record = %+v", rec)
			}
		})
	}
}

func TestDecideReviewFindingAndAcceptanceVerifiabilityTextOutput(t *testing.T) {
	t.Run("review-finding", func(t *testing.T) {
		body := dgReviewFindingBody(t, "jev-1.16.0",
			jev.ReviewFindingLabelMajor, jev.ReviewFindingLabelMechanicalFix, 0.90, 0.88, 0.12)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, _ := newDecideTestApp(t, decideEnabledConfig, "finding excerpt")
		app.decideDeps.getenv = func(string) string { return "dg-test-key" }
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "review-finding", "--text-file", "-"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
		}
		for _, want := range []string{
			"suggestions.severity: major",
			"suggestions.fix_kind: mechanical_fix",
			"answers.severity.confidence: 0.12",
			"answers.fix_kind.probabilities.design_decision:",
			"pack: review-finding@1",
			"audited: true",
		} {
			if !strings.Contains(stdout.String(), want) {
				t.Fatalf("text output missing %q:\n%s", want, stdout.String())
			}
		}
	})
	t.Run("acceptance-verifiability", func(t *testing.T) {
		body := dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", jev.AcceptanceVerifiabilityLabelNeedsMetric, 0.86, 0.30)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, _ := newDecideTestApp(t, decideEnabledConfig, "criterion excerpt")
		app.decideDeps.getenv = func(string) string { return "dg-test-key" }
		decideUseServer(app, srv)
		if code := app.Run([]string{"decide", "acceptance-verifiability", "--text-file", "-"}); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
		}
		for _, want := range []string{
			"outcome: accepted",
			"suggestion: needs_metric",
			"probabilities.needs_metric: 0.86",
			"probabilities.needs_metric_and_method:",
			"confidence: 0.3",
			"pack: acceptance-verifiability@1",
			"audited: true",
		} {
			if !strings.Contains(stdout.String(), want) {
				t.Fatalf("text output missing %q:\n%s", want, stdout.String())
			}
		}
	})
}

func TestDecideReviewFindingAndAcceptanceVerifiabilityInvalidInput(t *testing.T) {
	cases := []struct {
		name string
		args []string
		raw  []byte
	}{
		{"review-finding blank", []string{"decide", "review-finding", "--text-file", "-", "--json"}, []byte(" \n\t")},
		{"review-finding invalid utf8", []string{"decide", "review-finding", "--text-file", "-", "--json"}, []byte{0xff}},
		{"review-finding too large", []string{"decide", "review-finding", "--text-file", "-", "--json"}, bytes.Repeat([]byte("a"), decideMaxInputBytes+1)},
		{"acceptance blank", []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}, []byte(" \n\t")},
		{"acceptance invalid utf8", []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}, []byte{0xff}},
		{"acceptance too large", []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}, bytes.Repeat([]byte("a"), decideMaxInputBytes+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, stdout, _, root := newDecideTestApp(t, decideEnabledConfig, "")
			app.Stdin = bytes.NewReader(tc.raw)
			app.decideDeps.getenv = func(string) string { return "dg-test-key" }
			srv, calls := decideTestServer(t, http.StatusOK, nil)
			decideUseServer(app, srv)

			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			var got compatDecideOutput
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if got.Outcome != jev.OutcomeFallback || got.Reason != jev.ReasonInvalidInput || got.Audited || got.AuditID != "" {
				t.Fatalf("output = %+v", got)
			}
			if calls.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
				t.Fatal("invalid input made network request or audit")
			}
		})
	}
}

func TestDecideReviewFindingAndAcceptanceVerifiabilityDisabledAndMissingKey(t *testing.T) {
	commands := []struct {
		name string
		args []string
	}{
		{"review-finding", []string{"decide", "review-finding", "--text-file", "-", "--json"}},
		{"acceptance-verifiability", []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}},
	}
	for _, cmd := range commands {
		for _, mode := range []string{"disabled", "missing-key"} {
			t.Run(cmd.name+"/"+mode, func(t *testing.T) {
				cfg := ""
				wantReason := jev.ReasonDisabled
				if mode == "missing-key" {
					cfg = decideEnabledConfig
					wantReason = jev.ReasonMissingCredentials
				}
				app, stdout, _, root := newDecideTestApp(t, cfg, "excerpt")
				var envCalls atomic.Int32
				app.decideDeps.getenv = func(string) string {
					envCalls.Add(1)
					return ""
				}
				srv, callCount := decideTestServer(t, http.StatusOK, nil)
				decideUseServer(app, srv)

				if code := app.Run(cmd.args); code != 0 {
					t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
				}
				var got compatDecideOutput
				if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
					t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
				}
				if got.Outcome != jev.OutcomeFallback || got.Reason != wantReason || got.Audited || got.AuditID != "" {
					t.Fatalf("output = %+v", got)
				}
				if callCount.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
					t.Fatal("early fallback touched network or audit")
				}
				if mode == "disabled" && envCalls.Load() != 0 {
					t.Fatal("disabled config read credentials")
				}
			})
		}
	}
}
