package cli

// `task start` / `task show` / `context` 展示 worktree 路径的端到端守护（req:sessions-memory#task-worktree-path-record）。
//
// 写入面已在 specrune 包内单测（start_worktree_test.go）；这里守的是**接线**：
// 记录真的从 start 流到 CLI 输出、task show 与 context --json 真的展示，且无值时
// 输出里不出现任何 worktree 痕迹。

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// runGitCLI 在 dir 下跑一条 git 命令，失败即终止用例。
func runGitCLI(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v (%s)", args, err, out)
	}
}

// linkedWorktreeApp 造一个真实 linked git worktree 内的项目 App，返回 app、该
// worktree 根与任务引用。用真 `git worktree add` 确保 MainWorktreeRoot 命中。
//
// `.specrune` 手工铺（identity + 一个 planning 任务），避开 create 的
// git/base_branch 前置，让用例只关心 worktree 记录这一件事。
func linkedWorktreeApp(t *testing.T) (app *App, wtRoot, taskRef string) {
	t.Helper()
	main := t.TempDir()
	runGitCLI(t, main, "init", "-q")
	runGitCLI(t, main, "config", "user.email", "t@example.com")
	runGitCLI(t, main, "config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(main, "seed.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCLI(t, main, "add", "seed.txt")
	runGitCLI(t, main, "commit", "-q", "-m", "seed")

	wtRoot = filepath.Join(t.TempDir(), "wt")
	runGitCLI(t, main, "worktree", "add", "-q", wtRoot)

	workflowDir := filepath.Join(wtRoot, specrune.DirWorkflow)
	taskRef = "10-09-wt"
	taskDir := filepath.Join(workflowDir, "tasks", taskRef)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workflowDir, specrune.FileDeveloper), []byte("name=tester\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"10-09-wt","name":"10-09-wt","title":"wt","description":"d","status":"planning","creator":"tester","assignee":"tester","createdAt":"2026-10-09","branch":null,"worktree_path":null,"decompose_reason":"测试夹具：单点改动，不拆分","notes":"","meta":{}}`
	if err := os.WriteFile(filepath.Join(taskDir, specrune.FileTaskJSON), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	app = &App{Version: "test", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}, Stdin: strings.NewReader(""), Cwd: wtRoot}
	return app, wtRoot, taskRef
}

// wantWorktreePath 把断言值归一到实路径：FindRepoRoot 会对起点做
// EvalSymlinks（paths.go），macOS 的 t.TempDir() 在 /var/folders 下、
// /var 是 /private/var 的 symlink，字面断言会在 /private 前缀上必挂。
// 与 FindRepoRoot 同纪律：解析失败（路径已不存在等）退回 Clean。
func wantWorktreePath(t *testing.T, root string) string {
	t.Helper()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(root)
}

// TestTaskStartRecordsWorktreeInLinkedCheckout：AC1 + R5——start 写盘并给反馈行。
func TestTaskStartRecordsWorktreeInLinkedCheckout(t *testing.T) {
	app, wtRoot, ref := linkedWorktreeApp(t)
	got := jsonCLI(app, "task", "start", ref, "--context-key", "ck-wt", "--allow-empty-context")
	if got.code != 0 {
		t.Fatalf("task start 退出码 %d\nstdout=%s\nstderr=%s", got.code, got.stdout, got.stderr)
	}
	want := wantWorktreePath(t, wtRoot)
	if !strings.Contains(got.stdout, "已记录 worktree") || !strings.Contains(got.stdout, want) {
		t.Errorf("start 输出缺 worktree 反馈行:\n%s", got.stdout)
	}

	data, err := specrune.ReadJSONMap(filepath.Join(wtRoot, specrune.DirWorkflow, "tasks", ref, specrune.FileTaskJSON))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	if v, _ := data["worktree_path"].(string); v != want {
		t.Errorf("task.json.worktree_path = %v, want %q", data["worktree_path"], want)
	}
}

// TestTaskShowDisplaysWorktreeOnlyWhenSet：AC6 + R8——有值展示（文本 + JSON 键），
// 无值不展示。
func TestTaskShowDisplaysWorktreeOnlyWhenSet(t *testing.T) {
	app, wtRoot, ref := linkedWorktreeApp(t)
	jsonCLI(app, "task", "start", ref, "--context-key", "ck", "--allow-empty-context")
	want := wantWorktreePath(t, wtRoot)

	// --json：worktreePath 键非空。
	jsonGot := jsonCLI(app, "task", "show", ref, "--json")
	var summary struct {
		WorktreePath string `json:"worktreePath"`
	}
	if err := json.Unmarshal([]byte(jsonGot.stdout), &summary); err != nil {
		t.Fatalf("解析 task show --json: %v\n%s", err, jsonGot.stdout)
	}
	if summary.WorktreePath != want {
		t.Errorf("task show --json worktreePath = %q, want %q", summary.WorktreePath, want)
	}

	// 文本：worktree 行存在且带路径。
	textGot := jsonCLI(app, "task", "show", ref)
	if !strings.Contains(textGot.stdout, "worktree:") || !strings.Contains(textGot.stdout, want) {
		t.Errorf("task show 文本缺 worktree 行:\n%s", textGot.stdout)
	}

	// task list --json 走同一个 summaryFrom（R8 单独点名了列表）：worktreePath
	// 必须随之带出，否则「只在 show 里接了线」会漏掉列表这个同族出口。
	listGot := jsonCLI(app, "task", "list", "--json")
	var list struct {
		Tasks []struct {
			Dir          string `json:"dir"`
			WorktreePath string `json:"worktreePath"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(listGot.stdout), &list); err != nil {
		t.Fatalf("解析 task list --json: %v\n%s", err, listGot.stdout)
	}
	found := false
	for _, it := range list.Tasks {
		if it.Dir == ref {
			found = true
			if it.WorktreePath != want {
				t.Errorf("task list --json worktreePath = %q, want %q", it.WorktreePath, want)
			}
		}
	}
	if !found {
		t.Errorf("task list --json 未列出任务 %s，断言前提不成立:\n%s", ref, listGot.stdout)
	}

	// 无值：主检出内建的任务不展示，也不带 JSON 键。
	plainApp, _ := jsonProject(t)
	plainRef := jsonTask(t, plainApp, "wt-none")
	plainJSON := jsonCLI(plainApp, "task", "show", plainRef, "--json")
	if strings.Contains(plainJSON.stdout, "worktreePath") {
		t.Errorf("无值时 task show --json 不该出现 worktreePath 键:\n%s", plainJSON.stdout)
	}
	plainText := jsonCLI(plainApp, "task", "show", plainRef)
	if strings.Contains(plainText.stdout, "worktree:") {
		t.Errorf("无值时 task show 不该出现 worktree 行:\n%s", plainText.stdout)
	}
	// 列表侧同样：主检出内建的任务（worktree_path=null）不得带该键。
	plainList := jsonCLI(plainApp, "task", "list", "--json")
	if strings.Contains(plainList.stdout, "worktreePath") {
		t.Errorf("无值时 task list --json 不该出现 worktreePath 键:\n%s", plainList.stdout)
	}
}

// TestContextJSONIncludesWorktreePathOnlyWhenSet：R8——context --json 的 CurrentTask
// 在记录存在时带 worktreePath 键。
func TestContextJSONIncludesWorktreePathOnlyWhenSet(t *testing.T) {
	app, wtRoot, ref := linkedWorktreeApp(t)
	jsonCLI(app, "task", "start", ref, "--context-key", "ck-ctx", "--allow-empty-context")

	got := jsonCLI(app, "context", "--context-key", "ck-ctx", "--json")
	var payload struct {
		CurrentTask struct {
			WorktreePath string `json:"worktreePath"`
		} `json:"currentTask"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &payload); err != nil {
		t.Fatalf("解析 context --json: %v\n%s", err, got.stdout)
	}
	if payload.CurrentTask.WorktreePath != wantWorktreePath(t, wtRoot) {
		t.Errorf("context --json currentTask.worktreePath = %q, want %q",
			payload.CurrentTask.WorktreePath, wantWorktreePath(t, wtRoot))
	}

	// 无值：主检出内开工的任务，CurrentTask 必须无 worktreePath 键（omitempty）。
	//
	// 必须**真的开工**再断言：不 start 时压根没有活跃任务，`currentTask` 整段缺席，
	// 「无 worktreePath」恒真（把 omitempty 删掉让它恒吐 `"worktreePath":""` 照样绿）。
	// 这里另配一条「命中活跃任务」的前置断言，钉死这个用例的前提真的成立。
	plainApp, _ := jsonProject(t)
	plainRef := jsonTask(t, plainApp, "ctx-none")
	started := jsonCLI(plainApp, "task", "start", plainRef, "--context-key", "ck-none", "--allow-empty-context")
	if started.code != 0 {
		t.Fatalf("主检出 task start 退出码 %d\nstdout=%s\nstderr=%s", started.code, started.stdout, started.stderr)
	}
	plainJSON := jsonCLI(plainApp, "context", "--context-key", "ck-none", "--json")
	var plainPayload struct {
		CurrentTask map[string]any `json:"currentTask"`
	}
	if err := json.Unmarshal([]byte(plainJSON.stdout), &plainPayload); err != nil {
		t.Fatalf("解析无值 context --json: %v\n%s", err, plainJSON.stdout)
	}
	if plainPayload.CurrentTask == nil {
		t.Fatalf("无值用例未命中活跃任务，断言恒真，前提不成立:\n%s", plainJSON.stdout)
	}
	if _, ok := plainPayload.CurrentTask["worktreePath"]; ok {
		t.Errorf("无值时 context --json 不该出现 worktreePath 键:\n%s", plainJSON.stdout)
	}
}
