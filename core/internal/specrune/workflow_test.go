package specrune

import (
	"strings"
	"testing"
)

func TestWorkflowStepReferenceBoundaries(t *testing.T) {
	const headings = "#### 2.1 Build\n#### 2.2 Review\n"
	workflow := func(body string) string {
		return "[workflow-state:build]\n" + body + "\n[/workflow-state:build]\n" + headings
	}
	for _, tc := range []struct{ body, step string }{
		{"Step 2", "2.1"}, {"Step 2.", "2.1"}, {"Step .1", "2.1"},
		{"Step 2.1.2", "2.1"}, {"Step 2.1b", "2.1"},
		{"Steps 2.1-", "2.1"}, {"Steps 2.1 –", "2.1"}, {"Steps 2.1-2", "2.1"},
		{"Steps 2.1-2.2b", "2.2"}, {"Steps 2.1, 2.2.3", "2.2"},
		{"Steps 2.2-2.1", "2.1"}, {"Steps 2.1 through", "2.1"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			if err := ValidateGoalWorkflow(workflow(tc.body)); err == nil {
				t.Errorf("accepted malformed reference %q", tc.body)
			}
			if citesStep(tc.body, tc.step) {
				t.Errorf("malformed reference %q made %s reachable", tc.body, tc.step)
			}
		})
	}

	const list = "Steps 2.1, 2.2, and 2.3"
	if err := ValidateGoalWorkflow(workflow(list)); err == nil || !strings.Contains(err.Error(), "missing workflow step 2.3") {
		t.Errorf("missing final list item, got %v", err)
	}
	if !citesStep(list, "2.3") {
		t.Error("final list item unreachable")
	}
	if err := ValidateGoalWorkflow(workflow(list) + "#### 2.3 Fix\n"); err != nil {
		t.Error(err)
	}

	for _, tc := range []struct{ body, step string }{
		{"Step 2.1. Next, continue.", "2.1"}, {"Step 2.1: build, then Step 2.2。", "2.2"},
		{"steps 2.1, then 2.2", "2.2"}, {"Steps 2.1 & 2.2", "2.2"},
		{"Steps 2.1–2.2, then finish.", "2.2"}, {"Step 2.1 — continue to Step 2.2", "2.1"},
	} {
		if err := ValidateGoalWorkflow(workflow(tc.body)); err != nil || !citesStep(tc.body, tc.step) {
			t.Errorf("valid reference %q rejected or %s unreachable, err = %v", tc.body, tc.step, err)
		}
	}
	if err := ValidateGoalWorkflow(workflow("Steps 2.1 through 3.4.") + "#### 3.4 Publish\n"); err != nil {
		t.Errorf("cross-phase range should only need both endpoints, got %v", err)
	}
}
