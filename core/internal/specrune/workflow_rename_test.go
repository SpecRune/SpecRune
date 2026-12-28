package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 在第一次实际取锁之前让另一命令完成，固定两个写入者的顺序，避免依赖 sleep。
func beforeSessionLock(t *testing.T, root string, run func()) {
	t.Helper()
	original := tryLockFile
	t.Cleanup(func() { tryLockFile = original })
	tryLockFile = func(f *os.File) error {
		if f.Name() == SessionsDir(root)+".lock" {
			tryLockFile = original
			run()
		}
		return original(f)
	}
}

func TestWorkflowReceiptRenameAfterStatus(t *testing.T) {
	for _, command := range []string{"finish", "set-status"} {
		t.Run(command, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			child := writeTaskForDecompose(t, root, "02-03-child", "child", nil)
			writeFile(t, filepath.Join(dir, FileTaskJSON), `{"id":"test","name":"test","status":"in_progress","notes":"previous"}`)
			writeFile(t, filepath.Join(child, FileTaskJSON), `{"parent":"02-03-test","status":"planning"}`)
			writeFile(t, filepath.Join(dir, FileImplementJL), `{"file":".specrune/tasks/02-03-test/design.md"}`)
			wfBind(t, root, wfPi, wfTask)
			var confirmed map[string]any
			beforeSessionLock(t, root, func() {
				if command == "finish" {
					if res, err := FinishTask(root, wfPi, false); err != nil || !res.Completed {
						t.Fatalf("finish: %+v, %v", res, err)
					}
				} else if _, err := SetTaskStatus(root, dir, StatusCompleted, "confirmed"); err != nil {
					t.Fatal(err)
				}
				var err error
				confirmed, err = ReadJSONMap(filepath.Join(dir, FileTaskJSON))
				if err != nil || confirmed["status"] != StatusCompleted || str(confirmed["completedAt"]) == "" {
					t.Fatalf("completion was not saved: %+v, %v", confirmed, err)
				}
				if _, err := SetTaskStatus(root, child, StatusCompleted, "also confirmed"); err != nil {
					t.Fatal(err)
				}
				if err := AppendContextEntry(dir, FileImplementJL, ".specrune/tasks/02-03-test/prd.md", "new"); err != nil {
					t.Fatal(err)
				}
			})

			if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
				t.Fatal(err)
			}
			moved := filepath.Join(TasksDir(root), "02-03-moved")
			got, err := ReadJSONMap(filepath.Join(moved, FileTaskJSON))
			if err != nil || got["name"] != "moved" || confirmed == nil {
				t.Fatalf("rename did not run after completion: %+v, %v", got, err)
			}
			for _, key := range []string{"status", "completedAt", "notes"} {
				if got[key] != confirmed[key] {
					t.Errorf("rename lost confirmed %s: got %v, want %v", key, got[key], confirmed[key])
				}
			}
			linked, err := ReadJSONMap(filepath.Join(child, FileTaskJSON))
			if err != nil || linked["parent"] != "02-03-moved" || linked["status"] != StatusCompleted || !strings.Contains(str(linked["notes"]), "also confirmed") {
				t.Errorf("stale backreference rewrite: %+v, %v", linked, err)
			}
			if !strings.Contains(readFile(t, filepath.Join(moved, FileImplementJL)), ".specrune/tasks/02-03-moved/prd.md") {
				t.Error("rename lost appended context")
			}
		})
	}
}

func TestWorkflowReceiptStatusAfterRebind(t *testing.T) {
	for _, command := range []string{"finish", "set-status"} {
		t.Run(command, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			other := writeTaskForDecompose(t, root, "02-03-other", "other", nil)
			wfBind(t, root, wfPi, wfTask)
			beforeSessionLock(t, root, func() {
				if command == "set-status" {
					if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
						t.Fatal(err)
					}
					wfFixture(t, root)
				}
				wfBind(t, root, wfPi, "02-03-other")
			})
			var err error
			if command == "finish" {
				_, err = FinishTask(root, wfPi, false)
			} else {
				_, err = SetTaskStatus(root, dir, StatusCompleted, "stale")
			}
			if err == nil || ResolveActiveTask(root, wfPi).TaskRef != ".specrune/tasks/02-03-other" {
				t.Error("stale completion accepted after a task or binding change")
			}
			for _, path := range []string{dir, other} {
				data, err := ReadJSONMap(filepath.Join(path, FileTaskJSON))
				if err != nil || data["status"] != StatusPlanning || data["notes"] != nil {
					t.Errorf("changed task while waiting for lock: %+v, %v", data, err)
				}
			}
		})
	}
}

func TestWorkflowReceiptStartAfterMove(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	// 绑定已写，投递回执前移动任务，再让另一个任务占据原名。
	original := tryLockFile
	t.Cleanup(func() { tryLockFile = original })
	tryLockFile = func(f *os.File) error {
		if filepath.Base(f.Name()) == filepath.Base(workflowPath(root))+".lock" {
			tryLockFile = original
			if _, err := RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"}); err != nil {
				t.Fatal(err)
			}
			wfFixture(t, root)
		}
		return original(f)
	}
	res, err := StartTask(root, wfTask, wfPi, "pi", true)
	if err != nil || ResolveActiveTask(root, wfPi).TaskRef != ".specrune/tasks/02-03-moved" {
		t.Fatalf("start lost its original binding: %+v, %v", res, err)
	}
	data, err := ReadJSONMap(filepath.Join(dir, FileTaskJSON))
	if err != nil || data["status"] != StatusPlanning || res.StatusFlip || len(res.Warnings) == 0 {
		t.Errorf("start wrote to another task at the reused name: %+v, %+v, %v", data, res, err)
	}
}
