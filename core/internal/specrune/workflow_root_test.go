package specrune

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkflowReceiptRootCase(t *testing.T) {
	for _, tc := range []struct{ name, tail string }{
		{"siblings", ""}, {"ancestor", "project"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			a := filepath.Join(base, "case", tc.tail)
			b := filepath.Join(base, "CASE", tc.tail)
			wfFixture(t, a)
			wfFixture(t, b)
			left, err := os.Stat(a)
			if err != nil {
				t.Fatal(err)
			}
			right, err := os.Stat(b)
			if err != nil {
				t.Fatal(err)
			}
			alias := os.SameFile(left, right)
			t.Logf("same physical directory = %v", alias)
			wfRecord(t, a, wfPi, WorkflowInput{Kind: "active"})
			if _, err := os.Stat(workflowPath(a)); err != nil {
				t.Fatal("receipt not written in the requested physical worktree")
			}
			if _, err := os.Stat(workflowPath(b)); !alias && !os.IsNotExist(err) {
				t.Fatal("first write touched another worktree")
			}
			wfRecord(t, b, wfOC, WorkflowInput{Kind: "active"})
			wa, wb := wfRead(t, a), wfRead(t, b)
			if (wa.Worktree == wb.Worktree) != alias || (wa.Repo == wb.Repo) != alias {
				t.Fatal("repository or worktree identity disagrees with physical directories")
			}
			if alias {
				if wa.Epoch != wb.Epoch || len(wa.Events) != 2 || len(wb.Events) != 2 || wa.Events[0].Host != "pi" || wb.Events[1].Host != "opencode" {
					t.Fatal("aliases of one worktree did not share the same window")
				}
			} else if wa.Epoch == wb.Epoch || len(wa.Events) != 1 || len(wb.Events) != 1 || wa.Events[0].Host != "pi" || wb.Events[0].Host != "opencode" {
				t.Fatal("case-sensitive worktrees shared events")
			}
			if normalized, err := os.Stat(NormalizeRepoRoot(a)); err != nil || !os.SameFile(normalized, left) {
				t.Fatal("root normalization changed physical identity")
			}

			// linked worktree 与各自的主检出共享仓库标识，不能串到相邻主检出。
			linked := filepath.Join(base, "linked")
			wfFixture(t, linked)
			writeGitFile(t, linked, filepath.Join(a, ".git", "worktrees", "linked"))
			wl := wfRead(t, linked)
			if wl.Repo != wa.Repo || wl.Worktree == wa.Worktree || wl.Worktree == wb.Worktree || len(wl.Events) != 0 {
				t.Fatal("wrong physical identity for linked checkout")
			}
		})
	}
}

func TestWorkflowReceiptUnknownRoot(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "CASE")
	wfFixture(t, real)
	wrongCase := filepath.Join(base, "case")
	if _, err := os.Stat(wrongCase); os.IsNotExist(err) {
		if caseLookupDir(base, "case") != "case" {
			t.Error("missing segment redirected to a different physical directory")
		}
		if err := RecordWorkflowEvent(wrongCase, wfPi, WorkflowInput{Kind: "active"}); err == nil {
			t.Error("missing project borrowed a case-sensitive sibling")
		}
		if _, err := os.Stat(workflowPath(real)); !os.IsNotExist(err) {
			t.Fatal("nonexistent root wrote into a different project")
		}
	}
	for _, name := range []string{"uninitialized", "missing"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(base, name)
			if name == "uninitialized" {
				if err := os.Mkdir(root, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
				t.Fatal("observer initialized an unknown project")
			}
			if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
				t.Fatal("read returned a window for an unknown project")
			}
			if _, err := os.Stat(WorkflowDir(root)); !os.IsNotExist(err) {
				t.Fatal("observer created metadata in an unknown project")
			}
		})
	}
}
