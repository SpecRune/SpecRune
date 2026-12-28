package specrune

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoalRecheck(t *testing.T) {
	root := goalFixture(t, goalKey)
	call := func(in GoalInput) GoalDecision { return GoalGuard(root, goalKey, in) }
	d := goalOpen(t, root, goalKey, "implement", "review", "commit", "finish", "archive")
	for _, action := range []string{"implement", "review", "commit", "finish", "archive"} {
		req := goalRequest(d, "begin")
		req.Action = "recheck"
		if d.Next != action {
			t.Fatalf("unexpected next: %+v", d)
		}
		if action == "implement" || action == "review" {
			if got := call(req); got.Allow || got.Reason != "denied" {
				t.Fatalf("premature recheck: %+v", got)
			}
		} else {
			wrong := req
			wrong.Step = "0.0"
			if got := call(wrong); got.Allow || got.Reason != "denied" {
				t.Fatalf("wrong step: %+v", got)
			}
			r := call(req)
			if !r.Allow || r.Pending != "recheck" || r.Next != action || r.Operation == "" {
				t.Fatalf("expected exclusive recheck before %s: %+v", action, r)
			}
			if got := call(req); got.Allow || got.Reason != "stale" {
				t.Fatalf("replay: %+v", got)
			}
			if got := call(goalRequest(r, "begin")); got.Allow || got.Reason != "pending" {
				t.Fatalf("concurrent close: %+v", got)
			}
			confirm := goalRequest(r, "confirm")
			confirm.Evidence = fmt.Sprintf("%032x", r.Revision)
			if got := call(confirm); got.Reason != "mismatch" {
				t.Fatalf("confirmed %s by mistake: %+v", action, got)
			}
			confirm.Action = "recheck"
			d = call(confirm)
			if d.Reason != "confirmed" || d.Next != action || d.Pending != "" || d.Round != 1 || d.Allow {
				t.Fatalf("recheck changed progress: %+v", d)
			}
			if got := call(confirm); got.Reason != "stale" {
				t.Fatalf("duplicate: %+v", got)
			}
		}
		p := call(goalRequest(d, "begin"))
		if !p.Allow || p.Pending != action {
			t.Fatalf("start %s: %+v", action, p)
		}
		confirm := goalRequest(p, "confirm")
		switch action {
		case "review":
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
		d = call(confirm)
		if d.Reason != "confirmed" {
			t.Fatalf("confirm %s: %+v", action, d)
		}
	}
	if d.Next != "done" {
		t.Fatal(d)
	}
}
