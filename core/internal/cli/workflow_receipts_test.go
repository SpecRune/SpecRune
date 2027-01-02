package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/ipc"
	"specrune/internal/specrune"
	"specrune/internal/workflow"
)

// 从真实协议读回，不依赖领域层的私有存储结构。
func receiptFrame(method string, params map[string]any) map[string]any {
	return map[string]any{"id": 17, "method": "workflow." + method, "params": params}
}

func readReceiptWindow(t *testing.T, root string) map[string]any {
	t.Helper()
	response := serveHook(t, root, []map[string]any{receiptFrame("read", map[string]any{"repoRoot": root})})[0]
	window, ok := response["window"].(map[string]any)
	if !ok || response["protocol"] != float64(1) || response["error"] != nil {
		t.Fatalf("workflow.read 没有返回可读窗口: %+v", response)
	}
	return window
}

func TestWorkflowReceiptBridge(t *testing.T) {
	root, _ := initProject(t)
	other, _ := initProject(t)
	const key = "pi_session01"
	active := func(dir, session string) map[string]any {
		return receiptFrame("record", map[string]any{"repoRoot": dir, "contextKey": session, "kind": "active"})
	}
	frames := []map[string]any{
		ctxReq(1, root, "stable", key),
		active(other, key), active(root, ""), active(root, "pi_process_789"),
		receiptFrame("record", map[string]any{"repoRoot": root, "contextKey": key, "kind": "bind", "taskRef": "untrusted"}),
		receiptFrame("record", map[string]any{"repoRoot": root, "contextKey": key, "kind": "active", "role": "subagent"}),
		receiptFrame("read", map[string]any{"repoRoot": other}),
		active(root, key),
		receiptFrame("read", map[string]any{"repoRoot": root}),
	}
	got := serveHook(t, root, frames)
	if got[0]["workflowReceipts"] != float64(1) || got[0]["protocol"] != float64(1) || got[0]["text"] == nil {
		t.Fatalf("旧上下文及回执能力必须同时存在: %v", got[0]["workflowReceipts"])
	}
	for i, resp := range got[1 : len(got)-2] {
		if resp["error"] == nil || resp["window"] != nil || resp["id"] != float64(17) || resp["protocol"] != float64(1) {
			t.Fatalf("拒绝异常作用域或身份的第 %d 帧: %+v", i+1, resp)
		}
	}
	if got[len(got)-2]["error"] != nil || got[len(got)-1]["window"] == nil {
		t.Fatalf("错误帧不能破坏下一次合法请求: %+v", got[len(got)-2:])
	}
	if _, err := os.Stat(filepath.Join(other, ".specrune", ".runtime", "workflow-v1.json")); !os.IsNotExist(err) {
		t.Fatalf("桥不能写入其他工作树，stat: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.FileProjectDisabled), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := serveHook(t, root, []map[string]any{active(root, key)})[0]; got["error"] == nil {
		t.Fatalf("禁用标记生效后不能继续上报: %+v", got)
	}
}

func TestWorkflowReceiptProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	parent := filepath.Join(home, "project")
	child := filepath.Join(parent, "sub")
	mustWrite(t, child, ".specrune/config.yaml", "")
	check := func(cwd, root string, enabled bool) {
		t.Helper()
		got := serveHook(t, cwd, []map[string]any{
			receiptFrame("record", map[string]any{"repoRoot": root, "contextKey": "pi_one", "kind": "active"}),
			receiptFrame("read", map[string]any{"repoRoot": root}),
		})
		if (got[0]["error"] == nil) != enabled || (got[1]["window"] != nil) != enabled || (got[1]["error"] == nil) != enabled {
			t.Errorf("cwd=%s root=%s enabled=%t: %v", cwd, root, enabled, got)
		}
	}
	check(child, child, false)
	mustWrite(t, home, ".specrune/workflow.md", "")
	check(child, home, false)
	check(home, home, true)
	mustWrite(t, parent, ".specrune/workflow.md", "")
	check(child, parent, true)
	mustWrite(t, child, ".git", "gitdir: elsewhere")
	t.Setenv("SPECRUNE_REPO", parent)
	check(child, parent, false)
	mustWrite(t, child, ".specrune/workflow.md", "")
	check(child, child, true)
}

func TestWorkflowReceiptGuide(t *testing.T) {
	root, app := initProject(t)
	task := createTestTask(t, root)
	const key = "opencode_ses01"
	t.Setenv("SPECRUNE_CONTEXT_ID", key)
	if _, err := specrune.StartTask(root, task, key, "opencode", true); err != nil {
		t.Fatal(err)
	}
	step := func(id string, args ...string) string {
		t.Helper()
		var out strings.Builder
		app.Stdout = &out
		if err := app.cmdContext(append([]string{"--mode", "phase", "--step", id}, args...)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	events := func() string {
		t.Helper()
		b, err := json.Marshal(readReceiptWindow(t, root)["events"])
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	before := events()
	if got := step("9.9"); !strings.Contains(got, "找不到该步骤") {
		t.Fatalf("原缺失步骤语义被改变: %s", got)
	}
	step("2.2", "--json") // JSON 走会话快照，没有交付步骤正文。
	if got := events(); got != before {
		t.Fatalf("无效或未返回指南的请求不产生进展: %s", got)
	}
	if got := step("2.2"); !strings.Contains(got, "#### 2.2") {
		t.Fatalf("未交付指南: %s", got)
	}
	if got := events(); strings.Count(got, `"kind":"guide"`) != 1 || !strings.Contains(got, `"step":"2.2"`) || strings.Contains(got, `"verdict"`) {
		t.Fatalf("阅读只能得到一条指南访问: %s", got)
	}
	path := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	future := []byte(`{"schema":999}`)
	if err := os.WriteFile(path, future, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := step("2.2"); !strings.Contains(got, "#### 2.2") {
		t.Fatal("回执不可用不能阻止读取")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(future) {
		t.Fatalf("未来版本被覆盖: %s, %v", data, err)
	}
	if got := serveHook(t, root, []map[string]any{receiptFrame("read", map[string]any{"repoRoot": root})})[0]; got["error"] == nil || got["window"] != nil {
		t.Fatalf("未知版本应带内明确降级: %+v", got)
	}
}

func TestWorkflowReceiptFrames(t *testing.T) {
	root, _ := initProject(t)
	dir, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	var in, out bytes.Buffer
	const op = "123456789abcdef0123456789abcdef0"
	frames := []string{
		`"contextKey":"pi_a","kind":"begin","operation":"` + op + `"`,
		`"contextKey":"pi_b","kind":"end","operation":"` + op + `","outcome":"succeeded"`,
		`"contextKey":"pi_a","kind":"end","operation":"` + op + `","outcome":"failed","outcome":"succeeded"`,
		`"contextKey":"pi_b","CONTEXTKEY":"pi_a","kind":"stop"`,
		`"contextKey":"pi_a","kind":"active","prompt":"private"`,
		`"contextKey":"pi_a","kind":"stop"},"params":{"repoRoot":` + string(dir) + `,"contextKey":"pi_a","kind":"stop"`,
		`"contextKey":"pi_a","kind":"end","operation":"` + op + `","outcome":"failed"`,
	}
	for _, fields := range frames {
		raw := `{"id":7,"method":"workflow.record","params":{"repoRoot":` + string(dir) + "," + fields + "}}"
		if err := ipc.WriteMessage(&in, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	app := &App{Cwd: root, Stdin: &in, Stdout: &out, Stderr: &bytes.Buffer{}}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(&out)
	for i := range frames {
		got := readHookResponse(t, r)
		if (got["error"] == nil) != (i == 0 || i == len(frames)-1) {
			t.Errorf("frame %d: %v", i, got)
		}
	}
	w := readReceiptWindow(t, root)
	if w["seq"] != float64(2) || w["bindings"] != nil || w["baselines"] != nil {
		t.Fatalf("unexpected receipt history: %v", w)
	}
}

type workflowGuideWriter func([]byte) (int, error)

func (f workflowGuideWriter) Write(p []byte) (int, error) { return f(p) }

func TestWorkflowReceiptRenderedRevision(t *testing.T) {
	root, app := initProject(t)
	t.Setenv("SPECRUNE_CONTEXT_ID", "pi_reader")
	const guide = "#### 7.2 Review\n"
	mustWrite(t, root, workflowHashKey, guide)
	app.Stdout = workflowGuideWriter(func(p []byte) (int, error) {
		if string(p) != guide {
			t.Fatalf("wrong guide: %q", p)
		}
		mustWrite(t, root, workflowHashKey, "#### 9.9 Moved\n")
		return len(p), nil
	})
	if err := app.cmdContext([]string{"--mode", "phase", "--step", "7.2"}); err != nil {
		t.Fatal(err)
	}
	w := readReceiptWindow(t, root)
	if w["seq"] != float64(1) {
		t.Fatalf("rendered guide missing: %v", w)
	}
	resp := serveHook(t, root, []map[string]any{receiptFrame("read", map[string]any{"repoRoot": root, "schema": 2})})[0]
	win, ok := resp["window"].(map[string]any)
	expected, err := (&workflow.Workflow{Text: guide}).Definition()
	if err != nil || !ok || win["workflowRevision"] == expected.Revision || win["events"].([]any)[0].(map[string]any)["workflowRevision"] != expected.Revision {
		t.Fatalf("guide must match rendered document: %v", resp)
	}
}

func TestWorkflowReceiptSchema(t *testing.T) {
	root := t.TempDir()
	const before = "#### 7.2 Review\n"
	mustWrite(t, root, workflowHashKey, before)
	read := func(params map[string]any) map[string]any {
		t.Helper()
		params["repoRoot"] = root
		resp := serveHook(t, root, []map[string]any{receiptFrame("read", params)})[0]
		w, ok := resp["window"].(map[string]any)
		if !ok || resp["protocol"] != float64(1) || resp["error"] != nil {
			t.Fatalf("read failed: %v", resp)
		}
		return w
	}
	def, _ := (&workflow.Workflow{Text: before}).Definition()
	if w := read(map[string]any{"schema": 2}); w["schema"] != float64(2) || w["workflowRevision"] != def.Revision || len(w["events"].([]any)) != 0 {
		t.Fatalf("empty project: %v", w)
	}
	if _, err := os.Stat(filepath.Join(disk.WorkflowDir(root), disk.DirRuntime)); !os.IsNotExist(err) {
		t.Fatal("read created runtime")
	}
	const op = "abcdef0123456789abcdef0123456789"
	const key = "pi_test"
	frames := []map[string]any{
		receiptFrame("read", map[string]any{"repoRoot": root, "schema": 0}),
		receiptFrame("read", map[string]any{"repoRoot": root, "schema": 3}),
		receiptFrame("record", map[string]any{"repoRoot": root, "kind": "begin", "contextKey": key, "operation": op, "step": "12345678901234567890123.4"}),
		receiptFrame("record", map[string]any{"repoRoot": root, "kind": "begin", "contextKey": key, "operation": op, "step": "7.2", "workflowRevision": def.Revision}),
		receiptFrame("record", map[string]any{"repoRoot": root, "kind": "begin", "contextKey": key, "operation": op, "step": "7.2"}),
	}
	for i, r := range serveHook(t, root, frames) {
		message, _ := r["error"].(string)
		if (r["error"] == nil) != (i == len(frames)-1) || i == 2 && !strings.HasPrefix(message, "workflow_step_too_long:") {
			t.Fatalf("frame %d: %v", i, r)
		}
	}
	snapshot := read(map[string]any{"schema": 2})
	const after = "#### 7.2 Publish\n"
	mustWrite(t, root, workflowHashKey, after)
	next, _ := (&workflow.Workflow{Text: after}).Definition()
	delta := read(map[string]any{"schema": 2, "epoch": snapshot["epoch"], "after": snapshot["seq"]})
	if delta["workflowRevision"] != next.Revision || delta["reset"] != false || len(delta["events"].([]any)) != 0 {
		t.Fatalf("empty delta hid definition change: %v", delta)
	}
	if err := workflow.RecordWorkflowEvent(root, key, workflow.WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	for _, w := range []map[string]any{readReceiptWindow(t, root), read(map[string]any{"schema": 1})} {
		raw, err := json.Marshal(w)
		if err != nil || w["schema"] != float64(1) || len(w) != 8 || bytes.Contains(raw, []byte("workflowRevision")) {
			t.Fatalf("changed v1: %s", raw)
		}
	}
	w := read(map[string]any{"schema": 2})
	events := w["events"].([]any)
	if len(events) != 2 || w["workflowRevision"] != next.Revision {
		t.Fatalf("unexpected history: %v", w)
	}
	for _, e := range events {
		if e.(map[string]any)["workflowRevision"] != def.Revision {
			t.Errorf("wrong revision: %v", e)
		}
	}
}
