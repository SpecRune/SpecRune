package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowReceiptDelayedReview(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(wfFixture(t, root), "review.md")
	wfBind(t, root, wfPi, wfTask)
	wfBind(t, root, wfOC, wfTask)
	start := func(key, op string) {
		wfRecord(t, root, key, WorkflowInput{Kind: "begin", Action: "review", Operation: op, Step: "2.2"})
	}
	end := func(op string) WorkflowInput { return WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"} }
	body := func(n int, op string) string {
		return fmt.Sprintf("### Round %d\nReviewer: specrune-check\nOperation: %s\nCandidate: green\nVerdict: green\n", n, op)
	}
	start(wfPi, wfOp)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
	opB := fmt.Sprintf("%032x", 2)
	start(wfOC, opB)
	writeFile(t, ledger, body(1, wfOp))
	if err := RecordWorkflowEvent(root, wfPi, end(wfOp)); err == nil {
		t.Fatal("late Pi end accepted")
	}
	wfRecord(t, root, wfOC, end(opB))
	if w := wfRead(t, root); w.Events[len(w.Events)-1].Kind != "end" {
		t.Fatal("late Pi verdict assigned to OpenCode")
	}
	opC := fmt.Sprintf("%032x", 3)
	start(wfOC, opC)
	writeFile(t, ledger, body(1, wfOp)+body(2, opC))
	wfRecord(t, root, wfOC, end(opC))
	w := wfRead(t, root)
	if e := w.Events[len(w.Events)-1]; e.Kind != "review" || e.Verdict != "green" || e.Operation != opC || e.Round != 2 || e.Host != "opencode" || e.Attempt != 2 {
		t.Fatalf("legitimate retry lost: %+v", e)
	}
}

func TestWorkflowReceiptSessionCase(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const key = "pi_reviewA"
	const alias = "pi_reviewa"
	wfBind(t, root, key, wfTask)
	_, stat := os.Stat(SessionPath(root, alias))
	err := RecordWorkflowEvent(root, alias, WorkflowInput{Kind: "active"})
	switch {
	case stat == nil:
		if err == nil || wfRead(t, root).Seq != 1 {
			t.Fatal("case alias borrowed another session's task")
		}
	case os.IsNotExist(stat):
		w := wfRead(t, root)
		if err != nil || w.Events[len(w.Events)-1].TaskRef != "" {
			t.Fatal("new session inherited a case-sensitive peer binding")
		}
	default:
		t.Fatal(stat)
	}
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	wfBind(t, root, "pi_reviewB", wfTask)
	w := wfRead(t, root)
	a, b := w.Events[len(w.Events)-2], w.Events[len(w.Events)-1]
	if a.Session != w.Events[0].Session || a.Session == b.Session || a.Generation != b.Generation {
		t.Fatal("valid independent sessions lost")
	}
}

func TestWorkflowReceiptVisibleChain(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(wfFixture(t, root), "review.md")
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Operation: wfOp, Step: "2.2"})
	writeFile(t, ledger, "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	path := workflowPath(root)
	raw := readFile(t, path)
	original := func(t *testing.T) workflowStore {
		t.Helper()
		var data workflowStore
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			t.Fatal(err)
		}
		if len(data.Events) != 4 || data.Events[3].Verdict != "green" {
			t.Fatal("valid review missing")
		}
		return data
	}
	save := func(t *testing.T, data workflowStore) string {
		t.Helper()
		b, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, string(b))
		return string(b)
	}
	for _, tc := range []struct {
		name string
		edit func([]WorkflowEvent)
	}{
		{"failed end", func(e []WorkflowEvent) { e[2].Outcome = "failed" }},
		{"mismatched operation", func(e []WorkflowEvent) { e[1].Operation = strings.Repeat("a", 32) }},
		{"mismatched run", func(e []WorkflowEvent) { e[2].Run = strings.Repeat("a", 24) }},
		{"mismatched task", func(e []WorkflowEvent) { e[3].TaskRef = ".specrune/tasks/01-01-other" }},
		{"mismatched generation", func(e []WorkflowEvent) { e[1].Generation = strings.Repeat("c", 24) }},
		{"mismatched session", func(e []WorkflowEvent) { e[1].Session = strings.Repeat("d", 24) }},
		{"mismatched attempt", func(e []WorkflowEvent) { e[3].Attempt++ }},
		{"mismatched step", func(e []WorkflowEvent) { e[3].Step = "2.1" }},
		{"duplicate end", func(e []WorkflowEvent) { e[3] = e[2]; e[3].Seq++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := original(t)
			tc.edit(s.Events)
			damaged := save(t, s)
			if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
				t.Fatal("contradictory review chain was accepted")
			}
			if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil || readFile(t, path) != damaged {
				t.Fatal("corrupt data overwritten")
			}
		})
	}
	for _, n := range []uint64{0, 1, 3, 4} {
		s := original(t)
		s.Events[2].BeginSeq, s.Events[3].BeginSeq = n, n
		save(t, s)
		if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
			t.Fatalf("invalid request link accepted: %d", n)
		}
	}
	// 仍在窗口内的改绑会结束旧 run。即使 begin 已裁掉，也不能复活它。
	for _, cut := range []int{0, 2} {
		s := original(t)
		other := s.Events[0]
		other.Run = strings.Repeat("a", 24)
		other.Generation = strings.Repeat("b", 24)
		other.TaskRef = ".specrune/tasks/01-01-other"
		other.At, other.Seq = s.Events[2].At, 3
		s.Events[2].Seq, s.Events[3].Seq = 4, 5
		s.Events = append([]WorkflowEvent{s.Events[0], s.Events[1], other}, s.Events[2:]...)
		s.Seq++
		s.First += uint64(cut)
		s.Events = s.Events[cut:]
		save(t, s)
		if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
			t.Fatalf("stale result accepted after binding change, cut = %d", cut)
		}
	}
	for cut := 1; cut <= 3; cut++ {
		s := original(t)
		s.First += uint64(cut)
		s.Events = s.Events[cut:]
		save(t, s)
		w := wfRead(t, root)
		if len(w.Events) != 4-cut || w.Events[len(w.Events)-1].Verdict != "green" || w.Events[len(w.Events)-1].BeginSeq != 2 {
			t.Fatalf("lost valid trimmed suffix: %d", cut)
		}
	}
}

func TestWorkflowReceiptStrictWindow(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "revoked"})
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: strings.Repeat("b", 32)})
	path := workflowPath(root)
	raw := readFile(t, path)
	for _, tc := range []struct{ name, from, to string }{
		{"future case", `"schema":1`, `"schema":2,"SCHEMA":1`},
		{"future duplicate", `"schema":1`, `"schema":2,"schema":1`},
		{"escaped schema", `"schema":1`, `"schem\u0061":2,"schema":1`},
		{"repeated value", `"schema":1`, `"schema":1,"schema":1`},
		{"wrong case", `"schema":1`, `"SCHEMA":1`},
		{"unknown field", `"schema":1`, `"schema":1,"future":1`},
		{"event alias", `"outcome":"revoked"`, `"outcome":"revoked","OUTCOME":"succeeded"`},
		{"event duplicate", `"outcome":"revoked"`, `"outcome":"revoked","outcome":"succeeded"`},
		{"escaped outcome", `"outcome":"revoked"`, `"outcome":"revoked","outcom\u0065":"succeeded"`},
		{"baseline case", `"size":0`, `"SIZE":1,"size":0`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			damaged := strings.Replace(raw, tc.from, tc.to, 1)
			if damaged == raw {
				t.Fatal("mutation did not reach the saved window")
			}
			writeFile(t, path, damaged)
			if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
				t.Error("ambiguous window was accepted")
			}
			if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil || readFile(t, path) != damaged {
				t.Fatal("damaged window was not preserved")
			}
		})
	}
}

func TestWorkflowReceiptUnboundEnd(t *testing.T) {
	for _, outcome := range []string{"revoked", "succeeded", "failed", "canceled", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
			wfBind(t, root, wfPi, wfTask)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			b := WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: strings.Repeat("b", 32)}
			wfRecord(t, root, wfPi, b)
			wfRecord(t, root, wfOC, WorkflowInput{Kind: "begin", Operation: wfOp})
			wfRecord(t, root, wfOC, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "revoked"})
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: outcome})
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
			events := wfRead(t, root).Events
			first, bound, end, active := events[0], events[2], events[len(events)-2], events[len(events)-1]
			if end.TaskRef != "" || end.Run != first.Run || end.BeginSeq != first.Seq || active.TaskRef != bound.TaskRef {
				t.Fatal("unbound end changed task attribution")
			}
			revoked := outcome == "revoked"
			if (active.Run != bound.Run) != revoked {
				t.Error("only revocation in the same session must start a new run")
			}
			err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: b.Operation, Outcome: "succeeded"})
			if (err != nil) != revoked {
				t.Fatalf("prior review terminal after %s: %v", outcome, err)
			}
			b.Operation = strings.Repeat("c", 32)
			wfRecord(t, root, wfPi, b)
			events = wfRead(t, root).Events
			next := events[len(events)-1]
			want := 2
			if revoked {
				want = 1
			}
			if next.Run != active.Run || next.Attempt != want {
				t.Fatalf("next review attempt = %d, want %d in current run", next.Attempt, want)
			}
		})
	}
}

func TestWorkflowReceiptUnboundEndAfterClose(t *testing.T) {
	for _, closeKind := range []string{"cancel", "archive"} {
		for _, outcome := range []string{"succeeded", "failed", "canceled", "unknown", "revoked"} {
			t.Run(closeKind+"/"+outcome, func(t *testing.T) {
				root := t.TempDir()
				task := wfFixture(t, root)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
				wfBind(t, root, wfPi, wfTask)
				if closeKind == "cancel" {
					if _, err := SetTaskStatus(root, task, StatusCanceled, ""); err != nil {
						t.Fatal(err)
					}
				} else if _, err := ArchiveTask(root, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
					t.Fatal(err)
				}

				active := WorkflowInput{Kind: "active"}
				wfRecord(t, root, wfPi, active)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: strings.Repeat("b", 32)})
				retry := WorkflowInput{Kind: "begin", Operation: strings.Repeat("c", 32)}
				wfRecord(t, root, wfPi, retry)
				before := wfRead(t, root)
				first, current := before.Events[0], before.Events[len(before.Events)-1]
				if current.TaskRef != "" || current.Run == first.Run || current.Attempt != 2 {
					t.Fatalf("expected two attempts in a new unbound run: %+v", current)
				}

				wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: outcome})
				wfRecord(t, root, wfPi, active)
				w := wfRead(t, root)
				end, resumed := w.Events[len(w.Events)-2], w.Events[len(w.Events)-1]
				if end.BeginSeq != first.Seq || end.Run != first.Run || end.TaskRef != "" || end.Outcome != outcome {
					t.Fatalf("late result lost its original scope: %+v", end)
				}
				revoked := outcome == "revoked"
				if resumed.Run == first.Run || (resumed.Run != current.Run) != revoked {
					t.Error("late result selected the wrong run after unbinding")
				}
				if err := RecordWorkflowEvent(root, wfPi, retry); (err != nil) != revoked || wfRead(t, root).Seq != w.Seq {
					t.Errorf("unexpected begin replay after %s: %v", outcome, err)
				}
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: strings.Repeat("d", 32)})
				w = wfRead(t, root)
				next := w.Events[len(w.Events)-1]
				want := 3
				if revoked {
					want = 1
				}
				if next.Run != resumed.Run || next.Attempt != want {
					t.Fatalf("next tool attempt = %d, want %d in current run", next.Attempt, want)
				}
			})
		}
	}
}
