package specrune

// `task start` 记录 worktree 路径的守护（req:sessions-memory#task-worktree-path-record）。
//
// 写入是「只填空」的纯新增：linked worktree 内开工记下根绝对路径，主检出内保持
// null，已有值绝不覆盖。断言落到 task.json 的字节与 StartResult.Worktree 上——
// 「代码里出现了 worktree_path」不等于盘上真的写了。

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/install"
)

// startWorktreeFixture 在 linked worktree 内建一个带 task.json 的活跃任务。
//
// 复用 worktree_test.go 的合成夹具（`<main>/.git/worktrees/wt` + `<wt>/.git`
// 文件），它已被 TestMainWorktreeRoot 证明能真正命中 MainWorktreeRoot——不引
// git 前置，布局可穷举。
func startWorktreeFixture(t *testing.T, name string) (mainRoot, wtRoot, taskJSON string) {
	t.Helper()
	mainRoot, wtRoot = fixtureWorktree(t)
	taskDir := filepath.Join(disk.TasksDir(wtRoot), name)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	taskJSON = filepath.Join(taskDir, disk.FileTaskJSON)
	writeFile(t, taskJSON, `{"title":"wt","description":"d","status":"planning","branch":null,"worktree_path":null}`)
	return mainRoot, wtRoot, taskJSON
}

// TestStartTaskRecordsWorktreePath：AC1——worktree 内 + 空字段 → 写入该 checkout
// 根的绝对路径，且 StartResult 如实回报。
func TestStartTaskRecordsWorktreePath(t *testing.T) {
	_, wtRoot, taskJSON := startWorktreeFixture(t, "10-09-wt")

	res, err := StartTask(wtRoot, "10-09-wt", "ck-wt", "", true)
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	want := filepath.Clean(wtRoot)
	if res.Worktree != want {
		t.Errorf("StartResult.Worktree = %q, want %q", res.Worktree, want)
	}
	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	if got := str(data["worktree_path"]); got != want {
		t.Errorf("task.json.worktree_path = %q, want %q", got, want)
	}
}

// TestStartTaskKeepsExistingWorktreePath：AC2——已有非空值时字段逐字节不变，
// 且 StartResult 不回报「本次写了」。
func TestStartTaskKeepsExistingWorktreePath(t *testing.T) {
	_, wtRoot, taskJSON := startWorktreeFixture(t, "10-09-keep")
	const existing = "C:/already/recorded"
	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		t.Fatal(err)
	}
	data["worktree_path"] = existing
	if err := disk.WriteTaskJSON(taskJSON, data); err != nil {
		t.Fatal(err)
	}

	res, err := StartTask(wtRoot, "10-09-keep", "ck-keep", "", true)
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if res.Worktree != "" {
		t.Errorf("已有值不应被回报为本次写入，Worktree = %q", res.Worktree)
	}
	got, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		t.Fatal(err)
	}
	if v := str(got["worktree_path"]); v != existing {
		t.Errorf("已有值被改写: got %q, want %q", v, existing)
	}
}

// TestStartTaskLeavesWorktreePathUnsetInMainCheckout：AC3——主检出内不写，保持 null。
func TestStartTaskLeavesWorktreePathUnsetInMainCheckout(t *testing.T) {
	root := t.TempDir()
	// 普通仓库的 `.git` 是目录；MainWorktreeRoot 据此返回空。
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(disk.TasksDir(root), "10-09-main")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)
	writeFile(t, taskJSON, `{"title":"m","description":"d","status":"planning","worktree_path":null}`)

	res, err := StartTask(root, "10-09-main", "ck-main", "", true)
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if res.Worktree != "" {
		t.Errorf("主检出不应记录 worktree，Worktree = %q", res.Worktree)
	}
	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := data["worktree_path"]; ok && v != nil && str(v) != "" {
		t.Errorf("主检出内 worktree_path 应保持 null，实际 %v", v)
	}
}

// TestStartTaskReadFailureStillSucceeds：AC4 的可移植一半——task.json 读失败时
// start 仍成功语义（返回 nil error）、走 Warnings，且字段（原文）未被改动。
func TestStartTaskReadFailureStillSucceeds(t *testing.T) {
	_, wtRoot, taskJSON := startWorktreeFixture(t, "10-09-bad")
	const malformed = `{"title": "broken", `
	writeFile(t, taskJSON, malformed)

	res, err := StartTask(wtRoot, "10-09-bad", "ck-bad", "", true)
	if err != nil {
		t.Fatalf("读失败不得让 start 失败: %v", err)
	}
	if res.Worktree != "" {
		t.Errorf("读失败时不应回报已记录，Worktree = %q", res.Worktree)
	}
	if len(res.Warnings) == 0 {
		t.Error("读失败必须进 Warnings（不得沉默）")
	}
	raw, rerr := os.ReadFile(taskJSON)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(raw) != malformed {
		t.Errorf("读失败后文件被改动:\n got %q\nwant %q", string(raw), malformed)
	}
}

// TestStartTaskWriteFailureKeepsWorktreePathAndWarns：AC4——写失败不阻断 start，
// 走 Warnings，且字段未被改动。
//
// 用只读父目录注入写失败（WriteFileAtomic 在该目录建临时文件会失败）。Windows
// 的 chmod 不构成写入屏障，与 importbackup_test.go 的同类注入一样跳过。
func TestStartTaskWriteFailureKeepsWorktreePathAndWarns(t *testing.T) {
	if install.IsWindows() {
		t.Skip("Windows 的 chmod 不构成写入屏障，无法注入写失败")
	}
	_, wtRoot, taskJSON := startWorktreeFixture(t, "10-09-fail")
	taskDir := filepath.Dir(taskJSON)
	if err := os.Chmod(taskDir, 0o555); err != nil {
		t.Skipf("无法收紧目录权限，跳过注入用例: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(taskDir, 0o755) })

	res, err := StartTask(wtRoot, "10-09-fail", "ck-fail", "", true)
	if err != nil {
		t.Fatalf("写失败不得让 start 失败: %v", err)
	}
	if res.Worktree != "" {
		t.Errorf("写失败时不应回报已记录，Worktree = %q", res.Worktree)
	}
	if len(res.Warnings) == 0 {
		t.Error("写失败必须进 Warnings（不得沉默）")
	}
	if err := os.Chmod(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := data["worktree_path"]; ok && v != nil && str(v) != "" {
		t.Errorf("写失败后字段被改动: %v", v)
	}
}
