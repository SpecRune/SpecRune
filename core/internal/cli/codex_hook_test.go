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

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/specrune"
	"specrune/internal/workflow"
)

func TestCodexHookSessionAndTurn(t *testing.T) {
	app, root := newInitApp(t)
	// CLI 的 --codex 已弃用；测试要的是「已配置 Codex 的项目」，直接走
	// InitProject 的显式平台列表（旧行为保留到 P5）。
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	taskName := createTestTask(t, root)
	key := session.ResolveContextKeyFull(session.ResolveOptions{
		Platform: "codex", PlatformInput: map[string]any{"session_id": "test-codex-session"},
	})
	if key != "codex_test-codex-session" {
		t.Fatalf("会话键不符: %q", key)
	}
	if err := session.SetActiveTask(root, ".specrune/tasks/does-not-exist", session.ResolveOptions{ContextKeyOverride: key}); err == nil {
		// CanonicalTaskRef must reject a missing task.
		t.Fatal("不存在的任务不应绑定")
	}
	// Explicit fixture identity must win over any inherited environment identity.
	t.Setenv(disk.EnvContextID, "unrelated-session")
	t.Setenv("CODEX_THREAD_ID", "child-session")
	t.Setenv("DSH_SESSION_ID", "outer-session")
	if err := app.cmdTask([]string{"start", taskName, "--allow-empty-context", "--context-key", key}); err != nil {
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
		if event.name == "UserPromptSubmit" && !strings.Contains(out.String(), taskName) {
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

func TestCodexHookWorkflowActivity(t *testing.T) {
	root, app := initProject(t)
	t.Setenv(disk.EnvContextID, "codex_other")
	invoke := func(event, session string) string {
		t.Helper()
		var out strings.Builder
		app.Stdout = &out
		agent := ""
		if event == "SubagentStart" {
			agent = "specrune_research"
		}
		app.Stdin = strings.NewReader(fmt.Sprintf(`{"hook_event_name":%q,"session_id":%q,"prompt":"SECRET","agent_type":%q}`, event, session, agent))
		if err := app.cmdCodexHook(nil); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	invoke("SessionStart", "main")
	invoke("SubagentStart", "main")
	invoke("UserPromptSubmit", "")
	mustWrite(t, root, "nested/.git", "gitdir: elsewhere")
	app.Cwd = filepath.Join(root, "nested")
	invoke("UserPromptSubmit", "other")
	app.Cwd = root
	want := invoke("UserPromptSubmit", "main")
	window, err := workflow.ReadWorkflowEvents(root, "", 0)
	if err != nil || len(window.Events) != 1 {
		t.Fatalf("仅项目内的用户提交应产生一次活动: %+v %v", window, err)
	}
	event := window.Events[0]
	if event.Kind != "active" || event.Session != disk.HashValue("codex_main") || event.Host != "codex" {
		t.Fatalf("活动归属错误: %+v", event)
	}
	mustWrite(t, root, ".specrune/.runtime/workflow-v1.json", "broken")
	if got := invoke("UserPromptSubmit", "main"); got != want || !strings.Contains(got, "workflow-state") {
		t.Fatalf("回执失败不能影响逐轮注入: %q, 原输出 %q", got, want)
	}
}

// TestCodexHookProjectDisabled 覆盖项目级禁用：没有 .specrune/ 或存在
// .specrune-disabled 时完全静默，删除标记后恢复注入。
func TestCodexHookProjectDisabled(t *testing.T) {
	app, root := newInitApp(t)
	invoke := func() string {
		t.Helper()
		var out, errOut strings.Builder
		app.Stdout, app.Stderr = &out, &errOut
		app.Stdin = strings.NewReader(`{"hook_event_name":"SessionStart","session_id":"session-a"}`)
		if err := app.cmdCodexHook(nil); err != nil {
			t.Fatalf("hook 必须恒静默成功: %v", err)
		}
		if errOut.Len() != 0 {
			t.Fatalf("禁用/非项目时 stderr 必须为空，got %q", errOut.String())
		}
		return out.String()
	}

	// 未初始化：没有 .specrune/。
	if got := invoke(); got != "" {
		t.Fatalf("非项目必须静默，got %q", got)
	}

	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, disk.FileProjectDisabled)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := invoke(); got != "" {
		t.Fatalf("禁用项目必须静默，got %q", got)
	}

	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if got := invoke(); got == "" {
		t.Fatal("删除标记后 SessionStart 应恢复注入")
	}
}

func TestCodexHookReportsCompileFailureWithoutBlocking(t *testing.T) {
	for _, role := range []string{"implement", "check", "research"} {
		t.Run(role, func(t *testing.T) {
			root, app := initProject(t)
			if role == "research" {
				// Research permits no active task; force an actual configuration read failure.
				config := filepath.Join(root, disk.DirWorkflow, "config.yaml")
				if err := os.Remove(config); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(config, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			app.Stdout = &out
			app.Stdin = strings.NewReader(fmt.Sprintf(`{"hook_event_name":"SubagentStart","session_id":"session","agent_type":"specrune_%s"}`, role))
			if err := app.cmdCodexHook(nil); err != nil {
				t.Fatal(err)
			}
			assertCodexFailureContext(t, decodeCodexOutput(t, out.String()))
		})
	}
}

func assertCodexFailureContext(t *testing.T, got codexHookOutput) {
	t.Helper()
	if !strings.HasPrefix(got.SystemMessage, "[SpecRune Codex hook] ") || got.Context == nil || got.Context.Event != "SubagentStart" {
		t.Fatalf("失败须同时交付 UI 诊断和子代理上下文: %+v", got)
	}
	for _, want := range []string{"Context status: unavailable", got.SystemMessage, "parent", "Do not bind or guess"} {
		if !strings.Contains(got.Context.Text, want) {
			t.Fatalf("失败上下文缺 %q: %s", want, got.Context.Text)
		}
	}
	for _, forbidden := range []string{"<!-- specrune-codex-context -->", "Context status: compiled", "Active task:", "--context-key"} {
		if strings.Contains(got.Context.Text, forbidden) {
			t.Fatalf("失败上下文伪造交付或身份: %s", got.Context.Text)
		}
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
			if method == "context.compile" {
				out.Reset()
				if writeErr := app.writeCodexHookOutput("SubagentStart", "", err); writeErr != nil {
					t.Fatal(writeErr)
				}
				assertCodexFailureContext(t, decodeCodexOutput(t, out.String()))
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
	result := &session.CompileResult{Agent: "implement", TaskRef: ".specrune/tasks/target", Block: strings.Repeat("large context\n", 10000), Warnings: []string{"snapshot unavailable"}, Entries: []session.SnapshotEntry{{File: "large.md", Truncated: true}}, Dropped: []session.DroppedEntry{{File: "missing.md", Reason: "not found"}}}
	text := renderCodexCompiledContext(result)
	for _, want := range []string{"specrune-codex-context", "Role: specrune_implement", "Active task: .specrune/tasks/target", "included=1 truncated=1 dropped=1 warnings=1", "snapshot unavailable", "Truncated: large.md", "Dropped: missing.md", result.Block} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing delivery content: %.100s", want)
		}
	}
}

func TestCodexSubagentContextCarriesRoleSkill(t *testing.T) {
	for _, tc := range []struct {
		role  string
		skill string
	}{
		{"implement", "specrune-before-dev"},
		{"check", "specrune-review"},
	} {
		text := renderCodexCompiledContext(&session.CompileResult{Agent: tc.role})
		if !strings.Contains(text, tc.skill) {
			t.Errorf("%s 子代理上下文缺技能 %s: %.200s", tc.role, tc.skill, text)
		}
		if !strings.Contains(text, "skill unavailable") {
			t.Errorf("%s 子代理上下文缺技能不可用兜底", tc.role)
		}
		if !strings.Contains(text, "named in your dispatch prompt") {
			t.Errorf("%s 子代理上下文缺主会话技能交接", tc.role)
		}
		if !strings.Contains(text, ".agents/skills/") {
			t.Errorf("%s 子代理上下文缺技能文件兜底路径", tc.role)
		}
	}
	research := renderCodexCompiledContext(&session.CompileResult{Agent: "research"})
	if strings.Contains(research, "specrune-before-dev") || strings.Contains(research, "specrune-review") {
		t.Errorf("research 不应注入 implement/check 角色技能: %.200s", research)
	}
}

func TestCodexHookStaleTaskLabel(t *testing.T) {
	app, root := newInitApp(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	taskName := createTestTask(t, root)
	if err := app.cmdTask([]string{"start", taskName, "--allow-empty-context", "--context-key", "codex_parent"}); err != nil {
		t.Fatal(err)
	}
	task := filepath.Join(root, disk.DirWorkflow, "tasks", taskName)
	if err := os.Rename(task, filepath.Join(root, "task-away")); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"implement", "check", "research"} {
		t.Run(role, func(t *testing.T) {
			var out strings.Builder
			app.Stdout = &out
			app.Stdin = strings.NewReader(fmt.Sprintf(`{"hook_event_name":"SubagentStart","session_id":"parent","agent_type":"specrune_%s"}`, role))
			if err := app.cmdCodexHook(nil); err != nil {
				t.Fatal(err)
			}
			got := decodeCodexOutput(t, out.String())
			label := "Active task: (none; required task unavailable)"
			if role == "research" {
				label = "Active task: (none; research overview only)"
			}
			if got.Context == nil || !strings.Contains(got.Context.Text, label) || !strings.Contains(got.Context.Text, "目录不存在或已失效") {
				t.Fatalf("失效任务须正确标识角色并保留警告: %+v", got)
			}
		})
	}
}

func TestCodexHookSessionIsolationAndLightweightEvents(t *testing.T) {
	app, root := newInitApp(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	taskName := createTestTask(t, root)
	t.Setenv(disk.EnvContextID, "unrelated-session")
	t.Setenv("CODEX_THREAD_ID", "child-session")
	t.Setenv("DSH_SESSION_ID", "outer-session")
	if err := app.cmdTask([]string{"start", taskName, "--allow-empty-context", "--context-key", "codex_parent-session"}); err != nil {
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
	if strings.Contains(before, taskName) || strings.Contains(before, "VOLATILE") {
		t.Fatal("startup includes volatile state")
	}
	if err := os.WriteFile(filepath.Join(root, "untracked-state.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if after := invoke("SessionStart", "parent-session", "", ""); after != before {
		t.Fatal("startup depends on project state")
	}
	// 默认跳过词仍生效（生效词只有配置的那一个，无别名）。
	for _, prompt := range []string{"no-specrune", "No-SpecRune"} {
		if out := invoke("UserPromptSubmit", "parent-session", prompt, ""); out != "" {
			t.Fatalf("skip ignored for %q: %s", prompt, out)
		}
	}
	got := decodeCodexOutput(t, invoke("SubagentStart", "parent-session", "", "specrune_implement"))
	if got.Context == nil || !strings.Contains(got.Context.Text, taskName) {
		t.Fatalf("lost parent task: %+v", got)
	}
	if strings.Contains(got.Context.Text, "--context-key codex_parent-session") {
		t.Fatal("parent identity delivered as child CLI identity")
	}
	other := decodeCodexOutput(t, invoke("SubagentStart", "other-session", "", "specrune_implement"))
	if other.Context == nil || other.SystemMessage == "" || strings.Contains(other.Context.Text, taskName) {
		t.Fatalf("borrowed task from env: %+v", other)
	}
	research := decodeCodexOutput(t, invoke("SubagentStart", "other-session", "", "specrune_research"))
	if research.Context == nil || !strings.Contains(research.Context.Text, "research overview only") {
		t.Fatalf("research fallback: %+v", research)
	}
}
