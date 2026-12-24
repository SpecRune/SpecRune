package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"specrune/internal/decisions"
)

type compatDecideOutput struct {
	Outcome     string            `json:"outcome"`
	Reason      string            `json:"reason"`
	Suggestion  *string           `json:"suggestion"`
	Suggestions map[string]string `json:"suggestions"`
	Audited     bool              `json:"audited"`
	AuditID     string            `json:"audit_id"`
	Model       string            `json:"model"`
	Pack        string            `json:"pack"`
}

func TestDecideProviderAliasWithoutAPIKey(t *testing.T) {
	bodyA := decideTestResponse("jev-1.14.0", decisions.RequestRouteLabelAnswer,
		map[string]float64{"answer": 0.95, "continue_task": 0.03, "new_task_or_brainstorm": 0.02}, 0.9)
	bodyB := followupMarshal(t, map[string]any{
		"model": "jev-1.14.0",
		"answers": map[string]any{
			decisions.ReviewRiskQuestionID:  followupChoice(decisions.ReviewRiskLabelHigh, followupProbs(decisions.ReviewRiskLabels(), decisions.ReviewRiskLabelHigh, 0.90), 0.9),
			decisions.ReviewFocusQuestionID: followupChoice(decisions.ReviewFocusLabelSecurity, followupProbs(decisions.ReviewFocusLabels(), decisions.ReviewFocusLabelSecurity, 0.85), 0.9),
		},
	})
	bodyE := followupMarshal(t, map[string]any{
		"model": "jev-1.14.0",
		"answers": map[string]any{
			decisions.SpecConflictQuestionID: followupChoice(decisions.SpecConflictLabelNoIssue, followupProbs(decisions.SpecConflictLabels(), decisions.SpecConflictLabelNoIssue, 0.95), 0.9),
		},
	})
	bodyD := dgReviewFindingBody(t, "jev-1.14.0",
		decisions.ReviewFindingLabelMajor, decisions.ReviewFindingLabelMechanicalFix, 0.90, 0.85, 0.9)
	bodyG := dgAcceptanceVerifiabilityBody(t, "jev-1.14.0", decisions.AcceptanceVerifiabilityLabelNeedsMethod, 0.90, 0.9)
	tests := []struct {
		name            string
		args            []string
		body            []byte
		wantPack        string
		wantSuggestion  string
		wantSuggestions map[string]string
	}{
		{
			name:           "request-route",
			args:           []string{"decide", "request-route", "--text-file", "-", "--json"},
			body:           bodyA,
			wantPack:       decisions.RequestRoutePack,
			wantSuggestion: decisions.RequestRouteLabelAnswer,
		},
		{
			name:     "review-risk",
			args:     []string{"decide", "review-risk", "--text-file", "-", "--json"},
			body:     bodyB,
			wantPack: decisions.ReviewRiskPack,
			wantSuggestions: map[string]string{
				decisions.ReviewRiskQuestionID:  decisions.ReviewRiskLabelHigh,
				decisions.ReviewFocusQuestionID: decisions.ReviewFocusLabelSecurity,
			},
		},
		{
			name:     "review-finding",
			args:     []string{"decide", "review-finding", "--text-file", "-", "--json"},
			body:     bodyD,
			wantPack: decisions.ReviewFindingPack,
			wantSuggestions: map[string]string{
				decisions.ReviewFindingSeverityQuestionID: decisions.ReviewFindingLabelMajor,
				decisions.ReviewFindingFixKindQuestionID:  decisions.ReviewFindingLabelMechanicalFix,
			},
		},
		{
			name:           "spec-conflict",
			args:           []string{"decide", "spec-conflict", "--left-file", "left.txt", "--right-file", "right.txt", "--json"},
			body:           bodyE,
			wantPack:       decisions.SpecConflictPack,
			wantSuggestion: decisions.SpecConflictLabelNoIssue,
		},
		{
			name:           "acceptance-verifiability",
			args:           []string{"decide", "acceptance-verifiability", "--text-file", "-", "--json"},
			body:           bodyG,
			wantPack:       decisions.AcceptanceVerifiabilityPack,
			wantSuggestion: decisions.AcceptanceVerifiabilityLabelNeedsMethod,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var gotPath, gotAuth, gotModel string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
				var payload struct {
					Model string `json:"model"`
				}
				_ = json.NewDecoder(r.Body).Decode(&payload)
				gotModel = payload.Model
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(tc.body)
			}))
			t.Cleanup(srv.Close)

			cfg := "decisions:\n  enabled: true\n  model: typesafe/jev-latest\n  base_url: " + srv.URL + "/v1\n  api_key_required: false\n"
			app, stdout, _, root := newDecideTestApp(t, cfg, "hello")
			if err := os.WriteFile(filepath.Join(root, "left.txt"), []byte("left excerpt"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "right.txt"), []byte("right excerpt"), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TYPESAFE_API_KEY", "legacy-env-key")

			if code := app.Run(tc.args); code != 0 {
				t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
			}
			var got compatDecideOutput
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
			}
			if got.Outcome != decisions.OutcomeAccepted || got.Reason != decisions.ReasonThresholdMet || !got.Audited || got.AuditID == "" {
				t.Fatalf("output = %+v", got)
			}
			if got.Model != "typesafe/jev-latest" || got.Pack != tc.wantPack {
				t.Fatalf("metadata = %+v", got)
			}
			if tc.wantSuggestions != nil {
				if len(got.Suggestions) != len(tc.wantSuggestions) {
					t.Fatalf("suggestions = %v", got.Suggestions)
				}
				for id, want := range tc.wantSuggestions {
					if got.Suggestions[id] != want {
						t.Fatalf("suggestions[%s] = %q, want %q", id, got.Suggestions[id], want)
					}
				}
			} else if got.Suggestion == nil || *got.Suggestion != tc.wantSuggestion {
				t.Fatalf("suggestion = %v, want %q", got.Suggestion, tc.wantSuggestion)
			}
			if calls.Load() != 1 {
				t.Fatalf("calls=%d, want 1", calls.Load())
			}
			if gotPath != "/v1/systemone" || gotAuth != "" || gotModel != "typesafe/jev-latest" {
				t.Fatalf("request path=%q auth=%q model=%q", gotPath, gotAuth, gotModel)
			}
			_, rec := followupReadAudit(t, root, got.AuditID)
			if rec.ModelRequested != "typesafe/jev-latest" || rec.ModelReturned != "jev-1.14.0" {
				t.Fatalf("audit models = requested %q returned %q", rec.ModelRequested, rec.ModelReturned)
			}
		})
	}
}

func TestDecideOptionalAPIKeyFromConfigStillSendsWhenPresent(t *testing.T) {
	body := decideTestResponse("jev-1.16.0", decisions.RequestRouteLabelAnswer,
		map[string]float64{"answer": 0.95, "continue_task": 0.03, "new_task_or_brainstorm": 0.02}, 0.9)
	var calls atomic.Int32
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	cfg := "decisions:\n  enabled: true\n  base_url: " + srv.URL + "\n  api_key: optional-key\n  api_key_required: false\n"
	app, stdout, _, _ := newDecideTestApp(t, cfg, "hello")
	t.Setenv("TYPESAFE_API_KEY", "legacy-env-key")
	if code := app.Run([]string{"decide", "request-route", "--text-file", "-", "--json"}); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, app.Stderr.(*bytes.Buffer).String())
	}
	var got compatDecideOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Outcome != decisions.OutcomeAccepted || calls.Load() != 1 || gotAuth != "Bearer optional-key" {
		t.Fatalf("outcome=%q calls=%d auth=%q", got.Outcome, calls.Load(), gotAuth)
	}
}
