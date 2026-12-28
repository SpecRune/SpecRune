package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const goalKey = "codex_unit"
const goalRef = ".specrune/tasks/" + wfTask

func goalFixture(t *testing.T, key string) string {
	t.Helper()
	root := realRootOf(t, t.TempDir())
	dir := wfFixture(t, root)
	writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD())
	writeFile(t, filepath.Join(dir, FilePRD), "# Plan\n")
	if _, err := StartTask(root, wfTask, key, workflowHost(key), true); err != nil {
		t.Fatal(err)
	}
	return root
}

func goalOpen(t *testing.T, root, key string, grants ...string) GoalDecision {
	t.Helper()
	d := GoalGuard(root, key, GoalInput{TaskRef: goalRef, Command: "inspect"})
	if d.Scope == "" || d.Allow {
		t.Fatalf("inspect: %+v", d)
	}
	d = GoalGuard(root, key, GoalInput{TaskRef: goalRef, Command: "authorize", Scope: d.Scope, Grants: grants})
	if d.Reason != "authorized" || d.Allow || d.Run == "" {
		t.Fatalf("authorize: %+v", d)
	}
	return d
}
func goalRequest(d GoalDecision, command string) GoalInput {
	return GoalInput{TaskRef: goalRef, Command: command, Run: d.Run, Revision: d.Revision, Step: d.Step, Action: d.Next, Operation: d.Operation}
}

func TestGoalGuardScope(t *testing.T) {
	for _, key := range []string{goalKey, "dsh_unit"} {
		t.Run(key, func(t *testing.T) {
			root := goalFixture(t, key)
			in := GoalInput{TaskRef: goalRef, Command: "inspect"}
			scope := GoalGuard(root, key, in).Scope
			if scope == "" {
				t.Fatal("no scope")
			}
			in.Command, in.Scope = "authorize", scope
			for _, grants := range [][]string{nil, {"external"}, {"bogus", "implement"}, {"implement", "implement"}} {
				in.Grants = grants
				if out := GoalGuard(root, key, in); out.Run != "" || out.Allow {
					t.Fatalf("grant %+v: %+v", grants, out)
				}
			}
			in.Grants = []string{"implement"}
			other := goalFixture(t, key)
			if out := GoalGuard(other, key, in); out.Run != "" || out.Allow {
				t.Fatalf("cross-tree %+v", out)
			}
			d := goalOpen(t, root, key, "implement")
			r := goalRequest(d, "begin")
			if out := GoalGuard(root, key+"x", r); out.Allow || out.Run != "" {
				t.Fatalf("wrong owner %+v", out)
			}
			for _, action := range []string{"review", "fix", "finish", "archive", "commit", "external", "bogus"} {
				bad := r
				bad.Action = action
				if GoalGuard(root, key, bad).Allow {
					t.Fatal(action)
				}
			}
			bad := r
			bad.Step = "2.2"
			if GoalGuard(root, key, bad).Allow {
				t.Fatal("step")
			}
			if out := GoalGuard(root, key, goalRequest(d, "revoke")); out.Next != "revoked" || out.Allow {
				t.Fatal(out)
			}
			if GoalGuard(root, key, in).Reason != "denied" || GoalGuard(root, key, r).Allow {
				t.Fatal("revoked replay")
			}
		})
	}
}

func TestGoalGuardBinding(t *testing.T) {
	for _, what := range []string{"same-name", "workflow", "prd", "different", "legacy", "lock", "corrupt", "metadata"} {
		t.Run(what, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			d := goalOpen(t, root, goalKey, "implement")
			dir := filepath.Join(root, goalRef)
			file := filepath.Join(WorkflowDir(root), DirRuntime, "goal-v1.json")
			switch what {
			case "same-name":
				if err := os.Rename(dir, dir+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.CopyFS(dir, os.DirFS(dir+"-old")); err != nil {
					t.Fatal(err)
				}
			case "workflow":
				writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), DefaultWorkflowMD()+"\n")
			case "prd":
				writeFile(t, filepath.Join(dir, FilePRD), "other")
			case "metadata":
				writeFile(t, filepath.Join(dir, FileTaskJSON), `{"status":"in_progress","id":"new"}`)
			case "different":
				writeTaskForDecompose(t, root, "02-04-next", "other", nil)
				wfBind(t, root, goalKey, "02-04-next")
				wfBind(t, root, goalKey, wfTask)
			case "legacy":
				if err := os.Mkdir(filepath.Join(filepath.Dir(file), "codex-goal"), 0o700); err != nil {
					t.Fatal(err)
				}
			case "lock":
				l, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now())
				if err != nil {
					t.Fatal(err)
				}
				defer l.release()
			case "corrupt":
				writeFile(t, file, `{"State":{}`)
			}
			before, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if got := GoalGuard(root, goalKey, goalRequest(d, "begin")); got.Allow {
				t.Fatalf("%s should stop %+v", what, got)
			}
			if after, err := os.ReadFile(file); err != nil || string(before) != string(after) {
				t.Fatal("state rewritten")
			}
		})
	}
}

func TestGoalGuardPendingRevoked(t *testing.T) {
	root := goalFixture(t, goalKey)
	d := goalOpen(t, root, goalKey, "implement")
	pending := GoalGuard(root, goalKey, goalRequest(d, "begin"))
	if !pending.Allow {
		t.Fatal(pending)
	}
	if got := GoalGuard(root, goalKey, goalRequest(d, "revoke")); got.Next != "revoked" {
		t.Fatal(got)
	}
	if got := GoalGuard(root, goalKey, goalRequest(pending, "confirm")); got.Allow || got.Next != "revoked" {
		t.Fatal(got)
	}
	const another = "02-04-next"
	dir := writeTaskForDecompose(t, root, another, "other", nil)
	writeFile(t, filepath.Join(dir, FilePRD), "next")
	if _, err := StartTask(root, another, goalKey, "codex", true); err != nil {
		t.Fatal(err)
	}
	if out := GoalGuard(root, goalKey, GoalInput{Command: "inspect", TaskRef: ".specrune/tasks/" + another}); out.Reason != "unresolved" || out.Scope != "" {
		t.Fatalf("unresolved action lost %+v", out)
	}
}

func TestGoalGuardTransitions(t *testing.T) {
	for _, template := range WorkflowTemplates() {
		t.Run(template.ID, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), template.Content)
			actions := []string{"implement", "review", "commit", "external", "finish"}
			if template.ID == "tdd" {
				actions = append([]string{"test"}, actions...)
			}
			d := goalOpen(t, root, goalKey, actions...)
			ledger := filepath.Join(root, goalRef, "review.md")
			for i, action := range actions {
				if d.Next != action || d.Step == "" {
					t.Fatalf("want %s: %+v", action, d)
				}
				req := goalRequest(d, "begin")
				d = GoalGuard(root, goalKey, req)
				if !d.Allow || d.Operation == "" || GoalGuard(root, goalKey, req).Allow {
					t.Fatalf("only once: %+v", d)
				}
				confirm := goalRequest(d, "confirm")
				if out := GoalGuard(root, goalKey, confirm); out.Reason != "evidence" {
					t.Fatalf("no evidence %+v", out)
				}
				switch action {
				case "review":
					raw := strings.Replace(goalRoundFixture(1, "green"), fmt.Sprintf("%032x", 1), d.Operation, 1)
					writeFile(t, ledger, strings.TrimSuffix(raw, "Verdict: green\n"))
					if got := GoalGuard(root, goalKey, confirm); got.Reason != "evidence" {
						t.Fatal(got)
					}
					writeFile(t, ledger, raw)
				case "finish":
					if _, err := FinishTask(root, goalKey, false); err != nil {
						t.Fatal(err)
					}
				default:
					confirm.Evidence = fmt.Sprintf("%032x", i+1)
				}
				d = GoalGuard(root, goalKey, confirm)
				if d.Allow || d.Reason != "confirmed" {
					t.Fatalf("%s %+v", action, d)
				}
			}
			if d.Next != "archive" || GoalGuard(root, goalKey, goalRequest(d, "begin")).Allow {
				t.Fatal("finish must not grant archive")
			}
		})
	}
}

func TestGoalGuardLostRecord(t *testing.T) {
	root := goalFixture(t, goalKey)
	in := GoalInput{TaskRef: goalRef, Command: "inspect"}
	d := GoalGuard(root, goalKey, in)
	replay := GoalInput{TaskRef: goalRef, Command: "authorize", Scope: d.Scope, Grants: []string{"implement"}}
	a := GoalGuard(root, goalKey, replay)
	if b := GoalGuard(root, goalKey, goalRequest(a, "begin")); !b.Allow {
		t.Fatal(b)
	}
	file := filepath.Join(WorkflowDir(root), DirRuntime, "goal-v1.json")
	if err := os.Rename(file, file+".backup"); err != nil {
		t.Fatal(err)
	}
	if got := GoalGuard(root, goalKey, replay); got.Reason == "authorized" || got.Allow {
		t.Fatal("replayed a consent after record loss")
	}
	if got := GoalGuard(root, goalKey, in); got.Scope == "" || got.Scope == d.Scope {
		t.Fatal("missing a fresh consent after record loss")
	}
}

func TestGoalGuardWriteFailure(t *testing.T) {
	root := goalFixture(t, goalKey)
	d := goalOpen(t, root, goalKey, "implement")
	file := filepath.Join(WorkflowDir(root), DirRuntime, "goal-v1.json")
	s, ok := loadGoal(file)
	if !ok || s.Run != d.Run {
		t.Fatal("missing authorization")
	}
	// 用目录作为替换目标，让原子写在临时文件已落盘之后失败。
	if got := s.save(filepath.Dir(file), "reserved"); got.Allow || got.Reason != "storage" {
		t.Fatal(got)
	}
	before, ok := loadGoal(file)
	if !ok || before.Revision != d.Revision || before.Pending != "" {
		t.Fatal("partially written state")
	}
}

func TestGoalGuardPlanningAuthority(t *testing.T) {
	t.Run("dispatch", func(t *testing.T) {
		root := goalFixture(t, "dsh_guard")
		file := filepath.Join(WorkflowDir(root), FileConfig)
		writeFile(t, file, "dispatch:\n  mode: auto\n")
		d := goalOpen(t, root, "dsh_guard", "implement")
		writeFile(t, file, "dispatch:\n  mode: inline\n")
		if a := GoalGuard(root, "dsh_guard", goalRequest(d, "begin")); a.Allow || a.Reason != "changed" {
			t.Fatalf("dispatch mode changed %+v", a)
		}
	})
	t.Run("linked", func(t *testing.T) {
		root := goalFixture(t, goalKey)
		writeFile(t, filepath.Join(WorkflowDir(root), FileConfig), "external_tracker:\n  type: github\n  mode: online\n  owner: o\n  project: r\n")
		if !IsOnlineTracker(root) {
			t.Fatal("expected online fixture")
		}
		local := GoalInput{Command: "inspect", TaskRef: goalRef}
		if d := GoalGuard(root, goalKey, local); d.Scope == "" {
			t.Fatal("unlinked local plan must remain available")
		}
		file := filepath.Join(root, goalRef, FileTaskJSON)
		writeFile(t, file, `{"id":"item","status":"in_progress","meta":{"tracker":"github:o/r#9"}}`)
		if d := GoalGuard(root, goalKey, local); d.Scope != "" || d.Reason != "plan" {
			t.Fatalf("residual local plan cannot be authoritative %+v", d)
		}
	})
}
