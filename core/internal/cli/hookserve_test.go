package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/specrune"
)

// 本文件验证 Pi/OpenCode hook-serve 的帧协议、方法路由与预算档位（req:architecture#injection-bridge-percall）。
// 宿主每次调用启动独立子进程，收发一帧后结束；多帧测试只覆盖解帧循环，
// 不表示宿主复用进程。TS 宿主调用链另由 piplatform/ocplatform 的 E2E 覆盖。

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

// TestHookServeFramesCarryProtocol 锁住每一帧（成功与错误）都带协议版本。
//
// 只测成功帧时，错误路径少字段照样全绿；而插件在错误分支里最需要知道后端
// 协议是否还兼容——它的降级文案要按版本分流。
func TestHookServeFramesCarryProtocol(t *testing.T) {
	root, _ := initProject(t)
	resps := serveHook(t, root, []map[string]any{
		{"id": 1, "method": "workflow.state", "params": map[string]any{"repoRoot": root, "contextKey": "protocol"}},
		{"id": 2, "method": "nope", "params": map[string]any{}},
	})

	for i, resp := range resps {
		got, ok := resp["protocol"].(float64)
		if !ok {
			t.Fatalf("第 %d 帧缺少 protocol: %+v", i+1, resp)
		}
		if int(got) != specrune.ProtocolVersion {
			t.Fatalf("第 %d 帧 protocol = %v, want %d", i+1, got, specrune.ProtocolVersion)
		}
	}
	if resps[1]["error"] == nil || resps[1]["error"] == "" {
		t.Fatalf("错误帧应同时带 error 与 protocol: %+v", resps[1])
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

// serveHook 跑一个桥进程：把已备好的请求预灌进 stdin，按顺序取回响应。
//
// 预灌在这里是正确的：per-call 下**一个进程只服务一帧**（req:architecture#injection-bridge-process-shape），所以这里
// 每调一次 serveHook 就是一个独立进程，两次调用之间不共享任何内存状态。
// 「两次调用互不污染」由 TestHookServeCallsAreIndependent 单独钉住。
func serveHook(t *testing.T, root string, reqs []map[string]any) []map[string]any {
	t.Helper()
	var in bytes.Buffer
	for _, r := range reqs {
		writeHookFrame(t, &in, r)
	}

	var out bytes.Buffer
	app := &App{Stdout: &out, Stderr: &bytes.Buffer{}, Stdin: &in, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatalf("hook-serve 失败: %v", err)
	}

	r := bufio.NewReader(&out)
	resps := make([]map[string]any, 0, len(reqs))
	for range reqs {
		resps = append(resps, readHookResponse(t, r))
	}
	return resps
}

func ctxReq(id int, root, mode, key string) map[string]any {
	return map[string]any{
		"id": id, "method": "session.context",
		"params": map[string]any{"repoRoot": root, "mode": mode, "contextKey": key},
	}
}

// setDeveloper 改写 `.specrune/.developer`。
//
// 开发者身份是稳定段里唯一一处「改文件就改渲染结果」的字段，于是「响应变了/
// 没变」可以直接判读「有没有重新构建上下文」——不需要给 BuildSessionContext
// 装计数钩子。
func setDeveloper(t *testing.T, root, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".specrune", ".developer"),
		[]byte("name="+name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stableOf(t *testing.T, resp map[string]any) string {
	t.Helper()
	s, ok := resp["stable"].(string)
	if !ok {
		t.Fatalf("响应缺 stable 段: %+v", resp)
	}
	return s
}

// TestHookServeSplitModeInOneCall 钉住「一次调用拿两段」。
//
// 失效模式：分成 mode=stable 与 mode=volatile 两次调。BuildSessionContext 每次
// 都要跑 git（status / for-each-ref / log），两次调用等于把 git 成本翻倍——
// 逐轮预算顶不住，实测首次调用 timeout 而紧接着的第二次却能过，冷热差异就是
// 证据（req:injection-runtime#opencode-rpc-injection）。
func TestHookServeSplitModeInOneCall(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	got := serveHook(t, root, []map[string]any{ctxReq(1, root, "split", "splittest")})[0]

	stable := stableOf(t, got)
	volatile, _ := got["volatile"].(string)
	if !strings.Contains(stable, "## PATHS") {
		t.Errorf("split 的 stable 段缺 PATHS:\n%s", stable)
	}
	if strings.Contains(stable, "GIT STATUS") {
		t.Errorf("split 的 stable 段不应含 GIT STATUS:\n%s", stable)
	}
	if !strings.Contains(volatile, "GIT STATUS") {
		t.Errorf("split 的 volatile 段缺 GIT STATUS:\n%s", volatile)
	}
	// 两段必须真的分列，而不是都塞进 text。
	if text, _ := got["text"].(string); text != "" {
		t.Errorf("split 模式不该填 text（调用方要的是两段分开）:\n%s", text)
	}
}

// TestHookServeCallsAreIndependent 钉住 per-call 语义：连续两次调用各自拿到
// 正确且独立的结果，不存在跨调用污染。
//
// 这是 req:architecture#bridge-no-cache 改写后**最关键**的正向断言，且方向与常驻版完全相反。常驻版的对应
// 断言是「第二次命中缓存、仍报旧值」；per-call 之后每次调用是一个全新进程，
// 进程内没有任何可陈旧的状态，所以两次调用之间改了仓库，第二次**必须**报新值。
//
// 构造上刻意用「同一个 contextKey、同一个 mode 连发两次」：常驻版在这里必然
// 第二次报 alice，那正是本用例要排除的行为。
func TestHookServeCallsAreIndependent(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	first := serveHook(t, root, []map[string]any{ctxReq(1, root, "split", "percall")})[0]
	if !strings.Contains(stableOf(t, first), "Name: alice") {
		t.Fatalf("首次响应应含开发者 alice:\n%s", stableOf(t, first))
	}

	// 两次调用之间仓库变了，且不落任何失效信号——缓存已不存在，没有信号可落。
	setDeveloper(t, root, "bob")

	second := serveHook(t, root, []map[string]any{ctxReq(1, root, "split", "percall")})[0]
	if !strings.Contains(stableOf(t, second), "Name: bob") {
		t.Errorf("第二次调用是独立进程，应报改后的开发者 bob；报 alice 说明两次调用"+
			"共享了状态——per-call 之后进程内不存在缓存（req:architecture#bridge-no-cache）:\n%s", stableOf(t, second))
	}
}

// TestHookServeNewProcessAfterChildKilled 钉住「子进程在两次调用之间被杀，
// 下一次调用照常工作」。
//
// per-call 没有「重起」这个动作要测：下一轮天然是另一个全新进程（req:architecture#bridge-degradation-contract）。
// 这条用例钉的是它的前提——坏的那一次必须干净地死掉，且不留下任何能污染
// 下一次调用的状态。
func TestHookServeNewProcessAfterChildKilled(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	// 半截帧：头声明 200 字节，实际负载不足，后面直接 EOF。
	var broken bytes.Buffer
	broken.WriteString("Content-Length: 200\r\n\r\n")
	broken.WriteString(`{"id":1,"method":"ses`)

	var out bytes.Buffer
	app := &App{Stdout: &out, Stderr: &bytes.Buffer{}, Stdin: &broken, Cwd: root}
	if err := app.cmdHookServe(nil); err != nil {
		t.Fatalf("坏流下的退出不该算错误（宿主只看子进程没了）: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("坏流上不得回任何响应:\n%s", out.String())
	}

	// 重起的新桥必须完整工作。
	reborn := serveHook(t, root, []map[string]any{ctxReq(1, root, "split", "reborn")})[0]
	if !strings.Contains(stableOf(t, reborn), "## PATHS") {
		t.Errorf("重起的桥应完整服务:\n%s", stableOf(t, reborn))
	}
}

// TestHookServeBudgetTier 钉住预算档位只存在于桥这一侧。
//
// 失效模式：session.context 沿用 200ms 单一档位——那正是 req:injection-chain#budget-tier-background 记录的自写下
// 那天起就没成立过的数字（实测净成本 372ms）。后果是稳定段与易变段每轮静默
// 超时，只有不跑 git 的面包屑能到，症状是「注入时灵时不灵」且零报错。
func TestHookServeBudgetTier(t *testing.T) {
	for _, tc := range []struct {
		method string
		want   time.Duration
	}{
		{"session.context", 800 * time.Millisecond},
		{"workflow.state", 200 * time.Millisecond},
		{"never.heard.of.it", 200 * time.Millisecond},
	} {
		if got := hookServeBudget(tc.method); got != tc.want {
			t.Errorf("方法 %q 的预算应为 %v，实际 %v（req:architecture#bridge-budget-tiers 档位表）", tc.method, tc.want, got)
		}
	}
}

// TestHookServeBudgetServesSlowContext 钉住「超 200ms 的上下文构建仍被送达」。
//
// 用 300ms 的假派发模拟一次慢构建：它在 200ms 档下必然被判超预算，在 800ms 档
// 下必须正常应答。方法名走真实档位表，所以把 session.context 改回 200ms 会让
// 这条断言变红——这正是 Pi 侧至今每轮静默超时的那个洞。
// TestHookServeSessionContextRecordsSnapshot 钉住 req:injection-runtime#per-round-session-snapshot：逐轮 stable 段字节变化时
// 落一份会话快照，未变则不落——这是 OpenCode 宿主看板不再恒空的根。
func TestHookServeSessionContextRecordsSnapshot(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	countSession := func() int {
		n := 0
		for _, m := range specrune.ListSnapshots(root) {
			if m.Kind == specrune.SnapshotKindSession {
				n++
			}
		}
		return n
	}

	serveHook(t, root, []map[string]any{ctxReq(1, root, "stable", "snapsess")})
	if got := countSession(); got != 1 {
		t.Fatalf("首次 stable 注入后应有 1 份会话快照，实际 %d", got)
	}

	// 快照必须能反查到会话身份与稳定段正文（看板回放的前提）。
	latest, err := specrune.LoadLatestSessionSnapshotMeta(root, "snapsess")
	if err != nil || latest == nil {
		t.Fatalf("读会话快照元信息失败: %v / %+v", err, latest)
	}
	rec, err := specrune.LoadSnapshot(root, latest.ID)
	if err != nil {
		t.Fatalf("读会话快照正文失败: %v", err)
	}
	if !strings.Contains(rec.Block, "## PATHS") {
		t.Errorf("会话快照应记录稳定段全文（含 PATHS）：\n%s", rec.Block)
	}

	// 同内容再调一次：变化门拦住，不增。
	serveHook(t, root, []map[string]any{ctxReq(1, root, "stable", "snapsess")})
	if got := countSession(); got != 1 {
		t.Fatalf("稳定段未变不应新增会话快照，实际 %d", got)
	}

	// 稳定段变化（改开发者）：再落一份。
	setDeveloper(t, root, "bob")
	serveHook(t, root, []map[string]any{ctxReq(1, root, "stable", "snapsess")})
	if got := countSession(); got != 2 {
		t.Fatalf("稳定段变化后应新增 1 份会话快照，实际 %d", got)
	}
}

func TestHookServeBudgetServesSlowContext(t *testing.T) {
	app := &App{}
	slow := func(string, json.RawMessage, *hookResponse) error {
		time.Sleep(300 * time.Millisecond)
		return nil
	}

	if got := app.serveHookRequest(&hookRequest{Method: "session.context"}, &hookResponse{}, slow); !got.served {
		t.Error("session.context 的 800ms 档必须容得下 300ms 的构建——送不出去等于每轮静默超时")
	}
	if got := app.serveHookRequest(&hookRequest{Method: "workflow.state"}, &hookResponse{}, slow); got.served {
		t.Error("workflow.state 是 200ms 档，300ms 的派发应被判超预算")
	}
}

func TestHookServeBudgetMissExitsWithDedicatedCode(t *testing.T) {
	root, _ := initProject(t)
	seedSpec(t, root)

	// 把档位表改到必然超预算：这里验的是「超预算 ⇢ 专用退出码 + 零响应」，
	// 不验预算数值本身（那个由 TestHookServeBudgetTier 钉住）。
	prev, had := hookServeBudgets["workflow.state"]
	hookServeBudgets["workflow.state"] = time.Nanosecond
	t.Cleanup(func() {
		if had {
			hookServeBudgets["workflow.state"] = prev
		} else {
			delete(hookServeBudgets, "workflow.state")
		}
	})

	t.Setenv("SPECRUNE_PLUGIN_DEBUG", "1")

	var in bytes.Buffer
	writeHookFrame(t, &in, map[string]any{
		"id": 1, "method": "workflow.state",
		"params": map[string]any{"repoRoot": root, "contextKey": "budgetmiss"},
	})
	var out, errOut bytes.Buffer
	app := &App{Stdout: &out, Stderr: &errOut, Stdin: &in, Cwd: root}
	err := app.cmdHookServe(nil)

	code, ok := err.(*silentExit)
	if !ok {
		t.Fatalf("超预算应返回 silentExit，实际 %T: %v", err, err)
	}
	if code.code != hookServeBudgetMissExitCode {
		t.Fatalf("超预算退出码应为 %d，实际 %d——宿主靠它区分「主动放弃」与「崩了」，混用就会误熔断", hookServeBudgetMissExitCode, code.code)
	}
	if hookServeBudgetMissExitCode == 0 || hookServeBudgetMissExitCode == 1 || hookServeBudgetMissExitCode == 2 {
		t.Fatalf("退出码 %d 已被「无响应/通用错误/用法错误」占用", hookServeBudgetMissExitCode)
	}
	if out.Len() != 0 {
		t.Fatalf("超预算不得写任何响应字节，实际 %d 字节", out.Len())
	}
	// 超预算那次必须留下日志：debug 行如果交给 goroutine，主协程先退场就永远写不出来。
	if line := errOut.String(); !strings.Contains(line, "outcome=timeout") {
		t.Fatalf("超预算必须留下同步的性能采样行，实际 stderr=%q", line)
	}
}

func TestPercentileNearestRankBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		values   []time.Duration
		p50, p95 time.Duration
		empty    bool
	}{
		{"empty", nil, 0, 0, true},
		{"single", []time.Duration{7 * time.Millisecond}, 7 * time.Millisecond, 7 * time.Millisecond, false},
		{"odd", []time.Duration{5 * time.Millisecond, 1 * time.Millisecond, 9 * time.Millisecond}, 5 * time.Millisecond, 9 * time.Millisecond, false},
		{"even", []time.Duration{4 * time.Millisecond, 1 * time.Millisecond, 8 * time.Millisecond, 2 * time.Millisecond}, 2 * time.Millisecond, 8 * time.Millisecond, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := append([]time.Duration(nil), tc.values...)
			got := percentileNearestRank(input)
			if got.Empty != tc.empty || got.P50 != tc.p50 || got.P95 != tc.p95 {
				t.Fatalf("percentiles = %+v, want empty=%v p50=%v p95=%v", got, tc.empty, tc.p50, tc.p95)
			}
			for i := range input {
				if input[i] != tc.values[i] {
					t.Fatalf("input was modified: %v", input)
				}
			}
		})
	}
}

func TestHookPerformanceStatsIncludesTimeout(t *testing.T) {
	stats := hookPerformanceStats{}
	stats.Add(hookPerformanceSample{Total: 10 * time.Millisecond, Outcome: "success"})
	stats.Add(hookPerformanceSample{Total: 100 * time.Millisecond, Outcome: "timeout"})
	got := stats.TotalPercentiles()
	if got.P50 != 10*time.Millisecond || got.P95 != 100*time.Millisecond {
		t.Fatalf("timeout sample must remain in distribution: %+v", got)
	}
}
