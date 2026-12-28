package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func wfBusy(t *testing.T, root string, busy bool, change func()) {
	t.Helper()
	path := workflowPath(root)
	before := readFile(t, path)
	if busy {
		lock, err := tryAcquireKernelLock(path + ".lock")
		if err != nil {
			t.Fatal(err)
		}
		defer lock.release()
	}
	change()
	if busy && readFile(t, path) != before {
		t.Fatal("busy window was changed")
	}
}

func TestWorkflowReceiptBindingContinuity(t *testing.T) {
	for _, kind := range []string{"switch", "cancel", "rename", "repeat"} {
		for mask := range 4 {
			t.Run(fmt.Sprintf("%s/locks=%d", kind, mask), func(t *testing.T) {
				root := t.TempDir()
				task := wfFixture(t, root)
				const other = "02-03-other"
				writeTaskForDecompose(t, root, other, "other", nil)
				late := strings.Repeat("a", 32)
				wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: late})
				wfBind(t, root, wfPi, wfTask)
				begin := WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: wfOp}
				wfRecord(t, root, wfPi, begin)
				original := wfRead(t, root).Events[2]

				wfBusy(t, root, mask&1 != 0, func() {
					switch kind {
					case "switch":
						wfBind(t, root, wfPi, other)
					case "cancel":
						if _, err := SetTaskStatus(root, task, StatusCanceled, ""); err != nil {
							t.Fatal(err)
						}
					case "rename":
						if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "temp"}); err != nil {
							t.Fatal(err)
						}
					case "repeat":
						wfBind(t, root, wfPi, wfTask)
					}
				})
				wfBusy(t, root, mask&2 != 0, func() {
					if kind == "rename" {
						if _, err := RenameTask(root, RenameParams{Ref: "02-03-temp", NewSlug: "test"}); err != nil {
							t.Fatal(err)
						}
						return
					}
					start, err := StartTask(root, wfTask, wfPi, "pi", true)
					if err != nil || start.Revived != (kind == "cancel") {
						t.Fatalf("start after %s: %+v, %v", kind, start, err)
					}
				})

				// 两边都漏记时先到的无绑定结果，不能把新绑定接到旧运行上。
				if mask == 3 {
					wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: late, Outcome: "succeeded"})
				}
				ledger := filepath.Join(task, "review.md")
				first := "### Round 1\nReviewer: specrune-check\nOperation: " + wfOp + "\nCandidate: green\nVerdict: green\n"
				writeFile(t, ledger, first)
				end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
				seq := wfRead(t, root).Seq
				same := kind == "repeat"
				if err := RecordWorkflowEvent(root, wfPi, end); (err == nil) != same {
					t.Errorf("old review completion after %s: %v", kind, err)
				}
				w := wfRead(t, root)
				if same && (w.Seq != seq+2 || w.Events[len(w.Events)-1].Verdict != "green") || !same && w.Seq != seq {
					t.Error("review attributed across a binding change or lost on replay")
				}
				begin.Operation = strings.Repeat("b", 32)
				wfRecord(t, root, wfPi, begin)
				wfRecord(t, root, wfPi, begin)
				next := wfRead(t, root)
				fresh := next.Events[len(next.Events)-1]
				want := 1
				if same {
					want = 2
				}
				if next.Seq != w.Seq+1 || fresh.Generation != original.Generation || (fresh.Run == original.Run) != same || fresh.Attempt != want {
					t.Errorf("wrong retry after %s: same run=%t, attempt=%d", kind, fresh.Run == original.Run, fresh.Attempt)
				}
				writeFile(t, ledger, first+"### Round 2\nReviewer: specrune-check\nOperation: "+begin.Operation+"\nCandidate: green\nVerdict: green\n")
				end.Operation = begin.Operation
				wfRecord(t, root, wfPi, end)
				wfRecord(t, root, wfPi, end)
				w = wfRead(t, root)
				if e := w.Events[len(w.Events)-1]; e.BeginSeq != fresh.Seq || e.Verdict != "green" || e.Round != 2 || w.Seq != next.Seq+2 {
					t.Fatalf("new review or repeated end: %+v", e)
				}
			})
		}
	}
}

func TestWorkflowReceiptBindingAlias(t *testing.T) {
	for _, kind := range []string{"cancel", "rename", "repeat"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			const alias = "02-03-Test"
			dir := filepath.Join(TasksDir(root), alias)
			_, err := os.Stat(dir)
			shared := err == nil
			if os.IsNotExist(err) {
				writeTaskForDecompose(t, root, alias, "independent", nil)
			} else if err != nil {
				t.Fatal(err)
			}
			wfBind(t, root, wfPi, wfTask)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
			const ref = ".specrune/tasks/" + alias
			wfBusy(t, root, true, func() {
				switch kind {
				case "cancel":
					if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil {
						t.Fatal(err)
					}
					if _, err := StartTask(root, ref, wfOC, "opencode", true); err != nil {
						t.Fatal(err)
					}
				case "rename":
					if _, err := RenameTask(root, RenameParams{Ref: ref, NewSlug: "temp"}); err != nil {
						t.Fatal(err)
					}
					if got := ResolveActiveTask(root, wfPi).TaskRef; (got == ".specrune/tasks/02-03-temp") != shared {
						t.Errorf("rename moved wrong pointer: %s", got)
					}
					if shared {
						if _, err := RenameTask(root, RenameParams{Ref: "02-03-temp", NewSlug: "test"}); err != nil {
							t.Fatal(err)
						}
					}
				case "repeat":
					wfBind(t, root, wfPi, ref)
				}
			})
			continuous := kind == "repeat" && shared || kind != "repeat" && !shared
			end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
			if err := RecordWorkflowEvent(root, wfPi, end); (err == nil) != continuous {
				t.Fatalf("alias affected wrong operation: shared=%t, %v", shared, err)
			}
		})
	}
}

func TestWorkflowReceiptRetainedCanceledPointer(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	path := SessionPath(root, wfPi)
	old := readFile(t, path)
	wfBusy(t, root, true, func() {
		if _, err := SetTaskStatus(root, task, StatusCanceled, ""); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, old)
		start, err := StartTask(root, wfTask, wfPi, "pi", true)
		if err != nil || !start.Revived {
			t.Fatalf("revive: %+v, %v", start, err)
		}
	})
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Fatal("revival retained the canceled binding")
	}
}

func TestWorkflowReceiptBindingUpgrade(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const ref = ".specrune/tasks/" + wfTask
	path := SessionPath(root, wfPi)
	writeFile(t, path, "{\"current_task\":\""+ref+"\"}")
	begin := WorkflowInput{Kind: "begin", Operation: wfOp}
	wfRecord(t, root, wfPi, begin)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, begin)
	if w := wfRead(t, root); w.Seq != 2 || w.Events[0].Run != w.Events[1].Run {
		t.Fatal("restarted an unchanged legacy binding")
	}

	// 旧窗口能读，但不能凭同名目录复活没有绑定依据的请求。
	raw, err := ReadJSONMap(workflowPath(root))
	if err != nil {
		t.Fatal(err)
	}
	delete(raw, "bindings")
	body, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, workflowPath(root), string(body))
	if w := wfRead(t, root); w.Seq != 2 {
		t.Fatal("lost historical events")
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Fatal("accepted a bound result without continuity evidence")
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: strings.Repeat("b", 32)})
	w := wfRead(t, root)
	if next := w.Events[len(w.Events)-1]; next.Attempt != 1 || next.Run == w.Events[0].Run {
		t.Fatal("did not isolate a pre-upgrade attempt")
	}
}

func TestWorkflowReceiptBindingWindow(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfBind(t, root, wfOC, wfTask)
	w := wfRead(t, root)
	first, second := w.Events[0], w.Events[1]
	path := workflowPath(root)
	window, err := ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	bindings := asDict(window["bindings"])
	id := stringValue(readSessionRaw(SessionPath(root, wfPi))["workflow_binding_id"])
	if !receiptID.MatchString(id) || bindings[first.Run] != id || bindings[second.Run] == id {
		t.Fatal("missing or shared binding identity")
	}
	exposed, err := json.Marshal(w)
	if err != nil || strings.Contains(string(exposed), id) || strings.Contains(readFile(t, filepath.Join(task, FileTaskJSON)), id) {
		t.Fatal("private binding identity exposed")
	}
	save := func() string {
		t.Helper()
		raw, err := json.Marshal(window)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, string(raw))
		return string(raw)
	}
	// 读取会过滤过期事件，下一次写入也必须淘汰其私有映射。
	window["events"].([]any)[0].(map[string]any)["at"] = first.At.Add(-eventTTL).Format(time.RFC3339Nano)
	save()
	wfRecord(t, root, wfOC, WorkflowInput{Kind: "active"})
	window, err = ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	bindings = asDict(window["bindings"])
	if len(bindings) != 1 || bindings[second.Run] == nil {
		t.Fatal("binding retention does not follow visible runs")
	}
	for n := range eventLimit {
		bindings[fmt.Sprintf("%024x", n)] = id
	}
	damaged := save()
	if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
		t.Fatal("accepted oversized binding table")
	}
	wfBind(t, root, wfPi, wfTask)
	if readFile(t, path) != damaged {
		t.Fatal("overwrote an invalid binding table")
	}
}

func TestWorkflowReceiptLegacyAliasRename(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const alias = "02-03-Test"
	_, err := os.Stat(filepath.Join(TasksDir(root), alias))
	shared := err == nil
	if os.IsNotExist(err) {
		writeTaskForDecompose(t, root, alias, "independent", nil)
	} else if err != nil {
		t.Fatal(err)
	}
	path := SessionPath(root, wfPi)
	const legacy = "{\"current_task\":\".specrune/tasks/" + wfTask + "\"}"
	writeFile(t, path, legacy)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	if _, err := RenameTask(root, RenameParams{Ref: ".specrune/tasks/" + alias, NewSlug: "temp"}); err != nil {
		t.Fatal(err)
	}
	if shared {
		if _, err := RenameTask(root, RenameParams{Ref: "02-03-temp", NewSlug: "test"}); err != nil {
			t.Fatal(err)
		}
	} else if readFile(t, path) != legacy {
		t.Fatal("changed an unrelated legacy pointer")
	}
	err = RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	if (err == nil) == shared {
		t.Fatalf("legacy alias rename: shared=%t, old end=%v", shared, err)
	}
}

func TestWorkflowReceiptBindingRootAlias(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	link := filepath.Join(t.TempDir(), "project")
	mustSymlink(t, root, link)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	wfBind(t, link, wfPi, wfTask)
	w := wfRead(t, root)
	if w.Seq != 3 || w.Events[0].Run != w.Events[2].Run {
		t.Fatal("repeat via a project alias lost the original run")
	}
	wfRecord(t, link, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
}

func TestWorkflowReceiptLegacyDSHRoundTrip(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	const other = "02-03-other"
	const key = "dsh_caseA"
	dir := writeTaskForDecompose(t, root, other, "other", nil)
	unbound := WorkflowInput{Kind: "begin", Operation: strings.Repeat("a", 32)}
	wfRecord(t, root, key, unbound)
	path := SessionPath(root, "dsh_session-caseA")
	const legacy = "{\"current_task\":\".specrune/tasks/" + wfTask + "\"}"
	writeFile(t, path, legacy)
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	RecordWorkflowGuide(root, key, "2.2")
	if w := wfRead(t, root); w.Seq != 3 || w.Events[2].TaskRef != ".specrune/tasks/"+wfTask || w.Events[2].Kind != "guide" {
		t.Fatal("lost observations from the legacy binding")
	}
	if err := RecordWorkflowEvent(root, key, WorkflowInput{Kind: "begin", Operation: strings.Repeat("b", 32)}); err == nil {
		t.Error("accepted a new bound operation via a read-only fallback")
	}
	late := WorkflowInput{Kind: "end", Operation: unbound.Operation, Outcome: "succeeded"}
	wfRecord(t, root, key, late)
	wfRecord(t, root, key, late)
	if w := wfRead(t, root); w.Events[len(w.Events)-1].Run != w.Events[0].Run {
		t.Fatal("late unbound result lost its original scope")
	}
	wfBind(t, root, key, wfTask)
	begin := WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"}
	wfRecord(t, root, key, begin)
	w := wfRead(t, root)
	original := w.Events[len(w.Events)-1]
	wfBusy(t, root, true, func() {
		wfBind(t, root, key, other)
		if readFile(t, path) != legacy {
			t.Fatal("binding the modern DSH key changed the legacy pointer")
		}
		if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err != nil {
			t.Fatal(err)
		}
	})
	if active := ResolveActiveTask(root, key); active.TaskRef != ".specrune/tasks/"+wfTask {
		t.Fatalf("lost legacy task fallback: %+v", active)
	}
	if readFile(t, path) != legacy {
		t.Fatal("fallback changed the legacy pointer")
	}
	writeFile(t, filepath.Join(task, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
	if err := RecordWorkflowEvent(root, key, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		w := wfRead(t, root)
		t.Errorf("legacy DSH fallback allowed old end, verdict=%s", w.Events[len(w.Events)-1].Verdict)
	}
	wfBind(t, root, key, wfTask)
	begin.Operation = strings.Repeat("c", 32)
	wfRecord(t, root, key, begin)
	w = wfRead(t, root)
	if next := w.Events[len(w.Events)-1]; next.Run == original.Run || next.Attempt != 1 {
		t.Fatal("legacy DSH fallback reused a stale run")
	}
	wfRecord(t, root, key, WorkflowInput{Kind: "end", Operation: begin.Operation, Outcome: "failed"})
}

func TestWorkflowReceiptLegacyDSHAlias(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	path := SessionPath(root, "dsh_session-caseA")
	const legacy = "{\"current_task\":\".specrune/tasks/" + wfTask + "\"}"
	writeFile(t, path, legacy)
	// 仅凭缺失的近似拼写无法改指，DSH 回退键也不需要记录连续性。
	if err := os.Rename(filepath.Join(TasksDir(root), wfTask), filepath.Join(TasksDir(root), "02-03-temp")); err != nil {
		t.Fatal(err)
	}
	RepointTaskInSessions(root, ".specrune/tasks/02-03-Test", ".specrune/tasks/02-03-temp")
	if readFile(t, path) != legacy {
		t.Fatal("ambiguous rename rewrote a read-only DSH fallback")
	}
}
