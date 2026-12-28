package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowReceiptWriterCase(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const a, b = "pi_caseA", "pi_casea"
	const other = "02-03-other"
	writeTaskForDecompose(t, root, other, "other", nil)
	wfBind(t, root, a, wfTask)
	_, err := os.Stat(SessionPath(root, b))
	aliases := err == nil
	if !aliases && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	wfBind(t, root, b, other)
	if !aliases {
		// 大小写敏感卷：两个文件应当独立。随后复现保留旧名字的替换。
		wfRecord(t, root, a, WorkflowInput{Kind: "active"})
		wfRecord(t, root, b, WorkflowInput{Kind: "active"})
		writeFile(t, SessionPath(root, a), readFile(t, SessionPath(root, b)))
	}
	if err := RecordWorkflowEvent(root, a, WorkflowInput{Kind: "begin", Operation: wfOp}); err == nil {
		t.Fatal("first session borrowed the second writer's binding")
	}
	wfRecord(t, root, b, WorkflowInput{Kind: "begin", Operation: wfOp})
	wfRecord(t, root, b, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	if _, err := RenameTask(root, RenameParams{Ref: other, NewSlug: "renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordWorkflowEvent(root, a, WorkflowInput{Kind: "active"}); err == nil {
		t.Fatal("rename replaced the owner with the directory entry spelling")
	}
	wfRecord(t, root, b, WorkflowInput{Kind: "active"})
	w := wfRead(t, root)
	for _, e := range w.Events {
		if e.Session == HashValue(a) && e.TaskRef != ".specrune/tasks/"+wfTask {
			t.Fatalf("wrong owner: %+v", e)
		}
	}
	if last := w.Events[len(w.Events)-1]; last.Session != HashValue(b) || last.TaskRef != ".specrune/tasks/02-03-renamed" {
		t.Fatalf("binding lost on rename: %+v", last)
	}
}

func TestWorkflowReceiptExactKeys(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	writeTaskForDecompose(t, root, "02-03-other", "other", nil)
	path := SessionPath(root, wfPi)
	// 旧版只写 current_task。未知字段与大小写别名不改变权威键。
	const ref = ".specrune/tasks/" + wfTask
	const other = ".specrune/tasks/02-03-other"
	const legacy = `{"current_task":"` + ref + `","unknown":{"future":1}}`
	for _, tc := range []struct {
		name, pointer, task string
		reject              bool
	}{
		{"legacy", legacy, `{"status":"in_progress","unknown":true}`, false},
		{"wrong task", `{"current_task":"` + ref + `","CURRENT_TASK":"` + other + `"}`, `{"status":"in_progress"}`, false},
		{"missing task", `{"CURRENT_TASK":"` + other + `"}`, `{"status":"in_progress"}`, false},
		{"canceled", legacy, `{"status":"canceled","STATUS":"in_progress"}`, true},
		{"missing status", legacy, `{"STATUS":"in_progress"}`, true},
		{"live", legacy, `{"status":"in_progress","STATUS":"canceled"}`, false},
		{"damaged owner", `{"current_task":"` + ref + `","context_key_hash":null}`, `{"status":"in_progress"}`, true},
		{"damaged task", `{"current_task":"` + ref + `","workflow_task_hash":false}`, `{"status":"in_progress"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, path, tc.pointer)
			writeFile(t, filepath.Join(task, FileTaskJSON), tc.task)
			want := ResolveActiveTask(root, wfPi).TaskRef
			err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"})
			if tc.reject {
				if err == nil {
					t.Fatal("accepted an unverifiable or canceled binding")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			w := wfRead(t, root)
			if got := w.Events[len(w.Events)-1].TaskRef; got != want {
				t.Fatalf("receipt task %q differs from task current %q", got, want)
			}
		})
	}
}

func TestWorkflowReceiptPhysicalTask(t *testing.T) {
	for _, sameOp := range []bool{true, false} {
		t.Run(fmt.Sprintf("sameOperation=%v", sameOp), func(t *testing.T) {
			root := t.TempDir()
			task := wfFixture(t, root)
			ref := ".specrune/tasks/" + wfTask
			alias := strings.ToUpper(wfTask)
			other := filepath.Join(TasksDir(root), alias)
			_, err := os.Stat(other)
			shared := err == nil
			if os.IsNotExist(err) {
				writeTaskForDecompose(t, root, alias, "independent", nil)
			} else if err != nil {
				t.Fatal(err)
			}
			wfBind(t, root, wfPi, wfTask)
			wfBind(t, root, wfOC, ".specrune/tasks/"+alias)
			op := WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: wfOp}
			wfRecord(t, root, wfPi, op)
			if !sameOp {
				op.Operation = strings.Repeat("a", 32)
			}
			err = RecordWorkflowEvent(root, wfOC, op)
			if shared && err == nil {
				t.Fatal("one physical ledger accepted two concurrent reviews")
			}
			if !shared && err != nil {
				t.Fatal("merged independent case-sensitive directories")
			}
			w := wfRead(t, root)
			gen := w.Events[0].Generation
			if (gen == w.Events[1].Generation) != shared || (w.Events[1].TaskRef == ref) != shared {
				t.Fatalf("wrong physical task scope: %+v", w.Events)
			}
			writeFile(t, filepath.Join(task, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
			if shared {
				if err := RecordWorkflowEvent(root, wfOC, WorkflowInput{Kind: "end", Operation: op.Operation, Outcome: "succeeded"}); err == nil {
					t.Fatal("one ledger claimed twice")
				}
			} else {
				wfRecord(t, root, wfOC, WorkflowInput{Kind: "end", Operation: op.Operation, Outcome: "failed"})
			}
			if _, err := ArchiveTask(root, ArchiveParams{Ref: ".specrune/tasks/" + alias, SkipBranchValidation: true, NoCommit: true}); err != nil {
				t.Fatal(err)
			}
			w = wfRead(t, root)
			last := w.Events[len(w.Events)-1]
			if last.Kind != "archive" || last.Generation != w.Events[1].Generation || last.TaskRef != w.Events[1].TaskRef {
				t.Fatalf("archive did not close the original binding: %+v", last)
			}
			if shared {
				wfFixture(t, root)
				if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
					w := wfRead(t, root)
					if w.Events[len(w.Events)-1].TaskRef != "" {
						t.Fatal("stale pointer bound to recreated task")
					}
				}
				wfBind(t, root, wfPi, wfTask)
				w = wfRead(t, root)
				if w.Events[len(w.Events)-1].Generation == gen {
					t.Fatal("reused archived generation")
				}
			}
		})
	}
}

func TestWorkflowReceiptRenamedTask(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	res, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "renamed"})
	if err != nil {
		t.Fatal(err)
	}
	w := wfRead(t, root)
	before, after := w.Events[0], w.Events[len(w.Events)-1]
	if after.Kind != "bind" || after.TaskRef != res.NewRel || before.Generation != after.Generation || before.Run == after.Run {
		t.Fatalf("rename did not start a new run on the same directory: %+v", w.Events)
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Fatal("stale end accepted after rename")
	}
	path := filepath.Join(TasksDir(root), strings.ToUpper(res.NewName))
	if _, err := os.Stat(path); os.IsNotExist(err) {
		path = filepath.Join(TasksDir(root), res.NewName)
	}
	if _, err := SetTaskStatus(root, path, StatusCanceled, ""); err != nil {
		t.Fatal(err)
	}
	w = wfRead(t, root)
	if last := w.Events[len(w.Events)-1]; last.Kind != "cancel" || last.Generation != after.Generation || last.TaskRef != after.TaskRef {
		t.Fatalf("cancellation lost its generation: %+v", last)
	}
}

func TestWorkflowReceiptStalePointerAfterRename(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	path := SessionPath(root, wfPi)
	old := readFile(t, path)
	if _, err := ArchiveTask(root, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	wfFixture(t, root)
	// 模拟存量 CLI 归档按字面引用清理后留下的另一种拼写的旧指针。
	writeFile(t, path, old)
	if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
		t.Fatal("rename reassigned a stale pointer to the recreated task")
	}
	wfBind(t, root, wfPi, "02-03-renamed")
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
}

func TestWorkflowReceiptLegacyDSH(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const key = "dsh_caseA"
	const ref = ".specrune/tasks/" + wfTask
	path := SessionPath(root, "dsh_session-caseA")
	writeFile(t, path, `{"current_task":"`+ref+`"}`)
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	if w := wfRead(t, root); w.Events[0].TaskRef != ref || w.Events[0].Session != HashValue(key) {
		t.Fatal("legacy DSH pointer lost")
	}
	if _, err := os.Stat(SessionPath(root, "dsh_session-casea")); err == nil {
		if err := RecordWorkflowEvent(root, "dsh_casea", WorkflowInput{Kind: "active"}); err == nil {
			t.Fatal("case alias borrowed legacy DSH pointer")
		}
	}
	writeFile(t, SessionPath(root, key), `{"current_task":null}`)
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	if w := wfRead(t, root); w.Events[len(w.Events)-1].TaskRef != "" {
		t.Fatal("legacy DSH pointer overrode the current file")
	}
}

func TestWorkflowReceiptOptionalIdentity(t *testing.T) {
	root := t.TempDir()
	const name = "02-03-任务"
	writeTaskForDecompose(t, root, name, "unsupported by observer", nil)
	wfBind(t, root, wfPi, name)
	if active := ResolveActiveTask(root, wfPi); active.TaskRef != ".specrune/tasks/"+name || active.Stale {
		t.Fatal("optional identity broke the original CLI binding")
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil || wfRead(t, root).Seq != 0 {
		t.Fatal("recorded an unverifiable task")
	}
}
