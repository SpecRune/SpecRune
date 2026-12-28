package specrune

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowReceiptSessionInterrupted(t *testing.T) {
	if args := flag.Args(); len(args) == 3 && args[0] == "interrupt-session" {
		interruptSessionChange(t, args[1], args[2])
		return
	}
	for _, scenario := range []string{"cancel-status", "cancel-start", "archive-reuse", "rename-reuse", "rename-back"} {
		for _, legacy := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/legacy=%t", scenario, legacy), func(t *testing.T) {
				checkInterruptedSession(t, scenario, legacy)
			})
		}
	}
}

// 在第一个指针已经写入而第二个仍然存活时退出，避免依赖进程调度速度。
// os.Exit 不运行 defer，只有内核负责释放进程占用的文件锁。
func interruptSessionChange(t *testing.T, root, action string) {
	t.Helper()
	original := applySessionPointer
	applySessionPointer = func(c *sessionChange, p sessionPointer, replacement string) error {
		if filepath.Base(p.path) != "pi_first.json" {
			t.Fatalf("unexpected first pointer %s", p.path)
		}
		if err := original(c, p, replacement); err != nil {
			t.Fatal(err)
		}
		os.Exit(71)
		return nil
	}
	var err error
	switch action {
	case "cancel":
		_, err = SetTaskStatus(root, filepath.Join(TasksDir(root), wfTask), StatusCanceled, "")
	case "archive":
		_, err = ArchiveTask(root, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true})
	case "rename":
		_, err = RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"})
	}
	t.Fatalf("no interruption: %v", err)
}

func checkInterruptedSession(t *testing.T, scenario string, legacy bool) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	const other = "02-03-other"
	const ref = ".specrune/tasks/" + wfTask
	writeTaskForDecompose(t, root, other, "second", nil)
	wfBind(t, root, wfOC, other)
	wfBind(t, root, "pi_first", wfTask)
	path := SessionPath(root, wfPi)
	if legacy {
		writeFile(t, path, `{"current_task":".specrune/tasks/02-03-test"}`)
	} else {
		wfBind(t, root, wfPi, wfTask)
	}
	before := readFile(t, path)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"})
	action, _, _ := strings.Cut(scenario, "-")
	cmd := exec.Command(os.Args[0], "-test.run=^TestWorkflowReceiptSessionInterrupted$", "--", "interrupt-session", root, action)
	out, err := cmd.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 71 {
		t.Fatalf("unexpected child exit: %v, %s", err, out)
	}
	if got := ResolveActiveTask(root, wfPi); got.TaskRef != "" {
		t.Errorf("interrupted pointer is still active: %+v", got)
	}
	for _, session := range ListSessions(root) {
		if session["contextKey"] == wfPi && session["taskRef"] != "" {
			t.Error("session list exposed an interrupted binding")
		}
	}
	if got := ResolveActiveTask(root, wfOC); got.TaskRef != ".specrune/tasks/"+other || readFile(t, path) != before {
		t.Fatal("interruption hid an unrelated session or a read modified the old pointer")
	}
	switch scenario {
	case "cancel-status":
		_, err = SetTaskStatus(root, dir, StatusInProgress, "")
	case "cancel-start":
		_, err = StartTask(root, wfTask, wfOC, "opencode", true)
	case "rename-back":
		_, err = RenameTask(root, RenameParams{Ref: "02-03-moved", NewSlug: "test"})
	default:
		_, err = RenameTask(root, RenameParams{Ref: other, NewSlug: "test"})
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := ResolveActiveTask(root, wfPi); got.TaskRef != "" {
		t.Errorf("reused a binding after %s: %+v", scenario, got)
	}
	writeFile(t, filepath.Join(dir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+wfOp+"\nCandidate: green\nVerdict: green\n")
	end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
	if err := RecordWorkflowEvent(root, wfPi, end); err == nil {
		t.Errorf("accepted pre-interruption review after %s", scenario)
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: strings.Repeat("b", 32)}); err == nil {
		t.Error("claimed a review without rebinding")
	}
	wfBind(t, root, wfPi, wfTask)
	if ResolveActiveTask(root, wfPi).TaskRef != ref || RecordWorkflowEvent(root, wfPi, end) == nil {
		t.Error("explicit rebind failed or revived an old operation")
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
}

func TestWorkflowReceiptSessionRecovery(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	const ref = ".specrune/tasks/" + wfTask
	const other = "02-03-other"
	writeTaskForDecompose(t, root, other, "second", nil)
	wfBind(t, root, wfPi, wfTask)
	wfBind(t, root, wfOC, wfTask)
	legacy := SessionPath(root, "pi_legacy")
	writeFile(t, legacy, `{"current_task":".specrune/tasks/02-03-test"}`)
	change, err := beginSessionChange(root, ref, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	// 新绑定与无关文件不受影响，只有预检时的旧指针不可用。
	marker := SessionsDir(root) + pendingSuffix
	before := readFile(t, marker)
	for _, private := range []string{root, wfTask, wfPi, wfOC, "current_task"} {
		if strings.Contains(before, private) {
			t.Fatalf("pending record stored %q", private)
		}
	}
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
		t.Error("accepted activity from pending session")
	}
	if change.plan[1].path != legacy {
		t.Fatalf("unexpected fixture order: %+v", change.plan)
	}
	if err := change.updatePointer(change.plan[1], ""); err != nil {
		t.Fatal(err)
	}
	// 模拟持锁者退出，未调用 change.release()，可能还留有旧指针的临时硬链接。
	change.lock.release()
	otherPath := SessionPath(root, wfOC)
	writeFile(t, otherPath, `{"current_task":".specrune/tasks/02-03-other"}`)
	writeFile(t, filepath.Join(SessionsDir(root), ".other.tmp"), "untouched")
	if active := ResolveActiveTask(root, wfOC); active.TaskRef != ".specrune/tasks/"+other {
		t.Fatalf("lost replacement: %+v", active)
	}
	// 不支持锁时无法判断旧写入者是否还在，不能接管或覆盖残留记录。
	lockFile := tryLockFile
	tryLockFile = func(*os.File) error { return errors.ErrUnsupported }
	_, err = SetTaskStatus(root, dir, StatusCanceled, "")
	tryLockFile = lockFile
	if err == nil || readFile(t, marker) != before {
		t.Error("recovered without the session lock")
	}
	if err := SetActiveTask(root, wfTask, ResolveOptions{ContextKeyOverride: wfPi}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("pending record survived recovery")
	}
	if active := ResolveActiveTask(root, wfOC); active.TaskRef != ".specrune/tasks/"+other {
		t.Errorf("recovery cleared newer binding: %+v", active)
	}
	entries, err := os.ReadDir(SessionsDir(root))
	if err != nil || len(entries) != 3 || readFile(t, filepath.Join(SessionsDir(root), ".other.tmp")) != "untouched" {
		t.Errorf("wrong session files after recovery: %v %v", entries, err)
	}
}

func TestWorkflowReceiptSessionPendingInvalid(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	marker := SessionsDir(root) + pendingSuffix
	before := readFile(t, filepath.Join(dir, FileTaskJSON))
	for _, invalid := range []string{"{", `{"schema":2,"versions":{}}`, `{"schema":1,"versions":{"bad":true}}`} {
		writeFile(t, marker, invalid)
		if ResolveActiveTask(root, wfPi).TaskRef != "" || RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}) == nil {
			t.Error("claimed an unverifiable session")
		}
		if _, err := SetTaskStatus(root, dir, StatusCanceled, ""); err == nil || readFile(t, marker) != invalid ||
			readFile(t, filepath.Join(dir, FileTaskJSON)) != before {
			t.Error("overwrote unverifiable record or task")
		}
	}
}
