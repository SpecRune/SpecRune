package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/ipc"
	"specrune/internal/session"
	"specrune/internal/task"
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
	if _, err := StartTask(root, task, key, "opencode", true); err != nil {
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

const (
	wfPi   = "pi_real-session-a"
	wfOC   = "opencode_real-session-b"
	wfTask = "02-03-test"
	wfOp   = "0123456789abcdef0123456789abcdef"
)

func wfFixture(t *testing.T, root string) string {
	t.Helper()
	writeFile(t, filepath.Join(disk.WorkflowDir(root), disk.FileWorkflowMD), "#### 2.2 Review\n### custom\n#### 4.7 Custom review\n")
	return writeTaskForDecompose(t, root, wfTask, "one", nil)
}

func wfBind(t *testing.T, root, key, ti string) {
	t.Helper()
	if err := session.SetActiveTask(root, ti, session.ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatal(err)
	}
}

func wfRead(t *testing.T, root string) *workflow.WorkflowWindow {
	t.Helper()
	w, err := workflow.ReadWorkflowEvents(root, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func wfRecord(t *testing.T, root, key string, in workflow.WorkflowInput) {
	t.Helper()
	if err := workflow.RecordWorkflowEvent(root, key, in); err != nil {
		t.Fatalf("record %+v: %v", in, err)
	}
}

func wfGuide(t *testing.T, root, key, step string) func() {
	t.Helper()
	record := workflow.PrepareWorkflowGuide(root, key, step)
	w, err := workflow.LoadWorkflow(root)
	if err != nil {
		t.Fatal(err)
	}
	return func() { record(w) }
}

func TestWorkflowReceiptReview(t *testing.T) {
	root := t.TempDir()
	ti := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfGuide(t, root, wfPi, "9.9")()
	wfGuide(t, root, wfPi, "2.2")()
	initial := wfRead(t, root)
	if initial.Seq != 2 || initial.Events[0].Kind != "bind" || initial.Events[1].Kind != "guide" || initial.Events[1].Step != "2.2" || initial.Events[1].Verdict != "" {
		t.Fatalf("binding and valid guide only: %+v", initial)
	}
	ledger := filepath.Join(ti, "review.md")
	const finding = "### F1 · major · result.txt:1\nEvidence: wrong result\n- R1 open: mismatch\n"
	const fix = "### F1\n- Fix1 fixed: corrected\n  Proof: result.txt:1 TestResult failed\n"
	body := ""
	for n, verdict := range []string{"red", "green"} {
		op := fmt.Sprintf("%032x", n+1)
		begin := workflow.WorkflowInput{Kind: "begin", Operation: op, Action: "review", Step: "4.7"}
		if n == 1 {
			body += fix
			writeFile(t, ledger, body)
		}
		wfRecord(t, root, wfPi, begin)
		if n == 0 {
			body += finding
		} else {
			body += "- R2 verified: retested\n"
		}
		body += fmt.Sprintf("### Round %d\nReviewer: specrune-check\nOperation: %s\nCandidate: %s\nVerdict: %s\n", n+1, op, verdict, verdict)
		writeFile(t, ledger, body)
		end := workflow.WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"}
		wfRecord(t, root, wfPi, end)
		wfRecord(t, root, wfPi, end)
		w := wfRead(t, root)
		last := w.Events[len(w.Events)-1]
		if last.Kind != "review" || last.Source != "ledger" || last.Verdict != verdict || last.Round != n+1 || last.Step != "4.7" || last.Attempt != n+1 || last.Operation != op || last.Generation != initial.Events[0].Generation || last.Run != initial.Events[0].Run || w.Seq != uint64(2+3*(n+1)) {
			t.Fatalf("missing review evidence or replay: %+v", w)
		}
	}
	delta, err := workflow.ReadWorkflowEvents(root, initial.Epoch, initial.Seq)
	all := wfRead(t, root)
	if err != nil || delta.Reset || !slices.Equal(append(initial.Events, delta.Events...), all.Events) {
		t.Fatalf("snapshot != replay: %+v %v", delta, err)
	}
	raw := readFile(t, filepath.Join(disk.WorkflowDir(root), disk.DirRuntime, "workflow-v1.json"))
	for _, secret := range []string{root, wfPi, "specrune-check", "Candidate:", "### custom"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("raw data %q on disk", secret)
		}
	}
}

func TestWorkflowReceiptRejections(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	for _, key := range []string{"", "pi", "pi_process_789", "bogus_a", "opencode_../b", "pi_BAD value", "pi_" + strings.Repeat("a", 180)} {
		if err := workflow.RecordWorkflowEvent(root, key, workflow.WorkflowInput{Kind: "active"}); err == nil {
			t.Fatalf("accepted identity %q", key)
		}
	}
	wfBind(t, root, wfPi, wfTask)
	for _, in := range []workflow.WorkflowInput{
		{Kind: "bind"}, {Kind: "guide", Step: "2.2"}, {Kind: "review"}, {Kind: "archive"}, {Kind: "finish"},
		{Kind: "begin", Operation: "echo $SECRET"}, {Kind: "begin", Operation: wfOp, Step: "9.9"},
		{Kind: "end", Operation: wfOp, Outcome: "succeeded"},
		{Kind: "active", Action: "read secret"},
	} {
		if err := workflow.RecordWorkflowEvent(root, wfPi, in); err == nil {
			t.Fatalf("accepted forged/reordered event %+v", in)
		}
	}
	if w := wfRead(t, root); w.Seq != 1 {
		t.Fatalf("rejections still recorded: %+v", w)
	}
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
	end := workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
	if err := workflow.RecordWorkflowEvent(root, wfOC, end); err == nil {
		t.Fatal("cross-session completion")
	}
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "stop"})
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "active"})
	if err := workflow.RecordWorkflowEvent(root, wfPi, end); err == nil {
		t.Fatal("revived prior run")
	}
	w := wfRead(t, root)
	if w.Events[0].Run == w.Events[len(w.Events)-1].Run {
		t.Fatal("run not reset")
	}
}

func TestWorkflowReceiptWorktreeGeneration(t *testing.T) {
	main, other := fixtureWorktree(t)
	for _, root := range []string{main, other} {
		wfFixture(t, root)
		wfBind(t, root, wfOC, wfTask)
	}
	a, b := wfRead(t, main), wfRead(t, other)
	if a.Worktree == b.Worktree || a.Repo != b.Repo || a.Epoch == b.Epoch || len(a.Events) != 1 {
		t.Fatalf("shared worktree: %+v %+v", a, b)
	}
	wfRecord(t, main, wfOC, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
	if _, err := FinishTask(main, wfOC, false); err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveTask(main, task.ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	wfFixture(t, main)
	wfBind(t, main, wfOC, wfTask)
	if err := workflow.RecordWorkflowEvent(main, wfOC, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Fatal("old operation completed in reused task")
	}
	w := wfRead(t, main)
	if len(w.Events) != 5 || w.Events[2].Kind != "finish" || w.Events[3].Kind != "archive" || w.Events[3].Generation != a.Events[0].Generation || w.Events[4].Generation == a.Events[0].Generation {
		t.Fatalf("generation reuse: %+v", w)
	}
}

func TestWorkflowReceiptStorage(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	path := filepath.Join(disk.WorkflowDir(root), disk.DirRuntime, "workflow-v1.json")
	if w := wfRead(t, root); len(w.Events) > 0 || !w.Reset || w.First != 1 {
		t.Fatalf("bad empty read: %+v", w)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("read created runtime")
	}
	for _, bad := range []string{"{", `{"schema":2}`, `{"schema":1,"events":[]}`, strings.Repeat("X", 1<<20)} {
		writeFile(t, path, bad)
		if _, err := workflow.ReadWorkflowEvents(root, "", 0); err == nil {
			t.Fatal("damaged window silently accepted")
		}
		wfBind(t, root, wfPi, wfTask)
		if readFile(t, path) != bad {
			t.Fatal("damaged window destroyed")
		}
	}
}

func TestWorkflowReceiptConcurrent(t *testing.T) {
	// 验证并发序列，避免真实磁盘耗时吃掉允许丢弃回执的锁等待预算。
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		wfFixture(t, root)
		var wg sync.WaitGroup
		for n := range 6 {
			wg.Go(func() {
				key := fmt.Sprintf("pi_session%d", n)
				for i := range 3 {
					op := fmt.Sprintf("%032x", i+1)
					for _, event := range []workflow.WorkflowInput{{Kind: "begin", Operation: op}, {Kind: "end", Operation: op, Outcome: "failed"}} {
						if err := workflow.RecordWorkflowEvent(root, key, event); err != nil {
							t.Errorf("%s: %v", key, err)
						}
					}
				}
			})
		}
		wg.Wait()
		w := wfRead(t, root)
		if len(w.Events) != 36 {
			t.Fatalf("lost events: %d", len(w.Events))
		}
		for n, e := range w.Events {
			if e.Seq != uint64(n+1) || (e.Kind == "end" && e.Outcome != "failed") {
				t.Fatalf("wrong receipt: %+v", e)
			}
		}
	})
}

func TestWorkflowReceiptInvalidReview(t *testing.T) {
	const green = "### Round 1\nReviewer: specrune-check\nOperation: " + wfOp + "\nCandidate: green\nVerdict: green\n"
	prior := strings.Replace(green, wfOp, strings.Repeat("b", 32), 1)
	red := strings.ReplaceAll(prior, "green", "red")
	next := strings.Replace(green, "Round 1", "Round 2", 1)
	for _, tc := range []struct{ name, before, after, outcome string }{
		{"stale", green, green, "succeeded"},
		{"old prefix", "# Old\n", "# Old\n" + green, "succeeded"},
		{"html", "", "<pre>\n" + green + "</pre>\n", "succeeded"},
		{"html verdict", "", strings.Replace(green, "Verdict: green", "<div>\nVerdict: green\n</div>", 1), "succeeded"},
		{"multiple rounds", "", red + next, "succeeded"},
		{"preexisting round", red + "### Round 2\n", red + next, "succeeded"},
		{"after green", prior, prior + next, "succeeded"},
		{"wrong operation", "", prior, "succeeded"},
		{"late operation", "", strings.Replace(green, "Operation: "+wfOp+"\nCandidate: green", "Candidate: green\nOperation: "+wfOp, 1), "succeeded"},
		{"missing operation", "", strings.Replace(green, "Operation: "+wfOp+"\n", "", 1), "succeeded"},
		{"duplicate operation", "", green + "Operation: " + wfOp + "\n", "succeeded"},
		{"reused operation", strings.ReplaceAll(green, "green", "red"), strings.ReplaceAll(green, "green", "red") + next, "succeeded"},
		{"rewritten", "old content", green, "succeeded"},
		{"example", "", "~~~md\n" + green + "~~~\n", "succeeded"},
		{"example nested", "", "~~~~\n~~~\n" + green + "~~~\n~~~~\n", "succeeded"},
		{"comment", "", "<!--\n" + green + "-->\n", "succeeded"},
		{"no reviewer", "", strings.Replace(green, "Reviewer: specrune-check\n", "", 1), "succeeded"},
		{"candidate only", "", strings.Replace(green, "Verdict: green\n", "", 1), "succeeded"},
		{"wrong verdict", "", strings.Replace(green, "Candidate: green", "Candidate: red", 1), "succeeded"},
		{"ambiguous", "", green + green, "succeeded"},
		{"canceled", "", green, "canceled"},
		{"revoked", "", green, "revoked"},
		{"failed", "", green, "failed"},
		{"unknown", "", green, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			ledger := filepath.Join(wfFixture(t, root), "review.md")
			wfBind(t, root, wfPi, wfTask)
			writeFile(t, ledger, tc.before)
			wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"})
			writeFile(t, ledger, tc.after)
			wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: tc.outcome})
			w := wfRead(t, root)
			if w.Seq != 3 || w.Events[2].Kind != "end" || w.Events[2].Outcome != tc.outcome || w.Events[2].Verdict != "" {
				t.Fatalf("invented review: %+v", w.Events)
			}
		})
	}
}

func TestWorkflowReceiptStopCancelSwitch(t *testing.T) {
	root := t.TempDir()
	ti := wfFixture(t, root)
	writeFile(t, disk.SessionPath(root, wfPi), `{"current_task":null}`)
	begin := workflow.WorkflowInput{Kind: "begin", Operation: wfOp}
	wfRecord(t, root, wfPi, begin)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	wfBind(t, root, wfOC, wfTask)
	w := wfRead(t, root)
	if w.Events[2].TaskRef != "" || w.Events[2].Run != w.Events[0].Run || w.Events[1].Generation != w.Events[3].Generation {
		t.Fatalf("scope mixed: %+v", w)
	}
	review := workflow.WorkflowInput{Kind: "begin", Operation: fmt.Sprintf("%032x", 2), Action: "review", Step: "2.2"}
	wfRecord(t, root, wfPi, review)
	if err := workflow.RecordWorkflowEvent(root, wfOC, review); err == nil {
		t.Fatal("two concurrent reviews sharing a ledger")
	}
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "stop"})
	if err := workflow.RecordWorkflowEvent(root, wfOC, review); err == nil {
		t.Fatal("reused a prior review operation across sessions")
	}
	review.Operation = fmt.Sprintf("%032x", 4)
	wfRecord(t, root, wfOC, review)
	if _, err := SetTaskStatus(root, ti, task.StatusCanceled, ""); err != nil {
		t.Fatal(err)
	}
	w = wfRead(t, root)
	if e := w.Events[len(w.Events)-1]; e.Kind != "cancel" || e.Generation != w.Events[1].Generation {
		t.Fatalf("missing cancel: %+v", e)
	}
	if _, err := StartTask(root, wfTask, wfOC, "opencode", true); err != nil {
		t.Fatal(err)
	}
	if err := workflow.RecordWorkflowEvent(root, wfOC, workflow.WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"}); err == nil {
		t.Fatal("revived old canceled attempt")
	}
	review.Operation = fmt.Sprintf("%032x", 3)
	wfRecord(t, root, wfOC, review)
	other := "02-03-other"
	writeTaskForDecompose(t, root, other, "one", nil)
	wfBind(t, root, wfOC, other)
	wfBind(t, root, wfOC, wfTask)
	if err := workflow.RecordWorkflowEvent(root, wfOC, workflow.WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"}); err == nil {
		t.Fatal("revived result after task switch")
	}
}

func TestWorkflowReceiptSymlink(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	out := t.TempDir()
	mustSymlink(t, out, filepath.Join(disk.WorkflowDir(root), disk.DirRuntime))
	if err := workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "active"}); err == nil {
		t.Fatal("wrote to symlink")
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) > 0 {
		t.Fatalf("touched target %v %v", entries, err)
	}
}

func TestWorkflowReceiptBounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		wfFixture(t, root)
		wfBind(t, root, wfPi, wfTask)
		wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "active"})
		wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
		w := wfRead(t, root)
		if a, b := w.Events[1], w.Events[2]; a.ExpiresAt.Sub(a.At) != 90*time.Second || b.ExpiresAt.Sub(b.At) != 30*time.Minute {
			t.Fatalf("wrong deadlines: %v", w.Events)
		}
		time.Sleep(30 * time.Minute)
		if err := workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil || wfRead(t, root).Seq != w.Seq {
			t.Fatal("expired operation acquired a result")
		}
		before := readFile(t, workflow.StorePath(root))
		lock, err := disk.TryAcquireKernelLock(workflow.StorePath(root) + ".lock")
		if err != nil {
			t.Fatal(err)
		}
		result, err := FinishTask(root, wfPi, false)
		lock.Release()
		if err != nil || !result.Completed || readFile(t, workflow.StorePath(root)) != before {
			t.Fatalf("receipt lock changed task finish: %v, %v", result, err)
		}
		time.Sleep(24 * time.Hour)
		if got := wfRead(t, root); got.First != 4 || len(got.Events) != 0 || readFile(t, workflow.StorePath(root)) != before {
			t.Fatalf("expired events persisted on read: %+v", got)
		}
	})
}

func TestWorkflowReceiptRetention(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "active"})
	initial := wfRead(t, root)
	// 一次写入制造缺口，避免数百次真实磁盘同步。
	err := workflow.UpdateWorkflow(root, func(_ string, s *workflow.Store, now time.Time) error {
		for range 257 {
			s.Add(initial.Events[0])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, cursor := range []struct {
		epoch string
		after uint64
	}{{initial.Epoch, 1}, {initial.Epoch, 999}, {"old", 258}} {
		w, err := workflow.ReadWorkflowEvents(root, cursor.epoch, cursor.after)
		if err != nil || !w.Reset || w.First != 3 || len(w.Events) != 256 || w.Seq != 258 {
			t.Fatalf("bad cursor reset: %v, %+v", err, w)
		}
	}
}

func TestWorkflowReceiptConflictingBinding(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	pointer := disk.SessionPath(root, wfPi)
	old := readFile(t, pointer)
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
	end := workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
	for _, field := range []string{"platform", "context_key_hash", "workflow_task_hash", "workflow_binding_id", "current_task"} {
		data, err := disk.ReadJSONMap(pointer)
		if err != nil {
			t.Fatal(err)
		}
		if data[field] == nil {
			t.Fatalf("missing %s in session", field)
		}
		data[field] = disk.HashValue("other")
		if !session.WriteSessionRaw(pointer, data) {
			t.Fatal("fixture pointer write failed")
		}
		if workflow.RecordWorkflowEvent(root, wfPi, end) == nil {
			t.Errorf("accepted conflicting %s", field)
		}
		writeFile(t, pointer, old)
	}
	wfRecord(t, root, wfPi, end)
	wfRecord(t, root, wfPi, end)
	if w := wfRead(t, root); w.Seq != 3 || w.Events[2].BeginSeq != 2 {
		t.Fatalf("broken deduplication: %+v", w)
	}
}

func markPendingWorkflowSession(t *testing.T, root string) (string, string, string, string) {
	t.Helper()
	pointer := disk.SessionPath(root, wfPi)
	raw := readFile(t, pointer)
	info, err := os.Lstat(pointer)
	if err != nil {
		t.Fatal(err)
	}
	version := disk.HashValue(workflow.FileID(pointer, info) + "/" + info.ModTime().UTC().Format(time.RFC3339Nano) + "/" + raw)
	pending := disk.SessionsDir(root) + ".pending.json"
	body := `{"schema":1,"versions":{"` + version + `":true}}`
	writeFile(t, pending, body)
	return pointer, raw, pending, body
}

func TestWorkflowReceiptPendingSession(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfBind(t, root, wfOC, wfTask)
	pointer, raw, pending, body := markPendingWorkflowSession(t, root)
	active := workflow.WorkflowInput{Kind: "active"}
	if session.ResolveActiveTask(root, wfPi).TaskRef != "" || workflow.RecordWorkflowEvent(root, wfPi, active) == nil {
		t.Error("pending pointer treated as confirmed")
	}
	if session.ResolveActiveTask(root, wfOC).TaskRef == "" || workflow.RecordWorkflowEvent(root, wfOC, active) != nil {
		t.Error("unrelated session lost")
	}
	if readFile(t, pointer) != raw || readFile(t, pending) != body {
		t.Fatal("read mutated pending sessions")
	}
	if err := disk.WriteFileAtomic(pointer, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if session.ResolveActiveTask(root, wfPi).TaskRef == "" {
		t.Error("old pending version masked a new pointer")
	}
	wfRecord(t, root, wfPi, active)
}

func TestWorkflowReceiptPairedStop(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	for _, kind := range []string{"stop", "stop", "active", "stop", "stop"} {
		wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: kind})
	}
	w := wfRead(t, root)
	if w.Seq != 2 || w.Events[0].Kind != "active" || w.Events[1].Kind != "stop" || w.Events[0].Run != w.Events[1].Run {
		t.Fatalf("unpaired stop created events: seq=%d", w.Seq)
	}
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "stop"})
	w = wfRead(t, root)
	if w.Seq != 4 || w.Events[3].Run != w.Events[2].Run || workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}) == nil {
		t.Fatal("in-flight tool survived stop")
	}
}

func TestWorkflowReceiptPendingCleanup(t *testing.T) {
	for _, kind := range []string{"cancel", "archive", "rename"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			ti := wfFixture(t, root)
			wfBind(t, root, wfPi, wfTask)
			_, _, pending, _ := markPendingWorkflowSession(t, root)
			want := ""
			switch kind {
			case "cancel":
				if got, err := SetTaskStatus(root, ti, task.StatusCanceled, ""); err != nil || got.ClearedPointers != 1 {
					t.Errorf("did not clear pending pointer: %+v, %v", got, err)
				}
			case "archive":
				if _, err := ArchiveTask(root, task.ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
					t.Fatal(err)
				}
				wfFixture(t, root)
			case "rename":
				moved, err := RenameTask(root, task.RenameParams{Ref: wfTask, NewSlug: "moved"})
				if err != nil {
					t.Fatal(err)
				}
				want = moved.NewRel
			}
			if err := os.Remove(pending); err != nil {
				t.Fatal(err)
			}
			if got := session.ResolveActiveTask(root, wfPi); got.TaskRef != want || got.Stale {
				t.Errorf("binding after %s = %+v, want %q", kind, got, want)
			}
		})
	}
}

func TestWorkflowReceiptBrokenPending(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	writeFile(t, disk.SessionsDir(root)+".pending.json", "{")
	wfBind(t, root, wfPi, wfTask)
	if got, err := FinishTask(root, wfPi, false); err != nil || !got.Completed {
		t.Errorf("manual finish lost binding: %+v, %v", got, err)
	}
	if workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "active"}) == nil || wfRead(t, root).Seq != 0 {
		t.Fatal("unconfirmed observation accepted")
	}
}

func TestWorkflowReceiptStopAfterUnbind(t *testing.T) {
	for _, closeKind := range []string{"cancel", "archive"} {
		t.Run(closeKind, func(t *testing.T) {
			root := t.TempDir()
			dir := wfFixture(t, root)
			wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
			wfBind(t, root, wfPi, wfTask)
			if closeKind == "cancel" {
				if _, err := SetTaskStatus(root, dir, task.StatusCanceled, ""); err != nil {
					t.Fatal(err)
				}
			} else if _, err := ArchiveTask(root, task.ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
				t.Fatal(err)
			}
			before := wfRead(t, root)
			wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "stop"})
			wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "stop"})
			if workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}) == nil {
				t.Error("unbound tool survived session stop")
			}
			w := wfRead(t, root)
			last := w.Events[len(w.Events)-1]
			if w.Seq != before.Seq+1 || last.Kind != "stop" || last.Run != before.Events[0].Run || last.TaskRef != "" {
				t.Fatalf("stop did not target original run: %+v", last)
			}
		})
	}
}

func TestWorkflowReceiptLegacyDSHActivity(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	legacy := disk.SessionPath(root, "dsh_session-case")
	const body = `{"current_task":".specrune/tasks/` + wfTask + `"}`
	writeFile(t, legacy, body)
	if workflow.RecordWorkflowEvent(root, "dsh_case", workflow.WorkflowInput{Kind: "active"}) == nil || wfRead(t, root).Seq != 0 {
		t.Error("legacy fallback published untraceable activity")
	}
	if session.ResolveActiveTask(root, "dsh_case").TaskRef == "" || readFile(t, legacy) != body {
		t.Fatal("legacy CLI binding changed")
	}
}

func TestWorkflowReceiptForcedRestart(t *testing.T) {
	for _, mode := range []string{"normal", "busy", "disabled", "read-only"} {
		for _, noStart := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/no-start=%t", mode, noStart), func(t *testing.T) {
				root := t.TempDir()
				wfFixture(t, root)
				p := task.CreateParams{Title: "test", Description: "description", Slug: "replace", Assignee: "alice", ContextKey: wfPi, Platform: "pi", Meta: map[string]string{"instance_id": "custom"}}
				ti, err := CreateTask(root, p)
				if err != nil {
					t.Fatal(err)
				}
				original, err := workflow.ObserveWorkflowSession(root, wfPi)
				if err != nil || original.ID == "" || original.Instance != original.ID {
					t.Fatalf("unexpected initial binding: %+v, %v", original, err)
				}
				review := strings.Repeat("f", 32)
				wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
				wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: review, Action: "review", Step: "2.2"})
				wfBind(t, root, wfPi, ti.DirName)
				wfBind(t, root, wfOC, wfTask)
				wfRecord(t, root, wfOC, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
				before := wfRead(t, root)
				if before.Events[3].Run != before.Events[0].Run {
					t.Fatal("repeat bind split a current run")
				}
				delayed := wfGuide(t, root, wfPi, "2.2")
				restore := wfSuspendReporting(t, root, mode)
				p.NoStart, p.Force = noStart, true
				got, err := CreateTask(root, p)
				restore()
				if err != nil || got.Activated == noStart || session.ResolveActiveTask(root, wfPi).TaskRef != ti.TaskRef {
					t.Fatalf("force changed CLI binding: %+v, %v", got, err)
				}
				end := workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
				if workflow.RecordWorkflowEvent(root, wfPi, end) == nil {
					t.Error("accepted tool from replaced task")
				}
				if mode != "normal" {
					if _, err := StartTask(root, ti.DirName, wfPi, "pi", true); err != nil {
						t.Fatal(err)
					}
				}
				writeFile(t, filepath.Join(ti.TaskDir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+review+"\nCandidate: green\nVerdict: green\n")
				delayed()
				for _, op := range []string{wfOp, review} {
					if workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"}) == nil {
						t.Errorf("accepted prior operation %s", op)
					}
				}
				wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "active"})
				after := wfRead(t, root)
				last := after.Events[len(after.Events)-1]
				if last.Generation == before.Events[0].Generation || last.Run == before.Events[0].Run || last.TaskRef != ti.TaskRef {
					t.Errorf("reused overwritten task identity: %+v", last)
				}
				for _, e := range after.Events[before.Seq:] {
					if e.Kind != "bind" && e.Kind != "active" {
						t.Errorf("invented event: %+v", e)
					}
				}
				replaced, err := workflow.ObserveWorkflowSession(root, wfPi)
				if err != nil || replaced.ID != original.ID || replaced.Instance == original.Instance {
					t.Errorf("replacement identity: %+v, %v", replaced, err)
				}
				data, err := disk.ReadJSONMap(filepath.Join(ti.TaskDir, disk.FileTaskJSON))
				meta, _ := data["meta"].(map[string]any)
				if err != nil || !workflow.ReceiptID.MatchString(disk.StringValue(data["instance_id"])) || meta["instance_id"] != "custom" {
					t.Fatalf("invalid instance or custom metadata: %v, %v", data, err)
				}
				fresh := strings.Repeat("e", 32)
				wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: fresh})
				wfBind(t, root, wfPi, ti.DirName)
				wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: fresh, Outcome: "succeeded"})
				if _, err := ArchiveTask(root, task.ArchiveParams{Ref: ti.DirName, SkipBranchValidation: true, NoCommit: true}); err != nil {
					t.Fatal(err)
				}
				w := wfRead(t, root)
				if e := w.Events[len(w.Events)-1]; e.Kind != "archive" || e.Generation != last.Generation {
					t.Fatalf("wrong archive generation: %+v", e)
				}
				if _, err := StartTask(root, wfTask, wfOC, "opencode", true); err != nil {
					t.Fatal(err)
				}
				wfRecord(t, root, wfOC, end)
			})
		}
	}
}

func wfSuspendReporting(t *testing.T, root, mode string) func() {
	t.Helper()
	switch mode {
	case "busy":
		lock, err := disk.TryAcquireKernelLock(workflow.StorePath(root) + ".lock")
		if err != nil {
			t.Fatal(err)
		}
		return lock.Release
	case "disabled":
		marker := filepath.Join(root, disk.FileProjectDisabled)
		writeFile(t, marker, "")
		return func() {
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
		}
	case "read-only":
		if install.IsWindows() {
			t.Skip("Windows 的 chmod 无法阻止目录写入")
		}
		dir := filepath.Dir(workflow.StorePath(root))
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := os.Chmod(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	return func() {}
}

func TestWorkflowReceiptPlanningEdit(t *testing.T) {
	root := t.TempDir()
	dir := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "begin", Operation: wfOp})
	if _, err := SetTaskStatus(root, dir, task.StatusPlanning, "metadata"); err != nil {
		t.Fatal(err)
	}
	wfRecord(t, root, wfPi, workflow.WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
}

func TestWorkflowReceiptBrokenInstance(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(wfFixture(t, root), disk.FileTaskJSON)
	wfBind(t, root, wfPi, wfTask)
	data, err := disk.ReadJSONMap(path)
	if err != nil {
		t.Fatal(err)
	}
	data["instance_id"] = "bad"
	if err := disk.WriteTaskJSON(path, data); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, path)
	wfBind(t, root, wfPi, wfTask)
	if workflow.RecordWorkflowEvent(root, wfPi, workflow.WorkflowInput{Kind: "active"}) == nil || wfRead(t, root).Seq != 1 || readFile(t, path) != before {
		t.Fatal("accepted or repaired an untrusted instance")
	}
	if got, err := FinishTask(root, wfPi, false); err != nil || !got.Completed {
		t.Errorf("manual finish lost binding: %+v, %v", got, err)
	}
}

func TestWorkflowReceiptReplacedReview(t *testing.T) {
	for _, noStart := range []bool{false, true} {
		t.Run(fmt.Sprintf("no-start=%t", noStart), func(t *testing.T) {
			root := t.TempDir()
			wfFixture(t, root)
			p := task.CreateParams{Title: "test", Description: "description", Slug: "replace", Assignee: "alice", ContextKey: wfPi, Platform: "pi"}
			ti, err := CreateTask(root, p)
			if err != nil {
				t.Fatal(err)
			}
			begin := workflow.WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"}
			wfRecord(t, root, wfPi, begin)
			p.Force, p.NoStart, p.ContextKey, p.Platform = true, noStart, wfOC, "opencode"
			if _, err := CreateTask(root, p); err != nil {
				t.Fatal(err)
			}
			if noStart {
				wfBind(t, root, wfOC, ti.DirName)
			}
			if workflow.RecordWorkflowEvent(root, wfOC, begin) == nil {
				t.Fatal("reused another session's review number after replacement")
			}
			fresh := strings.Repeat("e", 32)
			begin.Operation = fresh
			wfRecord(t, root, wfOC, begin)
			writeFile(t, filepath.Join(ti.TaskDir, "review.md"), "### Round 1\nReviewer: specrune-check\nOperation: "+fresh+"\nCandidate: green\nVerdict: green\n")
			wfRecord(t, root, wfOC, workflow.WorkflowInput{Kind: "end", Operation: fresh, Outcome: "succeeded"})
			w := wfRead(t, root)
			if e := w.Events[len(w.Events)-1]; e.Operation != fresh || e.Verdict != "green" {
				t.Fatalf("missing fresh verdict: %+v", e)
			}
		})
	}
}

func TestWorkflowReceiptReviewLinks(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	writeTaskForDecompose(t, root, "02-04-other", "two", nil)
	begin := workflow.WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"}
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, begin)
	wfBind(t, root, wfOC, "02-04-other")
	wfRecord(t, root, wfOC, begin)
	// 两项独立任务可使用相同评审号，仅把路径或代次改成相同时窗口应拒收。
	w := wfRead(t, root)
	path := workflow.StorePath(root)
	raw := readFile(t, path)
	for _, pair := range [][2]string{{w.Events[3].TaskRef, w.Events[1].TaskRef}, {w.Events[3].Generation, w.Events[1].Generation}} {
		writeFile(t, path, strings.ReplaceAll(raw, pair[0], pair[1]))
		if _, err := workflow.ReadWorkflowEvents(root, "", 0); err == nil {
			t.Errorf("accepted a repeated review number for %q", pair[1])
		}
	}
}
