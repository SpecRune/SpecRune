package decisions

import (
	"encoding/json"
	"testing"
)

func TestRequestRouteQuestionIsVersionedAndImmutablePerCall(t *testing.T) {
	q := RequestRouteQuestion()
	if q.Type != "choice" {
		t.Fatalf("type = %q", q.Type)
	}
	if len(q.Criteria) != 3 {
		t.Fatalf("criteria count = %d", len(q.Criteria))
	}
	for _, label := range []string{"answer", "continue_task", "new_task_or_brainstorm"} {
		if q.Criteria[label] == "" {
			t.Fatalf("missing criteria for %s", label)
		}
	}
	// 每次新建地图：调用方修改不会污染下一份问题。
	q.Criteria["answer"] = "tampered"
	q2 := RequestRouteQuestion()
	if q2.Criteria["answer"] == "tampered" {
		t.Fatal("criteria map is shared between calls")
	}
	labels := RequestRouteLabels()
	labels[0] = "x"
	if RequestRouteLabels()[0] != "answer" {
		t.Fatal("label slice is shared")
	}
}

func TestNewRequestRouteRequestOnlyAllowedFields(t *testing.T) {
	req := NewRequestRouteRequest("继续昨天那个任务", true, "jev-1.16.0")
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("top-level fields = %v", got)
	}
	if got["model"] != "jev-1.16.0" {
		t.Fatalf("model = %v", got["model"])
	}
	state := got["state"].(map[string]any)
	if state["user_message"] != "继续昨天那个任务" || state["has_active_task"] != true || len(state) != 2 {
		t.Fatalf("state = %v", state)
	}
	questions := got["questions"].(map[string]any)
	if len(questions) != 1 {
		t.Fatalf("questions = %v", questions)
	}
	if _, ok := questions["request_route"]; !ok {
		t.Fatalf("missing request_route question: %v", questions)
	}
}
