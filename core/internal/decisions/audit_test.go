package decisions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNewDecisionIDFormatAndUniqueness(t *testing.T) {
	now := time.Date(2026, 12, 20, 1, 2, 3, 456789012, time.UTC)
	a, err := NewDecisionID(now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewDecisionID(now)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("ids should differ")
	}
	if !strings.HasPrefix(a, "20261220T010203.456789012Z-") || len(a) != len("20261220T010203.456789012Z-")+16 {
		t.Fatalf("id = %q", a)
	}
	for _, r := range a[len(a)-16:] {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("suffix not lowercase hex: %q", a)
		}
	}
}

func TestWriteDecisionRecordRoundTripAndPrivacy(t *testing.T) {
	root := t.TempDir()
	text := []byte("这是绝不能进审计的原文 secret-prompt-text")
	suggestion := "answer"
	conf := 0.42
	rec := DecisionRecord{
		SchemaVersion: 1, ID: "20261220T010203.456789012Z-0123456789abcdef",
		At: "2026-12-20T01:02:03.456789012Z", Pack: RequestRoutePack,
		ModelRequested: "jev-1.16.0", ModelReturned: "jev-1.16.0", Threshold: 0.8,
		Outcome: OutcomeAccepted, Reason: ReasonThresholdMet, Suggestion: &suggestion,
		Probabilities: map[string]float64{"answer": .9, "continue_task": .05, "new_task_or_brainstorm": .05},
		Confidence:    &conf, LatencyMS: 123, Usage: json.RawMessage(`{"input_tokens":12}`),
		Input: InputDigest(text),
	}
	if err := WriteDecisionRecord(root, rec); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".specrune", ".state", "decisions", rec.ID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), string(text)) || strings.Contains(string(raw), "secret-prompt-text") {
		t.Fatal("audit record leaked original text")
	}
	if strings.Contains(string(raw), "TYPESAFE_API_KEY") || strings.Contains(string(raw), "Authorization") {
		t.Fatal("audit record leaked credential field")
	}
	var got DecisionRecord
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != rec.ID || got.Outcome != rec.Outcome || got.Input.Bytes != len(text) || got.Input.SHA256 != rec.Input.SHA256 {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got.Probabilities["answer"] != .9 || got.Confidence == nil || *got.Confidence != .42 {
		t.Fatalf("answer fields missing: %+v", got)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("file perm = %o", info.Mode().Perm())
		}
		dirInfo, _ := os.Stat(filepath.Dir(path))
		if dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("dir perm = %o", dirInfo.Mode().Perm())
		}
	}
}

func TestWriteDecisionRecordDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	rec := DecisionRecord{ID: "same-id", Outcome: OutcomeFallback, Reason: ReasonTimeout, LatencyMS: 3, SchemaVersion: 1}
	if err := WriteDecisionRecord(root, rec); err != nil {
		t.Fatal(err)
	}
	rec.Outcome = OutcomeAccepted
	if err := WriteDecisionRecord(root, rec); err == nil {
		t.Fatal("second write to same id should fail")
	}
	raw, _ := os.ReadFile(filepath.Join(DecisionsDir(root), "same-id.json"))
	if !strings.Contains(string(raw), `"fallback"`) {
		t.Fatalf("original record changed: %s", raw)
	}
}

func TestWriteDecisionRecordFailure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(root, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteDecisionRecord(root, DecisionRecord{ID: "id1"}); err == nil {
		t.Fatal("want write failure")
	}
	if err := WriteDecisionRecord(t.TempDir(), DecisionRecord{ID: "../escape"}); err == nil {
		t.Fatal("path traversal id should fail")
	}
}
