package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	wfPi   = "pi_real-session-a"
	wfOC   = "opencode_real-session-b"
	wfTask = "02-03-test"
	wfOp   = "0123456789abcdef0123456789abcdef"
)

func wfFixture(t *testing.T, root string) string {
	t.Helper()
	writeFile(t, filepath.Join(WorkflowDir(root), FileWorkflowMD), "#### 2.2 Review\n### custom\n#### 4.7 Custom review\n")
	return writeTaskForDecompose(t, root, wfTask, "one", nil)
}

func wfBind(t *testing.T, root, key, task string) {
	t.Helper()
	if err := SetActiveTask(root, task, ResolveOptions{ContextKeyOverride: key}); err != nil {
		t.Fatal(err)
	}
}

func wfRead(t *testing.T, root string) *WorkflowWindow {
	t.Helper()
	w, err := ReadWorkflowEvents(root, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func wfRecord(t *testing.T, root, key string, in WorkflowInput) {
	t.Helper()
	if err := RecordWorkflowEvent(root, key, in); err != nil {
		t.Fatalf("record %+v: %v", in, err)
	}
}

func TestWorkflowReceiptReview(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	RecordWorkflowGuide(root, wfPi, "9.9")
	RecordWorkflowGuide(root, wfPi, "2.2")
	initial := wfRead(t, root)
	if initial.Seq != 2 || initial.Events[0].Kind != "bind" || initial.Events[1].Kind != "guide" || initial.Events[1].Step != "2.2" || initial.Events[1].Verdict != "" {
		t.Fatalf("binding and valid guide only: %+v", initial)
	}
	ledger := filepath.Join(task, "review.md")
	var body string
	for n, verdict := range []string{"red", "green"} {
		op := fmt.Sprintf("%032x", n+1)
		begin := WorkflowInput{Kind: "begin", Operation: op, Action: "review", Step: "4.7"}
		wfRecord(t, root, wfPi, begin)
		body += fmt.Sprintf("### Round %d — 2026-01-10\nReviewer: specrune-check\nCandidate: %s\nOperation: %s\nVerdict: %s\n", n+1, verdict, op, verdict)
		writeFile(t, ledger, body)
		end := WorkflowInput{Kind: "end", Operation: op, Outcome: "succeeded"}
		wfRecord(t, root, wfPi, end)
		wfRecord(t, root, wfPi, end)
		w := wfRead(t, root)
		last := w.Events[len(w.Events)-1]
		if last.Kind != "review" || last.Source != "ledger" || last.Verdict != verdict || last.Round != n+1 || last.Step != "4.7" || last.Attempt != n+1 || last.Operation != op || last.Generation != initial.Events[0].Generation || last.Run != initial.Events[0].Run || w.Seq != uint64(2+3*(n+1)) {
			t.Fatalf("missing review evidence or replay: %+v", w)
		}
	}
	delta, err := ReadWorkflowEvents(root, initial.Epoch, initial.Seq)
	all := wfRead(t, root)
	if err != nil || delta.Reset || !slices.Equal(append(initial.Events, delta.Events...), all.Events) {
		t.Fatalf("snapshot != replay: %+v %v", delta, err)
	}
	raw := readFile(t, filepath.Join(WorkflowDir(root), DirRuntime, "workflow-v1.json"))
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
		if err := RecordWorkflowEvent(root, key, WorkflowInput{Kind: "active"}); err == nil {
			t.Fatalf("accepted identity %q", key)
		}
	}
	wfBind(t, root, wfPi, wfTask)
	for _, in := range []WorkflowInput{
		{Kind: "bind"}, {Kind: "guide", Step: "2.2"}, {Kind: "review"}, {Kind: "archive"}, {Kind: "finish"},
		{Kind: "begin", Operation: "echo $SECRET"}, {Kind: "begin", Operation: wfOp, Step: "9.9"},
		{Kind: "end", Operation: wfOp, Outcome: "succeeded"},
		{Kind: "active", Action: "read secret"},
	} {
		if err := RecordWorkflowEvent(root, wfPi, in); err == nil {
			t.Fatalf("accepted forged/reordered event %+v", in)
		}
	}
	if w := wfRead(t, root); w.Seq != 1 {
		t.Fatalf("rejections still recorded: %+v", w)
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	end := WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}
	if err := RecordWorkflowEvent(root, wfOC, end); err == nil {
		t.Fatal("cross-session completion")
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	if err := RecordWorkflowEvent(root, wfPi, end); err == nil {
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
	wfRecord(t, main, wfOC, WorkflowInput{Kind: "begin", Operation: wfOp})
	if _, err := FinishTask(main, wfOC, false); err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveTask(main, ArchiveParams{Ref: wfTask, SkipBranchValidation: true, NoCommit: true}); err != nil {
		t.Fatal(err)
	}
	wfFixture(t, main)
	wfBind(t, main, wfOC, wfTask)
	if err := RecordWorkflowEvent(main, wfOC, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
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
	path := filepath.Join(WorkflowDir(root), DirRuntime, "workflow-v1.json")
	if w := wfRead(t, root); len(w.Events) > 0 || !w.Reset || w.First != 1 {
		t.Fatalf("bad empty read: %+v", w)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("read created runtime")
	}
	for _, bad := range []string{"{", `{"schema":2}`, `{"schema":1,"events":[]}`, strings.Repeat("X", 1<<20)} {
		writeFile(t, path, bad)
		if _, err := ReadWorkflowEvents(root, "", 0); err == nil {
			t.Fatal("damaged window silently accepted")
		}
		wfBind(t, root, wfPi, wfTask)
		if readFile(t, path) != bad {
			t.Fatal("damaged window destroyed")
		}
	}
}

func TestWorkflowReceiptConcurrent(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	var wg sync.WaitGroup
	for n := range 6 {
		wg.Go(func() {
			key := fmt.Sprintf("pi_session%d", n)
			for i := range 3 {
				op := fmt.Sprintf("%032x", i+1)
				for _, event := range []WorkflowInput{{Kind: "begin", Operation: op}, {Kind: "end", Operation: op, Outcome: "failed"}} {
					if err := RecordWorkflowEvent(root, key, event); err != nil {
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
}

func TestWorkflowReceiptRetention(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfRecord(t, root, wfOC, WorkflowInput{Kind: "active"})
	initial := wfRead(t, root)
	for range 257 {
		wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	}
	w, err := ReadWorkflowEvents(root, initial.Epoch, initial.Seq)
	if err != nil || !w.Reset || w.First != 3 || len(w.Events) != 256 || w.Seq != 258 {
		t.Fatalf("gap not detected: %v, %+v", err, w)
	}
	w.Reset = false
	for i := range w.Events {
		w.Events[i].At = time.Now().UTC().Add(-25 * time.Hour)
		w.Events[i].ExpiresAt = w.Events[i].At.Add(90 * time.Second)
	}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(WorkflowDir(root), DirRuntime, "workflow-v1.json"), string(raw))
	if w := wfRead(t, root); len(w.Events) != 0 || w.First != 259 {
		t.Fatalf("stale events: %+v", w)
	}
}

func TestWorkflowReceiptInvalidReview(t *testing.T) {
	const green = "### Round 1\nOperation: " + wfOp + "\nReviewer: specrune-check\nCandidate: green\nVerdict: green\n"
	for _, tc := range []struct{ name, before, after, outcome string }{
		{"stale", green, green, "succeeded"},
		{"missing operation", "", strings.Replace(green, "Operation: "+wfOp+"\n", "", 1), "succeeded"},
		{"duplicate operation", "", green + "Operation: " + wfOp + "\n", "succeeded"},
		{"reused operation", green, green + strings.Replace(green, "Round 1", "Round 2", 1), "succeeded"},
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
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp, Action: "review", Step: "2.2"})
			writeFile(t, ledger, tc.after)
			wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: tc.outcome})
			w := wfRead(t, root)
			if w.Seq != 3 || w.Events[2].Kind != "end" || w.Events[2].Outcome != tc.outcome || w.Events[2].Verdict != "" {
				t.Fatalf("invented review: %+v", w.Events)
			}
		})
	}
}

func TestWorkflowReceiptStopCancelSwitch(t *testing.T) {
	root := t.TempDir()
	task := wfFixture(t, root)
	writeFile(t, SessionPath(root, wfPi), `{"current_task":null}`)
	begin := WorkflowInput{Kind: "begin", Operation: wfOp}
	wfRecord(t, root, wfPi, begin)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"})
	wfBind(t, root, wfOC, wfTask)
	w := wfRead(t, root)
	if w.Events[2].TaskRef != "" || w.Events[2].Run != w.Events[0].Run || w.Events[1].Generation != w.Events[3].Generation {
		t.Fatalf("scope mixed: %+v", w)
	}
	review := WorkflowInput{Kind: "begin", Operation: fmt.Sprintf("%032x", 2), Action: "review", Step: "2.2"}
	wfRecord(t, root, wfPi, review)
	if err := RecordWorkflowEvent(root, wfOC, review); err == nil {
		t.Fatal("two concurrent reviews sharing a ledger")
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "stop"})
	if err := RecordWorkflowEvent(root, wfOC, review); err == nil {
		t.Fatal("reused a prior review operation across sessions")
	}
	review.Operation = fmt.Sprintf("%032x", 4)
	wfRecord(t, root, wfOC, review)
	if _, err := SetTaskStatus(root, task, StatusCanceled, ""); err != nil {
		t.Fatal(err)
	}
	w = wfRead(t, root)
	if e := w.Events[len(w.Events)-1]; e.Kind != "cancel" || e.Generation != w.Events[1].Generation {
		t.Fatalf("missing cancel: %+v", e)
	}
	if _, err := StartTask(root, wfTask, wfOC, "opencode", true); err != nil {
		t.Fatal(err)
	}
	if err := RecordWorkflowEvent(root, wfOC, WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"}); err == nil {
		t.Fatal("revived old canceled attempt")
	}
	review.Operation = fmt.Sprintf("%032x", 3)
	wfRecord(t, root, wfOC, review)
	other := "02-03-other"
	writeTaskForDecompose(t, root, other, "one", nil)
	wfBind(t, root, wfOC, other)
	wfBind(t, root, wfOC, wfTask)
	if err := RecordWorkflowEvent(root, wfOC, WorkflowInput{Kind: "end", Operation: review.Operation, Outcome: "succeeded"}); err == nil {
		t.Fatal("revived result after task switch")
	}
}

func TestWorkflowReceiptBounds(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	wfBind(t, root, wfPi, wfTask)
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "begin", Operation: wfOp})
	w := wfRead(t, root)
	b := w.Events[1]
	if b.ExpiresAt.Sub(b.At) != 30*time.Minute {
		t.Fatal("operation deadline")
	}
	path := workflowPath(root)
	var stored workflowStore
	if err := json.Unmarshal([]byte(readFile(t, path)), &stored); err != nil {
		t.Fatal(err)
	}
	for n := range stored.Events {
		e := &stored.Events[n]
		e.At = e.At.Add(-31 * time.Minute)
		if !e.ExpiresAt.IsZero() {
			e.ExpiresAt = e.ExpiresAt.Add(-31 * time.Minute)
		}
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw))
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "end", Operation: wfOp, Outcome: "succeeded"}); err == nil {
		t.Fatal("late successful receipt")
	}
	if readFile(t, path) != string(raw) {
		t.Fatal("late receipt changed window")
	}
	// 外部写锁占用时旁路放弃，既有文件不损坏，释放后可继续。
	lock, err := tryAcquireKernelLock(path + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	err = RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"})
	lock.release()
	if err == nil || readFile(t, path) != string(raw) {
		t.Fatal("ignored writer lock")
	}
	wfRecord(t, root, wfPi, WorkflowInput{Kind: "active"})
	w = wfRead(t, root)
	if e := w.Events[2]; e.ExpiresAt.Sub(e.At) != 90*time.Second {
		t.Fatal("wrong heartbeat TTL")
	}
	for _, cursor := range []struct {
		epoch string
		after uint64
	}{{w.Epoch, 99}, {"new", w.Seq}} {
		retry, err := ReadWorkflowEvents(root, cursor.epoch, cursor.after)
		if err != nil || !retry.Reset || !slices.Equal(retry.Events, w.Events) {
			t.Fatalf("bad reset %+v %v", retry, err)
		}
	}
	writeFile(t, SessionPath(root, wfPi), `{"current_task":".specrune/tasks/../escaped"}`)
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
		t.Fatal("unsafe task path")
	}
}

func TestWorkflowReceiptSymlink(t *testing.T) {
	root := t.TempDir()
	wfFixture(t, root)
	out := t.TempDir()
	mustSymlink(t, out, filepath.Join(WorkflowDir(root), DirRuntime))
	if err := RecordWorkflowEvent(root, wfPi, WorkflowInput{Kind: "active"}); err == nil {
		t.Fatal("wrote to symlink")
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) > 0 {
		t.Fatalf("touched target %v %v", entries, err)
	}
}
