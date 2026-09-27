package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"specrune/internal/ipc"
)

// 本文件锁住 hook-serve 常驻桥的帧协议（§4.3-3）。
//
// 背景：Pi 由 Node 启动，Windows 上 Node 不支持 AF_UNIX（实测 EACCES），
// 扩展无法直连守护进程套接字。桥子进程承担 transport：扩展 spawn 一次、
// 逐轮复用 stdin/stdout。这里的往返测试是「扩展能不能拿到上下文」的最小
// 可验证契约——分帧或方法名任一漂移，注入就整体消失。

func writeHookFrame(t *testing.T, w *bytes.Buffer, v any) {
	t.Helper()
	payload, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := ipc.WriteMessage(w, payload); err != nil {
		t.Fatal(err)
	}
}

func readHookResponse(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()
	payload, err := ipc.ReadMessage(r)
	if err != nil {
		t.Fatalf("读取桥响应失败: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("桥响应不是合法 JSON: %v\n%s", err, payload)
	}
	return parsed
}

func TestHookServeRoundTrip(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	var in bytes.Buffer
	writeHookFrame(t, &in, map[string]any{
		"id": 1, "method": "session.context",
		"params": map[string]any{"repoRoot": root, "mode": "stable", "contextKey": "hooktest"},
	})
	writeHookFrame(t, &in, map[string]any{
		"id": 2, "method": "session.context",
		"params": map[string]any{"repoRoot": root, "mode": "volatile", "contextKey": "hooktest"},
	})
	writeHookFrame(t, &in, map[string]any{
		"id": 3, "method": "workflow.state",
		"params": map[string]any{"repoRoot": root, "contextKey": "hooktest"},
	})

	var out bytes.Buffer
	app := &App{Stdout: &out, Stderr: &bytes.Buffer{}, Stdin: &in, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatalf("hook-serve 失败: %v", err)
	}

	r := bufio.NewReader(&out)

	stable := readHookResponse(t, r)
	if stable["id"].(float64) != 1 {
		t.Fatalf("首个响应 id 应为 1，实际 %v", stable["id"])
	}
	stableText, _ := stable["text"].(string)
	if !strings.Contains(stableText, "## PATHS") {
		t.Errorf("stable 响应缺 PATHS 段:\n%s", stableText)
	}
	if strings.Contains(stableText, "GIT STATUS") {
		t.Errorf("stable 响应不应含 GIT STATUS:\n%s", stableText)
	}

	volatile := readHookResponse(t, r)
	volatileText, _ := volatile["text"].(string)
	if !strings.Contains(volatileText, "GIT STATUS") {
		t.Errorf("volatile 响应缺 GIT STATUS:\n%s", volatileText)
	}
	if strings.Contains(volatileText, "## PATHS") {
		t.Errorf("volatile 响应不应含 PATHS 段:\n%s", volatileText)
	}

	bread := readHookResponse(t, r)
	block, _ := bread["block"].(string)
	if strings.TrimSpace(block) == "" {
		t.Errorf("workflow.state 应返回非空面包屑: %+v", bread)
	}
}

func TestHookServeUnknownMethodReportsError(t *testing.T) {
	root, _ := initProject(t)
	var in bytes.Buffer
	writeHookFrame(t, &in, map[string]any{"id": 7, "method": "nope", "params": map[string]any{}})

	var out bytes.Buffer
	app := &App{Stdout: &out, Stderr: &bytes.Buffer{}, Stdin: &in, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatalf("hook-serve 失败: %v", err)
	}
	resp := readHookResponse(t, bufio.NewReader(&out))
	if resp["error"] == nil || resp["error"] == "" {
		t.Fatalf("未知方法必须回带 error 字段: %+v", resp)
	}
}
