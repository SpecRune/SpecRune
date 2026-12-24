package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"specrune/internal/decisions"
)

func dgReviewFindingBody(t *testing.T, model, severity, fixKind string, severityTop, fixTop, confidence float64) []byte {
	t.Helper()
	return followupMarshal(t, map[string]any{
		"model": model,
		"answers": map[string]any{
			decisions.ReviewFindingSeverityQuestionID: followupChoice(severity, followupProbs(decisions.ReviewFindingSeverityLabels(), severity, severityTop), confidence),
			decisions.ReviewFindingFixKindQuestionID:  followupChoice(fixKind, followupProbs(decisions.ReviewFindingFixKindLabels(), fixKind, fixTop), confidence),
		},
		"usage": map[string]any{"input_tokens": 8},
	})
}

func dgAcceptanceVerifiabilityBody(t *testing.T, model, choice string, top, confidence float64) []byte {
	t.Helper()
	return followupMarshal(t, map[string]any{
		"model": model,
		"answers": map[string]any{
			decisions.AcceptanceVerifiabilityQuestionID: followupChoice(choice, followupProbs(decisions.AcceptanceVerifiabilityLabels(), choice, top), confidence),
		},
		"usage": map[string]any{"input_tokens": 8},
	})
}

func TestDecideReviewFindingAcceptedWithAuditAndRequestShape(t *testing.T) {
	text := "PRIVATE_FINDING_MARKER_73\nabort() called unconditionally on nil config"
	body := dgReviewFindingBody(t, "jev-1.16.0",
		decisions.ReviewFindingLabelMajor, decisions.ReviewFindingLabelMechanicalFix, 0.86, 0.84, 0.05)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	cfg := decideEnabledConfig + "  api_key: dg-test-key\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, text)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "review-finding", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeFollowupReviewRiskJSON(t, stdout)
	if got.Outcome != decisions.OutcomeAccepted || got.Reason != decisions.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != decisions.ReviewFindingPack || got.Model != "jev-1.16.0" || got.Threshold != 0.80 {
		t.Fatalf("metadata = %+v", got)
	}
	if len(got.Suggestions) != 2 ||
		got.Suggestions[decisions.ReviewFindingSeverityQuestionID] != decisions.ReviewFindingLabelMajor ||
		got.Suggestions[decisions.ReviewFindingFixKindQuestionID] != decisions.ReviewFindingLabelMechanicalFix {
		t.Fatalf("suggestions = %v", got.Suggestions)
	}
	if len(got.Answers) != 2 ||
		got.Answers[decisions.ReviewFindingSeverityQuestionID].Outcome != decisions.OutcomeAccepted ||
		got.Answers[decisions.ReviewFindingFixKindQuestionID].Outcome != decisions.OutcomeAccepted {
		t.Fatalf("answers = %+v", got.Answers)
	}
	if got.Answers[decisions.ReviewFindingSeverityQuestionID].Confidence == nil ||
		*got.Answers[decisions.ReviewFindingSeverityQuestionID].Confidence != 0.05 {
		t.Fatalf("severity confidence = %+v", got.Answers[decisions.ReviewFindingSeverityQuestionID])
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
		questions[decisions.ReviewFindingSeverityQuestionID].Type != "choice" ||
		len(questions[decisions.ReviewFindingSeverityQuestionID].Criteria) != 5 ||
		questions[decisions.ReviewFindingFixKindQuestionID].Type != "choice" ||
		len(questions[decisions.ReviewFindingFixKindQuestionID].Criteria) != 3 {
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
	if rec.Pack != decisions.ReviewFindingPack || rec.Outcome != decisions.OutcomeAccepted || rec.Reason != decisions.ReasonThresholdMet {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Suggestion != nil || len(rec.Suggestions) != 2 || len(rec.Answers) != 2 {
		t.Fatalf("audit decision fields = %+v", rec)
	}
	if rec.Input != decisions.InputDigest([]byte(text)) || rec.Inputs != nil {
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
			body:         dgReviewFindingBody(t, "jev-1.16.0", decisions.ReviewFindingLabelBlocker, decisions.ReviewFindingLabelDesignDecision, 0.90, 0.79, 0.99),
			wantOutcome:  decisions.OutcomeEscalated,
			wantReason:   decisions.ReasonBelowThreshold,
			wantSeverity: decisions.OutcomeAccepted,
			wantFix:      decisions.OutcomeEscalated,
		},
		{
			name:         "severity insufficient evidence",
			body:         dgReviewFindingBody(t, "jev-1.16.0", decisions.ReviewFindingLabelInsufficientEvidence, decisions.ReviewFindingLabelMechanicalFix, 0.95, 0.90, 0.99),
			wantOutcome:  decisions.OutcomeEscalated,
			wantReason:   decisions.ReasonInsufficientEvidence,
			wantSeverity: decisions.OutcomeEscalated,
			wantFix:      decisions.OutcomeAccepted,
		},
		{
			name:         "fix kind insufficient evidence",
			body:         dgReviewFindingBody(t, "jev-1.16.0", decisions.ReviewFindingLabelMajor, decisions.ReviewFindingLabelInsufficientEvidence, 0.92, 0.93, 0.99),
			wantOutcome:  decisions.OutcomeEscalated,
			wantReason:   decisions.ReasonInsufficientEvidence,
			wantSeverity: decisions.OutcomeAccepted,
			wantFix:      decisions.OutcomeEscalated,
		},
		{
			name:        "invalid response",
			body:        []byte(`{"model":"jev-1.16.0","answers":{"severity":{"type":"score"}}}`),
			wantOutcome: decisions.OutcomeFallback,
			wantReason:  decisions.ReasonInvalidResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := newFollowupCaptureServer(t, http.StatusOK, tc.body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "finding excerpt")
			decideUseServer(app, srv)

			if code := app.Run([]string{"decide", "review-finding", "--text-file", "-", "--json"}); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			got := decodeFollowupReviewRiskJSON(t, stdout)
			if got.Outcome != tc.wantOutcome || got.Reason != tc.wantReason || len(calls.all()) != 1 {
				t.Fatalf("output = %+v, calls=%d", got, len(calls.all()))
			}
			if got.Outcome != decisions.OutcomeAccepted && got.Suggestions != nil {
				t.Fatalf("non-accepted output exposed suggestions: %v", got.Suggestions)
			}
			if tc.wantSeverity != "" {
				if got.Answers[decisions.ReviewFindingSeverityQuestionID].Outcome != tc.wantSeverity ||
					got.Answers[decisions.ReviewFindingFixKindQuestionID].Outcome != tc.wantFix {
					t.Fatalf("answers = %+v", got.Answers)
				}
			}
			if !got.Audited || got.AuditID == "" || len(decideAuditFiles(t, root)) != 1 {
				t.Fatalf("request must be audited: %+v", got)
			}
			_, rec := followupReadAudit(t, root, got.AuditID)
			if rec.Pack != decisions.ReviewFindingPack || rec.Outcome != got.Outcome || rec.Reason != got.Reason || rec.Suggestions != nil {
				t.Fatalf("audit record = %+v", rec)
			}
		})
	}
}

func TestDecideAcceptanceVerifiabilityAcceptedWithAuditAndRequestShape(t *testing.T) {
	text := "PRIVATE_CRITERION_MARKER_17\nUpload completes without errors."
	body := dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", decisions.AcceptanceVerifiabilityLabelNeedsMetric, 0.86, 0.42)
	srv, requests := newFollowupCaptureServer(t, http.StatusOK, body)
	cfg := decideEnabledConfig + "  api_key: dg-test-key\n"
	app, stdout, _, root := newDecideTestApp(t, cfg, text)
	decideUseServer(app, srv)

	if code := app.Run([]string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	got := decodeDecideJSON(t, stdout)
	if got.Outcome != decisions.OutcomeAccepted || got.Reason != decisions.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
		t.Fatalf("output = %+v", got)
	}
	if got.Pack != decisions.AcceptanceVerifiabilityPack || got.Model != "jev-1.16.0" || got.Threshold != 0.80 {
		t.Fatalf("metadata = %+v", got)
	}
	if got.Suggestion == nil || *got.Suggestion != decisions.AcceptanceVerifiabilityLabelNeedsMetric {
		t.Fatalf("suggestion = %v", got.Suggestion)
	}
	if got.Probabilities[decisions.AcceptanceVerifiabilityLabelNeedsMetric] != 0.86 ||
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
		questions[decisions.AcceptanceVerifiabilityQuestionID].Type != "choice" ||
		len(questions[decisions.AcceptanceVerifiabilityQuestionID].Criteria) != 6 {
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
	if rec.Pack != decisions.AcceptanceVerifiabilityPack || rec.Outcome != decisions.OutcomeAccepted || rec.Reason != decisions.ReasonThresholdMet {
		t.Fatalf("audit record = %+v", rec)
	}
	if rec.Suggestion == nil || *rec.Suggestion != decisions.AcceptanceVerifiabilityLabelNeedsMetric || rec.Probabilities == nil || rec.Confidence == nil {
		t.Fatalf("audit decision fields = %+v", rec)
	}
	if rec.Input != decisions.InputDigest([]byte(text)) || rec.Inputs != nil {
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
		{"boundary accepted", decisions.AcceptanceVerifiabilityLabelVerifiable, 0.80, nil, decisions.OutcomeAccepted, decisions.ReasonThresholdMet, decisions.AcceptanceVerifiabilityLabelVerifiable},
		{"needs method accepted", decisions.AcceptanceVerifiabilityLabelNeedsMethod, 0.85, nil, decisions.OutcomeAccepted, decisions.ReasonThresholdMet, decisions.AcceptanceVerifiabilityLabelNeedsMethod},
		{"needs both accepted", decisions.AcceptanceVerifiabilityLabelNeedsMetricAndMethod, 0.90, nil, decisions.OutcomeAccepted, decisions.ReasonThresholdMet, decisions.AcceptanceVerifiabilityLabelNeedsMetricAndMethod},
		{"not verifiable accepted as hint", decisions.AcceptanceVerifiabilityLabelNotVerifiable, 0.91, nil, decisions.OutcomeAccepted, decisions.ReasonThresholdMet, decisions.AcceptanceVerifiabilityLabelNotVerifiable},
		{"below threshold", decisions.AcceptanceVerifiabilityLabelNeedsMetric, 0.79, nil, decisions.OutcomeEscalated, decisions.ReasonBelowThreshold, ""},
		{"insufficient evidence high probability", decisions.AcceptanceVerifiabilityLabelInsufficientEvidence, 0.95, nil, decisions.OutcomeEscalated, decisions.ReasonInsufficientEvidence, ""},
		{"invalid response", "", 0, []byte(`{"model":"jev-1.16.0","answers":{"verifiability":{"type":"score"}}}`), decisions.OutcomeFallback, decisions.ReasonInvalidResponse, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == nil {
				body = dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", tc.choice, tc.top, 0.99)
			}
			srv, calls := newFollowupCaptureServer(t, http.StatusOK, body)
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "criterion excerpt")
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
			if rec.Pack != decisions.AcceptanceVerifiabilityPack || rec.Outcome != got.Outcome || rec.Reason != got.Reason {
				t.Fatalf("audit record = %+v", rec)
			}
		})
	}
}

func TestDecideReviewFindingAndAcceptanceVerifiabilityTextOutput(t *testing.T) {
	t.Run("review-finding", func(t *testing.T) {
		body := dgReviewFindingBody(t, "jev-1.16.0",
			decisions.ReviewFindingLabelMajor, decisions.ReviewFindingLabelMechanicalFix, 0.90, 0.88, 0.12)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, _ := newDecideTestApp(t, decideEnabledWithKeyConfig, "finding excerpt")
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
		body := dgAcceptanceVerifiabilityBody(t, "jev-1.16.0", decisions.AcceptanceVerifiabilityLabelNeedsMetric, 0.86, 0.30)
		srv, _ := newFollowupCaptureServer(t, http.StatusOK, body)
		app, stdout, _, _ := newDecideTestApp(t, decideEnabledWithKeyConfig, "criterion excerpt")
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
			app, stdout, _, root := newDecideTestApp(t, decideEnabledWithKeyConfig, "")
			app.Stdin = bytes.NewReader(tc.raw)
			srv, calls := decideTestServer(t, http.StatusOK, nil)
			decideUseServer(app, srv)

			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			var got compatDecideOutput
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if got.Outcome != decisions.OutcomeFallback || got.Reason != decisions.ReasonInvalidInput || got.Audited || got.AuditID != "" {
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
				wantReason := decisions.ReasonDisabled
				if mode == "missing-key" {
					cfg = decideEnabledConfig
					wantReason = decisions.ReasonMissingCredentials
				}
				app, stdout, _, root := newDecideTestApp(t, cfg, "excerpt")
				t.Setenv("TYPESAFE_API_KEY", "legacy-env-key")
				srv, callCount := decideTestServer(t, http.StatusOK, nil)
				decideUseServer(app, srv)

				if code := app.Run(cmd.args); code != 0 {
					t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
				}
				var got compatDecideOutput
				if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
					t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
				}
				if got.Outcome != decisions.OutcomeFallback || got.Reason != wantReason || got.Audited || got.AuditID != "" {
					t.Fatalf("output = %+v", got)
				}
				if callCount.Load() != 0 || len(decideAuditFiles(t, root)) != 0 {
					t.Fatal("early fallback touched network or audit")
				}
			})
		}
	}
}
