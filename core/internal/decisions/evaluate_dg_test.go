package decisions

import (
	"encoding/json"
	"testing"
)

func dgProbs(labels []string, choice string, top float64) map[string]float64 {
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

func dgResponse(t *testing.T, model string, answers map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"model":   model,
		"answers": answers,
		"usage":   map[string]any{"input_tokens": 11, "output_tokens": 7},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func dgReviewFindingResponse(t *testing.T, model, severity, fixKind string, severityTop, fixTop, confidence float64) []byte {
	t.Helper()
	return dgResponse(t, model, map[string]any{
		ReviewFindingSeverityQuestionID: followupChoiceAnswer("choice", severity, confidence, dgProbs(ReviewFindingSeverityLabels(), severity, severityTop)),
		ReviewFindingFixKindQuestionID:  followupChoiceAnswer("choice", fixKind, confidence, dgProbs(ReviewFindingFixKindLabels(), fixKind, fixTop)),
	})
}

func dgAcceptanceResponse(t *testing.T, model, choice string, top, confidence float64) []byte {
	t.Helper()
	return dgResponse(t, model, map[string]any{
		AcceptanceVerifiabilityQuestionID: followupChoiceAnswer("choice", choice, confidence, dgProbs(AcceptanceVerifiabilityLabels(), choice, top)),
	})
}

func TestEvaluateReviewFindingAcceptedBoundaryAndLowConfidence(t *testing.T) {
	raw := dgReviewFindingResponse(t, "jev-1.16.0",
		ReviewFindingLabelMajor, ReviewFindingLabelMechanicalFix, 0.80, 0.80, 0.01)
	ev := EvaluateReviewFindingResponse(raw, "jev-1.16.0", 0.80)
	if ev.Outcome != OutcomeAccepted || ev.Reason != ReasonThresholdMet {
		t.Fatalf("got %s/%s, want accepted/threshold_met", ev.Outcome, ev.Reason)
	}
	if len(ev.Suggestions) != 2 ||
		ev.Suggestions[ReviewFindingSeverityQuestionID] != ReviewFindingLabelMajor ||
		ev.Suggestions[ReviewFindingFixKindQuestionID] != ReviewFindingLabelMechanicalFix {
		t.Fatalf("suggestions = %v", ev.Suggestions)
	}
	if len(ev.Answers) != 2 {
		t.Fatalf("answers = %v", ev.Answers)
	}
	for _, id := range []string{ReviewFindingSeverityQuestionID, ReviewFindingFixKindQuestionID} {
		answer := ev.Answers[id]
		if answer.Outcome != OutcomeAccepted || answer.Reason != ReasonThresholdMet ||
			answer.Confidence == nil || *answer.Confidence != 0.01 || answer.Probabilities == nil {
			t.Fatalf("answer %s = %+v", id, answer)
		}
	}
	if ev.ModelReturned != "jev-1.16.0" || len(ev.Usage) == 0 {
		t.Fatalf("metadata missing: %+v", ev)
	}
}

func TestEvaluateReviewFindingBelowThresholdHasNoSuggestions(t *testing.T) {
	raw := dgReviewFindingResponse(t, "jev-1.16.0",
		ReviewFindingLabelBlocker, ReviewFindingLabelDesignDecision, 0.90, 0.79, 0.99)
	ev := EvaluateReviewFindingResponse(raw, "jev-1.16.0", 0.80)
	if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonBelowThreshold {
		t.Fatalf("got %s/%s", ev.Outcome, ev.Reason)
	}
	if ev.Suggestions != nil {
		t.Fatalf("escalated must not expose partial suggestions: %v", ev.Suggestions)
	}
	if ev.Answers[ReviewFindingSeverityQuestionID].Outcome != OutcomeAccepted ||
		ev.Answers[ReviewFindingFixKindQuestionID].Outcome != OutcomeEscalated ||
		ev.Answers[ReviewFindingFixKindQuestionID].Reason != ReasonBelowThreshold {
		t.Fatalf("per-answer diagnostics = %+v", ev.Answers)
	}
}

func TestEvaluateReviewFindingInsufficientEvidenceOnEitherQuestionEscalates(t *testing.T) {
	cases := []struct {
		name     string
		severity string
		fixKind  string
	}{
		{"severity insufficient", ReviewFindingLabelInsufficientEvidence, ReviewFindingLabelMechanicalFix},
		{"fix kind insufficient", ReviewFindingLabelBlocker, ReviewFindingLabelInsufficientEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := dgReviewFindingResponse(t, "jev-1.16.0", tc.severity, tc.fixKind, 0.95, 0.96, 0.99)
			ev := EvaluateReviewFindingResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonInsufficientEvidence || ev.Suggestions != nil {
				t.Fatalf("got %s/%s suggestions=%v", ev.Outcome, ev.Reason, ev.Suggestions)
			}
			if len(ev.Answers) != 2 {
				t.Fatalf("diagnostics should be retained: %+v", ev.Answers)
			}
		})
	}
}

func TestEvaluateReviewFindingProviderAlias(t *testing.T) {
	raw := dgReviewFindingResponse(t, "jev-1.14.0",
		ReviewFindingLabelMinor, ReviewFindingLabelMechanicalFix, 0.85, 0.85, 0.5)
	ev := EvaluateReviewFindingResponse(raw, "typesafe/jev-latest", 0.80)
	if ev.Outcome != OutcomeAccepted || ev.Reason != ReasonThresholdMet || ev.ModelReturned != "jev-1.14.0" {
		t.Fatalf("unexpected eval: %+v", ev)
	}
}

func TestEvaluateReviewFindingInvalidResponse(t *testing.T) {
	goodSeverity := followupChoiceAnswer("choice", ReviewFindingLabelBlocker, 0.9, dgProbs(ReviewFindingSeverityLabels(), ReviewFindingLabelBlocker, 0.9))
	goodFix := followupChoiceAnswer("choice", ReviewFindingLabelDesignDecision, 0.9, dgProbs(ReviewFindingFixKindLabels(), ReviewFindingLabelDesignDecision, 0.9))
	badProbs := map[string]float64{
		"blocker": 0.9, "major": 0.05, "minor": 0.05, "nit": 0.05, "insufficient_evidence": 0.05,
	}
	cases := map[string][]byte{
		"not json":        []byte(`{`),
		"model mismatch":  dgReviewFindingResponse(t, "jev-1.15.0", ReviewFindingLabelBlocker, ReviewFindingLabelDesignDecision, 0.9, 0.9, 0.9),
		"missing answers": []byte(`{"model":"jev-1.16.0"}`),
		"missing severity": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingFixKindQuestionID: goodFix,
		}),
		"missing fix kind": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingSeverityQuestionID: goodSeverity,
		}),
		"severity wrong label": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingSeverityQuestionID: followupChoiceAnswer("choice", ReviewFindingLabelMechanicalFix, 0.9, dgProbs(ReviewFindingSeverityLabels(), ReviewFindingLabelMechanicalFix, 0.9)),
			ReviewFindingFixKindQuestionID:  goodFix,
		}),
		"bad sum": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingSeverityQuestionID: followupChoiceAnswer("choice", ReviewFindingLabelBlocker, 0.9, badProbs),
			ReviewFindingFixKindQuestionID:  goodFix,
		}),
		"bad confidence": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingSeverityQuestionID: followupChoiceAnswer("choice", ReviewFindingLabelBlocker, 1.01, dgProbs(ReviewFindingSeverityLabels(), ReviewFindingLabelBlocker, 0.9)),
			ReviewFindingFixKindQuestionID:  goodFix,
		}),
		"wrong type": dgResponse(t, "jev-1.16.0", map[string]any{
			ReviewFindingSeverityQuestionID: followupChoiceAnswer("score", ReviewFindingLabelBlocker, 0.9, dgProbs(ReviewFindingSeverityLabels(), ReviewFindingLabelBlocker, 0.9)),
			ReviewFindingFixKindQuestionID:  goodFix,
		}),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateReviewFindingResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse || ev.Suggestions != nil {
				t.Fatalf("got %s/%s suggestions=%v", ev.Outcome, ev.Reason, ev.Suggestions)
			}
		})
	}
}

func TestEvaluateAcceptanceVerifiabilitySingleChoice(t *testing.T) {
	cases := []struct {
		name       string
		choice     string
		top        float64
		wantOut    string
		wantReason string
		wantSugg   string
	}{
		{"boundary verifiable", AcceptanceVerifiabilityLabelVerifiable, 0.80, OutcomeAccepted, ReasonThresholdMet, AcceptanceVerifiabilityLabelVerifiable},
		{"needs metric accepted as hint", AcceptanceVerifiabilityLabelNeedsMetric, 0.85, OutcomeAccepted, ReasonThresholdMet, AcceptanceVerifiabilityLabelNeedsMetric},
		{"needs both accepted as hint", AcceptanceVerifiabilityLabelNeedsMetricAndMethod, 0.90, OutcomeAccepted, ReasonThresholdMet, AcceptanceVerifiabilityLabelNeedsMetricAndMethod},
		{"not verifiable accepted as hint", AcceptanceVerifiabilityLabelNotVerifiable, 0.91, OutcomeAccepted, ReasonThresholdMet, AcceptanceVerifiabilityLabelNotVerifiable},
		{"below threshold", AcceptanceVerifiabilityLabelNeedsMethod, 0.79, OutcomeEscalated, ReasonBelowThreshold, ""},
		{"high probability insufficient evidence", AcceptanceVerifiabilityLabelInsufficientEvidence, 0.95, OutcomeEscalated, ReasonInsufficientEvidence, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := dgAcceptanceResponse(t, "jev-1.16.0", tc.choice, tc.top, 0.01)
			ev := EvaluateAcceptanceVerifiabilityResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != tc.wantOut || ev.Reason != tc.wantReason {
				t.Fatalf("got %s/%s, want %s/%s", ev.Outcome, ev.Reason, tc.wantOut, tc.wantReason)
			}
			if tc.wantSugg == "" {
				if ev.Suggestion != nil {
					t.Fatalf("suggestion should be nil, got %q", *ev.Suggestion)
				}
			} else if ev.Suggestion == nil || *ev.Suggestion != tc.wantSugg {
				t.Fatalf("suggestion = %v, want %q", ev.Suggestion, tc.wantSugg)
			}
			if ev.Probabilities == nil || ev.Confidence == nil || *ev.Confidence != 0.01 {
				t.Fatalf("valid answer should keep diagnostics: %+v", ev)
			}
		})
	}
}

func TestEvaluateAcceptanceVerifiabilityInvalidResponse(t *testing.T) {
	valid := dgProbs(AcceptanceVerifiabilityLabels(), AcceptanceVerifiabilityLabelVerifiable, 0.9)
	badSum := map[string]float64{
		"verifiable": 0.9, "needs_metric": 0.1, "needs_method": 0.1,
		"needs_metric_and_method": 0.1, "not_verifiable": 0.1, "insufficient_evidence": 0.1,
	}
	cases := map[string][]byte{
		"bad json":       []byte(`null`),
		"model mismatch": dgAcceptanceResponse(t, "jev-1.15.0", AcceptanceVerifiabilityLabelVerifiable, 0.9, 0.9),
		"missing answer": []byte(`{"model":"jev-1.16.0","answers":{}}`),
		"unknown label":  dgAcceptanceResponse(t, "jev-1.16.0", "looks_fine", 0.9, 0.9),
		"bad type": dgResponse(t, "jev-1.16.0", map[string]any{
			AcceptanceVerifiabilityQuestionID: followupChoiceAnswer("score", AcceptanceVerifiabilityLabelVerifiable, 0.9, valid),
		}),
		"bad confidence": dgAcceptanceResponse(t, "jev-1.16.0", AcceptanceVerifiabilityLabelVerifiable, 0.9, -0.1),
		"bad sum": dgResponse(t, "jev-1.16.0", map[string]any{
			AcceptanceVerifiabilityQuestionID: followupChoiceAnswer("choice", AcceptanceVerifiabilityLabelVerifiable, 0.9, badSum),
		}),
		"choice not max": dgResponse(t, "jev-1.16.0", map[string]any{
			AcceptanceVerifiabilityQuestionID: followupChoiceAnswer("choice", AcceptanceVerifiabilityLabelVerifiable, 0.9, dgProbs(AcceptanceVerifiabilityLabels(), AcceptanceVerifiabilityLabelNotVerifiable, 0.9)),
		}),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateAcceptanceVerifiabilityResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse ||
				ev.Suggestion != nil || ev.Probabilities != nil || ev.Confidence != nil {
				t.Fatalf("unexpected eval: %+v", ev)
			}
		})
	}
}
