package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"specrune/internal/ipc"
	"strings"
	"testing"
)

// 旧 CLI 缺少能力时，宿主不能把普通上下文误作授权。
func TestGoalGuardBridge(t *testing.T) {
	root, _ := initProject(t)
	other, _ := initProject(t)
	const key = "codex_guard"
	call := func(dir string) map[string]any {
		return map[string]any{"id": 1, "method": "goal.guard", "params": map[string]any{"repoRoot": dir, "contextKey": key, "command": "inspect", "taskRef": ".specrune/tasks/12-26-fixture"}}
	}
	got := serveHook(t, root, []map[string]any{ctxReq(1, root, "stable", key), call(root), call(other)})
	if got[0]["goalGuard"] != float64(1) || got[0]["goalBoundWrites"] != float64(1) ||
		got[0]["goalInput"] != float64(1) || got[0]["goalWorkflow"] != float64(1) || got[0]["goalRecheck"] != float64(1) ||
		got[0]["goalReviewPaths"] != float64(1) || got[0]["workflowReceipts"] != float64(1) {
		t.Fatal("需要同时保留上下文、回执和 Goal 能力")
	}
	if got[1]["decision"] == nil || got[1]["decision"].(map[string]any)["allow"] != false || got[2]["error"] == nil {
		t.Fatalf("缺失绑定或跨工作树应拒绝: %+v", got[1:])
	}
	raw, _ := json.Marshal(call(root))
	for _, pair := range [][2]string{
		{`"command"`, `"command":"authorize","command"`}, {`"command"`, `"Command"`},
		{`"method"`, `"method":"other","method"`}, {`"params"`, `"allow":true,"params"`},
		{`"command"`, `"stopAtLimit":"true","command"`}, {`"command"`, `"StopAtLimit":true,"command"`},
		{`"command"`, `"stopAtLimit":true,"stopAtLimit":false,"command"`},
	} {
		var in, out bytes.Buffer
		if err := ipc.WriteMessage(&in, []byte(strings.Replace(string(raw), pair[0], pair[1], 1))); err != nil {
			t.Fatal(err)
		}
		app := &App{Stdin: &in, Stdout: &out, Stderr: &bytes.Buffer{}, Cwd: root}
		if err := app.cmdHookServe(nil); err != nil {
			t.Fatal(err)
		}
		if r := readHookResponse(t, bufio.NewReader(&out)); r["error"] == nil || r["decision"] != nil {
			t.Fatalf("接受了歧义请求 %+v", pair)
		}
	}
}
