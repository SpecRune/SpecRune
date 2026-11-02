package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// Each routing fixture declares its host environment instead of inheriting the
// developer's active session. Tests exercise the real CLI exit-code boundary.
func clearRoutingEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		specrune.EnvContextID, "DSH_SESSION_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDE_SESSION_ID", "CODEX_THREAD_ID",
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
		{"task", "start", specrune.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"},
		{"context", "--mode", "volatile"},
		{"task", "finish", "--json"},
	} {
		code, out, diagnostics := runRoutingCLI(app, args...)
		if code != 0 || !strings.Contains(out, specrune.BootstrapTaskName) {
			t.Fatalf("%v: code=%d out=%s stderr=%s", args, code, out, diagnostics)
		}
		if active := specrune.ResolveActiveTask(root, "codex_inner"); !active.HasTask() {
			t.Fatal("lost automatic Codex binding")
		}
	}
	task, err := specrune.FindTask(root, specrune.BootstrapTaskName)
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
			if code, out, diag := runRoutingCLI(app, "task", "start", specrune.BootstrapTaskName, "--allow-empty-context", "--context-key", "codex_inner"); code != 0 {
				t.Fatalf("fixture: %d %s %s", code, out, diag)
			}
			t.Setenv("CODEX_THREAD_ID", "inner")
			t.Setenv(conflict.name, conflict.value)
			// A matching ticket must neither resolve the conflict nor be cleaned up.
			dir := filepath.Join(root, ".specrune", ".runtime", specrune.ShellTicketDirName)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ticket.json"), []byte(`{"context_key":"codex_inner","expires_at_epoch":1,"subcommands":[{"name":"current"},{"name":"finish"}]}`), 0o644); err != nil {
				t.Fatal(err)
			}
			before := treeFingerprint(t, root)
			for _, args := range [][]string{
				{"task", "create", "must not exist", "--slug", "must-not-exist", "--description", "blocked"},
				{"task", "start", specrune.BootstrapTaskName, "--allow-empty-context"},
				{"task", "current"}, {"task", "current", "--json"}, {"task", "finish", "--json"},
				{"task", "list", "--json"}, {"task", "show", specrune.BootstrapTaskName, "--json"},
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
	t.Setenv(specrune.EnvContextID, "unrelated")
	root, app := initProject(t)
	for _, args := range [][]string{
		{"task", "start", specrune.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"}, {"context", "--mode", "volatile"},
		{"session", "record", "--title", "explicit recovery", "--no-commit"},
		{"task", "finish", "--json"},
	} {
		args = append(args, "--context-key", "codex_inner")
		if code, out, diag := runRoutingCLI(app, args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
	if sessions := specrune.ListSessions(root); len(sessions) != 1 || sessions[0]["contextKey"] != "codex_inner" {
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
	if sessions := specrune.ListSessions(root); len(sessions) != 0 {
		t.Fatalf("no-start bound session: %+v", sessions)
	}
	// Validation may report project problems, but must not require a session.
	if _, _, diag := runRoutingCLI(app, "task", "validate", specrune.BootstrapTaskName); strings.Contains(diag, "会话身份冲突") {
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
		task, err := specrune.CreateTask(root, specrune.CreateParams{Title: fixture.pkg, Slug: fixture.pkg, Description: "scope routing", Package: fixture.pkg, NoStart: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := specrune.SetActiveTask(root, task.TaskRef, specrune.ResolveOptions{ContextKeyOverride: fixture.key}); err != nil {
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
	ctx, err := specrune.BuildSessionContext(root, "codex_inner", specrune.SessionBuildOptions{SkipGit: true})
	if err != nil || ctx.ContextKey != "codex_inner" {
		t.Fatalf("build lost identity: ctx=%+v err=%v", ctx, err)
	}
	cfg, err := specrune.LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := specrune.ReadActiveTaskPackage(root, ctx.ContextKey); got != "beta" {
		t.Fatalf("explicit package=%q", got)
	}
	if got := specrune.ReadActiveTaskPackage(root, ""); got != "" {
		t.Fatalf("empty identity borrowed package=%q", got)
	}
	for _, info := range specrune.PackagesInfo(root, cfg, ctx.ContextKey) {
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
	t.Setenv(specrune.EnvContextID, "pi_inner")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "outer")
	t.Setenv("CODEX_THREAD_ID", "outer")
	root, app := initProject(t)
	for _, args := range [][]string{
		{"task", "start", specrune.BootstrapTaskName, "--allow-empty-context"},
		{"task", "current", "--json"}, {"context", "--mode", "volatile"},
		{"session", "record", "--title", "Pi override", "--no-commit"},
		{"task", "finish", "--json"},
	} {
		if code, out, diag := runRoutingCLI(app, args...); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
	if sessions := specrune.ListSessions(root); len(sessions) != 1 || sessions[0]["contextKey"] != "pi_inner" {
		t.Fatalf("override did not isolate Pi session: %+v", sessions)
	}
}

// recordFrontmatter 读唯一一条会话记录的 frontmatter 里某个键的取值。
//
// 直接读磁盘而不是走读侧 API：断言点是「这次 record 到底写出了什么」，
// 经一层派生（时间线投影 / 会话指针）会把最要紧的那段静默清零。
func recordFrontmatter(t *testing.T, root, key string) string {
	t.Helper()
	dir := specrune.SessionRecordsDir(root)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("应恰好写出一条记录，实际 %d 条（err=%v）", len(files), err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	prefix := key + ": "
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if after, ok := strings.CutPrefix(line, prefix); ok {
			return strings.TrimSpace(after)
		}
	}
	t.Fatalf("记录里没有 frontmatter 键 %q:\n%s", key, raw)
	return ""
}

// writeShellTicketFixture 落一张尚未过期、归属本仓库的 shell 票据。
func writeShellTicketFixture(t *testing.T, root, contextKey string, subs string) {
	t.Helper()
	dir := filepath.Join(root, ".specrune", ".runtime", specrune.ShellTicketDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// expires_at_epoch 远在未来：这里要验的是「票据通道通不通」，不是 TTL。
	ticket := `{"context_key":"` + contextKey + `","expires_at_epoch":4102444800,"subcommands":[` + subs + `]}`
	if err := os.WriteFile(filepath.Join(dir, "oc.json"), []byte(ticket), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCLISessionRecordCarriesResolvedPlatform 覆盖 platform 接线的 CLI 边界。
//
// 回归形态：cmdSessionRecord 解析出 platform 后用 `_` 丢掉，AddSession 再自己
// DetectPlatform()——而 OpenCode 的 bash 里没有任何它认的环境变量，于是
// `platform:` 逐条为空（实测 66/66 条全空，含有值的 session 键那条也一样空）。
func TestCLISessionRecordCarriesResolvedPlatform(t *testing.T) {
	clearRoutingEnvironment(t)
	// 让 AddSession 侧的 DetectPlatform() 必然返回空串：值只可能来自 CLI 解析结果。
	t.Setenv("SPECRUNE_PLATFORM", "")
	t.Setenv(specrune.EnvPlatform, "")
	root, app := initProject(t)

	if code, out, diag := runRoutingCLI(app, "session", "record", "--title", "平台接线",
		"--context-key", "opencode_ses_x", "--no-commit"); code != 0 {
		t.Fatalf("record: %d %s %s", code, out, diag)
	}

	if got := recordFrontmatter(t, root, "platform"); got != "opencode" {
		t.Errorf("platform=%q，CLI 边界解析出的平台没有顺着 Params 传下去", got)
	}
	if got := recordFrontmatter(t, root, "session"); got != "opencode_ses_x" {
		t.Errorf("session=%q", got)
	}
}

// TestCLISessionRecordTaskFieldFollowsFinishWorkOrder 把 finish-work 的顺序钉在
// **行为**上，而不只是在文本上。
//
// 断言点是「记录到底能不能说出这次会话属于哪个任务」：新顺序（record 先于
// finish/archive）拿到 task，旧顺序（archive 先于 record）拿不到。两侧都跑，
// 是为了让这条断言不会在两种实现下同时为真——只断言「非空」的话，把顺序改回去
// 仍然会绿。
//
// 两条命令都带**同一个** `--context-key`：活跃任务是按会话键存的指针，
// ResolveActiveTaskFull 在 contextKey 为空时根本不查指针（active.go:1038）。
// 真实会话里这个键来自票据或注入变量（req:injection-runtime#shell-ticket-contract），
// 这里显式给出以免把「无身份」误读成「顺序不对」。
func TestCLISessionRecordTaskFieldFollowsFinishWorkOrder(t *testing.T) {
	const key = "opencode_ses_order"
	// archive 后指针被清掉，两个用例必须各自独立建仓库。
	t.Run("先记录后归档：新顺序", func(t *testing.T) {
		clearRoutingEnvironment(t)
		root, app := initProject(t)
		if code, out, diag := runRoutingCLI(app, "task", "start", specrune.BootstrapTaskName, "--allow-empty-context", "--context-key", key); code != 0 {
			t.Fatalf("task start: %d %s %s", code, out, diag)
		}
		if code, out, diag := runRoutingCLI(app, "session", "record", "--title", "新顺序", "--no-commit", "--context-key", key); code != 0 {
			t.Fatalf("session record: %d %s %s", code, out, diag)
		}
		if got := recordFrontmatter(t, root, "task"); got != specrune.BootstrapTaskName {
			t.Errorf("task=%q，记录应写出本次会话所属任务", got)
		}
	})

	t.Run("先归档后记录：旧顺序丢失归属", func(t *testing.T) {
		clearRoutingEnvironment(t)
		root, app := initProject(t)
		if code, out, diag := runRoutingCLI(app, "task", "start", specrune.BootstrapTaskName, "--allow-empty-context", "--context-key", key); code != 0 {
			t.Fatalf("task start: %d %s %s", code, out, diag)
		}
		if code, out, diag := runRoutingCLI(app, "task", "finish", "--context-key", key); code != 0 {
			t.Fatalf("task finish: %d %s %s", code, out, diag)
		}
		if code, out, diag := runRoutingCLI(app, "task", "archive", specrune.BootstrapTaskName); code != 0 {
			t.Fatalf("task archive: %d %s %s", code, out, diag)
		}
		// 命令仍然退出码 0 —— 这正是它此前无人发现的原因。
		if code, out, diag := runRoutingCLI(app, "session", "record", "--title", "旧顺序", "--no-commit", "--context-key", key); code != 0 {
			t.Fatalf("session record: %d %s %s", code, out, diag)
		}
		if got := recordFrontmatter(t, root, "task"); got != "" {
			t.Errorf("task=%q，此用例断言的是归档已清指针后的空值；非空说明归档不再清指针", got)
		}
	})
}

// TestCLISessionRecordReadsShellTicket 覆盖 OpenCode 下的 session 身份。
//
// 回归形态是**结构上读不到**：cmdSessionRecord 走 a.session(flags)——不带票据
// 参数，票据查找根本不进入；而票据写端正则与白名单都只认 task 的
// start/current/finish。于是 OpenCode 里 `session record` 恒无身份（实测
// 65/66 条为空），Pi 靠注入 SPECRUNE_CONTEXT_ID 反而正常（旧名只读回退）。
func TestCLISessionRecordReadsShellTicket(t *testing.T) {
	clearRoutingEnvironment(t)
	t.Setenv("SPECRUNE_PLATFORM", "")
	t.Setenv(specrune.EnvPlatform, "")
	root, app := initProject(t)
	writeShellTicketFixture(t, root, "opencode_ses_ticket", `{"name":"record"}`)

	if code, out, diag := runRoutingCLI(app, "session", "record", "--title", "票据身份",
		"--no-commit"); code != 0 {
		t.Fatalf("record: %d %s %s", code, out, diag)
	}

	if got := recordFrontmatter(t, root, "session"); got != "opencode_ses_ticket" {
		t.Errorf("session=%q，存在有效票据时 session record 仍解析不出 contextKey", got)
	}
	// 平台同样由票据推出的 contextKey 前缀兜底，不必再设环境变量。
	if got := recordFrontmatter(t, root, "platform"); got != "opencode" {
		t.Errorf("platform=%q", got)
	}
}
