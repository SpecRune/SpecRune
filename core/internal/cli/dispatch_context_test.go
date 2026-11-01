package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

func strictDispatchFixture(t *testing.T) (string, *App, string, string) {
	t.Helper()
	clearRoutingEnvironment(t)
	t.Setenv("SPECRUNE_PLATFORM", "")
	t.Setenv(specrune.EnvPlatform, "")
	root, app := initProject(t)
	a := filepath.Join(specrune.TasksDir(root), "10-18-alpha")
	b := filepath.Join(specrune.TasksDir(root), "10-18-beta")
	for _, p := range []string{a, b} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "task.json"), []byte(`{"title":"planning research","status":"planning"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := specrune.SetActiveTask(root, a, specrune.ResolveOptions{ContextKeyOverride: "codex_parent"}); err != nil {
		t.Fatal(err)
	}
	return root, app, a, b
}

// Fingerprints include bindings, task status, dispatch records and snapshots.
func TestCodexDispatchRejectsOtherTaskWithoutWrites(t *testing.T) {
	for _, channel := range []string{"native", "context-key", "override"} {
		for _, flag := range []string{"", "--codex", "--codex=false"} {
			t.Run(channel+"/"+flag, func(t *testing.T) {
				root, app, _, b := strictDispatchFixture(t)
				args := []string{"dispatch", "topic", "--task", b}
				switch channel {
				case "native":
					t.Setenv("CODEX_THREAD_ID", "parent")
				case "context-key":
					args = append(args, "--context-key", "codex_parent")
				case "override":
					t.Setenv(specrune.EnvContextID, "codex_parent")
				}
				if flag != "" {
					args = append(args, flag)
				}
				before := dispatchFingerprint(t, root)
				code, out, diag := runRoutingCLI(app, args...)
				if code != 1 || out != "" || !strings.Contains(diag, "alpha") || !strings.Contains(diag, "beta") || !strings.Contains(diag, "task start") || !strings.Contains(diag, "激活") {
					t.Fatalf("code=%d out=%q diag=%q", code, out, diag)
				}
				if dispatchFingerprint(t, root) != before {
					t.Fatal("rejected dispatch wrote files")
				}
			})
		}
	}
}

func TestCodexDispatchEquivalentTask(t *testing.T) {
	for _, form := range []string{"default", "absolute", "relative", "exact", "suffix", "symlink", "legacy status", "custom status", "automatic"} {
		t.Run(form, func(t *testing.T) {
			root, app, a, _ := strictDispatchFixture(t)
			t.Setenv("CODEX_THREAD_ID", "parent")
			args := []string{"dispatch", "--codex", "topic"}
			target := ""
			switch form {
			case "absolute":
				target = a
			case "relative":
				target = "./.specrune/tasks/10-18-alpha"
			case "exact":
				target = "10-18-alpha"
			case "suffix":
				target = "alpha"
			case "automatic":
				args = []string{"dispatch", "topic"}
			case "legacy status", "custom status":
				status := map[string]string{"legacy status": "done", "custom status": "reviewing"}[form]
				if err := os.WriteFile(filepath.Join(a, "task.json"), []byte(`{"status":"`+status+`"}`), 0o644); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				target = filepath.Join(specrune.TasksDir(root), "alias")
				if err := os.Symlink(a, target); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			if target != "" {
				args = append(args, "--task", target)
			}
			beforeSession, err := os.ReadFile(specrune.SessionPath(root, "codex_parent"))
			if err != nil {
				t.Fatal(err)
			}
			beforeTask, err := os.ReadFile(filepath.Join(a, "task.json"))
			if err != nil {
				t.Fatal(err)
			}
			code, out, diag := runRoutingCLI(app, args...)
			if code != 0 || strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "底单已落: ") {
				t.Fatalf("code=%d out=%q diag=%q", code, out, diag)
			}
			realA, err := filepath.EvalSymlinks(a)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, filepath.Join(realA, ".dispatch", "topic.json")) {
				t.Fatalf("record not under A: %s", out)
			}
			afterSession, _ := os.ReadFile(specrune.SessionPath(root, "codex_parent"))
			afterTask, _ := os.ReadFile(filepath.Join(a, "task.json"))
			if string(afterSession) != string(beforeSession) || string(afterTask) != string(beforeTask) {
				t.Fatal("dispatch changed binding or planning status")
			}
		})
	}
}

func TestCodexDispatchInvalidBindingAndIdentity(t *testing.T) {
	for _, kind := range []string{"no identity", "no binding", "stale", "missing json", "bad json", "missing status", "numeric status", "empty status", "null json", "bad session", "current outside", "conflict", "explicit flag conflict", "other platform", "ambiguous suffix", "tasks root", "missing target", "outside", "symlink escape"} {
		t.Run(kind, func(t *testing.T) {
			root, app, a, _ := strictDispatchFixture(t)
			t.Setenv("CODEX_THREAD_ID", "parent")
			args := []string{"dispatch", "topic", "--task", a}
			switch kind {
			case "no identity":
				t.Setenv("CODEX_THREAD_ID", "")
				args = append(args, "--codex")
			case "no binding":
				t.Setenv("CODEX_THREAD_ID", "unbound")
			case "stale":
				if err := os.RemoveAll(a); err != nil {
					t.Fatal(err)
				}
			case "missing json":
				if err := os.Remove(filepath.Join(a, "task.json")); err != nil {
					t.Fatal(err)
				}
			case "bad json", "missing status", "numeric status", "empty status", "null json":
				body := map[string]string{"bad json": "{", "missing status": `{"title":"missing"}`, "numeric status": `{"status":42}`, "empty status": `{"status":" "}`, "null json": `null`}[kind]
				if err := os.WriteFile(filepath.Join(a, "task.json"), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			case "bad session":
				if err := os.WriteFile(specrune.SessionPath(root, "codex_parent"), []byte("{"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "current outside":
				if err := os.WriteFile(specrune.SessionPath(root, "codex_parent"), []byte(`{"current_task":".specrune/spec"}`), 0o644); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				t.Setenv("CLAUDE_CODE_SESSION_ID", "other")
			case "explicit flag conflict":
				t.Setenv("CODEX_THREAD_ID", "")
				t.Setenv("CLAUDE_CODE_SESSION_ID", "other")
				t.Setenv("DSH_SESSION_ID", "outer")
				args = append(args, "--codex")
			case "other platform":
				args = append(args, "--codex", "--context-key", "pi_other")
			case "ambiguous suffix":
				if err := os.MkdirAll(filepath.Join(specrune.TasksDir(root), "10-19-alpha"), 0o755); err != nil {
					t.Fatal(err)
				}
				args[3] = "alpha"
			case "tasks root":
				args[3] = specrune.TasksDir(root)
			case "missing target":
				args[3] = filepath.Join(specrune.TasksDir(root), "missing")
			case "outside":
				args[3] = root
			case "symlink escape":
				args[3] = filepath.Join(specrune.TasksDir(root), "escape")
				if err := os.Symlink(t.TempDir(), args[3]); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			before := dispatchFingerprint(t, root)
			code, out, diag := runRoutingCLI(app, args...)
			if code != 1 || out != "" {
				t.Fatalf("code=%d out=%q diag=%q", code, out, diag)
			}
			if dispatchFingerprint(t, root) != before {
				t.Fatal("invalid dispatch wrote files")
			}
		})
	}
}

func TestDispatchNonCodexCompatibility(t *testing.T) {
	for _, kind := range []string{"shell", "pi", "noncodex conflict", "explicit override", "environment override", "codex explicit wins", "codex env wins"} {
		t.Run(kind, func(t *testing.T) {
			root, app, a, b := strictDispatchFixture(t)
			args := []string{"dispatch", "topic", "--task", b}
			want := 0
			switch kind {
			case "pi":
				t.Setenv(specrune.EnvContextID, "pi_parent")
			case "noncodex conflict":
				t.Setenv("CLAUDE_CODE_SESSION_ID", "one")
				t.Setenv("DSH_SESSION_ID", "two")
			case "explicit override":
				t.Setenv("CODEX_THREAD_ID", "parent")
				t.Setenv(specrune.EnvContextID, "codex_parent")
				args = append(args, "--context-key", "pi_parent")
			case "environment override":
				t.Setenv("CODEX_THREAD_ID", "parent")
				t.Setenv(specrune.EnvContextID, "pi_parent")
			case "codex explicit wins":
				t.Setenv(specrune.EnvContextID, "pi_parent")
				args = append(args, "--context-key", "codex_parent")
				want = 1
			case "codex env wins":
				t.Setenv("CLAUDE_CODE_SESSION_ID", "other")
				t.Setenv(specrune.EnvContextID, "codex_parent")
				want = 1
			}
			before := dispatchFingerprint(t, root)
			code, out, diag := runRoutingCLI(app, args...)
			if code != want {
				t.Fatalf("code=%d want=%d out=%q diag=%q", code, want, out, diag)
			}
			if want == 1 && dispatchFingerprint(t, root) != before {
				t.Fatal("rejected override wrote files")
			}
			active := specrune.ResolveActiveTask(root, "codex_parent")
			resolved, err := specrune.ResolveTaskRef(active.TaskRef, root)
			realA, _ := filepath.EvalSymlinks(a)
			if err != nil || resolved != realA {
				t.Fatalf("parent binding changed: %+v %v", active, err)
			}
		})
	}
}

func TestCodexDispatchUsageBeforeRepo(t *testing.T) {
	for _, args := range [][]string{{"dispatch", "--codex"}, {"dispatch", "--codex", "../bad"}} {
		app := newDispatchApp(t, t.TempDir())
		code, _, diag := runRoutingCLI(app, args...)
		if code != 2 {
			t.Fatalf("code=%d diag=%q", code, diag)
		}
	}
}

// Keep symlink targets in the fingerprint without treating linked directories as files.
func dispatchFingerprint(t *testing.T, root string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out.WriteString(path + "\n")
		if e.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out.WriteString(target)
			return nil
		}
		if !e.IsDir() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out.Write(raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}
