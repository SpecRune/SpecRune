package specrune

import (
	"os"
	"path/filepath"
	"testing"
)

// 在业务操作释放会话锁后、即将取得回执锁前，插入另一条真实命令。
func beforeDelivery(t *testing.T, root string, run func()) {
	t.Helper()
	original := tryLockFile
	t.Cleanup(func() { tryLockFile = original })
	tryLockFile = func(f *os.File) error {
		if filepath.Base(f.Name()) == filepath.Base(workflowPath(root))+".lock" {
			tryLockFile = original
			run()
		}
		return original(f)
	}
}

func TestWorkflowReceiptStartPreflightReuse(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	writeFile(t, filepath.Join(dir, FileDesign), "## Alternatives considered\nAnother approach.\n")
	writeTaskForDecompose(t, root, "02-03-other", "other", nil)
	wfBind(t, root, wfPi, "02-03-other")
	pointer := SessionPath(root, wfPi)
	before := readFile(t, pointer)
	check := checkStartDesign
	t.Cleanup(func() { checkStartDesign = check })
	var seq int
	checkStartDesign = func(dir, root string) (bool, error) {
		missing, err := check(dir, root)
		if err != nil || missing {
			t.Fatalf("invalid fixture: %v, %v", missing, err)
		}
		if _, err := ArchiveTask(root, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
			t.Fatal(err)
		}
		wfFixture(t, root)
		seq = len(wfRead(t, root).Events)
		return false, nil
	}
	if _, err := StartTask(root, wfTask, wfPi, "pi", true); err == nil || readFile(t, pointer) != before || len(wfRead(t, root).Events) != seq {
		t.Error("start bound the replacement task after preflight")
	}
	checkStartDesign = check
	if res, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil || !res.StatusFlip || len(wfRead(t, root).Events) != seq+1 {
		t.Errorf("fresh start did not bind the new task: %+v, %v", res, err)
	}
}

func TestWorkflowReceiptDeferredDelivery(t *testing.T) {
	for _, action := range []string{"finish", "legacy-finish", "bind", "rename", "create"} {
		for _, change := range []string{"same", "rebind", "reuse"} {
			t.Run(action+"/"+change, func(t *testing.T) {
				root := t.TempDir()
				wfFixture(t, root)
				const other = "02-03-other"
				writeTaskForDecompose(t, root, other, "other", nil)
				wfBind(t, root, wfOC, other)
				task, kind := wfTask, "bind"
				switch action {
				case "finish":
					kind = "finish"
					wfBind(t, root, wfPi, task)
				case "legacy-finish":
					kind = "finish"
					writeFile(t, SessionPath(root, wfPi), `{"current_task":".specrune/tasks/02-03-test"}`)
				case "rename":
					wfBind(t, root, wfPi, task)
					task = "02-03-moved"
				case "create":
					task = DatePrefix() + "-created"
				}
				before := -1
				beforeDelivery(t, root, func() {
					switch change {
					case "rebind":
						wfBind(t, root, wfPi, other)
						wfBind(t, root, wfPi, task)
					case "reuse":
						if _, err := ArchiveTask(root, ArchiveParams{Ref: task, SkipBranchValidation: true, NoCommit: true}); err != nil {
							t.Fatal(err)
						}
						writeTaskForDecompose(t, root, task, "replacement", nil)
						wfBind(t, root, wfPi, task)
					}
					before = len(wfRead(t, root).Events)
				})
				var err error
				switch action {
				case "finish", "legacy-finish":
					_, err = FinishTask(root, wfPi, false)
				case "bind":
					_, err = StartTask(root, wfTask, wfPi, "pi", true)
				case "rename":
					_, err = RenameTask(root, RenameParams{Ref: wfTask, NewSlug: "moved"})
				case "create":
					_, err = CreateTask(root, CreateParams{Title: "new", Description: "test", Slug: "created", Assignee: "test", ContextKey: wfPi})
				}
				if err != nil || before < 0 {
					t.Fatalf("no %s delivery: %v", action, err)
				}
				events := wfRead(t, root).Events[before:]
				if change == "same" {
					if len(events) != 1 || events[0].Kind != kind || events[0].TaskRef != ".specrune/tasks/"+task {
						t.Errorf("missing normal %s: %+v", kind, events)
					}
				} else if len(events) != 0 {
					t.Errorf("delayed %s credited to a new binding: %+v", kind, events)
				}
			})
		}
	}
}

func TestWorkflowReceiptStatusContinuity(t *testing.T) {
	for _, action := range []string{"finish", "bind", "finish-unobserved"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			const other = "02-03-other"
			writeTaskForDecompose(t, root, other, "other", nil)
			wfBind(t, root, wfPi, wfTask)
			rebind := func() {
				wfBind(t, root, wfPi, other)
				wfBind(t, root, wfPi, wfTask)
			}
			switch action {
			case "bind":
				beforeDelivery(t, root, rebind)
				if res, err := StartTask(root, wfTask, wfPi, "pi", true); err != nil || res.StatusFlip || len(res.Warnings) == 0 {
					t.Fatalf("stale start changed a new binding: %+v, %v", res, err)
				}
			case "finish":
				beforeSessionLock(t, root, rebind)
				if _, err := FinishTask(root, wfPi, false); err == nil {
					t.Fatal("stale finish accepted after rebind")
				}
			case "finish-unobserved":
				beforeSessionLock(t, root, func() { writeFile(t, filepath.Join(root, FileProjectDisabled), "") })
				if res, err := FinishTask(root, wfPi, false); err != nil || !res.Completed {
					t.Fatalf("optional observation blocked finish: %+v, %v", res, err)
				}
				return
			}
			data, err := ReadJSONMap(filepath.Join(dir, FileTaskJSON))
			if err != nil || data["status"] != StatusPlanning {
				t.Errorf("new binding's status changed: %+v, %v", data, err)
			}
		})
	}
}

func TestWorkflowReceiptCreateDirectoryReuse(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	original := createTaskBranch
	t.Cleanup(func() { createTaskBranch = original })
	var replacement string
	createTaskBranch = func(root string) string {
		name := DatePrefix() + "-created"
		dir := filepath.Join(TasksDir(root), name)
		if err := os.Rename(dir, dir+"-moved"); err != nil {
			t.Fatal(err)
		}
		replacement = filepath.Join(writeTaskForDecompose(t, root, name, "replacement", nil), FileTaskJSON)
		return "main"
	}
	before := readFile(t, SessionPath(root, wfPi))
	_, err := CreateTask(root, CreateParams{Title: "new", Description: "test", Slug: "created", BaseBranch: "main", Assignee: "test", ContextKey: wfPi})
	data, readErr := ReadJSONMap(replacement)
	if err == nil || readErr != nil || data["decompose_reason"] != "replacement" || readFile(t, SessionPath(root, wfPi)) != before {
		t.Errorf("create overwrote or bound a replacement task: %+v, %v", data, err)
	}
}
