package decisions

import (
	"encoding/json"
	"testing"
)

func TestReviewRiskPackIsVersionedAndFresh(t *testing.T) {
	if ReviewRiskPack != "review-risk@1" || ReviewRiskQuestionID != "risk_level" || ReviewFocusQuestionID != "review_focus" {
		t.Fatal("review-risk identifiers changed")
	}
	risk := ReviewRiskLabels()
	focus := ReviewFocusLabels()
	if len(risk) != 4 || len(focus) != 6 {
		t.Fatalf("labels = %v / %v", risk, focus)
	}
	risk[0] = "mutated"
	if ReviewRiskLabels()[0] != ReviewRiskLabelLow {
		t.Fatal("caller mutated package label table")
	}
	q1 := ReviewRiskQuestions()
	q2 := ReviewRiskQuestions()
	q1[ReviewRiskQuestionID].Criteria[ReviewRiskLabelLow] = "mutated"
	if q2[ReviewRiskQuestionID].Criteria[ReviewRiskLabelLow] == "mutated" {
		t.Fatal("questions share mutable criteria maps")
	}
	req := NewReviewRiskRequest("diff excerpt", "jev-1.16.0")
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("request fields = %v", got)
	}
	state, ok := got["state"].(map[string]any)
	if !ok || len(state) != 1 || state["change_excerpt"] != "diff excerpt" {
		t.Fatalf("state = %#v", got["state"])
	}
	questions, ok := got["questions"].(map[string]any)
	if !ok || len(questions) != 2 {
		t.Fatalf("questions = %#v", got["questions"])
	}
}

func TestSpecConflictPackIsVersionedAndFresh(t *testing.T) {
	if SpecConflictPack != "spec-conflict@1" || SpecConflictQuestionID != "spec_conflict" {
		t.Fatal("spec-conflict identifiers changed")
	}
	labels := SpecConflictLabels()
	if len(labels) != 5 {
		t.Fatalf("labels = %v", labels)
	}
	labels[0] = "mutated"
	if SpecConflictLabels()[0] != SpecConflictLabelContradiction {
		t.Fatal("caller mutated package label table")
	}
	q1 := SpecConflictQuestion()
	q2 := SpecConflictQuestion()
	q1.Criteria[SpecConflictLabelNoIssue] = "mutated"
	if q2.Criteria[SpecConflictLabelNoIssue] == "mutated" {
		t.Fatal("questions share mutable criteria maps")
	}
	req := NewSpecConflictRequest("left text", "right text", "jev-1.16.0")
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("request fields = %v", got)
	}
	state, ok := got["state"].(map[string]any)
	if !ok || len(state) != 2 || state["left_excerpt"] != "left text" || state["right_excerpt"] != "right text" {
		t.Fatalf("state = %#v", got["state"])
	}
	questions, ok := got["questions"].(map[string]any)
	if !ok || len(questions) != 1 {
		t.Fatalf("questions = %#v", got["questions"])
	}
}
