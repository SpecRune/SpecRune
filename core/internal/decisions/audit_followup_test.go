package decisions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFollowupAudit(t *testing.T, root string, rec DecisionRecord) ([]byte, DecisionRecord) {
	t.Helper()
	path := filepath.Join(root, ".specrune", ".state", "decisions", rec.ID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got DecisionRecord
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	return raw, got
}

func TestWriteDecisionRecordReviewRiskAudit(t *testing.T) {
	root := t.TempDir()
	excerpt := "绝不能进审计的变更摘录 secret-change-excerpt"
	rec := DecisionRecord{
		SchemaVersion: 1, ID: "review-risk-audit",
		Pack: ReviewRiskPack, ModelRequested: "jev-1.16.0", Threshold: 0.8,
		Outcome: OutcomeAccepted, Reason: ReasonThresholdMet,
		Suggestions: map[string]string{
			ReviewRiskQuestionID:  ReviewRiskLabelHigh,
			ReviewFocusQuestionID: ReviewFocusLabelSecurity,
		},
		Answers: map[string]AnswerEvaluation{
			ReviewRiskQuestionID: {
				Outcome: OutcomeAccepted, Reason: ReasonThresholdMet,
				Probabilities: reviewRiskProbs(ReviewRiskLabelHigh, 0.9),
			},
			ReviewFocusQuestionID: {
				Outcome: OutcomeAccepted, Reason: ReasonThresholdMet,
				Probabilities: reviewFocusProbs(ReviewFocusLabelSecurity, 0.9),
			},
		},
		Input: InputDigest([]byte(excerpt)),
	}
	if err := WriteDecisionRecord(root, rec); err != nil {
		t.Fatal(err)
	}
	raw, got := readFollowupAudit(t, root, rec)
	text := string(raw)
	for _, forbidden := range []string{excerpt, "secret-change-excerpt", "Authorization", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("audit leaked %q", forbidden)
		}
	}
	if !strings.Contains(text, `"suggestions"`) || !strings.Contains(text, `"answers"`) || !strings.Contains(text, `"input"`) {
		t.Fatalf("audit missing review-risk fields: %s", text)
	}
	if strings.Contains(text, `"inputs"`) {
		t.Fatalf("review-risk must not emit paired inputs: %s", text)
	}
	if got.Suggestion != nil || len(got.Suggestions) != 2 || got.Suggestions[ReviewRiskQuestionID] != ReviewRiskLabelHigh || len(got.Answers) != 2 {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got.Answers[ReviewRiskQuestionID].Probabilities[ReviewRiskLabelHigh] != 0.9 || got.Input != rec.Input {
		t.Fatalf("diagnostics mismatch: %+v", got)
	}
}

func TestWriteDecisionRecordSpecConflictAudit(t *testing.T) {
	root := t.TempDir()
	left := "绝不能进审计的左摘录 secret-left-excerpt"
	right := "绝不能进审计的右摘录 secret-right-excerpt"
	suggestion := SpecConflictLabelContradiction
	rec := DecisionRecord{
		SchemaVersion: 1, ID: "spec-conflict-audit",
		Pack: SpecConflictPack, ModelRequested: "jev-1.16.0", Threshold: 0.8,
		Outcome: OutcomeAccepted, Reason: ReasonThresholdMet, Suggestion: &suggestion,
		Probabilities: specConflictProbs(SpecConflictLabelContradiction, 0.9),
		Inputs: &DecisionInputs{
			Left:  InputDigest([]byte(left)),
			Right: InputDigest([]byte(right)),
		},
	}
	if err := WriteDecisionRecord(root, rec); err != nil {
		t.Fatal(err)
	}
	raw, got := readFollowupAudit(t, root, rec)
	text := string(raw)
	for _, forbidden := range []string{left, right, "secret-left-excerpt", "secret-right-excerpt", "Authorization", "Bearer", "TYPESAFE_API_KEY"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("audit leaked %q", forbidden)
		}
	}
	if !strings.Contains(text, `"inputs"`) || !strings.Contains(text, `"left"`) || !strings.Contains(text, `"right"`) {
		t.Fatalf("audit missing paired inputs: %s", text)
	}
	if strings.Contains(text, `"input":`) {
		t.Fatalf("paired audit must omit legacy input: %s", text)
	}
	if got.Inputs == nil || *got.Inputs != *rec.Inputs || got.Suggestion == nil || *got.Suggestion != suggestion {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got.Probabilities[SpecConflictLabelContradiction] != 0.9 {
		t.Fatalf("probabilities mismatch: %+v", got.Probabilities)
	}
}
