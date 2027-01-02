package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/session"
	"specrune/internal/specrune"
	"specrune/internal/task"
)

// Use the production command lists: checking a few examples leaves read-only
// subcommands free to silently execute instead of displaying help.
func TestEverySubcommandHelpShortCircuits(t *testing.T) {
	clearRoutingEnvironment(t)
	for _, group := range rootSubcommandGroups {
		for _, sub := range group.list {
			tokens := []string{"--help", "-h", "help"}
			if group.group == "mem" {
				// A search term/session ID named help is data, not a help request.
				tokens = tokens[:2]
			}
			for _, token := range tokens {
				t.Run(group.group+"/"+sub+"/"+token, func(t *testing.T) {
					app := newHelpApp(t) // No project and no required arguments.
					want := newHelpApp(t)
					if code := want.Run([]string{group.group, "--help"}); code != 0 {
						t.Fatalf("group help: %d", code)
					}
					wantOut := want.Stdout.(*bytes.Buffer).String()
					before := treeFingerprint(t, app.Cwd)
					code := app.Run([]string{group.group, sub, token})
					if code != 0 || app.Stdout.(*bytes.Buffer).String() != wantOut || app.Stderr.(*bytes.Buffer).Len() != 0 {
						t.Fatalf("expected the subcommand's help and exit 0; got %d stdout=%q stderr=%q", code, app.Stdout, app.Stderr)
					}
					if treeFingerprint(t, app.Cwd) != before {
						t.Fatal("help wrote files")
					}
				})
			}
		}
	}
	for _, args := range [][]string{
		{"tasks", "--help"}, {"task", "ls", "-h"}, {"task", "get", "help"},
		{"snapshots", "show", "--help"}, {"snapshot", "ls", "-h"}, {"snapshot", "get", "help"},
		{"session", "add", "--help"},
	} {
		app := newHelpApp(t)
		if code := app.Run(args); code != 0 || !strings.Contains(app.Stdout.(*bytes.Buffer).String(), "用法:") {
			t.Fatalf("alias help %v: exit=%d stdout=%q stderr=%q", args, code, app.Stdout, app.Stderr)
		}
	}
}

func TestHelpTokensRemainArguments(t *testing.T) {
	clearRoutingEnvironment(t)
	app, root, _ := newGapTestApp(t)
	for _, title := range []string{"help", "--help"} {
		args := []string{"task", "create"}
		if title == "help" {
			args = append(args, title)
		}
		args = append(args, "--slug", strings.TrimLeft(title, "-"), "--description=--help", "--no-start", "--force")
		if title != "help" {
			args = append(args, "--", title)
		}
		if code, out, diag := runRoutingCLI(app, args...); code != 0 || strings.Contains(out, "任务全生命周期管理") {
			t.Fatalf("literal title %q: %d %s %s", title, code, out, diag)
		}
	}
	// task show resolves a literal directory named help; bare slug lookup is
	// intentionally outside this help contract.
	created, err := task.ResolveTaskDir("help", root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(created, filepath.Join(root, ".specrune", "tasks", "help")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"task", "show", "--json", "--", "help"},
		{"task", "show", "help", "--json"},
		{"task", "list", "--status", "help", "--json"},
		{"task", "list", "--status=--help", "--json"},
		{"task", "list-context", "--", "help"},
		{"task", "validate", "--", "help"},
		{"session", "log", "--grep", "help", "--json"},
		{"session", "log", "--grep=--help", "--json"},
	} {
		before := treeFingerprint(t, root)
		code, out, diag := runRoutingCLI(app, args...)
		if code != 0 || strings.Contains(out, "用法:") {
			t.Fatalf("data token became help: %v: %d %s %s", args, code, out, diag)
		}
		if treeFingerprint(t, root) != before {
			t.Fatalf("query wrote files: %v", args)
		}
	}
	for _, args := range [][]string{
		{"task", "show", "--", "--help"},
		{"snapshot", "show", "--", "--help"},
		{"snapshot", "diff", "--", "help", "missing"},
		{"task", "list-archive", "--", "help"},
		{"session", "record", "--", "help"},
	} {
		code, out, _ := runRoutingCLI(app, args...)
		if code == 0 || strings.Contains(out, "用法:") {
			t.Fatalf("terminator token became help: %v: %d %s", args, code, out)
		}
	}
	seedSpec(t, root)
	compiled, err := session.CompileContext(session.CompileParams{RepoRoot: root, Agent: "research"})
	if err != nil {
		t.Fatal(err)
	}
	id := compiled.Snapshot.Meta.ID
	for _, args := range [][]string{
		{"snapshot", "list", "--json"},
		{"snapshot", "show", id, "--json"},
		{"snapshot", "diff", id, id, "--json"},
	} {
		before := treeFingerprint(t, root)
		code, out, diag := runRoutingCLI(app, args...)
		if code != 0 || !json.Valid([]byte(out)) {
			t.Fatalf("snapshot query %v: %d %s %s", args, code, out, diag)
		}
		if treeFingerprint(t, root) != before {
			t.Fatalf("snapshot query wrote files: %v", args)
		}
	}
}

func TestInitHelpHasNoPlatformRegistry(t *testing.T) {
	app := newHelpApp(t)
	if code := app.Run([]string{"init", "--help"}); code != 0 {
		t.Fatal(code)
	}
	out := app.Stdout.(*bytes.Buffer).String()
	for _, banned := range []string{"--platform", "--pi", "--opencode", "--codex", "--dsh"} {
		if strings.Contains(out, banned) {
			t.Errorf("init 帮助仍提到已删除的平台旗标 %s:\n%s", banned, out)
		}
	}
	// 安装指引首选 npx 形式，且必须覆盖仍走 npx 安装器的宿主包；
	// 全局安装只作为可选等价做法。dsh 是标准组合包，不走 npx 安装器。
	for _, pkg := range pluginInstallerPackageNames() {
		if want := "npx " + pkg + " install"; !strings.Contains(out, want) {
			t.Errorf("init help 未给出 %s 的 npx 安装指引（缺 %q）", pkg, want)
		}
	}
	if strings.Contains(out, "npx specrune-dsh-host install") {
		t.Errorf("init help 仍把 dsh 当 npx 安装器：\n%s", out)
	}
	for _, want := range []string{
		"npm i -g specrune-<包> && specrune-<host> install",
		"DSH 的 Plugins 页",
		"specrune-dsh-host",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("init help 缺安装指引（缺 %q）", want)
		}
	}
	for _, banned := range []string{"npm i -g specrune-opencode", "落成 npm 全局"} {
		if strings.Contains(out, banned) {
			t.Errorf("init help 仍把全局安装当首选或声称 npx 会落成全局安装（%q）", banned)
		}
	}
}

func TestHelpSemanticContracts(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []string
		absent  []string
	}{
		{"uninstall", []string{"整个 .specrune/", "不自动备份"}, []string{"用户数据（保留）"}},
		{"task", []string{"--package <包名>"}, []string{"--package NAME=PATH"}},
		{"context", []string{"省略时使用当前会话的活跃任务", "没有任务时", "--package <pkg,...>", "仅 research"}, []string{"省略时 research 走规范目录树概览"}},
	} {
		t.Run(tc.command, func(t *testing.T) {
			app := newHelpApp(t)
			if code := app.Run([]string{tc.command, "--help"}); code != 0 {
				t.Fatal(code)
			}
			out := app.Stdout.(*bytes.Buffer).String()
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing semantic detail %q", want)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(out, absent) {
					t.Errorf("stale semantic detail %q", absent)
				}
			}
		})
	}
}

func TestTaskCreateHelpPackageMatchesBehavior(t *testing.T) {
	clearRoutingEnvironment(t)
	app, root, _ := newGapTestApp(t)
	config := "packages:\n  api:\n    path: services/api\n  web:\n    path: apps/web\n"
	if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	before := treeFingerprint(t, root)
	args := []string{"task", "create", "package", "--slug", "package", "--description", "package syntax", "--no-start", "--json", "--package"}
	if code, _, diag := runRoutingCLI(app, append(args, "api=services/api")...); code != 1 || !strings.Contains(diag, "未知的包") {
		t.Fatalf("NAME=PATH should fail: %d %s", code, diag)
	}
	if treeFingerprint(t, root) != before {
		t.Fatal("invalid package wrote files")
	}
	code, out, diag := runRoutingCLI(app, append(args, "api")...)
	if code != 0 {
		t.Fatalf("package name should succeed: %d %s", code, diag)
	}
	var result struct{ TaskDir string }
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	ti, err := task.LoadTask(result.TaskDir)
	if err != nil || ti.Package != "api" {
		t.Fatalf("package was not recorded: task=%+v err=%v", ti, err)
	}
}

func TestContextCompileFallsBackToActiveTask(t *testing.T) {
	clearRoutingEnvironment(t)
	root, app := initProject(t)
	seedSpec(t, root)
	created, err := specrune.CreateTask(root, task.CreateParams{Title: "bound", Slug: "bound", Description: "active task fallback", NoStart: true})
	if err != nil {
		t.Fatal(err)
	}
	const key = "pi_help_fallback"
	if err := session.SetActiveTask(root, created.TaskRef, session.ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatal(err)
	}
	_, parsed := runCompile(t, app, "--role", "implement", "--context-key", key)
	role, ti, context, snapshot := requireKeys(t, parsed)
	if role != "implement" || ti != created.TaskRef || context == "" || snapshot == "" {
		t.Fatalf("did not compile bound task: %v", parsed)
	}
}
