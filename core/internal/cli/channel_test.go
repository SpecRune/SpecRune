package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/channel"
	"specrune/internal/trellis"
)

// =============================================================================
// guard 配置解析
// =============================================================================

func TestParseWorkerGuardSection(t *testing.T) {
	content := strings.Join([]string{
		"# 顶部注释",
		"version: 1",
		"channel:",
		"  worker_guard:",
		"    idle_timeout: 2m",
		"    max_live_workers: 3",
		"  other_key: x",
		"tasks:",
		"  foo: bar",
	}, "\n")

	cfg, err := parseWorkerGuardSection(content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.idleTimeoutMs == nil || *cfg.idleTimeoutMs != 120000 {
		t.Fatalf("idle_timeout = %v, want 120000", cfg.idleTimeoutMs)
	}
	if cfg.maxLiveWorkers == nil || *cfg.maxLiveWorkers != 3 {
		t.Fatalf("max_live_workers = %v, want 3", cfg.maxLiveWorkers)
	}
}

// 裸整数 0 必须能被识别为「关掉」而不是「没给」——这两个状态在 TTL 上的含义
// 完全相反，折叠成同一个值会让用户以为自己收紧了策略而实际没有。
func TestParseWorkerGuardSectionZeroDisables(t *testing.T) {
	cfg, err := parseWorkerGuardSection("channel:\n  worker_guard:\n    idle_timeout: 0\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.idleTimeoutMs == nil || *cfg.idleTimeoutMs != 0 {
		t.Fatalf("idle_timeout = %v, want 0", cfg.idleTimeoutMs)
	}
}

func TestParseWorkerGuardSectionAbsentIsEmpty(t *testing.T) {
	cfg, err := parseWorkerGuardSection("version: 1\nchannel:\n  trusted_context_dirs:\n    - a\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.idleTimeoutMs != nil || cfg.maxLiveWorkers != nil {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestParseWorkerGuardSectionRejectsNegative(t *testing.T) {
	if _, err := parseWorkerGuardSection("channel:\n  worker_guard:\n    max_live_workers: -1\n"); err == nil {
		t.Fatal("expected error for negative max_live_workers")
	}
}

func TestStripYAMLValue(t *testing.T) {
	cases := map[string]string{
		`'2m'`:      "2m",
		`"2m"`:      "2m",
		`2m   # 注释`: "2m",
		` 30 `:      "30",
	}
	for in, want := range cases {
		if got := stripYAMLValue(in); got != want {
			t.Errorf("stripYAMLValue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseChannelTrustSection(t *testing.T) {
	content := strings.Join([]string{
		"channel:",
		"  trusted_context_dirs:",
		"    - ../shared-tasks",
		"    - /abs/notes",
		"  auto_trust_trellis_symlinks: false",
		"other: 1",
	}, "\n")
	cfg := parseChannelTrustSection(content)
	if len(cfg.TrustedDirs) != 2 || cfg.TrustedDirs[0] != "../shared-tasks" {
		t.Fatalf("trustedDirs = %v", cfg.TrustedDirs)
	}
	if cfg.AutoTrustSymlinks == nil || *cfg.AutoTrustSymlinks {
		t.Fatalf("autoTrustSymlinks = %v, want false", cfg.AutoTrustSymlinks)
	}
}

// =============================================================================
// agent frontmatter
// =============================================================================

func TestParseFrontmatterFlatAndBlock(t *testing.T) {
	text := strings.Join([]string{
		"name: architect",
		"provider: CLAUDE",
		"labels: [design, api]",
		"body: |",
		"  line one",
		"  line two",
	}, "\n")
	fm := parseFrontmatter(text)
	if fm["name"] != "architect" {
		t.Fatalf("name = %q", fm["name"])
	}
	if fm["provider"] != "CLAUDE" {
		t.Fatalf("provider = %q", fm["provider"])
	}
	if fm["body"] != "line one\nline two" {
		t.Fatalf("body = %q", fm["body"])
	}
}

// `__proto__` 这类键在 JS 侧会污染 Object.prototype。Go 的 map 没有原型链，
// 但 agent 文件是跨实现共享的格式——别的读取方可能是 JS，所以这里必须挡。
func TestParseFrontmatterRefusesDangerousKeys(t *testing.T) {
	fm := parseFrontmatter("__proto__: polluted\nname: ok\n")
	if _, ok := fm["__proto__"]; ok {
		t.Fatal("dangerous key was kept")
	}
	if fm["name"] != "ok" {
		t.Fatalf("following key lost: %+v", fm)
	}
}

func TestNormalizeProvider(t *testing.T) {
	if got := normalizeProvider("Claude"); got != "claude" {
		t.Errorf("normalizeProvider(Claude) = %q", got)
	}
	if got := normalizeProvider("gemini"); got != "" {
		t.Errorf("normalizeProvider(gemini) = %q, want empty", got)
	}
}

func TestLoadAgentAndTraversalGuard(t *testing.T) {
	dir := t.TempDir()
	agentsDir := filepath.Join(dir, ".trellis", "agents")
	if err := os.MkdirAll(agentsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: architect\ndescription: 架构师\nprovider: codex\nmodel: o3\nlabels: [design]\n---\n\nYou are an architect.\n"
	if err := os.WriteFile(filepath.Join(agentsDir, "architect.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	def, err := loadAgent("architect", dir, nil)
	if err != nil {
		t.Fatalf("loadAgent: %v", err)
	}
	if def.Provider != "codex" || def.Model != "o3" {
		t.Fatalf("provider/model = %q/%q", def.Provider, def.Model)
	}
	if def.SystemPrompt != "You are an architect." {
		t.Fatalf("systemPrompt = %q", def.SystemPrompt)
	}
	if len(def.Labels) != 1 || def.Labels[0] != "design" {
		t.Fatalf("labels = %v", def.Labels)
	}

	// 路径穿越必须被拒。
	if _, err := loadAgent("../../etc/passwd", dir, nil); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
	// 不存在的 agent 要给出「找过哪里」的提示。
	if _, err := loadAgent("nope", dir, nil); err == nil {
		t.Fatal("expected error for missing agent")
	}
}

// =============================================================================
// 上下文装配
// =============================================================================

func TestAssembleContextSkipsEscapingPaths(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := assembleContext(dir, []string{filepath.Join(outside, "secret.md")}, nil, nil)
	if ctx.Prompt != "" {
		t.Fatalf("escaping path was included: %q", ctx.Prompt)
	}
	if len(ctx.Paths) != 0 {
		t.Fatalf("paths = %v", ctx.Paths)
	}
}

func TestAssembleContextGlobAndJsonl(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "docs", "a.md"), []byte("A"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "docs", "b.md"), []byte("B"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "manifest.jsonl"),
		[]byte("{\"file\":\"docs/a.md\",\"reason\":\"why\"}\n_broken_\n"), 0o600)

	ctx := assembleContext(dir, []string{"docs/*.md"}, []string{"manifest.jsonl"}, nil)
	if len(ctx.Paths) != 3 {
		t.Fatalf("paths = %v, want 3 (2 glob + 1 from manifest)", ctx.Paths)
	}
	if len(ctx.Manifests) != 1 || ctx.Manifests[0] != "manifest.jsonl" {
		t.Fatalf("manifests = %v", ctx.Manifests)
	}
	if !strings.Contains(ctx.Prompt, "# Reason: why") {
		t.Fatalf("manifest reason missing from prompt:\n%s", ctx.Prompt)
	}
}

// 缺文件只警告不致命——一次 spawn 因为一个顺手写的路径拼错就整体失败，
// 代价远大于少带一份上下文。
func TestAssembleContextMissingFileIsNotFatal(t *testing.T) {
	dir := t.TempDir()
	ctx := assembleContext(dir, []string{"nope.md"}, nil, nil)
	if ctx.Prompt != "" || len(ctx.Paths) != 0 {
		t.Fatalf("expected empty context, got %+v", ctx)
	}
}

// =============================================================================
// claude 适配器
// =============================================================================

func TestClaudeParseLineTextAndDone(t *testing.T) {
	a := &claudeAdapter{}
	res := a.ParseLine(`{"type":"assistant","message":{"content":[{"type":"text","text":"hi"},{"type":"thinking","thinking":"..."}]}}`, nil)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindMessage {
		t.Fatalf("events = %+v", res.Events)
	}
	if res.Events[0].Payload["text"] != "hi" {
		t.Fatalf("payload = %+v", res.Events[0].Payload)
	}

	res = a.ParseLine(`{"type":"result","is_error":false,"duration_ms":12,"num_turns":2}`, nil)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindDone {
		t.Fatalf("done event = %+v", res.Events)
	}
	// 刻意不把 result 文本复制到 done 上，否则消费方会渲染两遍。
	if _, ok := res.Events[0].Payload["text"]; ok {
		t.Fatal("done must not carry text")
	}
}

func TestClaudeParseLineToolUseMcp(t *testing.T) {
	a := &claudeAdapter{}
	res := a.ParseLine(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__github__list_prs","input":{"a":1}}]}}`, nil)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindProgress {
		t.Fatalf("events = %+v", res.Events)
	}
	detail := res.Events[0].Payload["detail"].(map[string]any)
	if detail["kind"] != "mcp" || detail["server"] != "github" || detail["tool_name"] != "list_prs" {
		t.Fatalf("detail = %+v", detail)
	}
}

func TestClaudeParseLineUnparseable(t *testing.T) {
	a := &claudeAdapter{}
	res := a.ParseLine(`not json`, nil)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindError {
		t.Fatalf("events = %+v", res.Events)
	}
	if res.Events[0].Payload["message"] != "Failed to parse Claude stdout line" {
		t.Fatalf("payload = %+v", res.Events[0].Payload)
	}
}

func TestClaudeParseLineInitPersistsSession(t *testing.T) {
	a := &claudeAdapter{}
	res := a.ParseLine(`{"type":"system","subtype":"init","session_id":"s1"}`, nil)
	if res.Side == nil || res.Side.PersistSessionID != "s1" {
		t.Fatalf("side = %+v", res.Side)
	}
	if len(res.Events) != 0 {
		t.Fatalf("init must not emit an event, got %+v", res.Events)
	}
}

func TestClaudeBuildArgsPrefersPromptFile(t *testing.T) {
	a := &claudeAdapter{}
	args := a.BuildArgs(SupervisorView{Model: "m", SystemPrompt: "inline", SystemPromptFile: "/p.md"})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--append-system-prompt-file /p.md") {
		t.Fatalf("args = %v", args)
	}
	if strings.Contains(joined, "--append-system-prompt inline") {
		t.Fatalf("inline flag must be shadowed: %v", args)
	}
}

func TestShouldUseSystemPromptFile(t *testing.T) {
	if shouldUseSystemPromptFile("short") {
		t.Fatal("short prompt must stay inline")
	}
	if !shouldUseSystemPromptFile(strings.Repeat("x", 9000)) {
		t.Fatal("oversized prompt must go to a file")
	}
	if shouldUseSystemPromptFile("   ") {
		t.Fatal("blank prompt must not force a file")
	}
}

func TestClaudeEncodeUserMessage(t *testing.T) {
	a := &claudeAdapter{}
	line := a.EncodeUserMessage("hi", nil)
	if !strings.HasSuffix(line, "\n") {
		t.Fatal("line must be newline-terminated")
	}
	var msg map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &msg); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if msg["type"] != "user" {
		t.Fatalf("type = %v", msg["type"])
	}
}

// =============================================================================
// codex 适配器
// =============================================================================

func TestCodexParseLineThreadStartResponse(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	id := ctx.(*CodexCtx).nextID
	ctx.(*CodexCtx).Pending[id] = "thread/start"
	res := a.ParseLine(`{"jsonrpc":"2.0","id":1,"result":{"thread":{"id":"t-1"}}}`, ctx)
	if res.Side == nil || res.Side.PersistThreadID != "t-1" || res.Side.PersistSessionID != "t-1" {
		t.Fatalf("side = %+v", res.Side)
	}
	if !a.IsReady(ctx) {
		t.Fatal("adapter should be ready after thread/start")
	}
}

func TestCodexParseLineSkipsNoise(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	res := a.ParseLine(`{"method":"thread/tokenUsage/updated","params":{}}`, ctx)
	if len(res.Events) != 0 {
		t.Fatalf("noise produced events: %+v", res.Events)
	}
}

// commentary 阶段的 agentMessage 是旁白，必须映射成 progress，好让
// `kind:message` 保持「一轮一个答案」。
func TestCodexCommentaryBecomesProgress(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	line := `{"method":"item/completed","params":{"item":{"type":"agentMessage","phase":"commentary","text":"thinking out loud"}}}`
	res := a.ParseLine(line, ctx)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindProgress {
		t.Fatalf("events = %+v", res.Events)
	}
}

func TestCodexPendingDoneFlushesAfterFinalMessage(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	// codex 先发 turn/completed，此时还没有最终答案。
	if res := a.ParseLine(`{"method":"turn/completed","params":{"turn":{}}}`, ctx); len(res.Events) != 0 {
		t.Fatalf("expected deferral, got %+v", res.Events)
	}
	res := a.ParseLine(`{"method":"item/completed","params":{"item":{"type":"agentMessage","text":"answer"}}}`, ctx)
	if len(res.Events) != 2 {
		t.Fatalf("expected message + done, got %+v", res.Events)
	}
	if res.Events[0].Kind != channel.KindMessage || res.Events[1].Kind != channel.KindDone {
		t.Fatalf("order = %s, %s", res.Events[0].Kind, res.Events[1].Kind)
	}
}

func TestCodexBlocksCollabRecursion(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	res := a.ParseLine(`{"method":"item/started","params":{"item":{"type":"collabAgentToolCall"}}}`, ctx)
	if len(res.Events) != 1 || res.Events[0].Kind != channel.KindError {
		t.Fatalf("events = %+v", res.Events)
	}
}

func TestCodexServerRequestElicitationAutoAccept(t *testing.T) {
	a := &codexAdapter{}
	ctx := a.CreateCtx()
	res := a.ParseLine(`{"method":"mcpServer/elicitation/request","id":9,"params":{"serverName":"gh"}}`, ctx)
	if res.Side == nil || len(res.Side.Reply) != 1 {
		t.Fatalf("side = %+v", res.Side)
	}
	if !strings.Contains(res.Side.Reply[0], `"action":"accept"`) {
		t.Fatalf("reply = %s", res.Side.Reply[0])
	}
}

func TestCodexThreadStartParamsDisableMultiAgent(t *testing.T) {
	params := buildCodexThreadStartParams("/cwd", "prompt", "")
	if params["approvalPolicy"] != "never" {
		t.Fatalf("approvalPolicy = %v", params["approvalPolicy"])
	}
	if params["sandbox"] != "workspace-write" {
		t.Fatalf("sandbox default = %v", params["sandbox"])
	}
	cfg := params["config"].(map[string]any)
	features := cfg["features"].(map[string]any)
	if features["multi_agent"] != false {
		t.Fatalf("multi_agent = %v", features["multi_agent"])
	}
}

func TestParseCodexSandboxMode(t *testing.T) {
	if m, err := parseCodexSandboxMode(""); err != nil || m != "" {
		t.Fatalf("empty = %q, %v", m, err)
	}
	if _, err := parseCodexSandboxMode("nope"); err == nil {
		t.Fatal("expected error")
	}
}

// =============================================================================
// provider 注册表
// =============================================================================

func TestProviderRegistry(t *testing.T) {
	if !isProvider("claude") || !isProvider("codex") {
		panic("registry missing built-in providers")
	}
	if isProvider("gemini") {
		panic("unknown provider must not be registered")
	}
	if _, err := getAdapter("nope"); err == nil {
		panic("getAdapter must reject unknown provider")
	}
}

// =============================================================================
// 系统提示词组装
// =============================================================================

func TestBuildWorkerSystemPromptOrderAndInjectionGuard(t *testing.T) {
	prompt := buildWorkerSystemPrompt("ch\nfake", "w\nfake", "ROLE", "CTX")
	if strings.Contains(prompt, "ch\nfake") {
		t.Fatal("channel name must be stripped of control characters")
	}
	if !strings.Contains(prompt, "chfake") || !strings.Contains(prompt, "wfake") {
		t.Fatalf("names mangled unexpectedly:\n%s", prompt)
	}
	role := strings.Index(prompt, "# AGENT ROLE")
	ctx := strings.Index(prompt, "# CONTEXT FILES")
	if role < 0 || ctx < 0 || role > ctx {
		t.Fatalf("section order wrong (role=%d ctx=%d)", role, ctx)
	}
	// 协议前缀必须在最前面，好让后面那些「仅供参考」的内容无法覆盖它。
	if !strings.HasPrefix(prompt, "[TRELLIS CHANNEL PROTOCOL") {
		t.Fatalf("protocol prefix missing:\n%s", prompt)
	}
}

func TestSafeIdentifierKeepsOrdinaryText(t *testing.T) {
	if got := safeIdentifier("arch-1"); got != "arch-1" {
		t.Fatalf("safeIdentifier = %q", got)
	}
	if got := safeIdentifier("a\r\nb"); got != "ab" {
		t.Fatalf("safeIdentifier = %q", got)
	}
}

// =============================================================================
// 关闭原因 / 游标
// =============================================================================

func TestReadExternalShutdownReasonFallsBack(t *testing.T) {
	if got := readExternalShutdownReason("nope", "nope", "_missing_bucket"); got != reasonExplicitKill {
		t.Fatalf("reason = %q", got)
	}
}

func TestInboxCursorRoundTrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TRELLIS_CHANNEL_ROOT", root)
	project := "p"
	// worker 文件落在 channel 目录里，目录不存在时写入会被静默忽略（游标是
	// 尽力而为的），所以测试要先建好目录。
	dir, err := channel.ChannelDir("c", project)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := readInboxCursor("c", "w", project); got != 0 {
		t.Fatalf("missing cursor = %v, want 0", got)
	}
	writeInboxCursor("c", "w", project, 7)
	if got := readInboxCursor("c", "w", project); got != 7 {
		t.Fatalf("cursor = %v, want 7", got)
	}
}

func TestEmptyLabelsArrayIsPreservedByReducer(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TRELLIS_CHANNEL_ROOT", root)
	ref, err := channel.ResolveRefForCreate("lab", channel.ResolveOptions{Scope: channel.ScopeProject})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := channel.AppendEvent(ref, channel.Partial{
		"kind": "create", "by": "main", "labels": []any{},
	}); err != nil {
		t.Fatal(err)
	}
	events, err := channel.ReadEvents(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	meta := channel.ReduceChannelMetadata(events)
	if meta.Labels == nil || len(meta.Labels) != 0 {
		t.Fatalf("labels = %#v, want empty non-nil slice", meta.Labels)
	}
}

// TestLoadAgentsFromScaffold 做一次跨包的往返：把 trellis 包落盘的 agent 定义
// 交给 CLI 的 loadAgent 读回来。
//
// 这条链路的两个端点由不同的包维护（一个负责写、一个负责读），而它们之间只
// 有一份文件格式作为契约。任一侧改了 frontmatter 的形状，另一侧不会编译失败
// ——只会静默地读不出 provider。所以这里必须真的往返一次。
func TestLoadAgentsFromScaffold(t *testing.T) {
	dir := t.TempDir()
	agentsDir := filepath.Join(dir, ".trellis", "agents")
	if err := os.MkdirAll(agentsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	defs := trellis.AgentDefs()
	if len(defs) != 5 {
		t.Fatalf("AgentDefs() = %d, want 5", len(defs))
	}
	for _, def := range defs {
		content := trellis.RenderAgentFile(def)
		if err := os.WriteFile(filepath.Join(agentsDir, def.Name+".md"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, def := range defs {
		loaded, err := loadAgent(def.Name, dir, nil)
		if err != nil {
			t.Fatalf("loadAgent(%s): %v", def.Name, err)
		}
		if loaded.Provider != def.Provider {
			t.Errorf("%s: provider = %q, want %q", def.Name, loaded.Provider, def.Provider)
		}
		if loaded.SystemPrompt == "" {
			t.Errorf("%s: empty system prompt", def.Name)
		}
		if loaded.Description == "" {
			t.Errorf("%s: empty description", def.Name)
		}
	}
}
