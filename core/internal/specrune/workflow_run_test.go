package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 停止和撤权都会改变运行，但不会改写会话指针。仅有活动或其他会话
// 结束运行时，原请求仍应投递到同一次运行。
func TestWorkflowReceiptDelayedRun(t *testing.T) {
	for _, action := range []string{"finish", "bind", "rename", "guide", "active", "stop", "tool", "review", "unbound-tool", "unbound-guide"} {
		for _, boundary := range []string{"stop", "revoked", "active", "other"} {
			t.Run(action+"/"+boundary, func(t *testing.T) {
				root := t.TempDir()
				dir := wfFixture(t, root)
				if !strings.HasPrefix(action, "unbound-") && action != "bind" {
					wfBind(t, root, wfPi, wfTask)
				}
				var before *WorkflowWindow
				beforeDelivery(t, root, func() {
					switch boundary {
					case "stop":
						wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
					case "revoked":
						op := strings.Repeat("a", 32)
						wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: op})
						wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: op, Outcome: "revoked"})
					case "other":
						wfRecord(t, root, wfOC, WorkflowInput{Kind: "stop"})
					}
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
					before = wfRead(t, root)
				})
				cut := boundary == "stop" || boundary == "revoked"
				kind := action
				switch action {
				case "finish":
					if res, err := FinishTask(root, wfPi, false); err != nil || !res.Completed {
						t.Fatalf("finish: %+v, %v", res, err)
					}
				case "bind":
					wfBind(t, root, wfPi, wfTask)
				case "rename":
					if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
						t.Fatal(err)
					}
					kind = "bind"
				case "guide", "unbound-guide":
					RecordWorkflowGuide(root, wfPi, "2.2")
					kind = "guide"
				default:
					input := WorkflowInput{Kind: action}
					if action == "review" || action == "tool" || action == "unbound-tool" {
						kind = "begin"
						input = WorkflowInput{Kind: kind, Operation: wfOp, Action: strings.TrimPrefix(action, "unbound-"), Step: "2.2"}
					}
					if err := RecordWorkflowEvent(root, wfPi, input); (err != nil) != cut {
						t.Errorf("host delivery across %s: %v", boundary, err)
					}
				}
				if before == nil {
					t.Fatal("missing interleaving")
				}
				w := wfRead(t, root)
				last := w.Events[len(w.Events)-1]
				if cut {
					if w.Seq != before.Seq {
						t.Errorf("late %s reached the next run: %+v", action, last)
					}
				} else if w.Seq != before.Seq+1 || last.Kind != kind || last.Run != before.Events[len(before.Events)-1].Run {
					t.Fatalf("lost current delivery: %+v", last)
				}
				if action == "review" {
					writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
					end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
					err := RecordWorkflowEvent(root, wfPi, end)
					got := wfRead(t, root)
					if (err != nil) != cut || (got.Events[len(got.Events)-1].Verdict == "green") == cut {
						t.Error("review assigned across runs or lost in the current run")
					}
				}
			})
		}
	}
}

func TestWorkflowReceiptDelayedWindow(t *testing.T) {
	for _, change := range []string{"reset", "gap", "anchor", "unbound-round-trip"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			wfRecord(t, root, wfOC, WorkflowInput{Kind: "active"})
			recordGuide := PrepareWorkflowGuide(root, wfPi, "2.2")
			switch change {
			case "reset":
				if err := os.Remove(workflowPath(root)); err != nil {
					t.Fatal(err)
				}
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			case "unbound-round-trip":
				wfBind(t, root, wfPi, wfTask)
				if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil {
					t.Fatal(err)
				}
			case "gap", "anchor":
				n := eventLimit - 1
				if change == "gap" {
					n = eventLimit + 1
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
				}
				for range n {
					wfRecord(t, root, wfOC, WorkflowInput{Kind: "active"})
				}
			}
			before := wfRead(t, root)
			recordGuide()
			if w := wfRead(t, root); w.Seq != before.Seq {
				t.Error("lost run evidence replaced by a new guide")
			}
		})
	}
}

func TestWorkflowReceiptEarlyEnd(t *testing.T) {
	for _, bound := range []bool{false, true} {
		for _, outcome := range []string{"succeeded", "revoked"} {
			t.Run(fmt.Sprintf("bound=%t/%s", bound, outcome), func(t *testing.T) {
				root := t.TempDir()
				wfFixture(t, root)
				if bound {
					wfBind(t, root, wfPi, wfTask)
				}
				begin := WorkflowInput{Kind: "begin", Operation: wfOp}
				end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: outcome}
				var before *WorkflowWindow
				beforeDelivery(t, root, func() {
					wfRecord(t, root, wfPi, begin)
					before = wfRead(t, root)
				})
				if err := RecordWorkflowEvent(root, wfPi, end); err == nil || before == nil || wfRead(t, root).Seq != before.Seq {
					t.Error("old end claimed a later request")
				}
				wfRecord(t, root, wfPi, end)
				wfRecord(t, root, wfPi, end)
				if w := wfRead(t, root); w.Seq != before.Seq+1 || w.Events[len(w.Events)-1].BeginSeq != before.Seq {
					t.Error("lost or duplicated an ordinary end replay")
				}
			})
		}
	}
}

// 同号撤权已被另一写入者确认时，本次是幂等重放。其他停止或撤权
// 已切断运行时，迟到的撤权不能终止下一次评审。
func TestWorkflowReceiptDelayedRevocation(t *testing.T) {
	for _, change := range []string{"stop", "revoked", "replay"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
			wfBind(t, root, wfPi, wfTask)
			late := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "revoked"}
			review := WorkflowInput{Kind: "begin", Operation: strings.Repeat("b", 32), Action: "review", Step: "2.2"}
			var before *WorkflowWindow
			beforeDelivery(t, root, func() {
				switch change {
				case "stop":
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
				case "revoked":
					op := strings.Repeat("a", 32)
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: op})
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: op, Outcome: "revoked"})
				case "replay":
					wfRecord(t, root, wfPi, late)
				}
				wfRecord(t, root, wfPi, review)
				before = wfRead(t, root)
			})
			err := RecordWorkflowEvent(root, wfPi, late)
			if (err == nil) != (change == "replay") || before == nil || wfRead(t, root).Seq != before.Seq {
				t.Errorf("unexpected delayed revocation: %v", err)
			}
			writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+review.Operation+"\nCandidate: green\nVerdict: green\n")
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"})
			w := wfRead(t, root)
			if last := w.Events[len(w.Events)-1]; last.Verdict != "green" || last.BeginSeq != before.Seq {
				t.Error("a stale revocation broke the new review")
			}
		})
	}
}
