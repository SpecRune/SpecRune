package specrune

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGoalWorkflowReview(t *testing.T) {
	for _, template := range WorkflowTemplates() {
		t.Run(template.ID, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), template.Content)
			grants := []string{"implement", "review", "fix", "commit", "finish", "archive"}
			steps := "2.1 2.2 2.3 2.2 3.3 3.4"
			if template.ID == "tdd" {
				grants = append([]string{"test"}, grants...)
				steps = "2.1 2.2 2.4 2.5 2.4 3.2 3.3"
			}
			d := goalOpen(t, root, goalKey, grants...)
			first := wfRead(t, root).Events[0]
			var ledger string
			for i, step := range strings.Fields(steps) {
				d = GoalGuard(root, goalKey, goalRequest(d, "begin"))
				if !d.Allow || d.Step != step {
					t.Fatalf("want step %s: %+v", step, d)
				}
				in := WorkflowInput{Kind: "begin", Operation: d.Operation, Step: d.Step, Action: "tool"}
				if d.Pending == "review" {
					if err := RecordGoalWorkflowEvent(root, goalKey, d.Run, in); err == nil {
						t.Fatal("review credited as a tool")
					}
					in.Action = "review"
				}
				if err := RecordGoalWorkflowEvent(root, goalKey, d.Run, in); err != nil {
					t.Fatalf("begin %s: %v", step, err)
				}
				w := wfRead(t, root)
				begin := w.Events[len(w.Events)-1]
				if begin.WorkflowInput != in || begin.TaskRef != goalRef || begin.Generation != first.Generation || begin.Run != first.Run {
					t.Fatalf("wrong attribution: %+v", begin)
				}
				confirm := goalRequest(d, "confirm")
				verdict := ""
				switch d.Pending {
				case "review":
					verdict = "red"
					if d.Round == 1 {
						verdict = "green"
					}
					ledger += strings.Replace(goalRoundFixture(d.Round+1, verdict), fmt.Sprintf("%032x", d.Round+1), d.Operation, 1)
					writeFile(t, filepath.Join(root, goalRef, "review.md"), ledger)
				case "finish":
					if _, err := FinishTask(root, goalKey, false); err != nil {
						t.Fatal(err)
					}
				default:
					confirm.Evidence = fmt.Sprintf("%032x", i+1)
				}
				d = GoalGuard(root, goalKey, confirm)
				if d.Reason != "confirmed" {
					t.Fatal(d)
				}
				wfRecord(t, root, goalKey, WorkflowInput{Kind: "end", Operation: in.Operation, Outcome: "succeeded"})
				w = wfRead(t, root)
				last := w.Events[len(w.Events)-1]
				if last.BeginSeq != begin.Seq || last.Operation != in.Operation || last.Step != step || last.Verdict != verdict {
					t.Fatalf("wrong result: %+v", last)
				}
				if verdict != "" && (last.Kind != "review" || last.Source != "ledger" || last.Round != d.Round || last.Attempt != d.Round) {
					t.Fatalf("missing ledger verdict: %+v", last)
				}
			}
			d = GoalGuard(root, goalKey, goalRequest(d, "begin"))
			if !d.Allow || d.Pending != "archive" {
				t.Fatal(d)
			}
			if err := RecordGoalWorkflowEvent(root, goalKey, d.Run, WorkflowInput{Kind: "begin", Operation: d.Operation, Step: d.Step, Action: "tool"}); err == nil {
				t.Fatal("archive should only have a CLI receipt")
			}
			if raw := readFile(t, workflowPath(root)); strings.Contains(raw, "goalRun") || strings.Contains(raw, d.Run) {
				t.Fatal("goal run leaked to the persisted window")
			}
		})
	}
}

func TestGoalWorkflowBinding(t *testing.T) {
	for _, change := range []string{"owner", "operation", "step", "action", "missing-action", "plan", "lock", "different", "rebound", "during-rebind", "during-revoke", "during-confirm", "during-stop"} {
		t.Run(change, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			d := goalOpen(t, root, goalKey, "implement")
			d = GoalGuard(root, goalKey, goalRequest(d, "begin"))
			if !d.Allow {
				t.Fatal(d)
			}
			key := goalKey
			in := WorkflowInput{Kind: "begin", Operation: d.Operation, Step: d.Step, Action: "tool"}
			rebind := func() {
				writeTaskForDecompose(t, root, "02-04-next", "other", nil)
				wfBind(t, root, goalKey, "02-04-next")
				wfBind(t, root, goalKey, wfTask)
			}
			switch change {
			case "owner":
				key = "codex_other"
				wfBind(t, root, key, wfTask)
			case "operation":
				in.Operation = wfOp
			case "step":
				in.Step = "2.2"
			case "action":
				in.Action = "review"
			case "missing-action":
				in.Action = ""
			case "plan":
				writeFile(t, filepath.Join(root, goalRef, FilePRD), "other")
			case "lock":
				lock, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now())
				if err != nil {
					t.Fatal(err)
				}
				defer lock.release()
			case "different":
				writeTaskForDecompose(t, root, "02-04-next", "other", nil)
				wfBind(t, root, goalKey, "02-04-next")
			case "rebound":
				rebind()
			case "during-rebind":
				beforeDelivery(t, root, rebind)
			case "during-revoke":
				beforeDelivery(t, root, func() {
					if got := GoalGuard(root, key, goalRequest(d, "revoke")); got.Reason != "revoked" {
						t.Fatal(got)
					}
				})
			case "during-confirm":
				beforeDelivery(t, root, func() {
					req := goalRequest(d, "confirm")
					req.Evidence = wfOp
					if got := GoalGuard(root, key, req); got.Reason != "confirmed" {
						t.Fatal(got)
					}
				})
			case "during-stop":
				beforeDelivery(t, root, func() { wfRecord(t, root, key, WorkflowInput{Kind: "stop"}) })
			}
			if err := RecordGoalWorkflowEvent(root, key, d.Run, in); err == nil {
				t.Fatalf("accepted stale or invalid action: %+v", in)
			}
			for _, e := range wfRead(t, root).Events {
				if e.Kind == "begin" {
					t.Fatalf("incorrectly recorded: %+v", e)
				}
			}
		})
	}
}

func TestGoalWorkflowUnavailable(t *testing.T) {
	root := goalFixture(t, goalKey)
	d := goalOpen(t, root, goalKey, "implement")
	const future = `{"schema":999}`
	writeFile(t, workflowPath(root), future)
	d = GoalGuard(root, goalKey, goalRequest(d, "begin"))
	if !d.Allow {
		t.Fatal(d)
	}
	in := WorkflowInput{Kind: "begin", Operation: d.Operation, Step: d.Step, Action: "tool"}
	if err := RecordGoalWorkflowEvent(root, goalKey, d.Run, in); err == nil {
		t.Fatal("accepted an unknown receipt schema")
	}
	req := goalRequest(d, "confirm")
	req.Evidence = wfOp
	if got := GoalGuard(root, goalKey, req); got.Reason != "confirmed" {
		t.Fatalf("receipt failure blocked confirmation: %+v", got)
	}
	if res, err := FinishTask(root, goalKey, false); err != nil || !res.Completed {
		t.Fatalf("receipt failure blocked manual finish: %+v, %v", res, err)
	}
	if readFile(t, workflowPath(root)) != future {
		t.Fatal("unknown receipt schema overwritten")
	}
}
