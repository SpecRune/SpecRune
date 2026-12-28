package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func guardFixture(t *testing.T) {
	t.Helper()
	oldRoot, oldTasks, oldState := root, tasks, stateDir
	t.Cleanup(func() {
		root, tasks, stateDir = oldRoot, oldTasks, oldState
	})
	root = must(filepath.EvalSymlinks(t.TempDir()))
	tasks = filepath.Join(root, ".specrune", "tasks")
	stateDir = filepath.Join(root, ".specrune", ".runtime", "codex-goal")
	check(os.MkdirAll(tasks, 0700))
	check(os.MkdirAll(stateDir, 0700))
}

func expectGuardRefusal(t *testing.T, want string, run func()) {
	t.Helper()
	defer func() {
		failure := recover()
		if err, ok := failure.(error); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("wanted refusal containing %q, got %v", want, failure)
		}
	}()
	run()
}

func TestGuardArchivedReceiptCannotRepinSameName(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-reused"
	// Previous Python receipts used the JSON number 1, not a version string.
	data := must(json.Marshal(doc{
		"version": 1, "contextKey": key, "taskRef": ref, "phase": "archived",
		"pin": doc{"root": root},
	}))
	path := receipt(thread)
	check(os.WriteFile(path, data, 0600))
	check(os.MkdirAll(filepath.Join(root, ref), 0700))
	expectGuardRefusal(t, "state is archived", func() { execute("pin", ref) })
	if string(read(path)) != string(data) {
		t.Fatal("reused name overwrote the original receipt")
	}
}

func TestGuardInterruptedWritesNeverRepeat(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-item"
	for _, phase := range []string{"archiving", "finishing", "uncertain"} {
		data := must(json.Marshal(doc{
			"version": 1, "contextKey": key, "taskRef": ref, "phase": phase,
			"pin": doc{"root": root},
		}))
		path := receipt(thread)
		check(os.WriteFile(path, data, 0600))
		for _, action := range []string{"pin", "finish", "archive", "release"} {
			expectGuardRefusal(t, "state is "+phase, func() { execute(action, ref) })
			if string(read(path)) != string(data) {
				t.Fatalf("unexpected write during %s in %s", action, phase)
			}
		}
	}
}

func TestGuardTaskReferencesAndOtherReservations(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-工作"
	check(os.Mkdir(filepath.Join(root, ref), 0700))
	if validateRef(ref) != filepath.Join(root, ref) {
		t.Fatal("Unicode task names must resolve literally")
	}
	for _, invalid := range []string{
		"", "item", ".specrune/tasks/archive", ".specrune/tasks/../config.yaml",
		ref + "/child", ref + "\n", ".specrune/tasks/*", ".specrune/tasks/./item",
	} {
		expectGuardRefusal(t, "expected full active taskRef", func() { validateRef(invalid) })
	}
	check(os.WriteFile(filepath.Join(stateDir, "other.json"),
		[]byte(`{"taskRef":".specrune/tasks/01-02-工作","phase":"uncertain"}`), 0600))
	expectGuardRefusal(t, "already guarded", func() { pin(ref) })
}

func TestGuardReservationFollowsTaskDirectory(t *testing.T) {
	guardFixture(t)
	const ref = ".specrune/tasks/01-02-renamed"
	folder := filepath.Join(root, ref)
	check(os.Mkdir(folder, 0700))
	pinned := identity(folder, doc{})
	for _, phase := range []string{"running", "finished", "finishing", "archiving", "uncertain"} {
		t.Run(phase, func(t *testing.T) {
			data := must(json.Marshal(doc{
				"taskRef": ".specrune/tasks/01-02-original", "phase": phase,
				"pin": doc{"root": root, "identity": pinned},
			}))
			check(os.WriteFile(filepath.Join(stateDir, "other.json"), data, 0600))
			expectGuardRefusal(t, "already guarded", func() { pin(ref) })
		})
	}
}

func TestGuardFinalReviewDecision(t *testing.T) {
	guardFixture(t)
	path := filepath.Join(tasks, "review.md")
	green := "Verdict: green\n"
	for _, text := range []string{
		"", "Candidate: green", "Candidate Verdict: green", green + "Verdict: red",
		green + "Candidate: green", green + "Candidate: red", green + "**Verdict**：red",
		"Verdict: red\n    Verdict: green", "<!--\n" + green + "-->",
		"~~~example\n" + green + "~~~", "````\n```\n" + green + "````",
		"Verdict: green (pending)",
	} {
		check(os.WriteFile(path, []byte(text), 0600))
		expectGuardRefusal(t, "Verdict: green", func() { review(tasks) })
	}
	for _, text := range []string{
		green, "Verdict: red\r\nCandidate: green\r\n- **Verdict**：**green**\r\n",
		green + "~~~\nVerdict: red\n~~~\n", "  ```txt\nCandidate: red\n  ```\n" + green,
	} {
		check(os.WriteFile(path, []byte(text), 0600))
		if review(tasks) != sha([]byte(text)) {
			t.Fatal("ledger digest must include the exact original bytes")
		}
	}
}

func TestGuardFinalReviewDecisionComments(t *testing.T) {
	guardFixture(t)
	path := filepath.Join(tasks, "review.md")
	const green = "Verdict: green\n"
	for _, tc := range []struct {
		name, text string
		allow      bool
	}{
		{"comment inside fence", green + "~~~html\n<!--\n~~~\nCandidate: red\n", false},
		{"comment cannot span fence", green + "~~~html\n<!--\n~~~\nCandidate: red\n-->\n", false},
		{"comment in fence info", green + "~~~html <!--\n~~~\nCandidate: red\n", false},
		{"fence inside comment", green + "<!--\n~~~\n-->\nCandidate: red\n", false},
		{"hidden verdict", "<!--\n~~~\n" + green + "-->\n", false},
		{"unclosed comment", green + "<!--\nCandidate: red\n", false},
		{"unclosed fence", green + "~~~\nCandidate: red\n", false},
		{"split verdict", "Ver<!-- -->dict: green", false},
		{"split color", "Verdict: gr<!-- -->een", false},
		{"split decision", "Verdict: <!-- -->green", false},
		{"split candidate", green + "Candidate<!-- -->: red", false},
		{"visible candidate", green + "<!-- note --> Candidate: red", false},
		{"candidate after text", green + "note<!-- -->Candidate: red", false},
		{"inline example", green + "\nEvidence: Markdown opening delimiter `<!--`.\n\nCandidate: red\n\nEvidence: closing delimiter `-->`.\n", false},
		{"double backtick example", green + "Example: ``<!--``\nCandidate: red\n``-->``", false},
		{"escaped example", green + "Note: \\<!--\nCandidate: red\n-->", false},
		{"ambiguous inline comment", green + "Note: `<!--` Candidate: red `-->`", false},
		{"ambiguous after text", green + "Example: <!--\nCandidate: red\n-->", false},
		{"closing example cannot create verdict", "Example: `<!--`\nCandidate: red\nExample: --> Verdict: green", false},
		{"multiline inline code", green + "Example: `text\nstart <!--\nCandidate: red\n--> end`", false},
		{"visible fresh verdict", green + "Example: `<!--`\nCandidate: red\n`-->`\n" + green, true},
		{"multiline comment", green + "  <!-- note\nCandidate: red\n-->", true},
		{"after example", "~~~html\n<!--\n~~~\n" + green, true},
		{"hidden fence", "<!--\n~~~\n-->\n" + green, true},
		{"hidden candidate", green + "<!-- Candidate: red -->", true},
		{"inline hidden candidate", green + "a<!-- Candidate: red -->b", true},
		{"trailing comment", "Verdict: green <!-- note -->", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check(os.WriteFile(path, []byte(tc.text), 0600))
			if !tc.allow {
				expectGuardRefusal(t, "Verdict: green", func() { review(tasks) })
			} else if review(tasks) != sha([]byte(tc.text)) {
				t.Fatal("ledger digest must include the exact original bytes")
			}
		})
	}
}

func TestGuardWorkflowAndScope(t *testing.T) {
	const block = "[workflow-state:in_progress]\nStep 2.2 load review\n[/workflow-state:in_progress]\n"
	checkWorkflow([]byte(block + "#### 2.2 Review\n"))
	expectGuardRefusal(t, "missing workflow step 2.2", func() {
		checkWorkflow([]byte(block + "#### 2.20 Review\n"))
	})
	v := "- [x] tested\n  * [X] tested\n- [ ] testing\n[f] note"
	want := "- [ ] tested\n  * [ ] tested\n- [ ] testing\n[f] note"
	if got := normalizedPRD(v); got != want {
		t.Fatalf("unexpected normalized document %q", got)
	}
}

func TestGuardTaskIdentityRoundTrip(t *testing.T) {
	guardFixture(t)
	folder := filepath.Join(tasks, "01-02-item")
	check(os.Mkdir(folder, 0700))
	payload := []byte(`{"id":"item","title":"Item","createdAt":"2026-01-02","branch":"work",
"base_branch":"main","status":"in_progress","children":[],"meta":{"tracker":"test:repo#1"}}`)
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	id := identity(folder, metadata(folder, "in_progress"))
	receiptID := decode(must(json.Marshal(id)))
	if !equal(id, receiptID) || !equal(receiptID["dependencies"], []any{}) || receiptID["tracker"] != "test:repo#1" {
		t.Fatal("JSON round-trip lost the version-one identity")
	}
	// A fresh directory with byte-identical metadata must still be a new task.
	check(os.Rename(folder, folder+"-old"))
	check(os.Mkdir(folder, 0700))
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	replacement := identity(folder, metadata(folder, "in_progress"))
	if equal(replacement, receiptID) {
		t.Fatal("same-path replacement was treated as the pinned task")
	}
}

func TestFirstPinPublishesOnlyLockedCompleteJournal(t *testing.T) {
	guardFixture(t)
	oldRuntime, oldLock := runtimeDir, lock
	t.Cleanup(func() {
		if lock != nil {
			_ = lock.Close()
		}
		runtimeDir, lock = oldRuntime, oldLock
	})
	runtimeDir = filepath.Dir(stateDir)
	check(os.Remove(stateDir)) // This fixture starts before the first pin.

	// Fail serialization after opening the private staging directory.
	expectGuardRefusal(t, "unsupported type", func() {
		publishFirstPin(doc{"bad": make(chan int)})
	})
	if len(must(os.ReadDir(runtimeDir))) != 0 {
		t.Fatal("failed pin left a journal or staging files")
	}
	check(lock.Close())

	state := doc{"contextKey": key, "phase": "running"}
	publishFirstPin(state)
	if !equal(decode(read(receipt(thread))), state) {
		t.Fatal("first receipt not published intact")
	}
	observer := must(os.Open(stateDir))
	defer func() { _ = observer.Close() }()
	if syscall.Flock(int(observer.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != syscall.EWOULDBLOCK {
		t.Fatal("published journal not locked")
	}
}
