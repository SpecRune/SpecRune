package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// Each routing fixture declares its host environment instead of inheriting the
// developer's active session. Tests exercise the real CLI exit-code boundary.
func clearRoutingEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"TRELLIS_CONTEXT_ID", "DSH_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_SESSION_ID", "CODEX_THREAD_ID",
		"GEMINI_SESSION_ID", "QODER_SESSION_ID", "KIRO_SESSION_ID", "COPILOT_SESSION_ID", "COPILOT_SESSIONID", "SNOW_SESSION_ID",
		"CURSOR_CONVERSATION_ID", "CURSOR_CONVERSATIONID", "CURSOR_TRANSCRIPT_PATH", "GEMINI_TRANSCRIPT_PATH", "FACTORY_TRANSCRIPT_PATH",
		"DROID_TRANSCRIPT_PATH", "QODER_TRANSCRIPT_PATH", "CODEBUDDY_TRANSCRIPT_PATH",
	} {
		t.Setenv(name, "")
	}
}

func runRoutingCLI(app *App, args ...string) (int, string, string) {
	var out, diagnostics strings.Builder
	call := &App{Version: app.Version, Cwd: app.Cwd, Stdin: app.Stdin, Stdout: &out, Stderr: &diagnostics}
	code := call.Run(args)
	return code, out.String(), diagnostics.String()
}

func TestCLICodexAutomaticSession(t *testing.T) {
	clearRoutingEnvironment(t)
	t.Setenv("CODEX_THREAD_ID", "inner")
	root, app := initProject(t)
	for _, args := range [][]string{
		{"task", "start", trellis.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"},
		{"context", "--mode", "volatile"},
		{"task", "finish", "--json"},
	} {
		code, out, diagnostics := runRoutingCLI(app, args...)
		if code != 0 || !strings.Contains(out, trellis.BootstrapTaskName) {
			t.Fatalf("%v: code=%d out=%s stderr=%s", args, code, out, diagnostics)
		}
		if active := trellis.ResolveActiveTask(root, "codex_inner"); !active.HasTask() {
			t.Fatal("lost automatic Codex binding")
		}
	}
	task, err := trellis.FindTask(root, trellis.BootstrapTaskName)
	if err != nil || task.Status != "completed" {
		t.Fatalf("finish did not complete task: task=%+v err=%v", task, err)
	}
}

func TestCLISessionConflictNoWrites(t *testing.T) {
	for _, conflict := range []struct{ name, value string }{
		{"DSH_SESSION_ID", "outer"}, {"CLAUDE_CODE_SESSION_ID", "outer"},
	} {
		t.Run(conflict.name, func(t *testing.T) {
			clearRoutingEnvironment(t)
			root, app := initProject(t)
			if code, out, diag := runRoutingCLI(app, "task", "start", trellis.BootstrapTaskName, "--allow-empty-context", "--context-key", "codex_inner"); code != 0 {
				t.Fatalf("fixture: %d %s %s", code, out, diag)
			}
			t.Setenv("CODEX_THREAD_ID", "inner")
			t.Setenv(conflict.name, conflict.value)
			// A matching ticket must neither resolve the conflict nor be cleaned up.
			dir := filepath.Join(root, ".specrune", ".runtime", trellis.ShellTicketDirName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte(`{"context_key":"codex_inner","expires_at_epoch":1,"subcommands":[{"name":"current"},{"name":"finish"}]}`), 0o644); err != nil {
				t.Fatal(err)
			}
			before := treeFingerprint(t, root)
			for _, args := range [][]string{
				{"task", "create", "must not exist", "--slug", "must-not-exist", "--description", "blocked"},
				{"task", "start", trellis.BootstrapTaskName, "--allow-empty-context"},
				{"task", "current"}, {"task", "current", "--json"}, {"task", "finish", "--json"},
				{"task", "list", "--json"}, {"task", "show", trellis.BootstrapTaskName, "--json"},
				{"context", "--mode", "volatile"}, {"context", "--json"},
				{"context", "compile", "--role", "implement"}, {"inject", "--quiet"},
				{"session", "record", "--title", "must not record", "--no-commit"},
			} {
				code, out, diag := runRoutingCLI(app, args...)
				if code != 1 || out != "" || !strings.Contains(diag, "会话身份冲突") || !strings.Contains(diag, conflict.name) || !strings.Contains(diag, "CODEX_THREAD_ID") || !strings.Contains(diag, "--context-key") {
					t.Errorf("%v: code=%d out=%q diagnostics=%q", args, code, out, diag)
				}
				if after := treeFingerprint(t, root); after != before {
					t.Fatalf("%v wrote files despite conflict", args)
				}
			}
		})
	}
}

func TestCLISessionExplicitRecovery(t *testing.T) {
	clearRoutingEnvironment(t)
	t.Setenv("DSH_SESSION_ID", "outer")
	t.Setenv("CODEX_THREAD_ID", "inner")
	t.Setenv("TRELLIS_CONTEXT_ID", "unrelated")
	root, app := initProject(t)
	for _, args := range [][]string{
		{"task", "start", trellis.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"}, {"context", "--mode", "volatile"},
		{"session", "record", "--title", "explicit recovery", "--no-commit"},
		{"task", "finish", "--json"},
	} {
		args = append(args, "--context-key", "codex_inner")
		if code, out, diag := runRoutingCLI(app, args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
	if sessions := trellis.ListSessions(root); len(sessions) != 1 || sessions[0]["contextKey"] != "codex_inner" {
		t.Fatalf("cross-session write: %+v", sessions)
	}
}

func TestCLITaskReferenceWithoutSession(t *testing.T) {
	clearRoutingEnvironment(t)
	t.Setenv("DSH_SESSION_ID", "outer")
	t.Setenv("CODEX_THREAD_ID", "inner")
	root, app := initProject(t)
	if code, out, diag := runRoutingCLI(app, "task", "create", "unbound", "--slug", "unbound", "--description", "explicit unbound creation", "--no-start"); code != 0 {
		t.Fatalf("no-start: %d %s %s", code, out, diag)
	}
	if sessions := trellis.ListSessions(root); len(sessions) != 0 {
		t.Fatalf("no-start bound session: %+v", sessions)
	}
	// Validation may report project problems, but must not require a session.
	if _, _, diag := runRoutingCLI(app, "task", "validate", trellis.BootstrapTaskName); strings.Contains(diag, "会话身份冲突") {
		t.Fatal(diag)
	}
}

func TestCLIPackageScopeSessionRouting(t *testing.T) {
	clearRoutingEnvironment(t)
	root, app := initProject(t)
	config := "packages:\n  alpha:\n    path: alpha\n  beta:\n    path: beta\ndefault_package: alpha\n"
	writeScope := func(scope string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"), []byte(config+scope), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeScope("spec_scope: active_task\n")
	for _, fixture := range []struct{ pkg, key string }{{"alpha", "dsh_outer"}, {"beta", "codex_inner"}} {
		task, err := trellis.CreateTask(root, trellis.CreateParams{Title: fixture.pkg, Slug: fixture.pkg, Description: "scope routing", Package: fixture.pkg, NoStart: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := trellis.SetActiveTask(root, task.TaskRef, trellis.ResolveOptions{ContextKeyOverride: fixture.key}); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DSH_SESSION_ID", "outer")
	t.Setenv("CODEX_THREAD_ID", "inner")
	for _, args := range [][]string{{"packages"}, {"packages", "--json"}, {"context", "--mode", "packages"}} {
		before := treeFingerprint(t, root)
		if code, out, diag := runRoutingCLI(app, args...); code != 1 || out != "" || !strings.Contains(diag, "会话身份冲突") {
			t.Fatalf("%v failed to reject conflict: %d %s %s", args, code, out, diag)
		}
		if treeFingerprint(t, root) != before {
			t.Fatalf("%v wrote on conflict", args)
		}
		args = append(args, "--context-key", "codex_inner")
		code, out, diag := runRoutingCLI(app, args...)
		if code != 0 || !strings.Contains(out, "### alpha (default) (out of scope)") || strings.Contains(out, "### beta (out of scope)") {
			t.Fatalf("%v borrowed outer package: %d %s %s", args, code, out, diag)
		}
	}
	// The build/render API must carry a caller's identity even in conflicting env.
	ctx, err := trellis.BuildSessionContext(root, "codex_inner", trellis.SessionBuildOptions{SkipGit: true})
	if err != nil || ctx.ContextKey != "codex_inner" {
		t.Fatalf("build lost identity: ctx=%+v err=%v", ctx, err)
	}
	cfg, err := trellis.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := trellis.ReadActiveTaskPackage(root, ctx.ContextKey); got != "beta" {
		t.Fatalf("explicit package=%q", got)
	}
	if got := trellis.ReadActiveTaskPackage(root, ""); got != "" {
		t.Fatalf("empty identity borrowed package=%q", got)
	}
	for _, info := range trellis.PackagesInfo(root, cfg, ctx.ContextKey) {
		if info.OutOfScope != (info.Name == "alpha") {
			t.Fatalf("wrong explicit scope: %+v", info)
		}
	}
	for _, scope := range []string{"", "spec_scope: [alpha]\n", "spec_scope: all\n"} {
		writeScope(scope)
		if code, out, diag := runRoutingCLI(app, "packages"); code != 0 {
			t.Fatalf("fixed scope %q unnecessarily requires identity: %d %s %s", scope, code, out, diag)
		}
	}
	// Empty/invalid lists fall back to active_task, and therefore need identity.
	for _, scope := range []string{"spec_scope: []\n", "spec_scope: [missing]\n"} {
		writeScope(scope)
		if code, _, diag := runRoutingCLI(app, "packages"); code != 1 || !strings.Contains(diag, "会话身份冲突") {
			t.Fatalf("fallback %q bypassed identity: %d %s", scope, code, diag)
		}
	}
}

func TestCLIGenericSessionOverride(t *testing.T) {
	clearRoutingEnvironment(t)
	t.Setenv("TRELLIS_CONTEXT_ID", "pi_inner")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "outer")
	t.Setenv("CODEX_THREAD_ID", "outer")
	root, app := initProject(t)
	for _, args := range [][]string{
		{"task", "start", trellis.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"}, {"context", "--mode", "volatile"},
		{"session", "record", "--title", "Pi override", "--no-commit"},
		{"task", "finish", "--json"},
	} {
		if code, out, diag := runRoutingCLI(app, args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
	if sessions := trellis.ListSessions(root); len(sessions) != 1 || sessions[0]["contextKey"] != "pi_inner" {
		t.Fatalf("override did not isolate Pi session: %+v", sessions)
	}
}
