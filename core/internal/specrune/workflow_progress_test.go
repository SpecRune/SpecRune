package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"specrune/internal/disk"
	"specrune/internal/task"
)

func TestWorkflowReceiptDefinition(t *testing.T) {
	const longID = "12345678901234567890123.4"
	for _, tc := range []struct {
		name, text, step string
		valid            bool
	}{
		{"duplicate elsewhere", "#### 2.2 Read\n#### 3.4 Other\n#### 3.4 Again", "2.2", false},
		{"invalid encoding", "#### 2.2 Read\n---\n\xff", "2.2", false},
		{"missing", "#### 2.2 Read", "7.4", false},
		{"long", "#### 2.2 Read\n" + strings.Repeat("x", 512<<10), "2.2", true},
		{"long ID", "#### " + longID + " Read", longID, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeProjectWorkflow(t, tc.text)
			wfGuide(t, root, wfPi, tc.step)()
			err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp, Step: tc.step})
			if tc.step == longID {
				def, derr := (&Workflow{Text: tc.text}).Definition()
				if derr != nil || len(def.Steps) != 1 || def.Steps[0].ID != longID || err == nil || !strings.HasPrefix(err.Error(), "workflow_step_too_long:") {
					t.Fatalf("long step must remain discoverable, receipt must explain the limit: %v, %v", derr, err)
				}
			}
			w := wfRead(t, root)
			if (err == nil) != tc.valid || tc.valid && w.Seq != 2 || !tc.valid && w.Seq != 0 {
				t.Fatalf("step %q: %v, events=%d", tc.step, err, w.Seq)
			}
		})
	}
}

const wfFanOut = "Mode: fan-out (requirements, engineering)\nLensCandidate: requirements green\nLensCandidate: engineering green\n"

func TestWorkflowReceiptFanOut(t *testing.T) {
	for _, tc := range []struct{ step, text string }{{"2.2", DefaultWorkflowMD()}, {"2.4", tddWorkflowMD()}} {
		t.Run(tc.step, func(t *testing.T) {
			root := t.TempDir()
			ledger := filepath.Join(wfFixture(t, root), "review.md")
			writeFile(t, filepath.Join(disk.WorkflowDir(root), disk.FileWorkflowMD), tc.text)
			wfBind(t, root, wfPi, wfTask)
			body := ""
			for i, verdict := range []string{"red", "red", "green"} {
				op := fmt.Sprintf("%032x", i+1)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Step: tc.step, Operation: op})
				fields := "Operation: " + op + "\n"
				switch i {
				case 1:
					fields += strings.Replace(wfFanOut, "engineering green", "engineering red", 1)
				case 2:
					fields = wfFanOut + fields
				}
				body += fmt.Sprintf("### Round %d\nReviewer: specrune-check\n%sCandidate: %s\nVerdict: %s\nNew: none\nVerified: none\n", i+1, fields, verdict, verdict)
				writeFile(t, ledger, body)
				end := WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"}
				wfRecord(t, root, wfPi, end)
				wfRecord(t, root, wfPi, end)
				w := wfRead(t, root)
				last := w.Events[len(w.Events)-1]
				if last.Kind != "review" || last.Round != i+1 || last.Verdict != verdict || last.Step != tc.step || w.Seq != uint64(1+(i+1)*3) {
					t.Errorf("round %d: %+v", i+1, last)
				}
			}
		})
	}
}

func TestWorkflowReceiptFanOutRejectsConflicts(t *testing.T) {
	const head = "### Round 1\nReviewer: specrune-check\n"
	const op = "Operation: " + wfOp + "\n"
	const result = "Candidate: green\nVerdict: green\n"
	const finding = "### F1 · major · main.go:1\nEvidence: failure\n- R1 open: wrong\n"
	for _, body := range []string{
		head + wfFanOut + result,
		head + op + wfFanOut + op + result,
		head + op + strings.Replace(wfFanOut, "engineering green", "engineering red", 1) + result,
		head + op + strings.Replace(wfFanOut, "engineering green", "requirements green", 1) + result,
		head + op + strings.Replace(wfFanOut, "LensCandidate: engineering green\n", "", 1) + result,
		head + op + wfFanOut + strings.ReplaceAll(result, "green", "red"),
		head + op + wfFanOut + strings.Replace(result, "Verdict: green", "Verdict: red", 1),
		finding + head + op + wfFanOut + result,
	} {
		if _, _, ok := workflowReview([]byte(body), reviewBaseline{Digest: disk.HashValue("")}, wfOp); ok {
			t.Fatalf("invalid fan-out accepted: %s", body)
		}
	}
}

// 使用另一会话的真实活动填满窗口。批量写入避免每个场景做 256 次磁盘同步。
func wfDisplace(t *testing.T, root string) {
	t.Helper()
	wfBusy(t, root, eventLimit)
}

func wfBusy(t *testing.T, root string, count int) {
	t.Helper()
	wfRecord(t, root, "pi_busy", WorkflowInput{Kind: "active"})
	if err := updateWorkflow(root, func(_ string, s *workflowStore, now time.Time) error {
		active := s.Events[len(s.Events)-1]
		for range count - 1 {
			s.add(active)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowReceiptDisplaced(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(wfFixture(t, root), "review.md")
	wfBind(t, root, wfPi, wfTask)
	begin := WorkflowInput{Kind: "begin", Action: "review", Operation: wfOp, Step: "4.7"}
	wfRecord(t, root, wfPi, begin)
	before, err := ReadWorkflowWindow(root, "", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	start := before.Events[1]
	wfDisplace(t, root)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	wfRecord(t, root, wfPi, begin)
	wfBind(t, root, wfOC, wfTask)
	if RecordWorkflowEvent(root, wfOC, begin) == nil {
		t.Error("accepted duplicate review after eviction")
	}
	begin.Operation = strings.Repeat("e", 32)
	if RecordWorkflowEvent(root, wfOC, begin) == nil {
		t.Error("accepted simultaneous review after eviction")
	}
	writeFile(t, ledger, "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
	writeFile(t, filepath.Join(disk.WorkflowDir(root), disk.FileWorkflowMD), "#### 4.7 Publish\n")
	end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
	wfRecord(t, root, wfPi, end)
	wfRecord(t, root, wfPi, end)
	w, err := ReadWorkflowWindow(root, before.Epoch, before.Seq, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !w.Reset || len(w.Events) != eventLimit || w.Seq != before.Seq+eventLimit+4 || w.WorkflowRevision == before.WorkflowRevision {
		t.Fatalf("unexpected window after eviction: reset=%t, seq=%d", w.Reset, w.Seq)
	}
	for _, e := range w.Events[eventLimit-2:] {
		if e.BeginSeq != start.Seq || !start.sameAttempt(e.WorkflowEvent) || e.Kind == "review" && e.Verdict != "green" ||
			e.WorkflowRevision == "" || e.WorkflowRevision != before.WorkflowRevision {
			t.Errorf("wrong pair: %+v", e)
		}
	}
}

func TestWorkflowReceiptDisplacedTool(t *testing.T) {
	for _, tc := range []string{"normal", "unbound", "stop", "revoke", "cancel", "archive", "switch", "expired"} {
		t.Run(tc, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				root := t.TempDir()
				dir := wfFixture(t, root)
				if tc != "unbound" {
					wfBind(t, root, wfPi, wfTask)
				}
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
				start := wfRead(t, root)
				wfDisplace(t, root)
				switch tc {
				case "normal":
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
				case "unbound":
					wfBind(t, root, wfPi, wfTask)
				case "stop":
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
					w := wfRead(t, root)
					if e := w.Events[len(w.Events)-1]; e.Kind != "stop" || e.Run != start.Events[0].Run {
						t.Errorf("unpaired stop: %+v", e)
					}
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
				case "revoke":
					op := strings.Repeat("b", 32)
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: op})
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: op, Outcome: "revoked"})
				case "cancel":
					if _, err := SetTaskStatus(root, dir, task.StatusCanceled, ""); err != nil {
						t.Fatal(err)
					}
					if _, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil {
						t.Fatal(err)
					}
				case "archive":
					if _, err := ArchiveTask(root, task.ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
						t.Fatal(err)
					}
					wfFixture(t, root)
					wfBind(t, root, wfPi, wfTask)
				case "switch":
					writeTaskForDecompose(t, root, "02-04-other", "two", nil)
					wfBind(t, root, wfPi, "02-04-other")
					wfBind(t, root, wfPi, wfTask)
				case "expired":
					time.Sleep(operationTTL)
				}
				err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
				if tc == "normal" || tc == "unbound" {
					if err != nil {
						t.Fatal(err)
					}
					w := wfRead(t, root)
					if end := w.Events[len(w.Events)-1]; end.BeginSeq != start.Seq || !start.Events[start.Seq-1].sameAttempt(end) {
						t.Errorf("changed scope: %+v", end)
					}
				} else if err == nil {
					t.Fatal("accepted stale operation")
				}
			})
		})
	}
}

func TestWorkflowReceiptDisplacedRetry(t *testing.T) {
	for _, tc := range []string{"stop", "cancel", "switch", "revoked"} {
		t.Run(tc, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			begin := WorkflowInput{Kind: "begin", Operation: wfOp, Step: "2.2", Action: "review"}
			wfRecord(t, root, wfPi, begin)
			wfDisplace(t, root)
			switch tc {
			case "stop":
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
			case "cancel":
				if _, err := SetTaskStatus(root, dir, task.StatusCanceled, ""); err != nil {
					t.Fatal(err)
				}
				if _, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil {
					t.Fatal(err)
				}
			case "switch":
				writeTaskForDecompose(t, root, "02-04-other", "two", nil)
				wfBind(t, root, wfPi, "02-04-other")
				wfBind(t, root, wfPi, wfTask)
			case "revoked":
				op := strings.Repeat("c", 32)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: op})
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: op, Outcome: "revoked"})
			}
			wfBind(t, root, wfOC, wfTask)
			for _, key := range []string{wfPi, wfOC} {
				if RecordWorkflowEvent(root, key, begin) == nil {
					t.Errorf("old review number accepted by %s", key)
				}
			}
			if RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}) == nil {
				t.Error("late result accepted")
			}
			begin.Operation = strings.Repeat("f", 32)
			wfRecord(t, root, wfPi, begin)
			writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+begin.Operation+"\nCandidate: green\nVerdict: green\n")
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: begin.Operation, Outcome: "succeeded"})
			w := wfRead(t, root)
			if e := w.Events[len(w.Events)-1]; e.Verdict != "green" || e.Operation != begin.Operation {
				t.Errorf("fresh review missing: %+v", e)
			}
		})
	}
}

func TestWorkflowReceiptLostEvidence(t *testing.T) {
	for _, tc := range []string{"missing", "damaged", "same cursor", "displaced"} {
		t.Run(tc, func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp, Step: "2.2"})
			if tc == "displaced" {
				wfDisplace(t, root)
			}
			path := workflowPath(root)
			aux := filepath.Join(filepath.Dir(path), workflowProgressFile)
			if raw := readFile(t, path); strings.Contains(raw, "workflowRevision") || strings.Contains(raw, "pending") {
				t.Fatal("v1 store contains progress metadata")
			}
			switch tc {
			case "missing":
				if err := os.Remove(aux); err != nil {
					t.Fatal(err)
				}
			case "damaged":
				writeFile(t, aux, "{")
			default:
				// 仍为合法 v1，工作树、epoch 与序号全未变，但原字节不同。
				writeFile(t, path, readFile(t, path)+"\n")
			}
			err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
			if (err != nil) != (tc == "displaced") {
				t.Fatalf("wrong fallback: %v", err)
			}
			w, err := ReadWorkflowWindow(root, "", 0, 2)
			if err != nil || w.WorkflowRevision == "" {
				t.Fatalf("lost current definition: %v", err)
			}
			for _, e := range w.Events {
				if e.WorkflowRevision != "" {
					t.Fatalf("backfilled historical revision: %+v", e)
				}
			}
		})
	}
}

func TestWorkflowReceiptEvidenceBounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		wfFixture(t, root)
		wfBind(t, root, wfPi, wfTask)
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp, Step: "2.2"})
		if err := updateWorkflow(root, func(_ string, s *workflowStore, now time.Time) error {
			e := s.Events[1]
			for i := range 2 * eventLimit {
				e.Operation = fmt.Sprintf("%032x", i+1)
				s.setRevision(s.Seq+1, s.progress.Revisions[e.Seq])
				s.add(e)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		check := func(pending, reserved, versions int) {
			t.Helper()
			raw := readFile(t, filepath.Join(filepath.Dir(workflowPath(root)), workflowProgressFile))
			var p workflowEvidence
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			if len(p.Pending) != pending || len(p.Reserved) != reserved || len(p.Revisions) != versions || len(raw) > receiptLimit ||
				strings.Contains(raw, wfPi) || strings.Contains(raw, "### custom") || strings.Contains(raw, root) {
				t.Fatalf("unexpected evidence: pending=%d, reserved=%d, revisions=%d, bytes=%d", len(p.Pending), len(p.Reserved), len(p.Revisions), len(raw))
			}
		}
		check(eventLimit, 0, 2*eventLimit)
		if RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "failed"}) == nil {
			t.Fatal("oldest survived capacity")
		}
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
		check(0, eventLimit, eventLimit-1)
		time.Sleep(operationTTL)
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
		check(0, 0, eventLimit-2)
		time.Sleep(eventTTL)
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
		check(0, 0, 0)
	})
}

func TestWorkflowReceiptDisplacedDuringDelivery(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	expected, err := observeWorkflowSession(root, wfPi)
	if err != nil {
		t.Fatal(err)
	}
	wfDisplace(t, root)
	if err := writeWorkflow(root, wfPi, "host", expected, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "failed"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowReceiptClippedActivity(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		unbound bool
	}{{"end", false}, {"stop", false}, {"rebind", false}, {"end", true}, {"stop", true}, {"rebind", true}} {
		t.Run(fmt.Sprintf("%s/unbound=%t", tc.kind, tc.unbound), func(t *testing.T) {
			root := t.TempDir()
			ledger := filepath.Join(wfFixture(t, root), "review.md")
			if tc.unbound {
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
			}
			wfBind(t, root, wfPi, wfTask)
			if !tc.unbound {
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Operation: wfOp, Step: "2.2"})
			}
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			wfBusy(t, root, eventLimit-1)
			observed, err := observeWorkflowSession(root, wfPi)
			if err != nil || observed.before.First != 3 {
				t.Fatalf("expected only activity in window: %v", err)
			}
			wfRecord(t, root, "pi_busy", WorkflowInput{Kind: "active"})
			end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
			stop := WorkflowInput{Kind: "stop"}
			if tc.kind == "rebind" {
				writeTaskForDecompose(t, root, "02-04-other", "two", nil)
				wfBind(t, root, wfPi, "02-04-other")
				wfBind(t, root, wfPi, wfTask)
				fresh := strings.Repeat("d", 32)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: fresh})
				if !tc.unbound && writeWorkflow(root, wfPi, "host", observed, end, nil) == nil {
					t.Error("late end crossed binding")
				}
				if writeWorkflow(root, wfPi, "host", observed, stop, nil) == nil {
					t.Error("late stop crossed binding")
				}
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: fresh, Outcome: "succeeded"})
				return
			}
			writeFile(t, ledger, "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
			if tc.kind == "stop" {
				if err := writeWorkflow(root, wfPi, "host", observed, stop, nil); err != nil {
					t.Errorf("stop rejected: %v", err)
				}
				if RecordWorkflowEvent(root, wfPi, end) == nil {
					t.Error("accepted result after stop")
				}
			} else if err := writeWorkflow(root, wfPi, "host", observed, end, nil); err != nil {
				t.Errorf("end rejected: %v", err)
			}
			w := wfRead(t, root)
			e := w.Events[len(w.Events)-1]
			switch {
			case tc.kind == "stop" && e.Kind != "stop":
				t.Errorf("missing stop: %+v", e)
			case tc.kind == "end" && tc.unbound && (e.BeginSeq != 1 || e.Kind != "end" || e.TaskRef != ""):
				t.Errorf("wrong unbound result: %+v", e)
			case tc.kind == "end" && !tc.unbound && (e.BeginSeq != 2 || e.Verdict != "green"):
				t.Errorf("last event: %+v", e)
			}
		})
	}
}

func TestWorkflowReceiptReservedReviewRename(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	begin := WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: wfOp}
	wfRecord(t, root, wfPi, begin)
	original := wfRead(t, root).Events[1].Generation
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
	wfBusy(t, root, eventLimit+1)
	moved, err := RenameTask(root, task.RenameParams{Ref: wfTask, NewSlug: "moved"})
	if err != nil {
		t.Fatal(err)
	}
	wfBind(t, root, wfOC, moved.NewName)
	if RecordWorkflowEvent(root, wfOC, begin) == nil {
		t.Fatalf("accepted old review after rename, original generation %s, current %s", original, wfRead(t, root).Events[eventLimit-1].Generation)
	}
	writeTaskForDecompose(t, root, "02-04-other", "two", nil)
	wfBind(t, root, "pi_other", "02-04-other")
	wfRecord(t, root, "pi_other", begin)
	begin.Operation = strings.Repeat("e", 32)
	wfRecord(t, root, wfOC, begin)
	if e := wfRead(t, root).Events[eventLimit-1]; e.Generation != original {
		t.Errorf("changed generation: %+v", e)
	}
}
