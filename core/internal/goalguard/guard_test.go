//go:build darwin || linux

package goalguard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func guardFixture(t *testing.T) *guard {
	t.Helper()
	g := &guard{root: must(filepath.EvalSymlinks(t.TempDir())), key: "codex_fixture", thread: "fixture"}
	g.spec = filepath.Join(g.root, ".specrune")
	g.tasks = filepath.Join(g.spec, "tasks")
	g.runtimeDir = filepath.Join(g.spec, ".runtime")
	g.stateDir = filepath.Join(g.runtimeDir, "codex-goal")
	check(os.MkdirAll(g.tasks, 0700))
	check(os.MkdirAll(g.stateDir, 0700))
	t.Cleanup(g.close)
	return g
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
	g := guardFixture(t)
	const ref = ".specrune/tasks/01-02-reused"
	// Previous Python receipts used the JSON number 1, not a version string.
	data := must(json.Marshal(doc{
		"version": 1, "contextKey": g.key, "taskRef": ref, "phase": "archived",
		"pin": doc{"root": g.root},
	}))
	path := g.receipt(g.thread)
	check(os.WriteFile(path, data, 0600))
	check(os.MkdirAll(filepath.Join(g.root, ref), 0700))
	expectGuardRefusal(t, "state is archived", func() { g.execute("pin", ref) })
	if string(g.read(path)) != string(data) {
		t.Fatal("reused name overwrote the original receipt")
	}
}

func TestGuardInterruptedWritesNeverRepeat(t *testing.T) {
	g := guardFixture(t)
	const ref = ".specrune/tasks/01-02-item"
	for _, phase := range []string{"archiving", "finishing", "uncertain"} {
		data := must(json.Marshal(doc{
			"version": 1, "contextKey": g.key, "taskRef": ref, "phase": phase,
			"pin": doc{"root": g.root},
		}))
		path := g.receipt(g.thread)
		check(os.WriteFile(path, data, 0600))
		for _, action := range []string{"pin", "finish", "archive", "release"} {
			expectGuardRefusal(t, "state is "+phase, func() { g.execute(action, ref) })
			if string(g.read(path)) != string(data) {
				t.Fatalf("unexpected write during %s in %s", action, phase)
			}
		}
	}
}

func TestGuardTaskReferencesAndOtherReservations(t *testing.T) {
	g := guardFixture(t)
	const ref = ".specrune/tasks/01-02-工作"
	check(os.Mkdir(filepath.Join(g.root, ref), 0700))
	if g.validateRef(ref) != filepath.Join(g.root, ref) {
		t.Fatal("Unicode task names must resolve literally")
	}
	for _, invalid := range []string{
		"", "item", ".specrune/tasks/archive", ".specrune/tasks/../config.yaml",
		ref + "/child", ref + "\n", ".specrune/tasks/*", ".specrune/tasks/./item",
	} {
		expectGuardRefusal(t, "expected full active taskRef", func() { g.validateRef(invalid) })
	}
	check(os.WriteFile(filepath.Join(g.stateDir, "other.json"),
		[]byte(`{"taskRef":".specrune/tasks/01-02-工作","phase":"uncertain"}`), 0600))
	expectGuardRefusal(t, "already guarded", func() { g.pin(ref) })
}

func TestGuardReservationFollowsTaskDirectory(t *testing.T) {
	g := guardFixture(t)
	const ref = ".specrune/tasks/01-02-renamed"
	folder := filepath.Join(g.root, ref)
	check(os.Mkdir(folder, 0700))
	pinned := g.identity(folder, doc{})
	for _, phase := range []string{"running", "finished", "finishing", "archiving", "uncertain"} {
		t.Run(phase, func(t *testing.T) {
			data := must(json.Marshal(doc{
				"taskRef": ".specrune/tasks/01-02-original", "phase": phase,
				"pin": doc{"root": g.root, "identity": pinned},
			}))
			check(os.WriteFile(filepath.Join(g.stateDir, "other.json"), data, 0600))
			expectGuardRefusal(t, "already guarded", func() { g.pin(ref) })
		})
	}
}

func TestGuardTaskIdentityRoundTrip(t *testing.T) {
	g := guardFixture(t)
	folder := filepath.Join(g.tasks, "01-02-item")
	check(os.Mkdir(folder, 0700))
	payload := []byte(`{"id":"item","title":"Item","createdAt":"2026-01-02","branch":"work",
"base_branch":"main","status":"in_progress","children":[],"meta":{"tracker":"test:repo#1"}}`)
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	id := g.identity(folder, g.metadata(folder, "in_progress"))
	receiptID := decode(must(json.Marshal(id)))
	if !equal(id, receiptID) || !equal(receiptID["dependencies"], []any{}) || receiptID["tracker"] != "test:repo#1" {
		t.Fatal("JSON round-trip lost the version-one identity")
	}
	// A fresh directory with byte-identical metadata must still be a new task.
	check(os.Rename(folder, folder+"-old"))
	check(os.Mkdir(folder, 0700))
	check(os.WriteFile(filepath.Join(folder, "task.json"), payload, 0600))
	replacement := g.identity(folder, g.metadata(folder, "in_progress"))
	if equal(replacement, receiptID) {
		t.Fatal("same-path replacement was treated as the pinned task")
	}
}

func TestFirstPinPublishesOnlyLockedCompleteJournal(t *testing.T) {
	g := guardFixture(t)
	check(os.Remove(g.stateDir)) // This fixture starts before the first pin.

	// Fail serialization after opening the private staging directory.
	expectGuardRefusal(t, "unsupported type", func() {
		g.publishFirstPin(doc{"bad": make(chan int)})
	})
	if len(must(os.ReadDir(g.runtimeDir))) != 0 {
		t.Fatal("failed pin left a journal or staging files")
	}
	check(g.lock.Close())

	state := doc{"contextKey": g.key, "phase": "running"}
	g.publishFirstPin(state)
	if !equal(decode(g.read(g.receipt(g.thread))), state) {
		t.Fatal("first receipt not published intact")
	}
	observer := must(os.Open(g.stateDir))
	defer func() { _ = observer.Close() }()
	if syscall.Flock(int(observer.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != syscall.EWOULDBLOCK {
		t.Fatal("published journal not locked")
	}
}

func TestGuardGoalInput(t *testing.T) {
	t.Setenv("SPECRUNE_BIN", filepath.Join(t.TempDir(), "nonexistent CLI"))
	for _, tc := range []struct{ kind, raw, expected string }{
		{"scope", "- [X] 条目\r\n", "- [ ] 条目\r\n"},
		{"workflow", "[workflow-state:in_progress]\nStep 2.1\n[/workflow-state:in_progress]\n#### 2.1 Work\n", ""},
		{"review", "Verdict: green\n", ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			if tc.expected == "" {
				tc.expected = tc.raw
			}
			if got := goalInput(tc.kind, []byte(tc.raw)); got != sha([]byte(tc.expected)) {
				t.Fatalf("input or digest mismatch: %q", got)
			}
			for _, bad := range []string{"", "  \t", tc.raw + "\xff", tc.raw + "\x00", strings.Repeat("x", 4<<20) + tc.raw} {
				expectGuardRefusal(t, "", func() { goalInput(tc.kind, []byte(bad)) })
			}
		})
	}
	expectGuardRefusal(t, "Verdict: green", func() { goalInput("review", []byte("Verdict: green\nCandidate: green\n")) })
	expectGuardRefusal(t, "", func() {
		goalInput("workflow", []byte("[workflow-state:in_progress]\nStep 9.1\n[/workflow-state:in_progress]\n"))
	})
	expectGuardRefusal(t, "unknown", func() { goalInput("other", []byte("anything")) })
}

func TestGuardPRDSources(t *testing.T) {
	g := guardFixture(t)
	const ref = ".specrune/tasks/01-02-item"
	const tracker = "github:owner/repo#123"
	folder := filepath.Join(g.root, ref)
	check(os.Mkdir(folder, 0700))
	check(os.WriteFile(filepath.Join(folder, "prd.md"), []byte("local\r\n- [x] Item\r\n"), 0600))
	local := g.documents(ref, nil, nil)
	if !equal(local, doc{"mode": "local", "prd": sha([]byte("local\n- [ ] Item\n")), "fetched": nil}) {
		t.Fatalf("v1 local scope changed: %v", local)
	}
	config := []byte("external_tracker:\n  type: github\n  mode: online\n")
	check(os.WriteFile(filepath.Join(g.spec, "config.yaml"), config, 0600))
	expectGuardRefusal(t, "missing file", func() { g.documents(ref, tracker, config) })
	cache := g.taskCache(ref)
	check(os.MkdirAll(filepath.Dir(cache), 0700))
	const fetched = "2026-01-02T03:04:05Z"
	const online = "---\nsource: " + tracker + "\nfetched: " + fetched + "\n---\n\n<!-- specrune:prd -->\nonline\n- [x] Item\n"
	check(os.WriteFile(cache, []byte(online), 0600))
	expectGuardRefusal(t, "matching source", func() { g.documents(ref, "github:owner/repo#456", config) })
	result := g.documents(ref, tracker, config)
	if !equal(result, doc{"mode": "online", "prd": sha([]byte("online\n- [ ] Item")), "fetched": fetched}) {
		t.Fatalf("v1 online scope changed: %v", result)
	}
	check(os.WriteFile(cache, []byte(strings.Replace(online, fetched, "", 1)), 0600))
	expectGuardRefusal(t, "fetch time", func() { g.documents(ref, tracker, config) })
	check(os.WriteFile(cache, []byte(strings.Replace(online, "specrune:prd", "specrune:design", 1)), 0600))
	expectGuardRefusal(t, "no authoritative PRD", func() { g.documents(ref, tracker, config) })
}
