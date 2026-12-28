package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowReceiptMoveNameReuse(t *testing.T) {
	for _, kind := range []string{"archive", "rename"} {
		for _, spelling := range []string{"owner", "peer", "same"} {
			for _, legacy := range []bool{true, false} {
				for _, busy := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/legacy=%t/busy=%t", kind, spelling, legacy, busy), func(t *testing.T) {
						checkMoveNameReuse(t, kind, spelling, legacy, busy)
					})
				}
			}
		}
	}
}

func checkMoveNameReuse(t *testing.T, kind, spelling string, legacy, busy bool) {
	root := t.TempDir()
	wfFixture(t, root)
	const ref = ".specrune/tasks/" + wfTask
	const alias = ".specrune/tasks/02-03-Test"
	const other = "02-03-second"
	const moved = ".specrune/tasks/02-03-moved"
	writeTaskForDecompose(t, root, other, "second", nil)
	owner, target := ref, ref
	switch spelling {
	case "owner":
		owner = alias
	case "peer":
		target = alias
	}
	_, err := os.Stat(filepath.Join(root, alias))
	independent := owner != target && os.IsNotExist(err)
	if independent {
		writeTaskForDecompose(t, root, filepath.Base(alias), "independent", nil)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	path := SessionPath(root, wfPi)
	if legacy {
		writeFile(t, path, fmt.Sprintf(`{"current_task":%q,"extension":true}`, owner))
	} else {
		wfBind(t, root, wfPi, owner)
	}
	before := readFile(t, path)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	wfBind(t, root, wfOC, other)
	initial := wfRead(t, root).Events
	first, second := initial[0], initial[len(initial)-1]
	if first.Generation == "" || second.Generation == "" || first.Generation == second.Generation {
		t.Fatalf("missing distinct starting tasks: %+v", initial)
	}
	wfBusy(t, root, busy, func() {
		if kind == "archive" {
			if _, err := ArchiveTask(root, ArchiveParams{Ref: target, NoCommit: true, SkipBranchValidation: true}); err != nil {
				t.Fatal(err)
			}
		} else if _, err := RenameTask(root, RenameParams{Ref: target, NewSlug: "moved"}); err != nil {
			t.Fatal(err)
		}
		if _, err := RenameTask(root, RenameParams{Ref: other, NewSlug: strings.TrimPrefix(filepath.Base(target), "02-03-")}); err != nil {
			t.Fatal(err)
		}
	})

	want, generation := moved, first.Generation
	switch {
	case independent:
		want = owner
		if readFile(t, path) != before {
			t.Error("changed a different physical task's pointer")
		}
	case kind == "archive":
		want, generation = "", ""
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("archived pointer survived the move")
		}
	case legacy && readSessionRaw(path)["extension"] != true:
		t.Error("lost a legacy pointer's extension")
	}
	current := ResolveActiveTask(root, wfPi)
	if current.Stale || current.TaskRef != want {
		t.Errorf("task current after name reuse = %+v, want %q", current, want)
	}
	start := len(wfRead(t, root).Events)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	review := WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: strings.Repeat("a", 32)}
	if err := RecordWorkflowEvent(root, wfPi, review); err == nil {
		ledger := filepath.Join(root, current.TaskRef, "review.md")
		writeFile(t, ledger, "### Round 1\nReviewer: specrune-check\nOperation: "+review.Operation+"\nCandidate: green\nVerdict: green\n")
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"})
	} else if want != "" {
		t.Fatal(err)
	}
	events := wfRead(t, root).Events[start:]
	last := events[len(events)-1]
	if want == "" && len(events) != 3 || want != "" && (len(events) != 6 || last.Verdict != "green") {
		t.Errorf("unexpected review after move: %+v", last)
	}
	for _, event := range events {
		if event.TaskRef != want || event.Generation != generation || event.Generation == second.Generation {
			t.Fatalf("wrong task after name reuse: %s %q, verdict=%s", event.Kind, event.TaskRef, last.Verdict)
		}
	}
}

func TestWorkflowReceiptMoveFailure(t *testing.T) {
	for _, kind := range []string{"archive", "rename"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
			path := SessionPath(root, wfPi)
			before, window := readFile(t, path), readFile(t, workflowPath(root))
			var err error
			if kind == "archive" {
				writeFile(t, filepath.Dir(ArchiveDestinationFor(dir)), "blocked")
				_, err = ArchiveTask(root, ArchiveParams{Ref: wfTask, NoCommit: true, SkipBranchValidation: true})
			} else {
				_, err = RenameTask(root, RenameParams{Ref: wfTask, NewSlug: strings.Repeat("a", 300)})
			}
			if err == nil || readFile(t, path) != before || readFile(t, workflowPath(root)) != window {
				t.Fatalf("failed move changed binding or receipts: %v", err)
			}
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
		})
	}
}

func TestMoveDirRefusesConflict(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "existing")
	writeFile(t, filepath.Join(src, FileTaskJSON), "source")
	writeFile(t, filepath.Join(dst, FileTaskJSON), "existing")
	if err := moveDir(src, dst); err == nil {
		t.Error("rename conflict fell back to copying over an existing task")
	}
	if readFile(t, filepath.Join(dst, FileTaskJSON)) != "existing" || readFile(t, filepath.Join(src, FileTaskJSON)) != "source" {
		t.Error("rename conflict changed a task")
	}
}

func TestWorkflowReceiptMoveLegacyDSH(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	const key = "dsh_first"
	path := SessionPath(root, "dsh_session-first")
	writeFile(t, path, `{"current_task":".specrune/tasks/02-03-test"}`)
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
		t.Fatal(err)
	}
	wfFixture(t, root)
	wfRecord(t, root, key, WorkflowInput{Kind: "active"})
	w := wfRead(t, root)
	if w.Seq != 2 || w.Events[1].TaskRef != ".specrune/tasks/02-03-moved" || w.Events[1].Generation != w.Events[0].Generation {
		t.Errorf("lost fallback or invented a session for its legacy file name: %+v", w.Events)
	}
	if err := RecordWorkflowEvent(root, key, WorkflowInput{Kind: "begin", Operation: wfOp}); err == nil {
		t.Error("move upgraded a read-only fallback")
	}
	if _, err := ArchiveTask(root, ArchiveParams{Ref: "02-03-moved", NoCommit: true, SkipBranchValidation: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("old DSH pointer survived archive")
	}
}

func TestWorkflowReceiptMoveAPIs(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	const ref = ".specrune/tasks/" + wfTask
	const newRef = ".specrune/tasks/02-03-moved"
	wfBind(t, root, wfPi, wfTask)
	if err := os.Rename(dir, filepath.Join(root, newRef)); err != nil {
		t.Fatal(err)
	}
	if n := RepointTaskInSessions(root, ref, newRef); n != 1 || ResolveActiveTask(root, wfPi).TaskRef != newRef {
		t.Fatalf("post-move repoint lost the original binding: %d", n)
	}
	wfFixture(t, root)
	wfBind(t, root, wfOC, wfTask)
	path := SessionPath(root, wfOC)
	before := readFile(t, path)
	if n := RepointTaskInSessions(root, ref, newRef); n != 0 || readFile(t, path) != before {
		t.Errorf("late repoint captured a new task at the reused name: %d", n)
	}
	if n := ClearTaskFromSessions(root, newRef); n != 1 || ResolveActiveTask(root, wfOC).TaskRef != ref {
		t.Errorf("cleared a different task's binding: %d", n)
	}
}

func TestWorkflowReceiptMoveRecheck(t *testing.T) {
	for _, replacement := range []string{"", ".specrune/tasks/02-03-moved"} {
		t.Run("to="+filepath.Base(replacement), func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			const ref = ".specrune/tasks/" + wfTask
			const legacy = `{"current_task":".specrune/tasks/02-03-test"}`
			const other = `{"current_task":".specrune/tasks/02-03-next"}`
			writeTaskForDecompose(t, root, "02-03-next", "next", nil)
			path := func(key string) string { return SessionPath(root, key) }
			for _, key := range []string{"unchanged", "rebound", "replaced", "deleted"} {
				writeFile(t, path(key), legacy)
			}
			original, err := taskDirectoryInfo(dir)
			if err != nil {
				t.Fatal(err)
			}
			change, err := beginSessionChange(root, ref, "", original)
			if err != nil {
				t.Fatal(err)
			}
			defer change.release()
			// 模拟不使用 sessions.lock 的旧写入者。原地改绑与原子重写
			// 同样内容都必须保留。预检后新建或消失的指针也不由本次移动处理。
			writeFile(t, path("rebound"), other)
			if err := WriteFileAtomic(path("replaced"), []byte(legacy), 0o644); err != nil {
				t.Fatal(err)
			}
			rewritten, err := os.Stat(path("replaced"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path("deleted")); err != nil {
				t.Fatal(err)
			}
			writeFile(t, path("created"), legacy)
			n, err := change.moveTaskDir(dir, filepath.Join(TasksDir(root), "02-03-moved"), replacement, original)
			if err != nil || n != 1 || ResolveActiveTask(root, "unchanged").TaskRef != replacement {
				t.Fatalf("wrong set of applied pointers: %d, %v", n, err)
			}
			if info, err := os.Stat(path("replaced")); err != nil || !os.SameFile(info, rewritten) {
				t.Error("changed a newer write with identical contents")
			}
			if _, err := os.Stat(path("deleted")); !os.IsNotExist(err) || readFile(t, path("created")) != legacy || readFile(t, path("rebound")) != other {
				t.Error("overwrote a binding changed during the move")
			}
		})
	}
}

func TestWorkflowReceiptMoveWhileBinding(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	path := SessionPath(root, wfPi)
	before := readFile(t, path)
	oldLock := tryLockFile
	t.Cleanup(func() { tryLockFile = oldLock })
	tryLockFile = func(f *os.File) error {
		if f.Name() == SessionsDir(root)+".lock" {
			if err := os.Rename(dir, dir+"-moved"); err != nil {
				t.Fatal(err)
			}
			wfFixture(t, root)
		}
		return oldLock(f)
	}
	if err := SetActiveTask(root, wfTask, ResolveOptions{ContextKeyOverride: wfPi}); err == nil || readFile(t, path) != before {
		t.Error("bound another task after waiting for the move")
	}
}

func TestWorkflowReceiptMoveLockIsolation(t *testing.T) {
	for _, unsupported := range []bool{false, true} {
		t.Run(fmt.Sprintf("unsupported=%t", unsupported), func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			sessions := SessionsDir(root) + ".lock"
			oldLock := tryLockFile
			t.Cleanup(func() { tryLockFile = oldLock })
			attempts, checks := 0, 0
			tryLockFile = func(f *os.File) error {
				switch filepath.Base(f.Name()) {
				case filepath.Base(sessions):
					attempts++
					if unsupported {
						return os.ErrInvalid
					}
				case filepath.Base(workflowPath(root)) + ".lock":
					checks++
					// 取回执锁时会话锁必须已释放。
					other, err := os.OpenFile(sessions, os.O_RDWR, 0)
					if err != nil {
						t.Fatal(err)
					}
					defer func() { _ = other.Close() }()
					if err := oldLock(other); err != nil {
						t.Fatalf("receipt waited while holding session lock: %v", err)
					}
				}
				return oldLock(f)
			}
			wfBind(t, root, wfPi, wfTask)
			if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
				t.Fatal(err)
			}
			if active := ResolveActiveTask(root, wfPi); active.TaskRef != ".specrune/tasks/02-03-moved" || active.Stale {
				t.Fatalf("rename lost pointer: %+v", active)
			}
			if _, err := ArchiveTask(root, ArchiveParams{Ref: "02-03-moved", NoCommit: true, SkipBranchValidation: true}); err != nil {
				t.Fatal(err)
			}
			if checks == 0 || attempts != 3 || readFile(t, sessions) != "" || ResolveActiveTask(root, wfPi).TaskRef != "" {
				t.Fatalf("session lock or pointer cleanup failed: %d attempts", attempts)
			}
		})
	}
}

func TestWorkflowReceiptSessionPreflight(t *testing.T) {
	for _, kind := range []string{"cancel", "archive", "rename"} {
		for _, fault := range []string{"list", "read", "write", "lock", "apply"} {
			t.Run(kind+"/"+fault, func(t *testing.T) {
				checkSessionFailure(t, kind, fault)
			})
		}
	}
	t.Run("cancel/busy", func(t *testing.T) { checkSessionFailure(t, "cancel", "busy") })
}

func checkSessionFailure(t *testing.T, kind, fault string) {
	t.Helper()
	root := t.TempDir()
	dir := wfFixture(t, root)
	const child = "02-03-other"
	other := writeTaskForDecompose(t, root, child, "child", nil)
	taskJSON := filepath.Join(dir, FileTaskJSON)
	otherJSON := filepath.Join(other, FileTaskJSON)
	manifest := filepath.Join(dir, FileImplementJL)
	writeFile(t, taskJSON, `{"id":"test","name":"test","status":"in_progress","children":["02-03-other"]}`)
	writeFile(t, otherJSON, `{"parent":"02-03-test","status":"planning"}`)
	writeFile(t, manifest, `{"file":".specrune/tasks/02-03-test/design.md"}`)
	wfBind(t, root, wfOC, child)
	wfBind(t, root, wfPi, wfTask)
	legacy := SessionPath(root, "pi_legacy")
	writeFile(t, legacy, `{"current_task":".specrune/tasks/02-03-test","extension":true}`)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: wfOp})
	before := map[string]string{}
	for _, path := range []string{taskJSON, otherJSON, manifest, legacy, SessionPath(root, wfPi), SessionPath(root, wfOC), workflowPath(root)} {
		before[path] = readFile(t, path)
	}
	wfBusy(t, root, true, func() {
		holdSessionFault(t, root, legacy, fault, func() {
			var err error
			switch kind {
			case "cancel":
				_, err = SetTaskStatus(root, dir, StatusCanceled, "cancel")
			case "archive":
				_, err = ArchiveTask(root, ArchiveParams{Ref: wfTask, NoCommit: true, SkipBranchValidation: true})
			case "rename":
				_, err = RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"})
			}
			if err == nil {
				t.Errorf("%s reported success despite session %s failure", kind, fault)
			}
		})
	})
	for path, content := range before {
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Errorf("failed %s changed %s: %v", kind, filepath.Base(path), err)
		}
	}
	for _, dest := range []string{ArchiveDestinationFor(dir), filepath.Join(TasksDir(root), "02-03-moved")} {
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Error("failed operation left a task at the destination")
		}
	}
	if t.Failed() {
		return
	}
	// 解除故障后重试取消，只有可选回执仍繁忙。另一会话恢复任务也不能接续旧审查。
	wfBusy(t, root, true, func() {
		if res, err := SetTaskStatus(root, dir, StatusCanceled, "cancel"); err != nil || res.ClearedPointers != 2 {
			t.Fatalf("retry did not clear both pointers: %+v, %v", res, err)
		}
	})
	if _, err := SetTaskStatus(root, dir, StatusInProgress, ""); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Error("resumed a canceled review")
	}
	if readFile(t, SessionPath(root, wfOC)) != before[SessionPath(root, wfOC)] || readFile(t, workflowPath(root)) != before[workflowPath(root)] {
		t.Error("changed another session or credited the old review")
	}
}

func holdSessionFault(t *testing.T, root, legacy, fault string, run func()) {
	t.Helper()
	sessions := SessionsDir(root)
	switch fault {
	case "apply":
		original := applySessionPointer
		defer func() { applySessionPointer = original }()
		changed := 0
		applySessionPointer = func(c *sessionChange, p sessionPointer, replacement string) error {
			if changed == 1 {
				return os.ErrPermission
			}
			changed++
			return original(c, p, replacement)
		}
	case "busy":
		lock, err := tryAcquireKernelLock(sessions + ".lock")
		if err != nil {
			t.Fatal(err)
		}
		defer lock.release()
	case "lock":
		path := sessions + ".lock"
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(path) }()
	default:
		path, mode := sessions, os.FileMode(0o555)
		switch fault {
		case "read":
			path, mode = legacy, 0
		case "list":
			mode = 0o311
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Skipf("cannot restrict permissions: %v", err)
		}
		defer func() { _ = os.Chmod(path, info.Mode().Perm()) }()
		switch fault {
		case "read":
			_, err = os.ReadFile(path)
		case "list":
			_, err = os.ReadDir(path)
		case "write":
			err = os.WriteFile(filepath.Join(path, ".probe"), nil, 0o600)
		}
		if !os.IsPermission(err) {
			t.Skipf("filesystem does not enforce %s restriction: %v", fault, err)
		}
	}
	run()
}

func TestWorkflowReceiptSessionUnrelated(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
		t.Fatalf("missing sessions directory blocked rename: %v", err)
	}
	unrelated := SessionPath(root, "broken")
	writeFile(t, unrelated, "{")
	if _, err := ArchiveTask(root, ArchiveParams{Ref: "02-03-moved", NoCommit: true, SkipBranchValidation: true}); err != nil {
		t.Fatalf("unrelated JSON blocked archive: %v", err)
	}
	if readFile(t, unrelated) != "{" {
		t.Error("changed unrelated JSON")
	}
}
