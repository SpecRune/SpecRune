package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

func TestGoalBoundWrites(t *testing.T) {
	for _, action := range []string{"finish", "archive", "record"} {
		for _, scenario := range []string{"ok", "rebound", "revoked", "plan", "owner", "operation", "hook", "empty", "bypass", "ledger"} {
			t.Run(action+"/"+scenario, func(t *testing.T) {
				root, app := initProject(t)
				const key = "pi_fixture"
				ref := ".specrune/tasks/" + createTestTask(t, root)
				if _, err := specrune.StartTask(root, ref, key, "pi", true); err != nil {
					t.Fatal(err)
				}
				put := func(file, content string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if scenario == "hook" {
					event := action
					if action == "record" {
						event = "finish"
					}
					put(".specrune/config.yaml", "hooks:\n  after_"+event+":\n    - echo unexpected\n")
				}
				d := specrune.GoalGuard(root, key, specrune.GoalInput{Command: "inspect", TaskRef: ref})
				d = specrune.GoalGuard(root, key, specrune.GoalInput{
					Command: "authorize", TaskRef: ref, Scope: d.Scope,
					Grants: []string{"implement", "review", "finish", "archive"},
				})
				guard := func(cmd string) {
					t.Helper()
					d = specrune.GoalGuard(root, key, specrune.GoalInput{
						Command: cmd, TaskRef: ref, Run: d.Run, Revision: d.Revision,
						Operation: d.Operation, Step: d.Step, Action: d.Next, Evidence: strings.Repeat("a", 32),
					})
					if d.Reason != map[string]string{"begin": "reserved", "confirm": "confirmed", "revoke": "revoked"}[cmd] {
						t.Fatalf("%s: %+v", cmd, d)
					}
				}
				call := func(owner string, ok bool) {
					t.Helper()
					args := []string{"task", d.Pending, ref, "--context-key", owner, "--json"}
					if scenario == "bypass" && d.Pending == "finish" {
						args = append(args, "--force")
					}
					if scenario != "bypass" && d.Pending == "archive" {
						args = append(args, "--no-commit")
					}
					if action == "record" {
						args = []string{"session", "record", "--repo", root, "--context-key", owner, "--title", "Goal", "--json"}
						if scenario != "bypass" {
							args = append(args, "--no-commit")
						}
					}
					code, out, diag := runRoutingCLI(app, args...)
					if (code == 0) != ok {
						t.Fatalf("success want %v: %d %s %s", ok, code, out, diag)
					}
				}
				guard("begin") // implement
				guard("confirm")
				guard("begin") // review
				put(ref+"/review.md", "### Round 1\nReviewer: specrune-check\nOperation: "+d.Operation+"\nCandidate: green\nVerdict: green\n")
				guard("confirm")
				guard("begin") // finish
				if action == "archive" {
					if _, err := specrune.FinishTask(root, key, false); err != nil {
						t.Fatal(err)
					}
					guard("confirm")
					guard("begin")
				}
				owner := key
				operation := d.Operation
				switch scenario {
				case "rebound":
					other, err := specrune.CreateTask(root, specrune.CreateParams{Title: "Other", Description: "Another", Slug: "other", NoStart: true})
					if err != nil {
						t.Fatal(err)
					}
					for _, name := range []string{other.TaskRef, ref} {
						if err := specrune.SetActiveTask(root, name, specrune.ResolveOptions{ContextKeyOverride: key}); err != nil {
							t.Fatal(err)
						}
					}
				case "revoked":
					guard("revoke")
				case "plan":
					put(ref+"/prd.md", "changed")
				case "owner":
					owner = "pi_other"
					if err := specrune.SetActiveTask(root, ref, specrune.ResolveOptions{ContextKeyOverride: owner}); err != nil {
						t.Fatal(err)
					}
				case "empty":
					operation = ""
				case "ledger":
					put(ref+"/review.md", "changed")
				case "operation":
					operation = strings.Repeat("0", 32)
				}
				t.Setenv("SPECRUNE_GOAL_OPERATION", operation)
				call(owner, scenario == "ok")
				if action == "record" {
					if scenario == "ok" {
						call(owner, false)
					}
					records, err := filepath.Glob(filepath.Join(specrune.SessionRecordsDir(root), "*.md"))
					if err != nil || len(records) != map[bool]int{true: 1, false: 0}[scenario == "ok"] {
						t.Fatalf("unexpected record: %v %v", records, err)
					}
					if scenario == "ok" {
						raw, err := os.ReadFile(records[0])
						if err != nil || !strings.Contains(string(raw), "task: "+filepath.Base(ref)) || !strings.Contains(string(raw), "idempotency_key: goal-"+operation) {
							t.Fatalf("record: %s %v", raw, err)
						}
						return
					}
				}
				if scenario == "ok" {
					call(owner, false)
					guard("confirm")
					return
				}
				data, err := specrune.ReadJSONMap(filepath.Join(root, ref, "task.json"))
				if err != nil || data["status"] != map[string]string{"finish": "in_progress", "record": "in_progress", "archive": "completed"}[action] || specrune.ResolveActiveTask(root, key).TaskRef != ref {
					t.Fatalf("rejected write changed task or pointer: %+v, %v", data, err)
				}
			})
		}
	}
}
