package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func goalFile(root string) string {
	return filepath.Join(WorkflowDir(root), DirRuntime, "goal-v1.json")
}

func requireNoGoal(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Lstat(goalFile(root)); !os.IsNotExist(err) {
		t.Fatalf("unexpected shared guard record: %v", err)
	}
}

func TestGoalWorkflowPreview(t *testing.T) {
	for _, template := range WorkflowTemplates() {
		t.Run(template.ID, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), template.Content)
			in := GoalInput{Command: "preview", TaskRef: goalRef}
			p := GoalGuard(root, goalKey, in)
			want := "implement"
			if template.ID == "tdd" {
				want = "test"
			}
			if p.Reason != "consent" || p.Allow || p.Next != want || p.Step != "2.1" || p.Scope == "" || p.Run != "" {
				t.Fatalf("preview: %+v", p)
			}
			if other := GoalGuard(root, goalKey, in); other != p {
				t.Fatalf("preview changed without a write: %+v", other)
			}
			auth := GoalInput{TaskRef: goalRef, Command: "authorize", Scope: p.Scope, Grants: []string{want}}
			if d := GoalGuard(root, goalKey, auth); d.Allow || d.Run != "" {
				t.Fatalf("authorized preview: %+v", d)
			}
			requireNoGoal(t, root)
			in.Command, in.Scope = "inspect", p.Scope
			s := GoalGuard(root, goalKey, in)
			if s.Reason != "consent" || s.Allow || s.Next != p.Next || s.Step != p.Step || s.Scope == "" || s.Scope == p.Scope {
				t.Fatalf("new authorization scope: %+v", s)
			}
			if idle := GoalGuard(root, goalKey, GoalInput{TaskRef: goalRef, Command: "status"}); idle != goalStop("idle") {
				t.Fatalf("exposed seed as a run: %+v", idle)
			}
			if d := GoalGuard(root, goalKey, in); d.Scope != "" || d.Allow {
				t.Fatalf("replayed preview after seed: %+v", d)
			}
			if d := GoalGuard(root, goalKey, auth); d.Allow || d.Run != "" {
				t.Fatalf("authorized preview after seed: %+v", d)
			}
			auth.Scope = s.Scope
			d := GoalGuard(root, goalKey, auth)
			if d.Reason != "authorized" || d.Allow || d.Run == "" {
				t.Fatalf("authorization: %+v", d)
			}
			for _, req := range []GoalInput{in, auth, {Command: "preview", TaskRef: goalRef}} {
				if again := GoalGuard(root, goalKey, req); again.Allow || again.Scope != "" || again.Reason == "authorized" {
					t.Fatalf("replay: %+v", again)
				}
			}
		})
	}
}

func TestGoalWorkflowPreviewRace(t *testing.T) {
	for _, change := range []string{"binding", "owner", "plan", "ledger", "lock", "native", "previous"} {
		t.Run(change, func(t *testing.T) {
			root := goalFixture(t, goalKey)
			key := goalKey
			d := GoalGuard(root, key, GoalInput{Command: "preview", TaskRef: goalRef})
			if d.Scope == "" {
				t.Fatal(d)
			}
			switch change {
			case "binding":
				writeTaskForDecompose(t, root, "02-04-next", "other", nil)
				wfBind(t, root, key, "02-04-next")
				wfBind(t, root, key, wfTask)
			case "owner":
				key = "codex_other"
				wfBind(t, root, key, wfTask)
			case "plan":
				writeFile(t, filepath.Join(root, goalRef, FilePRD), "different")
			case "ledger":
				writeFile(t, filepath.Join(root, goalRef, "review.md"), goalRoundFixture(1, "green"))
			case "lock":
				lock, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now())
				if err != nil {
					t.Fatal(err)
				}
				defer lock.release()
			case "native":
				if err := os.Mkdir(filepath.Join(filepath.Dir(goalFile(root)), "codex-goal"), 0o700); err != nil {
					t.Fatal(err)
				}
			case "previous":
				active := goalOpen(t, root, key, "implement")
				if revoked := GoalGuard(root, key, goalRequest(active, "revoke")); revoked.Reason != "revoked" {
					t.Fatal(revoked)
				}
				before := readFile(t, goalFile(root))
				preview := GoalGuard(root, key, GoalInput{Command: "preview", TaskRef: goalRef})
				if preview.Scope == "" || preview.Scope == d.Scope || before != readFile(t, goalFile(root)) {
					t.Fatalf("preview after revocation: %+v", preview)
				}
			}
			if got := GoalGuard(root, key, GoalInput{Command: "inspect", TaskRef: goalRef, Scope: d.Scope}); got.Allow || got.Scope != "" || got.Run != "" {
				t.Fatalf("stale preview accepted: %+v", got)
			}
			if change != "previous" {
				requireNoGoal(t, root)
			}
		})
	}
}

func TestGoalWorkflowStatus(t *testing.T) {
	root := goalFixture(t, goalKey)
	in := GoalInput{Command: "status", TaskRef: goalRef}
	if d := GoalGuard(root, goalKey, in); d != goalStop("idle") {
		t.Fatal(d)
	}
	if d := GoalGuard(root, "codex_other", in); d != goalStop("binding") {
		t.Fatal(d)
	}
	requireNoGoal(t, root)
	d := goalOpen(t, root, goalKey, "implement")
	writeTaskForDecompose(t, root, "02-05-other", "other", nil)
	wfBind(t, root, "codex_other", "02-05-other")
	otherTask := GoalInput{Command: "status", TaskRef: ".specrune/tasks/02-05-other"}
	if got := GoalGuard(root, "codex_other", otherTask); got != goalStop("identity") {
		t.Fatalf("active run: %+v", got)
	}
	d = GoalGuard(root, goalKey, goalRequest(d, "begin"))
	if !d.Allow {
		t.Fatal(d)
	}
	for _, reason := range []string{"active", "changed", "revoked"} {
		switch reason {
		case "changed":
			writeFile(t, filepath.Join(root, goalRef, FilePRD), "changed")
		case "revoked":
			d = GoalGuard(root, goalKey, goalRequest(d, "revoke"))
		}
		before := readFile(t, goalFile(root))
		expect := GoalGuard(root, goalKey, goalRequest(d, "inspect"))
		got := GoalGuard(root, goalKey, in)
		if got.Allow || got.Reason != reason || got.Run != d.Run || got.Operation != d.Operation || got != expect ||
			got != GoalGuard(root, goalKey, goalRequest(d, "status")) {
			t.Fatalf("%s: %+v", reason, got)
		}
		wrong := in
		wrong.Run = "other"
		for _, other := range []GoalDecision{GoalGuard(root, goalKey, wrong), GoalGuard(root, "codex_other", in),
			GoalGuard(root, goalKey, otherTask), GoalGuard(root, "codex_other", otherTask)} {
			if other != goalStop("identity") {
				t.Fatalf("leaked status: %+v", other)
			}
		}
		if after := readFile(t, goalFile(root)); after != before {
			t.Fatal("status wrote goal record")
		}
	}
}

func checkGoalStatusAfterSwitch(t *testing.T, root string, previous GoalDecision) {
	const next = "02-04-next"
	before := readFile(t, goalFile(root))
	writeTaskForDecompose(t, root, next, "other", nil)
	if _, err := StartTask(root, next, goalKey, "codex", true); err != nil {
		t.Fatal(err)
	}
	in := GoalInput{Command: "status", TaskRef: ".specrune/tasks/" + next}
	if got := GoalGuard(root, goalKey, in); got != goalStop("idle") {
		t.Errorf("new binding after %s: %+v", previous.Next, got)
	}
	if got := GoalGuard(root, "codex_other", in); got != goalStop("identity") {
		t.Fatalf("unbound session: %+v", got)
	}
	wfBind(t, root, "codex_other", next)
	if got := GoalGuard(root, "codex_other", in); got != goalStop("idle") {
		t.Fatalf("independent binding: %+v", got)
	}
	in.Run = previous.Run
	if got := GoalGuard(root, goalKey, in); got != goalStop("identity") {
		t.Fatalf("old run on new task: %+v", got)
	}
	in.TaskRef = goalRef
	in.Run = ""
	old := GoalGuard(root, goalKey, in)
	if old.Run != previous.Run || old.Reason != previous.Next || old.Allow {
		t.Fatalf("lost original result: %+v", old)
	}

	// 归档后原路径可被新目录复用。未归档时切回原目录也会产生新绑定。
	if _, err := os.Stat(filepath.Join(root, goalRef)); os.IsNotExist(err) {
		writeTaskForDecompose(t, root, wfTask, "replacement", nil)
	}
	wfBind(t, root, goalKey, wfTask)
	if got := GoalGuard(root, goalKey, in); got != goalStop("idle") {
		t.Errorf("new binding at old path: %+v", got)
	}
	in.Run = previous.Run
	if got := GoalGuard(root, goalKey, in); got != old {
		t.Fatalf("explicit run: %+v", got)
	}
	if before != readFile(t, goalFile(root)) {
		t.Fatal("status rewrote previous run")
	}
}

func TestGoalWorkflowStatusAfterRevoke(t *testing.T) {
	root := goalFixture(t, goalKey)
	active := goalOpen(t, root, goalKey, "implement")
	revoked := GoalGuard(root, goalKey, goalRequest(active, "revoke"))
	if revoked.Reason != "revoked" || revoked.Pending != "" {
		t.Fatal(revoked)
	}
	checkGoalStatusAfterSwitch(t, root, revoked)
}

func TestGoalWorkflowStatusStaleBinding(t *testing.T) {
	root := goalFixture(t, goalKey)
	active := goalOpen(t, root, goalKey, "implement")
	revoked := GoalGuard(root, goalKey, goalRequest(active, "revoke"))
	if revoked.Reason != "revoked" {
		t.Fatal(revoked)
	}
	if err := os.Rename(filepath.Join(root, goalRef), filepath.Join(root, goalRef+"-old")); err != nil {
		t.Fatal(err)
	}
	writeTaskForDecompose(t, root, wfTask, "replacement", nil)
	if got := GoalGuard(root, goalKey, GoalInput{Command: "status", TaskRef: goalRef}); got != goalStop("binding") {
		t.Fatalf("stale pointer to replacement: %+v", got)
	}
}

func TestGoalWorkflowPause(t *testing.T) {
	root := goalFixture(t, goalKey)
	writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), tddWorkflowMD())
	actions := []string{"test", "implement", "review", "fix"}
	d := goalOpen(t, root, goalKey, actions...)
	for _, action := range actions {
		pending := GoalGuard(root, goalKey, goalRequest(d, "begin"))
		if !pending.Allow || pending.Pending != action {
			t.Fatal(pending)
		}
		pause := goalRequest(pending, "pause")
		pause.Evidence = fmt.Sprintf("%032x", pending.Revision)
		if action == "review" || action == "fix" {
			file := filepath.Join(root, goalRef, "review.md")
			before, err := readReview(root, goalRef)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, file, string(before)+"### changed\n")
			if got := GoalGuard(root, goalKey, pause); got.Reason != "changed" || got.Pending != action {
				t.Fatalf("discarded ledger write: %+v", got)
			}
			writeFile(t, file, string(before))
		}
		paused := GoalGuard(root, goalKey, pause)
		if paused.Allow || paused.Reason != "paused" || paused.Revision != pending.Revision+1 || paused.Next != d.Next ||
			paused.Pending != "" || paused.Operation != "" || paused.Round != d.Round || paused.Run != d.Run {
			t.Fatalf("pause %s: %+v", action, paused)
		}
		for _, req := range []GoalInput{pause, goalRequest(pending, "confirm"), goalRequest(d, "begin")} {
			if replay := GoalGuard(root, goalKey, req); replay.Reason != "stale" || replay.Allow {
				t.Fatalf("replay: %+v", replay)
			}
		}
		d = GoalGuard(root, goalKey, goalRequest(paused, "inspect"))
		if d.Reason != "active" || d.Next != action || d.Pending != "" || d.Revision != paused.Revision {
			t.Fatal(d)
		}
		p := GoalGuard(root, goalKey, goalRequest(d, "begin"))
		if !p.Allow || p.Operation == pending.Operation {
			t.Fatal(p)
		}
		if action == "fix" {
			return
		}
		if action == "review" {
			writeFile(t, filepath.Join(root, goalRef, "review.md"), strings.Replace(goalRoundFixture(1, "red"), fmt.Sprintf("%032x", 1), p.Operation, 1))
		}
		confirm := goalRequest(p, "confirm")
		confirm.StopAtLimit = true
		confirm.Evidence = fmt.Sprintf("%032x", p.Revision)
		d = GoalGuard(root, goalKey, confirm)
		if d.Reason != "confirmed" {
			t.Fatal(d)
		}
	}
}

func TestGoalWorkflowPauseRejected(t *testing.T) {
	root := goalFixture(t, goalKey)
	d := goalOpen(t, root, goalKey, "implement")
	p := GoalGuard(root, goalKey, goalRequest(d, "begin"))
	if !p.Allow {
		t.Fatal(p)
	}
	in := goalRequest(p, "pause")
	in.Evidence = wfOp
	for _, change := range []string{"run", "revision", "operation", "step", "action", "empty", "short", "uppercase", "plan", "revoked"} {
		bad := in
		switch change {
		case "run":
			bad.Run = ""
		case "revision":
			bad.Revision++
		case "operation":
			bad.Operation = ""
		case "step":
			bad.Step = "2.2"
		case "action":
			bad.Action = "review"
		case "empty":
			bad.Evidence = ""
		case "short":
			bad.Evidence = wfOp[1:]
		case "uppercase":
			bad.Evidence = strings.ToUpper(wfOp)
		case "plan":
			writeFile(t, filepath.Join(root, goalRef, FilePRD), "changed")
		case "revoked":
			if got := GoalGuard(root, goalKey, goalRequest(p, "revoke")); got.Reason != "revoked" {
				t.Fatal(got)
			}
		}
		before := readFile(t, goalFile(root))
		got := GoalGuard(root, goalKey, bad)
		if got.Allow || got.Reason == "paused" || got.Operation != p.Operation || before != readFile(t, goalFile(root)) {
			t.Fatalf("%s discarded pending operation: %+v", change, got)
		}
	}
}

func TestGoalWorkflowStopAtLimit(t *testing.T) {
	for _, extra := range [][]string{nil, {"commit"}, {"commit", "external"}, {"finish"}, {"commit", "finish"}, {"finish", "archive"}} {
		actions := append([]string{"implement", "review"}, extra...)
		t.Run(strings.Join(actions, "-"), func(t *testing.T) {
			root := goalFixture(t, goalKey)
			d := goalOpen(t, root, goalKey, actions...)
			for _, action := range actions {
				p := GoalGuard(root, goalKey, goalRequest(d, "begin"))
				if !p.Allow || p.Pending != action {
					t.Fatalf("want %s: %+v", action, p)
				}
				confirm := goalRequest(p, "confirm")
				confirm.StopAtLimit = true
				if p.Round > 0 {
					pause := goalRequest(p, "pause")
					pause.Evidence = wfOp
					if got := GoalGuard(root, goalKey, pause); got.Reason != "denied" || got.Pending != action || got.Allow {
						t.Fatalf("discarded %s: %+v", action, got)
					}
				}
				switch action {
				case "review":
					if got := GoalGuard(root, goalKey, confirm); got.Reason != "evidence" {
						t.Fatalf("skipped review: %+v", got)
					}
					writeFile(t, filepath.Join(root, goalRef, "review.md"), strings.Replace(goalRoundFixture(1, "green"), fmt.Sprintf("%032x", 1), p.Operation, 1))
				case "finish":
					if _, err := FinishTask(root, goalKey, false); err != nil {
						t.Fatal(err)
					}
				case "archive":
					if _, err := ArchiveTask(root, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
						t.Fatal(err)
					}
				default:
					confirm.Evidence = fmt.Sprintf("%032x", p.Revision)
				}
				d = GoalGuard(root, goalKey, confirm)
				if d.Allow || d.Reason != "confirmed" {
					t.Fatalf("%s: %+v", action, d)
				}
			}
			if d.Next != "done" || d.Round != 1 || d.Pending != "" || d.Operation != "" {
				t.Fatalf("expected normal completion: %+v", d)
			}
			for _, command := range []string{"status", "revoke", "begin"} {
				req := goalRequest(d, command)
				if command == "status" {
					req.Run = ""
				}
				if got := GoalGuard(root, goalKey, req); got.Reason != "done" || got.Run != d.Run || got.Allow {
					t.Fatalf("%s: %+v", command, got)
				}
			}
			checkGoalStatusAfterSwitch(t, root, d)
		})
	}
}

func TestGoalWorkflowConcurrentRequests(t *testing.T) {
	root := goalFixture(t, goalKey)
	once := func(in GoalInput, success string) GoalDecision {
		t.Helper()
		start := make(chan struct{})
		results := make(chan GoalDecision, 4)
		for range cap(results) {
			go func() {
				<-start
				results <- GoalGuard(root, goalKey, in)
			}()
		}
		close(start)
		var accepted GoalDecision
		count := 0
		for range cap(results) {
			d := <-results
			if d.Allow != (in.Command == "begin" && d.Reason == success) {
				t.Errorf("unexpected permission: %+v", d)
			}
			if d.Reason == success {
				count++
				accepted = d
			}
		}
		if count != 1 {
			t.Fatalf("%s accepted %d times", in.Command, count)
		}
		return accepted
	}
	p := GoalGuard(root, goalKey, GoalInput{Command: "preview", TaskRef: goalRef})
	s := once(GoalInput{Command: "inspect", TaskRef: goalRef, Scope: p.Scope}, "consent")
	d := once(GoalInput{Command: "authorize", TaskRef: goalRef, Scope: s.Scope, Grants: []string{"implement"}}, "authorized")
	pending := once(goalRequest(d, "begin"), "reserved")
	pause := goalRequest(pending, "pause")
	pause.Evidence = wfOp
	paused := once(pause, "paused")
	retry := once(goalRequest(paused, "begin"), "reserved")
	confirm := goalRequest(retry, "confirm")
	confirm.Evidence = wfOp
	if got := GoalGuard(root, goalKey, confirm); got.Reason != "evidence" {
		t.Fatalf("accepted old pause evidence: %+v", got)
	}
	confirm.Evidence = strings.Repeat("b", 32)
	once(confirm, "confirmed")
}
