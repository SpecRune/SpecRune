package decisions

import "testing"

func TestEvaluateProviderQualifiedModels(t *testing.T) {
	rawA := goodResponse("jev-1.14.0", "choice", RequestRouteLabelAnswer, 0.9, probsFor(RequestRouteLabelAnswer, 0.95, 0.025))
	for _, requested := range []string{"typesafe/jev-latest", "typesafe/jev-1.14.0"} {
		ev := EvaluateResponse(rawA, requested, 0.80, false)
		if ev.Outcome != OutcomeAccepted || ev.Reason != ReasonThresholdMet || ev.Suggestion == nil || *ev.Suggestion != RequestRouteLabelAnswer {
			t.Fatalf("request-route requested=%q: got %s/%s suggestion=%v", requested, ev.Outcome, ev.Reason, ev.Suggestion)
		}
		if ev.ModelReturned != "jev-1.14.0" {
			t.Fatalf("request-route requested=%q returned=%q", requested, ev.ModelReturned)
		}
	}

	rawB := reviewRiskResponse("jev-1.14.0", ReviewRiskLabelHigh, ReviewFocusLabelSecurity, 0.90, 0.85, 0.9)
	evB := EvaluateReviewRiskResponse(rawB, "typesafe/jev-latest", 0.80)
	if evB.Outcome != OutcomeAccepted || evB.Suggestions[ReviewRiskQuestionID] != ReviewRiskLabelHigh || evB.Suggestions[ReviewFocusQuestionID] != ReviewFocusLabelSecurity {
		t.Fatalf("review-risk alias: %+v", evB)
	}

	rawE := followupResponse("jev-1.14.0", map[string]any{
		SpecConflictQuestionID: followupChoiceAnswer("choice", SpecConflictLabelNoIssue, 0.9, specConflictProbs(SpecConflictLabelNoIssue, 0.95)),
	})
	evE := EvaluateSpecConflictResponse(rawE, "typesafe/jev-latest", 0.80)
	if evE.Outcome != OutcomeAccepted || evE.Suggestion == nil || *evE.Suggestion != SpecConflictLabelNoIssue {
		t.Fatalf("spec-conflict alias: %+v", evE)
	}
}

func TestEvaluateFixedModelStillRequiresSameVersion(t *testing.T) {
	raw := goodResponse("jev-1.15.0", "choice", RequestRouteLabelAnswer, 0.9, probsFor(RequestRouteLabelAnswer, 0.95, 0.025))
	for _, requested := range []string{"jev-1.16.0", "typesafe/jev-1.16.0"} {
		ev := EvaluateResponse(raw, requested, 0.80, false)
		if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse || ev.Suggestion != nil {
			t.Fatalf("requested=%q: got %s/%s", requested, ev.Outcome, ev.Reason)
		}
		if ev.ModelReturned != "jev-1.15.0" {
			t.Fatalf("model_returned = %q", ev.ModelReturned)
		}
	}
	for _, returned := range []string{"jev-latest", "typesafe/jev-latest", "jev-preview", "jev-1.14"} {
		raw := goodResponse(returned, "choice", RequestRouteLabelAnswer, 0.9, probsFor(RequestRouteLabelAnswer, 0.95, 0.025))
		ev := EvaluateResponse(raw, "typesafe/jev-latest", 0.80, false)
		if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse {
			t.Fatalf("alias returned=%q: got %s/%s", returned, ev.Outcome, ev.Reason)
		}
	}
}
