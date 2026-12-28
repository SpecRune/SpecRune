package specrune

import (
	"path/filepath"
	"testing"
)

func TestWorkflowReceiptLateCancel(t *testing.T) {
	for _, change := range []string{"same", "revive", "cancel-again"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			var before *WorkflowWindow
			beforeDelivery(t, root, func() {
				if change != "same" {
					if start, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil || !start.Revived {
						t.Fatalf("revive: %+v, %v", start, err)
					}
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Operation: wfOp, Step: "2.2"})
					writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
					if change == "cancel-again" {
						if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil {
							t.Fatal(err)
						}
					}
				}
				before = wfRead(t, root)
			})
			if result, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil || result.ClearedPointers != 1 || before == nil {
				t.Fatalf("cancel: %+v, %v", result, err)
			}
			w := wfRead(t, root)
			last := w.Events[len(w.Events)-1]
			if change == "same" {
				if w.Seq != before.Seq+1 || last.Kind != "cancel" || last.Generation != before.Events[0].Generation {
					t.Error("lost current cancellation")
				}
				return
			}
			if w.Seq != before.Seq {
				t.Errorf("late cancellation changed the window: %+v", last)
			}
			end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
			if change == "cancel-again" {
				if last.Kind != "cancel" || RecordWorkflowEvent(root, wfPi, end) == nil {
					t.Error("current cancellation did not stop the new review")
				}
				return
			}
			wfRecord(t, root, wfPi, end)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			w = wfRead(t, root)
			review, active := w.Events[len(w.Events)-2], w.Events[len(w.Events)-1]
			if review.Verdict != "green" || review.BeginSeq != before.Seq || active.Run != last.Run || review.Run != last.Run {
				t.Fatalf("late cancellation broke the revived review: %+v", w)
			}
		})
	}
}

func TestWorkflowReceiptLateObservation(t *testing.T) {
	for _, kind := range []string{"active", "stop", "begin", "guide"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			var before uint64
			beforeDelivery(t, root, func() {
				if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil {
					t.Fatal(err)
				}
				if start, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil || !start.Revived {
					t.Fatalf("revive: %+v, %v", start, err)
				}
				before = wfRead(t, root).Seq
			})
			if kind == "guide" {
				RecordWorkflowGuide(root, wfPi, "2.2")
			} else {
				input := WorkflowInput{Kind: kind}
				if kind == "begin" {
					input.Operation = wfOp
				}
				if RecordWorkflowEvent(root, wfPi, input) == nil {
					t.Error("accepted an observation from the previous binding")
				}
			}
			if w := wfRead(t, root); before == 0 || w.Seq != before {
				t.Fatalf("late %s reached the new binding: %+v", kind, w.Events[len(w.Events)-1])
			}
		})
	}
}

func TestWorkflowReceiptLateEnd(t *testing.T) {
	for _, scope := range []string{"unbound", "later-binding"} {
		t.Run(scope, func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			begin := WorkflowInput{Kind: "begin", Operation: wfOp}
			if scope == "unbound" {
				wfRecord(t, root, wfPi, begin)
			}
			var before *WorkflowWindow
			beforeDelivery(t, root, func() {
				wfBind(t, root, wfPi, wfTask)
				if scope == "later-binding" {
					wfRecord(t, root, wfPi, begin)
				}
				before = wfRead(t, root)
			})
			end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
			err := RecordWorkflowEvent(root, wfPi, end)
			w := wfRead(t, root)
			if before == nil {
				t.Fatal("did not reach the delivery lock")
			}
			if scope == "unbound" {
				last := w.Events[len(w.Events)-1]
				if err != nil || last.TaskRef != "" || last.Kind != "end" || last.BeginSeq != 1 || last.Run != w.Events[0].Run {
					t.Fatalf("lost an unbound result during binding: %+v, %v", last, err)
				}
			} else if err == nil || w.Seq != before.Seq {
				t.Error("an early end closed a request from a later binding")
			}
		})
	}
}
