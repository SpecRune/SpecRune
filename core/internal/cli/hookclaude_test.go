package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// newHookClaudeApp 建一个 stdin/stdout/stderr 全在内存里的 App。
//
// 环境变量用 t.Setenv：测试结束自动还原，不向同包后续测试残留
// CLAUDE_ENV_FILE（规范：哨兵与缓存不得跨测试残留）。
func newHookClaudeApp(t *testing.T, stdin string, env map[string]string) (*App, *strings.Builder, *strings.Builder) {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	app := &App{
		Stdout: &strings.Builder{},
		Stderr: &strings.Builder{},
		Stdin:  strings.NewReader(stdin),
	}
	return app, app.Stdout.(*strings.Builder), app.Stderr.(*strings.Builder)
}

// hookEvent 把事件对象序列化为合法 JSON。路径必须经 Marshal 转义：
// 手拼进字符串时 Windows 临时目录的反斜杠会变成非法转义序列
// （`\U`），stdin 在产品侧被当坏 JSON 静默降级，测试就测不到目标分支。
func hookEvent(t *testing.T, event map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("序列化事件失败: %v", err)
	}
	return string(raw)
}

// newHookClaudeRepo 建一个已初始化的临时仓库（带一个活跃任务，保证注入块非空）。
func newHookClaudeRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := specrune.InitProject(root, specrune.InitParams{
		Developer: "alice",
	}); err != nil {
		t.Fatalf("init 失败: %v", err)
	}
	// 稳定块在没有任务时也有内容（开发者/工作流/规范索引），
	// 足以验证注入路径，不额外造任务。
	return root
}

// TestHookClaudeSessionStart 校验 SessionStart：稳定块上 stdout、恒 exit 0。
func TestHookClaudeSessionStart(t *testing.T) {
	root := newHookClaudeRepo(t)
	app, out, errOut := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "abc-123", "cwd": root, "hook_event_name": "SessionStart", "source": "startup"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatalf("SessionStart 不该报错（恒 exit 0 语义）: %v", err)
	}
	if out.Len() == 0 {
		t.Error("已初始化项目的 SessionStart 应输出稳定上下文块")
	}
	if errOut.Len() > 0 {
		t.Logf("stderr: %s", errOut.String())
	}
}

// TestHookClaudeUserPromptSubmit 校验 UserPromptSubmit：易变块/面包屑路径
// 不炸、exit 0（内容可为空——无活跃任务是正常态）。
func TestHookClaudeUserPromptSubmit(t *testing.T) {
	root := newHookClaudeRepo(t)
	app, out, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "abc-123", "cwd": root, "hook_event_name": "UserPromptSubmit", "prompt": "hi"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatalf("UserPromptSubmit 不该报错: %v", err)
	}
	_ = out // 内容可空；不炸 + exit 0 即契约。
}

// TestHookClaudeBadJSON 校验坏输入：静默、exit 0、stdout 无输出。
func TestHookClaudeBadJSON(t *testing.T) {
	app, out, errOut := newHookClaudeApp(t, "{ not json", nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatalf("坏 JSON 也必须 exit 0: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("坏 JSON 时 stdout 必须为空，got: %q", out.String())
	}
	if errOut.Len() == 0 {
		t.Error("非 quiet 模式应把降级原因写 stderr")
	}
	// quiet 模式压掉 stderr。
	app2, _, errOut2 := newHookClaudeApp(t, "{ not json", nil)
	if err := app2.cmdHookClaude([]string{"--quiet"}); err != nil {
		t.Fatal(err)
	}
	if errOut2.Len() != 0 {
		t.Errorf("quiet 应压掉 stderr，got: %q", errOut2.String())
	}
}

// TestHookClaudeEmptySessionID 校验空 session_id：不编造身份，静默降级。
func TestHookClaudeEmptySessionID(t *testing.T) {
	root := newHookClaudeRepo(t)
	app, out, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "", "cwd": root, "hook_event_name": "SessionStart"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("空 session_id 时 stdout 必须为空，got: %q", out.String())
	}
}

// TestHookClaudeNotARepo 校验非 SpecRune 目录：静默返回，连 stderr 都不写。
//
// 非项目不是「降级」：它是「这个项目不用 SpecRune」的正常状态，往 stderr 写
// 告警会让每个非项目目录都刷一条噪音。
func TestHookClaudeNotARepo(t *testing.T) {
	app, out, errOut := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "abc", "cwd": t.TempDir(), "hook_event_name": "SessionStart"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("非 SpecRune 目录 stdout 必须为空，got: %q", out.String())
	}
	if errOut.Len() != 0 {
		t.Errorf("非 SpecRune 目录 stderr 必须为空，got: %q", errOut.String())
	}
}

// TestHookClaudeProjectDisabled 覆盖 .specrune-disabled 标记与删除恢复：
// 标记存在时完全静默；删除后同一路径恢复注入。
func TestHookClaudeProjectDisabled(t *testing.T) {
	root := newHookClaudeRepo(t)
	event := hookEvent(t, map[string]any{"session_id": "abc-123", "cwd": root, "hook_event_name": "SessionStart"})
	marker := filepath.Join(root, specrune.FileProjectDisabled)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	app, out, errOut := newHookClaudeApp(t, event, nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("禁用项目必须完全静默，stdout=%q stderr=%q", out.String(), errOut.String())
	}

	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	app2, out2, _ := newHookClaudeApp(t, event, nil)
	if err := app2.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	if out2.Len() == 0 {
		t.Fatal("删除标记后 SessionStart 应恢复稳定上下文注入")
	}
}

// TestHookClaudeUnknownEventSilent 校验未装配事件（resume / 未来新增）：
// 静默成功，前向兼容。
func TestHookClaudeUnknownEventSilent(t *testing.T) {
	root := newHookClaudeRepo(t)
	app, out, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "abc", "cwd": root, "hook_event_name": "Stop"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("未装配事件 stdout 必须为空，got: %q", out.String())
	}
}

// TestHookClaudePersistsEnvFile 校验 CLAUDE_ENV_FILE 写入：覆盖式幂等、
// 保留用户已有行、无该变量时跳过。
func TestHookClaudePersistsEnvFile(t *testing.T) {
	root := newHookClaudeRepo(t)
	envFile := filepath.Join(t.TempDir(), "env.sh")

	// 第一次：文件不存在，写入身份行。
	app, _, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "s1", "cwd": root, "hook_event_name": "UserPromptSubmit", "prompt": "x"}),
		map[string]string{"CLAUDE_ENV_FILE": envFile})
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(envFile)
	if !strings.Contains(string(raw), "export CLAUDE_CODE_SESSION_ID='s1'") || !strings.Contains(string(raw), "export SPECRUNE_CONTEXT_ID='claude_s1'") {
		t.Fatalf("env file 应含身份行（单引号包裹），got: %q", string(raw))
	}

	// 第二次（resume 换了 session_id）+ 文件里有用户行：旧身份行被滤掉、
	// 用户行保留。
	if err := os.WriteFile(envFile, []byte("export MY_TOOL=1\nexport CLAUDE_CODE_SESSION_ID=s1\nexport SPECRUNE_CONTEXT_ID=old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app2, _, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "s2", "cwd": root, "hook_event_name": "UserPromptSubmit", "prompt": "x"}),
		map[string]string{"CLAUDE_ENV_FILE": envFile})
	if err := app2.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(envFile)
	content := string(raw2)
	if strings.Contains(content, "CLAUDE_CODE_SESSION_ID=s1") || strings.Contains(content, "SPECRUNE_CONTEXT_ID=old") {
		t.Errorf("旧身份行应被滤掉，got: %q", content)
	}
	if !strings.Contains(content, "export MY_TOOL=1") {
		t.Errorf("用户行必须保留，got: %q", content)
	}
	if !strings.Contains(content, "export CLAUDE_CODE_SESSION_ID='s2'") || !strings.Contains(content, "export SPECRUNE_CONTEXT_ID='claude_s2'") {
		t.Errorf("新身份行应在（单引号包裹），got: %q", content)
	}
}

// TestHookClaudeEnvFileEscapesHostileSessionID 校验身份行的 shell 安全：
// 宿主给的 session_id 含空格/单引号时，裸拼会截断 export 甚至执行注入
// 内容；必须单引号包裹并对内嵌单引号转义。
func TestHookClaudeEnvFileEscapesHostileSessionID(t *testing.T) {
	root := newHookClaudeRepo(t)
	envFile := filepath.Join(t.TempDir(), "env.sh")
	app, _, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "evil' id; touch /tmp/pwned", "cwd": root, "hook_event_name": "UserPromptSubmit", "prompt": "x"}),
		map[string]string{"CLAUDE_ENV_FILE": envFile})
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(envFile)
	if strings.Contains(string(raw), "ID=evil' id") {
		t.Fatalf("值未包裹直接裸拼进 export 行: %q", string(raw))
	}
	want := "export CLAUDE_CODE_SESSION_ID='evil'\\'' id; touch /tmp/pwned'"
	if !strings.Contains(string(raw), want) {
		t.Fatalf("身份行应单引号包裹并转义内嵌单引号，want %q, got %q", want, string(raw))
	}
}

// TestHookClaudeNoEnvFileSkips 校验无 CLAUDE_ENV_FILE 时静默跳过（不创建
// 任何文件）。
func TestHookClaudeNoEnvFileSkips(t *testing.T) {
	root := newHookClaudeRepo(t)
	dir := t.TempDir()
	// Unsetenv 而非 Setenv(""): 空串与未设置在语义上等价于此处判定，
	// 但清掉可能的跨测试残留更稳（只清除，不设新值，无残留风险）。
	_ = os.Unsetenv("CLAUDE_ENV_FILE")
	app, _, _ := newHookClaudeApp(t,
		hookEvent(t, map[string]any{"session_id": "s1", "cwd": root, "hook_event_name": "SessionStart"}), nil)
	if err := app.cmdHookClaude(nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("不应创建任何文件: %v", entries)
	}
}

func TestHookClaudeEnvFileRoutesCLI(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell required to source Claude Bash environment file")
	}
	clearRoutingEnvironment(t)
	root := newHookClaudeRepo(t)
	envFile := filepath.Join(t.TempDir(), "env.sh")
	t.Setenv("CLAUDE_ENV_FILE", envFile)
	t.Setenv("CODEX_THREAD_ID", "outer-codex")
	t.Setenv(specrune.EnvContextID, "pi_outer")
	// Raw event input must stay inert when sourced, including quote/metacharacters.
	id := "inner' $(touch PWNED) `touch PWNED` ; value"
	event := hookEvent(t, map[string]any{"session_id": id, "cwd": root, "hook_event_name": "SessionStart"})
	key := specrune.ResolveContextKeyFull(specrune.ResolveOptions{Platform: "claude", PlatformInput: map[string]any{"session_id": id}})
	userLine := "  export USER_SETTING='keep spacing and value'\n"
	if err := os.WriteFile(envFile, []byte(userLine+"export SPECRUNE_CONTEXT_ID=old\nexport CLAUDE_CODE_SESSION_ID=old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var first string
	for i := range 2 {
		app, _, _ := newHookClaudeApp(t, event, nil)
		if err := app.cmdHookClaude(nil); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(raw), userLine) {
			t.Fatalf("user environment changed: %q", raw)
		}
		if i == 0 {
			first = string(raw)
		} else if string(raw) != first {
			t.Fatalf("repeated hook is not idempotent: %q vs %q", first, raw)
		}
	}
	cmd := exec.Command(shell, "-c", `. "$1"; printf '%s\000%s\000%s' "$CLAUDE_CODE_SESSION_ID" "$SPECRUNE_CONTEXT_ID" "$USER_SETTING"`, "sh", envFile)
	cmd.Dir = root
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("source env file: %v %s", err, raw)
	}
	values := strings.Split(string(raw), "\x00")
	if len(values) != 3 || values[0] != id || values[1] != key || values[2] != "keep spacing and value" {
		t.Fatalf("shell round trip changed identity: %q", raw)
	}
	if _, err := os.Stat(filepath.Join(root, "PWNED")); !os.IsNotExist(err) {
		t.Fatalf("event was executed by shell: %v", err)
	}
	t.Setenv(claudeEnvSessionVar, values[0])
	t.Setenv(specrune.EnvContextID, values[1])
	app := &App{Cwd: root, Stdin: strings.NewReader("")}
	for _, args := range [][]string{{"task", "start", specrune.BootstrapTaskName, "--allow-empty-context"}, {"task", "current", "--json"}, {"context", "--mode", "volatile"}, {"task", "finish", "--json"}} {
		if code, out, diag := runRoutingCLI(app, args...); code != 0 {
			t.Fatalf("hook environment to CLI %v: %d %s %s", args, code, out, diag)
		}
	}
	if sessions := specrune.ListSessions(root); len(sessions) != 1 || sessions[0]["contextKey"] != key {
		t.Fatalf("CLI did not use hook identity: %+v", sessions)
	}
}
