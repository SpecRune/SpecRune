package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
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
	if err := os.WriteFile(filepath.Join(root, specrune.FileProjectDisabled), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := serveHook(t, root, []map[string]any{active(root, key)})[0]; got["error"] == nil {
		t.Fatalf("禁用标记生效后不能继续上报: %+v", got)
	}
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

// 跨进程、跨语言接线。常规 Go 测试同时覆盖公开给下游的只读示例和夹具。
func TestWorkflowReceiptConsumer(t *testing.T) {
	if testing.Short() {
		t.Skip("工作流回执 E2E 需编译真实 CLI")
	}
	node := bridgeParityNode(t)
	root, _ := initProject(t)
	task := createTestTask(t, root)
	home := t.TempDir()
	cmd := exec.Command(node, filepath.Join("testdata", "e2e", "workflow_receipts.mjs"), root, task)
	cmd.Env = bridgeParityEnv(os.Environ(), map[string]string{
		"HOME": home, "USERPROFILE": home, "SPECRUNE_BIN": buildRealSpecrune(t),
		"SPECRUNE_AUTO_UPDATE": "0", "SPECRUNE_PLUGIN_DEBUG": "0",
	})
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "workflow-receipts-v1 verified") {
		t.Fatalf("回执重放失败: %v\n%s", err, out)
	}
}

// 直接发原始帧。用 map 构造请求会提前消除重复键。
func TestWorkflowReceiptStrictFrames(t *testing.T) {
	root, _ := initProject(t)
	task := createTestTask(t, root)
	const key = "pi_session01"
	const op = "0123456789abcdef0123456789abcdef"
	if _, err := specrune.StartTask(root, task, key, "pi", true); err != nil {
		t.Fatal(err)
	}
	begin := specrune.WorkflowInput{Kind: "begin", Action: "review", Step: "2.2", Operation: op}
	if err := specrune.RecordWorkflowEvent(root, key, begin); err != nil {
		t.Fatal(err)
	}
	ledger := "### Round 1\nReviewer: specrune-check\nOperation: " + op + "\nCandidate: green\nVerdict: green\n"
	if err := os.WriteFile(filepath.Join(root, ".specrune", "tasks", task, "review.md"), []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	frame := func(method, fields string) string {
		return `{"id":17,"method":"` + method + `","params":{"repoRoot":` + string(dir) + fields + `}}`
	}
	active := frame("workflow.record", `,"kind":"active","contextKey":"`+key+`"`)
	read := frame("workflow.read", "")
	end := func(outcomes string) string {
		return frame("workflow.record", `,"kind":"end","operation":"`+op+`","contextKey":"`+key+`",`+outcomes)
	}
	bad := []struct{ name, raw string }{
		{"duplicate id", strings.Replace(active, `"id":17`, `"id":3,"id":17`, 1)},
		{"id case", strings.Replace(read, `"id":17`, `"ID":3,"id":17`, 1)},
		{"duplicate method", strings.Replace(active, `"method":`, `"method":"workflow.read","METHOD":`, 1)},
		{"escaped method", strings.Replace(read, `"method":`, `"m\u0065thod":"workflow.record","method":`, 1)},
		{"duplicate params", strings.Replace(active, `"params":`, `"params":{},"params":`, 1)},
		{"params case", strings.Replace(active, `"params":`, `"params":{},"PARAMS":`, 1)},
		{"conflicting envelope", strings.Replace(active, `"id":17`, `"ID":3,"METHOD":"workflow.read","PARAMS":{},"id":17`, 1)},
		{"unknown envelope member", strings.Replace(read, `"params":`, `"extra":0,"params":`, 1)},
		{"wrong case", strings.Replace(active, "contextKey", "Contextkey", 1)},
		{"two sessions", strings.Replace(active, `"contextKey":`, `"CONTEXTKEY":"opencode_other","contextKey":`, 1)},
		{"escaped session", strings.Replace(active, `"contextKey":`, `"context\u004bey":"opencode_other","contextKey":`, 1)},
		{"duplicate kind", strings.Replace(active, `"kind":`, `"kind":"stop","kind":`, 1)},
		{"read alias", frame("workflow.read", `,"AFTER":2`)},
		{"duplicate cursor", frame("workflow.read", `,"after":1,"after":0`)},
		{"revoked", end(`"outcome":"revoked","OUTCOME":"succeeded"`)},
		{"unknown", end(`"outcome":"unknown","outcome":"succeeded"`)},
		{"escaped outcome", end(`"outcome":"failed","outcom\u0065":"succeeded"`)},
	}
	window := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	before, err := os.ReadFile(window)
	if err != nil {
		t.Fatal(err)
	}
	var in, out bytes.Buffer
	for _, tc := range bad {
		if err := ipc.WriteMessage(&in, []byte(tc.raw)); err != nil {
			t.Fatal(err)
		}
	}
	// 旧方法仍兼容额外字段与旧拼写，后续合法回执仍能得到有账本依据的结论。
	for _, raw := range []string{
		strings.Replace(frame("session.context", `,"mode":"stable","CONTEXTKEY":"`+key+`","extra":true`), `"params":`, `"extra":1,"PARAMS":`, 1),
		strings.Replace(frame("workflow.state", `,"contextKey":"`+key+`","prompt":"hello","extra":true`), `"method":`, `"extra":1,"METHOD":`, 1),
		read,
	} {
		if err := ipc.WriteMessage(&in, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	app := &App{Stdin: &in, Stdout: &out, Stderr: &bytes.Buffer{}, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(&out)
	for _, tc := range bad {
		resp := readHookResponse(t, r)
		if resp["error"] == nil || resp["window"] != nil || resp["protocol"] != float64(1) || resp["id"] != float64(17) {
			t.Errorf("ambiguous frame accepted: %s", tc.name)
		}
	}
	for _, field := range []string{"text", "status", "window"} {
		if resp := readHookResponse(t, r); resp["error"] != nil || resp[field] == nil {
			t.Errorf("valid method lost %s: %v", field, resp["error"])
		}
	}
	if got, err := os.ReadFile(window); err != nil || !bytes.Equal(got, before) {
		t.Fatal("invalid frames changed the receipt window")
	}
	valid := receiptFrame("record", map[string]any{"repoRoot": root, "contextKey": key, "kind": "end", "operation": op, "outcome": "succeeded"})
	if resp := serveHook(t, root, []map[string]any{valid})[0]; resp["error"] != nil {
		t.Fatalf("valid terminal refused: %v", resp["error"])
	}
	w, err := specrune.ReadWorkflowEvents(root, "", 0)
	if err != nil || w.Events[len(w.Events)-1].Verdict != "green" {
		t.Fatal("matching ledger did not yield a verdict for a valid frame")
	}
}

type guideWriter func([]byte)

func (write guideWriter) Write(p []byte) (int, error) {
	write(p)
	return len(p), nil
}

func TestWorkflowReceiptGuideDuringOutput(t *testing.T) {
	for _, change := range []string{"unbound", "bind", "revive"} {
		t.Run(change, func(t *testing.T) {
			root, app := initProject(t)
			task := createTestTask(t, root)
			const key = "pi_guide"
			t.Setenv("SPECRUNE_CONTEXT_ID", key)
			start := func() {
				t.Helper()
				if _, err := specrune.StartTask(root, task, key, "pi", true); err != nil {
					t.Fatal(err)
				}
			}
			if change == "revive" {
				start()
			}
			printed := false
			app.Stdout = guideWriter(func(p []byte) {
				if !bytes.Contains(p, []byte("#### 2.2")) {
					t.Fatalf("unexpected output: %s", p)
				}
				printed = true
				if change == "revive" {
					if _, err := specrune.SetTaskStatus(root, filepath.Join(specrune.TasksDir(root), task), specrune.StatusCanceled, ""); err != nil {
						t.Fatal(err)
					}
				}
				if change != "unbound" {
					start()
				}
			})
			if err := app.cmdContext([]string{"--mode", "phase", "--step", "2.2"}); err != nil || !printed {
				t.Fatalf("guide not delivered: %v", err)
			}
			window, err := specrune.ReadWorkflowEvents(root, "", 0)
			if err != nil || len(window.Events) == 0 {
				t.Fatalf("missing receipts: %+v, %v", window, err)
			}
			last := window.Events[len(window.Events)-1]
			if change == "unbound" {
				if window.Seq != 1 || last.Kind != "guide" || last.TaskRef != "" {
					t.Fatalf("missing unbound guide: %+v", window)
				}
			} else if last.Kind != "bind" {
				t.Fatalf("guide attributed to a later binding: %+v", last)
			}
		})
	}
}

func TestGoalWorkflowFrames(t *testing.T) {
	root, _ := initProject(t)
	const key = "pi_goal"
	ref := ".specrune/tasks/" + createTestTask(t, root)
	if _, err := specrune.StartTask(root, ref, key, "pi", true); err != nil {
		t.Fatal(err)
	}
	d := specrune.GoalGuard(root, key, specrune.GoalInput{Command: "inspect", TaskRef: ref})
	d = specrune.GoalGuard(root, key, specrune.GoalInput{Command: "authorize", TaskRef: ref, Scope: d.Scope, Grants: []string{"implement"}})
	d = specrune.GoalGuard(root, key, specrune.GoalInput{Command: "begin", TaskRef: ref, Run: d.Run, Revision: d.Revision, Step: d.Step, Action: d.Next})
	if !d.Allow {
		t.Fatal(d)
	}
	record := func(params map[string]any, want bool) {
		t.Helper()
		params["repoRoot"], params["contextKey"] = root, key
		r := serveHook(t, root, []map[string]any{receiptFrame("record", params)})[0]
		if (r["error"] == nil) != want || r["decision"] != nil {
			t.Fatalf("workflow.record %+v: %+v", params, r)
		}
	}
	begin := func(run any) map[string]any {
		return map[string]any{"kind": "begin", "action": "tool", "operation": d.Operation, "step": d.Step, "goalRun": run}
	}
	for _, run := range []any{"", nil, 1, "different"} {
		record(begin(run), false)
	}
	record(map[string]any{"kind": "active", "goalRun": d.Run}, false)
	record(begin(d.Run), true)
	end := map[string]any{"kind": "end", "operation": d.Operation, "outcome": "succeeded", "goalRun": d.Run}
	record(end, false)
	delete(end, "goalRun")
	record(end, true)
	window := readReceiptWindow(t, root)
	raw, err := json.Marshal(window)
	if err != nil || window["seq"] != float64(3) || strings.Contains(string(raw), "goalRun") || strings.Contains(string(raw), d.Run) {
		t.Fatalf("unexpected receipt window: %s, %v", raw, err)
	}
	status := specrune.GoalGuard(root, key, specrune.GoalInput{Command: "inspect", TaskRef: ref, Run: d.Run})
	if status.Allow || status.Revision != d.Revision || status.Operation != d.Operation || status.Pending != d.Pending {
		t.Fatalf("receipt changed authorisation: %+v", status)
	}
}
