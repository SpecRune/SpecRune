package decisions

import (
	"encoding/json"
	"math"
	"testing"
)

func goodResponse(model, answerType, choice string, confidence float64, probs map[string]float64) []byte {
	b, _ := json.Marshal(map[string]any{
		"model": model,
		"answers": map[string]any{
			"request_route": map[string]any{
				"type":          answerType,
				"choice":        choice,
				"confidence":    confidence,
				"probabilities": probs,
			},
		},
		"usage": map[string]any{"input_tokens": 12},
	})
	return b
}

func probsFor(choice string, top, rest float64) map[string]float64 {
	p := map[string]float64{}
	for _, label := range RequestRouteLabels() {
		if label == choice {
			p[label] = top
		} else {
			p[label] = rest
		}
	}
	return p
}

func TestEvaluateResponseAcceptedBoundary(t *testing.T) {
	raw := goodResponse("jev-1.16.0", "choice", "answer", 0.01, probsFor("answer", 0.80, 0.10))
	ev := EvaluateResponse(raw, "jev-1.16.0", 0.80, false)
	if ev.Outcome != OutcomeAccepted || ev.Reason != ReasonThresholdMet {
		t.Fatalf("got %s/%s, want accepted/threshold_met", ev.Outcome, ev.Reason)
	}
	if ev.Suggestion == nil || *ev.Suggestion != "answer" {
		t.Fatalf("suggestion = %v", ev.Suggestion)
	}
	if ev.Confidence == nil || *ev.Confidence != 0.01 {
		t.Fatalf("low confidence must still be recorded: %v", ev.Confidence)
	}
	if ev.ModelReturned != "jev-1.16.0" || ev.Probabilities["answer"] != 0.80 {
		t.Fatalf("unexpected eval: %+v", ev)
	}
	if len(ev.Usage) == 0 {
		t.Fatal("usage should be recorded")
	}
}

func TestEvaluateResponseLowConfidenceDoesNotBlockHighTop(t *testing.T) {
	raw := goodResponse("jev-1.16.0", "choice", "answer", 0.0, probsFor("answer", 0.81, 0.095))
	ev := EvaluateResponse(raw, "jev-1.16.0", 0.80, false)
	if ev.Outcome != OutcomeAccepted {
		t.Fatalf("confidence must not be used for routing: %s/%s", ev.Outcome, ev.Reason)
	}
}

func TestEvaluateResponseBelowThreshold(t *testing.T) {
	raw := goodResponse("jev-1.16.0", "choice", "answer", 0.99, probsFor("answer", 0.79, 0.105))
	ev := EvaluateResponse(raw, "jev-1.16.0", 0.80, false)
	if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonBelowThreshold {
		t.Fatalf("got %s/%s", ev.Outcome, ev.Reason)
	}
	if ev.Suggestion != nil {
		t.Fatalf("escalated suggestion must be nil: %v", *ev.Suggestion)
	}
	if ev.Probabilities == nil || ev.Confidence == nil {
		t.Fatal("valid answers keep recorded probabilities/confidence")
	}
}

func TestEvaluateResponseContextConflict(t *testing.T) {
	raw := goodResponse("jev-1.16.0", "choice", "continue_task", 0.99, probsFor("continue_task", 0.99, 0.005))
	ev := EvaluateResponse(raw, "jev-1.16.0", 0.80, false)
	if ev.Outcome != OutcomeEscalated || ev.Reason != ReasonContextConflict || ev.Suggestion != nil {
		t.Fatalf("got %s/%s suggestion=%v", ev.Outcome, ev.Reason, ev.Suggestion)
	}
	ev = EvaluateResponse(raw, "jev-1.16.0", 0.80, true)
	if ev.Outcome != OutcomeAccepted || ev.Suggestion == nil || *ev.Suggestion != "continue_task" {
		t.Fatalf("with active task should accept: %+v", ev)
	}
}

func TestEvaluateResponseFallbackInvalid(t *testing.T) {
	mk := func(model, typ, choice string, conf float64, probs map[string]float64) []byte {
		return goodResponse(model, typ, choice, conf, probs)
	}
	base := probsFor("answer", 0.9, 0.05)
	missing := map[string]float64{"answer": 0.9, "continue_task": 0.1}
	extra := map[string]float64{"answer": 0.8, "continue_task": 0.1, "new_task_or_brainstorm": 0.05, "other": 0.05}
	notMax := map[string]float64{"answer": 0.4, "continue_task": 0.5, "new_task_or_brainstorm": 0.1}
	negative := map[string]float64{"answer": 0.9, "continue_task": -0.05, "new_task_or_brainstorm": 0.15}
	over := map[string]float64{"answer": 1.1, "continue_task": -0.05, "new_task_or_brainstorm": -0.05}
	badSum := map[string]float64{"answer": 0.9, "continue_task": 0.1, "new_task_or_brainstorm": 0.011}
	goodSumBoundary := map[string]float64{"answer": 0.8, "continue_task": 0.1, "new_task_or_brainstorm": 0.11}
	cases := map[string][]byte{
		"not json":            []byte(`{`),
		"null":                []byte(`null`),
		"model mismatch":      mk("jev-1.15.0", "choice", "answer", 0.9, base),
		"missing answers":     []byte(`{"model":"jev-1.16.0"}`),
		"missing answer id":   []byte(`{"model":"jev-1.16.0","answers":{}}`),
		"type wrong":          mk("jev-1.16.0", "score", "answer", 0.9, base),
		"unknown choice":      mk("jev-1.16.0", "choice", "other", 0.9, base),
		"confidence missing":  []byte(`{"model":"jev-1.16.0","answers":{"request_route":{"type":"choice","choice":"answer","probabilities":{"answer":0.9,"continue_task":0.05,"new_task_or_brainstorm":0.05}}}}`),
		"confidence too high": mk("jev-1.16.0", "choice", "answer", 1.01, base),
		"confidence negative": mk("jev-1.16.0", "choice", "answer", -0.01, base),
		"missing label":       mk("jev-1.16.0", "choice", "answer", 0.9, missing),
		"extra label":         mk("jev-1.16.0", "choice", "answer", 0.9, extra),
		"negative prob":       mk("jev-1.16.0", "choice", "answer", 0.9, negative),
		"prob over one":       mk("jev-1.16.0", "choice", "answer", 0.9, over),
		"sum out of tol":      mk("jev-1.16.0", "choice", "answer", 0.9, badSum),
		"choice not max":      mk("jev-1.16.0", "choice", "answer", 0.9, notMax),
		"prob null":           []byte(`{"model":"jev-1.16.0","answers":{"request_route":{"type":"choice","choice":"answer","confidence":0.9,"probabilities":{"answer":null,"continue_task":0.05,"new_task_or_brainstorm":0.05}}}}`),
		"prob string":         []byte(`{"model":"jev-1.16.0","answers":{"request_route":{"type":"choice","choice":"answer","confidence":0.9,"probabilities":{"answer":"0.9","continue_task":0.05,"new_task_or_brainstorm":0.05}}}}`),
		"non finite":          []byte(`{"model":"jev-1.16.0","answers":{"request_route":{"type":"choice","choice":"answer","confidence":0.9,"probabilities":{"answer":1e999,"continue_task":0.05,"new_task_or_brainstorm":0.05}}}}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			ev := EvaluateResponse(raw, "jev-1.16.0", 0.80, true)
			if ev.Outcome != OutcomeFallback || ev.Reason != ReasonInvalidResponse {
				t.Fatalf("got %s/%s", ev.Outcome, ev.Reason)
			}
			if ev.Suggestion != nil || ev.Probabilities != nil || ev.Confidence != nil {
				t.Fatalf("fallback must not leak partial answer fields: %+v", ev)
			}
		})
	}
	if ev := EvaluateResponse(mk("jev-1.16.0", "choice", "answer", 0.9, goodSumBoundary), "jev-1.16.0", 0.80, true); ev.Outcome != OutcomeAccepted {
		t.Fatalf("sum at +0.01 boundary should be valid: %s/%s", ev.Outcome, ev.Reason)
	}
	if ev := EvaluateResponse(goodResponse("jev-1.15.0", "choice", "answer", 0.9, base), "jev-1.16.0", 0.80, true); ev.ModelReturned != "jev-1.15.0" {
		t.Fatalf("model_returned should be recorded on mismatch: %q", ev.ModelReturned)
	}
	_ = math.NaN()
}

func TestEvaluateResponseThresholdZeroAndOne(t *testing.T) {
	raw := goodResponse("jev-1.16.0", "choice", "answer", 0.5, probsFor("answer", 1, 0))
	if ev := EvaluateResponse(raw, "jev-1.16.0", 1, true); ev.Outcome != OutcomeAccepted {
		t.Fatalf("top=1 threshold=1 should accept: %s/%s", ev.Outcome, ev.Reason)
	}
	raw = goodResponse("jev-1.16.0", "choice", "answer", 0.5, probsFor("answer", 0.34, 0.33))
	if ev := EvaluateResponse(raw, "jev-1.16.0", 0, true); ev.Outcome != OutcomeAccepted {
		t.Fatalf("threshold 0 should accept any valid answer: %s/%s", ev.Outcome, ev.Reason)
	}
}
