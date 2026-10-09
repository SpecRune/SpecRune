package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/trellis"
)

func TestCodexHookSessionAndTurn(t *testing.T) {
	app, root := newInitApp(t)
	if err := app.cmdInit([]string{"--codex"}); err != nil {
		t.Fatal(err)
	}
	key := trellis.ResolveContextKeyFull(trellis.ResolveOptions{
		Platform: "codex", PlatformInput: map[string]any{"session_id": "test-codex-session"},
	})
	if key != "codex_test-codex-session" {
		t.Fatalf("会话键不符: %q", key)
	}
	if err := trellis.SetActiveTask(root, ".specrune/tasks/does-not-exist", trellis.ResolveOptions{ContextKeyOverride: key}); err == nil {
		// CanonicalTaskRef must reject a missing task.
		t.Fatal("不存在的任务不应绑定")
	}
	// Explicit fixture identity must win over any inherited environment identity.
	t.Setenv(trellis.EnvContextID, "unrelated-session")
	t.Setenv("CODEX_THREAD_ID", "child-session")
	t.Setenv("DSH_SESSION_ID", "outer-session")
	if err := app.cmdTask([]string{"start", trellis.BootstrapTaskName, "--allow-empty-context", "--context-key", key}); err != nil {
		t.Fatal(err)
	}
	for _, event := range []struct{ name, want string }{
		{"SessionStart", "SpecRune project context is available"},
		{"UserPromptSubmit", "workflow-state"},
	} {
		var out, errOut strings.Builder
		app.Stdout, app.Stderr = &out, &errOut
		app.Stdin = strings.NewReader(fmt.Sprintf(`{"hook_event_name":%q,"session_id":"test-codex-session","prompt":"hello"}`, event.name))
		if err := app.cmdCodexHook(nil); err != nil || out.Len() == 0 || !strings.Contains(out.String(), event.want) {
			t.Fatalf("%s 未注入预期上下文: err=%v out=%q stderr=%q", event.name, err, out.String(), errOut.String())
		}
		if strings.Contains(out.String(), "--context-key") || strings.Contains(out.String(), "context-key for this session") {
			t.Fatalf("%s 不应要求模型传递会话身份: %s", event.name, out.String())
		}
		if event.name == "UserPromptSubmit" && !strings.Contains(out.String(), trellis.BootstrapTaskName) {
			t.Fatalf("逐轮上下文没有当前 Codex 会话任务: %q", out.String())
		}
		if event.name == "SessionStart" && (!strings.Contains(out.String(), "specrune task current`") || !strings.Contains(out.String(), "specrune context --mode volatile`")) {
			t.Fatalf("缺少自动会话查询入口: %s", out.String())
		}
	}
}

func TestCodexHookRejectsMissingIdentityAndOtherAgents(t *testing.T) {
	_, app := initProject(t)
	for _, payload := range []string{
		`{"hook_event_name":"UserPromptSubmit"}`,
		`{"hook_event_name":"SubagentStart","session_id":"session","agent_type":"other"}`,
		`{broken`,
	} {
		var out strings.Builder
		app.Stdout = &out
		app.Stdin = strings.NewReader(payload)
		if err := app.cmdCodexHook(nil); err != nil || out.Len() != 0 {
			t.Fatalf("无身份或无关代理应静默: payload=%s err=%v out=%q", payload, err, out.String())
		}
	}
}

func TestCodexHookReportsCompileFailureWithoutBlocking(t *testing.T) {
	_, app := initProject(t)
	var out strings.Builder
	app.Stdout = &out
	app.Stdin = strings.NewReader(`{"hook_event_name":"SubagentStart","session_id":"session","agent_type":"specrune_implement"}`)
	if err := app.cmdCodexHook(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "[SpecRune Codex hook]") {
		t.Fatalf("上下文编译失败须可见且不阻塞: %q", out.String())
	}
}

func TestCodexHookMethodBudget(t *testing.T) {
	for _, method := range []string{"stdin", "workflow.state", "context.compile"} {
		t.Run(method, func(t *testing.T) {
			release := make(chan struct{})
			finished := make(chan struct{})
			defer func() { close(release); <-finished }()
			text, err := waitCodexHook(method, 10*time.Millisecond, func() (string, error) {
				defer close(finished)
				<-release
				return "late context", nil
			})
			if text != "" || err == nil || !strings.Contains(err.Error(), method) || !strings.Contains(err.Error(), (10*time.Millisecond).String()) {
				t.Fatalf("超时未降级: %q %v", text, err)
			}
			var out strings.Builder
			app := &App{Stdout: &out}
			if err := app.writeCodexHookOutput("", "", err); err != nil || !strings.Contains(out.String(), "[SpecRune Codex hook]") {
				t.Fatalf("缺少可见诊断: %q %v", out.String(), err)
			}
		})
	}
}

func TestCodexHookMethodCompletion(t *testing.T) {
	want := errors.New("compile failed")
	for _, failure := range []error{nil, want} {
		text, err := waitCodexHook("context.compile", time.Second, func() (string, error) { return "context", failure })
		if text != "context" || !errors.Is(err, failure) {
			t.Fatalf("结果未保留: %q %v", text, err)
		}
	}
	if codexHookCompileBudget <= codexHookStateBudget {
		t.Fatal("编译不应套用逐轮预算")
	}
}

func decodeCodexOutput(t *testing.T, raw string) codexHookOutput {
	t.Helper()
	var result codexHookOutput
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCodexHookInputBoundaries(t *testing.T) {
	for _, raw := range []string{`{"session_id":"ok"}`, `{"session_id":"ok"} trailing data`} {
		got, err := readCodexHookInput(strings.NewReader(raw))
		if err != nil || got.SessionID != "ok" {
			t.Fatalf("complete object: %v %v", got, err)
		}
	}
	for _, size := range []int{codexHookInputLimit - 1, codexHookInputLimit, codexHookInputLimit + 1, codexHookInputLimit + 17} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			prompt := strings.Repeat("x", size-len(`{"prompt":""}`))
			raw := `{"prompt":"` + prompt + `"}`
			if len(raw) != size || !json.Valid([]byte(raw)) {
				t.Fatal("boundary fixture must be a complete JSON object of the requested size")
			}
			got, err := readCodexHookInput(strings.NewReader(raw))
			if size <= codexHookInputLimit {
				if err != nil || got.Prompt != prompt {
					t.Fatalf("valid input of %d bytes rejected: %v", size, err)
				}
			} else if err == nil {
				t.Fatalf("oversized input of %d bytes accepted", size)
			}
		})
	}
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	defer func() { _ = writer.Close() }()
	go func() { _, _ = io.WriteString(writer, `{"session_id":"open-pipe"}`) }()
	if got, err := readCodexHookInput(reader); err != nil || got.SessionID != "open-pipe" {
		t.Fatalf("required EOF: %v %v", got, err)
	}
	if _, err := readCodexHookInput(reader); !errors.Is(err, errCodexHookTimeout) {
		t.Fatalf("blocked stdin: %v", err)
	}
}

func TestCodexHookStructuredOutput(t *testing.T) {
	var out strings.Builder
	app := &App{Stdout: &out}
	if err := app.writeCodexHookOutput("SubagentStart", "valid context", errors.New("partial warning")); err != nil {
		t.Fatal(err)
	}
	got := decodeCodexOutput(t, out.String())
	if got.Context == nil || got.Context.Text != "valid context" || got.Context.Event != "SubagentStart" || !strings.Contains(got.SystemMessage, "partial warning") {
		t.Fatalf("lost result: %+v", got)
	}
	app.Stdout = failingCodexWriter{}
	if err := app.writeCodexHookOutput("SessionStart", "context", nil); err == nil {
		t.Fatal("write failure hidden")
	}
}

type failingCodexWriter struct{}

func (failingCodexWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCodexHookDeliveryMetadata(t *testing.T) {
	result := &trellis.CompileResult{Agent: "implement", TaskRef: ".specrune/tasks/target", Block: strings.Repeat("large context\n", 10000), Warnings: []string{"snapshot unavailable"}, Entries: []trellis.SnapshotEntry{{File: "large.md", Truncated: true}}, Dropped: []trellis.DroppedEntry{{File: "missing.md", Reason: "not found"}}}
	text := renderCodexCompiledContext(result)
	for _, want := range []string{"specrune-codex-context", "Role: specrune_implement", "Active task: .specrune/tasks/target", "included=1 truncated=1 dropped=1 warnings=1", "snapshot unavailable", "Truncated: large.md", "Dropped: missing.md", result.Block} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing delivery content: %.100s", want)
		}
	}
}

func TestCodexHookSessionIsolationAndLightweightEvents(t *testing.T) {
	app, root := newInitApp(t)
	if err := app.cmdInit([]string{"--codex"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(trellis.EnvContextID, "unrelated-session")
	t.Setenv("CODEX_THREAD_ID", "child-session")
	t.Setenv("DSH_SESSION_ID", "outer-session")
	if err := app.cmdTask([]string{"start", trellis.BootstrapTaskName, "--allow-empty-context", "--context-key", "codex_parent-session"}); err != nil {
		t.Fatal(err)
	}
	invoke := func(event, session, prompt, role string) string {
		t.Helper()
		var out strings.Builder
		app.Stdout = &out
		raw, _ := json.Marshal(codexHookInput{Event: event, SessionID: session, Prompt: prompt, AgentType: role})
		app.Stdin = strings.NewReader(string(raw))
		if err := app.cmdCodexHook(nil); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	before := invoke("SessionStart", "parent-session", "", "")
	if strings.Contains(before, trellis.BootstrapTaskName) || strings.Contains(before, "VOLATILE") {
		t.Fatal("startup includes volatile state")
	}
	if err := os.WriteFile(filepath.Join(root, "untracked-state.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if after := invoke("SessionStart", "parent-session", "", ""); after != before {
		t.Fatal("startup depends on project state")
	}
	if out := invoke("UserPromptSubmit", "parent-session", "no-trellis", ""); out != "" {
		t.Fatalf("skip ignored: %s", out)
	}
	got := decodeCodexOutput(t, invoke("SubagentStart", "parent-session", "", "specrune_implement"))
	if got.Context == nil || !strings.Contains(got.Context.Text, trellis.BootstrapTaskName) {
		t.Fatalf("lost parent task: %+v", got)
	}
	if strings.Contains(got.Context.Text, "--context-key codex_parent-session") {
		t.Fatal("parent identity delivered as child CLI identity")
	}
	other := decodeCodexOutput(t, invoke("SubagentStart", "other-session", "", "specrune_implement"))
	if other.Context != nil || other.SystemMessage == "" {
		t.Fatalf("borrowed task from env: %+v", other)
	}
	research := decodeCodexOutput(t, invoke("SubagentStart", "other-session", "", "specrune_research"))
	if research.Context == nil || !strings.Contains(research.Context.Text, "research overview only") {
		t.Fatalf("research fallback: %+v", research)
	}
}
