package decisions

import (
	"encoding/json"
	"testing"
)

func followupChoiceAnswer(typ, choice string, confidence any, probs map[string]float64) map[string]any {
	return map[string]any{
		"type":          typ,
		"choice":        choice,
		"confidence":    confidence,
		"probabilities": probs,
	}
}

func followupResponse(model string, answers map[string]any) []byte {
	raw, err := json.Marshal(map[string]any{
		"model":   model,
		"answers": answers,
		"usage":   map[string]any{"input_tokens": 9},
	})
	if err != nil {
		panic(err)
	}
	return raw
}

func reviewRiskProbs(choice string, top float64) map[string]float64 {
	p := map[string]float64{}
	rest := (1 - top) / float64(len(ReviewRiskLabels())-1)
	for _, label := range ReviewRiskLabels() {
		if label == choice {
			p[label] = top
		} else {
			p[label] = rest
		}
	}
	return p
}

func reviewFocusProbs(choice string, top float64) map[string]float64 {
	p := map[string]float64{}
	rest := (1 - top) / float64(len(ReviewFocusLabels())-1)
	for _, label := range ReviewFocusLabels() {
		if label == choice {
			p[label] = top
		} else {
			p[label] = rest
		}
	}
	return p
}

func specConflictProbs(choice string, top float64) map[string]float64 {
	p := map[string]float64{}
	rest := (1 - top) / float64(len(SpecConflictLabels())-1)
	for _, label := range SpecConflictLabels() {
		if label == choice {
			p[label] = top
		} else {
			p[label] = rest
		}
	}
	return p
}

func reviewRiskResponse(model, risk, focus string, riskTop, focusTop, confidence float64) []byte {
	return followupResponse(model, map[string]any{
		ReviewRiskQuestionID:  followupChoiceAnswer("choice", risk, confidence, reviewRiskProbs(risk, riskTop)),
		ReviewFocusQuestionID: followupChoiceAnswer("choice", focus, confidence, reviewFocusProbs(focus, focusTop)),
	})
}

func TestEvaluateReviewRiskAcceptedBoundaryAndLowConfidence(t *testing.T) {
	raw := reviewRiskResponse("jev-1.16.0", ReviewRiskLabelLow, ReviewFocusLabelCorrectness, 0.80, 0.80, 0.01)
	ev := EvaluateReviewRiskResponse(raw, "jev-1.16.0", 0.80)
	if ev.Outcome != OutcomeAccepted || ev.Reason != ReasonThresholdMet {
		t.Fatalf("got %s/%s, want accepted/threshold_met", ev.Outcome, ev.Reason)
	}
	if len(ev.Suggestions) != 2 || ev.Suggestions[ReviewRiskQuestionID] != ReviewRiskLabelLow || ev.Suggestions[ReviewFocusQuestionID] != ReviewFocusLabelCorrectness {
		t.Fatalf("suggestions = %v", ev.Suggestions)
	}
	if len(ev.Answers) != 2 {
		t.Fatalf("answers = %v", ev.Answers)
	}
	for _, id := range []string{ReviewRiskQuestionID, ReviewFocusQuestionID} {
		answer := ev.Answers[id]
		if answer.Outcome != OutcomeAccepted || answer.Reason != ReasonThresholdMet || answer.Confidence == nil || *answer.Confidence != 0.01 || answer.Probabilities == nil {
			t.Fatalf("answer %s = %+v", id, answer)
		}
	}
	if ev.ModelReturned != "jev-1.16.0" || len(ev.Usage) == 0 {
		t.Fatalf("metadata missing: %+v", ev)
	}
}

func TestEvaluateReviewRiskBelowThresholdHasNoSuggestions(t *testing.T) {
	raw := reviewRiskResponse("jev-1.16.0", ReviewRiskLabelLow, ReviewFocusLabelTests, 0.90, 0.79, 0.99)
	ev := EvaluateReviewRiskResponse(raw, "jev-1.16.0", 0.80)
	if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonBelowThreshold {
		t.Fatalf("got %s/%s", ev.Outcome, ev.Reason)
	}
	if ev.Suggestions != nil {
		t.Fatalf("escalated must not expose half suggestions: %v", ev.Suggestions)
	}
	if ev.Answers[ReviewRiskQuestionID].Outcome != OutcomeAccepted || ev.Answers[ReviewFocusQuestionID].Outcome != OutcomeEscalated || ev.Answers[ReviewFocusQuestionID].Reason != ReasonBelowThreshold {
		t.Fatalf("per-answer diagnostics = %+v", ev.Answers)
	}
}

func TestEvaluateReviewRiskInsufficientEvidenceEscalatesDespiteHighProbability(t *testing.T) {
	raw := reviewRiskResponse("jev-1.16.0", ReviewRiskLabelInsufficientEvidence, ReviewFocusLabelSecurity, 0.95, 0.95, 0.99)
	ev := EvaluateReviewRiskResponse(raw, "jev-1.16.0", 0.80)
	if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonInsufficientEvidence || ev.Suggestions != nil {
		t.Fatalf("got %s/%s suggestions=%v", ev.Outcome, ev.Reason, ev.Suggestions)
	}
	if ev.Answers[ReviewRiskQuestionID].Reason != ReasonInsufficientEvidence || ev.Answers[ReviewFocusQuestionID].Outcome != OutcomeAccepted {
		t.Fatalf("per-answer diagnostics = %+v", ev.Answers)
	}
}

func TestEvaluateReviewRiskInvalidResponse(t *testing.T) {
	goodRisk := followupChoiceAnswer("choice", ReviewRiskLabelHigh, 0.9, reviewRiskProbs(ReviewRiskLabelHigh, 0.9))
	goodFocus := followupChoiceAnswer("choice", ReviewFocusLabelTests, 0.9, reviewFocusProbs(ReviewFocusLabelTests, 0.9))
	badFocusProbs := map[string]float64{"correctness": 0.9, "tests": 0.1, "compatibility": 0.05, "security": 0.05, "performance": 0.05, "maintainability": 0.05}
	cases := map[string][]byte{
		"not json":        []byte(`{`),
		"model mismatch":  reviewRiskResponse("jev-1.15.0", ReviewRiskLabelHigh, ReviewFocusLabelTests, 0.9, 0.9, 0.9),
		"missing answers": []byte(`{"model":"jev-1.16.0"}`),
		"missing focus":   followupResponse("jev-1.16.0", map[string]any{ReviewRiskQuestionID: goodRisk}),
		"missing risk":    followupResponse("jev-1.16.0", map[string]any{ReviewFocusQuestionID: goodFocus}),
		"extra label": followupResponse("jev-1.16.0", map[string]any{
			ReviewRiskQuestionID:  followupChoiceAnswer("choice", ReviewRiskLabelHigh, 0.9, map[string]float64{"high": 0.8, "low": 0.05, "medium": 0.05, "insufficient_evidence": 0.05, "other": 0.05}),
			ReviewFocusQuestionID: goodFocus,
		}),
		"bad sum": followupResponse("jev-1.16.0", map[string]any{ReviewRiskQuestionID: goodRisk, ReviewFocusQuestionID: followupChoiceAnswer("choice", ReviewFocusLabelTests, 0.9, badFocusProbs)}),
		"bad confidence": followupResponse("jev-1.16.0", map[string]any{
			ReviewRiskQuestionID:  followupChoiceAnswer("choice", ReviewRiskLabelHigh, 1.01, reviewRiskProbs(ReviewRiskLabelHigh, 0.9)),
			ReviewFocusQuestionID: goodFocus,
		}),
		"wrong type": followupResponse("jev-1.16.0", map[string]any{
			ReviewRiskQuestionID:  followupChoiceAnswer("score", ReviewRiskLabelHigh, 0.9, reviewRiskProbs(ReviewRiskLabelHigh, 0.9)),
			ReviewFocusQuestionID: goodFocus,
		}),
		"choice not max": followupResponse("jev-1.16.0", map[string]any{
			ReviewRiskQuestionID:  followupChoiceAnswer("choice", ReviewRiskLabelHigh, 0.9, reviewRiskProbs(ReviewRiskLabelLow, 0.9)),
			ReviewFocusQuestionID: goodFocus,
		}),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateReviewRiskResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse || ev.Suggestions != nil {
				t.Fatalf("got %s/%s suggestions=%v", ev.Outcome, ev.Reason, ev.Suggestions)
			}
		})
	}
}

func TestEvaluateSpecConflictSingleChoice(t *testing.T) {
	cases := []struct {
		name       string
		choice     string
		top        float64
		wantOut    string
		wantReason string
		wantSugg   string
	}{
		{"boundary contradiction", SpecConflictLabelContradiction, 0.80, OutcomeAccepted, ReasonThresholdMet, SpecConflictLabelContradiction},
		{"no issue accepted as hint", SpecConflictLabelNoIssue, 0.90, OutcomeAccepted, ReasonThresholdMet, SpecConflictLabelNoIssue},
		{"below threshold", SpecConflictLabelStaleStatement, 0.79, OutcomeEscalated, ReasonBelowThreshold, ""},
		{"high probability insufficient evidence", SpecConflictLabelInsufficientEvidence, 0.95, OutcomeEscalated, ReasonInsufficientEvidence, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := followupResponse("jev-1.16.0", map[string]any{
				SpecConflictQuestionID: followupChoiceAnswer("choice", tc.choice, 0.01, specConflictProbs(tc.choice, tc.top)),
			})
			ev := EvaluateSpecConflictResponse(raw, "jev-1.16.0", 0.80)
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
			if ev.Probabilities == nil || ev.Confidence == nil {
				t.Fatalf("valid answer should keep diagnostics: %+v", ev)
			}
		})
	}
}

func TestEvaluateSpecConflictInvalidResponse(t *testing.T) {
	valid := specConflictProbs(SpecConflictLabelTermDrift, 0.9)
	cases := map[string][]byte{
		"bad json":       []byte(`null`),
		"model mismatch": followupResponse("jev-1.15.0", map[string]any{SpecConflictQuestionID: followupChoiceAnswer("choice", SpecConflictLabelTermDrift, 0.9, valid)}),
		"missing answer": []byte(`{"model":"jev-1.16.0","answers":{}}`),
		"unknown label":  followupResponse("jev-1.16.0", map[string]any{SpecConflictQuestionID: followupChoiceAnswer("choice", "other", 0.9, valid)}),
		"bad type":       followupResponse("jev-1.16.0", map[string]any{SpecConflictQuestionID: followupChoiceAnswer("score", SpecConflictLabelTermDrift, 0.9, valid)}),
		"bad confidence": followupResponse("jev-1.16.0", map[string]any{SpecConflictQuestionID: followupChoiceAnswer("choice", SpecConflictLabelTermDrift, -0.1, valid)}),
		"bad sum":        followupResponse("jev-1.16.0", map[string]any{SpecConflictQuestionID: followupChoiceAnswer("choice", SpecConflictLabelTermDrift, 0.9, map[string]float64{"contradiction": 0.9, "stale_statement": 0.05, "term_drift": 0.05, "insufficient_evidence": 0.05, "no_issue": 0.05})}),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateSpecConflictResponse(raw, "jev-1.16.0", 0.80)
			if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse || ev.Suggestion != nil || ev.Probabilities != nil || ev.Confidence != nil {
				t.Fatalf("unexpected eval: %+v", ev)
			}
		})
	}
}
