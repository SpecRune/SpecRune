package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/mem"
)

// =============================================================================
// `specrune mem` CLI 层测试
// =============================================================================
//
// 对译自上游 `packages/cli/test/commands/mem-helpers.test.ts` 与
// `mem-integration.test.ts`：argv 解析、参数到 filter 的翻译、终端渲染、
// 以及退出码。检索与切片的逻辑在 internal/mem 里已有对照测试，这里只管
// CLI 自己的那几件事。

// cliResult 是一次 CLI 调用的输出。
type cliResult struct {
	Stdout string
	Stderr string
	Code   int
}

// runMemCLI 在给定工作目录下执行一条 mem 命令。
func runMemCLI(t *testing.T, cwd string, args ...string) cliResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	app := &App{Version: "test", Stdout: &out, Stderr: &errBuf, Stdin: strings.NewReader(""), Cwd: cwd}
	code := app.Run(append([]string{"mem"}, args...))
	return cliResult{Stdout: out.String(), Stderr: errBuf.String(), Code: code}
}

// isolateMemHome 与 mem 包的端到端测试同一套隔离：把家目录与所有平台覆盖
// 变量都指向临时目录，避免读到开发机上真实存在的会话库。
func isolateMemHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("OPENCODE_DB", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
	t.Setenv("DEVIN_DB_PATH", "")
	return home
}

// -----------------------------------------------------------------------------
// 参数解析
// -----------------------------------------------------------------------------

func TestMemParseArgs(t *testing.T) {
	// `--flag value` 与独立 `--flag` 两种形态。
	flags := parseArgs([]string{"memory", "leak", "--platform", "claude", "--global", "--limit", "10"},
		"json", "global", "include-children", "help", "h")
	if got := flags.arg(0); got != "memory" {
		t.Fatalf("第一个位置参数 = %q", got)
	}
	if got := flags.arg(1); got != "leak" {
		t.Fatalf("第二个位置参数 = %q", got)
	}
	if got := flags.flag("platform"); got != "claude" {
		t.Fatalf("--platform = %q", got)
	}
	if !flags.boolFlag("global") {
		t.Fatal("--global 应解析为布尔真")
	}
	if got := flags.flag("limit"); got != "10" {
		t.Fatalf("--limit = %q", got)
	}

	// 末尾的裸选项按布尔真处理。
	tail := parseArgs([]string{"--json"}, "json", "global", "include-children", "help", "h")
	if !tail.boolFlag("json") {
		t.Fatal("末尾的 --json 应为布尔真")
	}

	// 布尔选项不能吃掉后面的位置参数。
	sc := parseArgs([]string{"--include-children", "kw"}, "json", "global", "include-children", "help", "h")
	if !sc.boolFlag("include-children") {
		t.Fatal("--include-children 应为布尔真")
	}
	if got := sc.arg(0); got != "kw" {
		t.Fatalf("--include-children 之后的位置参数 = %q, want kw", got)
	}
}

// -----------------------------------------------------------------------------
// 参数 → Filter
// -----------------------------------------------------------------------------

func TestMemBuildFilter(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()

	newApp := func() *App {
		return &App{Version: "test", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Cwd: cwd}
	}
	boolFlags := []string{"json", "global", "include-children", "help", "h"}

	t.Run("默认 platform=all、limit=50、按 cwd 限定", func(t *testing.T) {
		f, err := newApp().memBuildFilter(parseArgs(nil, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		if f.Platform != "all" {
			t.Fatalf("platform = %q, want all", f.Platform)
		}
		if f.Limit == nil || *f.Limit != 50 {
			t.Fatalf("limit = %v, want 50", f.Limit)
		}
		want, _ := filepath.Abs(cwd)
		if f.Cwd != want {
			t.Fatalf("cwd = %q, want %q", f.Cwd, want)
		}
		if f.Since != nil || f.Until != nil {
			t.Fatal("默认不应有时间边界")
		}
	})

	t.Run("接受七个平台名", func(t *testing.T) {
		for _, kind := range mem.SourceKinds {
			f, err := newApp().memBuildFilter(parseArgs([]string{"--platform", string(kind), "--global"}, boolFlags...))
			if err != nil {
				t.Fatalf("platform=%s 应被接受: %v", kind, err)
			}
			if f.Platform != string(kind) {
				t.Fatalf("platform = %q, want %q", f.Platform, kind)
			}
			if f.Cwd != "" {
				t.Fatalf("--global 下 cwd 应为空，得到 %q", f.Cwd)
			}
		}
	})

	t.Run("--global 丢弃 cwd 限定", func(t *testing.T) {
		f, err := newApp().memBuildFilter(parseArgs([]string{"--global"}, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		if f.Cwd != "" {
			t.Fatalf("cwd = %q, want 空", f.Cwd)
		}
	})

	t.Run("--cwd all 是跨项目保留字，等价 --global", func(t *testing.T) {
		f, err := newApp().memBuildFilter(parseArgs([]string{"--cwd", "all"}, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		// 关键：不能被 filepath.Abs 当相对路径拼成 <cwd>/all。
		if f.Cwd != "" {
			t.Fatalf("cwd = %q, want 空（--cwd all 等价 --global）", f.Cwd)
		}
	})

	t.Run("--since 是含端点的下界，--until 补到当天最后一刻", func(t *testing.T) {
		f, err := newApp().memBuildFilter(parseArgs([]string{"--since", "2026-04-01", "--until", "2026-04-30"}, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		if f.Since == nil || mem.ISOString(*f.Since) != "2026-04-01T00:00:00.000Z" {
			t.Fatalf("since = %v", f.Since)
		}
		// 不补到 23:59:59.999 的话，「到 4 月 30 日为止」会漏掉那一整天。
		if f.Until == nil || mem.ISOString(*f.Until) != "2026-04-30T23:59:59.999Z" {
			t.Fatalf("until = %v", f.Until)
		}
	})

	t.Run("--cwd 覆盖工作目录并解析相对路径", func(t *testing.T) {
		rel := filepath.Join("some", "relative", "path")
		f, err := newApp().memBuildFilter(parseArgs([]string{"--cwd", rel}, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := filepath.Abs(rel)
		if f.Cwd != want {
			t.Fatalf("cwd = %q, want %q", f.Cwd, want)
		}
	})

	t.Run("非法取值报用法错误", func(t *testing.T) {
		cases := [][]string{
			{"--platform", "nope"},
			{"--since", "nope"},
			{"--until", "nope"},
			{"--limit", "abc"},
			{"--limit"},
		}
		for _, args := range cases {
			_, err := newApp().memBuildFilter(parseArgs(args, boolFlags...))
			if err == nil {
				t.Fatalf("args=%v 应报错", args)
			}
			if _, ok := err.(*UsageError); !ok {
				t.Fatalf("args=%v 的错误类型 = %T, want *UsageError（退出码 2）", args, err)
			}
		}
	})

	t.Run("--limit 0 是合法输入而不是回落到 50", func(t *testing.T) {
		f, err := newApp().memBuildFilter(parseArgs([]string{"--limit", "0"}, boolFlags...))
		if err != nil {
			t.Fatal(err)
		}
		if f.Limit == nil || *f.Limit != 0 {
			t.Fatalf("limit = %v, want 0", f.Limit)
		}
	})
}

// -----------------------------------------------------------------------------
// 渲染小工具
// -----------------------------------------------------------------------------

func TestMemShortDate(t *testing.T) {
	// 与上游一致：空值给出 9 个空格，让列仍然对齐。
	if got := memShortDate(""); got != "         " {
		t.Fatalf("= %q, want 9 个空格", got)
	}
	if got := memShortDate("2026-04-15T13:30:45.123Z"); got != "2026-04-15 13:30" {
		t.Fatalf("= %q", got)
	}
	// 过短的串原样返回，不补不裁。
	if got := memShortDate("2026"); got != "2026" {
		t.Fatalf("= %q", got)
	}
}

func TestMemShortPath(t *testing.T) {
	home := isolateMemHome(t)

	if got := memShortPath(""); got != "(no cwd)" {
		t.Fatalf("空值 = %q", got)
	}
	if got := memShortPath(filepath.Join(home, "projects", "foo")); got != filepath.Join("~", "projects", "foo") {
		t.Fatalf("主目录内 = %q", got)
	}
	// 主目录之外的路径原样保留。
	if got := memShortPath("/etc/hosts"); got != "/etc/hosts" {
		t.Fatalf("主目录外 = %q", got)
	}
}

func TestMemSessionIDPadding(t *testing.T) {
	// 短 id 右侧补空格到 12 列。
	if got := memSessionID("abc"); got != "abc         " {
		t.Fatalf("= %q", got)
	}
	// 长 id 截断到 12。
	got := memSessionID("deadbeef-1234-5678")
	if got != "deadbeef-123" {
		t.Fatalf("= %q", got)
	}
	if len(got) != 12 {
		t.Fatalf("长度 = %d, want 12", len(got))
	}
}

// -----------------------------------------------------------------------------
// 端到端：输出与退出码
// -----------------------------------------------------------------------------

// seedCLIClaude 铺一份 Claude 会话，返回会话 id。
func seedCLIClaude(t *testing.T, cwd string) string {
	t.Helper()
	const id = "deadbeef-1234-5678-9abc-def012345678"
	// 复刻 Claude 的项目目录命名规则：分隔符、冒号、下划线、点都变成 `-`。
	safe := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "_", "-", ".", "-").Replace(cwd)
	dir := filepath.Join(mem.HomeDir(), ".claude", "projects", safe)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"user","cwd":` + jsonString(cwd) + `,"timestamp":"2026-04-15T10:00:00Z","message":{"role":"user","content":"I want to debug a memory leak"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Memory leaks usually come from unbounded caches."}]}}`,
		`{"type":"user","message":{"role":"user","content":"great, can you find the cache in our heap dump?"}}`,
	}
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return id
}

func jsonString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func TestMemCLIList(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "list", "--cwd", cwd)
	if res.Code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", res.Code, res.Stderr)
	}
	if !strings.Contains(res.Stdout, id[:12]) {
		t.Fatalf("输出应含会话 id 前缀，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "1 session(s)") {
		t.Fatalf("输出应含计数，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "scope: project=") {
		t.Fatalf("输出应含作用域标题，得到:\n%s", res.Stdout)
	}

	// --json 必须是可解析的数组。
	jsonRes := runMemCLI(t, cwd, "list", "--cwd", cwd, "--json")
	if jsonRes.Code != 0 {
		t.Fatalf("退出码 = %d", jsonRes.Code)
	}
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(jsonRes.Stdout), &parsed); err != nil {
		t.Fatalf("--json 输出不可解析: %v\n%s", err, jsonRes.Stdout)
	}
	if len(parsed) != 1 || parsed[0]["id"] != id {
		t.Fatalf("解析结果 = %v", parsed)
	}
	if parsed[0]["platform"] != "claude" {
		t.Fatalf("platform = %v", parsed[0]["platform"])
	}
}

func TestMemCLIListEmptyStillPrintsCount(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()

	res := runMemCLI(t, cwd, "list", "--cwd", cwd)
	if res.Code != 0 {
		t.Fatalf("退出码 = %d", res.Code)
	}
	if !strings.Contains(res.Stdout, "(no sessions)") {
		t.Fatalf("应提示没有会话，得到:\n%s", res.Stdout)
	}
	// 空结果也要打印计数行：脚本靠它判断命令确实跑完了。
	if !strings.Contains(res.Stdout, "0 session(s)") {
		t.Fatalf("空结果也应打印计数行，得到:\n%s", res.Stdout)
	}
}

func TestMemCLISearch(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd)
	if res.Code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", res.Code, res.Stderr)
	}
	if !strings.Contains(res.Stdout, id[:12]) {
		t.Fatalf("输出应含会话 id，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "score=") {
		t.Fatalf("输出应含 score，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "hits=") {
		t.Fatalf("输出应含 hits，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "[user] I want to debug a memory leak") {
		t.Fatalf("输出应含带角色前缀的摘录，得到:\n%s", res.Stdout)
	}

	// JSON 形状：扁平化的 hit 统计字段。
	jsonRes := runMemCLI(t, cwd, "search", "memory", "--cwd", cwd, "--json")
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(jsonRes.Stdout), &parsed); err != nil {
		t.Fatalf("--json 输出不可解析: %v\n%s", err, jsonRes.Stdout)
	}
	if len(parsed) != 1 {
		t.Fatalf("匹配数 = %d", len(parsed))
	}
	for _, key := range []string{"session", "score", "hit_count", "user_count", "asst_count", "total_turns", "descendants_merged", "excerpts"} {
		if _, ok := parsed[0][key]; !ok {
			t.Fatalf("缺少字段 %q，得到 %v", key, parsed[0])
		}
	}

	// 无匹配。
	miss := runMemCLI(t, cwd, "search", "kombucha", "--cwd", cwd)
	if !strings.Contains(miss.Stdout, "(no matches)") {
		t.Fatalf("应提示无匹配，得到:\n%s", miss.Stdout)
	}
}

func TestMemCLIContext(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "context", id[:8], "--cwd", cwd, "--grep", "memory")
	if res.Code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", res.Code, res.Stderr)
	}
	if !strings.Contains(res.Stdout, "# context: [claude] "+id) {
		t.Fatalf("输出应含会话标题行，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "← hit") {
		t.Fatalf("输出应标记命中轮次，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "# turns shown: ") {
		t.Fatalf("输出应含预算行，得到:\n%s", res.Stdout)
	}

	jsonRes := runMemCLI(t, cwd, "context", id[:8], "--cwd", cwd, "--grep", "memory", "--json")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(jsonRes.Stdout), &parsed); err != nil {
		t.Fatalf("--json 输出不可解析: %v\n%s", err, jsonRes.Stdout)
	}
	if _, ok := parsed["session"]; !ok {
		t.Fatalf("缺少 session 字段：%v", parsed)
	}
	if _, ok := parsed["turns"].([]any); !ok {
		t.Fatalf("turns 应为数组：%v", parsed["turns"])
	}
}

func TestMemCLIExtract(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "extract", id, "--cwd", cwd)
	if res.Code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", res.Code, res.Stderr)
	}
	if !strings.Contains(res.Stdout, "## Human") || !strings.Contains(res.Stdout, "## Assistant") {
		t.Fatalf("输出应含角色标题，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "memory leak") {
		t.Fatalf("输出应含对话正文，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "# phase: all") {
		t.Fatalf("输出应含 phase 行，得到:\n%s", res.Stdout)
	}

	// --grep 只留下命中的轮次：助手那句带 cache，开场白不带。
	filtered := runMemCLI(t, cwd, "extract", id, "--cwd", cwd, "--grep", "cache")
	if filtered.Code != 0 {
		t.Fatalf("退出码 = %d", filtered.Code)
	}
	if !strings.Contains(filtered.Stdout, "cache") {
		t.Fatalf("过滤后应含命中内容，得到:\n%s", filtered.Stdout)
	}
	if strings.Contains(filtered.Stdout, "debug a memory leak") {
		t.Fatalf("过滤后不应含未命中的轮次，得到:\n%s", filtered.Stdout)
	}
	if !strings.Contains(filtered.Stdout, "(filtered by /cache/)") {
		t.Fatalf("输出应标明过滤词，得到:\n%s", filtered.Stdout)
	}

	// 无 brainstorm 边界：告警走 stderr，正文仍是全量对话。
	noBoundary := runMemCLI(t, cwd, "extract", id, "--cwd", cwd, "--phase", "brainstorm")
	if noBoundary.Code != 0 {
		t.Fatalf("退出码 = %d", noBoundary.Code)
	}
	if !strings.Contains(noBoundary.Stderr, "no task.py create/start boundary") {
		t.Fatalf("stderr 应含告警，得到:\n%s", noBoundary.Stderr)
	}
	if !strings.Contains(noBoundary.Stdout, "memory leak") {
		t.Fatalf("告警后仍应返回全量对话，得到:\n%s", noBoundary.Stdout)
	}
	// 告警必须走 stderr：混进 stdout 会让 `--json` 的管道解析失败。
	if strings.Contains(noBoundary.Stdout, "warning:") {
		t.Fatalf("告警不应出现在 stdout，得到:\n%s", noBoundary.Stdout)
	}

	// --phase implement 在没有边界时输出空轮次。
	emptyImplement := runMemCLI(t, cwd, "extract", id, "--cwd", cwd, "--phase", "implement", "--json")
	var parsed map[string]any
	if err := json.Unmarshal([]byte(emptyImplement.Stdout), &parsed); err != nil {
		t.Fatalf("--json 不可解析: %v\n%s", err, emptyImplement.Stdout)
	}
	if turns, ok := parsed["turns"].([]any); !ok || len(turns) != 0 {
		t.Fatalf("turns = %v, want 空数组", parsed["turns"])
	}
	if windows, ok := parsed["windows"].([]any); !ok || len(windows) != 0 {
		t.Fatalf("windows = %v, want 空数组", parsed["windows"])
	}
}

func TestMemCLIProjects(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "projects")
	if res.Code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", res.Code, res.Stderr)
	}
	if !strings.Contains(res.Stdout, "active projects") {
		t.Fatalf("输出应含标题，得到:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "claude:1") {
		t.Fatalf("输出应含平台计数，得到:\n%s", res.Stdout)
	}

	// projects 恒定全局扫描：即使给了 --cwd 也要聚合出全部项目。
	scoped := runMemCLI(t, cwd, "projects", "--cwd", "/somewhere/else", "--json")
	var parsed []map[string]any
	if err := json.Unmarshal([]byte(scoped.Stdout), &parsed); err != nil {
		t.Fatalf("--json 不可解析: %v\n%s", err, scoped.Stdout)
	}
	if len(parsed) != 1 {
		t.Fatalf("应聚合出 1 个项目，得到 %v", parsed)
	}
	if parsed[0]["sessions"].(float64) != 1 {
		t.Fatalf("sessions = %v, want 1", parsed[0]["sessions"])
	}
}

// -----------------------------------------------------------------------------
// 退出码
// -----------------------------------------------------------------------------

func TestMemCLIExitCodes(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	cases := []struct {
		name string
		args []string
		code int
	}{
		// 用法错误一律退出码 2。
		{"未知子命令", []string{"bogus"}, 2},
		{"未知平台", []string{"list", "--platform", "nope"}, 2},
		{"search 缺关键词", []string{"search", "--cwd", cwd}, 2},
		{"context 缺会话 id", []string{"context", "--cwd", cwd}, 2},
		{"extract 缺会话 id", []string{"extract", "--cwd", cwd}, 2},
		{"未知 phase", []string{"extract", id, "--cwd", cwd, "--phase", "garbage"}, 2},
		{"grep 为空串", []string{"context", id, "--cwd", cwd, "--grep", ""}, 2},
		{"grep 全空白", []string{"context", id, "--cwd", cwd, "--grep", "   "}, 2},
		{"会话不存在", []string{"context", "no-such-id", "--cwd", cwd}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := runMemCLI(t, cwd, tc.args...)
			if res.Code != tc.code {
				t.Fatalf("退出码 = %d, want %d（stdout=%q stderr=%q）", res.Code, tc.code, res.Stdout, res.Stderr)
			}
			if strings.TrimSpace(res.Stderr) == "" {
				t.Fatal("用法错误应写到 stderr")
			}
		})
	}
}

func TestMemCLIHelp(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()

	// 三个帮助写法都要能用。注意 `mem --help` 的 `--help` 是**子命令位**上的
	// 取值：分发器把 args[0] 当子命令，所以选项不能写在子命令前面。
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}} {
		res := runMemCLI(t, cwd, args...)
		if res.Code != 0 {
			t.Fatalf("args=%v 退出码 = %d, stderr=%s", args, res.Code, res.Stderr)
		}
		if !strings.Contains(res.Stdout, "specrune mem") {
			t.Fatalf("args=%v 应打印帮助，得到:\n%s", args, res.Stdout)
		}
	}

	res := runMemCLI(t, cwd, "help")
	if !strings.Contains(res.Stdout, "claude|codex|devin|dsh|grok|opencode|pi|zcode|all") {
		t.Fatalf("帮助应列出全部平台，得到:\n%s", res.Stdout)
	}
	for _, sub := range memSubcommands {
		if !strings.Contains(res.Stdout, sub) {
			t.Fatalf("帮助应提到子命令 %q，得到:\n%s", sub, res.Stdout)
		}
	}
}

// TestMemCLIDefaultsToList 确认裸 `mem` 等于 `mem list`。
func TestMemCLIDefaultsToList(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	seedCLIClaude(t, cwd)

	bare := runMemCLI(t, cwd)
	explicit := runMemCLI(t, cwd, "list")
	if bare.Code != 0 || explicit.Code != 0 {
		t.Fatalf("退出码 = %d / %d（stderr=%s）", bare.Code, explicit.Code, bare.Stderr)
	}
	if bare.Stdout != explicit.Stdout {
		t.Fatalf("裸 mem 应与 mem list 输出一致：\n%q\nvs\n%q", bare.Stdout, explicit.Stdout)
	}
	if !strings.Contains(bare.Stdout, "1 session(s)") {
		t.Fatalf("应列出会话，得到:\n%s", bare.Stdout)
	}
}

// TestMemCLIRegisteredInDispatcher 确认命令已经挂到顶层分发器上。
func TestMemCLIRegisteredInDispatcher(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()

	var out, errBuf bytes.Buffer
	app := &App{Version: "test", Stdout: &out, Stderr: &errBuf, Stdin: strings.NewReader(""), Cwd: cwd}
	code := app.Run([]string{"mem", "list", "--cwd", cwd})
	if code != 0 {
		t.Fatalf("退出码 = %d, stderr=%s", code, errBuf.String())
	}
	// 顶层帮助也应列出 mem。
	out.Reset()
	if code := app.Run([]string{"help"}); code != 0 {
		t.Fatalf("help 退出码 = %d", code)
	}
	if !strings.Contains(out.String(), "mem search") {
		t.Fatalf("顶层帮助应列出 mem 子命令，得到:\n%s", out.String())
	}
}

// TestMemCLIJSONIsPipeClean 确认 `--json` 的输出是干净的 JSON。
//
// 告警、进度、提示一律走 stderr。往 stdout 混一行警告，`| jq` 就会整体失败，
// 而那正是 `--json` 存在的意义。
func TestMemCLIJSONIsPipeClean(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	for _, args := range [][]string{
		{"list", "--cwd", cwd, "--json"},
		{"search", "memory", "--cwd", cwd, "--json"},
		{"context", id, "--cwd", cwd, "--json"},
		{"extract", id, "--cwd", cwd, "--phase", "brainstorm", "--json"},
		{"projects", "--json"},
	} {
		res := runMemCLI(t, cwd, args...)
		var any0 any
		if err := json.Unmarshal([]byte(res.Stdout), &any0); err != nil {
			t.Fatalf("args=%v 的 stdout 不是合法 JSON: %v\n%s", args, err, res.Stdout)
		}
	}
}

// TestMemCLIProjectScopeDefault 确认默认按当前目录限定作用域。
func TestMemCLIProjectScopeDefault(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	seedCLIClaude(t, cwd)

	res := runMemCLI(t, cwd, "list")
	if !strings.Contains(res.Stdout, "scope: project=") {
		t.Fatalf("默认应按项目限定，得到:\n%s", res.Stdout)
	}
	global := runMemCLI(t, cwd, "list", "--global")
	if !strings.Contains(global.Stdout, "scope: global") {
		t.Fatalf("--global 应切换作用域，得到:\n%s", global.Stdout)
	}
	// --cwd all 是跨项目保留字：与 --global 收敛到同一状态，不拼成 <cwd>/all。
	cwdAll := runMemCLI(t, cwd, "list", "--cwd", "all")
	if !strings.Contains(cwdAll.Stdout, "scope: global") {
		t.Fatalf("--cwd all 应等价 --global（scope: global），得到:\n%s", cwdAll.Stdout)
	}
	if strings.Contains(cwdAll.Stdout, "scope: project=") {
		t.Fatalf("--cwd all 不应被当成项目目录，得到:\n%s", cwdAll.Stdout)
	}
}

// TestMemCLISinceUntilFiltering 端到端确认时间边界真的生效。
func TestMemCLISinceUntilFiltering(t *testing.T) {
	isolateMemHome(t)
	cwd := t.TempDir()
	id := seedCLIClaude(t, cwd)

	// fixture 的 created 是 2026-04-15，updated 是文件 mtime（今天）。
	// 用区间相交判断，所以「窗口完全在 created 之前」才会被排除。
	before := runMemCLI(t, cwd, "list", "--cwd", cwd, "--since", "2026-01-01", "--until", "2026-02-01")
	if strings.Contains(before.Stdout, id[:12]) {
		t.Fatalf("窗口之外的会话不应被列出，得到:\n%s", before.Stdout)
	}
	overlap := runMemCLI(t, cwd, "list", "--cwd", cwd, "--since", "2026-04-01", "--until", "2026-04-16")
	if !strings.Contains(overlap.Stdout, id[:12]) {
		t.Fatalf("窗口内的会话应被列出，得到:\n%s", overlap.Stdout)
	}
}
